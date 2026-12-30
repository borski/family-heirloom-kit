import { afterEach, beforeEach, expect, spyOn, test } from 'bun:test'
import { Database } from 'bun:sqlite'
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { options, root, themes } from '../lib/archive.mjs'
import { build } from '../site/build.mjs'
import { auditHTML } from '../book/audit.mjs'
import { auditPDF, buildBook } from '../book/build.mjs'
import { buildAtlas } from '../atlas/build.mjs'
import { checkHTML } from '../gates/redact.mjs'
import { fromVault } from '../importers/from-vault.mjs'
import { verifyWave } from '../swarm/verify-wave.mjs'
import { board } from '../swarm/tk.mjs'
import demo from '../examples/demo-family/archive.json'

let dir
beforeEach(() => { dir = mkdtempSync(join(root, '.checks-test-')) })
afterEach(() => rmSync(dir, { recursive: true, force: true }))
const file = path => join(dir, path)
const text = path => readFileSync(file(path), 'utf8')
const mode = path => statSync(file(path)).mode & 0o777

test('the package, CLI and showcase advertise one version and document unlinked GEDCOM exports', () => {
  const read = name => readFileSync(join(root, name), 'utf8')
  const { version } = JSON.parse(read('package.json'))
  expect(version).toBe('0.2.2')
  expect(read('cmd/heirloom/main.go')).toContain(`heirloom v${version}`)
  for (const page of ['index', 'attribution']) expect(read(`docs-site/${page}.html`)).toContain(`Family Heirloom Kit · ${version}`)
  expect(read('README.md')).toContain('unlinked people and separate branches')
  expect(read('README.md')).not.toContain('requires one connected family')
})

test('EXIF output creates private copies and replaces previously permissive files', () => {
  const path = file('copies/plate.png')
  for (const existing of [false, true]) {
    if (existing) chmodSync(path, 0o644)
    const result = Bun.spawnSync([process.execPath, join(root, 'gates/exif-strip.mjs'),
      join(root, 'examples/demo-family/manifest.png'), path])
    expect(result.exitCode).toBe(0)
    expect(mode('copies')).toBe(0o700)
    expect(mode('copies/plate.png')).toBe(0o600)
  }
})

test('the shared board uses WAL and private permissions even on an existing database', () => {
  chmodSync(dir, 0o755)
  writeFileSync(file('board.sqlite'), '', { mode: 0o644 })
  board(dir, ['list'])
  expect(mode('.')).toBe(0o700)
  expect(mode('board.sqlite')).toBe(0o600)
  const db = new Database(file('board.sqlite'))
  try {
    expect(db.query('PRAGMA journal_mode').get().journal_mode).toBe('wal')
  } finally {
    db.close()
  }
})

test('task CLI releases to open, rejects competing owners and sends messages to each channel', () => {
  const cli = (...args) => {
    const run = Bun.spawnSync([process.execPath, join(root, 'swarm/tk.mjs'), ...args], {
      cwd: dir, env: { SWARM_DIR: dir }
    })
    expect(run.exitCode).toBe(0)
    return JSON.parse(run.stdout)
  }
  const task = cli('create', 'Read frame 18')
  const id = String(task.id)
  expect(cli('claim', id, 'alpha').owner).toBe('alpha')
  expect(() => board(dir, ['claim', id, 'beta'])).toThrow()
  expect(() => board(dir, ['release', id, 'beta'])).toThrow()
  expect(cli('release', id, 'alpha')).toEqual(task)
  expect(cli('claim', id, 'beta').state).toBe('claimed')
  expect(cli('done', id, 'beta').state).toBe('done')
  for (const channel of ['#needs-blind-read', '#dead-ends', '#breakthroughs']) {
    board(dir, ['post', channel, 'beta', 'Frame 18'])
    expect(board(dir, ['inbox', channel])[0].body).toBe('Frame 18')
  }
  expect(cli('inbox')).toHaveLength(3)
})

test('manifest binds all waves, detects tampering, broken links, duplicates and traversal', () => {
  for (const name of ['one', 'two']) mkdirSync(file(name))
  writeFileSync(file('one/log.md'), '[scan](../two/frame%201.txt#mark)')
  writeFileSync(file('two/frame 1.txt'), 'abc')
  chmodSync(dir, 0o755)
  writeFileSync(file('manifest.json'), '', { mode: 0o644 })
  const manifest = verifyWave(dir, true)
  expect(mode('.')).toBe(0o700)
  expect(mode('manifest.json')).toBe(0o600)
  expect(manifest[1].sha256).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad')
  expect(verifyWave(dir)).toEqual(manifest)
  writeFileSync(file('one/duplicate'), 'abc')
  expect(() => verifyWave(dir, true)).toThrow(/Duplicate/)
  rmSync(file('one/duplicate'))
  writeFileSync(file('two/frame 1.txt'), 'changed')
  expect(() => verifyWave(dir)).toThrow(/changed/)
  for (const ref of ['missing.jpg', '../../README.md']) {
    writeFileSync(file('one/log.md'), `<img src="${ref}">`)
    expect(() => verifyWave(dir, true)).toThrow(/link/)
  }
})

