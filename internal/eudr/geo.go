package eudr

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Coord is one point exactly as the user typed it, in decimal degrees. The
// strings are kept so the geolocation file carries the digits that were typed,
// with no float round trip.
type Coord struct {
	Lat string `json:"lat"`
	Lon string `json:"lon"`
}

var degree = regexp.MustCompile(`^-?\d{1,3}(\.\d+)?$`)

// ParsePoints reads one point per line, "latitude, longitude" (the order a map
// app copies them in). Tokens may be separated by a comma or spaces. A decimal
// comma ("12,971599") is refused, because it cannot be told apart from the
// separator.
func ParsePoints(text string) ([]Coord, error) {
	var out []Coord
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == ';' })
		if len(parts) == 4 {
			return nil, fmt.Errorf("line %d %q: four numbers found; use a point for decimals (12.971599, 77.594566)", i+1, line)
		}
		if len(parts) != 2 {
			return nil, fmt.Errorf("line %d %q: expected latitude and longitude, two numbers", i+1, line)
		}
		for _, p := range parts {
			if !degree.MatchString(p) {
				return nil, fmt.Errorf("line %d %q: %q is not a decimal degree like 12.971599 (degrees-minutes-seconds are not read)", i+1, line, p)
			}
		}
		out = append(out, Coord{Lat: trimZeros(parts[0]), Lon: trimZeros(parts[1])})
	}
	return out, nil
}

// trimZeros drops leading zeros of the whole degrees ("07.5" to "7.5") so the
// typed digits are also a valid JSON number in the geolocation file.
func trimZeros(s string) string {
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for len(s) > 1 && s[0] == '0' && s[1] != '.' {
		s = s[1:]
	}
	if neg {
		return "-" + s
	}
	return s
}

func decimals(s string) int {
	_, frac, ok := strings.Cut(s, ".")
	if !ok {
		return 0
	}
	return len(frac)
}

func (c Coord) floats() (float64, float64) {
	lat, _ := strconv.ParseFloat(c.Lat, 64)
	lon, _ := strconv.ParseFloat(c.Lon, 64)
	return lat, lon
}

type box struct{ latMin, latMax, lonMin, lonMax float64 }

// shortcut: rough rectangles, not borders; they catch swapped or mistyped
// points, not a point just across a border. Upgrade to boundary polygons if a
// sourced dataset is ever shipped.
var countryBoxes = map[string]box{
	"IN": {6.0, 37.5, 68.0, 97.5},
	"PH": {4.2, 21.5, 116.0, 127.0},
}

func (b box) has(lat, lon float64) bool {
	return lat >= b.latMin && lat <= b.latMax && lon >= b.lonMin && lon <= b.lonMax
}

// GeoIssue is one problem with a plot's geolocation.
type GeoIssue struct {
	Blocking bool   `json:"blocking"`
	Text     string `json:"text"`
}

// Shape is what a plot's points describe.
type Shape struct {
	Kind   string  `json:"kind"` // "point", "polygon" or "invalid"
	Ring   []Coord `json:"ring,omitempty"`
	AreaHa float64 `json:"areaHa"` // computed from the polygon; geometry, never money
}

