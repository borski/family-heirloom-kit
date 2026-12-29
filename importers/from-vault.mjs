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
    const fields = Object.fromEntries(block[1].split('\n').map(line => {
      const pair = line.match(/^(\w+):\s*(.*)$/)
      if (!pair) throw new Error('Use one key and value per line')
      return [pair[1], pair[2].trim().replace(/^(['"])(.*)\1$/, '$2')]
    }))
    if (fields.type !== 'person' && !fields.name) continue
    const person = {
      id: fields.id || basename(path, '.md'),
      name: fields.name || note.match(/^# (.+)$/m)?.[1] || 'Unknown',
      sex: fields.sex || 'U',
      living: fields.living !== 'false',
      parents: (fields.parents ?? '').replace(/^\[|\]$/g, '').split(',').map(s => s.trim()).filter(Boolean),
      spouses: (fields.spouses ?? '').replace(/^\[|\]$/g, '').split(',').map(s => s.trim()).filter(Boolean)
    }
    if (fields.private) person.private = fields.private !== 'false'
    if (fields.born) person.born = Number(fields.born)
    if (!person.living && fields.died) person.died = Number(fields.died)
    for (const key of ['bio', 'personal', 'source', 'quote', 'parentEvidence']) if (fields[key]) person[key] = fields[key]
    people.push(person)
  }
  return validate({ title: 'Family archive', people })
}

if (import.meta.main) console.log(JSON.stringify(fromVault(Bun.argv[2]), null, 2))
