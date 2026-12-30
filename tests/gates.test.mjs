import { expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'
import { crc32, deflateSync } from 'node:zlib'
import { redact, assertCleanZeroLeak, checkHTML } from '../gates/redact.mjs'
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

test('interval redaction preserves structural keys, markers and short literal word boundaries', () => {
  const source = {
    privateTerms: ['name', 'bio', 'Priv', 'Riva', 'abcdef', 'defghi', 'abab', 'baba', 'A.B'],
    title: 'Priv Riva [private] abcdefghi ababa xA.Bz A.B',
    people: [{ id: 'a', name: 'Public', living: false, bio: 'The name' }]
  }
  const clean = redact(source)
  expect(clean.title).toBe('[private] [private] [private] [private] [private] xA.Bz [private]')
  expect(clean.people[0].name).toBe('Public')
  expect(clean.people[0].bio).toBe('The [private]')
  for (const term of ['[private] Riva', 'Priv', 'A.B']) expect(() => assertCleanZeroLeak(term, source)).toThrow()
})

test('short names in unspaced scripts are detected inside words', () => {
  const source = {
    privateTerms: ['王小明', '김민준', 'かな', 'アキ', 'สม'], people: [],
    title: '在王小明家 김민준의 本かな子 本アキ子 คนสมชาย'
  }
  expect(redact(source).title).toBe('在[private]家 [private]의 本[private]子 本[private]子 คน[private]ชาย')
  for (const word of source.title.split(' ')) expect(() => assertCleanZeroLeak(word, source)).toThrow()
})

test('invisible formats and all whitespace separators cannot split a private name', () => {
  const source = { title: 'Example', people: [{ id: 'a', name: 'Demo Finch', living: true }], privateTerms: ['In\u200bside'] }
  for (const separator of ['\u00ad', '\u200b', '\u200c', '\u200d', '\u200e ', '\u200f', '\ufeff', '\v', '\u0085', '\u2028']) {
    source.title = `Demo${separator}Finch`
    expect(redact(source).title).toBe('[private]')
    expect(() => assertCleanZeroLeak(source.title, source)).toThrow(/Private text/)
  }
  expect(() => assertCleanZeroLeak('In\u200dside', source)).toThrow(/Private text/)
  expect(() => assertCleanZeroLeak('Inside', source)).toThrow(/Private text/)
  source.privateTerms = ['SensitiveFixture '.repeat(2000)]
  expect(() => redact(source)).toThrow(/^Private term too long, shorten it before publication$/)
})

test('short clitic names and unspaced scripts respect combining-mark boundaries', () => {
  const source = { people: [], privateTerms: ['דוד', 'גד', 'عمر', 'علي', 'عز', 'ລາ', 'កខ', 'ကခ', 'ཀཁ', 'Bo'] }
  for (const title of ['לדוד', 'וגד', 'وعمر', 'بعلي', 'فعز', 'ກລາກ', 'ចកខច', 'ဂကခဂ', 'གཀཁག']) {
    expect(redact({ ...source, title }).title).toContain('[private]')
    expect(() => assertCleanZeroLeak(title, source)).toThrow(/Private text/)
  }
  for (const title of ['aלדוד', 'xوعمر', 'Bo\u0331', '\u0331Bo', 'Boat']) {
    expect(redact({ ...source, title }).title).toBe(title)
    expect(() => assertCleanZeroLeak(title, source)).not.toThrow()
  }
})

test('legacy named entity prefixes are decoded or rejected without treating JS conjunctions as entities', () => {
  const source = { people: [], privateTerms: ['Demo Finch', 'A&B', 'A<B', 'A>B', 'A"B'] }
  for (const text of ['Demo&nbspFinch', 'A&ampB', 'A&ltB', 'A&gtB', 'A&quotB', 'A&AMPB']) {
    expect(() => checkHTML(`<p>${text}</p>`, source)).toThrow(/Private text/)
  }
  for (const text of ['&Aacute', '&iacuteletter', '&shy', '&COPY', '&ntildeX', '&unsupported\x3b']) {
    expect(() => checkHTML(`<p>${text}</p>`, source)).toThrow('Unsupported HTML entity')
  }
  expect(() => checkHTML('<script>const a = ok&&ready\x3b if (ok && next &&notReady) run()</script>', source)).not.toThrow()
})

test('validated sex enums are not private narrative', () => {
  const source = validate({ title: 'Example', people: ['M', 'F', 'U'].map(sex => ({ id: sex, name: 'Public', living: false, sex })),
    privateTerms: ['M', 'F', 'U'] })
  expect(redact(source).people.map(p => p.sex)).toEqual(['M', 'F', 'U'])
  expect(() => assertCleanZeroLeak({ sex: 'Demo Finch' }, demo)).toThrow(/Private text/)
})

test('viewer must have exactly one archive element and only its inner JSON is exempt', () => {
  const island = '<script type="application/json" id="archive">{}</script>'
  for (const id of ['id="archive"', "Id='ArCHive'", 'ID=archive']) {
    const valid = island.replace('id="archive"', id)
    expect(() => checkHTML(valid, demo, '{}')).not.toThrow()
    for (const html of [
      `<div ${id}></div>` + island, island + `<script ${id}></script>`, island + valid,
      island.replace('<script ', `<script ${id} `), valid.replace('<script ', '<script title="Demo Finch" '),
      valid.replace('<script ', '<script title="> Demo&#32\x3bFinch" '), valid.replace('type=', 'type="text/plain" type=')
    ]) expect(() => checkHTML(html, demo, '{}')).toThrow()
  }
  for (const html of [`<!--${island}-->`, '<p id="arch&#105\x3bve"></p>' + island, island.replace('</script>', '')]) {
    expect(() => checkHTML(html, demo, '{}')).toThrow()
  }
})

test('only complete approved image URLs, including JSON sources, are exempt from scanning', () => {
  const source = { people: [], privateTerms: ['2023'] }
  const prefix = 'data:image/png\x3bbase64,'
  const plates = [{ src: prefix + '2023+AAA' }]
  const check = text => checkHTML(text, source, undefined, plates)
  expect(() => check(`<img src="${prefix}2023&#43\x3bAAA">`)).not.toThrow()
  expect(() => check(`<style>i{background:url(${plates[0].src})}</style>`)).not.toThrow()
  for (const text of [
    `<img src="${prefix}2023">`, `<img src='${prefix}YQ=='>`, '<img src="data:image/gif\x3bbase64,YQ==">',
    `<style>i{background:url(${prefix}YQ==)}</style>`, '<p title="DATA:IMAGE/PNG\x3bbase64,YQ==">',
    '<p title="data&#58\x3bimage/png\x3bbase64,YQ==">', `<img src="${plates[0].src}" alt="2023">`
  ]) expect(() => check(text)).toThrow()
  const viewer = src => {
    const json = JSON.stringify({ src })
    checkHTML(`<script id=archive type="application/json">${json}</script>`, source, json, plates)
  }
  expect(() => viewer(plates[0].src)).not.toThrow()
  expect(() => viewer(prefix + 'YQ==')).toThrow('Unapproved inline image')
})

test('withheld subjects protect nested notes and captions, private death years stay hidden unless shared', () => {
  const terms = ['2002', 'North Dock', 'The blue door', 'Signpost', 'Hidden ink', 'Secreto']
  const source = {
    title: '1981 ' + terms.join(' '),
    people: [{ id: 'a', living: false, name: 'Public', born: 1981 },
      { id: 'b', living: false, private: true, name: 'Hidden', born: 1981, died: 2002 },
      { id: 'c', living: true, name: 'Child' }],
    places: [{ name: 'North Dock', note: 'The blue door', lat: 1, lon: 2, approved: true, subjects: ['b'] }],
    plates: [{ file: 'note.png', approved: true, subjects: ['c'], caption: 'Signpost',
      boxes: [{ rect: [0, 0, 10, 10], text: { en: 'Hidden ink', es: 'Secreto' } }] }]
  }
  const clean = redact(source)
  expect(clean.title).toBe('1981' + ' [private]'.repeat(6))
  expect(clean.plates).toBeEmpty()
  expect(clean.places).toBeEmpty()
  for (const term of terms) expect(() => assertCleanZeroLeak(term, source)).toThrow()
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

test('PNG enforces dimensions, complete bounded IDAT streams and valid scanline filters', () => {
  const chunk = (type, bytes) => {
    const result = Buffer.alloc(12 + bytes.length)
    result.writeUInt32BE(bytes.length)
    result.write(type, 4)
    bytes.copy(result, 8)
    result.writeUInt32BE(crc32(result.subarray(4, -4)), result.length - 4)
    return result
  }
  const image = (stream, width = 1, height = 1, interlace = 0) => {
    const header = Buffer.alloc(13)
    header.writeUInt32BE(width)
    header.writeUInt32BE(height, 4)
    header[8] = 8
    header[12] = interlace
    return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk('IHDR', header),
      chunk('IDAT', stream.subarray(0, 3)), chunk('IDAT', stream.subarray(3)), chunk('IEND', Buffer.alloc(0))])
  }
  const good = deflateSync(Buffer.from([0, 255]))
  assertZeroGPS(image(good))
  assertZeroGPS(image(good, 1, 1, 1))
  for (const bad of [image(good, 0, 1), image(good, 10000, 8001), image(good.subarray(0, -1)),
    image(Buffer.concat([good, good])), image(deflateSync(Buffer.from([5, 1]))),
    image(deflateSync(Buffer.alloc(1))), image(deflateSync(Buffer.alloc(3)))]) {
    expect(() => stripExif(bad)).toThrow()
  }
})

test('JPEG removes APP and comments across scans, preserves escaped pixel data and rejects malformed lengths', () => {
  const start = [255, 216, 255, 192, 0, 11, 8, 0, 1, 0, 1, 1, 1, 17, 0]
  const scan = [255, 218, 0, 2, 14, 255, 0, 15, 255, 208]
  const end = [255, 217]
  const original = Buffer.from([...start, ...scan, ...scan, ...end])
  const tagged = Buffer.from([...start, 255, 225, 0, 5, 71, 80, 83, ...scan, 255, 254, 0, 3, 17, ...scan, ...end])
  expect(() => assertZeroGPS(tagged)).toThrow()
  expect(stripExif(tagged)).toEqual(original)
  assertZeroGPS(original)
  expect(() => stripExif([255, 216, 255, 225, 255, 255])).toThrow()
  for (const marker of [0xc0, 0xc1, 0xc2]) {
    const frame = Buffer.from(original)
    frame[3] = marker
    frame.writeUInt16BE(10000, 7)
    frame.writeUInt16BE(8000, 9)
    assertZeroGPS(frame)
    for (const width of [0, 8001]) {
      frame.writeUInt16BE(width, 9)
      expect(() => stripExif(frame)).toThrow()
    }
  }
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

test('GEDCOM links are reciprocal, redacted and round-trip through the 5.5.1 subset', () => {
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
  expect(exportGedcom(extra)).toContain('1 NAME Solo')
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

test('GEDCOM requires a real calendar date or one unambiguous declaration of death', () => {
  const person = event => fromGedcom(`0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @I1@ INDI\n1 NAME Sample\n1 ${event}\n0 TRLR\n`).people[0]
  for (const date of ['99 XYZ 2014', '1 XYZ 2014', '00 JAN 2014', '31 APR 2014', '29 FEB 1900', '0000']) {
    expect(person(`DEAT\n2 DATE ${date}`).living).toBe(true)
  }
  for (const event of ['DEAT N\n2 DATE 2014', 'DEAT Y\n1 DEAT', 'DEAT\n2 DATE 2014\n1 DEAT Y', 'DEAT\n1 DEAT\n2 DATE 2014']) {
    expect(person(event).living).toBe(true)
    expect(person(event).died).toBeUndefined()
  }
  expect(person('DEAT Y').living).toBe(false)
  expect(person('DEAT\n2 DATE 29 FEB 2000').died).toBe(2000)
  expect(person('DEAT\n2 DATE 31 DEC 0099').died).toBe(99)
})

test('GEDCOM preserves privacy notices, aliases, repeated sex and all parent-family assignments', () => {
  const header = '0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @I1@ INDI\n1 NAME Primary /Name/\n2 NICK First Nick\n1 NAME Other /Name/\n2 NICK Second Nick\n1 SEX F\n1 SEX X\n1 DEAT Y\n'
  for (const restriction of ['confidential', 'LOCKED', 'Privacy']) {
    const source = fromGedcom(`${header}1 RESN ${restriction}\n1 RESN none\n0 TRLR\n`)
    expect(source.people[0]).toMatchObject({
      name: 'Primary Name', aliases: ['First Nick', 'Other Name', 'Second Nick'], private: true, sex: 'U', living: false
    })
    expect(redact(source).people[0].living).toBe(true)
    for (const name of ['Primary Name', 'First Nick', 'Other Name', 'Second Nick']) {
      expect(() => assertCleanZeroLeak(name, source)).toThrow(/Private text/)
    }
  }
  for (const families of ['0 @F1@ FAM\n1 CHIL @I1@\n0 @F2@ FAM\n1 CHIL @I1@\n',
    '0 @F1@ FAM\n1 HUSB @I1@\n1 WIFE @I1@\n1 HUSB @I1@\n']) {
    expect(() => fromGedcom(header + families + '0 TRLR\n')).toThrow(/families/)
  }
})

test('GEDCOM pads early years and measures names in Unicode code points', () => {
  const source = { title: 'Early', people: [{ id: 'a', name: '𠮷'.repeat(120), living: false, born: 2, died: 99 }] }
  const ged = exportGedcom(source)
  expect(ged).toContain('2 DATE 0002')
  expect(ged).toContain('2 DATE 0099')
  expect(exportGedcom(fromGedcom(ged))).toBe(ged)
  source.people[0].name += '𠮷'
  expect(() => exportGedcom(source)).toThrow(/name/)
})
