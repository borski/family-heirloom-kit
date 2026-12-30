package publish

import (
	"bytes"
	"encoding/json"
	"html/template"
	"strings"
	"testing"

	kit "github.com/borski/family-heirloom-kit"
	"github.com/borski/family-heirloom-kit/internal/assets"
)

func TestMemorialCover(t *testing.T) {
	data, err := kit.Defaults.ReadFile("examples/demo-dossier/dossier.json")
	if err != nil {
		t.Fatal(err)
	}
	var input map[string]any
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatal(err)
	}
	source := input["archive"].(map[string]any)
	plates := source["plates"].([]any)
	source["plates"] = []any{}
	empty, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]byte{empty, bytes.Replace(data, []byte(`"approved": true`), []byte(`"approved": false`), len(plates))} {
		if _, _, err := readMemorial(invalid, "en"); err == nil || !strings.Contains(err.Error(), "cover plate") {
			t.Fatal("accepted an empty or unapproved plate collection", err)
		}
	}
	l, err := assets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r := renderer{Loader: l, theme: "classic-folio", templates: map[string]*template.Template{}}
	for _, role := range []string{"portrait", "scene", "scan", "chart"} {
		changed := bytes.Replace(data, []byte(`"role": "portrait"`), []byte(`"role": "`+role+`"`), 1)
		a, edition, err := readMemorial(changed, "en")
		if err != nil {
			t.Fatal(role, err)
		}
		a.Plates[0].Src = "data:image/jpeg\x3bbase64,YQ=="
		doc, err := r.memorial(a, edition, "en")
		cover, _, _ := strings.Cut(string(doc), "</article>")
		if err != nil || !strings.Contains(cover, a.Plates[0].Src) || !strings.Contains(cover, a.Plates[0].Caption.EN) {
			t.Fatal("missing cover image", role, err)
		}
		if role != "portrait" {
			book, err := r.book(a)
			first, _, _ := strings.Cut(string(book), "</article>")
			if err != nil || strings.Contains(first, a.Plates[0].Src) || !strings.Contains(cover, `class="cover-plate"`) {
				t.Fatal("family and memorial covers must use different selections", role, err)
			}
		}
	}
}

func TestOnlyEncodedPixelsAreOmittedFromTextChecks(t *testing.T) {
	const url = "data:image/png\x3bbase64,"
	const before = `<img src="` + url
	const after = `" alt="2023"><img src="external">`
	in, want := before+"2010"+after, before+after
	if got, err := withoutPixels([]byte(in), map[string]bool{url + "2010": true}); err != nil || string(got) != want {
		t.Fatal("lost an attribute, external link or malformed image", got)
	}
}

