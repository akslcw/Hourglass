/**
 * Pure-Node PNG icon generator (zero extra deps) producing icon-192.png & icon-512.png
 * in public/ matching the Japanese High-Density (#FFFFFF / #111111 / #C80010) Hourglass mark.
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
  ihdr[8] = 8
  ihdr[9] = 6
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
  const bg = [255, 255, 255, 255]
  const ink = [17, 17, 17, 255]
  const glass = [243, 245, 248, 255]
  const red = [200, 0, 16, 255]

  const set = (x, y, c) => {
    const i = (y * size + x) * 4
    buf[i] = c[0]
    buf[i + 1] = c[1]
    buf[i + 2] = c[2]
    buf[i + 3] = c[3]
  }

  for (let y = 0; y < size; y++) {
    const ny = (y + 0.5) / size
    for (let x = 0; x < size; x++) {
      const nx = (x + 0.5) / size
      let col = bg

      // Crisp outer frame
      if (nx < 0.045 || nx > 0.955 || ny < 0.045 || ny > 0.955) {
        col = ink
      } else if (nx >= 0.24 && nx <= 0.76 && ((ny >= 0.15 && ny <= 0.22) || (ny >= 0.78 && ny <= 0.85))) {
        col = ink
      } else if (ny > 0.22 && ny < 0.78) {
        const dy = Math.abs(ny - 0.5) / 0.28
        const halfW = 0.03 + 0.19 * Math.pow(dy, 0.72)
        const dx = Math.abs(nx - 0.5)
        if (dx <= halfW + 0.032) {
          if (dx >= halfW - 0.008) {
            col = ink
          } else {
            col = glass
            if (ny < 0.5 && ny >= 0.34 && dx <= halfW - 0.024) {
              col = red
            }
            if (ny > 0.58 && dx <= halfW - 0.02) {
              const mound = 0.58 + Math.pow(dx / Math.max(halfW, 0.01), 1.6) * 0.14
              if (ny >= mound) col = red
            }
            if (ny >= 0.51 && ny <= 0.57 && dx <= 0.016) {
              col = red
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
