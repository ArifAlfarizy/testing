package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"kakilima/api/internal/geo"
	"kakilima/api/internal/notify"
	"kakilima/api/internal/store"
	"kakilima/api/internal/visibility"
)

// mapVendorOut is what the public map shows. Cell is a grid cell center,
// never a raw position.
type mapVendorOut struct {
	Code              string     `json:"code"`
	ShopName          string     `json:"shop_name"`
	Goods             string     `json:"goods"`
	Synthetic         bool       `json:"synthetic"`
	Mode              string     `json:"mode"`
	Cell              geo.Point  `json:"cell"`
	UpdatedAt         *time.Time `json:"updated_at"`
	StayingUntil      *time.Time `json:"staying_until"`
	StayingUntilLocal *string    `json:"staying_until_local"`
	Followed          bool       `json:"followed"`
}

func (s *Server) mapVendors(w http.ResponseWriter, r *http.Request) {
	box, verr := parseBBox(r.URL.Query().Get("bbox"), s.cfg.MapMaxSpanDegrees)
	if verr != nil {
		verr.write(w)
		return
	}
	now := s.now()
	rows, err := s.store.MapCandidates(r.Context(), box, now)
	if err != nil {
		s.log.Error("map candidates", "err", err)
		internalError(w)
		return
	}
	followed := map[string]bool{}
	if p, ok := principalFrom(r.Context()); ok {
		if followed, err = s.store.FollowedVendorIDs(r.Context(), p.ID); err != nil {
			internalError(w)
			return
		}
	}
	out := make([]mapVendorOut, 0, len(rows))
	for _, m := range rows {
		c := visibility.Candidate{Status: m.Status, Visibility: m.Visibility, State: m.State, Mode: m.Mode,
			HasCell: true, ExpiresAt: m.ExpiresAt}
		if m.LastUpdateAt != nil {
			c.LastUpdateAt = *m.LastUpdateAt
		}
		if !visibility.Visible(c, visibility.Viewer{Follows: followed[m.VendorID]}, now, s.rules) {
			continue
		}
		v := mapVendorOut{
			Code: m.Code, ShopName: m.ShopName, Goods: m.Goods, Synthetic: m.Synthetic, Mode: m.Mode,
			// Re-snap on the way out as well, so nothing finer than a cell can leave.
			Cell: s.grid.Snap(m.Cell), UpdatedAt: m.LastUpdateAt, Followed: followed[m.VendorID],
		}
		if m.Mode == visibility.ModeStaying {
			until := m.ExpiresAt
			hhmm := notify.LocalClock(until)
			v.StayingUntil, v.StayingUntilLocal = &until, &hhmm
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"vendors": out, "server_time": now})
}

// publicProfileOut has no location fields at all.
type publicProfileOut struct {
	Code      string `json:"code"`
	ShopName  string `json:"shop_name"`
	Goods     string `json:"goods"`
	Synthetic bool   `json:"synthetic"`
}

func (s *Server) publicProfile(w http.ResponseWriter, r *http.Request) {
	code, ok := normalizeCode(chi.URLParam(r, "code"))
	if !ok {
		writeError(w, http.StatusNotFound, "vendor_not_found", "Pedagang dengan kode ini tidak ditemukan. Periksa lagi kodenya.")
		return
	}
	v, err := s.store.VendorByCode(r.Context(), code)
	// Pending and rejected vendors are not public, and look exactly like
	// unknown codes so their existence is not revealed.
	if errors.Is(err, store.ErrNotFound) || (err == nil && v.Status != visibility.StatusApproved) {
		writeError(w, http.StatusNotFound, "vendor_not_found", "Pedagang dengan kode ini tidak ditemukan. Periksa lagi kodenya.")
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, publicProfileOut{Code: v.Code, ShopName: v.ShopName, Goods: v.Goods, Synthetic: v.Synthetic})
}
