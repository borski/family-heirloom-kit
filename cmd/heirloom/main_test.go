package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/borski/family-heirloom-kit/internal/safeio"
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

func privateMode(t *testing.T, name string) {
	t.Helper()
	info, err := os.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Fatalf("%s must be a private regular file: %v, %v", name, info, err)
	}
}

func checkBinding(t *testing.T, pdf bool) {
	t.Helper()
	const path = "dist/.heirloom-build.json"
	privateMode(t, path)
	var hashes map[string]string
	if err := json.Unmarshal(read(t, path), &hashes); err != nil {
		t.Fatal(err)
	}
	files := []string{"archive.json", "dist/book.html"}
	if pdf {
		files = append(files, "dist/book.pdf")
	}
	if len(hashes) != len(files)+2 || hashes["theme"] == "" || hashes["voice"] == "" {
		t.Fatal("unexpected book digest list")
	}
	for _, name := range files {
		if hashes[filepath.Base(name)] != fmt.Sprintf("%x", sha256.Sum256(read(t, name))) {
			t.Fatal("incorrect build digest", name)
		}
	}
}

func TestCommandFeedback(t *testing.T) {
	var pkg struct{ Version string }
	if err := json.Unmarshal(read(t, "../../package.json"), &pkg); err != nil || pkg.Version == "" {
		t.Fatal("missing package version", err)
	}
	t.Chdir(t.TempDir())
	for _, tc := range []struct{ args, message string }{
		{"version", "heirloom v" + pkg.Version},
		{"--version", "heirloom v" + pkg.Version},
		{"init family", "Initialized project in family"},
		{"dossier init memorial", "Initialized dossier in memorial"},
	} {
		var out bytes.Buffer
		if err := run(strings.Fields(tc.args), &out); err != nil || strings.TrimSpace(out.String()) != tc.message {
			t.Fatal(tc.args, out.String(), err)
		}
	}
	var help bytes.Buffer
	if err := run([]string{"dossier", "build", "--help"}, &help); err != nil ||
		!strings.Contains(help.String(), "-lang CODE") || !strings.Contains(usage, "--lang=CODE") {
		t.Fatal("dossier help failed", err, help.String())
	}
	for _, line := range strings.Split(usage, "\n")[1:] {
		if !strings.HasPrefix(line, "  ") {
			t.Fatal("unindented help", line)
		}
	}
	for _, file := range []string{"family/README.md", "family/AGENTS.md", "family/llms.txt", "memorial/README.md"} {
		text := string(read(t, file))
		if strings.Contains(text, "go build") || strings.Contains(text, "bun run") {
			t.Fatal("developer instructions installed", file)
		}
		for _, link := range regexp.MustCompile(`\]\(([^)#]+)`).FindAllStringSubmatch(text, -1) {
			if _, err := os.Stat(filepath.Join(filepath.Dir(file), link[1])); err != nil {
				t.Fatal(file, err)
			}
		}
	}
	if !bytes.Contains(read(t, "family/docs/ARCHIVE-PLAYBOOK.md"), []byte("../README.md#work-together")) ||
		!bytes.Contains(read(t, "family/README.md"), []byte("\n## Work together\n")) {
		t.Fatal("installed playbook has a broken manifest link")
	}
}

func TestVerifyRejectsSecondDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	command(t, "init", "other")
	path := "other/manifest.png"
	original := read(t, path)
	tagged := append(original, []byte("extra")...)
	put(t, path, tagged)
	for _, first := range []string{".", "other"} {
		if err := run([]string{"verify", first, "--strip", "other"}, io.Discard); err == nil || err.Error() != usage {
			t.Fatal("expected usage error for duplicate project directory", err)
		}
		if !bytes.Equal(read(t, path), tagged) {
			t.Fatal("stripped a file from the wrong project")
		}
	}
	command(t, "verify", "--strip", "other")
	command(t, "verify", "other", "--strip")
	if !bytes.Equal(read(t, path), original) {
		t.Fatal("did not strip the selected project")
	}
}

