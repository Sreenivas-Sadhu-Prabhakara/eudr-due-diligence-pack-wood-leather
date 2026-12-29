package eudr

import "testing"

// Hazard 3 (part): a typed quantity read as a different number.
func TestParseMilli(t *testing.T) {
	good := map[string]Milli{
		"0": 0, "12": 12000, "12.5": 12500, "0.125": 125, " 7 ": 7000,
		"1,000": 1000000, "100,000": 100000000, "1,00,000": 100000000,
		"12,34,567.5": 1234567500, "1,234,567.25": 1234567250,
	}
	for in, want := range good {
		got, err := ParseMilli(in)
		if err != nil || got != want {
			t.Errorf("%q: got %d %v, want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "1,5", "80,50", "1,00,00", "10,0000", ",100", "2.1255", "-3", "1e3", "12.", "abc"} {
		if _, err := ParseMilli(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func TestMilliString(t *testing.T) {
	for m, want := range map[Milli]string{0: "0", 12500: "12.5", 125: "0.125", 7000: "7", -1500: "-1.5"} {
		if got := m.String(); got != want {
			t.Errorf("%d: got %s want %s", m, got, want)
		}
	}
}
