package eudr

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// PackFormat tags the layout a pack's fingerprint was computed over. A later
// layout gets a new tag, so packs issued under this one still read as they were.
const PackFormat = "eudr-sip-v1"

// PackTitle is printed at the head of every pack.
const PackTitle = "Supplier information pack for the EU operator — not a due diligence statement"

// PackBody is what the buyer receives.
type PackBody struct {
	Title            string       `json:"title"`
	AsOf             string       `json:"asOf"`
	Exporter         Party        `json:"exporter"`
	Order            Order        `json:"order"`
	OrderFingerprint string       `json:"orderFingerprint"`
	Start            StartVerdict `json:"start"`
	Lines            []LineResult `json:"lines"`
	Lots             []LotResult  `json:"lots"`
	OpenItems        []Finding    `json:"openItems"`
	Notices          []string     `json:"notices"`
	Sources          []Source     `json:"sources"`
}

// Pack is an issued pack. Once issued it is never changed: a correction is a
// new version that names the one it supersedes.
type Pack struct {
	Ref        string   `json:"ref"`
	Format     string   `json:"format"`
	Version    int      `json:"version"`
	OrderID    int      `json:"orderId"`
	IssuedAt   string   `json:"issuedAt"` // when the tool recorded it
	Supersedes string   `json:"supersedes,omitempty"`
	SHA256     string   `json:"sha256"`
	Body       PackBody `json:"body"`
}

// Fingerprint is the SHA-256 of a value's JSON, used to tell whether a lot or
// an order has changed since a pack carried it.
func Fingerprint(v any) string {
	raw, _ := json.Marshal(v)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// PackDigest is the fingerprint of a pack body under its format tag.
func PackDigest(format string, body PackBody) string {
	raw, _ := json.Marshal(body)
	sum := sha256.Sum256(append([]byte(format+"\n"), raw...))
	return hex.EncodeToString(sum[:])
}

// BuildBody assembles the pack from an assessment, for a draft or for issue.
func (r *Register) BuildBody(a Assessment) PackBody {
	o, _ := r.OrderByID(a.OrderID)
	b := PackBody{Title: PackTitle, AsOf: a.AsOf, Exporter: r.Exporter, Order: *o, OrderFingerprint: Fingerprint(*o),
		Start: a.Start, Lines: []LineResult{}, Lots: a.Lots, OpenItems: []Finding{}, Notices: a.Notices,
		Sources: []Source{SrcEUDR, SrcAnnexAmend, SrcDates, SrcCountry}}
	for _, l := range a.Lines {
		if l.Packed {
			b.Lines = append(b.Lines, l)
		}
	}
	for _, f := range a.Findings {
		if f.Level != Blocking {
			b.OpenItems = append(b.OpenItems, f)
		}
	}
	return b
}

// Issue records a pack for an order. It refuses while any blocking finding
// remains, when nothing on the order is covered, and unless the exporter has
// confirmed they have read every open item. now is the recording time.
func (r *Register) Issue(orderID int, confirmed bool, today, now string) (Pack, error) {
	a, err := r.Assess(orderID, today)
	if err != nil {
		return Pack{}, err
	}
	if a.NothingToPack {
		return Pack{}, fmt.Errorf("no line on order %s is covered: there is nothing to put in a pack", a.Ref)
	}
	if a.Blocking > 0 {
		return Pack{}, fmt.Errorf("order %s still has %d blocking item(s): the pack stays a draft until they are fixed", a.Ref, a.Blocking)
	}
	if !confirmed {
		return Pack{}, fmt.Errorf("tick the box to confirm you have read the %d open item(s) that will be printed in the pack", a.Open)
	}
	version, supersedes := 1, ""
	for _, p := range r.Packs {
		if p.OrderID == orderID && p.Version >= version {
			version, supersedes = p.Version+1, p.Ref
		}
	}
	body := r.BuildBody(a)
	p := Pack{Ref: fmt.Sprintf("SIP-%04d-v%d", orderID, version), Format: PackFormat, Version: version, OrderID: orderID,
		IssuedAt: now, Supersedes: supersedes, Body: body}
	p.SHA256 = PackDigest(p.Format, body)
	r.Packs = append(r.Packs, p)
	return p, nil
}

// PackByRef finds an issued pack.
func (r *Register) PackByRef(ref string) (Pack, bool) {
	for _, p := range r.Packs {
		if p.Ref == ref {
			return p, true
		}
	}
	return Pack{}, false
}

// Stale names every latest pack whose order or lots have changed since it was
// issued, so a buyer is not left holding old facts without a word.
func (r *Register) Stale() []Finding {
	latest := map[int]Pack{}
	for _, p := range r.Packs {
		if p.Version > latest[p.OrderID].Version {
			latest[p.OrderID] = p
		}
	}
	out := []Finding{}
	for _, p := range r.Packs {
		if latest[p.OrderID].Ref != p.Ref {
			continue
		}
		var changed []string
		if o, ok := r.OrderByID(p.OrderID); !ok || Fingerprint(*o) != p.Body.OrderFingerprint {
			changed = append(changed, "the order")
		}
		for _, l := range p.Body.Lots {
			if cur, ok := r.LotByID(l.Lot.ID); !ok || Fingerprint(*cur) != l.Fingerprint {
				changed = append(changed, "lot "+l.Lot.Code)
			}
		}
		if len(changed) > 0 {
			out = append(out, Finding{Open, p.Ref, fmt.Sprintf("%s was issued with older values of %s. The buyer still holds the old pack: issue a new version.", p.Ref, strings.Join(changed, ", ")), ""})
		}
	}
	return out
}
