import type { Api } from '../api/client'

export function urlBase64ToUint8Array(base64: string): Uint8Array<ArrayBuffer> {
  const padding = '='.repeat((4 - (base64.length % 4)) % 4)
  const raw = atob((base64 + padding).replace(/-/g, '+').replace(/_/g, '/'))
  const out = new Uint8Array(new ArrayBuffer(raw.length))
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
  return out
}

export type EnableResult = 'enabled' | 'denied' | 'unsupported' | 'failed'

/** Must be called from a user gesture: it may show the permission prompt. */
export async function enablePush(api: Api, vapidPublicKey: string): Promise<EnableResult> {
  if (!('Notification' in window) || !('serviceWorker' in navigator) || !('PushManager' in window)) return 'unsupported'
  const permission = await Notification.requestPermission()
  if (permission !== 'granted') return 'denied'
  try {
    const reg = await navigator.serviceWorker.ready
    const existing = await reg.pushManager.getSubscription()
    const sub =
      existing ??
      (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: urlBase64ToUint8Array(vapidPublicKey) }))
    await api.savePushSubscription(sub.toJSON())
    return 'enabled'
  } catch {
    return 'failed'
  }
}

export async function disablePush(api: Api): Promise<void> {
  if (!('serviceWorker' in navigator)) return
  const reg = await navigator.serviceWorker.ready
  const sub = await reg.pushManager.getSubscription()
  if (!sub) return
  await api.deletePushSubscription(sub.endpoint)
  await sub.unsubscribe()
}

/** Whether this browser already has an active subscription with permission. */
export async function pushIsOn(): Promise<boolean> {
  if (!('Notification' in window) || Notification.permission !== 'granted' || !('serviceWorker' in navigator)) return false
  const reg = await navigator.serviceWorker.getRegistration()
  if (!reg || !('pushManager' in reg)) return false
  return (await reg.pushManager.getSubscription()) !== null
}

export function registerServiceWorker(sw: ServiceWorkerContainer | undefined = navigator.serviceWorker): Promise<ServiceWorkerRegistration | null> {
  if (!sw) return Promise.resolve(null)
  return sw.register('/sw.js', { scope: '/' }).catch(() => null)
}
