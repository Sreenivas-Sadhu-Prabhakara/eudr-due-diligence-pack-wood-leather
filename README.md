# EUDR Supplier Information Pack for Wood Craft Exporters

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**: open-source tools for micro and small businesses in India and the Philippines.

The repository name still says "leather" because the catalogue fixed it before the law changed. Leather is no longer covered (see below), and the tool says so.

## What it does

A local, single-binary tool that helps an exporter of wooden goods collect the facts an EU buyer needs under the EU Deforestation Regulation, and hand them over in one pack:

- **Is my product covered?** Material and HS code in; covered, not covered, or "not in this tool's list" out, always with the rule. Leather, rattan, cane and bamboo get "not covered". The start date of the buyer's duties comes from the *buyer's* size and the product.
- **Lots of wood**: supplier, country and region of production, species, quantity (kg or m³, exact to three decimals), harvest date range, each plot with its coordinates, references to legality papers in the eight areas of Article 2(40), and a six-question risk self-assessment.
- **Export orders**: buyer details and size, product lines (description, trade name, HS code, material, net mass in kg, supplementary units, wood used), each drawing named quantities from lots.
- **Check and issue the pack**: every gap listed as blocking, open or information, each with its rule. The pack stays a draft while anything blocks. Once issued it is never changed. Changes after issue are named, and a new version names the one it replaces. You can print it, download it as JSON, and download the plots as GeoJSON.

## Who it's for

Exporters of wooden handicrafts, tableware, frames, boxes, ornaments and furniture in India and the Philippines who sell to EU buyers. It also helps leather, cane, rattan and bamboo exporters, by telling them they are out of scope.

## The named rules it implements

| Rule | What the tool does | Source (checked) |
|---|---|---|
| Delegated Regulation (EU) 2026/2102: 4101, 4104, 4107 deleted from Annex I (from 18 Sep 2026); bamboo, rattan and similar woody materials outside; 4414, ex 4419, ex 4420, ex 4421, ex 9403 stay | Scope check. Leather, rattan, cane and bamboo are "not covered". Other codes are "not in this tool's list", never "not covered". | https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=OJ:L_202602102 (2026-12-22, via the catalogue's law check) |
| Regulation (EU) 2023/1115, Art. 2(13): cut-off date 31 December 2020 | Asked as a self-assessment question. A "yes" blocks the pack. | https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=CELEX:32023R1115 (2026-12-29) |
| 2023/1115, Art. 2(28): at least six decimal digits; polygons for plots over four hectares | Blocks a point short of six decimals, and a plot over 4 ha given as a point | same (2026-12-29) |
| 2023/1115, Art. 2(40)(a)–(h): eight areas of relevant legislation | One legality row per area, or a "does not apply" row with a reason | same (2026-12-29) |
| 2023/1115, Art. 9(1)(a)–(h): information to collect (description and trade name, for wood the common and full scientific name of the species, net mass in kg, country of production, geolocation and production dates, supplier name, address and email, ...) | Each item the tool records blocks the pack while missing. Point (g), that the wood is deforestation-free, is the exporter's own self-assessment answer; the tool cannot check it | same (2026-12-29) |
| 2023/1115 Art. 38 as amended by Regulation (EU) 2025/2650: 30 Dec 2026 generally; 30 Jun 2027 for micro and small operators | Start date chosen from the buyer's size | https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=OJ:L_202502650 (2026-12-29); https://green-forum.ec.europa.eu/deforestation-regulation-implementation_en (2026-12-22) |
| Products already under the EU Timber Regulation keep 30 Dec 2026 for micro and small operators; EUTR Annex lists 4414 00 and 9403 30, 9403 40, 9403 50 00, 9403 60, 9403 90 30 (wooden furniture) | Suggests the EUTR answer from the code. The buyer confirms it. | https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=CELEX:32010R0995 (2026-12-29) |
| Implementing Regulation (EU) 2025/1093: India and the Philippines low risk | Prints the class. Any other country reads "not in this tool's data". | https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=OJ:L_202501093 (2026-12-22, via the catalogue's law check) |

Every figure above lives in one file, `internal/eudr/rules.go`, next to its source.

## Install and run

```sh
# Go 1.25 or later, standard library only
go build
./eudr-due-diligence-pack-wood-leather -addr 127.0.0.1:8080 -data ./eudr-due-diligence-pack-wood-leather-data.json
# open http://127.0.0.1:8080
go test ./...
```

**Who can read the data.** One JSON file at the `-data` path, mode 0600, so only your own user account (and the machine's administrator) can read it. It holds supplier names, emails and postal addresses, and plot locations. The tool makes no outbound network call. Downloaded files are named by pack reference only (`SIP-0002-v1.json`, `SIP-0002-v1-plots.geojson`). An empty, cut-off or foreign data file (one this tool did not write) is refused at start-up rather than opened as an empty register.

## Scope and accuracy: what it does NOT do

- **It does not produce or file the due diligence statement.** The pack is a supplier information pack for the EU operator, who files the statement in the EU Information System.
- **The GeoJSON layout is this tool's own working layout** (RFC 7946, WGS 84, longitude before latitude, property names chosen here), defined in one file, `internal/eudr/layout.go`. It is not the EU Information System's published specification. Check it before upload.
- It cannot see the land. It never says wood is deforestation-free, legal or compliant. It checks that the facts are recorded and consistent.
- The country check is a rough rectangle around India and the Philippines. It catches swapped or mistyped coordinates, not a point just across a border.
- The 25% gap between the drawn and recorded area is this tool's own warning threshold, not a legal figure.
- How products mixing wood with rattan, cane, bamboo or leather are treated is not settled here. The tool keeps them in the pack and says to ask the buyer.
- It does not convert kg and m³, or cubic feet.
- It does not check CITES (for example Dalbergia, rosewood) or the US Lacey Act. Neither was settled by the catalogue's law check.
- The simplified one-time declaration that 2025/2650 allows micro and small primary operators in low-risk countries (with a postal address in place of geolocation) applies only when that producer itself places goods on the EU market. The tool does not build it.

MIT licence. Not legal advice.
