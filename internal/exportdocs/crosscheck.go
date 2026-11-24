package exportdocs

import (
	"fmt"
	"sort"
	"strings"
)

// This is the check the whole tool exists for.
//
// Every document in the set has just been built, and each one has recorded the
// figures it prints that also appear elsewhere. This pass reads those back and
// compares them, document against document, and against a second, independent
// derivation of the same figures straight from the shipment — a plain walk over
// the lines and the packages, with none of the machinery the documents were
// built with. If the tally has a bug in it, the documents will all be wrong
// together and agree with each other perfectly; only a second derivation
// catches that.
//
// A figure that disagrees is a blocker. The set is not produced, and the
// disagreement is named: which figure, which two documents, and what each one
// says.

// sourceDocument is the name the second derivation goes under in a
// disagreement, so a clash between it and a document reads as what it is.
const sourceDocument = "shipment as entered"

// TieValue is one figure as one document states it.
type TieValue struct {
	Document string `json:"document"`
	Shown    string `json:"shown"`
}

// TieLine is one figure, as every document that states it states it.
type TieLine struct {
	Figure string     `json:"figure"`
	Scale  Scale      `json:"scale"`
	Values []TieValue `json:"values"`
	// Shown is the figure where every document agrees.
	Shown string `json:"shown"`
	// Agrees reports whether every document states the same figure.
	Agrees bool `json:"agrees"`
}

// Documents lists the documents that state the figure.
func (l TieLine) Documents() []string {
	out := make([]string, 0, len(l.Values))
	for _, v := range l.Values {
		out = append(out, v.Document)
	}
	return out
}

// CrossCheck compares every figure that appears on more than one document in
// the set, and reports each disagreement as a finding naming both documents and
// both figures.
func CrossCheck(s Shipment, docs []Document) ([]TieLine, []Finding) {
	type statement struct {
		document  string
		assertion Assertion
	}

	byFigure := map[string][]statement{}
	var order []string

	note := func(document string, assertions []Assertion) {
		for _, a := range assertions {
			if _, seen := byFigure[a.Figure]; !seen {
				order = append(order, a.Figure)
			}
			byFigure[a.Figure] = append(byFigure[a.Figure], statement{document: document, assertion: a})
		}
	}

	// The second derivation goes in first, so a clash is reported against the
	// shipment rather than between two documents that are both wrong.
	source, sourceFindings := rederive(s)
	note(sourceDocument, source)

	for _, doc := range docs {
		if doc.Kind == KindTieOut {
			continue
		}
		note(strings.ToLower(doc.Title), doc.Asserts)
	}

	var lines []TieLine
	findings := sourceFindings

	for _, figure := range order {
		statements := byFigure[figure]
		line := TieLine{Figure: figure, Scale: statements[0].assertion.Scale, Agrees: true}
		for _, st := range statements {
			line.Values = append(line.Values, TieValue{Document: st.document, Shown: st.assertion.Shown})
		}
		line.Shown = statements[0].assertion.Shown

		first := statements[0]
		for _, st := range statements[1:] {
			if first.assertion.agrees(st.assertion) {
				continue
			}
			line.Agrees = false
			findings = append(findings, Finding{
				Code:     "XCHECK",
				Severity: Blocker,
				Where:    "Cross-check",
				What: fmt.Sprintf("The %s and the %s state a different %s.",
					first.document, st.document, figure),
				Fix: "The documents in a set must agree figure for figure. This set is not produced until they do.",
				Clash: &Clash{
					Figure:     figure,
					LeftDoc:    first.document,
					RightDoc:   st.document,
					Left:       first.assertion.Shown,
					Right:      st.assertion.Shown,
					Difference: first.assertion.difference(st.assertion),
				},
			})
		}
		lines = append(lines, line)
	}

	return lines, findings
}

