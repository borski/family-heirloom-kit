const data = JSON.parse(document.querySelector('#archive').textContent)
// Only the fuller edition includes anonymous links. Never show a living name.
const people = data.people.filter(p => !p.living || (p.name === 'Living' && p.sex === 'U'))
const byId = new Map(people.map(p => [p.id, p]))
const links = new Map(people.map(p => [p.id, []]))
for (const p of people) {
  for (const parent of [...p.parents, ...(p.spouses ?? [])].filter(id => byId.has(id))) {
    links.get(p.id).push(parent)
    links.get(parent).push(p.id)
  }
}
let current = people[0].id
let target = people.at(-1).id
let lang = 'en'
const bilingual = JSON.stringify(data).includes('"es":')
const count = n => String(n).padStart(2, '0')
let disposeGlobe
let activeStop
let activePlate = 0
let activeBox = 0
const tr = (en, es) => lang === 'en' ? en : es
const local = value => typeof value === 'string' ? value : value?.[lang] ?? value?.en ?? ''
function safe(text) {
  return String(text).replaceAll('&', '&amp\x3b').replaceAll('<', '&lt\x3b')
    .replaceAll('>', '&gt\x3b').replaceAll('"', '&quot\x3b').replaceAll("'", '&#39\x3b')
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
  const grades = ['uncertain', 'reported', 'documented']
  const labels = [tr('Uncertain', 'Dudoso'), tr('Reported', 'Declarado'), tr('Documented', 'Documentado')]
  let weakest
  const steps = route.map((id, index) => {
    const previous = byId.get(route[index - 1])
    const person = byId.get(id)
    let relation = tr('Start', 'Inicio')
    if (index) {
      const up = previous.parents.includes(id)
      const down = person.parents.includes(previous.id)
      relation = up ? tr('Parent', 'Progenitor') : down ? tr('Child', 'Descendiente') : tr('Spouse', 'Cónyuge')
      const evidence = up ? previous.parentEvidence : down ? person.parentEvidence : null
      const grade = grades.indexOf(evidence)
      if (!weakest || grade < weakest.grade) weakest = { grade, from: previous.id, to: id }
    }
    return `<li><a href="#${id}">${name(id)}</a><small>${relation} · ${dates(byId.get(id))}</small></li>`
  }).join('')
  return `<ol class="ladder">${steps}</ol>` + (weakest ? `<p class="weak"><span class="folio">${tr('Weakest link', 'Eslabón más débil')}</span>
    ${name(weakest.from)} / ${name(weakest.to)}<br><small>${labels[weakest.grade] ?? tr('Not assessed', 'Sin evaluar')}</small></p>` : '')
}

function fan() {
  const point = (r, a) => [r * Math.cos(a), r * Math.sin(a)]
  let top = -72
  let left = -72
  let right = 72
  function sector(id, depth, from, to) {
    if (!byId.has(id) || depth > 6) return ''
    const middle = (from + to) / 2
    const inner = 70 + (depth - 1) * 106
    const outer = inner + 106
    // Each half is monotone in x and y. Include both endpoints so a sparse
    // single branch fits just as closely as a complete six-generation fan.
    for (const angle of [from, to]) {
      const [x, y] = point(outer, angle)
      left = Math.min(left, x)
      right = Math.max(right, x)
      top = Math.min(top, y)
    }
    const [x, y] = point(inner + 53, middle)
    const path = `M${point(inner, from)} L${point(outer, from)} A${outer} ${outer} 0 0 1 ${point(outer, to)}
      L${point(inner, to)} A${inner} ${inner} 0 0 0 ${point(inner, from)} Z`
    const [a, b] = byId.get(id).parents
    const person = byId.get(id)
    const short = person.name.split(' ')[0]
    const width = Math.min(86, Math.floor((inner + 53) * (to - from) * .82))
    const fit = short.length * 13 > width ? ` textLength="${width}" lengthAdjust="spacingAndGlyphs"` : ''
    return `<a href="#${id}" class="${depth % 2 ? 'odd' : 'even'}"><title>${name(id)}</title>
      <path d="${path}"/><text x="${x}" y="${y + 4}"${fit}>${safe(short)}</text></a>` +
      sector(a, depth + 1, from, middle) + sector(b, depth + 1, middle, to)
  }
  const [a, b] = byId.get(current).parents
  const sectors = sector(a, 1, -Math.PI, -Math.PI / 2) + sector(b, 1, -Math.PI / 2, 0)
  const root = byId.get(current).name.split(' ')[0]
  return `<svg viewBox="${left - 12} ${top - 12} ${right - left + 24} ${96 - top}" preserveAspectRatio="xMidYMin meet"
    class="fan" aria-label="${tr('Fan chart', 'Abanico familiar')}">${sectors}
    <circle r="67"/><text y="6" class="root" ${root.length > 8 ? 'textLength="108" lengthAdjust="spacingAndGlyphs"' : ''}>${safe(root)}</text></svg>`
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
      class="${i === activeBox ? 'active' : ''}" aria-label="${tr('Detail', 'Detalle')} ${i + 1}" style="left:${x}%\x3btop:${y}%\x3bwidth:${w}%\x3bheight:${h}%"><b>${i + 1}</b></button>`).join('')}
    </div><figcaption>${caption}</figcaption></figure>`
}

