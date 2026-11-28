package geo

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestHaversineKnownDistances(t *testing.T) {
	oneDegree := EarthRadiusMeters * math.Pi / 180 // 111195.08 m
	cases := []struct {
		name string
		a, b Point
		want float64
		tol  float64
	}{
		{"same point", Point{-6.3, 106.8}, Point{-6.3, 106.8}, 0, 1e-9},
		{"one degree of latitude", Point{0, 0}, Point{1, 0}, oneDegree, 0.01},
		{"one degree of longitude at equator", Point{0, 0}, Point{0, 1}, oneDegree, 0.01},
		{"antipodal points", Point{0, 0}, Point{0, 180}, math.Pi * EarthRadiusMeters, 0.01},
		{"pole to pole", Point{90, 0}, Point{-90, 0}, math.Pi * EarthRadiusMeters, 0.01},
		// Published great-circle distance London-Paris is about 343.5 km.
		{"London to Paris", Point{51.5074, -0.1278}, Point{48.8566, 2.3522}, 343_560, 500},
		// One degree of longitude at 60N is half a degree at the equator.
		{"one degree of longitude at 60N", Point{60, 0}, Point{60, 1}, oneDegree / 2, 10},
		// 0.0045 degrees of latitude is about 500 m (Pondok Labu scale).
		{"500 m north in Jakarta", Point{-6.3075, 106.796}, Point{-6.3030034, 106.796}, 500, 0.1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Haversine(c.a, c.b)
			if math.Abs(got-c.want) > c.tol {
				t.Fatalf("Haversine = %.3f m, want %.3f ± %.3f", got, c.want, c.tol)
			}
			if back := Haversine(c.b, c.a); math.Abs(back-got) > 1e-6 {
				t.Fatalf("not symmetric: %.6f vs %.6f", got, back)
			}
		})
	}
}

func TestGridSnapProperties(t *testing.T) {
	g := Grid{CellMeters: 250}
	rng := rand.New(rand.NewPCG(1, 2))
	maxHalfDiagonal := 250 * math.Sqrt2 / 2
	for range 20000 {
		p := Point{Lat: -6.40 + rng.Float64()*0.2, Lng: 106.70 + rng.Float64()*0.2}
		c := g.Snap(p)
		if again := g.Snap(c); again != c {
			t.Fatalf("snap not idempotent: %v -> %v -> %v", p, c, again)
		}
		if !g.IsCellCenter(c) {
			t.Fatalf("snapped point %v is not a cell center", c)
		}
		if d := Haversine(p, c); d > maxHalfDiagonal+1 {
			t.Fatalf("point %v is %.1f m from its cell center, more than half a diagonal", p, d)
		}
	}
}

func TestGridHidesPrecisePosition(t *testing.T) {
	g := Grid{CellMeters: 250}
	// Two points 30 m apart inside the same cell are indistinguishable.
	a := g.Snap(Point{-6.30751, 106.79601})
	b := g.Snap(Point{-6.30751, 106.79601 + 0.00027})
	if a != b && Haversine(a, b) < 200 {
		t.Fatalf("neighboring cells closer than cell size: %v %v", a, b)
	}
	if g.IsCellCenter(Point{-6.30751, 106.79601}) {
		t.Fatal("a raw GPS point must not count as a cell center")
	}
}

func TestGridCellSize(t *testing.T) {
	g := Grid{CellMeters: 250}
	c := g.Snap(Point{-6.3075, 106.796})
	dLat := 250 / metersPerDegreeLat
	north := g.Snap(Point{c.Lat + dLat, c.Lng})
	// Rows have their own longitude step, so only the latitude step is fixed.
	if d := Haversine(c, Point{north.Lat, c.Lng}); math.Abs(d-250) > 1 {
		t.Fatalf("next row is %.2f m north, want 250", d)
	}
	east := g.Snap(Point{c.Lat, c.Lng + g.lngStep(c.Lat)})
	if d := Haversine(c, east); math.Abs(d-250) > 1 {
		t.Fatalf("east neighbor is %.2f m away, want 250", d)
	}
}

func TestPointValid(t *testing.T) {
	for _, p := range []Point{{91, 0}, {0, 181}, {math.NaN(), 0}, {-91, 0}} {
		if p.Valid() {
			t.Fatalf("%v should be invalid", p)
		}
	}
	if !(Point{-6.3, 106.8}).Valid() {
		t.Fatal("Jakarta should be valid")
	}
}

func TestRoughDistanceLabel(t *testing.T) {
	cases := map[float64]string{
		40:   "sangat dekat",
		260:  "sekitar 300 m",
		749:  "sekitar 700 m",
		1000: "sekitar 1 km",
		1260: "sekitar 1,3 km",
	}
	for in, want := range cases {
		if got := RoughDistanceLabel(in); got != want {
			t.Errorf("RoughDistanceLabel(%v) = %q, want %q", in, got, want)
		}
	}
}
