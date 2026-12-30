package archive

import (
	"bytes"
	"encoding/json"
	"fmt"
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

func TestDuplicateJSONKeys(t *testing.T) {
	for _, raw := range []string{
		`{"title":"Hidden","title":"Public","people":[]}`,
		`{"title":"House","people":[{"id":"a","name":"A","living":true,"li\u0076ing":false}]}`,
		`{"people":[{"private":true,"private":false}]}`,
		`{"plates":[{"approved":false,"approved":true}]}`,
		`{"plates":[{"boxes":[{"text":{"en":"Secret","en":"Public"}}]}]}`,
		`{"nested":[[{"a\"b":1,"a\u0022b":2}]]}`,
	} {
		if _, err := Read([]byte(raw)); err == nil || err.Error() != "duplicate JSON object key" {
			t.Fatal("expected an explicit duplicate key error", err)
		}
	}
	for _, raw := range []string{`{"a":`, `{"x":1}[]`, `{{`, `[] true`, `{"a":[1,]}`} {
		if err := CheckJSONKeys([]byte(raw)); err == nil {
			t.Fatal("invalid JSON passed", raw)
		}
	}
	if err := CheckJSONKeys([]byte(`[{"a":"[{},\"a\":2]"},{"a":true}]`)); err != nil {
		t.Fatal("independent keys or punctuation in text", err)
	}
}

func TestRejectNULBeforeRedaction(t *testing.T) {
	const data = `{"title":{"en":"House","es":"Casa"},"people":[{"id":"a","name":"Hidden","living":true,
		"aliases":["Alias"]}],"privateTerms":["Secret"],"plates":[{"file":"scan.png","caption":"Unlisted","approved":false}]}`
	for _, field := range []string{"House", "Casa", "Hidden", "Alias", "Secret", "Unlisted", "caption"} {
		raw := strings.Replace(data, field, field[:1]+`\u0000`+field[1:], 1)
		if _, err := Read([]byte(raw)); err == nil || err.Error() != "NUL in JSON string" {
			t.Fatal("accepted embedded NUL or disclosed its field", err)
		}
	}
	if _, err := Read([]byte(strings.Replace(data, "House", `House\\u0000`, 1))); err != nil {
		t.Fatal("rejected literal escape text", err)
	}
}

func TestRejectUnsafeJSONCharacters(t *testing.T) {
	const data = `{"title":"DemoFinch","people":[{"id":"a","name":"OBrien","living":true}]}`
	for _, c := range []rune{1, 8, 11, 12, 14, 31, 127, 128, 133, 146, 159, 0xfffc} {
		for _, field := range []string{"DemoFinch", "OBrien", "name"} {
			raw := strings.Replace(data, field, field[:1]+fmt.Sprintf(`\u%04x`, c)+field[1:], 1)
			if _, err := Read([]byte(raw)); err == nil || !strings.Contains(err.Error(), "unsafe control") {
				t.Fatalf("accepted %U in %s: %v", c, field, err)
			}
		}
	}
	if _, err := Read([]byte(strings.Replace(data, "DemoFinch", `Demo\t\r\nFinch`, 1))); err != nil {
		t.Fatal(err)
	}
}

func TestPublicPersonIDsHaveNoGaps(t *testing.T) {
	a, err := Read([]byte(`{"title":"House","people":[
		{"id":"h","name":"Hidden","living":true,"parents":["a"]},
		{"id":"a","name":"First","living":false,"parents":["x","b"],"spouses":["c"]},
		{"id":"x","name":"Withheld","living":false,"private":true},
		{"id":"b","name":"Second","living":false},
		{"id":"c","name":"Third","living":false}],
		"plates":[{"file":"scan.png","caption":"Group","approved":true,"subjects":["b","a"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{"p4", "p1", "p5", "p2", "p3"} {
		if a.People[i].ID != id {
			t.Fatal("incorrect full-tree mapping", i)
		}
	}
	public := a.Viewer(false)
	if len(public.People) != 3 || public.People[0].ID != "p1" || public.People[1].ID != "p2" || public.People[2].ID != "p3" ||
		strings.Join(public.People[0].Parents, ",") != "p2" || strings.Join(public.People[0].Spouses, ",") != "p3" ||
		strings.Join(public.Plates[0].Subjects, ",") != "p2,p1" || strings.Join(a.People[1].Parents, ",") != "p5,p2" ||
		strings.Join(a.People[0].Parents, ",") != "p1" {
		t.Fatal("public identifiers leaked a gap or broke a relationship")
	}
	if _, err := a.GEDCOM(); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizedRequiredAndOptionalText(t *testing.T) {
	const data = `{"title":{"en":"House","es":"\u200b "},"people":[{"id":"a","name":"Public","living":false,"bio":{"en":"Story","es":"\ufeff"}}]}`
	a, err := Read([]byte(data))
	if err != nil || a.Title.ES != "" || a.People[0].Bio.ES != "" {
		t.Fatal("empty optional translation survived", err)
	}
	for _, field := range []string{"House", "Public", "Story"} {
		if _, err := Read([]byte(strings.Replace(data, field, ` \u200b\u034f\ufe0f`, 1))); err == nil {
			t.Fatal("empty normalized field passed", field)
		}
	}
}

func TestPrivacyPunctuationClasses(t *testing.T) {
	a, err := Read([]byte(`{"title":"The keeper’s note","privateTerms":["Anne‑Marie","D’Angelo","Robert \"Bob\" Lee"],
		"people":[{"id":"a","name":"Daniel O'Connor","living":true}]}`))
	if err != nil || a.Title.EN != "The keeper’s note" {
		t.Fatal("public punctuation changed", err)
	}
	for _, c := range "'’‘ʼ′`´ʻʽ‛׳ꞌ" {
		for _, text := range []string{"Daniel O" + string(c) + "Connor", "D" + string(c) + "Angelo"} {
			if a.clean(text) != marker || a.Check(text) == nil {
				t.Fatal("missed apostrophe variant", text)
			}
		}
	}
	for _, c := range "-‐‑‒\u2013\u2014―−" {
		if s := "Anne" + string(c) + "Marie"; a.clean(s) != marker || a.Check(s) == nil {
			t.Fatal("missed hyphen variant", s)
		}
	}
	for _, c := range `"“”„‟″״«»` {
		if s := "Robert " + string(c) + "Bob" + string(c) + " Lee"; a.clean(s) != marker || a.Check(s) == nil {
			t.Fatal("missed quotation variant", s)
		}
	}
}

func TestShortNamePunctuationBoundaries(t *testing.T) {
	a, err := Read([]byte(`{"title":"Liʼs notebook","people":[{"id":"a","name":"Li","living":true}]}`))
	if err != nil || a.Title.EN != "[private]ʼs notebook" {
		t.Fatal("missed modifier apostrophe", a.Title.EN, err)
	}
	for _, c := range "'’‘ʼ′`´ʻʽ‛׳ꞌ\"“”„‟″״«»-‐‑‒\u2013\u2014―−" {
		for _, s := range []string{"Li" + string(c) + "s", "a" + string(c) + "Li"} {
			if !strings.Contains(a.clean(s), marker) || a.Check(s) == nil {
				t.Fatal("missed short name", s)
			}
		}
	}
	if a.Check("Linden, pencilindigo") != nil {
		t.Fatal("crossed a genuine word boundary")
	}
}

func TestLatinDiacriticsOnlyFoldForMatching(t *testing.T) {
	for _, term := range []string{"Inés Álvarez", "Ines Alvarez", "Ine\u0301s A\u0301lvarez"} {
		for _, spelling := range []string{"Inés Álvarez", "Ines Alvarez", "INE\u0301S A\u0301LVAREZ", "Inés Álvaréz\u0331"} {
			text := "🍂 Málaga “" + spelling + "” café"
			a, err := Read([]byte(`{"title":"` + text + `","people":[{"id":"a","name":"` + term + `","living":true}]}`))
			if err != nil || a.Title.EN != "🍂 Málaga “[private]” café" || a.Check(text) == nil || a.Verify() != nil {
				t.Fatal("missed spelling or changed surrounding text", term, spelling, err)
			}
		}
	}
}

func TestSurnameEquivalenceInBothDirections(t *testing.T) {
	for _, pair := range [][2]string{
		{"Yıldız", "YILDIZ"}, {"İpek", "ipek"}, {"Strauß", "STRAUSS"}, {"STRAẞE", "Strasse"},
		{"O´Connor", "O`Connor"}, {`Robert “Bob” Lee`, `Robert "Bob" Lee`}, {"Anne\u2013Marie", "Anne-Marie"},
	} {
		for i, term := range pair {
			data, err := json.Marshal(object{"title": "Kept “quotes” " + pair[1-i], "privateTerms": []string{term},
				"people": []object{{"id": "a", "name": "Public", "living": false}}})
			if err != nil {
				t.Fatal(err)
			}
			a, err := Read(data)
			if err != nil || a.Title.EN != "Kept “quotes” [private]" || a.Check(pair[1-i]) == nil {
				t.Fatal("missed spelling or changed public punctuation", term, err)
			}
		}
	}
}

func TestMarksAndTatweelOnlyFoldForMatching(t *testing.T) {
	for _, pair := range [][2]string{
		{"שרה", "שָׂרָה"}, {"أحمد", "أَحْمَد"}, {"أحمد", "أحـمد"}, {"Иванова", "Ива́нова"},
		{"Фёдор", "Федор"}, {"Фёдор", "Фе\u0308дор"}, {"Фёдор Королёв", "Федор Королев"}, {"أحمد", "احمد"},
	} {
		for i, name := range pair {
			text := "🍂 دَفْتَر “" + pair[1-i] + "” ёлка"
			a, err := Read([]byte(`{"title":"` + text + `","privateTerms":["ـ"],"people":[{"id":"a","name":"` + name + `","living":true}]}`))
			if err != nil || a.Title.EN != "🍂 دَفْتَر “[private]” ёлка" || a.Check(text) == nil || a.Verify() != nil {
				t.Fatal("missed spelling or changed surrounding text", name, text, err)
			}
		}
	}
}

func TestCombiningDotInLivingNames(t *testing.T) {
	for _, name := range []string{"İpek", "i\u0307pek"} {
		for _, spelling := range []string{"İpek", "i\u0307pek", "IPEK", "ıpek"} {
			title := "For " + spelling
			a, err := Read([]byte(`{"title":"` + title + `","people":[{"id":"a","name":"` + name + `","living":true}]}`))
			if err != nil || a.Title.EN != "For [private]" || a.Verify() != nil {
				t.Fatal("missed dotted I in redaction", name, spelling, err)
			}
			a.Title.EN = title
			if a.Verify() == nil {
				t.Fatal("missed dotted I in verification", name, spelling)
			}
		}
	}
}

func TestLivingIsOnlyExemptAsAnAnonymousName(t *testing.T) {
	for _, protection := range []string{`"privateTerms":["Living"]`, `"privateTerms":[]`} {
		private := `{"id":"b","name":"Hidden","living":true,"aliases":["M","U","F"]}`
		if protection == `"privateTerms":[]` {
			private = strings.Replace(private, `"Hidden"`, `"Living"`, 1)
		}
		a, err := Read([]byte(`{"title":"Living",` + protection + `,"people":[
			{"id":"a","name":"Public","living":false,"sex":"F","bio":"Living M F U"},
			{"id":"c","name":"Living","living":false,"sex":"M"},` + private + `],
			"plates":[{"file":"scan.png","caption":"Living","approved":true}]}`))
		if err != nil || a.Verify() != nil || a.Title.EN != marker || a.Plates[0].Caption.EN != marker ||
			a.People[0].Bio.EN != "[private] [private] [private] [private]" || a.People[1].Name != marker ||
			a.People[2].Name != "Living" || a.Check("Living") == nil {
			t.Fatal("wrong placeholder or missed private text", err)
		}
		for _, data := range []string{`{"people":[{"living":false,"name":"Living"}]}`, `{"caption":"Living"}`,
			`{"bio":{"en":"Living"}}`, `{"other":{"id":"p3","living":true,"name":"Living","sex":"U","parents":[]}}`} {
			if a.CheckJSON([]byte(data), true) == nil {
				t.Fatal("misplaced placeholder passed", data)
			}
		}
		ged, err := a.GEDCOM()
		if err != nil || a.ValidateGEDCOM(ged) != nil || bytes.Count(ged, []byte("1 NAME Living\r\n1 SEX U")) != 1 ||
			!bytes.Contains(ged, []byte("1 SEX M")) || !bytes.Contains(ged, []byte("1 SEX F")) ||
			a.ValidateGEDCOM(bytes.Replace(ged, []byte("1 NAME Public"), []byte("1 NAME Living"), 1)) == nil {
			t.Fatal("invalid structural exemption in GEDCOM", err)
		}
	}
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

func TestRedactionIntervalsAndScripts(t *testing.T) {
	a, err := Read([]byte(`{
		"title":"Priv Riva [private] abcdefghi ababa xA.Bz A.B",
		"privateTerms":["name","Priv","Riva","abcdef","defghi","abab","baba","A.B","王小明","김민준","かな","アキ","สม"],
		"people":[{"id":"a","name":"Public","living":false,"bio":"在王小明家 김민준의 本かな子 本アキ子 คนสมชาย"}]
	}`))
	if err != nil || a.Verify() != nil {
		t.Fatal("failed to preserve structural fields and markers", err)
	}
	if a.Title.EN != "[private] [private] [private] [private] [private] xA.Bz [private]" ||
		a.People[0].Bio.EN != "在[private]家 [private]의 本[private]子 本[private]子 คน[private]ชาย" {
		t.Fatal("bad redaction", a.Title.EN, a.People[0].Bio.EN)
	}
	for _, text := range []string{"王小明家", "김민준의", "本かな子", "本アキ子", "คนสมชาย", "[private] Riva", "Priv", "A.B"} {
		if a.Check(text) == nil {
			t.Error("missed private text", text)
		}
	}
}

func TestInvisibleSeparatorsAndShortNames(t *testing.T) {
	a, err := Read([]byte(`{
		"title":"Sample", "people":[{"id":"a","name":"Demo Finch","living":true}],
		"privateTerms":["דוד","גד","عمر","علي","عز","ລາ","កខ","ကခ","ཀཁ","Bo","In\u200bside"]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, separator := range []string{"\u00ad", "\u200b", "\u200c", "\u200d", "\u200e ", "\u200f", "\ufeff", "\v", "\u0085", "\u2028"} {
		text := "Demo" + separator + "Finch"
		if a.clean(text) != marker || a.Check(text) == nil {
			t.Errorf("missed separator %q", separator)
		}
	}
	for _, text := range []string{"In\u200dside", "Inside", "לדוד", "וגד", "وعمر", "بعلي", "فعز", "ກລາກ", "ចកខច", "ဂကခဂ", "གཀཁག", "Bo\u0331", "גד\u05b0", "عز\u064e"} {
		if !strings.Contains(a.clean(text), marker) || a.Check(text) == nil {
			t.Errorf("missed private term in %q", text)
		}
	}
	for _, text := range []string{"aלדוד", "xوعمر", "Bo\u0331t", "\u0331Bo", "Boat", "גד\u05b0ל", "عز\u064eم", "\u05b0גד", "\u064eعز"} {
		if a.clean(text) != text || a.Check(text) != nil {
			t.Errorf("ignored a word boundary in %q", text)
		}
	}
}

func TestStackedClitics(t *testing.T) {
	a, err := Read([]byte(`{"title":"Names","people":[{"id":"a","name":"Public","living":false}],
		"privateTerms":["דוד","דן","علي","عز"]}`))
	if err != nil {
		t.Fatal(err)
	}
	for text, prefix := range map[string]string{"ולדוד": "ול", "ומדן": "ומ", "ושלדוד": "ושל", "ولعلي": "ول", "فوبعز": "فوب"} {
		if a.clean(text) != prefix+marker || a.Check(text) == nil {
			t.Fatal("missed stacked clitic", text)
		}
	}
	for _, text := range []string{"aלדוד", "aולדוד", "xولعلي", "ושבלדוד", "فوبلعلي", "ולדודx"} {
		if a.clean(text) != text || a.Check(text) != nil {
			t.Fatal("crossed a word boundary", text)
		}
	}
}

func TestIgnorablesSingleCharactersAndPrivateFragments(t *testing.T) {
	a, err := Read([]byte(`{
		"title":"Demo F\u034finch 芳的照片 42 Oak Street Old Pier",
		"people":[{"id":"a","name":"Demo Finch","living":true,"aliases":["42 Oak Street [private]","[private] Old Pier"]}],
		"privateTerms":["芳","海","ひ","ア","김","ก","ກ","ក","က","ཀ","In\u034fside"]
	}`))
	if err != nil || a.Title.EN != "[private] [private]的照片 [private] [private]" || a.Verify() != nil {
		t.Fatal("missed private fragments", a.Title.EN, err)
	}
	for _, c := range "\u034f\u115f\u1160\u17b4\u17b5\u180b\u180e\u180f\u2060\u2065\u206f\ufe00\ufe0f\uffa0\ufff0\U000e0100\U000e01ef\U000e0fff" {
		text := "Demo F" + string(c) + "inch"
		if a.clean(text) != marker || a.Check(text) == nil {
			t.Errorf("missed ignorable %U", c)
		}
	}
	for _, text := range []string{"芳的照片", "海中", "山ひ山", "山ア山", "김의", "ขกข", "ຂກຂ", "ខកខ", "ခကခ", "ཁཀཁ", "42 Oak Street", "Old Pier", "Inside"} {
		if !strings.Contains(a.clean(text), marker) || a.Check(text) == nil {
			t.Errorf("missed private text %q", text)
		}
	}
}

func TestOversizedPrivateTermFailsWithoutDisclosure(t *testing.T) {
	data := []byte(`{"title":"Example","privateTerms":["` + strings.Repeat("SensitiveFixture ", 2000) +
		`"],"people":[{"id":"a","name":"Public","living":false}]}`)
	if _, err := Read(data); err == nil || !strings.Contains(err.Error(), "private term") || strings.Contains(err.Error(), "SensitiveFixture") {
		t.Fatal("expected a sanitized private-term error")
	}
}

func TestWithheldSubjectsAndPrivateDeathYears(t *testing.T) {
	a, err := Read([]byte(`{
		"title":"1981 2002 North Dock The blue door Signpost Hidden ink Secreto",
		"people":[{"id":"a","living":false,"name":"Public","born":1981},
			{"id":"b","living":false,"private":true,"name":"Hidden","born":1981,"died":2002},
			{"id":"c","living":true,"name":"Child"}],
		"places":[{"name":"North Dock","note":"The blue door","lat":1,"lon":2,"approved":true,"subjects":["b"]}],
		"plates":[{"file":"note.png","approved":true,"subjects":["c"],"caption":"Signpost",
			"boxes":[{"rect":[0,0,10,10],"text":{"en":"Hidden ink","es":"Secreto"}}]}]
	}`))
	if err != nil || a.Verify() != nil || len(a.Places)+len(a.Plates) != 0 || a.Title.EN != "1981"+strings.Repeat(" [private]", 6) {
		t.Fatal("withheld subjects or private years escaped", err, a.Title)
	}
	for _, text := range []string{"2002", "North Dock", "The blue door", "Signpost", "Hidden ink", "Secreto"} {
		if a.Check(text) == nil {
			t.Error("missed withheld text", text)
		}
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

func TestAnonymousSpousesOnlyInFullViewer(t *testing.T) {
	a, err := Read([]byte(`{"title":"House","people":[
		{"id":"h","name":"Hidden","living":true,"born":1981,"bio":"Secret","spouses":["a","x"]},
		{"id":"a","name":"First","living":false,"spouses":["b","x"]},
		{"id":"x","name":"Withheld","private":true,"living":false,"died":2002},
		{"id":"b","name":"Second","living":false}]}`))
	if err != nil {
		t.Fatal(err)
	}
	full, public := a.Viewer(true), a.Viewer(false)
	if strings.Join(full.People[0].Spouses, ",") != "p1,p4" || strings.Join(full.People[1].Spouses, ",") != "p2,p4" ||
		len(public.People) != 2 || strings.Join(public.People[0].Spouses, ",") != "p2" ||
		strings.Join(full.Viewer(false).People[0].Spouses, ",") != "p2" || len(a.People[0].Spouses) != 0 {
		t.Fatal("anonymous spouse missing or exposed in the wrong projection")
	}
	data, err := json.Marshal(full)
	if err != nil || a.CheckJSON(data, true) != nil || a.CheckJSON(data, false) == nil {
		t.Fatal("invalid full viewer", err)
	}
	for _, term := range []string{"Hidden", "Withheld", "1981", "2002", "Secret"} {
		if bytes.Contains(data, []byte(term)) {
			t.Fatal("identifying data on anonymous spouse")
		}
	}
	for _, bad := range []string{`"spouses":["original"]`, `"born":2001`, `"spouses":[{"name":"Original"}]`} {
		if a.CheckJSON(bytes.Replace(data, []byte(`"spouses":["p1","p4"]`), []byte(bad), 1), true) == nil {
			t.Fatal("accepted identifying fields on anonymous spouse", bad)
		}
	}
}

func TestRepeatedGEDCOMPartnerPairs(t *testing.T) {
	const ged = "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @A@ INDI\n1 NAME One\n1 DEAT Y\n0 @B@ INDI\n1 NAME Two\n" +
		"0 @C@ INDI\n1 NAME Child\n0 @F1@ FAM\n1 HUSB @A@\n1 WIFE @B@\n" +
		"0 @F2@ FAM\n1 HUSB @A@\n1 WIFE @B@\n1 CHIL @C@\n0 @F3@ FAM\n1 WIFE @B@\n1 HUSB @A@\n0 TRLR\n"
	raw, err := ImportGEDCOM([]byte(ged))
	if err != nil {
		t.Fatal(err)
	}
	a, err := Read(raw)
	if err != nil || len(a.couples) != 1 || len(a.People[2].Parents) != 2 {
		t.Fatal("duplicate spouses or lost child", err)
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
	if _, err := Read(bytes.Replace(data, []byte(`["baggage.jpg"]`), []byte(`["Baggage.jpg"]`), 1)); err == nil {
		t.Fatal("accepted a chapter reference with the wrong case")
	}
	changed = bytes.Replace(data, []byte(`"role": "chart"`), []byte(`"role": "chart", "private": true`), 1)
	a, err = Read(changed)
	if err != nil || len(a.Plates) != 5 || a.Check("A chart") != nil || a.Check("New York Bay and Harbor, 1910") == nil {
		t.Fatal("a hidden plate must withhold the caption, not blacklist its subject IDs or role", err)
	}
}

func TestPlateCaseCollisionBeforeApproval(t *testing.T) {
	for _, name := range []string{"portrait.jpg", "Portrait.jpg"} {
		data := `{"title":"Test","people":[{"id":"a","name":"Public","living":false}],"plates":[
			{"file":"portrait.jpg","caption":"Private","private":true,"approved":false},
			{"file":"` + name + `","caption":"Public","approved":true}]}`
		if _, err := Read([]byte(data)); err == nil || !strings.Contains(err.Error(), "duplicate plate") {
			t.Fatal("expected duplicate plate error", name, err)
		}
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
		{"chronicle", "She served in the US Navy.", true}, {"personal", "She served in the US Navy.", false},
		{"chronicle", "The US Navy welcomed us.", false}, {"personal", "The US Navy welcomed us.", true},
		{"chronicle", "Us too.", false},
		{"personal", "I saw your book.", false}, {"chronicle", "A tapestry\u2014with OCR\x3b", false},
	} {
		work := Archive{People: []Person{{Bio: &Text{EN: tc.text}}}}
		if err := work.Prose(tc.voice); (err == nil) != tc.pass {
			t.Error(tc, err)
		}
	}
}

func TestProseIdentifiesPrintedChapter(t *testing.T) {
	a := Archive{Chapters: []Chapter{{Body: Text{EN: "They sailed."}}, {Body: Text{EN: "We sailed."}}}}
	if err := a.Prose("chronicle"); err == nil || err.Error() != "chapter 3: narrator pronoun" {
		t.Fatal("wrong printed chapter", err)
	}
}

func TestGEDCOMNameControls(t *testing.T) {
	for _, control := range "\x00\x1f\x7f\u0080\u0085\u009f\u2028\u2029" {
		a := Archive{People: []Person{{ID: "p1", Name: "One" + string(control) + "Two", Sex: "U"}}}
		if _, err := a.GEDCOM(); err == nil || !strings.Contains(err.Error(), "unsafe GEDCOM name") {
			t.Fatalf("accepted control %U: %v", control, err)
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
	if err := reciprocal("0 @I1@ INDI\r\n1 FAMS @F1@\r\n0 @F1@ FAM\r\n0 TRLR\r\n"); err == nil {
		t.Fatal("nonreciprocal family reference accepted")
	}
}

func TestVault(t *testing.T) {
	dir := t.TempDir()
	for name, note := range map[string]string{
		"a.md": "---\ntype: person\nname: Ari\nliving: false\nborn: 1820\ndied: 1890\n---\nUnreviewed story",
		"b.md": "---\nname: Bo\nparents: [a]\n---\n",
		"c.md": "---\ntype: place\nname: Unreviewed place\nliving: false\n---\n",
		"d.md": "---\ntype: 'source'\nname: Unreviewed record\n---\n",
		"e.md": "---\ntype:\nname: Unreviewed type\n---\n",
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

func TestVaultRequiresUTF8ThroughoutEveryNote(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("---\nname: Álvarez\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, note := range []string{"---\nname: A\xff\n---\n", "---\nname: Bo\n---\n\xc3", "No front matter\x80"} {
		if err := os.WriteFile(filepath.Join(dir, "b.md"), []byte(note), 0600); err != nil {
			t.Fatal(err)
		}
		if data, err := ImportVault(dir); err == nil || !strings.Contains(err.Error(), "UTF-8") || len(data) != 0 {
			t.Fatal("accepted a lossy vault import", err)
		}
	}
}

func TestVaultExcludesHeadingsAndAmbiguousFields(t *testing.T) {
	dir := t.TempDir()
	load := func(fields string) ([]byte, error) {
		t.Helper()
		note := "---\ntype: person\nliving: false\n" + fields + "\n---\n# Private heading\nPrivate body"
		if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte(note), 0600); err != nil {
			t.Fatal(err)
		}
		return ImportVault(dir)
	}
	data, err := load("born: 0099")
	if err != nil || bytes.Contains(data, []byte("Private")) || !bytes.Contains(data, []byte("Unknown")) {
		t.Fatal("imported a body heading", err)
	}
	for _, field := range []string{"living: true", "name: One\nname: Two", "born: 1e3", "died: +2014", "born: 0x10", "born: 1.0", `aliases: ["Broken, Name]`} {
		if _, err := load(field); err == nil {
			t.Fatal("accepted ambiguous front matter", field)
		}
	}
}

func TestImportDeathEvidence(t *testing.T) {
	for _, tc := range []struct {
		event  string
		living bool
	}{
		{"DEAT\n2 DATE 99 XYZ 2014", true}, {"DEAT\n2 DATE 1 XYZ 2014", true},
		{"DEAT\n2 DATE 00 JAN 2014", true}, {"DEAT\n2 DATE 31 APR 2014", true},
		{"DEAT\n2 DATE 29 FEB 1900", true}, {"DEAT\n2 DATE 0000", true},
		{"DEAT\n2 DATE 29 FEB 2000", false}, {"DEAT\n2 DATE 31 DEC 0099", false},
		{"DEAT Y", false}, {"DEAT N\n2 DATE 2014", true},
		{"DEAT Y\n1 DEAT", true}, {"DEAT\n2 DATE 2014\n1 DEAT Y", true},
		{"DEAT\n1 DEAT\n2 DATE 2014", true},
	} {
		in := "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @I1@ INDI\n1 NAME Sample\n1 " + tc.event + "\n0 TRLR\n"
		data, err := ImportGEDCOM([]byte(in))
		if err != nil {
			t.Fatal(tc.event, err)
		}
		a, err := Read(data)
		if err != nil || a.People[0].Living != tc.living || tc.living && bytes.Contains(data, []byte(`"died"`)) {
			t.Error("incorrect death evidence", tc.event, err)
		}
	}
}

func TestNicknameListProtectsEachAlias(t *testing.T) {
	const input = "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @I@ INDI\n1 NAME Sample /Person/\n2 NICK Birdie,Bluebird,  Pippin , ,\n1 NAME Other, /Name/\n0 TRLR\n"
	data, err := ImportGEDCOM([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	a, err := Read(data)
	if err != nil {
		t.Fatal(err)
	}
	source, err := validate(data)
	if err != nil {
		t.Fatal(err)
	}
	names := list(list(source["people"])[0].(object)["aliases"])
	if len(names) != 4 {
		t.Fatal("wrong alias count", names)
	}
	for i, name := range []string{"Birdie", "Bluebird", "Pippin", "Other, Name"} {
		if names[i] != name || a.Check(name) == nil || a.clean(name) != marker {
			t.Fatal("missing private alias", name)
		}
	}
}

func TestImportGEDCOMRestrictionsAliasesAndParentFamilies(t *testing.T) {
	const header = "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @I1@ INDI\n1 NAME Primary /Name/\n2 NICK First Nick\n1 NAME Other /Name/\n2 NICK Second Nick\n1 SEX F\n1 SEX X\n1 DEAT Y\n"
	for _, restriction := range []string{"", "  ", "none", " NoNe "} {
		data, err := ImportGEDCOM([]byte(header + "1 RESN " + restriction + "\n0 TRLR\n"))
		if err != nil || bytes.Contains(data, []byte(`"private"`)) {
			t.Fatal("restricted empty or none", err)
		}
	}
	for _, restriction := range []string{"confidential", "LOCKED", "Privacy", "vendor-only", "none, privacy"} {
		data, err := ImportGEDCOM([]byte(header + "1 RESN " + restriction + "\n1 RESN none\n0 TRLR\n"))
		if err != nil {
			t.Fatal(err)
		}
		source, err := validate(data)
		if err != nil {
			t.Fatal(err)
		}
		person := list(source["people"])[0].(object)
		if person["private"] != true || person["living"] != false || person["sex"] != "U" ||
			person["name"] != "Primary Name" || len(list(person["aliases"])) != 3 {
			t.Fatal("lost restriction, sex or aliases")
		}
		a, err := Read(data)
		if err != nil || !a.People[0].Living {
			t.Fatal("restricted deceased record exposed", err)
		}
		for _, text := range []string{"Primary Name", "First Nick", "Other Name", "Second Nick"} {
			if a.Check(text) == nil {
				t.Fatal("missing name filter", text)
			}
		}
	}
	for _, families := range []string{
		"0 @F1@ FAM\n1 CHIL @I1@\n0 @F2@ FAM\n1 CHIL @I1@\n",
		"0 @F1@ FAM\n1 HUSB @I1@\n1 WIFE @I1@\n1 HUSB @I1@\n",
	} {
		if _, err := ImportGEDCOM([]byte(header + families + "0 TRLR\n")); err == nil {
			t.Fatal("accepted ambiguous family records")
		}
	}
}

func TestGEDCOMRestrictedEventsAndFamilies(t *testing.T) {
	const header = "0 HEAD\n1 GEDC\n2 VERS 5.5.1\n0 @A@ INDI\n1 NAME Sample\n"
	for _, restriction := range []string{"confidential", "LOCKED", "Privacy", "vendor-only"} {
		resn := "2 RESN " + restriction + "\n2 RESN none\n"
		for _, event := range []string{"1 DEAT Y\n" + resn, "1 DEAT\n2 DATE 2014\n" + resn, "1 DEAT Y\n" + resn + "2 DATE 2014\n"} {
			in := header + event + "0 @B@ INDI\n1 BIRT\n" + resn + "2 DATE 1932\n1 DEAT Y\n" +
				"0 @C@ INDI\n1 BIRT\n2 DATE 1950\n" + resn + "1 DEAT\n2 DATE 2020\n" +
				"0 @F@ FAM\n1 HUSB @A@\n1 WIFE @B@\n1 CHIL @C@\n1 RESN " + restriction + "\n1 RESN none\n0 TRLR\n"
			data, err := ImportGEDCOM([]byte(in))
			if err != nil {
				t.Fatal(err)
			}
			a, err := Read(data)
			if err != nil || !a.People[0].Living || a.People[1].Living || a.People[2].Died != 2020 ||
				bytes.Contains(data, []byte("2014")) || bytes.Contains(data, []byte(`"born"`)) ||
				len(a.couples) != 0 || len(a.People[2].Parents) != 0 {
				t.Fatal("restricted event or family imported", event, err)
			}
		}
	}
	if _, err := ImportGEDCOM([]byte(header + "1 NAME Bad\xff\n0 TRLR\n")); err == nil {
		t.Fatal("accepted invalid UTF-8")
	}
}

func TestVaultPreservesAliasesInLexicalOrder(t *testing.T) {
	dir := t.TempDir()
	for file, note := range map[string]string{
		"Z.md": "\ufeff---\r\nname: Person\r\naliases: [Blue Finch, \"Bird, Sea\", 'Old Nick']\r\n---\r\n",
		"a.md": "---\nname: Public\nliving: false\nbio: Blue Finch and Bird, Sea met Old Nick\n---\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(note), 0600); err != nil {
			t.Fatal(err)
		}
	}
	data, err := ImportVault(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Read(data)
	if err != nil || !a.People[0].Living || a.People[1].Bio.EN != "[private] and [private] met [private]" {
		t.Fatal("missing aliases or nonlexical note order", err)
	}
}
