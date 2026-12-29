package eudr

import (
	"encoding/json"
	"strings"
)

// layout.go is the ONE file that decides the shape of the geolocation file.
// It is this tool's own working layout: plain GeoJSON (RFC 7946, WGS 84,
// longitude before latitude) with property names chosen here. It is NOT the
// EU Information System's published specification. Check it against the
// current specification before your buyer uploads it.

// LayoutNote is printed in the file, the interface, the README and the docs.
const LayoutNote = "This file uses this tool's own working layout: GeoJSON (RFC 7946, WGS 84, longitude before latitude) with property names chosen by the tool. It is not the EU Information System's published format. Check it against the current EU specification before it is uploaded."

type geoFeature struct {
	Type       string         `json:"type"`
	Geometry   geoGeometry    `json:"geometry"`
	Properties map[string]any `json:"properties"`
}

type geoGeometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
}

// position writes [lon, lat] from the digits as typed, with no float round trip.
func position(c Coord) string { return "[" + c.Lon + "," + c.Lat + "]" }

// GeoJSON writes every plot of every lot in an issued pack.
func GeoJSON(p Pack) ([]byte, error) {
	features := []geoFeature{}
	for _, lr := range p.Body.Lots {
		for i, plot := range lr.Lot.Plots {
			var g geoGeometry
			if i < len(lr.Shapes) && lr.Shapes[i].Kind == "polygon" {
				ring := counterClockwise(lr.Shapes[i].Ring)
				parts := make([]string, 0, len(ring)+1)
				for _, c := range ring {
					parts = append(parts, position(c))
				}
				parts = append(parts, position(ring[0])) // GeoJSON rings are closed
				g = geoGeometry{"Polygon", json.RawMessage("[[" + strings.Join(parts, ",") + "]]")}
			} else if len(plot.Points) > 0 {
				g = geoGeometry{"Point", json.RawMessage(position(plot.Points[0]))}
			} else {
				continue
			}
			features = append(features, geoFeature{Type: "Feature", Geometry: g, Properties: map[string]any{
				"pack":                p.Ref,
				"lot":                 lr.Lot.Code,
				"plot":                plot.Name,
				"areaHa":              plot.AreaMilliHa.String(),
				"countryOfProduction": lr.Lot.Country,
				"region":              lr.Lot.Region,
				"species":             lr.Lot.Species,
				"productionFrom":      lr.Lot.HarvestFrom,
				"productionTo":        lr.Lot.HarvestTo,
			}})
		}
	}
	return json.MarshalIndent(map[string]any{
		"type":     "FeatureCollection",
		"note":     LayoutNote,
		"features": features,
	}, "", "  ")
}

// counterClockwise returns the ring wound anticlockwise, as RFC 7946 asks of
// an exterior ring.
func counterClockwise(ring []Coord) []Coord {
	var sum float64
	for i := range ring {
		y1, x1 := ring[i].floats()
		y2, x2 := ring[(i+1)%len(ring)].floats()
		sum += (x2 - x1) * (y2 + y1)
	}
	if sum <= 0 {
		return ring
	}
	out := make([]Coord, len(ring))
	for i, c := range ring {
		out[len(ring)-1-i] = c
	}
	return out
}
