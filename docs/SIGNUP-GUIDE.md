# Where to start looking

You don't need an account to build your family book. Pick one relative, a
place and a rough year. Try the public catalog for that place first. Save
the record number, page and link so someone else can check the original.

## Start without an account

These are public starting points for **manual** research. A free search
doesn't guarantee a free copy. Some images require a library visit or have
privacy restrictions. An index entry is a lead, not proof.

| Place or collection | First search |
| --- | --- |
| Sweden | [Riksarkivet](https://sok.riksarkivet.se/) for parish books and censuses. Try a parish before a surname. |
| Swedish newspapers | [KB, Svenska tidningar](https://tidningar.kb.se/) for family notices. Issues over 100 years old are available from home. Most newer material requires a participating library. |
| US newspapers | [Chronicling America](https://chroniclingamerica.loc.gov/) at the Library of Congress. Try a town, a surname and a year. Check the page image against the text. |
| US federal land | [BLM General Land Office](https://glorecords.blm.gov/default.aspx) for land patents and survey plats. [BLM's guide](https://www.blm.gov/services/land-records) explains the collections. A patent doesn't establish residence. |
| Georgia | [Georgia Historic Newspapers on GALILEO](https://gahistoricnewspapers.galileo.usg.edu/) for obituaries and local news. |
| South Carolina | [State Archives Online Records Index](https://archivesindex.sc.gov/) for wills and land plats. |
| North Carolina | [State Archives Digital Collections](https://digital.ncdcr.gov/) for estates and family records. |
| Alabama | [Department of Archives and History](https://archives.alabama.gov/) for military records and [digital collections](https://digital.archives.alabama.gov/). |
| Mississippi | [Department of Archives and History](https://da.mdah.ms.gov/) for letters, diaries and school photographs. |
| Illinois | [Illinois State Archives](https://www.ilsos.gov/departments/archives/home.html) for statewide indexes. If the site is unavailable, use [NARA's state directory](https://www.archives.gov/research/alic/reference/state-archives.html) for contact details. |
| Minnesota | [Minnesota Historical Society People Search](https://www.mnhs.org/search/people) for birth, death and state census indexes. |
| United Kingdom | [The National Archives, Discovery](https://discovery.nationalarchives.gov.uk/) to find a record reference and its holding archive. |
| Poland | [Szukaj w Archiwach](https://www.szukajwarchiwach.gov.pl/) for birth, marriage and death registers by town. [Polona](https://polona.pl/) for books, maps and photographs. See [the Ministry's guide](https://www.gov.pl/web/kultura/polskie-repozytoria-cyfrowe-online-kc). |
| Romania | [DigiBuc](https://digibuc.ro/) for digitized texts and pictures. If you land on a system menu, start at [Bucharest's digital library](https://bibmet.ro/biblioteca-digitala-bucurestilor/). |
| Moldova | [National Archives digital documents](https://doc.arhiva.gov.md/) for records of political repression and repatriation. |
| Holocaust victims | [Yad Vashem](https://collections.yadvashem.org/en/names) for names. Try spelling variants and check the underlying source. |
| Nazi persecution and displacement | [Arolsen Archives](https://arolsen-archives.org/en/archive/online-search/) for personal records. Keep sensitive findings private. |

## Free accounts worth considering

Set aside five minutes to start. Email confirmation or approval can take
longer. There's no reason to register for all of these.

1. [JewishGen](https://www.jewishgen.org/). Choose
   [Sign Up](https://www.jewishgen.org/Auth0/login.php) and
   [confirm your email](https://www.jewishgen.org/jewishgen/support.htm).
   Open [Unified Search](https://www.jewishgen.org/databases/all/) or
   [Global Search](https://www.jewishgen.org/search/Global_Search.php)
   yourself to look for a surname across Jewish communities. If the site
   requests approval, wait for it. The basic account is free. Extra search
   filters can require a donation.
2. [JRI-Poland registration](https://jri-poland.org/signup/). Create a
   free account for Jewish records in Poland. Try the town first. Read
   the terms on that page before using a result in your book. Credit
   JRI-Poland and don't redistribute indexes or extracts.
3. [NARA Catalog](https://catalog.archives.gov/). Use the website to find
   US federal records by name, place or agency. For a permitted API
   integration, email
   [Catalog_API@nara.gov](mailto:Catalog_API@nara.gov) yourself. Include
   your name and the email address to associate with the key. Request a
   **read-only** key. The default limit is **10,000 queries per month**.
   Read [NARA's instructions](https://github.com/usnationalarchives/Catalog-API)
   and [terms](https://www.archives.gov/research/catalog/help/api) first.
   The [Catalog connector](https://pypi.org/project/nara-catalog-mcp/)
   reads `NARA_API_KEY` from the environment. The disabled example uses a
   reference, never a literal key. Don't share it, scrape the catalog or
   cache API responses.
4. [FamilySearch](https://familysearch.org/). Choose **Sign Up** and
   [activate your free account](https://articles.familysearch.org/hc/en-us/articles/40775793272219).
   Use it yourself to check a record. **Never automate or scrape
   FamilySearch.** Don't save its cookies in the kit.

## If you've already taken a DNA test

You don't need to buy a test. [23andMe](https://www.23andme.org/),
[AncestryDNA](https://www.ancestry.com/dna/) and
[FamilyTreeDNA](https://www.familytreedna.com/) are separate paid testing
services. Use only your own permitted personal exports. Keep DNA files
and match lists outside this project. Don't upload them to a model or
include them in the site, book or GEDCOM. **Never automate GEDmatch.**

## Optional local sign-in

Use this only for your own account where the site permits session storage.
It doesn't grant permission to automate searches. No extension or Playwriter
is needed. Run one command inside the private project:

```sh
heirloom auth login jewishgen
heirloom auth login jri-poland
heirloom auth login https://www.jewishgen.org/
```

Sign in yourself in the new window. Once the site shows you're signed in,
press Enter in the terminal for a final snapshot, or close the window to
keep the last snapshot. Ctrl-C cancels. The temporary browser profile is
separate from your everyday browser. The kit saves cookies for the requested
site, not passwords or other sites' sign-ins.

If you already have a permitted export, use **one** of these instead:

```sh
heirloom auth import ../private/cookies.json
heirloom auth import ../private/cookies.txt
heirloom auth status
```

Use Cookie-Editor JSON or Netscape `cookies.txt` for that site only. Imports
merge matching domain, path and name entries. Status reports counts by domain
and expiry, never cookie values. It can't tell whether a site has revoked
a session. Some sites need more than cookies.

Treat `.cache/sessions.json` like a password. It's a local, unencrypted
Playwright storage file with owner-only permissions (`0600` on Unix). Keep
it and the original export out of Git, backups shared with others, prompts
and `dist/`. Delete the file to forget local sessions. Sign out at the site
itself to end access.
