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
	"unicode/utf8"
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
var decimalYear = regexp.MustCompile(`^[0-9]{1,4}$`)

func unquoteField(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[0] == v[len(v)-1] {
		return v[1 : len(v)-1]
	}
	return v
}

// A quoted alias may contain a comma, for example a surname-first name.
// Reject ambiguous quoting rather than silently losing a private name.
func vaultList(value string) ([]string, error) {
	items := []string{}
	value = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(value, "["), "]"))
	for value != "" {
		var item string
		if value[0] == '"' || value[0] == '\'' {
			var closed bool
			item, value, closed = strings.Cut(value[1:], value[:1])
			value = strings.TrimSpace(value)
			if !closed || value != "" && value[0] != ',' {
				return nil, errors.New("invalid quoted vault list")
			}
			value = strings.TrimPrefix(value, ",")
		} else {
			item, value, _ = strings.Cut(value, ",")
		}
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
		value = strings.TrimSpace(value)
	}
	return items, nil
}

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
		if !utf8.Valid(data) {
			return errors.New("expected UTF-8 vault note")
		}
		note := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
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
			fields[pair[1]] = unquoteField(pair[2])
		}
		if kind, typed := fields["type"]; kind != "person" && (typed || fields["name"] == "") {
			return nil
		}
		if fields["id"] == "" {
			fields["id"] = strings.TrimSuffix(entry.Name(), ".md")
		}
		if fields["name"] == "" {
			fields["name"] = "Unknown"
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
			if fields[k] == "" {
				continue
			}
			n, err := strconv.Atoi(fields[k])
			if err != nil || !decimalYear.MatchString(fields[k]) || n == 0 {
				return errors.New("expected decimal year from 1 to 9999")
			}
			if k != "died" || !living {
				p[k] = n
			}
		}
		for _, key := range []string{"parents", "spouses", "aliases"} {
			if key == "aliases" && fields[key] == "" {
				continue
			}
			items, err := vaultList(fields[key])
			if err != nil {
				return err
			}
			p[key] = items
		}
		people = append(people, p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return draft(people)
}
