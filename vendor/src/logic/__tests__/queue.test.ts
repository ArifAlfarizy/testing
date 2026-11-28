import { enqueue, outcomeFor, prune, QUEUE_MAX, QUEUE_MAX_AGE_MS, type QueuedUpdate } from '../queue'

const now = Date.parse('2026-11-27T03:00:00Z')
const u = (seq: number, ageMs = 0, sessionId = 's1'): QueuedUpdate => ({
  sessionId,
  seq,
  lat: -6.3,
  lng: 106.8,
  recordedAt: new Date(now - ageMs).toISOString(),
})

describe('offline queue', () => {
  it('keeps at most QUEUE_MAX newest entries in order', () => {
    let q: QueuedUpdate[] = []
    for (let i = 1; i <= 8; i++) q = enqueue(q, u(i), now)
    expect(q.map((x) => x.seq)).toEqual([4, 5, 6, 7, 8])
    expect(q).toHaveLength(QUEUE_MAX)
  })

  it('drops stale entries', () => {
    const q = prune([u(1, QUEUE_MAX_AGE_MS + 1), u(2, 1000)], 's1', now)
    expect(q.map((x) => x.seq)).toEqual([2])
  })

  it('drops entries of an older session', () => {
    expect(prune([u(1, 0, 'old'), u(2)], 's1', now).map((x) => x.sessionId)).toEqual(['s1'])
  })
})

describe('outcomeFor', () => {
  it.each([
    [200, null, 'sent'],
    [0, 'network', 'retry'],
    [503, null, 'retry'],
    [429, 'login_locked', 'retry'],
    [409, 'session_ended', 'session_over'],
    [409, 'session_expired', 'session_over'],
    [404, 'session_not_found', 'session_over'],
    [409, 'session_paused', 'drop'],
    [422, 'location_stale', 'drop'],
  ])('status %d code %s -> %s', (status, code, want) => {
    expect(outcomeFor(status as number, code as string | null)).toBe(want)
  })
})
