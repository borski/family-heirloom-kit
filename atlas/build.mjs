import { join } from 'node:path'
import { chmodSync } from 'node:fs'
import { css, en, escape, load, options, read, render } from '../lib/archive.mjs'
import { assertCleanZeroLeak } from '../gates/redact.mjs'

const street = 'https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer'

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
  const width = Math.max(...x) - left
  const height = Math.max(...y) - top
  const scale = Math.min(610 / (width || .00001), 290 / (height || .00001))
  const points = places.map((_, i) => [360 + (x[i] - left - width / 2) * scale, 190 + (y[i] - top - height / 2) * scale])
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
    Theme: config.theme, CSS: css() + read('atlas/atlas.css'), Title: escape(en(archive.title)), Route: vector(places), Street: street,
    Photo: scene ? render('book/photo.html', { Image: scene.src, Caption: escape(en(scene.caption)) }) : '',
    Stops: places.map((place, i) => render('atlas/stop.html', {
      Number: String(i + 1).padStart(2, '0'), Day: place.day ?? 1, Region: escape(place.region ?? ''),
      Name: escape(en(place.name)), Lat: place.lat, Lon: place.lon, Note: escape(en(place.note)), Tile: tile(place)
    })).join('')
  })
  const js = read('site/vendor/land.js') + '\n' + read('atlas/atlas.js')
  assertCleanZeroLeak([html, js], source)
  for (const [name, content] of [['atlas.html', html], ['atlas.js', js]]) {
    const path = join(config.out, name)
    await Bun.write(path, content)
    chmodSync(path, 0o600)
  }
}

if (import.meta.main) await buildAtlas(options())
