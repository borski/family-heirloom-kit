// Package publish runs independent gates before exposing any part of an edition.
package publish

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	kit "github.com/borski/family-heirloom-kit"
	"github.com/borski/family-heirloom-kit/internal/archive"
	"github.com/borski/family-heirloom-kit/internal/assets"
	"github.com/borski/family-heirloom-kit/internal/imagegate"
	"github.com/borski/family-heirloom-kit/internal/safeio"
	"github.com/borski/family-heirloom-kit/internal/wave"
	htmltoken "golang.org/x/net/html"
)

type Options struct {
	Dir, Theme, Voice string
	Strip, Write      bool
}

const binding = ".heirloom-build.json"

var outputs = []string{"index.html", "full.html", "book.html", "book.pdf", binding, "atlas.html", "atlas.js", "family.ged", "viewer.js", "globe.js", "_worker.js"}

func existing(out string) ([]string, error) {
	info, err := os.Lstat(out)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.IsDir() {
		return nil, errors.New("dist must be a dedicated directory, not a link")
	}
	items, err := os.ReadDir(out)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, item := range items {
		if !item.Type().IsRegular() || !slices.Contains(outputs, item.Name()) {
			return nil, errors.New("unexpected file or link in dist")
		}
		names = append(names, item.Name())
	}
	return names, nil
}

func installStripped(name string, original, clean []byte) error {
	digest := sha256.Sum256(original)
	return safeio.Install(name, clean, &digest)
}

func images(a archive.Archive, dir string, verify, strip bool) ([]string, error) {
	src := make([]string, len(a.Plates))
	var issues []error
	for i := range a.Plates {
		name := filepath.Join(dir, a.PlateFile(i))
		b, err := safeio.Read(name)
		if err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", a.PlateFile(i), err))
			continue
		}
		clean, err := imagegate.Strip(b)
		if err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", a.PlateFile(i), err))
			continue
		}
		if verify && !bytes.Equal(b, clean) {
			if !strip {
				issues = append(issues, fmt.Errorf("%s: metadata or trailing bytes, use --strip on approved copies", a.PlateFile(i)))
				continue
			}
			if err := installStripped(name, b, clean); err != nil {
				issues = append(issues, fmt.Errorf("%s: %w", a.PlateFile(i), err))
				continue
			}
		}
		kind := "png"
		if clean[0] == 0xff {
			kind = "jpeg"
		}
		src[i] = "data:image/" + kind + "\x3bbase64," + base64.StdEncoding.EncodeToString(clean)
	}
	return src, errors.Join(issues...)
}

var imageURL = regexp.MustCompile(archive.ImageURLPattern)
var dataURL = regexp.MustCompile(archive.DataURLPattern)
var tagAttribute = regexp.MustCompile(`[\s/]([^\s"'<>/=]+)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s>]*))?`)
var ambiguousEntity = regexp.MustCompile(`&&[a-zA-Z][a-zA-Z0-9]*\x3b`)
var cssEscape = regexp.MustCompile(`\\(?:[0-9a-fA-F]{1,6}(?:\r\n|[\t\r\n\f ])?|\r\n?|[\n\f]|.)`)
var cssToken = regexp.MustCompile(`(?s)/\*.*?\*/|"(?:\\(?:\r\n|.)|[^"\\\n\r\f])*"|'(?:\\(?:\r\n|.)|[^'\\\n\r\f])*'|\\.`)
var cssBlockToken = regexp.MustCompile(cssToken.String() + `|[{}]`)
var hiddenStyle = regexp.MustCompile(`(?i)display\s*:\s*none|visibility\s*:\s*hidden`)
var simpleSelector = regexp.MustCompile(`^[.#]?[-_\p{L}][-\p{L}\p{M}\p{N}_]*$`)
var classSpace = regexp.MustCompile(`[ \t\r\n\f]+`)

func decodeCSS(text string) string {
	return cssEscape.ReplaceAllStringFunc(text, func(escape string) string {
		value := escape[1:]
		if strings.ContainsAny(value[:1], "\r\n\f") {
			return ""
		}
		if n, err := strconv.ParseUint(strings.TrimRight(value, "\t\r\n\f "), 16, 32); err == nil {
			if n == 0 {
				return "\ufffd"
			}
			return string(rune(n))
		}
		return value
	})
}

