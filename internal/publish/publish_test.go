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

func TestStripPreservesAnEditorsNewCrop(t *testing.T) {
	name := filepath.Join(t.TempDir(), "working.jpg")
	original, clean := []byte("plate and metadata"), []byte("plate")
	if err := os.WriteFile(name, []byte("new crop"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := installStripped(name, original, clean); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatal("stale strip succeeded", err)
	}
	if got, err := os.ReadFile(name); err != nil || string(got) != "new crop" {
		t.Fatal("lost a newer crop", err)
	}
	if err := installStripped(name, []byte("new crop"), clean); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(name); err != nil || string(got) != "plate" {
		t.Fatal("did not replace the unchanged image", err)
	}
}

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

func TestInstallRollbackRestoresReplacedAndRemovedFiles(t *testing.T) {
	dir := t.TempDir()
	stage, out := filepath.Join(dir, "stage"), filepath.Join(dir, "dist")
	for _, path := range []string{stage, out} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	put := func(path, name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(path, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	live := []string{"atlas.html", "book.html", "book.pdf", "viewer.js"}
	built := []string{"atlas.html", "atlas.js", "book.html"}
	for _, name := range live {
		put(out, name, "old "+name)
	}
	for _, name := range built[:2] {
		put(stage, name, "new")
	}
	// The last staged file disappeared after enumeration. Its original has
	// already been moved to the backup when the final rename fails.
	if err := installFiles(stage, out, built, live, true); err == nil {
		t.Fatal("missing staged file installed")
	}
	for _, name := range live {
		if got, err := os.ReadFile(filepath.Join(out, name)); err != nil || string(got) != "old "+name {
			t.Fatal("lost live file", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "atlas.js")); !os.IsNotExist(err) {
		t.Fatal("new file survived rollback")
	}
	for _, name := range built {
		put(stage, name, "new")
	}
	if err := installBuild("build", stage, out); err != nil {
		t.Fatal(err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatal("left rollback files", entries, err)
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
		"privateTerms":["Mary","Mark","Max","Li","shortestPath","EXPOSE_FULL_TREE","2010","2023"]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, html := range []string{`<li>Li</li>`, `<li title="Li">Item</li>`, `<script>const text = "Li"</script>`, `<!-- Li -->`} {
		if err := checkText(a, "atlas.html", []byte(html)); err == nil || !strings.Contains(err.Error(), "private text") {
			t.Fatal("list tag exemption hid private text", html, err)
		}
	}
	for name, sources := range scripts {
		if _, err := r.bundle(a, name); err != nil {
			t.Fatal("rejected unmodified script", name, err)
		}
		for _, source := range sources {
			want := "private text"
			if strings.HasPrefix(source, "site/vendor/") {
				want = "vendor digest"
			}
			for _, prefix := range []string{"", "templates/"} {
				path := prefix + source
				if err := l.Eject(path); err != nil {
					t.Fatal(err)
				}
				data, err := l.Read(source)
				if err != nil {
					t.Fatal(err)
				}
				if err := l.WriteFile(path, append(data, '\n'), 0600); err != nil {
					t.Fatal(err)
				}
				if _, err := r.bundle(a, name); err == nil || !strings.Contains(err.Error(), want) {
					t.Fatal("accepted modified script", path, err)
				}
				if err := l.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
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

func TestHTMLChecksValuesNotAttributeNames(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"Test","people":[{"id":"a","name":"Lang","living":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkText(a, "atlas.html", []byte(`<html lang="en"><p data-lang="es">Story</p></html>`)); err != nil {
		t.Fatal("attribute name treated as private text", err)
	}
	for _, text := range []string{`<html lang="Lang">`, `<p title="> L&#97;ng">`, `<p data-x=LANG>`,
		`<p title="ok" title="Lang">`, `<p>L<em>ang</em></p>`, `<script>"Lang"</script>`, `<!-- Lang -->`,
		`<style>p::before{content:"Lang"}</style>`, `<input type="hidden" value="Lang">`} {
		if err := checkText(a, "atlas.html", []byte(text)); err == nil || !strings.Contains(err.Error(), "private text") {
			t.Fatal("missed private text or attribute value", text, err)
		}
	}
}

func TestVisibleBlockBoundariesAndInlineNames(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"Test","people":[{"id":"a","name":"Zoe","living":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"address", "form", "fieldset", "details", "summary", "dialog", "legend", "custom-block"} {
		for _, markup := range []string{"Log<" + tag + ">Z<em>oe</em></" + tag + ">End", "<" + tag + ">Log</" + tag + ">Z<em>oe</em>"} {
			if err := checkText(a, "atlas.html", []byte(markup)); err == nil || !strings.Contains(err.Error(), "private text") {
				t.Fatal("missing block boundary", markup, err)
			}
		}
	}
	for _, tag := range strings.Fields("a abbr b bdi bdo button cite code data del dfn em i ins kbd label mark meter output progress q rp rt ruby s samp small span strong sub sup time u var wbr tspan") {
		markup := "<p>Z<" + tag + ">o</" + tag + ">e</p>"
		if err := checkText(a, "atlas.html", []byte(markup)); err == nil {
			t.Fatal("split inline text", tag)
		}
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

func TestHiddenTextAndNumericReferences(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"Test","people":[{"id":"a","name":"Martin","living":true}],
		"privateTerms":["D’Angelo"]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		`<p>Mar<span hidden>draft</span>tin</p>`, `<span hidden>Martin</span>`, `<p>Mar<label>tin</label></p>`,
		`<span hidden>Mar<em>tin</em></span>`, `Mar<div hidden="until-found"><b hidden>draft</b></div>tin`,
		`<p>Mar<br hidden>tin</p>`, `<p>Mar<span hidden><b>draft</b></span><label>tin</label></p>`,
		`<p>Mar<script>0</script>tin</p>`, `<p>Mar<style>b{}</style>tin</p>`, `<p>Mar<template>draft</template>tin</p>`,
		`<p>Mar<input type="hidden">tin</p>`, `<p>Mar<INPUT TYPE=hidd&#101;n>tin</p>`,
		`<span hidden>Mar<input type="hidden">tin</span>`,
		`<p>Mar<span style="display:none">draft</span>tin</p>`, `<p>Mar<span style="VISIBILITY : hidden">draft</span>tin</p>`,
		`Mar<div style="display:/**/none"><b>draft</b></div>tin`, `<p>Mar<span style="d\69 splay\3a n\6f ne">x</span>tin</p>`,
		`<p>Mar<span style="visibility&#58;\68 idden!important">draft</span>tin</p>`, `<span style="display:none">Mar<b>tin</b></span>`,
		`<p>D&#146;Angelo</p>`, `<p>D&#146Angelo</p>`, `<p>D&#x92;<span>Angelo</span></p>`,
	} {
		if err := checkText(a, "atlas.html", []byte(text)); err == nil || !strings.Contains(err.Error(), "private text") {
			t.Fatal("missed private HTML", text, err)
		}
	}
	for _, text := range []string{`<p>Mar<input type="text">tin</p>`, `<p>Mar<span style="display:inline">x</span>tin</p>`} {
		if err := checkText(a, "atlas.html", []byte(text)); err != nil {
			t.Fatal("removed visible content", text, err)
		}
	}
}

func TestStylesheetHiddenProjection(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"House","people":[{"id":"a","name":"Martin","living":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	const prose = `<p>Mar<span class="first dr&#97;ft" id="omit"><b>draft</b></span>tin</p>`
	for _, css := range []string{`.draft { display: none }`, `#omit { VISIBILITY : hidden!important }`, `SPAN{display:/**/none}`,
		`p{content:"/*"}.draft{display:none}p{content:"*/"}`,
		`.dr\61 ft, #other { d\69 splay\3a n\6f ne }`, `p > b {color:red} #om\69 t {visibility:\68 idden}`} {
		style := "<style>" + css + "</style>"
		for _, page := range []string{style + prose, prose + style, style + `<span class="draft" id="omit">Mar<b>tin</b></span>`} {
			if err := checkText(a, "atlas.html", []byte(page)); err == nil || !strings.Contains(err.Error(), "private text") {
				t.Fatal("missed a rendered or hidden name", page, err)
			}
		}
	}
	for _, css := range []string{`p > .draft {display:none}`, `[id="omit"] {visibility:hidden}`, `.draft, p b {d\69 splay:none}`,
		`@media screen { .draft {display:none} }`, `.draft {display:none`, `display:none`, `.draft:hover{visibility:hidden}`} {
		if err := checkText(a, "atlas.html", []byte("<style>"+css+"</style>")); err == nil || !strings.Contains(err.Error(), "hiding selector") {
			t.Fatal("accepted unparsed hiding rule", css, err)
		}
	}
	for _, css := range []string{`.other{display:none}`, `.draft {display:inline}`, `p > .draft{visibility:visible}`, `/* .draft {display:none} */`} {
		if err := checkText(a, "atlas.html", []byte(prose+"<style>"+css+"</style>")); err != nil {
			t.Fatal("removed visible text", css, err)
		}
	}
}

func TestPrintProjectionOmitsScreenOnlyAndHiddenSubtrees(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"House","people":[{"id":"a","name":"Eva Santos","living":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		`<p>Eva <span class="screen">from the notes of </span>Santos</p>`,
		`Eva<nav><div>draft</div></nav>Santos`,
		`<figure><figcaption>Eva <small>from the notes of </small>Santos</figcaption></figure>`,
		`Eva <span class="map-bar">draft</span>Santos`,
		`Eva <span class="detail">draft</span>Santos`,
		`Eva<span class="x scr&#101;en"><b>draft</b></span><span hidden>x</span>Santos`,
		`Eva<span class="screen">x</span><i style="display:none">y</i><b class="draft">z</b>Santos<style>.draft{visibility:hidden}</style>`,
		`<span class="screen">Eva <i hidden>draft</i>Santos</span>`,
	} {
		if err := checkMarkup(a, []byte(text), nil); err == nil || !strings.Contains(err.Error(), "private text") {
			t.Fatal("missed a private name", text, err)
		}
	}
	if err := checkMarkup(a, []byte(`Eva <span class="screening">from the notes of </span>Santos`), nil); err != nil {
		t.Fatal("removed visible text", err)
	}
}

func TestReviewedLayoutHidingRules(t *testing.T) {
	a, err := archive.Read([]byte(`{"title":"House","privateTerms":["Martin"],"people":[{"id":"a","name":"Eva Santos","living":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	l, err := assets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, layout := range []struct {
		path          string
		hidden, shown []string
	}{
		{"themes/base.css", []string{`Eva <nav>draft</nav>Santos`, `Eva <b class="screen">draft</b>Santos`},
			[]string{`Eva <b class="map-bar">draft</b>Santos`}},
		{"atlas/atlas.css", []string{
			`Eva <div class="x map-bar">draft</div>Santos`,
			`<header>Mar<span><img></span>tin</header>`,
			`<figure><figcaption>Eva <small>from the notes of </small>Santos</figcaption></figure>`,
		}, []string{`<p>Eva <small>draft</small>Santos</p>`, `<figure>Eva <b>draft</b>Santos</figure>`}},
		{"site/viewer.css", []string{`Mar<div class="cameos"><!-- empty --></div>tin`},
			[]string{`Mar<div class="cameos"> </div>tin`}},
		{"book/print.css", []string{
			`Eva <span class="x de&#116;ail"><b>draft</b></span>Santos`,
			`<section class="chapter">Eva <div hidden>x</div><figure>draft</figure>Santos</section>`,
			`<article class="sheet">Eva <header>draft</header>Santos<div class="cover"></div></article>`,
			`<article class="sheet"><div class="opener"></div>Eva <footer>draft</footer>Santos</article>`,
			`<article class="sheet">Eva <aside>draft<p></p><small></small></aside>Santos</article>`,
			`<article class="sheet">Mar<p></p><blockquote></blockquote><div class="citation"></div><div class="portraits"></div><figcaption></figcaption>tin</article>`,
		}, []string{
			`Eva <span class="detail">draft<b><img></b></span>Santos`,
			`<section class="chapter">Eva <figure><div><img></div>draft</figure>Santos</section>`,
			`<article class="sheet">Eva <header>draft</header>Santos<div><div class="cover"></div></div></article>`,
			`<article class="sheet">Eva <aside>draft<div><small>note</small></div></aside>Santos</article>`,
			`<article class="sheet">Eva <aside>draft<p><b></b></p></aside>Santos</article>`,
			`<article class="sheet">Mar<p> </p>tin</article>`,
		}},
	} {
		raw, err := l.Read(layout.path)
		if err != nil {
			t.Fatal(err)
		}
		style := "<style>" + string(raw) + "</style>"
		for _, text := range layout.hidden {
			if err := checkMarkup(a, []byte(text+style), nil); err == nil || !strings.Contains(err.Error(), "private text") {
				t.Fatal("missed layout omission", layout.path, text, err)
			}
		}
		for _, text := range layout.shown {
			if err := checkMarkup(a, []byte(style+text), nil); err != nil {
				t.Fatal("removed visible text", layout.path, text, err)
			}
		}
	}
}

func TestEveryDataURLRequiresApproval(t *testing.T) {
	a := archive.Archive{Plates: []archive.Plate{{Src: "data:image/png\x3bbase64,QUJD"}}}
	for _, tag := range []string{
		`<style/>b{background:url(data:text/plain,QUJD)}</style>`,
		`<svg><style>g{fill:url(d&#97;ta:application/octet-stream,QUJD)}</style></svg>`,
		`<img srcset="a.png 1x, data:;base64,QUJD 2x">`,
		`<object data="data:application/octet-stream,QUJD"></object>`,
	} {
		if err := checkText(a, "atlas.html", []byte(tag)); err == nil || !strings.Contains(err.Error(), "unapproved inline image") {
			t.Fatal("missed data URL in alternate context", tag, err)
		}
	}
	for _, media := range []string{"application/octet-stream\x3bbase64,", "\x3bbase64,", "text/html,", ",", "text/plain,"} {
		for _, scheme := range []string{"data:", "DATA:\t \n", "d&#97\x3bta&colon\x3b", "da\tta:\f"} {
			url := scheme + media + "QUJD"
			for _, attr := range []string{"src", "HREF", "xlink:href", "srcset", "poster", "background", "style", "data", "imagesrcset"} {
				tag := `<image ` + attr + `="` + url + `">`
				if err := checkText(a, "atlas.html", []byte(tag)); err == nil || !strings.Contains(err.Error(), "unapproved inline image") {
					t.Fatal("unapproved data URL", tag, err)
				}
			}
		}
		for _, scheme := range []string{`data:`, `d\61 ta\3a \20 `, `data:\000020 `, `\64\61\74\61\3a `} {
			css := `background:url('` + scheme + media + `QUJD')`
			for _, tag := range []string{`<style>b{` + css + `}</style>`, `<i style="` + css + `"></i>`} {
				if err := checkText(a, "atlas.html", []byte(tag)); err == nil || !strings.Contains(err.Error(), "unapproved inline image") {
					t.Fatal("unapproved CSS data URL", tag, err)
				}
			}
		}
		if a.CheckJSON([]byte(`{"src":"data:`+media+`QUJD"}`), true) == nil {
			t.Fatal("unapproved viewer data URL")
		}
	}
	if err := checkText(a, "atlas.html", []byte(`<p>Data: a note</p><img src="data:image/png;base64,QUJD">`)); err != nil {
		t.Fatal(err)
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

func TestPrintRequiresOnlyApprovedPlateSources(t *testing.T) {
	const src = "data:image/png\x3bbase64,AA+A"
	const geometry = `@page { size: letter } @page { margin: 0 } .sheet { break-after: page } height: 11in width: 8.5in`
	const sheet = `<article class="sheet"></article>`
	const img = `<IMG alt='Photo' SRC='data:image/png;base64,AA&#43;A'>`
	a := archive.Archive{Plates: []archive.Plate{{Src: src}}}
	for _, name := range []string{"book.html", "dossier.html"} {
		pages := pageCount(a)
		if name == "dossier.html" {
			pages = 4
		}
		base := geometry + strings.Repeat(sheet, pages)
		if err := checkText(a, name, []byte(base+img+`<!--<img src="draft.jpg">--><style>/* url(draft.png) */</style>`)); err != nil {
			t.Fatal("rejected approved print image", name, err)
		}
		for _, extra := range []string{
			`<IMG SRC="https://example.invalid/a.png">`, `<img alt=">" src=local.jpg>`, `<img>`,
			`<img src="data:image/png;base64,BBBB">`, `<img src="` + src + `" SRCSET="other.jpg 2x">`,
			`<Picture>` + img + `</Picture>`, `<SOURCE>`, `<video POSTER="poster.jpg"></video>`,
			`<table background="draft.png"></table>`, `<link imagesrcset="a.png 2x">`, `<svg><image href="relative.png"/></svg>`,
			`<input type=image src="draft.png">`, `<style>body{background:url(../draft.png)}</style>`,
			`<style>.note::before { content: "/*" } .sheet { background-image: url(../draft.png) } .note::after { content: "*/" }</style>`,
			`<style>i{content:'\'/*'} /* real */ b{background:\75 rl('draft.png')} i{content:'*/'}</style>`,
			`<i style="background:\75 rl('https://example.invalid/a.png')"></i>`, `<style>b{background:image-set('draft.png' 1x)}</style>`,
		} {
			if err := checkText(a, name, []byte(base+extra)); err == nil || !strings.Contains(err.Error(), "image") {
				t.Fatal("accepted alternate print image", name, extra, err)
			}
		}
	}
}

func TestPrintGeometryWhitespace(t *testing.T) {
	const rest = ` @page { margin: 0 } .sheet{break-after :page} height: 11in width: 8.5in <article class="sheet"></article>`
	for _, css := range []string{"@page{size:letter}", "@PAGE \n{\tsize \n: LETTER }"} {
		if err := auditHTML([]byte(css+rest), 1, nil); err != nil {
			t.Fatal("rejected letter geometry", css, err)
		}
	}
	for _, css := range []string{"@page{size:A4}", "@page{size:letterpress}"} {
		if auditHTML([]byte(css+rest), 1, nil) == nil {
			t.Fatal("accepted non-letter geometry", css)
		}
	}
}

func TestPrintBudgetsUseDecodedHeadingText(t *testing.T) {
	const prefix = `@page { size: letter } @page { margin: 0 } .sheet { break-after: page } height: 11in width: 8.5in
		<article class="sheet"><h2 class="title">`
	audit := func(title, body string) error {
		return auditHTML([]byte(prefix+title+"</h2>"+body+"</article>"), 1, nil)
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
	if err := auditHTML([]byte(`<BODY DATA-CHECKED = "2">`), 2, nil); err == nil || !strings.Contains(err.Error(), "preset") {
		t.Fatal("preset measurement reached the layout audit", err)
	}
}

func TestAtlasProjectionScansArchiveFieldsEvenWhenTheyRepeatStockText(t *testing.T) {
	l, err := assets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r := renderer{Loader: l, theme: "classic-folio", templates: map[string]*template.Template{}}
	a, err := archive.Read([]byte(`{"title":"House","privateTerms":["Hong","Kong","Field","Day","Rita","Garmin","referrer"],
		"people":[{"id":"a","name":"Public","living":false}],"places":[{"name":"Pier","note":"Route","lat":1,"lon":2,"approved":true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	check := func() error {
		_, audit, err := r.atlas(a)
		if err != nil {
			t.Fatal("renderer ran a gate or failed to render", err)
		}
		return checkText(a, "atlas.html", []byte(audit))
	}
	if err := check(); err != nil {
		t.Fatal("rejected stock literals", err)
	}
	for field, literal := range map[*string]string{&a.Title.EN: "Heritage road trip", &a.Places[0].Name.EN: "China (Hong Kong)",
		&a.Places[0].Note.EN: "Field notes", &a.Places[0].Region: "Driving day"} {
		original := *field
		*field = literal
		if err := check(); err == nil || !strings.Contains(err.Error(), "private text") {
			t.Fatal("trusted a private substitution", literal, err)
		}
		*field = original
	}
}

func TestAtlasCoordinatesUseFixedDecimal(t *testing.T) {
	l, err := assets.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	r := renderer{Loader: l, theme: "classic-folio", templates: map[string]*template.Template{}}
	doc, _, err := r.atlas(archive.Archive{Places: []archive.Place{{Lat: .00001, Lon: -1.23e-8}}})
	if err != nil || !strings.Contains(doc, `data-lat="0.00001" data-lon="-0.0000000123"`) ||
		!strings.Contains(doc, `0.00001, -0.0000000123`) {
		t.Fatal("noncanonical coordinates", err)
	}
	if coordinate(55.4765625) != "55.476563" || coordinate(-55.4765625) != "-55.476563" {
		t.Fatal("half tie did not round away from zero")
	}
	route, err := r.route([]archive.Place{{Lon: 0}, {Lon: .125}, {Lon: 160}})
	if err != nil || !strings.Contains(string(route), `55.476563,190.000000`) ||
		!strings.Contains(string(route), `translate(55.476563 190.000000)`) {
		t.Fatal("inconsistent atlas coordinates", err)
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
