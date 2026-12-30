package assets

import (
	"os"
	"testing"
)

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
	if _, err := l.Stat("site/worker/_worker.js"); err != nil {
		t.Fatal(err)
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
