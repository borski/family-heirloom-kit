package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func command(t *testing.T, args ...string) {
	t.Helper()
	if err := run(args, io.Discard); err != nil {
		t.Fatalf("%s: %v", strings.Join(args, " "), err)
	}
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func put(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestEndToEnd(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "family project")
	command(t, "init", dir)
	for _, name := range []string{
		"archive.json", ".gitignore", "case", "AGENTS.md", "README.md", "llms.txt", "mcp.example.json",
		"docs/SIGNUP-GUIDE.md", "docs/MODEL-ROUTING.md", "docs/ARCHIVE-PLAYBOOK.md",
		"docs/screenshots/web-vilna-press.png", "docs/screenshots/web-nordic-clay.png",
		"docs/screenshots/book-spreads.png", "docs/screenshots/heritage-atlas.png",
		"swarm/intake-interview.md", "swarm/blind-read.md",
	} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	if run([]string{"init"}, io.Discard) == nil {
		t.Fatal("reinitialized a project")
	}
	command(t, "build", "--theme=vilna-press", "--voice=personal")
	command(t, "verify", dir, "--voice=personal")
	for _, name := range []string{"index.html", "full.html", "atlas.html", "book.html", "_worker.js", "viewer.js", "family.ged"} {
		body := string(read(t, "dist/"+name))
		if strings.Contains(body, "Demo Finch") || strings.Contains(body, "Demo Lark") || strings.Contains(body, "#ZgotmplZ") {
			t.Fatal("private data or invalid template output in", name)
		}
		if name == "index.html" || name == "full.html" {
			_, after, ok := strings.Cut(body, `id="archive">`)
			data, _, _ := strings.Cut(after, "</script>")
			if !ok || !json.Valid([]byte(data)) || !strings.Contains(data, "data:image/png") ||
				strings.Contains(data, `"living":true`) != (name == "full.html") ||
				strings.Contains(data, "I found the") || !strings.Contains(body, `data-theme="vilna-press"`) {
				t.Fatal("wrong viewer payload", name)
			}
		}
	}
	if !bytes.Contains(read(t, "dist/book.html"), []byte("I found the")) {
		t.Fatal("wrong book voice")
	}
	command(t, "book", "--theme=nordic-clay", "--voice=personal")
	pdf := read(t, "dist/book.pdf")
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || bytes.Count(pdf, []byte("/MediaBox [0 0 612 792]")) != 15 {
		t.Fatal("wrong paper size or page count")
	}
	command(t, "atlas")
	atlas := string(read(t, "dist/atlas.html"))
	if !strings.Contains(atlas, "<polyline") || !strings.Contains(atlas, "World_Street_Map/MapServer/tile/") || strings.Contains(atlas, `src="https:`) {
		t.Fatal("route or offline mode missing")
	}
	command(t, "verify")
	command(t, "eject", "templates")
	command(t, "eject", "themes/nordic-clay")
	css := "themes/nordic-clay/tokens.css"
	put(t, css, append(read(t, css), []byte("body { color: olive }")...))
	page := "templates/site/index.html"
	put(t, page, bytes.Replace(read(t, page), []byte("<body>"), []byte(`<body id="custom">`), 1))
	command(t, "build", "--theme=nordic-clay")
	custom := string(read(t, "dist/index.html"))
	if !strings.Contains(custom, `id="custom"`) || !strings.Contains(custom, "color: olive") {
		t.Fatal("override did not reach edition")
	}
	if _, err := os.Stat("dist/book.pdf"); !os.IsNotExist(err) {
		t.Fatal("stale PDF survived rebuild")
	}
	put(t, page, []byte("Demo Finch"))
	if run([]string{"build"}, io.Discard) == nil || string(read(t, "dist/index.html")) != custom {
		t.Fatal("unsafe template replaced the approved output")
	}
}

func TestParallelGatesAndStrip(t *testing.T) {
	t.Chdir(t.TempDir())
	command(t, "init")
	command(t, "build")
	photo := read(t, "inlet.png")
	put(t, "inlet.png", append(photo, []byte("GPS")...))
	put(t, "case/scan.txt", []byte("abc"))
	put(t, "dist/family.ged", []byte("edited"))
	put(t, "dist/atlas.html", []byte("Demo Finch"))
	source := read(t, "archive.json")
	put(t, "archive.json", bytes.Replace(source, []byte("Eva kept"), []byte("I kept"), 1))
	err := run([]string{"verify"}, io.Discard)
	for _, gate := range []string{"redact", "exif", "wave", "gedcom", "prose"} {
		if err == nil || !strings.Contains(err.Error(), gate+":") {
			t.Fatalf("missing %s failure: %v", gate, err)
		}
	}
	put(t, "archive.json", source)
	if err := os.RemoveAll("dist"); err != nil {
		t.Fatal(err)
	}
	command(t, "verify", "--strip", "--write")
	command(t, "verify")
	if !bytes.Equal(read(t, "inlet.png"), photo) {
		t.Fatal("strip altered image")
	}
}

func TestImportDoesNotOverwrite(t *testing.T) {
	t.Chdir(t.TempDir())
	command(t, "init")
	command(t, "build")
	command(t, "import", "gedcom", "dist/family.ged")
	got := read(t, "archive.json")
	if run([]string{"import", "gedcom", "dist/family.ged"}, io.Discard) == nil || !bytes.Equal(got, read(t, "archive.json")) {
		t.Fatal("replaced a private project")
	}
	command(t, "build")
	command(t, "verify")
}
