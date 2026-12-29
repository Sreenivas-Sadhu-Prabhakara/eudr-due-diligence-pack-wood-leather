package eudr

import (
	"fmt"
	"sort"
	"strings"
)

// Finding levels. A blocking finding stops the pack being issued; an open one
// is printed in the pack for the buyer to see; info is context.
const (
	Blocking = "blocking"
	Open     = "open"
	Info     = "info"
)

// Finding is one thing the assessment found, with the rule behind it.
type Finding struct {
	Level string `json:"level"`
	Where string `json:"where"`
	Text  string `json:"text"`
	Rule  string `json:"rule"`
}

// LineResult is one order line with its scope and how much of its wood lots cover.
type LineResult struct {
	Number    int          `json:"number"`
	Line      Line         `json:"line"`
	Scope     ScopeVerdict `json:"scope"`
	ScopeErr  string       `json:"scopeError,omitempty"`
	Allocated Milli        `json:"allocatedMilli"`
	Packed    bool         `json:"packed"` // carried into the pack
}

// LotResult is one lot drawn on by a packed line, with what its plots describe.
type LotResult struct {
	Lot         Lot          `json:"lot"`
	Shapes      []Shape      `json:"shapes"`
	CountryRisk *CountryRisk `json:"countryRisk"`
	Fingerprint string       `json:"fingerprint"`
}

// Assessment is the whole check of one order.
type Assessment struct {
	OrderID       int          `json:"orderId"`
	Ref           string       `json:"ref"`
	AsOf          string       `json:"asOf"`
	Start         StartVerdict `json:"start"`
	Lines         []LineResult `json:"lines"`
	Lots          []LotResult  `json:"lots"`
	Findings      []Finding    `json:"findings"`
	Blocking      int          `json:"blocking"`
	Open          int          `json:"open"`
	NothingToPack bool         `json:"nothingToPack"`
	Notices       []string     `json:"notices"`
}

// Notices printed on every assessment and pack.
var Notices = []string{
	"This is a supplier information pack for the EU operator (your buyer). It is not a due diligence statement: the operator files that statement in the EU Information System, using facts like these.",
	"This tool checks that the facts are recorded and hang together. It cannot see the land: it does not and cannot confirm that any wood is deforestation-free or legally produced.",
	"CITES permits (for example for rosewood) and the US Lacey Act are separate rules this tool does not check.",
}

// Assess checks one order as of today (YYYY-MM-DD, taken by the caller).
func (r *Register) Assess(orderID int, today string) (Assessment, error) {
	o, ok := r.OrderByID(orderID)
	if !ok {
		return Assessment{}, fmt.Errorf("order %d does not exist", orderID)
	}
	a := Assessment{OrderID: o.ID, Ref: o.Ref, AsOf: today, Lines: []LineResult{}, Lots: []LotResult{}, Findings: []Finding{}, Notices: Notices}
	add := func(level, where, rule, f string, args ...any) {
		a.Findings = append(a.Findings, Finding{level, where, fmt.Sprintf(f, args...), rule})
	}

	start, err := StartDate(o.BuyerSize, o.EUTR)
	if err != nil {
		add(Blocking, "Order", "Art. 38, 2023/1115 as amended", "%v", err)
	}
	a.Start = start
	if o.BuyerSize == "unknown" {
		add(Open, "Order", "Art. 38, 2023/1115 as amended", "The EU buyer's size is not recorded, so the start date shown is the earlier one.")
	}

	partyGaps(add, "Exporter (you)", r.Exporter, "Art. 9(1)(e), 2023/1115: the operator records who supplied the goods")
	partyGaps(add, "EU buyer", o.Buyer, "the pack names who it is for")

	if len(o.Lines) == 0 {
		add(Blocking, "Order", "Art. 9(1)(a), 2023/1115", "The order has no product lines.")
	}
	used := map[int]bool{}
	for i, l := range o.Lines {
		lr := LineResult{Number: i + 1, Line: l}
		where := fmt.Sprintf("Line %d", i+1)
		v, err := Scope(l.Material, l.HS)
		if err != nil {
			lr.ScopeErr = err.Error()
			add(Blocking, where, "Annex I, 2023/1115 as amended by 2026/2102", "Scope cannot be decided: %v.", err)
		}
		lr.Scope = v
		for _, al := range l.Allocations {
			lr.Allocated += al.QtyMilli
		}
		switch v.Status {
		case ScopeOut:
			add(Info, where, v.Source.Title, "Not covered, so it is left out of the pack: %s", v.Reason)
		case ScopeUnclear:
			add(Blocking, where, v.Source.Title, "%s", v.Reason)
		case ScopeNotListed:
			add(Open, where, v.Source.Title, "%s The line is kept in the pack so nothing is left out.", v.Reason)
		}
		if v.Caution != "" {
			add(Open, where, v.Source.Title, "%s", v.Caution)
		}
		lr.Packed = err == nil && (v.Status == ScopeIn || v.Status == ScopeNotListed || v.Status == ScopeUnclear)
		if lr.Packed {
			lineGaps(add, where, l, lr.Allocated)
			for _, al := range l.Allocations {
				used[al.LotID] = true
			}
		}
		a.Lines = append(a.Lines, lr)
	}
	packed := 0
	for _, lr := range a.Lines {
		if lr.Packed {
			packed++
		}
	}
	if len(o.Lines) > 0 && packed == 0 {
		a.NothingToPack = true
		add(Info, "Order", SrcAnnexAmend.Title, "No line on this order is covered: no EUDR information pack is needed for it.")
	}

	var ids []int
	for id := range used {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		lot, ok := r.LotByID(id)
		if !ok {
			add(Blocking, "Order", "Art. 9(1)(d), 2023/1115", "A line draws on lot %d, which no longer exists.", id)
			continue
		}
		a.Lots = append(a.Lots, r.assessLot(add, *lot, today))
	}

	for _, f := range a.Findings {
		switch f.Level {
		case Blocking:
			a.Blocking++
		case Open:
			a.Open++
		}
	}
	return a, nil
}

