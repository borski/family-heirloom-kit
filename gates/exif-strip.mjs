import { crc32, inflateSync } from 'node:zlib'
import { writePrivate } from '../lib/output.mjs'

const signature = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10])
function requireValid(ok) {
  if (!ok) throw new Error('Unsupported or damaged image')
}

function dimensions(width, height) {
  requireValid(width > 0 && height > 0 && width * height <= 80_000_000)
}

// Each nonempty Adam7 pass is a separate set of byte-aligned scanlines.
const adam7 = [[0, 0, 8, 8], [4, 0, 8, 8], [0, 4, 4, 8], [2, 0, 4, 4], [0, 2, 2, 4], [1, 0, 2, 2], [0, 1, 1, 2]]
function pngRows(header) {
  const width = header.readUInt32BE(0)
  const height = header.readUInt32BE(4)
  dimensions(width, height)
  const [depth, color, compression, filter, interlace] = header.subarray(8)
  const samples = [1, 0, 3, 1, 2, 0, 4][color]
  requireValid(samples && [1, 2, 4, 8, 16].includes(depth) && (samples === 1 || depth >= 8) &&
    (color !== 3 || depth <= 8) && !compression && !filter && interlace <= 1)
  const passes = interlace ? adam7 : [[0, 0, 1, 1]]
  return passes.filter(([x, y]) => x < width && y < height).map(([x, y, dx, dy]) => ({
    count: Math.ceil((height - y) / dy),
    stride: 1 + Math.ceil(Math.ceil((width - x) / dx) * samples * depth / 8)
  }))
}

function checkPixels(chunks, rows) {
  const bytes = Buffer.concat(chunks)
  const expected = rows.reduce((n, pass) => n + pass.count * pass.stride, 0)
  const { buffer, engine } = inflateSync(bytes, { info: true, maxOutputLength: expected })
  requireValid(engine.bytesWritten === bytes.length && buffer.length === expected)
  let offset = 0
  for (const { count, stride } of rows) {
    const end = offset + count * stride
    while (offset < end) {
      requireValid(buffer[offset] <= 4)
      offset += stride
    }
  }
}

function png(bytes) {
  const parts = [signature]
  const pixels = []
  let offset = 8
  let rows
  let previous
  let color
  let depth
  let palette = 0
  let transparency = false
  while (offset + 12 <= bytes.length) {
    const size = bytes.readUInt32BE(offset)
    const end = offset + size + 12
    requireValid(end <= bytes.length)
    const type = bytes.toString('latin1', offset + 4, offset + 8)
    requireValid(crc32(bytes.subarray(offset + 4, end - 4)) === bytes.readUInt32BE(end - 4))
    requireValid((offset === 8) === (type === 'IHDR'))
    if (type === 'IHDR') {
      requireValid(size === 13)
      const header = bytes.subarray(offset + 8, end - 4)
      rows = pngRows(header)
      depth = header[8]
      color = header[9]
    }
    if (type === 'PLTE') {
      requireValid(!pixels.length && !palette && !transparency && [2, 3, 6].includes(color))
      requireValid(size >= 3 && size <= 768 && size % 3 === 0)
      palette = size / 3
      requireValid(color !== 3 || palette <= 2 ** depth)
    }
    if (type === 'tRNS') {
      requireValid(!pixels.length && !transparency)
      requireValid((color === 0 && size === 2) || (color === 2 && size === 6) ||
        (color === 3 && size >= 1 && size <= palette))
      transparency = true
    }
    if (type === 'IDAT') {
      requireValid(color !== 3 || palette > 0)
      requireValid(!pixels.length || previous === 'IDAT')
      pixels.push(bytes.subarray(offset + 8, end - 4))
    }
    previous = type
    if (['IHDR', 'PLTE', 'IDAT', 'tRNS', 'IEND'].includes(type)) {
      parts.push(bytes.subarray(offset, end))
    } else {
      requireValid(/^[a-z][A-Za-z]{3}$/.test(type))
    }
    if (type === 'IEND') {
      requireValid(size === 0 && pixels.length)
      checkPixels(pixels, rows)
      return Buffer.concat(parts)
    }
    offset = end
  }
  throw new Error('Missing PNG end')
}

function jpeg(bytes) {
  const parts = [bytes.subarray(0, 2)]
  let offset = 2
  let components = 0
  let sawScan = false
  while (offset < bytes.length) {
    requireValid(bytes[offset] === 255)
    while (bytes[offset] === 255) offset++
    const marker = bytes[offset++]
    const start = offset - 2
    if (marker === 0xd9) {
      requireValid(components && sawScan)
      parts.push(bytes.subarray(start, offset))
      return Buffer.concat(parts)
    }
    requireValid(offset + 2 <= bytes.length)
    const size = bytes.readUInt16BE(offset)
    requireValid(size >= 2 && offset + size <= bytes.length)
    offset += size
    // Strip all APP segments and comments, even between progressive scans.
    if (marker === 0xfe || (marker >= 0xe0 && marker <= 0xef)) continue
    requireValid([0xc0, 0xc1, 0xc2, 0xc4, 0xda, 0xdb, 0xdd].includes(marker))
    if (marker <= 0xc2) {
      requireValid(!components && size >= 11 && size === 8 + 3 * bytes[start + 9])
      dimensions(bytes.readUInt16BE(start + 7), bytes.readUInt16BE(start + 5))
      components = bytes[start + 9]
    }
    if (marker === 0xda) {
      const count = bytes[start + 4]
      requireValid(size >= 6 && count >= 1 && count <= Math.min(4, components) && size === 6 + 2 * count)
      sawScan = true
      while (offset < bytes.length) {
        if (bytes[offset] !== 255) {
          offset++
          continue
        }
        const next = bytes[offset + 1]
        if (next !== 0 && !(next >= 0xd0 && next <= 0xd7)) break
        offset += 2
      }
    }
    parts.push(bytes.subarray(start, offset))
  }
  throw new Error('Missing JPEG end')
}

export function stripExif(input) {
  const bytes = Buffer.from(input)
  if (bytes.subarray(0, 8).equals(signature)) return png(bytes)
  if (bytes[0] === 255 && bytes[1] === 216) return jpeg(bytes)
  throw new Error('Expected a PNG or JPEG')
}

export function assertZeroGPS(input) {
  if (!stripExif(input).equals(Buffer.from(input))) throw new Error('Image metadata or trailing bytes remain')
}

if (import.meta.main) {
  const [, , input, output] = Bun.argv
  const bytes = await Bun.file(input).bytes()
  if (!output) assertZeroGPS(bytes)
  else {
    const clean = stripExif(bytes)
    assertZeroGPS(clean)
    writePrivate(output, clean)
  }
}
