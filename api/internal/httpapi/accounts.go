package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"kakilima/api/internal/auth"
	"kakilima/api/internal/store"
)

type ctxKey int

const principalKey ctxKey = 1

// principal is the authenticated caller.
type principal struct {
	Kind    string // "vendor" or "resident"
	ID      string
	TokenID string
}

func principalFrom(ctx context.Context) (principal, bool) {
	p, ok := ctx.Value(principalKey).(principal)
	return p, ok
}

func bearer(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if len(h) < 8 || !strings.EqualFold(h[:7], "bearer ") {
		return "", false
	}
	tok := strings.TrimSpace(h[7:])
	return tok, tok != "" && len(tok) < 200
}

// authenticate resolves the bearer token. present is false when no token was sent.
func (s *Server) authenticate(r *http.Request) (p principal, present bool, err error) {
	tok, ok := bearer(r)
	if !ok {
		return principal{}, r.Header.Get("Authorization") != "", nil
	}
	t, err := s.store.LookupToken(r.Context(), auth.HashToken(tok), s.now())
	if err != nil {
		return principal{}, true, err
	}
	return principal{Kind: t.SubjectType, ID: t.SubjectID, TokenID: t.ID}, true, nil
}

func (s *Server) requireKind(kind string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, present, err := s.authenticate(r)
			switch {
			case err != nil && !errors.Is(err, store.ErrNotFound):
				s.log.Error("authenticate", "err", err)
				internalError(w)
			case !present:
				writeError(w, http.StatusUnauthorized, "auth_required", "Silakan masuk terlebih dahulu.")
			case err != nil:
				writeError(w, http.StatusUnauthorized, "token_invalid", "Sesi masuk Anda sudah berakhir. Silakan masuk lagi.")
			case p.Kind != kind:
				writeError(w, http.StatusForbidden, "wrong_account_type", "Akun ini tidak bisa memakai fitur ini.")
			default:
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
			}
		})
	}
}

func (s *Server) requireVendor(next http.Handler) http.Handler { return s.requireKind("vendor")(next) }
func (s *Server) requireResident(next http.Handler) http.Handler {
	return s.requireKind("resident")(next)
}

// optionalResident attaches a resident when a valid resident token is sent.
// A token that was sent but is invalid is reported, so the client can clear it.
func (s *Server) optionalResident(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, present, err := s.authenticate(r)
		switch {
		case !present:
			next.ServeHTTP(w, r)
		case err != nil && !errors.Is(err, store.ErrNotFound):
			s.log.Error("authenticate", "err", err)
			internalError(w)
		case err != nil:
			writeError(w, http.StatusUnauthorized, "token_invalid", "Sesi masuk Anda sudah berakhir. Silakan masuk lagi.")
		case p.Kind != "resident":
			next.ServeHTTP(w, r)
		default:
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
		}
	})
}

