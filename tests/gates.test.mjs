import { expect, test } from 'bun:test'
import { readFileSync } from 'node:fs'
import { crc32, deflateSync } from 'node:zlib'
import { redact, assertCleanZeroLeak, checkHTML, decodeEntities } from '../gates/redact.mjs'
import { stripExif, assertZeroGPS } from '../gates/exif-strip.mjs'
import { checkProse, lint } from '../gates/prose-hygiene.mjs'
import { exportGedcom, validateGedcom } from '../gates/gedcom.mjs'
import { fromGedcom } from '../importers/from-gedcom.mjs'
import { parseUniqueJSON, validate } from '../lib/archive.mjs'
import demo from '../examples/demo-family/archive.json'

test('JSON key uniqueness is recursive, escape-aware and scoped to each object', () => {
  for (const raw of [
    '{"title":"Hidden","title":"Public"}', String.raw`{"people":[{"living":true,"li\u0076ing":false}]}`,
    '{"people":[{"private":true,"private":false}]}', '{"plates":[{"approved":false,"approved":true}]}',
    '{"plates":[{"boxes":[{"text":{"en":"Secret","en":"Public"}}]}]}',
    '{"editions":{"en":{"approved":false,"approved":true}}}', String.raw`{"nested":[[{"a\"b":1,"a\u0022b":2}]]}`
  ]) expect(() => parseUniqueJSON(raw)).toThrow('Duplicate JSON object key')
  for (const bad of ['{"a":', '{"x":1}[]', '{{', '[] true', '{"a":[1,]}']) expect(() => parseUniqueJSON(bad)).toThrow()
  const independent = [{ a: '[{},"a":2]' }, { a: true }]
  expect(parseUniqueJSON(JSON.stringify(independent))).toEqual(independent)
})

test('embedded NULs fail before redaction, including keys, aliases and withheld strings', () => {
  const source = { title: { en: 'House', es: 'Casa' }, people: [{ id: 'a', name: 'Hidden', living: true, aliases: ['Alias'] }],
    privateTerms: ['Secret'], plates: [{ file: 'scan.png', caption: 'Unlisted', approved: false }] }
  for (const field of ['House', 'Casa', 'Hidden', 'Alias', 'Secret', 'Unlisted', 'caption']) {
    const raw = JSON.stringify(source).replace(field, field[0] + '\\u0000' + field.slice(1))
    expect(() => parseUniqueJSON(raw)).toThrow('NUL in JSON string')
    expect(() => validate(JSON.parse(raw))).toThrow('NUL in JSON string')
  }
  expect(() => parseUniqueJSON(String.raw`{"editions":{"es":{"citations":["A\u0000B"]}}}`)).toThrow('NUL in JSON string')
  expect(parseUniqueJSON(String.raw`"House\\u0000"`)).toBe('House\\u0000')
})

test('decoded JSON rejects controls and object replacements in keys, values and unselected editions', () => {
  for (const code of [1, 8, 11, 12, 14, 31, 127, 128, 133, 146, 159, 0xfffc]) {
    const c = String.fromCodePoint(code)
    const source = { title: `Demo${c}Finch`, people: [{ id: 'a', name: `O${c}Brien`, living: true }] }
    expect(() => validate(source)).toThrow(/Unsafe control/)
    expect(() => parseUniqueJSON(JSON.stringify(source))).toThrow(/Unsafe control/)
    expect(() => parseUniqueJSON(`{"editions":{"es":{"citations":["O\\u${code.toString(16).padStart(4, '0')}Brien"]}}}`))
      .toThrow(/Unsafe control/)
    expect(() => parseUniqueJSON(JSON.stringify({ [`na${c}me`]: 'Value' }))).toThrow(/Unsafe control/)
  }
  expect(() => validate({ title: 'Demo\t\r\nFinch', people: [{ id: 'a', name: 'First', living: false }] })).not.toThrow()
})

test('dense public IDs preserve full-tree references, spouses and approved subjects', () => {
  const source = { title: 'House', people: [
    { id: 'h', name: 'Hidden', living: true, parents: ['a'] },
    { id: 'a', name: 'First', living: false, parents: ['x', 'b'], spouses: ['c'] },
    { id: 'x', name: 'Withheld', living: false, private: true },
    { id: 'b', name: 'Second', living: false },
    { id: 'c', name: 'Third', living: false }
  ], plates: [{ file: 'scan.png', caption: 'Group', approved: true, subjects: ['b', 'a'] }] }
  const { people, plates } = redact(validate(source))
  expect(people.map(p => p.id)).toEqual(['p4', 'p1', 'p5', 'p2', 'p3'])
  expect(people[0].parents).toEqual(['p1'])
  expect(people[1].parents).toEqual(['p5', 'p2'])
  expect(people[1].spouses).toEqual(['p3'])
  expect(plates[0].subjects).toEqual(['p2', 'p1'])
  expect(() => exportGedcom(source)).not.toThrow()
})

test('required fields need visible text and empty normalized optional translations are omitted', () => {
  const source = { title: { en: 'House', es: '\u200b ' }, people: [
    { id: 'a', name: 'Public', living: false, bio: { en: 'Story', es: '\ufeff' } }
  ] }
  const result = redact(validate(source))
  expect(result.title).toEqual({ en: 'House' })
  expect(result.people[0].bio).toEqual({ en: 'Story' })
  for (const field of ['House', 'Public', 'Story']) {
    expect(() => validate(JSON.parse(JSON.stringify(source).replace(field, ' \u200b\u034f\ufe0f')))).toThrow(/schema/)
  }
})

test('name filters fold apostrophes, quotes and dashes without changing public curly punctuation', () => {
  const source = { people: [{ id: 'a', name: "Daniel O'Connor", living: true }],
    privateTerms: ['Anne‑Marie', 'D’Angelo', 'Robert "Bob" Lee'] }
  const terms = [..."'’‘ʼ′`´ʻʽ‛׳ꞌ"].flatMap(c => [`Daniel O${c}Connor`, `D${c}Angelo`])
    .concat([...'-‐‑‒\u2013\u2014―−'].map(c => `Anne${c}Marie`), [...'"“”„‟″״«»'].map(c => `Robert ${c}Bob${c} Lee`))
  for (const text of terms) {
    expect(redact({ ...source, title: `The keeper’s note: ${text}` }).title).toBe('The keeper’s note: [private]')
    expect(() => assertCleanZeroLeak(text, source)).toThrow(/Private text/)
  }
})

