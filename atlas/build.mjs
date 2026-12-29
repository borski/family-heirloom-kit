import { join } from 'node:path'
import { css, en, escape, load, options } from '../lib/archive.mjs'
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
  return `<svg viewBox="0 0 720 380" role="img" aria-label="Numbered itinerary in geographic order, north up">
    <defs><pattern id="grid" width="40" height="40" patternUnits="userSpaceOnUse">
      <path d="M40 0H0V40" fill="none" stroke="currentColor" opacity=".3"/></pattern></defs>
    <rect width="720" height="380" fill="url(#grid)"/>
    <path d="M696 52V15L688 29M696 15L704 29" stroke="currentColor" fill="none"/>
    <text x="696" y="73" text-anchor="middle" fill="currentColor">N</text>
    <polyline points="${points.join(' ')}" fill="none" stroke="var(--accent)" stroke-width="3" stroke-dasharray="6 5"/>
    ${points.map(([px, py], i) => `<g transform="translate(${px} ${py})">
      <title>${escape(en(places[i].name))}</title><circle r="18" fill="var(--ink)"/>
      <text y="6" text-anchor="middle" fill="var(--paper)">${i + 1}</text></g>`).join('')}</svg>`
}

export async function buildAtlas(config, { archive, source } = load(config)) {
  const { places } = archive
  const html = `<!doctype html>
<html lang="en" data-theme="${config.theme}"><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="referrer" content="no-referrer"><title>Heritage road trip</title>
<style>${css()}
svg { width: 100% }
svg { max-height: 50vh }
li { margin-bottom: 1.5rem }
@page { size: letter }
</style>
<header><span class="folio">${escape(en(archive.title))}</span><h1>Heritage road trip</h1></header>
<main><figure>${vector(places)}<figcaption>Stops in visiting order. Lines connect locations, not roads.</figcaption></figure>
<ol>${places.map(place => `<li><strong>${escape(en(place.name))}</strong> · ${place.lat}, ${place.lon}
<br>${escape(en(place.note))} <a class="screen" href="${tile(place)}" rel="noreferrer">Street map tile (online)</a></li>`).join('')}</ol></main>
<footer class="screen"><small>Online tiles only: <a rel="noreferrer" href="${street}">Esri World_Street_Map</a>.
Sources: Esri, HERE, Garmin, USGS, Intermap, INCREMENT P, NRCan, Esri Japan, METI, Esri China (Hong Kong),
Esri Korea, Esri (Thailand), NGCC, © OpenStreetMap contributors and the GIS User Community.
Opening a tile shares its area with the provider.</small></footer></html>`
  assertCleanZeroLeak(html, source)
  await Bun.write(join(config.out, 'atlas.html'), html)
}

if (import.meta.main) await buildAtlas(options())
