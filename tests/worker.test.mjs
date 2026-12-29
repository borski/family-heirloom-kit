import { expect, test } from 'bun:test'
import worker from '../site/worker/_worker.js'

const origin = 'https://archive.invalid'
function fixture() {
  const writes = []
  const assets = []
  const env = {
    PASSCODE: crypto.randomUUID(),
    ASSETS: {
      fetch(request) {
        assets.push(request)
        return new Response('viewer')
      }
    },
    QUARANTINE: { async put(...args) { writes.push(args) } }
  }
  const auth = { Authorization: `Basic ${btoa(`family:${env.PASSCODE}`)}` }
  const send = (url, options = {}) => worker.fetch(new Request(origin + url, options), env)
  const upload = (body, headers = {}) => send('/upload', { method: 'POST', body, headers: {
    ...auth, Origin: origin, 'X-Owner-Consent': 'yes', 'Content-Type': 'text/plain',
    'Content-Length': String(body.length), ...headers
  } })
  return { writes, assets, env, auth, send, upload }
}

test('missing credentials or configuration cannot expose a static asset', async () => {
  const { send, env, auth, assets } = fixture()
  expect((await send('/book.html')).status).toBe(401)
  expect((await send('/family.ged', { headers: { Authorization: 'Basic ???' } })).status).toBe(401)
  expect(assets).toBeEmpty()
  const page = await send('/', { headers: auth })
  expect(page.status).toBe(200)
  expect(page.headers.get('cache-control')).toContain('no-store')
  expect(assets[0].headers.has('Authorization')).toBe(false)
  delete env.PASSCODE
  expect((await send('/', { headers: auth })).status).toBe(503)
  expect(assets).toHaveLength(1)
})

test('only the gated atlas may load Esri imagery', async () => {
  const { send, auth } = fixture()
  for (const path of ['/atlas.html', '/atlas.js', '/globe.js', '/index.html']) {
    expect((await send(path)).status).toBe(401)
    const response = await send(path, { headers: auth })
    const csp = response.headers.get('Content-Security-Policy')
    expect(csp.includes('https://server.arcgisonline.com')).toBe(path === '/atlas.html')
    expect(csp).toContain("default-src 'self'")
    expect(response.headers.get('Referrer-Policy')).toBe('no-referrer')
  }
})

test('upload enforces origin, rights, size, type, quarantine and no retrieval', async () => {
  const { send, upload, writes, env, auth } = fixture()
  expect((await send('/upload', { method: 'POST' })).status).toBe(401)
  expect((await send('/upload', { headers: auth })).status).toBe(405)
  expect((await upload('note', { Origin: 'https://other.invalid' })).status).toBe(403)
  expect((await upload('note', { 'X-Owner-Consent': 'no' })).status).toBe(403)
  expect((await upload('note', { 'Content-Length': '9000000' })).status).toBe(413)
  expect((await upload('note', { 'Content-Type': 'image/png' })).status).toBe(415)
  expect(writes).toBeEmpty()
  expect((await upload('note')).status).toBe(202)
  const image = await Bun.file(new URL('../examples/demo-family/manifest.png', import.meta.url)).bytes()
  expect((await upload(image, { 'Content-Type': 'image/png' })).status).toBe(202)
  expect(writes[0][0]).toStartWith('pending/')
  expect(writes[0][2].expirationTtl).toBe(2592000)
  expect(writes[1][2].metadata.type).toBe('image/png')
  delete env.QUARANTINE
  expect((await upload('note')).status).toBe(503)
  expect(writes).toHaveLength(2)
})
