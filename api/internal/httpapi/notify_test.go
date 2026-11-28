package httpapi_test

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"kakilima/api/internal/demo"
	"kakilima/api/internal/geo"
)

var home = geo.Point{Lat: homeLat, Lng: homeLng}

// near and far are positions relative to the test home.
func near() geo.Point { return demo.Offset(home, 150, 100) }
func far() geo.Point  { return demo.Offset(home, 1500, 900) }

type scenario struct {
	h      *harness
	vendor vendorAcct
	res    residentAcct
	sub    string
	sid    string
	seq    int64
}

// newScenario: approved followers-only vendor, one follower with a home area
// and a push subscription, and a started roaming session.
func newScenario(t *testing.T, overrides map[string]string) *scenario {
	h := newHarness(t, overrides)
	v := h.registerVendor("Bakso Mang Ujang")
	h.approve(v.code)
	res := h.registerResident("Rina")
	h.follow(res, v.code)
	h.setHome(res, home.Lat, home.Lng, 500)
	sub := h.subscribe(res)
	return &scenario{h: h, vendor: v, res: res, sub: sub.Endpoint, sid: h.startSession(v, "roaming", 0)}
}

func (s *scenario) moveTo(p geo.Point) resp {
	s.h.t.Helper()
	s.seq++
	r := s.h.sendLocation(s.vendor, s.sid, s.seq, p.Lat, p.Lng)
	s.h.waitPush()
	return r
}

func (s *scenario) pushes() int { return len(s.h.push.MessagesFor(s.sub)) }

func TestEndToEndNotificationIsSentOnceWithoutCoordinates(t *testing.T) {
	s := newScenario(t, nil)
	h := s.h
	h.must(s.moveTo(far()), 200)
	if s.pushes() != 0 {
		t.Fatal("push sent while far away")
	}
	h.must(s.moveTo(near()), 200)
	msgs := h.push.MessagesFor(s.sub)
	if len(msgs) != 1 {
		t.Fatalf("pushes after approaching: %d", len(msgs))
	}
	m := msgs[0]
	if m.Payload["title"] != "Bakso Mang Ujang ada di dekat rumah" || m.Payload["vendor_code"] != s.vendor.code ||
		m.Payload["url"] != "/?v="+s.vendor.code {
		t.Fatalf("payload: %s", m.Raw)
	}
	body, _ := m.Payload["body"].(string)
	if !strings.Contains(body, "sekitar") && !strings.Contains(body, "sangat dekat") {
		t.Fatalf("body should give a rough distance: %q", body)
	}
	if regexp.MustCompile(`-?\d+\.\d{3,}`).MatchString(m.Raw) || strings.Contains(m.Raw, "lat") {
		t.Fatalf("payload contains coordinates: %s", m.Raw)
	}
	if m.TTL != "300" {
		t.Fatalf("TTL header %q, want short TTL 300", m.TTL)
	}
	if !strings.HasPrefix(m.Authorization, "vapid t=") {
		t.Fatalf("missing VAPID auth: %q", m.Authorization)
	}

	// Moving around nearby does not send a second notification this session.
	h.must(s.moveTo(demo.Offset(home, -100, 50)), 200)
	h.must(s.moveTo(near()), 200)
	if s.pushes() != 1 {
		t.Fatalf("duplicate push: %d", s.pushes())
	}
	if n, _ := h.store.NotificationCount(context.Background(), mustResidentID(h, "Rina"), s.sid, "sent"); n != 1 {
		t.Fatalf("notification_log sent rows: %d", n)
	}

	// Finish: gone from the map and detailed positions deleted.
	if !codesOf(h.mapVendors(s.res.token))[s.vendor.code] {
		t.Fatal("vendor should be on the follower's map before finishing")
	}
	h.must(h.do("POST", "/api/v1/vendor/sessions/"+s.sid+"/finish", s.vendor.token, nil), 200)
	if codesOf(h.mapVendors(s.res.token))[s.vendor.code] {
		t.Fatal("finished vendor still on map")
	}
	if n, _ := h.store.CountPositions(context.Background(), s.sid); n != 0 {
		t.Fatalf("positions after finish: %d", n)
	}

	// A new session the same day notifies again (once per follower per session).
	s.sid = h.startSession(s.vendor, "roaming", 0)
	s.seq = 0
	h.must(s.moveTo(near()), 200)
	if s.pushes() != 2 {
		t.Fatalf("new session should notify again, pushes=%d", s.pushes())
	}
}

