# Who should read the record

**Never give a fast, non-thinking model a search that spans several records.**
The difference shows up when a link breaks or a paywall blocks the next
page. We've seen fast models invent a plausible volume, page and citation
instead of reporting the block. A citation you can't reopen is a lead.

Use high reasoning for archival detective work, paleography and verification.
If the image is out of reach, log the last page you actually saw and stop.
That rule applies to the strongest model too.

## Assign the work

These roles work in OpenCode, Antigravity, Codex and Claude Code. Choose
the model in your client. The kit doesn't call one. The names below are
examples, not required settings.

| Job | Who takes it | What to hand back |
| --- | --- | --- |
| Lead investigator and layout reviewer | A persistent, high-reasoning model such as GPT-6.3 Astra, Claude Mythos 5.2 or Gemini 4 Carbon on high reasoning | A citation for each link in the chain, conflicts left open and a visual check of the site, atlas and every printed page. |
| Open archive sweep | A fast model **with high reasoning on**, such as Carbon high | One bounded run of newspaper issues, IIIF pages or national archive API results. Every accepted page needs a local SHA-256 and a visual read. |
| Theme design and prose | A strong design or editorial model such as Mythos or another Claude model | A new theme built on the fictional demo, or edits to approved text. Keep quotes, uncertainty and attribution intact. |

**Hosted model caveat.** There are reports of false positives from CBRN
bio-filters on hosted Anthropic Claude Opus 5.5 and 5.6 when ordinary
genealogy requests mention DNA. That's a field report, not a confirmed
provider policy. For genealogy work, consider Mythos or Fable, Astra or
Gemini Carbon. Keep DNA files, match lists and private records out of remote
prompts regardless of model.

## Give the handwriting to a different model family

When a line is blurry, seal the first reading before asking for another.
If GPT or Gemini proposed the name, give the crop to Claude. If Gemini
proposed it, GPT is another option. A new chat with the same model family
can repeat the same misreading.

1. Keep the full page and its citation in the private log. Make a separate
   crop with two neighboring lines. Remove labels and metadata from the
   reader's copy. Record its hash.
2. Post only the crop ID, for example
   `heirloom tk post '#needs-blind-read' lead 'crop-018'`.
3. Start the second reader cold. Give it the crop and the request below.
   No board access, candidate names, OCR, translation, tree or hypothesis.
   Use an approved local reader for private material. If an independent
   model can't read it privately, ask a human.

> Transcribe exactly what you see. Keep line breaks. Bracket uncertain
> letters. Give alternatives and point to the strokes that distinguish them.

Save both readings before comparing them. Look for the same letter in a
clearer word by the same hand. Keep both readings if the ink doesn't settle
it. Even agreement on a name doesn't establish identity. See the
[blind read protocol](../swarm/blind-read.md).

## Keep parallel waves separate

The lead assigns a distinct prefix to each worker, such as `w01a-*` for
newspapers and `w01b-*` for parish books. Use it on task titles and
directories under `case/`. Give each worker a precise range and a stop
condition. Follow the [archive playbook](ARCHIVE-PLAYBOOK.md) for collection
rights and control queries.

```sh
heirloom tk add "w01a-press: check issues 3 to 7"
heirloom tk list
```

Use the ID shown by `list`. For example, if it's `1`:

```sh
heirloom tk claim 1 w01a
heirloom tk post '#dead-ends' w01a "Issue 5 missing. Control worked in 3 and 4."
heirloom tk post '#breakthroughs' w01a "Issue 6, page 2, column 1. See case/w01a-press/notes.md"
heirloom tk done 1 w01a
```

Workers write only evidence, citation notes and local manifests in their
own directories. No worker runs `git commit`, edits `archive.json` or
replaces `case/manifest.json`. Keep private evidence out of Git entirely.

Before a wave, the lead runs `heirloom verify`. When all workers stop,
the lead checks each new image with `read` or a local image viewer,
compares the local hashes and resolves duplicates with relative links.
Only then run `heirloom verify --write` followed by `heirloom verify`.
A matching hash tells you the bytes haven't changed. It can't tell you
whether you read the right column.
