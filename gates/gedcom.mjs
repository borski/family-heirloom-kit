import { assertCleanZeroLeak, redact } from './redact.mjs'
import { validate } from '../lib/archive.mjs'

const header = [
  '0 HEAD', '1 SOUR HEIRLOOM', '1 SUBM @S1@', '1 GEDC', '2 VERS 5.5.1',
  '2 FORM LINEAGE-LINKED', '1 CHAR UTF-8', '0 @S1@ SUBM', '1 NAME Family Archive'
]

function render(source) {
  const { people } = redact(validate(source))
  if (!people.some(p => !p.living)) throw new Error('No deceased people to export')
  const byId = new Map(people.map((p, n) => [p.id, { ...p, ref: `@I${n + 1}@`, links: [] }]))
  const families = new Map()
  function familyFor(ids) {
    const key = [...ids].sort().join(',')
    if (!families.has(key)) {
      const ref = `@F${families.size + 1}@`
      const rows = [`0 ${ref} FAM`]
      const parents = ids.map(id => byId.get(id))
      const roles = new Set()
      for (const parent of parents) {
        const role = parent.sex === 'F' || (parent.sex === 'U' && parents.some(p => p.sex === 'M'))
          || (parent.sex === 'U' && roles.has('HUSB')) ? 'WIFE' : 'HUSB'
        if (roles.has(role)) throw new Error('Cannot express these parent roles in the 5.5.1 subset')
        roles.add(role)
        rows.push(`1 ${role} ${parent.ref}`)
        parent.links.push(`1 FAMS ${ref}`)
      }
      families.set(key, { ref, rows })
    }
    return families.get(key)
  }
  for (const child of byId.values()) {
    if (!child.parents.length) continue
    const family = familyFor(child.parents)
    family.rows.push(`1 CHIL ${child.ref}`)
    child.links.push(`1 FAMC ${family.ref}`)
  }
  const ids = new Map(source.people.map((p, i) => [p.id, people[i].id]))
  for (const p of source.people) {
    for (const id of p.spouses ?? []) familyFor([ids.get(p.id), ids.get(id)])
  }
  const rows = [...header]
  for (const p of byId.values()) {
    if (/[\x00-\x1f@/]/.test(p.name) || p.name.length > 120) throw new Error('Unsafe GEDCOM name')
    const name = p.living ? p.name : p.name.trim().replace(/ ([^ ]+)$/, ' /$1/')
    rows.push(`0 ${p.ref} INDI`, `1 NAME ${name}`, `1 SEX ${p.sex}`)
    if (!p.living) {
      if (p.born) rows.push('1 BIRT', `2 DATE ${p.born}`)
      if (p.died) rows.push('1 DEAT', `2 DATE ${p.died}`)
      else rows.push('1 DEAT Y')
    }
    rows.push(...p.links)
  }
  for (const family of families.values()) rows.push(...family.rows)
  return [...rows, '0 TRLR', ''].join('\r\n')
}

// Validate this export profile, not arbitrary third-party GEDCOM extensions.
export function validateGedcom(text, source) {
  assertCleanZeroLeak(text, source)
  if (text !== render(source)) throw new Error('GEDCOM differs from the approved export')
  const graph = new Map()
  let current
  for (const line of text.split('\r\n')) {
    const record = line.match(/^0 (@[IF]\d+@) (INDI|FAM)$/)
    if (record) {
      current = new Set()
      graph.set(record[1], current)
    }
    const link = line.match(/^1 (?:FAM[SC]|HUSB|WIFE|CHIL) (@[IF]\d+@)$/)
    if (link) current.add(link[1])
  }
  const queue = new Set([graph.keys().next().value])
  for (const id of queue) {
    for (const other of graph.get(id)) {
      if (!graph.get(other)?.has(id)) throw new Error('Nonreciprocal family reference')
      queue.add(other)
    }
  }
  if (queue.size !== graph.size || graph.size < 2) throw new Error('Disconnected individual')
}

export function exportGedcom(source) {
  const text = render(source)
  validateGedcom(text, source)
  return text
}

if (import.meta.main) {
  const source = await Bun.file(Bun.argv[2]).json()
  if (Bun.argv[3]) validateGedcom(await Bun.file(Bun.argv[3]).text(), source)
  else process.stdout.write(exportGedcom(source))
}
