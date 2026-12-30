# Family Heirloom Kit

[![Live Demo](https://img.shields.io/badge/Live-Demo-b48c46)](https://borski.github.io/family-heirloom-kit/) [![CI](https://github.com/borski/family-heirloom-kit/actions/workflows/ci.yml/badge.svg)](https://github.com/borski/family-heirloom-kit/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/borski/family-heirloom-kit)](https://github.com/borski/family-heirloom-kit/releases) [![Go Version](https://img.shields.io/github/go-mod/go-version/borski/family-heirloom-kit)](go.mod) [![llms.txt](https://img.shields.io/badge/agent-llms.txt-b48c46)](llms.txt) [![License: MIT](https://img.shields.io/github/license/borski/family-heirloom-kit)](LICENSE)

Turn a family story into a site you can open offline, a book you can print
and a map you can take on the road. You don't need an AI account or API keys.

## Start in 2 Minutes

On macOS or Linux with Go 1.26, run:

```sh
CGO_ENABLED=0 go install -trimpath github.com/borski/family-heirloom-kit/cmd/heirloom@latest
```

Paste this into Claude Code, Codex CLI, OpenCode or Antigravity:

> If `~/my-family` doesn't exist, run `heirloom init ~/my-family`. Open that
> folder and read `llms.txt` and `AGENTS.md`. Interview me one question at a
> time about one deceased relative. Ask what stays private first. Help me
> choose one record to look for. Don't upload, publish or contact anyone.

To work without an agent, [try the fictional family](#try-it-outside-the-checkout).
Keep private names and records out of hosted AI chats.

[Full Walkthrough (with model keys & archive setup)](docs/WALKTHROUGH.md)

Keep the research system you already use. Start with `autoresearch-genealogy`,
`ex-ussr-kinship-research`, `sliday/genealogy-research` or a GEDCOM and a folder
of photos. Your agents can share the same files and task board.

[Install the kit](#install-one-binary) · [Try the demo](#try-it-outside-the-checkout) · [One person](#remember-one-person) · [Find records](docs/ARCHIVE-PLAYBOOK.md) · [Assign research](docs/MODEL-ROUTING.md)

## Meet the fictional demo family

![Vilna Press chronicle with brass globe and historical portraits](docs/screenshots/web-vilna-press.png)

*Choose a stop or turn the globe. The route crosses the Atlantic.*

![Nordic Clay scan reader with a marked passenger manifest](docs/screenshots/web-nordic-clay.png)

*Read the handwritten ship name, then switch to Spanish. The images are period illustrations, not evidence about this household.*

![Two US Letter editions with photographic covers, a chapter and marked records](docs/screenshots/book-spreads.png)

*The same family in print. Vilna Press above, Nordic Clay below.*

![Offline atlas with the Atlantic crossing, numbered stops and field notes](docs/screenshots/heritage-atlas.png)

*Filter the itinerary by day or region. Driving days on opposite coasts are separate visits.*

![The GitHub Pages showcase with a live binding selector](docs/screenshots/github-pages.png)

The [showcase source](docs-site/) is separate from private editions. Its Pages
target is `https://borski.github.io/family-heirloom-kit/`. `go run ./cmd/showcase`
builds a fresh `.checks-showcase/` from embedded demo inputs only. Move a prior
preview aside before rebuilding. The Pages workflow is manually triggered.
It never uploads a project's `dist/`, GEDCOM, fuller tree, Worker or intake form.

## Install one binary

With Go 1.26 (or `mise`), install directly from GitHub in one command:

```sh
# Go directly
CGO_ENABLED=0 go install -trimpath github.com/borski/family-heirloom-kit/cmd/heirloom@latest

# Or with mise
mise use -g go:github.com/borski/family-heirloom-kit/cmd/heirloom
```

Or build from a local checkout (`make build` runs the same command):

```sh
CGO_ENABLED=0 go build -trimpath ./cmd/heirloom
mkdir -p "$HOME/.local/bin"
cp heirloom "$HOME/.local/bin/"
export PATH="$HOME/.local/bin:$PATH"
```

Copy just `heirloom` to another machine
with the same operating system and architecture. It includes SQLite, the
templates, the agent guides and the example family. PDF printing and optional
interactive sign-in need a local copy of Chrome or Chromium.

Project commands require Unix advisory locking. Both builders support macOS
and Linux. The Go CLI builds for `amd64` and `arm64` on macOS, Linux,
FreeBSD and OpenBSD. On illumos and NetBSD, use `amd64`. Commands that
need the project lock stop on unsupported systems, including Windows.

## Try it outside the checkout

```sh
heirloom init ../family
cd ../family
heirloom build
heirloom verify
heirloom book
heirloom atlas
```

Open `dist/index.html`. The fictional demo has
12 deceased relatives, two living people and [six historical illustrations](examples/demo-family/ATTRIBUTION.md).
Pick an ancestor in the fan chart. The relationship ladder follows the shortest
public path to a second relative. Tap the frames on a scan to read notes.
The lifespan horizon puts everyone on one time scale.

`index.html` omits living people and their links. `full.html` keeps the links
under anonymous `Living` records. Neither edition contains the original tree.
`build` also writes `viewer.js`, `globe.js`, `book.html`, `atlas.html`, `atlas.js`, `family.ged` and
the Pages `_worker.js`. The site switches between English and Spanish with
an English fallback. The book and atlas use English. `book` adds `book.pdf`.
Rebuilding the site removes an old PDF. Print last. Keep the scripts next to
the HTML files. The globe uses bundled Three.js and Natural Earth land outlines
without a network request. A flat map takes over without WebGL. The language
switch appears only if reviewed Spanish text is present.

Keep `dist/.heirloom-build.json` private. Both builders record SHA-256 hashes
of `archive.json`, `book.html` and any printed `book.pdf` there. Run
`heirloom verify` after printing. If a hash is missing or different, review
the inputs and rebuild. The hashes detect changes, not who made them.

## Remember one person

![Four pages of a fictional memorial from portrait to request letter](docs/screenshots/dossier-spread.png)

```sh
heirloom dossier init ../memorial
cd ../memorial
heirloom dossier build --theme=vilna-press --lang=en
heirloom dossier build --theme=nordic-clay --lang=es
```

The [single-person example](examples/demo-dossier/) uses one deceased person,
an approved portrait and two annotated records. Edit `dossier.json` and approve
the text for each requested language. Additional languages need an explicit
edition. This is a research and layout template, not a lookup or translation
service. It writes only `dist/dossier.pdf`, replacing the previous four-page
edition after the checks pass. The request letter stays on paper.

## Find records and manage sign-ins

Use the [archive playbook](docs/ARCHIVE-PLAYBOOK.md) to find the right
collection and check a search that came up empty. The [signup guide](docs/SIGNUP-GUIDE.md)
lists free accounts and when to skip registration. The kit never signs in to research
sites during a build. For permitted personal use, choose an interactive
login or import your own Cookie-Editor JSON or Netscape export:

```sh
heirloom auth login jewishgen
heirloom auth import ../private/cookies.txt
heirloom auth status
```

`auth login` also accepts `jri-poland` or an HTTPS URL. It opens a fresh
browser profile with a private DevTools pipe. Sign in manually, then press
Enter or close the window. No extension or Playwriter. The cache at
`.cache/sessions.json` uses the Playwright and Patchright storage format.
It's ignored by Git and saved with mode `0600`, not encrypted. Never share
it. Status shows only domains and counts. No saved session authorizes
scraping.

## Edit the design

```sh
heirloom eject themes/vilna-press
heirloom eject site
heirloom eject book
heirloom eject atlas
heirloom build --theme=vilna-press --voice=personal
```

Change `themes/vilna-press/tokens.css`, `site/index.html`, `site/viewer.js`
or `book/print.css` and rebuild the edition. No Go recompile. Eject a single
file instead with `heirloom eject book/person.html`. Eject won't overwrite
existing files. Delete an override to return to the built-in version.

To keep overrides together, use `heirloom eject templates` instead. For each
file the binary tries `templates/book/person.html` first, then
`book/person.html`, then the copy embedded by `embed.go`. The same order
applies to site, atlas and theme assets. Treat local HTML, JS, CSS and the
Worker as executable code. Review them before building a private edition.

Neither `heirloom eject site` nor `heirloom eject templates` copies the
authentication Worker. Use `heirloom eject worker` only to customize the
gate. A local `site/worker/_worker.js` or `templates/site/worker/_worker.js`
overrides security updates in the binary. Remove old copies you don't need.

## Use Bun from a checkout

[Bun](https://bun.sh/) runs the original scripts directly. No package install.
Both builders read the same HTML files, `{{.Field}}` slots, CSS, browser
scripts, Worker and example data. Keep the simple slots for Bun compatibility.

```sh
bun run build
bun run verify
bun run verify:browser
go test -race ./...
```

`bun run verify` runs `bun test`, the kit's test suite. It doesn't verify
your edition. Run `heirloom verify` in your private project to check its
archive, evidence and existing edition files.

`make test` runs both suites including the real browser and PDF checks.
`make parity` runs just the cross-runtime test. It checks every file against
the Go build and runs `heirloom verify` on the Bun edition.
Run the Bun importers in the checkout. For edition and evidence commands,
change into its ignored `private/` directory first. Run `heirloom` commands
in the project you want to check.

## Bring your own records

Keep originals outside the project. `init` creates a private `archive.json`,
six demo plates, `case/`, a schema, agent guides and a `.gitignore` that
ignores everything. Nothing is encrypted. Pick one importer. It can replace
the untouched demo, never an edited archive. Keep a separate backup first.

```sh
heirloom import gedcom ../records/tree.ged
heirloom import vault ../records/notes
```

The Bun alternatives write a **private** draft to standard output. Set
the shell's permissions before redirecting and pick a new filename:

```sh
umask 077
mkdir -p private
bun importers/from-gedcom.mjs private/tree.ged > private/tree.json
bun importers/from-vault.mjs private/notes > private/notes.json
```

The GEDCOM reader takes a UTF-8 [5.5.1](https://gedcom.io/specifications/ged551-with-inline-errata.html)
subset. It reads individual names, sex, birth and death years, parent and partner links
from family records. It treats a person as living unless it finds `DEAT Y` or
a death with an exact year or valid calendar date. Repeated `DEAT` tags
keep the person private for review. Check dates and alternate parents by hand.
Any nonempty `RESN` value except `none` keeps the affected details private
even after death. Alternate names and nicknames go into `aliases`.
It preserves the pair in a two-partner family even without children. That
link doesn't prove a marriage. It doesn't import marriage events, notes,
citations or media.

For Markdown vaults, map your project's fields to this small front matter
format. The importer walks subfolders, skips files without front matter and
leaves the body out. Use one line per field. There's no general YAML parser.

```md
---
type: person
id: a
name: Eva Álvarez
living: false
born: 1932
died: 2014
parents: [b, c]
bio: Eva kept the key in a blue sugar bowl.
personal: I found the key in Eva’s blue sugar bowl.
source: Fictional notebook, leaf 4
---
```

Add notes for `b` and `c` or omit `parents`. List alternate names on one line
as `aliases: [Eva, "Álvarez, Eva"]`. Missing life status stays private.
Review the draft against [the schema](archive.schema.json) and
[the example](examples/demo-family/archive.json). Edit `archive.json` in
the private project or save `private/archive.json` for the Bun workflow.

Put approved JPEG or PNG copies beside that file. List each under `plates`
with `file`, `caption` and `approved: true`. A scan box uses `[left, top,
width, height]` as percentages of the plate. Place names and story text can
be strings or objects with `en` and `es` fields. Stops need explicit approval.
Add `subjects` with a list of person IDs to a plate or stop. The builder skips
the entire item if any subject is living, private or unknown.

Use `role: "portrait"` on up to two cover pictures, `"scene"` on an opening
photograph, and `"scan"` or `"chart"` for records. The first person opens
the book. Optional `quote` and `source` fields supply a pull quote and citation.
`spouses` takes person IDs, even if the couple has no children. A link from
either partner is enough. `parentEvidence` rates the links to the listed
parents as `documented`, `reported` or `uncertain`. The path finder reports
missing ratings as unassessed. `chapters` takes objects with `id`, `title`,
`body` and optional `plates` listing filenames. Only approved plates appear.
The print chapter shows the first plate and references the others by number.
The GEDCOM export wraps the last word of a multiword public name in slashes.
Check compound surnames and naming order before importing elsewhere.

```sh
heirloom verify
heirloom build --theme=nordic-clay

# Bun alternative, from private/
bun ../site/build.mjs --input archive.json --out dist --theme nordic-clay
bun ../gates/gedcom.mjs archive.json dist/family.ged
heirloom verify
```

Use a dedicated output directory. Rebuilding replaces its edition, including
any previous PDF. The export requires at least one deceased person. You can
include unlinked people and separate branches. Only public deceased records
carry names and dates. Everyone else appears as `Living` with `SEX U`.
The validator compares the entire file with a fresh export and checks
reciprocal links. Keep the original GEDCOM. If the 5.5.1 subset can't
represent a family, you can still run `heirloom book` and `heirloom atlas`
without exporting it.

## Print and travel

Choose `classic-folio`, `vilna-press` or `nordic-clay`. `chronicle` uses `bio`
and rejects first and second person. `personal` prefers `personal`, falls back
to `bio` and requires a first person narrator somewhere in the book. Neither
voice rewrites the family's words.

```sh
heirloom book --theme=vilna-press --voice=personal
heirloom atlas --theme=nordic-clay

# Bun alternative, from private/
bun ../book/build.mjs --input archive.json --out dist --theme vilna-press --voice personal --pdf
bun ../book/audit.mjs dist/book.html
bun ../atlas/build.mjs --input archive.json --out dist --theme nordic-clay
heirloom verify --voice=personal
```

The Bun builders default to the demo without `--input`. Keep `archive.json`,
`dist/` and `case/` together so `heirloom verify` checks the same project.
The HTML check enforces a page budget. PDF output and the measured layout
audit need Chromium or Chrome. Set `CHROME_BIN` to the executable if needed.
The Go PDF check requires US Letter, one page per sheet, embedded fonts
and a title matching the reviewed archive. It rejects unexpected author
metadata and local file links. Split a long story before printing.

The atlas draws Natural Earth coastlines and a vector route from approved
coordinates. Add a `region` and a positive `day` number to each stop in
visiting order. Search and filter to isolate a drive. Lines aren't road
directions. Choosing Esri streets, terrain or imagery, or opening an online
tile, discloses the area to Esri. Printing returns to the offline vector map.

## Work together

Start with the [interview](swarm/intake-interview.md). Use the
[model routing guide](docs/MODEL-ROUTING.md) to assign searches and get a
second reading of difficult handwriting. Give each agent a different label.
Run the board on one machine in the same directory, or set
`SWARM_DIR` to a shared local directory. The SQLite board isn't a security boundary.

```sh
heirloom tk add "Read frame 18"
heirloom tk claim 1 reader-a
heirloom tk post '#needs-blind-read' reader-a "Crop 18"
heirloom tk read '#needs-blind-read'
heirloom tk release 1 reader-a
heirloom tk list
heirloom tk claim 1 reader-b
heirloom tk done 1 reader-b
```

Go uses WAL and a 15 second busy timeout. Claims move from `open` to
`in_progress`. Only the owner can finish or release a task. Omit the agent
for a single local user, for example `heirloom tk post '#dead-ends' "No match"`.
Quote the channel so the shell doesn't treat it as a comment. The Bun
commands share `.swarm/board.sqlite` and call a claim `claimed`:

```sh
bun run tk create "Read frame 18"
bun run tk claim 1 reader-a
bun run tk post '#needs-blind-read' reader-a "Crop 18"
bun run tk release 1 reader-a
bun run tk list
bun run tk inbox
```

`release` clears the owner and reopens the task. `done` closes a claim.
Use `#dead-ends` for checked ranges and `#breakthroughs` for cited findings.
Keep the second reader out of the board until both reads are sealed.
Follow the [blind read protocol](swarm/blind-read.md).

Put each research wave in a subdirectory of `case/`. Keep a record
once and link to it with a relative Markdown or HTML link. Review changes
before replacing the SHA-256 manifest.

```sh
heirloom verify --write
heirloom verify

# Bun alternative, from private/
bun ../swarm/verify-wave.mjs case --write
bun ../swarm/verify-wave.mjs case
```

The check rejects duplicate bytes across waves, broken local file links,
symlinks and manifest drift. It doesn't check remote links or page anchors.
An empty `case/` needs no manifest. Once you add evidence, review it before
writing `case/manifest.json`. Don't use `--write` to dismiss unexplained drift.

`heirloom verify [DIR]` runs redaction, image, prose and evidence checks
in parallel. It checks the GEDCOM export if `dist/family.ged` exists
and verifies the other existing edition files. Use
`--voice=personal` to check the personal narration. `build` always checks
the web chronicle and strips image metadata in memory. To fix approved copies
in place use `heirloom verify --strip`. Never point it at originals.

## Terms of service and privacy charter

Automate **only open, public-domain government archives** that explicitly
allow the use. Check the collection's terms, rights and rate limits first.
Never scrape Ancestry, FamilySearch, MyHeritage, GEDmatch or any paywalled
or terms-restricted service. Never bypass a login or access restriction.
Ask the owner for a permitted export instead.

[The MCP example](mcp.example.json) lists six optional connections in
[OpenCode v2 format](https://opencode.ai/docs/mcp-servers/). All start disabled.
Check your client's format, audit and pin local packages, then enable only
the sources you're allowed to use. A connector doesn't grant rights. Leave
mixed or non-government sources off unless you can restrict them to eligible
records. Never send private names, scans or the family tree to a remote tool.

Use only client-owned uploads for personal photos and stories. Get permission
for each audience. Honor a veto even when the record is public. Keep evidence,
tasks and intake separate from the edition.

The builder remaps IDs and strips unapproved fields. Add nicknames to `aliases`
and other sensitive strings to `privateTerms`. `private: true` withholds a
person's details. The recursive check rejects known private text that survives.
It can't infer every nickname, read handwriting or tell who appears in a photo.
Review captions, faces, addresses, dates and relationships before sharing.
Withhold the whole edition if an anonymous link would identify someone.

```sh
bun gates/exif-strip.mjs private/original.jpg private/print.jpg
bun gates/exif-strip.mjs private/print.jpg
bun gates/prose-hygiene.mjs private/chapter.txt --voice chronicle
```

JPEGs with JFIF headers also trigger the metadata check. Review the named
files and the evidence manifest, then run `heirloom verify --strip --write`
on approved working copies only. This also updates the case manifest.
If `case/` is empty, omit `--write` and run `heirloom verify --strip`.
The image gate removes JPEG application segments and comments, PNG metadata
and trailing bytes. Check rotation and color after stripping. It doesn't blur
faces or remove text from pixels. The prose check targets English narration.

### Local Archive Runner

When a courthouse or microfilm reel needs a person on site, make a private
copy of this checklist.

- [ ] Repository, jurisdiction on the event date, collection and call number:
- [ ] Volume, reel, frame range, spelling variants and question:
- [ ] Appointment, ID, copying rules, fee limit and named runner:
- [ ] Record both covers, the index and full pages where permitted:
- [ ] Log skipped pages, closed years, no matches and the next lead:
- [ ] Return approved copies privately with the citation and file hashes:
- [ ] Confirm retention, access limits and deletion of travel copies:

## Optional private hosting

The local files have no access control. For [Cloudflare Pages advanced mode](https://developers.cloudflare.com/pages/functions/advanced-mode/),
keep `_worker.js` at the root of the built edition. Use HTTPS. Configure a
random `PASSCODE` secret of 16 to 128 printable ASCII characters without
spaces. The browser asks for user `family` and the passcode. Missing or invalid
configuration denies access. Even after sign-in, the fuller tree and GEDCOM
stay blocked unless you set `EXPOSE_FULL_TREE` to `true`. Set edge rate limits
and verify that every asset and preview URL rejects unauthenticated requests.
Don't put a public cache or another unprotected origin in front of these files.

For contributions, bind a private [KV namespace](https://developers.cloudflare.com/kv/api/write-key-value-pairs/)
as `QUARANTINE`. The form accepts one owner-approved JPEG or PNG up to 5 MiB
or a text story up to 64 KiB. Intake stores the original, including metadata,
under a random `pending/` key for up to 30 days. Intake pauses when KV lists
200 pending items. Concurrent writes can appear late in that count.
No download or automatic publication route exists. Review untrusted bytes
separately. Strip metadata and get editorial approval before adding a copy
to the archive.

Code: [MIT](LICENSE). Fictional demo: [public domain](examples/demo-family/README.md).
Neither license covers material you import.