func TestEjectWorkerSeparately(t *testing.T) {
	t.Chdir(t.TempDir())
	command(t, "eject", "site")
	const file = "site/worker/_worker.js"
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("site ejection installed a worker", err)
	}
	command(t, "eject", "worker")
	privateMode(t, file)
	if !bytes.Contains(read(t, file), []byte("EXPOSE_FULL_TREE")) {
		t.Fatal("missing auth gate")
	}
}

func TestPublicBookAndViewerUseDenseIDsAndAllQuotes(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "archive.json", []byte(`{"title":"House","people":[
		{"id":"h","name":"Withheld","living":true},
		{"id":"a","name":"First","living":false,"quote":"Opening"},
		{"id":"x","name":"Restricted","living":false,"private":true},
		{"id":"b","name":"Second","living":false,"quote":{"en":"Later & more"},"parents":["a","x"]}]}`))
	command(t, "eject", "book/entry.html")
	put(t, "book/entry.html", []byte(`<p id="{{.ID}}">{{.Name}}: {{.Quote}}</p>`))
	command(t, "build")
	command(t, "verify")
	book, viewer := string(read(t, "dist/book.html")), string(read(t, "dist/index.html"))
	if !strings.Contains(book, `id="p1"`) || !strings.Contains(book, "Opening") ||
		!strings.Contains(book, `<p id="p2">Second: Later &amp; more</p>`) ||
		!strings.Contains(viewer, `"id":"p1"`) || !strings.Contains(viewer, `"id":"p2"`) ||
		strings.Contains(viewer, `"p3"`) || strings.Contains(viewer, `"p4"`) {
		t.Fatal("missing entry quote or public ID gap")
	}
}

func TestStockEditionWithCommonPrivateNames(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "archive.json", []byte(`{"title":"House","people":[
		{"id":"a","name":"First","living":false,"spouses":["b"]},
		{"id":"b","name":"Mary","living":true},
		{"id":"c","name":"Mark","living":true,"spouses":["a"]},
		{"id":"d","name":"Max","living":true},
		{"id":"e","name":"Li","living":true},
		{"id":"f","name":"Lang","living":true}],
		"places":[{"name":"Pier","lat":1,"lon":2,"approved":true}]}`))
	command(t, "build")
	command(t, "verify")
	if bytes.Contains(read(t, "dist/index.html"), []byte(`"spouses"`)) ||
		!bytes.Contains(read(t, "dist/full.html"), []byte(`"spouses":["p2"]`)) ||
		!bytes.Contains(read(t, "dist/full.html"), []byte(`"spouses":["p1"]`)) {
		t.Fatal("anonymous spouse in the wrong edition")
	}
	command(t, "eject", "templates/site/viewer.css")
	css := "templates/site/viewer.css"
	put(t, css, append(read(t, css), '\n'))
	if err := run([]string{"build"}, io.Discard); err == nil || !strings.Contains(err.Error(), "private text") {
		t.Fatal("modified stylesheet skipped privacy checks", err)
	}
}

func TestAtlasOnlyExemptsPinnedLiterals(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "archive.json", []byte(`{"title":"Liʼs notebook by Ines Alvarez","people":[
		{"id":"a","name":"First","living":false},
		{"id":"b","name":"Li","living":true},
		{"id":"c","name":"Inés Álvarez","living":true},
		{"id":"d","name":"Hong","living":true},
		{"id":"e","name":"Kong","living":true},
		{"id":"f","name":"Field","living":true},
		{"id":"g","name":"Day","living":true},
		{"id":"h","name":"Rita","living":true}],
		"places":[{"name":"China (Hong Kong)","note":"Field notes","region":"Driving day","day":2,"lat":1,"lon":2,"approved":true}]}`))
	command(t, "build")
	command(t, "verify")
	const path = "dist/atlas.html"
	html := string(read(t, path))
	for _, text := range []string{"[private]ʼs notebook by [private]", "China ([private] [private])", "[private] notes",
		"Driving [private]", "Day 2", "Field notes", "China (Hong Kong)", "Driving day", "A field atlas", "Heritage road trip"} {
		if !strings.Contains(html, text) {
			t.Fatal("missing literal or redacted field", text)
		}
	}
	put(t, path, []byte(strings.Replace(html, "[private] notes", "Field notes", 1)))
	if err := run([]string{"verify"}, io.Discard); err == nil || !strings.Contains(err.Error(), "atlas.html") {
		t.Fatal("trusted a substituted literal on disk", err)
	}
	put(t, path, []byte(html))
	for _, name := range []string{"templates/atlas/atlas.html", "templates/atlas/stop.html"} {
		command(t, "eject", name)
		command(t, "atlas")
		stock := read(t, name)
		for _, change := range []string{"\n", "<p>Hong</p>", `<p title="Liʼs notebook">Story</p>`} {
			put(t, name, append(stock, change...))
			for _, cmd := range []string{"atlas", "verify"} {
				if err := run([]string{cmd}, io.Discard); err == nil || !strings.Contains(err.Error(), "private text") {
					t.Fatal("trusted a changed template", cmd, name, err)
				}
			}
		}
		put(t, name, stock)
	}
}

