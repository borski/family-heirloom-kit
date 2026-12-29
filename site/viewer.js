const data = JSON.parse(document.querySelector('#archive').textContent)
// Only the fuller edition includes anonymous links. Never show a living name.
const people = data.people.filter(p => !p.living || (p.name === 'Living' && p.sex === 'U'))
const byId = new Map(people.map(p => [p.id, p]))
const links = new Map(people.map(p => [p.id, []]))
for (const p of people) {
  for (const parent of p.parents.filter(id => byId.has(id))) {
    links.get(p.id).push(parent)
    links.get(parent).push(p.id)
  }
}
let current = people[0].id
let target = people.at(-1).id
let lang = 'en'
const tr = (en, es) => lang === 'en' ? en : es
const local = value => typeof value === 'string' ? value : value?.[lang] ?? value?.en ?? ''
function safe(text) {
  const node = document.createElement('span')
  node.textContent = text
  return node.innerHTML
}
const name = id => safe(byId.get(id).name)
const dates = p => [p.born, p.died].map(n => n ?? '?').join(tr(' to ', ' a '))
const options = selected => people.map(p =>
  `<option value="${p.id}" ${selected === p.id ? 'selected' : ''}>${name(p.id)}</option>`).join('')

function shortestPath(from, to) {
  const queue = new Set([from])
  const prev = new Map()
  for (const key of queue) {
    if (key === to) {
      const route = [key]
      while (prev.has(route[0])) route.unshift(prev.get(route[0]))
      return route
    }
    for (const next of links.get(key)) {
      if (queue.has(next)) continue
      queue.add(next)
      prev.set(next, key)
    }
  }
  return []
}

function ladder() {
  const route = shortestPath(current, target)
  if (!route.length) return tr('No public path found.', 'No se encontró una ruta pública.')
  return `<ol class="ladder">${route.map((id, index) => {
    const relation = index === 0 ? tr('Start', 'Inicio') :
      byId.get(route[index - 1]).parents.includes(id) ? tr('Parent', 'Progenitor') : tr('Child', 'Descendiente')
    return `<li><a href="#${id}">${name(id)}</a><small>${relation} · ${dates(byId.get(id))}</small></li>`
  }).join('')}</ol>`
}

function fan() {
  const point = (r, a) => [r * Math.cos(a), r * Math.sin(a)]
  function sector(id, depth, from, to) {
    if (!byId.has(id) || depth > 3) return ''
    const middle = (from + to) / 2
    const inner = 58 + (depth - 1) * 78
    const outer = inner + 78
    const [x, y] = point(inner + 39, middle)
    const path = `M${point(inner, from)} L${point(outer, from)} A${outer} ${outer} 0 0 1 ${point(outer, to)}
      L${point(inner, to)} A${inner} ${inner} 0 0 0 ${point(inner, from)} Z`
    const [a, b] = byId.get(id).parents
    const short = safe(byId.get(id).name.split(' ')[0].slice(0, 7))
    return `<a href="#${id}" class="${depth % 2 ? 'odd' : 'even'}"><title>${name(id)}</title>
      <path d="${path}"/><text x="${x}" y="${y + 5}">${short}</text></a>` +
      sector(a, depth + 1, from, middle) + sector(b, depth + 1, middle, to)
  }
  const [left, right] = byId.get(current).parents
  return `<svg viewBox="-300 -300 600 365" class="fan" aria-label="${tr('Fan chart', 'Abanico familiar')}">
    ${sector(left, 1, -Math.PI, -Math.PI / 2)}${sector(right, 1, -Math.PI / 2, 0)}
    <circle r="56"/><text y="5" class="root">${safe(byId.get(current).name.split(' ')[0].slice(0, 10))}</text></svg>`
}

function horizon() {
  const rows = people.filter(p => p.born && p.died).sort((a, b) => a.born - b.born)
  if (!rows.length) return tr('No complete dates.', 'No hay fechas completas.')
  const start = rows[0].born
  const span = Math.max(...rows.map(p => p.died)) - start || 1
  return rows.map(p => `<div class="horizon"><div><a href="#${p.id}">${name(p.id)}</a><br><small>${dates(p)}</small></div>
    <svg viewBox="0 0 500 18" aria-hidden="true"><line x2="500" y1="9" y2="9"/>
    <rect x="${500 * (p.born - start) / span}" width="${Math.max(1, 500 * (p.died - p.born) / span)}" height="18"/></svg></div>`).join('')
}

function scan(plate, n) {
  const caption = safe(local(plate.caption))
  return `<figure><div class="reader"><img src="${plate.src}" alt="">
    ${plate.boxes.map(({ rect: [x, y, w, h] }, i) => `<button data-plate="${n}" data-box="${i}"
      aria-label="${tr('Detail', 'Detalle')} ${i + 1}" style="left:${x}%\x3btop:${y}%\x3bwidth:${w}%\x3bheight:${h}%"></button>`).join('')}
    </div><figcaption>${caption}</figcaption><p class="notes" aria-live="polite">${safe(local(plate.boxes[0]?.text))}</p></figure>`
}