func TestNoNotificationWhenMuted(t *testing.T) {
	s := newScenario(t, nil)
	s.h.must(s.h.do("PUT", "/api/v1/me/follows/"+s.vendor.code+"/mute", s.res.token, map[string]bool{"muted": true}), 200)
	s.h.must(s.moveTo(near()), 200)
	if s.pushes() != 0 {
		t.Fatal("muted vendor notified")
	}
	// Unmuting lets the next update through.
	s.h.must(s.h.do("PUT", "/api/v1/me/follows/"+s.vendor.code+"/mute", s.res.token, map[string]bool{"muted": false}), 200)
	s.h.must(s.moveTo(near()), 200)
	if s.pushes() != 1 {
		t.Fatalf("after unmute: %d", s.pushes())
	}
}

func TestNoNotificationDuringQuietHours(t *testing.T) {
	s := newScenario(t, nil) // test clock is 10:00 WIB
	s.h.must(s.h.do("PUT", "/api/v1/me/quiet-hours", s.res.token, map[string]string{"start": "09:30", "end": "11:00"}), 200)
	s.h.must(s.moveTo(near()), 200)
	if s.pushes() != 0 {
		t.Fatal("notified during quiet hours")
	}
	// A window across midnight that does not cover 10:00 lets it through.
	s.h.must(s.h.do("PUT", "/api/v1/me/quiet-hours", s.res.token, map[string]string{"start": "21:00", "end": "06:00"}), 200)
	s.h.must(s.moveTo(near()), 200)
	if s.pushes() != 1 {
		t.Fatalf("outside quiet hours: %d", s.pushes())
	}
}

func TestQuietHoursAcrossMidnightAtNight(t *testing.T) {
	s := newScenario(t, nil)
	s.h.clock.Set(time.Date(2026, 11, 27, 16, 30, 0, 0, time.UTC)) // 23:30 WIB
	// The session was started at 10:00 WIB; start a fresh one at night.
	s.h.must(s.h.do("POST", "/api/v1/vendor/sessions/"+s.sid+"/finish", s.vendor.token, nil), 200)
	s.sid, s.seq = s.h.startSession(s.vendor, "roaming", 0), 0
	s.h.must(s.h.do("PUT", "/api/v1/me/quiet-hours", s.res.token, map[string]string{"start": "21:00", "end": "06:00"}), 200)
	s.h.must(s.moveTo(near()), 200)
	if s.pushes() != 0 {
		t.Fatal("notified at 23:30 inside 21:00-06:00")
	}
}

func TestNoNotificationWithoutSubscription(t *testing.T) {
	s := newScenario(t, nil)
	s.h.must(s.h.do("DELETE", "/api/v1/me/push-subscriptions", s.res.token, map[string]string{"endpoint": s.sub}), 204)
	s.h.must(s.moveTo(near()), 200)
	if len(s.h.push.Messages()) != 0 {
		t.Fatal("push sent without a subscription")
	}
}

func TestNoNotificationWhilePaused(t *testing.T) {
	s := newScenario(t, nil)
	s.h.must(s.moveTo(far()), 200)
	s.h.must(s.h.do("POST", "/api/v1/vendor/sessions/"+s.sid+"/pause", s.vendor.token, nil), 200)
	if r := s.moveTo(near()); r.errCode() != "session_paused" {
		t.Fatalf("paused update: %s", r.Raw)
	}
	// Even if a job for this session is queued, a paused session sends nothing.
	s.h.notifier.Enqueue(s.sid)
	s.h.waitPush()
	if s.pushes() != 0 {
		t.Fatal("paused vendor notified")
	}
}

