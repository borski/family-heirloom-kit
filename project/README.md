# Your family edition

This private folder starts with a fictional household, not your own records.
The [plate register](ATTRIBUTION.md) identifies the real historical illustrations.
Keep originals and backups elsewhere. This folder is not encrypted.

## Start with the example

Run these commands from this folder. Use local Chrome or Chromium for the PDF.

```sh
heirloom build --theme=vilna-press
heirloom book --theme=vilna-press
heirloom verify
```

Open `dist/index.html`, `dist/atlas.html` and `dist/book.pdf` locally.
Keep `viewer.js`, `globe.js` and `atlas.js` with the HTML files.
`dist/full.html` and `dist/family.ged` also include anonymous relationships.
Review every copy before sharing it. Running `build` removes the previous PDF.
Use `--theme=nordic-clay` or `--theme=classic-folio` to change editions.
Keep `dist/.heirloom-build.json` private. `verify` uses it to check that
the archive, book and printed PDF still match the same build.

## Replace the example

Edit [archive.json](archive.json) against [the schema](archive.schema.json).
Alternatively, run `heirloom import gedcom FILE` or `heirloom import vault DIR`
while the example is untouched. Check the draft. An unconfirmed death stays private.
Keep the plates you own beside the file and mark only reviewed copies approved.
JPEG headers, including JFIF, count as metadata. Run `heirloom verify --strip --write`
only on approved working copies after reviewing the evidence in `case/`.
That command rewrites those copies and the evidence manifest.
If `case/` is empty, use `heirloom verify --strip` instead.

For a short memorial instead, run `heirloom dossier init ../memorial` and
follow the instructions in that new folder.

## Work together

Keep one copy of each record under `case/`. Run `heirloom verify` before
adding a wave. After the lead reviews the changes, run `heirloom verify --write`
to update `case/manifest.json`. Don't replace the manifest to dismiss an
unexplained change. See the [archive playbook](docs/ARCHIVE-PLAYBOOK.md).

## Local Archive Runner

Record the repository, jurisdiction, call number, page, question and consent
limits before a visit. Check copying rules and fees first. Preserve conflicting
readings and the ranges searched, including unsuccessful searches.
