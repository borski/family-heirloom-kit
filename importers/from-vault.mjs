import { readFileSync, readdirSync } from 'node:fs'
import { join, basename } from 'node:path'
import { validate } from '../lib/archive.mjs'
import { writeDraft } from '../lib/output.mjs'

function* notes(dir) {
  for (const item of readdirSync(dir, { withFileTypes: true }).sort((a, b) => Buffer.compare(Buffer.from(a.name), Buffer.from(b.name)))) {
    const path = join(dir, item.name)
    if (item.name.startsWith('.')) continue
    if (item.isDirectory()) yield* notes(path)
    else if (item.isFile() && item.name.endsWith('.md')) yield path
  }
}

const unquote = value => value.trim().replace(/^(['"])(.*)\1$/, '$2')
function list(value = '') {
  const items = []
  let rest = value.replace(/^\[|\]$/g, '').trim()
  while (rest) {
    const match = rest.match(/^(?:"([^"]*)"|'([^']*)'|([^"',][^,]*|))\s*(?:,|$)/)
    if (!match) throw new Error('Invalid quoted vault list')
    const item = (match[1] ?? match[2] ?? match[3]).trim()
    if (item) items.push(item)
    rest = rest.slice(match[0].length).trim()
  }
  return items
}

// Deliberately narrow front matter. Never copy a vault's raw private notes.
export function fromVault(dir) {
  const people = []
  const decoder = new TextDecoder('utf-8', { fatal: true })
  for (const path of notes(dir)) {
    const note = decoder.decode(readFileSync(path)).replaceAll('\r\n', '\n')
    const block = note.match(/^---\n([\s\S]*?)\n---(?:\n|$)/)
    if (!block) continue
    const fields = Object.create(null)
    for (const line of block[1].split('\n')) {
      const pair = line.match(/^(\w+):\s*(.*)$/)
      if (!pair) throw new Error('Use one key and value per line')
      if (Object.hasOwn(fields, pair[1])) throw new Error('Duplicate vault field')
      fields[pair[1]] = unquote(pair[2])
    }
    if (fields.type !== 'person' && (Object.hasOwn(fields, 'type') || !fields.name)) continue
    const person = {
      id: fields.id || basename(path, '.md'),
      name: fields.name || 'Unknown',
      sex: fields.sex || 'U',
      living: fields.living !== 'false',
      parents: list(fields.parents),
      spouses: list(fields.spouses)
    }
    if (fields.aliases) person.aliases = list(fields.aliases)
    if (fields.private && fields.private !== 'false') person.private = true
    for (const key of ['born', 'died']) {
      if (!fields[key]) continue
      if (!/^\d{1,4}$/.test(fields[key]) || !Number(fields[key])) throw new Error('Expected decimal year from 1 to 9999')
      if (key !== 'died' || !person.living) person[key] = Number(fields[key])
    }
    for (const key of ['bio', 'personal', 'source', 'quote', 'parentEvidence']) if (fields[key]) person[key] = fields[key]
    people.push(person)
  }
  return validate({ title: 'Family archive', people })
}

if (import.meta.main) writeDraft(fromVault(Bun.argv[2]))
