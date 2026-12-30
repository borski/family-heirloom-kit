# Find the page behind the index

Start with one event, the place as it was called then and a range of years.
Identify the parish, court or office that kept the record. Check its surviving
volumes before you spend an afternoon trying different spellings.

Use these sites by hand unless the collection is an open, public-domain
government archive that explicitly allows automation. Check rights, rate
limits and copying rules first. A free search, saved login or
[MCP connector](../mcp.example.json) doesn't grant permission. Stop at a
paywall or access restriction. Never send private records to a remote tool.

## When a search returns zero

1. **Always run a control query.** Change only the surname to a common one
   for the language, such as `Smith` or `Иванов`. Keep the same collection,
   dates, place and search field. For a small parish, also try a name you
   can already see on a page in that book.
2. If the control fails, remove one filter at a time. Check for a sign-in
   page, throttling, a broken endpoint or a volume with no name index.
   Respect any retry notice. Record the search as inconclusive.
3. If the control works, try the original spelling, local script, a
   neighboring parish or the street without the surname. Browse the
   relevant pages. OCR can miss a whole column. An index can skip a year.
4. Log the exact query, controls, volume and pages checked in `#dead-ends`.
   Write “No entry on pages 12 to 19. Page 20 missing.” Don't write
   “The family wasn't there.”

## Keep the evidence

Where copying is permitted, save the unaltered full page and a separate
lossless crop with the neighboring lines. Keep the heading and page number
on the full page. Store each file once, outside Git. Hash **both** locally.
For example, inside a private project with these two files:

```sh
(
  cd case/w01a-press || exit 1
  shasum -a 256 page-006.jpg line-018.png > SHA256SUMS
  shasum -a 256 -c SHA256SUMS
)
```

Open both images with `read` or a local viewer. Read the ink, including
the column headings, ditto marks and marginal notes. For blurry handwriting
use a [blind read across model families](MODEL-ROUTING.md). If copying
isn't allowed, leave the image at the archive and record how to reopen it.

