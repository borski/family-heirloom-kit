package publish

import (
	"html/template"
	"strings"
	"testing"

	"github.com/borski/family-heirloom-kit/internal/archive"
	"github.com/borski/family-heirloom-kit/internal/assets"
)

func TestViewerIslandPreservesAttributesAndRejectsDuplicateIDs(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"Test","people":[{"id":"a","name":"Demo Finch","living":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	const island = `<script type="application/json" id="archive">{}</script>`
	for _, id := range []string{`id="archive"`, `Id='ArCHive'`, `ID=archive`} {
		good := strings.Replace(island, `id="archive"`, id, 1)
		if err := checkText(a, "index.html", []byte(good)); err != nil {
			t.Fatal(id, err)
		}
		for _, bad := range []string{
			`<div ` + id + `></div>` + island, island + `<script ` + id + `></script>`, island + good,
			strings.Replace(island, `<script `, `<script `+id+` `, 1),
			strings.Replace(good, `<script `, `<script title="Demo Finch" `, 1),
			strings.Replace(good, `<script `, `<script title="> Demo&#32;Finch" `, 1),
			strings.Replace(good, `type=`, `type="text/plain" type=`, 1),
		} {
			if err := checkText(a, "full.html", []byte(bad)); err == nil {
				t.Fatal("invalid viewer passed", bad)
			}
		}
	}
	for _, bad := range []string{`<!--` + island + `-->`, `<p id="arch&#105;ve"></p>` + island, strings.TrimSuffix(island, "</script>")} {
		if err := checkText(a, "index.html", []byte(bad)); err == nil {
			t.Fatal("invalid viewer passed", bad)
		}
	}
}

func TestInlineImagesMustComeFromApprovedPlates(t *testing.T) {
	const url = "data:image/png\x3bbase64,"
	a, err := archive.Read([]byte(`{"title":"Test","people":[{"id":"a","name":"Sample","living":true,"born":2023}]}`))
	if err != nil {
		t.Fatal(err)
	}
	a.Plates = []archive.Plate{{Src: url + "2023+AAA"}}
	for _, text := range []string{`<img src="` + url + `2023&#43;AAA">`, `<style>i{background:url(` + url + `2023+AAA)}</style>`} {
		if err := checkText(a, "atlas.html", []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	for _, text := range []string{
		`<img src="` + url + `2023">`, `<img src='` + url + `YQ=='>`, `<img src="data:image/gif;base64,YQ==">`,
		`<style>i{background:url(` + url + `YQ==)}</style>`, `<p title="DATA:IMAGE/PNG;base64,YQ==">`,
		`<p title="data&#58;image/png;base64,YQ==">`, `<img src="` + url + `2023+AAA" alt="2023">`,
	} {
		if err := checkText(a, "atlas.html", []byte(text)); err == nil {
			t.Fatal("unreviewed image or caption passed", text)
		}
	}
	const viewer = `<script id=archive type="application/json">{"src":"` + url
	if err := checkText(a, "index.html", []byte(viewer+`2023+AAA"}</script>`)); err != nil {
		t.Fatal(err)
	}
	if err := checkText(a, "index.html", []byte(viewer+`YQ=="}</script>`)); err == nil {
		t.Fatal("unreviewed JSON image passed")
	}
}

func TestMeasuredBodyOnly(t *testing.T) {
	if !measured([]byte(`<html><body class="page" data-checked="2"></body></html>`), 2) {
		t.Fatal("missed measured body")
	}
	for _, dom := range []string{
		`<body><span data-checked="2">`, `<body data-checked="20">`, `<body x-data-checked="2">`,
		`<body title=' data-checked="2"'>`, `<!--<body data-checked="2">--><body>`,
		`<script>const fake = '<body data-checked="2">'</script><body>`,
	} {
		if measured([]byte(dom), 2) {
			t.Fatal("accepted spoofed measurement", dom)
		}
	}
	if err := auditHTML([]byte(`<BODY DATA-CHECKED = "2">`), 2); err == nil || !strings.Contains(err.Error(), "preset") {
		t.Fatal("preset measurement reached the layout audit", err)
	}
}

func TestAtlasCoordinatesUseFixedDecimal(t *testing.T) {
	l, err := assets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r := renderer{Loader: l, theme: "classic-folio", templates: map[string]*template.Template{}}
	doc, err := r.atlas(archive.Archive{Places: []archive.Place{{Lat: .00001, Lon: -1.23e-8}}})
	if err != nil || !strings.Contains(string(doc), `data-lat="0.00001" data-lon="-0.0000000123"`) ||
		!strings.Contains(string(doc), `0.00001, -0.0000000123`) {
		t.Fatal("noncanonical coordinates", err)
	}
}
