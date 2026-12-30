import { createHash } from 'node:crypto'
import { lstatSync, readFileSync, realpathSync } from 'node:fs'
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path'
import { parseArgs } from 'node:util'
import schema from '../archive.schema.json'
import vendor from './vendor.json'
import { approvedItems, assertCleanZeroLeak, hasText, redact } from '../gates/redact.mjs'
import { assertZeroGPS, stripExif } from '../gates/exif-strip.mjs'

export const root = resolve(import.meta.dir, '..')
export const themes = ['classic-folio', 'vilna-press', 'nordic-clay']
function inside(base, candidate) {
  const name = relative(base, candidate)
  return name !== '..' && !name.startsWith('..' + sep) && !isAbsolute(name)
}

function regular(base, path, optional = false) {
  const candidate = resolve(base, path)
  if (!inside(base, candidate)) throw new Error('Path outside the project')
  const info = lstatSync(candidate, { throwIfNoEntry: false })
  if (!info && optional) return
  if (!info?.isFile() || !inside(realpathSync(base), realpathSync(candidate))) {
    throw new Error('Expected a regular file inside the project, not a link or device')
  }
  return candidate
}

function readAsset(path) {
  if (isAbsolute(path) || path.split(sep).includes('..')) throw new Error('Path outside the project')
  const local = regular(process.cwd(), join('templates', path), true) ?? regular(process.cwd(), path, true)
  return readFileSync(local ?? regular(root, path))
}
export const read = path => readAsset(path).toString('utf8')
// Match html/template's comment removal without touching script or style
// literals. Remove comments before substituting the escaped field values.
export function render(path, fields, template = read(path)) {
  if (template.includes('<!--')) {
    template = new HTMLRewriter().onDocument({ comments(comment) { comment.remove() } }).transform(template)
  }
  return template.replace(/\{\{\.(\w+)\}\}/g, (_, key) => {
    if (!Object.hasOwn(fields, key)) throw new Error(`Unknown field in ${path}: ${key}`)
    return fields[key]
  })
}
export const css = extra => [...themes.map(theme => `themes/${theme}/tokens.css`), 'themes/base.css', extra].map(read).join('\n') + '\n'
export const en = text => typeof text === 'string' ? text : text?.en ?? ''
export const escapeText = value => String(value).replaceAll('&', '&amp\x3b').replaceAll('<', '&lt\x3b')
  .replaceAll('>', '&gt\x3b').replaceAll('"', '&#34\x3b').replaceAll("'", '&#39\x3b')
export const escape = value => escapeText(value).replaceAll('+', '&#43\x3b')

// Map and scan coordinates are bounded by 180. Only small fractions use exponents.
export function decimal(value) {
  const [digits, exponent] = String(Math.abs(value)).split('e-')
  if (!exponent) return String(value)
  return (value < 0 ? '-' : '') + '0.' + '0'.repeat(Number(exponent) - 1) + digits.replace('.', '')
}

// Only the exact reviewed script bytes are exempt from private term checks.
// The checkout itself is editable, so it can't serve as the baseline.
export function script(source, path) {
  const bytes = readAsset(path)
  const text = bytes.toString('utf8')
  if (createHash('sha256').update(bytes).digest('hex') !== vendor[path]) {
    if (path.startsWith('site/vendor/')) throw new Error(`Unexpected vendor digest for ${path}`)
    assertCleanZeroLeak(text, source)
  }
  return text
}

export function options(args = Bun.argv.slice(2)) {
  const { values } = parseArgs({ args, options: {
    input: { type: 'string', default: join(root, 'examples/demo-family/archive.json') },
    out: { type: 'string', default: 'dist' },
    theme: { type: 'string', default: themes[0] },
    voice: { type: 'string', default: 'chronicle' },
    pdf: { type: 'boolean', default: false }
  } })
  if (!themes.includes(values.theme)) throw new Error('Unknown theme')
  if (!['chronicle', 'personal'].includes(values.voice)) throw new Error('Unknown voice')
  return values
}

// Only the JSON Schema keywords used by this kit. No remote resolution.
function matches(value, rule) {
  if (rule.$ref) return matches(value, schema.$defs[rule.$ref.split('/').at(-1)])
  if (rule.oneOf) return rule.oneOf.filter(variant => matches(value, variant)).length === 1
  if (rule.enum) return rule.enum.includes(value)
  if (rule.type === 'array') {
    return Array.isArray(value) && value.length >= (rule.minItems ?? 0) && value.length <= (rule.maxItems ?? Infinity)
      && (!rule.uniqueItems || new Set(value).size === value.length) && value.every(item => matches(item, rule.items))
  }
  if (rule.type === 'object') {
    return value !== null && typeof value === 'object' && !Array.isArray(value)
      && rule.required.every(key => Object.hasOwn(value, key))
      && Object.entries(value).every(([key, item]) => Object.hasOwn(rule.properties, key)
        ? (key === 'es' && typeof item === 'string' && /\P{White_Space}/u.test(item)) || matches(item, rule.properties[key])
        : rule.additionalProperties !== false)
  }
  if (rule.type === 'integer' || rule.type === 'number') {
    return Number.isFinite(value) && (rule.type === 'number' || Number.isInteger(value))
      && value >= rule.minimum && value <= rule.maximum
  }
  if (rule.type === 'string') return typeof value === 'string' && (!rule.minLength || hasText(value))
    && (!rule.pattern || new RegExp(rule.pattern).test(value))
  return typeof value === rule.type
}

