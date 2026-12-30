package publish

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/borski/family-heirloom-kit/internal/archive"
	"github.com/borski/family-heirloom-kit/internal/assets"
)

var themes = []string{"classic-folio", "vilna-press", "nordic-clay"}

type fields map[string]any

// Only trusted asset files and HTML from previously escaped templates are
// inserted as markup. All narrative and names go through html/template.
type renderer struct {
	assets.Loader
	theme, voice string
	templates    map[string]*template.Template
}

// The two pinned atlas templates use double-quoted attributes and simple
// slots. Keep the tags and every slot in context, not the reviewed wording.
// Never apply this projection to an override with different bytes or to data.
var atlasText = regexp.MustCompile(`"[^"]*"|>[^<]+<`)
var atlasSlot = regexp.MustCompile(`\{\{\.\w+\}\}`)

func maskAtlasLiterals(source string) string {
	return atlasText.ReplaceAllStringFunc(source, func(part string) string {
		return part[:1] + strings.Join(atlasSlot.FindAllString(part, -1), " ") + part[len(part)-1:]
	})
}

func (r renderer) render(name string, data fields) (template.HTML, error) {
	t := r.templates[name]
	if t == nil {
		source, err := r.Read(name)
		if err != nil {
			return "", err
		}
		t, err = template.New(name).Option("missingkey=error").Parse(string(source))
		if err != nil {
			return "", err
		}
		if (name == "atlas/atlas.html" || name == "atlas/stop.html") && fmt.Sprintf("%x", sha256.Sum256(source)) == vendorDigests[name] {
			audit, err := template.New(name).Option("missingkey=error").Parse(maskAtlasLiterals(string(source)))
			if err != nil {
				return "", err
			}
			r.templates["audit:"+name] = audit
		}
		r.templates[name] = t
	}
	var b strings.Builder
	err := t.Execute(&b, data)
	return template.HTML(b.String()), err
}

func (r renderer) atlasProjection(name string, data fields) (template.HTML, error) {
	if r.templates["audit:"+name] != nil {
		name = "audit:" + name
	}
	return r.render(name, data)
}

func (r renderer) layout(name string, a archive.Archive, data fields, extra ...string) (template.HTML, error) {
	var css strings.Builder
	var files []string
	for _, theme := range themes {
		files = append(files, "themes/"+theme+"/tokens.css")
	}
	files = append(files, "themes/base.css")
	for _, file := range append(files, extra...) {
		b, err := r.Read(file)
		if err != nil {
			return "", err
		}
		css.Write(b)
		css.WriteByte('\n')
	}
	data["CSS"] = template.CSS(css.String())
	data["Title"], data["Theme"] = a.Title.EN, r.theme
	return r.render(name, data)
}

func (r renderer) viewer(a archive.Archive, full bool) (template.HTML, error) {
	data, err := json.Marshal(a.Viewer(full))
	if err != nil {
		return "", err
	}
	doc, err := r.layout("site/index.html", a, fields{"Archive": template.JS(data)}, "site/viewer.css")
	if err != nil {
		return "", err
	}
	// An override must not substitute a hard-coded or obsolete JSON island.
	payload, _, err := viewerIsland([]byte(doc))
	if err != nil {
		return "", err
	}
	if !bytes.Equal(payload, data) {
		return "", errors.New("viewer data differs from the approved edition")
	}
	return doc, nil
}

func date(n int) string {
	if n == 0 {
		return "?"
	}
	return fmt.Sprint(n)
}

func (r renderer) cover(title, edition, period, imprint string, plates []archive.Plate) (template.HTML, error) {
	var portraits template.HTML
	for _, plate := range plates {
		photo, err := r.render("book/photo.html", fields{"Image": template.URL(plate.Src), "Caption": plate.Caption.EN})
		if err != nil {
			return "", err
		}
		if plate.Role != "portrait" {
			photo = `<span class="cover-plate">` + photo + `</span>`
		}
		portraits += photo
	}
	return r.render("book/cover.html", fields{
		"Title": title, "Edition": edition, "Period": period, "Imprint": imprint, "Portraits": portraits,
	})
}

func decimal(value float64) string {
	return strconv.FormatFloat(value+0, 'f', -1, 64)
}

func (r renderer) mat(plate archive.Plate) (template.HTML, error) {
	var boxes template.HTML
	for i, b := range plate.Boxes {
		rect, err := r.render("book/box.html", fields{
			"X": decimal(b.Rect[0]), "Y": decimal(b.Rect[1]), "W": decimal(b.Rect[2]), "H": decimal(b.Rect[3]),
			"CX": decimal(min(97, max(3, b.Rect[0]))), "CY": decimal(min(97, max(3, b.Rect[1]))), "Number": i + 1})
		if err != nil {
			return "", err
		}
		boxes += rect
	}
	return r.render("book/mat.html", fields{"Image": template.URL(plate.Src), "Caption": plate.Caption.EN, "Boxes": boxes})
}

