import { chmodSync, lstatSync, mkdirSync, mkdtempSync, readdirSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'

const outputs = ['index.html', 'full.html', 'viewer.js', 'globe.js', '_worker.js', 'family.ged', 'book.html', 'book.pdf', '.heirloom-build.json', 'atlas.html', 'atlas.js']

export function writePrivate(path, data) {
  const dir = dirname(path)
  mkdirSync(dir, { recursive: true, mode: 0o700 })
  const stage = mkdtempSync(join(dir, '.checks-write-'))
  try {
    const file = join(stage, 'new')
    writeFileSync(file, data, { mode: 0o600 })
    renameSync(file, path)
  } finally {
    rmSync(stage, { recursive: true, force: true })
  }
}

// No live file is opened for writing. The caller finishes all gates, including
// Chromium and PDF inspection, before we replace any part of the edition.
export async function stageBuild(destination, prepare) {
  const out = resolve(destination)
  const info = lstatSync(out, { throwIfNoEntry: false })
  if (info && (!info.isDirectory() || readdirSync(out, { withFileTypes: true })
    .some(entry => !entry.isFile() || !outputs.includes(entry.name)))) {
    throw new Error('Choose a dedicated, empty output directory')
  }
  mkdirSync(dirname(out), { recursive: true, mode: 0o700 })
  const stage = mkdtempSync(join(dirname(out), '.checks-build-'))
  try {
    await prepare(stage)
    const files = readdirSync(stage)
    for (const name of files) chmodSync(join(stage, name), 0o600)
    mkdirSync(out, { recursive: true, mode: 0o700 })
    chmodSync(out, 0o700)
    for (const name of files) renameSync(join(stage, name), join(out, name))
    if (files.includes('book.html') && !files.includes('book.pdf')) rmSync(join(out, 'book.pdf'), { force: true })
  } finally {
    rmSync(stage, { recursive: true, force: true })
  }
}
