package eudr

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Milli is an exact quantity in thousandths of its unit (grams for kg,
// litres for m3, thousandths of a hectare for ha). No float ever holds one.
type Milli int64

var (
	plainNum    = regexp.MustCompile(`^\d+(\.\d+)?$`)
	intlGrouped = regexp.MustCompile(`^\d{1,3}(,\d{3})+(\.\d+)?$`)
	indGrouped  = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}(\.\d+)?$`)
)

// ParseMilli reads a non-negative decimal with at most three decimals. A comma
// is accepted only as a well-formed thousands separator, international
// (100,000) or Indian (1,00,000); "1,5" or "80,50" is refused, not read as 15
// or 8050. More than three decimals is refused rather than rounded.
func ParseMilli(s string) (Milli, error) {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0, fmt.Errorf("no number given")
	}
	if strings.Contains(t, ",") {
		if !intlGrouped.MatchString(t) && !indGrouped.MatchString(t) {
			return 0, fmt.Errorf("%q: a comma is read only as a thousands separator (1,000 or 1,00,000); for decimals use a point, as in 1.5", s)
		}
		t = strings.ReplaceAll(t, ",", "")
	}
	if !plainNum.MatchString(t) {
		return 0, fmt.Errorf("%q is not a number like 120 or 120.5", s)
	}
	whole, frac, _ := strings.Cut(t, ".")
	if len(frac) > 3 {
		return 0, fmt.Errorf("%q has more than three decimals; this tool keeps quantities to three decimals and will not round them", s)
	}
	frac += strings.Repeat("0", 3-len(frac))
	if len(whole) > 15 {
		return 0, fmt.Errorf("%q is too large", s)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q: %v", s, err)
	}
	f, _ := strconv.ParseInt(frac, 10, 64)
	return Milli(w*1000 + f), nil
}

// String prints the quantity with exactly three decimals, trailing zeros trimmed.
func (m Milli) String() string {
	sign := ""
	if m < 0 {
		sign, m = "-", -m
	}
	s := fmt.Sprintf("%s%d.%03d", sign, int64(m)/1000, int64(m)%1000)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}