func checkCSS(a archive.Archive, text string, approved map[string]bool) error {
	compact, err := withoutURLs([]byte(decodeCSS(text)), approved, dataURL)
	if err != nil {
		return err
	}
	if stockStyle([]byte(text)) {
		return nil
	}
	return a.Check(string(compact))
}

// Match reviewed hiding rules individually, including their media context.
// Presentation edits must neither disable projection nor exempt custom CSS.
const (
	printNav    = `nav, .screen`
	printAtlas  = `.map-bar, header img, figure small`
	emptyCameos = `.cameos:empty`
	emptySheet  = `.sheet :is(p, small, blockquote, .citation, .portraits, figcaption):empty`
	coverEdges  = `.sheet:has(> :is(.cover,.opener)) :is(header,footer)`
	noImage     = `.detail:not(:has(img)), .chapter figure:not(:has(img))`
	noNotes     = `.sheet aside:not(:has(p:not(:empty),small:not(:empty)))`
)

var stockHides = map[string]bool{
	printNav: true, printAtlas: true, // Only within @media print.
	emptyCameos: false, emptySheet: false, coverEdges: false, noImage: false, noNotes: false,
	`[data-theme="classic-folio"] .cover::after`: false, // Decoration, not a text subtree.
}

type hiddenSelectors map[string]bool

// Standalone template fragments have no layout stylesheet yet.
func (selectors hiddenSelectors) fragmentDefaults() {
	for rule := range stockHides {
		if selectors[rule] {
			return
		}
	}
	for rule := range stockHides {
		selectors[rule] = true
	}
}

// Read comments and quoted strings as tokens before decoding escapes. A
// literal "/*" in generated content must not swallow a later rule. Keep
// quoted URLs for the print audit, but not strings that look like selectors.
func auditCSS(css string, keepStrings bool) string {
	return decodeCSS(cssToken.ReplaceAllStringFunc(css, func(token string) string {
		if token[0] == '/' {
			return ""
		}
		if keepStrings || token[0] == '\\' {
			return token
		}
		return `""`
	}))
}

// Apart from the reviewed rules, project only simple top-level selectors.
// Tokenize before decoding so braces in strings cannot change the nesting.
func (selectors hiddenSelectors) add(css string) error {
	if !hiddenStyle.MatchString(auditCSS(css, false)) {
		return nil
	}
	invalid := errors.New("unsupported CSS hiding selector")
	start := 0
	var stack []string
	for _, token := range cssBlockToken.FindAllStringIndex(css, -1) {
		i := token[0]
		c := css[i]
		if c != '{' && c != '}' {
			continue
		}
		part := strings.Trim(css[start:i], " \t\r\n\f")
		start = i + 1
		depth := len(stack)
		if hiddenStyle.MatchString(auditCSS(part, false)) {
			if c != '}' || depth == 0 {
				return invalid
			}
			selector := stack[depth-1]
			printOnly, reviewed := stockHides[selector]
			if reviewed && part == "display: none" && (!printOnly && depth == 1 ||
				printOnly && depth == 2 && stack[0] == "@media print") {
				selectors[selector] = true
			} else {
				if depth != 1 {
					return invalid
				}
				for item := range strings.SplitSeq(auditCSS(selector, false), ",") {
					item = strings.Trim(item, " \t\r\n\f")
					if !simpleSelector.MatchString(item) {
						return invalid
					}
					if item[0] != '.' && item[0] != '#' {
						item = strings.ToLower(item)
					}
					selectors[item] = true
				}
			}
		}
		if c == '{' {
			stack = append(stack, part)
		} else {
			if depth == 0 {
				return invalid
			}
			stack = stack[:depth-1]
		}
	}
	if len(stack) != 0 || hiddenStyle.MatchString(auditCSS(css[start:], false)) {
		return invalid
	}
	return nil
}

func hasClass(node *htmltoken.Node, name string) bool {
	for _, attr := range node.Attr {
		if attr.Key == "class" && slices.Contains(classSpace.Split(attr.Val, -1), name) {
			return true
		}
	}
	return false
}

func cssEmpty(node *htmltoken.Node) bool {
	for child := range node.ChildNodes() {
		if child.Type == htmltoken.ElementNode || child.Type == htmltoken.TextNode && child.Data != "" {
			return false
		}
	}
	return true
}

