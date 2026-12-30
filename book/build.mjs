import { createHash } from 'node:crypto'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { readFileSync, writeFileSync } from 'node:fs'
import { css, decimal, en, escape, escapeText, load, options, render, script } from '../lib/archive.mjs'
import { stagePublication } from '../swarm/verify-wave.mjs'
import { checkProse } from '../gates/prose-hygiene.mjs'
import { checkHTML } from '../gates/redact.mjs'
import { auditHTML, auditLayout, chrome } from './audit.mjs'

// Audit Chromium's local output profile, not arbitrary third-party PDFs.
export function auditPDF(pdf, pages, title) {
  if (!pdf.startsWith('%PDF-') || !pdf.trimEnd().endsWith('%%EOF') ||
    (pdf.match(/\/MediaBox\s*\[\s*0 0 612 792\s*\]/g) ?? []).length !== pages ||
    (pdf.match(/\/Type\s*\/Page\b/g) ?? []).length !== pages) throw new Error('Unexpected PDF page count or paper size')
  const fonts = (pdf.match(/\/FontFile[23]?\s+\d+ 0 R/g) ?? []).length
  if (!fonts || fonts !== (pdf.match(/\/Type\s*\/FontDescriptor\b/g) ?? []).length ||
    /\/Subtype\s*\/Type3\b/.test(pdf)) throw new Error('PDF fonts are missing or not embedded')
  const normalized = title.trim().replace(/\s+/g, ' ')
  const literal = normalized.replace(/[\\()]/g, '\\$&')
  const wide = Buffer.from('\ufeff' + normalized, 'utf16le').swap16().toString('hex').toUpperCase()
  if (/\/(?:Author|Subject|Keywords|Metadata|JavaScript|EmbeddedFile)\b|file:\/\//i.test(pdf) ||
    !(pdf.includes(`/Title (${literal})`) || pdf.includes(`/Title <${wide}>`))) {
    throw new Error('Unexpected PDF title or identifying metadata')
  }
}

export function buildBook(config, loaded) {
  return stagePublication(config, stage => writeBook(config, stage, loaded ?? load(config)))
}

async function writeBook(config, stage, { archive, source, archiveDigest }) {
  checkProse(archive, config.voice)
  const title = escape(en(archive.title))
  const people = archive.people.filter(p => !p.living)
  const byId = new Map(people.map(p => [p.id, p.name]))
  const first = Math.min(...people.map(p => p.born).filter(Boolean))
  const last = Math.max(...people.map(p => p.died).filter(Boolean))
  const photo = p => render('book/photo.html', { Image: escape(p.src), Caption: escape(en(p.caption)) })
  const edition = config.voice === 'personal' ? 'Personal edition' : 'Chronicle'
  const pages = [render('book/cover.html', {
    Title: title, Edition: edition, Period: first <= last ? `${first} to ${last}` : '', Imprint: 'A family history',
    Portraits: archive.plates.filter(p => p.role === 'portrait').slice(0, 2).map(photo).join('')
  })]
  const scene = archive.plates.find(p => p.role === 'scene')
  const chart = archive.plates.find(p => p.role === 'chart')
  if (people.length) pages.push(render('book/opener.html', {
    Name: escape(people[0].name), Period: `${people[0].born ?? '?'} to ${people[0].died ?? '?'}`,
    Scene: scene ? photo(scene) : '', Caption: escape(en(scene?.caption))
  }))
  let used = 3
  for (const [i, person] of people.entries()) {
    const story = config.voice === 'personal' ? person.personal ?? person.bio : person.bio
    const parents = person.parents.map(id => byId.get(id)).filter(Boolean)
    const line = parents.length ? `Parents: ${parents.join(' and ')}` : ''
    const detail = !i && chart && [...(en(story) + en(person.quote) + (person.source ?? '') + line)].length <= 600
    const content = render(i ? 'book/entry.html' : 'book/person.html', {
      ID: person.id, Name: escape(person.name), Born: person.born ?? '?', Died: person.died ?? '?',
      Story: escape(en(story)), Parents: escape(line),
      Chart: detail ? photo({ ...chart, caption: `Chart detail · ${en(chart.caption)}` }) : '',
      Detail: detail ? `Chart detail · ${escape(en(chart.caption))}` : '',
      Source: escape(person.source ?? ''), Quote: escape(en(person.quote))
    })
    const size = Math.max([...en(person.bio)].length, [...en(person.personal)].length) +
      [...(person.source ?? '')].length + [...person.name].length + [...en(person.quote)].length
    const units = !i || size > 475 ? 3 : size > 170 ? 2 : 1
    if (used + units > 3) {
      pages.push(content)
      used = 0
    } else pages[pages.length - 1] += content
    used += units
  }
  const num = i => String(i + 1).padStart(2, '0')
  for (const [i, chapter] of archive.chapters.entries()) {
    const plate = archive.plates[chapter.plates[0]]
    pages.push(render('book/chapter.html', {
      Title: escape(en(chapter.title)), Body: escape(en(chapter.body)), Number: i + 2,
      Photo: plate ? photo(plate) : '', Caption: escape(en(plate?.caption)),
      References: chapter.plates.map(i => `Plate ${num(i)}`).join(' · ')
    }))
  }
  const clamp = n => Math.max(3, Math.min(97, n))
  for (const [i, plate] of archive.plates.entries()) {
    pages.push(render('book/plate.html', {
      Number: num(i), Caption: escape(en(plate.caption)),
      Mat: render('book/mat.html', {
        Image: escape(plate.src), Caption: escape(en(plate.caption)),
        Boxes: plate.boxes.map(({ rect: [X, Y, W, H] }, n) => render('book/box.html', {
          X: decimal(X), Y: decimal(Y), W: decimal(W), H: decimal(H),
          CX: decimal(clamp(X)), CY: decimal(clamp(Y)), Number: n + 1
        })).join('')
      }),
      Notes: plate.boxes.map((box, j) => `<p><b>${j + 1}.</b> ${escapeText(en(box.text))}</p>`).join(''),
      Subjects: plate.subjects.map(id => `<a href="#${id}">${escapeText(byId.get(id))}</a>`).join(' · ')
    }))
  }
  const html = render('book/book.html', {
    Theme: config.theme, Title: title, Lang: 'en', CSS: css('book/print.css'), Measure: script(source, 'book/measure.js'),
    Pages: pages.map((page, i) => render('book/sheet.html', {
      Header: i ? title : 'Family history', Content: page, Number: i + 1,
      Edition: edition
    })).join('')
  })
  checkHTML(html, source, undefined, archive.plates)
  if (auditHTML(html, archive.plates) !== pages.length) throw new Error('Unexpected book page count')
  const path = join(stage, 'book.html')
  await Bun.write(path, html)
  const hash = path => createHash('sha256').update(readFileSync(path)).digest('hex')
  const digests = { 'archive.json': archiveDigest, 'book.html': hash(path) }
  if (config.pdf) {
    auditLayout(path, archive.plates)
    const pdf = join(stage, 'book.pdf')
    chrome(['--no-pdf-header-footer', `--print-to-pdf=${pdf}`, pathToFileURL(resolve(path)).href])
    auditPDF(readFileSync(pdf).toString('latin1'), pages.length, en(archive.title))
    digests['book.pdf'] = hash(pdf)
  }
  digests.theme = config.theme
  digests.voice = config.voice
  writeFileSync(join(stage, '.heirloom-build.json'), JSON.stringify(digests) + '\n', { mode: 0o600 })
}

if (import.meta.main) await buildBook(options())