func TestNotificationOutsideRadius(t *testing.T) {
	s := newScenario(t, nil)
	s.h.setHome(s.res, home.Lat, home.Lng, 300)
	s.h.must(s.moveTo(demo.Offset(home, 0, 650)), 200)
	if s.pushes() != 0 {
		t.Fatal("notified outside the chosen radius")
	}
}

func TestDailyLimitPerFollower(t *testing.T) {
	s := newScenario(t, map[string]string{"NOTIFY_DAILY_LIMIT": "1"})
	h := s.h
	other := h.registerVendor("Sate Bu Tini")
	h.approve(other.code)
	h.follow(s.res, other.code)
	otherSid := h.startSession(other, "roaming", 0)

	h.must(s.moveTo(near()), 200)
	h.must(h.sendLocation(other, otherSid, 1, near().Lat, near().Lng), 200)
	h.waitPush()
	if s.pushes() != 1 {
		t.Fatalf("daily limit 1, got %d pushes", s.pushes())
	}
	// The limit resets at Jakarta midnight.
	h.clock.Set(time.Date(2026, 11, 27, 17, 5, 0, 0, time.UTC)) // 00:05 WIB next day
	h.must(h.do("POST", "/api/v1/vendor/sessions/"+otherSid+"/finish", other.token, nil), 200)
	otherSid = h.startSession(other, "roaming", 0)
	h.must(h.sendLocation(other, otherSid, 1, near().Lat, near().Lng), 200)
	h.waitPush()
	if s.pushes() != 2 {
		t.Fatalf("after midnight: %d pushes", s.pushes())
	}
}

func TestDeadSubscriptionsAreRemovedAndTransientFailuresRetry(t *testing.T) {
	s := newScenario(t, nil)
	h := s.h
	resID := mustResidentID(h, "Rina")

	// 500: kept, logged as failed, retried on the next update.
	h.push.RespondWith(s.sub, 500)
	r := s.moveTo(near())
	h.must(r, 200) // the vendor's request never fails because of push
	if n, _ := h.store.CountPushSubscriptions(context.Background(), resID); n != 1 {
		t.Fatal("transient failure removed the subscription")
	}
	if n, _ := h.store.NotificationCount(context.Background(), resID, s.sid, "failed"); n != 1 {
		t.Fatalf("failed attempts logged: %d", n)
	}
	h.push.RespondWith(s.sub, 0) // back to normal
	h.must(s.moveTo(near()), 200)
	if s.pushes() != 1 {
		t.Fatalf("retry after transient failure: %d", s.pushes())
	}

	// 410 Gone and 404 Not Found: removed.
	for _, status := range []int{410, 404} {
		sub := h.subscribe(s.res)
		h.push.RespondWith(sub.Endpoint, status)
		h.must(h.do("POST", "/api/v1/vendor/sessions/"+s.sid+"/finish", s.vendor.token, nil), 200)
		s.sid, s.seq = h.startSession(s.vendor, "roaming", 0), 0
		h.must(s.moveTo(near()), 200)
		subs, _ := h.store.PushSubscriptions(context.Background(), resID)
		for _, p := range subs {
			if p.Endpoint == sub.Endpoint {
				t.Fatalf("subscription answered %d was not removed", status)
			}
		}
	}
	if strings.Contains(h.logs.String(), "/push/") {
		t.Fatal("push endpoint URL leaked into logs")
	}
}

