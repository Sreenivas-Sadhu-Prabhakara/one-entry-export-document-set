package exportdocs

import (
	"sort"
	"strings"
)

// The Incoterm is three letters that decide what the invoice total includes,
// who insures the goods, and what the documents have to show. It is also the
// field most often written as bare letters — "CIF" with no port — which is not
// an Incoterm at all: every one of the eleven rules is stated as the
// three-letter code followed by a named place or port, because the code on its
// own does not say where the seller's cost and risk end.
//
// The eleven rules below are those of Incoterms 2020, published by the
// International Chamber of Commerce. This tool names the rules and applies the
// few consequences that bear on a document set: which rules are for sea
// carriage only, which oblige the seller to pay freight, and which oblige the
// seller to insure. It does not reproduce the rules themselves, which are the
// ICC's and are worth reading in full before a contract is signed.

// Mode is how the goods travel. It matters because four of the eleven rules are
// for sea and inland waterway carriage only.
type Mode string

const (
	// ModeSea is carriage by sea, in a container or as break-bulk.
	ModeSea Mode = "sea"
	// ModeAir is carriage by air.
	ModeAir Mode = "air"
	// ModeRoad is carriage by road or rail across a land border.
	ModeRoad Mode = "road"
	// ModeMulti is carriage by more than one mode under one contract.
	ModeMulti Mode = "multimodal"
	// ModeCourier is carriage by courier or post.
	ModeCourier Mode = "courier"
)

// modeNames are how each mode is described on a document.
var modeNames = map[Mode]string{
	ModeSea:     "Sea",
	ModeAir:     "Air",
	ModeRoad:    "Road / rail",
	ModeMulti:   "Multimodal",
	ModeCourier: "Courier / post",
}

// Name describes the mode for a document. An unrecognised mode is carried
// through as it was typed rather than replaced with a guess.
func (m Mode) Name() string {
	if name, ok := modeNames[m]; ok {
		return name
	}
	if m == "" {
		return ""
	}
	return string(m)
}

// Valid reports whether the mode is one this tool knows.
func (m Mode) Valid() bool {
	_, ok := modeNames[m]
	return ok
}

// Modes lists the modes of transport, for the interface to offer.
func Modes() []Mode { return []Mode{ModeSea, ModeAir, ModeRoad, ModeMulti, ModeCourier} }

// InsuranceCover is the cover an Incoterm obliges the seller to take out.
type InsuranceCover string

const (
	// CoverNone is a rule under which the seller has no insurance obligation.
	CoverNone InsuranceCover = ""
	// CoverMinimum is Institute Cargo Clauses (C) or similar, which CIF sets
	// as the floor.
	CoverMinimum InsuranceCover = "Institute Cargo Clauses (C) or similar, as a minimum"
	// CoverAllRisks is Institute Cargo Clauses (A), which CIP sets as the
	// floor — a change Incoterms 2020 made from the 2010 edition, where CIP
	// also required only the minimum cover.
	CoverAllRisks InsuranceCover = "Institute Cargo Clauses (A), as a minimum"
)

// InsuranceMinimumPct is the cover an insuring Incoterm obliges the seller to
// take out, as a percentage of the contract value: 110%, in the currency of
// the contract. A letter of credit often calls for the same figure and
// occasionally for more, so it is a starting figure and not a ceiling.
const InsuranceMinimumPct = Pct(110 * pctScale / 100)

// Incoterm is one of the eleven rules.
type Incoterm struct {
	// Code is the three-letter rule.
	Code string `json:"code"`
	// Name is what the rule is called.
	Name string `json:"name"`
	// PlaceLabel is what the named place after the code is: a port of
	// shipment, a port of destination, or a place.
	PlaceLabel string `json:"placeLabel"`
	// SeaOnly reports whether the rule is for sea and inland waterway carriage
	// only. FAS, FOB, CFR and CIF are; the other seven suit any mode.
	SeaOnly bool `json:"seaOnly"`
	// SellerPaysFreight reports whether the main carriage is at the seller's
	// cost, and therefore whether freight belongs in the invoice value.
	SellerPaysFreight bool `json:"sellerPaysFreight"`
	// SellerInsures is the cover the rule obliges the seller to take out.
	SellerInsures InsuranceCover `json:"sellerInsures"`
	// SellerClearsExport reports whether export clearance is the seller's.
	// Only EXW leaves it to the buyer.
	SellerClearsExport bool `json:"sellerClearsExport"`
	// SellerClearsImport reports whether import clearance and duty are the
	// seller's. Only DDP makes them so.
	SellerClearsImport bool `json:"sellerClearsImport"`
}

