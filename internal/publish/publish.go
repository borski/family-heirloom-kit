// Package publish runs independent gates before exposing any part of an edition.
package publish

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	kit "github.com/borski/family-heirloom-kit"
	"github.com/borski/family-heirloom-kit/internal/archive"
	"github.com/borski/family-heirloom-kit/internal/assets"
	"github.com/borski/family-heirloom-kit/internal/imagegate"
	"github.com/borski/family-heirloom-kit/internal/safeio"
	"github.com/borski/family-heirloom-kit/internal/wave"
)

type Options struct {
	Dir, Theme, Voice string
	Strip, Write      bool
}

var outputs = []string{"index.html", "full.html", "book.html", "book.pdf", "atlas.html", "atlas.js", "family.ged", "viewer.js", "globe.js", "_worker.js"}

func existing(out string) ([]string, error) {
	info, err := os.Lstat(out)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.IsDir() {
		return nil, errors.New("dist must be a dedicated directory, not a link")
	}
	items, err := os.ReadDir(out)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, item := range items {
		if !item.Type().IsRegular() || !slices.Contains(outputs, item.Name()) {
			return nil, errors.New("unexpected file or link in dist")
		}
		names = append(names, item.Name())
	}
	return names, nil
}

func images(a archive.Archive, dir string, verify, strip bool) ([]string, error) {
	src := make([]string, len(a.Plates))
	var issues []error
	for i := range a.Plates {
		name := filepath.Join(dir, a.PlateFile(i))
		b, err := safeio.Read(name)
		if err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", a.PlateFile(i), err))
			continue
		}
		clean, err := imagegate.Strip(b)
		if err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", a.PlateFile(i), err))
			continue
		}
		if verify && !bytes.Equal(b, clean) {
			if !strip {
				issues = append(issues, fmt.Errorf("%s: metadata or trailing bytes, use --strip on approved copies", a.PlateFile(i)))
				continue
			}
			if err := safeio.Replace(name, clean); err != nil {
				issues = append(issues, fmt.Errorf("%s: %w", a.PlateFile(i), err))
				continue
			}
		}
		kind := "png"
		if clean[0] == 0xff {
			kind = "jpeg"
		}
		src[i] = "data:image/" + kind + "\x3bbase64," + base64.StdEncoding.EncodeToString(clean)
	}
	return src, errors.Join(issues...)
}

var viewerData = regexp.MustCompile(`(?i)<script\b[^>]*\sid\s*=\s*["']archive["'][^>]*>`)
var jsonScript = regexp.MustCompile(`(?i)\stype\s*=\s*["']application/json["']`)
var pageTheme = regexp.MustCompile(`<html\b[^>]*\bdata-theme="([^"]+)"`)
var plateSource = regexp.MustCompile(`<img src="data:image/(?:jpeg|png)\x3bbase64,`)

// Omit the encoded pixels, not the image element or its caption. Avoid
// running the print and text regexes over megabytes of photographic data.
func withoutPixels(data []byte) []byte {
	var compact bytes.Buffer
	for {
		prefix := plateSource.FindIndex(data)
		if prefix == nil {
			break
		}
		end := bytes.IndexByte(data[prefix[1]:], '"')
		if end < 0 {
			break
		}
		compact.Write(data[:prefix[1]])
		encoded := data[prefix[1] : prefix[1]+end]
		// html/template escapes plus signs in attribute values. Don't give
		// arbitrary text in an override the same exemption as encoded bytes.
		raw := bytes.ReplaceAll(encoded, []byte("&#43\x3b"), []byte("+"))
		if _, err := base64.StdEncoding.Decode(make([]byte, base64.StdEncoding.DecodedLen(len(raw))), raw); err != nil {
			compact.Write(encoded)
		}
		data = data[prefix[1]+end:]
	}
	if compact.Len() == 0 {
		return data
	}
	compact.Write(data)
	return compact.Bytes()
}

func viewerIsland(data []byte) (payload, rest []byte, err error) {
	m := viewerData.FindIndex(data)
	if m == nil || !jsonScript.Match(data[m[0]:m[1]]) {
		return nil, nil, errors.New("missing viewer JSON island")
	}
	payload, after, ok := bytes.Cut(data[m[1]:], []byte("</script>"))
	if !ok || viewerData.Match(after) {
		return nil, nil, errors.New("expected one complete viewer JSON island")
	}
	return bytes.TrimSpace(payload), bytes.Join([][]byte{data[:m[0]], after}, nil), nil
}

