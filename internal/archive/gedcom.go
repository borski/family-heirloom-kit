package archive

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const header = "0 HEAD\r\n1 SOUR HEIRLOOM\r\n1 SUBM @S1@\r\n1 GEDC\r\n2 VERS 5.5.1\r\n2 FORM LINEAGE-LINKED\r\n1 CHAR UTF-8\r\n0 @S1@ SUBM\r\n1 NAME Family Archive\r\n"

var unsafeName = regexp.MustCompile(`[\x00-\x1f\x7f-\x9f\x{2028}\x{2029}@/]`)

type family struct {
	ref   string
	lines []string
}

func (a Archive) GEDCOM() ([]byte, error) {
	if err := a.Verify(); err != nil {
		return nil, err
	}
	byID := map[string]Person{}
	ref := map[string]string{}
	links := map[string][]string{}
	hasDeceased := false
	for i, p := range a.People {
		byID[p.ID] = p
		ref[p.ID] = fmt.Sprintf("@I%d@", i+1)
		hasDeceased = hasDeceased || !p.Living
	}
	if !hasDeceased {
		return nil, errors.New("no deceased people to export")
	}
	var families []*family
	byParents := map[string]*family{}
	familyFor := func(parents []string) (*family, error) {
		ids := slices.Clone(parents)
		slices.Sort(ids)
		key := strings.Join(ids, ",")
		f := byParents[key]
		if f == nil {
			f = &family{ref: fmt.Sprintf("@F%d@", len(families)+1)}
			byParents[key] = f
			families = append(families, f)
			roles := map[string]bool{}
			for _, id := range parents {
				sex := byID[id].Sex
				role := "HUSB"
				if sex == "F" || sex == "U" && (roles["HUSB"] || slices.ContainsFunc(ids, func(k string) bool { return byID[k].Sex == "M" })) {
					role = "WIFE"
				}
				if roles[role] {
					return nil, errors.New("parent roles not representable in this 5.5.1 subset")
				}
				roles[role] = true
				f.lines = append(f.lines, "1 "+role+" "+ref[id])
				links[id] = append(links[id], "1 FAMS "+f.ref)
			}
		}
		return f, nil
	}
	for _, p := range a.People {
		if len(p.Parents) == 0 {
			continue
		}
		f, err := familyFor(p.Parents)
		if err != nil {
			return nil, err
		}
		f.lines = append(f.lines, "1 CHIL "+ref[p.ID])
		links[p.ID] = append(links[p.ID], "1 FAMC "+f.ref)
	}
	for _, couple := range a.couples {
		if _, err := familyFor(couple[:]); err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	anonymous := map[string]bool{}
	out.WriteString(header)
	for _, p := range a.People {
		if unsafeName.MatchString(p.Name) || utf8.RuneCountInString(p.Name) > 120 {
			return nil, errors.New("unsafe GEDCOM name")
		}
		name := strings.TrimSpace(p.Name)
		if i := strings.LastIndexByte(name, ' '); !p.Living && i >= 0 {
			name = name[:i+1] + "/" + name[i+1:] + "/"
		}
		record := "0 " + ref[p.ID] + " INDI"
		anonymous[record] = p.Living
		fmt.Fprintf(&out, "%s\r\n1 NAME %s\r\n1 SEX %s\r\n", record, name, p.Sex)
		if !p.Living {
			if p.Born != 0 {
				fmt.Fprintf(&out, "1 BIRT\r\n2 DATE %04d\r\n", p.Born)
			}
			if p.Died != 0 {
				fmt.Fprintf(&out, "1 DEAT\r\n2 DATE %04d\r\n", p.Died)
			} else {
				out.WriteString("1 DEAT Y\r\n")
			}
		}
		for _, link := range links[p.ID] {
			out.WriteString(link + "\r\n")
		}
	}
	for _, f := range families {
		fmt.Fprintf(&out, "0 %s FAM\r\n%s\r\n", f.ref, strings.Join(f.lines, "\r\n"))
	}
	out.WriteString("0 TRLR\r\n")
	if err := reciprocal(out.String()); err != nil {
		return nil, err
	}
	// Exempt only structural values in this verified export. Untrusted
	// files must still match every byte, including the anonymous records.
	rows := strings.Split(out.String(), "\r\n")
	for i, row := range rows {
		switch row {
		case "1 SEX M", "1 SEX F", "1 SEX U":
			rows[i] = "1 SEX "
		case "1 NAME Living":
			if i > 0 && anonymous[rows[i-1]] {
				rows[i] = "1 NAME "
			}
		}
	}
	if err := a.Check(strings.Join(rows, "\r\n")); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Validate the actual rows rather than assuming the source graph was exported.
func reciprocal(data string) error {
	graph := map[string]map[string]bool{}
	var id string
	for line := range strings.SplitSeq(data, "\r\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		if fields[0] == "0" && (fields[2] == "FAM" || fields[2] == "INDI") {
			id = fields[1]
			graph[id] = map[string]bool{}
		}
		switch fields[1] {
		case "FAMS", "FAMC", "CHIL", "HUSB", "WIFE":
			graph[id][fields[2]] = true
		}
	}
	if len(graph) == 0 {
		return errors.New("empty GEDCOM")
	}
	for node, targets := range graph {
		for target := range targets {
			if !graph[target][node] {
				return errors.New("nonreciprocal family reference")
			}
		}
	}
	return nil
}

func (a Archive) ValidateGEDCOM(data []byte) error {
	expected, err := a.GEDCOM()
	if err != nil {
		return err
	}
	if !bytes.Equal(expected, data) {
		return errors.New("GEDCOM differs from the approved export")
	}
	return nil
}

var gedLine = regexp.MustCompile(`^(\d+) (?:(@[^@ ]+@) )?(\w+)(?: (.*))?$`)
var exactDate = regexp.MustCompile(`^(?:\d{1,2} [A-Z]{3} )?(\d{4})$`)

func eventYear(value string) int {
	m := exactDate.FindStringSubmatch(value)
	if m == nil {
		return 0
	}
	if len(value) > 4 {
		if _, err := time.Parse("2 Jan 2006", value); err != nil {
			return 0
		}
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// ImportGEDCOM accepts only explicit evidence of death. An approximate date
// alone never makes a name public. Imported names and years remain private.
func ImportGEDCOM(data []byte) ([]byte, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("expected UTF-8")
	}
	type record struct {
		kind                 string
		person               object
		parents, children    []string
		deathSeen            bool
		restricted           bool
		hideBirth, hideDeath bool
	}
	var current *record
	var records []*record
	refs := map[string]*record{}
	var event, version string
	ended := false
	var people []object
	text := strings.TrimPrefix(strings.TrimRight(string(data), "\r\n"), "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	for line := range strings.SplitSeq(text, "\n") {
		m := gedLine.FindStringSubmatch(line)
		if ended || m == nil {
			return nil, errors.New("invalid GEDCOM line")
		}
		level, key, tag, value := m[1], m[2], m[3], m[4]
		if level == "0" {
			current, event = &record{kind: tag}, ""
			ended = tag == "TRLR"
			if tag == "INDI" || tag == "FAM" {
				if key == "" || refs[key] != nil {
					return nil, errors.New("missing or duplicate record key")
				}
				refs[key] = current
				records = append(records, current)
				if tag == "INDI" {
					current.person = object{"id": fmt.Sprintf("i%d", len(people)+1), "sex": "U", "living": true, "parents": []string{}}
					people = append(people, current.person)
				}
			}
			continue
		}
		if current == nil {
			return nil, errors.New("missing GEDCOM record")
		}
		if level == "1" {
			event = tag
		}
		// Restrictions can follow the dates or links they protect.
		if restriction := strings.TrimSpace(value); tag == "RESN" && restriction != "" && !strings.EqualFold(restriction, "none") {
			switch {
			case level == "2" && event == "BIRT":
				current.hideBirth = true
			case level == "2" && event == "DEAT":
				current.hideDeath = true
			default:
				current.restricted = true
			}
		}
		switch current.kind {
		case "HEAD":
			if event == "GEDC" && level == "2" && tag == "VERS" {
				version = value
			}
		case "INDI":
			p := current.person
			if level == "1" && tag == "NAME" || level == "2" && tag == "NICK" && event == "NAME" {
				name := strings.TrimSpace(strings.ReplaceAll(value, "/", ""))
				if tag == "NAME" && p["name"] == nil {
					p["name"] = name
				} else {
					names := []string{name}
					if tag == "NICK" {
						names = strings.Split(name, ",")
					}
					for _, alias := range names {
						if alias = strings.TrimSpace(alias); alias != "" {
							aliases, _ := p["aliases"].([]string)
							p["aliases"] = append(aliases, alias)
						}
					}
				}
			}
			if level == "1" {
				switch tag {
				case "SEX":
					if value == "F" || value == "M" {
						p["sex"] = value
					} else {
						p["sex"] = "U"
					}
				case "DEAT":
					// Repeated or unsupported declarations need manual review.
					if current.deathSeen || value != "" && value != "Y" {
						event = ""
						delete(p, "died")
						p["living"] = true
					} else if value == "Y" {
						p["living"] = false
					}
					current.deathSeen = true
				}
			} else if level == "2" && tag == "DATE" {
				if n := eventYear(value); n != 0 {
					if event == "BIRT" {
						p["born"] = n
					}
					if event == "DEAT" {
						p["died"], p["living"] = n, false
					}
				}
			}
		case "FAM":
			if level == "1" {
				switch tag {
				case "HUSB", "WIFE":
					current.parents = append(current.parents, value)
				case "CHIL":
					current.children = append(current.children, value)
				}
			}
		}
	}
	if version != "5.5.1" || !ended {
		return nil, errors.New("expected complete GEDCOM 5.5.1")
	}
	linked := map[string]bool{}
	partners := map[[2]string]bool{}
	for _, r := range records {
		if r.kind == "INDI" {
			if r.restricted {
				r.person["private"] = true
			}
			if r.hideBirth {
				delete(r.person, "born")
			}
			if r.hideDeath {
				delete(r.person, "died")
				r.person["living"] = true
			}
			if r.person["name"] == nil || r.person["name"] == "" {
				r.person["name"] = "Unknown"
			}
			continue
		}
		if r.restricted {
			continue
		}
		parents := []string{}
		if len(r.parents) > 2 {
			return nil, errors.New("review families with more than two parents before import")
		}
		for _, key := range r.parents {
			if refs[key] == nil || refs[key].person == nil {
				return nil, errors.New("missing family member")
			}
			parents = append(parents, refs[key].person["id"].(string))
		}
		if len(parents) == 2 {
			pair := [2]string{min(parents[0], parents[1]), max(parents[0], parents[1])}
			if !partners[pair] {
				partners[pair] = true
				p := refs[r.parents[0]].person
				spouses, _ := p["spouses"].([]string)
				p["spouses"] = append(spouses, parents[1])
			}
		}
		for _, key := range r.children {
			if refs[key] == nil || refs[key].person == nil || linked[key] {
				return nil, errors.New("missing child or multiple parent families")
			}
			refs[key].person["parents"], linked[key] = parents, true
		}
	}
	return draft(people)
}
