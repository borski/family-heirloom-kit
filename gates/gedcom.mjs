import { assertCleanZeroLeak, redact } from './redact.mjs'
import { parseUniqueJSON, validate } from '../lib/archive.mjs'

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
  const anonymous = new Set()
  for (const p of byId.values()) {
    if (/[\x00-\x1f\x7f-\x9f\u2028\u2029@/]/.test(p.name) || [...p.name].length > 120) throw new Error('Unsafe GEDCOM name')
    const name = p.living ? p.name : p.name.trim().replace(/ ([^ ]+)$/, ' /$1/')
    if (p.living) anonymous.add(rows.length + 1)
    rows.push(`0 ${p.ref} INDI`, `1 NAME ${name}`, `1 SEX ${p.sex}`)
    if (!p.living) {
      if (p.born) rows.push('1 BIRT', `2 DATE ${String(p.born).padStart(4, '0')}`)
      if (p.died) rows.push('1 DEAT', `2 DATE ${String(p.died).padStart(4, '0')}`)
      else rows.push('1 DEAT Y')
    }
    rows.push(...p.links)
  }
  for (const family of families.values()) rows.push(...family.rows)
  rows.push('0 TRLR', '')
  // Only generated structural values are exempt. Validation still compares
  // all rows of an existing file with this exact export.
  assertCleanZeroLeak(rows.map((row, i) => {
    if (anonymous.has(i) && row === '1 NAME Living') return '1 NAME '
    return /^1 SEX [MFU]$/.test(row) ? '1 SEX ' : row
  }).join('\r\n'), source)
  return rows.join('\r\n')
}

// Validate this export profile, not arbitrary third-party GEDCOM extensions.
export function validateGedcom(text, source) {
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
  if (graph.size === 0) throw new Error('Empty GEDCOM')
  for (const [id, targets] of graph) {
    for (const other of targets) {
      if (!graph.get(other)?.has(id)) throw new Error('Nonreciprocal family reference')
    }
  }
}

export function exportGedcom(source) {
  const text = render(source)
  validateGedcom(text, source)
  return text
}

if (import.meta.main) {
  const source = parseUniqueJSON(await Bun.file(Bun.argv[2]).text())
  if (Bun.argv[3]) validateGedcom(await Bun.file(Bun.argv[3]).text(), source)
  else process.stdout.write(exportGedcom(source))
}