func checkText(a archive.Archive, name string, data []byte) error {
	if name == "index.html" || name == "full.html" {
		payload, rest, err := viewerIsland(data)
		if err != nil {
			return err
		}
		if err := a.CheckJSON(payload, name == "full.html"); err != nil {
			return err
		}
		data = rest
	}
	if strings.HasSuffix(name, ".html") {
		// Image bytes are checked separately and compared to a fresh render.
		// Random base64 digits aren't narrative dates.
		data = withoutPixels(data)
		if err := a.Check(html.UnescapeString(string(data))); err != nil {
			return err
		}
	}
	return a.Check(string(data))
}

var scripts = map[string][]string{
	"globe.js":   {"site/vendor/three.LICENSE", "site/vendor/three.min.js", "site/vendor/land.js", "site/globe.js"},
	"viewer.js":  {"site/intake.js", "site/viewer.js"},
	"atlas.js":   {"site/vendor/land.js", "atlas/atlas.js"},
	"_worker.js": {"site/worker/_worker.js"},
}

func (r renderer) bundle(a archive.Archive, name string) ([]byte, error) {
	var js bytes.Buffer
	for _, source := range scripts[name] {
		data, err := r.Read(source)
		if err != nil {
			return nil, err
		}
		// Embedded code and vendor notices contain no archive data. Still
		// check any local changes and verify the complete bundle on disk.
		original, err := kit.Defaults.ReadFile(source)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(data, original) {
			if err := a.Check(string(data)); err != nil {
				return nil, err
			}
		}
		if strings.HasSuffix(source, ".LICENSE") {
			fmt.Fprintf(&js, "/*\n%s*/\n", data)
		} else {
			js.Write(data)
			if name != "_worker.js" {
				js.WriteByte('\n')
			}
		}
	}
	return js.Bytes(), nil
}

func freshPDF(input, out string) error {
	pdf, err := os.Stat(filepath.Join(out, "book.pdf"))
	if err != nil {
		return err
	}
	for _, path := range []string{filepath.Join(input, "archive.json"), filepath.Join(out, "book.html")} {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if pdf.ModTime().Before(info.ModTime()) {
			return fmt.Errorf("book.pdf is older than %s, rebuild the book", filepath.Base(path))
		}
	}
	return nil
}

// Verify the exact reviewed edition, including images and all text outside
// the JSON island. The viewer, atlas and book can use different themes.
func (r renderer) verifyEdition(a archive.Archive, out string, files []string) error {
	for _, name := range files {
		if name == "family.ged" || name == "book.pdf" {
			continue
		}
		got, err := safeio.Read(filepath.Join(out, name))
		if err != nil {
			return err
		}
		var want []byte
		if strings.HasSuffix(name, ".js") {
			want, err = r.bundle(a, name)
		} else {
			if m := pageTheme.FindSubmatch(got); m != nil {
				r.theme = string(m[1])
				if !slices.Contains(themes, r.theme) {
					return fmt.Errorf("%s: unknown theme", name)
				}
			}
			var doc template.HTML
			switch name {
			case "index.html", "full.html":
				doc, err = r.viewer(a, name == "full.html")
			case "atlas.html":
				doc, err = r.atlas(a)
			case "book.html":
				if bytes.Contains(got, []byte(`<div class="kicker">Personal edition</div>`)) {
					r.voice = "personal"
				} else if bytes.Contains(got, []byte(`<div class="kicker">Chronicle</div>`)) {
					r.voice = "chronicle"
				}
				if err := a.Prose(r.voice); err != nil {
					return err
				}
				doc, err = r.book(a)
			}
			want = []byte(doc)
		}
		if err != nil {
			return err
		}
		if !bytes.Equal(got, want) {
			return fmt.Errorf("%s differs from the approved edition, rebuild before publication", name)
		}
	}
	return nil
}

func pageCount(a archive.Archive) int {
	breaks := entryBreaks(a)
	count := 1 + len(a.Plates) + len(a.Chapters)
	if len(breaks) > 0 {
		count++
	}
	for _, start := range breaks {
		if start {
			count++
		}
	}
	return count
}

