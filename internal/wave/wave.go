// Package wave verifies the manifest format shared with swarm/verify-wave.mjs.
package wave

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/borski/family-heirloom-kit/internal/safeio"
)

type row struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

var refs = regexp.MustCompile(`(?im)\]\(\s*(?:<([^>]+)>|([^\s)]+))|^\s*\[[^]]+\]:\s*(\S+)|\b(?:src|href)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'<>]+))`)
var remote = regexp.MustCompile(`(?i)^(https?:|mailto:|data:)`)

func links(name string, data []byte, paths map[string]bool) error {
	for _, m := range refs.FindAllStringSubmatch(string(data), -1) {
		ref := strings.Join(m[1:4], "")
		if ref == "" {
			ref = strings.TrimSpace(html.UnescapeString(strings.Join(m[4:], "")))
		}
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
		if err != nil || path.IsAbs(relative) || strings.ContainsAny(relative, `\:`) ||
			!paths[path.Join(path.Dir(name), relative)] {
			return fmt.Errorf("bad relative evidence link in %s", name)
		}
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
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() || name == dir {
			return errors.New("case must contain only regular files and directories")
		}
		if strings.EqualFold(entry.Name(), "manifest.json") && entry.Name() != "manifest.json" {
			return errors.New("evidence filename conflicts with manifest.json")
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
