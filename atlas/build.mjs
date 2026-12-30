import { join } from 'node:path'
import { css, en, escape, load, options, render, script } from '../lib/archive.mjs'
import { stageBuild } from '../lib/output.mjs'
import { checkHTML } from '../gates/redact.mjs'

const street = 'https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer'

// Coordinates are bounded by 180. Only small fractions use exponent notation.
function decimal(value) {
  const [digits, exponent] = String(Math.abs(value)).split('e-')
  if (!exponent) return String(value)
  return (value < 0 ? '-' : '') + '0.' + '0'.repeat(Number(exponent) - 1) + digits.replace('.', '')
}

function tile({ lat, lon }) {
  const zoom = 13
  const count = 2 ** zoom
  const phi = Math.max(-85, Math.min(85, lat)) * Math.PI / 180
  const x = Math.min(count - 1, Math.floor((lon + 180) / 360 * count))
  const y = Math.floor((1 - Math.asinh(Math.tan(phi)) / Math.PI) / 2 * count)
  return `${street}/tile/${zoom}/${y}/${x}`
}

function vector(places) {
  if (!places.length) return '<p>No stops approved for publication.</p>'
  const cos = Math.max(.01, Math.cos(places[0].lat * Math.PI / 180))
  const x = places.map(p => p.lon * cos)
  const y = places.map(p => -p.lat)
  const left = Math.min(...x)
  const top = Math.min(...y)
  const right = Math.max(...x)
  const bottom = Math.max(...y)
  const scale = Math.min(610 / Math.max(right - left, .00001), 290 / Math.max(bottom - top, .00001))
  const points = places.map((_, i) => [
    (360 + (x[i] - (left + right) / 2) * scale).toFixed(6),
    (190 + (y[i] - (top + bottom) / 2) * scale).toFixed(6)
  ])
  return render('atlas/route.html', {
    Points: points.join(' '),
    Markers: points.map(([x, y], i) => render('atlas/point.html', {
      X: x, Y: y, Name: escape(en(places[i].name)), Number: i + 1
    })).join('')
  })
}

export async function buildAtlas(config, { archive, source } = load(config)) {
  const { places } = archive
  const scene = archive.plates.find(p => p.role === 'scene')
  const html = render('atlas/atlas.html', {
    Theme: config.theme, CSS: css('atlas/atlas.css'), Title: escape(en(archive.title)), Route: vector(places), Street: street,
    Photo: scene ? render('book/photo.html', { Image: escape(scene.src), Caption: escape(en(scene.caption)) }) : '',
    Stops: places.map((place, i) => render('atlas/stop.html', {
      Number: String(i + 1).padStart(2, '0'), Day: place.day ?? 1, Region: escape(place.region ?? ''),
      Name: escape(en(place.name)), Lat: decimal(place.lat), Lon: decimal(place.lon), Note: escape(en(place.note)), Tile: tile(place)
    })).join('')
  })
  const js = script(source, 'site/vendor/land.js') + '\n' + script(source, 'atlas/atlas.js') + '\n'
  checkHTML(html, source, undefined, archive.plates)
  await stageBuild(config.out, async stage => {
    await Bun.write(join(stage, 'atlas.html'), html)
    await Bun.write(join(stage, 'atlas.js'), js)
  })
}

if (import.meta.main) await buildAtlas(options())