func TestPrintGatesWithStockStyles(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "archive.json", []byte(`{"title":"House","people":[
		{"id":"a","name":"Eva","source":"Santos","living":false},
		{"id":"b","name":"Eva Santos","living":true}]}`))
	command(t, "build")
	command(t, "eject", "book/person.html")
	command(t, "eject", "book/print.css")
	edited := bytes.Replace(read(t, "book/print.css"), []byte("font-size: 31pt"), []byte("font-size: 30pt"), 1)
	put(t, "book/print.css", edited)
	command(t, "build")
	command(t, "verify")
	if !bytes.Contains(read(t, "dist/book.html"), []byte("font-size: 30pt")) {
		t.Fatal("ignored ejected print CSS")
	}
	for _, extra := range []string{`.sheet > .extra { display: none }`, `@media print { .draft { visibility: hidden } }`,
		`@media screen { nav, .screen { display: none } }`, `.detail:not(:has(svg)) { display: none }`} {
		put(t, "book/print.css", append(edited, extra...))
		if err := run([]string{"build"}, io.Discard); err == nil || !strings.Contains(err.Error(), "hiding selector") {
			t.Fatal("accepted new hiding rule", extra, err)
		}
	}
	put(t, "book/print.css", edited)
	for _, class := range []string{"screen", "detail"} {
		put(t, "book/person.html", []byte(`<p>{{.Name}} <span class="`+class+`">from the notes of </span>{{.Source}}</p>`))
		if err := run([]string{"build"}, io.Discard); err == nil || !strings.Contains(err.Error(), "private text") {
			t.Fatal("missed a private name in an edited book", class, err)
		}
	}
	command(t, "eject", "atlas/stop.html")
	put(t, "archive.json", []byte(`{"title":"House","people":[{"id":"a","name":"Eva Santos","living":true}],
		"places":[{"name":"Eva","note":"Santos","lat":1,"lon":2,"approved":true}]}`))
	put(t, "atlas/stop.html", []byte(`<figure><figcaption>{{.Name}} <small>from the notes of </small>{{.Note}}</figcaption></figure>`))
	if err := run([]string{"atlas"}, io.Discard); err == nil || !strings.Contains(err.Error(), "private text") {
		t.Fatal("missed a private name exposed only by atlas printing", err)
	}
}

func TestGEDCOMGateOnlyAppliesToAnExport(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "archive.json", []byte(`{"title":"House","people":[
		{"id":"a","name":"First","living":false,"sex":"F","spouses":["b"]},
		{"id":"b","name":"Second","living":false,"sex":"F"}]}`))
	for _, cmd := range []string{"verify", "atlas", "book", "verify"} {
		command(t, cmd)
	}
	privateMode(t, "dist/atlas.html")
	privateMode(t, "dist/book.pdf")
	if _, err := os.Stat("dist/family.ged"); !os.IsNotExist(err) {
		t.Fatal("standalone command created a GEDCOM")
	}
	put(t, "dist/family.ged", []byte("stale"))
	for _, cmd := range []string{"verify", "build"} {
		if err := run([]string{cmd}, io.Discard); err == nil || !strings.Contains(err.Error(), "gedcom:") {
			t.Fatal("skipped an unrepresentable export", cmd, err)
		}
	}
}

