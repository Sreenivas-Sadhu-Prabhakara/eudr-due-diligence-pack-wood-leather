package eudr

import "testing"

// Hazard 1: a leather, rattan, cane or bamboo exporter told they need a pack,
// or a wood exporter told "out" for a code the tool merely does not list.
func TestScope(t *testing.T) {
	cases := []struct {
		material, hs, want string
	}{
		{"leather", "4202.11", ScopeOut},
		{"leather", "", ScopeOut}, // no code needed to say leather is out
		{"rattan", "9401.52", ScopeOut},
		{"cane", "4602", ScopeOut},
		{"bamboo", "4419.11", ScopeOut}, // bamboo tableware: the material decides
		{"wood", "4107.12", ScopeOut},
		{"wood", "4202 92", ScopeOut},
		{"wood", "4420.10", ScopeIn},
		{"wood", "4420 10 11", ScopeIn},
		{"wood", "441400", ScopeIn},
		{"wood", "9403.60", ScopeIn},
		{"mixed", "9403.60", ScopeIn},
		{"wood", "4418.20", ScopeNotListed}, // a wood heading not in the craft list is never "out"
		{"wood", "9401.69", ScopeNotListed},
		{"other", "4420.10", ScopeUnclear},
	}
	for _, c := range cases {
		v, err := Scope(c.material, c.hs)
		if err != nil {
			t.Fatalf("%s %s: %v", c.material, c.hs, err)
		}
		if v.Status != c.want {
			t.Errorf("%s %s: got %s, want %s (%s)", c.material, c.hs, v.Status, c.want, v.Reason)
		}
		if v.Reason == "" || v.Source.URL == "" {
			t.Errorf("%s %s: a verdict must name its reason and source", c.material, c.hs)
		}
	}
	if v, _ := Scope("mixed", "9403.60"); v.Caution == "" {
		t.Error("a mixed product must carry the caution that its treatment is not settled")
	}
}

func TestScopeRefusesBadInput(t *testing.T) {
	if _, err := Scope("plastic", "4420"); err == nil {
		t.Error("an unknown material must be refused, not guessed")
	}
	for _, hs := range []string{"442", "44A0", "", "12345678901"} {
		if _, err := Scope("wood", hs); err == nil {
			t.Errorf("HS %q must be refused", hs)
		}
	}
}

func TestSuggestEUTR(t *testing.T) {
	for hs, want := range map[string]string{"4414.00": "yes", "9403 30": "yes", "9403.90.30": "yes", "4420.10": "no", "4421.99": "no", "9403": "unknown", "9403.91": "unknown", "x": "unknown"} {
		if got := SuggestEUTR(hs); got != want {
			t.Errorf("%s: got %s want %s", hs, got, want)
		}
	}
}

// Hazard 5: the start date chosen from the exporter instead of the buyer, or
// the later date shown when it is not certain to apply.
func TestStartDate(t *testing.T) {
	cases := []struct{ size, eutr, want string }{
		{"large", "no", StartGeneral},
		{"medium", "unknown", StartGeneral},
		{"small", "no", StartMicroSmall},
		{"micro", "no", StartMicroSmall},
		{"small", "yes", StartGeneral},
		{"micro", "unknown", StartGeneral},
		{"unknown", "no", StartGeneral},
	}
	for _, c := range cases {
		v, err := StartDate(c.size, c.eutr)
		if err != nil || v.Date != c.want || v.Reason == "" || len(v.Sources) == 0 {
			t.Errorf("%s/%s: got %+v %v, want %s", c.size, c.eutr, v, err, c.want)
		}
	}
	if _, err := StartDate("", "no"); err == nil {
		t.Error("a missing buyer size must be refused")
	}
	if _, err := StartDate("small", "maybe"); err == nil {
		t.Error("a bad EUTR answer must be refused")
	}
}

func TestCountry(t *testing.T) {
	for _, c := range []string{"IN", "PH"} {
		if r, ok := Country(c); !ok || r.Class != "low" || r.Source.URL == "" {
			t.Errorf("%s: %+v %v", c, r, ok)
		}
	}
	if _, ok := Country("MM"); ok {
		t.Error("a country the tool holds no class for must say so")
	}
}
