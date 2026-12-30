// Package board uses the SQLite tables shared with swarm/tk.mjs.
package board

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const Usage = `tk add TITLE | list | claim ID [AGENT] | release ID [AGENT] | done ID [AGENT]
  tk post CHANNEL [AGENT] MESSAGE | read CHANNEL
  Channels: #breakthroughs, #dead-ends, #needs-blind-read`

func open(dir string) (*sql.DB, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return nil, errors.New("use a private board directory, not a link")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, err
	}
	name, err := filepath.Abs(filepath.Join(dir, "board.sqlite"))
	if err != nil {
		return nil, err
	}
	// Create the database privately before SQLite creates its journal files.
	f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		err = f.Close()
	}
	if err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	for _, path := range []string{name, name + "-wal", name + "-shm"} {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) && path != name {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return nil, errors.New("expected a regular board file, not a link")
		}
		if err := os.Chmod(path, 0600); err != nil && (path == name || !errors.Is(err, os.ErrNotExist)) {
			return nil, err
		}
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(name), RawQuery: "_busy_timeout=15000"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	// Changing journal mode on first use can return BUSY without invoking
	// the busy handler. Retry only idempotent setup, never a task mutation.
	deadline := time.Now().Add(20 * time.Second)
	for {
		err = setup(db)
		if err == nil {
			return db, nil
		}
		var sqlErr *sqlite.Error
		if !errors.As(err, &sqlErr) || sqlErr.Code()&255 != sqlite3.SQLITE_BUSY || time.Now().After(deadline) {
			db.Close()
			return nil, err
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func setup(db *sql.DB) error {
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return errors.New("the board requires SQLite WAL mode")
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS tasks (
		id INTEGER PRIMARY KEY, title TEXT NOT NULL, state TEXT DEFAULT 'open', owner TEXT)`)
	if err != nil {
		return err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS messages (
		id INTEGER PRIMARY KEY, channel TEXT, agent TEXT, body TEXT, posted TEXT DEFAULT CURRENT_TIMESTAMP)`)
	return err
}

type Task struct {
	ID    int64   `json:"id"`
	Title string  `json:"title"`
	State string  `json:"state"`
	Owner *string `json:"owner"`
}

type Message struct {
	ID      int64  `json:"id"`
	Channel string `json:"channel"`
	Agent   string `json:"agent"`
	Body    string `json:"body"`
	Posted  string `json:"posted"`
}

var ErrUnavailable = errors.New("task missing, unavailable or owned by someone else")

func channel(s string) bool {
	return s == "#breakthroughs" || s == "#dead-ends" || s == "#needs-blind-read"
}

func Run(dir string, args []string) (any, error) {
	if len(args) == 0 {
		return nil, errors.New(Usage)
	}
	for _, arg := range args {
		if strings.TrimSpace(arg) == "" {
			return nil, errors.New(Usage)
		}
	}
	db, err := open(dir)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	agent := "local"
	switch args[0] {
	case "add", "create", "claim", "release", "done":
		if len(args) < 2 {
			return nil, errors.New(Usage)
		}
		var row *sql.Row
		if args[0] == "add" || args[0] == "create" {
			row = db.QueryRow("INSERT INTO tasks(title) VALUES (?) RETURNING *", strings.Join(args[1:], " "))
		} else {
			id, err := strconv.ParseInt(args[1], 10, 64)
			if err != nil || id <= 0 || len(args) > 3 {
				return nil, errors.New(Usage)
			}
			if len(args) == 3 {
				agent = args[2]
			}
			if args[0] == "claim" {
				row = db.QueryRow(`UPDATE tasks SET state='in_progress', owner=?
					WHERE id=? AND state='open' RETURNING *`, agent, id)
			} else {
				state, owner := "done", &agent
				if args[0] == "release" {
					state, owner = "open", nil
				}
				row = db.QueryRow(`UPDATE tasks SET state=?, owner=?
					WHERE id=? AND state IN ('in_progress','claimed') AND owner=? RETURNING *`, state, owner, id, agent)
			}
		}
		var t Task
		err := row.Scan(&t.ID, &t.Title, &t.State, &t.Owner)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUnavailable
		}
		return t, err
	case "list":
		if len(args) != 1 {
			return nil, errors.New(Usage)
		}
		rows, err := db.Query("SELECT * FROM tasks ORDER BY id")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		tasks := []Task{}
		for rows.Next() {
			var t Task
			if err := rows.Scan(&t.ID, &t.Title, &t.State, &t.Owner); err != nil {
				return nil, err
			}
			tasks = append(tasks, t)
		}
		return tasks, rows.Err()
	case "post":
		if len(args) < 3 || !channel(args[1]) {
			return nil, errors.New(Usage)
		}
		body := args[2]
		if len(args) > 3 {
			agent, body = args[2], strings.Join(args[3:], " ")
		}
		var m Message
		err := db.QueryRow(`INSERT INTO messages (channel, agent, body) VALUES (?, ?, ?) RETURNING *`,
			args[1], agent, body).Scan(&m.ID, &m.Channel, &m.Agent, &m.Body, &m.Posted)
		return m, err
	case "read", "inbox":
		if len(args) != 2 || !channel(args[1]) {
			return nil, errors.New(Usage)
		}
		rows, err := db.Query("SELECT * FROM messages WHERE channel=? ORDER BY id", args[1])
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		messages := []Message{}
		for rows.Next() {
			var m Message
			if err := rows.Scan(&m.ID, &m.Channel, &m.Agent, &m.Body, &m.Posted); err != nil {
				return nil, err
			}
			messages = append(messages, m)
		}
		return messages, rows.Err()
	}
	return nil, errors.New(Usage)
}