func (selectors hiddenSelectors) stock(node *htmltoken.Node) (hidden, screenOnly bool) {
	name := node.Data
	screenOnly = selectors[printNav] && (name == "nav" || hasClass(node, "screen")) ||
		selectors[printAtlas] && hasClass(node, "map-bar")
	needsImage := selectors[noImage] && hasClass(node, "detail")
	inSheet := false
	for parent := range node.Ancestors() {
		if selectors[printAtlas] && (name == "small" && parent.Data == "figure" || name == "img" && parent.Data == "header") {
			screenOnly = true
		}
		if selectors[noImage] && name == "figure" && hasClass(parent, "chapter") {
			needsImage = true
		}
		if !hasClass(parent, "sheet") {
			continue
		}
		inSheet = true
		if selectors[coverEdges] && (name == "header" || name == "footer") {
			for child := range parent.ChildNodes() {
				if hasClass(child, "cover") || hasClass(child, "opener") {
					return true, screenOnly
				}
			}
		}
	}
	if selectors[emptyCameos] && hasClass(node, "cameos") || inSheet && selectors[emptySheet] &&
		(name == "p" || name == "small" || name == "blockquote" || name == "figcaption" || hasClass(node, "citation") || hasClass(node, "portraits")) {
		if cssEmpty(node) {
			return true, screenOnly
		}
	}
	needsNotes := selectors[noNotes] && inSheet && name == "aside"
	if needsImage || needsNotes {
		for child := range node.Descendants() {
			if child.Type != htmltoken.ElementNode {
				continue
			}
			if child.Data == "img" {
				needsImage = false
			}
			if (child.Data == "p" || child.Data == "small") && !cssEmpty(child) {
				needsNotes = false
			}
		}
	}
	return needsImage || needsNotes, screenOnly
}

// Only the exact stripped plate bytes are exempt from text checks. Inspect
// every URL, including CSS, alternate attributes and entity-encoded prefixes.
func withoutPixels(data []byte, approved map[string]bool) ([]byte, error) {
	return withoutURLs(data, approved, imageURL)
}

func withoutURLs(data []byte, approved map[string]bool, scheme *regexp.Regexp) ([]byte, error) {
	var compact bytes.Buffer
	invalid := errors.New("unapproved inline image")
	for {
		match := scheme.FindIndex(data)
		if match == nil {
			compact.Write(data)
			return compact.Bytes(), nil
		}
		compact.Write(data[:match[0]])
		data = data[match[0]:]
		end := bytes.IndexAny(data, `"'<>`+"`)")
		if end < 0 {
			end = len(data)
		}
		raw := data[:end]
		if scheme == imageURL {
			raw = bytes.ReplaceAll(raw, []byte("&#43\x3b"), []byte("+"))
		}
		if !approved[string(raw)] {
			return nil, invalid
		}
		compact.Write(data[:bytes.IndexByte(data[:end], ',')+1])
		data = data[end:]
	}
}

// Only the stock mount immediately before the verified viewer island has
// a structural "page" ID. Don't exempt arbitrary ID or title attributes.
const viewerMount = `<body><div id="page"><a href="book.html">Read the book without JavaScript</a></div>
<script type="application/json" id="archive">`

func viewerIsland(data []byte) (payload, rest []byte, err error) {
	invalid := errors.New("expected one complete viewer JSON island")
	z := htmltoken.NewTokenizer(bytes.NewReader(data))
	var start, end, offset int
	for {
		kind := z.Next()
		before := offset
		offset += len(z.Raw())
		switch kind {
		case htmltoken.ErrorToken:
			if z.Err() != io.EOF || start == 0 || end == 0 {
				return nil, nil, invalid
			}
			// Preserve both script tags, including every attribute, for the leak scan.
			prefix := data[:start]
			if bytes.HasSuffix(prefix, []byte(viewerMount)) {
				prefix = bytes.Join([][]byte{prefix[:start-len(viewerMount)],
					[]byte(strings.Replace(viewerMount, ` id="page"`, "", 1))}, nil)
			}
			return bytes.TrimSpace(data[start:end]), bytes.Join([][]byte{prefix, data[end:]}, nil), nil
		case htmltoken.StartTagToken, htmltoken.SelfClosingTagToken:
			if kind == htmltoken.SelfClosingTagToken {
				z.NextIsNotRawText()
			}
			// The HTML tokenizer drops duplicate keys. Count them on the
			// original opening tag before accepting its parsed attributes.
			var ids, types int
			for _, attr := range tagAttribute.FindAllSubmatch(data[before:offset], -1) {
				switch strings.ToLower(string(attr[1])) {
				case "id":
					ids++
				case "type":
					types++
				}
			}
			if ids > 1 {
				return nil, nil, invalid
			}
			t := z.Token()
			var found, jsonType, external bool
			for _, attr := range t.Attr {
				switch attr.Key {
				case "id":
					found = found || attr.Val == "archive"
				case "type":
					jsonType = strings.EqualFold(attr.Val, "application/json")
				case "src":
					external = true
				}
			}
			if found {
				if start != 0 || kind != htmltoken.StartTagToken || t.Data != "script" || ids != 1 || types != 1 || !jsonType || external {
					return nil, nil, invalid
				}
				start = offset
			}
		case htmltoken.EndTagToken:
			if start != 0 && end == 0 && z.Token().Data == "script" {
				end = before
			}
		}
	}
}

