package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/one-entry-export-document-set/internal/exportdocs"
)

// testServer is the whole interface, wired up the way main wires it, over a
// store in a directory of its own.
func testServer(t *testing.T) (*httptest.Server, *store) {
	t.Helper()

	st := openTestStore(t)
	mux := http.NewServeMux()
	(&api{store: st}).routes(mux)
	srv := httptest.NewServer(guard(mux))
	t.Cleanup(srv.Close)
	return srv, st
}

// call makes a request and returns the status and the decoded body.
func call(t *testing.T, srv *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()

	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encoding the request: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}

	req, err := http.NewRequest(method, srv.URL+path, reader)
	if err != nil {
		t.Fatalf("building the request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()

	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("%s %s answered with something that is not JSON: %v", method, path, err)
	}
	return res.StatusCode, out
}

func TestStateIsEverythingThePageNeeds(t *testing.T) {
	srv, _ := testServer(t)

	status, body := call(t, srv, "GET", "/api/state", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /api/state answered %d", status)
	}
	for _, key := range []string{"today", "shipment", "set", "archive", "reference", "conventions", "generated", "dataFile"} {
		if _, ok := body[key]; !ok {
			t.Fatalf("the state has no %q", key)
		}
	}

	ref, _ := body["reference"].(map[string]any)
	for key, least := range map[string]int{"currencies": 10, "incoterms": 11, "modes": 5, "markets": 3, "treatments": 4, "packageKinds": 5, "units": 5} {
		list, _ := ref[key].([]any)
		if len(list) < least {
			t.Fatalf("reference.%s has %d entries, want at least %d", key, len(list), least)
		}
	}

	conv, _ := body["conventions"].(map[string]any)
	for key, want := range map[string]float64{
		"airVolumetricDivisor": 6000, "airChargeableStepGrams": 500, "seaFreightTonKg": 1000,
		"insuranceMinimumPct": 110, "ucpPresentationDays": 21, "hsMinimumDigits": 6, "hsDigitsIn": 8, "hsDigitsPh": 8,
	} {
		if got, _ := conv[key].(float64); got != want {
			t.Fatalf("conventions.%s = %v, want %v", key, conv[key], want)
		}
	}
}

func TestPutShipmentSavesAndAnswersWithTheSetAsItNowStands(t *testing.T) {
	srv, st := testServer(t)

	status, body := call(t, srv, "PUT", "/api/shipment", exportdocs.Sample(exportdocs.MarketIN))
	if status != http.StatusOK {
		t.Fatalf("PUT /api/shipment answered %d: %v", status, body["error"])
	}
	if st.shipment().References.InvoiceNo == "" {
		t.Fatal("the shipment was not saved")
	}

	set, _ := body["set"].(map[string]any)
	if blocked, _ := set["blocked"].(bool); blocked {
		t.Fatalf("the sample was refused: %v", set["problem"])
	}
	documents, _ := set["documents"].([]any)
	if len(documents) != 7 {
		t.Fatalf("the set has %d documents, want 7", len(documents))
	}
}

func TestPutShipmentSavesAnIncompleteShipment(t *testing.T) {
	// An exporter fills a shipment in over a morning. The record is saved
	// whatever state it is in; what gets refused is the document set.
	srv, st := testServer(t)

	status, body := call(t, srv, "PUT", "/api/shipment", map[string]any{
		"parties": map[string]any{"exporter": map[string]any{"name": "Half-typed Exports"}},
	})
	if status != http.StatusOK {
		t.Fatalf("PUT /api/shipment answered %d: %v", status, body["error"])
	}
	if got := st.shipment().Parties.Exporter.Name; got != "Half-typed Exports" {
		t.Fatalf("the exporter was saved as %q", got)
	}

	set, _ := body["set"].(map[string]any)
	if blocked, _ := set["blocked"].(bool); !blocked {
		t.Fatal("a shipment with no goods on it should not produce a document set")
	}
}

func TestPutShipmentRefusesSomethingThatIsNotAShipment(t *testing.T) {
	srv, _ := testServer(t)

	status, body := call(t, srv, "PUT", "/api/shipment", map[string]any{"nonsense": true})
	if status != http.StatusBadRequest {
		t.Fatalf("an unknown field answered %d, want 400", status)
	}
	if body["error"] == nil {
		t.Fatal("the refusal says nothing")
	}
}

func TestGetSetRefusesASetThatDoesNotTieOut(t *testing.T) {
	srv, st := testServer(t)

	s := exportdocs.Sample(exportdocs.MarketIN)
	s.Packages[0].Count = 119 // a carton short of the invoiced quantity
	if _, err := st.putShipment(s); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	status, body := call(t, srv, "GET", "/api/set", nil)
	if status != http.StatusConflict {
		t.Fatalf("GET /api/set answered %d, want 409", status)
	}

	problem, _ := body["error"].(string)
	for _, want := range []string{"quantity of line 1", "commercial invoice", "packing list", "11900 PCS"} {
		if !strings.Contains(problem, want) {
			t.Fatalf("the refusal does not name %q:\n%s", want, problem)
		}
	}

	set, _ := body["set"].(map[string]any)
	documents, _ := set["documents"].([]any)
	if len(documents) != 1 {
		t.Fatalf("a refused set handed over %d documents, want the tie-out sheet alone", len(documents))
	}
	withheld, _ := set["withheld"].([]any)
	if len(withheld) != 6 {
		t.Fatalf("%d documents named as withheld, want 6", len(withheld))
	}
}