// Keep longer entries together. Plan for the longer of both voices so the
// page count remains verifiable when the selected narration changes.
func entryBreaks(a archive.Archive) []bool {
	var breaks []bool
	used := 3
	for _, p := range a.People {
		if p.Living {
			continue
		}
		size := max(utf8.RuneCountInString(p.Story("chronicle")), utf8.RuneCountInString(p.Story("personal"))) +
			utf8.RuneCountInString(p.Source) + utf8.RuneCountInString(p.Name)
		if p.Quote != nil {
			size += utf8.RuneCountInString(p.Quote.EN)
		}
		units := 1
		if size > 170 {
			units = 2
		}
		if size > 475 || len(breaks) == 0 {
			units = 3
		}
		start := used+units > 3
		breaks = append(breaks, start)
		if start {
			used = 0
		}
		used += units
	}
	return breaks
}

func (r renderer) book(a archive.Archive) (template.HTML, error) {
	edition := "Chronicle"
	if r.voice == "personal" {
		edition = "Personal edition"
	}
	var people []archive.Person
	names := map[string]string{}
	start, end := 10000, 0
	for _, p := range a.People {
		if p.Living {
			continue
		}
		people = append(people, p)
		names[p.ID] = p.Name
		if p.Born > 0 {
			start = min(start, p.Born)
		}
		end = max(end, p.Died)
	}
	period := ""
	if start <= end {
		period = fmt.Sprintf("%d to %d", start, end)
	}
	var portraits []archive.Plate
	for _, plate := range a.Plates {
		if plate.Role == "portrait" && len(portraits) < 2 {
			portraits = append(portraits, plate)
		}
	}
	cover, err := r.cover(a.Title.EN, edition, period, "A family history", portraits)
	if err != nil {
		return "", err
	}
	pages := []template.HTML{cover}
	if len(people) > 0 {
		p := people[0]
		var photo template.HTML
		var caption string
		for _, plate := range a.Plates {
			if plate.Role == "scene" {
				caption = plate.Caption.EN
				photo, err = r.render("book/photo.html", fields{"Image": template.URL(plate.Src), "Caption": caption})
				if err != nil {
					return "", err
				}
				break
			}
		}
		opener, err := r.render("book/opener.html", fields{"Name": p.Name, "Period": date(p.Born) + " to " + date(p.Died), "Scene": photo, "Caption": caption})
		if err != nil {
			return "", err
		}
		pages = append(pages, opener)
	}
	breaks := entryBreaks(a)
	for i, p := range people {
		var parents []string
		for _, id := range p.Parents {
			if name := names[id]; name != "" {
				parents = append(parents, name)
			}
		}
		line := ""
		if len(parents) != 0 {
			line = "Parents: " + strings.Join(parents, " and ")
		}
		tmpl, quote := "book/entry.html", ""
		if p.Quote != nil {
			quote = p.Quote.EN
		}
		var chart template.HTML
		var detail string
		if i == 0 {
			tmpl = "book/person.html"
			for _, plate := range a.Plates {
				if plate.Role == "chart" && utf8.RuneCountInString(p.Story(r.voice)+quote+p.Source+line) <= 600 {
					detail = "Chart detail · " + plate.Caption.EN
					chart, err = r.render("book/photo.html", fields{"Image": template.URL(plate.Src), "Caption": detail})
					if err != nil {
						return "", err
					}
					break
				}
			}
		}
		content, err := r.render(tmpl, fields{
			"ID": p.ID, "Name": p.Name, "Born": date(p.Born), "Died": date(p.Died), "Chart": chart, "Detail": detail,
			"Story": p.Story(r.voice), "Parents": line, "Source": p.Source, "Quote": quote,
		})
		if err != nil {
			return "", err
		}
		if breaks[i] {
			pages = append(pages, content)
		} else {
			pages[len(pages)-1] += content
		}
	}
	for i, chapter := range a.Chapters {
		var photo template.HTML
		var refs []string
		caption := ""
		for _, index := range chapter.Plates {
			refs = append(refs, fmt.Sprintf("Plate %02d", index+1))
			if photo == "" {
				p := a.Plates[index]
				caption = p.Caption.EN
				photo, err = r.render("book/photo.html", fields{"Image": template.URL(p.Src), "Caption": caption})
				if err != nil {
					return "", err
				}
			}
		}
		page, err := r.render("book/chapter.html", fields{"Number": i + 2, "Title": chapter.Title.EN, "Body": chapter.Body.EN,
			"Photo": photo, "Caption": caption, "References": strings.Join(refs, " · ")})
		if err != nil {
			return "", err
		}
		pages = append(pages, page)
	}
	for i, plate := range a.Plates {
		var notes strings.Builder
		var linked []string
		for _, id := range plate.Subjects {
			linked = append(linked, fmt.Sprintf(`<a href="#%s">%s</a>`, id, template.HTMLEscapeString(names[id])))
		}
		for j, box := range plate.Boxes {
			fmt.Fprintf(&notes, "<p><b>%d.</b> %s</p>", j+1, template.HTMLEscapeString(box.Text.EN))
		}
		mat, err := r.mat(plate)
		if err != nil {
			return "", err
		}
		content, err := r.render("book/plate.html", fields{
			"Number": fmt.Sprintf("%02d", i+1), "Mat": mat, "Caption": plate.Caption.EN, "Notes": template.HTML(notes.String()), "Subjects": template.HTML(strings.Join(linked, " · ")),
		})
		if err != nil {
			return "", err
		}
		pages = append(pages, content)
	}
	return r.sheets(a, pages, edition, "en", "book/print.css")
}

