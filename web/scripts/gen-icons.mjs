/**
 * Pure-Node PNG icon generator (zero extra deps) producing icon-192.png & icon-512.png
 * in public/ matching the warm Hourglass mark.
 */
import { deflateSync } from 'node:zlib'
import { writeFileSync, mkdirSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = dirname(fileURLToPath(import.meta.url))
const publicDir = resolve(__dirname, '../public')

function crc32(buf) {
  let c = 0xffffffff
  for (let i = 0; i < buf.length; i++) {
    c ^= buf[i]
    for (let k = 0; k < 8; k++) c = (c >>> 1) ^ (0xedb88320 & -(c & 1))
  }
  return (c ^ 0xffffffff) >>> 0
}

function chunk(type, data) {
  const len = Buffer.alloc(4)
  len.writeUInt32BE(data.length, 0)
  const typeBuf = Buffer.from(type, 'ascii')
  const crcBuf = Buffer.alloc(4)
  crcBuf.writeUInt32BE(crc32(Buffer.concat([typeBuf, data])), 0)
  return Buffer.concat([len, typeBuf, data, crcBuf])
}

function encodePng(size, rgba) {
  const sig = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10])
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(size, 0)
  ihdr.writeUInt32BE(size, 4)
  ihdr[8] = 8 // bit depth
  ihdr[9] = 6 // RGBA
  const raw = Buffer.alloc(size * (size * 4 + 1))
  for (let y = 0; y < size; y++) {
    const rowOff = y * (size * 4 + 1)
    raw[rowOff] = 0
    rgba.copy(raw, rowOff + 1, y * size * 4, (y + 1) * size * 4)
  }
  return Buffer.concat([
    sig,
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(raw, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

function renderIcon(size) {
  const buf = Buffer.alloc(size * size * 4)
  const bg = [246, 241, 233, 255]
  const wood = [139, 90, 43, 255]
  const glass = [253, 250, 245, 255]
  const sandTop = [223, 142, 85, 255]
  const sandBot = [201, 119, 63, 255]

  const set = (x, y, c) => {
    const i = (y * size + x) * 4
    buf[i] = c[0]
    buf[i + 1] = c[1]
    buf[i + 2] = c[2]
    buf[i + 3] = c[3]
  }

  for (let y = 0; y < size; y++) {
    const ny = (y + 0.5) / size // [0, 1]
    for (let x = 0; x < size; x++) {
      const nx = (x + 0.5) / size
      let col = bg

      // Top and bottom bars
      if (nx >= 0.25 && nx <= 0.75 && ((ny >= 0.16 && ny <= 0.23) || (ny >= 0.77 && ny <= 0.84))) {
        col = wood
      } else if (ny > 0.23 && ny < 0.77) {
        const dy = Math.abs(ny - 0.5) / 0.27 // 0 at center, 1 at bars
        const halfW = 0.03 + 0.19 * Math.pow(dy, 0.72)
        const dx = Math.abs(nx - 0.5)
        if (dx <= halfW + 0.032) {
          if (dx >= halfW - 0.008) {
            col = wood
          } else {
            col = glass
            // Upper sand
            if (ny < 0.5 && ny >= 0.34 && dx <= halfW - 0.025) {
              col = sandTop
            }
            // Lower sand mound
            if (ny > 0.58 && dx <= halfW - 0.02) {
              const mound = 0.58 + Math.pow(dx / Math.max(halfW, 0.01), 1.6) * 0.14
              if (ny >= mound) col = sandBot
            }
            // Falling sand grain
            if (ny >= 0.51 && ny <= 0.57 && dx <= 0.016) {
              col = sandTop
            }
          }
        }
      }
      set(x, y, col)
    }
  }
  return encodePng(size, buf)
}

mkdirSync(publicDir, { recursive: true })
for (const size of [192, 512]) {
  writeFileSync(resolve(publicDir, `icon-${size}.png`), renderIcon(size))
}
console.log('Generated public/icon-192.png and public/icon-512.png')
