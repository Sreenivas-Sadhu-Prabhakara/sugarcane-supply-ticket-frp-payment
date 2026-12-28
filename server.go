package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/sugarcane-supply-ticket-frp-payment/internal/cane"
)

// maxBodyBytes caps every request body; the interface never sends much.
const maxBodyBytes = 1 << 20

// Server wires the local web interface and the JSON API over one Store. All of
// it is same-origin on the loopback address; nothing leaves the machine.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time // the clock; "today" is read from it at the moment of each request
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/statement", s.handleStatement)
	s.mux.HandleFunc("GET /api/statement.csv", s.handleStatementCSV)
	s.mux.HandleFunc("GET /api/overdue", s.handleOverdue)
	s.mux.HandleFunc("POST /api/delivery", s.handleDelivery)
	s.mux.HandleFunc("POST /api/payment", s.handlePayment)
	s.mux.HandleFunc("POST /api/void", s.handleVoid)
	s.mux.HandleFunc("POST /api/price", s.handlePrice)
	s.mux.HandleFunc("POST /api/terms", s.handleTerms)
	s.mux.HandleFunc("POST /api/law", s.handleLaw)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		// Another site's page cannot send JSON here without a preflight, so it cannot void or add entries.
		writeError(w, http.StatusUnsupportedMediaType, errors.New("send application/json"))
		return
	}
	s.mux.ServeHTTP(w, r)
}

// ---------- reads ----------

type priceRow struct {
	cane.SeasonPrice
	FloorNote string `json:"floorNote,omitempty"`
}

type entryRow struct {
	cane.Entry
	State cane.EntryState `json:"state"`
}

type stateResponse struct {
	Today          string            `json:"today"`
	DataFile       string            `json:"dataFile"`
	Order          string            `json:"order"`
	PaymentClause  string            `json:"paymentClause"`
	InterestClause string            `json:"interestClause"`
	OrderSource    string            `json:"orderSource"`
	DaysPerYear    int               `json:"daysPerYear"`
	Law            cane.Law          `json:"law"`
	DefaultLaw     cane.Law          `json:"defaultLaw"`
	Prices         []priceRow        `json:"prices"`
	Terms          []cane.Terms      `json:"terms"`
	Accounts       []cane.AccountRef `json:"accounts"`
	Entries        []entryRow        `json:"entries"`
	Mills          []string          `json:"mills"`
	Growers        []string          `json:"growers"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: s.now().Format(time.DateOnly), DataFile: s.store.Path(), Order: cane.Order,
		PaymentClause: cane.PaymentClause, InterestClause: cane.InterestClause, OrderSource: cane.OrderSource,
		DaysPerYear: cane.InterestDaysPerYear, DefaultLaw: cane.DefaultLaw(), Prices: []priceRow{}, Entries: []entryRow{},
		Mills: []string{}, Growers: []string{}}
	s.store.Read(func(reg *cane.Register) {
		out.Law = reg.CurrentLaw()
		for _, p := range reg.Prices() {
			out.Prices = append(out.Prices, priceRow{p, cane.FloorMismatch(p)})
		}
		out.Terms = append([]cane.Terms{}, reg.AllTerms()...)
		out.Accounts = append([]cane.AccountRef{}, reg.Accounts()...)
		states := reg.States()
		mills, growers := map[string]bool{}, map[string]bool{}
		for _, e := range reg.Entries {
			out.Entries = append(out.Entries, entryRow{e, states[e.Seq]})
			if e.Delivery != nil {
				mills[e.Delivery.Mill], growers[e.Delivery.Grower] = true, true
			}
			if e.Terms != nil {
				mills[e.Terms.Mill] = true
			}
		}
		out.Mills, out.Growers = sortedKeys(mills), sortedKeys(growers)
	})
	sort.Slice(out.Prices, func(i, j int) bool { return out.Prices[i].Season > out.Prices[j].Season })
	writeJSON(w, http.StatusOK, out)
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Server) asOf(r *http.Request) (string, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("asof"))
	if raw == "" {
		return s.now().Format(time.DateOnly), nil
	}
	return cane.ParseDate(raw)
}

func (s *Server) statement(r *http.Request) (cane.Statement, error) {
	asOf, err := s.asOf(r)
	if err != nil {
		return cane.Statement{}, err
	}
	var st cane.Statement
	s.store.Read(func(reg *cane.Register) { st, err = reg.Statement(r.URL.Query().Get("account"), asOf) })
	return st, err
}

func (s *Server) handleStatement(w http.ResponseWriter, r *http.Request) {
	st, err := s.statement(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleStatementCSV(w http.ResponseWriter, r *http.Request) {
	st, err := s.statement(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// The filename carries the date only: never a grower's name or code.
	name := "cane-statement-" + st.AsOf
	if st.Draft {
		name += "-DRAFT"
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.csv"`)
	_ = cane.WriteStatementCSV(w, st)
}

