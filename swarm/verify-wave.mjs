import { createHash } from 'node:crypto'
import { chmodSync, lstatSync, readFileSync, readdirSync } from 'node:fs'
import { posix, join } from 'node:path'
import { decodeEntities } from '../gates/redact.mjs'
import { writePrivate } from '../lib/output.mjs'

function* files(root, prefix = '') {
  for (const entry of readdirSync(join(root, prefix), { withFileTypes: true })) {
    const path = posix.join(prefix, entry.name)
    if (entry.isSymbolicLink()) throw new Error(`Unexpected symlink: ${path}`)
    if (!entry.isDirectory() && !entry.isFile()) throw new Error(`Expected a regular evidence file: ${path}`)
    if (entry.isFile() && entry.name.toLowerCase() === 'manifest.json' && entry.name !== 'manifest.json') {
      throw new Error('Evidence filename conflicts with manifest.json')
    }
    if (entry.isDirectory()) yield* files(root, path)
    else if (path !== 'manifest.json') yield path
  }
}

function destination(text) {
  if (text.startsWith('<')) return text.slice(1).split('>', 1)[0]
  let depth = 0
  for (let i = 0; i < text.length; i++) {
    const c = text[i]
    if (/\s/.test(c) || (c === ')' && !depth)) return text.slice(0, i)
    if (c === '(') depth++
    if (c === ')') depth--
  }
  return text
}

function* candidates(text) {
  // Keep the comma inside a data URL, but skip descriptors such as 2x.
  while ((text = text.replace(/^[,\s]+/, ''))) {
    const [url] = text.match(/^(?:data:\S*|[^,\s]+)/i)
    yield url
    text = text.slice(url.length)
    if (!url.endsWith(',')) text = text.replace(/^[^,]*/, '')
  }
}

function* references(text) {
  const urls = []
  new HTMLRewriter().on('*', {
    element(tag) {
      if (tag.tagName === 'base') throw new Error('HTML base element changes evidence links')
      for (const [key, value] of tag.attributes) {
        if (key === 'srcset') urls.push(...candidates(decodeEntities(value).trim()))
        else if (['src', 'href', 'xlink:href', 'poster'].includes(key) || (tag.tagName === 'object' && key === 'data')) {
          urls.push(decodeEntities(value).trim())
        }
      }
    }
  }).transform(text)
  yield* urls
  // Unwrap nested list and quote markers, including continuation lines.
  text = text.replace(/^[ \t]*(?:(?:>|(?:[-+*]|\d+[.)])[ \t])[ \t]*)+/gm, '')
  for (const m of text.matchAll(/\]\(\s*/g)) yield destination(text.slice(m.index + m[0].length))
  const refs = /^\s*\[(?:\\.|[^\]\\])+\]:\s*(<[^<>\r\n]*>|\S+)/gm
  for (const match of text.matchAll(refs)) yield destination(match[1])
}

function checkLinks(path, text, paths) {
  for (const ref of references(text)) {
    if (/^(?:https?:|mailto:|data:)/i.test(ref)) continue
    const relative = decodeURIComponent(ref.split(/[?#]/)[0])
    if (!relative) continue
    const target = posix.join(posix.dirname(path), relative)
    if (relative.startsWith('/') || /[\\:]/.test(relative) || !paths.has(target)) {
      throw new Error(`Bad evidence link in ${path}: ${relative}`)
    }
  }
}

export function verifyWave(root, write = false) {
  if (!lstatSync(root).isDirectory()) throw new Error('Use a private evidence directory, not a link')
  const paths = new Set([...files(root)].sort((a, b) => Buffer.compare(Buffer.from(a), Buffer.from(b))))
  const manifest = join(root, 'manifest.json')
  if (!paths.size) {
    if (write || lstatSync(manifest, { throwIfNoEntry: false })) throw new Error('Empty evidence directory')
    return []
  }
  const hashes = new Map()
  const rows = []
  for (const path of paths) {
    const bytes = readFileSync(join(root, path))
    const sha256 = createHash('sha256').update(bytes).digest('hex')
    if (hashes.has(sha256)) throw new Error(`Duplicate evidence: ${hashes.get(sha256)} and ${path}`)
    hashes.set(sha256, path)
    if (/\.(md|html?)$/i.test(path)) checkLinks(path, bytes.toString('utf8'), paths)
    rows.push({ path, sha256, bytes: bytes.length })
  }
  const content = JSON.stringify(rows, null, 2).replaceAll('\u2028', '\\u2028').replaceAll('\u2029', '\\u2029') + '\n'
  if (write) {
    chmodSync(root, 0o700)
    writePrivate(manifest, content)
  } else if (readFileSync(manifest, 'utf8') !== content) throw new Error('Evidence manifest changed')
  return rows
}

if (import.meta.main) {
  const [, , root, flag] = Bun.argv
  if (!root || (flag && flag !== '--write')) throw new Error('Usage: bun swarm/verify-wave.mjs ROOT [--write]')
  console.log(`${verifyWave(root, flag === '--write').length} evidence files checked`)
}
