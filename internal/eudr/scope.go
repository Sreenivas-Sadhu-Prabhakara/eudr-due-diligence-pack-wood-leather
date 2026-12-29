package eudr

import (
	"fmt"
	"strings"
)

// Materials a product can be made of, as the scope question offers them.
var Materials = map[string]string{
	"wood":    "Wood",
	"mixed":   "Wood with rattan, cane, bamboo or leather parts",
	"bamboo":  "Bamboo",
	"rattan":  "Rattan",
	"cane":    "Cane",
	"leather": "Leather",
	"other":   "Something else",
}

// Scope statuses. Only "in" asks for a pack; "not-listed" and "unclear" are
// never read as "out".
const (
	ScopeIn        = "in"
	ScopeOut       = "out"
	ScopeNotListed = "not-listed"
	ScopeUnclear   = "unclear"
)

// ScopeVerdict says whether a product needs geolocation and legality facts,
// and always names the rule it came from.
type ScopeVerdict struct {
	Status  string `json:"status"`
	Code    string `json:"code"` // the HS code, digits only
	Heading string `json:"heading,omitempty"`
	Reason  string `json:"reason"`
	Caution string `json:"caution,omitempty"`
	Source  Source `json:"source"`
}

// NormaliseHS keeps the digits of an HS or CN code, so "4420.10", "4420 10"
// and "442010" are one code. It wants at least the four-digit heading.
func NormaliseHS(s string) (string, error) {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == ' ' || r == '-':
		default:
			return "", fmt.Errorf("HS code %q: only digits, points and spaces are read", s)
		}
	}
	code := b.String()
	if len(code) < 4 || len(code) > 10 {
		return "", fmt.Errorf("HS code %q: give at least the four-digit heading and at most ten digits", s)
	}
	return code, nil
}

func findHeading(list []Heading, code string) (Heading, bool) {
	for _, h := range list {
		if strings.HasPrefix(code, h.Code) {
			return h, true
		}
	}
	return Heading{}, false
}

// Scope answers the first question: does this product need an EUDR
// information pack at all?
func Scope(material, hs string) (ScopeVerdict, error) {
	if _, ok := Materials[material]; !ok {
		return ScopeVerdict{}, fmt.Errorf("choose what the product is made of")
	}
	switch material {
	case "leather":
		return ScopeVerdict{Status: ScopeOut, Reason: "Cattle hides, skins and leather (4101, 4104, 4107) were removed from Annex I on 18 September 2026, and finished leather goods were never listed. No EUDR pack is needed for a leather product.", Source: SrcAnnexAmend}, nil
	case "bamboo", "rattan", "cane":
		return ScopeVerdict{Status: ScopeOut, Reason: "The amendment states that products of bamboo, rattan and similar woody materials are outside the regulation. No EUDR pack is needed for a " + material + " product with no wood in it.", Source: SrcAnnexAmend}, nil
	}
	code, err := NormaliseHS(hs)
	if err != nil {
		return ScopeVerdict{}, err
	}
	v := ScopeVerdict{Code: code, Source: SrcAnnexAmend}
	if h, ok := findHeading(RemovedHeadings, code); ok {
		v.Status, v.Heading = ScopeOut, h.Code+" "+h.Label
		v.Reason = "Heading " + h.Code + " was deleted from Annex I on 18 September 2026."
		return v, nil
	}
	if strings.HasPrefix(code, "42") {
		v.Status = ScopeOut
		v.Reason = "Chapter 42 (articles of leather, travel goods, handbags) was never in Annex I."
		return v, nil
	}
	h, ok := findHeading(CoveredHeadings, code)
	if !ok {
		v.Status = ScopeNotListed
		v.Reason = "Heading " + code[:4] + " is not in this tool's list of wood craft headings. That does not mean it is outside the regulation: Annex I also lists other wood headings. Check Annex I as amended by 2026/2102, or ask your buyer."
		return v, nil
	}
	v.Heading = h.Code + " " + h.Label
	switch material {
	case "wood":
		v.Status = ScopeIn
		v.Reason = "Heading " + h.Code + " stays in Annex I for goods made of wood. The EU buyer will need the geolocation of every plot the wood came from and proof that it was legally produced."
	case "mixed":
		v.Status = ScopeIn
		v.Reason = "Heading " + h.Code + " stays in Annex I for goods of wood."
		v.Caution = "How a product that mixes wood with rattan, cane, bamboo or leather is treated is not settled by this tool. It treats the product as in scope so that the wood is not left out: record the lots for the wood part, and ask your buyer."
	default:
		v.Status = ScopeUnclear
		v.Reason = "Heading " + h.Code + " is covered only for goods made of wood. Say what the product is made of."
	}
	return v, nil
}