test('all punctuation families including modifier letters bound short living names', () => {
  const source = { people: [{ id: 'a', name: 'Li', living: true }], title: 'Liʼs notebook' }
  expect(redact(source).title).toBe('[private]ʼs notebook')
  for (const c of "'’‘ʼ′`´ʻʽ‛׳ꞌ\"“”„‟″״«»-‐‑‒\u2013\u2014―−") {
    for (const text of [`Li${c}s`, `a${c}Li`]) {
      expect(redact({ ...source, title: text }).title).toContain('[private]')
      expect(() => assertCleanZeroLeak(text, source)).toThrow(/Private text/)
      expect(() => checkHTML(`<p>${text}</p>`, source)).toThrow(/Private text/)
    }
  }
  expect(() => assertCleanZeroLeak('Linden, pencilindigo', source)).not.toThrow()
})

test('Latin diacritics fold in both directions without changing public prose or splitting a grapheme', () => {
  for (const name of ['Inés Álvarez', 'Ines Alvarez', 'Ine\u0301s A\u0301lvarez']) {
    for (const text of ['Inés Álvarez', 'Ines Alvarez', 'INE\u0301S A\u0301LVAREZ', 'Inés Álvaréz\u0331']) {
      const source = { title: `🍂 Málaga “${text}” café`, people: [{ id: 'a', name, living: true }] }
      expect(redact(source).title).toBe('🍂 Málaga “[private]” café')
      expect(() => assertCleanZeroLeak(source.title, source)).toThrow(/Private text/)
      expect(() => checkHTML(`<p>${source.title}</p>`, source)).toThrow(/Private text/)
    }
  }
})

test('Hebrew, Arabic and Cyrillic marks and tatweel fold only for matching', () => {
  for (const pair of [['שרה', 'שָׂרָה'], ['أحمد', 'أَحْمَد'], ['أحمد', 'أحـمد'], ['Иванова', 'Ива́нова'],
    ['Фёдор', 'Федор'], ['Фёдор', 'Фе\u0308дор'], ['Фёдор Королёв', 'Федор Королев'], ['أحمد', 'احمد']]) {
    for (const [i, name] of pair.entries()) {
      const source = { title: `🍂 دَفْتَر “${pair[1 - i]}” ёлка`, privateTerms: ['ـ'], people: [{ id: 'a', name, living: true }] }
      expect(redact(source).title).toBe('🍂 دَفْتَر “[private]” ёлка')
      expect(() => assertCleanZeroLeak(source.title, source)).toThrow(/Private text/)
      expect(() => checkHTML(`<p>${source.title}</p>`, source)).toThrow(/Private text/)
    }
  }
})

test('surname and punctuation equivalence works in both directions', () => {
  for (const [a, b] of [['Yıldız', 'YILDIZ'], ['İpek', 'ipek'], ['Strauß', 'STRAUSS'], ['STRAẞE', 'Strasse'],
    ['O´Connor', 'O`Connor'], ['Robert “Bob” Lee', 'Robert "Bob" Lee'], ['Anne\u2013Marie', 'Anne-Marie']]) {
    for (const [term, text] of [[a, b], [b, a]]) {
      const source = { people: [], privateTerms: [term], title: `Kept “quotes” ${text}` }
      expect(redact(source).title).toBe('Kept “quotes” [private]')
      expect(() => assertCleanZeroLeak(text, source)).toThrow(/Private text/)
    }
  }
})

test('living dotted I names redact and verify in both directions after lowercasing', () => {
  for (const name of ['İpek', 'i\u0307pek']) {
    for (const spelling of ['İpek', 'i\u0307pek', 'IPEK', 'ıpek']) {
      const source = { title: `For ${spelling}`, people: [{ id: 'a', name, living: true }] }
      const clean = redact(validate(source))
      expect(clean.title).toBe('For [private]')
      expect(() => assertCleanZeroLeak({ ...clean, title: source.title }, source)).toThrow(/Private text/)
      expect(() => checkHTML(`<p>${source.title}</p>`, source)).toThrow(/Private text/)
    }
  }
})

test('only generated anonymous names can use the protected word Living', () => {
  for (const explicit of [true, false]) {
    const source = { title: 'Living', privateTerms: explicit ? ['Living'] : [], people: [
      { id: 'a', name: 'Public', living: false, sex: 'F', bio: 'Living M F U' },
      { id: 'c', name: 'Living', living: false, sex: 'M' },
      { id: 'b', name: explicit ? 'Example Alias' : 'Living', living: true, aliases: ['M', 'U', 'F'] }
    ], plates: [{ file: 'scan.png', caption: 'Living', approved: true }] }
    const clean = redact(source)
    expect(clean.title).toBe('[private]')
    expect(clean.plates[0].caption).toBe('[private]')
    expect(clean.people[0].bio).toBe('[private] [private] [private] [private]')
    expect(clean.people[1].name).toBe('[private]')
    expect(clean.people[2].name).toBe('Living')
    for (const leak of ['Living', { people: [{ living: false, name: 'Living' }] }, { caption: 'Living' },
      { bio: { en: 'Living' } }, { other: clean.people[2] }]) {
      expect(() => assertCleanZeroLeak(leak, source)).toThrow()
    }
    const ged = exportGedcom(source)
    expect(ged.match(/1 NAME Living\r\n1 SEX U/g)).toHaveLength(1)
    expect(ged).toContain('1 SEX M')
    expect(ged).toContain('1 SEX F')
    expect(() => validateGedcom(ged.replace('1 NAME Public', '1 NAME Living'), source)).toThrow()
  }
})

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

