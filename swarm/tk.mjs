import { Database } from 'bun:sqlite'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'

const channels = ['#breakthroughs', '#dead-ends', '#needs-blind-read']
const help = `create TITLE | list | claim ID AGENT | release ID AGENT | done ID AGENT
post CHANNEL AGENT TEXT | inbox [CHANNEL]
Channels: ${channels.join(' ')}`

export function board(dir, [command, first, agent, ...text]) {
  mkdirSync(dir, { recursive: true, mode: 0o700 })
  const db = new Database(join(dir, 'board.sqlite'), { create: true, strict: true })
  try {
    db.run('PRAGMA busy_timeout = 15000')
    db.run(`CREATE TABLE IF NOT EXISTS tasks (
      id INTEGER PRIMARY KEY, title TEXT NOT NULL, state TEXT DEFAULT 'open', owner TEXT)`)
    db.run(`CREATE TABLE IF NOT EXISTS messages (
      id INTEGER PRIMARY KEY, channel TEXT, agent TEXT, body TEXT, posted TEXT DEFAULT CURRENT_TIMESTAMP)`)
    if (command === 'create' && first?.trim()) {
      return db.query('INSERT INTO tasks (title) VALUES (?) RETURNING *').get([first, agent, ...text].filter(Boolean).join(' '))
    }
    if (command === 'list') return db.query('SELECT * FROM tasks ORDER BY id').all()
    if (['claim', 'release', 'done'].includes(command) && /^\d+$/.test(first) && agent?.trim()) {
      // The condition and write are one transaction, including resetting both fields on release.
      const row = command === 'claim'
        ? db.query("UPDATE tasks SET state = 'claimed', owner = ? WHERE id = ? AND state = 'open' RETURNING *").get(agent, first)
        : db.query("UPDATE tasks SET state = ?, owner = ? WHERE id = ? AND state IN ('claimed', 'in_progress') AND owner = ? RETURNING *")
          .get(command === 'release' ? 'open' : 'done', command === 'release' ? null : agent, first, agent)
      if (!row) throw new Error('Task missing, unavailable or owned by someone else')
      return row
    }
    if (command === 'post' && channels.includes(first) && agent?.trim() && text.join(' ').trim()) {
      return db.query('INSERT INTO messages (channel, agent, body) VALUES (?, ?, ?) RETURNING *').get(first, agent, text.join(' '))
    }
    if (command === 'inbox' && (!first || channels.includes(first))) {
      return first ? db.query('SELECT * FROM messages WHERE channel = ? ORDER BY id').all(first)
        : db.query('SELECT * FROM messages ORDER BY id').all()
    }
    throw new Error(help)
  } finally {
    db.close()
  }
}

if (import.meta.main) console.log(JSON.stringify(board(process.env.SWARM_DIR || '.swarm', Bun.argv.slice(2)), null, 2))
