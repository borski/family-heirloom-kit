package publish

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/borski/family-heirloom-kit/internal/browser"
	htmltoken "golang.org/x/net/html"
)

var sheet = regexp.MustCompile(`(?s)<article class="sheet">(.*?)</article>`)
var tags = regexp.MustCompile(`<[^>]*>`)
var heading = regexp.MustCompile(`(?is)<h[12]\b[^>]*>(.*?)</h[12]\s*>`)
var preset = regexp.MustCompile(`(?i)data-checked\s*=`)
var measuredBody = regexp.MustCompile(`<body\b[^>]*\sdata-checked="([0-9]+)"`)
var letterSize = regexp.MustCompile(`(?i)@page\s*\{\s*size\s*:\s*letter\b`)
var pageBreak = regexp.MustCompile(`\.sheet\s*\{\s*break-after\s*:\s*page\b`)

var cssURL = regexp.MustCompile(`(?i)url\s*\(\s*([^)]*)\)`)
var cssSource = regexp.MustCompile(`(?i)@import\b|image(?:-set)?\s*\(`)

func printCSS(text string, approved map[string]bool) bool {
	css := cssComment.ReplaceAllString(decodeCSS(text), "")
	if cssSource.MatchString(css) {
		return false
	}
	for _, match := range cssURL.FindAllStringSubmatch(css, -1) {
		url := strings.Trim(strings.TrimSpace(match[1]), `"'`)
		if !strings.HasPrefix(url, "#") && !approved[url] {
			return false
		}
	}
	return true
}

// Audit the entire document, including images outside the measured sheets.
// The browser must not be able to choose an alternate source at print time.
func auditPrintImages(data []byte, approved map[string]bool) error {
	doc, err := htmltoken.Parse(bytes.NewReader(data))
	if err != nil {
		return err
	}
	invalid := errors.New("external or unapproved print image")
	for node := range doc.Descendants() {
		if node.Type != htmltoken.ElementNode {
			continue
		}
		switch node.Data {
		case "base", "picture", "source", "image", "object", "embed":
			return invalid
		case "style":
			var css strings.Builder
			for child := range node.Descendants() {
				if child.Type == htmltoken.TextNode {
					css.WriteString(child.Data)
				}
			}
			if !printCSS(css.String(), approved) {
				return invalid
			}
		}
		hasSource := false
		for _, attr := range node.Attr {
			switch strings.ToLower(attr.Key) {
			case "srcset", "imagesrcset", "poster", "background":
				return invalid
			case "src":
				if node.Data != "img" || hasSource || !strings.HasPrefix(attr.Val, "data:image/") || !approved[attr.Val] {
					return invalid
				}
				hasSource = true
			case "href", "xlink:href":
				if node.Data != "a" && !strings.HasPrefix(attr.Val, "#") {
					return invalid
				}
			case "style", "fill", "stroke", "filter", "clip-path", "mask", "cursor", "marker-start", "marker-mid", "marker-end":
				if !printCSS(attr.Val, approved) {
					return invalid
				}
			}
		}
		if node.Data == "img" && !hasSource {
			return invalid
		}
	}
	return nil
}

func auditHTML(data []byte, expected int, approved map[string]bool) error {
	if preset.Match(data) {
		return errors.New("book must not contain a preset layout result")
	}
	if err := auditPrintImages(data, approved); err != nil {
		return err
	}
	pages := sheet.FindAllSubmatch(data, -1)
	if len(pages) != expected || !letterSize.Match(data) ||
		!pageBreak.Match(data) || !bytes.Contains(data, []byte("height: 11in")) ||
		!bytes.Contains(data, []byte("width: 8.5in")) || !bytes.Contains(data, []byte("@page { margin: 0 }")) {
		return errors.New("missing US Letter geometry, page or page break")
	}
	length := func(fragment []byte) int {
		return utf8.RuneCountInString(html.UnescapeString(tags.ReplaceAllString(string(fragment), "")))
	}
	for i, p := range pages {
		if length(p[1]) > 1950 {
			return fmt.Errorf("page %d exceeds the print budget", i+1)
		}
		for _, h := range heading.FindAllSubmatch(p[1], -1) {
			if length(h[1]) > 120 {
				return fmt.Errorf("heading on page %d exceeds the print budget", i+1)
			}
		}
	}
	return nil
}