type textProjection struct {
	strings.Builder
	boundary bool
}

func (p *textProjection) add(text string) {
	if p.boundary && p.Len() > 0 {
		p.WriteByte('\n')
	}
	p.boundary = false
	p.WriteString(text)
}

// Inspect complete, screen and print text. Omitted subtrees don't interrupt
// adjacent rendered text, even when the hidden element is a block.
func checkMarkup(a archive.Archive, data []byte, approved map[string]bool) error {
	// The tree builder understands foreign content. A bare tokenizer treats
	// an SVG script or title as HTML raw text and can miss later text nodes.
	doc, err := htmltoken.Parse(bytes.NewReader(data))
	if err != nil {
		return err
	}
	// Stylesheets apply to preceding elements too.
	selectors := hiddenSelectors{}
	for node := range doc.Descendants() {
		if node.Type != htmltoken.ElementNode || node.Data != "style" {
			continue
		}
		var css strings.Builder
		for child := range node.Descendants() {
			if child.Type == htmltoken.TextNode {
				css.WriteString(child.Data)
			}
		}
		if err := checkCSS(a, css.String(), approved); err != nil {
			return err
		}
		if err := selectors.add(css.String()); err != nil {
			return err
		}
	}
	selectors.fragmentDefaults()
	var all, visible, printed textProjection
	var visit func(*htmltoken.Node, bool, bool) error
	visit = func(node *htmltoken.Node, hidden, screenOnly bool) error {
		block := false
		switch node.Type {
		case htmltoken.TextNode:
			if node.Parent.Data == "script" || node.Parent.Data == "style" {
				return nil
			}
			all.add(node.Data)
			if !hidden {
				visible.add(node.Data)
				if !screenOnly {
					printed.add(node.Data)
				}
			}
		case htmltoken.ElementNode:
			switch node.Data {
			case "script", "style", "template":
				// These don't interrupt adjacent rendered text either.
				block, hidden = true, true
			case "a", "abbr", "b", "bdi", "bdo", "button", "cite", "code", "data", "del", "dfn", "em", "i", "ins",
				"kbd", "label", "mark", "meter", "output", "progress", "q", "rp", "rt", "ruby", "s", "samp",
				"small", "span", "strong", "sub", "sup", "time", "u", "var", "wbr", "tspan":
			default:
				block = true
			}
			stockHidden, printHidden := selectors.stock(node)
			hidden = hidden || stockHidden || selectors[strings.ToLower(node.Data)]
			screenOnly = screenOnly || printHidden
			for _, attr := range node.Attr {
				value, err := withoutPixels([]byte(attr.Val), approved)
				if err != nil {
					return err
				}
				if err := a.Check(string(value)); err != nil {
					return err
				}
				switch strings.ToLower(attr.Key) {
				case "id":
					hidden = hidden || selectors["#"+attr.Val]
				case "class":
					for _, class := range classSpace.Split(attr.Val, -1) {
						hidden = hidden || selectors["."+class]
					}
				case "hidden":
					hidden = true
				case "type":
					if node.Data == "input" && strings.EqualFold(strings.TrimSpace(attr.Val), "hidden") {
						block, hidden = false, true
					}
				case "srcdoc":
					return errors.New("srcdoc is not allowed")
				case "style", "fill", "stroke", "filter", "clip-path", "mask", "cursor", "marker-start", "marker-mid", "marker-end":
					if err := checkCSS(a, attr.Val, approved); err != nil {
						return err
					}
					if attr.Key == "style" && hiddenStyle.MatchString(auditCSS(attr.Val, false)) {
						hidden = true
					}
				case "src", "href", "xlink:href", "srcset", "poster", "background", "data", "action", "formaction",
					"imagesrcset", "cite", "ping", "longdesc", "manifest", "usemap", "codebase", "archive", "classid":
					if dataURL.MatchString(attr.Val) && !approved[attr.Val] {
						return errors.New("unapproved inline image")
					}
				}
			}
		}
		boundary := func() {
			if block {
				all.boundary = true
				if !hidden {
					visible.boundary = true
					if !screenOnly {
						printed.boundary = true
					}
				}
			}
		}
		boundary()
		for child := range node.ChildNodes() {
			if err := visit(child, hidden, screenOnly); err != nil {
				return err
			}
		}
		boundary()
		return nil
	}
	if err := visit(doc, false, false); err != nil {
		return err
	}
	// Include comments, script literals and attribute values discarded by
	// the tree builder. Element and attribute names aren't private text.
	// Don't expand HTML entities in JS or CSS.
	z := htmltoken.NewTokenizer(bytes.NewReader(data))
	var markup, raw strings.Builder
	var rawText string
	for {
		kind := z.Next()
		if kind == htmltoken.ErrorToken {
			if z.Err() != io.EOF {
				return z.Err()
			}
			break
		}
		token := z.Raw()
		if kind == htmltoken.TextToken && rawText != "" {
			if rawText != "style" || !stockStyle(token) {
				raw.Write(token)
			}
			continue
		}
		raw.WriteByte('"')
		markup.WriteByte('"')
		switch kind {
		case htmltoken.StartTagToken, htmltoken.SelfClosingTagToken:
			for _, attr := range tagAttribute.FindAllSubmatch(token, -1) {
				raw.Write(attr[2])
				raw.WriteByte('"')
				markup.Write(attr[2])
				markup.WriteByte('"')
			}
			if kind == htmltoken.SelfClosingTagToken {
				z.NextIsNotRawText()
				continue
			}
			tag := z.Token()
			if tag.Data == "script" || tag.Data == "style" {
				rawText = tag.Data
			}
		case htmltoken.EndTagToken:
			rawText = ""
		case htmltoken.TextToken, htmltoken.CommentToken:
			raw.Write(token)
			markup.Write(token)
		}
	}
	compact, err := withoutPixels([]byte(raw.String()), approved)
	if err != nil {
		return err
	}
	if err := a.Check(string(compact)); err != nil {
		return err
	}
	if ambiguousEntity.MatchString(markup.String()) {
		return errors.New("ambiguous HTML entity")
	}
	decoded, err := withoutPixels([]byte(html.UnescapeString(markup.String())), approved)
	if err != nil {
		return err
	}
	if err := a.Check(string(decoded)); err != nil {
		return err
	}
	if err := a.Check(all.String()); err != nil {
		return err
	}
	if err := a.Check(visible.String()); err != nil {
		return err
	}
	return a.Check(printed.String())
}

