// Package httpapi exposes the REST API under /api/v1.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"kakilima/api/internal/config"
	"kakilima/api/internal/geo"
	"kakilima/api/internal/notify"
	"kakilima/api/internal/session"
	"kakilima/api/internal/store"
	"kakilima/api/internal/visibility"
)

// Notifier receives sessions whose position changed.
type Notifier interface {
	Enqueue(sessionID string)
	SendOne(ctx context.Context, sub store.PushSubscription, body []byte) bool
}

// Server holds dependencies for the handlers.
type Server struct {
	cfg      *config.Config
	store    *store.Store
	log      *slog.Logger
	now      func() time.Time
	grid     geo.Grid
	notifier Notifier
	limits   session.Limits
	rules    visibility.Rules
}

// New builds a Server. now is injectable so tests can move time.
func New(cfg *config.Config, st *store.Store, log *slog.Logger, now func() time.Time, n Notifier) *Server {
	return &Server{
		cfg:      cfg,
		store:    st,
		log:      log,
		now:      func() time.Time { return now().UTC() },
		grid:     geo.Grid{CellMeters: cfg.GridCellMeters},
		notifier: n,
		limits:   SessionLimits(cfg),
		rules:    visibility.Rules{RoamingStaleHide: cfg.RoamingStaleHide},
	}
}

// SessionLimits derives session limits from config.
func SessionLimits(cfg *config.Config) session.Limits {
	return session.Limits{MaxDuration: cfg.SessionMaxDuration, StaleExpire: cfg.RoamingStaleExpire, StayingSteps: cfg.StayingOptions}
}

// NotifySettings derives notifier settings from config.
func NotifySettings(cfg *config.Config) notify.Settings {
	return notify.Settings{TTL: cfg.NotifyTTL, DailyLimit: cfg.NotifyDailyLimit}
}

// Handler returns the full HTTP handler.
func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(requestLog(s.log), securityHeaders, cors(s.cfg.CORSAllowedOrigins), limitBody(s.cfg.MaxBodyBytes))

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "Alamat ini tidak ada.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Metode ini tidak didukung untuk alamat ini.")
	})

	r.Get("/healthz", s.healthz)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/config", s.publicConfig)
		r.With(s.optionalResident).Get("/map/vendors", s.mapVendors)
		r.Get("/vendors/{code}", s.publicProfile)

		r.Post("/vendor/register", s.vendorRegister)
		r.Post("/vendor/login", s.vendorLogin)
		r.Group(func(r chi.Router) {
			r.Use(s.requireVendor)
			r.Post("/vendor/logout", s.logout)
			r.Get("/vendor/me", s.vendorMe)
			r.Put("/vendor/me/visibility", s.vendorSetVisibility)
			r.Post("/vendor/sessions", s.sessionStart)
			r.Get("/vendor/sessions/current", s.sessionCurrent)
			r.Post("/vendor/sessions/{id}/location", s.sessionLocation)
			r.Post("/vendor/sessions/{id}/pause", s.sessionPause)
			r.Post("/vendor/sessions/{id}/resume", s.sessionResume)
			r.Put("/vendor/sessions/{id}/mode", s.sessionMode)
			r.Post("/vendor/sessions/{id}/finish", s.sessionFinish)
			r.Get("/vendor/sessions/{id}/followers-nearby", s.sessionFollowersNearby)
		})

		r.Post("/resident/register", s.residentRegister)
		r.Post("/resident/login", s.residentLogin)
		r.Group(func(r chi.Router) {
			r.Use(s.requireResident)
			r.Post("/resident/logout", s.logout)
			r.Get("/me", s.residentMe)
			r.Get("/me/follows", s.followList)
			r.Put("/me/follows/{code}", s.follow)
			r.Delete("/me/follows/{code}", s.unfollow)
			r.Put("/me/follows/{code}/mute", s.mute)
			r.Get("/me/home-area", s.homeGet)
			r.Put("/me/home-area", s.homePut)
			r.Get("/me/quiet-hours", s.quietGet)
			r.Put("/me/quiet-hours", s.quietPut)
			r.Delete("/me/quiet-hours", s.quietDelete)
			r.Post("/me/push-subscriptions", s.pushSubscribe)
			r.Delete("/me/push-subscriptions", s.pushUnsubscribe)
		})

		if s.cfg.EnableTestEndpoints {
			s.mountTestRoutes(r)
		}
	})
	return r
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "starting", "db": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "db": "ok"})
}

func (s *Server) publicConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"grid_cell_m":              s.cfg.GridCellMeters,
		"home_radius_options_m":    s.cfg.HomeRadiusOptions,
		"home_radius_default_m":    s.cfg.HomeRadiusDefault,
		"roaming_interval_min_sec": int(s.cfg.RoamingIntervalMin.Seconds()),
		"roaming_interval_max_sec": int(s.cfg.RoamingIntervalMax.Seconds()),
		"staying_options_min":      s.cfg.StayingOptions,
		"location_max_age_sec":     int(s.cfg.LocationMaxAge.Seconds()),
		"notify_daily_limit":       s.cfg.NotifyDailyLimit,
		"vapid_public_key":         s.cfg.VAPIDPublicKey,
		"timezone":                 "Asia/Jakarta",
	})
}
