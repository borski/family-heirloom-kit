// Package kit holds the same reviewed files used by the Bun builders.
package kit

import "embed"

// Name the inputs explicitly so private project files can't enter a build.
//
//go:embed themes/base.css themes/classic-folio/tokens.css themes/vilna-press/tokens.css themes/nordic-clay/tokens.css
//go:embed site/index.html site/viewer.js site/viewer.css site/worker/_worker.js
//go:embed book/book.html book/sheet.html book/person.html book/plate.html book/print.css book/measure.js
//go:embed atlas/atlas.html atlas/route.html atlas/point.html atlas/stop.html
//go:embed AGENTS.md README.md llms.txt archive.schema.json mcp.example.json swarm/intake-interview.md swarm/blind-read.md
//go:embed docs/SIGNUP-GUIDE.md docs/MODEL-ROUTING.md docs/ARCHIVE-PLAYBOOK.md
//go:embed docs/screenshots/web-vilna-press.png docs/screenshots/web-nordic-clay.png
//go:embed docs/screenshots/book-spreads.png docs/screenshots/heritage-atlas.png
//go:embed examples/demo-family/archive.json examples/demo-family/inlet.png examples/demo-family/shed.png examples/demo-family/README.md
var Defaults embed.FS