// SuggestEUTR says whether the code looks like one the 2010 EU Timber
// Regulation already covered: "yes", "no" or "unknown". It is a suggestion for
// the buyer to confirm, never the answer.
func SuggestEUTR(hs string) string {
	code, err := NormaliseHS(hs)
	if err != nil {
		return "unknown"
	}
	for _, p := range EUTRPrefixes {
		if strings.HasPrefix(code, p) {
			return "yes"
		}
	}
	for _, h := range []string{"4419", "4420", "4421"} {
		if strings.HasPrefix(code, h) {
			return "no"
		}
	}
	return "unknown"
}

// BuyerSizes are the sizes of the EU buyer (the operator), not of the exporter.
var BuyerSizes = map[string]string{
	"large":   "Large",
	"medium":  "Medium",
	"small":   "Small",
	"micro":   "Micro",
	"unknown": "Not known yet",
}

// StartVerdict is the date from which the buyer's duties apply to this product.
type StartVerdict struct {
	Date    string   `json:"date"`
	Reason  string   `json:"reason"`
	Sources []Source `json:"sources"`
}

// StartDate chooses the application date from the EU buyer's size and whether
// the product was under the EU Timber Regulation (eutr: yes, no or unknown).
// When either is unknown it gives the earlier date and says why.
func StartDate(buyerSize, eutr string) (StartVerdict, error) {
	if _, ok := BuyerSizes[buyerSize]; !ok {
		return StartVerdict{}, fmt.Errorf("choose the EU buyer's size")
	}
	if eutr != "yes" && eutr != "no" && eutr != "unknown" {
		return StartVerdict{}, fmt.Errorf("say whether the product was under the EU Timber Regulation")
	}
	src := []Source{SrcDates, SrcDatesGuide}
	switch {
	case buyerSize == "large" || buyerSize == "medium":
		return StartVerdict{StartGeneral, "The EU buyer is a large or medium business.", src}, nil
	case buyerSize == "unknown":
		return StartVerdict{StartGeneral, "The buyer's size is not known, so the earlier date is shown. Micro and small buyers may have until " + StartMicroSmall + " for products the EU Timber Regulation did not cover.", src}, nil
	case eutr == "yes":
		return StartVerdict{StartGeneral, "The buyer is micro or small, but the product was already under the EU Timber Regulation, so the later date does not apply.", append(src, SrcEUTR)}, nil
	case eutr == "unknown":
		return StartVerdict{StartGeneral, "The buyer is micro or small. Whether the product was under the EU Timber Regulation is not known, so the earlier date is shown; if it was not, the date is " + StartMicroSmall + ".", append(src, SrcEUTR)}, nil
	}
	return StartVerdict{StartMicroSmall, "The buyer is micro or small and the product was not under the EU Timber Regulation.", append(src, SrcEUTR)}, nil
}

// Country returns the class of a country of production, or ok=false when the
// tool holds no class for it.
func Country(code string) (CountryRisk, bool) {
	for _, c := range Countries {
		if c.Code == code {
			return c, true
		}
	}
	return CountryRisk{}, false
}
