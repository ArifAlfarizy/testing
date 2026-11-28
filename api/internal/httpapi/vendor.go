package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"kakilima/api/internal/geo"
	"kakilima/api/internal/notify"
	"kakilima/api/internal/session"
	"kakilima/api/internal/store"
	"kakilima/api/internal/visibility"
)

func (s *Server) vendorMe(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	v, err := s.store.VendorByID(r.Context(), p.ID)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, toVendorOut(v))
}

func (s *Server) vendorSetVisibility(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	var req struct {
		Visibility string `json:"visibility"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Visibility != visibility.Followers && req.Visibility != visibility.Everyone {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Pilih visibilitas followers atau everyone.")
		return
	}
	v, err := s.store.VendorByID(r.Context(), p.ID)
	if err != nil {
		internalError(w)
		return
	}
	// Enforced here, not only hidden in the UI. The database CHECK is a backstop.
	if !visibility.CanSetVisibility(v.Status, req.Visibility) {
		writeError(w, http.StatusForbidden, "visibility_locked", "\"Semua orang di sekitar\" terbuka setelah akun Anda disetujui tim.")
		return
	}
	v, err = s.store.SetVendorVisibility(r.Context(), p.ID, req.Visibility)
	if err != nil {
		s.log.Error("set visibility", "err", err)
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, toVendorOut(v))
}

type sessionOut struct {
	ID                string     `json:"id"`
	Mode              string     `json:"mode"`
	State             string     `json:"state"`
	StartedAt         time.Time  `json:"started_at"`
	ExpiresAt         time.Time  `json:"expires_at"`
	LastUpdateAt      *time.Time `json:"last_update_at"`
	EndedAt           *time.Time `json:"ended_at"`
	Cell              *geo.Point `json:"cell"`
	OnMap             bool       `json:"on_map"`
	StayingUntilLocal *string    `json:"staying_until_local"`
}

func (s *Server) toSessionOut(sess store.Session, vendorStatus string) sessionOut {
	out := sessionOut{
		ID: sess.ID, Mode: sess.Mode, State: sess.State, StartedAt: sess.StartedAt, ExpiresAt: sess.ExpiresAt,
		LastUpdateAt: sess.LastUpdateAt, EndedAt: sess.EndedAt, Cell: sess.Cell,
	}
	if sess.Mode == visibility.ModeStaying {
		hhmm := notify.LocalClock(sess.ExpiresAt)
		out.StayingUntilLocal = &hhmm
	}
	c := visibility.Candidate{Status: vendorStatus, Visibility: visibility.Everyone, State: sess.State, Mode: sess.Mode,
		HasCell: sess.Cell != nil, ExpiresAt: sess.ExpiresAt}
	if sess.LastUpdateAt != nil {
		c.LastUpdateAt = *sess.LastUpdateAt
	}
	// "On map" means at least followers can see it right now.
	out.OnMap = visibility.Visible(c, visibility.Viewer{Follows: true}, s.now(), s.rules)
	return out
}

type sessionResp struct {
	Session sessionOut `json:"session"`
}

func (s *Server) writeSession(w http.ResponseWriter, r *http.Request, status int, sess store.Session) {
	p, _ := principalFrom(r.Context())
	v, err := s.store.VendorByID(r.Context(), p.ID)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, status, sessionResp{Session: s.toSessionOut(sess, v.Status)})
}

// sessionError maps store session errors to responses.
func (s *Server) sessionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "session_not_found", "Sesi berjualan ini tidak ditemukan.")
	case errors.Is(err, store.ErrSessionEnded):
		writeError(w, http.StatusConflict, "session_ended", "Sesi berjualan ini sudah selesai. Mulai sesi baru untuk berjualan lagi.")
	case errors.Is(err, store.ErrSessionExpired):
		writeError(w, http.StatusConflict, "session_expired", "Waktu sesi berjualan ini sudah habis. Mulai sesi baru untuk berjualan lagi.")
	case errors.Is(err, store.ErrSessionPaused):
		writeError(w, http.StatusConflict, "session_paused", "Sesi sedang dijeda. Tekan Lanjut untuk berbagi lokasi lagi.")
	case errors.Is(err, store.ErrSessionNotOpen):
		writeError(w, http.StatusConflict, "session_not_open", "Sesi berjualan ini tidak aktif.")
	default:
		s.log.Error("session", "err", err)
		internalError(w)
	}
}

type modeReq struct {
	Mode        string `json:"mode"`
	StayMinutes int    `json:"stay_minutes"`
}

func (s *Server) checkMode(req modeReq) *validationError {
	switch req.Mode {
	case visibility.ModeRoaming:
		if req.StayMinutes != 0 {
			return invalid("validation_failed", "stay_minutes hanya dipakai untuk mode staying.")
		}
	case visibility.ModeStaying:
		if !session.ValidStayMinutes(req.StayMinutes, s.limits) {
			return invalid("validation_failed", "Pilih lama mangkal dari pilihan yang tersedia.")
		}
	default:
		return invalid("validation_failed", "Pilih mode roaming (keliling) atau staying (mangkal).")
	}
	return nil
}

func (s *Server) sessionStart(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	var req modeReq
	if !decode(w, r, &req) {
		return
	}
	if verr := s.checkMode(req); verr != nil {
		verr.write(w)
		return
	}
	now := s.now()
	exp := session.ExpiresAt(req.Mode, now, now, req.StayMinutes, s.limits)
	sess, err := s.store.CreateSession(r.Context(), p.ID, req.Mode, now, exp)
	if errors.Is(err, store.ErrSessionExists) {
		writeError(w, http.StatusConflict, "session_exists", "Anda masih punya sesi berjualan yang belum selesai. Lanjutkan sesi itu atau tekan Selesai dulu.")
		return
	}
	if err != nil {
		s.log.Error("create session", "err", err)
		internalError(w)
		return
	}
	s.writeSession(w, r, http.StatusCreated, sess)
}

func (s *Server) sessionCurrent(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	sess, err := s.store.OpenSession(r.Context(), p.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no_open_session", "Belum ada sesi berjualan yang berjalan.")
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	s.writeSession(w, r, http.StatusOK, sess)
}

// sessionID reads and validates the {id} path parameter.
func sessionID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := chi.URLParam(r, "id")
	if !validUUID(id) {
		writeError(w, http.StatusNotFound, "session_not_found", "Sesi berjualan ini tidak ditemukan.")
		return "", false
	}
	return id, true
}

type locationReq struct {
	Lat        *float64  `json:"lat"`
	Lng        *float64  `json:"lng"`
	Seq        int64     `json:"seq"`
	RecordedAt time.Time `json:"recorded_at"`
}

type locationResp struct {
	Accepted bool       `json:"accepted"`
	Session  sessionOut `json:"session"`
}

func (s *Server) sessionLocation(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	id, ok := sessionID(w, r)
	if !ok {
		return
	}
	var req locationReq
	if !decode(w, r, &req) {
		return
	}
	pt, verr := checkPoint(req.Lat, req.Lng)
	if verr != nil {
		verr.write(w)
		return
	}
	if req.Seq < 1 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "seq harus bilangan bulat positif yang terus naik.")
		return
	}
	now := s.now()
	if req.RecordedAt.IsZero() {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "recorded_at wajib diisi.")
		return
	}
	if now.Sub(req.RecordedAt) > s.cfg.LocationMaxAge {
		writeError(w, http.StatusUnprocessableEntity, "location_stale", "Lokasi ini sudah terlalu lama dan tidak dipakai.")
		return
	}
	if req.RecordedAt.Sub(now) > 2*time.Minute {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Jam di ponsel tidak cocok dengan jam server. Periksa pengaturan tanggal dan jam.")
		return
	}
	// Second line of defense: the app already rounds, the server rounds again.
	cell := s.grid.Snap(pt)
	sess, applied, err := s.store.ApplyLocation(r.Context(), p.ID, id, cell, req.Seq, req.RecordedAt, now)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	if applied {
		s.notifier.Enqueue(sess.ID)
	}
	v, err := s.store.VendorByID(r.Context(), p.ID)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, locationResp{Accepted: applied, Session: s.toSessionOut(sess, v.Status)})
}

func (s *Server) sessionPause(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	id, ok := sessionID(w, r)
	if !ok {
		return
	}
	sess, err := s.store.Pause(r.Context(), p.ID, id, s.now())
	if err != nil && !errors.Is(err, store.ErrSessionPaused) { // pausing twice is fine
		s.sessionError(w, err)
		return
	}
	s.writeSession(w, r, http.StatusOK, sess)
}

func (s *Server) sessionResume(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	id, ok := sessionID(w, r)
	if !ok {
		return
	}
	sess, err := s.store.Resume(r.Context(), p.ID, id, s.now())
	if err != nil {
		s.sessionError(w, err)
		return
	}
	s.writeSession(w, r, http.StatusOK, sess)
}

func (s *Server) sessionMode(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	id, ok := sessionID(w, r)
	if !ok {
		return
	}
	var req modeReq
	if !decode(w, r, &req) {
		return
	}
	if verr := s.checkMode(req); verr != nil {
		verr.write(w)
		return
	}
	cur, err := s.store.SessionByID(r.Context(), p.ID, id)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	now := s.now()
	exp := session.ExpiresAt(req.Mode, cur.StartedAt, now, req.StayMinutes, s.limits)
	if !exp.After(now) {
		writeError(w, http.StatusConflict, "session_expired", "Waktu sesi berjualan ini sudah habis. Mulai sesi baru untuk berjualan lagi.")
		return
	}
	sess, err := s.store.ChangeMode(r.Context(), p.ID, id, req.Mode, exp, now)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	s.writeSession(w, r, http.StatusOK, sess)
}

func (s *Server) sessionFinish(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	id, ok := sessionID(w, r)
	if !ok {
		return
	}
	sess, err := s.store.Finish(r.Context(), p.ID, id, s.now())
	// Finishing an already ended session returns it unchanged, so the app
	// can safely retry Finish after a network error.
	if err != nil && !errors.Is(err, store.ErrSessionEnded) {
		s.sessionError(w, err)
		return
	}
	s.writeSession(w, r, http.StatusOK, sess)
}

// sessionFollowersNearby returns only a number. No names, ids or positions of
// residents ever leave this handler.
func (s *Server) sessionFollowersNearby(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	id, ok := sessionID(w, r)
	if !ok {
		return
	}
	sess, err := s.store.SessionByID(r.Context(), p.ID, id)
	if err != nil {
		s.sessionError(w, err)
		return
	}
	count := 0
	if sess.State == visibility.StateActive && sess.Cell != nil {
		followers, err := s.store.FollowersWithHome(r.Context(), p.ID)
		if err != nil {
			internalError(w)
			return
		}
		for _, f := range followers {
			if geo.Haversine(*sess.Cell, f.Home) <= float64(f.RadiusM) {
				count++
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"nearby": count, "has_location": sess.Cell != nil})
}
