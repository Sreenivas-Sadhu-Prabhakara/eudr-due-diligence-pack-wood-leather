package eudr

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCompleteOrderHasNoBlockingItems(t *testing.T) {
	r, o := fullRegister(t)
	a, err := r.Assess(o.ID, today)
	if err != nil {
		t.Fatal(err)
	}
	if a.Blocking != 0 {
		t.Fatalf("a complete order must not block: %+v", a.Findings)
	}
	if a.Start.Date != StartGeneral || len(a.Lots) != 1 || !a.Lines[0].Packed {
		t.Errorf("got %+v", a)
	}
	if !hasFinding(a, Info, "low risk") {
		t.Error("an Indian lot must carry the low-risk class with its source")
	}
}

// Hazard 3: wood on the order with no lot behind it, or a lot drawn twice.
func TestCoverage(t *testing.T) {
	r, o := fullRegister(t)
	in := goodOrder()
	in.ID = o.ID
	in.Lines[0].Wood = "260"
	if _, err := r.SaveOrder(in); err != nil {
		t.Fatal(err)
	}
	a, _ := r.Assess(o.ID, today)
	if !hasFinding(a, Blocking, "60 kg has no plot behind it") {
		t.Errorf("an uncovered remainder must block and say how much: %+v", a.Findings)
	}
	in.Lines[0].Wood = "150"
	r.SaveOrder(in)
	a, _ = r.Assess(o.ID, today)
	if a.Blocking != 0 || !hasFinding(a, Open, "more than the wood used") {
		t.Errorf("over-linking is an open item, not a block: %+v", a.Findings)
	}
	in.Lines[0].Allocations = ""
	r.SaveOrder(in)
	a, _ = r.Assess(o.ID, today)
	if !hasFinding(a, Blocking, "No lot is linked") {
		t.Errorf("no lot must block: %+v", a.Findings)
	}
}

func TestLotCannotBeOverdrawnAcrossOrders(t *testing.T) {
	r, _ := fullRegister(t)
	second := goodOrder()
	second.Ref = "PO-78"
	second.Lines[0].Allocations = "l-001 301" // look-alike code, case differs
	if _, err := r.SaveOrder(second); err == nil || !strings.Contains(err.Error(), "PO-77 already draw 200") {
		t.Errorf("500 kg lot, 200 drawn, 301 more must be refused naming PO-77: %v", err)
	}
	second.Lines[0].Allocations = "L-001 300"
	if _, err := r.SaveOrder(second); err != nil {
		t.Errorf("exactly the remainder is allowed: %v", err)
	}
	lot := goodLot()
	lot.ID = r.Lots[0].ID
	lot.Qty = "499.999"
	if _, err := r.SaveLot(lot, today); err == nil {
		t.Error("lowering a lot below what orders draw must be refused")
	}
	lot.Qty = "500"
	lot.Unit = "m3"
	if _, err := r.SaveLot(lot, today); err == nil {
		t.Error("changing the unit of a drawn lot must be refused")
	}
	if err := r.DeleteLot(lot.ID); err == nil {
		t.Error("a drawn lot must not be deleted")
	}
	// A file edited by hand to overdraw is still caught by the assessment.
	r.Lots[0].QtyMilli = 100000
	a, _ := r.Assess(r.Orders[0].ID, today)
	if !hasFinding(a, Blocking, "the lot holds 100 kg") {
		t.Errorf("overdraw must block: %+v", a.Findings)
	}
}

func TestOrderInputRefusals(t *testing.T) {
	r, _ := fullRegister(t)
	for name, mutate := range map[string]func(*OrderInput){
		"unknown lot":  func(o *OrderInput) { o.Lines[0].Allocations = "L-999 10" },
		"unit differs": func(o *OrderInput) { o.Lines[0].Unit = "m3" },
		"bad qty":      func(o *OrderInput) { o.Lines[0].Allocations = "L-001 1,5" },
		"zero draw":    func(o *OrderInput) { o.Lines[0].Allocations = "L-001 0" },
		"bad row":      func(o *OrderInput) { o.Lines[0].Allocations = "L-001" },
		"dup ref":      func(o *OrderInput) { o.Ref = "po 77" },
		"no material":  func(o *OrderInput) { o.Lines[0].Material = "" },
		"no size":      func(o *OrderInput) { o.BuyerSize = "" },
		"bad hs":       func(o *OrderInput) { o.Lines[0].HS = "44" },
	} {
		in := goodOrder()
		mutate(&in)
		if _, err := r.SaveOrder(in); err == nil {
			t.Errorf("%s: must be refused", name)
		}
	}
}

