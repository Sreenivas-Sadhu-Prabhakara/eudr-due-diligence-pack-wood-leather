package eudr

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// Hazard 2: a geolocation that is wrong but accepted.
func TestParsePoints(t *testing.T) {
	pts, err := ParsePoints("12.971599, 77.594566\n\n  12.971700 77.594700  \n07.100000,-0.500000")
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 3 || pts[0] != (Coord{"12.971599", "77.594566"}) || pts[2] != (Coord{"7.100000", "-0.500000"}) {
		t.Fatalf("got %+v", pts)
	}
	for _, bad := range []string{
		"12,971599, 77,594566", // decimal commas: four numbers
		"12,971599 77,594566",
		"12°58'17\" N, 77°35'40\" E",
		"12.971599",
		"12.9.1, 77.5",
	} {
		if _, err := ParsePoints(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func blocking(issues []GeoIssue, text string) bool {
	for _, is := range issues {
		if is.Blocking && strings.Contains(is.Text, text) {
			return true
		}
	}
	return false
}

func TestCheckPlotPoint(t *testing.T) {
	if _, iss := CheckPlot([]Coord{{"12.971599", "77.594566"}}, 1200, "IN"); len(iss) != 0 {
		t.Errorf("a good point under 4 ha: %+v", iss)
	}
	if _, iss := CheckPlot([]Coord{{"12.97", "77.594566"}}, 1200, "IN"); !blocking(iss, "six") {
		t.Errorf("fewer than six decimals must block: %+v", iss)
	}
	if _, iss := CheckPlot([]Coord{{"77.594566", "12.971599"}}, 1200, "IN"); !blocking(iss, "swapped") {
		t.Errorf("swapped coordinates must block and say so: %+v", iss)
	}
	if _, iss := CheckPlot([]Coord{{"12.971599", "77.594566"}}, 1200, "PH"); !blocking(iss, "outside") {
		t.Errorf("an Indian point on a Philippine lot must block: %+v", iss)
	}
	if _, iss := CheckPlot([]Coord{{"12.971599", "77.594566"}}, 4001, "IN"); !blocking(iss, "polygon") {
		t.Errorf("over 4 ha as a point must block: %+v", iss)
	}
	if _, iss := CheckPlot([]Coord{{"12.971599", "77.594566"}}, 4000, "IN"); len(iss) != 0 {
		t.Errorf("exactly 4 ha is not more than 4 ha: %+v", iss)
	}
	if _, iss := CheckPlot([]Coord{{"12.971599", "77.594566"}}, 0, "IN"); !blocking(iss, "area not recorded") {
		t.Errorf("a missing area must block: %+v", iss)
	}
	if _, iss := CheckPlot([]Coord{{"95.000000", "77.594566"}}, 1000, "MM"); !blocking(iss, "not a latitude") {
		t.Errorf("latitude over 90 must block: %+v", iss)
	}
}

// square of 0.001 degree a side at 12 degrees north: hand calculation
// 1 degree = 6378137 * pi / 180 = 111319.49 m; side N-S 111.319 m, side E-W
// 111.319 * cos(12 deg) = 108.887 m; area 12121 m2 = 1.2121 ha.
var square = []Coord{{"12.000000", "77.000000"}, {"12.000000", "77.001000"}, {"12.001000", "77.001000"}, {"12.001000", "77.000000"}}

func TestCheckPlotPolygon(t *testing.T) {
	s, iss := CheckPlot(square, 1212, "IN")
	if s.Kind != "polygon" || len(iss) != 0 {
		t.Fatalf("got %+v %+v", s, iss)
	}
	if math.Abs(s.AreaHa-1.2121)/1.2121 > 0.01 {
		t.Errorf("area %.4f ha, hand calculation 1.2121 ha", s.AreaHa)
	}
	closed := append(append([]Coord{}, square...), square[0])
	if s, iss := CheckPlot(closed, 1212, "IN"); s.Kind != "polygon" || len(s.Ring) != 4 || len(iss) != 0 {
		t.Errorf("a closed ring is the same plot: %+v %+v", s, iss)
	}
	bowtie := []Coord{square[0], square[2], square[1], square[3]}
	if _, iss := CheckPlot(bowtie, 1212, "IN"); !blocking(iss, "crosses itself") {
		t.Errorf("a crossing outline must block: %+v", iss)
	}
	if _, iss := CheckPlot(square[:2], 1212, "IN"); !blocking(iss, "two points") {
		t.Errorf("two points must block: %+v", iss)
	}
	if _, iss := CheckPlot([]Coord{square[0], square[1], square[0], square[2]}, 1212, "IN"); !blocking(iss, "repeats") {
		t.Errorf("a repeated corner must block: %+v", iss)
	}
	_, iss = CheckPlot(square, 5000, "IN")
	if len(iss) != 1 || iss[0].Blocking || !strings.Contains(iss[0].Text, "25%") {
		t.Errorf("area 5 ha against 1.21 ha drawn must warn, not block: %+v", iss)
	}
}

func TestGeoJSONOrderDigitsAndWinding(t *testing.T) {
	clockwise := []Coord{square[0], square[3], square[2], square[1]}
	p := Pack{Ref: "SIP-0001-v1", Body: PackBody{Lots: []LotResult{{
		Lot: Lot{Code: "L-1", Country: "IN", Plots: []Plot{
			{Name: "A", AreaMilliHa: 1212, Points: clockwise},
			{Name: "B", AreaMilliHa: 500, Points: []Coord{{"12.971590", "77.594566"}}},
		}},
		Shapes: []Shape{{Kind: "polygon", Ring: clockwise}, {Kind: "point"}},
	}}}}
	raw, err := GeoJSON(p)
	if err != nil {
		t.Fatal(err)
	}
	var fc struct {
		Type     string `json:"type"`
		Features []struct {
			Geometry struct {
				Type        string          `json:"type"`
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &fc); err != nil {
		t.Fatalf("not valid JSON: %v\n%s", err, raw)
	}
	if fc.Type != "FeatureCollection" || len(fc.Features) != 2 {
		t.Fatalf("got %s", raw)
	}
	var compact bytes.Buffer
	json.Compact(&compact, fc.Features[1].Geometry.Coordinates)
	if got := compact.String(); got != "[77.594566,12.971590]" {
		t.Errorf("point must be [lon, lat] with the typed digits, trailing zero kept: %s", got)
	}
	var ring [][][]float64
	json.Unmarshal(fc.Features[0].Geometry.Coordinates, &ring)
	r := ring[0]
	if len(r) != 5 || r[0][0] != r[4][0] || r[0][1] != r[4][1] {
		t.Errorf("ring must be closed: %v", r)
	}
	if r[0][0] < 70 || r[0][1] > 20 {
		t.Errorf("first position must be [lon, lat]: %v", r[0])
	}
	var sum float64
	for i := 0; i < 4; i++ {
		sum += (r[i+1][0] - r[i][0]) * (r[i+1][1] + r[i][1])
	}
	if sum >= 0 {
		t.Errorf("exterior ring must be anticlockwise: %v", r)
	}
	if !strings.Contains(string(raw), "own working layout") {
		t.Error("the file must say its layout is the tool's own")
	}
}
