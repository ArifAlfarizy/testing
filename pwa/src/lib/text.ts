import type { MapVendor } from '../api/types'

/** "Keliling" or "Mangkal sampai sekitar 10:30". */
export function modeLabel(v: Pick<MapVendor, 'mode' | 'staying_until_local'>): string {
  if (v.mode === 'staying' && v.staying_until_local) return `Mangkal sampai sekitar ${v.staying_until_local}`
  if (v.mode === 'staying') return 'Mangkal'
  return 'Keliling'
}

/** "Diperbarui baru saja" / "Diperbarui 4 menit lalu". */
export function updatedLabel(iso: string | null, now: number = Date.now()): string {
  if (!iso) return ''
  const minutes = Math.floor((now - Date.parse(iso)) / 60_000)
  if (minutes < 1) return 'Diperbarui baru saja'
  if (minutes < 60) return `Diperbarui ${minutes} menit lalu`
  return `Diperbarui ${Math.floor(minutes / 60)} jam lalu`
}

/** Six-character vendor code typed by a person: upper case, no spaces. */
export function normalizeCode(input: string): string {
  return input.replace(/\s+/g, '').toUpperCase()
}

export const CODE_PATTERN = /^[2-9A-HJ-NP-Z]{6}$/
