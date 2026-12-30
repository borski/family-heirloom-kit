import { createHash } from 'node:crypto'
import { mkdtempSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { build } from '../site/build.mjs'
import { chrome, measured } from '../book/audit.mjs'
import { options, root } from '../lib/archive.mjs'

// Execute in a disposable copy of the demo. No browser driver or HTTP server.
function exercise() {
  const $ = selector => document.querySelector(selector)
  function check(condition, step) {
    if (!condition) throw new Error(step)
  }
  function change(selector, value) {
    const field = $(selector)
    field.value = value
    field.dispatchEvent(new Event('change'))
  }
  function checkFan(size) {
    const chart = $('.fan')
    check(chart.querySelectorAll('a').length === size, 'fan branches')
    const box = chart.getBBox()
    const view = chart.viewBox.baseVal
    check(box.x >= view.x && box.y >= view.y && box.x + box.width <= view.x + view.width &&
      box.y + box.height <= view.y + view.height, 'fan clipping')
  }
  function checkPins(pins) {
    const markers = pins.map(pin => pin.transform.baseVal.getItem(0).matrix)
    check(markers.every(({ e, f }, i) => e >= 24 && e <= 696 && f >= 24 && f <= 356 &&
      markers.slice(i + 1).every(p => Math.hypot(e - p.e, f - p.f) >= 36)), 'distinct markers')
  }
  try {
    if ($('#layer')) {
      check($('#land').getAttribute('d').length > 10000 && !$('#tiles image'), 'offline land')
      check($('#layer').options.length === 4, 'tile options')
      const pins = [...document.querySelectorAll('#pins g')]
      check(pins.length === 6, 'itinerary pins')
      checkPins(pins)
      // Inspect tile selection without ever sending a location to a map provider.
      const set = SVGImageElement.prototype.setAttribute
      const requests = []
      SVGImageElement.prototype.setAttribute = function (name, value) {
        if (name === 'href') requests.push(value)
        else set.call(this, name, value)
      }
      for (const layer of ['World_Street_Map', 'World_Topo_Map', 'World_Imagery']) {
        requests.length = 0
        change('#layer', layer)
        const prefix = `https://server.arcgisonline.com/ArcGIS/rest/services/${layer}/MapServer/tile/`
        check(requests.length && requests.every(url => url.startsWith(prefix)), 'selected tiles')
        window.dispatchEvent(new Event('beforeprint'))
        check(!$('#tiles image') && $('#land').getAttribute('d') === coastline, 'offline print')
        window.dispatchEvent(new Event('afterprint'))
        $('#tiles image').dispatchEvent(new Event('error'))
        check($('#layer').value === '' && $('#land').getAttribute('d') === coastline, 'tile fallback')
      }
      SVGImageElement.prototype.setAttribute = set
      change('#day', '2')
      check(document.querySelectorAll('li:not([hidden])').length === 2, 'driving days')
      change('#region', 'Biscay')
      check($('#count').textContent === 'No matching stops', 'empty region')
      change('#day', '')
      $('#search').value = 'getxo'
      $('#search').dispatchEvent(new Event('input'))
      check($('#count').textContent === '1 stop' && $('li.selected .place').textContent === 'Getxo', 'place search')
      check(document.documentElement.scrollWidth <= innerWidth, 'atlas horizontal overflow')
      // Check coincident stops and adjacent clusters near the map's edge.
      visible = Array.from({ length: 100 }, () => ({ pin: pins[0].cloneNode(true) }))
      spider(visible.map((_, i) => [105 + (i % 3) * 2, 62.5 + (i % 2) * 2]))
      checkPins(visible.map(stop => stop.pin))
      // Far beyond the spiral's reach, the fallback must clamp both axes.
      spider([[-2000, -2000], [2000, 2000]])
      checkPins(visible.slice(0, 2).map(stop => stop.pin))
      document.body.dataset.result = 'pass'
      return
    }
    check(safe(`"'<>&`) === '&quot\x3b&#39\x3b&lt\x3b&gt\x3b&amp\x3b', 'safe HTML and attribute text')
    check($('nav a[href="#kin"]') && $('#kin'), 'multi-person navigation')
    check(document.querySelectorAll('.horizon').length === 12, 'dates')
    checkFan(10)
    check(!$('#page').textContent.includes('Demo Finch'), 'privacy')
    check($('.chapter h2').textContent === 'A trunk at the landing' && $('.chapter img').naturalWidth, 'chapter')
    check($('.chapter .folio').textContent === 'Chapter 02', 'book chapter numbering')
    check($('.globe-host').dataset.mode === (innerWidth < 600 ? 'map' : 'globe'), 'WebGL or fallback')
    change('#fly', '4')
    check($('[data-pin="4"]').getAttribute('aria-pressed') === 'true' && $('#place-note').textContent.includes('ferry'), 'flight')
    change('#person', 'p2')
    change('#target', 'p3')
    check($('#route').textContent.includes('Spouse') && $('#route').textContent.includes('Not assessed'), 'spouse')
    $('#reset').click()
    change('#target', 'p8')
    check($('.weak').textContent.includes('Uncertain'), 'weakest link')
    change('#theme', 'vilna-press')
    check(document.documentElement.dataset.theme === 'vilna-press', 'theme')
    $('[data-box="1"]').click()
    check($('.notes').textContent.includes('Last Permanent Residence'), 'selected annotation')
    $('#language').click()
    check(document.documentElement.lang === 'es' && $('h1').textContent.startsWith('La familia'), 'language')
    check($('#fly').value === '4' && $('.pin[aria-pressed="true"]').dataset.pin === '4' &&
      $('#place-note').textContent.includes('Toma el ferry'), 'translated stop')
    check($('.reader .active').dataset.box === '1' && $('.notes').textContent.includes('residencia permanente'), 'translated annotation')
    $('.fan a').dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
    check($('#selected').textContent.includes('Tomás'), 'chart selection')
    $('#reset').click()
    change('#target', 'p8')
    check(document.querySelectorAll('#route li').length === 4, 'path')
    $('[data-pick="1"]').click()
    check($('.reader .active').dataset.box === '0' && $('.notes').textContent.includes('Carta costera'), 'second plate')
    $('#gallery a[href="#p12"]').click()
    check($('#selected').textContent === 'Hugo Álvarez', 'linked plate subject')
    $('[data-pick="0"]').click()
    check([...document.images].every(img => img.naturalWidth > 0), 'unreadable plate')
    check(document.documentElement.scrollWidth <= innerWidth, 'horizontal overflow')
    check(!$('#intake') && typeof window.mountIntake === 'function', 'offline intake')
    for (const width of [0, 1, 2]) {
      // A root alone, a single deep line and a full six-generation fan.
      for (let i = 0; i < 127; i++) {
        const id = `g${i}`
        const parents = i < 63 ? [`g${2 * i + 1}`, `g${2 * i + 2}`].slice(0, width) : []
        byId.set(id, { id, name: 'LongGivenName', parents })
      }
      current = 'g0'
      $('.fan').outerHTML = fan()
      checkFan([0, 6, 126][width])
    }
    people.splice(1)
    current = people[0].id
    render()
    check(!$('#kin') && !$('nav a[href="#kin"]'), 'single-person navigation')
    document.body.dataset.result = 'pass'
  } catch (error) {
    document.body.dataset.result = error.message
  }
}

async function exerciseIntake() {
  const $ = selector => document.querySelector(selector)
  const form = $('#intake')
  $('footer details').open = true
  $('#intake textarea').value = 'A draft <story> & notes'
  $('#intake input[type=checkbox]').checked = true
  for (const label of ['Colaborar', 'Contribute']) {
    $('#language').click()
    if ($('#intake') !== form || !$('footer details').open || $('footer summary').textContent !== label ||
      $('#intake textarea').value !== 'A draft <story> & notes' || !$('#intake input[type=checkbox]').checked) return
  }
  // No network. Hold a mocked response open across a language switch.
  let finish
  window.fetch = () => new Promise(resolve => { finish = () => resolve({ status: 202 }) })
  const controls = [...form.querySelectorAll('input, textarea, button')]
  form.requestSubmit()
  $('#language').click()
  if ($('#intake') !== form || controls.length !== 4 || !controls.every(c => c.disabled)) return
  finish()
  await Promise.resolve()
  if (controls.some(c => c.disabled) || $('#intake textarea').value || $('#intake input[type=checkbox]').checked) return
  document.body.dataset.result = 'pass'
}

const dir = mkdtempSync(join(root, '.checks-browser-'))
try {
  await build(options(['--out', dir, '--theme', 'nordic-clay', '--voice', 'personal', '--pdf']))
  const hashes = JSON.parse(readFileSync(join(dir, '.heirloom-build.json'), 'utf8'))
  for (const name of ['archive.json', 'book.html', 'book.pdf']) {
    const path = name === 'archive.json' ? join(root, 'examples/demo-family', name) : join(dir, name)
    if (hashes[name] !== createHash('sha256').update(readFileSync(path)).digest('hex')) throw new Error(`Digest mismatch: ${name}`)
  }
  for (const file of readdirSync(dir)) {
    if ((statSync(join(dir, file)).mode & 0o777) !== 0o600) throw new Error(`Permissions on ${file}`)
  }
  const book = pathToFileURL(join(dir, 'book.html')).href
  const audit = chrome(['--window-size=1200,1200', '--virtual-time-budget=1500', '--dump-dom', `${book}#audit`])
  if (!measured(audit, 14) || audit.includes('data:image/')) throw new Error('Expected compact book measurement')
  if (!readFileSync(join(dir, 'book.html'), 'utf8').includes('data:image/')) throw new Error('Lost inline plates')
  for (const file of ['index.html', 'atlas.html']) {
    const path = join(dir, file)
    const original = readFileSync(path, 'utf8')
    writeFileSync(path, original.replace('</body>', `<script>window.addEventListener('load', ${exercise})</script></body>`))
    for (const width of [390, 1280]) {
      const gpu = width === 390 ? ['--disable-webgl'] : ['--use-angle=swiftshader', '--enable-unsafe-swiftshader']
      const dom = chrome([...gpu, `--window-size=${width},960`, '--virtual-time-budget=1500', '--dump-dom', pathToFileURL(path).href])
      const result = dom.match(/<body data-result="([^"]*)"/)?.[1]
      if (result !== 'pass') throw new Error(`${file} at ${width}px: ${result ?? 'no result'}`)
    }
  }
  const path = join(dir, 'index.html')
  const mono = readFileSync(path, 'utf8').replace(/"es":/g, '"untranslated":')
    .replace(/<script>window.addEventListener\('load', [\s\S]*?<\/script>/, '')
  writeFileSync(path, mono)
  const dom = chrome(['--disable-webgl', '--dump-dom', pathToFileURL(path).href])
  if (!dom.includes('id="person"') || dom.includes('id="language"')) throw new Error('Monolingual viewer')
  // Simulate the private HTTPS gate in the disposable copy with a mocked fetch.
  const viewer = join(dir, 'viewer.js')
  writeFileSync(viewer, readFileSync(viewer, 'utf8').replace("location.protocol === 'https:'", "location.protocol === 'file:'"))
  writeFileSync(path, mono.replace(/"untranslated":/g, '"es":')
    .replace('</body>', `<script>window.addEventListener('load', ${exerciseIntake})</script></body>`))
  const intake = chrome(['--disable-webgl', '--dump-dom', pathToFileURL(path).href])
  if (!intake.includes('<body data-result="pass"')) throw new Error('Language toggle lost intake state')
  console.log('Globe, fallback, viewer, atlas, modes, measured layout and Letter PDF passed')
} finally {
  rmSync(dir, { recursive: true, force: true })
}
