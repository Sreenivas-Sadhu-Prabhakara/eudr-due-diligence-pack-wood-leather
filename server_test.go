package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type harness struct {
	t   *testing.T
	srv *httptest.Server
	now time.Time
}

func newHarness(t *testing.T) *harness {
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui, _ := fs.Sub(webFiles, "web")
	h := &harness{t: t, now: time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)}
	h.srv = httptest.NewServer(NewServer(store, ui, func() time.Time { return h.now }))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *harness) do(method, path, body string, out any) int {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

const lotJSON = `{"code":"L-1","supplier":{"name":"Depot","address":"1 Road","email":"d@example.com","country":"IN"},
 "country":"IN","species":"Teak (Tectona grandis)","unit":"kg","qty":"1,000","harvestFrom":"2025-01-01","harvestTo":"2025-01-31",
 "plots":[{"name":"S-1","areaHa":"2","points":"12.971599, 77.594566"}],
 "docs":[{"area":"a","title":"Land record"},{"area":"b","title":"Env"},{"area":"c","title":"Felling permit"},{"area":"d","title":"NOC"},
 {"area":"e","title":"Wage register"},{"area":"f","title":"Policy"},{"area":"g","notApplicable":true,"title":"Private farm land, no community claim"},{"area":"h","title":"Invoice"}],
 "risk":{"deforest":{"value":"no"},"mixing":{"value":"no"},"chain":{"value":"no"},"claims":{"value":"no"},"fraud":{"value":"no"},"sanctions":{"value":"no"}}}`

const orderJSON = `{"ref":"PO-1","buyer":{"name":"Buyer","address":"Berlin","email":"b@example.de","country":"DE"},"buyerSize":"small","eutr":"no",
 "lines":[{"description":"Box","tradeName":"Box","hs":"4420.90","material":"wood","netMassKg":"90","unit":"kg","wood":"100","allocations":"L-1 100"}]}`

func TestEndToEnd(t *testing.T) {
	h := newHarness(t)
	if code := h.do("PUT", "/api/exporter", `{"name":"Me","address":"Mysuru","email":"me@example.in","country":"in"}`, nil); code != 200 {
		t.Fatalf("exporter %d", code)
	}
	var lot struct{ ID int }
	if code := h.do("PUT", "/api/lot", lotJSON, &lot); code != 200 {
		t.Fatalf("lot %d", code)
	}
	var order struct{ ID int }
	if code := h.do("PUT", "/api/order", orderJSON, &order); code != 200 {
		t.Fatalf("order %d", code)
	}
	var a struct {
		Assessment struct {
			Blocking int
			Start    struct{ Date string }
		}
	}
	h.do("GET", "/api/assess?order=2", "", &a)
	if a.Assessment.Blocking != 0 || a.Assessment.Start.Date != "2027-06-30" {
		t.Fatalf("got %+v", a)
	}
	var e map[string]string
	if code := h.do("POST", "/api/issue", `{"order":2,"confirmed":false}`, &e); code != 422 {
		t.Fatalf("unconfirmed issue answered %d", code)
	}
	var p struct{ Ref string }
	if code := h.do("POST", "/api/issue", `{"order":2,"confirmed":true}`, &p); code != 200 || p.Ref != "SIP-0002-v1" {
		t.Fatalf("issue %d %+v", code, p)
	}
	res, _ := http.Get(h.srv.URL + "/api/pack.geojson?ref=" + p.Ref)
	var fc struct {
		Features []struct {
			Geometry struct{ Coordinates []float64 }
		}
	}
	json.NewDecoder(res.Body).Decode(&fc)
	res.Body.Close()
	if len(fc.Features) != 1 || fc.Features[0].Geometry.Coordinates[0] != 77.594566 {
		t.Errorf("geojson %+v", fc)
	}
	if cd := res.Header.Get("Content-Disposition"); !strings.Contains(cd, "SIP-0002-v1-plots.geojson") {
		t.Errorf("file name %q", cd)
	}
	var st struct {
		Lots  []struct{ RemainingMilli int64 }
		Packs []struct{ Ref string }
	}
	h.do("GET", "/api/state", "", &st)
	if len(st.Lots) != 1 || st.Lots[0].RemainingMilli != 900000 || len(st.Packs) != 1 {
		t.Errorf("state %+v", st)
	}
}

func TestTodayIsTakenPerRequest(t *testing.T) {
	h := newHarness(t)
	future := strings.Replace(lotJSON, `"harvestTo":"2025-01-31"`, `"harvestTo":"2026-12-30"`, 1)
	if code := h.do("PUT", "/api/lot", future, nil); code != 422 {
		t.Fatalf("a harvest tomorrow must be refused, got %d", code)
	}
	h.now = h.now.Add(24 * time.Hour) // the page stayed open overnight
	if code := h.do("PUT", "/api/lot", future, nil); code != 200 {
		t.Fatalf("the next day it is today, got %d", code)
	}
}

func TestNonJSONWritesRefused(t *testing.T) {
	h := newHarness(t)
	res, err := http.Post(h.srv.URL+"/api/exporter", "text/plain", strings.NewReader(`{"name":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("a form-style post must be refused, got %d", res.StatusCode)
	}
}

func TestScopeEndpoint(t *testing.T) {
	h := newHarness(t)
	var out struct {
		Scope struct{ Status string }
		Start *struct{ Date string }
	}
	h.do("GET", "/api/scope?material=leather&hs=4202", "", &out)
	if out.Scope.Status != "out" || out.Start != nil {
		t.Errorf("leather: %+v", out)
	}
	h.do("GET", "/api/scope?material=wood&hs=4414.00&buyerSize=micro", "", &out)
	if out.Scope.Status != "in" || out.Start == nil || out.Start.Date != "2026-12-30" {
		t.Errorf("frames, micro buyer, EUTR suggested yes: %+v", out)
	}
	if code := h.do("GET", "/api/scope?material=steel&hs=4414", "", nil); code != 400 {
		t.Errorf("unknown material answered %d", code)
	}
}

func TestUnknownFieldsRefused(t *testing.T) {
	h := newHarness(t)
	if code := h.do("PUT", "/api/lot", `{"code":"L-1","qtyMilli":5}`, nil); code != 400 {
		t.Errorf("an unknown field must be refused, got %d", code)
	}
}

func TestForeignHostIsRefused(t *testing.T) {
	h := newHarness(t)
	req, _ := http.NewRequest("GET", h.srv.URL+"/api/state", nil)
	req.Host = "rebound.example:20691" // a page whose own name now points at this address
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("a request for another host name got %d, want 403", res.StatusCode)
	}
	if code := h.do("GET", "/api/state", "", nil); code != http.StatusOK {
		t.Fatalf("the tool's own address got %d", code)
	}
}
