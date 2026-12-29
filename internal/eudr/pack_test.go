package eudr

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIssueRefusesDraftsAndUnconfirmed(t *testing.T) {
	r, o := fullRegister(t)
	if _, err := r.Issue(o.ID, false, today, "t1"); err == nil {
		t.Error("issue without confirming the open items must be refused")
	}
	r.Exporter.Email = ""
	if _, err := r.Issue(o.ID, true, today, "t1"); err == nil || !strings.Contains(err.Error(), "blocking") {
		t.Errorf("issue with a blocking item must be refused: %v", err)
	}
	if len(r.Packs) != 0 {
		t.Error("a refused issue must record nothing")
	}
}

// Hazard 6: a pack issued, then a lot changed, and the buyer left with the old facts.
func TestVersionsAndStaleness(t *testing.T) {
	r, o := fullRegister(t)
	p1, err := r.Issue(o.ID, true, today, "2026-12-29T10:00:00+05:30")
	if err != nil {
		t.Fatal(err)
	}
	if p1.Ref != "SIP-0002-v1" || p1.Version != 1 || p1.Supersedes != "" || len(p1.SHA256) != 64 {
		t.Errorf("got %+v", p1)
	}
	if p1.SHA256 != PackDigest(PackFormat, p1.Body) {
		t.Error("the fingerprint must recompute from the body")
	}
	if len(r.Stale()) != 0 {
		t.Errorf("nothing changed yet: %+v", r.Stale())
	}

	lot := goodLot()
	lot.ID = r.Lots[0].ID
	lot.HarvestTo = "2025-02-28"
	if _, err := r.SaveLot(lot, today); err != nil {
		t.Fatal(err)
	}
	stale := r.Stale()
	if len(stale) != 1 || !strings.Contains(stale[0].Text, "lot L-001") {
		t.Fatalf("an edited lot must name the pack that carries old values: %+v", stale)
	}
	if r.Packs[0].Body.Lots[0].Lot.HarvestTo != "2025-02-20" {
		t.Error("the issued pack must keep the values it was issued with")
	}

	p2, err := r.Issue(o.ID, true, today, "2026-12-29T11:00:00+05:30")
	if err != nil {
		t.Fatal(err)
	}
	if p2.Ref != "SIP-0002-v2" || p2.Supersedes != p1.Ref {
		t.Errorf("a reissue must be a new version naming the old: %+v", p2)
	}
	if len(r.Stale()) != 0 {
		t.Errorf("the new version carries the new values: %+v", r.Stale())
	}
	if got, _ := r.PackByRef(p1.Ref); got.SHA256 != p1.SHA256 {
		t.Error("v1 must be unchanged by v2")
	}
	if err := r.DeleteOrder(o.ID); err == nil {
		t.Error("an order with an issued pack must not be deleted")
	}
	in := goodOrder()
	in.ID = o.ID
	in.Lines[0].Allocations = ""
	r.SaveOrder(in)
	if err := r.DeleteLot(r.Lots[0].ID); err == nil || !strings.Contains(err.Error(), "issued pack") {
		t.Errorf("a lot in an issued pack must not be deleted: %v", err)
	}
}

func TestFingerprintSurvivesFileRoundTrip(t *testing.T) {
	r, o := fullRegister(t)
	if _, err := r.Issue(o.ID, true, today, "t"); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(r)
	back := New()
	if err := json.Unmarshal(raw, back); err != nil {
		t.Fatal(err)
	}
	back.Normalise()
	if s := back.Stale(); len(s) != 0 {
		t.Errorf("saving and loading must not make a pack look stale: %+v", s)
	}
	if p := back.Packs[0]; PackDigest(p.Format, p.Body) != p.SHA256 {
		t.Error("the pack fingerprint must recompute after a round trip")
	}
}

func TestLookalikes(t *testing.T) {
	got := Lookalikes([]string{"Sharma Timber", "sharma-timber.", "Rao Woods", "Sharma Timber", "Rao  Woods", ""})
	if len(got) != 2 || len(got[0]) != 2 || got[0][0] != "Rao  Woods" {
		t.Errorf("got %v", got)
	}
}