test('default ignorables, single unspaced characters and marker-separated fragments are protected', () => {
  const source = {
    people: [{ id: 'a', living: true, name: 'Demo Finch', aliases: ['42 Oak Street [private]', '[private] Old Pier'] }],
    privateTerms: ['芳', 'ひ', 'ア', '김', 'ก', 'ກ', 'ក', 'က', 'ཀ', 'In\u034fside']
  }
  const check = title => {
    expect(redact({ ...source, title }).title).toContain('[private]')
    expect(() => assertCleanZeroLeak(title, source)).toThrow(/Private text/)
  }
  for (const c of '\u034f\u115f\u1160\u17b4\u17b5\u180b\u180e\u180f\u2060\u2065\u206f\ufe00\ufe0f\uffa0\ufff0\u{e0100}\u{e01ef}\u{e0fff}') {
    check(`Demo F${c}inch`)
  }
  for (const title of ['芳的照片', '山ひ山', '山ア山', '김의', 'ขกข', 'ຂກຂ', 'ខកខ', 'ခကခ', 'ཁཀཁ', '42 Oak Street', 'Old Pier', 'Inside']) check(title)
  expect(redact({ ...source, title: 'Demo F\u034finch 芳的照片 42 Oak Street Old Pier' }).title)
    .toBe('[private] [private]的照片 [private] [private]')
})

test('short clitic names and unspaced scripts respect combining-mark boundaries', () => {
  const source = { people: [], privateTerms: ['דוד', 'גד', 'عمر', 'علي', 'عز', 'ລາ', 'កខ', 'ကခ', 'ཀཁ', 'Bo'] }
  for (const title of ['לדוד', 'וגד', 'وعمر', 'بعلي', 'فعز', 'ກລາກ', 'ចកខច', 'ဂကခဂ', 'གཀཁག', 'Bo\u0331', 'גד\u05b0', 'عز\u064e']) {
    expect(redact({ ...source, title }).title).toContain('[private]')
    expect(() => assertCleanZeroLeak(title, source)).toThrow(/Private text/)
  }
  for (const title of ['aלדוד', 'xوعمر', 'Bo\u0331t', '\u0331Bo', 'Boat', 'גד\u05b0ל', 'عز\u064eم', '\u05b0גד', '\u064eعز']) {
    expect(redact({ ...source, title }).title).toBe(title)
    expect(() => assertCleanZeroLeak(title, source)).not.toThrow()
  }
})

test('two or three clitics can precede short Hebrew and Arabic names, but cannot extend a word', () => {
  const source = { people: [], privateTerms: ['דוד', 'דן', 'علي', 'عز'] }
  for (const [title, prefix] of Object.entries({ ולדוד: 'ול', ומדן: 'ומ', ושלדוד: 'ושל', ولعلي: 'ول', فوبعز: 'فوب' })) {
    expect(redact({ ...source, title }).title).toBe(prefix + '[private]')
    expect(() => assertCleanZeroLeak(title, source)).toThrow(/Private text/)
  }
  for (const title of ['aלדוד', 'aולדוד', 'xولعلي', 'ושבלדוד', 'فوبلعلي', 'ולדודx']) {
    expect(redact({ ...source, title }).title).toBe(title)
    expect(() => assertCleanZeroLeak(title, source)).not.toThrow()
  }
})

