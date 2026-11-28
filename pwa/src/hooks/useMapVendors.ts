import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError, type Api } from '../api/client'
import type { MapVendor } from '../api/types'
import { POLL_INTERVAL_MS } from '../config'

export type FeedStatus =
  | { kind: 'connecting'; attempt: number } // no answer yet (server may be waking up)
  | { kind: 'ok' }
  | { kind: 'retrying'; attempt: number } // answered before, connection lost
  | { kind: 'error'; message: string } // the API refused (e.g. map zoomed out too far)

export interface Feed {
  vendors: MapVendor[]
  status: FeedStatus
  refresh: () => void
}

/** Delay before retry n: 2 s, 4 s, 8 s, then 15 s. */
export function retryDelay(attempt: number): number {
  return Math.min(2000 * 2 ** attempt, 15_000)
}

/**
 * Polls active vendors inside bbox. Polling stops while the tab is hidden and
 * resumes with an immediate fetch when it becomes visible again.
 */
export function useMapVendors(api: Api, bbox: string | null, authKey: string, doc: Document = document): Feed {
  const [vendors, setVendors] = useState<MapVendor[]>([])
  const [status, setStatus] = useState<FeedStatus>({ kind: 'connecting', attempt: 0 })
  const answered = useRef(false)
  const kick = useRef<() => void>(() => {})

  useEffect(() => {
    if (!bbox) return
    let timer: ReturnType<typeof setTimeout> | undefined
    let ctrl: AbortController | undefined
    let attempt = 0
    let stopped = false

    const schedule = (ms: number) => {
      clearTimeout(timer)
      timer = setTimeout(tick, ms)
    }
    async function tick() {
      if (stopped || doc.hidden) return
      ctrl?.abort()
      ctrl = new AbortController()
      try {
        const res = await api.mapVendors(bbox!, ctrl.signal)
        if (stopped) return
        answered.current = true
        attempt = 0
        setVendors(res.vendors)
        setStatus({ kind: 'ok' })
        schedule(POLL_INTERVAL_MS)
      } catch (e) {
        if (stopped || (e instanceof ApiError && e.code === 'aborted')) return
        if (e instanceof ApiError && !e.isConnection) {
          setStatus({ kind: 'error', message: e.message })
          if (e.status === 422) setVendors([])
          schedule(POLL_INTERVAL_MS)
          return
        }
        attempt += 1
        setStatus(answered.current ? { kind: 'retrying', attempt } : { kind: 'connecting', attempt })
        schedule(retryDelay(attempt - 1))
      }
    }
    const onVisibility = () => {
      if (doc.hidden) {
        clearTimeout(timer)
        ctrl?.abort()
      } else {
        void tick()
      }
    }
    kick.current = () => {
      attempt = 0
      void tick()
    }
    doc.addEventListener('visibilitychange', onVisibility)
    void tick()
    return () => {
      stopped = true
      clearTimeout(timer)
      ctrl?.abort()
      doc.removeEventListener('visibilitychange', onVisibility)
    }
  }, [api, bbox, authKey, doc])

  const refresh = useCallback(() => kick.current(), [])
  return { vendors, status, refresh }
}
