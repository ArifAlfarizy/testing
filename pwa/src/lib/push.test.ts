import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Api } from '../api/client'
import { enablePush, registerServiceWorker, urlBase64ToUint8Array } from './push'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('service worker registration', () => {
  it('registers /sw.js at the root scope', async () => {
    const register = vi.fn().mockResolvedValue({ scope: '/' })
    await registerServiceWorker({ register } as unknown as ServiceWorkerContainer)
    expect(register).toHaveBeenCalledWith('/sw.js', { scope: '/' })
  })

  it('does nothing when service workers are unavailable', async () => {
    expect(await registerServiceWorker(undefined)).toBeNull()
  })

  it('swallows registration errors so the app keeps working', async () => {
    const register = vi.fn().mockRejectedValue(new Error('blocked'))
    expect(await registerServiceWorker({ register } as unknown as ServiceWorkerContainer)).toBeNull()
  })
})

describe('enablePush', () => {
  const api = { savePushSubscription: vi.fn() } as unknown as Api

  it('reports unsupported browsers without prompting', async () => {
    vi.stubGlobal('Notification', undefined)
    // jsdom has no PushManager either.
    expect(await enablePush(api, 'key')).toBe('unsupported')
  })

  it('stops when the person denies permission', async () => {
    const requestPermission = vi.fn().mockResolvedValue('denied')
    vi.stubGlobal('Notification', { requestPermission, permission: 'default' })
    vi.stubGlobal('PushManager', function PushManager() {})
    Object.defineProperty(navigator, 'serviceWorker', { configurable: true, value: { ready: Promise.resolve({}) } })
    expect(await enablePush(api, 'key')).toBe('denied')
    expect(requestPermission).toHaveBeenCalledOnce()
    expect(api.savePushSubscription).not.toHaveBeenCalled()
  })

  it('subscribes with the VAPID key and sends the subscription to the API', async () => {
    const json = { endpoint: 'https://fcm.googleapis.com/x', keys: { p256dh: 'a', auth: 'b' } }
    const subscribe = vi.fn().mockResolvedValue({ toJSON: () => json })
    vi.stubGlobal('Notification', { requestPermission: vi.fn().mockResolvedValue('granted'), permission: 'default' })
    vi.stubGlobal('PushManager', function PushManager() {})
    Object.defineProperty(navigator, 'serviceWorker', {
      configurable: true,
      value: { ready: Promise.resolve({ pushManager: { getSubscription: vi.fn().mockResolvedValue(null), subscribe } }) },
    })
    const save = vi.fn().mockResolvedValue({ subscribed: true })
    expect(await enablePush({ savePushSubscription: save } as unknown as Api, 'BEl62iUYgUivxIkv69yViEuiBIa')).toBe('enabled')
    expect(subscribe.mock.calls[0][0].userVisibleOnly).toBe(true)
    expect(save).toHaveBeenCalledWith(json)
  })
})

it('decodes base64url VAPID keys', () => {
  expect(Array.from(urlBase64ToUint8Array('AQID_w'))).toEqual([1, 2, 3, 255])
})