func TestGetSetHandsOverASetThatTiesOut(t *testing.T) {
	srv, st := testServer(t)
	if _, err := st.putShipment(exportdocs.Sample(exportdocs.MarketIN)); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	status, body := call(t, srv, "GET", "/api/set", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /api/set answered %d: %v", status, body["error"])
	}
	set, _ := body["set"].(map[string]any)
	if documents, _ := set["documents"].([]any); len(documents) != 7 {
		t.Fatalf("the set has %d documents", len(documents))
	}
}

func TestGetDocument(t *testing.T) {
	srv, st := testServer(t)
	if _, err := st.putShipment(exportdocs.Sample(exportdocs.MarketIN)); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	cases := []struct {
		kind    string
		heading string
	}{
		{"proforma", "PROFORMA INVOICE"},
		{"invoice", "COMMERCIAL INVOICE"},
		{"packing", "PACKING LIST"},
		{"weights", "WEIGHT AND MEASUREMENT LIST"},
		{"marks", "SHIPPING MARKS AND NUMBERS"},
		{"instructions", "INSTRUCTIONS TO THE FREIGHT FORWARDER"},
		{"tieout", "CROSS-DOCUMENT TIE-OUT"},
	}
	for _, c := range cases {
		t.Run(c.kind, func(t *testing.T) {
			status, body := call(t, srv, "GET", "/api/document?kind="+c.kind, nil)
			if status != http.StatusOK {
				t.Fatalf("answered %d: %v", status, body["error"])
			}
			doc, _ := body["document"].(map[string]any)
			if got, _ := doc["heading"].(string); got != c.heading {
				t.Fatalf("heading = %q, want %q", got, c.heading)
			}
			if _, ok := body["shipment"]; !ok {
				t.Fatal("the document comes without the shipment behind it")
			}
		})
	}

	status, _ := call(t, srv, "GET", "/api/document", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("asking for no document answered %d, want 400", status)
	}
	status, _ = call(t, srv, "GET", "/api/document?kind=bill-of-lading", nil)
	if status != http.StatusNotFound {
		t.Fatalf("asking for a document that is not in the set answered %d, want 404", status)
	}
}

func TestGetDocumentOnARefusedSetStillGivesTheTieOutSheet(t *testing.T) {
	srv, st := testServer(t)

	s := exportdocs.Sample(exportdocs.MarketIN)
	s.Packages[0].Count = 119
	if _, err := st.putShipment(s); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	status, body := call(t, srv, "GET", "/api/document?kind=tieout", nil)
	if status != http.StatusOK {
		t.Fatalf("the tie-out sheet answered %d, want it to be produced anyway", status)
	}
	doc, _ := body["document"].(map[string]any)
	if got, _ := doc["heading"].(string); got != "CROSS-DOCUMENT TIE-OUT" {
		t.Fatalf("heading = %q", got)
	}

	status, body = call(t, srv, "GET", "/api/document?kind=invoice", nil)
	if status != http.StatusConflict {
		t.Fatalf("the commercial invoice answered %d, want 409", status)
	}
	if withheld, _ := body["withheld"].([]any); len(withheld) == 0 {
		t.Fatal("the refusal does not say what was withheld")
	}
}

func TestSampleAndClear(t *testing.T) {
	srv, st := testServer(t)

	for _, market := range []string{"IN", "PH"} {
		status, body := call(t, srv, "POST", "/api/shipment/sample?market="+market, nil)
		if status != http.StatusOK {
			t.Fatalf("loading the %s sample answered %d: %v", market, status, body["error"])
		}
		set, _ := body["set"].(map[string]any)
		if blocked, _ := set["blocked"].(bool); blocked {
			t.Fatalf("the %s sample does not tie out: %v", market, set["problem"])
		}
	}

	// An unknown market falls back rather than failing.
	status, _ := call(t, srv, "POST", "/api/shipment/sample?market=ZZ", nil)
	if status != http.StatusOK {
		t.Fatalf("an unknown market answered %d", status)
	}

	exporter := st.shipment().Parties.Exporter.Name
	status, _ = call(t, srv, "POST", "/api/shipment/clear", nil)
	if status != http.StatusOK {
		t.Fatalf("clearing answered %d", status)
	}
	if got := st.shipment().Parties.Exporter.Name; got != exporter {
		t.Fatalf("clearing lost the exporter: %q", got)
	}
	if len(st.shipment().Lines) != 0 {
		t.Fatal("clearing left the goods behind")
	}
}

