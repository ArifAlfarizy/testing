// Adaptive Roaming interval. Mirrors api/internal/roaming (Go).
// Moving into a new cell resets the wait to the minimum; staying in the same
// cell stretches it by GROWTH up to the maximum.

export const GROWTH = 1.5

export interface Limits {
  minMs: number
  maxMs: number
}

export function nextInterval(prevMs: number, movedCell: boolean, l: Limits): number {
  if (movedCell || prevMs <= 0) return l.minMs
  return Math.min(l.maxMs, Math.max(l.minMs, prevMs * GROWTH))
}

/** A cell change is sent once the minimum has passed; otherwise the current interval applies. */
export function shouldSend(sinceLastMs: number, intervalMs: number, cellChanged: boolean, l: Limits): boolean {
  return cellChanged ? sinceLastMs >= l.minMs : sinceLastMs >= intervalMs
}
