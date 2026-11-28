import { describe, expect, it } from 'vitest'
import { cellBounds, snapToCell } from './grid'

// Reference values printed by the Go implementation (api/internal/geo).
// The PWA, vendor app and server must agree on every cell.
const fromGo: [number, number, number, number][] = [
  [-6.307512345, 106.796123456, -6.3081228, 106.795133],
  [-6.308, 106.796, -6.3081228, 106.795133],
  [-6.2, 106.9, -6.2002044, 106.9010308],
  [0, 0, 0.0006096, 9.5e-5],
  [51.5, -0.12, 51.5001902, -0.1195416],
  [-33.86, 151.2, -33.8610504, 151.1987377],
]

describe('snapToCell', () => {
  it.each(fromGo)('matches Go for %f, %f', (lat, lng, wantLat, wantLng) => {
    expect(snapToCell(lat, lng, 250)).toEqual({ lat: wantLat, lng: wantLng })
  })

  it('supports other cell sizes like Go', () => {
    expect(snapToCell(-6.3, 106.8, 100)).toEqual({ lat: -6.2998041, lng: 106.7998071 })
  })

  it('is idempotent', () => {
    for (let i = 0; i < 500; i++) {
      const c = snapToCell(-6.4 + Math.random() * 0.2, 106.7 + Math.random() * 0.2, 250)
      expect(snapToCell(c.lat, c.lng, 250)).toEqual(c)
    }
  })

  it('cell bounds surround the centre', () => {
    const [[s, w], [n, e]] = cellBounds(-6.3081228, 106.795133, 250)
    expect(s).toBeLessThan(-6.3081228)
    expect(n).toBeGreaterThan(-6.3081228)
    expect(w).toBeLessThan(106.795133)
    expect(e).toBeGreaterThan(106.795133)
  })
})
