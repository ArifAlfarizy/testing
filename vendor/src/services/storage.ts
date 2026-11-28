import AsyncStorage from '@react-native-async-storage/async-storage'
import * as SecureStore from 'expo-secure-store'
import type { QueuedUpdate } from '../logic/queue'
import type { Mode } from '../logic/session'

const TOKEN_KEY = 'kakilima.vendor.token'
const TRACKING_KEY = 'kakilima.tracking'
const QUEUE_KEY = 'kakilima.queue'

let tokenCache: string | null | undefined

export async function getToken(): Promise<string | null> {
  if (tokenCache === undefined) tokenCache = await SecureStore.getItemAsync(TOKEN_KEY)
  return tokenCache
}

export async function setToken(token: string | null): Promise<void> {
  tokenCache = token
  if (token) await SecureStore.setItemAsync(TOKEN_KEY, token)
  else await SecureStore.deleteItemAsync(TOKEN_KEY)
}

/** What the background task needs to send positions. Only grid cells are kept. */
export interface Tracking {
  sessionId: string
  mode: Mode
  sharing: boolean
  seq: number
  intervalMs: number
  minMs: number
  maxMs: number
  cellMeters: number
  lastCell: { lat: number; lng: number } | null
  lastQueuedAt: number | null
  lastSentAt: number | null
  sessionOver: boolean
}

export async function loadTracking(): Promise<Tracking | null> {
  const raw = await AsyncStorage.getItem(TRACKING_KEY)
  return raw ? (JSON.parse(raw) as Tracking) : null
}

export async function saveTracking(t: Tracking | null): Promise<void> {
  if (t) await AsyncStorage.setItem(TRACKING_KEY, JSON.stringify(t))
  else await AsyncStorage.removeItem(TRACKING_KEY)
}

export async function loadQueue(): Promise<QueuedUpdate[]> {
  const raw = await AsyncStorage.getItem(QUEUE_KEY)
  return raw ? (JSON.parse(raw) as QueuedUpdate[]) : []
}

export async function saveQueue(q: QueuedUpdate[]): Promise<void> {
  await AsyncStorage.setItem(QUEUE_KEY, JSON.stringify(q))
}
