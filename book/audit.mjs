import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { decodeEntities } from '../gates/redact.mjs'

export function auditHTML(html) {
  if (/data-checked\s*=/i.test(html)) throw new Error('Book must not contain a preset layout result')
  const sheets = [...html.matchAll(/<article class="sheet">([\s\S]*?)<\/article>/g)]
  if (!sheets.length || !/@page\s*\{\s*size\s*:\s*letter\b/i.test(html) ||
    !/\.sheet\s*\{\s*break-after\s*:\s*page\b/.test(html) || !html.includes('height: 11in') ||
    !html.includes('width: 8.5in') || !html.includes('@page { margin: 0 }')) {
    throw new Error('Missing US Letter page geometry or breaks')
  }
  const length = fragment => [...decodeEntities(fragment.replace(/<[^>]*>/g, ''))].length
  for (const [i, [, sheet]] of sheets.entries()) {
    const headings = [...sheet.matchAll(/<h[12]\b[^>]*>(.*?)<\/h[12]\s*>/gis)]
    if (length(sheet) > 1950 || headings.some(([, text]) => length(text) > 120) || /<img(?! src="data:image\/)/.test(sheet)) {
      throw new Error(`Page ${i + 1} exceeds the print budget or uses an external plate`)
    }
  }
  return sheets.length
}

export function measured(dom, pages) {
  if (dom.match(/<body\b[^>]*\sdata-checked="([0-9]+)"/)?.[1] !== String(pages)) return false
  let result
  new HTMLRewriter().on('body', {
    element(body) { result ??= body.getAttribute('data-checked') === String(pages) }
  }).transform(dom)
  return result === true
}

export function chrome(args) {
  const configured = process.env.CHROME_BIN
  const executable = configured ? Bun.which(configured) || configured :
    ['chromium', 'chromium-browser', 'google-chrome'].map(x => Bun.which(x)).find(Boolean)
      || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
  if (!existsSync(executable)) throw new Error('Set CHROME_BIN to a Chromium executable')
  const profile = mkdtempSync(join(tmpdir(), 'heirloom-print-'))
  try {
    const result = Bun.spawnSync([executable, '--headless', '--disable-background-networking', '--disable-sync',
      '--no-first-run', '--disable-extensions', '--use-mock-keychain', '--password-store=basic',
      '--host-resolver-rules=MAP * ~NOTFOUND', `--user-data-dir=${profile}`, ...args], { timeout: 45000, maxBuffer: 64 * 1024 * 1024 })
    if (result.exitCode !== 0) throw new Error('Chromium could not complete the print check')
    return result.stdout.toString()
  } finally {
    rmSync(profile, { recursive: true, force: true })
  }
}

export function auditLayout(path) {
  const url = pathToFileURL(resolve(path)).href
  const expected = auditHTML(readFileSync(path, 'utf8'))
  const dom = chrome(['--window-size=1200,1200', '--virtual-time-budget=1500', '--dump-dom', `${url}#audit`])
  if (!measured(dom, expected)) throw new Error('Chromium detected overflow, an unreadable image or a missing page')
}

if (import.meta.main) {
  const path = Bun.argv[2] || 'dist/book.html'
  auditLayout(path)
  console.log('Book fits US Letter')
}
