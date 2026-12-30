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
    requireValid(!['acTL', 'fcTL', 'fdAT'].includes(type))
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

// Build canonical Huffman decoders. The all-ones code is reserved for pad bits.
function huffmanTables(data, tables, frame) {
  requireValid(data.length)
  while (data.length) {
    const id = data[0]
    requireValid(data.length >= 17 && !(id & 0xec) && (frame?.kind !== 0xc0 || (id & 15) <= 1))
    const base = []
    const limit = []
    let code = 0
    let count = 0
    for (const n of data.subarray(1, 17)) {
      base.push(count - code)
      code += n
      requireValid(code < (2 << limit.length))
      limit.push(code)
      code *= 2
      count += n
    }
    requireValid(count && count <= 256 && data.length >= 17 + count)
    const values = data.subarray(17, 17 + count)
    requireValid(values.every(v => id < 16 ? v <= 11 : (v & 15) <= 10))
    tables[id] = { base, limit, values }
    data = data.subarray(17 + count)
  }
}

function quantizationTables(data, quant) {
  requireValid(data.length)
  while (data.length) {
    const id = data[0] & 15
    const size = 1 + (data[0] >> 4)
    requireValid(id <= 3 && size <= 2 && data.length >= 1 + 64 * size)
    for (let i = 1; i <= 64 * size; i += size) requireValid(data.readUIntBE(i, size) !== 0)
    quant.add(id)
    data = data.subarray(1 + 64 * size)
  }
}

function jpegFrame(data, kind) {
  requireValid(data.length >= 6 && data[0] === 8 && [1, 3].includes(data[5]) && data.length === 6 + 3 * data[5])
  const width = data.readUInt16BE(3)
  const height = data.readUInt16BE(1)
  dimensions(width, height)
  const components = new Map()
  for (let i = 6; i < data.length; i += 3) {
    const [id, hv, q] = data.subarray(i, i + 3)
    const h = hv >> 4
    const v = hv & 15
    requireValid(!components.has(id) && q <= 3 && [1, 2, 4].includes(h) && [1, 2, 4].includes(v))
    components.set(id, { h, v, q, progress: new Uint8Array(64) })
  }
  const [{ h, v }, cb, cr] = components.values()
  if (cb) requireValid(v <= 2 && h % cb.h === 0 && v % cb.v === 0 && cb.h === cr.h && cb.v === cr.v)
  return { kind, width, height, h, v, components }
}