func (o Options) gates(a archive.Archive, input, out, cmd string, files []string) (archive.Archive, []byte, error) {
	verify := cmd == "verify"
	var src []string
	var ged []byte
	checks := []struct {
		name string
		run  func() error
	}{
		{"redact", func() error {
			if err := a.Verify(); err != nil || !verify {
				return err
			}
			for _, name := range files {
				if name == "family.ged" || strings.HasSuffix(name, ".js") {
					continue
				}
				data, err := safeio.Read(filepath.Join(out, name))
				if err != nil {
					return err
				}
				switch name {
				case "book.pdf":
					if err = freshPDF(input, out); err == nil {
						err = auditPDF(data, pageCount(a), a.Title.EN)
					}
				case "book.html":
					err = auditHTML(data, pageCount(a))
				}
				if err == nil && name != "book.pdf" {
					err = checkText(a, name, data)
				}
				if err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
			return nil
		}},
		{"exif", func() error {
			var err error
			src, err = images(a, input, verify, o.Strip)
			return err
		}},
		{"prose", func() error {
			if err := a.Prose(o.Voice); err != nil {
				return err
			}
			if cmd == "build" && o.Voice != "chronicle" {
				return a.Prose("chronicle")
			}
			return nil
		}},
		{"gedcom", func() error {
			if verify && slices.Contains(files, "family.ged") {
				data, err := safeio.Read(filepath.Join(out, "family.ged"))
				if err != nil {
					return err
				}
				return a.ValidateGEDCOM(data)
			}
			var err error
			ged, err = a.GEDCOM()
			return err
		}},
		{"wave", func() error { return wave.Verify(filepath.Join(o.Dir, "case"), o.Write) }},
	}
	var wg sync.WaitGroup
	errs := make([]error, len(checks))
	for i, check := range checks {
		wg.Go(func() {
			if err := check.run(); err != nil {
				errs[i] = fmt.Errorf("%s: %w", check.name, err)
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return a, nil, err
	}
	for i := range a.Plates {
		a.Plates[i].Src = src[i]
	}
	return a, ged, nil
}

func Run(cmd string, o Options) error {
	if !slices.Contains(themes, o.Theme) {
		return errors.New("unknown theme")
	}
	dir, err := filepath.Abs(o.Dir)
	if err != nil {
		return err
	}
	input := dir
	data, err := safeio.Read(filepath.Join(input, "archive.json"))
	if errors.Is(err, fs.ErrNotExist) {
		// Allow the checkout's reviewed demo without ever substituting it
		// for a missing input in an initialized family project.
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			input = filepath.Join(dir, "examples", "demo-family")
			data, err = safeio.Read(filepath.Join(input, "archive.json"))
		}
	}
	if err != nil {
		return fmt.Errorf("open archive.json (start with heirloom init): %w", err)
	}
	a, err := archive.Read(data)
	if err != nil {
		return err
	}
	out := filepath.Join(dir, "dist")
	files, err := existing(out)
	if err != nil {
		return err
	}
	a, ged, err := o.gates(a, input, out, cmd, files)
	if err != nil {
		return err
	}
	l, err := assets.Open(dir)
	if err != nil {
		return err
	}
	defer l.Close()
	r := renderer{Loader: l, theme: o.Theme, voice: o.Voice, templates: map[string]*template.Template{}}
	if cmd == "verify" {
		return r.verifyEdition(a, out, files)
	}
	stage, err := os.MkdirTemp(dir, ".checks-build-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	write := func(name string, data []byte) error {
		if err := checkText(a, name, data); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return os.WriteFile(filepath.Join(stage, name), data, 0600)
	}
	bundle := func(name string) error {
		js, err := r.bundle(a, name)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(stage, name), js, 0600)
	}
	if cmd == "build" {
		for _, name := range []string{"globe.js", "viewer.js", "_worker.js"} {
			if err := bundle(name); err != nil {
				return err
			}
		}
		for _, name := range []string{"index.html", "full.html"} {
			view, err := r.viewer(a, name == "full.html")
			if err != nil {
				return err
			}
			if err := write(name, []byte(view)); err != nil {
				return err
			}
		}
		if err := write("family.ged", ged); err != nil {
			return err
		}
	}
	if cmd == "build" || cmd == "atlas" {
		if err := bundle("atlas.js"); err != nil {
			return err
		}
		atlas, err := r.atlas(a)
		if err != nil {
			return err
		}
		if err := write("atlas.html", []byte(atlas)); err != nil {
			return err
		}
	}
	if cmd == "build" || cmd == "book" {
		book, err := r.book(a)
		if err != nil {
			return err
		}
		if err := auditHTML([]byte(book), pageCount(a)); err != nil {
			return err
		}
		if err := write("book.html", []byte(book)); err != nil {
			return err
		}
		if cmd == "book" {
			if err := printBook(stage, pageCount(a), a.Title.EN); err != nil {
				return err
			}
		}
	}
	built, err := existing(stage)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0700); err != nil {
		return err
	}
	if err := os.Chmod(out, 0700); err != nil {
		return err
	}
	for _, name := range built {
		if err := os.Rename(filepath.Join(stage, name), filepath.Join(out, name)); err != nil {
			return err
		}
	}
	if cmd == "build" && slices.Contains(files, "book.pdf") {
		return os.Remove(filepath.Join(out, "book.pdf"))
	}
	return nil
}
