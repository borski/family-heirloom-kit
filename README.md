# Family Heirloom Kit

The open-source Multi-Agent Verification & Heirloom Publishing Kit.

Keep the research system you already use. Start with `autoresearch-genealogy`,
`ex-ussr-kinship-research`, `sliday/genealogy-research` or a GEDCOM and a folder
of photos. Check the evidence together. Give the family a site they can open
offline, a book they can print and a map they can take on the road.

OpenCode, Antigravity, Codex and Claude Code can share the same files and task
board. There's no model SDK, account or network call in the build.

## Try it

With [Bun](https://bun.sh/) installed, run:

```sh
bun run build
bun run verify
```

Open `dist/index.html`. No install step or web server. The fictional demo has
12 deceased relatives, two living people and two original illustrations.
Pick an ancestor in the fan chart. The relationship ladder follows the shortest
public path to a second relative. Tap the frames on a scan to read notes.
The lifespan horizon puts everyone on one time scale.

`dist/` also contains `book.html`, `atlas.html`, `family.ged` and a Pages
Worker. The site switches between English and Spanish. Missing translations
fall back to English. The book and atlas use English.

## Bring your own records

Keep originals outside the project. `private/` is ignored, but it isn't encrypted.
Pick one importer. Each writes a **private** draft to standard output.

```sh
mkdir -p private
bun importers/from-gedcom.mjs private/tree.ged > private/tree.json
bun importers/from-vault.mjs private/notes > private/notes.json
```

The GEDCOM reader takes a UTF-8 [5.5.1](https://gedcom.io/specifications/ged551-with-inline-errata.html)
subset. It reads individual names, sex, birth and death years, and parent links
from family records. It treats a person as living unless it finds `DEAT Y` or
a dated death. Check dates, alternate parents and disconnected branches by hand.
It doesn't import marriage records, notes, citations or media.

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

Add notes for `b` and `c` or omit `parents`. Missing life status stays private.
Review the draft against [the schema](archive.schema.json) and
[the example](examples/demo-family/archive.json). Save your reviewed copy as
`private/archive.json`.

Put approved JPEG or PNG copies beside that file. List each under `plates`
with `file`, `caption` and `approved: true`. A scan box uses `[left, top,
width, height]` as percentages of the plate. Place names and story text can
be strings or objects with `en` and `es` fields. Stops need explicit approval.
Add `subjects` with a list of person IDs to a plate or stop. The builder skips
the entire item if any subject is living, private or unknown.

```sh
bun run build --input private/archive.json --out private/edition --theme nordic-clay
bun gates/gedcom.mjs private/archive.json private/edition/family.ged
```

Use a dedicated output directory. Rebuilding replaces its edition, including
any previous PDF. The export requires one connected family. Only deceased
records carry names and dates. Living people appear as anonymous `Living`
links with `SEX U`. The validator compares the entire file with a fresh export
and checks reciprocal links and connectivity. Keep the original GEDCOM.

## Print and travel

Choose `classic-folio`, `vilna-press` or `nordic-clay`. `chronicle` uses `bio`
and rejects first and second person. `personal` prefers `personal`, falls back
to `bio` and requires a first person narrator somewhere in the book. Neither
voice rewrites the family's words.

```sh
bun run book --theme vilna-press --voice personal --pdf
bun book/audit.mjs dist/book.html
bun run atlas --theme nordic-clay
```

These commands use the demo unless you pass `--input` and `--out` again.
The HTML check enforces a page budget. PDF output and the measured layout
audit need Chromium or Chrome. Set `CHROME_BIN` to the executable if needed.
The PDF check requires US Letter and one page per sheet. Split a long story
before printing. Run `bun run verify:browser` to exercise the viewer and print
path with a local browser.

The atlas draws a vector route from approved coordinates. It doesn't calculate
driving directions. Only the online links open [Esri World_Street_Map](https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer)
tiles. Opening a link discloses the area to Esri. The kit never downloads a
tile set for print or offline use.

## Work together

Start with the [interview](swarm/intake-interview.md). Give each agent a
different label. Run the board on one machine in the same directory, or set
`SWARM_DIR` to a shared local directory. The SQLite board isn't a security boundary.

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

Put each research wave in a subdirectory of `private/evidence`. Keep a record
once and link to it with a relative Markdown or HTML link. Review changes
before replacing the SHA-256 manifest.

```sh
bun swarm/verify-wave.mjs private/evidence --write
bun swarm/verify-wave.mjs private/evidence
```

The check rejects duplicate bytes across waves, broken local file links,
symlinks and manifest drift. It doesn't check remote links or page anchors.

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
configuration denies access. Set edge rate limits and verify that every asset
and preview URL rejects unauthenticated requests. Don't put a public cache or
another unprotected origin in front of these files.

For contributions, bind a private [KV namespace](https://developers.cloudflare.com/kv/api/write-key-value-pairs/)
as `QUARANTINE`. The form accepts one owner-approved JPEG or PNG up to 5 MiB
or a text story up to 64 KiB. Intake stores the original, including metadata,
under a random `pending/` key for up to 30 days. No download or automatic
publication route exists. Review untrusted bytes separately. Strip metadata
and get editorial approval before adding a copy to the archive.

Code: [MIT](LICENSE). Fictional demo: [public domain](examples/demo-family/README.md).
Neither license covers material you import.
