// Command showcase builds a public allowlist from embedded fictional fixtures.
// Never copy the checkout's dist, templates, archive or private project state.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	kit "github.com/borski/family-heirloom-kit"
	"github.com/borski/family-heirloom-kit/internal/assets"
	"github.com/borski/family-heirloom-kit/internal/publish"
	"github.com/borski/family-heirloom-kit/internal/safeio"
)

func main() {
	if err := build(); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Built .checks-showcase/index.html")
}

func build() error {
	temp, err := os.MkdirTemp(".", ".checks-public-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	out := filepath.Join(temp, "site")
	project := filepath.Join(temp, "demo")
	if err := assets.Init(project); err != nil {
		return err
	}
	// Use the standalone reader instead of copying the private viewer bundle.
	viewer, err := kit.Defaults.ReadFile("site/viewer.js")
	if err != nil {
		return err
	}
	write := func(name string, data []byte) error {
		dest := filepath.Join(out, name)
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0600)
	}
	copyFile := func(name, source string) error {
		b, err := safeio.Read(source)
		if err != nil {
			return err
		}
		if filepath.Base(name) == "index.html" && name != "index.html" {
			b = bytes.Replace(b, []byte("<body>"), []byte("<body data-showcase>"), 1)
		}
		return write(name, b)
	}
	for _, name := range []string{"index.html", "attribution.html", "style.css", "showcase.js"} {
		if err := copyFile(name, filepath.Join("docs-site", name)); err != nil {
			return err
		}
	}
	for _, name := range []string{"portrait-a.jpg", "portrait-b.jpg", "baggage.jpg", "mulberry.jpg", "harbor.jpg", "manifest.png", "ATTRIBUTION.md"} {
		if err := copyFile(name, filepath.Join(project, name)); err != nil {
			return err
		}
	}
	var css bytes.Buffer
	for _, theme := range []struct{ name, slug string }{{"vilna-press", "vilna"}, {"nordic-clay", "nordic"}, {"classic-folio", "classic"}} {
		tokens, err := kit.Defaults.ReadFile("themes/" + theme.name + "/tokens.css")
		if err != nil {
			return err
		}
		css.Write(tokens)
		opts := publish.Options{Dir: project, Theme: theme.name, Voice: "chronicle"}
		for _, cmd := range []string{"build", "book", "verify"} {
			if err := publish.Run(cmd, opts); err != nil {
				return err
			}
		}
		if err := write("demo/"+theme.slug+"/viewer.js", viewer); err != nil {
			return err
		}
		for _, name := range []string{"index.html", "globe.js", "atlas.html", "atlas.js", "book.html"} {
			if err := copyFile("demo/"+theme.slug+"/"+name, filepath.Join(project, "dist", name)); err != nil {
				return err
			}
		}
		if err := copyFile("demo/book-"+theme.slug+".pdf", filepath.Join(project, "dist", "book.pdf")); err != nil {
			return err
		}
		if theme.slug == "vilna" {
			for _, name := range []string{"atlas.html", "atlas.js"} {
				if err := copyFile("demo/"+name, filepath.Join(project, "dist", name)); err != nil {
					return err
				}
			}
		}
	}
	if err := write("tokens.css", css.Bytes()); err != nil {
		return err
	}
	memorial := filepath.Join(temp, "memorial")
	if err := assets.InitDossier(memorial); err != nil {
		return err
	}
	if err := publish.Dossier(memorial, "vilna-press", "en"); err != nil {
		return err
	}
	if err := copyFile("demo/dossier.pdf", filepath.Join(memorial, "dist", "dossier.pdf")); err != nil {
		return err
	}
	return install(out)
}

func install(out string) error {
	const target = ".checks-showcase"
	const marker = ".heirloom-showcase"
	// The public allowlist must never include a private build digest or lock.
	if err := filepath.WalkDir(out, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && path != out && strings.HasPrefix(entry.Name(), ".") {
			return errors.New("refusing to install a private showcase file")
		}
		return err
	}); err != nil {
		return err
	}
	info, err := os.Lstat(target)
	if err == nil {
		if !info.IsDir() {
			return errors.New("refusing to replace a showcase link or file")
		}
		if mark, err := os.Lstat(filepath.Join(target, marker)); err != nil || !mark.Mode().IsRegular() {
			return errors.New("refusing to remove an unmarked .checks-showcase directory")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, marker), nil, 0600); err != nil {
		return err
	}
	if info != nil {
		if err := os.RemoveAll(target); err != nil {
			return err
		}
	}
	return os.Rename(out, target)
}
