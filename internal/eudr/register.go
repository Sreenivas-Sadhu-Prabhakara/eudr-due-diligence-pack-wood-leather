package eudr

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Party is a business or person: the exporter, a supplier, or the EU buyer.
type Party struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Email   string `json:"email"`
	Country string `json:"country"`
}

// Plot is one plot of land the wood of a lot was harvested on.
type Plot struct {
	Name        string  `json:"name"`
	AreaMilliHa Milli   `json:"areaMilliHa"` // thousandths of a hectare
	Points      []Coord `json:"points"`
}

// Doc is a reference to one legality document. The paper itself is never
// stored: KeptAt says where it is.
type Doc struct {
	Area          string `json:"area"` // a-h, Article 2(40)
	Title         string `json:"title"`
	Number        string `json:"number"`
	Issuer        string `json:"issuer"`
	Issued        string `json:"issued"`
	ValidUntil    string `json:"validUntil"`
	KeptAt        string `json:"keptAt"`
	NotApplicable bool   `json:"notApplicable"` // Title then holds the reason
}

// Answer is the exporter's answer to one self-assessment question.
type Answer struct {
	Value string `json:"value"` // "", "no", "yes", "unknown"
	Note  string `json:"note"`
}

// Lot is one batch of wood bought from one supplier.
type Lot struct {
	ID          int               `json:"id"`
	Code        string            `json:"code"`
	Supplier    Party             `json:"supplier"`
	Country     string            `json:"country"` // where the trees grew, ISO 3166 alpha-2
	Region      string            `json:"region"`
	Species     string            `json:"species"`
	Unit        string            `json:"unit"` // "kg" or "m3"
	QtyMilli    Milli             `json:"qtyMilli"`
	HarvestFrom string            `json:"harvestFrom"`
	HarvestTo   string            `json:"harvestTo"`
	Plots       []Plot            `json:"plots"`
	Docs        []Doc             `json:"docs"`
	Risk        map[string]Answer `json:"risk"`
}

// Allocation draws a quantity of one lot, in that lot's unit, into an order line.
type Allocation struct {
	LotID    int   `json:"lotId"`
	QtyMilli Milli `json:"qtyMilli"`
}

// Line is one product on an export order.
type Line struct {
	Description  string       `json:"description"`
	TradeName    string       `json:"tradeName"`
	HS           string       `json:"hs"`
	Material     string       `json:"material"`
	NetMassMilli Milli        `json:"netMassGrams"` // net mass in grams, shown as kg
	SuppUnits    string       `json:"suppUnits"`    // supplementary units, e.g. "120 pieces"
	Unit         string       `json:"unit"`         // unit of WoodMilli: "kg" or "m3"
	WoodMilli    Milli        `json:"woodMilli"`
	Allocations  []Allocation `json:"allocations"`
}

// Order is one export order to an EU buyer.
type Order struct {
	ID        int    `json:"id"`
	Ref       string `json:"ref"`
	Buyer     Party  `json:"buyer"`
	BuyerSize string `json:"buyerSize"`
	EUTR      string `json:"eutr"` // was the product under the EU Timber Regulation: yes, no, unknown
	ShipDate  string `json:"shipDate"`
	Lines     []Line `json:"lines"`
}

// Register is everything the tool keeps.
type Register struct {
	Exporter Party   `json:"exporter"`
	Lots     []Lot   `json:"lots"`
	Orders   []Order `json:"orders"`
	Packs    []Pack  `json:"packs"` // issued packs: appended, never changed or removed
	NextID   int     `json:"nextId"`
}

// New starts an empty register.
func New() *Register { return &Register{NextID: 1} }

// Normalise fills nil slices so the JSON and the interface never see null.
func (r *Register) Normalise() {
	if r.Lots == nil {
		r.Lots = []Lot{}
	}
	if r.Orders == nil {
		r.Orders = []Order{}
	}
	if r.Packs == nil {
		r.Packs = []Pack{}
	}
	if r.NextID < 1 {
		r.NextID = 1
	}
	for i, l := range r.Lots {
		if l.ID >= r.NextID {
			r.NextID = l.ID + 1
		}
		if l.Risk == nil {
			r.Lots[i].Risk = map[string]Answer{}
		}
		if l.Plots == nil {
			r.Lots[i].Plots = []Plot{}
		}
		if l.Docs == nil {
			r.Lots[i].Docs = []Doc{}
		}
	}
	for _, o := range r.Orders {
		if o.ID >= r.NextID {
			r.NextID = o.ID + 1
		}
	}
}