func TestStockStructuralValuesDoNotExemptCustomText(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "archive.json", []byte(`{"title":"House","privateTerms":["Living","Page"],"people":[
		{"id":"a","name":"First","living":false,"sex":"F","bio":"Living at the Page house."},
		{"id":"b","name":"Second","living":false,"sex":"M"},
		{"id":"c","name":"Example Alias","living":true,"aliases":["U","F","M"]}]}`))
	command(t, "build")
	command(t, "verify")
	if !bytes.Contains(read(t, "dist/full.html"), []byte(`"name":"Living","living":true`)) ||
		!bytes.Contains(read(t, "dist/index.html"), []byte("[private] at the [private] house.")) ||
		!bytes.Contains(read(t, "dist/family.ged"), []byte("1 NAME Living\r\n1 SEX U")) {
		t.Fatal("missing generated placeholder or exposed private text")
	}
	command(t, "eject", "site/index.html")
	stock := read(t, "site/index.html")
	for _, extra := range []string{`<p>Living</p>`, `<p title="Page">Text</p>`, `<div id="page"></div>`, `<p>Page</p>`} {
		put(t, "site/index.html", bytes.Replace(stock, []byte("</body>"), []byte(extra+"</body>"), 1))
		if err := run([]string{"build"}, io.Discard); err == nil || !strings.Contains(err.Error(), "private text") {
			t.Fatal("skipped custom markup", extra, err)
		}
	}
}

func TestStockEntryQuotesAffectPagination(t *testing.T) {
	t.Chdir(t.TempDir())
	quote := strings.Repeat("Wind & water. ", 13)
	put(t, "archive.json", []byte(`{"title":"House","people":[
		{"id":"a","name":"First","living":false},
		{"id":"b","name":"Second","living":false,"quote":{"en":"`+quote+`"}},
		{"id":"c","name":"Third","living":false,"quote":"`+quote+`"}]}`))
	command(t, "build")
	command(t, "verify")
	book := string(read(t, "dist/book.html"))
	if strings.Count(book, `<article class="sheet">`) != 5 ||
		strings.Count(book, "<blockquote>"+strings.ReplaceAll(quote, "&", "&amp\x3b")+"</blockquote>") != 2 {
		t.Fatal("later quotes were dropped, unescaped or left out of the page count")
	}
}

func TestDossier(t *testing.T) {
	t.Chdir(t.TempDir())
	command(t, "dossier", "init", ".")
	if run([]string{"dossier", "init", "."}, io.Discard) == nil {
		t.Fatal("overwrote a memorial")
	}
	for _, args := range [][]string{{"--theme=vilna-press", "--lang=en"}, {"--theme=nordic-clay", "--lang=es"}} {
		var out bytes.Buffer
		if err := run(append([]string{"dossier", "build"}, args...), &out); err != nil || out.String() != "Built dist/dossier.pdf\n" {
			t.Fatal(err, out.String())
		}
		files, err := os.ReadDir("dist")
		if err != nil || len(files) != 1 {
			t.Fatal("unexpected dossier files", err)
		}
		privateMode(t, "dist/dossier.pdf")
		pdf := read(t, "dist/dossier.pdf")
		if !bytes.HasPrefix(pdf, []byte("%PDF-")) || bytes.Count(pdf, []byte("/MediaBox [0 0 612 792]")) != 4 ||
			bytes.Contains(pdf, []byte("/Subtype /Type3")) {
			t.Fatal("expected four US Letter pages with embedded outline fonts")
		}
	}
	last := read(t, "dist/dossier.pdf")
	for _, arg := range []string{"--theme=missing", "--lang=it"} {
		if run([]string{"dossier", "build", arg}, io.Discard) == nil || !bytes.Equal(last, read(t, "dist/dossier.pdf")) {
			t.Fatal("unapproved input replaced the previous edition")
		}
	}
	put(t, "dist/unrelated", []byte("other project"))
	if err := os.Chmod("dist", 0755); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"dossier", "build"}, io.Discard); err == nil || !strings.Contains(err.Error(), "separate directory") {
		t.Fatal("accepted unrelated output files", err)
	}
	if info, err := os.Stat("dist"); err != nil || info.Mode().Perm() != 0755 {
		t.Fatal("changed permissions on an unrelated directory", err)
	}
}

