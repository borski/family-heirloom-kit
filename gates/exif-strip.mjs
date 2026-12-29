import { crc32 } from 'node:zlib'

const signature = Buffer.from([137, 80, 78, 71, 13, 10, 26, 10])
function requireValid(ok) {
  if (!ok) throw new Error('Unsupported or damaged image')
}

function png(bytes) {
  const parts = [signature]
  let offset = 8
  let hasPixels = false
  while (offset + 12 <= bytes.length) {
    const size = bytes.readUInt32BE(offset)
    const end = offset + size + 12
    requireValid(end <= bytes.length)
    const type = bytes.toString('latin1', offset + 4, offset + 8)
    requireValid(crc32(bytes.subarray(offset + 4, end - 4)) === bytes.readUInt32BE(end - 4))
    requireValid((offset === 8) === (type === 'IHDR'))
    if (type === 'IHDR') requireValid(size === 13)
    if (type === 'IDAT' && size) hasPixels = true
    if (['IHDR', 'PLTE', 'IDAT', 'tRNS', 'IEND'].includes(type)) {
      parts.push(bytes.subarray(offset, end))
    } else {
      requireValid(/^[a-z][A-Za-z]{3}$/.test(type))
    }
    if (type === 'IEND') {
      requireValid(size === 0 && hasPixels)
      return Buffer.concat(parts)
    }
    offset = end
  }
  throw new Error('Missing PNG end')
}

function jpeg(bytes) {
  const parts = [bytes.subarray(0, 2)]
  let offset = 2
  let sawFrame = false
  let sawScan = false
  while (offset < bytes.length) {
    requireValid(bytes[offset] === 255)
    while (bytes[offset] === 255) offset++
    const marker = bytes[offset++]
    const start = offset - 2
    if (marker === 0xd9) {
      requireValid(sawFrame && sawScan)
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
    if (marker <= 0xc2) sawFrame = true
    if (marker === 0xda) {
      requireValid(sawFrame)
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
    await Bun.write(output, clean)
  }
}