func TestArchiveOverHTTP(t *testing.T) {
	srv, st := testServer(t)
	if _, err := st.putShipment(exportdocs.Sample(exportdocs.MarketIN)); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	status, body := call(t, srv, "POST", "/api/archive", nil)
	if status != http.StatusCreated {
		t.Fatalf("keeping a copy answered %d: %v", status, body["error"])
	}
	saved, _ := body["saved"].(map[string]any)
	reference, _ := saved["reference"].(string)
	if reference == "" {
		t.Fatal("the kept copy has no reference")
	}

	if _, err := st.clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	status, body = call(t, srv, "POST", "/api/archive/restore?reference="+strings.ReplaceAll(reference, "/", "%2F"), nil)
	if status != http.StatusOK {
		t.Fatalf("restoring answered %d: %v", status, body["error"])
	}
	if st.shipment().References.InvoiceNo != reference {
		t.Fatalf("the restored shipment is %q", st.shipment().References.InvoiceNo)
	}

	status, _ = call(t, srv, "POST", "/api/archive/restore", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("restoring nothing in particular answered %d, want 400", status)
	}
	status, _ = call(t, srv, "DELETE", "/api/archive?reference=not-a-reference", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("forgetting something never kept answered %d, want 400", status)
	}
	status, _ = call(t, srv, "DELETE", "/api/archive?reference="+strings.ReplaceAll(reference, "/", "%2F"), nil)
	if status != http.StatusOK {
		t.Fatalf("forgetting answered %d", status)
	}
	if len(st.snapshot().Archive) != 0 {
		t.Fatal("the kept copy is still there")
	}
}

func TestTheCSVFiles(t *testing.T) {
	srv, st := testServer(t)
	if _, err := st.putShipment(exportdocs.Sample(exportdocs.MarketIN)); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	cases := []struct {
		path     string
		filename string
		header   string
		rows     int
		contains string
	}{
		{"/api/lines.csv", "invoice-lines.csv", "line", 3, "6109.10.00"},
		{"/api/packing.csv", "packing.csv", "package group", 3, "CARTON"},
		{"/api/tie-out.csv", "tie-out.csv", "figure", 12, "net weight"},
		{"/api/checks.csv", "checks.csv", "severity", 2, "LC-PRESENTATION"},
	}

	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			res, err := srv.Client().Get(srv.URL + c.path)
			if err != nil {
				t.Fatalf("GET %s: %v", c.path, err)
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				t.Fatalf("answered %d", res.StatusCode)
			}
			if got := res.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/csv") {
				t.Fatalf("content type %q", got)
			}
			if got := res.Header.Get("Content-Disposition"); !strings.Contains(got, c.filename) {
				t.Fatalf("content disposition %q, want it to name %s", got, c.filename)
			}

			rows, err := csv.NewReader(res.Body).ReadAll()
			if err != nil {
				t.Fatalf("the file does not read as CSV: %v", err)
			}
			if len(rows) < c.rows {
				t.Fatalf("%d rows, want at least %d", len(rows), c.rows)
			}
			if rows[0][0] != c.header {
				t.Fatalf("the first column is %q, want %q", rows[0][0], c.header)
			}

			var all strings.Builder
			for _, row := range rows {
				all.WriteString(strings.Join(row, ","))
				all.WriteString("\n")
			}
			if !strings.Contains(all.String(), c.contains) {
				t.Fatalf("the file does not contain %q", c.contains)
			}
		})
	}
}

func TestTheGuardRefusesARequestFromAnotherSite(t *testing.T) {
	srv, _ := testServer(t)

	req, err := http.NewRequest("GET", srv.URL+"/api/state", nil)
	if err != nil {
		t.Fatalf("building the request: %v", err)
	}
	req.Header.Set("Origin", "https://somewhere-else.example")

	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("a request from another site answered %d, want 403", res.StatusCode)
	}

	// The page's own requests carry the server's own origin and are allowed.
	req, _ = http.NewRequest("GET", srv.URL+"/api/state", nil)
	req.Header.Set("Origin", srv.URL)
	res, err = srv.Client().Do(req)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("a same-origin request answered %d", res.StatusCode)
	}
}

func TestTheGuardSetsTheHeadersALocalToolNeeds(t *testing.T) {
	srv, _ := testServer(t)

	res, err := srv.Client().Get(srv.URL + "/api/state")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer res.Body.Close()

	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := res.Header.Get(header); got != want {
			t.Fatalf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestSameOrigin(t *testing.T) {
	cases := []struct {
		origin string
		host   string
		want   bool
	}{
		{"http://127.0.0.1:8080", "127.0.0.1:8080", true},
		{"http://localhost:8080", "127.0.0.1:8080", false},
		{"http://127.0.0.1:8080", "127.0.0.1:9090", false},
		{"https://example.com", "127.0.0.1:8080", false},
		{"not a url", "127.0.0.1:8080", false},
		{"", "127.0.0.1:8080", false},
	}
	for _, c := range cases {
		if got := sameOrigin(c.origin, c.host); got != c.want {
			t.Fatalf("sameOrigin(%q, %q) = %v, want %v", c.origin, c.host, got, c.want)
		}
	}
}
