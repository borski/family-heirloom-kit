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

var viewerData = regexp.MustCompile(`(?is)<script\b[^>]*\bid\s*=\s*["']archive["'][^>]*>(.*?)</script\s*>`)

func checkText(a archive.Archive, name string, data []byte) error {
	if err := a.Check(string(data)); err != nil {
		return err
	}
	if name == "index.html" || name == "full.html" {
		for _, m := range viewerData.FindAllSubmatch(data, -1) {
			if err := a.CheckJSON(m[1], name == "full.html"); err != nil {
				return err
			}
		}
	}
	if strings.HasSuffix(name, ".html") {
		return a.Check(html.UnescapeString(string(data)))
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
				if name == "family.ged" {
					continue
				}
				data, err := safeio.Read(filepath.Join(out, name))
				if err != nil {
					return err
				}
				switch name {
				case "book.pdf":
					err = auditPDF(data, pageCount(a), a.Title.EN)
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
	if err != nil || cmd == "verify" {
		return err
	}
	l, err := assets.Open(dir)
	if err != nil {
		return err
	}
	defer l.Close()
	r := renderer{Loader: l, theme: o.Theme, voice: o.Voice, templates: map[string]*template.Template{}}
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
	bundle := func(name string, sources ...string) error {
		var js bytes.Buffer
		for _, source := range sources {
			data, err := l.Read(source)
			if err != nil {
				return err
			}
			if strings.HasSuffix(source, ".LICENSE") {
				fmt.Fprintf(&js, "/*\n%s*/\n", data)
			} else {
				js.Write(data)
				js.WriteByte('\n')
			}
		}
		return write(name, js.Bytes())
	}
	if cmd == "build" {
		if err := bundle("globe.js", "site/vendor/three.LICENSE", "site/vendor/three.min.js", "site/vendor/land.js", "site/globe.js"); err != nil {
			return err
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
		if err := bundle("viewer.js", "site/intake.js", "site/viewer.js"); err != nil {
			return err
		}
		worker, err := l.Read("site/worker/_worker.js")
		if err != nil {
			return err
		}
		if err := write("_worker.js", worker); err != nil {
			return err
		}
		if err := write("family.ged", ged); err != nil {
			return err
		}
	}
	if cmd == "build" || cmd == "atlas" {
		if err := bundle("atlas.js", "site/vendor/land.js", "atlas/atlas.js"); err != nil {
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
