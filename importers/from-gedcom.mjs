import { validate } from '../lib/archive.mjs'
import { writeDraft } from '../lib/output.mjs'

const months = 'JAN FEB MAR APR MAY JUN JUL AUG SEP OCT NOV DEC'.split(' ')
function eventYear(value) {
  const match = value.match(/^(?:(\d{1,2}) ([A-Z]{3}) )?(\d{4})$/)
  if (!match) return
  const year = Number(match[3])
  if (!year || !match[1]) return year
  const month = months.indexOf(match[2])
  const day = Number(match[1])
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0)
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]
  if (day >= 1 && day <= days[month]) return year
}

export function fromGedcom(text) {
  const records = new Map()
  let current
  let event
  let version
  let end = false
  for (const line of text.replace(/^\uFEFF/, '').trimEnd().split(/\r\n?|\n/)) {
    const parts = line.match(/^(\d+) (?:(@[^@ ]+@) )?(\w+)(?: (.*))?$/)
    if (!parts || end) throw new Error('Invalid GEDCOM line')
    const [, level, ref, tag, value = ''] = parts
    if (level === '0') {
      current = { tag, ref, parents: [], children: [] }
      event = null
      if (tag === 'TRLR') end = true
      if (tag === 'INDI' || tag === 'FAM') {
        if (!ref || records.has(ref)) throw new Error('Missing or repeated record key')
        records.set(ref, current)
      }
      continue
    }
    if (!current) throw new Error('Missing record')
    if (level === '1') event = tag
    if (tag === 'RESN' && value.trim() && value.trim().toLowerCase() !== 'none') {
      if (level === '2' && event === 'BIRT') current.hideBirth = true
      else if (level === '2' && event === 'DEAT') current.hideDeath = true
      else current.private = true
    }
    if (current.tag === 'HEAD' && event === 'GEDC' && level === '2' && tag === 'VERS') version = value
    if (current.tag === 'INDI') {
      if ((level === '1' && tag === 'NAME') || (level === '2' && tag === 'NICK' && event === 'NAME')) {
        const name = value.replaceAll('/', '').trim()
        if (tag === 'NAME' && current.name === undefined) current.name = name
        else {
          for (const alias of tag === 'NICK' ? name.split(',') : [name]) {
            if (alias.trim()) (current.aliases ??= []).push(alias.trim())
          }
        }
      }
      if (level === '1' && tag === 'SEX') current.sex = ['M', 'F'].includes(value) ? value : 'U'
      if (level === '1' && tag === 'DEAT') {
        if (current.deathSeen || (value !== '' && value !== 'Y')) {
          event = null
          delete current.died
          current.confirmed = false
        } else current.confirmed = value === 'Y'
        current.deathSeen = true
      }
      if (level === '2' && tag === 'DATE') {
        const year = eventYear(value)
        if (year && event === 'BIRT') current.born = year
        if (year && event === 'DEAT') current.died = year
      }
    }
    if (current.tag === 'FAM' && level === '1') {
      if (tag === 'HUSB' || tag === 'WIFE') current.parents.push(value)
      if (tag === 'CHIL') current.children.push(value)
    }
  }
  if (version !== '5.5.1' || !end) throw new Error('Expected a complete GEDCOM 5.5.1 file')
  const people = new Map()
  for (const row of records.values()) {
    if (row.tag !== 'INDI') continue
    const { name, sex = 'U' } = row
    const born = row.hideBirth ? undefined : row.born
    const died = row.hideDeath ? undefined : row.died
    people.set(row.ref, {
      id: `i${people.size + 1}`, name: name || 'Unknown', parents: [], sex,
      living: row.hideDeath || (!row.confirmed && !died), ...(born && { born }), ...(died && { died }),
      ...(row.private && { private: true }), ...(row.aliases && { aliases: row.aliases })
    })
  }
  const linked = new Set()
  const partners = new Set()
  for (const family of records.values()) {
    if (family.tag !== 'FAM' || family.private) continue
    if (family.parents.length > 2) throw new Error('Review families with more than two parents before import')
    for (const ref of [...family.parents, ...family.children]) {
      if (!people.has(ref)) throw new Error('Missing family member')
    }
    if (family.parents.length === 2) {
      const [a, b] = family.parents.map(ref => people.get(ref))
      const pair = [a.id, b.id].sort().join(',')
      if (!partners.has(pair)) {
        partners.add(pair)
        a.spouses ??= []
        a.spouses.push(b.id)
      }
    }
    for (const ref of family.children) {
      const child = people.get(ref)
      if (linked.has(ref)) throw new Error('Review multiple parent families before import')
      linked.add(ref)
      child.parents = family.parents.map(key => people.get(key).id)
    }
  }
  return validate({ title: 'Family archive', people: [...people.values()] })
}

if (import.meta.main) {
  const bytes = await Bun.file(Bun.argv[2]).bytes()
  const text = new TextDecoder('utf-8', { fatal: true }).decode(bytes)
  writeDraft(fromGedcom(text))
}