function render() {
  document.documentElement.lang = lang
  const p = byId.get(current)
  const page = document.querySelector('#page')
  page.innerHTML = `<header><nav><div class="controls"><a href="atlas.html">${tr('Atlas', 'Atlas')}</a>
    <a href="book.html">${tr('Print book', 'Libro')}</a></div>
    <div class="controls"><label>${tr('Edition', 'Edición')} <select id="theme">
    <option value="classic-folio">Classic Folio</option><option value="vilna-press">Vilna Press</option>
    <option value="nordic-clay">Nordic Clay</option></select></label>
    <button id="language" lang="${tr('es', 'en')}">${tr('Español', 'English')}</button></div></nav>
    <h1>${safe(local(data.title))}</h1></header>
    <main><section id="family"><div class="controls"><label>${tr('Explore', 'Explorar')} <select id="person">${options(current)}</select></label>
    <button id="reset">${tr('Start over', 'Volver al inicio')}</button></div>
    <div class="spread"><figure>${fan()}<figcaption>${tr('Fan chart. Choose an ancestor to see their branch.', 'Abanico familiar. Elige un antepasado para ver su rama.')}</figcaption></figure>
    <article aria-live="polite"><span class="folio">${dates(p)}</span><h2 tabindex="-1" id="selected">${name(p.id)}</h2>
    <p>${safe(local(p.bio))}</p><small>${safe(p.source ?? '')}</small></article></div></section>
    <section class="spread"><div><span class="folio">${tr('Path finder', 'Buscar parentesco')}</span>
    <h2>${tr('Relationship ladder', 'Línea de parentesco')}</h2>
    <label>${name(current)} ${tr('to', 'a')} <select id="target">${options(target)}</select></label></div>
    <div id="route" aria-live="polite">${ladder()}</div></section>
    ${data.plates.length ? `<section><h2>${tr('Scan reader', 'Imágenes')}</h2>
    <small>${tr('Point to a frame or tap it to read the note.', 'Toca un recuadro para leer la nota.')}</small>
    <div class="spread">${data.plates.map(scan).join('')}</div></section>` : ''}
    <section><h2>${tr('Lifespan horizon', 'Vidas en el tiempo')}</h2>${horizon()}</section></main>
    <footer><a href="atlas.html">${tr('Open the offline atlas', 'Abrir el atlas sin conexión')}</a>
    ${location.protocol === 'https:' ? `<details><summary>${tr('Contribute', 'Colaborar')}</summary>
    <form id="intake"><p><label>${tr('Photo', 'Foto')} (PNG, JPEG, 5 MiB) <input type="file" accept="image/jpeg,image/png"></label></p>
    <p><label>${tr('Or a story', 'O una historia')} <textarea maxlength="16000"></textarea></label></p>
    <p><label><input type="checkbox" required> ${tr('I own this and consent to private review, including any photo metadata.', 'Es mío y acepto la revisión privada, incluidos los metadatos.')}</label></p>
    <button>${tr('Send for review', 'Enviar a revisión')}</button> <output aria-live="polite"></output></form></details>` : ''}</footer>`
  const form = document.querySelector('#intake')
  if (form) form.onsubmit = async event => {
    event.preventDefault()
    const photo = form.querySelector('input').files[0]
    const story = form.querySelector('textarea').value.trim()
    const status = form.querySelector('output')
    if (!!photo === !!story) {
      status.textContent = tr('Choose one photo or one story.', 'Elige una foto o una historia.')
      return
    }
    form.querySelector('button').disabled = true
    try {
      const response = await fetch('/upload', { method: 'POST', body: photo || story,
        headers: { 'X-Owner-Consent': 'yes', 'Content-Type': photo?.type || 'text/plain' } })
      if (response.status !== 202) throw new Error()
      form.reset()
      status.textContent = tr('Held for review.', 'En revisión.')
    } catch {
      status.textContent = tr('Could not confirm receipt.', 'No se pudo confirmar la recepción.')
    } finally {
      form.querySelector('button').disabled = false
    }
  }
  const theme = document.querySelector('#theme')
  theme.value = document.documentElement.dataset.theme
  theme.onchange = () => { document.documentElement.dataset.theme = theme.value }
  document.querySelector('#language').onclick = () => {
    lang = tr('es', 'en')
    render()
    document.querySelector('#language').focus()
  }
  document.querySelector('#person').onchange = event => selectPerson(event.target.value)
  document.querySelector('#reset').onclick = () => selectPerson(people[0].id)
  document.querySelector('#target').onchange = event => {
    target = event.target.value
    document.querySelector('#route').innerHTML = ladder()
  }
  for (const box of page.querySelectorAll('[data-box]')) {
    box.onfocus = box.onmouseenter = box.onclick = () => {
      const figure = box.closest('figure')
      figure.querySelector('.active')?.classList.remove('active')
      box.classList.add('active')
      figure.querySelector('.notes').textContent = local(data.plates[box.dataset.plate].boxes[box.dataset.box].text)
    }
  }
}

function selectPerson(id) {
  if (!byId.has(id)) return
  current = id
  render()
  document.querySelector('#selected').focus()
}
document.addEventListener('click', event => {
  const link = event.target.closest('a[href^="#"]')
  if (link) {
    event.preventDefault()
    selectPerson(link.getAttribute('href').slice(1))
  }
})
render()
