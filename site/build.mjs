import { join } from 'node:path'
import { buildAtlas } from '../atlas/build.mjs'
import { buildBook } from '../book/build.mjs'
import { exportGedcom } from '../gates/gedcom.mjs'
import { checkProse } from '../gates/prose-hygiene.mjs'
import { checkHTML, fullPeople } from '../gates/redact.mjs'
import { css, en, escape, load, options, render, script } from '../lib/archive.mjs'
import { stagePublication } from '../swarm/verify-wave.mjs'

// Use the same public fields, language objects and omissions as Go's
// Archive.Viewer. This keeps both builders verifiable by the standalone CLI.
function viewerJSON({ title, plates, places, chapters }, people) {
  const text = t => t === undefined ? undefined : { en: en(t), es: t.es }
  const nonempty = list => list?.length ? list : undefined
  return JSON.stringify({
    title: text(title),
    people: people.map(p => ({
      id: p.id, name: p.name, living: p.living, sex: p.sex, parents: p.parents, spouses: nonempty(p.spouses),
      born: p.born, died: p.died, bio: text(p.bio), quote: text(p.quote), parentEvidence: p.parentEvidence, source: p.source || undefined
    })),
    plates: plates.map(p => ({
      subjects: nonempty(p.subjects), role: p.role, caption: text(p.caption),
      boxes: p.boxes.map(b => ({ rect: b.rect, text: text(b.text) })), src: p.src
    })),
    places: places.map(p => ({ name: text(p.name), lat: p.lat, lon: p.lon, note: text(p.note), region: p.region, day: p.day })),
    chapters: nonempty(chapters.map(c => ({ title: text(c.title), body: text(c.body), plates: c.plates })))
  }).replace(/[<>&\u2028\u2029]/g, c => `\\u${c.charCodeAt(0).toString(16).padStart(4, '0')}`)
}

export function build(config) {
  return stagePublication(config, stage => writeSite(config, stage))
}

async function writeSite(config, stage) {
  const loaded = load(config)
  const { archive, source } = loaded
  const gedcom = exportGedcom(source)
  checkProse(archive, 'chronicle')
  const viewer = (people, full) => {
    const data = viewerJSON(archive, people)
    const html = render('site/index.html', {
      Theme: config.theme, Title: escape(en(archive.title)), CSS: css('site/viewer.css'), Archive: data
    })
    checkHTML(html, source, data, archive.plates, full)
    return html
  }
  const full = viewer(fullPeople(source, archive.people), true)
  const publicIds = new Set(archive.people.filter(p => !p.living).map(p => p.id))
  archive.people = archive.people.filter(p => publicIds.has(p.id))
    .map(p => {
      const parents = p.parents.filter(id => publicIds.has(id))
      return { ...p, parents, parentEvidence: parents.length ? p.parentEvidence : undefined }
    })
  const html = viewer(archive.people, false)
  const staged = { ...config, out: stage }
  await buildBook(staged, loaded)
  await buildAtlas(staged, loaded)
  await Bun.write(join(stage, 'index.html'), html)
  await Bun.write(join(stage, 'full.html'), full)
  await Bun.write(join(stage, 'family.ged'), gedcom)
  const bundle = paths => paths.map(path => script(source, path) + '\n').join('')
  const viewerJS = bundle(['site/intake.js', 'site/viewer.js'])
  await Bun.write(join(stage, 'viewer.js'), viewerJS)
  const globe = `/*\n${script(source, 'site/vendor/three.LICENSE')}*/\n` +
    bundle(['site/vendor/three.min.js', 'site/vendor/land.js', 'site/globe.js'])
  await Bun.write(join(stage, 'globe.js'), globe)
  await Bun.write(join(stage, '_worker.js'), script(source, 'site/worker/_worker.js'))
}

if (import.meta.main) {
  await build(options())
  console.log('Viewer, atlas, book, GEDCOM and Pages gate built')
}
