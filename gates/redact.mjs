import { createHash } from 'node:crypto'
import vendor from '../lib/vendor.json'

// Unknown life status stays private. Relationships use fresh keys, never source IDs.
const hidden = person => person.living !== false || person.private === true
const contact = /^(?:email|phone|address|birthDate|dob|location|contact|notes|privateTerms)$/i
const viewerKey = /^(?:title|people|plates|places|chapters|en|es|id|name|living|sex|parents|spouses|born|died|bio|personal|quote|parentEvidence|source|subjects|role|caption|boxes|src|rect|text|body|lat|lon|note|region|day)$/
const unspaced = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}\p{Script=Tibetan}]/u
// Fold spacing acute and double prime before NFKC splits them.
const normalize = value => value.replace(/[\p{Cf}\p{Default_Ignorable_Code_Point}]/gu, '')
  .replaceAll('´', "'").replaceAll('″', '"').normalize('NFKC')
// Keep punctuation and accents in the published prose. Only the matching
// copy folds them, with offsets back into the original UTF-16 string.
function foldMatch(text, offsets) {
  text = text.replaceAll('`', "'")
  if (!/[^\x00-\x7f]/.test(text)) return text
  let folded = ''
  let index = 0
  let foldMarks = false
  for (const c of text) {
    if (c !== '\u0640' && !(foldMarks && /\p{M}/u.test(c))) {
      if (offsets) offsets[folded.length] = index
      foldMarks = /\p{L}/u.test(c) && /[\p{Script=Latin}\p{Script=Hebrew}\p{Script=Arabic}\p{Script=Cyrillic}]/u.test(c)
      if (c.charCodeAt(0) < 128) folded += c
      else if ("’‘ʼ′´ʻʽ‛׳ꞌ".includes(c)) folded += "'"
      else if ('“”„‟″״«»'.includes(c)) folded += '"'
      else if ('‐‑‒\u2013\u2014―−'.includes(c)) folded += '-'
      else if (c === 'ı') folded += 'i'
      else folded += foldMarks ? c.normalize('NFD').replace(/\p{M}/gu, '') : c
    }
    index += c.length
  }
  if (offsets) offsets[folded.length] = text.length
  return folded
}
export const hasText = value => /[^\s\u0085]/u.test(normalize(value))
const marker = '[private]'
const dataURL = /d[ \t\r\n\f]*a[ \t\r\n\f]*t[ \t\r\n\f]*a[ \t\r\n\f]*:/i
const imageURL = new RegExp(dataURL.source + `[^"'>)]*?image/`, 'i')
const stripURLWhitespace = text => text.replace(/[ \t\r\n\f]/g, '')
const inline = new Set(`a abbr b bdi bdo button cite code data del dfn em i ins kbd label mark meter output progress
  q rp rt ruby s samp small span strong sub sup time u var wbr tspan`.split(/\s+/))
const cssAttributes = new Set('style fill stroke filter clip-path mask cursor marker-start marker-mid marker-end'.split(' '))
export const cssAttribute = name => cssAttributes.has(name)
const urlAttributes = new Set(`src href xlink:href srcset poster background data action formaction imagesrcset cite ping
  longdesc manifest usemap codebase archive classid`.split(/\s+/))
const eligibleIds = source => new Set(source.people.filter(person => !hidden(person)).map(person => person.id))
const publicSubjects = (item, eligible) => (item.subjects ?? []).every(id => eligible.has(id))
const viewerID = id => typeof id === 'string' && /^p[1-9]\d*$/.test(id)
const anonymousLinks = ids => Array.isArray(ids) && ids.every(viewerID)
const styles = new Set(Object.entries(vendor).filter(([key]) => key.startsWith('style:')).map(([, hash]) => hash))
const stockStyle = css => styles.has(createHash('sha256').update(css).digest('hex'))
const hiddenStyle = /display\s*:\s*none|visibility\s*:\s*hidden/i
const cssToken = /\/\*.*?\*\/|"(?:\\(?:\r\n|.)|[^"\\\n\r\f])*"|'(?:\\(?:\r\n|.)|[^'\\\n\r\f])*'|\\./gs
const cssBlockToken = new RegExp(cssToken.source + '|[{}]', 'gs')
// Strip comments before decoding escapes. Keep quoted URLs for the print
// audit, but not strings that look like selectors.
export function auditCSS(css, keepStrings = false) {
  return decodeCSS(css.replace(cssToken, token => {
    if (token[0] === '/') return ''
    return keepStrings || token[0] === '\\' ? token : '""'
  }))
}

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
  return [...terms].filter(Boolean).flatMap(term => {
    if (Buffer.byteLength(term) > 16 * 1024) throw new Error('Private term too long, shorten it before publication')
    term = foldMatch(term).replace(/^[\s\u0085]+|[\s\u0085]+$/g, '')
    if (!term) return [] // Tatweel alone has no searchable spelling.
    const size = [...term].length
    const short = size <= 3 && !unspaced.test(term)
    const pattern = term.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
      .replace(/[sS]{2}|[ßẞ]/gu, '(?:ss|ß)').replace(/[\s\u0085]+/g, '[\\s\\u0085]*')
    const letter = '[\\p{L}\\p{N}\\p{M}]'
    let left = `(?<!${letter})`
    if (short && size >= 2) {
      const clitics = /^\p{Script=Hebrew}+$/u.test(term) ? 'ובלמכש' : /^\p{Script=Arabic}+$/u.test(term) ? 'وبلكف' : ''
      if (clitics) left = `(?:${left}|(?<=${left}[${clitics}]{1,3}))`
    }
    const word = short ? `${left}${pattern}(?!${letter})` : pattern
    // Look ahead to include overlapping occurrences of the same term.
    return new RegExp(`(?=(${word}))`, 'giu')
  })
}