func TestLotInputRefusals(t *testing.T) {
	r, _ := fullRegister(t)
	for name, mutate := range map[string]func(*LotInput){
		"dup code":       func(l *LotInput) { l.Code = "l001" },
		"future harvest": func(l *LotInput) { l.HarvestTo = "2026-12-30" },
		"reversed dates": func(l *LotInput) { l.HarvestFrom = "2025-03-01" },
		"bad unit":       func(l *LotInput) { l.Unit = "cft" },
		"zero qty":       func(l *LotInput) { l.Qty = "0" },
		"bad country":    func(l *LotInput) { l.Country = "India" },
		"decimal comma":  func(l *LotInput) { l.Plots[0].Points = "12,971599, 77,594566" },
		"doc no area":    func(l *LotInput) { l.Docs = []Doc{{Title: "Transit pass"}} },
		"bad answer":     func(l *LotInput) { l.Risk = map[string]Answer{"deforest": {Value: "maybe"}} },
		"bad question":   func(l *LotInput) { l.Risk = map[string]Answer{"x": {Value: "no"}} },
	} {
		in := goodLot()
		in.Code = "L-002"
		mutate(&in)
		if _, err := r.SaveLot(in, today); err == nil {
			t.Errorf("%s: must be refused", name)
		}
	}
}

// Hazard 4: an unanswered or "not known" question read as a pass, or a pack
// that reads as a verdict of compliance.
func TestUnansweredIsNeverAPass(t *testing.T) {
	r, o := fullRegister(t)
	lot := goodLot()
	lot.ID = r.Lots[0].ID
	lot.Risk = map[string]Answer{"deforest": {Value: "unknown"}}
	if _, err := r.SaveLot(lot, today); err != nil {
		t.Fatal(err)
	}
	a, _ := r.Assess(o.ID, today)
	if !hasFinding(a, Open, "Answered \"not known\"") || !hasFinding(a, Open, "Not answered: Has any of this lot been mixed") {
		t.Errorf("not known and unanswered must be open items: %+v", a.Findings)
	}
	if a.Open < len(RiskQuestions) {
		t.Errorf("every unanswered question counts: %d open", a.Open)
	}
	lot.Risk = allNo()
	lot.Risk["deforest"] = Answer{Value: "yes", Note: "part of plot cleared 2022"}
	r.SaveLot(lot, today)
	a, _ = r.Assess(o.ID, today)
	if !hasFinding(a, Blocking, "cleared 2022") {
		t.Errorf("possible deforestation must block: %+v", a.Findings)
	}
	lot.Risk = allNo()
	lot.Risk["claims"] = Answer{Value: "yes"}
	r.SaveLot(lot, today)
	a, _ = r.Assess(o.ID, today)
	if a.Blocking != 0 || !hasFinding(a, Open, "Answered yes") {
		t.Errorf("a third-party claim is printed for the buyer, not blocked: %+v", a.Findings)
	}
}

func TestGapsBlock(t *testing.T) {
	r := New()
	lot := goodLot()
	lot.Supplier.Email = ""
	lot.HarvestFrom, lot.HarvestTo = "", ""
	lot.Plots = nil
	lot.Docs = nil
	if _, err := r.SaveLot(lot, today); err != nil {
		t.Fatal(err)
	}
	in := goodOrder()
	in.Lines[0].NetMassKg = ""
	in.Lines[0].TradeName = ""
	o, err := r.SaveOrder(in)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := r.Assess(o.ID, today)
	for _, want := range []string{"email address", "harvest date range", "No plot", "No legality document", "Net mass", "trade name"} {
		if !hasFinding(a, Blocking, want) {
			t.Errorf("missing %q must block: %+v", want, a.Findings)
		}
	}
	exporterBlocks := false
	for _, f := range a.Findings {
		exporterBlocks = exporterBlocks || (f.Where == "Exporter (you)" && f.Level == Blocking)
	}
	if !exporterBlocks {
		t.Error("missing exporter details must block")
	}
}

