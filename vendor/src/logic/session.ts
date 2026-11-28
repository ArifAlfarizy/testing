// Session state machine for the vendor app. Pure, so every transition is tested.

export type Mode = 'roaming' | 'staying'

export interface ServerSession {
  id: string
  mode: Mode
  state: 'active' | 'paused' | 'finished' | 'expired'
  expires_at: string
  started_at: string
  on_map: boolean
}

export type SessionState =
  | { status: 'none' }
  | { status: 'active' | 'paused'; id: string; mode: Mode; expiresAt: string; pausedBy?: 'vendor' | 'permission' }
  | { status: 'ended'; reason: 'finished' | 'expired' }

export type SessionEvent =
  | { type: 'server'; session: ServerSession | null } // any fresh copy from the API
  | { type: 'pause'; by: 'vendor' | 'permission' }
  | { type: 'resume' }
  | { type: 'finish' }
  | { type: 'expired' } // the server said the session is over, or time ran out
  | { type: 'reset' } // back to the start screen

export const initialSession: SessionState = { status: 'none' }

export function sessionReducer(state: SessionState, event: SessionEvent): SessionState {
  switch (event.type) {
    case 'server': {
      const s = event.session
      if (!s) return state.status === 'ended' ? state : { status: 'none' }
      if (s.state === 'finished') return { status: 'ended', reason: 'finished' }
      if (s.state === 'expired') return { status: 'ended', reason: 'expired' }
      const pausedBy = s.state === 'paused' && (state.status === 'active' || state.status === 'paused') ? state.pausedBy ?? 'vendor' : undefined
      return { status: s.state, id: s.id, mode: s.mode, expiresAt: s.expires_at, ...(pausedBy ? { pausedBy } : {}) }
    }
    case 'pause':
      return state.status === 'active' ? { ...state, status: 'paused', pausedBy: event.by } : state
    case 'resume':
      if (state.status !== 'paused') return state
      return { status: 'active', id: state.id, mode: state.mode, expiresAt: state.expiresAt }
    case 'finish':
      return state.status === 'active' || state.status === 'paused' ? { status: 'ended', reason: 'finished' } : state
    case 'expired':
      return state.status === 'active' || state.status === 'paused' ? { status: 'ended', reason: 'expired' } : state
    case 'reset':
      return state.status === 'ended' || state.status === 'none' ? { status: 'none' } : state
  }
}

/** Location may be sent only while sharing is on. */
export function isSharing(s: SessionState): boolean {
  return s.status === 'active'
}

export function isOpen(s: SessionState): s is Extract<SessionState, { status: 'active' | 'paused' }> {
  return s.status === 'active' || s.status === 'paused'
}

/** Milliseconds left before expiry, never negative. */
export function remainingMs(expiresAt: string, now: number): number {
  return Math.max(0, Date.parse(expiresAt) - now)
}