func TestEndToEnd(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "family project")
	command(t, "init", dir)
	for _, name := range []string{
		"archive.json", ".gitignore", "case", "AGENTS.md", "README.md", "llms.txt", "mcp.example.json",
		"docs/WALKTHROUGH.md", "docs/SIGNUP-GUIDE.md", "docs/MODEL-ROUTING.md", "docs/ARCHIVE-PLAYBOOK.md",
		"docs/screenshots/web-vilna-press.png", "docs/screenshots/web-nordic-clay.png",
		"docs/screenshots/book-spreads.png", "docs/screenshots/heritage-atlas.png",
		"docs/screenshots/dossier-spread.png", "docs/screenshots/github-pages.png",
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
	checkBinding(t, false)
	command(t, "verify", dir, "--voice=personal")
	for _, name := range []string{"index.html", "full.html", "atlas.html", "atlas.js", "book.html", "_worker.js", "viewer.js", "globe.js", "family.ged"} {
		privateMode(t, "dist/"+name)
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
	if !bytes.Contains(read(t, "dist/book.html"), []byte(`<a href="#p12">Hugo Álvarez</a>`)) {
		t.Fatal("missing plate link to biography")
	}
	command(t, "book", "--theme=nordic-clay", "--voice=personal")
	checkBinding(t, true)
	privateMode(t, "dist/book.pdf")
	privateMode(t, "dist/book.html")
	pdf := read(t, "dist/book.pdf")
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || bytes.Count(pdf, []byte("/MediaBox [0 0 612 792]")) != 14 {
		t.Fatal("wrong paper size or page count")
	}
	// The replacement is newer and has the same title, page count and fonts.
	put(t, "dist/book.pdf", bytes.Replace(pdf, []byte("%%EOF"), []byte("% Other edition\n%%EOF"), 1))
	if err := run([]string{"verify"}, io.Discard); err == nil || !strings.Contains(err.Error(), ".heirloom-build.json") {
		t.Fatal("accepted a substitute PDF", err)
	}
	put(t, "dist/book.pdf", pdf)
	if err := os.Rename("dist/book.html", "saved.html"); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"verify"}, io.Discard); err == nil || !strings.Contains(err.Error(), "book.html") {
		t.Fatal("verified an orphan PDF", err)
	}
	if err := os.Rename("saved.html", "dist/book.html"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"archive.json", "dist/book.html"} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		newer := time.Now().Add(time.Minute)
		if err := os.Chtimes(path, newer, newer); err != nil {
			t.Fatal(err)
		}
		if err := run([]string{"verify"}, io.Discard); err == nil || !strings.Contains(err.Error(), "older than") {
			t.Fatal("verified stale PDF", path, err)
		}
		if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	command(t, "atlas")
	privateMode(t, "dist/atlas.js")
	privateMode(t, "dist/atlas.html")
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

