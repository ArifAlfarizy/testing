import { GROWTH, nextInterval, shouldSend } from '../interval'

const limits = { minMs: 120_000, maxMs: 300_000 }

describe('nextInterval', () => {
  it('starts at the minimum and stretches while the vendor stays in one cell', () => {
    const seen: number[] = []
    let v = 0
    for (let i = 0; i < 5; i++) {
      v = nextInterval(v, false, limits)
      seen.push(v)
    }
    expect(seen).toEqual([120_000, 180_000, 270_000, 300_000, 300_000])
    expect(GROWTH).toBe(1.5)
  })

  it('resets to the minimum when the vendor moves to another cell', () => {
    expect(nextInterval(300_000, true, limits)).toBe(120_000)
  })

  it('clamps out-of-range inputs', () => {
    expect(nextInterval(10_000, false, limits)).toBe(120_000)
    expect(nextInterval(3_600_000, false, limits)).toBe(300_000)
  })
})

describe('shouldSend', () => {
  it.each([
    [90_000, 300_000, true, false], // moved, minimum not reached
    [120_000, 300_000, true, true], // moved, minimum reached
    [240_000, 300_000, false, false], // still, interval not reached
    [300_000, 300_000, false, true], // still, interval reached
  ])('since=%d interval=%d moved=%s -> %s', (since, interval, moved, want) => {
    expect(shouldSend(since, interval, moved, limits)).toBe(want)
  })
})
