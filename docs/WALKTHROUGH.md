# Start with one family story

Pick a photo, a letter or a story someone told you. A place and a rough
year are enough to start. You don't need a finished tree.

**Zero API keys required** to install the kit, build a site, verify it,
print a PDF or share it offline. You can skip every sign-in below.

## 1. Install once

On macOS or Linux with Go 1.26, paste this into Terminal:

```sh
CGO_ENABLED=0 go install -trimpath github.com/borski/family-heirloom-kit/cmd/heirloom@latest
```

Try `heirloom --version`. If the shell can't find it, add Go's install
directory to your `PATH`. The usual location is `$(go env GOPATH)/bin`.

Other ways to start, if you prefer:

* With mise, run `mise use -g go:github.com/borski/family-heirloom-kit/cmd/heirloom`.
* Check [GitHub Releases](https://github.com/borski/family-heirloom-kit/releases)
  for a prebuilt binary. If there's one for your system, put the executable
  named `heirloom` on your `PATH`. Otherwise use Go or mise.
* With Git and Bun, run `git clone https://github.com/borski/family-heirloom-kit.git && cd family-heirloom-kit && bun run build`.
  Open `dist/index.html` to try the demo. This doesn't install the `heirloom`
  command used below.

## 2. Ask for an interview

Paste this into your coding agent, or skip to the commands below:

> If `~/my-family` doesn't exist, run `heirloom init ~/my-family`. Open that
> folder and read `llms.txt` and `AGENTS.md`. Interview me one question at a
> time about one deceased relative. Ask what stays private first. Help me
> choose one record to look for. Don't upload, publish or contact anyone.

If you're using a hosted model, keep private names, scans and family files
out of the chat and out of its reach. Use placeholders or work locally
without an agent. The [interview guide](../swarm/intake-interview.md) works
just as well at the kitchen table.

For example, write down “The photo says Getxo. My uncle remembers a ferry.”
Keep the inscription and the memory separate. Look for a date on the back
before you search passenger lists. When you find a match, read the page
yourself and note the archive, collection, page number and link.

## 3. Open your first book

If you skipped the agent, run `heirloom init ~/my-family` once. Then run:

```sh
cd ~/my-family
heirloom build
heirloom verify
```

Open `dist/index.html` in a browser. The first family is fictional. You'll
also find `dist/atlas.html` and `dist/book.html`. For a PDF, install Chrome
or Chromium locally if needed, then run `heirloom book` and `heirloom verify`.
Print last, since a new site build removes the old PDF.

When you're ready, back up your files. Replace the demo in `archive.json`
with your own reviewed records, or import a copy of your tree with
`heirloom import gedcom ../records/tree.ged` before you edit the demo.
Keep anyone whose life status is uncertain private. Follow the
[archive playbook](ARCHIVE-PLAYBOOK.md) for your first search.

Build and verify again. Look at every photo and caption together before you
share anything. For the simplest offline gift, copy just the approved
`dist/book.pdf` to a USB drive. Don't give out the whole project or `dist/`.
The fuller tree and GEDCOM can reveal relationships.

## Optional: sign in to an AI agent

If your existing plan includes the model, use that account. You don't need
another API key for the kit.

| Agent | What to do |
| --- | --- |
| [Claude Code](https://code.claude.com/docs/en/authentication) | Run `claude` and sign in with your Claude Pro or Max account. |
| [Codex CLI](https://learn.chatgpt.com/docs/auth) | Choose **Sign in with ChatGPT** with your Plus or Pro account. |
| [OpenCode](https://opencode.ai/docs/providers/) | Run `/connect`, sign in to OpenCode Go or a supported provider, then pick a model with `/models`. |
| [Antigravity](https://antigravity.google/docs/getting-started/) | Sign in with your Google account and choose your workspace. |

For separate API billing, use your password manager to set only the
variable your client needs. Never paste a key into a chat or save one in
the project.

* **Claude Code:** set `ANTHROPIC_API_KEY` and approve the key when
  `claude` asks. Unset it to go back to subscription sign-in.
* **Codex CLI:** set `OPENAI_API_KEY` and use the
  [API key login](https://learn.chatgpt.com/codex/cli/reference)
  `printenv OPENAI_API_KEY | codex login --with-api-key`.
* **Gemini:** [Google AI Studio](https://aistudio.google.com/docs/api-key)
  explains how to create a key and set `GEMINI_API_KEY` for Gemini clients.
  In OpenCode, choose **Gemini API key** in `/connect` instead. This isn't
  required for Antigravity's Google sign-in.

## Optional: connect an archive

An MCP server lets an agent search a collection. The six examples in
[`mcp.example.json`](../mcp.example.json) start disabled. Each has a way
to get started without a key, but not every search is keyless.

| Connection | Where to start |
| --- | --- |
| Riksarkivet | Swedish parish books. If the hosted connector is paused, use [the archive](https://sok.riksarkivet.se/) by hand. |
| NARA Catalog | The [connector's AAD tools](https://pypi.org/project/nara-catalog-mcp/) work without a key. For Catalog searches, use [the website](https://catalog.archives.gov/) or see the API note below. |
| Norway Digitalarkivet | Norwegian censuses and church records. |
| US Places | Check which county held a town when the event happened. |
| Library of Congress | Look for a newspaper from that town. |
| WikiTree / Open Archives | Read profiles and indexes as leads. Check the original record. |

In [OpenCode v2](https://opencode.ai/docs/mcp-servers/), copy just the
entry you need into `mcp.servers` in your project's `opencode.json`.
Review and pin any local package first. For AAD alone, omit the NARA
`environment` block. Change `"disabled": true` to `"disabled": false` for
that entry. Run `opencode mcp list` to check it. Other agents use different
settings.

Only automate open, public-domain government archives that allow it. Leave
mixed sources off unless you can limit them to permitted records. Never
send private family details to a connector.

For the **NARA Catalog API**, [ask for a read-only key](https://github.com/usnationalarchives/Catalog-API)
at [Catalog_API@nara.gov](mailto:Catalog_API@nara.gov). Include your name
and email. The example uses `NARA_API_KEY`. [NARA's terms](https://www.archives.gov/research/catalog/help/api)
prohibit caching responses. The example connector caches Catalog results,
so leave those tools off unless you can meet the terms.

## Optional: accounts and private hosting

The [signup guide](SIGNUP-GUIDE.md) covers free JewishGen, JRI-Poland and
FamilySearch accounts. Do lookups yourself. Never automate FamilySearch.
For a permitted local JewishGen session, run `heirloom auth login jewishgen`
and sign in yourself. Keep the unencrypted session file private.

For an online family copy, [Cloudflare Pages has a free tier](https://developers.cloudflare.com/pages/functions/pricing/)
with usage limits. Get the family's approval first. Keep `_worker.js` at the
root of the approved copy and set a random `PASSCODE` secret of 16 to 128
printable ASCII characters without spaces. The username is `family`. Test
every link, including previews, signed out before you invite anyone.
See the [private hosting checklist](https://github.com/borski/family-heirloom-kit#optional-private-hosting).
