package eudr

// rules.go is the ONE place this tool keeps the regulation's figures, product
// lists, dates and country classes. Every value carries the source it came from
// and the date it was checked. Nothing here was taken from memory: where a value
// could not be sourced, the tool asks the user instead of holding a figure.

// Source is a published text a rule was read from.
type Source struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Checked string `json:"checked"`
}

var (
	SrcEUDR = Source{"Regulation (EU) 2023/1115 (EU Deforestation Regulation), Articles 2 and 9",
		"https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=CELEX:32023R1115", "2026-12-29"}
	SrcAnnexAmend = Source{"Commission Delegated Regulation (EU) 2026/2102 amending Annex I",
		"https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=OJ:L_202602102", "2026-12-22"}
	SrcDates = Source{"Regulation (EU) 2025/2650 amending 2023/1115 (application dates, Article 38)",
		"https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=OJ:L_202502650", "2026-12-29"}
	SrcDatesGuide = Source{"European Commission, EUDR implementation page",
		"https://green-forum.ec.europa.eu/deforestation-regulation-implementation_en", "2026-12-22"}
	SrcCountry = Source{"Commission Implementing Regulation (EU) 2025/1093 (country classification)",
		"https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=OJ:L_202501093", "2026-12-22"}
	SrcEUTR = Source{"Regulation (EU) No 995/2010 (EU Timber Regulation), Annex",
		"https://eur-lex.europa.eu/legal-content/EN/TXT/HTML/?uri=CELEX:32010R0995", "2026-12-29"}
)

// CutOff is the deforestation cut-off date, Article 2(13) of 2023/1115.
const CutOff = "2020-12-31"

// Geolocation rules, Article 2(28) of 2023/1115.
const (
	MinDecimals = 6
	// PolygonOverMilliHa: a plot of more than four hectares needs a polygon.
	PolygonOverMilliHa = 4000 // 4.000 ha in thousandths of a hectare
)

// Application dates, Article 38 of 2023/1115 as amended by 2025/2650, read with
// the Commission's guidance on products the EU Timber Regulation already covered.
const (
	StartGeneral    = "2026-12-30" // large and medium operators; micro and small for EU Timber Regulation products
	StartMicroSmall = "2027-06-30" // other micro and small operators
)

// Heading is a four-digit HS heading this tool knows how to answer for.
type Heading struct {
	Code   string `json:"code"`
	Label  string `json:"label"`
	Source Source `json:"source"`
}

// CoveredHeadings are the wood craft headings that stay in Annex I after
// 2026/2102 ("ex": only the wooden goods in them). This is a craft list, not
// the whole Annex: a code not here is "not in this tool's list", never "out".
var CoveredHeadings = []Heading{
	{"4414", "Wooden frames for paintings, photographs, mirrors or similar objects", SrcAnnexAmend},
	{"4419", "Wooden tableware and kitchenware (ex 4419)", SrcAnnexAmend},
	{"4420", "Wooden ornaments, boxes and caskets (ex 4420)", SrcAnnexAmend},
	{"4421", "Other articles of wood (ex 4421)", SrcAnnexAmend},
	{"9403", "Wooden furniture (ex 9403)", SrcAnnexAmend},
}

// RemovedHeadings left the regulation on 18 September 2026 (2026/2102).
var RemovedHeadings = []Heading{
	{"4101", "Raw cattle hides and skins", SrcAnnexAmend},
	{"4104", "Tanned or crust cattle hides and skins", SrcAnnexAmend},
	{"4107", "Leather of cattle, further prepared", SrcAnnexAmend},
}

// EUTRPrefixes are the codes of the 2010 EU Timber Regulation Annex among the
// craft headings above (CN codes as printed in 2010). They only suggest an
// answer to "was this product under the EU Timber Regulation?": the buyer
// confirms it, because CN codes have been renumbered since.
var EUTRPrefixes = []string{"4414", "940330", "940340", "940350", "940360", "94039030"}

// CountryRisk is the class a country has in the Commission's list.
type CountryRisk struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Class  string `json:"class"`
	Listed string `json:"listed"`
	Source Source `json:"source"`
}

// Countries holds only the two countries this tool was built for. Any other
// country of production answers "not in this tool's data".
var Countries = []CountryRisk{
	{"IN", "India", "low", "Implementing Regulation (EU) 2025/1093, May 2025", SrcCountry},
	{"PH", "Philippines", "low", "Implementing Regulation (EU) 2025/1093, May 2025", SrcCountry},
}

// LegalityAreas are the eight areas of "relevant legislation of the country of
// production", Article 2(40)(a)-(h) of 2023/1115, in the regulation's words.
var LegalityAreas = []struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}{
	{"a", "Land use rights"},
	{"b", "Environmental protection"},
	{"c", "Forest-related rules, including forest management and biodiversity conservation, where directly related to wood harvesting"},
	{"d", "Third parties' rights"},
	{"e", "Labour rights"},
	{"f", "Human rights protected under international law"},
	{"g", "Free, prior and informed consent (FPIC), including as set out in the UN Declaration on the Rights of Indigenous Peoples"},
	{"h", "Tax, anti-corruption, trade and customs regulations"},
}

// RiskQuestions are the exporter's own self-assessment for each lot. Each is
// asked so that "no" is the answer the buyer hopes for; "unknown" and an
// unanswered question are open items, never a pass.
var RiskQuestions = []struct {
	Code   string `json:"code"`
	Text   string `json:"text"`
	Rule   string `json:"rule"`
	Blocks bool   `json:"blocks"` // a "yes" stops the pack being issued, not just flagged
}{
	{"deforest", "Could any wood in this lot come from land deforested, or forest degraded, after 31 December 2020?", "Art. 2(13), 2023/1115", true},
	{"mixing", "Has any of this lot been mixed with wood of unknown origin or from another plot not listed here?", "Art. 10(2), 2023/1115", true},
	{"chain", "Is there any step between the plot and you that you cannot back with a document?", "Art. 9(1)(e) and 10(2), 2023/1115", false},
	{"claims", "Is there any claim by indigenous peoples, local communities or other third parties over the plot?", "Art. 2(40)(d) and (g), 2023/1115", false},
	{"fraud", "Do you have any reason to doubt that a document for this lot is genuine or was lawfully issued?", "Art. 10(2), 2023/1115", false},
	{"sanctions", "Is the supplier, the plot owner or the country subject to UN Security Council or EU sanctions?", "Art. 10(2), 2023/1115", true},
}