function cleanPart(text, rules) {
  const spans = []
  const offsets = []
  const folded = foldMatch(text, offsets)
  for (const rule of rules) {
    for (const match of folded.matchAll(rule)) {
      const end = match.index + match[1].length
      spans.push([offsets[match.index] ?? match.index, offsets[end] ?? end])
    }
  }
  let result = ''
  let end = 0
  for (const [from, to] of spans.sort((a, b) => a[0] - b[0])) {
    if (from >= end) result += text.slice(end, from) + marker
    end = Math.max(end, to)
  }
  return result + text.slice(end)
}

export function assertCleanZeroLeak(output, source, approved = new Set(), full = true) {
  const rules = forbidden(source)
  function check(value, person = false) {
    if (typeof value === 'string') {
      if (typeof output === 'object' && imageURL.test(stripURLWhitespace(value))) throw new Error('Unapproved inline image')
      if (normalize(value).split(marker).some(part => {
        const folded = foldMatch(part)
        return rules.some(rule => folded.search(rule) !== -1)
      })) {
        throw new Error('Private text found. Publication stopped.')
      }
    } else if (value && typeof value === 'object') {
      if (value.living === true && (!full || !person || value.name !== 'Living' || value.sex !== 'U' || !viewerID(value.id) ||
        !anonymousLinks(value.parents) || (Object.hasOwn(value, 'spouses') && !anonymousLinks(value.spouses)) ||
        Object.keys(value).some(key => !['name', 'sex', 'id', 'parents', 'living', 'spouses'].includes(key)))) {
        throw new Error('Living record contains identifying fields')
      }
      for (const [key, child] of Object.entries(value)) {
        if (contact.test(key) || key === 'private' || key === 'aliases') throw new Error('Private field found')
        if (!viewerKey.test(key)) check(key)
        if (key === 'src' && typeof child === 'string') {
          if (approved.has(child)) continue
          if (dataURL.test(child)) throw new Error('Unapproved inline image')
        }
        if (key === 'name' && value.living === true) continue // Validated anonymous person only.
        if (key === 'sex' && ['M', 'F', 'U'].includes(child)) continue
        if ((key === 'born' || key === 'died') && typeof child === 'number') check(String(child))
        check(child, Array.isArray(value) && value === output.people)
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

// WHATWG numeric character reference end state. The five unmapped C1
// controls keep their original code points.
const numericReplacements = {
  0x80: 0x20ac, 0x82: 0x201a, 0x83: 0x0192, 0x84: 0x201e, 0x85: 0x2026, 0x86: 0x2020, 0x87: 0x2021,
  0x88: 0x02c6, 0x89: 0x2030, 0x8a: 0x0160, 0x8b: 0x2039, 0x8c: 0x0152, 0x8e: 0x017d,
  0x91: 0x2018, 0x92: 0x2019, 0x93: 0x201c, 0x94: 0x201d, 0x95: 0x2022, 0x96: 0x2013, 0x97: 0x2014,
  0x98: 0x02dc, 0x99: 0x2122, 0x9a: 0x0161, 0x9b: 0x203a, 0x9c: 0x0153, 0x9e: 0x017e, 0x9f: 0x0178
}

export function decodeEntities(text, attrMode = false) {
  return text.replace(reference, (match, ref, index) => {
    const key = ref.replace(/\x3b$/, '')
    if (key[0] === '#') {
      const n = Number(key.slice(1).replace(/^x/i, '0x'))
      if (!n || n > 0x10ffff || (n >= 0xd800 && n <= 0xdfff)) return '\ufffd'
      return String.fromCodePoint(numericReplacements[n] ?? n)
    }
    // In attributes a legacy prefix before an ASCII alphanumeric or '='
    // is literal, unlike the same reference in an HTML text node.
    if (attrMode && ref === key && /[=A-Za-z0-9]/.test(text.charAt(index + match.length))) return match
    if (!Object.hasOwn(entities, key)) throw new Error('Unsupported HTML entity')
    return entities[key]
  })
}

const viewerMount = `<body><div id="page"><a href="book.html">Read the book without JavaScript</a></div>
<script type="application/json" id="archive">`

function viewerIsland(html, expected, source, approved, full) {
  let found = false
  let active = false
  let payload = ''
  let afterBody = false
  const stockMount = html.includes(viewerMount)
  const invalid = new Error('Expected one complete viewer JSON island')
  const rest = new HTMLRewriter().on('*', {
    element(tag) {
      const attributes = [...tag.attributes]
      const ids = attributes.filter(([key]) => key === 'id')
      // Only the stock viewer mount has a structural "page" ID.
      if (stockMount && afterBody && tag.tagName === 'div' && attributes.length === 1 && ids[0]?.[1] === 'page') {
        tag.removeAttribute('id')
      }
      afterBody = tag.tagName === 'body'
      if (!ids.some(([, value]) => decodeEntities(value, true) === 'archive')) return
      const types = attributes.filter(([key]) => key === 'type')
      if (found || tag.tagName !== 'script' || tag.selfClosing || tag.hasAttribute('src') ||
        ids.length !== 1 || types.length !== 1 || decodeEntities(types[0][1], true).toLowerCase() !== 'application/json') throw invalid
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
  assertCleanZeroLeak(JSON.parse(payload), source, approved, full)
  return rest
}

function withoutPixels(html, approved, scheme = imageURL) {
  let text = ''
  let offset = 0
  for (const match of html.matchAll(new RegExp(scheme.source + '[^"\'<>`)]*', 'gi'))) {
    const url = scheme === imageURL ? match[0].replaceAll('&#43\x3b', '+') : match[0]
    if (!approved.has(url)) throw new Error('Unapproved inline image')
    text += html.slice(offset, match.index) + url.slice(0, url.indexOf(',') + 1)
    offset = match.index + match[0].length
  }
  return text + html.slice(offset)
}

export function decodeCSS(css) {
  return css.replace(/\\(?:([\da-f]{1,6})(?:\r\n|[\t\r\n\f ])?|\r\n?|[\n\f]|(.))/giu, (_, hex, literal) => {
    if (!hex) return literal ?? ''
    const value = parseInt(hex, 16)
    return value && value <= 0x10ffff && !(value >= 0xd800 && value <= 0xdfff) ? String.fromCodePoint(value) : '\ufffd'
  })
}

function checkCSS(css, source, approved) {
  const decoded = decodeCSS(css)
  const text = withoutPixels(decoded, approved, dataURL)
  if (!stockStyle(css)) assertCleanZeroLeak(text, source)
}

// Only reviewed literals are structural. Do this on the exact template
// bytes before substituting any archive fields, never on the finished HTML.
export function atlasProjection(path, template) {
  if (!['atlas/atlas.html', 'atlas/stop.html'].includes(path) ||
      createHash('sha256').update(template).digest('hex') !== vendor[path]) return template
  // Both pinned templates use double-quoted attributes and simple slots.
  // Preserve tags and every slot in its original rendering context.
  return template.replace(/"[^"]*"|>[^<]+</g, part =>
    part[0] + (part.match(/\{\{\.\w+\}\}/g) ?? []).join(' ') + part.at(-1))
}

// Review each hiding rule in its own media context. Changing typography
// elsewhere in the layout must not affect how these selectors are parsed.
const printNav = 'nav, .screen'
const printAtlas = '.map-bar, header img, figure small'
const emptyCameos = '.cameos:empty'
const emptySheet = '.sheet :is(p, small, blockquote, .citation, .portraits, figcaption):empty'
const coverEdges = '.sheet:has(> :is(.cover,.opener)) :is(header,footer)'
const noImage = '.detail:not(:has(img)), .chapter figure:not(:has(img))'
const noNotes = '.sheet aside:not(:has(p:not(:empty),small:not(:empty)))'
const stockHides = new Map([
  [printNav, true], [printAtlas, true], // Only within @media print.
  [emptyCameos, false], [emptySheet, false], [coverEdges, false], [noImage, false], [noNotes, false],
  ['[data-theme="classic-folio"] .cover::after', false] // Decoration, not a text subtree.
])

function addSelectors(selectors, css) {
  if (!hiddenStyle.test(auditCSS(css))) return
  const invalid = new Error('Unsupported CSS hiding selector')
  const trim = value => value.replace(/^[ \t\r\n\f]+|[ \t\r\n\f]+$/g, '')
  const stack = []
  let start = 0
  for (const { index, 0: brace } of css.matchAll(cssBlockToken)) {
    if (brace !== '{' && brace !== '}') continue
    const part = trim(css.slice(start, index))
    start = index + 1
    if (hiddenStyle.test(auditCSS(part))) {
      if (brace !== '}' || !stack.length) throw invalid
      const selector = stack.at(-1)
      const printOnly = stockHides.get(selector)
      if (part === 'display: none' && ((printOnly === false && stack.length === 1) ||
          (printOnly && stack.length === 2 && stack[0] === '@media print'))) {
        selectors.add(selector)
      } else {
        if (stack.length !== 1) throw invalid
        for (const entry of auditCSS(selector).split(',')) {
          const item = trim(entry)
          if (!/^[.#]?[-_\p{L}][-\p{L}\p{M}\p{N}_]*$/u.test(item)) throw invalid
          selectors.add(/^[.#]/.test(item) ? item : item.toLowerCase())
        }
      }
    }
    if (brace === '{') stack.push(part)
    else if (stack.pop() === undefined) throw invalid
  }
  if (stack.length || hiddenStyle.test(auditCSS(css.slice(start)))) throw invalid
}

// Collect styles and the structural facts needed for :empty and :has before
// projecting any text. A matching image or cover can follow its target.
function layoutInfo(html, source, approved) {
  const selectors = new Set()
  const nodes = []
  let parent
  let css = ''
  let foreign = false
  new HTMLRewriter().on('*', {
    element(tag) {
      const classes = decodeEntities(tag.getAttribute('class') ?? '', true).split(/[ \t\r\n\f]+/)
      const node = { name: tag.tagName, classes, parent, empty: true }
      nodes.push(node)
      if (parent) {
        parent.empty = false
        if (classes.includes('cover') || classes.includes('opener')) parent.cover = true
      }
      if (tag.canHaveContent) {
        parent = node
        tag.onEndTag(() => { parent = node.parent })
      }
    }
  }).onDocument({
    text(chunk) { if (parent && chunk.text) parent.empty = false }
  }).on('style', {
    element(tag) { foreign = tag.namespaceURI !== 'http://www.w3.org/1999/xhtml' },
    text(chunk) {
      css += chunk.text
      if (chunk.lastInTextNode) {
        if (foreign) css = decodeEntities(css)
        checkCSS(css, source, approved)
        addSelectors(selectors, css)
        css = ''
      }
    }
  }).transform(html)
  for (let i = nodes.length - 1; i >= 0; i--) {
    const node = nodes[i]
    if (!node.parent) continue
    if (node.image || node.name === 'img') node.parent.image = true
    if (node.notes || (!node.empty && (node.name === 'p' || node.name === 'small'))) node.parent.notes = true
  }
  // Standalone template fragments have no layout stylesheet yet.
  if (![...stockHides.keys()].some(rule => selectors.has(rule))) {
    for (const rule of stockHides.keys()) selectors.add(rule)
  }
  return { selectors, nodes }
}

function stockVisibility(node, selectors) {
  const { name, classes } = node
  let omitPrint = (selectors.has(printNav) && (name === 'nav' || classes.includes('screen'))) ||
    (selectors.has(printAtlas) && classes.includes('map-bar'))
  let hide = (selectors.has(emptyCameos) && classes.includes('cameos') && node.empty) ||
    (selectors.has(noImage) && classes.includes('detail') && !node.image)
  for (let parent = node.parent; parent; parent = parent.parent) {
    if (selectors.has(printAtlas) && ((name === 'small' && parent.name === 'figure') ||
        (name === 'img' && parent.name === 'header'))) omitPrint = true
    if (selectors.has(noImage) && name === 'figure' && parent.classes.includes('chapter') && !node.image) hide = true
    if (!parent.classes.includes('sheet')) continue
    if (selectors.has(coverEdges) && parent.cover && (name === 'header' || name === 'footer')) hide = true
    if (selectors.has(noNotes) && name === 'aside' && !node.notes) hide = true
    if (selectors.has(emptySheet) && node.empty && (['p', 'small', 'blockquote', 'figcaption'].includes(name) ||
        classes.includes('citation') || classes.includes('portraits'))) hide = true
  }
  return { hide, omitPrint }
}

export function checkHTML(html, source, expected, plates = [], full = false) {
  const approved = new Set(plates.map(p => p.src).filter(Boolean))
  if (expected !== undefined) html = viewerIsland(html, expected, source, approved, full)
  const { selectors, nodes } = layoutInfo(html, source, approved)
  let index = 0
  // Inspect values, not structural names such as li and lang. Keep raw
  // spellings too, including comments and script literals.
  const fragments = []
  function inspect(value, attrMode = false) {
    const decoded = decodeEntities(value, attrMode)
    fragments.push(decoded)
    if (value !== decoded) fragments.push(value)
    return decoded
  }
  let rawText = ''
  let body = ''
  const finishRaw = () => {
    if (rawText !== 'style') fragments.push(body)
    body = rawText = ''
  }
  let pending = ''
  let hidden = 0
  let screenOnly = 0
  const all = { text: '', boundary: false }
  const visible = { text: '', boundary: false }
  const printed = { text: '', boundary: false }
  function append(projection, text) {
    if (projection.boundary && projection.text) projection.text += '\n'
    projection.boundary = false
    projection.text += text
  }
  new HTMLRewriter().on('*', {
    element(tag) {
      let block = !inline.has(tag.tagName)
      const raw = tag.tagName === 'script' || tag.tagName === 'style'
      let { hide, omitPrint } = stockVisibility(nodes[index++], selectors)
      hide ||= raw || tag.tagName === 'template' || tag.hasAttribute('hidden') || selectors.has(tag.tagName)
      for (const [key, value] of tag.attributes) {
        if (key === 'srcdoc') throw new Error('srcdoc is not allowed')
        const decoded = inspect(value, true)
        if (key === 'id' && selectors.has('#' + decoded)) hide = true
        if (key === 'class') {
          const classes = decoded.split(/[ \t\r\n\f]+/)
          if (classes.some(name => selectors.has('.' + name))) hide = true
        }
        if (key === 'type' && tag.tagName === 'input' && decoded.trim().toLowerCase() === 'hidden') {
          block = false
          hide = true
        }
        if (cssAttribute(key)) {
          checkCSS(decoded, source, approved)
          if (key === 'style' && hiddenStyle.test(auditCSS(decoded))) hide = true
        }
        if (urlAttributes.has(key) && dataURL.test(decoded) && !approved.has(decoded)) throw new Error('Unapproved inline image')
      }
      const boundary = () => {
        if (!block) return
        all.boundary = true
        if (!hidden && !hide) {
          visible.boundary = true
          if (!screenOnly && !omitPrint) printed.boundary = true
        }
      }
      boundary()
      if (!tag.canHaveContent) return
      if (hide) hidden++
      if (omitPrint) screenOnly++
      if (raw) rawText = tag.tagName
      if (block || hide || omitPrint) tag.onEndTag(() => {
        boundary()
        if (hide) hidden--
        if (omitPrint) screenOnly--
        if (raw) finishRaw()
      })
    }
  }).onDocument({
    comments(comment) { inspect(comment.text) },
    text(chunk) {
      if (rawText) {
        body += chunk.text
        return
      }
      pending += chunk.text
      if (chunk.lastInTextNode) {
        const text = inspect(pending)
        append(all, text)
        if (!hidden) append(visible, text)
        if (!hidden && !screenOnly) append(printed, text)
        pending = ''
      }
    }
  }).transform(html)
  if (rawText) finishRaw()
  assertCleanZeroLeak(withoutPixels(fragments.join('"'), approved), source)
  assertCleanZeroLeak(all.text, source)
  assertCleanZeroLeak(visible.text, source)
  assertCleanZeroLeak(printed.text, source)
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

// Restore one-way spouse declarations only for the fuller viewer. The
// default projection never receives a spouse link to an anonymous person.
export function fullPeople(source, people) {
  const ids = new Map(source.people.map((p, i) => [p.id, people[i].id]))
  return people.map((p, i) => {
    const spouses = source.people[i].spouses
    return spouses?.length ? { ...p, spouses: spouses.map(id => ids.get(id)) } : p
  })
}

if (import.meta.main) {
  const { parseUniqueJSON, validate } = await import('../lib/archive.mjs')
  const source = validate(parseUniqueJSON(await Bun.file(Bun.argv[2]).text()))
  console.log(JSON.stringify(redact(source), null, 2))
}