func checkText(a archive.Archive, name string, data []byte) error {
	if name == "family.ged" {
		return a.ValidateGEDCOM(data)
	}
	if name == "index.html" || name == "full.html" {
		payload, rest, err := viewerIsland(data)
		if err != nil {
			return err
		}
		if err := a.CheckJSON(payload, name == "full.html"); err != nil {
			return err
		}
		data = rest
	}
	if strings.HasSuffix(name, ".html") {
		approved := a.ApprovedImages()
		if err := checkMarkup(a, data, approved); err != nil {
			return err
		}
		if name == "book.html" || name == "dossier.html" {
			pages := 4
			if name == "book.html" {
				pages = pageCount(a)
			}
			return auditHTML(data, pages, approved)
		}
		return nil
	}
	return a.Check(string(data))
}

var scripts = map[string][]string{
	"globe.js":   {"site/vendor/three.LICENSE", "site/vendor/three.min.js", "site/vendor/land.js", "site/globe.js"},
	"viewer.js":  {"site/intake.js", "site/viewer.js"},
	"atlas.js":   {"site/vendor/land.js", "atlas/atlas.js"},
	"_worker.js": {"site/worker/_worker.js"},
}

var vendorDigests = func() map[string]string {
	data, err := kit.Defaults.ReadFile("lib/vendor.json")
	if err != nil {
		panic(err)
	}
	var digests map[string]string
	if err := json.Unmarshal(data, &digests); err != nil {
		panic(err)
	}
	return digests
}()

