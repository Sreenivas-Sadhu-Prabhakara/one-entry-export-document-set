package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/one-entry-export-document-set/internal/exportdocs"
)

// api serves the JSON interface the page talks to. Every call is same-origin
// and nothing leaves the machine.
type api struct {
	store *store
}

// routes registers every endpoint.
func (a *api) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/state", a.getState)
	mux.HandleFunc("PUT /api/shipment", a.putShipment)
	mux.HandleFunc("POST /api/shipment/sample", a.postSample)
	mux.HandleFunc("POST /api/shipment/clear", a.postClear)

	mux.HandleFunc("GET /api/set", a.getSet)
	mux.HandleFunc("GET /api/document", a.getDocument)

	mux.HandleFunc("POST /api/archive", a.postArchive)
	mux.HandleFunc("POST /api/archive/restore", a.postRestore)
	mux.HandleFunc("DELETE /api/archive", a.deleteArchive)

	mux.HandleFunc("GET /api/lines.csv", a.getLinesCSV)
	mux.HandleFunc("GET /api/packing.csv", a.getPackingCSV)
	mux.HandleFunc("GET /api/tie-out.csv", a.getTieOutCSV)
	mux.HandleFunc("GET /api/checks.csv", a.getChecksCSV)
}

// reference describes a currency, an Incoterms rule or a mode of transport to
// the page, so the page can offer them without keeping a second copy of the
// list.
type reference struct {
	Currencies []exportdocs.Currency `json:"currencies"`
	Incoterms  []exportdocs.Incoterm `json:"incoterms"`
	Modes      []modeOption          `json:"modes"`
	Markets    []marketOption        `json:"markets"`
	Treatments []treatmentOption     `json:"treatments"`
	Kinds      []string              `json:"packageKinds"`
	Units      []string              `json:"units"`
}

type modeOption struct {
	Value exportdocs.Mode `json:"value"`
	Name  string          `json:"name"`
}

type marketOption struct {
	Value exportdocs.Market `json:"value"`
	Name  string            `json:"name"`
}

type treatmentOption struct {
	Value       exportdocs.Treatment `json:"value"`
	Market      exportdocs.Market    `json:"market"`
	Name        string               `json:"name"`
	Endorsement string               `json:"endorsement"`
}

// conventions are the figures this build ships with that are conventions rather
// than law, sent to the page so it can state them beside the figures they
// produced rather than carry its own copy.
type conventions struct {
	AirVolumetricDivisor   int64          `json:"airVolumetricDivisor"`
	AirChargeableStepGrams int64          `json:"airChargeableStepGrams"`
	SeaFreightTonKg        int64          `json:"seaFreightTonKg"`
	InsuranceMinimumPct    exportdocs.Pct `json:"insuranceMinimumPct"`
	UCPPresentationDays    int            `json:"ucpPresentationDays"`
	HSMinimumDigits        int            `json:"hsMinimumDigits"`
	HSDigitsIN             int            `json:"hsDigitsIn"`
	HSDigitsPH             int            `json:"hsDigitsPh"`
	IncotermsEdition       string         `json:"incotermsEdition"`
	DefaultDeclaration     string         `json:"defaultDeclaration"`
}

// statePayload is everything the page needs to draw itself.
type statePayload struct {
	Today     exportdocs.Date           `json:"today"`
	Shipment  exportdocs.Shipment       `json:"shipment"`
	Set       exportdocs.Set            `json:"set"`
	Archive   []archived                `json:"archive"`
	Reference reference                 `json:"reference"`
	Conv      conventions               `json:"conventions"`
	Generated []exportdocs.NotGenerated `json:"generated"`
	DataFile  string                    `json:"dataFile"`
}

// getState answers with the whole shipment and the set derived from it.
func (a *api) getState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.state())
}

// state gathers everything the page draws itself from. The set is rebuilt on
// every read rather than cached, because a cached document set is exactly the
// stale second copy this tool exists to do away with.
func (a *api) state() statePayload {
	data := a.store.snapshot()
	return statePayload{
		Today:     exportdocs.Today(),
		Shipment:  data.Shipment,
		Set:       exportdocs.Build(data.Shipment),
		Archive:   data.Archive,
		Reference: referenceData(),
		Conv:      conventionData(),
		Generated: exportdocs.GeneratedHere(),
		DataFile:  a.store.path,
	}
}

