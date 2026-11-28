package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"kakilima/api/internal/db"
	"kakilima/api/internal/testutil"
	"kakilima/api/migrations"
)

func TestMigrationsAreIdempotent(t *testing.T) {
	pool := testutil.NewDB(t) // already migrated once
	for range 2 {
		applied, err := db.Migrate(context.Background(), pool, migrations.FS)
		if err != nil {
			t.Fatal(err)
		}
		if len(applied) != 0 {
			t.Fatalf("re-running migrations applied %v", applied)
		}
	}
}

func TestHealthz(t *testing.T) {
	h := newHarness(t, nil)
	r := h.must(h.do("GET", "/healthz", "", nil), 200)
	if r.Body["status"] != "ok" || r.Body["db"] != "ok" {
		t.Fatalf("unexpected body %s", r.Raw)
	}
}

func TestVendorRegisterLoginAndProfile(t *testing.T) {
	h := newHarness(t, nil)
	v := h.registerVendor("Bakso Pak Ujang")
	me := h.must(h.do("GET", "/api/v1/vendor/me", v.token, nil), 200)
	if me.Body["status"] != "pending" || me.Body["visibility"] != "followers" {
		t.Fatalf("new vendor must be pending and followers-only: %s", me.Raw)
	}
	if me.Body["share_path"] != "/p/"+v.code {
		t.Fatalf("share path: %s", me.Raw)
	}
	// Login is case and space insensitive on the shop name.
	r := h.must(h.do("POST", "/api/v1/vendor/login", "", map[string]string{"shop_name": "  bakso PAK  ujang ", "password": v.password}), 200)
	if r.Body["token"] == "" || r.Body["token"] == v.token {
		t.Fatal("login must issue a new token")
	}
	// Duplicate names are rejected with a helpful message.
	dup := h.do("POST", "/api/v1/vendor/register", "", map[string]string{"shop_name": "BAKSO PAK UJANG", "goods": "Bakso", "password": "gerobak-biru-77"})
	if dup.Status != 409 || dup.errCode() != "name_taken" {
		t.Fatalf("duplicate: %d %s", dup.Status, dup.Raw)
	}
}

func TestPasswordRulesExplainTheProblem(t *testing.T) {
	h := newHarness(t, nil)
	cases := map[string]string{"abc": "password_too_short", "123456": "password_too_common", "Rina Sari": "password_matches_name"}
	for pw, code := range cases {
		r := h.do("POST", "/api/v1/resident/register", "", map[string]string{"nickname": "Rina Sari", "password": pw})
		if r.Status != 422 || r.errCode() != code {
			t.Errorf("password %q: %d %s", pw, r.Status, r.Raw)
		}
		msg := r.Body["error"].(map[string]any)["message"].(string)
		if msg == "" || strings.Contains(msg, pw) && len(pw) > 3 {
			t.Errorf("message must explain without echoing the password: %q", msg)
		}
	}
}

func TestValidationErrors(t *testing.T) {
	h := newHarness(t, nil)
	cases := []struct {
		body any
		code string
	}{
		{map[string]string{"shop_name": "ab", "goods": "Bakso", "password": "gerobak-biru-77"}, "validation_failed"},
		{map[string]string{"shop_name": "Toko <b>", "goods": "Bakso", "password": "gerobak-biru-77"}, "validation_failed"},
		{map[string]any{"shop_name": "Toko Baru", "goods": "Bakso", "password": "gerobak-biru-77", "is_admin": true}, "unknown_field"},
		{`{"shop_name": "Toko"`, "invalid_json"},
		{`{"shop_name":"Toko Baru","goods":"Bakso","password":"gerobak-biru-77"} {}`, "invalid_json"},
	}
	for i, c := range cases {
		r := h.do("POST", "/api/v1/vendor/register", "", c.body)
		if r.errCode() != c.code || r.Status < 400 || r.Status >= 500 {
			t.Errorf("case %d: %d %s", i, r.Status, r.Raw)
		}
	}
	wrongType := h.do("POST", "/api/v1/vendor/register", "", "shop_name=x", "Content-Type", "text/plain")
	if wrongType.Status != http.StatusUnsupportedMediaType {
		t.Errorf("content type: %d", wrongType.Status)
	}
}

func TestLoginLockoutPerAccount(t *testing.T) {
	h := newHarness(t, map[string]string{"LOGIN_MAX_PER_ACCOUNT": "3", "LOGIN_LOCK_MINUTES": "15"})
	res := h.registerResident("Rina")
	for i := range 3 {
		r := h.do("POST", "/api/v1/resident/login", "", map[string]string{"nickname": "Rina", "password": "salah-" + string(rune('a'+i)) + "xyz"})
		if r.Status != 401 || r.errCode() != "login_failed" {
			t.Fatalf("attempt %d: %d %s", i, r.Status, r.Raw)
		}
	}
	// Even the correct password is refused while locked.
	r := h.do("POST", "/api/v1/resident/login", "", map[string]string{"nickname": "Rina", "password": res.password})
	if r.Status != 429 || r.errCode() != "login_locked" || r.Header.Get("Retry-After") == "" {
		t.Fatalf("locked: %d %s", r.Status, r.Raw)
	}
	h.clock.Advance(16 * time.Minute)
	h.must(h.do("POST", "/api/v1/resident/login", "", map[string]string{"nickname": "Rina", "password": res.password}), 200)
}

