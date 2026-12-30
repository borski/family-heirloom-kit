// Package archive validates private inputs and projects them onto a public schema.
package archive

import (
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"

	kit "github.com/borski/family-heirloom-kit"
)

// Only the local keywords in archive.schema.json. No external resolution.
type rule struct {
	Type, Pattern                 string
	Reference                     string           `json:"$ref"`
	Defs                          map[string]*rule `json:"$defs"`
	Properties                    map[string]*rule
	Required, Enum                []string
	AdditionalProperties          *bool
	OneOf                         []*rule
	Items                         *rule
	MinItems, MaxItems, MinLength int
	UniqueItems                   bool
	Minimum, Maximum              float64
}

var schema = func() rule {
	data, err := kit.Defaults.ReadFile("archive.schema.json")
	if err != nil {
		panic(err)
	}
	var s rule
	if err := json.Unmarshal(data, &s); err != nil {
		panic(err)
	}
	return s
}()

type object = map[string]any

func (r *rule) matches(value any) bool {
	if r.Reference != "" {
		return schema.Defs[strings.TrimPrefix(r.Reference, "#/$defs/")].matches(value)
	}
	if len(r.OneOf) > 0 {
		n := 0
		for _, option := range r.OneOf {
			if option.matches(value) {
				n++
			}
		}
		return n == 1
	}
	if r.Enum != nil {
		s, ok := value.(string)
		return ok && slices.Contains(r.Enum, s)
	}
	switch v := value.(type) {
	case string:
		return r.Type == "string" && len(strings.TrimSpace(v)) >= r.MinLength &&
			(r.Pattern == "" || regexp.MustCompile(r.Pattern).MatchString(v))
	case float64:
		return (r.Type == "number" || r.Type == "integer" && math.Trunc(v) == v) && v >= r.Minimum && v <= r.Maximum
	case bool:
		return r.Type == "boolean"
	case []any:
		if r.Type != "array" || len(v) < r.MinItems || r.MaxItems > 0 && len(v) > r.MaxItems {
			return false
		}
		for i, item := range v {
			if !r.Items.matches(item) || r.UniqueItems && slices.Contains(v[:i], item) {
				return false
			}
		}
		return true
	case object:
		if r.Type != "object" {
			return false
		}
		for _, key := range r.Required {
			if _, ok := v[key]; !ok {
				return false
			}
		}
		for key, item := range v {
			if child := r.Properties[key]; child != nil {
				if !child.matches(item) {
					return false
				}
			} else if r.AdditionalProperties != nil && !*r.AdditionalProperties {
				return false
			}
		}
		return true
	}
	return false
}

func validate(data []byte) (object, error) {
	var source object
	if err := json.Unmarshal(data, &source); err != nil || !schema.matches(source) {
		return nil, errors.New("input does not match archive.schema.json")
	}
	byID := map[string]object{}
	for _, value := range source["people"].([]any) {
		p := value.(object)
		id := p["id"].(string)
		if byID[id] != nil {
			return nil, errors.New("duplicate person ID")
		}
		if died, born := year(p["died"]), year(p["born"]); died > 0 && (p["living"] == true || died < born) {
			return nil, errors.New("contradictory dates")
		}
		byID[id] = p
	}
	visited := map[string]bool{}
	var visit func(string) bool
	visit = func(id string) bool {
		if done, ok := visited[id]; ok {
			return done
		}
		visited[id] = false
		if byID[id] == nil {
			return false
		}
		for _, parent := range list(byID[id]["parents"]) {
			if !visit(parent.(string)) {
				return false
			}
		}
		visited[id] = true
		return true
	}
	for id := range byID {
		for _, spouse := range list(byID[id]["spouses"]) {
			if spouse == id || byID[spouse.(string)] == nil {
				return nil, errors.New("invalid spouse reference")
			}
		}
		if !visit(id) {
			return nil, errors.New("missing parent or ancestry cycle")
		}
	}
	files := map[string]string{}
	for _, plate := range list(source["plates"]) {
		file := plate.(object)["file"].(string)
		key := strings.ToLower(file)
		if files[key] != "" {
			return nil, errors.New("duplicate plate file")
		}
		files[key] = file
		for _, box := range list(plate.(object)["boxes"]) {
			r := box.(object)["rect"].([]any)
			x, y, w, h := r[0].(float64), r[1].(float64), r[2].(float64), r[3].(float64)
			if w == 0 || h == 0 || x+w > 100 || y+h > 100 {
				return nil, errors.New("scan box outside the image")
			}
		}
	}
	chapters := map[string]bool{}
	for _, value := range list(source["chapters"]) {
		c := value.(object)
		id := c["id"].(string)
		if chapters[id] {
			return nil, errors.New("duplicate chapter ID")
		}
		chapters[id] = true
		for _, ref := range list(c["plates"]) {
			file := ref.(string)
			if files[strings.ToLower(file)] != file {
				return nil, errors.New("unknown chapter plate")
			}
		}
	}
	return source, nil
}

func list(v any) []any {
	items, _ := v.([]any)
	return items
}

func year(v any) int {
	n, _ := v.(float64)
	return int(n)
}
