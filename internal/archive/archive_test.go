package archive

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/borski/family-heirloom-kit"
)

func demo(t *testing.T) Archive {
	t.Helper()
	data, err := kit.Defaults.ReadFile("examples/demo-family/archive.json")
	if err != nil {
		t.Fatal(err)
	}
	a, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestRecursiveRedaction(t *testing.T) {
	a, err := Read([]byte(`{
		"title":"A blue pin", "privateTerms":["blue pin"],
		"people":[
			{"id":"internal","name":"Bo","living":false,"bio":{"en":"SEA   BIRD held a pin.","es":"Demo Finch"}},
			{"id":"child","name":"Demo Finch","sex":"M","living":true,"born":1964,"aliases":["Sea Bird","secret@example.invalid"],
			 "parents":["internal"]}
		],
		"plates":[{"file":"image.png","approved":true,"caption":"The pin",
			"boxes":[{"rect":[10,10,20,20],"text":"secret@example.invalid"},{"rect":[1,2,3,4],"text":"Hidden","private":true}]}],
		"places":[{"name":"Private","lat":30,"lon":0,"subjects":["child"],"approved":true},
			{"name":"Port","lat":0,"lon":0,"approved":true,"note":"Demo Finch"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
	if a.Title.EN != "A [private]" || a.People[0].Bio.EN != "[private] held a pin." ||
		a.People[0].Bio.ES != "[private]" || a.People[1].Name != "Living" || a.People[1].Sex != "U" ||
		len(a.Plates[0].Boxes) != 1 || a.Plates[0].Boxes[0].Text.EN != "[private]" ||
		len(a.Places) != 1 || a.Places[0].Note.EN != "[private]" {
		t.Fatal("redaction or subject filtering failed")
	}
	for _, text := range []string{"SEA   BIRD", "Ｄemo Finch", "secret@example.invalid", "Born in 1964", "a blue pin"} {
		if a.Check(text) == nil {
			t.Error("missed private text")
		}
	}
	for _, raw := range []string{`{"nested":["Demo \u0046inch"]}`, `{"nested":{"SEA BIRD":1}}`, `{"extra":{"email":"unlisted"}}`} {
		if a.CheckJSON([]byte(raw), true) == nil {
			t.Fatal("missed nested private data")
		}
	}
	clean, err := json.Marshal(a.Viewer(false))
	if err != nil || bytes.Contains(clean, []byte("internal")) || bytes.Contains(clean, []byte("Living")) {
		t.Fatal("viewer exposed source fields")
	}
	a.People[1].Born = 1982
	if a.Verify() == nil {
		t.Fatal("anonymous record had a year")
	}
}

func TestSpousesAndChapters(t *testing.T) {
	data := []byte(`{"title":"Household","people":[{"id":"a","name":"Eve Vera","living":false,"spouses":["b"]},{"id":"b","name":"Ben Lake","living":false,"spouses":["a"]}],"chapters":[{"id":"one","title":"Home","body":"The landing."}]}`)
	a, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	ged, err := a.GEDCOM()
	if err != nil || bytes.Count(ged, []byte("@ FAM\r\n")) != 1 || !bytes.Contains(ged, []byte("1 NAME Eve /Vera/\r\n")) {
		t.Fatalf("bad spouse export: %v", err)
	}
	other, err := ImportGEDCOM(ged)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(other)
	if err != nil || b.ValidateGEDCOM(ged) != nil {
		t.Fatal("childless family did not round trip", err)
	}
	for _, invalid := range []string{`"spouses":["a"]`, `"spouses":["unknown"]`, `"spouse":["b"]`} {
		if _, err := Read(bytes.Replace(data, []byte(`"spouses":["b"]`), []byte(invalid), 1)); err == nil {
			t.Fatal("accepted invalid spouse")
		}
	}
}

func TestNestedSchemaAndApprovedPlateReferences(t *testing.T) {
	data, err := kit.Defaults.ReadFile("examples/demo-family/archive.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"name", "file", "rect", "lat", "body", "en"} {
		old := []byte(`"` + key + `":`)
		if _, err := Read(bytes.Replace(data, old, append([]byte(`"typo":true,`), old...), 1)); err == nil {
			t.Fatal("accepted an unknown nested property by", key)
		}
	}
	changed := bytes.Replace(data, []byte(`"file": "baggage.jpg"`), []byte(`"file": "baggage.jpg", "subjects":["m"]`), 1)
	a, err := Read(changed)
	if err != nil || len(a.Chapters[0].Plates) != 0 || len(a.Plates) != 5 {
		t.Fatal("chapter exposed a plate with a living subject", err)
	}
	if _, err := Read(bytes.Replace(data, []byte(`["baggage.jpg"]`), []byte(`["unknown.jpg"]`), 1)); err == nil {
		t.Fatal("accepted an unknown chapter plate")
	}
	changed = bytes.Replace(data, []byte(`"role": "chart"`), []byte(`"role": "chart", "private": true`), 1)
	a, err = Read(changed)
	if err != nil || len(a.Plates) != 5 || a.Check("A chart") != nil || a.Check("New York Bay and Harbor, 1910") == nil {
		t.Fatal("a hidden plate must withhold the caption, not blacklist its subject IDs or role", err)
	}
}

func TestProse(t *testing.T) {
	a := demo(t)
	for _, voice := range []string{"personal", "chronicle"} {
		if err := a.Prose(voice); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		voice, text string
		pass        bool
	}{
		{"personal", "We sailed.", true}, {"chronicle", "We sailed.", false},
		{"personal", "They sailed.", false}, {"chronicle", "They sailed.", true},
		{"personal", "I saw your book.", false}, {"chronicle", "A tapestry\u2014with OCR\x3b", false},
	} {
		work := Archive{People: []Person{{Bio: &Text{EN: tc.text}}}}
		if err := work.Prose(tc.voice); (err == nil) != tc.pass {
			t.Error(tc, err)
		}
	}
}

func TestGEDCOMRoundTrip(t *testing.T) {
	a := demo(t)
	ged, err := a.GEDCOM()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(ged, []byte("1 NAME Eva /Álvarez/\r\n")) ||
		bytes.Count(ged, []byte("1 NAME Living\r\n1 SEX U")) != 2 || bytes.Count(ged, []byte("1 DEAT")) != 12 {
		t.Fatal("incorrect placeholder or deceased count")
	}
	data, err := ImportGEDCOM(ged)
	if err != nil {
		t.Fatal(err)
	}
	other, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.ValidateGEDCOM(ged); err != nil {
		t.Fatal(err)
	}
	for _, old := range []string{"1 SEX U", "1 FAMC", "5.5.1"} {
		if err := a.ValidateGEDCOM(bytes.Replace(ged, []byte(old), []byte("changed"), 1)); err == nil {
			t.Fatal("tampering accepted")
		}
	}
	data, err = ImportGEDCOM(bytes.Replace(ged, []byte("DATE 2014"), []byte("DATE ABT 2014"), 1))
	if err != nil {
		t.Fatal(err)
	}
	other, err = Read(data)
	if err != nil || !other.People[0].Living {
		t.Fatal("inferred a death from an approximate date", err)
	}
	a.People = append(a.People, Person{ID: "solo", Name: "Solo", Sex: "U", Living: false, Died: 1920})
	if _, err := a.GEDCOM(); err != nil {
		t.Fatal("valid early-research unlinked deceased lead rejected:", err)
	}
	if err := connected("0 @I1@ INDI\r\n1 FAMS @F1@\r\n0 @F1@ FAM\r\n0 TRLR\r\n"); err == nil {
		t.Fatal("nonreciprocal family reference accepted")
	}
}

func TestVault(t *testing.T) {
	dir := t.TempDir()
	for name, note := range map[string]string{
		"a.md": "---\ntype: person\nname: Ari\nliving: false\nborn: 1820\ndied: 1890\n---\nUnreviewed story",
		"b.md": "---\nname: Bo\nparents: [a]\n---\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(note), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := ImportVault(dir)
	if err != nil || strings.Contains(string(data), "Unreviewed") {
		t.Fatal(err)
	}
	a, err := Read(data)
	if err != nil || len(a.People) != 2 || !a.People[1].Living || a.People[0].Died != 1890 || a.People[1].Parents[0] != "p1" {
		t.Fatal("vault did not preserve links or life status", err)
	}
}
