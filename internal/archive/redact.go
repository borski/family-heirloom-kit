package archive

import (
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
	re      *regexp.Regexp
	short   bool
	clitics string
}

var contact = regexp.MustCompile(`(?i)^(email|phone|address|birthDate|dob|location|contact|notes|privateTerms)$`)

func hidden(p object) bool {
	return p["living"] != false || p["private"] == true
}

func publicSubjects(item object, eligible map[string]bool) bool {
	for _, id := range list(item["subjects"]) {
		if !eligible[id.(string)] {
			return false
		}
	}
	return true
}

func normalize(text string) string {
	return norm.NFKC.String(strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) {
			return -1
		}
		// NFKC splits the spacing acute and the double prime.
		switch r {
		case '´':
			return '\''
		case '″':
			return '"'
		}
		return r
	}, text))
}

// HasText requires a visible value after publication normalization.
func HasText(text string) bool { return strings.TrimSpace(normalize(text)) != "" }

// Fold only the search copy. Map its byte boundaries back to the original
// prose, including trailing marks. Keep marks in other scripts and at word
// starts so they still participate in spelling and short-name boundaries.
func foldMatch(s string) (string, []int) {
	s = strings.ReplaceAll(s, "`", "'")
	if strings.IndexFunc(s, func(r rune) bool { return r >= utf8.RuneSelf }) < 0 {
		return s, nil
	}
	var text strings.Builder
	offsets := make([]int, len(s)+1)
	foldMarks := false
	for i, r := range s {
		if r == '\u0640' || foldMarks && unicode.IsMark(r) {
			continue
		}
		offsets[text.Len()] = i
		latin := unicode.Is(unicode.Latin, r)
		foldMarks = unicode.IsLetter(r) && (latin || unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Cyrillic))
		if r >= utf8.RuneSelf {
			switch {
			case strings.ContainsRune("’‘ʼ′´ʻʽ‛׳ꞌ", r):
				r = '\''
			case strings.ContainsRune("“”„‟″״«»", r):
				r = '"'
			case strings.ContainsRune("‐‑‒\u2013\u2014―−", r):
				r = '-'
			case r == 'ı':
				r = 'i'
			case latin:
				r, _ = utf8.DecodeRuneInString(norm.NFD.String(string(r)))
			}
		}
		text.WriteRune(r)
	}
	offsets[text.Len()] = len(s)
	return text.String(), offsets
}

// Simple case folding alone doesn't match sharp S to two letters.
var equivalents = func() *strings.Replacer {
	var pairs []string
	for _, s := range []string{"ss", "SS", "Ss", "sS", "ß", "ẞ"} {
		pairs = append(pairs, s, "(?:ss|ß)")
	}
	return strings.NewReplacer(pairs...)
}()

