package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"kakilima/api/internal/geo"
	"kakilima/api/internal/notify"
	"kakilima/api/internal/store"
	"kakilima/api/internal/visibility"
)

// approvedVendor resolves {code} to an approved vendor or writes a 404.
func (s *Server) approvedVendor(w http.ResponseWriter, r *http.Request) (store.Vendor, bool) {
	code, ok := normalizeCode(chi.URLParam(r, "code"))
	if ok {
		v, err := s.store.VendorByCode(r.Context(), code)
		if err == nil && v.Status == visibility.StatusApproved {
			return v, true
		}
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			internalError(w)
			return store.Vendor{}, false
		}
	}
	writeError(w, http.StatusNotFound, "vendor_not_found", "Pedagang dengan kode ini tidak ditemukan. Periksa lagi kodenya.")
	return store.Vendor{}, false
}

type followOut struct {
	Code      string `json:"code"`
	ShopName  string `json:"shop_name"`
	Goods     string `json:"goods"`
	Synthetic bool   `json:"synthetic"`
	Muted     bool   `json:"muted"`
	Live      bool   `json:"live"`
}

func (s *Server) followList(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	list, err := s.store.Follows(r.Context(), p.ID)
	if err != nil {
		s.log.Error("follows", "err", err)
		internalError(w)
		return
	}
	now := s.now()
	out := make([]followOut, 0, len(list))
	for _, f := range list {
		// A vendor that lost approval disappears from the list too.
		if f.Vendor.Status != visibility.StatusApproved {
			continue
		}
		live := false
		if f.Session != nil {
			c := visibility.Candidate{Status: f.Vendor.Status, Visibility: f.Vendor.Visibility, State: f.Session.State,
				Mode: f.Session.Mode, HasCell: f.Session.Cell != nil, ExpiresAt: f.Session.ExpiresAt}
			if f.Session.LastUpdateAt != nil {
				c.LastUpdateAt = *f.Session.LastUpdateAt
			}
			live = visibility.Visible(c, visibility.Viewer{Follows: true}, now, s.rules)
		}
		out = append(out, followOut{Code: f.Vendor.Code, ShopName: f.Vendor.ShopName, Goods: f.Vendor.Goods,
			Synthetic: f.Vendor.Synthetic, Muted: f.Muted, Live: live})
	}
	writeJSON(w, http.StatusOK, map[string]any{"follows": out})
}

func (s *Server) follow(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	v, ok := s.approvedVendor(w, r)
	if !ok {
		return
	}
	created, err := s.store.Follow(r.Context(), p.ID, v.ID)
	if err != nil {
		internalError(w)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"follow": followOut{Code: v.Code, ShopName: v.ShopName, Goods: v.Goods, Synthetic: v.Synthetic}})
}

func (s *Server) unfollow(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	code, ok := normalizeCode(chi.URLParam(r, "code"))
	if !ok {
		writeError(w, http.StatusNotFound, "vendor_not_found", "Pedagang dengan kode ini tidak ditemukan. Periksa lagi kodenya.")
		return
	}
	v, err := s.store.VendorByCode(r.Context(), code)
	if errors.Is(err, store.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	if err := s.store.Unfollow(r.Context(), p.ID, v.ID); err != nil {
		internalError(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) mute(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	var req struct {
		Muted *bool `json:"muted"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Muted == nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Kolom muted wajib diisi (true atau false).")
		return
	}
	v, ok := s.approvedVendor(w, r)
	if !ok {
		return
	}
	err := s.store.SetMuted(r.Context(), p.ID, v.ID, *req.Muted)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_following", "Anda belum mengikuti pedagang ini.")
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": v.Code, "muted": *req.Muted})
}

type homeOut struct {
	Cell      geo.Point `json:"cell"`
	RadiusM   int       `json:"radius_m"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (s *Server) homeGet(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	h, err := s.store.GetHomeArea(r.Context(), p.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"home_area": nil})
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"home_area": homeOut(h)})
}

// homePut stores a chosen point as a grid cell. The point is picked on the map
// by the resident; the device's own position is never sent.
func (s *Server) homePut(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	var req struct {
		Lat     *float64 `json:"lat"`
		Lng     *float64 `json:"lng"`
		RadiusM int      `json:"radius_m"`
	}
	if !decode(w, r, &req) {
		return
	}
	pt, verr := checkPoint(req.Lat, req.Lng)
	if verr != nil {
		verr.write(w)
		return
	}
	if !slices.Contains(s.cfg.HomeRadiusOptions, req.RadiusM) {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Pilih radius dari pilihan yang tersedia.")
		return
	}
	h, err := s.store.SetHomeArea(r.Context(), p.ID, s.grid.Snap(pt), req.RadiusM, s.now())
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"home_area": homeOut(h)})
}

type quietOut struct {
	Start    string `json:"start"`
	End      string `json:"end"`
	Timezone string `json:"timezone"`
}

func (s *Server) quietGet(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	q, err := s.store.GetQuietHours(r.Context(), p.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"quiet_hours": nil})
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"quiet_hours": quietOut{formatHHMM(q.StartMinute), formatHHMM(q.EndMinute), q.Timezone}})
}

func (s *Server) quietPut(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	var req struct {
		Start string `json:"start"`
		End   string `json:"end"`
	}
	if !decode(w, r, &req) {
		return
	}
	start, ok1 := parseHHMM(req.Start)
	end, ok2 := parseHHMM(req.End)
	if !ok1 || !ok2 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Tulis jam dengan format JJ:MM, misalnya 21:00.")
		return
	}
	if start == end {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Jam mulai dan jam selesai tidak boleh sama.")
		return
	}
	q := store.Quiet{StartMinute: start, EndMinute: end, Timezone: notify.Jakarta.String()}
	if err := s.store.SetQuietHours(r.Context(), p.ID, q); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"quiet_hours": quietOut{formatHHMM(start), formatHHMM(end), q.Timezone}})
}

func (s *Server) quietDelete(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	if err := s.store.DeleteQuietHours(r.Context(), p.ID); err != nil {
		internalError(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type pushSubReq struct {
	Endpoint string `json:"endpoint"`
	// expirationTime is part of the browser's PushSubscription JSON; accepted and ignored.
	ExpirationTime *float64 `json:"expirationTime"`
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (s *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	var req pushSubReq
	if !decode(w, r, &req) {
		return
	}
	if verr := checkPushSubscription(req.Endpoint, req.Keys.P256dh, req.Keys.Auth, s.cfg.PushAllowAnyEndpoint); verr != nil {
		verr.write(w)
		return
	}
	err := s.store.SavePushSubscription(r.Context(), p.ID, store.PushSubscription{
		Endpoint: req.Endpoint, P256dh: req.Keys.P256dh, Auth: req.Keys.Auth}, s.now())
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"subscribed": true})
}

func (s *Server) pushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Endpoint == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Kolom endpoint wajib diisi.")
		return
	}
	if err := s.store.DeletePushSubscription(r.Context(), p.ID, req.Endpoint); err != nil {
		internalError(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
