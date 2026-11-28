// Package geo holds distance and grid rounding. The same grid algorithm is
// implemented in the vendor app (vendor/src/logic/grid.ts) so that positions
// are rounded on the device first and again on the server.
package geo

import (
	"math"
	"strconv"
	"strings"
)

// EarthRadiusMeters is the mean Earth radius (IUGG).
const EarthRadiusMeters = 6371008.8

// metersPerDegreeLat is the length of one degree of latitude on the sphere above.
const metersPerDegreeLat = EarthRadiusMeters * math.Pi / 180

// Point is a WGS84 coordinate in degrees.
type Point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Valid reports whether p is a finite coordinate inside WGS84 bounds.
func (p Point) Valid() bool {
	return !math.IsNaN(p.Lat) && !math.IsNaN(p.Lng) &&
		p.Lat >= -90 && p.Lat <= 90 && p.Lng >= -180 && p.Lng <= 180
}

// Haversine returns the great-circle distance between a and b in meters.
func Haversine(a, b Point) float64 {
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	dLat := (b.Lat - a.Lat) * math.Pi / 180
	dLng := (b.Lng - a.Lng) * math.Pi / 180
	sinLat := math.Sin(dLat / 2)
	sinLng := math.Sin(dLng / 2)
	h := sinLat*sinLat + math.Cos(lat1)*math.Cos(lat2)*sinLng*sinLng
	return 2 * EarthRadiusMeters * math.Asin(math.Min(1, math.Sqrt(h)))
}

// Grid rounds points to the center of square-ish cells of a fixed size.
// Rows are bands of constant latitude height. Within a row the longitude step
// is computed at the row's center latitude, so cells stay roughly square.
type Grid struct {
	CellMeters float64
}

// Snap returns the center of the cell that contains p. Snap is idempotent:
// Snap(Snap(p)) == Snap(p).
func (g Grid) Snap(p Point) Point {
	dLat := g.CellMeters / metersPerDegreeLat
	row := math.Floor((p.Lat + 90) / dLat)
	centerLat := (row+0.5)*dLat - 90
	dLng := g.lngStep(centerLat)
	col := math.Floor((p.Lng + 180) / dLng)
	centerLng := (col+0.5)*dLng - 180
	return Point{Lat: round7(centerLat), Lng: round7(centerLng)}
}

// IsCellCenter reports whether p is exactly a cell center of this grid.
func (g Grid) IsCellCenter(p Point) bool {
	return g.Snap(p) == p
}

func (g Grid) lngStep(lat float64) float64 {
	c := math.Cos(lat * math.Pi / 180)
	if c < 1e-6 {
		c = 1e-6
	}
	return g.CellMeters / (metersPerDegreeLat * c)
}

// round7 trims float noise. 1e-7 degrees is about 1 cm, far below cell size,
// and keeps the value stable when it travels through JSON and back.
func round7(v float64) float64 {
	return math.Round(v*1e7) / 1e7
}

// BBox is a map viewport.
type BBox struct {
	MinLat, MinLng, MaxLat, MaxLng float64
}

// Contains reports whether p lies inside the box (inclusive).
func (b BBox) Contains(p Point) bool {
	return p.Lat >= b.MinLat && p.Lat <= b.MaxLat && p.Lng >= b.MinLng && p.Lng <= b.MaxLng
}

// RoughDistanceLabel turns a distance into coarse Indonesian text for
// notifications, never more precise than 100 m.
func RoughDistanceLabel(meters float64) string {
	switch {
	case meters < 150:
		return "sangat dekat"
	case meters < 1000:
		return "sekitar " + itoa(int(math.Round(meters/100))*100) + " m"
	default:
		km := math.Round(meters/100) / 10
		return "sekitar " + ftoa1(km) + " km"
	}
}

func itoa(v int) string { return strconv.Itoa(v) }

// ftoa1 formats with one decimal using a comma, as written in Indonesian.
func ftoa1(v float64) string {
	s := strconv.FormatFloat(v, 'f', 1, 64)
	s = strings.TrimSuffix(s, ".0")
	return strings.Replace(s, ".", ",", 1)
}
