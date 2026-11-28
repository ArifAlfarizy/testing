// Bounded queue of location updates waiting to be sent while offline. Old
// entries are dropped: a stale position is worse than none on a live map.

export interface QueuedUpdate {
  sessionId: string
  seq: number
  lat: number
  lng: number
  recordedAt: string // ISO time the phone took the position
}

export const QUEUE_MAX = 5
/** Must stay below the server's LOCATION_MAX_AGE_SEC (900 s by default). */
export const QUEUE_MAX_AGE_MS = 10 * 60 * 1000

/** Keeps only fresh entries of the current session, newest QUEUE_MAX. */
export function prune(queue: QueuedUpdate[], sessionId: string, now: number): QueuedUpdate[] {
  return queue
    .filter((u) => u.sessionId === sessionId && now - Date.parse(u.recordedAt) <= QUEUE_MAX_AGE_MS)
    .sort((a, b) => a.seq - b.seq)
    .slice(-QUEUE_MAX)
}

export function enqueue(queue: QueuedUpdate[], u: QueuedUpdate, now: number): QueuedUpdate[] {
  return prune([...queue, u], u.sessionId, now)
}

export type SendOutcome = 'sent' | 'retry' | 'drop' | 'session_over'

/** Classifies an API answer to a location update. */
export function outcomeFor(status: number, code: string | null): SendOutcome {
  if (status >= 200 && status < 300) return 'sent'
  if (status === 0 || status === 408 || status === 429 || status >= 500) return 'retry'
  if (code === 'session_ended' || code === 'session_expired' || code === 'session_not_found') return 'session_over'
  return 'drop' // e.g. location_stale or session_paused: resending will not help
}
