// Package wave verifies the manifest format shared with swarm/verify-wave.mjs.
package wave

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/borski/family-heirloom-kit/internal/safeio"
	htmltoken "golang.org/x/net/html"
)

type row struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

var refs = regexp.MustCompile(`(?m)^\s*\[(?:\\.|[^\]\\])+\]:\s*(<[^<>\r\n]*>|\S+)`)
var containers = regexp.MustCompile(`(?m)^[ \t]*(?:(?:>|(?:[-+*]|[0-9]+[.)])[ \t])[ \t]*)+`)
var markdown = regexp.MustCompile(`\]\(\s*`)
var remote = regexp.MustCompile(`(?i)^(https?:|mailto:|data:)`)

func destination(s string) string {
	if strings.HasPrefix(s, "<") {
		url, _, _ := strings.Cut(s[1:], ">")
		return url
	}
	depth := 0
	for i, c := range s {
		switch c {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return s[:i]
			}
			depth--
		case ' ', '\t', '\r', '\n', '\f':
			return s[:i]
		}
	}
	return s
}

// WHATWG srcset splitting loop and descriptor tokenizer. Check every URL
// even when the browser might discard an invalid descriptor.
func candidates(s string) []string {
	const space = " \t\r\n\f"
	var urls []string
	for {
		s = strings.TrimLeft(s, ","+space)
		if s == "" {
			return urls
		}
		end := strings.IndexAny(s, space)
		if end < 0 {
			end = len(s)
		}
		url := s[:end]
		urls = append(urls, strings.TrimRight(url, ","))
		s = s[end:]
		if strings.HasSuffix(url, ",") {
			continue
		}
		parens := false
		for len(s) > 0 {
			c := s[0]
			s = s[1:]
			if c == ',' && !parens {
				break
			}
			if c == '(' || c == ')' {
				parens = c == '('
			}
		}
	}
}

func links(name string, data []byte, paths map[string]bool) error {
	// Unwrap nested list and quote markers, including continuation lines.
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
	text = containers.ReplaceAllString(text, "")
	var urls []string
	for _, m := range markdown.FindAllStringIndex(text, -1) {
		urls = append(urls, destination(text[m[1]:]))
	}
	for _, m := range refs.FindAllStringSubmatch(text, -1) {
		urls = append(urls, destination(m[1]))
	}
	// Attribute values are entity-decoded by the tokenizer. Only object
	// uses data as a URL, not arbitrary data or data-* attributes.
	z := htmltoken.NewTokenizer(bytes.NewReader(data))
	for {
		kind := z.Next()
		if kind == htmltoken.ErrorToken {
			if z.Err() != io.EOF {
				return z.Err()
			}
			break
		}
		if kind != htmltoken.StartTagToken && kind != htmltoken.SelfClosingTagToken {
			continue
		}
		if kind == htmltoken.SelfClosingTagToken {
			z.NextIsNotRawText()
		}
		tag := z.Token()
		if tag.Data == "base" {
			return fmt.Errorf("HTML base element changes evidence links in %s", name)
		}
		for _, attr := range tag.Attr {
			value := strings.Trim(attr.Val, " \t\r\n\f")
			switch attr.Key {
			case "srcset":
				urls = append(urls, candidates(attr.Val)...)
			case "imagesrcset":
				if tag.Data == "link" {
					urls = append(urls, candidates(attr.Val)...)
				}
			case "data":
				if tag.Data == "object" {
					urls = append(urls, value)
				}
			case "src", "href", "xlink:href", "poster":
				urls = append(urls, value)
			}
		}
	}
	for _, ref := range urls {
		if remote.MatchString(ref) {
			continue
		}
		if i := strings.IndexAny(ref, "?#"); i >= 0 {
			ref = ref[:i]
		}
		if ref == "" {
			continue
		}
		relative, err := url.PathUnescape(ref)
		// A final slash or dot segment denotes a directory. Joining first
		// could turn scan.pdf/. into an apparently valid evidence file.
		if err != nil || path.IsAbs(relative) || strings.ContainsAny(relative, `\:`) ||
			strings.HasSuffix(relative, "/") || path.Base(relative) == "." || path.Base(relative) == ".." ||
			!paths[path.Join(path.Dir(name), relative)] {
			return fmt.Errorf("bad relative evidence link in %s", name)
		}
	}
	return nil
}

func checkEvidenceName(name string) error {
	if !utf8.ValidString(name) {
		return errors.New("expected a UTF-8 evidence filename")
	}
	if strings.EqualFold(name, "manifest.json") && name != "manifest.json" {
		return errors.New("evidence filename conflicts with manifest.json")
	}
	return nil
}

// An unused case directory needs no manifest. Once it contains evidence,
// only an explicit write may establish or replace the baseline.
func Verify(dir string, write bool) error {
	paths := map[string]bool{}
	var names []string
	var manifest bool
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name != dir {
			if err := checkEvidenceName(entry.Name()); err != nil {
				return err
			}
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() || name == dir {
			return errors.New("case must contain only regular files and directories")
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "manifest.json" {
			manifest = true
		} else {
			paths[rel] = true
			names = append(names, rel)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && !write {
			if _, statErr := os.Lstat(dir); errors.Is(statErr, fs.ErrNotExist) {
				return nil
			}
		}
		return err
	}
	if len(names) == 0 {
		if manifest || write {
			return errors.New("empty evidence directory")
		}
		return nil
	}
	slices.Sort(names)
	var rows []row
	seen := map[string]string{}
	for _, name := range names {
		data, err := safeio.Read(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		hash := sha256.Sum256(data)
		sum := hex.EncodeToString(hash[:])
		if old := seen[sum]; old != "" {
			return fmt.Errorf("duplicate evidence: %s and %s", old, name)
		}
		seen[sum] = name
		switch strings.ToLower(path.Ext(name)) {
		case ".md", ".html", ".htm":
			if err := links(name, data, paths); err != nil {
				return err
			}
		}
		rows = append(rows, row{name, sum, len(data)})
	}
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(rows); err != nil {
		return err
	}
	target := filepath.Join(dir, "manifest.json")
	if write {
		return safeio.Replace(target, buf.Bytes())
	}
	data, err := safeio.Read(target)
	if err != nil || !bytes.Equal(data, buf.Bytes()) {
		return errors.New("evidence manifest missing or changed, review before running verify --write")
	}
	return nil
}
