package httpapi_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"kakilima/api/internal/auth"
)

const testToken = "test-token-0123456789"

func TestTestEndpointsAreOffByDefault(t *testing.T) {
	h := newHarness(t, map[string]string{"ENABLE_TEST_ENDPOINTS": "false"})
	for _, path := range []string{"/api/v1/test/push-probes", "/api/v1/test/sim/vendors/DMBKS2/position"} {
		r := h.do("POST", path, "", map[string]any{}, "X-Test-Token", testToken)
		if r.Status != 404 {
			t.Fatalf("%s should not exist: %d", path, r.Status)
		}
	}
}

func TestSimulatorMovesOnlySyntheticVendorsAndTriggersPush(t *testing.T) {
	h := newHarness(t, nil)
	hash, _ := auth.HashPassword("gerobak-biru-77", 4)
	if _, err := h.store.UpsertSyntheticVendor(context.Background(), "DMBKS2", "Bakso Demo Mang Ujang", "Bakso urat", hash, "approved", "followers"); err != nil {
		t.Fatal(err)
	}
	realVendor := h.registerVendor("Bakso Asli")
	h.approve(realVendor.code)

	body := map[string]float64{"lat": near().Lat, "lng": near().Lng}
	if r := h.do("POST", "/api/v1/test/sim/vendors/DMBKS2/position", "", body); r.Status != 401 {
		t.Fatalf("missing token: %d", r.Status)
	}
	if r := h.do("POST", "/api/v1/test/sim/vendors/DMBKS2/position", "", body, "X-Test-Token", "wrong-token-000000000"); r.Status != 401 {
		t.Fatalf("wrong token: %d", r.Status)
	}
	if r := h.do("POST", "/api/v1/test/sim/vendors/"+realVendor.code+"/position", "", body, "X-Test-Token", testToken); r.Status != 404 {
		t.Fatalf("simulator moved a real vendor: %d", r.Status)
	}

	res := h.registerResident("Rina")
	h.follow(res, "DMBKS2")
	h.setHome(res, home.Lat, home.Lng, 500)
	sub := h.subscribe(res)

	far := map[string]float64{"lat": far().Lat, "lng": far().Lng}
	h.must(h.do("POST", "/api/v1/test/sim/vendors/DMBKS2/position", "", far, "X-Test-Token", testToken), 200)
	h.must(h.do("POST", "/api/v1/test/sim/vendors/DMBKS2/position", "", body, "X-Test-Token", testToken), 200)
	h.waitPush()
	if n := len(h.push.MessagesFor(sub.Endpoint)); n != 1 {
		t.Fatalf("pushes: %d", n)
	}
	list := h.mapVendors(res.token)
	if len(list) != 1 || list[0]["synthetic"] != true {
		t.Fatalf("synthetic vendor must be flagged on the map: %v", list)
	}
	h.must(h.do("POST", "/api/v1/test/sim/vendors/DMBKS2/finish", "", nil, "X-Test-Token", testToken), 200)
	if len(h.mapVendors(res.token)) != 0 {
		t.Fatal("simulated vendor still on map after finish")
	}
}

func TestPushProbeRoundTrip(t *testing.T) {
	h := newHarness(t, nil)
	res := h.registerResident("Penguji iPhone")
	if r := h.do("POST", "/api/v1/test/push-probes", "", map[string]string{"nickname": res.nickname, "label": "iphone"}, "X-Test-Token", testToken); r.errCode() != "no_subscription" {
		t.Fatalf("probe without subscription: %s", r.Raw)
	}
	sub := h.subscribe(res)
	r := h.must(h.do("POST", "/api/v1/test/push-probes", "", map[string]string{"nickname": res.nickname, "label": "iphone-homescreen"}, "X-Test-Token", testToken), 201)
	if r.Body["accepted"] != float64(1) {
		t.Fatalf("probe: %s", r.Raw)
	}
	msgs := h.push.MessagesFor(sub.Endpoint)
	if len(msgs) != 1 || msgs[0].Payload["type"] != "probe" {
		t.Fatalf("probe payload: %v", msgs)
	}
	receipt, _ := msgs[0].Payload["receipt_url"].(string)
	if !strings.HasPrefix(receipt, h.srv.URL+"/api/v1/test/push-probes/") {
		t.Fatalf("receipt url: %q", receipt)
	}
	path := strings.TrimPrefix(receipt, h.srv.URL)
	h.clock.Advance(1500 * time.Millisecond)
	// The service worker posts without the operator token.
	h.must(h.do("POST", path, "", map[string]any{"client_received_at": h.clock.Now()}), 204)
	if r := h.do("POST", path, "", map[string]any{}); r.Status != 404 {
		t.Fatalf("second receipt: %d", r.Status)
	}
	list := h.must(h.do("GET", "/api/v1/test/push-probes", "", nil, "X-Test-Token", testToken), 200)
	p := list.Body["probes"].([]any)[0].(map[string]any)
	if p["delay_ms"] != float64(1500) || p["label"] != "iphone-homescreen" || p["send_result"] != "sent" {
		t.Fatalf("probe list: %s", list.Raw)
	}
	if r := h.do("POST", "/api/v1/test/push-probes/not-a-uuid/receipt", "", map[string]any{}); r.Status != 404 {
		t.Fatalf("bad id: %d", r.Status)
	}
}

func TestTimestampsAreUTC(t *testing.T) {
	h := newHarness(t, nil)
	v := h.registerVendor("Mie Ayam Pak Kumis")
	r := h.must(h.do("POST", "/api/v1/vendor/sessions", v.token, map[string]any{"mode": "roaming"}), 201)
	s := r.Body["session"].(map[string]any)
	for _, k := range []string{"started_at", "expires_at", "last_update_at"} {
		if v, _ := s[k].(string); !strings.HasSuffix(v, "Z") {
			t.Errorf("%s = %q, want UTC", k, v)
		}
	}
}
