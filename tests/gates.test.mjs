import { expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'
import { crc32 } from 'node:zlib'
import { redact, assertCleanZeroLeak } from '../gates/redact.mjs'
import { stripExif, assertZeroGPS } from '../gates/exif-strip.mjs'
import { checkProse, lint } from '../gates/prose-hygiene.mjs'
import { exportGedcom, validateGedcom } from '../gates/gedcom.mjs'
import { fromGedcom } from '../importers/from-gedcom.mjs'
import { validate } from '../lib/archive.mjs'
import demo from '../examples/demo-family/archive.json'

test('redaction is deterministic and drops contact fields, private media and unknown life status', () => {
  const source = structuredClone(demo)
  source.privateTerms = ['blue pin']
  const hidden = source.people.at(-1)
  hidden.aliases = ['Sea Bird']
  hidden.extra = { contact: { email: 'private@example.invalid' } }
  source.people[0].bio = { en: 'SEA   BIRD kept a Blue Pin', es: 'Demo Lark' }
  source.places[0].note = 'private@example.invalid'
  source.plates[0].boxes[0].text = 'Demo Finch'
  source.plates[1].private = true
  source.places[1].subjects = [hidden.id]
  delete source.people.at(-2).living
  const first = redact(source)
  expect(first).toEqual(redact(source))
  expect(first.people[0].bio.en).toBe('[private] kept a [private]')
  expect(first.people.at(-1)).toEqual({ id: 'p14', parents: ['p12'], living: true, name: 'Living', sex: 'U' })
  expect(first.people.at(-2).living).toBe(true)
  expect(first.plates).toHaveLength(demo.plates.length - 1)
  expect(() => assertCleanZeroLeak('A chart', source)).not.toThrow()
  expect(() => assertCleanZeroLeak('New York Bay and Harbor, 1910', source)).toThrow()
  expect(first.plates[0].boxes[0].text).toBe('[private]')
  expect(first.places[0].note).toBe('[private]')
  expect(first.places).toHaveLength(demo.places.length - 1)
  expect(() => assertCleanZeroLeak('Born in 1969.', source)).toThrow()
  expect(hidden.name).toBe('Demo Lark')
  expect(() => assertCleanZeroLeak({ nested: [{ 'DEMO Finch': 1 }] }, source)).toThrow()
  expect(() => assertCleanZeroLeak({ nested: ['SEA BIRD'] }, source)).toThrow()
  expect(() => assertCleanZeroLeak({ ...first.people.at(-1), born: 1969 }, source)).toThrow()
})

test('PNG metadata and trailers are removed without changing pixels', () => {
  const original = readFileSync(new URL('../examples/demo-family/manifest.png', import.meta.url))
  const payload = Buffer.from('eXIfGPSLatitude')
  const chunk = Buffer.alloc(payload.length + 8)
  chunk.writeUInt32BE(payload.length - 4)
  payload.copy(chunk, 4)
  chunk.writeUInt32BE(crc32(payload), chunk.length - 4)
  const tagged = Buffer.concat([original.subarray(0, 33), chunk, original.subarray(33), Buffer.from('extra')])
  expect(() => assertZeroGPS(tagged)).toThrow()
  expect(stripExif(tagged)).toEqual(original)
  assertZeroGPS(stripExif(tagged))
  expect(() => stripExif(original.subarray(0, -1))).toThrow()
  expect(() => stripExif(Buffer.from('not a photo'))).toThrow()
})

test('JPEG removes APP and comments across scans, preserves escaped pixel data and rejects malformed lengths', () => {
  const start = [255, 216, 255, 192, 0, 2]
  const scan = [255, 218, 0, 2, 14, 255, 0, 15, 255, 208]
  const end = [255, 217]
  const original = Buffer.from([...start, ...scan, ...scan, ...end])
  const tagged = Buffer.from([...start, 255, 225, 0, 5, 71, 80, 83, ...scan, 255, 254, 0, 3, 17, ...scan, ...end])
  expect(() => assertZeroGPS(tagged)).toThrow()
  expect(stripExif(tagged)).toEqual(original)
  assertZeroGPS(original)
  expect(() => stripExif([255, 216, 255, 225, 255, 255])).toThrow()
})

test('narrator and prose checks reject mixed voice, punctuation, research terms and stock phrases', () => {
  expect(lint('We sailed.')).not.toBeEmpty()
  expect(lint('We sailed.', 'personal')).toEqual([])
  expect(lint('They sailed.', 'personal')).not.toBeEmpty()
  expect(lint('I saw your book.', 'personal')).not.toBeEmpty()
  expect(lint('A tapestry\u2014with OCR\x3b')).toHaveLength(3)
  expect(lint('A ship passed.')).toEqual([])
  expect(() => lint('Words', 'other')).toThrow()
  for (const voice of ['chronicle', 'personal']) checkProse(redact(demo), voice)
})

test('GEDCOM is connected, redacted and round-trips through the 5.5.1 subset', () => {
  const text = exportGedcom(demo)
  expect(text).toContain('1 NAME Eva /Álvarez/\r\n')
  expect(text.match(/1 NAME Living\r\n1 SEX U/g)).toHaveLength(2)
  expect(text.match(/1 DEAT/g)).toHaveLength(12)
  expect(text).not.toMatch(/Demo (Finch|Lark)|1964|1969/)
  expect(exportGedcom(fromGedcom(text))).toBe(text)
  expect(() => validateGedcom(text.replace('1 NAME Living', '1 NAME Demo Finch'), demo)).toThrow()
  expect(() => validateGedcom(text.replace('1 SEX U', '1 SEX F'), demo)).toThrow()
  expect(() => validateGedcom(text.replace('1 FAMC', '1 FAMS'), demo)).toThrow()
  const extra = structuredClone(demo)
  extra.people.push({ id: 'solo', name: 'Solo', living: false })
  expect(() => exportGedcom(extra)).toThrow(/Disconnected/)
  extra.people[0].parents = ['a']
  expect(() => validate(extra)).toThrow(/cycle/)
})

test('childless spouses are reciprocal and strict nested fields cannot disappear silently', () => {
  const source = { title: 'One family', people: [
    { id: 'a', name: 'Eva Álvarez', living: false, spouses: ['b'] },
    { id: 'b', name: 'Rui Cruz', living: false, spouses: ['a'] }
  ] }
  const ged = exportGedcom(source)
  expect(ged.match(/1 FAMS /g)).toHaveLength(2)
  expect(ged.match(/@ FAM\r\n/g)).toHaveLength(1)
  expect(exportGedcom(fromGedcom(ged))).toBe(ged)
  for (const key of ['people', 'places', 'plates', 'chapters']) {
    const invalid = structuredClone(demo)
    invalid[key][0].typo = true
    expect(() => validate(invalid)).toThrow()
  }
  const invalid = structuredClone(demo)
  invalid.plates[0].boxes[0].typo = true
  expect(() => validate(invalid)).toThrow()
  const reviewed = structuredClone(demo)
  reviewed.plates.at(-1).subjects = ['m']
  expect(redact(reviewed).chapters[0].plates).toEqual([])
})

test('import treats missing death evidence and approximate dates as private', () => {
  const text = exportGedcom(demo)
  expect(fromGedcom(text.replace('2 DATE 2014', '2 DATE ABT 2014')).people[0].living).toBe(true)
  expect(() => fromGedcom(text.replace('5.5.1', '7.0'))).toThrow()
  expect(() => fromGedcom(text.replace('1 CHIL @I1@', '1 CHIL @I999@'))).toThrow()
})
