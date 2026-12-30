import { dlopen } from 'bun:ffi'
import { chmodSync, closeSync, constants, fchmodSync, fstatSync, lstatSync, mkdirSync, mkdtempSync, openSync, readdirSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'

const outputs = ['index.html', 'full.html', 'viewer.js', 'globe.js', '_worker.js', 'family.ged', 'book.html', 'book.pdf', '.heirloom-build.json', 'atlas.html', 'atlas.js']

// A shell redirect can reuse a file whose permissions predate the umask.
// Leave pipes and terminals alone, and keep stdout strictly JSON.
export function writeDraft(source) {
  const info = fstatSync(1)
  if (info.isFile()) {
    if (info.nlink > 1) throw new Error('Use a private draft file, not a hard link')
    fchmodSync(1, 0o600)
  }
  process.stdout.write(JSON.stringify(source, null, 2) + '\n')
}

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

// Use the same stable inode and advisory lock as the Go publisher. A
// nonblocking attempt also avoids deadlocking concurrent Bun builds.
function projectLock(dir) {
  const path = { darwin: '/usr/lib/libSystem.B.dylib', linux: 'libc.so.6' }[process.platform]
  if (!path) throw new Error('Project locking is not supported on this platform')
  const { O_CREAT, O_RDWR, O_NOFOLLOW, O_NONBLOCK } = constants
  const fd = openSync(join(dir, '.heirloom.lock'), O_CREAT | O_RDWR | O_NOFOLLOW | O_NONBLOCK, 0o600)
  try {
    const info = fstatSync(fd)
    if (!info.isFile() || info.nlink !== 1) throw new Error('Expected a regular project lock, not a link or device')
    const libc = dlopen(path, { flock: { args: ['int', 'int'], returns: 'int' } })
    try {
      const exclusive = 2
      const nonblocking = 4
      if (libc.symbols.flock(fd, exclusive | nonblocking) !== 0) throw new Error('Could not acquire project lock')
    } finally {
      libc.close()
    }
    fchmodSync(fd, 0o600)
    return fd
  } catch (error) {
    closeSync(fd)
    throw error
  }
}

function checkOutput(out) {
  const info = lstatSync(out, { throwIfNoEntry: false })
  if (info && (!info.isDirectory() || readdirSync(out, { withFileTypes: true })
    .some(entry => !entry.isFile() || !outputs.includes(entry.name)))) {
    throw new Error('Choose a dedicated, empty output directory')
  }
}

// Load the archive and plates inside prepare, after acquiring the lock.
// Nested book and atlas builds share the full build's stage and snapshot.
const stages = new Set()
export async function stageBuild(destination, prepare) {
  const out = resolve(destination)
  if (stages.has(out)) return prepare(out)
  mkdirSync(dirname(out), { recursive: true, mode: 0o700 })
  const lock = projectLock(dirname(out))
  let stage
  try {
    checkOutput(out)
    stage = mkdtempSync(join(dirname(out), '.checks-build-'))
    stages.add(stage)
    await prepare(stage)
    checkOutput(out)
    checkOutput(stage)
    const files = readdirSync(stage)
    for (const name of files) chmodSync(join(stage, name), 0o600)
    mkdirSync(out, { recursive: true, mode: 0o700 })
    chmodSync(out, 0o700)
    for (const name of files) renameSync(join(stage, name), join(out, name))
    if (files.includes('book.html') && !files.includes('book.pdf')) rmSync(join(out, 'book.pdf'), { force: true })
  } finally {
    closeSync(lock)
    stages.delete(stage)
    if (stage) rmSync(stage, { recursive: true, force: true })
  }
}
