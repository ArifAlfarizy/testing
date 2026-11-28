// Runs the real public/sw.js in a sandbox with fake service worker globals.
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { runInNewContext } from 'node:vm'
import { describe, expect, it, vi } from 'vitest'

type Listener = (event: Record<string, unknown>) => void

function loadWorker(windows: { url: string; focus: () => Promise<void>; postMessage: (m: unknown) => void }[] = []) {
  const listeners: Record<string, Listener> = {}
  const showNotification = vi.fn().mockResolvedValue(undefined)
  const openWindow = vi.fn().mockResolvedValue(undefined)
  const fetchMock = vi.fn().mockResolvedValue({ ok: true })
  const self = {
    location: { origin: 'https://kakilima.example' },
    addEventListener: (type: string, fn: Listener) => {
      listeners[type] = fn
    },
    registration: { showNotification },
    clients: { matchAll: vi.fn().mockResolvedValue(windows), openWindow, claim: vi.fn() },
    skipWaiting: vi.fn(),
  }
  const code = readFileSync(resolve(__dirname, '../../public/sw.js'), 'utf8')
  runInNewContext(code, { self, fetch: fetchMock, caches: {}, URL, Response, JSON, Promise, Date, console })

  async function dispatch(type: string, event: Record<string, unknown>) {
    const pending: Promise<unknown>[] = []
    listeners[type]({ ...event, waitUntil: (p: Promise<unknown>) => pending.push(p) })
    await Promise.all(pending)
  }
  return { listeners, dispatch, showNotification, openWindow, fetchMock }
}

const pushEvent = (payload: unknown) => ({ data: { json: () => payload, text: () => JSON.stringify(payload) } })

describe('service worker', () => {
  it('registers push, notificationclick, install, activate and fetch handlers', () => {
    const { listeners } = loadWorker()
    expect(Object.keys(listeners).sort()).toEqual(['activate', 'fetch', 'install', 'notificationclick', 'push'])
  })

  it('shows a notification for every push', async () => {
    const w = loadWorker()
    await w.dispatch(
      'push',
      pushEvent({ type: 'vendor_near', title: 'Bakso ada di dekat rumah', body: 'Sekitar 300 m', url: '/?v=DMBKS2', tag: 'vendor-DMBKS2', vendor_code: 'DMBKS2' }),
    )
    expect(w.showNotification).toHaveBeenCalledOnce()
    const [title, options] = w.showNotification.mock.calls[0]
    expect(title).toBe('Bakso ada di dekat rumah')
    expect(options).toMatchObject({ body: 'Sekitar 300 m', tag: 'vendor-DMBKS2', data: { url: '/?v=DMBKS2', vendorCode: 'DMBKS2' } })
    expect(w.fetchMock).not.toHaveBeenCalled()
  })

  it('still shows a notification when the payload is not JSON', async () => {
    const w = loadWorker()
    await w.dispatch('push', {
      data: {
        json: () => {
          throw new Error('bad')
        },
        text: () => 'halo',
      },
    })
    expect(w.showNotification).toHaveBeenCalledWith('KAKILIMA', expect.objectContaining({ body: 'halo' }))
  })

  it('posts a receipt for test probes', async () => {
    const w = loadWorker()
    await w.dispatch('push', pushEvent({ type: 'probe', title: 'Uji', receipt_url: 'https://api.example/api/v1/test/push-probes/abc/receipt' }))
    expect(w.fetchMock).toHaveBeenCalledWith('https://api.example/api/v1/test/push-probes/abc/receipt', expect.objectContaining({ method: 'POST' }))
  })

  it('opens the map with the vendor selected when no window is open', async () => {
    const w = loadWorker()
    const close = vi.fn()
    await w.dispatch('notificationclick', { notification: { close, data: { url: '/?v=DMBKS2', vendorCode: 'DMBKS2' } } })
    expect(close).toHaveBeenCalled()
    expect(w.openWindow).toHaveBeenCalledWith('https://kakilima.example/?v=DMBKS2')
  })

  it('focuses an open window and tells it which vendor to select', async () => {
    const focus = vi.fn().mockResolvedValue(undefined)
    const postMessage = vi.fn()
    const w = loadWorker([{ url: 'https://kakilima.example/', focus, postMessage }])
    await w.dispatch('notificationclick', { notification: { close: vi.fn(), data: { url: '/?v=DMSTE3', vendorCode: 'DMSTE3' } } })
    expect(postMessage).toHaveBeenCalledWith({ type: 'open-vendor', code: 'DMSTE3' })
    expect(focus).toHaveBeenCalled()
    expect(w.openWindow).not.toHaveBeenCalled()
  })

  it('never navigates to another origin from a notification', async () => {
    const w = loadWorker()
    await w.dispatch('notificationclick', { notification: { close: vi.fn(), data: { url: 'https://evil.example/' } } })
    expect(w.openWindow).not.toHaveBeenCalled()
  })
})