func TestLoginLockoutPerIP(t *testing.T) {
	h := newHarness(t, map[string]string{"LOGIN_MAX_PER_ACCOUNT": "100", "LOGIN_MAX_PER_IP": "4"})
	h.registerResident("Andi")
	for i := range 4 {
		h.do("POST", "/api/v1/resident/login", "", map[string]string{"nickname": "tidak-ada-" + string(rune('a'+i)), "password": "apa saja 1"})
	}
	// A different account from the same IP is now locked too.
	r := h.do("POST", "/api/v1/resident/login", "", map[string]string{"nickname": "Andi", "password": "kunyit-kuning-42"})
	if r.Status != 429 {
		t.Fatalf("ip lock: %d %s", r.Status, r.Raw)
	}
}

func TestUnknownAccountLooksLikeWrongPassword(t *testing.T) {
	h := newHarness(t, nil)
	h.registerResident("Sari")
	a := h.do("POST", "/api/v1/resident/login", "", map[string]string{"nickname": "Sari", "password": "salah-sekali-9"})
	b := h.do("POST", "/api/v1/resident/login", "", map[string]string{"nickname": "Bukan Siapa", "password": "salah-sekali-9"})
	if a.Status != b.Status || a.Raw != b.Raw {
		t.Fatalf("responses differ: %s vs %s", a.Raw, b.Raw)
	}
}

func TestRevokedAndWrongTokens(t *testing.T) {
	h := newHarness(t, nil)
	res := h.registerResident("Budi")
	h.must(h.do("GET", "/api/v1/me", res.token, nil), 200)
	h.must(h.do("POST", "/api/v1/resident/logout", res.token, nil), 204)
	r := h.do("GET", "/api/v1/me", res.token, nil)
	if r.Status != 401 || r.errCode() != "token_invalid" {
		t.Fatalf("revoked token: %d %s", r.Status, r.Raw)
	}
	if r := h.do("GET", "/api/v1/me", "", nil); r.Status != 401 || r.errCode() != "auth_required" {
		t.Fatalf("no token: %d %s", r.Status, r.Raw)
	}
	// A vendor token cannot be used as a resident token.
	v := h.registerVendor("Sate Bu Tini")
	if r := h.do("GET", "/api/v1/me", v.token, nil); r.Status != 403 {
		t.Fatalf("vendor token on resident route: %d", r.Status)
	}
	// An admin password reset signs out every token.
	res2 := h.registerResident("Dewi")
	if _, _, err := h.admin.ResetResidentPassword(context.Background(), "dewi"); err != nil {
		t.Fatal(err)
	}
	if r := h.do("GET", "/api/v1/me", res2.token, nil); r.Status != 401 {
		t.Fatalf("token after reset: %d", r.Status)
	}
	// Tokens expire.
	res3 := h.registerResident("Eka")
	h.clock.Advance(h.cfg.TokenTTL + time.Minute)
	if r := h.do("GET", "/api/v1/me", res3.token, nil); r.Status != 401 {
		t.Fatalf("expired token: %d", r.Status)
	}
}

func TestPasswordsAndTokensNeverInResponsesOrLogs(t *testing.T) {
	h := newHarness(t, nil)
	v := h.registerVendor("Roti Pak Joko")
	res := h.registerResident("Wulan")
	login := h.must(h.do("POST", "/api/v1/vendor/login", "", map[string]string{"shop_name": v.name, "password": v.password}), 200)
	h.do("POST", "/api/v1/resident/login", "", map[string]string{"nickname": res.nickname, "password": "tebakan-salah-1"})
	bodies := []string{
		h.do("GET", "/api/v1/vendor/me", v.token, nil).Raw,
		h.do("GET", "/api/v1/me", res.token, nil).Raw,
		login.Raw,
	}
	for _, b := range bodies {
		if n, ok := testutil.Contains(b, v.password, res.password, "$2a$", "password_hash"); ok {
			t.Fatalf("response leaks %q: %s", n, b)
		}
	}
	logs := h.logs.String()
	if n, ok := testutil.Contains(logs, v.password, res.password, "tebakan-salah-1", v.token, res.token, login.Body["token"].(string)); ok {
		t.Fatalf("logs contain secret %q", n)
	}
	if !strings.Contains(logs, `"route":"/api/v1/vendor/login"`) {
		t.Fatal("expected structured request logs")
	}
}

func TestCORSAllowsOnlyListedOrigins(t *testing.T) {
	h := newHarness(t, nil)
	ok := h.do("OPTIONS", "/api/v1/config", "", nil, "Origin", "http://localhost:5174", "Access-Control-Request-Method", "GET")
	if ok.Status != 204 || ok.Header.Get("Access-Control-Allow-Origin") != "http://localhost:5174" {
		t.Fatalf("allowed origin: %d %v", ok.Status, ok.Header)
	}
	bad := h.do("OPTIONS", "/api/v1/config", "", nil, "Origin", "https://evil.example", "Access-Control-Request-Method", "GET")
	if bad.Status != 403 || bad.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("other origin: %d %v", bad.Status, bad.Header)
	}
	get := h.do("GET", "/api/v1/config", "", nil, "Origin", "https://evil.example")
	if get.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("must not echo unlisted origin")
	}
}

func TestBodySizeLimit(t *testing.T) {
	h := newHarness(t, map[string]string{"MAX_BODY_BYTES": "1024"})
	big := `{"nickname":"` + strings.Repeat("a", 4000) + `","password":"x"}`
	r := h.do("POST", "/api/v1/resident/register", "", big)
	if r.Status != 413 || r.errCode() != "body_too_large" {
		t.Fatalf("big body: %d %s", r.Status, r.Raw)
	}
}

func TestUniformErrorFormatOnUnknownRoute(t *testing.T) {
	h := newHarness(t, nil)
	r := h.do("GET", "/api/v1/tidak-ada", "", nil)
	if r.Status != 404 || r.errCode() != "not_found" {
		t.Fatalf("%d %s", r.Status, r.Raw)
	}
}
