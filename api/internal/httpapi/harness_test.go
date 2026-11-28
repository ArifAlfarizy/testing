package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"kakilima/api/internal/admin"
	"kakilima/api/internal/cleanup"
	"kakilima/api/internal/config"
	"kakilima/api/internal/httpapi"
	"kakilima/api/internal/notify"
	"kakilima/api/internal/store"
	"kakilima/api/internal/testutil"
)

// Jakarta 10:00 WIB on a weekday, outside typical quiet hours.
var startTime = time.Date(2026, 11, 27, 3, 0, 0, 0, time.UTC)

// Pondok Labu reference point used by tests.
const homeLat, homeLng = -6.3080, 106.7960

type harness struct {
	t        *testing.T
	cfg      *config.Config
	store    *store.Store
	clock    *testutil.Clock
	logs     *testutil.LogBuffer
	push     *testutil.FakePush
	notifier *notify.Dispatcher
	cleaner  *cleanup.Cleaner
	admin    *admin.Admin
	srv      *httptest.Server
}

func newHarness(t *testing.T, overrides map[string]string) *harness {
	t.Helper()
	pool := testutil.NewDB(t)
	h := &harness{t: t, cfg: testutil.Config(t, overrides), store: store.New(pool), clock: testutil.NewClock(startTime),
		logs: &testutil.LogBuffer{}, push: testutil.NewFakePush(t)}
	log := h.logs.Logger()
	sender := &notify.WebPushSender{PublicKey: h.cfg.VAPIDPublicKey, PrivateKey: h.cfg.VAPIDPrivateKey,
		Subject: h.cfg.VAPIDSubject, Client: h.push.Server.Client()}
	h.notifier = notify.NewDispatcher(h.store, sender, httpapi.NotifySettings(h.cfg), log, h.clock.Now)
	h.notifier.Start()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = h.notifier.Stop(ctx)
	})
	h.cleaner = &cleanup.Cleaner{Store: h.store, Limits: httpapi.SessionLimits(h.cfg), Log: log, Now: h.clock.Now}
	h.admin = &admin.Admin{Store: h.store, BcryptCost: 4, Now: h.clock.Now}
	h.srv = httptest.NewServer(httpapi.New(h.cfg, h.store, log, h.clock.Now, h.notifier).Handler())
	t.Cleanup(h.srv.Close)
	return h
}

type resp struct {
	Status int
	Body   map[string]any
	Raw    string
	Header http.Header
}

func (r resp) errCode() string {
	e, _ := r.Body["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

// do sends a JSON request. body may be nil, a string (sent raw) or any value.
func (h *harness) do(method, path, token string, body any, headers ...string) resp {
	h.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = bytes.NewBufferString(b)
	default:
		raw, _ := json.Marshal(b)
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, h.srv.URL+path, rd)
	if err != nil {
		h.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := h.srv.Client().Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := resp{Status: res.StatusCode, Raw: string(raw), Header: res.Header}
	_ = json.Unmarshal(raw, &out.Body)
	return out
}

func (h *harness) must(r resp, status int) resp {
	h.t.Helper()
	if r.Status != status {
		h.t.Fatalf("status %d, want %d: %s", r.Status, status, r.Raw)
	}
	return r
}

type vendorAcct struct {
	token, code, name, password string
}

func (h *harness) registerVendor(name string) vendorAcct {
	h.t.Helper()
	pw := "gerobak-biru-77"
	r := h.must(h.do("POST", "/api/v1/vendor/register", "", map[string]string{
		"shop_name": name, "goods": "Bakso dan mi ayam", "password": pw}), 201)
	v := r.Body["vendor"].(map[string]any)
	return vendorAcct{token: r.Body["token"].(string), code: v["code"].(string), name: name, password: pw}
}

func (h *harness) approve(code string) {
	h.t.Helper()
	if _, err := h.admin.Approve(context.Background(), code); err != nil {
		h.t.Fatal(err)
	}
}

type residentAcct struct {
	token, nickname, password string
}

func (h *harness) registerResident(nick string) residentAcct {
	h.t.Helper()
	pw := "kunyit-kuning-42"
	r := h.must(h.do("POST", "/api/v1/resident/register", "", map[string]string{"nickname": nick, "password": pw}), 201)
	return residentAcct{token: r.Body["token"].(string), nickname: nick, password: pw}
}

// subscribe registers a fake browser subscription for a resident.
func (h *harness) subscribe(res residentAcct) testutil.Subscription {
	h.t.Helper()
	sub := h.push.NewSubscription(h.t)
	h.must(h.do("POST", "/api/v1/me/push-subscriptions", res.token, sub), 201)
	return sub
}

func (h *harness) setHome(res residentAcct, lat, lng float64, radius int) {
	h.t.Helper()
	h.must(h.do("PUT", "/api/v1/me/home-area", res.token, map[string]any{"lat": lat, "lng": lng, "radius_m": radius}), 200)
}

func (h *harness) follow(res residentAcct, code string) {
	h.t.Helper()
	r := h.do("PUT", "/api/v1/me/follows/"+code, res.token, nil)
	if r.Status != 201 && r.Status != 200 {
		h.t.Fatalf("follow: %d %s", r.Status, r.Raw)
	}
}

func (h *harness) startSession(v vendorAcct, mode string, stay int) string {
	h.t.Helper()
	body := map[string]any{"mode": mode}
	if stay > 0 {
		body["stay_minutes"] = stay
	}
	r := h.must(h.do("POST", "/api/v1/vendor/sessions", v.token, body), 201)
	return r.Body["session"].(map[string]any)["id"].(string)
}

// sendLocation posts a location with the next sequence number for the session.
func (h *harness) sendLocation(v vendorAcct, sessionID string, seq int64, lat, lng float64) resp {
	h.t.Helper()
	return h.do("POST", "/api/v1/vendor/sessions/"+sessionID+"/location", v.token, map[string]any{
		"lat": lat, "lng": lng, "seq": seq, "recorded_at": h.clock.Now().Format(time.RFC3339Nano)})
}

func (h *harness) mapVendors(token string) []map[string]any {
	h.t.Helper()
	r := h.must(h.do("GET", "/api/v1/map/vendors?bbox=106.75,-6.35,106.85,-6.25", token, nil), 200)
	list, _ := r.Body["vendors"].([]any)
	out := make([]map[string]any, 0, len(list))
	for _, v := range list {
		out = append(out, v.(map[string]any))
	}
	return out
}

func codesOf(list []map[string]any) map[string]bool {
	m := map[string]bool{}
	for _, v := range list {
		m[v["code"].(string)] = true
	}
	return m
}

// waitPush waits for the notifier to finish all queued work.
func (h *harness) waitPush() {
	h.t.Helper()
	done := make(chan struct{})
	go func() { h.notifier.WaitIdle(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		h.t.Fatal("notifier did not become idle")
	}
}
