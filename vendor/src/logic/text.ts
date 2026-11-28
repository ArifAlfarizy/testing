// Indonesian labels. Times are shown in WIB (UTC+7, Asia/Jakarta has no DST),
// computed by hand so they do not depend on the phone's Intl support.

const WIB_OFFSET_MS = 7 * 60 * 60 * 1000

export function clockWIB(iso: string): string {
  const d = new Date(Date.parse(iso) + WIB_OFFSET_MS)
  const hh = String(d.getUTCHours()).padStart(2, '0')
  const mm = String(d.getUTCMinutes()).padStart(2, '0')
  return `${hh}:${mm}`
}

/** "1 jam 20 menit", "45 menit", "kurang dari 1 menit". */
export function durationText(ms: number): string {
  const totalMin = Math.floor(ms / 60000)
  if (totalMin < 1) return 'kurang dari 1 menit'
  const h = Math.floor(totalMin / 60)
  const m = totalMin % 60
  if (h === 0) return `${m} menit`
  if (m === 0) return `${h} jam`
  return `${h} jam ${m} menit`
}

export function stayOptionLabel(minutes: number): string {
  return minutes < 60 ? `${minutes} menit` : minutes % 60 === 0 ? `${minutes / 60} jam` : durationText(minutes * 60000)
}

export function modeName(mode: 'roaming' | 'staying'): string {
  return mode === 'roaming' ? 'Jalan keliling' : 'Mangkal'
}
