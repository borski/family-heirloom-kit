package wave

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestEvidenceHTMLAndByteOrder(t *testing.T) {
	root := t.TempDir()
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("a&b.pdf", "record")
	put("\ue000.txt", "first")
	put("𠮷.txt", "second")
	put("log.html", `<a href=a&amp;b.pdf>scan</a><img src='a&#38;b.pdf'><a HREF="a&#x26;b&#46;pdf#page">page</a>`)
	if err := Verify(root, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil || bytes.Index(data, []byte("\ue000.txt")) >= bytes.Index(data, []byte("𠮷.txt")) {
		t.Fatal("non-UTF-8 manifest order", err)
	}
	for _, bad := range []string{`<a href=missing.pdf>`, `<img SRC=missing.png>`, `<img src='missing.png'>`,
		`<a href="missing.pdf">`, `<a href=missing&#46;pdf>`, `<a href=&#46;&#46;/a&amp;b.pdf>`} {
		put("log.html", bad)
		if Verify(root, true) == nil {
			t.Fatal("accepted bad HTML reference", bad)
		}
	}
}

func TestEvidenceAttributeWhitespaceAndLegacyEntities(t *testing.T) {
	paths := map[string]bool{"scan.pdf": true, "a&B.pdf": true, "a&=B.pdf": true, "a&9.pdf": true, "a&.pdf": true}
	for _, attr := range []string{"a href", "img src", "object data", "video poster", "image xlink:href"} {
		check := func(value string) error {
			return links("log.html", []byte(`<`+attr+`="`+value+`">`), paths)
		}
		for _, good := range []string{" \t\r\n\fscan.pdf\f \n", "a&amp;B.pdf", "a&#38B.pdf", "a&amp.pdf"} {
			if err := check(good); err != nil {
				t.Fatal("rejected valid attribute URL", attr, good, err)
			}
		}
		for _, bad := range []string{"\u00a0scan.pdf", "scan.pdf\u00a0", "&nbsp;scan.pdf", "a&ampB.pdf", "a&amp=B.pdf", "a&amp9.pdf"} {
			if err := check(bad); err == nil {
				t.Fatal("accepted a different evidence file", attr, bad)
			}
		}
	}
	if err := links("log.html", []byte(`<a href="a&ampB.pdf"><img srcset="a&ampB.pdf 1x">`), map[string]bool{"a&ampB.pdf": true}); err != nil {
		t.Fatal("lost literal ampersand prefix", err)
	}
}

func TestEvidenceBaseAndXLink(t *testing.T) {
	paths := map[string]bool{"scan.pdf": true}
	for _, name := range []string{"log.html", "log.htm", "log.md"} {
		for _, markup := range []string{`<base>`, `<BASE HREF="../">`, `<base href="https://example.invalid/">`,
			`<svg><image xlink:href="missing.pdf"/></svg>`, `<use XLINK:HREF=../scan.pdf>`} {
			if err := links(name, []byte(markup), paths); err == nil {
				t.Fatal("accepted invalid evidence reference", name, markup)
			}
		}
		if err := links(name, []byte(`<!--<base>--><svg><image xlink:href="scan&#46;pdf#top"/></svg>`), paths); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEvidenceRequiresFileURLs(t *testing.T) {
	paths := map[string]bool{"scan.pdf": true}
	for _, ref := range []string{"[Scan](scan.pdf/.)", "[Scan](scan.pdf/)", "[Scan](scan.pdf/x/..)",
		`[Scan]: scan.pdf/%2E#page`, `<a href="scan.pdf%2f?download">`, `<img srcset="scan.pdf/x/.%2e 2x">`} {
		if err := links("log.md", []byte(ref), paths); err == nil {
			t.Fatal("accepted directory-form evidence link", ref)
		}
	}
	if err := links("log.md", []byte(`[Scan](./scan.pdf?download#page)`), paths); err != nil {
		t.Fatal(err)
	}
}

func TestEvidenceRejectsInvalidUTF8Names(t *testing.T) {
	// Some filesystems reject these names before WalkDir can see them.
	for _, name := range []string{"scan\xff.pdf", "frame\xc3", "\x80"} {
		if err := checkEvidenceName(name); err == nil || err.Error() != "expected a UTF-8 evidence filename" {
			t.Fatal("accepted a lossy filename", err)
		}
	}
	if err := checkEvidenceName("scan\ufffd.pdf"); err != nil {
		t.Fatal("rejected literal replacement character", err)
	}
}

func TestManifestCaseCollision(t *testing.T) {
	for _, name := range []string{"Manifest.json", "MANIFEST.JSON", "wave/MaNiFeSt.JsOn"} {
		root := t.TempDir()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("evidence"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, write := range []bool{false, true} {
			if Verify(root, write) == nil {
				t.Fatal("accepted reserved evidence filename", name)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != "evidence" {
				t.Fatal("overwrote evidence", name, err)
			}
		}
	}
}

func TestBalancedLinksAndSrcset(t *testing.T) {
	paths := map[string]bool{"scan(1).jpg": true, "scan((2)).jpg": true, "original.jpg": true, "frame 1.pdf": true}
	for _, good := range []string{
		`[a](scan(1).jpg)[b](scan((2)).jpg "title")`, `[x](<scan(1).jpg>)`,
		`[scan]: <frame 1.pdf>`, `[scan]: <frame 1.pdf#page=3> "title"`, `[scan]: <scan((2)).jpg>`,
		`<source SRCSET="scan(1).jpg 1x, scan((2)).jpg 2x">`, `<img srcset='original.jpg, scan&#40;1&#41;.jpg 2x'>`,
		`<img srcset="data:image/png;base64,YQ== 1x, original.jpg 2x">`,
	} {
		if err := links("log.md", []byte(good), paths); err != nil {
			t.Fatal(good, err)
		}
	}
	for _, bad := range []string{
		`[scan]: <missing 1.pdf>`, `[scan]: <../frame 1.pdf>`, `[scan]: <%2Fframe 1.pdf>`,
		`[a](scan(1).jpg)[b](scan(1).jpg(missing))`, `<source srcset="original.jpg 1x, missing.jpg 2x">`,
		`<img srcset='missing.jpg 20w, original.jpg 40w'>`, `<img srcset=../outside.jpg>`,
		`<img srcset="data:image/png;base64,YQ==, missing.jpg 2x">`,
	} {
		if err := links("log.md", []byte(bad), paths); err == nil {
			t.Fatal("missed relative reference", bad)
		}
	}
}

func TestMarkdownContainerReferences(t *testing.T) {
	paths := map[string]bool{"scan.pdf": true}
	for _, prefix := range []string{"> ", "\t>> ", " > > ", "- ", "* ", "+\t", "1. ", "12) ", "> - > 2. "} {
		for _, separator := range []string{" ", "\r\n" + prefix + "  "} {
			text := "See [scan].\r\n" + prefix + "[scan]:" + separator
			if err := links("log.md", []byte(text+"<scan.pdf>"), paths); err != nil {
				t.Fatal("missed valid definition", text, err)
			}
			if links("log.md", []byte(text+"missing.pdf"), paths) == nil {
				t.Fatal("missed container reference", text)
			}
		}
	}
}

func TestSrcsetCandidateTokenizerAndPreload(t *testing.T) {
	paths := map[string]bool{"a.jpg": true, "b.jpg": true, "x,y.jpg": true, "\u00a0a.jpg": true}
	for _, prefix := range []string{`<img srcset="`, `<source SRCSET="`, `<link rel="preload" as="image" IMAGESRCSET="`} {
		for _, good := range []string{"x,y.jpg 2x", "x,y.jpg,", ",, \ta.jpg,,, \fb.jpg 2x", "a.jpg (foo, bar), b.jpg 2x",
			"a.jpg 1x,b.jpg 2x", "data:image/png;base64,YQ==, b.jpg 2x", "\u00a0a.jpg 1x"} {
			if err := links("log.html", []byte(prefix+good+`">`), paths); err != nil {
				t.Fatal("rejected valid candidate URL", prefix, good, err)
			}
		}
		for _, bad := range []string{"a.jpg,b.jpg 2x", "a.jpg,b.jpg", "a.jpg, missing.jpg", "a.jpg (x,y),missing.jpg 2x",
			"missing.jpg,", "a.jpg,,, ../b.jpg", "a.jpg&#44;b.jpg 2x", "a.jpg\u00a02x"} {
			if err := links("log.html", []byte(prefix+bad+`">`), paths); err == nil {
				t.Fatal("missed candidate URL", prefix, bad)
			}
		}
	}
}

func TestCRMarkdownUsesOriginalManifestBytes(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "log.md")
	raw := []byte("See [scan].\r[scan]: scan.pdf\r")
	if err := os.WriteFile(filepath.Join(dir, "scan.pdf"), []byte("record"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Verify(dir, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil || !bytes.Contains(data, fmt.Appendf(nil, "%x", sha256.Sum256(raw))) {
		t.Fatal("manifest did not bind original CR bytes", err)
	}
	for _, bad := range []string{"See [scan].\r[scan]: missing.pdf\r", "See [scan].\r> [scan]:\r> missing.pdf\r"} {
		if err := os.WriteFile(name, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		for _, write := range []bool{true, false} {
			if err := Verify(dir, write); err == nil || !bytes.Contains([]byte(err.Error()), []byte("link")) {
				t.Fatal("missed CR-only definition", err)
			}
		}
	}
}

func TestEscapedLabelsObjectDataAndPoster(t *testing.T) {
	paths := map[string]bool{"scan.pdf": true}
	for _, ref := range []string{
		`[frame\]1]: scan.pdf`, `> - [frame\]2]: <scan.pdf>`, `<object data=scan.pdf></object>`,
		`<OBJECT title=">" DATA='scan.pdf'>`, `<video poster="scan.pdf"></video>`,
		`<svg><script/></svg><object data="scan.pdf"></object>`,
	} {
		if err := links("log.md", []byte(ref), paths); err != nil {
			t.Fatal("rejected valid evidence", ref, err)
		}
		if links("log.md", bytes.ReplaceAll([]byte(ref), []byte("scan.pdf"), []byte("missing.pdf")), paths) == nil {
			t.Fatal("skipped evidence link", ref)
		}
	}
	if err := links("log.html", []byte(`<div data="draft"></div><object data="scan&#46;pdf"></object>`), paths); err != nil {
		t.Fatal(err)
	}
}

func TestManifest(t *testing.T) {
	root := t.TempDir()
	put := func(name, text string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("one/log.md", "[frame](../two/frame%201.txt#p)")
	put("two/frame 1.txt", "abc")
	if Verify(root, false) == nil {
		t.Fatal("missing manifest accepted")
	}
	for _, write := range []bool{true, false} {
		if err := Verify(root, write); err != nil {
			t.Fatal(err)
		}
	}
	put("two/frame 1.txt", "changed")
	if Verify(root, false) == nil {
		t.Fatal("manifest drift")
	}
	for _, bad := range []string{"changed", `<img src="../absent">`, "[scan](%2foutside)", "[scan](../../outside)"} {
		put("one/log.md", bad)
		if Verify(root, true) == nil {
			t.Fatal("accepted duplicate or invalid link")
		}
	}
}
