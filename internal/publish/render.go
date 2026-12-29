package publish

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"strings"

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
		r.templates[name] = t
	}
	var b strings.Builder
	err := t.Execute(&b, data)
	return template.HTML(b.String()), err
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
	return r.layout("site/index.html", a, fields{"Archive": template.JS(data)}, "site/viewer.css")
}

func date(n int) string {
	if n == 0 {
		return "?"
	}
	return fmt.Sprint(n)
}

func (r renderer) book(a archive.Archive) (template.HTML, error) {
	edition := "Chronicle"
	if r.voice == "personal" {
		edition = "Personal edition"
	}
	pages := []template.HTML{template.HTML("<h1>" + template.HTMLEscapeString(a.Title.EN) + "</h1>")}
	names := map[string]string{}
	people := a.Viewer(false).People
	for _, p := range people {
		names[p.ID] = p.Name
	}
	for _, p := range a.People {
		if p.Living {
			continue
		}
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
		content, err := r.render("book/person.html", fields{
			"Name": p.Name, "Born": date(p.Born), "Died": date(p.Died),
			"Story": p.Story(r.voice), "Parents": line, "Source": p.Source,
		})
		if err != nil {
			return "", err
		}
		pages = append(pages, content)
	}
	for _, plate := range a.Plates {
		var notes strings.Builder
		for _, box := range plate.Boxes {
			fmt.Fprintf(&notes, "<p>%s</p>", template.HTMLEscapeString(box.Text.EN))
		}
		content, err := r.render("book/plate.html", fields{
			"Image": template.URL(plate.Src), "Caption": plate.Caption.EN, "Notes": template.HTML(notes.String()),
		})
		if err != nil {
			return "", err
		}
		pages = append(pages, content)
	}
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
		"Pages": template.HTML(sheets.String()), "Measure": template.JS(measure),
	}, "book/print.css")
}

const street = "https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer"

func tile(p archive.Place) string {
	const count = 1 << 13
	phi := max(-85, min(85, p.Lat)) * math.Pi / 180
	x := min(count-1, int((p.Lon+180)/360*count))
	y := int((1 - math.Asinh(math.Tan(phi))/math.Pi) / 2 * count)
	return fmt.Sprintf("%s/tile/13/%d/%d", street, y, x)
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
		x := 360 + (p.Lon*cos-(left+right)/2)*scale
		y := 190 + (-p.Lat-(top+bottom)/2)*scale
		points = append(points, fmt.Sprintf("%g,%g", x, y))
		marker, err := r.render("atlas/point.html", fields{"X": x, "Y": y, "Name": p.Name.EN, "Number": i + 1})
		if err != nil {
			return "", err
		}
		markers.WriteString(string(marker))
	}
	return r.render("atlas/route.html", fields{"Points": strings.Join(points, " "), "Markers": template.HTML(markers.String())})
}

func (r renderer) atlas(a archive.Archive) (template.HTML, error) {
	route, err := r.route(a.Places)
	if err != nil {
		return "", err
	}
	var stops strings.Builder
	for _, p := range a.Places {
		note := ""
		if p.Note != nil {
			note = p.Note.EN
		}
		stop, err := r.render("atlas/stop.html", fields{"Name": p.Name.EN, "Lat": p.Lat, "Lon": p.Lon, "Note": note, "Tile": tile(p)})
		if err != nil {
			return "", err
		}
		stops.WriteString(string(stop))
	}
	return r.layout("atlas/atlas.html", a, fields{"Route": route, "Stops": template.HTML(stops.String()), "Street": street})
}
