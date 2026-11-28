// Package demo defines the synthetic data shared by the seed and the simulator.
// Every name is invented. Vendors are flagged is_synthetic and their names
// contain "Demo" so they are never mistaken for real accounts.
package demo

import (
	"math"

	"kakilima/api/internal/geo"
)

// DefaultCenter is the reference point in Pondok Labu, Cilandak, Jakarta
// Selatan. Override with SEED_CENTER_LAT and SEED_CENTER_LNG.
var DefaultCenter = geo.Point{Lat: -6.3080, Lng: 106.7960}

// Vendor is a synthetic vendor.
type Vendor struct {
	Code       string
	ShopName   string
	Goods      string
	Status     string
	Visibility string
	// Route is a closed loop of offsets in meters (east, north) from the center.
	Route [][2]float64
}

// Resident is a synthetic resident.
type Resident struct {
	Nickname string
	Home     [2]float64 // offset in meters (east, north)
	RadiusM  int
	Follows  []string // vendor codes
	Muted    []string
}

// Vendors are the synthetic vendors. One stays pending to demonstrate that
// pending accounts are invisible.
var Vendors = []Vendor{
	{Code: "DMBKS2", ShopName: "Bakso Demo Mang Ujang", Goods: "Bakso urat dan mi ayam", Status: "approved", Visibility: "everyone",
		Route: [][2]float64{{-900, -700}, {-300, -700}, {300, -400}, {600, 0}, {300, 500}, {-300, 600}, {-800, 100}}},
	{Code: "DMSTE3", ShopName: "Sate Demo Bu Tini", Goods: "Sate ayam dan lontong", Status: "approved", Visibility: "followers",
		Route: [][2]float64{{900, 800}, {400, 300}, {0, 0}, {-400, -300}, {-100, -800}, {500, -300}}},
	{Code: "DMRTK4", ShopName: "Roti Keliling Demo", Goods: "Roti manis dan susu kedelai", Status: "approved", Visibility: "everyone",
		Route: [][2]float64{{-1000, 900}, {-500, 400}, {-200, 100}, {200, 200}, {700, 700}, {0, 1100}}},
	{Code: "DMSYR5", ShopName: "Sayur Demo Pak Darto", Goods: "Sayur segar dan bumbu dapur", Status: "approved", Visibility: "followers",
		Route: [][2]float64{{1100, -900}, {600, -500}, {150, -150}, {-300, 200}, {200, 600}, {800, 0}}},
	{Code: "DMKPZ6", ShopName: "Kopi Sepeda Demo", Goods: "Kopi susu dan teh manis", Status: "pending", Visibility: "followers",
		Route: [][2]float64{{0, -1000}, {0, 1000}}},
}

// Residents are the synthetic residents.
var Residents = []Resident{
	{Nickname: "Demo Rina", Home: [2]float64{-150, 80}, RadiusM: 500, Follows: []string{"DMBKS2", "DMSTE3", "DMRTK4"}},
	{Nickname: "Demo Andi", Home: [2]float64{350, -250}, RadiusM: 300, Follows: []string{"DMBKS2", "DMSYR5"}},
	{Nickname: "Demo Sari", Home: [2]float64{-600, 500}, RadiusM: 800, Follows: []string{"DMRTK4", "DMSTE3"}, Muted: []string{"DMSTE3"}},
	{Nickname: "Demo Budi", Home: [2]float64{700, 600}, RadiusM: 500, Follows: []string{"DMSTE3", "DMSYR5"}},
}

// Offset moves a point by east and north meters.
func Offset(center geo.Point, east, north float64) geo.Point {
	dLat := north / (geo.EarthRadiusMeters * math.Pi / 180)
	dLng := east / (geo.EarthRadiusMeters * math.Pi / 180 * math.Cos(center.Lat*math.Pi/180))
	return geo.Point{Lat: center.Lat + dLat, Lng: center.Lng + dLng}
}

// Walker moves along a closed route at a fixed step length.
type Walker struct {
	points []geo.Point
	leg    int
	pos    geo.Point
}

// NewWalker starts at the first point of the route.
func NewWalker(center geo.Point, route [][2]float64) *Walker {
	pts := make([]geo.Point, len(route))
	for i, r := range route {
		pts[i] = Offset(center, r[0], r[1])
	}
	return &Walker{points: pts, pos: pts[0]}
}

// Position is the current point.
func (w *Walker) Position() geo.Point { return w.pos }

// Step advances by meters along the route, wrapping around at the end.
func (w *Walker) Step(meters float64) geo.Point {
	for meters > 0 && len(w.points) > 1 {
		target := w.points[(w.leg+1)%len(w.points)]
		d := geo.Haversine(w.pos, target)
		if d <= meters {
			w.pos = target
			w.leg = (w.leg + 1) % len(w.points)
			meters -= d
			continue
		}
		f := meters / d
		w.pos = geo.Point{Lat: w.pos.Lat + (target.Lat-w.pos.Lat)*f, Lng: w.pos.Lng + (target.Lng-w.pos.Lng)*f}
		meters = 0
	}
	return w.pos
}