// referenceData is the lists the page offers.
func referenceData() reference {
	out := reference{
		Currencies: exportdocs.CurrencyCodes(),
		Incoterms:  exportdocs.Incoterms(),
		Kinds:      exportdocs.PackageKinds(),
		Units:      exportdocs.Units(),
	}
	for _, mode := range exportdocs.Modes() {
		out.Modes = append(out.Modes, modeOption{Value: mode, Name: mode.Name()})
	}
	for _, market := range exportdocs.Markets() {
		out.Markets = append(out.Markets, marketOption{Value: market, Name: market.Name()})
	}
	out.Treatments = []treatmentOption{
		{
			Value: exportdocs.TreatmentINUnderLUT, Market: exportdocs.MarketIN,
			Name:        "India — under bond or letter of undertaking, without payment of integrated tax",
			Endorsement: exportdocs.EndorsementINWithoutTax,
		},
		{
			Value: exportdocs.TreatmentINWithIGST, Market: exportdocs.MarketIN,
			Name:        "India — on payment of integrated tax, to be refunded",
			Endorsement: exportdocs.EndorsementINWithTax,
		},
		{
			Value: exportdocs.TreatmentPHZeroRated, Market: exportdocs.MarketPH,
			Name:        "The Philippines — zero-rated export sale",
			Endorsement: exportdocs.MarkingPHZeroRated,
		},
		{
			Value: exportdocs.TreatmentNone, Market: exportdocs.MarketOther,
			Name: "No endorsement — the exporter is not registered in either market",
		},
	}
	return out
}

// conventionData is the shipped figures.
func conventionData() conventions {
	return conventions{
		AirVolumetricDivisor:   exportdocs.AirVolumetricDivisor,
		AirChargeableStepGrams: exportdocs.AirChargeableStepGrams,
		SeaFreightTonKg:        exportdocs.SeaFreightTonKg,
		InsuranceMinimumPct:    exportdocs.InsuranceMinimumPct,
		UCPPresentationDays:    exportdocs.UCPPresentationDays,
		HSMinimumDigits:        exportdocs.HSMinimumDigits,
		HSDigitsIN:             exportdocs.HSDigitsIN,
		HSDigitsPH:             exportdocs.HSDigitsPH,
		IncotermsEdition:       exportdocs.IncotermsEdition,
		DefaultDeclaration:     exportdocs.DefaultDeclaration,
	}
}

// putShipment saves the shipment and answers with the set as it now stands,
// which is how the page shows the checks changing as the shipment is typed in.
func (a *api) putShipment(w http.ResponseWriter, r *http.Request) {
	var in exportdocs.Shipment
	if !readJSON(w, r, &in) {
		return
	}
	if _, err := a.store.putShipment(in); err != nil {
		writeProblem(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, a.state())
}

// postSample loads a worked shipment.
func (a *api) postSample(w http.ResponseWriter, r *http.Request) {
	market := exportdocs.Market(strings.TrimSpace(r.URL.Query().Get("market")))
	if !market.Valid() {
		market = exportdocs.MarketIN
	}
	if _, err := a.store.loadSample(market); err != nil {
		writeProblem(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, a.state())
}

// postClear starts a new shipment, keeping the exporter's own details.
func (a *api) postClear(w http.ResponseWriter, r *http.Request) {
	if _, err := a.store.clear(); err != nil {
		writeProblem(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, a.state())
}

// getSet answers with the document set. A set whose documents do not agree is
// refused with the reason, and the documents are not in the answer: the tool
// does not hand over an invoice it has just said it cannot stand behind.
func (a *api) getSet(w http.ResponseWriter, r *http.Request) {
	set, err := exportdocs.BuildSet(a.store.shipment())
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": set.Problem,
			"set":   set,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"set": set})
}

// getDocument answers with one document of the set, for the printable page.
func (a *api) getDocument(w http.ResponseWriter, r *http.Request) {
	kind := exportdocs.Kind(strings.TrimSpace(r.URL.Query().Get("kind")))
	if kind == "" {
		writeProblem(w, http.StatusBadRequest, errors.New("which document? pass ?kind=invoice, packing, weights, marks, instructions, proforma or tieout"))
		return
	}

	set, err := exportdocs.BuildSet(a.store.shipment())
	if err != nil {
		// The tie-out sheet is the one document a refused set still produces,
		// because it is the document that says what went wrong.
		if doc, ok := set.Document(kind); ok {
			writeJSON(w, http.StatusOK, map[string]any{"document": doc, "shipment": set.Shipment, "set": set})
			return
		}
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":    set.Problem,
			"withheld": set.Withheld,
			"set":      set,
		})
		return
	}

	doc, ok := set.Document(kind)
	if !ok {
		writeProblem(w, http.StatusNotFound, fmt.Errorf("there is no %q in the set", kind))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"document": doc, "shipment": set.Shipment, "set": set})
}

