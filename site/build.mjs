import { existsSync, lstatSync, mkdirSync, mkdtempSync, readdirSync, renameSync, rmSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { buildAtlas } from '../atlas/build.mjs'
import { buildBook } from '../book/build.mjs'
import { exportGedcom } from '../gates/gedcom.mjs'
import { checkProse } from '../gates/prose-hygiene.mjs'
import { assertCleanZeroLeak } from '../gates/redact.mjs'
import { css, en, escape, load, options, read } from '../lib/archive.mjs'

export async function build(config) {
  const { archive, source } = load(config)
  const gedcom = exportGedcom(source)
  checkProse(archive, 'chronicle')
  const publicIds = new Set(archive.people.filter(p => !p.living).map(p => p.id))
  archive.people = archive.people.filter(p => publicIds.has(p.id))
    .map(p => ({ ...p, parents: p.parents.filter(id => publicIds.has(id)) }))
  const data = JSON.stringify({ ...archive, people: archive.people.map(({ personal, ...p }) => p) })
    .replaceAll('<', '\\u003c')
  const html = `<!doctype html>
<html lang="en" data-theme="${config.theme}">
<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="referrer" content="no-referrer"><title>${escape(en(archive.title))}</title>
<style>${css()}${read('site/viewer.css')}</style>
<body><div id="page"><a href="book.html">Read the book without JavaScript</a></div>
<script type="application/json" id="archive">${data}</script>
<script src="viewer.js"></script></body></html>`
  assertCleanZeroLeak(html, source)
  const out = resolve(config.out)
  const outputs = ['index.html', 'viewer.js', '_worker.js', 'family.ged', 'book.html', 'book.pdf', 'atlas.html']
  if (existsSync(out) && (lstatSync(out).isSymbolicLink() || readdirSync(out, { withFileTypes: true })
    .some(entry => !entry.isFile() || !outputs.includes(entry.name)))) {
    throw new Error('Choose a dedicated, empty output directory')
  }
  mkdirSync(dirname(out), { recursive: true })
  const stage = mkdtempSync(join(dirname(out), '.checks-build-'))
  try {
    const staged = { ...config, out: stage }
    await buildBook(staged, { archive, source })
    await buildAtlas(staged, { archive, source })
    await Bun.write(join(stage, 'index.html'), html)
    await Bun.write(join(stage, 'family.ged'), gedcom)
    await Bun.write(join(stage, 'viewer.js'), read('site/viewer.js'))
    await Bun.write(join(stage, '_worker.js'), read('site/worker/_worker.js'))
    mkdirSync(out, { recursive: true })
    for (const file of readdirSync(stage)) renameSync(join(stage, file), join(out, file))
    if (!config.pdf && existsSync(join(out, 'book.pdf'))) rmSync(join(out, 'book.pdf'))
  } finally {
    rmSync(stage, { recursive: true, force: true })
  }
}

if (import.meta.main) {
  await build(options())
  console.log('Viewer, atlas, book, GEDCOM and Pages gate built')
}