func filters(source object, eligible map[string]bool) ([]filter, error) {
	terms := map[string]bool{}
	var walk func(any, bool)
	walk = func(value any, private bool) {
		switch v := value.(type) {
		case string:
			if private {
				for part := range strings.SplitSeq(normalize(v), marker) {
					terms[strings.TrimSpace(part)] = true
				}
			}
		case []any:
			for _, item := range v {
				walk(item, private)
			}
		case object:
			private = private || v["private"] == true || v["living"] == true || !publicSubjects(v, eligible)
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
		for _, n := range []int{year(p["born"]), year(p["died"])} {
			if hidden(p) && n != 0 && !publicYears[n] {
				terms[strconv.Itoa(n)] = true
			}
		}
	}
	var rules []filter
	invalid := errors.New("private term too long or unsupported, shorten it before publication")
	for term := range terms {
		if term == "" {
			continue
		}
		if len(term) > 16*1024 {
			return nil, invalid
		}
		term, _ = foldMatch(term)
		term = strings.TrimSpace(term)
		if term == "" {
			continue // Tatweel alone has no searchable spelling.
		}
		n := utf8.RuneCountInString(term)
		short := n <= 3 && !unspaced.MatchString(term)
		var clitics string
		if short && n >= 2 {
			switch {
			case hebrew.MatchString(term):
				clitics = "ובלמכש"
			case arabic.MatchString(term):
				clitics = "وبلكف"
			}
		}
		parts := strings.Fields(term)
		for i := range parts {
			parts[i] = equivalents.Replace(regexp.QuoteMeta(parts[i]))
		}
		// An invisible separator may have been the only gap between names.
		re, err := regexp.Compile(`(?i)` + strings.Join(parts, `(?:[\s\p{Z}\x0b\x85]+)?`))
		if err != nil {
			return nil, invalid
		}
		rules = append(rules, filter{re, short, clitics})
	}
	return rules, nil
}

var unspaced = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}\p{Hangul}\p{Thai}\p{Lao}\p{Khmer}\p{Myanmar}\p{Tibetan}]`)
var hebrew = regexp.MustCompile(`^\p{Hebrew}+$`)
var arabic = regexp.MustCompile(`^\p{Arabic}+$`)

func word(c rune) bool { return unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.IsMark(c) }

const marker = "[private]"

func (a Archive) clean(value any) string {
	s, _ := value.(string)
	parts := strings.Split(normalize(s), marker)
	for i, part := range parts {
		parts[i] = a.cleanPart(part)
	}
	return strings.Join(parts, marker)
}

// Match the original text, including intersecting occurrences of the same
// term. Merge overlaps before writing, never run a rule over a replacement.
func (a Archive) cleanPart(s string) string {
	original := s
	s, offsets := foldMatch(s)
	var spans [][2]int
	for _, f := range a.filters {
		for offset := 0; offset < len(s); {
			loc := f.re.FindStringIndex(s[offset:])
			if loc == nil {
				break
			}
			start, end := offset+loc[0], offset+loc[1]
			_, size := utf8.DecodeRuneInString(s[start:])
			offset = start + size
			if f.short {
				left := s[:start]
				before, size := utf8.DecodeLastRuneInString(left)
				for n := 0; n < 3 && strings.ContainsRune(f.clitics, before); n++ {
					left = left[:len(left)-size]
					before, size = utf8.DecodeLastRuneInString(left)
				}
				after, _ := utf8.DecodeRuneInString(s[end:])
				if word(before) || word(after) {
					continue
				}
			}
			if offsets != nil {
				start, end = offsets[start], offsets[end]
			}
			spans = append(spans, [2]int{start, end})
		}
	}
	if len(spans) == 0 {
		return original
	}
	slices.SortFunc(spans, func(x, y [2]int) int { return x[0] - y[0] })
	var buf strings.Builder
	last := 0
	for _, span := range spans {
		if span[0] >= last {
			buf.WriteString(original[last:span[0]])
			buf.WriteString(marker)
		}
		last = max(last, span[1])
	}
	buf.WriteString(original[last:])
	return buf.String()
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
	text = normalize(text)
	if a.clean(text) != text {
		return errors.New("private text found, publication stopped")
	}
	return nil
}

var viewerKey = regexp.MustCompile(`^(title|people|plates|places|chapters|en|es|id|name|living|sex|parents|spouses|born|died|bio|personal|quote|parentEvidence|source|subjects|role|caption|boxes|src|rect|text|body|lat|lon|note|region|day)$`)
var viewerID = regexp.MustCompile(`^p[1-9][0-9]*$`)

func anonymousLinks(value any) bool {
	ids, ok := value.([]any)
	if !ok {
		return false
	}
	for _, id := range ids {
		if s, ok := id.(string); !ok || !viewerID.MatchString(s) {
			return false
		}
	}
	return true
}

// ApprovedImages contains only the stripped image URLs loaded for this edition.
func (a Archive) ApprovedImages() map[string]bool {
	approved := make(map[string]bool, len(a.Plates))
	for _, plate := range a.Plates {
		if plate.Src != "" {
			approved[plate.Src] = true
		}
	}
	return approved
}

// Check every media type in URL contexts. Elsewhere, retain the broad
// image check without interpreting ordinary prose like "Data: ..." as a URL.
const DataURLPattern = `(?i)d\s*a\s*t\s*a\s*:`
const ImageURLPattern = DataURLPattern + `[^"'>)]*?image/`

var dataURL = regexp.MustCompile(DataURLPattern)
var imageURL = regexp.MustCompile(ImageURLPattern)
var urlWhitespace = strings.NewReplacer(" ", "", "\t", "", "\r", "", "\n", "", "\f", "")

// StripURLWhitespace handles ASCII whitespace in decoded image URLs.
func StripURLWhitespace(text string) string { return urlWhitespace.Replace(text) }

// CheckJSON looks inside escaped strings and keys as well as anonymous
// records. A plain substring search of serialized JSON misses both cases.
func (a Archive) CheckJSON(data []byte, full bool) error {
	approved := a.ApprovedImages()
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return errors.New("invalid viewer data")
	}
	var check func(any, string) error
	check = func(v any, position string) error {
		switch item := v.(type) {
		case string:
			if imageURL.MatchString(StripURLWhitespace(item)) {
				return errors.New("unapproved inline image")
			}
			return a.Check(item)
		case []any:
			childPosition := ""
			if position == "people" {
				childPosition = "person"
			}
			for _, child := range item {
				if err := check(child, childPosition); err != nil {
					return err
				}
			}
		case object:
			if item["living"] == true {
				id, _ := item["id"].(string)
				spouses, linked := item["spouses"]
				if !full || position != "person" || item["name"] != "Living" || item["sex"] != "U" || !viewerID.MatchString(id) ||
					!anonymousLinks(item["parents"]) || !linked && len(item) != 5 ||
					linked && (len(item) != 6 || !anonymousLinks(spouses)) {
					return errors.New("identifying fields on a living record")
				}
			}
			for key, child := range item {
				if contact.MatchString(key) || key == "private" || key == "aliases" {
					return errors.New("private field found")
				}
				if !viewerKey.MatchString(key) {
					if err := a.Check(key); err != nil {
						return err
					}
				}
				if src, ok := child.(string); key == "src" && ok {
					if approved[src] {
						continue
					}
					if dataURL.MatchString(src) {
						return errors.New("unapproved inline image")
					}
				}
				if key == "name" && item["living"] == true {
					continue // Only the anonymous record validated above.
				}
				if key == "sex" && (child == "M" || child == "F" || child == "U") {
					continue
				}
				if key == "born" || key == "died" {
					if err := a.Check(strconv.Itoa(year(child))); err != nil {
						return err
					}
				}
				childPosition := ""
				if position == "archive" && key == "people" {
					childPosition = "people"
				}
				if err := check(child, childPosition); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return check(value, "archive")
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
	ids := map[string]string{}
	eligible := map[string]bool{}
	// Keep source order within each group, without leaving gaps in public IDs.
	for _, restricted := range []bool{false, true} {
		for _, v := range list(source["people"]) {
			p := v.(object)
			if hidden(p) != restricted {
				continue
			}
			id := p["id"].(string)
			ids[id] = "p" + strconv.Itoa(len(ids)+1)
			eligible[id] = !restricted
		}
	}
	rules, err := filters(source, eligible)
	if err != nil {
		return Archive{}, err
	}
	a := Archive{filters: rules, Plates: []Plate{}, Places: []Place{}}
	a.Title = *a.text(source["title"])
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
		return item["approved"] == true && item["private"] != true && item["living"] != true && publicSubjects(item, eligible)
	}
	for _, value := range list(source["plates"]) {
		item := value.(object)
		if !approved(item) {
			continue
		}
		role, _ := item["role"].(string)
		plate := Plate{Role: role, Caption: *a.text(item["caption"]), Boxes: []Box{}}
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
				b.Rect[i] = n.(float64) + 0 // JSON.stringify emits 0 for negative zero.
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
				Name: *a.text(item["name"]), Lat: item["lat"].(float64) + 0, Lon: item["lon"].(float64) + 0,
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
	spouses := map[string][]string{}
	if full {
		for _, pair := range a.couples {
			spouses[pair[0]] = append(spouses[pair[0]], pair[1])
		}
	}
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
		if full {
			if ids, ok := spouses[p.ID]; ok {
				p.Spouses = ids
			}
		} else {
			p.Parents = slices.DeleteFunc(slices.Clone(p.Parents), func(id string) bool { return !public[id] })
			p.Spouses = slices.DeleteFunc(slices.Clone(p.Spouses), func(id string) bool { return !public[id] })
			if len(p.Parents) == 0 {
				p.ParentEvidence = ""
			}
		}
		a.People = append(a.People, p)
	}
	return a
}
