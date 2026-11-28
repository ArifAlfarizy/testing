import { describe, expect, it } from 'vitest'
import { CODE_PATTERN, modeLabel, normalizeCode, updatedLabel } from './text'

describe('labels', () => {
  it('describes staying and roaming vendors', () => {
    expect(modeLabel({ mode: 'staying', staying_until_local: '14:30' })).toBe('Mangkal sampai sekitar 14:30')
    expect(modeLabel({ mode: 'roaming', staying_until_local: null })).toBe('Keliling')
  })

  it('describes the last update', () => {
    const now = Date.parse('2026-11-27T03:10:00Z')
    expect(updatedLabel('2026-11-27T03:09:40Z', now)).toBe('Diperbarui baru saja')
    expect(updatedLabel('2026-11-27T03:06:00Z', now)).toBe('Diperbarui 4 menit lalu')
    expect(updatedLabel('2026-11-27T01:00:00Z', now)).toBe('Diperbarui 2 jam lalu')
    expect(updatedLabel(null, now)).toBe('')
  })

  it('normalizes typed vendor codes', () => {
    expect(normalizeCode(' dmb ks2 ')).toBe('DMBKS2')
    expect(CODE_PATTERN.test('DMBKS2')).toBe(true)
    expect(CODE_PATTERN.test('DMBKI1')).toBe(false) // I and 1 are never used
  })
})
