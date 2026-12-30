// Command heirloom builds a family edition without a server or JavaScript runtime.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	kit "github.com/borski/family-heirloom-kit"
	"github.com/borski/family-heirloom-kit/internal/archive"
	"github.com/borski/family-heirloom-kit/internal/assets"
	"github.com/borski/family-heirloom-kit/internal/auth"
	"github.com/borski/family-heirloom-kit/internal/board"
	"github.com/borski/family-heirloom-kit/internal/publish"
	"github.com/borski/family-heirloom-kit/internal/safeio"
)

const usage = `Usage: heirloom COMMAND
  version | --version
  init [DIR]
  dossier init DIR | dossier build [--theme=vilna-press|nordic-clay|classic-folio] [--lang=CODE]
  eject TARGET (site, worker, book, atlas, dossier, templates or a file path)
  auth login SITE-OR-URL | auth import FILE | auth status
  import gedcom FILE | import vault DIR
  verify [DIR] [--strip] [--write] [--voice=chronicle|personal]
  build | book | atlas [--theme=classic-folio|vilna-press|nordic-clay] [--voice=chronicle|personal]
  ` + board.Usage

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "heirloom:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, err := fmt.Fprintln(out, usage)
		return err
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	case "version", "--version":
		_, err := fmt.Fprintln(out, "heirloom v0.2.10")
		return err
	case "dossier":
		if len(args) == 2 && args[0] == "init" {
			if err := assets.InitDossier(args[1]); err != nil {
				return err
			}
			_, err := fmt.Fprintln(out, "Initialized dossier in", args[1])
			return err
		}
		if len(args) == 0 || args[0] != "build" {
			return errors.New(usage)
		}
		flags := flag.NewFlagSet("dossier build", flag.ContinueOnError)
		flags.SetOutput(out)
		theme := flags.String("theme", "vilna-press", "print theme")
		lang := flags.String("lang", "en", "approved edition language `CODE` from dossier.json")
		if err := flags.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if flags.NArg() != 0 {
			return errors.New(usage)
		}
		if err := publish.Dossier(".", *theme, *lang); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Built dist/dossier.pdf")
		return err
	case "init":
		dir := "."
		if len(args) > 1 {
			return errors.New("usage: heirloom init [DIR]")
		}
		if len(args) == 1 {
			dir = args[0]
		}
		if err := assets.Init(dir); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Initialized project in", dir)
		return err
	case "eject":
		if len(args) != 1 {
			return errors.New("usage: heirloom eject TARGET")
		}
		l, err := assets.Open(".")
		if err != nil {
			return err
		}
		defer l.Close()
		return l.Eject(args[0])
	case "tk":
		dir := os.Getenv("SWARM_DIR")
		if dir == "" {
			dir = ".swarm"
		}
		result, err := board.Run(dir, args)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	case "auth":
		switch {
		case len(args) == 1 && args[0] == "status":
			return auth.Status(out)
		case len(args) == 2 && args[0] == "import":
			return auth.Import(args[1])
		case len(args) == 2 && args[0] == "login":
			return auth.Login(args[1], out)
		}
		return errors.New("usage: heirloom auth login SITE-OR-URL | auth import FILE | auth status")
	case "import":
		if len(args) != 2 {
			return errors.New("usage: heirloom import gedcom FILE | import vault DIR")
		}
		return importArchive(args[0], args[1])
	case "verify", "build", "book", "atlas":
		opts := publish.Options{Dir: ".", Theme: "classic-folio"}
		dirSet := false
		flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
		flags.SetOutput(out)
		flags.StringVar(&opts.Voice, "voice", "chronicle", "chronicle or personal")
		if cmd == "verify" {
			flags.BoolVar(&opts.Strip, "strip", false, "remove metadata from approved plate copies in place")
			flags.BoolVar(&opts.Write, "write", false, "replace the reviewed case manifest")
			if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
				opts.Dir, args, dirSet = args[0], args[1:], true
			}
		} else {
			flags.StringVar(&opts.Theme, "theme", opts.Theme, "classic-folio, vilna-press or nordic-clay")
		}
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if cmd == "verify" && flags.NArg() == 1 && !dirSet {
			opts.Dir = flags.Arg(0)
		} else if flags.NArg() != 0 {
			return errors.New(usage)
		}
		if err := publish.Run(cmd, opts); err != nil {
			return err
		}
		switch cmd {
		case "verify":
			fmt.Fprintln(out, "Passed: redact, exif, prose, wave, gedcom (if present)")
		case "book":
			fmt.Fprintln(out, "Built dist/book.html and dist/book.pdf")
		case "atlas":
			fmt.Fprintln(out, "Built dist/atlas.html and dist/atlas.js")
		case "build":
			fmt.Fprintln(out, "Built dist/index.html, dist/full.html, dist/viewer.js, dist/globe.js, dist/atlas.html, dist/atlas.js, dist/book.html, dist/family.ged and dist/_worker.js")
		}
		return nil
	}
	return errors.New(usage)
}

func importArchive(kind, name string) error {
	switch kind {
	case "gedcom":
		return importDraft(func() ([]byte, error) {
			input, err := safeio.Read(name)
			if err != nil {
				return nil, err
			}
			return archive.ImportGEDCOM(input)
		})
	case "vault":
		return importDraft(func() ([]byte, error) { return archive.ImportVault(name) })
	default:
		return errors.New("expected gedcom or vault")
	}
}

func importDraft(load func() ([]byte, error)) error {
	const target = "archive.json"
	lock, err := safeio.Lock(".")
	if err != nil {
		return err
	}
	defer lock.Close()
	var previous *[sha256.Size]byte
	old, err := safeio.Read(target)
	if err == nil {
		demo, err := kit.Defaults.ReadFile("examples/demo-family/archive.json")
		if err != nil || !bytes.Equal(old, demo) {
			return errors.New("move the existing archive.json to a safe place before importing")
		}
		digest := sha256.Sum256(demo)
		previous = &digest
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	data, err := load()
	if err != nil {
		return err
	}
	if err := safeio.Install(target, data, previous); err != nil {
		return fmt.Errorf("could not install archive.json: %w", err)
	}
	return nil
}
