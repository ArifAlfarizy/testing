// The resident's login is kept in localStorage on this device only.
const KEY = 'kakilima.resident'

export interface StoredResident {
  token: string
  nickname: string
  expiresAt: string
}

export function loadResident(storage: Storage = localStorage): StoredResident | null {
  try {
    const raw = storage.getItem(KEY)
    if (!raw) return null
    const v = JSON.parse(raw) as StoredResident
    if (!v.token || !v.nickname || Date.parse(v.expiresAt) <= Date.now()) {
      storage.removeItem(KEY)
      return null
    }
    return v
  } catch {
    return null
  }
}

export function saveResident(v: StoredResident, storage: Storage = localStorage): void {
  storage.setItem(KEY, JSON.stringify(v))
}

export function clearResident(storage: Storage = localStorage): void {
  storage.removeItem(KEY)
}

// The current token, read by the API client on every request.
let currentToken: string | null = null

export const tokenStore = {
  get: (): string | null => currentToken,
  set: (t: string | null): void => {
    currentToken = t
  },
}