func (s *Server) issueToken(ctx context.Context, kind, id string) (string, time.Time, error) {
	tok, hash := auth.NewToken()
	exp := s.now().Add(s.cfg.TokenTTL)
	return tok, exp, s.store.CreateToken(ctx, hash, kind, id, exp)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	if err := s.store.RevokeToken(r.Context(), p.TokenID, s.now()); err != nil {
		s.log.Error("revoke token", "err", err)
		internalError(w)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// loginGuard checks and records failed attempts per account and per IP.
type loginGuard struct {
	s          *Server
	accountKey []byte
	ipKey      []byte
}

func (s *Server) newLoginGuard(r *http.Request, kind, nameKey string) loginGuard {
	return loginGuard{
		s:          s,
		accountKey: auth.HashKey("account", kind+":"+nameKey),
		ipKey:      auth.HashKey("ip", clientIP(r, s.cfg.TrustedProxyHops)),
	}
}

// locked returns how long the caller must wait, or zero.
func (g loginGuard) locked(ctx context.Context) (time.Duration, error) {
	now := g.s.now()
	since := now.Add(-g.s.cfg.LoginWindow)
	var wait time.Duration
	for _, k := range []struct {
		kind string
		key  []byte
		max  int
	}{{"account", g.accountKey, g.s.cfg.LoginMaxPerAccount}, {"ip", g.ipKey, g.s.cfg.LoginMaxPerIP}} {
		n, oldest, err := g.s.store.LoginFailures(ctx, k.kind, k.key, since)
		if err != nil {
			return 0, err
		}
		if n >= k.max {
			wait = max(wait, oldest.Add(g.s.cfg.LoginWindow).Sub(now))
		}
	}
	return wait, nil
}

func (g loginGuard) fail(ctx context.Context) error {
	now := g.s.now()
	if err := g.s.store.RecordLoginFailure(ctx, "account", g.accountKey, now); err != nil {
		return err
	}
	return g.s.store.RecordLoginFailure(ctx, "ip", g.ipKey, now)
}

func (g loginGuard) succeed(ctx context.Context) error {
	return g.s.store.ClearLoginFailures(ctx, "account", g.accountKey)
}

func writeLocked(w http.ResponseWriter, wait time.Duration) {
	minutes := int(math.Ceil(wait.Minutes()))
	minutes = max(minutes, 1)
	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	writeError(w, http.StatusTooManyRequests, "login_locked",
		"Terlalu banyak percobaan masuk yang gagal. Coba lagi dalam "+strconv.Itoa(minutes)+" menit.")
}

// login runs the shared login flow. lookup returns the stored hash and the
// subject id, or ErrNotFound.
func (s *Server) login(w http.ResponseWriter, r *http.Request, kind, nameKey, password string,
	lookup func(context.Context) (hash, id string, err error)) (token string, exp time.Time, ok bool) {
	ctx := r.Context()
	guard := s.newLoginGuard(r, kind, nameKey)
	wait, err := guard.locked(ctx)
	if err != nil {
		s.log.Error("login guard", "err", err)
		internalError(w)
		return "", time.Time{}, false
	}
	if wait > 0 {
		writeLocked(w, wait)
		return "", time.Time{}, false
	}
	hash, id, err := lookup(ctx)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.log.Error("login lookup", "err", err)
		internalError(w)
		return "", time.Time{}, false
	}
	// VerifyPassword runs a dummy comparison when hash is empty, so unknown
	// names take as long as wrong passwords.
	if !auth.VerifyPassword(hash, password) {
		if err := guard.fail(ctx); err != nil {
			s.log.Error("record login failure", "err", err)
		}
		writeError(w, http.StatusUnauthorized, "login_failed", "Nama atau kata sandi salah. Periksa lagi lalu coba masuk.")
		return "", time.Time{}, false
	}
	if err := guard.succeed(ctx); err != nil {
		s.log.Error("clear login failures", "err", err)
	}
	token, exp, err = s.issueToken(ctx, kind, id)
	if err != nil {
		s.log.Error("issue token", "err", err)
		internalError(w)
		return "", time.Time{}, false
	}
	return token, exp, true
}

// ---- vendors ----

type vendorRegisterReq struct {
	ShopName string `json:"shop_name"`
	Goods    string `json:"goods"`
	Password string `json:"password"`
}

type vendorOut struct {
	Code       string    `json:"code"`
	ShopName   string    `json:"shop_name"`
	Goods      string    `json:"goods"`
	Status     string    `json:"status"`
	Visibility string    `json:"visibility"`
	Synthetic  bool      `json:"synthetic"`
	SharePath  string    `json:"share_path"`
	CreatedAt  time.Time `json:"created_at"`
}

func toVendorOut(v store.Vendor) vendorOut {
	return vendorOut{Code: v.Code, ShopName: v.ShopName, Goods: v.Goods, Status: v.Status, Visibility: v.Visibility,
		Synthetic: v.Synthetic, SharePath: "/p/" + v.Code, CreatedAt: v.CreatedAt}
}

type vendorAuthOut struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	Vendor    vendorOut `json:"vendor"`
}