func (r renderer) sheets(a archive.Archive, pages []template.HTML, edition, lang string, styles ...string) (template.HTML, error) {
	var sheets strings.Builder
	for i, content := range pages {
		header := a.Title.EN
		if i == 0 {
			header = "Family history"
		}
		sheet, err := r.render("book/sheet.html", fields{
			"Content": content, "Header": header, "Edition": edition, "Number": i + 1,
		})
		if err != nil {
			return "", err
		}
		sheets.WriteString(string(sheet))
	}
	measure, err := r.Read("book/measure.js")
	if err != nil {
		return "", err
	}
	return r.layout("book/book.html", a, fields{
		"Pages": template.HTML(sheets.String()), "Measure": template.JS(measure), "Lang": lang,
	}, styles...)
}

const street = "https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer"

func tile(p archive.Place) string {
	const count = 1 << 13
	phi := max(-85, min(85, p.Lat)) * math.Pi / 180
	x := min(count-1, int((p.Lon+180)/360*count))
	y := int((1 - math.Asinh(math.Tan(phi))/math.Pi) / 2 * count)
	return fmt.Sprintf("%s/tile/13/%d/%d", street, y, x)
}

// Round half away from zero before formatting, including exact binary ties.
func coordinate(value float64) string {
	return strconv.FormatFloat(math.Round(value*1e6)/1e6+0, 'f', 6, 64)
}

func (r renderer) route(places []archive.Place) (template.HTML, error) {
	if len(places) == 0 {
		return "<p>No stops approved for publication.</p>", nil
	}
	cos := max(.01, math.Cos(places[0].Lat*math.Pi/180))
	left, right, top, bottom := 180., -180., 90., -90.
	for _, p := range places {
		left, right = min(left, p.Lon*cos), max(right, p.Lon*cos)
		top, bottom = min(top, -p.Lat), max(bottom, -p.Lat)
	}
	scale := min(610/max(right-left, .00001), 290/max(bottom-top, .00001))
	var markers strings.Builder
	var points []string
	for i, p := range places {
		// Keep the SVG stable across Go and JavaScript math libraries.
		x := coordinate(360 + (p.Lon*cos-(left+right)/2)*scale)
		y := coordinate(190 + (-p.Lat-(top+bottom)/2)*scale)
		points = append(points, x+","+y)
		marker, err := r.render("atlas/point.html", fields{"X": x, "Y": y, "Name": p.Name.EN, "Number": i + 1})
		if err != nil {
			return "", err
		}
		markers.WriteString(string(marker))
	}
	return r.render("atlas/route.html", fields{"Points": strings.Join(points, " "), "Markers": template.HTML(markers.String())})
}

func (r renderer) atlas(a archive.Archive) (doc, audit string, err error) {
	route, err := r.route(a.Places)
	if err != nil {
		return "", "", err
	}
	var stops, projected strings.Builder
	for i, p := range a.Places {
		note := ""
		if p.Note != nil {
			note = p.Note.EN
		}
		values := fields{"Name": p.Name.EN, "Note": note, "Tile": tile(p),
			"Lat": decimal(p.Lat), "Lon": decimal(p.Lon),
			"Number": fmt.Sprintf("%02d", i+1), "Day": max(1, p.Day), "Region": p.Region}
		stop, err := r.render("atlas/stop.html", values)
		if err != nil {
			return "", "", err
		}
		stops.WriteString(string(stop))
		audit, err := r.atlasProjection("atlas/stop.html", values)
		if err != nil {
			return "", "", err
		}
		projected.WriteString(string(audit))
	}
	var photo template.HTML
	for _, plate := range a.Plates {
		if plate.Role == "scene" {
			photo, err = r.render("book/photo.html", fields{"Image": template.URL(plate.Src), "Caption": plate.Caption.EN})
			if err != nil {
				return "", "", err
			}
			break
		}
	}
	values := fields{"Route": route, "Stops": template.HTML(stops.String()), "Street": street, "Photo": photo}
	page, err := r.layout("atlas/atlas.html", a, values, "atlas/atlas.css")
	if err != nil {
		return "", "", err
	}
	if r.templates["audit:atlas/atlas.html"] == nil {
		return string(page), string(page), nil
	}
	values["Stops"] = template.HTML(projected.String())
	projection, err := r.atlasProjection("atlas/atlas.html", values)
	return string(page), string(projection), err
}