// These are the exact concatenated styles in the stock layouts. Selectors
// and declarations include words like "li" and "max-width".
func stockStyle(data []byte) bool {
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	for key, digest := range vendorDigests {
		if strings.HasPrefix(key, "style:") && digest == hash {
			return true
		}
	}
	return false
}

func (r renderer) bundle(a archive.Archive, name string) ([]byte, error) {
	var js bytes.Buffer
	for _, source := range scripts[name] {
		data, err := r.Read(source)
		if err != nil {
			return nil, err
		}
		// Compare with reviewed bytes, not the editable checkout or override.
		if fmt.Sprintf("%x", sha256.Sum256(data)) != vendorDigests[source] {
			if strings.HasPrefix(source, "site/vendor/") {
				return nil, fmt.Errorf("unexpected vendor digest for %s", source)
			}
			if err := a.Check(string(data)); err != nil {
				return nil, err
			}
		}
		if strings.HasSuffix(source, ".LICENSE") {
			fmt.Fprintf(&js, "/*\n%s*/\n", data)
		} else {
			js.Write(data)
			if name != "_worker.js" {
				js.WriteByte('\n')
			}
		}
	}
	return js.Bytes(), nil
}

func freshPDF(input, out string) error {
	pdf, err := os.Stat(filepath.Join(out, "book.pdf"))
	if err != nil {
		return err
	}
	for _, path := range []string{filepath.Join(input, "archive.json"), filepath.Join(out, "book.html")} {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if pdf.ModTime().Before(info.ModTime()) {
			return fmt.Errorf("book.pdf is older than %s, rebuild the book", filepath.Base(path))
		}
	}
	return nil
}

// Bind the actual source bytes used for this build, not a later reread of
// archive.json. Both builders write the same compact, filename-keyed JSON.
func (r renderer) bookDigests(source []byte, dir string, pdf bool) ([]byte, error) {
	hashes := map[string]string{"archive.json": fmt.Sprintf("%x", sha256.Sum256(source)), "theme": r.theme, "voice": r.voice}
	for _, name := range []string{"book.html", "book.pdf"} {
		if name == "book.pdf" && !pdf {
			continue
		}
		data, err := safeio.Read(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		hashes[name] = fmt.Sprintf("%x", sha256.Sum256(data))
	}
	data, err := json.Marshal(hashes)
	return append(data, '\n'), err
}

func (r *renderer) verifyBinding(source []byte, out string, files []string) error {
	pdf := slices.Contains(files, "book.pdf")
	if !pdf && !slices.Contains(files, "book.html") && !slices.Contains(files, binding) {
		return nil
	}
	invalid := errors.New("book.html, book.pdf or archive.json does not match .heirloom-build.json, rebuild the book")
	got, err := safeio.Read(filepath.Join(out, binding))
	var fields map[string]string
	if err != nil || json.Unmarshal(got, &fields) != nil || !slices.Contains(themes, fields["theme"]) || archive.CheckVoice(fields["voice"]) != nil {
		return invalid
	}
	r.theme, r.voice = fields["theme"], fields["voice"]
	want, err := r.bookDigests(source, out, pdf)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return invalid
	}
	return nil
}

func pageTheme(data []byte, fallback string) string {
	z := htmltoken.NewTokenizer(bytes.NewReader(data))
	for {
		switch z.Next() {
		case htmltoken.ErrorToken:
			return fallback
		case htmltoken.StartTagToken:
			tag := z.Token()
			if tag.Data == "html" {
				for _, attr := range tag.Attr {
					if attr.Key == "data-theme" {
						return attr.Val
					}
				}
			}
			return fallback
		}
	}
}

// Verify the exact reviewed edition, including images and all text outside
// the JSON island. The viewer, atlas and book can use different themes.
func (r renderer) verifyEdition(a archive.Archive, out string, files []string) error {
	for _, name := range files {
		if name == "family.ged" || name == "book.pdf" || name == binding {
			continue
		}
		got, err := safeio.Read(filepath.Join(out, name))
		if err != nil {
			return err
		}
		var want []byte
		if strings.HasSuffix(name, ".js") {
			want, err = r.bundle(a, name)
		} else {
			page := r
			if name != "book.html" {
				page.theme = pageTheme(got, r.theme)
				if !slices.Contains(themes, page.theme) {
					return fmt.Errorf("%s: unknown theme", name)
				}
			}
			switch name {
			case "index.html", "full.html":
				var doc template.HTML
				doc, err = page.viewer(a, name == "full.html")
				want = []byte(doc)
			case "atlas.html":
				doc, audit, err := page.atlas(a)
				if err != nil {
					return err
				}
				if err := checkText(a, name, []byte(audit)); err != nil {
					return err
				}
				want = []byte(doc)
			case "book.html":
				if err := a.Prose(r.voice); err != nil {
					return err
				}
				var doc template.HTML
				doc, err = r.book(a)
				want = []byte(doc)
			}
		}
		if err != nil {
			return err
		}
		if !bytes.Equal(got, want) {
			return fmt.Errorf("%s differs from the approved edition, rebuild before publication", name)
		}
	}
	return nil
}