// Key is the form two names are compared in: case, spaces and punctuation
// removed, so "Sharma Timber" and "sharma-timber." are the same supplier.
func Key(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Lookalikes returns groups of names that differ as typed but share a Key.
func Lookalikes(names []string) [][]string {
	groups := map[string]map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if k := Key(n); k != "" {
			if groups[k] == nil {
				groups[k] = map[string]bool{}
			}
			groups[k][n] = true
		}
	}
	var out [][]string
	for _, g := range groups {
		if len(g) > 1 {
			var names []string
			for n := range g {
				names = append(names, n)
			}
			sort.Strings(names)
			out = append(out, names)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// ParseDate reads YYYY-MM-DD; "" is allowed and means not recorded.
func ParseDate(s, what string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return "", fmt.Errorf("%s %q is not a date like 2026-03-31", what, s)
	}
	return s, nil
}

// LotByID finds a lot.
func (r *Register) LotByID(id int) (*Lot, bool) {
	for i := range r.Lots {
		if r.Lots[i].ID == id {
			return &r.Lots[i], true
		}
	}
	return nil, false
}

// OrderByID finds an order.
func (r *Register) OrderByID(id int) (*Order, bool) {
	for i := range r.Orders {
		if r.Orders[i].ID == id {
			return &r.Orders[i], true
		}
	}
	return nil, false
}

// Allocated is the total drawn from a lot by every order except skipOrder,
// with the orders that draw on it. Derived each time, never stored.
func (r *Register) Allocated(lotID, skipOrder int) (Milli, []string) {
	var total Milli
	var refs []string
	for _, o := range r.Orders {
		if o.ID == skipOrder {
			continue
		}
		drew := false
		for _, l := range o.Lines {
			for _, a := range l.Allocations {
				if a.LotID == lotID {
					total += a.QtyMilli
					drew = true
				}
			}
		}
		if drew {
			refs = append(refs, o.Ref)
		}
	}
	return total, refs
}

// ---------- lots ----------

// PlotInput is a plot as the form sends it.
type PlotInput struct {
	Name   string `json:"name"`
	AreaHa string `json:"areaHa"`
	Points string `json:"points"`
}

// LotInput is a lot as the form sends it: numbers and points still as typed.
type LotInput struct {
	ID          int               `json:"id"`
	Code        string            `json:"code"`
	Supplier    Party             `json:"supplier"`
	Country     string            `json:"country"`
	Region      string            `json:"region"`
	Species     string            `json:"species"`
	Unit        string            `json:"unit"`
	Qty         string            `json:"qty"`
	HarvestFrom string            `json:"harvestFrom"`
	HarvestTo   string            `json:"harvestTo"`
	Plots       []PlotInput       `json:"plots"`
	Docs        []Doc             `json:"docs"`
	Risk        map[string]Answer `json:"risk"`
}

func trimParty(p Party) Party {
	return Party{strings.TrimSpace(p.Name), strings.TrimSpace(p.Address), strings.TrimSpace(p.Email), strings.ToUpper(strings.TrimSpace(p.Country))}
}

func validUnit(u string) bool { return u == "kg" || u == "m3" }

// SaveLot validates the input and adds or replaces the lot. today is taken by
// the caller at the moment of saving. Gaps (a missing harvest date, no plots)
// are allowed and reported by Assess; contradictions are refused here.
func (r *Register) SaveLot(in LotInput, today string) (Lot, error) {
	lot := Lot{ID: in.ID, Code: strings.TrimSpace(in.Code), Supplier: trimParty(in.Supplier),
		Country: strings.ToUpper(strings.TrimSpace(in.Country)), Region: strings.TrimSpace(in.Region),
		Species: strings.TrimSpace(in.Species), Unit: in.Unit, Risk: map[string]Answer{}}
	if lot.Code == "" || strings.ContainsAny(lot.Code, " \t") {
		return Lot{}, fmt.Errorf("give the lot a code with no spaces, such as L-014")
	}
	for _, other := range r.Lots {
		if other.ID != in.ID && Key(other.Code) == Key(lot.Code) {
			return Lot{}, fmt.Errorf("lot code %q is the same as lot %q once case and punctuation are ignored: use a different code", lot.Code, other.Code)
		}
	}
	if lot.Country != "" && (len(lot.Country) != 2 || !isUpperAlpha(lot.Country)) {
		return Lot{}, fmt.Errorf("country of production %q: use the two-letter code, such as IN or PH", in.Country)
	}
	if !validUnit(lot.Unit) {
		return Lot{}, fmt.Errorf("choose the unit the lot is measured in, kg or m3")
	}
	q, err := ParseMilli(in.Qty)
	if err != nil {
		return Lot{}, fmt.Errorf("lot quantity: %v", err)
	}
	if q == 0 {
		return Lot{}, fmt.Errorf("lot quantity must be more than nought")
	}
	lot.QtyMilli = q
	if lot.HarvestFrom, err = ParseDate(in.HarvestFrom, "harvest from"); err != nil {
		return Lot{}, err
	}
	if lot.HarvestTo, err = ParseDate(in.HarvestTo, "harvest to"); err != nil {
		return Lot{}, err
	}
	if lot.HarvestFrom != "" && lot.HarvestTo != "" && lot.HarvestFrom > lot.HarvestTo {
		return Lot{}, fmt.Errorf("harvest from %s is after harvest to %s", lot.HarvestFrom, lot.HarvestTo)
	}
	if lot.HarvestTo > today || lot.HarvestFrom > today {
		return Lot{}, fmt.Errorf("a harvest date is after today (%s): wood not yet cut cannot be in a lot", today)
	}
	lot.Plots = []Plot{}
	for i, p := range in.Plots {
		if strings.TrimSpace(p.Name+p.AreaHa+p.Points) == "" {
			continue
		}
		pl := Plot{Name: strings.TrimSpace(p.Name)}
		if pl.Name == "" {
			return Lot{}, fmt.Errorf("plot %d: give it a name, such as the survey number", i+1)
		}
		if strings.TrimSpace(p.AreaHa) != "" {
			if pl.AreaMilliHa, err = ParseMilli(p.AreaHa); err != nil {
				return Lot{}, fmt.Errorf("plot %q area: %v", pl.Name, err)
			}
		}
		if pl.Points, err = ParsePoints(p.Points); err != nil {
			return Lot{}, fmt.Errorf("plot %q: %v", pl.Name, err)
		}
		lot.Plots = append(lot.Plots, pl)
	}
	lot.Docs = []Doc{}
	for i, d := range in.Docs {
		d = Doc{Area: d.Area, Title: strings.TrimSpace(d.Title), Number: strings.TrimSpace(d.Number), Issuer: strings.TrimSpace(d.Issuer),
			Issued: d.Issued, ValidUntil: d.ValidUntil, KeptAt: strings.TrimSpace(d.KeptAt), NotApplicable: d.NotApplicable}
		if d.Title+d.Number+d.Issuer+d.KeptAt == "" && !d.NotApplicable {
			continue
		}
		if !validArea(d.Area) {
			return Lot{}, fmt.Errorf("document %d: choose which area of law it shows (Article 2(40) a to h)", i+1)
		}
		if d.Issued, err = ParseDate(d.Issued, "document issued"); err != nil {
			return Lot{}, err
		}
		if d.ValidUntil, err = ParseDate(d.ValidUntil, "document valid until"); err != nil {
			return Lot{}, err
		}
		lot.Docs = append(lot.Docs, d)
	}
	for code, a := range in.Risk {
		if !validQuestion(code) {
			return Lot{}, fmt.Errorf("unknown self-assessment question %q", code)
		}
		if a.Value != "" && a.Value != "no" && a.Value != "yes" && a.Value != "unknown" {
			return Lot{}, fmt.Errorf("answer %q to %s: choose no, yes or not known", a.Value, code)
		}
		lot.Risk[code] = Answer{a.Value, strings.TrimSpace(a.Note)}
	}

	if in.ID == 0 {
		lot.ID = r.NextID
		r.NextID++
		r.Lots = append(r.Lots, lot)
		return lot, nil
	}
	old, ok := r.LotByID(in.ID)
	if !ok {
		return Lot{}, fmt.Errorf("lot %d does not exist", in.ID)
	}
	used, refs := r.Allocated(in.ID, 0)
	if used > 0 && old.Unit != lot.Unit {
		return Lot{}, fmt.Errorf("lot %s is drawn on by %s in %s: its unit cannot change", old.Code, strings.Join(refs, ", "), old.Unit)
	}
	if used > lot.QtyMilli {
		return Lot{}, fmt.Errorf("orders %s already draw %s %s from lot %s: the quantity cannot go below that", strings.Join(refs, ", "), used, old.Unit, old.Code)
	}
	*old = lot
	return lot, nil
}

func isUpperAlpha(s string) bool {
	for _, r := range s {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

func validArea(a string) bool {
	for _, l := range LegalityAreas {
		if l.Code == a {
			return true
		}
	}
	return false
}

func validQuestion(c string) bool {
	for _, q := range RiskQuestions {
		if q.Code == c {
			return true
		}
	}
	return false
}

// DeleteLot removes a lot no order draws on and no issued pack carries.
func (r *Register) DeleteLot(id int) error {
	lot, ok := r.LotByID(id)
	if !ok {
		return fmt.Errorf("lot %d does not exist", id)
	}
	if _, refs := r.Allocated(id, 0); len(refs) > 0 {
		return fmt.Errorf("lot %s is drawn on by %s: remove it from those orders first", lot.Code, strings.Join(refs, ", "))
	}
	for _, p := range r.Packs {
		for _, l := range p.Body.Lots {
			if l.Lot.ID == id {
				return fmt.Errorf("lot %s is in the issued pack %s: it is kept so that pack can be traced", lot.Code, p.Ref)
			}
		}
	}
	for i := range r.Lots {
		if r.Lots[i].ID == id {
			r.Lots = append(r.Lots[:i], r.Lots[i+1:]...)
			break
		}
	}
	return nil
}

// ---------- orders ----------

// LineInput is a product line as the form sends it. Allocations are lines of
// "LOT-CODE quantity".
type LineInput struct {
	Description string `json:"description"`
	TradeName   string `json:"tradeName"`
	HS          string `json:"hs"`
	Material    string `json:"material"`
	NetMassKg   string `json:"netMassKg"`
	SuppUnits   string `json:"suppUnits"`
	Unit        string `json:"unit"`
	Wood        string `json:"wood"`
	Allocations string `json:"allocations"`
}

// OrderInput is an order as the form sends it.
type OrderInput struct {
	ID        int         `json:"id"`
	Ref       string      `json:"ref"`
	Buyer     Party       `json:"buyer"`
	BuyerSize string      `json:"buyerSize"`
	EUTR      string      `json:"eutr"`
	ShipDate  string      `json:"shipDate"`
	Lines     []LineInput `json:"lines"`
}

func (r *Register) lotByCode(code string) (*Lot, bool) {
	for i := range r.Lots {
		if Key(r.Lots[i].Code) == Key(code) {
			return &r.Lots[i], true
		}
	}
	return nil, false
}

// SaveOrder validates the input and adds or replaces the order. A lot can
// never be drawn past its quantity across all orders together.
func (r *Register) SaveOrder(in OrderInput) (Order, error) {
	o := Order{ID: in.ID, Ref: strings.TrimSpace(in.Ref), Buyer: trimParty(in.Buyer), BuyerSize: in.BuyerSize, EUTR: in.EUTR, Lines: []Line{}}
	if o.Ref == "" {
		return Order{}, fmt.Errorf("give the order a reference, such as the buyer's PO number")
	}
	for _, other := range r.Orders {
		if other.ID != in.ID && Key(other.Ref) == Key(o.Ref) {
			return Order{}, fmt.Errorf("order reference %q is the same as order %q once case and punctuation are ignored", o.Ref, other.Ref)
		}
	}
	if _, ok := BuyerSizes[o.BuyerSize]; !ok {
		return Order{}, fmt.Errorf("choose the EU buyer's size (or not known yet)")
	}
	if o.EUTR != "yes" && o.EUTR != "no" && o.EUTR != "unknown" {
		return Order{}, fmt.Errorf("say whether the product was under the EU Timber Regulation (or not known)")
	}
	var err error
	if o.ShipDate, err = ParseDate(in.ShipDate, "ship date"); err != nil {
		return Order{}, err
	}
	draw := map[int]Milli{}
	for i, li := range in.Lines {
		n := i + 1
		if strings.TrimSpace(li.Description+li.TradeName+li.HS+li.NetMassKg+li.Wood+li.Allocations) == "" {
			continue
		}
		l := Line{Description: strings.TrimSpace(li.Description), TradeName: strings.TrimSpace(li.TradeName),
			HS: strings.TrimSpace(li.HS), Material: li.Material, SuppUnits: strings.TrimSpace(li.SuppUnits), Unit: li.Unit, Allocations: []Allocation{}}
		if _, ok := Materials[l.Material]; !ok {
			return Order{}, fmt.Errorf("line %d: choose what the product is made of", n)
		}
		if l.HS != "" {
			if _, err := NormaliseHS(l.HS); err != nil {
				return Order{}, fmt.Errorf("line %d: %v", n, err)
			}
		}
		if strings.TrimSpace(li.NetMassKg) != "" {
			if l.NetMassMilli, err = ParseMilli(li.NetMassKg); err != nil {
				return Order{}, fmt.Errorf("line %d net mass: %v", n, err)
			}
		}
		if strings.TrimSpace(li.Wood) != "" {
			if !validUnit(l.Unit) {
				return Order{}, fmt.Errorf("line %d: choose the unit the wood used is measured in, kg or m3", n)
			}
			if l.WoodMilli, err = ParseMilli(li.Wood); err != nil {
				return Order{}, fmt.Errorf("line %d wood used: %v", n, err)
			}
		}
		for _, row := range strings.Split(li.Allocations, "\n") {
			row = strings.TrimSpace(row)
			if row == "" {
				continue
			}
			f := strings.Fields(row)
			if len(f) != 2 {
				return Order{}, fmt.Errorf("line %d lot row %q: write the lot code, a space, then the quantity, as L-014 120.5", n, row)
			}
			lot, ok := r.lotByCode(f[0])
			if !ok {
				return Order{}, fmt.Errorf("line %d: there is no lot %q", n, f[0])
			}
			if lot.Unit != l.Unit {
				return Order{}, fmt.Errorf("line %d: lot %s is measured in %s but the wood used is in %s; this tool does not convert between kg and m3", n, lot.Code, lot.Unit, unitOr(l.Unit))
			}
			q, err := ParseMilli(f[1])
			if err != nil {
				return Order{}, fmt.Errorf("line %d lot %s: %v", n, lot.Code, err)
			}
			if q == 0 {
				return Order{}, fmt.Errorf("line %d lot %s: a quantity of nought draws nothing; remove the row", n, lot.Code)
			}
			l.Allocations = append(l.Allocations, Allocation{lot.ID, q})
			draw[lot.ID] += q
		}
		o.Lines = append(o.Lines, l)
	}
	for id, q := range draw {
		lot, _ := r.LotByID(id)
		others, refs := r.Allocated(id, in.ID)
		if others+q > lot.QtyMilli {
			msg := fmt.Sprintf("lot %s holds %s %s; this order draws %s", lot.Code, lot.QtyMilli, lot.Unit, q)
			if others > 0 {
				msg += fmt.Sprintf(" and %s already draw %s", strings.Join(refs, ", "), others)
			}
			return Order{}, fmt.Errorf("%s, which is more than the lot holds", msg)
		}
	}
	if in.ID == 0 {
		o.ID = r.NextID
		r.NextID++
		r.Orders = append(r.Orders, o)
		return o, nil
	}
	old, ok := r.OrderByID(in.ID)
	if !ok {
		return Order{}, fmt.Errorf("order %d does not exist", in.ID)
	}
	*old = o
	return o, nil
}

func unitOr(u string) string {
	if u == "" {
		return "no unit"
	}
	return u
}

// DeleteOrder removes an order that has no issued pack.
func (r *Register) DeleteOrder(id int) error {
	o, ok := r.OrderByID(id)
	if !ok {
		return fmt.Errorf("order %d does not exist", id)
	}
	for _, p := range r.Packs {
		if p.OrderID == id {
			return fmt.Errorf("order %s has the issued pack %s: it is kept so that pack can be traced", o.Ref, p.Ref)
		}
	}
	for i := range r.Orders {
		if r.Orders[i].ID == id {
			r.Orders = append(r.Orders[:i], r.Orders[i+1:]...)
			break
		}
	}
	return nil
}