func TestVerifyApprovedProjection(t *testing.T) {
	t.Chdir(t.TempDir())
	command(t, "init")
	const source = `{"title":"Coast","people":[{"id":"a","name":"Public","living":false},{"id":"b","name":"Other","living":false},{"id":"c","name":"Withheld","living":true,"born":2010},{"id":"d","name":"Another","living":true,"born":2023}],"places":[{"name":"Pier","lat":1,"lon":2,"approved":true}],"plates":[{"file":"portrait-a.jpg","role":"scene","caption":"Landing","approved":true}]}`
	put(t, "archive.json", []byte(source))
	if err := os.Mkdir("dist", 0755); err != nil {
		t.Fatal(err)
	}
	command(t, "build", "--theme=vilna-press")
	command(t, "verify")
	if info, err := os.Stat("dist"); err != nil || info.Mode().Perm() != 0700 {
		t.Fatal("insecure output directory", err)
	}
	if !bytes.Contains(read(t, "dist/globe.js"), []byte("2010")) {
		t.Fatal("vendor year fixture missing")
	}
	// Check each edition in isolation so another gate can't mask a stale page.
	if err := os.Rename("dist", "saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("dist", 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"index.html", "full.html", "atlas.html", "book.html"} {
		path := "dist/" + name
		original := read(t, "saved/"+name)
		if name == "book.html" {
			put(t, "dist/.heirloom-build.json", read(t, "saved/.heirloom-build.json"))
		}
		put(t, path, original)
		command(t, "verify")
		reject := func() {
			t.Helper()
			if err := run([]string{"verify"}, io.Discard); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("verified stale or malformed %s: %v", name, err)
			}
		}
		if name == "index.html" || name == "full.html" {
			for _, change := range [][2]string{{`id="archive"`, `id="missing"`}, {"application/json", "text/plain"}, {`"name":"Public"`, `"name":"Changed"`}} {
				put(t, path, bytes.Replace(original, []byte(change[0]), []byte(change[1]), 1))
				reject()
			}
			put(t, path, original)
		}
		for _, change := range [][2]string{
			{`"caption":"Landing","approved":true`, `"caption":"Landing","approved":false`},
			{`"lon":2,"approved":true`, `"lon":2,"approved":false`},
			{`"name":"Other"`, `"name":"Other","private":true`},
		} {
			if name == "atlas.html" && strings.Contains(change[0], "Other") || name == "book.html" && strings.Contains(change[0], "lon") {
				continue
			}
			put(t, "archive.json", []byte(strings.Replace(source, change[0], change[1], 1)))
			reject()
			put(t, "archive.json", []byte(source))
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	command(t, "eject", "templates")
	put(t, "templates/site/index.html", []byte(`<script type="application/json" id="archive">{}</script>`))
	if err := run([]string{"build"}, io.Discard); err == nil || !strings.Contains(err.Error(), "approved edition") {
		t.Fatal("template substituted a different viewer archive", err)
	}
	put(t, "templates/site/index.html", []byte(`<script type="application/json" id="archive">{{.Archive}}</script><p>&#50;010</p>`))
	if err := run([]string{"build"}, io.Discard); err == nil {
		t.Fatal("encoded private year in generated HTML passed")
	}
}

func TestParallelGatesAndStrip(t *testing.T) {
	t.Chdir(t.TempDir())
	command(t, "init")
	command(t, "build")
	photo := read(t, "manifest.png")
	put(t, "manifest.png", append(photo, []byte("GPS")...))
	put(t, "harbor.jpg", append(read(t, "harbor.jpg"), []byte("extra")...))
	put(t, "case/scan.txt", []byte("abc"))
	if err := run([]string{"verify", "--strip", "--write", "--voice=unknown"}, io.Discard); err == nil || !strings.Contains(err.Error(), "voice") {
		t.Fatal("accepted an invalid voice", err)
	}
	if _, err := os.Stat("case/manifest.json"); !os.IsNotExist(err) || !bytes.HasSuffix(read(t, "manifest.png"), []byte("GPS")) {
		t.Fatal("a mutating gate ran before voice validation")
	}
	put(t, "dist/family.ged", []byte("edited"))
	put(t, "dist/atlas.html", []byte("Demo Finch"))
	source := read(t, "archive.json")
	put(t, "archive.json", bytes.Replace(source, []byte("Eva kept"), []byte("I kept"), 1))
	err := run([]string{"verify"}, io.Discard)
	for _, gate := range []string{"redact", "exif", "wave", "gedcom", "prose", "manifest.png", "harbor.jpg"} {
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
	if !bytes.Equal(read(t, "manifest.png"), photo) {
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

func TestImportRefusesDirectEditorChanges(t *testing.T) {
	for _, initial := range []string{"absent", "demo", "removed"} {
		t.Run(initial, func(t *testing.T) {
			t.Chdir(t.TempDir())
			const target = "archive.json"
			if initial != "absent" {
				command(t, "init")
			}
			edited := []byte(`{"title":"Edited"}`)
			if initial == "demo" {
				// Even a same-size edit invalidates the pre-import digest.
				edited = read(t, target)
				edited[0] = ' '
			}
			err := importDraft(func() ([]byte, error) {
				if initial == "removed" {
					if err := os.Remove(target); err != nil {
						t.Fatal(err)
					}
				} else {
					put(t, target, edited)
				}
				return []byte("draft"), nil
			})
			if err == nil || !strings.Contains(err.Error(), "archive.json") {
				t.Fatal("ignored a concurrent editor", err)
			}
			if initial == "removed" {
				if _, err := os.Lstat(target); !os.IsNotExist(err) {
					t.Fatal("recreated a deleted archive", err)
				}
			} else if !bytes.Equal(read(t, target), edited) {
				t.Fatal("overwrote a direct edit")
			}
			if files, err := filepath.Glob(".checks-*"); err != nil || len(files) != 0 {
				t.Fatal("left a staged import behind", err)
			}
		})
	}
	t.Chdir(t.TempDir())
	put(t, "input.ged", []byte("0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @I@ INDI\n1 NAME Sample\n1 DEAT Y\n0 TRLR\n"))
	command(t, "import", "gedcom", "input.ged")
	privateMode(t, "archive.json")
}

func TestBookBindingChecksSourceAndHTML(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "archive.json", []byte(`{"title":"Coast","people":[{"id":"a","name":"Public","living":false}]}`))
	command(t, "build")
	command(t, "verify")
	for _, path := range []string{"archive.json", "dist/book.html", "dist/.heirloom-build.json"} {
		original := read(t, path)
		put(t, path, append(original, '\n'))
		if err := run([]string{"verify"}, io.Discard); err == nil || !strings.Contains(err.Error(), ".heirloom-build.json") {
			t.Fatal("unbound file passed", path, err)
		}
		put(t, path, original)
	}
	if err := os.Remove("dist/.heirloom-build.json"); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"verify"}, io.Discard); err == nil {
		t.Fatal("missing book digest passed")
	}
}

func TestBuildSettingsSurviveTemplateOverrides(t *testing.T) {
	t.Chdir(t.TempDir())
	command(t, "init")
	put(t, "archive.json", []byte(`{"title":"Coast","people":[{"id":"a","name":"Public","living":false,"personal":"I wrote."}]}`))
	command(t, "eject", "templates")
	for _, path := range []string{"templates/site/index.html", "templates/book/book.html", "templates/atlas/atlas.html"} {
		put(t, path, bytes.ReplaceAll(read(t, path), []byte(`data-theme="{{.Theme}}"`), []byte(`data-theme='{{.Theme}}'`)))
	}
	const cover = "templates/book/cover.html"
	put(t, cover, bytes.ReplaceAll(read(t, cover), []byte(`class="kicker"`), []byte(`class="edition"`)))
	command(t, "build", "--theme=nordic-clay", "--voice=personal")
	command(t, "atlas", "--theme=vilna-press")
	command(t, "verify")
	const binding = "dist/.heirloom-build.json"
	original := read(t, binding)
	for _, setting := range []string{`"theme":"nordic-clay"`, `"voice":"personal"`} {
		if !bytes.Contains(original, []byte(setting)) {
			t.Fatal("missing build setting", setting)
		}
		put(t, binding, bytes.Replace(original, []byte(setting), []byte(`"invalid":"value"`), 1))
		if err := run([]string{"verify"}, io.Discard); err == nil {
			t.Fatal("accepted missing build setting", setting)
		}
	}
}

func TestImportAndPublishRespectProjectLock(t *testing.T) {
	t.Chdir(t.TempDir())
	put(t, "input.ged", []byte("0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @I@ INDI\n1 NAME Sample\n1 DEAT Y\n0 TRLR\n"))
	lock, err := safeio.Lock(".")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	done := make(chan error, 2)
	go func() { done <- importArchive("gedcom", "input.ged") }()
	go func() { done <- run([]string{"build"}, io.Discard) }()
	select {
	case err := <-done:
		t.Fatal("project writer ignored the lock", err)
	case <-time.After(100 * time.Millisecond):
	}
	put(t, "archive.json", []byte(`{"title":"Reviewed","people":[{"id":"a","name":"Public","living":false}]}`))
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	var refused, built bool
	for range 2 {
		err := <-done
		if err == nil {
			built = true
		} else if strings.Contains(err.Error(), "existing archive.json") {
			refused = true
		} else {
			t.Fatal(err)
		}
	}
	if !refused || !built || !bytes.Contains(read(t, "dist/index.html"), []byte("Reviewed")) {
		t.Fatal("writers did not recheck the archive under lock")
	}
	privateMode(t, ".heirloom.lock")
}
