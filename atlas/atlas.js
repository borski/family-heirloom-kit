const $ = selector => document.querySelector(selector)
const stops = [...document.querySelectorAll('li')].map((li, i) => ({
  li, pin: $('#pins').children[i], lat: +li.dataset.lat, lon: +li.dataset.lon,
  region: li.dataset.region, day: li.dataset.day, name: li.querySelector('.place').textContent
}))
const projection = (lon, lat) => [(lon + 180) / 360,
  (1 - Math.asinh(Math.tan(Math.max(-85, Math.min(85, lat)) * Math.PI / 180)) / Math.PI) / 2]
const key = text => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
const extent = values => [Math.min(...values), Math.max(...values)]
const offline = $('#legend').textContent
let visible = stops
let selected = stops[0]
let revision = 0

// Leave the geographic point fixed. Only the numbered disks move, with
// hairlines back to their true positions even for coincident family stops.
function spider(points) {
  const used = []
  for (const [i, [x, y]] of points.entries()) {
    const pin = visible[i].pin
    let a = x
    let b = y
    for (let n = 1; n <= 1500 && (a < 24 || a > 696 || b < 24 || b > 356 ||
      used.some(([u, v]) => Math.hypot(a - u, b - v) < 36)); n++) {
      const radius = 38 * Math.ceil(Math.sqrt(n / 7))
      a = x + radius * Math.cos(n * 2.4)
      b = y + radius * Math.sin(n * 2.4)
    }
    // A crowded map can exhaust the spiral. Keep even that last pin in view.
    a = Math.max(24, Math.min(696, a))
    b = Math.max(24, Math.min(356, b))
    used.push([a, b])
    pin.setAttribute('transform', `translate(${a} ${b})`)
    const line = document.createElementNS('http://www.w3.org/2000/svg', 'line')
    for (const [attr, value] of Object.entries({ x1: x, y1: y, x2: a, y2: b })) line.setAttribute(attr, value)
    $('#leaders').append(line)
  }
  $('polyline').setAttribute('points', points.join(' '))
}

function map(printing = false) {
  if (!stops.length) return
  const version = ++revision
  const service = printing ? '' : $('#layer').value
  const tiles = $('#tiles')
  $('#leaders').replaceChildren()
  tiles.replaceChildren()
  $('#legend').textContent = offline
  $('#land').setAttribute('d', coastline)
  if (!visible.length) {
    $('polyline').setAttribute('points', '')
    $('#land').setAttribute('transform', 'translate(360 190) scale(1.9)')
    return
  }
  if (!service) {
    const [west, east] = extent(visible.map(p => p.lon))
    const [south, north] = extent(visible.map(p => p.lat))
    const cos = Math.max(.12, Math.cos((south + north) * Math.PI / 360))
    const sy = Math.min(510 / Math.max(6, (east - west) * cos), 255 / Math.max(4, north - south))
    const sx = sy * cos
    const dx = 360 - (west + east) * sx / 2
    const dy = 190 + (north + south) * sy / 2
    $('#land').setAttribute('transform', `translate(${dx} ${dy}) scale(${sx} ${sy})`)
    spider(visible.map(p => [dx + p.lon * sx, dy - p.lat * sy]))
    return
  }
  // Layer selection enables online requests until you switch back to the offline layer.
  const coords = visible.map(p => projection(p.lon, p.lat))
  const [left, right] = extent(coords.map(p => p[0]))
  const [top, bottom] = extent(coords.map(p => p[1]))
  const z = Math.max(0, Math.min(14, Math.floor(Math.log2(Math.min(520 / (right - left), 265 / (bottom - top)) / 256))))
  const count = 2 ** z
  const size = count * 256
  const dx = 360 - (left + right) * size / 2
  const dy = 190 - (top + bottom) * size / 2
  $('#land').removeAttribute('d')
  $('#legend').textContent = `Esri · ${service.replaceAll('_', ' ')} · See map credits below.`
  for (let x = Math.floor(-dx / 256); x * 256 + dx < 720; x++) {
    for (let y = Math.max(0, Math.floor(-dy / 256)); y < count && y * 256 + dy < 380; y++) {
      const tile = document.createElementNS('http://www.w3.org/2000/svg', 'image')
      for (const [attr, value] of Object.entries({ x: x * 256 + dx, y: y * 256 + dy, width: 256, height: 256 })) {
        tile.setAttribute(attr, value)
      }
      tile.addEventListener('error', () => {
        if (version !== revision) return
        $('#layer').value = ''
        map()
        $('#legend').textContent = `Tiles unavailable. ${offline}`
      })
      tile.setAttribute('href', `https://server.arcgisonline.com/ArcGIS/rest/services/${service}/MapServer/tile/${z}/${y}/${(x % count + count) % count}`)
      tiles.append(tile)
    }
  }
  spider(coords.map(([x, y]) => [dx + x * size, dy + y * size]))
}

function select(stop) {
  selected = stop
  for (const p of stops) {
    p.li.classList.toggle('selected', p === stop)
    p.pin.classList.toggle('selected', p === stop)
    p.li.querySelector('.place').setAttribute('aria-pressed', p === stop)
  }
}

function filter() {
  const query = key($('#search').value.trim())
  visible = stops.filter(p => (!$('#region').value || p.region === $('#region').value) &&
    (!$('#day').value || p.day === $('#day').value) && key(p.li.textContent).includes(query))
  let previous
  for (const p of stops) {
    p.li.hidden = !visible.includes(p)
    p.pin.style.display = p.li.hidden ? 'none' : ''
    if (p.li.hidden) continue
    p.li.querySelector('.day').hidden = previous?.day === p.day && previous.region === p.region
    previous = p
  }
  $('#count').textContent = visible.length ? `${visible.length} ${visible.length === 1 ? 'stop' : 'stops'}` : 'No matching stops'
  select(visible.includes(selected) ? selected : visible[0])
  map()
}

for (const field of ['region', 'day']) {
  for (const value of new Set(stops.map(p => p[field]).filter(Boolean))) {
    $(`#${field}`).add(new Option(field === 'day' ? `Day ${value}` : value, value))
  }
  $(`#${field}`).onchange = filter
}
for (const p of stops) {
  p.pin.onclick = () => {
    select(p)
    p.li.querySelector('.place').focus({ preventScroll: true })
    p.li.scrollIntoView({ block: 'nearest' })
  }
  p.pin.onkeydown = event => {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault()
      p.pin.onclick()
    }
  }
  p.li.querySelector('.place').onclick = () => select(p)
}
$('#search').oninput = filter
$('#layer').onchange = () => map()
$('#print').onclick = () => window.print()
window.addEventListener('beforeprint', () => map(true))
window.addEventListener('afterprint', () => map())
filter()