func TestReviewedMemorial(t *testing.T) {
	data, err := kit.Defaults.ReadFile("examples/demo-dossier/dossier.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"title": "In remembrance"`, `"title": "Demo\u0001Finch"`},
		{`"citations": ["Libro`, `"citations": ["O\u0092Brien`},
		{`"es": {`, `"e\ufffcs": {`},
		{`"archive": {`, `"archive": {"privateTerms":["A\u007fB"],`},
	} {
		changed := bytes.Replace(data, []byte(change[0]), []byte(change[1]), 1)
		if _, _, err := readMemorial(changed, "en"); err == nil || !strings.Contains(err.Error(), "unsafe control") {
			t.Fatal("expected control failure before selecting an edition", err)
		}
	}
	for _, change := range [][2]string{
		{`"title": "In remembrance"`, `"title": "In\u0000 remembrance"`},
		{`"citations": ["Libro`, `"citations": ["Li\u0000bro`},
		{`"es": {`, `"e\u0000s": {`},
		{`"archive": {`, `"archive": {"privateTerms":["A\u0000B"],`},
	} {
		changed := bytes.Replace(data, []byte(change[0]), []byte(change[1]), 1)
		if _, _, err := readMemorial(changed, "en"); err == nil || err.Error() != "NUL in JSON string" {
			t.Fatal("expected NUL failure before selecting an edition", err)
		}
	}
	for _, change := range [][2]string{
		{`"archive": {`, `"archive": {}, "archive": {`},
		{`"living": false`, `"living": true, "living": false`},
		{`"en": {`, `"en": {"approved": false,`},
		{`"es": {`, `"es": {"appr\u006fved": false,`},
		{`"en": {`, `"en": {"Approved": false,`},
	} {
		changed := bytes.Replace(data, []byte(change[0]), []byte(change[1]), 1)
		if _, _, err := readMemorial(changed, "en"); err == nil || err.Error() != "duplicate JSON object key" {
			t.Fatal("expected duplicate key failure before decoding dossier", err)
		}
	}
	for _, change := range [][2]string{
		{`"living": false`, `"living": true`},
		{`"died": 2014,`, ``},
		{`"approved": true`, `"approved": false`},
		{`"title": "In remembrance"`, `"title": " "`},
		{`"title": "In remembrance"`, `"title": "\u200b"`},
		{`"summary":`, `"unexpected":`},
		{`"timeline": [`, `"timeline": [["only one column"],`},
		{`"archive": {`, `"archive": {"privateTerms":["Dear Registrar"],`},
		{`"biography": "Eva`, `"biography": "We`},
	} {
		changed := bytes.Replace(data, []byte(change[0]), []byte(change[1]), 1)
		if _, _, err := readMemorial(changed, "en"); err == nil {
			t.Fatalf("invalid memorial passed: %s", change[0])
		}
	}
	a, edition, err := readMemorial(data, "es")
	if err != nil {
		t.Fatal(err)
	}
	edition.Citations = append(edition.Citations, "<script>example</script>")
	l, err := assets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r := renderer{Loader: l, theme: "classic-folio", templates: map[string]*template.Template{}}
	doc, err := r.memorial(a, edition, "es")
	if err != nil {
		t.Fatal(err)
	}
	for _, phrase := range []string{`lang="es"`, "Una vida junto al agua", "tumba 12", "Carta costera", "Preguntas pendientes", "Solicitud de certificación", "&lt;script&gt;example"} {
		if !strings.Contains(string(doc), phrase) {
			t.Fatal("missing selected content", phrase)
		}
	}
	if strings.Contains(string(doc), "Dear Registrar") || strings.Contains(string(doc), "<script>example") {
		t.Fatal("unselected edition or unsafe text included")
	}
}

func TestRegionalMemorialRequiresExactApprovalAndUsesPrimaryLanguage(t *testing.T) {
	data, err := kit.Defaults.ReadFile("examples/demo-dossier/dossier.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en-GB", "es-MX"} {
		if _, _, err := readMemorial(data, lang); err == nil {
			t.Fatal("borrowed approval from the primary language", lang)
		}
	}
	data = bytes.Replace(data, []byte(`"en": {`), []byte(`"en-GB": {`), 1)
	data = bytes.Replace(data, []byte(`"es": {`), []byte(`"es-MX": {`), 1)
	if _, _, err := readMemorial(data, "en-GB"); err != nil {
		t.Fatal(err)
	}
	bad := bytes.Replace(data, []byte(`"biography": "Eva`), []byte(`"biography": "We`), 1)
	if _, _, err := readMemorial(bad, "en-GB"); err == nil || !strings.Contains(err.Error(), "narrator") {
		t.Fatal("skipped regional English narrator check", err)
	}
	a, edition, err := readMemorial(data, "es-MX")
	if err != nil {
		t.Fatal(err)
	}
	l, err := assets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r := renderer{Loader: l, theme: "classic-folio", templates: map[string]*template.Template{}}
	doc, err := r.memorial(a, edition, "es-MX")
	if err != nil || !strings.Contains(string(doc), `lang="es-MX"`) || !strings.Contains(string(doc), "Carta costera") ||
		!strings.Contains(string(doc), "S.S. Carpathia.") || strings.Contains(string(doc), "Coast Chart No.") {
		t.Fatal("incorrect regional annotation or fallback", err)
	}
}