func pageCount(a archive.Archive) int {
	breaks := entryBreaks(a)
	count := 1 + len(a.Plates) + len(a.Chapters)
	if len(breaks) > 0 {
		count++
	}
	for _, start := range breaks {
		if start {
			count++
		}
	}
	return count
}

func (o Options) gates(r renderer, a archive.Archive, input, out, cmd string, files []string) (archive.Archive, []byte, error) {
	verify := cmd == "verify"
	var src []string
	var ged []byte
	checks := []struct {
		name string
		run  func() error
	}{
		{"redact", a.Verify},
		{"exif", func() error {
			var err error
			src, err = images(a, input, verify, o.Strip)
			return err
		}},
		{"prose", func() error {
			if err := a.Prose(o.Voice); err != nil {
				return err
			}
			if cmd == "build" && o.Voice != "chronicle" {
				return a.Prose("chronicle")
			}
			return nil
		}},
		{"gedcom", func() error {
			if verify && slices.Contains(files, "family.ged") {
				data, err := safeio.Read(filepath.Join(out, "family.ged"))
				if err != nil {
					return err
				}
				return a.ValidateGEDCOM(data)
			}
			if cmd != "build" {
				return nil
			}
			var err error
			ged, err = a.GEDCOM()
			return err
		}},
		{"wave", func() error { return wave.Verify(filepath.Join(o.Dir, "case"), o.Write) }},
	}
	var wg sync.WaitGroup
	errs := make([]error, len(checks))
	for i, check := range checks {
		wg.Go(func() {
			if err := check.run(); err != nil {
				errs[i] = fmt.Errorf("%s: %w", check.name, err)
			}
		})
	}
	wg.Wait()
	for i := range a.Plates {
		a.Plates[i].Src = src[i]
	}
	// The disk scan depends on the current plate allowlist from the image gate.
	if verify {
		for _, name := range files {
			if !strings.HasSuffix(name, ".html") && name != "book.pdf" {
				continue
			}
			// An atlas projection is valid only for the exact rendered edition.
			if name == "atlas.html" {
				if err := r.verifyEdition(a, out, []string{name}); err != nil {
					errs = append(errs, fmt.Errorf("redact: %s: %w", name, err))
				}
				continue
			}
			data, err := safeio.Read(filepath.Join(out, name))
			if err == nil && name == "book.pdf" {
				if err = freshPDF(input, out); err == nil {
					err = auditPDF(data, pageCount(a), a.Title.EN)
				}
			} else if err == nil {
				err = checkText(a, name, data)
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("redact: %s: %w", name, err))
			}
		}
	}
	return a, ged, errors.Join(errs...)
}