func TestLegalityAreas(t *testing.T) {
	r, o := fullRegister(t)
	lot := goodLot()
	lot.ID = r.Lots[0].ID
	lot.Docs = []Doc{
		{Area: "c", Title: "Felling permit", Issued: "2025-03-01", ValidUntil: "2024-12-31"},
		{Area: "e", NotApplicable: true},
	}
	if _, err := r.SaveLot(lot, today); err != nil {
		t.Fatal(err)
	}
	a, _ := r.Assess(o.ID, today)
	if !hasFinding(a, Open, "before the harvest began") || !hasFinding(a, Open, "after the harvest ended") {
		t.Errorf("a permit expired before, or issued after, the harvest must be flagged: %+v", a.Findings)
	}
	if !hasFinding(a, Blocking, "gives no reason") {
		t.Error("a not-applicable row with no reason must block")
	}
	if !hasFinding(a, Open, "Land use rights") || hasFinding(a, Open, "for: Forest-related") {
		t.Errorf("areas with no document must be listed, covered ones not: %+v", a.Findings)
	}
}

// Hazard 1 inside an order: a leather or rattan line is not packed, and an
// all-leather order needs no pack at all.
func TestOutOfScopeLinesLeftOut(t *testing.T) {
	r, _ := fullRegister(t)
	in := goodOrder()
	in.Ref = "PO-80"
	in.Lines = []LineInput{
		{Description: "Leather bag", TradeName: "Tote", HS: "4202.21", Material: "leather", NetMassKg: "20"},
		{Description: "Rattan chair", TradeName: "Lounge", HS: "9401.52", Material: "rattan", NetMassKg: "40"},
	}
	o, err := r.SaveOrder(in)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := r.Assess(o.ID, today)
	if !a.NothingToPack || a.Lines[0].Packed || a.Lines[1].Packed {
		t.Errorf("out-of-scope lines must not be packed: %+v", a)
	}
	if _, err := r.Issue(o.ID, true, today, "now"); err == nil {
		t.Error("an order with nothing covered must not get a pack")
	}
}

// Hazard 5: imported timber recorded under another country gets no low-risk class.
func TestOtherCountryNotInData(t *testing.T) {
	r, o := fullRegister(t)
	lot := goodLot()
	lot.ID = r.Lots[0].ID
	lot.Country = "GH"
	lot.Plots[0].Points = "6.688500, -1.624400"
	if _, err := r.SaveLot(lot, today); err != nil {
		t.Fatal(err)
	}
	a, _ := r.Assess(o.ID, today)
	if !hasFinding(a, Open, "not in this tool's data") || hasFinding(a, Info, "low risk") {
		t.Errorf("a country outside the data must say so, never low risk: %+v", a.Findings)
	}
	if a.Lots[0].CountryRisk != nil {
		t.Error("no class may be attached")
	}
}

func TestNoVerdictWords(t *testing.T) {
	r, o := fullRegister(t)
	a, _ := r.Assess(o.ID, today)
	raw, _ := json.Marshal(r.BuildBody(a))
	low := strings.ToLower(string(raw))
	for _, w := range []string{"compliant", "certified", "approved", "verified deforestation-free", "tamper"} {
		if strings.Contains(low, w) {
			t.Errorf("the pack must not say %q", w)
		}
	}
	if !strings.Contains(string(raw), "not a due diligence statement") {
		t.Error("the pack must say it is not the due diligence statement")
	}
}

// ---------- found in review ----------

func TestMissingSpeciesBlocksThePack(t *testing.T) {
	r, o := fullRegister(t)
	in := goodLot()
	in.ID, in.Species = 1, "  "
	if _, err := r.SaveLot(in, today); err != nil {
		t.Fatal(err)
	}
	a, _ := r.Assess(o.ID, today)
	if a.Blocking != 1 || !hasFinding(a, Blocking, "species is not recorded") {
		t.Fatalf("Art. 9(1)(a) asks for the species of wood; blocking %d, findings %+v", a.Blocking, a.Findings)
	}
	if _, err := r.Issue(o.ID, true, today, "2026-12-29T10:00:00Z"); err == nil {
		t.Fatal("a pack with no species was issued")
	}
}

func TestTransportPaperAfterHarvestIsNotCalledAPermit(t *testing.T) {
	r, o := fullRegister(t)
	in := goodLot()
	in.ID = 1
	in.Docs[2] = Doc{Area: "c", Title: "Transit pass", Issued: "2025-02-25", KeptAt: "file 1"} // harvest ended 2025-02-20
	if _, err := r.SaveLot(in, today); err != nil {
		t.Fatal(err)
	}
	a, _ := r.Assess(o.ID, today)
	if !hasFinding(a, Open, "usual for a transport paper") || hasFinding(a, Open, "a harvesting permit dated after the felling") {
		t.Fatalf("findings %+v", a.Findings)
	}
}
