import { expect, test } from 'bun:test'
import { mkdtempSync, readdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { root } from '../lib/archive.mjs'

function run(cwd, ...cmd) {
  const result = Bun.spawnSync(cmd, { cwd })
  if (result.exitCode !== 0) throw new Error(`${cmd.join(' ')}: ${result.stderr}`)
}

test('Go verifies the Bun edition and both executables produce identical files', () => {
  const dir = mkdtempSync(join(root, '.checks-parity-'))
  const cli = join(dir, 'heirloom')
  try {
    run(root, 'go', 'build', '-o', cli, './cmd/heirloom')
    for (const [fixture, theme, voice] of [['demo', 'vilna-press', 'personal'], ['names', 'nordic-clay', 'chronicle']]) {
      const project = join(dir, fixture)
      run(dir, cli, 'init', fixture)
      if (fixture === 'names') {
        writeFileSync(join(project, 'archive.json'), JSON.stringify({
          title: 'The pier & the station', privateTerms: ['שרה', 'أحمد', 'Иванова', 'Фёдор', 'Фёдор Королёв'],
          people: [{ id: 'a', name: 'Eva', living: false, bio: 'שָׂרָה, أحـمد, Ива́нова. Федор, Фе\u0308дор, Федор Королев, احمد.', spouses: ['b'] },
            { id: 'b', name: 'Rita', living: true }],
          places: [{ name: 'Harbor', note: 'Heritage road trip', approved: true, lat: .00001, lon: -1.23e-8 }]
        }))
      }
      const flags = [`--theme=${theme}`, `--voice=${voice}`]
      run(project, process.execPath, join(root, 'site/build.mjs'), '--input', 'archive.json', ...flags)
      run(project, cli, 'verify', `--voice=${voice}`)
      const bun = join(project, 'bun-edition')
      const go = join(project, 'dist')
      renameSync(go, bun)
      run(project, cli, 'build', ...flags)
      if (fixture === 'names') {
        expect(readFileSync(join(go, 'index.html'), 'utf8')).toContain('[private], [private], [private]. [private], [private], [private], [private].')
      }
      const files = readdirSync(bun).sort()
      expect(files).toContain('.heirloom-build.json')
      expect(files).toEqual(readdirSync(go).sort())
      for (const name of files) {
        const same = readFileSync(join(bun, name)).equals(readFileSync(join(go, name)))
        expect(same, `${fixture}/${name}`).toBe(true)
      }
    }
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}, 180000)
