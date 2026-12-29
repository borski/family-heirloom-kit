package publish

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	kit "github.com/borski/family-heirloom-kit"
	"github.com/borski/family-heirloom-kit/internal/assets"
)

func TestReviewedMemorial(t *testing.T) {
	data, err := kit.Defaults.ReadFile("examples/demo-dossier/dossier.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range [][2]string{
		{`"living": false`, `"living": true`},
		{`"died": 2014,`, ``},
		{`"approved": true`, `"approved": false`},
		{`"title": "In remembrance"`, `"title": " "`},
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
