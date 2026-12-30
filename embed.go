// Package kit holds the same reviewed files used by the Bun builders.
package kit

import "embed"

// Name the inputs explicitly so private project files can't enter a build.
//
//go:embed themes/base.css themes/classic-folio/tokens.css themes/vilna-press/tokens.css themes/nordic-clay/tokens.css
//go:embed site/index.html site/viewer.js site/viewer.css site/intake.js site/worker/_worker.js
//go:embed site/globe.js site/vendor/land.js site/vendor/three.min.js site/vendor/three.LICENSE
//go:embed lib/vendor.json
//go:embed book/book.html book/sheet.html book/person.html book/plate.html book/print.css book/measure.js
//go:embed book/cover.html book/opener.html book/entry.html book/photo.html book/mat.html book/box.html book/chapter.html
//go:embed dossier/life.html dossier/locator.html dossier/sources.html dossier/print.css
//go:embed examples/demo-dossier/dossier.json examples/demo-dossier/README.md
//go:embed atlas/atlas.html atlas/route.html atlas/point.html atlas/stop.html
//go:embed atlas/atlas.css atlas/atlas.js
//go:embed project/AGENTS.md project/README.md project/llms.txt archive.schema.json mcp.example.json swarm/intake-interview.md swarm/blind-read.md
//go:embed docs/WALKTHROUGH.md docs/SIGNUP-GUIDE.md docs/MODEL-ROUTING.md docs/ARCHIVE-PLAYBOOK.md
//go:embed docs/screenshots/web-vilna-press.png docs/screenshots/web-nordic-clay.png
//go:embed docs/screenshots/book-spreads.png docs/screenshots/heritage-atlas.png
//go:embed docs/screenshots/dossier-spread.png docs/screenshots/github-pages.png
//go:embed examples/demo-family/archive.json examples/demo-family/ATTRIBUTION.md examples/demo-family/README.md
//go:embed examples/demo-family/portrait-a.jpg examples/demo-family/portrait-b.jpg examples/demo-family/baggage.jpg
//go:embed examples/demo-family/manifest.png examples/demo-family/harbor.jpg examples/demo-family/mulberry.jpg
var Defaults embed.FS
