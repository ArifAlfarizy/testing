package httpapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"kakilima/api/internal/geo"
	"kakilima/api/internal/notify"
)

var grid = geo.Grid{CellMeters: 250}

// A raw GPS-like position with more precision than any cell.
const rawLat, rawLng = -6.307512345, 106.796123456

func approvedVendor(h *harness, name, visibility string) vendorAcct {
	v := h.registerVendor(name)
	h.approve(v.code)
	if visibility == "everyone" {
		h.must(h.do("PUT", "/api/v1/vendor/me/visibility", v.token, map[string]string{"visibility": "everyone"}), 200)
	}
	return v
}

// collectCoordinates walks any JSON value and returns every object that has
// a lat or lng key, plus any key that looks like a coordinate.
func collectCoordinates(t *testing.T, raw string) []geo.Point {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("bad json %q: %v", raw, err)
	}
	var out []geo.Point
	coordKey := regexp.MustCompile(`(?i)^(lat|lng|lon|latitude|longitude|position|location|coords?)$`)
	var walk func(any)
	walk = func(n any) {
		switch x := n.(type) {
		case map[string]any:
			lat, okLat := x["lat"].(float64)
			lng, okLng := x["lng"].(float64)
			if okLat != okLng {
				t.Fatalf("half a coordinate in %v", x)
			}
			if okLat {
				out = append(out, geo.Point{Lat: lat, Lng: lng})
			}
			for k, child := range x {
				if coordKey.MatchString(k) && k != "lat" && k != "lng" {
					t.Fatalf("unexpected coordinate-like key %q in %s", k, raw)
				}
				walk(child)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	walk(v)
	return out
}

func assertOnlyCells(t *testing.T, raw string) int {
	t.Helper()
	pts := collectCoordinates(t, raw)
	for _, p := range pts {
		if !grid.IsCellCenter(p) {
			t.Fatalf("coordinate %v is finer than a grid cell in %s", p, raw)
		}
	}
	return len(pts)
}

// Privacy (a): no public response carries a coordinate finer than a grid cell.
func TestPrivacyPublicResponsesOnlyContainGridCells(t *testing.T) {
	h := newHarness(t, nil)
	v := approvedVendor(h, "Bakso Mang Ujang", "everyone")
	sid := h.startSession(v, "roaming", 0)
	loc := h.must(h.sendLocation(v, sid, 1, rawLat, rawLng), 200)
	if loc.Body["accepted"] != true {
		t.Fatalf("not accepted: %s", loc.Raw)
	}
	stay := approvedVendor(h, "Roti Bu Ani", "everyone")
	sid2 := h.startSession(stay, "staying", 60)
	h.must(h.sendLocation(stay, sid2, 1, rawLat+0.001234567, rawLng-0.002345678), 200)

	mapResp := h.must(h.do("GET", "/api/v1/map/vendors?bbox=106.75,-6.35,106.85,-6.25", "", nil), 200)
	if n := assertOnlyCells(t, mapResp.Raw); n != 2 {
		t.Fatalf("expected 2 vendor cells on the map, got %d: %s", n, mapResp.Raw)
	}
	if strings.Contains(mapResp.Raw, "6.3075123") || strings.Contains(mapResp.Raw, "106.796123") {
		t.Fatalf("raw position leaked: %s", mapResp.Raw)
	}
	want := grid.Snap(geo.Point{Lat: rawLat, Lng: rawLng})
	found := false
	for _, mv := range h.mapVendors("") {
		c := mv["cell"].(map[string]any)
		if mv["code"] == v.code {
			found = c["lat"] == want.Lat && c["lng"] == want.Lng
		}
	}
	if !found {
		t.Fatalf("vendor not at its snapped cell %v: %s", want, mapResp.Raw)
	}

	// Public profile has no location at all.
	prof := h.must(h.do("GET", "/api/v1/vendors/"+v.code, "", nil), 200)
	if n := assertOnlyCells(t, prof.Raw); n != 0 {
		t.Fatalf("profile must not contain coordinates: %s", prof.Raw)
	}
	assertOnlyCells(t, h.must(h.do("GET", "/api/v1/config", "", nil), 200).Raw)

	// A follower's view, and the follow list, are also cells only.
	res := h.registerResident("Rina")
	h.follow(res, v.code)
	assertOnlyCells(t, h.must(h.do("GET", "/api/v1/map/vendors?bbox=106.75,-6.35,106.85,-6.25", res.token, nil), 200).Raw)
	assertOnlyCells(t, h.must(h.do("GET", "/api/v1/me/follows", res.token, nil), 200).Raw)

	// The stored session cell is snapped too (second line of defense).
	sess, _, err := h.store.SessionWithVendor(context.Background(), sid)
	if err != nil || sess.Cell == nil || !grid.IsCellCenter(*sess.Cell) {
		t.Fatalf("stored cell is not snapped: %+v %v", sess.Cell, err)
	}
}

// Privacy (c): no table or column stores a resident's live location.
func TestPrivacyNoResidentLiveLocationStorage(t *testing.T) {
	h := newHarness(t, nil)
	rows, err := h.store.Pool.Query(context.Background(), `
		SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = 'public'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	allowed := map[string]bool{
		"vendor_sessions.cell_lat": true, "vendor_sessions.cell_lng": true, // vendor, grid cell, cleared when not active
		"session_positions.cell_lat": true, "session_positions.cell_lng": true, // vendor, grid cell, deleted at session end
		"home_areas.cell_lat": true, "home_areas.cell_lng": true, // resident's chosen home, grid cell only
	}
	// Matched per underscore-separated word, so "endpoint" is not "point".
	locationWords := map[string]bool{"lat": true, "lng": true, "lon": true, "latitude": true, "longitude": true, "geo": true,
		"coord": true, "coords": true, "position": true, "positions": true, "location": true, "point": true, "bbox": true,
		"ip": true, "address": true, "gps": true, "accuracy": true}
	looksLikeLocation := func(col string) bool {
		for w := range strings.SplitSeq(strings.ToLower(col), "_") {
			if locationWords[w] {
				return true
			}
		}
		return false
	}
	for rows.Next() {
		var table, col string
		if err := rows.Scan(&table, &col); err != nil {
			t.Fatal(err)
		}
		key := table + "." + col
		if looksLikeLocation(col) && !allowed[key] {
			t.Errorf("column %s looks like location data and is not on the allow list", key)
		}
	}

	// Saving a home area stores a cell, not the tapped point.
	res := h.registerResident("Andi")
	h.setHome(res, rawLat, rawLng, 500)
	home, err := h.store.GetHomeArea(context.Background(), mustResidentID(h, "Andi"))
	if err != nil {
		t.Fatal(err)
	}
	if !grid.IsCellCenter(home.Cell) || home.Cell == (geo.Point{Lat: rawLat, Lng: rawLng}) {
		t.Fatalf("home area must be stored as a cell: %v", home.Cell)
	}

	// Browsing the map writes nothing: the viewport is not stored anywhere.
	before := tableCounts(t, h)
	h.do("GET", "/api/v1/map/vendors?bbox=106.79,-6.31,106.80,-6.30", "", nil)
	h.do("GET", "/api/v1/map/vendors?bbox=106.79,-6.31,106.80,-6.30", res.token, nil)
	if after := tableCounts(t, h); fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatalf("map requests changed stored data:\nbefore %v\nafter  %v", before, after)
	}

	// Resident endpoints refuse extra location fields instead of silently storing them.
	r := h.do("PUT", "/api/v1/me/home-area", res.token, map[string]any{"lat": rawLat, "lng": rawLng, "radius_m": 500, "accuracy": 5})
	if r.Status != 400 || r.errCode() != "unknown_field" {
		t.Fatalf("extra field accepted: %d %s", r.Status, r.Raw)
	}
}

func mustResidentID(h *harness, nick string) string {
	h.t.Helper()
	var id string
	if err := h.store.Pool.QueryRow(context.Background(), `SELECT id FROM residents WHERE nickname = $1`, nick).Scan(&id); err != nil {
		h.t.Fatal(err)
	}
	return id
}

func tableCounts(t *testing.T, h *harness) map[string]int {
	t.Helper()
	tables := []string{"vendors", "vendor_sessions", "session_positions", "residents", "follows", "home_areas",
		"push_subscriptions", "quiet_hours", "notification_log", "login_attempts", "push_probes"}
	out := map[string]int{}
	for _, table := range tables {
		var n int
		// Table names come from the constant list above.
		if err := h.store.Pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[table] = n
	}
	return out
}

// Privacy (e): pending vendors are never public and cannot choose "everyone".
func TestPrivacyPendingVendorIsInvisibleAndLocked(t *testing.T) {
	h := newHarness(t, nil)
	v := h.registerVendor("Kopi Keliling Baru")
	sid := h.startSession(v, "roaming", 0)
	h.must(h.sendLocation(v, sid, 1, rawLat, rawLng), 200)

	if codesOf(h.mapVendors(""))[v.code] {
		t.Fatal("pending vendor on public map")
	}
	if r := h.do("GET", "/api/v1/vendors/"+v.code, "", nil); r.Status != 404 || r.errCode() != "vendor_not_found" {
		t.Fatalf("pending profile must look unknown: %d %s", r.Status, r.Raw)
	}
	res := h.registerResident("Sari")
	if r := h.do("PUT", "/api/v1/me/follows/"+v.code, res.token, nil); r.Status != 404 {
		t.Fatalf("following a pending vendor: %d %s", r.Status, r.Raw)
	}
	if codesOf(h.mapVendors(res.token))[v.code] {
		t.Fatal("pending vendor visible to a logged-in resident")
	}

	// The server refuses "everyone", not just the UI.
	r := h.do("PUT", "/api/v1/vendor/me/visibility", v.token, map[string]string{"visibility": "everyone"})
	if r.Status != 403 || r.errCode() != "visibility_locked" {
		t.Fatalf("pending vendor set everyone: %d %s", r.Status, r.Raw)
	}
	me := h.must(h.do("GET", "/api/v1/vendor/me", v.token, nil), 200)
	if me.Body["visibility"] != "followers" {
		t.Fatalf("visibility changed: %s", me.Raw)
	}
	// And the database refuses it even if the API check were bypassed.
	var id string
	_ = h.store.Pool.QueryRow(context.Background(), `SELECT id FROM vendors WHERE code = $1`, v.code).Scan(&id)
	if _, err := h.store.SetVendorVisibility(context.Background(), id, "everyone"); err == nil {
		t.Fatal("database accepted everyone for a pending vendor")
	}

	// After approval the vendor becomes visible and may choose everyone.
	h.approve(v.code)
	h.must(h.do("PUT", "/api/v1/vendor/me/visibility", v.token, map[string]string{"visibility": "everyone"}), 200)
	if !codesOf(h.mapVendors(""))[v.code] {
		t.Fatal("approved everyone vendor missing from map")
	}
	// Rejection hides it again, resets visibility and ends the session.
	if _, err := h.admin.Reject(context.Background(), v.code); err != nil {
		t.Fatal(err)
	}
	if codesOf(h.mapVendors(""))[v.code] {
		t.Fatal("rejected vendor still on map")
	}
	if n, _ := h.store.CountPositions(context.Background(), sid); n != 0 {
		t.Fatalf("rejected vendor kept %d positions", n)
	}
}

func TestVisibilityFollowersOnlyAndPaused(t *testing.T) {
	h := newHarness(t, nil)
	v := approvedVendor(h, "Sate Bu Tini", "followers")
	sid := h.startSession(v, "roaming", 0)
	h.must(h.sendLocation(v, sid, 1, rawLat, rawLng), 200)
	fan := h.registerResident("Budi")
	other := h.registerResident("Wati")
	h.follow(fan, v.code)

	if codesOf(h.mapVendors(""))[v.code] || codesOf(h.mapVendors(other.token))[v.code] {
		t.Fatal("followers-only vendor visible to non-followers")
	}
	list := h.mapVendors(fan.token)
	if !codesOf(list)[v.code] || list[0]["followed"] != true {
		t.Fatalf("follower cannot see vendor: %v", list)
	}

	// Pause hides the vendor and clears the cell.
	p := h.must(h.do("POST", "/api/v1/vendor/sessions/"+sid+"/pause", v.token, nil), 200)
	s := p.Body["session"].(map[string]any)
	if s["state"] != "paused" || s["cell"] != nil || s["on_map"] != false {
		t.Fatalf("pause: %s", p.Raw)
	}
	if codesOf(h.mapVendors(fan.token))[v.code] {
		t.Fatal("paused vendor visible")
	}
	// Pausing twice is harmless.
	h.must(h.do("POST", "/api/v1/vendor/sessions/"+sid+"/pause", v.token, nil), 200)
	if r := h.sendLocation(v, sid, 2, rawLat, rawLng); r.Status != 409 || r.errCode() != "session_paused" {
		t.Fatalf("location while paused: %d %s", r.Status, r.Raw)
	}
	h.must(h.do("POST", "/api/v1/vendor/sessions/"+sid+"/resume", v.token, nil), 200)
	if codesOf(h.mapVendors(fan.token))[v.code] {
		t.Fatal("resumed session must wait for a fresh location")
	}
	h.must(h.sendLocation(v, sid, 3, rawLat, rawLng), 200)
	if !codesOf(h.mapVendors(fan.token))[v.code] {
		t.Fatal("resumed vendor missing")
	}
}

func TestOneOpenSessionPerVendor(t *testing.T) {
	h := newHarness(t, nil)
	v := h.registerVendor("Siomay Pak Dedi")
	h.startSession(v, "roaming", 0)
	r := h.do("POST", "/api/v1/vendor/sessions", v.token, map[string]any{"mode": "staying", "stay_minutes": 30})
	if r.Status != 409 || r.errCode() != "session_exists" {
		t.Fatalf("second session: %d %s", r.Status, r.Raw)
	}

	// Simultaneous starts: exactly one wins.
	w := h.registerVendor("Cilok Mang Asep")
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[int]int{}
	for range 12 {
		wg.Go(func() {
			r := h.do("POST", "/api/v1/vendor/sessions", w.token, map[string]any{"mode": "roaming"})
			mu.Lock()
			codes[r.Status]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if codes[201] != 1 || codes[409] != 11 {
		t.Fatalf("concurrent starts: %v", codes)
	}
}

func TestStartValidation(t *testing.T) {
	h := newHarness(t, nil)
	v := h.registerVendor("Es Dawet Bu Sri")
	for _, body := range []map[string]any{
		{"mode": "flying"},
		{"mode": "staying"},
		{"mode": "staying", "stay_minutes": 45},
		{"mode": "roaming", "stay_minutes": 30},
	} {
		if r := h.do("POST", "/api/v1/vendor/sessions", v.token, body); r.Status != 422 {
			t.Errorf("%v: %d %s", body, r.Status, r.Raw)
		}
	}
}

func TestLocationValidation(t *testing.T) {
	h := newHarness(t, nil)
	v := h.registerVendor("Martabak Bang Ucok")
	sid := h.startSession(v, "roaming", 0)
	now := h.clock.Now()
	cases := []struct {
		body map[string]any
		code string
	}{
		{map[string]any{"lat": 95.0, "lng": 106.0, "seq": 1, "recorded_at": now}, "validation_failed"},
		{map[string]any{"lat": -6.3, "seq": 1, "recorded_at": now}, "validation_failed"},
		{map[string]any{"lat": -6.3, "lng": 106.8, "seq": 0, "recorded_at": now}, "validation_failed"},
		{map[string]any{"lat": -6.3, "lng": 106.8, "seq": 1}, "validation_failed"},
		{map[string]any{"lat": -6.3, "lng": 106.8, "seq": 1, "recorded_at": now.Add(-time.Hour)}, "location_stale"},
		{map[string]any{"lat": -6.3, "lng": 106.8, "seq": 1, "recorded_at": now.Add(time.Hour)}, "validation_failed"},
	}
	for i, c := range cases {
		r := h.do("POST", "/api/v1/vendor/sessions/"+sid+"/location", v.token, c.body)
		if r.Status != 422 || r.errCode() != c.code {
			t.Errorf("case %d: %d %s", i, r.Status, r.Raw)
		}
	}
	// Another vendor cannot post to this session.
	other := h.registerVendor("Gorengan Mbak Yuni")
	if r := h.sendLocation(other, sid, 1, rawLat, rawLng); r.Status != 404 {
		t.Fatalf("foreign session: %d", r.Status)
	}
	if r := h.sendLocation(v, "not-a-uuid", 1, rawLat, rawLng); r.Status != 404 {
		t.Fatalf("bad id: %d", r.Status)
	}
}

func TestDuplicateAndOutOfOrderUpdatesAreIdempotent(t *testing.T) {
	h := newHarness(t, nil)
	v := h.registerVendor("Kerak Telor Pak Haji")
	sid := h.startSession(v, "roaming", 0)
	if r := h.must(h.sendLocation(v, sid, 5, rawLat, rawLng), 200); r.Body["accepted"] != true {
		t.Fatal("first update rejected")
	}
	for _, seq := range []int64{5, 4, 1} {
		r := h.must(h.sendLocation(v, sid, seq, rawLat+0.01, rawLng), 200)
		if r.Body["accepted"] != false {
			t.Fatalf("seq %d should be ignored: %s", seq, r.Raw)
		}
	}
	if n, _ := h.store.CountPositions(context.Background(), sid); n != 1 {
		t.Fatalf("positions: %d", n)
	}
}

func TestConcurrentUpdatesAndFinishLeaveConsistentData(t *testing.T) {
	h := newHarness(t, nil)
	v := h.registerVendor("Nasi Uduk Mpok Ati")
	sid := h.startSession(v, "roaming", 0)

	var wg sync.WaitGroup
	for i := 1; i <= 30; i++ {
		wg.Go(func() {
			r := h.sendLocation(v, sid, int64(i), rawLat+float64(i)*0.001, rawLng)
			if r.Status != 200 {
				t.Errorf("seq %d: %d %s", i, r.Status, r.Raw)
			}
		})
	}
	wg.Wait()
	sess, _, err := h.store.SessionWithVendor(context.Background(), sid)
	if err != nil {
		t.Fatal(err)
	}
	if sess.LastSeq != 30 {
		t.Fatalf("last_seq = %d, want 30 (the newest update wins)", sess.LastSeq)
	}
	n, _ := h.store.CountPositions(context.Background(), sid)
	if n < 1 || n > 30 {
		t.Fatalf("positions: %d", n)
	}

	// Updates racing with Finish: whatever order they land in, the session
	// ends finished, without a cell and without positions.
	for i := 31; i <= 60; i++ {
		wg.Go(func() { h.sendLocation(v, sid, int64(i), rawLat, rawLng) })
	}
	wg.Go(func() { h.must(h.do("POST", "/api/v1/vendor/sessions/"+sid+"/finish", v.token, nil), 200) })
	wg.Wait()
	sess, _, _ = h.store.SessionWithVendor(context.Background(), sid)
	if sess.State != "finished" || sess.Cell != nil {
		t.Fatalf("after finish: %+v", sess)
	}
	if n, _ := h.store.CountPositions(context.Background(), sid); n != 0 {
		t.Fatalf("positions left after finish: %d", n)
	}
}

// Privacy (d): detailed positions are gone once a session finishes.
func TestPrivacyPositionsDeletedOnFinishAndLateUpdateRejected(t *testing.T) {
	h := newHarness(t, nil)
	v := approvedVendor(h, "Pempek Ibu Lina", "everyone")
	sid := h.startSession(v, "roaming", 0)
	for i := int64(1); i <= 3; i++ {
		h.must(h.sendLocation(v, sid, i, rawLat+float64(i)*0.003, rawLng), 200)
	}
	if n, _ := h.store.CountPositions(context.Background(), sid); n != 3 {
		t.Fatalf("positions before finish: %d", n)
	}
	f := h.must(h.do("POST", "/api/v1/vendor/sessions/"+sid+"/finish", v.token, nil), 200)
	if f.Body["session"].(map[string]any)["state"] != "finished" {
		t.Fatalf("finish: %s", f.Raw)
	}
	if n, _ := h.store.CountPositions(context.Background(), sid); n != 0 {
		t.Fatalf("positions after finish: %d", n)
	}
	if codesOf(h.mapVendors(""))[v.code] {
		t.Fatal("finished vendor still on map")
	}
	// A queued update that arrives after Finish is rejected and changes nothing.
	r := h.sendLocation(v, sid, 4, rawLat, rawLng)
	if r.Status != 409 || r.errCode() != "session_ended" {
		t.Fatalf("late update: %d %s", r.Status, r.Raw)
	}
	if n, _ := h.store.CountPositions(context.Background(), sid); n != 0 {
		t.Fatal("late update wrote a position")
	}
	// Finish is safe to retry.
	h.must(h.do("POST", "/api/v1/vendor/sessions/"+sid+"/finish", v.token, nil), 200)
	if r := h.do("GET", "/api/v1/vendor/sessions/current", v.token, nil); r.Status != 404 || r.errCode() != "no_open_session" {
		t.Fatalf("current after finish: %d %s", r.Status, r.Raw)
	}
	// A new session can start.
	h.startSession(v, "staying", 30)
}

// Privacy (d) and expiry: staying sessions expire on time.
func TestStayingSessionExpires(t *testing.T) {
	h := newHarness(t, nil)
	v := approvedVendor(h, "Bubur Ayam Pak Min", "everyone")
	sid := h.startSession(v, "staying", 30)
	h.must(h.sendLocation(v, sid, 1, rawLat, rawLng), 200)

	list := h.mapVendors("")
	if len(list) != 1 {
		t.Fatalf("map: %v", list)
	}
	wantHHMM := notify.LocalClock(h.clock.Now().Add(30 * time.Minute))
	if list[0]["mode"] != "staying" || list[0]["staying_until_local"] != wantHHMM {
		t.Fatalf("staying label: %v, want %s", list[0], wantHHMM)
	}
	// 10:30 WIB in this test.
	if wantHHMM != "10:30" {
		t.Fatalf("Jakarta time conversion: %s", wantHHMM)
	}

	h.clock.Advance(31 * time.Minute)
	// Hidden immediately, even before the cleaner runs.
	if len(h.mapVendors("")) != 0 {
		t.Fatal("expired staying vendor still visible")
	}
	// A location that arrives after expires_at is rejected clearly.
	if r := h.sendLocation(v, sid, 2, rawLat, rawLng); r.Status != 409 || r.errCode() != "session_expired" {
		t.Fatalf("late location: %d %s", r.Status, r.Raw)
	}
	res, err := h.cleaner.RunOnce(context.Background())
	if err != nil || res.Expired != 1 {
		t.Fatalf("cleaner: %+v %v", res, err)
	}
	sess, _, _ := h.store.SessionWithVendor(context.Background(), sid)
	if sess.State != "expired" || sess.Cell != nil || sess.EndedAt == nil {
		t.Fatalf("after cleanup: %+v", sess)
	}
	if n, _ := h.store.CountPositions(context.Background(), sid); n != 0 {
		t.Fatalf("positions after expiry: %d", n)
	}
	if r := h.do("POST", "/api/v1/vendor/sessions/"+sid+"/resume", v.token, nil); r.Status != 409 {
		t.Fatalf("resume expired: %d", r.Status)
	}
}

// A roaming app that stops sending (force closed) is hidden, then expired.
func TestSilentRoamingSessionIsHiddenThenExpired(t *testing.T) {
	h := newHarness(t, map[string]string{"ROAMING_STALE_HIDE_SEC": "600", "ROAMING_STALE_EXPIRE_SEC": "1800"})
	v := approvedVendor(h, "Es Krim Bang Jali", "everyone")
	sid := h.startSession(v, "roaming", 0)
	h.must(h.sendLocation(v, sid, 1, rawLat, rawLng), 200)

	h.clock.Advance(9 * time.Minute)
	if len(h.mapVendors("")) != 1 {
		t.Fatal("fresh vendor hidden too early")
	}
	h.clock.Advance(2 * time.Minute) // 11 minutes silent
	if len(h.mapVendors("")) != 0 {
		t.Fatal("silent vendor still shown")
	}
	if res, _ := h.cleaner.RunOnce(context.Background()); res.Expired != 0 {
		t.Fatal("expired before the tolerance")
	}
	h.clock.Advance(20 * time.Minute) // 31 minutes silent
	res, err := h.cleaner.RunOnce(context.Background())
	if err != nil || res.Expired != 1 {
		t.Fatalf("cleaner: %+v %v", res, err)
	}
	if n, _ := h.store.CountPositions(context.Background(), sid); n != 0 {
		t.Fatal("positions survived expiry")
	}
}

func TestCleanerIsIdempotentRestartSafeAndSparesActiveSessions(t *testing.T) {
	h := newHarness(t, nil)
	active := h.registerVendor("Lontong Sayur Bu Marni")
	sid := h.startSession(active, "roaming", 0)
	h.must(h.sendLocation(active, sid, 1, rawLat, rawLng), 200)
	idle := h.registerVendor("Soto Betawi Pak Rahmat")
	idleSid := h.startSession(idle, "staying", 30)

	for range 3 {
		if _, err := h.cleaner.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if s, _, _ := h.store.SessionWithVendor(context.Background(), sid); s.State != "active" {
		t.Fatalf("cleaner touched an active session: %s", s.State)
	}
	if n, _ := h.store.CountPositions(context.Background(), sid); n != 1 {
		t.Fatal("cleaner deleted positions of an active session")
	}

	// A stray position for an ended session (e.g. the server died mid-way)
	// is removed by the next run, which reads only from tables.
	h.must(h.do("POST", "/api/v1/vendor/sessions/"+sid+"/finish", active.token, nil), 200)
	if _, err := h.store.Pool.Exec(context.Background(),
		`INSERT INTO session_positions (session_id, seq, cell_lat, cell_lng, recorded_at) VALUES ($1, 99, 0, 0, now())`, sid); err != nil {
		t.Fatal(err)
	}
	h.clock.Advance(31 * time.Minute)
	restarted := *h.cleaner // a fresh cleaner, as after a server restart
	res, err := restarted.RunOnce(context.Background())
	if err != nil || res.Expired != 1 || res.PositionsDeleted != 1 {
		t.Fatalf("after restart: %+v %v", res, err)
	}
	if s, _, _ := h.store.SessionWithVendor(context.Background(), idleSid); s.State != "expired" {
		t.Fatalf("idle staying session: %s", s.State)
	}
	if res, _ := restarted.RunOnce(context.Background()); res.Expired != 0 || res.PositionsDeleted != 0 {
		t.Fatalf("second run should do nothing: %+v", res)
	}
}

func TestModeSwitch(t *testing.T) {
	h := newHarness(t, nil)
	v := approvedVendor(h, "Kue Pancong Mak Iyah", "everyone")
	sid := h.startSession(v, "roaming", 0)
	h.must(h.sendLocation(v, sid, 1, rawLat, rawLng), 200)
	h.clock.Advance(10 * time.Minute)

	r := h.must(h.do("PUT", "/api/v1/vendor/sessions/"+sid+"/mode", v.token, map[string]any{"mode": "staying", "stay_minutes": 60}), 200)
	s := r.Body["session"].(map[string]any)
	exp, _ := time.Parse(time.RFC3339Nano, s["expires_at"].(string))
	if s["mode"] != "staying" || !exp.Equal(h.clock.Now().Add(time.Hour)) || s["staying_until_local"] == nil {
		t.Fatalf("switch to staying: %s", r.Raw)
	}
	r = h.must(h.do("PUT", "/api/v1/vendor/sessions/"+sid+"/mode", v.token, map[string]any{"mode": "roaming"}), 200)
	s = r.Body["session"].(map[string]any)
	exp, _ = time.Parse(time.RFC3339Nano, s["expires_at"].(string))
	if s["mode"] != "roaming" || !exp.Equal(startTime.Add(h.cfg.SessionMaxDuration)) {
		t.Fatalf("switch back: %s", r.Raw)
	}
	// The maximum duration also ends roaming sessions.
	h.clock.Set(startTime.Add(h.cfg.SessionMaxDuration))
	if r := h.sendLocation(v, sid, 2, rawLat, rawLng); r.errCode() != "session_expired" {
		t.Fatalf("after max duration: %s", r.Raw)
	}
}
