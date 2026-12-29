package eudr

import (
	"strings"
	"testing"
)

const today = "2026-12-29"

// allNo answers every self-assessment question "no".
func allNo() map[string]Answer {
	m := map[string]Answer{}
	for _, q := range RiskQuestions {
		m[q.Code] = Answer{Value: "no"}
	}
	return m
}

// allDocs records one document for each Article 2(40) area.
func allDocs() []Doc {
	var d []Doc
	for _, a := range LegalityAreas {
		d = append(d, Doc{Area: a.Code, Title: "Doc " + a.Code, Number: "N-" + a.Code, KeptAt: "file 1"})
	}
	return d
}

func goodLot() LotInput {
	return LotInput{
		Code:     "L-001",
		Supplier: Party{Name: "Made-up Timber Depot", Address: "1 Example Road", Email: "depot@example.com", Country: "IN"},
		Country:  "IN", Region: "Karnataka", Species: "Teak", Unit: "kg", Qty: "500",
		HarvestFrom: "2025-01-10", HarvestTo: "2025-02-20",
		Plots: []PlotInput{{Name: "Survey 12/3", AreaHa: "1.2", Points: "12.971599, 77.594566"}},
		Docs:  allDocs(), Risk: allNo(),
	}
}

func goodOrder() OrderInput {
	return OrderInput{
		Ref:       "PO-77",
		Buyer:     Party{Name: "Example Import GmbH", Address: "Musterstrasse 1, Berlin", Email: "buy@example.de", Country: "DE"},
		BuyerSize: "large", EUTR: "no",
		Lines: []LineInput{{Description: "Carved teak box", TradeName: "Lotus box", HS: "4420.90", Material: "wood",
			NetMassKg: "180", SuppUnits: "300 pieces", Unit: "kg", Wood: "200", Allocations: "L-001 200"}},
	}
}

// fullRegister has one complete lot and one complete order.
func fullRegister(t *testing.T) (*Register, Order) {
	t.Helper()
	r := New()
	r.Exporter = Party{Name: "Example Crafts", Address: "2 Example Lane, Mysuru", Email: "x@example.in", Country: "IN"}
	if _, err := r.SaveLot(goodLot(), today); err != nil {
		t.Fatal(err)
	}
	o, err := r.SaveOrder(goodOrder())
	if err != nil {
		t.Fatal(err)
	}
	return r, o
}

func hasFinding(a Assessment, level, text string) bool {
	for _, f := range a.Findings {
		if f.Level == level && strings.Contains(f.Text, text) {
			return true
		}
	}
	return false
}
