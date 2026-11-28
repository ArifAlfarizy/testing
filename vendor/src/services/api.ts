import type { Mode, ServerSession } from '../logic/session'

/** Set EXPO_PUBLIC_API_BASE_URL at build time (see .env.example). 10.0.2.2 is the
 * Android emulator's address for the computer running it. */
export const API_BASE_URL = (process.env.EXPO_PUBLIC_API_BASE_URL ?? 'http://10.0.2.2:8787').replace(/\/$/, '')

export const CONNECTION_MESSAGE = 'Belum terhubung ke server. Periksa sinyal atau data seluler, lalu coba lagi.'

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message)
  }
  get isConnection(): boolean {
    return this.status === 0 || this.status === 502 || this.status === 503 || this.status === 504
  }
}

export interface VendorProfile {
  code: string
  shop_name: string
  goods: string
  status: 'pending' | 'approved' | 'rejected'
  visibility: 'followers' | 'everyone'
  synthetic: boolean
  share_path: string
}

export interface PublicConfig {
  grid_cell_m: number
  roaming_interval_min_sec: number
  roaming_interval_max_sec: number
  staying_options_min: number[]
}

type TokenSource = () => Promise<string | null>

export async function request<T>(path: string, token: TokenSource, init: { method?: string; body?: unknown; timeoutMs?: number } = {}): Promise<T> {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), init.timeoutMs ?? 20_000)
  const headers: Record<string, string> = {}
  if (init.body !== undefined) headers['Content-Type'] = 'application/json'
  const t = await token()
  if (t) headers.Authorization = `Bearer ${t}`
  let res: Response
  try {
    res = await fetch(API_BASE_URL + path, {
      method: init.method ?? 'GET',
      headers,
      body: init.body === undefined ? undefined : JSON.stringify(init.body),
      signal: controller.signal,
    })
  } catch {
    throw new ApiError(0, controller.signal.aborted ? 'timeout' : 'network', CONNECTION_MESSAGE)
  } finally {
    clearTimeout(timer)
  }
  if (res.status === 204) return undefined as T
  const data: unknown = await res.json().catch(() => null)
  if (!res.ok) {
    const e = (data as { error?: { code?: string; message?: string } } | null)?.error
    throw new ApiError(res.status, e?.code ?? `http_${res.status}`, e?.message ?? CONNECTION_MESSAGE)
  }
  return data as T
}

export function vendorApi(token: TokenSource) {
  const r = <T,>(path: string, init?: Parameters<typeof request>[2]) => request<T>(path, token, init)
  return {
    health: () => r<{ status: string }>('/healthz', { timeoutMs: 25_000 }),
    config: () => r<PublicConfig>('/api/v1/config'),
    register: (shop_name: string, goods: string, password: string) =>
      r<{ token: string; vendor: VendorProfile }>('/api/v1/vendor/register', { method: 'POST', body: { shop_name, goods, password } }),
    login: (shop_name: string, password: string) =>
      r<{ token: string; vendor: VendorProfile }>('/api/v1/vendor/login', { method: 'POST', body: { shop_name, password } }),
    logout: () => r<void>('/api/v1/vendor/logout', { method: 'POST' }),
    me: () => r<VendorProfile>('/api/v1/vendor/me'),
    setVisibility: (visibility: 'followers' | 'everyone') => r<VendorProfile>('/api/v1/vendor/me/visibility', { method: 'PUT', body: { visibility } }),
    start: (mode: Mode, stayMinutes?: number) =>
      r<{ session: ServerSession }>('/api/v1/vendor/sessions', { method: 'POST', body: stayMinutes ? { mode, stay_minutes: stayMinutes } : { mode } }),
    current: () => r<{ session: ServerSession }>('/api/v1/vendor/sessions/current'),
    pause: (id: string) => r<{ session: ServerSession }>(`/api/v1/vendor/sessions/${id}/pause`, { method: 'POST' }),
    resume: (id: string) => r<{ session: ServerSession }>(`/api/v1/vendor/sessions/${id}/resume`, { method: 'POST' }),
    changeMode: (id: string, mode: Mode, stayMinutes?: number) =>
      r<{ session: ServerSession }>(`/api/v1/vendor/sessions/${id}/mode`, { method: 'PUT', body: stayMinutes ? { mode, stay_minutes: stayMinutes } : { mode } }),
    finish: (id: string) => r<{ session: ServerSession }>(`/api/v1/vendor/sessions/${id}/finish`, { method: 'POST' }),
    location: (id: string, body: { lat: number; lng: number; seq: number; recorded_at: string }) =>
      r<{ accepted: boolean; session: ServerSession }>(`/api/v1/vendor/sessions/${id}/location`, { method: 'POST', body }),
    followersNearby: (id: string) => r<{ nearby: number; has_location: boolean }>(`/api/v1/vendor/sessions/${id}/followers-nearby`),
  }
}

export type VendorApi = ReturnType<typeof vendorApi>
