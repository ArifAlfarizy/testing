import { sameCell, snapToCell } from '../grid'
import { clockWIB, durationText, stayOptionLabel } from '../text'

// Reference values printed by the Go implementation (api/internal/geo).
const fromGo: [number, number, number, number][] = [
  [-6.307512345, 106.796123456, -6.3081228, 106.795133],
  [-6.2, 106.9, -6.2002044, 106.9010308],
  [51.5, -0.12, 51.5001902, -0.1195416],
]

describe('grid', () => {
  it.each(fromGo)('rounds %f,%f on the phone exactly like the server', (lat, lng, wl, wg) => {
    expect(snapToCell(lat, lng, 250)).toEqual({ lat: wl, lng: wg })
  })
  it('compares cells', () => {
    expect(sameCell(null, { lat: 1, lng: 2 })).toBe(false)
    expect(sameCell({ lat: 1, lng: 2 }, { lat: 1, lng: 2 })).toBe(true)
  })
})

describe('text', () => {
  it('formats WIB clock times', () => {
    expect(clockWIB('2026-11-27T07:05:00Z')).toBe('14:05')
    expect(clockWIB('2026-11-27T17:30:00Z')).toBe('00:30')
  })
  it('formats durations', () => {
    expect(durationText(30_000)).toBe('kurang dari 1 menit')
    expect(durationText(45 * 60_000)).toBe('45 menit')
    expect(durationText(120 * 60_000)).toBe('2 jam')
    expect(durationText(80 * 60_000)).toBe('1 jam 20 menit')
  })
  it('labels stay options', () => {
    expect([30, 60, 120, 180].map(stayOptionLabel)).toEqual(['30 menit', '1 jam', '2 jam', '3 jam'])
  })
})