function checkStrings(value) {
  if (typeof value === 'string') {
    if (value.includes('\0')) throw new Error('NUL in JSON string')
    if (/[\x01-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f\ufffc]/.test(value)) {
      throw new Error('Unsafe control or object replacement character in JSON string')
    }
  }
  if (value && typeof value === 'object') {
    for (const [key, item] of Object.entries(value)) {
      checkStrings(key)
      checkStrings(item)
    }
  }
}

export function validate(source) {
  checkStrings(source)
  if (!matches(source, schema)) throw new Error('Input does not match archive.schema.json')
  const byId = new Map(source.people.map(person => [person.id, person]))
  if (byId.size !== source.people.length) throw new Error('Duplicate ID')
  const seen = new Set()
  const active = new Set()
  function visit(id) {
    if (seen.has(id)) return
    const person = byId.get(id)
    if (!person || active.has(id)) throw new Error('Missing parent or ancestry cycle')
    if (person.died && (person.living || person.died < person.born)) throw new Error('Contradictory dates')
    if (person.spouses?.some(id => id === person.id || !byId.has(id))) throw new Error('Invalid spouse')
    active.add(id)
    person.parents?.forEach(visit)
    active.delete(id)
    seen.add(id)
  }
  byId.forEach(person => visit(person.id))
  const files = new Map()
  for (const plate of source.plates ?? []) {
    const key = plate.file.toLowerCase()
    if (files.has(key)) throw new Error('Duplicate plate file')
    files.set(key, plate.file)
    for (const { rect: [x, y, width, height] } of plate.boxes ?? []) {
      if (!width || !height || x + width > 100 || y + height > 100) throw new Error('Scan box outside the image')
    }
  }
  const chapters = new Set()
  for (const chapter of source.chapters ?? []) {
    if (chapters.has(chapter.id) || chapter.plates?.some(file => files.get(file.toLowerCase()) !== file)) throw new Error('Invalid chapter or plate')
    chapters.add(chapter.id)
  }
  return source
}

// Walk the raw tokens before JSON.parse can overwrite an earlier consent
// decision. Decode each key so escaped spellings share the same identity.
export function parseUniqueJSON(text) {
  const tokens = /\s*("(?:[^"\\]|\\.)*"|[{}[\],:]|[^{}\[\],:"\s]+)/y
  const next = () => {
    const token = tokens.exec(text)
    if (!token) throw new Error('Invalid JSON')
    return token[1]
  }
  function value(start) {
    if (start !== '{' && start !== '[') return
    const object = start === '{'
    const end = object ? '}' : ']'
    const seen = new Set()
    let token = next()
    while (token !== end) {
      if (object) {
        if (!token.startsWith('"') || next() !== ':') throw new Error('Invalid JSON')
        const key = JSON.parse(token).toUpperCase()
        if (seen.has(key)) throw new Error('Duplicate JSON object key')
        seen.add(key)
        token = next()
      }
      value(token)
      token = next()
      if (token === ',') token = next()
      else if (token !== end) throw new Error('Invalid JSON')
    }
  }
  value(next())
  const parsed = JSON.parse(text)
  checkStrings(parsed)
  return parsed
}

export function archivePath(input) {
  const path = resolve(input)
  const base = inside(process.cwd(), path) ? process.cwd() : root
  return regular(base, path)
}

export function load({ input }) {
  const path = archivePath(input)
  const raw = readFileSync(path)
  const archiveDigest = createHash('sha256').update(raw).digest('hex')
  const source = validate(parseUniqueJSON(raw.toString('utf8')))
  const archive = redact(source)
  const dir = dirname(realpathSync(path))
  const plates = approvedItems(source, source.plates)
  for (const [n, { file }] of plates.entries()) {
    const bytes = stripExif(readFileSync(regular(dir, file)))
    assertZeroGPS(bytes)
    const type = bytes[0] === 255 ? 'jpeg' : 'png'
    archive.plates[n].src = `data:image/${type}\x3bbase64,${bytes.toString('base64')}`
  }
  return { source, archive, archiveDigest }
}
