import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { chmodSync, readFileSync, renameSync, rmSync } from 'node:fs'
import { css, en, escape, load, options, read, render } from '../lib/archive.mjs'
import { checkProse } from '../gates/prose-hygiene.mjs'
import { assertCleanZeroLeak } from '../gates/redact.mjs'
import { auditHTML, auditLayout, chrome } from './audit.mjs'

export async function buildBook(config, { archive, source } = load(config)) {
  checkProse(archive, config.voice)
  const title = escape(en(archive.title))
  const people = archive.people.filter(p => !p.living)
  const byId = new Map(people.map(p => [p.id, p.name]))
  const first = Math.min(...people.map(p => p.born).filter(Boolean))
  const last = Math.max(...people.map(p => p.died).filter(Boolean))
  const photo = p => render('book/photo.html', { Image: p.src, Caption: escape(en(p.caption)) })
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
      Chart: detail ? photo(chart) : '', Detail: detail ? `Chart detail · ${escape(en(chart.caption))}` : '',
      Source: escape(person.source ?? ''), Quote: escape(en(person.quote))
    })
    const size = Math.max([...en(person.bio)].length, [...en(person.personal)].length) +
      [...(person.source ?? '')].length + [...person.name].length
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
        Image: plate.src, Caption: escape(en(plate.caption)),
        Boxes: plate.boxes.map(({ rect: [X, Y, W, H] }, n) => render('book/box.html', {
          X, Y, W, H, CX: clamp(X), CY: clamp(Y), Number: n + 1
        })).join('')
      }),
      Notes: plate.boxes.map((box, j) => `<p><b>${j + 1}.</b> ${escape(en(box.text))}</p>`).join(''),
      Subjects: plate.subjects.map(id => `<a href="#${id}">${escape(byId.get(id))}</a>`).join(' · ')
    }))
  }
  const html = render('book/book.html', {
    Theme: config.theme, Title: title, Lang: 'en', CSS: css() + read('book/print.css'), Measure: read('book/measure.js'),
    Pages: pages.map((page, i) => render('book/sheet.html', {
      Header: i ? title : 'Family history', Content: page, Number: i + 1,
      Edition: edition
    })).join('')
  })
  assertCleanZeroLeak(html, source)
  auditHTML(html)
  const path = join(config.out, 'book.html')
  await Bun.write(path, html)
  chmodSync(path, 0o600)
  if (config.pdf) {
    auditLayout(path)
    const temp = resolve(config.out, `.${crypto.randomUUID()}.pdf`)
    try {
      chrome(['--no-pdf-header-footer', `--print-to-pdf=${temp}`, pathToFileURL(resolve(path)).href])
      chmodSync(temp, 0o600)
      const pdf = readFileSync(temp).toString('latin1')
      if (!pdf.startsWith('%PDF-') || !/\/MediaBox\s*\[\s*0 0 612 792\s*\]/.test(pdf)
        || /\/Subtype\s*\/Type3\b/.test(pdf)
        || (pdf.match(/\/Type\s*\/Page\b/g) ?? []).length !== pages.length) throw new Error('Unexpected PDF fonts, page count or paper size')
      renameSync(temp, join(config.out, 'book.pdf'))
    } finally {
      rmSync(temp, { force: true })
    }
  }
}

if (import.meta.main) await buildBook(options())