function gallery() {
  const plate = data.plates[activePlate]
  if (!plate) return ''
  const subjects = (plate.subjects ?? []).filter(id => byId.has(id))
  return `<div class="spread" id="gallery">${scan(plate, activePlate)}
    <div><span class="folio">${tr('Plate', 'Lámina')} ${count(activePlate + 1)} / ${count(data.plates.length)}</span>
    <h2>${safe(local(plate.caption))}</h2>
    <p>${subjects.length ? tr('Related biographies: ', 'Biografías relacionadas: ') : ''}${subjects.map(id => `<a href="#${id}">${name(id)}</a>`).join(' · ')}</p>
    ${plate.boxes.length ? `<small>${tr('Hover, tap or focus a numbered frame.', 'Toca o enfoca un recuadro numerado.')}</small>
    <p class="notes" aria-live="polite">${safe(local(plate.boxes[activeBox].text))}</p>` : ''}
    <div class="plate-index">${data.plates.map((p, i) => `<button data-pick="${i}" aria-pressed="${activePlate === i}">
      <b>${count(i + 1)}</b> ${safe(local(p.caption))}</button>`).join('')}</div></div></div>`
}

function bindGallery() {
  for (const pick of document.querySelectorAll('[data-pick]')) {
    pick.onclick = () => {
      if (activePlate !== +pick.dataset.pick) activeBox = 0
      activePlate = +pick.dataset.pick
      document.querySelector('#gallery').outerHTML = gallery()
      bindGallery()
      document.querySelector(`[data-pick="${activePlate}"]`).focus({ preventScroll: true })
    }
  }
  for (const box of document.querySelectorAll('[data-box]')) {
    box.onfocus = box.onmouseenter = box.onclick = () => {
      activeBox = +box.dataset.box
      document.querySelector('.reader .active')?.classList.remove('active')
      box.classList.add('active')
      document.querySelector('.notes').textContent = local(data.plates[activePlate].boxes[activeBox].text)
    }
  }
}

function chapters() {
  return (data.chapters ?? []).map((c, i) => `<section class="spread chapter">
    <div><span class="folio">${tr('Chapter', 'Capítulo')} ${count(i + 2)}</span>
      <h2>${safe(local(c.title))}</h2><p>${safe(local(c.body))}</p></div>
    <div>${c.plates.map(index => {
      const p = data.plates[index]
      return `<figure><img src="${p.src}" alt=""><figcaption>${safe(local(p.caption))}</figcaption></figure>`
    }).join('')}</div></section>`).join('')
}

function masthead() {
  const portraits = data.plates.filter(p => p.role === 'portrait').slice(0, 2)
  const years = people.flatMap(p => [p.born, p.died]).filter(Boolean)
  return `<header class="masthead"><div class="hero">
    <div class="title"><div class="cameos">${portraits.map(p => `<img src="${p.src}" alt="">`).join('')}</div>
    <div class="folio">${tr('Family chronicle', 'Crónica familiar')}${years.length ? ` · ${Math.min(...years)} / ${Math.max(...years)}` : ''}</div>
    <h1>${safe(local(data.title))}</h1>
    <a class="explore" href="#family">${tr('Explore the family', 'Explorar la familia')} ↓</a></div>
    ${data.places.length ? `<div class="globe-host"><canvas aria-label="${tr('Drag to rotate the globe', 'Arrastra para girar el globo')}"></canvas>
    ${data.places.map((p, i) => `<button class="pin" data-pin="${i}">${i + 1}</button>`).join('')}</div>` : ''}
    </div>
    ${data.places.length ? `<div class="journey"><label class="folio">${tr('Migration atlas', 'Atlas migratorio')}
    <select id="fly">${data.places.map((p, i) => `<option value="${i}">${count(i + 1)} · ${safe(local(p.name))}</option>`).join('')}</select></label>
    <p id="place-note" aria-live="polite"></p></div>` : ''}</header>`
}