// rederive works the cross-document figures out a second time, from the
// shipment and nothing else. It deliberately does not use Tally or Totals: it
// adds the packages up in a plain loop and the line values in another, so that
// a mistake in either of those is a disagreement here rather than a figure
// printed confidently on five documents.
func rederive(s Shipment) ([]Assertion, []Finding) {
	s = s.Normalise()
	currency, _ := s.Currency()

	var (
		packages  int64
		net       Weight
		gross     Weight
		cube      Volume
		measured  = true
		anyPacked bool
	)
	packed := map[string]Qty{}

	for _, group := range s.Packages {
		if group.Count <= 0 {
			continue
		}
		anyPacked = true
		packages += group.Count

		for i := int64(0); i < group.Count && i < rederiveLoopCap; i++ {
			net += group.NetEach
			gross += group.GrossEach
		}
		// A group of more packages than the loop cap is added by multiplication
		// instead; the loop is there to add the common case a different way
		// from the tally, not to be slow about a container of ten thousand
		// cartons.
		if group.Count > rederiveLoopCap {
			remainder := group.Count - rederiveLoopCap
			net += Weight(int64(group.NetEach) * remainder)
			gross += Weight(int64(group.GrossEach) * remainder)
		}

		if group.Length > 0 && group.Width > 0 && group.Height > 0 {
			each := Volume(int64(group.Length) * int64(group.Width) * int64(group.Height))
			cube += Volume(int64(each) * group.Count)
		} else {
			measured = false
		}

		packed[group.LineKey()] += Qty(int64(group.QtyEach) * group.Count)
	}

	if !anyPacked {
		measured = false
	}

	var goods Money
	for _, line := range s.Lines {
		raw, ok := mulDiv(int64(line.Qty), int64(line.UnitPrice), qtyScale)
		if !ok {
			continue
		}
		goods += currency.Round(Money(raw))
	}

	added := Money(0)
	if !s.Charges.FreightInPrice {
		added += currency.Round(s.Charges.Freight)
	}
	if !s.Insurance.PremiumInPrice {
		added += currency.Round(s.Insurance.Premium)
	}
	added += currency.Round(s.Charges.Packing)
	added += currency.Round(s.Charges.Inland)
	added += currency.Round(s.Charges.Documentation)
	added += currency.Round(s.Charges.Other)
	added -= currency.Round(s.Charges.Discount.Abs())

	invoiceValue := goods + added
	total := invoiceValue
	if s.Tax.Treatment == TreatmentINWithIGST && s.Tax.RatePct > 0 {
		total += currency.Round(invoiceValue.Of(s.Tax.RatePct))
	}

	start := s.Marks.StartNumber
	if start < 1 {
		start = 1
	}
	last := start + packages - 1
	if packages == 0 {
		last = 0
	}

	out := []Assertion{
		assertText("currency", currency.Code),
		assertMoney("sum of the line values", goods, currency.Format(goods)),
		assertMoney("invoice value", invoiceValue, currency.Format(invoiceValue)),
		assertMoney("total of the invoice", total, currency.Format(total)),
		assertCount("number of packages", packages, describeFromShipment(s)),
		assertCount("highest package number", last, fmt.Sprintf("%d", last)),
		assertWeight("net weight", net, net.Decimal()+" kg"),
		assertWeight("gross weight", gross, gross.Decimal()+" kg"),
	}
	if measured {
		out = append(out, assertVolume("cubic measurement", cube, cube.CBM()+" CBM"))
	}

	// The per-line quantities: what the invoice says against what the packing
	// adds up to. This is the figure sets are rejected for.
	for _, line := range s.Lines {
		out = append(out, assertQty(figureOfLine(line.Ref), line.Qty, line.Qty.Decimal()+" "+orUnit(line.Unit)))
	}

	// Anything packed against a line that is not on the invoice has nowhere to
	// be compared, so it is reported here rather than passing unnoticed.
	var findings []Finding
	var orphans []string
	for key, quantity := range packed {
		if _, known := s.Line(key); known {
			continue
		}
		orphans = append(orphans, fmt.Sprintf("%s (%s)", key, quantity))
	}
	sort.Strings(orphans)
	if len(orphans) > 0 {
		findings = append(findings, Finding{
			Code: "XCHECK-ORPHAN", Severity: Blocker, Where: "Cross-check",
			What: "Packages are packed against lines that are not on the invoice: " + strings.Join(orphans, ", ") + ".",
			Fix:  "Goods in the shipment and not on the invoice are undeclared cargo. Add the line, or take the packages out.",
		})
	}

	return out, findings
}

// rederiveLoopCap is how many packages the second derivation adds one at a
// time before it multiplies instead.
const rederiveLoopCap = 2000

// describeFromShipment describes the package count from the shipment, without
// the tally, for the second derivation to state it the way the documents do.
func describeFromShipment(s Shipment) string {
	counts := map[string]int64{}
	var order []string
	for _, group := range s.Packages {
		if group.Count <= 0 {
			continue
		}
		if _, seen := counts[group.Kind]; !seen {
			order = append(order, group.Kind)
		}
		counts[group.Kind] += group.Count
	}
	kinds := make([]KindCount, 0, len(order))
	for _, kind := range order {
		kinds = append(kinds, KindCount{Kind: kind, Count: counts[kind]})
	}
	return DescribePackages(kinds)
}
