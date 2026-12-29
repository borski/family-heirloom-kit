// Package assets resolves trusted project overrides one file at a time.
package assets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	kit "github.com/borski/family-heirloom-kit"
)

type Loader struct{ *os.Root }

func Open(dir string) (Loader, error) {
	root, err := os.OpenRoot(dir)
	return Loader{root}, err
}

func (l Loader) Read(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, fs.ErrInvalid
	}
	for _, candidate := range []string{"templates/" + name, name} {
		b, err := l.ReadFile(candidate)
		if !errors.Is(err, fs.ErrNotExist) {
			return b, err
		}
	}
	return kit.Defaults.ReadFile(name)
}

func (l Loader) Eject(target string) error {
	if target == "." || !fs.ValidPath(target) {
		return fs.ErrInvalid
	}
	prefix := ""
	targets := []string{target}
	if target == "templates" {
		prefix = "templates/"
		targets = []string{"site", "book", "atlas"}
	}
	if strings.HasPrefix(target, "templates/") {
		prefix = "templates/"
		targets = []string{strings.TrimPrefix(target, prefix)}
	}
	files := map[string][]byte{}
	for _, subtree := range targets {
		err := fs.WalkDir(kit.Defaults, subtree, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			b, err := kit.Defaults.ReadFile(name)
			files[prefix+name] = b
			return err
		})
		if err != nil {
			return err
		}
	}
	return l.create(files)
}

func Init(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	l, err := Open(dir)
	if err != nil {
		return err
	}
	defer l.Close()
	files := map[string][]byte{".gitignore": []byte("# Everything in this family project is private by default.\n*\n")}
	for _, name := range []string{
		"AGENTS.md", "README.md", "llms.txt", "mcp.example.json", "archive.schema.json",
		"docs/SIGNUP-GUIDE.md", "docs/MODEL-ROUTING.md", "docs/ARCHIVE-PLAYBOOK.md",
		"docs/screenshots/web-vilna-press.png", "docs/screenshots/web-nordic-clay.png",
		"docs/screenshots/book-spreads.png", "docs/screenshots/heritage-atlas.png",
		"swarm/intake-interview.md", "swarm/blind-read.md",
		"examples/demo-family/archive.json", "examples/demo-family/inlet.png", "examples/demo-family/shed.png",
	} {
		b, err := kit.Defaults.ReadFile(name)
		if err != nil {
			return err
		}
		files[strings.TrimPrefix(name, "examples/demo-family/")] = b
	}
	if err := l.create(files); err != nil {
		return err
	}
	return l.MkdirAll("case", 0700)
}

func (l Loader) create(files map[string][]byte) error {
	for name := range files {
		if _, err := l.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("refusing to overwrite %s", name)
		}
	}
	for name, data := range files {
		if err := l.MkdirAll(path.Dir(name), 0700); err != nil {
			return err
		}
		f, err := l.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return nil
}