// incoterms are the eleven rules of Incoterms 2020, in the order the ICC sets
// them out: the seven for any mode first, then the four for sea and inland
// waterway carriage.
var incoterms = []Incoterm{
	{Code: "EXW", Name: "Ex Works", PlaceLabel: "named place of delivery"},
	{Code: "FCA", Name: "Free Carrier", PlaceLabel: "named place of delivery", SellerClearsExport: true},
	{Code: "CPT", Name: "Carriage Paid To", PlaceLabel: "named place of destination", SellerPaysFreight: true, SellerClearsExport: true},
	{Code: "CIP", Name: "Carriage and Insurance Paid To", PlaceLabel: "named place of destination", SellerPaysFreight: true, SellerInsures: CoverAllRisks, SellerClearsExport: true},
	{Code: "DAP", Name: "Delivered at Place", PlaceLabel: "named place of destination", SellerPaysFreight: true, SellerClearsExport: true},
	{Code: "DPU", Name: "Delivered at Place Unloaded", PlaceLabel: "named place of destination", SellerPaysFreight: true, SellerClearsExport: true},
	{Code: "DDP", Name: "Delivered Duty Paid", PlaceLabel: "named place of destination", SellerPaysFreight: true, SellerClearsExport: true, SellerClearsImport: true},
	{Code: "FAS", Name: "Free Alongside Ship", PlaceLabel: "named port of shipment", SeaOnly: true, SellerClearsExport: true},
	{Code: "FOB", Name: "Free on Board", PlaceLabel: "named port of shipment", SeaOnly: true, SellerClearsExport: true},
	{Code: "CFR", Name: "Cost and Freight", PlaceLabel: "named port of destination", SeaOnly: true, SellerPaysFreight: true, SellerClearsExport: true},
	{Code: "CIF", Name: "Cost, Insurance and Freight", PlaceLabel: "named port of destination", SeaOnly: true, SellerPaysFreight: true, SellerInsures: CoverMinimum, SellerClearsExport: true},
}

// FindIncoterm returns the rule a code names.
func FindIncoterm(code string) (Incoterm, bool) {
	code = NormaliseIncotermCode(code)
	for _, t := range incoterms {
		if t.Code == code {
			return t, true
		}
	}
	return Incoterm{}, false
}

// NormaliseIncotermCode trims and upper-cases a rule's code.
func NormaliseIncotermCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// Incoterms lists the eleven rules in the ICC's own order.
func Incoterms() []Incoterm { return append([]Incoterm(nil), incoterms...) }

// IncotermCodes lists the eleven codes in alphabetical order.
func IncotermCodes() []string {
	out := make([]string, 0, len(incoterms))
	for _, t := range incoterms {
		out = append(out, t.Code)
	}
	sort.Strings(out)
	return out
}

// SuitsMode reports whether the rule may be used for a mode of transport. FAS,
// FOB, CFR and CIF put the seller's delivery point alongside or on board a
// vessel, so they say nothing useful about an air shipment: an air waybill
// under "FOB" names a place a ship's rail cannot be found at. The ICC's
// guidance is to use FCA, CPT or CIP instead.
func (t Incoterm) SuitsMode(m Mode) bool {
	if !t.SeaOnly {
		return true
	}
	return m == ModeSea || m == "" || m == ModeMulti
}

// Alternative names the rule to use instead where a sea-only rule has been
// chosen for carriage that is not by sea.
func (t Incoterm) Alternative() string {
	switch t.Code {
	case "FAS", "FOB":
		return "FCA"
	case "CFR":
		return "CPT"
	case "CIF":
		return "CIP"
	}
	return ""
}

// Term renders the rule as it belongs on a document: the code, the named place
// and the edition. An Incoterm without its named place is incomplete, so a
// missing place is left visibly missing rather than quietly dropped.
func (t Incoterm) Term(place string) string {
	place = strings.TrimSpace(place)
	if t.Code == "" {
		return ""
	}
	if place == "" {
		return t.Code + " (" + t.PlaceLabel + " not stated) Incoterms " + IncotermsEdition
	}
	return t.Code + " " + place + " Incoterms " + IncotermsEdition
}

// IncotermsEdition is the edition of the rules this build applies. The ICC
// revises them about once a decade — 2000, 2010, 2020 — and a contract should
// name the edition it is written under, because the obligations changed between
// them. CIP, for one, required only minimum cover under the 2010 rules and
// requires all-risks cover under these.
const IncotermsEdition = "2020"
