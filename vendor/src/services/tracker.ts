// Location sharing. Roaming runs a foreground service with a permanent
// notification and sends a grid cell on the adaptive interval. Staying put
// sends one cell and then runs nothing in the background.
import * as Location from 'expo-location'
import * as TaskManager from 'expo-task-manager'
import { sameCell, snapToCell } from '../logic/grid'
import { nextInterval, shouldSend } from '../logic/interval'
import { enqueue, outcomeFor, prune } from '../logic/queue'
import { ApiError, vendorApi } from './api'
import { getToken, loadQueue, loadTracking, saveQueue, saveTracking, type Tracking } from './storage'

export const LOCATION_TASK = 'kakilima-roaming-location'
const api = vendorApi(getToken)

// Serializes work on the shared tracking state (UI and background task run
// in the same JS thread while the app is open).
let chain: Promise<unknown> = Promise.resolve()
function locked<T>(fn: () => Promise<T>): Promise<T> {
  const next = chain.then(fn, fn)
  chain = next.catch(() => undefined)
  return next
}

/** Sends queued updates in order. Returns false while some are still waiting. */
export function flush(): Promise<boolean> {
  return locked(flushUnlocked)
}

async function flushUnlocked(): Promise<boolean> {
  const t = await loadTracking()
  if (!t) return true
  let queue = prune(await loadQueue(), t.sessionId, Date.now())
  while (queue.length > 0) {
    const u = queue[0]
    let status = 200
    let code: string | null = null
    try {
      await api.location(u.sessionId, { lat: u.lat, lng: u.lng, seq: u.seq, recorded_at: u.recordedAt })
    } catch (e) {
      status = e instanceof ApiError ? e.status : 0
      code = e instanceof ApiError ? e.code : null
    }
    const outcome = outcomeFor(status, code)
    if (outcome === 'retry') break
    queue = queue.slice(1)
    if (outcome === 'sent') t.lastSentAt = Date.now()
    if (outcome === 'session_over') {
      queue = []
      t.sessionOver = true
      t.sharing = false
      await stopBackground()
    }
  }
  await saveQueue(queue)
  await saveTracking(t)
  return queue.length === 0
}

/** Handles one position from the OS. force skips the interval check. */
export function handlePosition(loc: Location.LocationObject, force: boolean): Promise<void> {
  return locked(async () => {
    const t = await loadTracking()
    if (!t || !t.sharing || t.sessionOver) return
    const now = Date.now()
    // Rounded on the phone: the exact position never leaves this function.
    const cell = snapToCell(loc.coords.latitude, loc.coords.longitude, t.cellMeters)
    const changed = !sameCell(t.lastCell, cell)
    const limits = { minMs: t.minMs, maxMs: t.maxMs }
    if (!force && t.lastQueuedAt !== null && !shouldSend(now - t.lastQueuedAt, t.intervalMs, changed, limits)) return
    t.intervalMs = nextInterval(t.intervalMs, changed, limits)
    t.seq += 1
    t.lastCell = cell
    t.lastQueuedAt = now
    const queue = enqueue(await loadQueue(), {
      sessionId: t.sessionId,
      seq: t.seq,
      lat: cell.lat,
      lng: cell.lng,
      recordedAt: new Date(Math.min(loc.timestamp, now)).toISOString(),
    }, now)
    await saveQueue(queue)
    await saveTracking(t)
    await flushUnlocked()
  })
}

TaskManager.defineTask<{ locations: Location.LocationObject[] }>(LOCATION_TASK, async ({ data, error }) => {
  if (error || !data?.locations?.length) return
  await handlePosition(data.locations[data.locations.length - 1], false)
})

export type PermissionResult = 'ok' | 'services-off' | 'denied' | 'foreground-only'

/** Checks (and if allowed, asks for) what a mode needs. Roaming needs
 * "Allow all the time"; staying put needs only "While using the app". */
export async function ensurePermission(needBackground: boolean, ask: boolean): Promise<PermissionResult> {
  if (!(await Location.hasServicesEnabledAsync())) return 'services-off'
  let fg = await Location.getForegroundPermissionsAsync()
  if (!fg.granted && ask && fg.canAskAgain) fg = await Location.requestForegroundPermissionsAsync()
  if (!fg.granted) return 'denied'
  if (!needBackground) return 'ok'
  let bg = await Location.getBackgroundPermissionsAsync()
  if (!bg.granted && ask && bg.canAskAgain) bg = await Location.requestBackgroundPermissionsAsync()
  return bg.granted ? 'ok' : 'foreground-only'
}

export async function currentCellPosition(): Promise<Location.LocationObject> {
  // Balanced accuracy (Wi-Fi and cell towers) is enough for a 250 m grid and saves battery.
  return Location.getCurrentPositionAsync({ accuracy: Location.Accuracy.Balanced })
}

export async function startBackground(roamingMinMs: number): Promise<void> {
  if (await Location.hasStartedLocationUpdatesAsync(LOCATION_TASK)) return
  await Location.startLocationUpdatesAsync(LOCATION_TASK, {
    accuracy: Location.Accuracy.Balanced,
    // Ask the OS for a fix a few times per minimum interval; the adaptive
    // gate in handlePosition decides what is actually sent.
    timeInterval: Math.max(15_000, Math.floor(roamingMinMs / 4)),
    distanceInterval: 50,
    foregroundService: {
      notificationTitle: 'KAKILIMA sedang berbagi area Anda',
      notificationBody: 'Pengikut melihat area sekitar, bukan titik persis. Buka aplikasi untuk Jeda atau Selesai.',
      notificationColor: '#17408B',
      // Swiping the app away keeps sharing (the notification stays visible).
      // Force-stopping the app ends it; the server then expires the session.
      killServiceOnDestroy: false,
    },
  })
}

export async function stopBackground(): Promise<void> {
  if (await Location.hasStartedLocationUpdatesAsync(LOCATION_TASK).catch(() => false)) {
    await Location.stopLocationUpdatesAsync(LOCATION_TASK)
  }
}

export async function beginTracking(t: Omit<Tracking, 'seq' | 'intervalMs' | 'lastCell' | 'lastQueuedAt' | 'lastSentAt' | 'sessionOver'>): Promise<void> {
  await locked(async () => {
    const prev = await loadTracking()
    // Keep the sequence when continuing the same session, so the server
    // never sees a number go backwards.
    const same = prev?.sessionId === t.sessionId ? prev : null
    await saveTracking({
      ...t,
      seq: same?.seq ?? 0,
      intervalMs: 0,
      lastCell: null,
      lastQueuedAt: null,
      lastSentAt: same?.lastSentAt ?? null,
      sessionOver: false,
    })
  })
}

export async function setSharing(sharing: boolean, mode?: Tracking['mode']): Promise<void> {
  await locked(async () => {
    const t = await loadTracking()
    if (!t) return
    t.sharing = sharing
    if (mode) t.mode = mode
    t.lastQueuedAt = null
    await saveTracking(t)
  })
}

export async function endTracking(): Promise<void> {
  await stopBackground()
  await locked(async () => {
    await saveTracking(null)
    await saveQueue([])
  })
}

export interface SendStatus {
  pending: number
  lastSentAt: number | null
  sessionOver: boolean
}

export async function sendStatus(): Promise<SendStatus> {
  const t = await loadTracking()
  const q = t ? prune(await loadQueue(), t.sessionId, Date.now()) : []
  return { pending: q.length, lastSentAt: t?.lastSentAt ?? null, sessionOver: t?.sessionOver ?? false }
}
