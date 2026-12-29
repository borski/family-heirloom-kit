package archive

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func draft(people []object) ([]byte, error) {
	data, err := json.MarshalIndent(object{"title": "Family archive", "people": people}, "", "  ")
	if err != nil {
		return nil, err
	}
	if _, err := validate(data); err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

var block = regexp.MustCompile(`(?s)^---\n(.*?)\n---(?:\n|$)`)
var field = regexp.MustCompile(`^(\w+):\s*(.*)$`)
var heading = regexp.MustCompile(`(?m)^# (.+)$`)

func ImportVault(dir string) ([]byte, error) {
	var people []object
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name != dir && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".md") {
			return nil
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		note := strings.ReplaceAll(string(data), "\r\n", "\n")
		match := block.FindStringSubmatch(note)
		if match == nil {
			return nil
		}
		fields := map[string]string{}
		for line := range strings.SplitSeq(match[1], "\n") {
			pair := field.FindStringSubmatch(line)
			if pair == nil {
				return errors.New("use one field per line in vault front matter")
			}
			if _, exists := fields[pair[1]]; exists {
				return errors.New("duplicate vault field")
			}
			v := strings.TrimSpace(pair[2])
			if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[0] == v[len(v)-1] {
				v = v[1 : len(v)-1]
			}
			fields[pair[1]] = v
		}
		if fields["type"] != "person" && fields["name"] == "" {
			return nil
		}
		if fields["id"] == "" {
			fields["id"] = strings.TrimSuffix(entry.Name(), ".md")
		}
		if fields["name"] == "" {
			fields["name"] = "Unknown"
			if h := heading.FindStringSubmatch(note); h != nil {
				fields["name"] = h[1]
			}
		}
		living := fields["living"] != "false"
		p := object{"id": fields["id"], "name": fields["name"], "living": living, "sex": "U"}
		if fields["private"] != "" && fields["private"] != "false" {
			p["private"] = true
		}
		for _, k := range []string{"sex", "bio", "personal", "source", "quote", "parentEvidence"} {
			if fields[k] != "" {
				p[k] = fields[k]
			}
		}
		for _, k := range []string{"born", "died"} {
			if fields[k] != "" && (k != "died" || !living) {
				n, err := strconv.Atoi(fields[k])
				if err != nil {
					return errors.New("expected numeric year")
				}
				p[k] = n
			}
		}
		for _, key := range []string{"parents", "spouses"} {
			ids := []string{}
			for id := range strings.SplitSeq(strings.Trim(fields[key], "[]"), ",") {
				if id = strings.TrimSpace(id); id != "" {
					ids = append(ids, id)
				}
			}
			p[key] = ids
		}
		people = append(people, p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return draft(people)
}