type adder func(level, where, rule, f string, args ...any)

func partyGaps(add adder, who string, p Party, rule string) {
	var miss []string
	if p.Name == "" {
		miss = append(miss, "name")
	}
	if p.Address == "" {
		miss = append(miss, "postal address")
	}
	if p.Email == "" {
		miss = append(miss, "email address")
	} else if !strings.Contains(p.Email, "@") {
		miss = append(miss, "a valid email address")
	}
	if len(miss) > 0 {
		add(Blocking, who, rule, "Missing: %s.", strings.Join(miss, ", "))
	}
}

func lineGaps(add adder, where string, l Line, allocated Milli) {
	if l.Description == "" || l.TradeName == "" {
		add(Blocking, where, "Art. 9(1)(a), 2023/1115", "Give the product description and its trade name.")
	}
	if l.NetMassMilli == 0 {
		add(Blocking, where, "Art. 9(1)(b), 2023/1115: quantity in kilograms of net mass", "Net mass in kg is not recorded.")
	}
	if l.WoodMilli == 0 {
		add(Blocking, where, "Art. 9(1)(d), 2023/1115", "The wood used for this line is not recorded, so the tool cannot tell whether the lots cover it.")
		return
	}
	switch {
	case allocated == 0:
		add(Blocking, where, "Art. 9(1)(d), 2023/1115: geolocation of all plots", "No lot is linked: the plots this wood came from are unknown.")
	case allocated < l.WoodMilli:
		add(Blocking, where, "Art. 9(1)(d), 2023/1115: geolocation of all plots",
			"The line uses %s %s of wood but lots cover only %s %s: %s %s has no plot behind it.", l.WoodMilli, l.Unit, allocated, l.Unit, l.WoodMilli-allocated, l.Unit)
	case allocated > l.WoodMilli:
		add(Open, where, "Art. 9(1)(d), 2023/1115",
			"Lots linked (%s %s) are more than the wood used (%s %s). Every plot linked is listed in the pack; draw only what was used.", allocated, l.Unit, l.WoodMilli, l.Unit)
	}
}