func Run(cmd string, o Options) error {
	if !slices.Contains(themes, o.Theme) {
		return errors.New("unknown theme")
	}
	if err := archive.CheckVoice(o.Voice); err != nil {
		return err
	}
	dir, err := filepath.Abs(o.Dir)
	if err != nil {
		return err
	}
	lock, err := safeio.Lock(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	input := dir
	data, err := safeio.Read(filepath.Join(input, "archive.json"))
	if errors.Is(err, fs.ErrNotExist) {
		// Allow the checkout's reviewed demo without ever substituting it
		// for a missing input in an initialized family project.
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			input = filepath.Join(dir, "examples", "demo-family")
			data, err = safeio.Read(filepath.Join(input, "archive.json"))
		}
	}
	if err != nil {
		return fmt.Errorf("open archive.json (start with heirloom init): %w", err)
	}
	a, err := archive.Read(data)
	if err != nil {
		return err
	}
	out := filepath.Join(dir, "dist")
	files, err := existing(out)
	if err != nil {
		return err
	}
	l, err := assets.Open(dir)
	if err != nil {
		return err
	}
	defer l.Close()
	r := renderer{Loader: l, theme: o.Theme, voice: o.Voice, templates: map[string]*template.Template{}}
	a, ged, err := o.gates(r, a, input, out, cmd, files)
	if err != nil {
		return err
	}
	if cmd == "verify" {
		if err := r.verifyBinding(data, out, files); err != nil {
			return err
		}
		return r.verifyEdition(a, out, slices.DeleteFunc(files, func(name string) bool { return name == "atlas.html" }))
	}
	stage, err := os.MkdirTemp(dir, ".checks-build-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	write := func(name string, data []byte) error {
		if err := checkText(a, name, data); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return os.WriteFile(filepath.Join(stage, name), data, 0600)
	}
	bundle := func(name string) error {
		js, err := r.bundle(a, name)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(stage, name), js, 0600)
	}
	if cmd == "build" {
		for _, name := range []string{"globe.js", "viewer.js", "_worker.js"} {
			if err := bundle(name); err != nil {
				return err
			}
		}
		for _, name := range []string{"index.html", "full.html"} {
			view, err := r.viewer(a, name == "full.html")
			if err != nil {
				return err
			}
			if err := write(name, []byte(view)); err != nil {
				return err
			}
		}
		if err := write("family.ged", ged); err != nil {
			return err
		}
	}
	if cmd == "build" || cmd == "atlas" {
		if err := bundle("atlas.js"); err != nil {
			return err
		}
		atlas, audit, err := r.atlas(a)
		if err != nil {
			return err
		}
		if err := checkText(a, "atlas.html", []byte(audit)); err != nil {
			return fmt.Errorf("atlas.html: %w", err)
		}
		if err := os.WriteFile(filepath.Join(stage, "atlas.html"), []byte(atlas), 0600); err != nil {
			return err
		}
	}
	if cmd == "build" || cmd == "book" {
		book, err := r.book(a)
		if err != nil {
			return err
		}
		if err := write("book.html", []byte(book)); err != nil {
			return err
		}
		if cmd == "book" {
			if err := printBook(stage, pageCount(a), a.Title.EN); err != nil {
				return err
			}
		}
		digests, err := r.bookDigests(data, stage, cmd == "book")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(stage, binding), digests, 0600); err != nil {
			return err
		}
	}
	return installBuild(cmd, stage, out)
}

func installBuild(cmd, stage, out string) error {
	built, err := existing(stage)
	if err != nil {
		return err
	}
	live, err := existing(out)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0700); err != nil {
		return err
	}
	if err := os.Chmod(out, 0700); err != nil {
		return err
	}
	return installFiles(stage, out, built, live, cmd == "build")
}

// Keep originals outside the disposable stage. If recovery itself fails,
// preserve the remaining backups and report every failure to the caller.
func installFiles(stage, out string, built, live []string, dropPDF bool) error {
	backup, err := os.MkdirTemp(filepath.Dir(out), ".checks-rollback-*")
	if err != nil {
		return err
	}
	var changed []string
	rollback := func(cause error) error {
		var recovery error
		for _, name := range slices.Backward(changed) {
			target := filepath.Join(out, name)
			if slices.Contains(live, name) {
				recovery = errors.Join(recovery, os.Rename(filepath.Join(backup, name), target))
			} else {
				recovery = errors.Join(recovery, os.Remove(target))
			}
		}
		if recovery == nil {
			recovery = os.RemoveAll(backup)
		}
		return errors.Join(cause, recovery)
	}
	if dropPDF && slices.Contains(live, "book.pdf") && !slices.Contains(built, "book.pdf") {
		// Removing the stale PDF is part of the same transaction.
		if err := os.Rename(filepath.Join(out, "book.pdf"), filepath.Join(backup, "book.pdf")); err != nil {
			return rollback(err)
		}
		changed = append(changed, "book.pdf")
	}
	for _, name := range built {
		target := filepath.Join(out, name)
		replace := slices.Contains(live, name)
		if replace {
			if err := os.Rename(target, filepath.Join(backup, name)); err != nil {
				return rollback(err)
			}
			changed = append(changed, name)
		}
		if err := os.Rename(filepath.Join(stage, name), target); err != nil {
			return rollback(err)
		}
		if !replace {
			changed = append(changed, name)
		}
	}
	return os.RemoveAll(backup)
}
