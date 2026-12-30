// Package assets resolves trusted project overrides one file at a time.
package assets

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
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
		info, err := l.Lstat(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, errors.New("expected a regular override file, not a link or device")
		}
		return l.ReadFile(candidate)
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
		targets = []string{"site", "book", "atlas", "dossier"}
	}
	if strings.HasPrefix(target, "templates/") {
		prefix = "templates/"
		targets = []string{strings.TrimPrefix(target, prefix)}
	}
	files := map[string][]byte{}
	for _, subtree := range targets {
		if subtree == "worker" {
			subtree = "site/worker/_worker.js"
		}
		err := fs.WalkDir(kit.Defaults, subtree, func(name string, entry fs.DirEntry, err error) error {
			if subtree == "site" && name == "site/worker" {
				return fs.SkipDir
			}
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
	return l.create(files, false)
}

func projectDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return errors.New("use a private project directory, not a link")
	}
	return nil
}

func Init(dir string) error {
	if err := projectDir(dir); err != nil {
		return err
	}
	l, err := Open(dir)
	if err != nil {
		return err
	}
	defer l.Close()
	if info, err := l.Lstat("case"); !errors.Is(err, fs.ErrNotExist) && (err != nil || !info.IsDir()) {
		return errors.New("expected a case directory, not a file or link")
	}
	files := map[string][]byte{".gitignore": []byte("# Everything in this family project is private by default.\n*\n")}
	for _, name := range []string{
		"project/AGENTS.md", "project/README.md", "project/llms.txt", "mcp.example.json", "archive.schema.json",
		"docs/WALKTHROUGH.md", "docs/SIGNUP-GUIDE.md", "docs/MODEL-ROUTING.md", "docs/ARCHIVE-PLAYBOOK.md",
		"docs/screenshots/web-vilna-press.png", "docs/screenshots/web-nordic-clay.png",
		"docs/screenshots/book-spreads.png", "docs/screenshots/heritage-atlas.png",
		"docs/screenshots/dossier-spread.png", "docs/screenshots/github-pages.png",
		"swarm/intake-interview.md", "swarm/blind-read.md",
		"examples/demo-family/archive.json", "examples/demo-family/ATTRIBUTION.md",
		"examples/demo-family/manifest.png", "examples/demo-family/harbor.jpg", "examples/demo-family/mulberry.jpg",
		"examples/demo-family/portrait-a.jpg", "examples/demo-family/portrait-b.jpg", "examples/demo-family/baggage.jpg",
	} {
		b, err := kit.Defaults.ReadFile(name)
		if err != nil {
			return err
		}
		files[strings.TrimPrefix(strings.TrimPrefix(name, "examples/demo-family/"), "project/")] = b
	}
	return l.create(files, true, "case")
}

func InitDossier(dir string) error {
	if err := projectDir(dir); err != nil {
		return err
	}
	l, err := Open(dir)
	if err != nil {
		return err
	}
	defer l.Close()
	files := map[string][]byte{".gitignore": []byte("# A memorial is private by default.\n*\n")}
	for _, name := range []string{
		"examples/demo-dossier/dossier.json", "examples/demo-dossier/README.md",
		"examples/demo-family/ATTRIBUTION.md", "examples/demo-family/manifest.png",
		"examples/demo-family/harbor.jpg", "examples/demo-family/portrait-a.jpg",
	} {
		b, err := kit.Defaults.ReadFile(name)
		if err != nil {
			return err
		}
		if path.Base(name) == "README.md" {
			b = []byte(strings.ReplaceAll(string(b), "../demo-family/ATTRIBUTION.md", "ATTRIBUTION.md"))
		}
		files[path.Base(name)] = b
	}
	return l.create(files, true)
}

func (l Loader) create(files map[string][]byte, secureDir bool, dirs ...string) (result error) {
	for name := range files {
		if _, err := l.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("refusing to overwrite %s", name)
		}
	}
	// Don't change permissions on a directory we can't initialize.
	if secureDir {
		info, err := l.Stat(".")
		if err != nil {
			return err
		}
		if err := l.Chmod(".", 0700); err != nil {
			return err
		}
		defer func() {
			if result != nil {
				result = errors.Join(result, l.Chmod(".", info.Mode().Perm()))
			}
		}()
	}
	// Never remove a pre-existing directory or recursively delete anything
	// another writer may have added while the project was being created.
	var created []string
	defer func() {
		if result != nil {
			for _, name := range slices.Backward(created) {
				result = errors.Join(result, l.Remove(name))
			}
		}
	}()
	var mkdir func(string) error
	mkdir = func(dir string) error {
		if dir == "." {
			return nil
		}
		if err := mkdir(path.Dir(dir)); err != nil {
			return err
		}
		if err := l.Mkdir(dir, 0700); err != nil {
			if errors.Is(err, fs.ErrExist) {
				if info, statErr := l.Lstat(dir); statErr == nil && info.IsDir() {
					return nil
				}
			}
			return err
		}
		created = append(created, dir)
		return nil
	}
	for _, dir := range dirs {
		if err := mkdir(dir); err != nil {
			return err
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := mkdir(path.Dir(name)); err != nil {
			return err
		}
		f, err := l.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		created = append(created, name)
		_, err = f.Write(files[name])
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return nil
}
