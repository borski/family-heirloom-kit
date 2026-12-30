import { createHash } from 'node:crypto'
import { chmodSync, lstatSync, readFileSync, readdirSync } from 'node:fs'
import { posix, join } from 'node:path'
import { writePrivate } from '../lib/output.mjs'

function* files(root, prefix = '') {
  for (const entry of readdirSync(join(root, prefix), { withFileTypes: true })) {
    const path = posix.join(prefix, entry.name)
    if (entry.isSymbolicLink()) throw new Error(`Unexpected symlink: ${path}`)
    if (entry.isFile() && entry.name.toLowerCase() === 'manifest.json' && entry.name !== 'manifest.json') {
      throw new Error('Evidence filename conflicts with manifest.json')
    }
    if (entry.isDirectory()) yield* files(root, path)
    else if (entry.isFile() && path !== 'manifest.json') yield path
  }
}

function checkLinks(path, text, paths) {
  const refs = /\]\(\s*(?:<([^>]+)>|([^\s)]+))|\b(?:src|href)\s*=\s*["']([^"']+)["']|^\s*\[[^\]]+\]:\s*(\S+)/gim
  for (const match of text.matchAll(refs)) {
    const ref = match.slice(1).find(Boolean)
    if (/^(?:https?:|mailto:|data:)/i.test(ref)) continue
    const relative = decodeURIComponent(ref.split(/[?#]/)[0])
    if (!relative) continue
    const target = posix.join(posix.dirname(path), relative)
    if (/^(?:\/|[a-z]+:)/i.test(relative) || relative.includes('\\') || !paths.has(target)) {
      throw new Error(`Bad evidence link in ${path}: ${relative}`)
    }
  }
}

export function verifyWave(root, write = false) {
  if (!lstatSync(root).isDirectory()) throw new Error('Use a private evidence directory, not a link')
  const paths = new Set([...files(root)].sort())
  if (!paths.size) throw new Error('Empty evidence directory')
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
  const manifest = join(root, 'manifest.json')
  const content = JSON.stringify(rows, null, 2) + '\n'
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