func (r *Register) assessLot(add adder, lot Lot, today string) LotResult {
	where := "Lot " + lot.Code
	lr := LotResult{Lot: lot, Shapes: []Shape{}, Fingerprint: Fingerprint(lot)}

	partyGaps(add, where+" supplier", lot.Supplier, "Art. 9(1)(e), 2023/1115")
	if strings.TrimSpace(lot.Species) == "" {
		add(Blocking, where, "Art. 9(1)(a), 2023/1115: for wood, the common name of the species and their full scientific name", "The tree species is not recorded: give its common and full scientific name, such as teak (Tectona grandis).")
	}

	if total, refs := r.Allocated(lot.ID, 0); total > lot.QtyMilli {
		add(Blocking, where, "Art. 9(1)(d), 2023/1115", "Orders %s draw %s %s but the lot holds %s %s.", strings.Join(refs, ", "), total, lot.Unit, lot.QtyMilli, lot.Unit)
	}

	if lot.Country == "" {
		add(Blocking, where, "Art. 9(1)(c), 2023/1115", "The country of production (where the trees grew) is not recorded.")
	} else if c, ok := Country(lot.Country); ok {
		lr.CountryRisk = &c
		add(Info, where, c.Listed, "%s is classed %s risk. The buyer may use simplified due diligence, but must still collect all of this information, plot locations included.", c.Name, c.Class)
	} else {
		add(Open, where, SrcCountry.Title, "Country %s: its risk class is not in this tool's data. Check Implementing Regulation (EU) 2025/1093.", lot.Country)
	}

	if lot.HarvestFrom == "" || lot.HarvestTo == "" {
		add(Blocking, where, "Art. 9(1)(d), 2023/1115: date or time range of production", "The harvest date range is not complete.")
	} else if lot.HarvestTo > today {
		add(Blocking, where, "Art. 9(1)(d), 2023/1115", "The harvest ends %s, after today.", lot.HarvestTo)
	}

	if len(lot.Plots) == 0 {
		add(Blocking, where, "Art. 9(1)(d), 2023/1115: geolocation of all plots", "No plot is recorded.")
	}
	for _, p := range lot.Plots {
		shape, issues := CheckPlot(p.Points, p.AreaMilliHa, lot.Country)
		lr.Shapes = append(lr.Shapes, shape)
		for _, is := range issues {
			level := Open
			if is.Blocking {
				level = Blocking
			}
			add(level, where+", plot "+p.Name, "Art. 2(28), 2023/1115", "%s", strings.ToUpper(is.Text[:1])+is.Text[1:]+".")
		}
	}

	covered := map[string]bool{}
	for i, d := range lot.Docs {
		covered[d.Area] = true
		label := d.Title
		if label == "" {
			label = fmt.Sprintf("document %d", i+1)
		}
		if d.NotApplicable {
			if d.Title == "" {
				add(Blocking, where, "Art. 9(1)(h), 2023/1115", "A not-applicable row for area (%s) gives no reason.", d.Area)
			}
			continue
		}
		if d.ValidUntil != "" && lot.HarvestFrom != "" && d.ValidUntil < lot.HarvestFrom {
			add(Open, where, "Art. 9(1)(h), 2023/1115", "%s was valid until %s, before the harvest began on %s.", label, d.ValidUntil, lot.HarvestFrom)
		}
		if d.Issued != "" && lot.HarvestTo != "" && d.Issued > lot.HarvestTo && d.Area == "c" {
			add(Open, where, "Art. 9(1)(h), 2023/1115", "%s was issued %s, after the harvest ended on %s. That is usual for a transport paper such as a transit pass; if it is the felling or harvesting permit, the date needs explaining.", label, d.Issued, lot.HarvestTo)
		}
	}
	if len(lot.Docs) == 0 {
		add(Blocking, where, "Art. 9(1)(h), 2023/1115", "No legality document is recorded.")
	} else {
		for _, area := range LegalityAreas {
			if !covered[area.Code] {
				add(Open, where, "Art. 2(40)("+area.Code+"), 2023/1115", "No document, and no reason why none applies, for: %s.", area.Label)
			}
		}
	}

	for _, q := range RiskQuestions {
		ans := lot.Risk[q.Code]
		switch ans.Value {
		case "":
			add(Open, where, q.Rule, "Not answered: %s", q.Text)
		case "unknown":
			add(Open, where, q.Rule, "Answered \"not known\": %s", q.Text)
		case "yes":
			level := Open
			if q.Blocks {
				level = Blocking
			}
			add(level, where, q.Rule, "Answered yes: %s %s", q.Text, ans.Note)
		}
	}
	return lr
}
