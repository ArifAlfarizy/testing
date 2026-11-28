import { initialSession, isOpen, isSharing, remainingMs, sessionReducer, type ServerSession, type SessionState } from '../session'

const server = (over: Partial<ServerSession> = {}): ServerSession => ({
  id: 's1',
  mode: 'roaming',
  state: 'active',
  expires_at: '2026-11-27T13:00:00Z',
  started_at: '2026-11-27T03:00:00Z',
  on_map: true,
  ...over,
})

const run = (events: Parameters<typeof sessionReducer>[1][], from: SessionState = initialSession) =>
  events.reduce(sessionReducer, from)

describe('session state machine', () => {
  it('goes active, paused, active, finished', () => {
    let s = run([{ type: 'server', session: server() }])
    expect(s).toMatchObject({ status: 'active', id: 's1', mode: 'roaming' })
    expect(isSharing(s)).toBe(true)

    s = sessionReducer(s, { type: 'pause', by: 'vendor' })
    expect(s).toMatchObject({ status: 'paused', pausedBy: 'vendor' })
    expect(isSharing(s)).toBe(false)
    expect(isOpen(s)).toBe(true)

    s = sessionReducer(s, { type: 'resume' })
    expect(s).toEqual({ status: 'active', id: 's1', mode: 'roaming', expiresAt: '2026-11-27T13:00:00Z' })

    s = sessionReducer(s, { type: 'finish' })
    expect(s).toEqual({ status: 'ended', reason: 'finished' })
    expect(isOpen(s)).toBe(false)
  })

  it('remembers that a pause was caused by a lost permission', () => {
    const s = run([{ type: 'server', session: server() }, { type: 'pause', by: 'permission' }, { type: 'server', session: server({ state: 'paused' }) }])
    expect(s).toMatchObject({ status: 'paused', pausedBy: 'permission' })
  })

  it('follows the server when it ends or expires the session', () => {
    expect(run([{ type: 'server', session: server() }, { type: 'server', session: server({ state: 'expired' }) }])).toEqual({
      status: 'ended',
      reason: 'expired',
    })
    expect(run([{ type: 'server', session: server({ state: 'finished' }) }])).toEqual({ status: 'ended', reason: 'finished' })
    expect(run([{ type: 'server', session: server() }, { type: 'expired' }])).toEqual({ status: 'ended', reason: 'expired' })
  })

  it('switching mode keeps the session and updates expiry', () => {
    const s = run([{ type: 'server', session: server() }, { type: 'server', session: server({ mode: 'staying', expires_at: '2026-11-27T04:00:00Z' }) }])
    expect(s).toMatchObject({ status: 'active', mode: 'staying', expiresAt: '2026-11-27T04:00:00Z' })
  })

  it('ignores events that do not apply', () => {
    expect(sessionReducer(initialSession, { type: 'pause', by: 'vendor' })).toBe(initialSession)
    expect(sessionReducer(initialSession, { type: 'resume' })).toBe(initialSession)
    expect(sessionReducer(initialSession, { type: 'finish' })).toBe(initialSession)
    const active = run([{ type: 'server', session: server() }])
    expect(sessionReducer(active, { type: 'resume' })).toBe(active)
    expect(sessionReducer(active, { type: 'reset' })).toBe(active) // cannot drop an open session
  })

  it('an ended session stays ended until reset, then starts fresh', () => {
    const ended = run([{ type: 'server', session: server() }, { type: 'finish' }])
    expect(sessionReducer(ended, { type: 'server', session: null })).toBe(ended)
    expect(sessionReducer(ended, { type: 'reset' })).toEqual({ status: 'none' })
  })

  it('reports remaining time, never negative', () => {
    const now = Date.parse('2026-11-27T12:30:00Z')
    expect(remainingMs('2026-11-27T13:00:00Z', now)).toBe(30 * 60_000)
    expect(remainingMs('2026-11-27T12:00:00Z', now)).toBe(0)
  })
})