test('vault extracts explicit front matter and never publishes the notebook body', () => {
  writeFileSync(file('a.md'), '---\ntype: person\nname: Ari\nliving: false\nborn: 1820\ndied: 1890\n---\nUnreviewed story')
  writeFileSync(file('b.md'), '---\nname: Bo\nparents: [a]\n---\n')
  const archive = fromVault(dir)
  expect(archive.people[0].died).toBe(1890)
  expect(archive.people[1].living).toBe(true)
  expect(archive.people[1].parents).toEqual(['a'])
  expect(JSON.stringify(archive)).not.toContain('Unreviewed')
})

test('vault never reads a body heading as a name and rejects duplicate keys and nondecimal years', () => {
  const load = fields => {
    writeFileSync(file('a.md'), `---\ntype: person\nliving: false\n${fields}\n---\n# Private heading\nPrivate body`)
    return fromVault(dir)
  }
  expect(load('born: 0099').people[0]).toMatchObject({ name: 'Unknown', born: 99 })
  for (const fields of ['living: true', 'name: One\nname: Two', 'born: 1e3', 'died: +2014', 'born: 0x10', 'born: 1.0']) {
    expect(() => load(fields)).toThrow()
  }
})

test('all three themes build offline outputs and a US Letter book with both voices', async () => {
  for (const theme of themes) {
    const voice = theme === 'nordic-clay' ? 'personal' : 'chronicle'
    await build(options(['--out', dir, '--theme', theme, '--voice', voice]))
    for (const path of ['book.html', 'atlas.html', 'index.html']) {
      const html = text(path)
      expect(html).toContain(`<html lang="en" data-theme="${theme}">`)
      expect(html).not.toMatch(/Demo (Finch|Lark)|src="https?:/)
    }
    expect(text('book.html')).toContain(voice === 'personal' ? 'I found the' : 'Eva kept')
    expect(auditHTML(text('book.html'))).toBe(14)
    expect(text('book.html')).toContain('A trunk at the landing')
    expect(text('book.html')).toContain('<a href="#p12">Hugo Álvarez</a>')
    expect(text('book.html')).toContain('class="entry" id="p12"')
    expect(text('book.html')).toContain('text-anchor="middle">3</text>')
    expect(() => auditHTML(text('book.html').replace('size: letter', 'size: a4'))).toThrow()
    expect(() => auditHTML(text('book.html').replace('Eva Álvarez', 'A'.repeat(2100)))).toThrow()
    expect(text('atlas.html')).toContain('World_Street_Map/MapServer/tile/')
    expect(text('atlas.html')).toContain('<polyline')
    expect(text('index.html')).toContain('data:image/png')
    expect(text('index.html')).not.toContain('"living":true')
    expect(text('index.html')).not.toContain('I found the boathouse')
    expect(text('viewer.js')).toContain('shortestPath')
    expect(text('viewer.js')).toContain("fetch('/upload'")
    expect(readFileSync(join(root, 'site/viewer.js'), 'utf8')).not.toContain("fetch('/upload'")
    expect(text('_worker.js')).toContain('QUARANTINE')
    expect(text('family.ged')).toContain('0 TRLR')
  }
})

test('vendor license years and image encodings do not mask genuine narrative or JSON leaks', async () => {
  const input = file('archive.json')
  const source = structuredClone(demo)
  source.people.at(-1).born = 2010
  source.people.at(-2).born = 2023
  source.plates = []
  source.chapters = []
  writeFileSync(input, JSON.stringify(source))
  await build(options(['--input', input, '--out', file('site')]))
  expect(text('site/globe.js')).toContain('2010')
  expect(text('site/globe.js')).toContain('2023')
  const html = text('site/index.html')
  const data = html.match(/id="archive">([\s\S]+?)<\/script>/)[1]
  expect(() => checkHTML(html, source, data)).not.toThrow()
  expect(() => checkHTML('<img src="data:image/png\x3bbase64,2023">', source)).not.toThrow()
  for (const change of [
    html.replace('id="archive"', 'id="wrong"'), html.replace('application/json', 'text/plain'),
    html.replace(data, '{'), html.replace(data, '{}'), html.replace(data, String.raw`{"name":"Demo \u0046inch"}`),
    html + '<p>&#x32\x3b023</p>', html + '<p>&#68\x3bemo&nbsp\x3bFinch</p>'
  ]) expect(() => checkHTML(change, source, data)).toThrow()
})

test('standalone book and atlas builds use private modes and drop only stale book PDFs', async () => {
  const config = options(['--out', dir])
  chmodSync(dir, 0o755)
  writeFileSync(file('book.pdf'), 'old')
  await buildAtlas(config)
  expect(mode('.')).toBe(0o700)
  expect(text('book.pdf')).toBe('old')
  chmodSync(dir, 0o755)
  await buildBook(config)
  expect(mode('.')).toBe(0o700)
  expect(existsSync(file('book.pdf'))).toBe(false)
  for (const path of ['atlas.html', 'atlas.js', 'book.html']) expect(mode(path)).toBe(0o600)
})

test('a failed second atlas write leaves both live files intact', async () => {
  for (const name of ['atlas.html', 'atlas.js']) writeFileSync(file(name), 'previous')
  const write = Bun.write
  const stub = spyOn(Bun, 'write').mockImplementation((path, content) => {
    if (path.endsWith('atlas.js')) throw new Error('simulated write failure')
    return write(path, content)
  })
  try {
    await expect(buildAtlas(options(['--out', dir]))).rejects.toThrow('simulated write failure')
  } finally {
    stub.mockRestore()
  }
  for (const name of ['atlas.html', 'atlas.js']) expect(text(name)).toBe('previous')
})

test('Chromium resolves a PATH name, isolates each profile and leaves live book files untouched on failed audits', () => {
  mkdirSync(file('edition'))
  for (const name of ['book.html', 'book.pdf']) writeFileSync(file(`edition/${name}`), 'previous')
  writeFileSync(file('fake-chrome'), `#!${process.execPath}
import { appendFileSync, existsSync, writeFileSync } from 'node:fs'
const profile = Bun.argv.find(arg => arg.startsWith('--user-data-dir='))?.split('=')[1]
if (!profile || !existsSync(profile)) process.exit(2)
appendFileSync('profiles', profile + '\\n')
if (process.env.FAIL_LAYOUT) process.exit(1)
const path = Bun.argv.find(arg => arg.startsWith('--print-to-pdf='))?.split('=')[1]
if (path) writeFileSync(path, 'invalid PDF')
else console.log('data-checked="14"')
`, { mode: 0o700 })
  for (const layout of [true, false]) {
    const result = Bun.spawnSync([process.execPath, join(root, 'book/build.mjs'), '--out', 'edition', '--pdf'], {
      cwd: dir, env: { PATH: dir, CHROME_BIN: 'fake-chrome', FAIL_LAYOUT: layout ? 'yes' : '' }
    })
    expect(result.exitCode).not.toBe(0)
    expect(result.stderr.toString()).toContain(layout ? 'Chromium could not complete' : 'Unexpected PDF page count')
    expect(text('edition/book.html')).toBe('previous')
    expect(text('edition/book.pdf')).toBe('previous')
    expect(readdirSync(dir).filter(name => name.startsWith('.checks-build-'))).toBeEmpty()
  }
  const profiles = text('profiles').trim().split('\n')
  expect(new Set(profiles).size).toBe(3)
  for (const path of profiles) {
    expect(path).toContain('heirloom-print-')
    expect(existsSync(path)).toBe(false)
  }
})

test('PDF audit requires embedded fonts, correct literal or wide title and no identifying metadata', () => {
  const pdf = '%PDF-1.7\n/Type /Page /MediaBox [0 0 612 792]\n/Type /FontDescriptor /FontFile2 7 0 R\n/Title (A \\(story\\))\n%%EOF\n'
  const audit = text => auditPDF(text, 1, 'A (story)')
  expect(() => audit(pdf)).not.toThrow()
  expect(() => auditPDF(pdf.replace('(A \\(story\\))', '<FEFF00C1>'), 1, 'Á')).not.toThrow()
  for (const bad of ['/Author', '/Subject', '/Keywords', '/Metadata', '/JavaScript', '/EmbeddedFile', 'file://', '/Subtype /Type3', '/Type /FontDescriptor']) {
    expect(() => audit(pdf.replace('%%EOF', `${bad}\n%%EOF`))).toThrow()
  }
  for (const field of ['FontFile2', 'Title', 'story', '%%EOF', '612 792']) expect(() => audit(pdf.replace(field, 'bad'))).toThrow()
})

test('reviewed text cannot close the JSON script, unreviewed photos are never loaded', async () => {
  const input = file('archive.json')
  const source = structuredClone(demo)
  source.title = '</script><script>danger()</script>'
  source.plates = [{ file: 'missing.png', approved: false, caption: 'Not approved' }]
  source.chapters = []
  writeFileSync(input, JSON.stringify(source))
  await build(options(['--input', input, '--out', file('site')]))
  expect(text('site/index.html')).not.toContain('<script>danger()')
  expect(text('site/book.html')).not.toContain('<script>danger()')
  expect(text('site/index.html')).not.toContain('Not approved')
  source.plates[0].file = '../anything.png'
  writeFileSync(input, JSON.stringify(source))
  await expect(build(options(['--input', input, '--out', file('site')]))).rejects.toThrow()
})