// Privacy (b): no vendor-facing response contains a resident's identity.
func TestPrivacyVendorNeverSeesResidentIdentity(t *testing.T) {
	s := newScenario(t, nil)
	h := s.h
	extra := []residentAcct{h.registerResident("Andi Wijaya"), h.registerResident("Sari Lestari"), h.registerResident("Budi Santoso")}
	for _, r := range extra[:2] {
		h.follow(r, s.vendor.code)
	}
	h.setHome(extra[0], home.Lat, home.Lng, 500)   // follower, near
	h.setHome(extra[1], far().Lat, far().Lng, 500) // follower, far
	h.setHome(extra[2], home.Lat, home.Lng, 800)   // not a follower, near
	h.must(h.do("PUT", "/api/v1/me/follows/"+s.vendor.code+"/mute", extra[0].token, map[string]bool{"muted": true}), 200)

	var bodies []string
	add := func(r resp) resp { bodies = append(bodies, r.Raw); return r }
	add(s.moveTo(near()))
	count := add(h.must(h.do("GET", "/api/v1/vendor/sessions/"+s.sid+"/followers-nearby", s.vendor.token, nil), 200))
	if len(count.Body) != 2 || count.Body["nearby"] != float64(2) || count.Body["has_location"] != true {
		t.Fatalf("followers nearby must be only a number (2): %s", count.Raw)
	}
	add(h.must(h.do("GET", "/api/v1/vendor/me", s.vendor.token, nil), 200))
	add(h.must(h.do("GET", "/api/v1/vendor/sessions/current", s.vendor.token, nil), 200))
	add(h.must(h.do("POST", "/api/v1/vendor/sessions/"+s.sid+"/pause", s.vendor.token, nil), 200))
	paused := add(h.must(h.do("GET", "/api/v1/vendor/sessions/"+s.sid+"/followers-nearby", s.vendor.token, nil), 200))
	if paused.Body["nearby"] != float64(0) {
		t.Fatalf("paused session should report 0: %s", paused.Raw)
	}
	add(h.must(h.do("POST", "/api/v1/vendor/sessions/"+s.sid+"/finish", s.vendor.token, nil), 200))

	var secrets []string
	for _, nick := range []string{"Rina", "Andi Wijaya", "Sari Lestari", "Budi Santoso"} {
		secrets = append(secrets, nick, mustResidentID(h, nick))
	}
	// The home cell as a coordinate pair. The vendor is in a different cell, so
	// the pair must never appear in anything the vendor receives.
	homeCell := grid.Snap(home)
	if homeCell == grid.Snap(near()) {
		t.Fatal("test setup: vendor and home share a cell")
	}
	secrets = append(secrets, `{"lat":`+ftoa(homeCell.Lat)+`,"lng":`+ftoa(homeCell.Lng)+`}`)
	for _, b := range bodies {
		if n, ok := containsAny(b, secrets); ok {
			t.Fatalf("vendor response reveals resident data %q: %s", n, b)
		}
	}
}

// ftoa prints a float the way encoding/json does for these magnitudes.
func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func containsAny(s string, needles []string) (string, bool) {
	for _, n := range needles {
		if n != "" && strings.Contains(s, n) {
			return n, true
		}
	}
	return "", false
}

func TestFollowMuteAndListFlow(t *testing.T) {
	h := newHarness(t, nil)
	v := approvedVendor(h, "Rujak Bebek Mak Odah", "followers")
	res := h.registerResident("Wati")
	if r := h.do("PUT", "/api/v1/me/follows/"+v.code+"/mute", res.token, map[string]bool{"muted": true}); r.errCode() != "not_following" {
		t.Fatalf("mute before follow: %s", r.Raw)
	}
	h.must(h.do("PUT", "/api/v1/me/follows/"+strings.ToLower(v.code), res.token, nil), 201)
	h.must(h.do("PUT", "/api/v1/me/follows/"+v.code, res.token, nil), 200) // idempotent
	list := h.must(h.do("GET", "/api/v1/me/follows", res.token, nil), 200)
	f := list.Body["follows"].([]any)
	if len(f) != 1 || f[0].(map[string]any)["live"] != false {
		t.Fatalf("follow list: %s", list.Raw)
	}
	sid := h.startSession(v, "roaming", 0)
	h.must(h.sendLocation(v, sid, 1, rawLat, rawLng), 200)
	list = h.must(h.do("GET", "/api/v1/me/follows", res.token, nil), 200)
	if list.Body["follows"].([]any)[0].(map[string]any)["live"] != true {
		t.Fatalf("live flag: %s", list.Raw)
	}
	h.must(h.do("DELETE", "/api/v1/me/follows/"+v.code, res.token, nil), 204)
	if codesOf(h.mapVendors(res.token))[v.code] {
		t.Fatal("unfollowed followers-only vendor still visible")
	}
	if r := h.do("PUT", "/api/v1/me/follows/ZZZZZZ", res.token, nil); r.Status != 404 {
		t.Fatalf("unknown code: %d", r.Status)
	}
}

