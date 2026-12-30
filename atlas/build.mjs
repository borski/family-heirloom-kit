import { join } from 'node:path'
import { css, decimal, en, escape, load, options, read, render, script } from '../lib/archive.mjs'
import { stagePublication } from '../swarm/verify-wave.mjs'
import { checkProse } from '../gates/prose-hygiene.mjs'
import { atlasProjection, checkHTML } from '../gates/redact.mjs'

const street = 'https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer'

function tile({ lat, lon }) {
  const zoom = 13
  const count = 2 ** zoom
  const phi = Math.max(-85, Math.min(85, lat)) * Math.PI / 180
  const x = Math.min(count - 1, Math.floor((lon + 180) / 360 * count))
  const y = Math.floor((1 - Math.asinh(Math.tan(phi)) / Math.PI) / 2 * count)
  return `${street}/tile/${zoom}/${y}/${x}`
}

const coordinate = value => (Math.sign(value) * Math.round(Math.abs(value) * 1e6) / 1e6).toFixed(6)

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
    coordinate(360 + (x[i] - (left + right) / 2) * scale),
    coordinate(190 + (y[i] - (top + bottom) / 2) * scale)
  ])
  return render('atlas/route.html', {
    Points: points.join(' '),
    Markers: points.map(([x, y], i) => render('atlas/point.html', {
      X: x, Y: y, Name: escape(en(places[i].name)), Number: i + 1
    })).join('')
  })
}

export function buildAtlas(config, loaded) {
  return stagePublication(config, stage => {
    const data = loaded ?? load(config)
    // Match Go's prose gate on the redacted source, never withheld stories.
    const source = data.archive
    checkProse(source, config.voice)
    return writeAtlas(config, stage, data)
  })
}

async function writeAtlas(config, stage, { archive, source }) {
  const { places } = archive
  const scene = archive.plates.find(p => p.role === 'scene')
  const layout = read('atlas/atlas.html')
  const stop = places.length ? read('atlas/stop.html') : ''
  const fields = {
    Theme: config.theme, CSS: css('atlas/atlas.css'), Title: escape(en(archive.title)), Route: vector(places), Street: street,
    Photo: scene ? render('book/photo.html', { Image: escape(scene.src), Caption: escape(en(scene.caption)) }) : ''
  }
  const page = (template, stopTemplate) => render('atlas/atlas.html', {
    ...fields,
    Stops: places.map((place, i) => render('atlas/stop.html', {
      Number: String(i + 1).padStart(2, '0'), Day: place.day ?? 1, Region: escape(place.region ?? ''),
      Name: escape(en(place.name)), Lat: decimal(place.lat), Lon: decimal(place.lon), Note: escape(en(place.note)), Tile: tile(place)
    }, stopTemplate)).join('')
  }, template)
  const html = page(layout, stop)
  const js = script(source, 'site/vendor/land.js') + '\n' + script(source, 'atlas/atlas.js') + '\n'
  const projected = atlasProjection('atlas/atlas.html', layout)
  const audit = projected === layout ? html : page(projected, atlasProjection('atlas/stop.html', stop))
  checkHTML(audit, source, undefined, archive.plates)
  await Bun.write(join(stage, 'atlas.html'), html)
  await Bun.write(join(stage, 'atlas.js'), js)
}

if (import.meta.main) await buildAtlas(options())
