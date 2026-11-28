package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"kakilima/api/internal/auth"
	"kakilima/api/internal/notify"
	"kakilima/api/internal/store"
	"kakilima/api/internal/visibility"
)

// Test-only routes. They exist only when ENABLE_TEST_ENDPOINTS=true and are
// used to drive synthetic vendors and to measure push delay on real phones.
func (s *Server) mountTestRoutes(r chi.Router) {
	r.Route("/test", func(r chi.Router) {
		// The service worker posts receipts without the operator token; the
		// probe id itself is an unguessable random UUID and is accepted once.
		r.Post("/push-probes/{id}/receipt", s.probeReceipt)
		r.Group(func(r chi.Router) {
			r.Use(s.requireTestToken)
			r.Post("/sim/vendors/{code}/position", s.simPosition)
			r.Post("/sim/vendors/{code}/finish", s.simFinish)
			r.Post("/push-probes", s.probeSend)
			r.Get("/push-probes", s.probeList)
		})
	})
}

func (s *Server) requireTestToken(next http.Handler) http.Handler {
	want := []byte(s.cfg.TestEndpointsToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("X-Test-Token"))
		if len(want) == 0 || subtle.ConstantTimeCompare(got, want) != 1 {
			writeError(w, http.StatusUnauthorized, "test_token_invalid", "Token uji tidak valid.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// syntheticVendor resolves {code} to a synthetic vendor. Real accounts can
// never be moved by the simulator.
func (s *Server) syntheticVendor(w http.ResponseWriter, r *http.Request) (store.Vendor, bool) {
	code, ok := normalizeCode(chi.URLParam(r, "code"))
	if ok {
		v, err := s.store.VendorByCode(r.Context(), code)
		if err == nil && v.Synthetic {
			return v, true
		}
	}
	writeError(w, http.StatusNotFound, "vendor_not_found", "Pedagang sintetis dengan kode ini tidak ditemukan.")
	return store.Vendor{}, false
}

func (s *Server) simPosition(w http.ResponseWriter, r *http.Request) {
	v, ok := s.syntheticVendor(w, r)
	if !ok {
		return
	}
	var req struct {
		Lat *float64 `json:"lat"`
		Lng *float64 `json:"lng"`
	}
	if !decode(w, r, &req) {
		return
	}
	pt, verr := checkPoint(req.Lat, req.Lng)
	if verr != nil {
		verr.write(w)
		return
	}
	ctx := r.Context()
	now := s.now()
	sess, err := s.store.OpenSession(ctx, v.ID)
	if errors.Is(err, store.ErrNotFound) {
		sess, err = s.store.CreateSession(ctx, v.ID, visibility.ModeRoaming, now, now.Add(s.limits.MaxDuration))
	}
	if err == nil && sess.State == visibility.StatePaused {
		sess, err = s.store.Resume(ctx, v.ID, sess.ID, now)
	}
	if err != nil {
		s.sessionError(w, err)
		return
	}
	// Same path as the vendor app: snap, conditional update, async notify.
	sess, applied, err := s.store.ApplyLocation(ctx, v.ID, sess.ID, s.grid.Snap(pt), sess.LastSeq+1, now, now)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	if applied {
		s.notifier.Enqueue(sess.ID)
	}
	writeJSON(w, http.StatusOK, locationResp{Accepted: applied, Session: s.toSessionOut(sess, v.Status)})
}

func (s *Server) simFinish(w http.ResponseWriter, r *http.Request) {
	v, ok := s.syntheticVendor(w, r)
	if !ok {
		return
	}
	sess, err := s.store.OpenSession(r.Context(), v.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no_open_session", "Belum ada sesi berjualan yang berjalan.")
		return
	}
	if err == nil {
		sess, err = s.store.Finish(r.Context(), v.ID, sess.ID, s.now())
	}
	if err != nil {
		s.sessionError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sessionResp{Session: s.toSessionOut(sess, v.Status)})
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) probeSend(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nickname string `json:"nickname"`
		Label    string `json:"label"`
	}
	if !decode(w, r, &req) {
		return
	}
	label, verr := cleanText(req.Label, "Label", 1, 60)
	if verr != nil {
		verr.write(w)
		return
	}
	res, err := s.store.ResidentByNameKey(r.Context(), auth.NameKey(req.Nickname))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "resident_not_found", "Warga dengan nama panggilan ini tidak ditemukan.")
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	subs, err := s.store.PushSubscriptions(r.Context(), res.ID)
	if err != nil {
		internalError(w)
		return
	}
	if len(subs) == 0 {
		writeError(w, http.StatusConflict, "no_subscription", "Warga ini belum menyalakan peringatan di perangkatnya.")
		return
	}
	now := s.now()
	probe, err := s.store.CreateProbe(r.Context(), res.ID, label, now)
	if err != nil {
		internalError(w)
		return
	}
	body, _ := json.Marshal(notify.Payload{
		Type:       "probe",
		Title:      "Uji notifikasi KAKILIMA",
		Body:       "Dikirim " + notify.LocalClock(now) + " WIB. Label: " + label,
		URL:        "/",
		Tag:        "probe-" + probe.ID,
		ProbeID:    probe.ID,
		SentAt:     now.Format(time.RFC3339Nano),
		ReceiptURL: requestBaseURL(r) + "/api/v1/test/push-probes/" + probe.ID + "/receipt",
	})
	accepted := 0
	for _, sub := range subs {
		if s.notifier.SendOne(r.Context(), sub, body) {
			accepted++
		}
	}
	result := "failed"
	if accepted > 0 {
		result = "sent"
	}
	if err := s.store.SetProbeResult(r.Context(), probe.ID, result); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"probe_id": probe.ID, "sent_at": now, "subscriptions": len(subs), "accepted": accepted})
}

func (s *Server) probeReceipt(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !validUUID(id) {
		writeError(w, http.StatusNotFound, "probe_not_found", "Uji notifikasi ini tidak ditemukan.")
		return
	}
	var req struct {
		ClientReceivedAt *time.Time `json:"client_received_at"`
	}
	if !decode(w, r, &req) {
		return
	}
	ok, err := s.store.ReceiveProbe(r.Context(), id, s.now(), req.ClientReceivedAt)
	if err != nil {
		internalError(w)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "probe_not_found", "Uji notifikasi ini tidak ditemukan atau sudah dicatat.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type probeOut struct {
	ID               string     `json:"id"`
	Label            string     `json:"label"`
	SentAt           time.Time  `json:"sent_at"`
	SendResult       string     `json:"send_result"`
	ReceivedAt       *time.Time `json:"received_at"`
	ClientReceivedAt *time.Time `json:"client_received_at"`
	// DelayMs uses server clocks only (receipt arrival minus send), so phone
	// clock drift does not matter. It includes the receipt's own upload time.
	DelayMs *int64 `json:"delay_ms"`
}

func (s *Server) probeList(w http.ResponseWriter, r *http.Request) {
	probes, err := s.store.RecentProbes(r.Context(), 100)
	if err != nil {
		internalError(w)
		return
	}
	out := make([]probeOut, 0, len(probes))
	for _, p := range probes {
		o := probeOut{ID: p.ID, Label: p.Label, SentAt: p.SentAt, SendResult: p.SendResult, ReceivedAt: p.ReceivedAt, ClientReceivedAt: p.ClientReceivedAt}
		if p.ReceivedAt != nil {
			d := p.ReceivedAt.Sub(p.SentAt).Milliseconds()
			o.DelayMs = &d
		}
		out = append(out, o)
	}
	writeJSON(w, http.StatusOK, map[string]any{"probes": out})
}
