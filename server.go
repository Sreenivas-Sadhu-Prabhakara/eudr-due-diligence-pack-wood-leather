package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/eudr-due-diligence-pack-wood-leather/internal/eudr"
)

// maxBodyBytes caps every request body; a lot with many plot corners is well inside it.
const maxBodyBytes = 4 << 20

// Server wires the local web interface and the JSON API over one Store. It is
// same-origin only and makes no outbound request.
type Server struct {
	store *Store
	ui    fs.FS
	now   func() time.Time // "today" is taken at each request, never at start-up
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS, now func() time.Time) *Server {
	s := &Server{store: store, ui: ui, now: now, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/scope", s.handleScope)
	s.mux.HandleFunc("GET /api/assess", s.handleAssess)
	s.mux.HandleFunc("GET /api/pack", s.handlePack)
	s.mux.HandleFunc("GET /api/pack.json", s.handlePackFile)
	s.mux.HandleFunc("GET /api/pack.geojson", s.handlePackFile)
	s.mux.HandleFunc("PUT /api/exporter", s.handleExporter)
	s.mux.HandleFunc("PUT /api/lot", s.handlePutLot)
	s.mux.HandleFunc("DELETE /api/lot", s.handleDeleteLot)
	s.mux.HandleFunc("PUT /api/order", s.handlePutOrder)
	s.mux.HandleFunc("DELETE /api/order", s.handleDeleteOrder)
	s.mux.HandleFunc("POST /api/issue", s.handleIssue)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	// A page on another site that points its own name at this address (DNS rebinding) must not read or change the register.
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if host != "localhost" && net.ParseIP(strings.Trim(host, "[]")) == nil {
		writeError(w, http.StatusForbidden, errors.New("open this tool by its own address, such as http://127.0.0.1:8080"))
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		// A page in another tab can post a form here, but it cannot send JSON
		// without a preflight this server never answers.
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, errors.New("send JSON"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) today() string { return s.now().Format("2006-01-02") }

// ---------- reads ----------

type lotView struct {
	eudr.Lot
	Allocated eudr.Milli `json:"allocatedMilli"`
	Remaining eudr.Milli `json:"remainingMilli"`
	DrawnBy   []string   `json:"drawnBy"`
}

type packSummary struct {
	Ref        string `json:"ref"`
	OrderID    int    `json:"orderId"`
	OrderRef   string `json:"orderRef"`
	Version    int    `json:"version"`
	IssuedAt   string `json:"issuedAt"`
	Supersedes string `json:"supersedes"`
	SHA256     string `json:"sha256"`
}

type rulesView struct {
	Materials       map[string]string  `json:"materials"`
	BuyerSizes      map[string]string  `json:"buyerSizes"`
	LegalityAreas   any                `json:"legalityAreas"`
	RiskQuestions   any                `json:"riskQuestions"`
	Countries       []eudr.CountryRisk `json:"countries"`
	Covered         []eudr.Heading     `json:"covered"`
	Removed         []eudr.Heading     `json:"removed"`
	Sources         []eudr.Source      `json:"sources"`
	LayoutNote      string             `json:"layoutNote"`
	Notices         []string           `json:"notices"`
	StartGeneral    string             `json:"startGeneral"`
	StartMicroSmall string             `json:"startMicroSmall"`
	CutOff          string             `json:"cutOff"`
}

type stateResponse struct {
	Today      string         `json:"today"`
	DataFile   string         `json:"dataFile"`
	Exporter   eudr.Party     `json:"exporter"`
	Lots       []lotView      `json:"lots"`
	Orders     []eudr.Order   `json:"orders"`
	Packs      []packSummary  `json:"packs"`
	Stale      []eudr.Finding `json:"stale"`
	Lookalikes [][]string     `json:"lookalikes"`
	Rules      rulesView      `json:"rules"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: s.today(), DataFile: s.store.Path(), Lots: []lotView{}, Packs: []packSummary{}, Lookalikes: [][]string{},
		Rules: rulesView{Materials: eudr.Materials, BuyerSizes: eudr.BuyerSizes, LegalityAreas: eudr.LegalityAreas,
			RiskQuestions: eudr.RiskQuestions, Countries: eudr.Countries, Covered: eudr.CoveredHeadings, Removed: eudr.RemovedHeadings,
			Sources:    []eudr.Source{eudr.SrcEUDR, eudr.SrcAnnexAmend, eudr.SrcDates, eudr.SrcDatesGuide, eudr.SrcCountry, eudr.SrcEUTR},
			LayoutNote: eudr.LayoutNote, Notices: eudr.Notices, StartGeneral: eudr.StartGeneral, StartMicroSmall: eudr.StartMicroSmall, CutOff: eudr.CutOff}}
	s.store.Read(func(reg *eudr.Register) {
		out.Exporter = reg.Exporter
		var names []string
		for _, l := range reg.Lots {
			used, refs := reg.Allocated(l.ID, 0)
			if refs == nil {
				refs = []string{}
			}
			out.Lots = append(out.Lots, lotView{l, used, l.QtyMilli - used, refs})
			names = append(names, l.Supplier.Name)
		}
		for _, o := range reg.Orders {
			names = append(names, o.Buyer.Name)
		}
		if g := eudr.Lookalikes(names); g != nil {
			out.Lookalikes = g
		}
		out.Orders = reg.Orders
		refs := map[int]string{}
		for _, o := range reg.Orders {
			refs[o.ID] = o.Ref
		}
		for _, p := range reg.Packs {
			ref := refs[p.OrderID]
			if ref == "" {
				ref = p.Body.Order.Ref
			}
			out.Packs = append(out.Packs, packSummary{p.Ref, p.OrderID, ref, p.Version, p.IssuedAt, p.Supersedes, p.SHA256})
		}
		out.Stale = reg.Stale()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleScope(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	v, err := eudr.Scope(q.Get("material"), q.Get("hs"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := map[string]any{"scope": v}
	if v.Status != eudr.ScopeOut {
		eutr := q.Get("eutr")
		if eutr == "" {
			eutr = eudr.SuggestEUTR(q.Get("hs"))
		}
		out["eutrSuggestion"] = eudr.SuggestEUTR(q.Get("hs"))
		if start, err := eudr.StartDate(q.Get("buyerSize"), eutr); err == nil {
			out["start"] = start
		} else {
			out["startError"] = err.Error()
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func idParam(r *http.Request, name string) (int, error) {
	id, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || id < 1 {
		return 0, fmt.Errorf("give a valid %s", name)
	}
	return id, nil
}

func (s *Server) handleAssess(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "order")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var a eudr.Assessment
	var body eudr.PackBody
	s.store.Read(func(reg *eudr.Register) {
		if a, err = reg.Assess(id, s.today()); err == nil {
			body = reg.BuildBody(a)
		}
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"assessment": a, "draft": body})
}

func (s *Server) findPack(w http.ResponseWriter, r *http.Request) (eudr.Pack, bool) {
	var p eudr.Pack
	ok := false
	s.store.Read(func(reg *eudr.Register) { p, ok = reg.PackByRef(r.URL.Query().Get("ref")) })
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("no issued pack with that reference"))
	}
	return p, ok
}

func (s *Server) handlePack(w http.ResponseWriter, r *http.Request) {
	if p, ok := s.findPack(w, r); ok {
		writeJSON(w, http.StatusOK, p)
	}
}

// handlePackFile downloads an issued pack as JSON or as the geolocation file.
// The file name carries only the pack reference, never a name or a place.
func (s *Server) handlePackFile(w http.ResponseWriter, r *http.Request) {
	p, ok := s.findPack(w, r)
	if !ok {
		return
	}
	var raw []byte
	var err error
	name := p.Ref + ".json"
	if r.URL.Path == "/api/pack.geojson" {
		raw, err = eudr.GeoJSON(p)
		name = p.Ref + "-plots.geojson"
		w.Header().Set("Content-Type", "application/geo+json")
	} else {
		raw, err = json.MarshalIndent(p, "", "  ")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Write(raw)
}

// ---------- writes ----------

func (s *Server) handleExporter(w http.ResponseWriter, r *http.Request) {
	var in eudr.Party
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in = eudr.Party{Name: strings.TrimSpace(in.Name), Address: strings.TrimSpace(in.Address), Email: strings.TrimSpace(in.Email), Country: strings.ToUpper(strings.TrimSpace(in.Country))}
	err := s.store.Write(func(reg *eudr.Register) error { reg.Exporter = in; return nil })
	s.reply(w, err, in)
}

func (s *Server) handlePutLot(w http.ResponseWriter, r *http.Request) {
	var in eudr.LotInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out eudr.Lot
	err := s.store.Write(func(reg *eudr.Register) (err error) {
		out, err = reg.SaveLot(in, s.today())
		return err
	})
	s.reply(w, err, out)
}

func (s *Server) handleDeleteLot(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err == nil {
		err = s.store.Write(func(reg *eudr.Register) error { return reg.DeleteLot(id) })
	}
	s.reply(w, err, map[string]bool{"deleted": true})
}

func (s *Server) handlePutOrder(w http.ResponseWriter, r *http.Request) {
	var in eudr.OrderInput
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out eudr.Order
	err := s.store.Write(func(reg *eudr.Register) (err error) {
		out, err = reg.SaveOrder(in)
		return err
	})
	s.reply(w, err, out)
}

func (s *Server) handleDeleteOrder(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r, "id")
	if err == nil {
		err = s.store.Write(func(reg *eudr.Register) error { return reg.DeleteOrder(id) })
	}
	s.reply(w, err, map[string]bool{"deleted": true})
}

func (s *Server) handleIssue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Order     int  `json:"order"`
		Confirmed bool `json:"confirmed"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out eudr.Pack
	err := s.store.Write(func(reg *eudr.Register) (err error) {
		now := s.now()
		out, err = reg.Issue(in.Order, in.Confirmed, now.Format("2006-01-02"), now.Format(time.RFC3339))
		return err
	})
	s.reply(w, err, out)
}

func (s *Server) reply(w http.ResponseWriter, err error, payload any) {
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