// postArchive keeps a copy of the shipment to start a later one from.
func (a *api) postArchive(w http.ResponseWriter, r *http.Request) {
	saved, err := a.store.archive()
	if err != nil {
		writeProblem(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"saved": saved, "state": a.state()})
}

// postRestore brings a kept shipment back as the one being worked on.
func (a *api) postRestore(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("reference"))
	if ref == "" {
		writeProblem(w, http.StatusBadRequest, errors.New("which shipment? pass ?reference=<invoice number>"))
		return
	}
	if _, err := a.store.restore(ref); err != nil {
		writeProblem(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, a.state())
}

// deleteArchive forgets a kept shipment.
func (a *api) deleteArchive(w http.ResponseWriter, r *http.Request) {
	ref := strings.TrimSpace(r.URL.Query().Get("reference"))
	if ref == "" {
		writeProblem(w, http.StatusBadRequest, errors.New("which shipment? pass ?reference=<invoice number>"))
		return
	}
	if err := a.store.forget(ref); err != nil {
		writeProblem(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, a.state())
}

// getLinesCSV answers with the invoice lines as a file.
func (a *api) getLinesCSV(w http.ResponseWriter, r *http.Request) {
	shipment := a.store.shipment()
	totals, err := exportdocs.Totalled(shipment)
	if err != nil {
		writeProblem(w, http.StatusConflict, err)
		return
	}
	writeCSV(w, "invoice-lines.csv", exportdocs.LineCSVHeader(), exportdocs.LineCSVRows(totals))
}

// getPackingCSV answers with the packing as a file.
func (a *api) getPackingCSV(w http.ResponseWriter, r *http.Request) {
	shipment := a.store.shipment()
	tally, err := exportdocs.Tallied(shipment)
	if err != nil {
		writeProblem(w, http.StatusConflict, err)
		return
	}
	writeCSV(w, "packing.csv", exportdocs.PackingCSVHeader(), exportdocs.PackingCSVRows(shipment, tally))
}

// getTieOutCSV answers with the cross-document tie-out as a file, for the
// exporter's own record of what was checked.
func (a *api) getTieOutCSV(w http.ResponseWriter, r *http.Request) {
	set := exportdocs.Build(a.store.shipment())
	writeCSV(w, "tie-out.csv", exportdocs.TieOutCSVHeader(), exportdocs.TieOutCSVRows(set.TieOut))
}

// getChecksCSV answers with every check as a file.
func (a *api) getChecksCSV(w http.ResponseWriter, r *http.Request) {
	set := exportdocs.Build(a.store.shipment())
	writeCSV(w, "checks.csv", exportdocs.FindingCSVHeader(), exportdocs.FindingCSVRows(set.Findings))
}

// readJSON reads a JSON request body, answering with a problem and reporting
// false when it cannot.
func readJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	defer r.Body.Close()

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeProblem(w, http.StatusBadRequest, fmt.Errorf("this request did not read as JSON: %w", err))
		return false
	}
	return true
}

// writeJSON answers with a JSON body.
func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "could not prepare the answer", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// writeProblem answers with an error, splitting the several problems a form can
// have into a list the page can show.
func writeProblem(w http.ResponseWriter, status int, err error) {
	problems := strings.Split(err.Error(), "\n")
	writeJSON(w, status, map[string]any{
		"error":    strings.Join(problems, "; "),
		"problems": problems,
	})
}

// writeCSV answers with a CSV file for the browser to save.
func writeCSV(w http.ResponseWriter, filename string, header []string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))

	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return
	}
	for _, row := range rows {
		if err := out.Write(row); err != nil {
			return
		}
	}
	out.Flush()
}