func TestHomeAreaAndQuietHoursValidation(t *testing.T) {
	h := newHarness(t, nil)
	res := h.registerResident("Yanti")
	if r := h.must(h.do("GET", "/api/v1/me/home-area", res.token, nil), 200); r.Body["home_area"] != nil {
		t.Fatalf("empty home area: %s", r.Raw)
	}
	if r := h.do("PUT", "/api/v1/me/home-area", res.token, map[string]any{"lat": -6.3, "lng": 106.8, "radius_m": 450}); r.Status != 422 {
		t.Fatalf("radius not in options: %d", r.Status)
	}
	h.setHome(res, -6.3, 106.8, 800)
	r := h.must(h.do("GET", "/api/v1/me/home-area", res.token, nil), 200)
	if r.Body["home_area"].(map[string]any)["radius_m"] != float64(800) {
		t.Fatalf("home area: %s", r.Raw)
	}
	for _, body := range []map[string]string{{"start": "25:00", "end": "06:00"}, {"start": "21:00", "end": "21:00"}, {"start": "9", "end": "10"}} {
		if r := h.do("PUT", "/api/v1/me/quiet-hours", res.token, body); r.Status != 422 {
			t.Errorf("%v: %d", body, r.Status)
		}
	}
	h.must(h.do("PUT", "/api/v1/me/quiet-hours", res.token, map[string]string{"start": "21:00", "end": "06:00"}), 200)
	q := h.must(h.do("GET", "/api/v1/me/quiet-hours", res.token, nil), 200)
	qh := q.Body["quiet_hours"].(map[string]any)
	if qh["start"] != "21:00" || qh["end"] != "06:00" || qh["timezone"] != "Asia/Jakarta" {
		t.Fatalf("quiet hours: %s", q.Raw)
	}
	h.must(h.do("DELETE", "/api/v1/me/quiet-hours", res.token, nil), 204)
	if q := h.must(h.do("GET", "/api/v1/me/quiet-hours", res.token, nil), 200); q.Body["quiet_hours"] != nil {
		t.Fatalf("after delete: %s", q.Raw)
	}
}

func TestPushSubscriptionValidationInProductionMode(t *testing.T) {
	h := newHarness(t, map[string]string{"PUSH_ALLOW_ANY_ENDPOINT": "false"})
	res := h.registerResident("Lina")
	good := h.push.NewSubscription(t)
	cases := []struct {
		endpoint string
		code     string
	}{
		{good.Endpoint, "push_subscription_invalid"},                      // http, not https
		{"https://attacker.example/push/1", "push_service_not_supported"}, // unknown host
		{"https://169.254.169.254/latest", "push_service_not_supported"},  // metadata address
		{"https://fcm.googleapis.com.evil.example/x", "push_service_not_supported"},
	}
	for _, c := range cases {
		r := h.do("POST", "/api/v1/me/push-subscriptions", res.token, map[string]any{"endpoint": c.endpoint, "keys": good.Keys})
		if r.Status != 422 || r.errCode() != c.code {
			t.Errorf("%s: %d %s", c.endpoint, r.Status, r.Raw)
		}
	}
	ok := map[string]any{"endpoint": "https://fcm.googleapis.com/fcm/send/abc", "expirationTime": nil, "keys": good.Keys}
	h.must(h.do("POST", "/api/v1/me/push-subscriptions", res.token, ok), 201)
	bad := map[string]any{"endpoint": "https://web.push.apple.com/x", "keys": map[string]string{"p256dh": "short", "auth": good.Keys["auth"]}}
	if r := h.do("POST", "/api/v1/me/push-subscriptions", res.token, bad); r.Status != 422 {
		t.Fatalf("bad key accepted: %d", r.Status)
	}
}
