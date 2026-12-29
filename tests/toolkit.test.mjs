import { afterEach, beforeEach, expect, test } from 'bun:test'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { options, root, themes } from '../lib/archive.mjs'
import { build } from '../site/build.mjs'
import { auditHTML } from '../book/audit.mjs'
import { fromVault } from '../importers/from-vault.mjs'
import { verifyWave } from '../swarm/verify-wave.mjs'
import { board } from '../swarm/tk.mjs'
import demo from '../examples/demo-family/archive.json'

let dir
beforeEach(() => { dir = mkdtempSync(join(root, '.checks-test-')) })
afterEach(() => rmSync(dir, { recursive: true, force: true }))
const file = path => join(dir, path)
const text = path => readFileSync(file(path), 'utf8')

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
  const manifest = verifyWave(dir, true)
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