func (s *Server) handleOverdue(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var rows []cane.OverdueRow
	var tickets int
	s.store.Read(func(reg *cane.Register) {
		rows = reg.Overdue(asOf)
		d, _ := reg.Active()
		tickets = len(d)
	})
	writeJSON(w, http.StatusOK, map[string]any{"asOf": asOf, "rows": rows, "tickets": tickets})
}

// ---------- writes ----------

type deliveryRequest struct {
	Mill       string `json:"mill"`
	Grower     string `json:"grower"`
	GrowerCode string `json:"growerCode"`
	Permit     string `json:"permit"`
	Ticket     string `json:"ticket"`
	Date       string `json:"date"`
	Gross      string `json:"gross"`
	Tare       string `json:"tare"`
	SlipNet    string `json:"slipNet"`
	Variety    string `json:"variety"`
	Vehicle    string `json:"vehicle"`
	Note       string `json:"note"`
	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`
}

func (s *Server) handleDelivery(w http.ResponseWriter, r *http.Request) {
	var in deliveryRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	d := cane.Delivery{Mill: in.Mill, Grower: in.Grower, GrowerCode: in.GrowerCode, Permit: in.Permit, Ticket: in.Ticket,
		Date: in.Date, Variety: in.Variety, Vehicle: in.Vehicle, Note: in.Note}
	var err error
	if d.GrossKg, err = cane.ParseKg(in.Gross); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("gross weight: %w", err))
		return
	}
	if d.TareKg, err = cane.ParseKg(in.Tare); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("tare weight: %w", err))
		return
	}
	if strings.TrimSpace(in.SlipNet) != "" {
		if d.SlipNetKg, err = cane.ParseKg(in.SlipNet); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("net on the slip: %w", err))
			return
		}
	}
	s.write(w, func(reg *cane.Register) (cane.Entry, error) {
		return reg.AddDelivery(d, in.Supersedes, in.Reason, s.now())
	})
}

type paymentRequest struct {
	Mill       string `json:"mill"`
	Grower     string `json:"grower"`
	GrowerCode string `json:"growerCode"`
	Date       string `json:"date"`
	Amount     string `json:"amount"`
	For        string `json:"for"`
	Reference  string `json:"reference"`
	Note       string `json:"note"`
	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`
}

func (s *Server) handlePayment(w http.ResponseWriter, r *http.Request) {
	var in paymentRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	amount, err := cane.ParseRupees(in.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("amount: %w", err))
		return
	}
	p := cane.Payment{Mill: in.Mill, Grower: in.Grower, GrowerCode: in.GrowerCode, Date: in.Date, Amount: amount, For: in.For,
		Reference: in.Reference, Note: in.Note}
	s.write(w, func(reg *cane.Register) (cane.Entry, error) {
		return reg.AddPayment(p, in.Supersedes, in.Reason, s.now())
	})
}

