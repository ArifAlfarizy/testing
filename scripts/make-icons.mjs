// Generates the PWA and vendor app icons as PNG files without any image library.
// Run from the repository root: node scripts/make-icons.mjs
import { mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..')
const out = (rel, data) => {
  mkdirSync(dirname(join(ROOT, rel)), { recursive: true })
  writeFileSync(join(ROOT, rel), data)
}
import { deflateSync } from 'node:zlib'

const BLUE = [0x17, 0x40, 0x8b, 255]
const YELLOW = [0xf2, 0xb7, 0x05, 255]
const RED = [0xc8, 0x32, 0x1e, 255]
const INK = [0x14, 0x21, 0x2b, 255]
const CHALK = [0xf3, 0xf6, 0xf8, 255]
const WHITE = [255, 255, 255, 255]
const NONE = [0, 0, 0, 0]

const crcTable = Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})
function crc32(buf) {
  let c = 0xffffffff
  for (const b of buf) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}
function chunk(type, data) {
  const len = Buffer.alloc(4)
  len.writeUInt32BE(data.length)
  const td = Buffer.concat([Buffer.from(type), data])
  const crc = Buffer.alloc(4)
  crc.writeUInt32BE(crc32(td))
  return Buffer.concat([len, td, crc])
}
function png(size, pixel) {
  const raw = Buffer.alloc((size * 4 + 1) * size)
  const ss = 4 // supersampling for smooth edges
  for (let y = 0; y < size; y++) {
    raw[y * (size * 4 + 1)] = 0
    for (let x = 0; x < size; x++) {
      const acc = [0, 0, 0, 0]
      for (let sy = 0; sy < ss; sy++)
        for (let sx = 0; sx < ss; sx++) {
          const c = pixel((x + (sx + 0.5) / ss) / size, (y + (sy + 0.5) / ss) / size)
          const a = c[3] / 255
          acc[0] += c[0] * a
          acc[1] += c[1] * a
          acc[2] += c[2] * a
          acc[3] += c[3]
        }
      const n = ss * ss
      const alpha = acc[3] / n
      const o = y * (size * 4 + 1) + 1 + x * 4
      const div = alpha > 0 ? (alpha / 255) * n : 1
      raw[o] = Math.round(acc[0] / div)
      raw[o + 1] = Math.round(acc[1] / div)
      raw[o + 2] = Math.round(acc[2] / div)
      raw[o + 3] = Math.round(alpha)
    }
  }
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(size, 0)
  ihdr.writeUInt32BE(size, 4)
  ihdr[8] = 8
  ihdr[9] = 6 // RGBA
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(raw, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

const inRect = (x, y, x0, y0, x1, y1) => x >= x0 && x <= x1 && y >= y0 && y <= y1
const inCircle = (x, y, cx, cy, r) => (x - cx) ** 2 + (y - cy) ** 2 <= r * r
function inRoundRect(x, y, x0, y0, x1, y1, r) {
  if (!inRect(x, y, x0, y0, x1, y1)) return false
  const cx = Math.min(Math.max(x, x0 + r), x1 - r)
  const cy = Math.min(Math.max(y, y0 + r), y1 - r)
  return inCircle(x, y, cx, cy, r)
}

// A street-food cart: striped awning, yellow body, two wheels. u, v in 0..1.
function cart(u, v, colors) {
  const { awning, stripe, body, wheel, hub } = colors
  if (inRect(u, v, 0.12, 0.2, 0.88, 0.33)) {
    const band = Math.floor((u - 0.12) / 0.095)
    return band % 2 === 0 ? awning : stripe
  }
  if (inRect(u, v, 0.18, 0.33, 0.22, 0.42) || inRect(u, v, 0.78, 0.33, 0.82, 0.42)) return wheel
  if (inRoundRect(u, v, 0.14, 0.42, 0.86, 0.66, 0.04)) return body
  if (inRect(u, v, 0.86, 0.47, 0.95, 0.51)) return wheel
  for (const cx of [0.32, 0.68]) {
    if (inCircle(u, v, cx, 0.74, 0.035)) return hub
    if (inCircle(u, v, cx, 0.74, 0.1)) return wheel
  }
  return null
}

const full = { awning: RED, stripe: CHALK, body: YELLOW, wheel: INK, hub: CHALK }

function appIcon(scale, rounded) {
  return (x, y) => {
    if (rounded && !inRoundRect(x, y, 0, 0, 1, 1, 0.18)) return NONE
    const u = (x - 0.5) / scale + 0.5
    const v = (y - 0.5) / scale + 0.5
    return cart(u, v, full) ?? BLUE
  }
}

// Monochrome badge for the Android status bar (only alpha is used).
function badge(x, y) {
  const c = cart(x, y, { awning: WHITE, stripe: WHITE, body: WHITE, wheel: WHITE, hub: NONE })
  return c ?? NONE
}

// Resident PWA
out('pwa/public/icons/icon-192.png', png(192, appIcon(0.9, true)))
out('pwa/public/icons/icon-512.png', png(512, appIcon(0.9, true)))
out('pwa/public/icons/icon-maskable-512.png', png(512, appIcon(0.68, false)))
out('pwa/public/icons/apple-touch-icon.png', png(180, appIcon(0.8, false)))
out('pwa/public/icons/badge-96.png', png(96, badge))

// Vendor Android app: launcher icon and adaptive icon layers (content kept
// inside the central 66% safe zone of the 1024 px foreground).
const foreground = (x, y) => cart((x - 0.5) / 0.6 + 0.5, (y - 0.5) / 0.6 + 0.5, full) ?? NONE
const monochrome = (x, y) => cart((x - 0.5) / 0.6 + 0.5, (y - 0.5) / 0.6 + 0.5, { awning: WHITE, stripe: WHITE, body: WHITE, wheel: WHITE, hub: NONE }) ?? NONE
out('vendor/assets/icon.png', png(1024, appIcon(0.8, false)))
out('vendor/assets/android-icon-foreground.png', png(1024, foreground))
out('vendor/assets/android-icon-monochrome.png', png(1024, monochrome))
console.log('icons written to pwa/public/icons and vendor/assets')
