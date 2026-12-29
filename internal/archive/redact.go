package archive

import (
	"cmp"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type Text struct {
	EN string `json:"en"`
	ES string `json:"es,omitempty"`
}

type Person struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Living         bool     `json:"living"`
	Sex            string   `json:"sex"`
	Parents        []string `json:"parents"`
	Spouses        []string `json:"spouses,omitempty"`
	Born           int      `json:"born,omitempty"`
	Died           int      `json:"died,omitempty"`
	Bio            *Text    `json:"bio,omitempty"`
	Personal       *Text    `json:"personal,omitempty"`
	Quote          *Text    `json:"quote,omitempty"`
	ParentEvidence string   `json:"parentEvidence,omitempty"`
	Source         string   `json:"source,omitempty"`
}

type Box struct {
	Rect [4]float64 `json:"rect"`
	Text Text       `json:"text"`
}

type Plate struct {
	Subjects []string `json:"subjects,omitempty"`
	Role     string   `json:"role,omitempty"`
	Caption  Text     `json:"caption"`
	Boxes    []Box    `json:"boxes"`
	Src      string   `json:"src,omitempty"`
}

type Chapter struct {
	Title  Text  `json:"title"`
	Body   Text  `json:"body"`
	Plates []int `json:"plates"`
}

type Place struct {
	Name   Text    `json:"name"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Note   *Text   `json:"note,omitempty"`
	Region string  `json:"region,omitempty"`
	Day    int     `json:"day,omitempty"`
}

// A template can only see reviewed fields. Source paths and filters stay private.
type Archive struct {
	Title    Text      `json:"title"`
	People   []Person  `json:"people"`
	Plates   []Plate   `json:"plates"`
	Places   []Place   `json:"places"`
	Chapters []Chapter `json:"chapters,omitempty"`
	couples  [][2]string
	files    []string
	filters  []filter
}

func (a Archive) PlateFile(i int) string { return a.files[i] }

type filter struct {
	re    *regexp.Regexp
	short bool
}

var contact = regexp.MustCompile(`(?i)^(email|phone|address|birthDate|dob|location|contact|notes|privateTerms)$`)

func hidden(p object) bool {
	return p["living"] != false || p["private"] == true
}

func filters(source object) []filter {
	terms := map[string]bool{}
	var walk func(any, bool)
	walk = func(value any, private bool) {
		switch v := value.(type) {
		case string:
			if private {
				terms[strings.TrimSpace(norm.NFKC.String(v))] = true
			}
		case []any:
			for _, item := range v {
				walk(item, private)
			}
		case object:
			private = private || v["private"] == true || v["living"] == true
			for k, item := range v {
				// Schema-validated references and enums aren't strings from the
				// private narrative. A reference to "a" must not erase every article.
				switch k {
				case "id", "parents", "spouses", "subjects", "sex", "role", "parentEvidence":
					continue
				}
				walk(item, private || contact.MatchString(k))
			}
		}
	}
	walk(source, false)
	publicYears := map[int]bool{}
	for _, v := range list(source["people"]) {
		p := v.(object)
		if !hidden(p) {
			publicYears[year(p["born"])] = true
			publicYears[year(p["died"])] = true
		}
	}
	for _, v := range list(source["people"]) {
		p := v.(object)
		if born := year(p["born"]); hidden(p) && born != 0 && !publicYears[born] {
			terms[strconv.Itoa(born)] = true
		}
	}
	var ordered []string
	for term := range terms {
		if term != "" && term != "Living" {
			ordered = append(ordered, term)
		}
	}
	slices.SortFunc(ordered, func(x, y string) int {
		return cmp.Or(cmp.Compare(len(y), len(x)), strings.Compare(x, y))
	})
	var rules []filter
	for _, term := range ordered {
		parts := strings.Fields(term)
		for i := range parts {
			parts[i] = regexp.QuoteMeta(parts[i])
		}
		rules = append(rules, filter{regexp.MustCompile(`(?i)` + strings.Join(parts, `[\s\p{Z}]+`)), utf8.RuneCountInString(term) <= 3})
	}
	return rules
}

func word(c rune) bool { return unicode.IsLetter(c) || unicode.IsNumber(c) }

func (a Archive) clean(value any) string {
	s, _ := value.(string)
	s = norm.NFKC.String(s)
	for _, f := range a.filters {
		if !f.short {
			s = f.re.ReplaceAllString(s, "[private]")
			continue
		}
		var buf strings.Builder
		last := 0
		for _, loc := range f.re.FindAllStringIndex(s, -1) {
			before, _ := utf8.DecodeLastRuneInString(s[:loc[0]])
			after, _ := utf8.DecodeRuneInString(s[loc[1]:])
			if word(before) || word(after) {
				continue
			}
			buf.WriteString(s[last:loc[0]])
			buf.WriteString("[private]")
			last = loc[1]
		}
		buf.WriteString(s[last:])
		s = buf.String()
	}
	return s
}

func (a Archive) text(v any) *Text {
	if v == nil {
		return nil
	}
	if t, ok := v.(object); ok {
		return &Text{a.clean(t["en"]), a.clean(t["es"])}
	}
	return &Text{EN: a.clean(v)}
}

func (a Archive) Check(text string) error {
	text = norm.NFKC.String(text)
	for _, f := range a.filters {
		if !f.re.MatchString(text) {
			continue
		}
		if !f.short || a.clean(text) != text {
			return errors.New("private text found, publication stopped")
		}
	}
	return nil
}

// CheckJSON looks inside escaped strings and keys as well as anonymous
// records. A plain substring search of serialized JSON misses both cases.
func (a Archive) CheckJSON(data []byte, full bool) error {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return errors.New("invalid viewer data")
	}
	var check func(any) error
	check = func(v any) error {
		switch item := v.(type) {
		case string:
			return a.Check(item)
		case []any:
			for _, child := range item {
				if err := check(child); err != nil {
					return err
				}
			}
		case object:
			if item["living"] == true {
				if !full || len(item) != 5 || item["name"] != "Living" || item["sex"] != "U" ||
					item["id"] == nil || item["parents"] == nil {
					return errors.New("identifying fields on a living record")
				}
			}
			for key, child := range item {
				if contact.MatchString(key) || key == "private" || key == "aliases" {
					return errors.New("private field found")
				}
				if err := a.Check(key); err != nil {
					return err
				}
				if err := check(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return check(value)
}

func (a Archive) Verify() error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return a.CheckJSON(data, true)
}

func Read(data []byte) (Archive, error) {
	source, err := validate(data)
	if err != nil {
		return Archive{}, err
	}
	a := Archive{filters: filters(source), Plates: []Plate{}, Places: []Place{}}
	a.Title = *a.text(source["title"])
	ids := map[string]string{}
	eligible := map[string]bool{}
	for i, v := range list(source["people"]) {
		p := v.(object)
		id := p["id"].(string)
		ids[id] = "p" + strconv.Itoa(i+1)
		eligible[id] = !hidden(p)
	}
	for _, v := range list(source["people"]) {
		p := v.(object)
		person := Person{ID: ids[p["id"].(string)], Name: "Living", Living: hidden(p), Sex: "U", Parents: []string{}}
		for _, other := range list(p["spouses"]) {
			id := other.(string)
			a.couples = append(a.couples, [2]string{person.ID, ids[id]})
			if !person.Living && eligible[id] {
				person.Spouses = append(person.Spouses, ids[id])
			}
		}
		for _, id := range list(p["parents"]) {
			person.Parents = append(person.Parents, ids[id.(string)])
		}
		if !person.Living {
			person.Name = a.clean(p["name"])
			if sex, ok := p["sex"].(string); ok {
				person.Sex = sex
			}
			person.Born, person.Died = year(p["born"]), year(p["died"])
			person.Bio, person.Personal = a.text(p["bio"]), a.text(p["personal"])
			person.Quote = a.text(p["quote"])
			person.ParentEvidence = a.clean(p["parentEvidence"])
			person.Source = a.clean(p["source"])
		}
		a.People = append(a.People, person)
	}
	approved := func(item object) bool {
		if item["approved"] != true || item["private"] == true || item["living"] == true {
			return false
		}
		for _, id := range list(item["subjects"]) {
			if !eligible[id.(string)] {
				return false
			}
		}
		return true
	}
	for _, value := range list(source["plates"]) {
		item := value.(object)
		if !approved(item) {
			continue
		}
		plate := Plate{Role: a.clean(item["role"]), Caption: *a.text(item["caption"]), Boxes: []Box{}}
		for _, id := range list(item["subjects"]) {
			plate.Subjects = append(plate.Subjects, ids[id.(string)])
		}
		for _, v := range list(item["boxes"]) {
			box := v.(object)
			if box["private"] == true || box["living"] == true {
				continue
			}
			b := Box{Text: *a.text(box["text"])}
			for i, n := range list(box["rect"]) {
				b.Rect[i] = n.(float64)
			}
			plate.Boxes = append(plate.Boxes, b)
		}
		a.files = append(a.files, item["file"].(string))
		a.Plates = append(a.Plates, plate)
	}
	for _, value := range list(source["chapters"]) {
		item := value.(object)
		c := Chapter{Title: *a.text(item["title"]), Body: *a.text(item["body"]), Plates: []int{}}
		for _, file := range list(item["plates"]) {
			if i := slices.Index(a.files, file.(string)); i >= 0 {
				c.Plates = append(c.Plates, i)
			}
		}
		a.Chapters = append(a.Chapters, c)
	}
	for _, value := range list(source["places"]) {
		item := value.(object)
		if approved(item) {
			a.Places = append(a.Places, Place{
				Name: *a.text(item["name"]), Lat: item["lat"].(float64), Lon: item["lon"].(float64),
				Note: a.text(item["note"]), Region: a.clean(item["region"]), Day: year(item["day"]),
			})
		}
	}
	return a, nil
}

// Viewer returns a copy with no unused personal narration. The clean edition
// removes the anonymous records and any references to them too.
func (a Archive) Viewer(full bool) Archive {
	public := map[string]bool{}
	for _, p := range a.People {
		public[p.ID] = !p.Living
	}
	people := a.People
	a.People = []Person{}
	for _, p := range people {
		if !full && p.Living {
			continue
		}
		p.Personal = nil
		if !full {
			p.Parents = slices.DeleteFunc(slices.Clone(p.Parents), func(id string) bool { return !public[id] })
			if len(p.Parents) == 0 {
				p.ParentEvidence = ""
			}
		}
		a.People = append(a.People, p)
	}
	return a
}
