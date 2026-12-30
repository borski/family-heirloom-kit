import { createHash } from 'node:crypto'
import { chmodSync, closeSync, lstatSync, readFileSync, readdirSync, realpathSync } from 'node:fs'
import { dirname, posix, join, resolve } from 'node:path'
import { decodeEntities } from '../gates/redact.mjs'
import { archivePath } from '../lib/archive.mjs'
import { projectLock, stageBuild, writePrivate } from '../lib/output.mjs'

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
  // WHATWG srcset splitting loop and descriptor tokenizer. Interior
  // commas are URL characters, not separators, even for local filenames.
  let pos = 0
  while (pos < text.length) {
    while (pos < text.length && /[, \t\r\n\f]/.test(text[pos])) pos++
    if (pos === text.length) return
    const start = pos
    while (pos < text.length && !/[ \t\r\n\f]/.test(text[pos])) pos++
    const url = text.slice(start, pos)
    yield url.replace(/,+$/, '')
    if (url.endsWith(',')) continue
    let parens = false
    while (pos < text.length) {
      const c = text[pos++]
      if (c === ',' && !parens) break
      if (c === '(' || c === ')') parens = c === '('
    }
  }
}

function* references(text) {
  const urls = []
  new HTMLRewriter().on('*', {
    element(tag) {
      if (tag.tagName === 'base') throw new Error('HTML base element changes evidence links')
      for (const [key, value] of tag.attributes) {
        if (key === 'srcset' || (tag.tagName === 'link' && key === 'imagesrcset')) {
          for (const url of candidates(decodeEntities(value, true))) urls.push(url)
        } else if (['src', 'href', 'xlink:href', 'poster'].includes(key) || (tag.tagName === 'object' && key === 'data')) {
          urls.push(decodeEntities(value, true).replace(/^[ \t\r\n\f]+|[ \t\r\n\f]+$/g, ''))
        }
      }
    }
  }).transform(text)
  yield* urls
  // Unwrap nested list and quote markers, including continuation lines.
  text = text.replace(/\r\n?/g, '\n').replace(/^[ \t]*(?:(?:>|(?:[-+*]|\d+[.)])[ \t])[ \t]*)+/gm, '')
  for (const m of text.matchAll(/\]\(\s*/g)) yield destination(text.slice(m.index + m[0].length))
  const refs = /^\s*\[(?:\\.|[^\]\\])+\]:\s*(<[^<>\r\n]*>|\S+)/gm
  for (const match of text.matchAll(refs)) yield destination(match[1])
}

function checkLinks(path, text, paths) {
  for (const ref of references(text)) {
    if (/^(?:https?:|mailto:|data:)/i.test(ref)) continue
    const relative = decodeURIComponent(ref.split(/[?#]/)[0])
    if (!relative) continue
    // A final slash or dot segment denotes a directory, not a file.
    if (relative.startsWith('/') || /[\\:]/.test(relative) || /(?:^|\/)\.{0,2}$/.test(relative) ||
        !paths.has(posix.join(posix.dirname(path), relative))) {
      throw new Error(`Bad evidence link in ${path}: ${relative}`)
    }
  }
}

function checkWave(root, write) {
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
    // Stage beside the case directory, never among the files being hashed.
    writePrivate(manifest, content, dirname(root))
  } else if (readFileSync(manifest, 'utf8') !== content) throw new Error('Evidence manifest changed')
  return rows
}

export function verifyWave(root, write = false) {
  root = resolve(root)
  const lock = projectLock(dirname(root))
  try {
    return checkWave(root, write)
  } finally {
    closeSync(lock)
  }
}

// Only the outer transaction receives the locked project directory. Nested
// book and atlas builds share that evidence check and archive snapshot.
export async function stagePublication({ out, input }, prepare) {
  let sourceLock
  try {
    return await stageBuild(out, (stage, project) => {
      if (project) {
        const evidence = join(project, 'case')
        if (lstatSync(evidence, { throwIfNoEntry: false })) checkWave(evidence, false)
        // A separate export directory must not bypass the input project's
        // gate. Keep its lock through the final install as well.
        const source = dirname(realpathSync(archivePath(input)))
        if (source !== realpathSync(project)) {
          sourceLock = projectLock(source)
          const records = join(source, 'case')
          if (lstatSync(records, { throwIfNoEntry: false })) checkWave(records, false)
        }
      }
      return prepare(stage)
    })
  } finally {
    if (sourceLock !== undefined) closeSync(sourceLock)
  }
}

if (import.meta.main) {
  const [, , root, flag] = Bun.argv
  if (!root || (flag && flag !== '--write')) throw new Error('Usage: bun swarm/verify-wave.mjs ROOT [--write]')
  console.log(`${verifyWave(root, flag === '--write').length} evidence files checked`)
}
