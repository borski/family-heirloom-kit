package publish

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/borski/family-heirloom-kit/internal/archive"
	"github.com/borski/family-heirloom-kit/internal/assets"
	"github.com/borski/family-heirloom-kit/internal/safeio"
)

type memorial struct {
	Approved                                                                                     bool
	Title, Summary, Life, Biography, Locator, Sources, Questions, QuestionsText, Request, Letter string
	Timeline, Locations                                                                          [][]string
	Records, Citations                                                                           []string
}

var language = regexp.MustCompile(`^[a-z]{2,3}(-[a-zA-Z0-9]{2,8})*$`)

func readMemorial(data []byte, lang string) (archive.Archive, memorial, error) {
	// Reject duplicate keys and unsafe characters in every edition, even unselected ones.
	if err := archive.CheckJSONKeys(data); err != nil {
		return archive.Archive{}, memorial{}, err
	}
	var input struct {
		Archive  json.RawMessage
		Editions map[string]memorial
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
		return archive.Archive{}, memorial{}, errors.New("invalid dossier.json")
	}
	a, err := archive.Read(input.Archive)
	m := input.Editions[lang]
	if err != nil {
		return a, m, err
	}
	if !language.MatchString(lang) || !m.Approved {
		return a, m, errors.New("choose an approved dossier language")
	}
	// The schema already constrains a supplied role. Check the approved
	// plate count first, since every submitted image may have been withheld.
	if len(a.People) != 1 || a.People[0].Living || a.People[0].Died == 0 || len(a.Plates) != 3 || a.Plates[0].Role == "" ||
		len(a.Plates[1].Boxes) == 0 || len(a.Plates[2].Boxes) == 0 {
		return a, m, errors.New("a memorial needs one deceased subject with a death year, an approved cover plate with a role and two annotated records")
	}
	if len(m.Records) != 2 || len(m.Citations) == 0 || len(m.Timeline) == 0 || len(m.Locations) == 0 {
		return a, m, errors.New("missing record notes, citations, timeline or locator")
	}
	required := []string{m.Title, m.Summary, m.Life, m.Biography, m.Locator, m.Sources, m.Questions, m.QuestionsText, m.Request, m.Letter}
	required = append(required, m.Records...)
	required = append(required, m.Citations...)
	for _, rows := range [][][]string{m.Timeline, m.Locations} {
		for _, row := range rows {
			if len(row) != 2 {
				return a, m, errors.New("each timeline or locator row needs two columns")
			}
			required = append(required, row...)
		}
	}
	for _, s := range required {
		if !archive.HasText(s) {
			return a, m, errors.New("missing dossier text")
		}
		if err := a.Check(s); err != nil {
			return a, m, err
		}
	}
	if err := a.Verify(); err != nil {
		return a, m, err
	}
	primary, _, _ := strings.Cut(lang, "-")
	if primary == "en" {
		a.People[0].Bio = &archive.Text{EN: m.Biography}
		if err := a.Prose("chronicle"); err != nil {
			return a, m, err
		}
	}
	return a, m, nil
}

func rows(items [][]string) template.HTML {
	var b strings.Builder
	for _, pair := range items {
		fmt.Fprintf(&b, `<tr><th scope="row">%s</th><td>%s</td></tr>`, template.HTMLEscapeString(pair[0]), template.HTMLEscapeString(pair[1]))
	}
	return template.HTML(b.String())
}

func (r renderer) memorial(a archive.Archive, m memorial, lang string) (template.HTML, error) {
	primary, _, _ := strings.Cut(lang, "-")
	p := a.People[0]
	cover, err := r.cover(p.Name, m.Title, date(p.Born)+" · "+date(p.Died), m.Summary, a.Plates[:1])
	if err != nil {
		return "", err
	}
	pages := []template.HTML{cover}
	for i, plate := range a.Plates[1:] {
		mat, err := r.mat(plate)
		if err != nil {
			return "", err
		}
		var note strings.Builder
		for j, box := range plate.Boxes {
			text := box.Text.EN
			if primary == "es" && box.Text.ES != "" {
				text = box.Text.ES
			}
			fmt.Fprintf(&note, "<b>%d.</b> %s ", j+1, template.HTMLEscapeString(text))
		}
		if len(plate.Subjects) > 0 {
			note.WriteString(template.HTMLEscapeString(p.Name) + " · ")
		}
		note.WriteString(template.HTMLEscapeString(m.Records[i]))
		name := "dossier/life.html"
		data := fields{"Title": m.Life, "Mat": mat, "Note": template.HTML(note.String()), "Timeline": rows(m.Timeline), "Biography": m.Biography}
		if i == 1 {
			name = "dossier/locator.html"
			data["Title"] = m.Locator
			data["Locations"] = rows(m.Locations)
		}
		page, err := r.render(name, data)
		if err != nil {
			return "", err
		}
		pages = append(pages, page)
	}
	var citations strings.Builder
	for _, citation := range m.Citations {
		fmt.Fprintf(&citations, "<li>%s</li>", template.HTMLEscapeString(citation))
	}
	sources, err := r.render("dossier/sources.html", fields{
		"Title": m.Sources, "Citations": template.HTML(citations.String()), "Questions": m.Questions,
		"QuestionsText": m.QuestionsText, "Request": m.Request, "Letter": m.Letter,
	})
	if err != nil {
		return "", err
	}
	return r.sheets(a, append(pages, sources), m.Title, lang, "book/print.css", "dossier/print.css")
}

// Dossier renders only the selected edition, with no family-site or GEDCOM side effects.
func Dossier(dir, theme, lang string) error {
	if !slices.Contains(themes, theme) {
		return errors.New("unknown theme")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	lock, err := safeio.Lock(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	data, err := safeio.Read(filepath.Join(dir, "dossier.json"))
	if err != nil {
		return err
	}
	a, m, err := readMemorial(data, lang)
	if err != nil {
		return err
	}
	src, err := images(a, dir, false, false)
	if err != nil {
		return err
	}
	for i := range a.Plates {
		a.Plates[i].Src = src[i]
	}
	l, err := assets.Open(dir)
	if err != nil {
		return err
	}
	defer l.Close()
	r := renderer{Loader: l, theme: theme, templates: map[string]*template.Template{}}
	doc, err := r.memorial(a, m, lang)
	if err != nil {
		return err
	}
	if err := checkText(a, "dossier.html", []byte(doc)); err != nil {
		return err
	}
	out := filepath.Join(dir, "dist")
	if err := os.Mkdir(out, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	if info, err := os.Lstat(out); err != nil || !info.IsDir() {
		return errors.New("dist must be a dedicated directory, not a link")
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() != "dossier.pdf" || !entry.Type().IsRegular() {
			return errors.New("use a separate directory for the dossier")
		}
	}
	if err := os.Chmod(out, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".checks-memorial-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := os.WriteFile(filepath.Join(stage, "book.html"), []byte(doc), 0600); err != nil {
		return err
	}
	if err := printBook(stage, 4, a.Title.EN); err != nil {
		return err
	}
	return os.Rename(filepath.Join(stage, "book.pdf"), filepath.Join(out, "dossier.pdf"))
}
