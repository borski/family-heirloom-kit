const encoder = new TextEncoder()
const limit = 5 * 1024 * 1024
const security = {
  'Cache-Control': 'private, no-store',
  'Cross-Origin-Resource-Policy': 'same-origin',
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'no-referrer',
  'Strict-Transport-Security': 'max-age=63072000\x3b includeSubDomains'
}

function reply(status, text, headers = {}) {
  return new Response(text, { status, headers: { ...security, ...headers } })
}

async function authenticated(request, secret) {
  const auth = request.headers.get('Authorization') || ''
  if (!auth.startsWith('Basic ') || auth.length > 4096) return false
  let credentials
  try {
    credentials = atob(auth.slice(6))
  } catch {
    return false
  }
  const key = await crypto.subtle.generateKey({ name: 'HMAC', hash: 'SHA-256' }, false, ['sign', 'verify'])
  const signature = await crypto.subtle.sign('HMAC', key, encoder.encode(`family:${secret}`))
  return crypto.subtle.verify('HMAC', key, signature, encoder.encode(credentials))
}

async function atCapacity(store) {
  let count = 0
  let cursor
  do {
    const page = await store.list({ prefix: 'pending/', limit: 200, cursor })
    count += page.keys.length
    if (count >= 200) return true
    if (page.list_complete) return false
    if (!page.cursor || page.cursor === cursor) throw new Error('Incomplete quarantine listing')
    cursor = page.cursor
  } while (cursor)
}

async function quarantine(request, env, origin) {
  if (request.method !== 'POST') return reply(405, 'POST required')
  if (!env.QUARANTINE?.put || !env.QUARANTINE.list) return reply(503, 'Intake unavailable')
  if (request.headers.get('Origin') !== origin || request.headers.get('X-Owner-Consent') !== 'yes') {
    return reply(403, 'Same origin and owner consent required')
  }
  const size = Number(request.headers.get('Content-Length'))
  const type = request.headers.get('Content-Type')?.split(String.fromCharCode(59))[0]
  if (!['image/jpeg', 'image/png', 'text/plain'].includes(type)) return reply(415, 'Unsupported upload')
  if (!Number.isSafeInteger(size) || size < 1 || size > (type === 'text/plain' ? 65536 : limit)) {
    return reply(413, 'Missing or invalid size')
  }
  const bytes = new Uint8Array(size)
  let offset = 0
  for await (const chunk of request.body) {
    if (offset + chunk.length > size) return reply(413, 'Too large')
    bytes.set(chunk, offset)
    offset += chunk.length
  }
  if (offset !== size) return reply(400, 'Incomplete upload')
  if (type === 'image/jpeg' && !(bytes[0] === 255 && bytes[1] === 216 && bytes[2] === 255)) return reply(415, 'Expected JPEG')
  if (type === 'image/png' && ![137, 80, 78, 71, 13, 10, 26, 10].every((n, i) => bytes[i] === n)) return reply(415, 'Expected PNG')
  if (type === 'text/plain') {
    try {
      if (bytes.includes(0) || !new TextDecoder('utf-8', { fatal: true }).decode(bytes).trim()) return reply(400, 'Invalid story')
    } catch {
      return reply(400, 'Invalid UTF-8')
    }
  }
  if (await atCapacity(env.QUARANTINE)) return reply(429, 'Review pending contributions before adding more')
  await env.QUARANTINE.put(`pending/${crypto.randomUUID()}`, bytes.buffer, {
    metadata: { type, ownerConsent: true }, expirationTtl: 30 * 86400
  })
  return reply(202, 'Held for review')
}

export default {
  async fetch(request, env) {
    try {
      const url = new URL(request.url)
      const path = decodeURIComponent(url.pathname)
      if (/[\\/]\./.test(path)) return reply(404, 'Not found')
      if (url.protocol !== 'https:' || typeof env.PASSCODE !== 'string' ||
        !/^[\x21-\x7e]{16,128}$/.test(env.PASSCODE) || !env.ASSETS?.fetch) return reply(503, 'Archive unavailable')
      if (!await authenticated(request, env.PASSCODE)) {
        return reply(401, 'Authentication required', { 'WWW-Authenticate': 'Basic realm="Family archive"' })
      }
      if (url.pathname === '/upload') return await quarantine(request, env, url.origin)
      if (!['GET', 'HEAD'].includes(request.method)) return reply(405, 'Read only')
      if (env.EXPOSE_FULL_TREE !== 'true' && /[\\/](?:full(?:\.html)?|family\.ged)[\\/]*$/i.test(path)) {
        return reply(404, 'Not found')
      }
      const headers = new Headers(request.headers)
      headers.delete('Authorization')
      headers.delete('Cookie')
      const asset = await env.ASSETS.fetch(new Request(request.url, { method: request.method, headers }))
      const result = new Response(asset.body, asset)
      for (const [name, value] of Object.entries(security)) result.headers.set(name, value)
      result.headers.set('Content-Security-Policy', [
        "default-src 'self'", "img-src 'self' data:" + (/\/atlas(?:\.html)?$/.test(url.pathname) ? ' https://server.arcgisonline.com' : ''), "style-src 'self' 'unsafe-inline'",
        "object-src 'none'", "base-uri 'none'", "frame-ancestors 'none'", "form-action 'self'"
      ].join('\x3b '))
      return result
    } catch {
      return reply(503, 'Archive unavailable')
    }
  }
}
