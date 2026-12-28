package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/sugarcane-supply-ticket-frp-payment/internal/cane"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(store, fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}})
	srv.now = func() time.Time { return time.Date(2026, 12, 28, 9, 0, 0, 0, time.Local) }
	return srv
}

func do(t *testing.T, srv http.Handler, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func ok(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func seed(t *testing.T, srv http.Handler) {
	ok(t, do(t, srv, "POST", "/api/terms", map[string]any{"mill": "Shri Datta SSK", "season": "2026-27", "recovery": "10.47", "agreement": "none"}))
	for _, d := range []map[string]any{
		{"mill": "Shri Datta SSK", "grower": "Ram Singh", "growerCode": "G-12", "ticket": "T-101", "date": "2026-11-02", "gross": "12,480", "tare": "4030"},
		{"mill": "Shri Datta SSK", "grower": "Ram Singh", "growerCode": "G-12", "ticket": "T-117", "date": "2026-11-10", "gross": "11960", "tare": "3990"},
	} {
		ok(t, do(t, srv, "POST", "/api/delivery", d))
	}
	for _, p := range []map[string]any{
		{"mill": "Shri Datta SSK", "grower": "Ram Singh", "growerCode": "G-12", "date": "2026-11-20", "amount": "20,000", "for": "price"},
		{"mill": "Shri Datta SSK", "grower": "Ram Singh", "growerCode": "G-12", "date": "2026-12-05", "amount": "25000.00", "for": "price"},
	} {
		ok(t, do(t, srv, "POST", "/api/payment", p))
	}
}

func TestStatementThroughTheAPI(t *testing.T) {
	srv := newTestServer(t)
	seed(t, srv)
	rec := do(t, srv, "GET", "/api/statement?account="+cane.AccountKey("Shri Datta SSK", "", "G-12"), nil)
	ok(t, rec)
	var st cane.Statement
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.AsOf != "2026-12-28" || st.Totals.Unpaid != 1621869 || st.Totals.InterestAccrued != 41033 || !st.Draft {
		t.Errorf("statement %+v", st.Totals)
	}
	csv := do(t, srv, "GET", "/api/statement.csv?account="+st.Key, nil)
	ok(t, csv)
	if cd := csv.Header().Get("Content-Disposition"); strings.Contains(cd, "Ram") || strings.Contains(cd, "G-12") || !strings.Contains(cd, "DRAFT") {
		t.Errorf("the file name must carry no grower identity and say DRAFT: %s", cd)
	}
	over := do(t, srv, "GET", "/api/overdue?asof=2026-12-28", nil)
	ok(t, over)
	if !strings.Contains(over.Body.String(), `"ticket":"T-117"`) {
		t.Errorf("overdue %s", over.Body.String())
	}
}

func TestPreviewSavesNothingAndNamesTickets(t *testing.T) {
	srv := newTestServer(t)
	seed(t, srv)
	rec := do(t, srv, "POST", "/api/terms", map[string]any{"mill": "Shri Datta SSK", "season": "2026-27", "recovery": "10.25", "agreement": "none", "preview": true})
	ok(t, rec)
	var out struct{ Changes []cane.Change }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Changes) != 2 {
		t.Fatalf("preview must name both repriced tickets: %s", rec.Body.String())
	}
	var state stateResponse
	_ = json.Unmarshal(do(t, srv, "GET", "/api/state", nil).Body.Bytes(), &state)
	if len(state.Entries) != 5 || state.Terms[0].Recovery != 1047 {
		t.Errorf("a preview changed the register: %d entries, recovery %d", len(state.Entries), state.Terms[0].Recovery)
	}
}

func TestBadInputIsRefused(t *testing.T) {
	srv := newTestServer(t)
	for _, c := range []struct {
		path string
		body any
	}{
		{"/api/delivery", map[string]any{"mill": "M", "grower": "G", "ticket": "1", "date": "2026-11-02", "gross": "9000.5", "tare": "3000"}},
		{"/api/delivery", map[string]any{"mill": "M", "grower": "G", "ticket": "1", "date": "2026-12-29", "gross": "9000", "tare": "3000"}},
		{"/api/payment", map[string]any{"mill": "M", "grower": "G", "date": "2026-11-02", "amount": "100.005", "for": "price"}},
		{"/api/payment", map[string]any{"mill": "M", "grower": "G", "date": "2026-11-02", "amount": "100", "for": ""}},
		{"/api/terms", map[string]any{"mill": "M", "season": "2026-27", "recovery": "10.475", "agreement": "none"}},
		{"/api/terms", map[string]any{"mill": "M", "season": "2026-27", "recovery": "10", "agreement": "maybe"}},
		{"/api/delivery", map[string]any{"mill": "M", "surprise": true}},
		{"/api/law", map[string]any{"paymentDays": 14, "interest": "15", "reason": ""}},
	} {
		if rec := do(t, srv, "POST", c.path, c.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s %v: status %d %s", c.path, c.body, rec.Code, rec.Body.String())
		}
	}
	if rec := do(t, srv, "GET", "/api/statement?account=nobody", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown account must be an error, not an empty statement: %d", rec.Code)
	}
}

// Review: a page on another site could post text/plain JSON to the loopback
// port (no preflight) and void deliveries or add payments.
func TestCrossSiteWriteIsRefused(t *testing.T) {
	srv := newTestServer(t)
	seed(t, srv)
	req := httptest.NewRequest("POST", "/api/void", strings.NewReader(`{"target":2,"reason":"x"}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("a text/plain write must be refused, got %d", rec.Code)
	}
	var state stateResponse
	_ = json.Unmarshal(do(t, srv, "GET", "/api/state", nil).Body.Bytes(), &state)
	if len(state.Entries) != 5 {
		t.Errorf("the refused write changed the register: %d entries", len(state.Entries))
	}
}
