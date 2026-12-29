// Command heirloom builds a family edition without a server or JavaScript runtime.
package main

import (
	"bytes"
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
  init [DIR]
  eject TARGET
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
	case "init":
		dir := "."
		if len(args) > 1 {
			return errors.New("usage: heirloom init [DIR]")
		}
		if len(args) == 1 {
			dir = args[0]
		}
		return assets.Init(dir)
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
		flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
		flags.SetOutput(out)
		flags.StringVar(&opts.Voice, "voice", "chronicle", "chronicle or personal")
		if cmd == "verify" {
			flags.BoolVar(&opts.Strip, "strip", false, "remove metadata from approved plate copies in place")
			flags.BoolVar(&opts.Write, "write", false, "replace the reviewed case manifest")
			if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
				opts.Dir, args = args[0], args[1:]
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
		if cmd == "verify" && flags.NArg() == 1 && opts.Dir == "." {
			opts.Dir = flags.Arg(0)
		} else if flags.NArg() != 0 {
			return errors.New(usage)
		}
		if err := publish.Run(cmd, opts); err != nil {
			return err
		}
		if cmd == "verify" {
			fmt.Fprintln(out, "Passed: redact, exif, prose, gedcom, wave")
		} else {
			fmt.Fprintln(out, "Built in dist/")
		}
		return nil
	}
	return errors.New(usage)
}

func importArchive(kind, name string) error {
	const target = "archive.json"
	old, err := safeio.Read(target)
	if err == nil {
		demo, err := kit.Defaults.ReadFile("examples/demo-family/archive.json")
		if err != nil || !bytes.Equal(old, demo) {
			return errors.New("move the existing archive.json to a safe place before importing")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var data []byte
	switch kind {
	case "gedcom":
		input, err := safeio.Read(name)
		if err != nil {
			return err
		}
		data, err = archive.ImportGEDCOM(input)
		if err != nil {
			return err
		}
	case "vault":
		data, err = archive.ImportVault(name)
		if err != nil {
			return err
		}
	default:
		return errors.New("expected gedcom or vault")
	}
	return safeio.Replace(target, data)
}
