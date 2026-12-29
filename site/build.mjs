import { chmodSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readdirSync, renameSync, rmSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { buildAtlas } from '../atlas/build.mjs'
import { buildBook } from '../book/build.mjs'
import { exportGedcom } from '../gates/gedcom.mjs'
import { checkProse } from '../gates/prose-hygiene.mjs'
import { assertCleanZeroLeak } from '../gates/redact.mjs'
import { css, en, escape, load, options, read, render } from '../lib/archive.mjs'

export async function build(config) {
  const { archive, source } = load(config)
  const gedcom = exportGedcom(source)
  checkProse(archive, 'chronicle')
  const viewer = people => render('site/index.html', {
    Theme: config.theme, Title: escape(en(archive.title)), CSS: css() + read('site/viewer.css'),
    Archive: JSON.stringify({ ...archive, people: people.map(({ personal, ...p }) => p) }).replaceAll('<', '\\u003c')
  })
  const full = viewer(archive.people)
  assertCleanZeroLeak(full, source)
  const publicIds = new Set(archive.people.filter(p => !p.living).map(p => p.id))
  archive.people = archive.people.filter(p => publicIds.has(p.id))
    .map(p => {
      const parents = p.parents.filter(id => publicIds.has(id))
      return { ...p, parents, parentEvidence: parents.length ? p.parentEvidence : undefined }
    })
  const html = viewer(archive.people)
  assertCleanZeroLeak(html, source)
  const out = resolve(config.out)
  const outputs = ['index.html', 'full.html', 'viewer.js', 'globe.js', '_worker.js', 'family.ged', 'book.html', 'book.pdf', 'atlas.html', 'atlas.js']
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
    await Bun.write(join(stage, 'full.html'), full)
    await Bun.write(join(stage, 'family.ged'), gedcom)
    const viewerJS = read('site/intake.js') + '\n' + read('site/viewer.js')
    assertCleanZeroLeak(viewerJS, source)
    await Bun.write(join(stage, 'viewer.js'), viewerJS)
    const globe = `/*\n${read('site/vendor/three.LICENSE')}*/\n` +
      ['site/vendor/three.min.js', 'site/vendor/land.js', 'site/globe.js'].map(read).join('\n')
    assertCleanZeroLeak(globe, source)
    await Bun.write(join(stage, 'globe.js'), globe)
    await Bun.write(join(stage, '_worker.js'), read('site/worker/_worker.js'))
    mkdirSync(out, { recursive: true, mode: 0o700 })
    for (const file of readdirSync(stage)) {
      chmodSync(join(stage, file), 0o600)
      renameSync(join(stage, file), join(out, file))
    }
    if (!config.pdf && existsSync(join(out, 'book.pdf'))) rmSync(join(out, 'book.pdf'))
  } finally {
    rmSync(stage, { recursive: true, force: true })
  }
}

if (import.meta.main) {
  await build(options())
  console.log('Viewer, atlas, book, GEDCOM and Pages gate built')
}
