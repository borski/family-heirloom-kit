package archive

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var common = []struct {
	label string
	re    *regexp.Regexp
}{
	{"punctuation", regexp.MustCompile(`[\x{2013}\x{2014}\x3b]`)},
	{"stock phrase", regexp.MustCompile(`(?i)\b(tapestry|delv(e[ds]?|ing)|leverage[ds]?|testament to|quietly|rich history|stands as (?:a|an)\b|in the heart of|woven into|journey through|remarkably)\b`)},
	{"research jargon", regexp.MustCompile(`(?i)\b(research wave|confidence score|archive metadata|GEDCOM|MCP|source packet|evidence wave|OCR|blind read|provenance chain)\b`)},
}

// The uppercase country abbreviation isn't a narrator.
var first = regexp.MustCompile(`\b((?i:I|me|my|mine|myself|we|our|ours|ourselves)|us|Us|uS)\b`)
var second = regexp.MustCompile(`(?i)\b(you|your|yours|yourself|yourselves)\b`)

func (p Person) Story(voice string) string {
	if voice == "personal" && p.Personal != nil {
		return p.Personal.EN
	}
	if p.Bio != nil {
		return p.Bio.EN
	}
	return ""
}

func CheckVoice(voice string) error {
	if voice != "personal" && voice != "chronicle" {
		return errors.New("voice must be personal or chronicle")
	}
	return nil
}

func (a Archive) Prose(voice string) error {
	if err := CheckVoice(voice); err != nil {
		return err
	}
	var issues []string
	narrator := false
	checkStory := func(id, text string) {
		narrator = narrator || first.MatchString(text)
		for _, check := range common {
			if check.re.MatchString(text) {
				issues = append(issues, id+": "+check.label)
			}
		}
		if second.MatchString(text) || voice == "chronicle" && first.MatchString(text) {
			issues = append(issues, id+": narrator pronoun")
		}
	}
	for _, p := range a.People {
		if p.Living {
			continue
		}
		checkStory(p.ID, p.Story(voice))
	}
	for i, c := range a.Chapters {
		checkStory(fmt.Sprintf("chapter %d", i+2), c.Body.EN)
	}
	if voice == "personal" && !narrator {
		issues = append(issues, "missing first person narrator")
	}
	if len(issues) != 0 {
		return errors.New(strings.Join(issues, "\n"))
	}
	return nil
}
