import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'
import { build } from '../site/build.mjs'
import { chrome } from '../book/audit.mjs'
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
  try {
    check(document.querySelectorAll('.horizon').length === 12, 'dates')
    check(document.querySelectorAll('.fan a').length === 10, 'chart')
    check(!$('#page').textContent.includes('Demo Finch'), 'privacy')
    change('#theme', 'vilna-press')
    check(document.documentElement.dataset.theme === 'vilna-press', 'theme')
    $('#language').click()
    check(document.documentElement.lang === 'es' && $('h1').textContent.startsWith('La familia'), 'language')
    $('.fan a').dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
    check($('#selected').textContent.includes('Tomás'), 'chart selection')
    $('#reset').click()
    change('#target', 'p8')
    check(document.querySelectorAll('#route li').length === 4, 'path')
    $('[data-box="1"]').click()
    check($('.notes').textContent.includes('Rafael'), 'plate')
    check([...document.images].every(img => img.naturalWidth > 0), 'unreadable plate')
    check(document.documentElement.scrollWidth <= innerWidth, 'horizontal overflow')
    document.body.dataset.result = 'pass'
  } catch (error) {
    document.body.dataset.result = error.message
  }
}

const dir = mkdtempSync(join(root, '.checks-browser-'))
try {
  await build(options(['--out', dir, '--theme', 'nordic-clay', '--voice', 'personal', '--pdf']))
  const path = join(dir, 'index.html')
  const original = readFileSync(path, 'utf8')
  writeFileSync(path, original.replace('</body>', `<script>window.addEventListener('load', ${exercise})</script></body>`))
  for (const width of [390, 1280]) {
    const dom = chrome([`--window-size=${width},960`, '--virtual-time-budget=1500', '--dump-dom', pathToFileURL(path).href])
    const result = dom.match(/<body data-result="([^"]*)"/)?.[1]
    if (result !== 'pass') throw new Error(`Viewer at ${width}px: ${result ?? 'no result'}`)
  }
  console.log('Viewer interactions, measured layout and Letter PDF passed')
} finally {
  rmSync(dir, { recursive: true, force: true })
}