func (s *Server) handleVoid(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Target int    `json:"target"`
		Reason string `json:"reason"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.write(w, func(reg *cane.Register) (cane.Entry, error) { return reg.Void(in.Target, in.Reason, s.now()) })
}

type priceRequest struct {
	Season        string `json:"season"`
	Base          string `json:"base"`
	BaseRecovery  string `json:"baseRecovery"`
	Step          string `json:"step"`
	FloorRecovery string `json:"floorRecovery"`
	Floor         string `json:"floor"`
	Source        string `json:"source"`
	Confirmed     bool   `json:"confirmed"`
	Preview       bool   `json:"preview"`
}

func (s *Server) handlePrice(w http.ResponseWriter, r *http.Request) {
	var in priceRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	p := cane.SeasonPrice{Season: strings.TrimSpace(in.Season), Source: in.Source, Confirmed: in.Confirmed}
	for _, f := range []struct {
		raw  string
		into *int64
		what string
		pct  bool
	}{
		{in.Base, &p.Base, "base price", false}, {in.BaseRecovery, &p.BaseRecovery, "base recovery", true},
		{in.Step, &p.Step, "step for each 0.1 point", false}, {in.FloorRecovery, &p.FloorRecovery, "floor recovery", true},
		{in.Floor, &p.Floor, "floor price", false},
	} {
		var err error
		if f.pct {
			*f.into, err = cane.ParsePercent(f.raw)
		} else {
			*f.into, err = cane.ParsePrice(f.raw)
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%s: %w", f.what, err))
			return
		}
	}
	s.change(w, in.Preview, func(reg *cane.Register) (cane.Entry, error) { return reg.SetPrice(p, s.now()) })
}

type termsRequest struct {
	Mill        string `json:"mill"`
	Season      string `json:"season"`
	Recovery    string `json:"recovery"`
	HigherPrice string `json:"higherPrice"`
	HigherBasis string `json:"higherBasis"`
	Agreement   string `json:"agreement"`
	Preview     bool   `json:"preview"`
}

func (s *Server) handleTerms(w http.ResponseWriter, r *http.Request) {
	var in termsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	t := cane.Terms{Mill: in.Mill, Season: strings.TrimSpace(in.Season), HigherBasis: in.HigherBasis, Agreement: in.Agreement}
	var err error
	if strings.TrimSpace(in.Recovery) != "" {
		if t.Recovery, err = cane.ParsePercent(in.Recovery); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("recovery: %w", err))
			return
		}
	}
	if strings.TrimSpace(in.HigherPrice) != "" {
		if t.HigherPrice, err = cane.ParsePrice(in.HigherPrice); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("higher price: %w", err))
			return
		}
	}
	s.change(w, in.Preview, func(reg *cane.Register) (cane.Entry, error) { return reg.SetTerms(t, s.now()) })
}

func (s *Server) handleLaw(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PaymentDays int    `json:"paymentDays"`
		Interest    string `json:"interest"`
		Reason      string `json:"reason"`
		Preview     bool   `json:"preview"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	bp, err := cane.ParsePercent(in.Interest)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("interest rate: %w", err))
		return
	}
	l := cane.Law{PaymentDays: in.PaymentDays, InterestBp: bp}
	s.change(w, in.Preview, func(reg *cane.Register) (cane.Entry, error) { return reg.SetLaw(l, in.Reason, s.now()) })
}

// write appends one entry and answers with it.
func (s *Server) write(w http.ResponseWriter, fn func(*cane.Register) (cane.Entry, error)) {
	var e cane.Entry
	err := s.store.Write(func(reg *cane.Register) (err error) { e, err = fn(reg); return })
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": e})
}

// change applies a price, terms or law change. With preview set nothing is
// saved: the answer lists the tickets the change would reprice, so the
// operator sees them before committing.
func (s *Server) change(w http.ResponseWriter, preview bool, fn func(*cane.Register) (cane.Entry, error)) {
	if !preview {
		s.write(w, fn)
		return
	}
	var before, after *cane.Register
	var err error
	s.store.Read(func(reg *cane.Register) {
		before, err = copyRegister(reg)
		if err == nil {
			after, err = copyRegister(reg)
		}
	})
	if err == nil {
		_, err = fn(after)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"preview": true, "changes": cane.Changes(before, after, s.now().Format(time.DateOnly))})
}

func copyRegister(reg *cane.Register) (*cane.Register, error) {
	raw, err := json.Marshal(reg)
	if err != nil {
		return nil, err
	}
	out := cane.New()
	return out, json.Unmarshal(raw, out)
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	if decoder.More() {
		return errors.New("could not read the request: more than one JSON value")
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
