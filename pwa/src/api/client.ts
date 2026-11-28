import { API_BASE_URL } from '../config'
import type {
  FollowedVendor,
  HomeArea,
  MapVendor,
  PublicConfig,
  PublicProfile,
  QuietHours,
  ResidentAuth,
} from './types'

/** ApiError carries the stable error code from the API, or "network"/"timeout". */
export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }

  get isConnection(): boolean {
    return this.code === 'network' || this.code === 'timeout' || this.status === 502 || this.status === 503 || this.status === 504
  }
}

export const CONNECTION_MESSAGE = 'Tidak bisa terhubung ke server. Periksa koneksi internet, lalu coba lagi.'

type TokenSource = () => string | null

export interface RequestOptions {
  method?: string
  body?: unknown
  auth?: boolean
  timeoutMs?: number
  signal?: AbortSignal
}

export class Api {
  private readonly base: string
  private readonly token: TokenSource
  private readonly fetchImpl: typeof fetch

  constructor(base: string, token: TokenSource, fetchImpl: typeof fetch = (...args) => fetch(...args)) {
    this.base = base
    this.token = token
    this.fetchImpl = fetchImpl
  }

  async request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
    const headers: Record<string, string> = {}
    if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
    const token = opts.auth === false ? null : this.token()
    if (token) headers.Authorization = `Bearer ${token}`

    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), opts.timeoutMs ?? 20_000)
    const onAbort = () => controller.abort()
    opts.signal?.addEventListener('abort', onAbort)
    let res: Response
    try {
      res = await this.fetchImpl(this.base + path, {
        method: opts.method ?? 'GET',
        headers,
        body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
        signal: controller.signal,
      })
    } catch {
      if (opts.signal?.aborted) throw new ApiError(0, 'aborted', 'Permintaan dibatalkan.')
      throw new ApiError(0, controller.signal.aborted ? 'timeout' : 'network', CONNECTION_MESSAGE)
    } finally {
      clearTimeout(timer)
      opts.signal?.removeEventListener('abort', onAbort)
    }
    if (res.status === 204) return undefined as T
    let data: unknown = null
    try {
      data = await res.json()
    } catch {
      data = null
    }
    if (!res.ok) {
      const err = (data as { error?: { code?: string; message?: string } } | null)?.error
      throw new ApiError(res.status, err?.code ?? 'http_' + res.status, err?.message ?? CONNECTION_MESSAGE)
    }
    return data as T
  }

  health(signal?: AbortSignal) {
    return this.request<{ status: string }>('/healthz', { auth: false, timeoutMs: 25_000, signal })
  }
  config() {
    return this.request<PublicConfig>('/api/v1/config', { auth: false })
  }
  mapVendors(bbox: string, signal?: AbortSignal) {
    return this.request<{ vendors: MapVendor[]; server_time: string }>(
      '/api/v1/map/vendors?bbox=' + encodeURIComponent(bbox),
      { signal },
    )
  }
  profile(code: string) {
    return this.request<PublicProfile>('/api/v1/vendors/' + encodeURIComponent(code), { auth: false })
  }
  register(nickname: string, password: string) {
    return this.request<ResidentAuth>('/api/v1/resident/register', { method: 'POST', body: { nickname, password }, auth: false })
  }
  login(nickname: string, password: string) {
    return this.request<ResidentAuth>('/api/v1/resident/login', { method: 'POST', body: { nickname, password }, auth: false })
  }
  logout() {
    return this.request<void>('/api/v1/resident/logout', { method: 'POST' })
  }
  follows() {
    return this.request<{ follows: FollowedVendor[] }>('/api/v1/me/follows')
  }
  follow(code: string) {
    return this.request<{ follow: PublicProfile }>('/api/v1/me/follows/' + encodeURIComponent(code), { method: 'PUT' })
  }
  unfollow(code: string) {
    return this.request<void>('/api/v1/me/follows/' + encodeURIComponent(code), { method: 'DELETE' })
  }
  mute(code: string, muted: boolean) {
    return this.request<{ muted: boolean }>('/api/v1/me/follows/' + encodeURIComponent(code) + '/mute', {
      method: 'PUT',
      body: { muted },
    })
  }
  homeArea() {
    return this.request<{ home_area: HomeArea | null }>('/api/v1/me/home-area')
  }
  saveHomeArea(lat: number, lng: number, radius_m: number) {
    return this.request<{ home_area: HomeArea }>('/api/v1/me/home-area', { method: 'PUT', body: { lat, lng, radius_m } })
  }
  quietHours() {
    return this.request<{ quiet_hours: QuietHours | null }>('/api/v1/me/quiet-hours')
  }
  saveQuietHours(start: string, end: string) {
    return this.request<{ quiet_hours: QuietHours }>('/api/v1/me/quiet-hours', { method: 'PUT', body: { start, end } })
  }
  deleteQuietHours() {
    return this.request<void>('/api/v1/me/quiet-hours', { method: 'DELETE' })
  }
  savePushSubscription(sub: PushSubscriptionJSON) {
    return this.request<{ subscribed: boolean }>('/api/v1/me/push-subscriptions', { method: 'POST', body: sub })
  }
  deletePushSubscription(endpoint: string) {
    return this.request<void>('/api/v1/me/push-subscriptions', { method: 'DELETE', body: { endpoint } })
  }
}

export function createApi(token: TokenSource): Api {
  return new Api(API_BASE_URL, token)
}