func measured(dom []byte, pages int) bool {
	z := htmltoken.NewTokenizer(bytes.NewReader(dom))
	for {
		switch z.Next() {
		case htmltoken.ErrorToken:
			return false
		case htmltoken.StartTagToken:
			raw := z.Raw()
			if !bytes.HasPrefix(raw, []byte("<body")) {
				continue
			}
			match := measuredBody.FindSubmatch(raw)
			tag := z.Token()
			if tag.Data != "body" {
				continue
			}
			if match == nil || string(match[1]) != strconv.Itoa(pages) {
				return false
			}
			for _, attr := range tag.Attr {
				if attr.Key == "data-checked" {
					return attr.Val == strconv.Itoa(pages)
				}
			}
			return false
		}
	}
}

func chrome(bin, profile string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	flags := []string{"--headless", "--disable-background-networking", "--disable-sync", "--no-first-run",
		"--disable-extensions", "--use-mock-keychain", "--password-store=basic",
		"--host-resolver-rules=MAP * ~NOTFOUND", "--user-data-dir=" + profile}
	out, err := exec.CommandContext(ctx, bin, append(flags, args...)...).Output()
	if err != nil {
		return nil, fmt.Errorf("Chromium print check failed: %w", err)
	}
	return out, nil
}

var pdfPage = regexp.MustCompile(`/Type\s*/Page\b`)
var letter = regexp.MustCompile(`/MediaBox\s*\[\s*0 0 612 792\s*\]`)
var pdfFont = regexp.MustCompile(`/FontFile[23]?\s+\d+ 0 R`)
var fontDescriptor = regexp.MustCompile(`/Type\s*/FontDescriptor\b`)
var type3 = regexp.MustCompile(`/Subtype\s*/Type3\b`)
var privateMetadata = regexp.MustCompile(`(?i)/(?:Author|Subject|Keywords|Metadata|JavaScript|EmbeddedFile)\b|file://`)

// Check the local Chromium PDF profile, not arbitrary third-party PDFs.
func auditPDF(data []byte, pages int, title string) error {
	if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) ||
		len(pdfPage.FindAll(data, -1)) != pages || len(letter.FindAll(data, -1)) != pages {
		return errors.New("unexpected PDF page count or paper size")
	}
	if fonts := len(pdfFont.FindAll(data, -1)); fonts == 0 || fonts != len(fontDescriptor.FindAll(data, -1)) || type3.Match(data) {
		return errors.New("PDF fonts are missing or not embedded")
	}
	// Skia writes ASCII literal strings or UTF-16BE hex strings.
	title = strings.Join(strings.Fields(title), " ")
	escaped := strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`).Replace(title)
	wide := []byte{0xfe, 0xff}
	for _, n := range utf16.Encode([]rune(title)) {
		wide = append(wide, byte(n>>8), byte(n))
	}
	hexTitle := strings.ToUpper(hex.EncodeToString(wide))
	if privateMetadata.Match(data) || (!bytes.Contains(data, []byte("/Title ("+escaped+")")) &&
		!bytes.Contains(data, []byte("/Title <"+hexTitle+">"))) {
		return errors.New("unexpected PDF title or identifying metadata")
	}
	return nil
}

func printBook(stage string, pages int, title string) error {
	bin, err := browser.Path()
	if err != nil {
		return err
	}
	profile, err := os.MkdirTemp("", "heirloom-print-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(profile)
	doc := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(stage, "book.html"))}
	dom, err := chrome(bin, profile, "--window-size=1200,1200", "--virtual-time-budget=1500", "--dump-dom", doc.String()+"#audit")
	if err != nil {
		return err
	}
	if !measured(dom, pages) {
		return errors.New("Chromium detected overflow, an unreadable or sub-150 ppi image, font or missing page")
	}
	target := filepath.Join(stage, "book.pdf")
	if _, err := chrome(bin, profile, "--no-pdf-header-footer", "--print-to-pdf="+target, doc.String()); err != nil {
		return err
	}
	if err := os.Chmod(target, 0600); err != nil {
		return err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	return auditPDF(data, pages, title)
}
