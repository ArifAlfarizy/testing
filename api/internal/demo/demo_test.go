package demo

import (
	"math"
	"regexp"
	"testing"

	"kakilima/api/internal/geo"
)

func TestOffset(t *testing.T) {
	p := Offset(DefaultCenter, 300, 400)
	if d := geo.Haversine(DefaultCenter, p); math.Abs(d-500) > 1 {
		t.Fatalf("offset distance %.2f, want 500", d)
	}
}

func TestWalkerStaysOnRouteAndLoops(t *testing.T) {
	w := NewWalker(DefaultCenter, [][2]float64{{0, 0}, {1000, 0}})
	w.Step(250)
	if d := geo.Haversine(DefaultCenter, w.Position()); math.Abs(d-250) > 1 {
		t.Fatalf("after 250 m: %.2f", d)
	}
	w.Step(1000) // to the end (750) and 250 back
	if d := geo.Haversine(DefaultCenter, w.Position()); math.Abs(d-750) > 1 {
		t.Fatalf("after wrapping: %.2f", d)
	}
}

func TestDemoDataIsMarkedAndValid(t *testing.T) {
	code := regexp.MustCompile(`^[2-9A-HJ-NP-Z]{6}$`)
	codes := map[string]bool{}
	for _, v := range Vendors {
		if !code.MatchString(v.Code) {
			t.Errorf("bad code %q", v.Code)
		}
		if !regexp.MustCompile(`Demo`).MatchString(v.ShopName) {
			t.Errorf("synthetic vendor %q must contain Demo", v.ShopName)
		}
		if v.Visibility == "everyone" && v.Status != "approved" {
			t.Errorf("%s: everyone requires approved", v.Code)
		}
		codes[v.Code] = true
	}
	for _, r := range Residents {
		for _, c := range r.Follows {
			if !codes[c] {
				t.Errorf("%s follows unknown %s", r.Nickname, c)
			}
		}
	}
}
