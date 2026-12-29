// Unknown life status stays private. Relationships use fresh keys, never source IDs.
const hidden = person => person.living !== false || person.private === true
const contact = /^(?:email|phone|address|birthDate|dob|location|contact|notes|privateTerms)$/i
const strings = value => typeof value === 'string' ? [value] :
  value && typeof value === 'object' ? Object.values(value).flatMap(strings) : []

export function approvedItems(source, items) {
  const eligible = new Set(source.people.filter(person => !hidden(person)).map(person => person.id))
  return (items ?? []).filter(item => item.approved === true && !item.private && !item.living &&
    (item.subjects ?? []).every(id => eligible.has(id)))
}

function forbidden(source) {
  const terms = new Set(source.privateTerms ?? [])
  function visit(value, personal = false) {
    if (!value || typeof value !== 'object') return
    const restricted = personal || value.private === true || value.living === true
    for (const [key, item] of Object.entries(value)) {
      // These fields contain schema-validated IDs and enums, not private prose.
      if (['id', 'parents', 'spouses', 'subjects', 'sex', 'role', 'parentEvidence'].includes(key)) continue
      if (contact.test(key) || restricted) {
        for (const term of strings(item)) terms.add(term)
      }
      visit(item, restricted)
    }
  }
  visit(source)
  const publicYears = new Set(source.people.filter(p => !hidden(p)).flatMap(p => [p.born, p.died]))
  for (const person of source.people.filter(hidden)) {
    terms.add(person.name)
    if (person.born && !publicYears.has(person.born)) terms.add(String(person.born))
    for (const alias of person.aliases ?? []) terms.add(alias)
  }
  const patterns = [...terms].filter(term => term && term !== 'Living').map(term => term.normalize('NFKC').trim())
    .filter(Boolean).sort((a, b) => b.length - a.length)
    .map(term => term.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/\s+/g, '\\s+'))
  // Treat short terms as whole words so initials don't erase unrelated text.
  return patterns.map(term => new RegExp(term.length <= 3 ?
    `(?<![\\p{L}\\p{N}])${term}(?![\\p{L}\\p{N}])` : term, 'giu'))
}

export function assertCleanZeroLeak(output, source) {
  const rules = forbidden(source)
  function check(value) {
    if (typeof value === 'string') {
      if (rules.some(rule => value.normalize('NFKC').search(rule) !== -1)) {
        throw new Error('Private text found. Publication stopped.')
      }
    } else if (value && typeof value === 'object') {
      if (value.living === true && (value.name !== 'Living' || value.sex !== 'U' ||
        Object.keys(value).some(key => !['name', 'sex', 'id', 'parents', 'living'].includes(key)))) {
        throw new Error('Living record contains identifying fields')
      }
      for (const [key, child] of Object.entries(value)) {
        if (contact.test(key)) throw new Error('Private field found')
        check(key)
        check(child)
      }
    }
  }
  check(output)
}

export function redact(source) {
  const rules = forbidden(source)
  function clean(value) {
    if (typeof value === 'string') return rules.reduce((s, re) => s.replace(re, '[private]'), value.normalize('NFKC'))
    if (Array.isArray(value)) return value.filter(item => !item?.private).map(clean)
    if (value && typeof value === 'object') {
      if (value.private || value.living) return '[private]'
      return Object.fromEntries(Object.entries(value)
        .filter(([key]) => !contact.test(key))
        .map(([key, item]) => [clean(key), clean(item)]))
    }
    return value
  }
  const ids = new Map(source.people.map(({ id }, n) => [id, `p${n + 1}`]))
  const visible = new Set(source.people.filter(p => !hidden(p)).map(p => p.id))
  if (ids.size !== source.people.length) throw new Error('Duplicate person')
  const people = source.people.map(person => {
    const id = ids.get(person.id)
    const parents = (person.parents ?? []).map(key => ids.get(key))
    if (parents.some(key => !key || key === id)) throw new Error('Invalid parent')
    if (hidden(person)) return { id, parents, living: true, name: 'Living', sex: 'U' }
    const { name, sex = 'U', born, died, bio, personal, quote, parentEvidence, source: citation } = person
    const spouses = (person.spouses ?? []).filter(key => visible.has(key)).map(key => ids.get(key))
    return { id, parents, spouses, living: false, ...clean({ name, sex, born, died, bio, personal, quote, parentEvidence, source: citation }) }
  })
  const approved = approvedItems(source, source.plates)
  const plates = approved.map(({ caption, role, boxes = [], subjects = [] }) => ({
    subjects: subjects.map(id => ids.get(id)),
    ...clean({ caption, role, boxes: boxes.filter(box => !box.private && !box.living).map(({ rect, text }) => ({ rect, text })) })
  }))
  const chapters = (source.chapters ?? []).map(({ title, body, plates = [] }) => ({
    title: clean(title), body: clean(body), plates: plates.map(file => approved.findIndex(p => p.file === file)).filter(i => i >= 0)
  }))
  const places = approvedItems(source, source.places).map(({ name, lat, lon, note, region, day }) =>
    clean({ name, lat, lon, note, region, day }))
  const output = { title: clean(source.title), people, plates, places, chapters }
  assertCleanZeroLeak(output, source)
  return output
}

if (import.meta.main) console.log(JSON.stringify(redact(await Bun.file(Bun.argv[2]).json()), null, 2))
