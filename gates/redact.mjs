// Unknown life status stays private. Relationships use fresh keys, never source IDs.
const hidden = person => person.living !== false || person.private === true
const contact = /^(?:email|phone|address|birthDate|dob|location|contact|notes|privateTerms)$/i
const viewerKey = /^(?:title|people|plates|places|chapters|en|es|id|name|living|sex|parents|spouses|born|died|bio|personal|quote|parentEvidence|source|subjects|role|caption|boxes|src|rect|text|body|lat|lon|note|region|day)$/
const unspaced = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\p{Script=Thai}]/u
const marker = '[private]'
const eligibleIds = source => new Set(source.people.filter(person => !hidden(person)).map(person => person.id))
const publicSubjects = (item, eligible) => (item.subjects ?? []).every(id => eligible.has(id))

export function approvedItems(source, items) {
  const eligible = eligibleIds(source)
  return (items ?? []).filter(item => item.approved === true && !item.private && !item.living &&
    publicSubjects(item, eligible))
}

function forbidden(source) {
  const terms = new Set()
  const eligible = eligibleIds(source)
  function visit(value, personal = false) {
    if (personal && typeof value === 'string') terms.add(value)
    if (!value || typeof value !== 'object') return
    const restricted = personal || value.private === true || value.living === true || !publicSubjects(value, eligible)
    for (const [key, item] of Object.entries(value)) {
      // These fields contain schema-validated IDs and enums, not private prose.
      if (['id', 'parents', 'spouses', 'subjects', 'sex', 'role', 'parentEvidence'].includes(key)) continue
      visit(item, restricted || contact.test(key))
    }
  }
  visit(source)
  const publicYears = new Set(source.people.filter(p => !hidden(p)).flatMap(p => [p.born, p.died]))
  for (const person of source.people.filter(hidden)) {
    visit(person, true)
    for (const year of [person.born, person.died]) {
      if (year && !publicYears.has(year)) terms.add(String(year))
    }
  }
  return [...terms].map(term => term.normalize('NFKC').trim()).filter(term => term && term !== 'Living').map(term => {
    const size = [...term].length
    const short = size <= 3 && (size < 2 || !unspaced.test(term))
    const pattern = term.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/\s+/g, '\\s+')
    const word = short ? `(?<![\\p{L}\\p{N}])${pattern}(?![\\p{L}\\p{N}])` : pattern
    // Look ahead to include overlapping occurrences of the same term.
    return new RegExp(`(?=(${word}))`, 'giu')
  })
}

function cleanPart(text, rules) {
  const spans = []
  for (const rule of rules) {
    for (const match of text.matchAll(rule)) spans.push([match.index, match.index + match[1].length])
  }
  let result = ''
  let end = 0
  for (const [from, to] of spans.sort((a, b) => a[0] - b[0])) {
    if (from >= end) result += text.slice(end, from) + marker
    end = Math.max(end, to)
  }
  return result + text.slice(end)
}

export function assertCleanZeroLeak(output, source) {
  const rules = forbidden(source)
  function check(value) {
    if (typeof value === 'string') {
      if (value.normalize('NFKC').split(marker).some(part => rules.some(rule => part.search(rule) !== -1))) {
        throw new Error('Private text found. Publication stopped.')
      }
    } else if (value && typeof value === 'object') {
      if (value.living === true && (value.name !== 'Living' || value.sex !== 'U' ||
        Object.keys(value).some(key => !['name', 'sex', 'id', 'parents', 'living'].includes(key)))) {
        throw new Error('Living record contains identifying fields')
      }
      for (const [key, child] of Object.entries(value)) {
        if (contact.test(key) || key === 'private' || key === 'aliases') throw new Error('Private field found')
        if (!viewerKey.test(key)) check(key)
        if (key === 'src' && /^data:image\/(?:jpeg|png)\x3bbase64,[A-Za-z0-9+/]+=*$/.test(child)) continue
        if ((key === 'born' || key === 'died') && typeof child === 'number') check(String(child))
        check(child)
      }
    }
  }
  check(output)
}

// Decode the entities emitted by both template engines, including numeric
// references in overrides. Fail closed on unsupported named references.
const entities = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", nbsp: ' ' }
export function checkHTML(html, source, expected) {
  if (expected !== undefined) {
    const island = /<script\b([^>]*\sid\s*=\s*["']archive["'][^>]*)>([\s\S]*?)<\/script>/gi
    const matches = [...html.matchAll(island)]
    if (matches.length !== 1 || !/\stype\s*=\s*["']application\/json["']/i.test(matches[0][1])) {
      throw new Error('Expected one viewer JSON island')
    }
    const payload = matches[0][2].trim()
    const data = JSON.parse(payload)
    assertCleanZeroLeak(data, source)
    if (payload !== expected) throw new Error('Viewer data differs from the approved edition')
    html = html.replace(island, '')
  }
  const text = html.replace(/<img src="data:image\/(?:jpeg|png)\x3bbase64,([^"]+)"/g, (tag, encoded) =>
    /^[A-Za-z0-9+/]+=*$/.test(encoded.replaceAll('&#43\x3b', '+')) ? '<img src="data:image/"' : tag)
  assertCleanZeroLeak(text, source)
  const decoded = text.replace(/&(#(?:[xX][\da-fA-F]+|\d+)\x3b?|[a-zA-Z][a-zA-Z0-9]*\x3b)/g, (_, ref) => {
    const key = ref.replace(/\x3b$/, '')
    if (key[0] === '#') return String.fromCodePoint(Number(key.slice(1).replace(/^x/i, '0x')))
    if (!Object.hasOwn(entities, key)) throw new Error('Unsupported HTML entity')
    return entities[key]
  })
  assertCleanZeroLeak(decoded, source)
}

export function redact(source) {
  const rules = forbidden(source)
  function clean(value) {
    if (typeof value === 'string') return value.normalize('NFKC').split(marker).map(part => cleanPart(part, rules)).join(marker)
    if (Array.isArray(value)) return value.filter(item => !item?.private).map(clean)
    if (value && typeof value === 'object') {
      if (value.private || value.living) return '[private]'
      return Object.fromEntries(Object.entries(value)
        .filter(([key]) => !contact.test(key))
        .map(([key, item]) => [key, clean(item)]))
    }
    return value
  }
  const ids = new Map(source.people.map(({ id }, n) => [id, `p${n + 1}`]))
  const visible = eligibleIds(source)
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
    role, ...clean({ caption, boxes: boxes.filter(box => !box.private && !box.living).map(({ rect, text }) => ({ rect, text })) })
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
