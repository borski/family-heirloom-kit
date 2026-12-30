import { readFileSync, readdirSync } from 'node:fs'
import { join, basename } from 'node:path'
import { validate } from '../lib/archive.mjs'

function* notes(dir) {
  for (const item of readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name, 'en'))) {
    const path = join(dir, item.name)
    if (item.name.startsWith('.')) continue
    if (item.isDirectory()) yield* notes(path)
    else if (item.isFile() && item.name.endsWith('.md')) yield path
  }
}

// Deliberately narrow front matter. Never copy a vault's raw private notes.
export function fromVault(dir) {
  const people = []
  for (const path of notes(dir)) {
    const note = readFileSync(path, 'utf8').replaceAll('\r\n', '\n')
    const block = note.match(/^---\n([\s\S]*?)\n---(?:\n|$)/)
    if (!block) continue
    const fields = Object.create(null)
    for (const line of block[1].split('\n')) {
      const pair = line.match(/^(\w+):\s*(.*)$/)
      if (!pair) throw new Error('Use one key and value per line')
      if (Object.hasOwn(fields, pair[1])) throw new Error('Duplicate vault field')
      fields[pair[1]] = pair[2].trim().replace(/^(['"])(.*)\1$/, '$2')
    }
    if (fields.type !== 'person' && !fields.name) continue
    const person = {
      id: fields.id || basename(path, '.md'),
      name: fields.name || 'Unknown',
      sex: fields.sex || 'U',
      living: fields.living !== 'false',
      parents: (fields.parents ?? '').replace(/^\[|\]$/g, '').split(',').map(s => s.trim()).filter(Boolean),
      spouses: (fields.spouses ?? '').replace(/^\[|\]$/g, '').split(',').map(s => s.trim()).filter(Boolean)
    }
    if (fields.private) person.private = fields.private !== 'false'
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

if (import.meta.main) console.log(JSON.stringify(fromVault(Bun.argv[2]), null, 2))
