import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { readFileSync, renameSync, rmSync } from 'node:fs'
import { css, en, escape, load, options, read, render } from '../lib/archive.mjs'
import { checkProse } from '../gates/prose-hygiene.mjs'
import { assertCleanZeroLeak } from '../gates/redact.mjs'
import { auditHTML, auditLayout, chrome } from './audit.mjs'

export async function buildBook(config, { archive, source } = load(config)) {
  checkProse(archive, config.voice)
  const title = escape(en(archive.title))
  const pages = [`<h1>${title}</h1>`]
  const people = archive.people.filter(p => !p.living)
  const byId = new Map(people.map(p => [p.id, p.name]))
  for (const person of people) {
    const story = config.voice === 'personal' ? person.personal ?? person.bio : person.bio
    const parents = person.parents.map(id => byId.get(id)).filter(Boolean)
    pages.push(render('book/person.html', {
      Name: escape(person.name), Born: person.born ?? '?', Died: person.died ?? '?',
      Story: escape(en(story)), Parents: parents.length ? `Parents: ${escape(parents.join(' and '))}` : '',
      Source: escape(person.source ?? '')
    }))
  }
  for (const plate of archive.plates) {
    pages.push(render('book/plate.html', {
      Image: plate.src, Caption: escape(en(plate.caption)),
      Notes: plate.boxes.map(box => `<p>${escape(en(box.text))}</p>`).join('')
    }))
  }
  const html = render('book/book.html', {
    Theme: config.theme, Title: title, CSS: css() + read('book/print.css'), Measure: read('book/measure.js'),
    Pages: pages.map((page, i) => render('book/sheet.html', {
      Header: i ? title : 'Family history', Content: page, Number: i + 1,
      Edition: config.voice === 'personal' ? 'Personal edition' : 'Chronicle'
    })).join('')
  })
  assertCleanZeroLeak(html, source)
  auditHTML(html)
  const path = join(config.out, 'book.html')
  await Bun.write(path, html)
  if (config.pdf) {
    auditLayout(path)
    const temp = resolve(config.out, `.${crypto.randomUUID()}.pdf`)
    try {
      chrome(['--no-pdf-header-footer', `--print-to-pdf=${temp}`, pathToFileURL(resolve(path)).href])
      const pdf = readFileSync(temp).toString('latin1')
      if (!pdf.startsWith('%PDF-') || !/\/MediaBox\s*\[\s*0 0 612 792\s*\]/.test(pdf)
        || (pdf.match(/\/Type\s*\/Page\b/g) ?? []).length !== pages.length) throw new Error('Unexpected PDF page count or paper size')
      renameSync(temp, join(config.out, 'book.pdf'))
    } finally {
      rmSync(temp, { force: true })
    }
  }
}

if (import.meta.main) await buildBook(options())