Cite the repository, collection, volume or file, printed page, digital
frame, line and persistent link. Record the literal text separately from
translation and inference. A date in a margin might belong to the next
entry. Check the whole spread. The lead reviews the wave before updating
the [evidence manifest](../README.md#work-together) in `case/manifest.json`.

## United States and Canada

### Follow one federal record

Search the [NARA Catalog](https://catalog.archives.gov/) by office, place
and record type. With permitted read-only access, use the
[Catalog API](https://www.archives.gov/research/catalog/help/api) or
`nara-catalog` MCP. Use `search_records`, open the description with
`get_record` and list the pages with `get_record_images`. Note the National
Archives Identifier (NAID) and image number. Don't scrape the catalog or
store API responses. Where the archive permits copying the separate media
file, use `download_page_image` and read the page before citing it.

For federal land in a public land state, find the signed patent image at
[BLM General Land Office](https://glorecords.blm.gov/default.aspx).
Copy the land office, document number, township, range and section.
Match the tract to the [survey plat](https://www.blm.gov/services/land-records).
Look for the land entry case file at NARA. A patent documents a conveyance.
It doesn't establish residence.

### Follow an address

At the Library of Congress, search [Chronicling America](https://chroniclingamerica.loc.gov/)
for a street and town. Read the notice in its column and note the paper,
issue, edition and page. Find the closest edition of the
[Sanborn fire insurance maps](https://www.loc.gov/collections/sanborn-maps/about-this-collection/).
Start at the street index, then check the block and sheet number. Verify
the occupant separately in a directory or census.

| Place | What to try next |
| --- | --- |
| Georgia | In [GALILEO's Georgia Historic Newspapers](https://gahistoricnewspapers.galileo.usg.edu/), browse the first local issue after the event and the next weekly edition. |
| South Carolina | Try a will and a land plat in the [Online Records Index](https://archivesindex.sc.gov/). Look for the same neighbor in both. |
| North Carolina | In [North Carolina Digital Collections](https://digital.ncdcr.gov/), search for an estate. Check inventories and bills of sale for people omitted from the will. |
| Alabama | Try a county and military unit in the [digital collections](https://digital.archives.alabama.gov/). Check the unit against the heading on the image. |
| Mississippi | In [MDAH](https://da.mdah.ms.gov/), compare lists of educable children in successive years. Check the original district headings. |
| Virginia | At the [Library of Virginia](https://www.lva.virginia.gov/), try Chancery Records under both parties. Compare a tract description with Land Patents & Grants. |
| Maryland | Start with the [State Archives](https://msa.maryland.gov/) research guides. Identify the county and court before looking for a will book and folio. |
| Illinois | Search [Illinois Digital Newspaper Collections](https://idnc.library.illinois.edu/). Check the [directory](https://www.library.illinois.edu/illinoisnewspaperproject/inp-search/) for issues held only on film or paper. |
| Minnesota | In the [Digital Newspaper Hub](https://newspapers.mnhs.org/), check town and county papers. [MNHS](https://www.mnhs.org/newspapers) lists Swedish American newspapers and library access limits. |
| Wisconsin | Use [Wisconsin Historical Society](https://www.wisconsinhistory.org/) Research & Collections to find a local title. Check which years survive. |
| New York and nearby papers | Try [Fulton History](https://www.fultonhistory.com/) with the street name or employer. Confirm the town and date on the masthead. |

In [Library and Archives Canada](https://www.canada.ca/en/library-archives.html),
find the census household and record the district, subdistrict, page and
line. For Montréal, try the address in a directory at
[BAnQ](https://www.banq.qc.ca/). Use BAnQ numérique for digitized material
and Advitam for archival descriptions. Compare the years on either side of
a move.

## Scandinavia

**Sweden.** In [Riksarkivet](https://sok.riksarkivet.se/) or its MCP,
use `search_metadata` for the parish and volume. A full-text search only
helps where someone or a machine transcribed the page. Start with the
record that fits the question:

- Follow a household in the church books (*husförhörslängder*). Compare
  the farm, birth dates and moving notes in consecutive volumes.
- Find the court's estate inventories (*bouppteckningar*) after a death.
  Read the list of heirs before the inventory of goods. Copy relationships
  exactly, including any guardian's role.
- Search military muster rolls (*rullor*, *generalmönsterrullor*) by
  regiment and company. Compare the same number in adjacent rolls before
  assuming two soldiers with the same name are one person.
- Try `kartor` with a range in the 1600s. Match the village to a historic
  farm map at [Lantmäteriet](https://historiskakartor.lantmateriet.se/).
  Search [DigitaltMuseum](https://digitaltmuseum.se/) for the farm or
  parish. Check the museum's catalog number and image rights.

**Swedish fallback.** The hosted `riksarkivet` HF Space in `mcp.example.json`
can sleep or return HTTP 503. That's an unavailable service, not a failed
search. Use the official [search API](https://data.riksarkivet.se/),
[OAI-PMH metadata](https://oai-pmh.riksarkivet.se/) and
[IIIF images](https://lbiiif.riksarkivet.se/) instead. Use only the identifier
and image link supplied by the catalog. In the field test, open `A00` images
and legacy `C00` images behaved differently. Some legacy images returned 403.
Those prefixes aren't a rights determination. The [IIIF documentation](https://github.com/Riksarkivet/dataplattform/wiki/IIIF-english-version)
identifies a missing rights statement as a reason for 403. Stop there.
Don't change an identifier to work around a refusal.

**Swedish newspapers.** Find the title, date and edition in
[Svenska tidningar](https://tidningar.kb.se/). If OCR is missing on a
post-1876 issue, don't treat that year as an access cutoff. For an open
issue, use the [KB Object API](https://data.kb.se/docs) lookup to match
the newspaper ID to its digital object. Where KB offers an IIIF 3.0
manifest, open it in a viewer, select the page and zoom into the notice
columns. Use the image service linked by the page, not a guessed tile URL.
For library-only issues, record the reference for an on-site read.

**Norway.** In [Digitalarkivet](https://www.digitalarkivet.no/) or the
`norway-archives` MCP, use `da_search_persons` for transcriptions. If the
list isn't indexed, use `da_search_sources`, then `da_get_source` to locate
the right section of the parish book. Browse `da_list_pages` and inspect
the scan with `da_download_page` where permitted. Cite the archive reference,
image number and permanent page link. Check the farm and witnesses before
joining two entries.

## United Kingdom, Germany and France

**England and Wales.** In the UK National Archives'
[Discovery](https://discovery.nationalarchives.gov.uk/), search `PROB 11`
by surname and **probate year**. The will may have been written years
earlier. These [Prerogative Court of Canterbury wills](https://www.nationalarchives.gov.uk/help-with-your-research/research-guides/wills-1384-1858/)
are clerks' registered copies. Don't describe the handwriting as the
testator's or assume you're looking at the original parchment. Check
[PROB 10 and other courts](https://www.nationalarchives.gov.uk/help-with-your-research/research-guides/wills-or-administrations-before-1858/)
if you need the original or can't find a PCC entry.

**Baden-Württemberg.** At the [Landesarchiv](https://www.landesarchiv-bw.de/),
use *Auswanderung aus Südwestdeutschland* to identify a town of origin.
For Baden, look up the town and religious community in the
[Standesbücher](https://www.landesarchiv-bw.de/de/recherche/rechercheratgeber/59009).
These register copies cover 1810 to 1870. Compare the parents and event
date on the scan. An emigration entry alone doesn't prove arrival abroad.

**France.** Find the departmental archives for the commune. Try
`archives départementales` plus the department name, or look for
`archivesdepartementales` in the site name. Start with the *tables
décennales* and take the act number to the *état civil* register.
Read the margins. For a naturalization lead, search the *Journal officiel*
in [Gallica](https://gallica.bnf.fr/). Record the decree date separately
from the issue date and printed page.

## Eastern Europe and Israel

Write down place names in the scripts used by the issuing offices. Keep
each spelling with its source. Search a town alone before adding a surname.

**Poland.** In [Szukaj w Archiwach](https://www.szukajwarchiwach.gov.pl/),
choose the town, registry, event type and year. Check the book's own index
for an act number, then find that number on the page. It isn't the frame
number. Try [Polona](https://polona.pl/) for a contemporary map or directory.
Where an item offers IIIF, use its manifest to reopen the relevant page.

For [JewishGen](https://www.jewishgen.org/search/Global_Search.php) and
[JRI-Poland](https://jri-poland.org/signup/), the account owner searches
manually. If session storage is permitted, the owner can run
`heirloom auth login jewishgen` or `heirloom auth login jri-poland`.
Follow the [signup guide](SIGNUP-GUIDE.md). Use the index to find the
register. Credit JRI-Poland and don't republish extracts.

**Romania and Moldova.** Search *Monitorul Oficial* in
[DigiBuc](https://digibuc.ro/). If you land on a system menu, start with
[Bucharest's digital library](https://bibmet.ro/biblioteca-digitala-bucurestilor/).
Leave the year filter blank. It's been reported to drop valid hits.
Verify the printed date and issue number on the scan before quoting a
notice. In [Moldova's National Archives](https://doc.arhiva.gov.md/),
check political repression and repatriation records separately. Record
the file reference and distinguish an accusation from a finding.

**Persecution and displacement.** At [Yad Vashem](https://collections.yadvashem.org/en/names),
look for handwritten Pages of Testimony and Soviet evacuation lists. On a
testimony form, check who submitted it and how they knew the person. On an
evacuation ledger, read the destination column and adjoining rows. An
evacuation entry alone doesn't establish someone's later fate.

Try D-M Soundex for spelling variants in the [USHMM names database](https://www.ushmm.org/online/hsv/).
Then search *Lists and Sources* by town. Compare the underlying list with
[Arolsen Archives](https://arolsen-archives.org/en/archive/online-search/)
camp or displaced persons records. Two databases can index the same sheet.
Count it once. Keep sensitive details private.

**Military and partisan records.** Try Podvig Naroda for award documents
and [Partizany.by](https://partizany.by/) for partisan records. Compare
patronymic, birthplace and unit. Separate the date of an action from the
date of the award.

**Israel.** Try the National Library of Israel's [JPress](https://www.jpress.org.il/)
for a family notice. Compare the printed text with a grave location in
[Gravez](https://gravez.me/) or [BeZikaron](https://search.bezikaron.co.il/).
Check the stone itself in [BillionGraves](https://billiongraves.com/)
where a photograph is available. Copy the inscription and calendar as
written. Don't silently substitute a burial date for a death date.
