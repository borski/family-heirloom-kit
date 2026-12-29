import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { readFileSync, renameSync, rmSync } from 'node:fs'
import { css, en, escape, load, options } from '../lib/archive.mjs'
import { checkProse } from '../gates/prose-hygiene.mjs'
import { assertCleanZeroLeak } from '../gates/redact.mjs'
import { auditHTML, auditLayout, chrome } from './audit.mjs'

const style = `
@page { size: letter }
@page { margin: .5in }
body { padding: 0 }
body { font-size: 12pt }
body { width: 7.5in }
.sheet { width: 7.5in }
.sheet { height: 10in }
.sheet { break-after: page }
.sheet { padding: .4in .45in }
.sheet { display: flex }
.sheet { flex-direction: column }
.sheet > * { flex-shrink: 0 }
.sheet:last-child { break-after: auto }
.sheet h1 { font-size: 40pt }
.sheet h2 { font-size: 28pt }
.sheet footer { margin-top: auto }
.sheet img { max-height: 4.8in }
.sheet img { width: 100% }
.sheet img { object-fit: contain }
.sheet figure { margin: .2in 0 }
@media screen {
  .sheet { outline: var(--rule) }
  .sheet { margin: .3in auto }
}
@media screen and (max-width: 7.5in) {
  body, .sheet { width: 100% }
  .sheet { height: auto }
}`

const measure = `
if (location.hash === '#audit') window.addEventListener('load', async () => {
  await document.fonts.ready
  const pages = [...document.querySelectorAll('.sheet')]
  const fits = pages.every(p => p.scrollHeight <= p.clientHeight && p.scrollWidth <= p.clientWidth &&
    p.offsetWidth === 720 && p.offsetHeight === 960)
  if (fits && [...document.images].every(i => i.complete && i.naturalWidth)) {
    document.body.dataset.checked = pages.length
  }
})`

export async function buildBook(config, { archive, source } = load(config)) {
  checkProse(archive, config.voice)
  const title = escape(en(archive.title))
  const pages = [`<h1>${title}</h1>`]
  const people = archive.people.filter(p => !p.living)
  const byId = new Map(people.map(p => [p.id, p.name]))
  for (const person of people) {
    const story = config.voice === 'personal' ? person.personal ?? person.bio : person.bio
    const parents = person.parents.map(id => byId.get(id)).filter(Boolean)
    pages.push(`<h2>${escape(person.name)}</h2><small>${person.born ?? '?'} to ${person.died ?? '?'}</small>
      <p>${escape(en(story))}</p>${parents.length ? `<p>Parents: ${escape(parents.join(' and '))}</p>` : ''}
      <small>${escape(person.source ?? '')}</small>`)
  }
  for (const plate of archive.plates) {
    pages.push(`<figure><img src="${plate.src}" alt=""><figcaption>${escape(en(plate.caption))}</figcaption></figure>
      ${plate.boxes.map(box => `<p>${escape(en(box.text))}</p>`).join('')}`)
  }
  const html = `<!doctype html><html lang="en" data-theme="${config.theme}">
    <meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
    <title>${title}</title><style>${css()}${style}</style><body>
    ${pages.map((page, i) => `<article class="sheet"><header class="folio">${i ? title : 'Family history'}</header>
      ${page}<footer><small>${config.voice === 'personal' ? 'Personal edition' : 'Chronicle'} · ${i + 1}</small></footer></article>`).join('\n')}
    <script>${measure}</script></body></html>`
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