func (s *Server) vendorRegister(w http.ResponseWriter, r *http.Request) {
	var req vendorRegisterReq
	if !decode(w, r, &req) {
		return
	}
	name, verr := cleanText(req.ShopName, "Nama toko", 3, 60)
	if verr != nil {
		verr.write(w)
		return
	}
	goods, verr := cleanText(req.Goods, "Barang dagangan", 3, 120)
	if verr != nil {
		verr.write(w)
		return
	}
	if p := auth.CheckPassword(req.Password, name); p != nil {
		writeError(w, http.StatusUnprocessableEntity, p.Code, p.Message)
		return
	}
	hash, err := auth.HashPassword(req.Password, s.cfg.BcryptCost)
	if err != nil {
		internalError(w)
		return
	}
	v, err := s.store.CreateVendor(r.Context(), name, auth.NameKey(name), goods, hash, false)
	if errors.Is(err, store.ErrNameTaken) {
		writeError(w, http.StatusConflict, "name_taken", "Nama toko ini sudah dipakai. Tambahkan nama Anda atau nama daerah, misalnya \"Bakso Pak Ujang Pondok Labu\".")
		return
	}
	if err != nil {
		s.log.Error("create vendor", "err", err)
		internalError(w)
		return
	}
	tok, exp, err := s.issueToken(r.Context(), "vendor", v.ID)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusCreated, vendorAuthOut{Token: tok, ExpiresAt: exp, Vendor: toVendorOut(v)})
}

func (s *Server) vendorLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ShopName string `json:"shop_name"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.ShopName) == "" || req.Password == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Isi nama toko dan kata sandi.")
		return
	}
	key := auth.NameKey(req.ShopName)
	var v store.Vendor
	tok, exp, ok := s.login(w, r, "vendor", key, req.Password, func(ctx context.Context) (string, string, error) {
		var err error
		v, err = s.store.VendorByNameKey(ctx, key)
		return v.PasswordHash, v.ID, err
	})
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, vendorAuthOut{Token: tok, ExpiresAt: exp, Vendor: toVendorOut(v)})
}

// ---- residents ----

type residentOut struct {
	Nickname  string    `json:"nickname"`
	CreatedAt time.Time `json:"created_at"`
}

type residentAuthOut struct {
	Token     string      `json:"token"`
	ExpiresAt time.Time   `json:"expires_at"`
	Resident  residentOut `json:"resident"`
}

func (s *Server) residentRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nickname string `json:"nickname"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	nick, verr := cleanText(req.Nickname, "Nama panggilan", 3, 30)
	if verr != nil {
		verr.write(w)
		return
	}
	if p := auth.CheckPassword(req.Password, nick); p != nil {
		writeError(w, http.StatusUnprocessableEntity, p.Code, p.Message)
		return
	}
	hash, err := auth.HashPassword(req.Password, s.cfg.BcryptCost)
	if err != nil {
		internalError(w)
		return
	}
	res, err := s.store.CreateResident(r.Context(), nick, auth.NameKey(nick), hash, false)
	if errors.Is(err, store.ErrNameTaken) {
		writeError(w, http.StatusConflict, "name_taken", "Nama panggilan ini sudah dipakai. Coba tambahkan angka atau nama lain.")
		return
	}
	if err != nil {
		s.log.Error("create resident", "err", err)
		internalError(w)
		return
	}
	tok, exp, err := s.issueToken(r.Context(), "resident", res.ID)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusCreated, residentAuthOut{Token: tok, ExpiresAt: exp, Resident: residentOut{Nickname: res.Nickname, CreatedAt: res.CreatedAt}})
}

func (s *Server) residentLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nickname string `json:"nickname"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Nickname) == "" || req.Password == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "Isi nama panggilan dan kata sandi.")
		return
	}
	key := auth.NameKey(req.Nickname)
	var res store.Resident
	tok, exp, ok := s.login(w, r, "resident", key, req.Password, func(ctx context.Context) (string, string, error) {
		var err error
		res, err = s.store.ResidentByNameKey(ctx, key)
		return res.PasswordHash, res.ID, err
	})
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, residentAuthOut{Token: tok, ExpiresAt: exp, Resident: residentOut{Nickname: res.Nickname, CreatedAt: res.CreatedAt}})
}

func (s *Server) residentMe(w http.ResponseWriter, r *http.Request) {
	p, _ := principalFrom(r.Context())
	res, err := s.store.ResidentByID(r.Context(), p.ID)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, residentOut{Nickname: res.Nickname, CreatedAt: res.CreatedAt})
}
