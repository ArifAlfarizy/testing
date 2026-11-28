// Same algorithm as api/internal/geo (Grid.Snap). The PWA snaps the chosen
// home point before sending it; the server snaps again.
const EARTH_RADIUS_M = 6371008.8
const M_PER_DEG_LAT = (EARTH_RADIUS_M * Math.PI) / 180

const round7 = (v: number) => Math.round(v * 1e7) / 1e7

export function snapToCell(lat: number, lng: number, cellMeters: number): { lat: number; lng: number } {
  const dLat = cellMeters / M_PER_DEG_LAT
  const row = Math.floor((lat + 90) / dLat)
  const centerLat = (row + 0.5) * dLat - 90
  const cos = Math.max(Math.cos((centerLat * Math.PI) / 180), 1e-6)
  const dLng = cellMeters / (M_PER_DEG_LAT * cos)
  const col = Math.floor((lng + 180) / dLng)
  const centerLng = (col + 0.5) * dLng - 180
  return { lat: round7(centerLat), lng: round7(centerLng) }
}

/** Corners of the cell around a centre, for drawing the approximate area. */
export function cellBounds(lat: number, lng: number, cellMeters: number): [[number, number], [number, number]] {
  const dLat = cellMeters / M_PER_DEG_LAT
  const dLng = cellMeters / (M_PER_DEG_LAT * Math.max(Math.cos((lat * Math.PI) / 180), 1e-6))
  return [
    [lat - dLat / 2, lng - dLng / 2],
    [lat + dLat / 2, lng + dLng / 2],
  ]
}
