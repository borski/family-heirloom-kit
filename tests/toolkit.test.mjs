import { afterEach, beforeEach, expect, spyOn, test } from 'bun:test'
import { Database } from 'bun:sqlite'
import { createHash } from 'node:crypto'
import fs, { chmodSync, existsSync, linkSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, symlinkSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { css, load, options, read, render, root, script, themes } from '../lib/archive.mjs'
import { stageBuild } from '../lib/output.mjs'
import { build } from '../site/build.mjs'
import { auditHTML, chrome, measured } from '../book/audit.mjs'
import { auditPDF, buildBook } from '../book/build.mjs'
import { buildAtlas } from '../atlas/build.mjs'
import { assertCleanZeroLeak, atlasProjection, checkHTML, redact } from '../gates/redact.mjs'
import { fromVault } from '../importers/from-vault.mjs'
import { verifyWave } from '../swarm/verify-wave.mjs'
import { board } from '../swarm/tk.mjs'
import demo from '../examples/demo-family/archive.json'
import digests from '../lib/vendor.json'

let dir
beforeEach(() => { dir = mkdtempSync(join(root, '.checks-test-')) })
afterEach(() => rmSync(dir, { recursive: true, force: true }))
const file = path => join(dir, path)
const text = path => readFileSync(file(path), 'utf8')
const mode = path => statSync(file(path)).mode & 0o777

test('the package, CLI and showcase advertise one version and document unlinked GEDCOM exports', () => {
  const read = name => readFileSync(join(root, name), 'utf8')
  const { version } = JSON.parse(read('package.json'))
  expect(version).toMatch(/^\d+\.\d+\.\d+$/)
  expect(read('cmd/heirloom/main.go')).toContain(`heirloom v${version}`)
  for (const page of ['index', 'attribution']) expect(read(`docs-site/${page}.html`)).toContain(`Family Heirloom Kit · ${version}`)
  expect(read('README.md')).toContain('unlinked people and separate branches')
  expect(read('README.md')).not.toContain('requires one connected family')
  expect(read('README.md')).toContain('heirloom eject worker')
  expect(read('README.md')).toContain('Unix advisory locking')
  expect(read('README.md')).not.toContain('DragonFly')
  expect(read('README.md')).toContain('`amd64` and `arm64` on macOS, Linux,\nFreeBSD and OpenBSD')
  expect(read('README.md')).toContain('On illumos and NetBSD, use `amd64`')
  expect(read('README.md')).toContain('`bun run verify` runs `bun test`')
  expect(read('README.md')).toContain('Run `heirloom verify` in your private project')
  expect(read('README.md')).toContain('umask 077\nmkdir -p private\nbun importers/from-gedcom.mjs')
  expect(read('README.md')).toContain('--input archive.json --out dist')
  expect(read('README.md')).toContain('swarm/verify-wave.mjs case --write')
  expect(read('README.md')).not.toMatch(/private\/(?:edition|evidence)/)
  expect(read('docs/ARCHIVE-PLAYBOOK.md')).toContain('../README.md#work-together')
  for (const name of ['README.md', 'project/README.md']) expect(read(name)).toContain('\n## Work together\n')
})

test('CI runs the browser and parity checks and neither workflow persists checkout credentials', () => {
  const steps = name => Object.values(Bun.YAML.parse(read(`.github/workflows/${name}.yml`)).jobs).flatMap(job => job.steps)
  for (const name of ['ci', 'pages']) {
    const checkout = steps(name).filter(step => step.uses?.startsWith('actions/checkout@'))
    expect(checkout).not.toBeEmpty()
    for (const step of checkout) expect(step.with['persist-credentials']).toBe(false)
  }
  const runs = steps('ci').map(step => step.run).filter(Boolean)
  const discover = runs.findIndex(cmd => cmd.includes('CHROME_BIN=') && cmd.includes('GITHUB_ENV'))
  expect(discover).toBeGreaterThanOrEqual(0)
  expect(runs[discover]).toContain('command -v google-chrome')
  expect(runs[discover]).toContain('command -v chromium')
  expect(runs.indexOf('bun run build && bun run verify:browser && make parity')).toBeGreaterThan(discover)
})

test('all raw archive entry points reject duplicate keys before a last value can grant consent', () => {
  const input = file('archive.json')
  writeFileSync(input, '{"title":"House","people":[{"id":"a","name":"Sample","living":true,"living":false}]}')
  expect(() => load({ input })).toThrow('Duplicate JSON object key')
  for (const gate of ['redact', 'gedcom']) {
    const result = Bun.spawnSync([process.execPath, join(root, `gates/${gate}.mjs`), input])
    expect(result.exitCode).not.toBe(0)
    expect(result.stdout).toBeEmpty()
    expect(result.stderr.toString()).toContain('Duplicate JSON object key')
  }
})

test('archive entry points reject NULs without printing a partial edition', () => {
  const input = file('archive.json')
  writeFileSync(input, String.raw`{"title":"House","people":[{"id":"a","name":"Sam\u0000ple","living":false}]}`)
  expect(() => load({ input })).toThrow('NUL in JSON string')
  for (const gate of ['redact', 'gedcom']) {
    const result = Bun.spawnSync([process.execPath, join(root, `gates/${gate}.mjs`), input])
    expect(result.exitCode).not.toBe(0)
    expect(result.stdout).toBeEmpty()
    expect(result.stderr.toString()).toContain('NUL in JSON string')
  }
})

test('archive, plates and templates must be regular files inside the project', () => {
  const project = file('project')
  mkdirSync(project)
  const input = join(project, 'archive.json')
  const plate = join(project, 'sample.jpg')
  const save = () => writeFileSync(input, JSON.stringify({ title: 'Example', people: [{ id: 'a', name: 'Public', living: false }],
    plates: [{ file: 'sample.jpg', caption: 'Photo', approved: true }] }))
  symlinkSync(join(root, 'examples/demo-family/archive.json'), input)
  expect(() => load({ input })).toThrow(/regular/)
  rmSync(input)
  save()
  symlinkSync(join(root, 'examples/demo-family/portrait-a.jpg'), plate)
  expect(() => load({ input })).toThrow(/regular/)
  rmSync(plate)
  mkdirSync(plate)
  expect(() => load({ input })).toThrow(/regular/)
  mkdirSync(join(project, 'templates'))
  writeFileSync(file('outside.html'), 'Outside')
  symlinkSync(file('outside.html'), join(project, 'templates', 'override.html'))
  symlinkSync(dir, join(project, 'templates', 'escaped'))
  symlinkSync('/dev/null', join(project, 'device'))
  const cwd = process.cwd()
  try {
    process.chdir(project)
    for (const path of ['override.html', 'escaped/outside.html', 'device', '../outside.html', 'sample.jpg']) {
      expect(() => read(path)).toThrow()
    }
    expect(read('site/index.html')).toContain('id="archive"')
    expect(() => load({ input: 'templates/escaped/outside.html' })).toThrow(/regular/)
    expect(() => load({ input: '/dev/null' })).toThrow()
  } finally {
    process.chdir(cwd)
  }
})

test('lifespan bars and rules have one base color per element', () => {
  const css = read('site/viewer.css')
  expect(css.match(/\.horizon rect \{[^}]+\}/g)).toEqual(['.horizon rect { fill: var(--cloth) }'])
  expect(css.match(/\.horizon line \{[^}]+\}/g)).toEqual(['.horizon line { stroke: var(--brass) }'])
  expect(css).toContain('.horizon:nth-child(even) rect { fill: var(--accent) }')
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

test('board tolerates disappearing sidecars, not a missing main file', () => {
  const paths = ['-wal', '-shm'].map(suffix => file('board.sqlite' + suffix))
  for (const path of paths) writeFileSync(path, '')
  let vanish = paths
  const chmod = fs.chmodSync
  const spy = spyOn(fs, 'chmodSync').mockImplementation((path, mode) => {
    if (vanish.includes(path)) {
      vanish = vanish.filter(p => p !== path)
      rmSync(path)
    }
    return chmod(path, mode)
  })
  try {
    expect(board(dir, ['list'])).toBeEmpty()
    expect(vanish).toBeEmpty()
    vanish = [file('board.sqlite')]
    expect(() => board(dir, ['list'])).toThrow(/ENOENT/)
  } finally {
    spy.mockRestore()
  }
})

test('board retries only busy setup and stops at the deadline', () => {
  const query = Database.prototype.query
  let attempts = 0
  const busy = Object.assign(new Error('Database busy'), { code: 'SQLITE_BUSY' })
  const stub = spyOn(Database.prototype, 'query').mockImplementation(function (sql) {
    if (sql.startsWith('PRAGMA journal_mode') && ++attempts <= 2) throw busy
    return query.call(this, sql)
  })
  const now = spyOn(performance, 'now')
  try {
    expect(board(dir, ['create', 'Only once']).id).toBe(1)
    expect(attempts).toBe(3)
    attempts = 0
    now.mockReturnValueOnce(0).mockReturnValueOnce(20001)
    expect(() => board(dir, ['list'])).toThrow('Database busy')
    expect(attempts).toBe(1)
  } finally {
    now.mockRestore()
    stub.mockRestore()
  }
  expect(board(dir, ['list'])).toHaveLength(1)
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

test('extra positional arguments never mutate a claim, release or completion', () => {
  const task = board(dir, ['create', 'Scan'])
  const id = String(task.id)
  expect(() => board(dir, ['claim', id, 'alpha', 'extra'])).toThrow(/claim ID AGENT/)
  expect(board(dir, ['list'])).toEqual([task])
  const claimed = board(dir, ['claim', id, 'alpha'])
  for (const command of ['release', 'done']) {
    expect(() => board(dir, [command, id, 'alpha', 'extra'])).toThrow(/claim ID AGENT/)
    expect(board(dir, ['list'])).toEqual([claimed])
  }
})

test('empty evidence needs no manifest but cannot be baselined or retain a stale one', () => {
  mkdirSync(file('empty'))
  expect(verifyWave(dir)).toEqual([])
  expect(() => verifyWave(dir, true)).toThrow(/Empty evidence/)
  expect(existsSync(file('manifest.json'))).toBe(false)
  writeFileSync(file('manifest.json'), '[]\n')
  for (const write of [false, true]) expect(() => verifyWave(dir, write)).toThrow(/Empty evidence/)
  expect(text('manifest.json')).toBe('[]\n')
})

test('manifest enumeration and atomic installation share the publication lock and stage outside case', async () => {
  const evidence = file('case')
  mkdirSync(evidence)
  writeFileSync(file('case/log.md'), 'Reviewed')
  await stageBuild(file('dist'), () => {
    for (const write of [true, false]) expect(() => verifyWave(evidence, write)).toThrow(/project lock/)
  })
  const rename = fs.renameSync
  let installed = false
  const spy = spyOn(fs, 'renameSync').mockImplementation((from, to) => {
    expect(to).toBe(file('case/manifest.json'))
    expect(from.startsWith(evidence + '/')).toBe(false)
    expect(readdirSync(evidence)).toEqual(['log.md'])
    expect(() => verifyWave(evidence, true)).toThrow(/project lock/)
    installed = true
    return rename(from, to)
  })
  try {
    expect(verifyWave(evidence, true)).toHaveLength(1)
  } finally {
    spy.mockRestore()
  }
  expect(installed).toBe(true)
  expect(verifyWave(evidence)).toHaveLength(1)
  expect(mode('.heirloom.lock')).toBe(0o600)
  expect(readdirSync(dir).filter(name => name.startsWith('.checks-write-'))).toBeEmpty()
})

test('all publication transactions require reviewed evidence and preserve the last edition on drift', async () => {
  const config = options(['--input', file('archive.json'), '--out', file('dist')])
  writeFileSync(config.input, JSON.stringify({ title: 'House', people: [{ id: 'a', name: 'Public', living: false }] }))
  const evidence = file('case')
  mkdirSync(evidence)
  await build(config)
  writeFileSync(file('case/log.md'), 'Reviewed')
  for (const builder of [build, buildBook, buildAtlas]) {
    await expect(builder(config)).rejects.toThrow(/manifest/)
  }
  expect(verifyWave(evidence, true)).toHaveLength(1)
  for (const builder of [build, buildBook, buildAtlas]) await builder(config)
  const exported = file('export/dist')
  const rename = fs.renameSync
  let checked = false
  const spy = spyOn(fs, 'renameSync').mockImplementation((from, to) => {
    if (to === join(exported, 'atlas.html')) {
      expect(() => verifyWave(evidence, true)).toThrow(/project lock/)
      checked = true
    }
    return rename(from, to)
  })
  try {
    await buildAtlas({ ...config, out: exported })
  } finally {
    spy.mockRestore()
  }
  expect(checked).toBe(true)
  const live = readdirSync(config.out).map(name => [name, text(`dist/${name}`)])
  writeFileSync(config.input, text('archive.json').replace('House', 'Changed'))
  writeFileSync(file('case/log.md'), 'Unreviewed')
  for (const builder of [build, buildBook, buildAtlas]) {
    await expect(builder(config)).rejects.toThrow(/manifest changed/)
    for (const [name, content] of live) expect(text(`dist/${name}`)).toBe(content)
  }
  await expect(build({ ...config, out: exported })).rejects.toThrow(/manifest changed/)
  rmSync(evidence, { recursive: true })
  symlinkSync(file('dist'), evidence)
  for (const builder of [build, buildBook, buildAtlas]) await expect(builder(config)).rejects.toThrow(/directory/)
})

test('a separate export locks the source even before the first case directory exists', async () => {
  const config = options(['--input', file('archive.json'), '--out', file('export/dist')])
  writeFileSync(config.input, JSON.stringify({ title: 'House', people: [{ id: 'a', name: 'Public', living: false }] }))
  await stageBuild(file('dist'), async () => {
    expect(existsSync(file('case'))).toBe(false)
    for (const builder of [build, buildBook, buildAtlas]) await expect(builder(config)).rejects.toThrow(/project lock/)
    expect(existsSync(config.out)).toBe(false)
  })
  await build(config)
  expect(text('export/dist/atlas.html')).toContain('House')
})

test('project locks are ignored at every depth', () => {
  const ignore = readFileSync(join(root, '.gitignore'), 'utf8').split('\n')
  expect(ignore).toContain('.heirloom.lock')
  expect(ignore).not.toContain('/.heirloom.lock')
})

test('evidence rejects HTML base elements and checks namespaced SVG references', () => {
  writeFileSync(file('scan.pdf'), 'record')
  for (const path of ['log.html', 'log.htm', 'log.md']) {
    writeFileSync(file(path), '<!--<base>--><svg><image xlink:href="scan&#46\x3bpdf#top"/></svg>')
    expect(verifyWave(dir, true)).toHaveLength(2)
    for (const markup of ['<base>', '<BASE HREF="../">', '<base href="https://example.invalid/">',
      '<svg><image xlink:href="missing.pdf"/></svg>', '<use XLINK:HREF=../scan.pdf>']) {
      writeFileSync(file(path), markup)
      for (const write of [false, true]) expect(() => verifyWave(dir, write)).toThrow(/link/)
    }
    rmSync(file(path))
  }
})

test('evidence trims only ASCII whitespace and keeps literal legacy entity prefixes in attributes', () => {
  for (const path of ['scan.pdf', 'a&B.pdf', 'a&=B.pdf', 'a&9.pdf', 'a&.pdf']) writeFileSync(file(path), path)
  for (const attr of ['a href', 'img src', 'object data', 'video poster', 'image xlink:href']) {
    for (const good of [' \t\r\n\fscan.pdf\f \n', 'a&amp\x3bB.pdf', 'a&#38B.pdf', 'a&amp.pdf']) {
      writeFileSync(file('log.html'), `<${attr}="${good}">`)
      expect(verifyWave(dir, true)).toHaveLength(6)
    }
    for (const bad of ['\u00a0scan.pdf', 'scan.pdf\u00a0', '&nbsp\x3bscan.pdf', 'a&ampB.pdf', 'a&amp=B.pdf', 'a&amp9.pdf']) {
      writeFileSync(file('log.html'), `<${attr}="${bad}">`)
      for (const write of [false, true]) expect(() => verifyWave(dir, write)).toThrow(/link/)
    }
  }
  rmSync(file('a&B.pdf'))
  writeFileSync(file('a&ampB.pdf'), 'literal')
  writeFileSync(file('log.html'), '<a href="a&ampB.pdf"><img srcset="a&ampB.pdf 1x">')
  expect(verifyWave(dir, true)).toHaveLength(6)
})

test('evidence requires file URLs before resolving final slashes and dot segments', () => {
  writeFileSync(file('scan.pdf'), 'record')
  writeFileSync(file('log.md'), '[Scan](./scan.pdf?download#page)')
  expect(verifyWave(dir, true)).toHaveLength(2)
  for (const ref of ['[Scan](scan.pdf/.)', '[Scan](scan.pdf/)', '[Scan](scan.pdf/x/..)',
    '[Scan]: scan.pdf/%2E#page', '<a href="scan.pdf%2f?download">', '<img srcset="scan.pdf/x/.%2e 2x">']) {
    writeFileSync(file('log.md'), ref)
    for (const write of [false, true]) expect(() => verifyWave(dir, write)).toThrow(/link/)
  }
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

test('manifest checks quoted, unquoted and entity-encoded HTML links in UTF-8 path order', () => {
  writeFileSync(file('a&b.pdf'), 'record')
  writeFileSync(file('\ue000.txt'), 'first')
  writeFileSync(file('𠮷.txt'), 'second')
  writeFileSync(file('log.html'), `<a href=a&amp\x3bb.pdf>scan</a><img src='a&#38\x3bb.pdf'><a HREF="a&#x26\x3bb&#46\x3bpdf#page">page</a>`)
  expect(verifyWave(dir, true).map(row => row.path)).toEqual(['a&b.pdf', 'log.html', '\ue000.txt', '𠮷.txt'])
  for (const bad of ['<a href=missing.pdf>', '<img SRC=missing.png>', "<img src='missing.png'>",
    '<a href="missing.pdf">', '<a href=missing&#46\x3bpdf>', '<a href=&#46\x3b&#46\x3b/a&amp\x3bb.pdf>']) {
    writeFileSync(file('log.html'), bad)
    expect(() => verifyWave(dir, true)).toThrow(/link/)
  }
})

test('manifest balances Markdown destinations and checks every local srcset candidate', () => {
  for (const name of ['scan(1).jpg', 'scan((2)).jpg', 'original.jpg', 'frame 1.pdf']) writeFileSync(file(name), name)
  for (const good of ['[a](scan(1).jpg)[b](scan((2)).jpg "title")', '[x](<scan(1).jpg>)',
    '[scan]: <frame 1.pdf>', '[scan]: <frame 1.pdf#page=3> "title"', '[scan]: <scan((2)).jpg>',
    '<source SRCSET="scan(1).jpg 1x, scan((2)).jpg 2x">', '<img srcset="original.jpg, scan&#40\x3b1&#41\x3b.jpg 2x">',
    '<img srcset="data:image/png\x3bbase64,YQ== 1x, original.jpg 2x">']) {
    writeFileSync(file('log.md'), good)
    expect(verifyWave(dir, true)).toHaveLength(5)
  }
  for (const bad of ['[a](scan(1).jpg)[b](scan(1).jpg(missing))', '<source srcset="original.jpg 1x, missing.jpg 2x">',
    '[scan]: <missing 1.pdf>', '[scan]: <../frame 1.pdf>', '[scan]: <%2Fframe 1.pdf>',
    '<img srcset="missing.jpg 20w, original.jpg 40w">', '<img srcset=../outside.jpg>',
    '<img srcset="data:image/png\x3bbase64,YQ==, missing.jpg 2x">']) {
    writeFileSync(file('log.md'), bad)
    expect(() => verifyWave(dir, true)).toThrow(/link/)
  }
})

test('srcset and preload candidate tokenization distinguishes interior commas, trailing commas and descriptors', () => {
  for (const name of ['a.jpg', 'b.jpg', 'x,y.jpg', '\u00a0a.jpg']) writeFileSync(file(name), name)
  for (const prefix of ['<img srcset="', '<source SRCSET="', '<link rel="preload" as="image" IMAGESRCSET="']) {
    for (const good of ['x,y.jpg 2x', 'x,y.jpg,', ',, \ta.jpg,,, \fb.jpg 2x', 'a.jpg (foo, bar), b.jpg 2x',
      'a.jpg 1x,b.jpg 2x', 'data:image/png\x3bbase64,YQ==, b.jpg 2x', '\u00a0a.jpg 1x']) {
      writeFileSync(file('log.html'), `${prefix}${good}">`)
      expect(verifyWave(dir, true)).toHaveLength(5)
    }
    for (const bad of ['a.jpg,b.jpg 2x', 'a.jpg,b.jpg', 'a.jpg, missing.jpg', 'a.jpg (x,y),missing.jpg 2x',
      'missing.jpg,', 'a.jpg,,, ../b.jpg', 'a.jpg&#44\x3bb.jpg 2x', 'a.jpg\u00a02x']) {
      writeFileSync(file('log.html'), `${prefix}${bad}">`)
      expect(() => verifyWave(dir, true)).toThrow(/link/)
    }
  }
})

test('CR-only Markdown checks references but hashes the original bytes', () => {
  writeFileSync(file('scan.pdf'), 'record')
  const raw = 'See [scan].\r[scan]: scan.pdf\r'
  writeFileSync(file('log.md'), raw)
  const [row] = verifyWave(dir, true)
  expect(row).toEqual({ path: 'log.md', sha256: createHash('sha256').update(raw).digest('hex'), bytes: raw.length })
  for (const bad of ['See [scan].\r[scan]: missing.pdf\r', 'See [scan].\r> [scan]:\r> missing.pdf\r']) {
    writeFileSync(file('log.md'), bad)
    for (const write of [true, false]) expect(() => verifyWave(dir, write)).toThrow(/link/)
  }
})

test('nested Markdown quotes and lists cannot hide evidence definitions', () => {
  writeFileSync(file('scan.pdf'), 'record')
  for (const prefix of ['> ', '\t>> ', ' > > ', '- ', '* ', '+\t', '1. ', '12) ', '> - > 2. ']) {
    for (const separator of [' ', `\r\n${prefix}  `]) {
      const text = `See [scan].\r\n${prefix}[scan]:${separator}`
      writeFileSync(file('log.md'), text + '<scan.pdf>')
      expect(verifyWave(dir, true)).toHaveLength(2)
      writeFileSync(file('log.md'), text + 'missing.pdf')
      expect(() => verifyWave(dir, true)).toThrow(/link/)
    }
  }
})

test('escaped Markdown labels, object data and video posters bind local evidence', () => {
  writeFileSync(file('scan.pdf'), 'record')
  for (const ref of [String.raw`[frame\]1]: scan.pdf`, String.raw`> - [frame\]2]: <scan.pdf>`,
    '<object data=scan.pdf></object>', `<OBJECT title=">" DATA='scan.pdf'>`, '<video poster="scan.pdf"></video>',
    '<svg><script/></svg><object data="scan.pdf"></object>']) {
    const log = file(ref.startsWith('<') ? 'log.html' : 'log.md')
    writeFileSync(log, ref)
    expect(verifyWave(dir, true)).toHaveLength(2)
    writeFileSync(log, ref.replace('scan.pdf', 'missing.pdf'))
    expect(() => verifyWave(dir, true)).toThrow(/link/)
    rmSync(log)
  }
  writeFileSync(file('log.html'), '<div data="draft"></div><object data="scan&#46\x3bpdf"></object>')
  expect(verifyWave(dir, true)).toHaveLength(2)
})

test('manifest rejects special entries instead of silently skipping them', () => {
  writeFileSync(file('record.txt'), 'regular')
  expect(Bun.spawnSync(['mkfifo', file('pipe')]).exitCode).toBe(0)
  for (const write of [false, true]) expect(() => verifyWave(dir, write)).toThrow(/regular evidence file/)
})

test('manifest case collisions cannot overwrite evidence', () => {
  mkdirSync(file('wave'))
  for (const name of ['Manifest.json', 'MANIFEST.JSON', 'wave/MaNiFeSt.JsOn']) {
    writeFileSync(file(name), 'evidence')
    for (const write of [true, false]) {
      expect(() => verifyWave(dir, write)).toThrow(/conflicts/)
      expect(text(name)).toBe('evidence')
    }
    rmSync(file(name))
  }
})

test('GEDCOM CLI rejects invalid UTF-8 instead of importing a replacement character', () => {
  const run = bytes => {
    writeFileSync(file('input.ged'), Buffer.concat([Buffer.from('0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @A@ INDI\n1 NAME '),
      bytes, Buffer.from('\n1 DEAT Y\n0 TRLR\n')]))
    return Bun.spawnSync([process.execPath, join(root, 'importers/from-gedcom.mjs'), file('input.ged')])
  }
  expect(JSON.parse(run(Buffer.from('Álvarez')).stdout).people[0].name).toBe('Álvarez')
  const invalid = run(Buffer.from([0xff]))
  expect(invalid.exitCode).not.toBe(0)
  expect(invalid.stdout).toBeEmpty()
})

test('vault CLI rejects invalid UTF-8 anywhere in a note without emitting a partial draft', () => {
  writeFileSync(file('a.md'), '---\nname: Álvarez\n---\n')
  for (const [prefix, byte, suffix] of [['---\nname: A', 0xff, '\n---\n'], ['---\nname: Bo\n---\n', 0xc3, ''], ['No front matter', 0x80, '']]) {
    writeFileSync(file('b.md'), Buffer.concat([Buffer.from(prefix), Buffer.of(byte), Buffer.from(suffix)]))
    expect(() => fromVault(dir)).toThrow()
    const result = Bun.spawnSync([process.execPath, join(root, 'importers/from-vault.mjs'), dir])
    expect(result.exitCode).not.toBe(0)
    expect(result.stdout).toBeEmpty()
  }
})

test('both importers write JSON only and restrict redirected draft permissions', () => {
  writeFileSync(file('source.ged'), '0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @A@ INDI\n1 NAME Sample\n1 DEAT Y\n0 TRLR\n')
  writeFileSync(file('a.md'), '---\nname: Sample\nliving: false\n---\n')
  for (const [kind, input] of [['gedcom', file('source.ged')], ['vault', dir]]) {
    const args = [process.execPath, join(root, `importers/from-${kind}.mjs`), input]
    const piped = Bun.spawnSync(args)
    expect(piped.exitCode).toBe(0)
    expect(piped.stderr).toBeEmpty()
    expect(JSON.parse(piped.stdout).people[0].name).toBe('Sample')
    const fd = fs.openSync(file('draft.json'), 'w', 0o644)
    try {
      fs.fchmodSync(fd, 0o644)
      const result = Bun.spawnSync(args, { stdout: fd })
      expect(result.exitCode).toBe(0)
      expect(result.stderr).toBeEmpty()
    } finally {
      fs.closeSync(fd)
    }
    expect(mode('draft.json')).toBe(0o600)
    expect(text('draft.json')).toBe(piped.stdout.toString())
  }
})

test('vault preserves private aliases behind a UTF-8 BOM and uses lexical filename order', () => {
  writeFileSync(file('Z.md'), `\ufeff---\r\nname: Person\r\naliases: [Blue Finch, "Bird, Sea", 'Old Nick']\r\n---\r\n`)
  writeFileSync(file('a.md'), '---\nname: Public\nliving: false\nbio: Blue Finch and Bird, Sea met Old Nick\n---\n')
  const source = fromVault(dir)
  expect(source.people.map(p => p.id)).toEqual(['Z', 'a'])
  expect(source.people[0].aliases).toEqual(['Blue Finch', 'Bird, Sea', 'Old Nick'])
  expect(redact(source).people[1].bio).toBe('[private] and [private] met [private]')
})

test('vault extracts explicit front matter and never publishes the notebook body', () => {
  writeFileSync(file('a.md'), '---\ntype: person\nname: Ari\nliving: false\nborn: 1820\ndied: 1890\n---\nUnreviewed story')
  writeFileSync(file('b.md'), '---\nname: Bo\nparents: [a]\n---\n')
  for (const type of ['place', '"source"', '']) {
    writeFileSync(file(`other${type.length}.md`), `---\ntype: ${type}\nname: Unreviewed\nliving: false\n---\n`)
  }
  const archive = fromVault(dir)
  expect(archive.people).toHaveLength(2)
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
  for (const fields of ['living: true', 'name: One\nname: Two', 'born: 1e3', 'died: +2014', 'born: 0x10', 'born: 1.0', 'aliases: ["Broken, Name]']) {
    expect(() => load(fields)).toThrow()
  }
})

test('template comments disappear without changing script, style or quoted attribute bytes', async () => {
  const path = 'templates/site/index.html'
  mkdirSync(file('templates/site'), { recursive: true })
  const stock = read('site/index.html')
  const input = file('archive.json')
  writeFileSync(input, JSON.stringify({ title: 'House', people: [{ id: 'a', name: 'Public', living: false }] }))
  const config = options(['--input', input, '--out', file('dist')])
  await build(config)
  const original = text('dist/index.html')
  const cwd = process.cwd()
  try {
    process.chdir(dir)
    writeFileSync(path, stock.replace('<body>', '<!-- first --><!-- second --><body>'))
    await build(config)
    expect(text('dist/index.html')).toBe(original)
    const literals = `<script>"<!-- script -->"</script><style>/* <!-- style --> */</style><p title="<!-- note -->">`
    writeFileSync(path, `<!-- first\nnote -->${literals}{{.Title}}<!-- last --></p>`)
    expect(render('site/index.html', { Title: 'House' })).toBe(`${literals}House</p>`)
  } finally {
    process.chdir(cwd)
  }
})

test('all three themes build offline outputs and a US Letter book with both voices', async () => {
  const { plates } = load(options([])).archive
  for (const theme of themes) {
    const voice = theme === 'nordic-clay' ? 'personal' : 'chronicle'
    await build(options(['--out', dir, '--theme', theme, '--voice', voice]))
    expect(mode('.heirloom-build.json')).toBe(0o600)
    const hash = path => createHash('sha256').update(readFileSync(path)).digest('hex')
    expect(JSON.parse(text('.heirloom-build.json'))).toEqual({
      'archive.json': hash(join(root, 'examples/demo-family/archive.json')), 'book.html': hash(file('book.html')), theme, voice
    })
    for (const path of ['book.html', 'atlas.html', 'index.html']) {
      const html = text(path)
      expect(html).toContain(`<html lang="en" data-theme="${theme}">`)
      expect(html).not.toMatch(/Demo (Finch|Lark)|src="https?:/)
    }
    expect(text('book.html')).toContain(voice === 'personal' ? 'I found the' : 'Eva kept')
    expect(auditHTML(text('book.html'), plates)).toBe(14)
    expect(text('book.html')).toContain('A trunk at the landing')
    expect(text('book.html')).toContain('<a href="#p12">Hugo Álvarez</a>')
    expect(text('book.html')).toContain('class="entry" id="p12"')
    expect(text('book.html')).toContain('text-anchor="middle">3</text>')
    expect(() => auditHTML(text('book.html').replace('size: letter', 'size: a4'), plates)).toThrow(/geometry/)
    expect(() => auditHTML(text('book.html').replace('Eva Álvarez', 'A'.repeat(2100)), plates)).toThrow(/budget/)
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
  expect(() => checkHTML('<img src="data:image/png\x3bbase64,2023">', source)).toThrow(/Unapproved inline image/)
  for (const change of [
    html.replace('id="archive"', 'id="wrong"'), html.replace('application/json', 'text/plain'),
    html.replace(data, '{'), html.replace(data, '{}'), html.replace(data, String.raw`{"name":"Demo \u0046inch"}`),
    html + '<p>&#x32\x3b023</p>', html + '<p>&#68\x3bemo&nbsp\x3bFinch</p>'
  ]) expect(() => checkHTML(change, source, data)).toThrow()
})

test('checkout edits cannot become their own vendor digest or skip first-party script checks', async () => {
  const source = { people: [], privateTerms: ['Private fixture'] }
  const vendor = ['site/vendor/three.min.js', 'site/vendor/three.LICENSE', 'site/vendor/land.js']
  const firstParty = ['site/intake.js', 'site/viewer.js', 'site/globe.js', 'site/worker/_worker.js', 'atlas/atlas.js', 'book/measure.js']
  for (const path of vendor) expect(script(source, path)).toBe(read(path))
  for (const name of ['lib', 'gates', 'site/vendor', 'site/worker', 'atlas', 'book']) mkdirSync(file(name), { recursive: true })
  for (const path of ['archive.schema.json', 'lib/vendor.json', 'lib/archive.mjs', 'lib/output.mjs', 'gates/redact.mjs', 'gates/exif-strip.mjs']) {
    fs.copyFileSync(join(root, path), file(path))
  }
  for (const path of [...vendor, ...firstParty]) writeFileSync(file(path), read(path) + '\n// Private fixture')
  const checkout = await import(file('lib/archive.mjs'))
  const cwd = process.cwd()
  try {
    process.chdir(dir)
    for (const path of vendor) expect(() => { checkout.script(source, path) }).toThrow(/vendor digest/)
    for (const path of firstParty) expect(() => { checkout.script(source, path) }).toThrow(/Private text/)
  } finally {
    process.chdir(cwd)
  }
})

test('reviewed digests bind exact stock template and script bytes and complete layout styles', () => {
  const styles = {
    site: css('site/viewer.css'), atlas: css('atlas/atlas.css'), book: css('book/print.css'),
    dossier: css('book/print.css') + read('dossier/print.css') + '\n'
  }
  for (const [key, digest] of Object.entries(digests)) {
    const bytes = key.startsWith('style:') ? styles[key.slice(6)] : readFileSync(join(root, key))
    expect(createHash('sha256').update(bytes).digest('hex')).toBe(digest)
  }
})

test('reviewed scripts and styles support common private names but a one-byte edit restores the full scan', async () => {
  const source = { title: 'House', people: [{ id: 'a', name: 'First', living: false },
    ...['Mary', 'Mark', 'Max', 'Li', 'Lang'].map((name, i) => ({ id: `h${i}`, name, living: true }))],
    places: [{ name: 'Pier', lat: 1, lon: 2, approved: true }] }
  writeFileSync(file('archive.json'), JSON.stringify(source))
  await build(options(['--input', file('archive.json'), '--out', file('site')]))
  expect(text('site/atlas.html')).toContain('<li data-lat="1"')
  const paths = ['site/intake.js', 'site/viewer.js', 'site/globe.js', 'site/worker/_worker.js', 'atlas/atlas.js']
  const stock = paths.map(path => [path, read(path)])
  const cwd = process.cwd()
  try {
    process.chdir(dir)
    for (const [path, contents] of stock) {
      const override = join('templates', path)
      mkdirSync(join(override, '..'), { recursive: true })
      writeFileSync(override, contents)
      expect(script(source, path)).toBe(contents)
      writeFileSync(override, contents + '\n')
      expect(() => script(source, path)).toThrow(/Private text/)
    }
  } finally {
    process.chdir(cwd)
  }
  const atlas = text('site/atlas.html')
  for (const html of [atlas.replace('</style>', '\n</style>'), '<li>Li</li>', '<li title="Li">Item</li>',
    '<script>const text = "Li"</script>', '<!-- Li -->']) {
    expect(() => checkHTML(html, source)).toThrow(/Private text/)
  }
})

test('stock atlas literals never exempt substituted values or edited templates from privacy checks', async () => {
  for (const path of ['atlas/atlas.html', 'atlas/stop.html']) {
    const template = read(path)
    const slots = /\{\{\.\w+\}\}/g
    expect(atlasProjection(path, template).match(slots)).toEqual(template.match(slots))
    expect(atlasProjection(path, template + '\n')).toBe(template + '\n')
  }
  const source = { title: 'Liʼs notebook by Ines Alvarez', people: [{ id: 'a', name: 'First', living: false },
    ...['Li', 'Inés Álvarez', 'Hong', 'Kong', 'Field', 'Day', 'Rita', 'Garmin'].map((name, i) => ({ id: `p${i}`, name, living: true }))],
    places: [{ name: 'China (Hong Kong)', note: 'Field notes', region: 'Driving day', day: 2, lat: 1, lon: 2, approved: true }] }
  const config = options(['--input', file('archive.json'), '--out', file('dist')])
  writeFileSync(config.input, JSON.stringify(source))
  await build(config)
  const html = text('dist/atlas.html')
  for (const item of ['[private]ʼs notebook by [private]', 'China ([private] [private])', '[private] notes',
    'Driving [private]', 'Day 2', 'Field notes', 'China (Hong Kong)', 'Driving day', 'A field atlas', 'Heritage road trip']) {
    expect(html).toContain(item)
  }
  for (const [field, value] of [['name', 'China (Hong Kong)'], ['note', 'Field notes'], ['region', 'Driving day'],
    ['note', 'Heritage road trip'], ['note', 'Garmin']]) {
    const loaded = load(config)
    loaded.archive.places[0][field] = value
    await expect(buildAtlas(config, loaded)).rejects.toThrow(/Private text/)
  }
  const cwd = process.cwd()
  try {
    process.chdir(dir)
    mkdirSync('templates/atlas', { recursive: true })
    for (const path of ['atlas/atlas.html', 'atlas/stop.html']) {
      const template = read(path)
      const override = join('templates', path)
      writeFileSync(override, template)
      await buildAtlas(config)
      for (const edit of ['\n', '<p>Hong</p>', '<p title="Liʼs notebook">Story</p>']) {
        writeFileSync(override, template + edit)
        await expect(buildAtlas(config)).rejects.toThrow(/Private text/)
        expect(text('dist/atlas.html')).toBe(html)
      }
      writeFileSync(override, template)
    }
  } finally {
    process.chdir(cwd)
  }
})

test('stock structural values never exempt custom prose, IDs or other attributes', async () => {
  const source = { title: 'House', privateTerms: ['Living', 'Page'], people: [
    { id: 'a', name: 'First', living: false, sex: 'F', bio: 'Living at the Page house.' },
    { id: 'b', name: 'Second', living: false, sex: 'M' },
    { id: 'c', name: 'Example Alias', living: true, aliases: ['U', 'F', 'M'] }
  ] }
  writeFileSync(file('archive.json'), JSON.stringify(source))
  await build(options(['--input', file('archive.json'), '--out', file('site')]))
  expect(text('site/full.html')).toContain('"name":"Living","living":true')
  expect(text('site/family.ged')).toContain('1 NAME Living\r\n1 SEX U')
  const html = text('site/index.html')
  expect(html).toContain('[private] at the [private] house.')
  const data = html.match(/id="archive">([^<]*)<\/script>/)[1]
  for (const extra of ['<p>Living</p>', '<p title="Page">Text</p>', '<div id="page"></div>', '<p>Page</p>']) {
    expect(() => checkHTML(html.replace('</body>', extra + '</body>'), source, data)).toThrow(/Private text/)
  }
})

test('anonymous spouse declarations survive only in the full viewer in either direction', async () => {
  const source = { title: 'House', people: [
    { id: 'h', name: 'Hidden Finch', living: true, born: 1981, bio: 'Secret', spouses: ['a', 'x'] },
    { id: 'a', name: 'First', living: false, spouses: ['b', 'x'] },
    { id: 'x', name: 'Withheld', living: false, private: true, died: 2002 },
    { id: 'b', name: 'Second', living: false }
  ] }
  writeFileSync(file('archive.json'), JSON.stringify(source))
  await build(options(['--input', file('archive.json'), '--out', file('site')]))
  const viewer = name => JSON.parse(text(`site/${name}.html`).match(/id="archive">([\s\S]+?)<\/script>/)[1]).people
  const full = viewer('full')
  expect(full[0]).toEqual({ id: 'p3', name: 'Living', living: true, sex: 'U', parents: [], spouses: ['p1', 'p4'] })
  expect(full[1].spouses).toEqual(['p2', 'p4'])
  expect(JSON.stringify(full)).not.toMatch(/Hidden|Withheld|1981|2002|Secret/)
  expect(viewer('index').map(p => p.id)).toEqual(['p1', 'p2'])
  expect(viewer('index')[0].spouses).toEqual(['p2'])
  expect(redact(source).people[0].spouses).toBeUndefined()
  for (const bad of [{ spouses: ['original'] }, { spouses: [{ name: 'Original' }] }, { born: 2001 }]) {
    expect(() => assertCleanZeroLeak({ ...full[0], ...bad }, source)).toThrow(/identifying fields/)
  }
})

test('default later biographies show escaped quotes and include them in the page budget', async () => {
  const quote = 'Wind & water. '.repeat(13)
  writeFileSync(file('archive.json'), JSON.stringify({ title: 'House', people: [
    { id: 'a', name: 'First', living: false },
    { id: 'b', name: 'Second', living: false, quote: { en: quote } },
    { id: 'c', name: 'Third', living: false, quote }
  ] }))
  await buildBook(options(['--input', file('archive.json'), '--out', file('site')]))
  const book = text('site/book.html')
  expect(auditHTML(book)).toBe(5)
  expect(book.split(`<blockquote>${quote.replaceAll('&', '&amp\x3b')}</blockquote>`)).toHaveLength(3)
})

test('public book and viewer use dense IDs and all entry templates receive escaped quotes', async () => {
  writeFileSync(file('archive.json'), JSON.stringify({ title: 'House', people: [
    { id: 'h', name: 'Withheld', living: true },
    { id: 'a', name: 'First', living: false, quote: 'Opening' },
    { id: 'x', name: 'Restricted', living: false, private: true },
    { id: 'b', name: 'Second', living: false, quote: { en: 'Later & more' }, parents: ['a', 'x'] }
  ] }))
  mkdirSync(file('book'))
  writeFileSync(file('book/entry.html'), '<p id="{{.ID}}">{{.Name}}: {{.Quote}}</p>')
  const cwd = process.cwd()
  try {
    process.chdir(dir)
    await build(options(['--input', 'archive.json', '--out', 'dist']))
  } finally {
    process.chdir(cwd)
  }
  expect(text('dist/book.html')).toContain('id="p1"')
  expect(text('dist/book.html')).toContain('Opening')
  expect(text('dist/book.html')).toContain('<p id="p2">Second: Later &amp\x3b more</p>')
  const viewer = name => JSON.parse(text(`dist/${name}.html`).match(/id="archive">([\s\S]+?)<\/script>/)[1])
  expect(viewer('index').people.map(p => p.id)).toEqual(['p1', 'p2'])
  expect(viewer('index').people[1].parents).toEqual(['p1'])
  expect(viewer('full').people.map(p => p.id)).toEqual(['p3', 'p1', 'p4', 'p2'])
})

test('standalone atlas checks the selected narration without reading withheld stories as prose', async () => {
  const config = options(['--input', file('archive.json'), '--out', file('dist')])
  const source = { title: 'House', people: [
    { id: 'a', name: 'First', living: false, bio: 'I found a key.', personal: 'I kept the key.' },
    { id: 'b', name: 'Hidden', private: true, living: false, bio: 'Your research wave.' }
  ] }
  writeFileSync(config.input, JSON.stringify(source))
  await expect(buildAtlas(config)).rejects.toThrow(/narrator pronoun/)
  expect(existsSync(config.out)).toBe(false)
  await buildAtlas({ ...config, voice: 'personal' })
  source.people[0].personal = 'The key was lost.'
  writeFileSync(config.input, JSON.stringify(source))
  await expect(buildAtlas({ ...config, voice: 'personal' })).rejects.toThrow(/first person/)
})

test('ejected typography is editable but unreviewed hiding and print-only leaks stop book and atlas builds', async () => {
  const config = options(['--input', file('archive.json'), '--out', file('dist')])
  writeFileSync(config.input, JSON.stringify({ title: 'House', people: [
    { id: 'a', name: 'Eva', source: 'Santos', living: false }, { id: 'b', name: 'Eva Santos', living: true }
  ] }))
  await buildBook(config)
  const cwd = process.cwd()
  try {
    process.chdir(dir)
    mkdirSync('book')
    const edited = read('book/print.css').replace('font-size: 31pt', 'font-size: 30pt')
    writeFileSync('book/print.css', edited)
    await buildBook(config)
    expect(text('dist/book.html')).toContain('font-size: 30pt')
    for (const extra of ['.sheet > .extra { display: none }', '@media print { .draft { visibility: hidden } }',
      '@media screen { nav, .screen { display: none } }', '.detail:not(:has(svg)) { display: none }']) {
      writeFileSync('book/print.css', edited + extra)
      await expect(buildBook(config)).rejects.toThrow(/hiding selector/)
    }
    writeFileSync('book/print.css', edited)
    for (const name of ['screen', 'detail']) {
      writeFileSync('book/person.html', `<p>{{.Name}} <span class="${name}">from the notes of </span>{{.Source}}</p>`)
      await expect(buildBook(config)).rejects.toThrow(/Private text/)
    }
    mkdirSync('atlas')
    writeFileSync(config.input, JSON.stringify({ title: 'House', people: [{ id: 'a', name: 'Eva Santos', living: true }],
      places: [{ name: 'Eva', note: 'Santos', lat: 1, lon: 2, approved: true }] }))
    writeFileSync('atlas/stop.html', '<figure><figcaption>{{.Name}} <small>from the notes of </small>{{.Note}}</figcaption></figure>')
    await expect(buildAtlas(config)).rejects.toThrow(/Private text/)
  } finally {
    process.chdir(cwd)
  }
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
  for (const path of ['atlas.html', 'atlas.js', 'book.html', '.heirloom-build.json']) expect(mode(path)).toBe(0o600)
  expect(Object.keys(JSON.parse(text('.heirloom-build.json')))).toEqual(['archive.json', 'book.html', 'theme', 'voice'])
})

test('Bun holds a private project lock through staging, releases it on error and rejects linked locks', async () => {
  const out = file('dist')
  const lock = file('.heirloom.lock')
  const prepare = () => stageBuild(out, () => {})
  writeFileSync(lock, '', { mode: 0o644 })
  await expect(stageBuild(out, async () => {
    expect(mode('.heirloom.lock')).toBe(0o600)
    await expect(prepare()).rejects.toThrow(/project lock/)
    throw new Error('failed preparation')
  })).rejects.toThrow('failed preparation')
  expect(existsSync(out)).toBe(false)
  await stageBuild(out, stage => {
    mkdirSync(out)
    writeFileSync(join(out, 'book.pdf'), 'late PDF')
    writeFileSync(join(stage, 'book.html'), 'approved')
  })
  expect(readdirSync(out)).toEqual(['book.html'])
  writeFileSync(file('unrelated'), 'other', { mode: 0o644 })
  for (const link of [symlinkSync, linkSync]) {
    rmSync(lock)
    link(file('unrelated'), lock)
    await expect(prepare()).rejects.toThrow()
    expect(mode('unrelated')).toBe(0o644)
  }
})

test('all builds acquire the project lock before reading archive or plate data', async () => {
  const out = file('dist')
  const input = file('archive.json')
  const config = options(['--input', input, '--out', out])
  for (const builder of [build, buildBook, buildAtlas]) {
    await stageBuild(out, async () => {
      await expect(builder(config)).rejects.toThrow(/project lock/)
      writeFileSync(input, JSON.stringify({ title: 'House', people: [{ id: 'a', name: 'Public', living: false }],
        plates: [{ file: 'missing.png', caption: 'Photo', approved: true }] }))
      await expect(builder(config)).rejects.toThrow(/project lock/)
    })
    await expect(builder(config)).rejects.toThrow(/regular file/)
    rmSync(input)
  }
  writeFileSync(input, JSON.stringify({ title: 'House', people: [{ id: 'a', name: 'Public', living: false }] }))
  await build(config)
  expect(text('dist/book.html')).toContain('House')
  expect(text('dist/atlas.html')).toContain('House')
})

test('the print audit binds every image to an approved plate across the entire document', () => {
  const src = 'data:image/png\x3bbase64,AA+A'
  const plates = [{ src }]
  const base = '@page { size: letter } @page { margin: 0 } .sheet { break-after: page } height: 11in width: 8.5in <article class="sheet"></article>'
  const img = `<IMG alt='Photo' SRC='data:image/png\x3bbase64,AA&#43\x3bA'>`
  expect(auditHTML(base + img + '<!--<img src="draft.jpg">--><style>/* url(draft.png) */</style>', plates)).toBe(1)
  expect(() => auditHTML(base + img)).toThrow(/print image/)
  for (const extra of ['<IMG SRC="https://example.invalid/a.png">', '<img alt=">" src=local.jpg>', '<img>',
    '<img src="data:image/png\x3bbase64,BBBB">', `<img src="${src}" SRCSET="other.jpg 2x">`,
    `<Picture>${img}</Picture>`, '<SOURCE>', '<video POSTER="poster.jpg"></video>', '<table background="draft.png"></table>',
    '<link imagesrcset="a.png 2x">', '<svg><image href="relative.png"/></svg>', '<input type=image src="draft.png">',
    '<style>body{background:url(../draft.png)}</style>', String.raw`<i style="background:\75 rl('https://example.invalid/a.png')"></i>`,
    '<style>.note::before { content: "/*" } .sheet { background-image: url(../draft.png) } .note::after { content: "*/" }</style>',
    String.raw`<style>i{content:'\'/*'} /* real */ b{background:\75 rl('draft.png')} i{content:'*/'}</style>`,
    `<style>b{background:image-set('draft.png' 1x)}</style>`]) {
    expect(() => auditHTML(base + extra, plates)).toThrow(/print image/)
  }
})

test('the print audit accepts flexible whitespace around the letter size and page break', () => {
  const rest = ' @page { margin: 0 } .sheet{break-after :page} height: 11in width: 8.5in <article class="sheet"></article>'
  for (const css of ['@page{size:letter}', '@PAGE \n{\tsize \n: LETTER }']) expect(auditHTML(css + rest)).toBe(1)
  for (const css of ['@page{size:A4}', '@page{size:letterpress}']) expect(() => auditHTML(css + rest)).toThrow(/geometry/)
})

test('print page and heading budgets count Unicode code points, not UTF-16 units', () => {
  const audit = (title, body) => auditHTML(`@page { size: letter } @page { margin: 0 }
    .sheet { break-after: page } height: 11in width: 8.5in
    <article class="sheet"><h1>${'𠮷'.repeat(title)}</h1>${'𠮷'.repeat(body)}</article>`)
  expect(audit(120, 1830)).toBe(1)
  expect(() => audit(121, 0)).toThrow(/budget/)
  expect(() => audit(120, 1831)).toThrow(/budget/)
  for (const char of ['&amp\x3b', '&#x20BB7\x3b', '𠮷']) {
    const title = char.repeat(60) + `<em>${char.repeat(60)}</em>`
    const decoded = (text, body) => auditHTML(`@page { size: letter } @page { margin: 0 }
      .sheet { break-after: page } height: 11in width: 8.5in
      <article class="sheet"><h2 class="title">${text}</h2>${char.repeat(body)}</article>`)
    expect(decoded(title, 1830)).toBe(1)
    expect(() => decoded(title + char, 0)).toThrow(/budget/)
    expect(() => decoded(title, 1831)).toThrow(/budget/)
  }
})

test('atlas coordinates stay in fixed decimal notation', async () => {
  const input = file('archive.json')
  writeFileSync(input, JSON.stringify({ title: 'Example', people: [{ id: 'a', name: 'Public', living: false }],
    places: [{ name: 'Port', lat: .00001, lon: -1.23e-8, approved: true }] }))
  await buildAtlas(options(['--input', input, '--out', file('site')]))
  const html = text('site/atlas.html')
  expect(html).toContain('data-lat="0.00001" data-lon="-0.0000000123"')
  expect(html).toContain('0.00001, -0.0000000123')
  writeFileSync(input, JSON.stringify({ title: 'Example', people: [{ id: 'a', name: 'Public', living: false }],
    places: [0, .125, 160].map(lon => ({ name: 'Port', lat: 0, lon, approved: true })) }))
  await buildAtlas(options(['--input', input, '--out', file('site')]))
  expect(text('site/atlas.html')).toContain('55.476563,190.000000')
  expect(text('site/atlas.html')).toContain('translate(55.476563 190.000000)')
})

test('scan boxes use fixed decimal coordinates without signed zero', async () => {
  const input = file('archive.json')
  writeFileSync(file('scan.png'), readFileSync(join(root, 'examples/demo-family/manifest.png')))
  writeFileSync(input, `{"title":"Example","people":[{"id":"a","name":"Public","living":false}],
    "plates":[{"file":"scan.png","caption":"Test","approved":true,
      "boxes":[{"rect":[-0,0.00001,1.23e-8,10.5],"text":"Note"}]}]}`)
  await build(options(['--input', input, '--out', file('site')]))
  expect(text('site/book.html')).toContain('<rect x="0" y="0.00001" width="0.0000000123" height="10.5"')
  expect(text('site/index.html')).toContain('"rect":[0,0.00001,1.23e-8,10.5]')
})

test('only a fresh measurement on the real body element can pass layout', () => {
  expect(() => auditHTML('<BODY DATA-CHECKED = "2">')).toThrow(/preset/)
  expect(measured('<html><body class="page" data-checked="2"></body></html>', 2)).toBe(true)
  for (const dom of ['<body><span data-checked="2">', '<body data-checked="20">', '<body x-data-checked="2">',
    `<body title=' data-checked="2"'>`, '<!--<body data-checked="2">--><body>',
    `<script>const fake = '<body data-checked="2">'</script><body>`]) {
    expect(measured(dom, 2)).toBe(false)
  }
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

test('a failed live rename rolls back overwritten files, new files and a stale PDF', async () => {
  const out = file('dist')
  mkdirSync(out)
  const live = ['atlas.html', 'book.html', 'book.pdf', 'viewer.js']
  for (const name of live) writeFileSync(join(out, name), `old ${name}`)
  const prepare = stage => {
    for (const name of ['atlas.html', 'atlas.js', 'book.html']) writeFileSync(join(stage, name), 'new')
  }
  const rename = fs.renameSync
  const stub = spyOn(fs, 'renameSync').mockImplementation((from, to) => {
    if (from.includes('.checks-build-') && to === join(out, 'book.html')) throw new Error('failed live rename')
    return rename(from, to)
  })
  try {
    await expect(stageBuild(out, prepare)).rejects.toThrow('failed live rename')
  } finally {
    stub.mockRestore()
  }
  expect(readdirSync(out).sort()).toEqual(live)
  for (const name of live) expect(text(`dist/${name}`)).toBe(`old ${name}`)
  await stageBuild(out, prepare)
  expect(text('dist/book.html')).toBe('new')
  expect(existsSync(file('dist/book.pdf'))).toBe(false)
  expect(readdirSync(dir).filter(name => name.startsWith('.checks-'))).toBeEmpty()
})

test('the Chromium fallback buffer also fits multiple copies of a 25 MiB portrait in an ejected audit', () => {
  const previous = process.env.CHROME_BIN
  process.env.CHROME_BIN = process.execPath
  const spawn = spyOn(Bun, 'spawnSync').mockImplementation((args, config) => {
    expect(args).toContain('--dump-dom')
    expect(config.maxBuffer).toBeGreaterThan(2 * Math.ceil(25 * 1024 * 1024 / 3) * 4)
    return { exitCode: 0, stdout: Buffer.from('<body data-checked="1">') }
  })
  try {
    expect(measured(chrome(['--dump-dom']), 1)).toBe(true)
  } finally {
    spawn.mockRestore()
    if (previous === undefined) delete process.env.CHROME_BIN
    else process.env.CHROME_BIN = previous
  }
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
else console.log('<body data-checked="14">')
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