// CheckPlot validates one plot's points against Article 2(28) and the rough
// country box. declared is the plot area in thousandths of a hectare.
func CheckPlot(points []Coord, declared Milli, country string) (Shape, []GeoIssue) {
	var issues []GeoIssue
	block := func(f string, a ...any) { issues = append(issues, GeoIssue{true, fmt.Sprintf(f, a...)}) }
	warn := func(f string, a ...any) { issues = append(issues, GeoIssue{false, fmt.Sprintf(f, a...)}) }

	if len(points) == 0 {
		block("no coordinates recorded")
		return Shape{Kind: "invalid"}, issues
	}
	if declared <= 0 {
		block("plot area not recorded: it decides whether a single point is enough (over 4 ha needs a polygon)")
	}
	b, known := countryBoxes[country]
	for i, p := range points {
		lat, lon := p.floats()
		if decimals(p.Lat) < MinDecimals || decimals(p.Lon) < MinDecimals {
			block("point %d (%s, %s) has fewer than %d decimal digits; Article 2(28) asks for at least six", i+1, p.Lat, p.Lon, MinDecimals)
		}
		if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
			block("point %d (%s, %s) is not a latitude and longitude", i+1, p.Lat, p.Lon)
			continue
		}
		if known && !b.has(lat, lon) {
			if b.has(lon, lat) {
				block("point %d (%s, %s) looks swapped: type latitude first, then longitude", i+1, p.Lat, p.Lon)
			} else {
				block("point %d (%s, %s) is outside the rough box around %s: check the digits and the country of production", i+1, p.Lat, p.Lon, country)
			}
		}
	}

	ring := points
	if len(ring) > 1 && ring[0] == ring[len(ring)-1] {
		ring = ring[:len(ring)-1]
	}
	shape := Shape{Kind: "point"}
	switch {
	case len(ring) == 1:
		if declared > PolygonOverMilliHa {
			block("the plot is %s ha, more than 4 ha, but has a single point: Article 2(28) asks for a polygon around its perimeter", declared)
		}
		return shape, issues
	case len(ring) == 2:
		block("two points are neither a point nor an outline: give one point, or at least three corners")
		return Shape{Kind: "invalid"}, issues
	}
	seen := map[Coord]bool{}
	for _, p := range ring {
		if seen[p] {
			block("the outline repeats the point %s, %s: list each corner once, in order around the plot", p.Lat, p.Lon)
			return Shape{Kind: "invalid"}, issues
		}
		seen[p] = true
	}
	if selfIntersects(ring) {
		block("the outline crosses itself: list the corners in order around the plot")
		return Shape{Kind: "invalid"}, issues
	}
	shape = Shape{Kind: "polygon", Ring: ring, AreaHa: areaHa(ring)}
	if shape.AreaHa <= 0.0001 {
		block("the outline encloses no area")
		return Shape{Kind: "invalid"}, issues
	}
	if declared > 0 {
		d := float64(declared) / 1000
		if math.Abs(shape.AreaHa-d)/d > 0.25 {
			warn("the outline encloses about %.2f ha but the plot is recorded as %s ha (more than 25%% apart, this tool's own check): one of them is wrong", shape.AreaHa, declared)
		}
	}
	return shape, issues
}

const earthRadius = 6378137.0 // metres, WGS84 semi-major axis

// areaHa is the area of a ring on the sphere, in hectares.
func areaHa(ring []Coord) float64 {
	var sum float64
	n := len(ring)
	for i := 0; i < n; i++ {
		lat1, lon1 := ring[i].floats()
		lat2, lon2 := ring[(i+1)%n].floats()
		sum += rad(lon2-lon1) * (2 + math.Sin(rad(lat1)) + math.Sin(rad(lat2)))
	}
	return math.Abs(sum*earthRadius*earthRadius/2) / 10000
}

func rad(d float64) float64 { return d * math.Pi / 180 }

func selfIntersects(ring []Coord) bool {
	n := len(ring)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if j == i+1 || (i == 0 && j == n-1) {
				continue // neighbouring edges share a corner
			}
			if segmentsCross(ring[i], ring[(i+1)%n], ring[j], ring[(j+1)%n]) {
				return true
			}
		}
	}
	return false
}

func segmentsCross(a, b, c, d Coord) bool {
	cross := func(p, q, r Coord) float64 {
		py, px := p.floats()
		qy, qx := q.floats()
		ry, rx := r.floats()
		return (qx-px)*(ry-py) - (qy-py)*(rx-px)
	}
	d1, d2 := cross(c, d, a), cross(c, d, b)
	d3, d4 := cross(a, b, c), cross(a, b, d)
	return ((d1 > 0) != (d2 > 0)) && ((d3 > 0) != (d4 > 0)) && d1 != 0 && d2 != 0 && d3 != 0 && d4 != 0
}
