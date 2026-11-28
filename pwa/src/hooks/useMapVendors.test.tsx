import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { POLL_INTERVAL_MS } from '../config'
import { fakeApi } from '../test/fakeApi'
import { retryDelay, useMapVendors } from './useMapVendors'

function fakeDocument() {
  const target = new EventTarget()
  const doc = { hidden: false, addEventListener: target.addEventListener.bind(target), removeEventListener: target.removeEventListener.bind(target) }
  return {
    doc: doc as unknown as Document,
    setHidden(h: boolean) {
      doc.hidden = h
      target.dispatchEvent(new Event('visibilitychange'))
    },
  }
}

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

describe('useMapVendors', () => {
  it('polls every interval and stops while the tab is hidden', async () => {
    const api = fakeApi()
    const { doc, setHidden } = fakeDocument()
    renderHook(() => useMapVendors(api, '106.7,-6.4,106.9,-6.2', '', doc))
    await act(async () => {})
    expect(api.mapVendors).toHaveBeenCalledTimes(1)

    await act(async () => vi.advanceTimersByTime(POLL_INTERVAL_MS))
    expect(api.mapVendors).toHaveBeenCalledTimes(2)

    act(() => setHidden(true))
    await act(async () => vi.advanceTimersByTime(POLL_INTERVAL_MS * 5))
    expect(api.mapVendors).toHaveBeenCalledTimes(2)

    // Coming back fetches immediately and resumes.
    await act(async () => setHidden(false))
    expect(api.mapVendors).toHaveBeenCalledTimes(3)
  })

  it('reports connecting and retries with backoff while the server sleeps', async () => {
    const api = fakeApi({
      mapVendors: vi
        .fn()
        .mockRejectedValueOnce(new ApiError(0, 'timeout', 'x'))
        .mockRejectedValueOnce(new ApiError(503, 'http_503', 'x'))
        .mockResolvedValue({ vendors: [], server_time: '' }),
    })
    const { doc } = fakeDocument()
    const { result } = renderHook(() => useMapVendors(api, 'b', '', doc))
    await act(async () => {})
    expect(result.current.status).toEqual({ kind: 'connecting', attempt: 1 })
    await act(async () => vi.advanceTimersByTime(retryDelay(0)))
    expect(result.current.status).toEqual({ kind: 'connecting', attempt: 2 })
    await act(async () => vi.advanceTimersByTime(retryDelay(1)))
    expect(result.current.status).toEqual({ kind: 'ok' })
  })

  it('shows API refusals as errors without retrying fast', async () => {
    const api = fakeApi({ mapVendors: vi.fn().mockRejectedValue(new ApiError(422, 'bbox_too_large', 'Perbesar peta.')) })
    const { doc } = fakeDocument()
    const { result } = renderHook(() => useMapVendors(api, 'b', '', doc))
    await act(async () => {})
    expect(result.current.status).toEqual({ kind: 'error', message: 'Perbesar peta.' })
  })

  it('backs off up to 15 seconds', () => {
    expect([0, 1, 2, 3, 10].map(retryDelay)).toEqual([2000, 4000, 8000, 15000, 15000])
  })
})
