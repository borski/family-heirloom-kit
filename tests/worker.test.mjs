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
    QUARANTINE: {
      async list() { return { keys: writes, list_complete: true } },
      async put(...args) { writes.push(args) }
    }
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
  for (const path of ['/atlas.html', '/atlas', '/atlas.js', '/globe.js', '/index.html']) {
    expect((await send(path)).status).toBe(401)
    const response = await send(path, { headers: auth })
    const csp = response.headers.get('Content-Security-Policy')
    expect(csp.includes('https://server.arcgisonline.com')).toBe(['/atlas', '/atlas.html'].includes(path))
    expect(csp).toContain("default-src 'self'")
    expect(csp).toContain("form-action 'self'")
    expect(response.headers.get('Referrer-Policy')).toBe('no-referrer')
  }
})

test('dotfiles and build metadata never reach assets, even with full-tree exposure', async () => {
  const { send, auth, env, assets } = fixture()
  env.EXPOSE_FULL_TREE = 'true'
  for (const path of ['/.heirloom-build.json', '/%2Eheirloom-build.json', '/.hidden', '/sub/.private/file', '/sub%2F%2Ehidden']) {
    expect((await send(path)).status).toBe(404)
    for (const method of ['GET', 'HEAD']) expect((await send(path, { headers: auth, method })).status).toBe(404)
  }
  expect(assets).toBeEmpty()
})

test('HSTS and same-origin resource policy cover assets, authentication failures and uploads', async () => {
  const { send, auth, upload } = fixture()
  for (const response of [await send('/'), await send('/', { headers: auth }), await upload('note'), await upload('')]) {
    expect(response.headers.get('Strict-Transport-Security')).toBe('max-age=63072000\x3b includeSubDomains')
    expect(response.headers.get('Cross-Origin-Resource-Policy')).toBe('same-origin')
  }
})

test('full tree, clean URL and GEDCOM require explicit exposure even after authentication', async () => {
  const { send, env, auth, assets } = fixture()
  for (const path of ['/full.html', '/full', '/full/', '/%66ull.html', '/family.ged', '/family.ged?download=1',
    '/nested%5Cfull', '/nested%5Cfull.html', '/nested%5cfamily.ged', '/family.ged%5C', '/nested%5CFULL.HTML%5C/']) {
    for (const method of ['HEAD', 'GET']) expect((await send(path, { headers: auth, method })).status).toBe(404)
  }
  env.EXPOSE_FULL_TREE = true
  expect((await send('/full', { headers: auth })).status).toBe(404)
  expect(assets).toBeEmpty()
  env.EXPOSE_FULL_TREE = 'true'
  for (const path of ['/full.html', '/full', '/family.ged']) {
    expect((await send(path)).status).toBe(401)
    expect((await send(path, { headers: auth })).status).toBe(200)
  }
})

test('malformed UTF-8, NULs and blank text never reach quarantine', async () => {
  const { upload, writes } = fixture()
  for (const bytes of [new Uint8Array([0xc3, 0x28]), new Uint8Array([65, 0, 66]), '  ']) {
    expect((await upload(bytes)).status).toBe(400)
  }
  expect(writes).toBeEmpty()
})

test('quarantine enforces the pending limit across KV pages and fails closed without a listing', async () => {
  const { env, upload, writes } = fixture()
  let count = 198
  env.QUARANTINE.list = async ({ prefix, limit, cursor }) => {
    expect(prefix).toBe('pending/')
    expect(limit).toBe(200)
    if (!cursor) return { keys: Array(count), list_complete: false, cursor: 'next' }
    return { keys: [{}], list_complete: true }
  }
  expect((await upload('one')).status).toBe(202)
  count++
  expect((await upload('two')).status).toBe(429)
  delete env.QUARANTINE.list
  expect((await upload('three')).status).toBe(503)
  expect(writes).toHaveLength(1)
})

test('intake checks the selected photo before attempting a request', async () => {
  const sent = []
  const source = await Bun.file(new URL('../site/intake.js', import.meta.url)).text()
  const mount = new Function('fetch', `${source}\nreturn mountIntake`)(async (_, request) => {
    sent.push(request.body)
    return { status: 202 }
  })
  const controls = { input: { files: [] }, textarea: { value: '' }, output: {}, button: {} }
  const form = { querySelector: key => controls[key], querySelectorAll: () => Object.values(controls), reset() {} }
  mount({ insertAdjacentHTML() {}, querySelector: () => form }, en => en)
  for (const [type, size] of [['image/gif', 12], ['image/png', 0], ['image/jpeg', 5242881], ['image/png', 5242880]]) {
    controls.input.files = [{ type, size }]
    await form.onsubmit({ preventDefault() {} })
  }
  expect(sent).toEqual([{ type: 'image/png', size: 5242880 }])
})

test('intake and Worker use the same 64 KiB UTF-8 story limit', async () => {
  const { upload, writes } = fixture()
  const source = await Bun.file(new URL('../site/intake.js', import.meta.url)).text()
  const sent = []
  const mount = new Function('fetch', `${source}\nreturn mountIntake`)(async (_, request) => {
    sent.push(request.body)
    return { status: 202 }
  })
  const controls = { input: { files: [] }, textarea: { value: '' }, output: {}, button: {} }
  const form = { querySelector: key => controls[key], querySelectorAll: () => Object.values(controls), reset() {} }
  mount({ insertAdjacentHTML(_, html) { expect(html).not.toContain('maxlength') }, querySelector: () => form }, en => en)
  for (const story of ['a'.repeat(65536), 'é'.repeat(32768), '𠮷'.repeat(16384)]) {
    controls.textarea.value = story
    await form.onsubmit({ preventDefault() {} })
    expect(sent.pop()).toBe(story)
    expect((await upload(new TextEncoder().encode(story))).status).toBe(202)
    controls.textarea.value += ' '
    await form.onsubmit({ preventDefault() {} })
    expect(sent).toBeEmpty()
    expect(controls.output.textContent).toContain('64 KiB')
    expect((await upload(new TextEncoder().encode(story + ' '))).status).toBe(413)
  }
  expect(writes).toHaveLength(3)
})

test('intake locks the draft, file and consent until success or failure settles', async () => {
  const source = await Bun.file(new URL('../site/intake.js', import.meta.url)).text()
  for (const status of [202, 503]) {
    let finish
    let requests = 0
    let resets = 0
    const mount = new Function('fetch', `${source}\nreturn mountIntake`)(() => {
      requests++
      return new Promise(resolve => { finish = () => resolve({ status }) })
    })
    const fields = { input: { files: [] }, consent: { checked: true }, textarea: { value: 'Draft' }, button: {} }
    const controls = Object.values(fields)
    const form = {
      querySelector: key => fields[key] ?? {},
      querySelectorAll: selector => {
        expect(selector).toBe('input, textarea, button')
        return controls
      },
      reset() { resets++ }
    }
    mount({ insertAdjacentHTML() {}, querySelector: () => form }, en => en)
    const event = { preventDefault() {} }
    const submitted = form.onsubmit(event)
    expect(controls.every(c => c.disabled)).toBe(true)
    await form.onsubmit(event)
    expect(requests).toBe(1)
    expect(resets).toBe(0)
    finish()
    await submitted
    expect(resets).toBe(status === 202 ? 1 : 0)
    expect(controls.every(c => !c.disabled)).toBe(true)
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