// Decode every coefficient symbol and amplitude, not just the scan headers.
// Progressive refinement only needs the positions of earlier nonzero ACs.
function jpegScan(bytes, offset, header, frame, tables, quant, restart) {
  const count = header[0]
  requireValid(frame && count > 0 && count <= frame.components.size && header.length === 4 + 2 * count)
  const [start, end, approx] = header.subarray(-3)
  const high = approx >> 4
  const low = approx & 15
  const progressive = frame.kind === 0xc2
  if (progressive) {
    requireValid(start <= end && end <= 63 && (start ? count === 1 : end === 0) &&
      low <= 13 && (!high || high === low + 1))
  } else requireValid(start === 0 && end === 63 && !approx)
  const units = (h, v) => Math.ceil(frame.width * h / (8 * frame.h)) * Math.ceil(frame.height * v / (8 * frame.v))
  let mcus = units(1, 1)
  const blocks = []
  for (let i = 1; i < header.length - 3; i += 2) {
    const c = frame.components.get(header[i])
    const dc = header[i + 1] >> 4
    const ac = header[i + 1] & 15
    const limit = frame.kind === 0xc0 ? 1 : 3
    requireValid(c && quant.has(c.q) && dc <= limit && ac <= limit && (start || high || tables[dc]) &&
      (!end || tables[16 + ac]) && (!start || c.progress[0]))
    for (let k = start; k <= end; k++) {
      requireValid(c.progress[k] === (high ? high + 1 : 0))
      c.progress[k] = low + 1
    }
    if (count === 1) {
      mcus = units(c.h, c.v)
      if (progressive && start) c.nonzero ??= new Uint32Array(2 * mcus)
    }
    const n = count === 1 ? 1 : c.h * c.v
    for (let j = 0; j < n; j++) blocks.push({ dc: tables[dc], ac: tables[16 + ac], mask: c.nonzero })
  }
  requireValid(blocks.length <= 10)
  let bits = 0
  let available = 0
  let eob = 0
  function read(n) {
    while (available < n) {
      const b = bytes[offset++]
      requireValid(b !== undefined && (b !== 255 || bytes[offset++] === 0))
      bits = bits << 8 | b
      available += 8
    }
    available -= n
    return bits >>> available & ((1 << n) - 1)
  }
  function symbol(table) {
    let code = 0
    for (let i = 0; i < 16; i++) {
      code = code << 1 | read(1)
      if (code < table.limit[i]) return table.values[table.base[i] + code]
    }
    throw new Error('Unsupported or damaged image')
  }
  function align() {
    const n = available
    requireValid(!eob && read(n) === (1 << n) - 1)
  }
  for (let m = 0; m < mcus; m++) {
    if (restart && m && m % restart === 0) {
      align()
      requireValid(bytes[offset++] === 255 && bytes[offset++] === 0xd0 + (m / restart - 1) % 8)
    }
    for (const { dc, ac, mask } of blocks) {
      if (!start) read(high ? 1 : symbol(dc))
      if (!end) continue
      let k = start || 1
      while (k <= end && !eob) {
        const rs = symbol(ac)
        let run = rs >> 4
        const size = rs & 15
        if (!size && run < 15) {
          requireValid(progressive || !run)
          eob = (1 << run) + read(run)
          break
        }
        requireValid(!high || size <= 1)
        read(size)
        while (k <= end) {
          if (high && (mask[2 * m + (k >> 5)] & (1 << k))) read(1)
          else if (!run) break
          else run--
          k++
        }
        requireValid(k <= end)
        if (mask && size) mask[2 * m + (k >> 5)] |= 1 << k
        k++
      }
      if (eob) {
        eob--
        while (high && k <= end) {
          if (mask[2 * m + (k >> 5)] & (1 << k)) read(1)
          k++
        }
      }
    }
  }
  align()
  return offset
}

function jpeg(bytes) {
  const parts = [bytes.subarray(0, 2)]
  let offset = 2
  const tables = []
  const quant = new Set()
  let frame
  let restart = 0
  let sawScan = false
  while (offset < bytes.length) {
    requireValid(bytes[offset] === 255)
    while (bytes[offset] === 255) offset++
    const marker = bytes[offset++]
    const start = offset - 2
    if (marker === 0xd9) {
      requireValid(sawScan && [...frame.components.values()].every(c => c.progress[0]))
      parts.push(bytes.subarray(start, offset))
      return Buffer.concat(parts)
    }
    requireValid(offset + 2 <= bytes.length)
    const size = bytes.readUInt16BE(offset)
    requireValid(size >= 2 && offset + size <= bytes.length)
    const data = bytes.subarray(offset + 2, offset + size)
    offset += size
    // Strip all APP segments and comments, even between progressive scans.
    if (marker === 0xfe || (marker >= 0xe0 && marker <= 0xef)) continue
    sawScan = marker === 0xda
    if (sawScan) offset = jpegScan(bytes, offset, data, frame, tables, quant, restart)
    else if (marker === 0xc4) huffmanTables(data, tables, frame)
    else if (marker === 0xdb) quantizationTables(data, quant)
    else if (marker === 0xdd) {
      requireValid(size === 4)
      restart = data.readUInt16BE()
    } else {
      requireValid(!frame && [0xc0, 0xc1, 0xc2].includes(marker))
      // DHT may precede the frame, including tables no scan selects.
      if (marker === 0xc0) requireValid(!tables.some((table, id) => table && (id & 15) > 1))
      frame = jpegFrame(data, marker)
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
