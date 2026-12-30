package publish

import (
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/borski/family-heirloom-kit/internal/archive"
	"github.com/borski/family-heirloom-kit/internal/assets"
)

func TestInstallBuildRemovesLatePDF(t *testing.T) {
	out := t.TempDir()
	path := filepath.Join(out, "book.pdf")
	for _, cmd := range []string{"atlas", "build", "build"} {
		stage := t.TempDir()
		if cmd == "atlas" {
			if err := os.WriteFile(path, []byte("late PDF"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := installBuild(cmd, stage, out); err != nil {
			t.Fatal(cmd, err)
		}
		if _, err := os.Stat(path); os.IsNotExist(err) != (cmd == "build") {
			t.Fatal("wrong PDF state after", cmd, err)
		}
	}
}

func TestBundleRequiresPinnedVendorsAndChecksFirstPartyScripts(t *testing.T) {
	l, err := assets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r := renderer{Loader: l}
	a, err := archive.Read([]byte(`{"title":"House","people":[{"id":"a","name":"Public","living":false}],
		"privateTerms":["shortestPath","EXPOSE_FULL_TREE","2010","2023"]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"viewer.js", "_worker.js"} {
		if _, err := r.bundle(a, name); err == nil || !strings.Contains(err.Error(), "private text") {
			t.Fatal("skipped embedded first-party script", name, err)
		}
	}
	for _, name := range []string{"globe.js", "atlas.js"} {
		if _, err := r.bundle(a, name); err != nil {
			t.Fatal("rejected unmodified vendor bytes", err)
		}
	}
	for path := range vendorDigests {
		if err := l.Eject(path); err != nil {
			t.Fatal(err)
		}
		if err := l.WriteFile(path, []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := r.bundle(a, "globe.js"); err == nil || !strings.Contains(err.Error(), "vendor digest") {
			t.Fatal("accepted modified vendor bytes", path, err)
		}
		if err := l.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestViewerIslandPreservesAttributesAndRejectsDuplicateIDs(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"Test","people":[{"id":"a","name":"Demo Finch","living":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	const island = `<script type="application/json" id="archive">{}</script>`
	for _, id := range []string{`id="archive"`, `Id='archive'`, `ID=archive`} {
		good := strings.Replace(island, `id="archive"`, id, 1)
		if err := checkText(a, "index.html", []byte(good)); err != nil {
			t.Fatal(id, err)
		}
		for _, bad := range []string{
			`<div ` + id + `></div>` + island, island + `<script ` + id + `></script>`, island + good,
			island + `<svg><script/></svg>` + good,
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
	for _, bad := range []string{`<!--` + island + `-->`, `<p id="arch&#105;ve"></p>` + island, strings.TrimSuffix(island, "</script>"),
		strings.Replace(island, "archive", "ArCHive", 1)} {
		if err := checkText(a, "index.html", []byte(bad)); err == nil {
			t.Fatal("invalid viewer passed", bad)
		}
	}
}

func TestVisibleHTMLPrivacy(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"Test","people":[{"id":"a","name":"Demo Finch","living":true}],"privateTerms":["Eva Álvarez"]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`<p>Demo <em>Finch</em></p>`, `<p>De<!-- note -->mo <i title=">">F&#105;nch</i></p>`,
		`<svg><script/></svg><p>De<!-- -->mo Finch</p>`, `<svg><style/></svg>Demo <b>Finch</b>`,
		`<svg><title>De<!-- -->mo <b>Finch</b></title></svg>`, `<iframe srcdoc="hello"></iframe>`,
		`<style>b::before{content:"D\65 mo Finch"}</style>`, `<i style="content:'Demo F\inch'"></i>`,
		`<i style="content:'\000044emo\20 Finch'"></i>`, `<style>p{content:'Demo Finc\h'}</style>`,
		`<p>Eva <b>&Aacute;</b>lvarez</p>`, `<p>Demo<style>i{color:red}</style> Finch</p>`,
		`<p>Eva &&Aacute;lvarez</p>`, `<p>Eva &&Dop;emo Finch</p>`, `<p>Eva &&Dopf;emo Finch</p>`,
		`<style title="Demo&#32;Finch"></style>`, `<script>const name = "Demo Finch"</script>`,
	} {
		if err := checkText(a, "atlas.html", []byte(bad)); err == nil {
			t.Fatal("missed private HTML", bad)
		}
	}
	const safe = `<script>if (ok &&notReady) run()</script><style>/* Eva &&Aacute;lvarez */</style>`
	if err := checkText(a, "atlas.html", []byte(safe)); err != nil {
		t.Fatal(err)
	}
}

func TestVisibleBlockBoundariesAndInlineNames(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"Test","people":[{"id":"a","name":"Zoe","living":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, markup := range []string{
		`<p>Log</p><p>Z<em>oe</em></p>`, `Log<div>Z<span>oe</span></div>End`,
		`<header>Log</header>Z<strong>oe</strong><footer>End</footer>`,
		`Log<br>Z<a>o</a>e<hr>End`, `<ul><li>Log</li><li>Z<i>oe</i></li><li>End</li></ul>`,
		`<table><tr><th>Log</th><td>Z<mark>oe</mark></td><td>End</td></tr></table>`,
		`<title>Log</title>Z<small>o</small><sup>e</sup><pre>End</pre>`,
		`<blockquote>Log</blockquote>Z<code>o</code><sub>e</sub><aside>End</aside>`,
	} {
		if err := checkText(a, "atlas.html", []byte(markup)); err == nil || !strings.Contains(err.Error(), "private text") {
			t.Fatal("missed a short name at a block boundary", markup, err)
		}
	}
	if err := checkText(a, "atlas.html", []byte(`<p>Log<span>Z<b>oe</b></span>End</p>`)); err != nil {
		t.Fatal("treated inline markup as a word boundary", err)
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
	for _, attr := range []string{"src", "HREF", "xlink:href", "srcset", "poster", "background", "style"} {
		for _, sep := range []string{" ", "\t", "\r", "\n", "\f", " \t \f", "&#32\x3b", "&#9\x3b", "&Tab\x3b", "&NewLine\x3b"} {
			tag := `<image ` + attr + `="data:` + sep + `image/png` + "\x3bbase64,YQ==\">"
			if err := checkText(a, "atlas.html", []byte(tag)); err == nil || !strings.Contains(err.Error(), "unapproved inline image") {
				t.Fatalf("missed URL control %q in %s: %v", sep, attr, err)
			}
		}
	}
	for _, css := range []string{`url(d\61 ta:image/png;base64,YQ==)`, `url(data\:\69mage/png;base64,YQ==)`,
		`url(d\61 ta\3a \20 image/png\x3bbase64,YQ==)`, `url('data: image/png,YQ==')`,
		`url(DATA : prefix IMAGE/PNG,YQ==)`, `url(d\61 ta: i\20 mage/png,YQ==)`,
		`url(\000064ata:im\61 ge/png;base64,YQ==)`, "url(da\\\nta:i\tmage/png;base64,YQ==)"} {
		for _, tag := range []string{`<style>b{background:` + css + `}</style>`, `<i style="background:` + css + `"></i>`} {
			if err := checkText(a, "atlas.html", []byte(tag)); err == nil || !strings.Contains(err.Error(), "unapproved inline image") {
				t.Fatal("missed CSS image", tag, err)
			}
		}
	}
	const viewer = `<script id=archive type="application/json">{"src":"` + url
	if err := checkText(a, "index.html", []byte(viewer+`2023+AAA"}</script>`)); err != nil {
		t.Fatal(err)
	}
	if err := checkText(a, "index.html", []byte(viewer+`YQ=="}</script>`)); err == nil {
		t.Fatal("unreviewed JSON image passed")
	}
	for _, scheme := range []string{"data: ", "data \f: ", "DATA: prefix ", "da\tta: "} {
		tag := `<img src="` + scheme + `image/png,YQ==">`
		if err := checkText(a, "atlas.html", []byte(tag)); err == nil {
			t.Fatal("missed data URL", tag)
		}
	}
	if err := checkText(a, "full.html", []byte(`<script id=archive type="application/json">{"src":"data: image/png,YQ=="}</script>`)); err == nil {
		t.Fatal("missed whitespace in JSON image URL")
	}
}

func TestPrintBudgetsUseDecodedHeadingText(t *testing.T) {
	const prefix = `@page { size: letter } @page { margin: 0 } .sheet { break-after: page } height: 11in width: 8.5in
		<article class="sheet"><h2 class="title">`
	audit := func(title, body string) error {
		return auditHTML([]byte(prefix+title+"</h2>"+body+"</article>"), 1)
	}
	for _, char := range []string{"&amp\x3b", "&#x20BB7\x3b", "𠮷"} {
		title := strings.Repeat(char, 60) + "<em>" + strings.Repeat(char, 60) + "</em>"
		if err := audit(title, strings.Repeat(char, 1830)); err != nil {
			t.Fatal("rejected 120 visible characters", err)
		}
		if audit(title+char, "") == nil || audit(title, strings.Repeat(char, 1831)) == nil {
			t.Fatal("missed excess heading or page text")
		}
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

func TestScanBoxesUseFixedDecimal(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"Example","people":[{"id":"a","name":"Public","living":false}],
		"plates":[{"file":"scan.png","caption":"Test","approved":true,
			"boxes":[{"rect":[-0,0.00001,1.23e-8,10.5],"text":"Note"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	l, err := assets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r := renderer{Loader: l, theme: "classic-folio", templates: map[string]*template.Template{}}
	mat, err := r.mat(a.Plates[0])
	if err != nil || !strings.Contains(string(mat), `<rect x="0" y="0.00001" width="0.0000000123" height="10.5"`) {
		t.Fatal("noncanonical scan box", err)
	}
	view, err := r.viewer(a, false)
	if err != nil || !strings.Contains(string(view), `"rect":[0,0.00001,1.23e-8,10.5]`) {
		t.Fatal("noncanonical viewer coordinates", err)
	}
}
