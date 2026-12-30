// Unknown life status stays private. Relationships use fresh keys, never source IDs.
const hidden = person => person.living !== false || person.private === true
const contact = /^(?:email|phone|address|birthDate|dob|location|contact|notes|privateTerms)$/i
const viewerKey = /^(?:title|people|plates|places|chapters|en|es|id|name|living|sex|parents|spouses|born|died|bio|personal|quote|parentEvidence|source|subjects|role|caption|boxes|src|rect|text|body|lat|lon|note|region|day)$/
const unspaced = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}\p{Script=Tibetan}]/u
const normalize = value => value.replace(/[\p{Cf}\p{Default_Ignorable_Code_Point}]/gu, '').normalize('NFKC')
export const hasText = value => /[^\s\u0085]/u.test(normalize(value))
const marker = '[private]'
const imageURL = /data[ \t\r\n\f]*:[^"'>)]*?image\//i
const stripURLWhitespace = text => text.replace(/[ \t\r\n\f]/g, '')
const blocks = new Set(`p div li ul ol h1 h2 h3 h4 h5 h6 section article header footer nav aside main figure figcaption
  blockquote tr td th dt dd br hr title pre table`.split(/\s+/))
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
    if (personal && typeof value === 'string') {
      for (const part of normalize(value).split(marker)) terms.add(part.replace(/^[\s\u0085]+|[\s\u0085]+$/g, ''))
    }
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
  return [...terms].filter(term => term && term !== 'Living').map(term => {
    if (Buffer.byteLength(term) > 16 * 1024) throw new Error('Private term too long, shorten it before publication')
    const size = [...term].length
    const short = size <= 3 && !unspaced.test(term)
    const pattern = term.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/[\s\u0085]+/g, '[\\s\\u0085]*')
      .replace(/['’‘ʼ′]/gu, "['’‘ʼ′]").replace(/[-‐‑]/gu, '[-‐‑]')
    const letter = '[\\p{L}\\p{N}\\p{M}]'
    let left = `(?<!${letter})`
    if (short && size >= 2) {
      const clitics = /^\p{Script=Hebrew}+$/u.test(term) ? 'ובלמכש' : /^\p{Script=Arabic}+$/u.test(term) ? 'وبلكف' : ''
      if (clitics) left = `(?:${left}|(?<=${left}[${clitics}]))`
    }
    const word = short ? `${left}${pattern}(?!${letter})` : pattern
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

export function assertCleanZeroLeak(output, source, approved = new Set()) {
  const rules = forbidden(source)
  function check(value) {
    if (typeof value === 'string') {
      if (typeof output === 'object' && imageURL.test(stripURLWhitespace(value))) throw new Error('Unapproved inline image')
      if (normalize(value).split(marker).some(part => rules.some(rule => part.search(rule) !== -1))) {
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
        if (key === 'src' && approved.has(child)) continue
        if (key === 'sex' && ['M', 'F', 'U'].includes(child)) continue
        if ((key === 'born' || key === 'died') && typeof child === 'number') check(String(child))
        check(child)
      }
    }
  }
  check(output)
}

// Legacy HTML references can consume a prefix without a semicolon, even
// immediately before another letter. Reject unsupported ones rather than
// scanning the wrong visible text.
const entities = {
  amp: '&', AMP: '&', lt: '<', LT: '<', gt: '>', GT: '>', quot: '"', QUOT: '"', apos: "'", nbsp: '\u00a0',
  Tab: '\t', NewLine: '\n', colon: ':', period: '.', sol: '/', num: '#', quest: '?', percnt: '%', equals: '='
}
const legacy = `AElig AMP Aacute Acirc Agrave Aring Atilde Auml COPY Ccedil ETH Eacute Ecirc Egrave Euml GT Iacute
  Icirc Igrave Iuml LT Ntilde Oacute Ocirc Ograve Oslash Otilde Ouml QUOT REG THORN Uacute Ucirc Ugrave Uuml Yacute
  aacute acirc acute aelig agrave amp aring atilde auml brvbar ccedil cedil cent copy curren deg divide eacute ecirc
  egrave eth euml frac12 frac14 frac34 gt iacute icirc iexcl igrave iquest iuml laquo lt macr micro middot nbsp not
  ntilde oacute ocirc ograve ordf ordm oslash otilde ouml para plusmn pound quot raquo reg sect shy sup1 sup2 sup3
  szlig thorn times uacute ucirc ugrave uml uuml yacute yen yuml`.split(/\s+/).join('|')
const reference = new RegExp(`&(#(?:[xX][\\da-fA-F]+|\\d+)\\x3b?|[a-zA-Z][a-zA-Z0-9]*\\x3b|${legacy})`, 'g')

export function decodeEntities(text) {
  return text.replace(reference, (_, ref) => {
    const key = ref.replace(/\x3b$/, '')
    if (key[0] === '#') return String.fromCodePoint(Number(key.slice(1).replace(/^x/i, '0x')))
    if (!Object.hasOwn(entities, key)) throw new Error('Unsupported HTML entity')
    return entities[key]
  })
}

function viewerIsland(html, expected, source, approved) {
  let found = false
  let active = false
  let payload = ''
  const invalid = new Error('Expected one complete viewer JSON island')
  const rest = new HTMLRewriter().on('*', {
    element(tag) {
      const attributes = [...tag.attributes]
      const ids = attributes.filter(([key]) => key === 'id')
      if (!ids.some(([, value]) => decodeEntities(value) === 'archive')) return
      const types = attributes.filter(([key]) => key === 'type')
      if (found || tag.tagName !== 'script' || tag.selfClosing || tag.hasAttribute('src') ||
        ids.length !== 1 || types.length !== 1 || decodeEntities(types[0][1]).toLowerCase() !== 'application/json') throw invalid
      found = active = true
      tag.onEndTag(() => { active = false })
      // Keep both tags, including all of their attributes, in the leak scan.
      tag.setInnerContent('')
    }
  }).on('script', {
    text(chunk) { if (active) payload += chunk.text }
  }).transform(html)
  if (!found || active) throw invalid
  if (payload.trim() !== expected) throw new Error('Viewer data differs from the approved edition')
  assertCleanZeroLeak(JSON.parse(payload), source, approved)
  return rest
}

function withoutPixels(html, approved) {
  let text = ''
  let offset = 0
  for (const match of html.matchAll(new RegExp(imageURL.source + '[^"\'<>`)]*', 'gi'))) {
    const url = match[0].replaceAll('&#43\x3b', '+')
    if (!approved.has(url)) throw new Error('Unapproved inline image')
    text += html.slice(offset, match.index) + url.slice(0, url.indexOf(',') + 1)
    offset = match.index + match[0].length
  }
  return text + html.slice(offset)
}

function checkCSS(css, source, approved) {
  const decoded = css.replace(/\\(?:([\da-f]{1,6})(?:\r\n|[\t\r\n\f ])?|\r\n?|[\n\f]|(.))/giu, (_, hex, literal) => {
    if (!hex) return literal ?? ''
    const value = parseInt(hex, 16)
    return value && value <= 0x10ffff && !(value >= 0xd800 && value <= 0xdfff) ? String.fromCodePoint(value) : '\ufffd'
  })
  if (/[ \t\r\n\f]/.test(decoded)) withoutPixels(stripURLWhitespace(decoded), approved)
  assertCleanZeroLeak(withoutPixels(decoded, approved), source)
}

export function checkHTML(html, source, expected, plates = []) {
  const approved = new Set(plates.map(p => p.src).filter(Boolean))
  if (expected !== undefined) html = viewerIsland(html, expected, source, approved)
  assertCleanZeroLeak(withoutPixels(html, approved), source)
  let rawText = ''
  let css = ''
  let pending = ''
  let visible = ''
  let boundary = false
  const markup = new HTMLRewriter().on('*', {
    element(tag) {
      if (blocks.has(tag.tagName)) {
        boundary = true
        if (!tag.selfClosing && tag.tagName !== 'br' && tag.tagName !== 'hr') tag.onEndTag(() => { boundary = true })
      }
      for (const [key, value] of tag.attributes) {
        if (key === 'srcdoc') throw new Error('srcdoc is not allowed')
        if (key === 'style') checkCSS(decodeEntities(value), source, approved)
        if (!['src', 'href', 'xlink:href', 'srcset', 'poster', 'background'].includes(key)) continue
        const url = stripURLWhitespace(decodeEntities(value))
        if (imageURL.test(url) && !approved.has(url)) throw new Error('Unapproved inline image')
      }
      if (!tag.selfClosing && (tag.tagName === 'script' || tag.tagName === 'style')) {
        rawText = tag.tagName
        tag.onEndTag(() => {
          if (rawText === 'style') checkCSS(css, source, approved)
          css = rawText = ''
        })
        tag.setInnerContent('')
      }
    }
  }).onDocument({
    text(chunk) {
      if (rawText === 'style') css += chunk.text
      if (rawText) return
      pending += chunk.text
      if (chunk.lastInTextNode) {
        if (boundary && visible) visible += '\n'
        boundary = false
        visible += decodeEntities(pending)
        pending = ''
      }
    }
  }).transform(html)
  if (css) checkCSS(css, source, approved)
  assertCleanZeroLeak(withoutPixels(decodeEntities(markup), approved), source)
  assertCleanZeroLeak(visible, source)
}

export function redact(source) {
  const rules = forbidden(source)
  function clean(value) {
    if (typeof value === 'string') return normalize(value).split(marker).map(part => cleanPart(part, rules)).join(marker)
    if (Array.isArray(value)) return value.filter(item => !item?.private).map(clean)
    if (value && typeof value === 'object') {
      if (value.private || value.living) return '[private]'
      return Object.fromEntries(Object.entries(value)
        .filter(([key, item]) => !contact.test(key) && (key !== 'es' || hasText(item)))
        .map(([key, item]) => [key, clean(item)]))
    }
    return value
  }
  const visible = eligibleIds(source)
  const ids = new Map()
  for (const id of visible) ids.set(id, `p${ids.size + 1}`)
  for (const { id } of source.people) if (!visible.has(id)) ids.set(id, `p${ids.size + 1}`)
  if (ids.size !== source.people.length) throw new Error('Duplicate person')
  const people = source.people.map(person => {
    const id = ids.get(person.id)
    const parents = (person.parents ?? []).map(key => ids.get(key))
    if (parents.some(key => !key || key === id)) throw new Error('Invalid parent')
    if (hidden(person)) return { id, parents, living: true, name: 'Living', sex: 'U' }
    const { name, sex = 'U', born, died, bio, personal, quote, parentEvidence, source: citation } = person
    const spouses = (person.spouses ?? []).filter(key => visible.has(key)).map(key => ids.get(key))
    return { id, parents, spouses, living: false, sex, ...clean({ name, born, died, bio, personal, quote, parentEvidence, source: citation }) }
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

if (import.meta.main) {
  const { parseUniqueJSON, validate } = await import('../lib/archive.mjs')
  const source = validate(parseUniqueJSON(await Bun.file(Bun.argv[2]).text()))
  console.log(JSON.stringify(redact(source), null, 2))
}
