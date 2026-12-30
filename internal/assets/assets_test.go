package assets

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestInitConflictPreservesDirectory(t *testing.T) {
	for name, init := range map[string]func(string) error{"archive.json": Init, "case": Init, "dossier.json": InitDossier} {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		if init(dir) == nil {
			t.Fatal("accepted conflicting destination", name)
		}
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0755 {
			t.Fatal("changed permissions on conflict", name, err)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Fatal("partially initialized a conflicting project", name, err)
		}
	}
}

func TestInitRollsBackOnlyNewEntriesAndCanRetry(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := l.Chmod(".", 0755); err != nil {
		t.Fatal(err)
	}
	if err := l.Mkdir("docs", 0700); err != nil {
		t.Fatal(err)
	}
	if err := l.WriteFile("docs/keep", []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	// The destinations pass preflight, but creating the final subtree
	// hits a link after the archive and screenshots have been written.
	if err := l.Symlink("docs", "swarm"); err != nil {
		t.Fatal(err)
	}
	if Init(dir) == nil {
		t.Fatal("initialized through a linked directory")
	}
	if info, err := l.Stat("."); err != nil || info.Mode().Perm() != 0755 {
		t.Fatal("changed the existing directory on failure", err)
	}
	if data, err := l.ReadFile("docs/keep"); err != nil || string(data) != "original" {
		t.Fatal("lost unrelated file", err)
	}
	for _, name := range []string{".gitignore", "archive.json", "case", "docs/screenshots", "docs/SIGNUP-GUIDE.md"} {
		if _, err := l.Lstat(name); !os.IsNotExist(err) {
			t.Fatal("left partial output", name, err)
		}
	}
	if err := l.Remove("swarm"); err != nil {
		t.Fatal("lost pre-existing link", err)
	}
	if err := Init(dir); err != nil {
		t.Fatal("could not retry initialization", err)
	}
}

func TestOverridesRejectLinksAndPipes(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, prefix := range []string{"", "templates/"} {
		if err := l.MkdirAll(prefix+"site", 0700); err != nil {
			t.Fatal(err)
		}
		if err := l.WriteFile(prefix+"site/other", []byte("inside"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := l.Symlink("other", prefix+"site/index.html"); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(filepath.Join(dir, prefix, "site/viewer.js"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"site/index.html", "site/viewer.js"} {
			if _, err := l.Read(name); err == nil {
				t.Fatal("read a nonregular override", prefix+name)
			}
		}
	}
}

func TestInitSecuresExistingDirectory(t *testing.T) {
	for _, init := range []func(string) error{Init, InitDossier} {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := init(dir); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0700 {
			t.Fatal("insecure project directory", err)
		}
	}
}

func TestLocalOverridesAndEject(t *testing.T) {
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	const name = "site/index.html"
	original, err := l.Read(name)
	if err != nil || len(original) == 0 {
		t.Fatal("no embedded template", err)
	}
	for _, target := range []string{"site", "themes/vilna-press", "templates/site/index.html"} {
		if err := l.Eject(target); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Stat("site/worker/_worker.js"); !os.IsNotExist(err) {
		t.Fatal("site ejection pinned the worker", err)
	}
	for _, file := range []string{"templates/" + name, name} {
		data, err := l.ReadFile(file)
		if err != nil || string(data) != string(original) {
			t.Fatal("eject didn't copy the original", err)
		}
		if err := l.WriteFile(file, []byte("custom"), 0600); err != nil {
			t.Fatal(err)
		}
		if l.Eject(file) == nil {
			t.Fatal("overwrote local file")
		}
		if got, err := l.Read(name); err != nil || string(got) != "custom" {
			t.Fatal("missing local override", err)
		}
		if err := l.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := l.Read(name); err != nil || string(got) != string(original) {
		t.Fatal("fallback failed", err)
	}
	if err := l.Symlink(t.TempDir(), "book"); err != nil && !os.IsPermission(err) {
		t.Fatal(err)
	}
	if l.Eject("../book") == nil || l.Eject("unknown") == nil || l.Eject("book") == nil {
		t.Fatal("unsafe eject")
	}
}

func TestWorkerRequiresExplicitEject(t *testing.T) {
	for _, target := range []string{"site", "templates", "templates/site"} {
		l, err := Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		if err := l.Eject(target); err != nil {
			t.Fatal(err)
		}
		for _, prefix := range []string{"", "templates/"} {
			path := prefix + "site/worker/_worker.js"
			if _, err := l.Stat(path); !os.IsNotExist(err) {
				t.Fatal("unexpected Worker override", target, path)
			}
			if err := l.Eject(prefix + "worker"); err != nil {
				t.Fatal(err)
			}
			if info, err := l.Stat(path); err != nil || info.Size() == 0 || info.Mode().Perm() != 0600 {
				t.Fatal("missing private worker override", err)
			}
			if err := l.Eject(prefix + "worker"); err == nil {
				t.Fatal("overwrote worker")
			}
		}
	}
}