function family() {
  const p = byId.get(current)
  return `<section id="family"><div class="controls"><span class="folio">${tr('Chapter 01 · Family tree', 'Capítulo 01 · Árbol familiar')}</span>
    <label>${tr('Explore', 'Explorar')} <select id="person">${options(current)}</select></label>
    <button id="reset">${tr('Start over', 'Volver al inicio')}</button></div>
    <div class="spread"><figure class="fan-column">${fan()}<figcaption>${p.parents.length ?
      tr('Choose an ancestor to see their branch.', 'Elige un antepasado para ver su rama.') :
      tr('No earlier generation recorded.', 'No consta una generación anterior.')}</figcaption></figure>
    <article aria-live="polite"><span class="folio">${dates(p)}</span><h2 tabindex="-1" id="selected">${name(p.id)}</h2>
    <p>${safe(local(p.bio))}</p><small>${safe(p.source ?? '')}</small></article></div></section>
    ${people.length > 1 ? `<section class="spread" id="kin"><div><span class="folio">${tr('Path finder', 'Buscar parentesco')}</span>
    <h2>${tr('Relationship ladder', 'Línea de parentesco')}</h2>
    <label>${name(current)} ${tr('to', 'a')} <select id="target">${options(target)}</select></label></div>
    <div id="route" aria-live="polite">${ladder()}</div></section>` : ''}`
}

function bindFamily() {
  document.querySelector('#person').onchange = event => selectPerson(event.target.value)
  document.querySelector('#reset').onclick = () => selectPerson(people[0].id)
  const targetSelect = document.querySelector('#target')
  if (targetSelect) {
    targetSelect.onchange = event => {
      target = event.target.value
      document.querySelector('#route').innerHTML = ladder()
    }
  }
}

function render() {
  document.documentElement.lang = lang
  disposeGlobe?.()
  const page = document.querySelector('#page')
  const contribution = page.querySelector('footer details')
  page.innerHTML = `<nav><div class="controls"><a class="brand" href="#family">${tr('Family archive', 'Archivo familiar')}</a>
    <a href="atlas.html">Atlas</a>
    ${data.plates.length ? `<a href="#plates">${tr('Plates', 'Láminas')}</a>` : ''}
    ${people.length > 1 ? `<a href="#kin">${tr('Path finder', 'Parentesco')}</a>` : ''}
    <a href="book.html">${tr('Print book', 'Libro')}</a></div>
    <div class="controls"><label>${tr('Edition', 'Edición')} <select id="theme">
    <option value="classic-folio">Classic Folio</option><option value="vilna-press">Vilna Press</option>
    <option value="nordic-clay">Nordic Clay</option></select></label>
    ${bilingual ? `<button id="language" lang="${tr('es', 'en')}">${tr('Español', 'English')}</button>` : ''}</div></nav>
    ${masthead()}<main><div id="genealogy">${family()}</div>
    ${chapters()}
    ${data.plates.length ? `<section id="plates"><span class="folio">${tr('Primary scan reader', 'Lectura de documentos')}</span>${gallery()}</section>` : ''}
    <section><h2>${tr('Lifespan horizon', 'Vidas en el tiempo')}</h2>${horizon()}</section></main>
    <footer><a href="atlas.html">${tr('Open the offline atlas', 'Abrir el atlas sin conexión')}</a></footer>`
  if (location.protocol === 'https:' && !document.body.hasAttribute('data-showcase')) {
    window.mountIntake?.(page.querySelector('footer'), tr, contribution)
  }
  const theme = document.querySelector('#theme')
  theme.value = document.documentElement.dataset.theme
  theme.onchange = () => { document.documentElement.dataset.theme = theme.value }
  if (bilingual) document.querySelector('#language').onclick = () => {
    lang = tr('es', 'en')
    render()
    document.querySelector('#language').focus()
  }
  bindFamily()
  bindGallery()
  if (data.places.length) {
    const host = document.querySelector('.globe-host')
    const fly = document.querySelector('#fly')
    const pins = [...host.querySelectorAll('button')]
    for (const [i, pin] of pins.entries()) {
      pin.title = local(data.places[i].name)
      pin.setAttribute('aria-label', pin.title)
    }
    disposeGlobe = mountGlobe(host, data.places, i => {
      activeStop = i
      fly.value = i
      document.querySelector('#place-note').textContent = local(data.places[i].note)
    }, activeStop)
    fly.onchange = () => pins[+fly.value].click()
  }
}

function selectPerson(id) {
  if (!byId.has(id)) return
  current = id
  document.querySelector('#genealogy').innerHTML = family()
  bindFamily()
  document.querySelector('#selected').focus()
}
document.addEventListener('click', event => {
  const link = event.target.closest('a[href^="#"]')
  if (link && byId.has(link.getAttribute('href').slice(1))) {
    event.preventDefault()
    selectPerson(link.getAttribute('href').slice(1))
  }
})
render()