test('numeric HTML references use all WHATWG C1 replacements with or without a semicolon', () => {
  const table = '€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•\u2013\u2014˜™š›œ\u009džŸ'
  for (const [index, char] of [...table].entries()) {
    const n = 128 + index
    for (const ref of [`&#${n}`, `&#x${n.toString(16)}`]) {
      expect(decodeEntities(ref)).toBe(char)
      expect(decodeEntities(ref + '\x3b')).toBe(char)
    }
  }
  for (const ref of ['&#0', '&#xD800', '&#1114112']) expect(decodeEntities(ref)).toBe('\ufffd')
  const source = { people: [], privateTerms: ['D’Angelo'] }
  for (const text of ['D&#146\x3bAngelo', 'D&#146Angelo', 'D&#x92\x3b<span>Angelo</span>']) {
    expect(() => checkHTML(`<p>${text}</p>`, source)).toThrow(/Private text/)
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

test('legacy named references before alphanumerics or equals stay literal only in attributes', () => {
  for (const suffix of ['B', 'b', '9', '=']) {
    const text = `a&amp${suffix}.pdf`
    expect(decodeEntities(text, true)).toBe(text)
    expect(decodeEntities(text)).toBe(`a&${suffix}.pdf`)
    expect(decodeEntities(`a&amp\x3b${suffix}.pdf`, true)).toBe(`a&${suffix}.pdf`)
  }
  expect(decodeEntities('a&amp.pdf', true)).toBe('a&.pdf')
  expect(decodeEntities('a&#38B.pdf', true)).toBe('a&B.pdf')
  expect(decodeEntities('&notReady', true)).toBe('&notReady')
  const source = { people: [], privateTerms: ['A&B'] }
  expect(() => checkHTML('<a href="A&ampB">link</a>', source)).not.toThrow()
  expect(() => checkHTML('<a href="A&amp\x3bB">link</a>', source)).toThrow(/Private text/)
})

test('visible HTML joins inline text, skips raw-text decoding and rejects double ampersand references', () => {
  const source = { people: [], privateTerms: ['Demo Finch', 'Eva Álvarez'] }
  for (const html of ['<p>Demo <em>Finch</em></p>', '<p>De<!-- note -->mo <i title=">">F&#105\x3bnch</i></p>',
    '<svg><script/></svg><p>De<!-- -->mo Finch</p>', '<svg><style/></svg>Demo <b>Finch</b>',
    '<svg><title>De<!-- -->mo <b>Finch</b></title></svg>',
    String.raw`<style>b::before{content:"D\65 mo Finch"}</style>`, String.raw`<i style="content:'Demo F\inch'"></i>`,
    String.raw`<i style="content:'\000044emo\20 Finch'"></i>`, String.raw`<style>p{content:'Demo Finc\h'}</style>`,
    '<p>Eva <b>&#193\x3b</b>lvarez</p>', '<p>Demo<style>i{color:red}</style> Finch</p>',
    '<style title="Demo&#32\x3bFinch"></style>', '<script>const name = "Demo Finch"</script>']) {
    expect(() => checkHTML(html, source)).toThrow(/Private text/)
  }
  for (const text of ['Eva &&Aacute\x3blvarez', 'Eva &&Dop\x3bemo Finch', 'Eva &&Dopf\x3bemo Finch']) {
    expect(() => checkHTML(`<p>${text}</p>`, source)).toThrow(/HTML entity/)
  }
  expect(() => checkHTML('<script>if (ok &&notReady) run()</script><style>/* Eva &&Aacute\x3blvarez */</style>', source)).not.toThrow()
})

test('block boundaries expose short protected names while inline elements stay joined', () => {
  const source = { people: [{ id: 'a', name: 'Zoe', living: true }] }
  for (const tag of ['address', 'form', 'fieldset', 'details', 'summary', 'dialog', 'legend', 'custom-block']) {
    expect(() => checkHTML(`Log<${tag}>Z<em>oe</em></${tag}>End`, source)).toThrow(/Private text/)
    expect(() => checkHTML(`<${tag}>Log</${tag}>Z<em>oe</em>`, source)).toThrow(/Private text/)
  }
  const inline = 'a abbr b bdi bdo button cite code data del dfn em i ins kbd label mark meter output progress q rp rt ruby s samp small span strong sub sup time u var wbr tspan'
  for (const tag of inline.split(' ')) expect(() => checkHTML(`<p>Z<${tag}>o</${tag}>e</p>`, source)).toThrow(/Private text/)
  for (const markup of [
    '<p>Log</p><p>Z<em>oe</em></p>', 'Log<div>Z<span>oe</span></div>End',
    '<header>Log</header>Z<strong>oe</strong><footer>End</footer>',
    'Log<br>Z<a>o</a>e<hr>End', '<ul><li>Log</li><li>Z<i>oe</i></li><li>End</li></ul>',
    '<table><tr><th>Log</th><td>Z<mark>oe</mark></td><td>End</td></tr></table>',
    '<title>Log</title>Z<small>o</small><sup>e</sup><pre>End</pre>',
    '<blockquote>Log</blockquote>Z<code>o</code><sub>e</sub><aside>End</aside>'
  ]) expect(() => checkHTML(markup, source)).toThrow(/Private text/)
  expect(() => checkHTML('<p>Log<span>Z<b>oe</b></span>End</p>', source)).not.toThrow()
})

test('custom stylesheets project simple hiding rules in either order and reject unsupported selectors', () => {
  const source = { people: [{ id: 'a', name: 'Martin', living: true }] }
  const prose = '<p>Mar<span class="first dr&#97\x3bft" id="omit"><b>draft</b></span>tin</p>'
  for (const css of ['.draft { display: none }', '#omit { VISIBILITY : hidden!important }', 'SPAN{display:/**/none}',
    'p{content:"/*"}.draft{display:none}p{content:"*/"}',
    String.raw`.dr\61 ft, #other { d\69 splay\3a n\6f ne }`, String.raw`p > b {color:red} #om\69 t {visibility:\68 idden}`]) {
    const style = `<style>${css}</style>`
    for (const html of [style + prose, prose + style, style + '<span class="draft" id="omit">Mar<b>tin</b></span>']) {
      expect(() => checkHTML(html, source)).toThrow(/Private text/)
    }
  }
  for (const css of ['p > .draft {display:none}', '[id="omit"] {visibility:hidden}', String.raw`.draft, p b {d\69 splay:none}`,
    '@media screen { .draft {display:none} }', '.draft {display:none', 'display:none', '.draft:hover{visibility:hidden}']) {
    expect(() => checkHTML(`<style>${css}</style>`, source)).toThrow(/hiding selector/)
  }
  for (const css of ['.other{display:none}', '.draft {display:inline}', 'p > .draft{visibility:visible}', '/* .draft {display:none} */']) {
    expect(() => checkHTML(`${prose}<style>${css}</style>`, source)).not.toThrow()
  }
})

test('both complete and hidden-free HTML projections expose private names', () => {
  const source = { people: [], privateTerms: ['Martin'] }
  for (const text of [
    '<p>Mar<span hidden>draft</span>tin</p>', '<span hidden>Martin</span>', '<p>Mar<label>tin</label></p>',
    '<span hidden>Mar<em>tin</em></span>', 'Mar<div hidden="until-found"><b hidden>draft</b></div>tin',
    '<p>Mar<script>0</script>tin</p>', '<p>Mar<style>b{}</style>tin</p>', '<p>Mar<template>draft</template>tin</p>',
    '<p>Mar<br hidden>tin</p>', '<p>Mar<span hidden><b>draft</b></span><label>tin</label></p>',
    '<p>Mar<input type="hidden">tin</p>', '<p>Mar<INPUT TYPE=hidd&#101\x3bn>tin</p>',
    '<span hidden>Mar<input type="hidden">tin</span>',
    '<p>Mar<span style="display:none">draft</span>tin</p>', '<p>Mar<span style="VISIBILITY : hidden">draft</span>tin</p>',
    'Mar<div style="display:/**/none"><b>draft</b></div>tin', String.raw`<p>Mar<span style="d\69 splay\3a n\6f ne">x</span>tin</p>`,
    '<p>Mar<span style="visibility&#58\x3b\\68 idden!important">draft</span>tin</p>', '<span style="display:none">Mar<b>tin</b></span>'
  ]) expect(() => checkHTML(text, source)).toThrow(/Private text/)
  for (const text of ['<p>Mar<input type="text">tin</p>', '<p>Mar<span style="display:inline">x</span>tin</p>']) {
    expect(() => checkHTML(text, source)).not.toThrow()
  }
})

test('print projection omits screen-only and hidden subtrees together', () => {
  const source = { people: [{ id: 'a', name: 'Eva Santos', living: true }] }
  for (const text of [
    '<p>Eva <span class="screen">from the notes of </span>Santos</p>',
    'Eva<nav><div>draft</div></nav>Santos',
    '<figure><figcaption>Eva <small>from the notes of </small>Santos</figcaption></figure>',
    'Eva <span class="map-bar">draft</span>Santos',
    'Eva <span class="detail">draft</span>Santos',
    'Eva<span class="x scr&#101\x3ben"><b>draft</b></span><span hidden>x</span>Santos',
    'Eva<span class="screen">x</span><i style="display:none">y</i><b class="draft">z</b>Santos<style>.draft{visibility:hidden}</style>',
    '<span class="screen">Eva <i hidden>draft</i>Santos</span>'
  ]) expect(() => checkHTML(text, source)).toThrow(/Private text/)
  expect(() => checkHTML('Eva <span class="screening">from the notes of </span>Santos', source)).not.toThrow()
})

test('reviewed layout selectors honor ancestors, descendants, emptiness and print scope', () => {
  const source = { people: [], privateTerms: ['Martin', 'Eva Santos'] }
  for (const [path, hidden, shown] of [
    ['themes/base.css', ['Eva <nav>draft</nav>Santos', 'Eva <b class="screen">draft</b>Santos'],
      ['Eva <b class="map-bar">draft</b>Santos']],
    ['atlas/atlas.css', [
      'Eva <div class="x map-bar">draft</div>Santos',
      '<header>Mar<span><img></span>tin</header>',
      '<figure><figcaption>Eva <small>from the notes of </small>Santos</figcaption></figure>'
    ], ['<p>Eva <small>draft</small>Santos</p>', '<figure>Eva <b>draft</b>Santos</figure>']],
    ['site/viewer.css', ['Mar<div class="cameos"><!-- empty --></div>tin'], ['Mar<div class="cameos"> </div>tin']],
    ['book/print.css', [
      'Eva <span class="x de&#116\x3bail"><b>draft</b></span>Santos',
      '<section class="chapter">Eva <div hidden>x</div><figure>draft</figure>Santos</section>',
      '<article class="sheet">Eva <header>draft</header>Santos<div class="cover"></div></article>',
      '<article class="sheet"><div class="opener"></div>Eva <footer>draft</footer>Santos</article>',
      '<article class="sheet">Eva <aside>draft<p></p><small></small></aside>Santos</article>',
      '<article class="sheet">Mar<p></p><blockquote></blockquote><div class="citation"></div><div class="portraits"></div><figcaption></figcaption>tin</article>'
    ], [
      'Eva <span class="detail">draft<b><img></b></span>Santos',
      '<section class="chapter">Eva <figure><div><img></div>draft</figure>Santos</section>',
      '<article class="sheet">Eva <header>draft</header>Santos<div><div class="cover"></div></div></article>',
      '<article class="sheet">Eva <aside>draft<div><small>note</small></div></aside>Santos</article>',
      '<article class="sheet">Eva <aside>draft<p><b></b></p></aside>Santos</article>',
      '<article class="sheet">Mar<p> </p>tin</article>'
    ]]
  ]) {
    const style = `<style>${readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')}</style>`
    for (const text of hidden) expect(() => checkHTML(text + style, source)).toThrow(/Private text/)
    for (const text of shown) expect(() => checkHTML(style + text, source)).not.toThrow()
  }
})

test('element text and attribute values are scanned without checking structural names', () => {
  const source = { people: [{ id: 'a', name: 'Lang', living: true }] }
  expect(() => checkHTML('<html lang="en"><p data-lang="es">Story</p></html>', source)).not.toThrow()
  for (const text of ['<html lang="Lang">', '<p title="> L&#97\x3bng">', '<p data-x=LANG>', '<p title="ok" title="Lang">',
    '<p>L<em>ang</em></p>', '<script>"Lang"</script>', '<!-- Lang -->', '<style>p::before{content:"Lang"}</style>',
    '<input type="hidden" value="Lang">']) expect(() => checkHTML(text, source)).toThrow(/Private text/)
})

test('only the fuller viewer may contain anonymous living people', () => {
  const source = { people: [{ id: 'a', name: 'Hidden Finch', living: true }] }
  const data = JSON.stringify({ people: redact(source).people })
  const html = `<script type="application/json" id="archive">${data}</script>`
  expect(() => checkHTML(html, source, data)).toThrow(/Living record/)
  expect(() => checkHTML(html, source, data, [], false)).toThrow(/Living record/)
  expect(() => checkHTML(html, source, data, [], true)).not.toThrow()
  const bad = data.replace('"parents":[]', '"parents":[],"born":2001')
  expect(() => checkHTML(html.replace(data, bad), source, bad, [], true)).toThrow(/Living record/)
})

test('all data URL media types require exact cleaned-plate approval in attributes, CSS and viewer sources', () => {
  const plates = [{ src: 'data:image/png\x3bbase64,QUJD' }]
  const check = html => checkHTML(html, { people: [] }, undefined, plates)
  for (const tag of [
    '<style/>b{background:url(data:text/plain,QUJD)}</style>',
    '<svg><style>g{fill:url(d&#97\x3bta:application/octet-stream,QUJD)}</style></svg>',
    '<img srcset="a.png 1x, data:\x3bbase64,QUJD 2x">',
    '<object data="data:application/octet-stream,QUJD"></object>'
  ]) expect(() => check(tag)).toThrow('Unapproved inline image')
  for (const media of ['application/octet-stream\x3bbase64,', '\x3bbase64,', 'text/html,', ',', 'text/plain,']) {
    for (const scheme of ['data:', 'DATA:\t \n', 'd&#97\x3bta&colon\x3b', 'da\tta:\f']) {
      for (const attr of ['src', 'HREF', 'xlink:href', 'srcset', 'poster', 'background', 'style', 'data', 'imagesrcset']) {
        expect(() => check(`<image ${attr}="${scheme}${media}QUJD">`)).toThrow('Unapproved inline image')
      }
    }
    for (const scheme of ['data:', String.raw`d\61 ta\3a \20 `, String.raw`data:\000020 `, String.raw`\64\61\74\61\3a `]) {
      const css = `background:url('${scheme}${media}QUJD')`
      for (const tag of [`<style>b{${css}}</style>`, `<i style="${css}"></i>`]) {
        expect(() => check(tag)).toThrow('Unapproved inline image')
      }
    }
    expect(() => assertCleanZeroLeak({ src: `data:${media}QUJD` }, { people: [] })).toThrow('Unapproved inline image')
  }
  expect(() => check(`<p>Data: a note</p><img src="${plates[0].src}">`)).not.toThrow()
})

test('validated sex enums are not private narrative', () => {
  const source = validate({ title: 'Example', people: ['M', 'F', 'U'].map(sex => ({ id: sex, name: 'Public', living: false, sex })),
    privateTerms: ['M', 'F', 'U'] })
  expect(redact(source).people.map(p => p.sex)).toEqual(['M', 'F', 'U'])
  expect(() => assertCleanZeroLeak({ sex: 'Demo Finch' }, demo)).toThrow(/Private text/)
})

test('viewer must have exactly one archive element and only its inner JSON is exempt', () => {
  const island = '<script type="application/json" id="archive">{}</script>'
  for (const id of ['id="archive"', "Id='archive'", 'ID=archive']) {
    const valid = island.replace('id="archive"', id)
    expect(() => checkHTML(valid, demo, '{}')).not.toThrow()
    for (const html of [
      `<div ${id}></div>` + island, island + `<script ${id}></script>`, island + valid,
      island + '<svg><script/></svg>' + valid,
      island.replace('<script ', `<script ${id} `), valid.replace('<script ', '<script title="Demo Finch" '),
      valid.replace('<script ', '<script title="> Demo&#32\x3bFinch" '), valid.replace('type=', 'type="text/plain" type=')
    ]) expect(() => checkHTML(html, demo, '{}')).toThrow()
  }
  for (const html of [`<!--${island}-->`, '<p id="arch&#105\x3bve"></p>' + island, island.replace('</script>', ''),
    island.replace('archive', 'ArCHive')]) {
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
  expect(() => check('<iframe SRCDOC="hello"></iframe>')).toThrow(/srcdoc/)
  for (const attr of ['src', 'HREF', 'xlink:href', 'srcset', 'poster', 'background', 'style']) {
    for (const sep of [' ', '\t', '\r', '\n', '\f', ' \t \f', '&#32\x3b', '&#9\x3b', '&Tab\x3b', '&NewLine\x3b']) {
      expect(() => check(`<image ${attr}="data:${sep}image/png\x3bbase64,YQ==">`)).toThrow('Unapproved inline image')
    }
  }
  for (const url of [String.raw`d\61 ta:image/`, String.raw`data\:\69mage/`, String.raw`\000064ata:im\61 ge/`, 'da\\\nta:i\tmage/',
    String.raw`d\61 ta\3a \20 image/`, 'data: image/', 'DATA : prefix IMAGE/', String.raw`d\61 ta: i\20 mage/`]) {
    const css = `background:url(${url}png\x3bbase64,YQ==)`
    for (const tag of [`<style>b{${css}}</style>`, `<i style="${css}"></i>`]) {
      expect(() => check(tag)).toThrow('Unapproved inline image')
    }
  }
  const viewer = src => {
    const json = JSON.stringify({ src })
    checkHTML(`<script id=archive type="application/json">${json}</script>`, source, json, plates)
  }
  expect(() => viewer(plates[0].src)).not.toThrow()
  expect(() => viewer(prefix + 'YQ==')).toThrow('Unapproved inline image')
  for (const scheme of ['data: ', 'data \f: ', 'DATA: prefix ', 'da\tta: ']) {
    const url = scheme + 'image/png,YQ=='
    expect(() => check(`<img src="${url}">`)).toThrow('Unapproved inline image')
    expect(() => viewer(url)).toThrow('Unapproved inline image')
  }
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

function chunk(type, bytes) {
  const result = Buffer.alloc(12 + bytes.length)
  result.writeUInt32BE(bytes.length)
  result.write(type, 4)
  bytes.copy(result, 8)
  result.writeUInt32BE(crc32(result.subarray(4, -4)), result.length - 4)
  return result
}

test('animation control and frame chunks cannot silently become a still PNG', () => {
  const original = readFileSync(new URL('../examples/demo-family/manifest.png', import.meta.url))
  for (const type of ['acTL', 'fcTL', 'fdAT']) {
    for (const offset of [33, original.length - 12]) {
      const data = Buffer.concat([original.subarray(0, offset), chunk(type, Buffer.alloc(8)), original.subarray(offset)])
      expect(() => stripExif(data)).toThrow('Unsupported or damaged image')
      expect(() => assertZeroGPS(data)).toThrow()
    }
  }
})

test('all four bytes of a skipped PNG chunk must be ASCII letters', () => {
  const original = readFileSync(new URL('../examples/demo-family/manifest.png', import.meta.url))
  const plate = type => Buffer.concat([original.subarray(0, 33), chunk(type, Buffer.alloc(0)), original.subarray(33)])
  expect(stripExif(plate('aaZZ'))).toEqual(original)
  for (const type of ['0ABC', 'a0BC', 'ab_C', 'abc!', 'a\x00bc']) {
    expect(() => stripExif(plate(type))).toThrow('Unsupported or damaged image')
  }
})

test('PNG palettes and transparency respect color type, size, uniqueness and chunk order', () => {
  const palette = size => chunk('PLTE', Buffer.alloc(size))
  const alpha = size => chunk('tRNS', Buffer.alloc(size))
  const image = (color, before = [], after = [], depth = 8) => {
    const header = Buffer.from([0, 0, 0, 1, 0, 0, 0, 1, depth, color, 0, 0, 0])
    const row = Buffer.alloc([2, 0, 4, 2, 3, 0, 5][color])
    return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk('IHDR', header),
      ...before, chunk('IDAT', deflateSync(row)), ...after, chunk('IEND', Buffer.alloc(0))])
  }
  for (const good of [image(0, [alpha(2)]), image(2, [palette(3), alpha(6)]), image(2, [alpha(6)]),
    image(3, [palette(3)]), image(3, [palette(768), alpha(256)]), image(4), image(6, [palette(3)])]) {
    assertZeroGPS(good)
  }
  for (const bad of [image(0, [palette(3)]), image(4, [palette(3)]), image(3), image(3, [alpha(1), palette(3)]),
    image(2, [alpha(6), palette(3)]), image(2, [palette(3), palette(3)]), image(0, [alpha(2), alpha(2)]),
    image(2, [], [palette(3)]), image(0, [], [alpha(2)]), image(3, [palette(9)], [], 1),
    ...[0, 1, 2, 4, 769, 771].map(size => image(3, [palette(size)])),
    ...[1, 3].map(size => image(0, [alpha(size)])), ...[5, 7].map(size => image(2, [alpha(size)])),
    ...[0, 3].map(size => image(3, [palette(6), alpha(size)])), image(4, [alpha(2)]), image(6, [alpha(6)])]) {
    expect(() => stripExif(bad)).toThrow('Unsupported or damaged image')
  }
})

test('PNG enforces dimensions, complete bounded IDAT streams and valid scanline filters', () => {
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

test('JPEG removes APP and comments between decodable scans and consumes exactly the encoded blocks', () => {
  // The same one-block progressive image and stuffed DC refinement as Go.
  const dqt = [255, 219, 0, 67, 0, ...Array(64).fill(1)]
  const table = [1, ...Array(16).fill(0)]
  const dht = [255, 196, 0, 38, 0, ...table, 16, ...table]
  const frame = [255, 194, 0, 11, 8, 0, 1, 0, 1, 1, 1, 17, 0]
  const start = [255, 216, ...dqt, ...frame, ...dht]
  const dc = [255, 218, 0, 8, 1, 1, 0, 0, 0, 1, 127]
  const ac = [255, 218, 0, 8, 1, 1, 0, 1, 63, 0, 127]
  const refine = [255, 218, 0, 8, 1, 1, 0, 0, 0, 16, 255, 0]
  const end = [255, 217]
  const original = Buffer.from([...start, ...dc, ...ac, ...refine, ...end])
  const tagged = Buffer.from([...start, 255, 225, 0, 5, 71, 80, 83, ...dc, 255, 254, 0, 3, 17, ...ac, ...refine, ...end])
  expect(() => assertZeroGPS(tagged)).toThrow()
  expect(stripExif(tagged)).toEqual(original)
  const sequential = [255, 218, 0, 8, 1, 1, 0, 0, 63, 0]
  const restart = (rst, last = 63) => Buffer.from([255, 216, ...dqt, 255, 192, 0, 11, 8, 0, 1, 0, 9, 1, 1, 17, 0,
    ...dht, 255, 221, 0, 4, 0, 1, ...sequential, 63, ...rst, last, ...end])
  const demo = readFileSync(new URL('../examples/demo-family/portrait-a.jpg', import.meta.url))
  for (const clean of [original, demo, restart([255, 208])]) {
    assertZeroGPS(clean)
    for (const extra of [Buffer.from('hidden non-image bytes'), Buffer.of(0), Buffer.of(255, 0), Buffer.of(255, 208)]) {
      const bad = Buffer.concat([clean.subarray(0, -2), extra, clean.subarray(-2)])
      expect(() => stripExif(bad)).toThrow()
      expect(() => assertZeroGPS(bad)).toThrow()
    }
  }
  for (const bad of [restart([0, 255, 208]), restart([255, 209]), restart([255, 208], 62),
    [255, 216, ...dqt, ...frame, ...dc, ...end], [255, 216, ...frame, ...dht, ...dc, ...end],
    [...start, ...dc, 0, ...ac, ...end], [...start, ...dc, ...dc, ...end],
    [...start, ...dc.slice(0, -1), ...end], [...start, ...dc.slice(0, -1), 191, ...end]]) {
    expect(() => stripExif(bad)).toThrow()
  }
  expect(() => stripExif([255, 216, 255, 225, 255, 255])).toThrow()
  for (const header of [[0, 2], [0, 6, 0, 0, 63, 0], [0, 6, 1, 0, 63, 0],
    [0, 8, 2, 1, 0, 0, 63, 0], [0, 10, 2, 1, 0, 2, 0, 0, 63, 0]]) {
    expect(() => stripExif([...start, 255, 218, ...header, 14, ...end])).toThrow('Unsupported or damaged image')
  }
  for (const marker of [0xc0, 0xc1, 0xc2]) {
    const photo = Buffer.from([255, 216, ...frame, ...dqt, ...dht, ...(marker === 0xc2 ? dc : [...sequential, 63]), ...end])
    photo[3] = marker
    assertZeroGPS(photo)
    photo.writeUInt16BE(10000, 7)
    for (const width of [0, 8000, 8001]) {
      photo.writeUInt16BE(width, 9)
      expect(() => stripExif(photo)).toThrow()
    }
  }
})

test('baseline JPEG rejects unused AC and DC destinations above one even before SOF0', () => {
  const dqt = [255, 219, 0, 67, 0, ...Array(64).fill(1)]
  const table = [1, ...Array(16).fill(0)]
  const dht = [255, 196, 0, 38, 0, ...table, 16, ...table]
  const scan = [255, 218, 0, 8, 1, 1, 0, 0, 63, 0, 63, 255, 217]
  for (const marker of [0xc0, 0xc1]) {
    const frame = [255, marker, 0, 11, 8, 0, 1, 0, 1, 1, 1, 17, 0]
    for (const id of [1, 2, 3, 17, 18, 19]) {
      const extra = [255, 196, 0, 20, id, ...table]
      for (const parts of [[extra, frame], [frame, extra]]) {
        const bytes = Buffer.from([255, 216, ...dqt, ...parts.flat(), ...dht, ...scan])
        if (marker === 0xc0 && (id & 15) > 1) expect(() => stripExif(bytes)).toThrow(/damaged image/)
        else expect(stripExif(bytes)).toEqual(bytes)
      }
    }
  }
})

test('narrator and prose checks reject mixed voice, punctuation, research terms and stock phrases', () => {
  expect(lint('She served in the US Navy.')).toEqual([])
  expect(lint('She served in the US Navy.', 'personal')).toContain('Missing first person narrator')
  expect(lint('The US Navy welcomed us.')).not.toBeEmpty()
  expect(lint('The US Navy welcomed us.', 'personal')).toEqual([])
  expect(lint('Us too.')).not.toBeEmpty()
  expect(lint('We sailed.')).not.toBeEmpty()
  expect(lint('We sailed.', 'personal')).toEqual([])
  expect(lint('They sailed.', 'personal')).not.toBeEmpty()
  expect(lint('I saw your book.', 'personal')).not.toBeEmpty()
  expect(lint('A tapestry\u2014with OCR\x3b')).toHaveLength(3)
  expect(lint('A ship passed.')).toEqual([])
  expect(() => lint('Words', 'other')).toThrow()
  for (const voice of ['chronicle', 'personal']) checkProse(redact(demo), voice)
})

test('archive prose diagnostics identify the printed chapter rather than a concatenated line', () => {
  const archive = { people: [{ id: 'p1', bio: 'One.\nTwo.\nThree.' }],
    chapters: [{ body: 'They sailed.' }, { body: { en: 'We sailed.' } }] }
  expect(() => checkProse(archive, 'chronicle')).toThrow('chapter 3: narrator pronoun')
  expect(lint('They sailed.\nWe sailed.')).toEqual(['2: narrator pronoun'])
})

test('GEDCOM collapses repeated partner pairs in either order while retaining later children', () => {
  const { people } = fromGedcom('0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @A@ INDI\n1 NAME One\n1 DEAT Y\n0 @B@ INDI\n1 NAME Two\n' +
    '0 @C@ INDI\n1 NAME Child\n0 @F1@ FAM\n1 HUSB @A@\n1 WIFE @B@\n' +
    '0 @F2@ FAM\n1 HUSB @A@\n1 WIFE @B@\n1 CHIL @C@\n0 @F3@ FAM\n1 WIFE @B@\n1 HUSB @A@\n0 TRLR\n')
  expect(people[0].spouses).toEqual(['i2'])
  expect(people[1].spouses).toBeUndefined()
  expect(people[2].parents).toEqual(['i1', 'i2'])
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

test('plate files are unique regardless of case or approval, while chapter references are exact', () => {
  for (const file of ['portrait.jpg', 'Portrait.jpg']) {
    const plates = [{ file: 'portrait.jpg', caption: 'Private', private: true, approved: false }, { file, caption: 'Public', approved: true }]
    expect(() => validate({ ...demo, plates, chapters: [] })).toThrow(/Duplicate plate/)
  }
  const source = structuredClone(demo)
  source.chapters[0].plates = ['Baggage.jpg']
  expect(() => validate(source)).toThrow(/chapter/)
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

test('GEDCOM nickname lists protect each alias without splitting repeated NAME records', () => {
  const source = fromGedcom('0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @I@ INDI\n1 NAME Sample /Person/\n2 NICK Birdie,Bluebird,  Pippin , ,\n1 NAME Other, /Name/\n0 TRLR\n')
  expect(source.people[0].aliases).toEqual(['Birdie', 'Bluebird', 'Pippin', 'Other, Name'])
  for (const title of source.people[0].aliases) {
    expect(redact({ ...source, title }).title).toBe('[private]')
    expect(() => assertCleanZeroLeak(title, source)).toThrow(/Private text/)
  }
})

test('GEDCOM preserves privacy notices, aliases, repeated sex and all parent-family assignments', () => {
  const header = '0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @I1@ INDI\n1 NAME Primary /Name/\n2 NICK First Nick\n1 NAME Other /Name/\n2 NICK Second Nick\n1 SEX F\n1 SEX X\n1 DEAT Y\n'
  for (const restriction of ['', '  ', 'none', ' NoNe ']) {
    expect(fromGedcom(`${header}1 RESN ${restriction}\n0 TRLR\n`).people[0].private).toBeUndefined()
  }
  for (const restriction of ['confidential', 'LOCKED', 'Privacy', 'vendor-only', 'none, privacy']) {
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

test('GEDCOM restrictions before or after an event date or family links cannot be undone', () => {
  const header = '0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @A@ INDI\n1 NAME Sample\n'
  for (const restriction of ['confidential', 'LOCKED', 'Privacy', 'vendor-only']) {
    const resn = `2 RESN ${restriction}\n2 RESN none\n`
    for (const event of [`1 DEAT Y\n${resn}`, `1 DEAT\n2 DATE 2014\n${resn}`, `1 DEAT Y\n${resn}2 DATE 2014\n`]) {
      const { people } = fromGedcom(header + event + `0 @B@ INDI\n1 BIRT\n${resn}2 DATE 1932\n1 DEAT Y\n` +
        `0 @C@ INDI\n1 BIRT\n2 DATE 1950\n${resn}1 DEAT\n2 DATE 2020\n` +
        `0 @F@ FAM\n1 HUSB @A@\n1 WIFE @B@\n1 CHIL @C@\n1 RESN ${restriction}\n1 RESN none\n0 TRLR\n`)
      expect(people[0].living).toBe(true)
      expect(people[0].died).toBeUndefined()
      expect(people[0].spouses).toBeUndefined()
      expect(people[1].living).toBe(false)
      expect(people[1].born).toBeUndefined()
      expect(people[2].born).toBeUndefined()
      expect(people[2].died).toBe(2020)
      expect(people[2].parents).toEqual([])
    }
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
  for (const control of '\x1f\x7f\u0080\u0085\u009f\u2028\u2029') {
    source.people[0].name = `One${control}Two`
    expect(() => exportGedcom(source)).toThrow(control < '\u2028' ? 'Unsafe control' : 'Unsafe GEDCOM name')
  }
})
