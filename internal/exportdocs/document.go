package exportdocs

import "fmt"

// A document here is data, not layout: a heading, some blocks of parties, some
// fields, some tables, a total and a signature. One renderer draws all of
// them, which is the other half of why the set cannot disagree with itself —
// there is one place that turns a figure into text, so two documents cannot
// round, group or label the same figure two ways.
//
// Each document also records what it asserts: the figures printed on it that
// also appear on another document in the set. CrossCheck then reads those
// assertions back and compares them. A document that prints a figure it did
// not assert is not checked, so the assertions are written beside the printing
// and not somewhere else.

// Kind identifies a document in the set.
type Kind string

const (
	// KindProforma is the proforma invoice: an offer, not a demand for
	// payment. It is what a buyer opens a letter of credit against and what a
	// buyer's bank quotes in it.
	KindProforma Kind = "proforma"
	// KindInvoice is the commercial invoice.
	KindInvoice Kind = "invoice"
	// KindPacking is the packing list.
	KindPacking Kind = "packing"
	// KindWeights is the weight and measurement list.
	KindWeights Kind = "weights"
	// KindMarks is the marking sheet: what goes on the outside of the
	// packages.
	KindMarks Kind = "marks"
	// KindInstructions is the exporter's instructions to their forwarder.
	KindInstructions Kind = "instructions"
	// KindTieOut is the reconciliation: every figure that appears on more than
	// one document, as each document states it. It is an internal control
	// sheet and is not sent to the buyer.
	KindTieOut Kind = "tieout"
)

// Document is one document of the set.
type Document struct {
	Kind Kind `json:"kind"`
	// Code is the short name of the document, for a tab or a file name.
	Code string `json:"code"`
	// Title is what the document is called.
	Title string `json:"title"`
	// Heading is the line printed at the top of the document itself.
	Heading string `json:"heading"`
	// Purpose says in one line what the document is for and who reads it.
	Purpose string `json:"purpose"`
	// Reference and Date are the document's own number and date.
	Reference string `json:"reference"`
	Date      Date   `json:"date"`
	// FileName is what the document is called when it is saved or printed.
	FileName string `json:"fileName"`
	// Parties are the blocks of names and addresses at the head.
	Parties []PartyBlock `json:"parties"`
	// Meta are the head fields: references, routing, terms.
	Meta []Field `json:"meta"`
	// Tables are the body.
	Tables []Table `json:"tables"`
	// Totals are the figures at the foot.
	Totals []Field `json:"totals"`
	// Words is the total in words, on the documents that carry a total.
	Words string `json:"words,omitempty"`
	// Endorsement is the words a tax rule puts on the face of the invoice,
	// printed prominently because that is what is required of it.
	Endorsement string `json:"endorsement,omitempty"`
	// Declarations are the exporter's own statements at the foot.
	Declarations []string `json:"declarations,omitempty"`
	// Notes are explanatory lines, printed small.
	Notes []string `json:"notes,omitempty"`
	// Signature is the block at the bottom.
	Signature Signature `json:"signature"`
	// ShowsValues reports whether the document carries prices. A packing list
	// does not: it travels with the goods, is read by people who have no
	// business knowing what was paid, and is the document a consignee's
	// warehouse opens.
	ShowsValues bool `json:"showsValues"`
	// Asserts are the figures this document states that another document in
	// the set also states.
	Asserts []Assertion `json:"asserts"`
}

// PartyBlock is a labelled block of address lines.
type PartyBlock struct {
	Label string   `json:"label"`
	Lines []string `json:"lines"`
	// Note explains the block where it needs explaining: "same as consignee".
	Note string `json:"note,omitempty"`
}

// Field is a labelled value.
type Field struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Note  string `json:"note,omitempty"`
	// Strong marks the figure the document is about.
	Strong bool `json:"strong,omitempty"`
	// Muted marks a figure that is stated but not added, such as a charge
	// already inside the unit prices.
	Muted bool `json:"muted,omitempty"`
}

// Table is a body table.
type Table struct {
	Caption string   `json:"caption,omitempty"`
	Columns []Column `json:"columns"`
	Rows    []Row    `json:"rows"`
	Foot    []Row    `json:"foot,omitempty"`
	Note    string   `json:"note,omitempty"`
}

// Column is a table column.
type Column struct {
	Label string `json:"label"`
	// Align is "left", "right" or "centre". A figure is always right.
	Align string `json:"align,omitempty"`
	// Wrap marks the one column that may wrap — the description of goods.
	Wrap bool `json:"wrap,omitempty"`
}

// Row is a table row.
type Row struct {
	Cells []Cell `json:"cells"`
	// Strong marks a total row.
	Strong bool `json:"strong,omitempty"`
	// Rule draws a line above the row.
	Rule bool `json:"rule,omitempty"`
	// Bad marks a row that does not tie out.
	Bad bool `json:"bad,omitempty"`
}

// Cell is a table cell.
type Cell struct {
	Text string `json:"text"`
	// Align overrides the column's alignment.
	Align string `json:"align,omitempty"`
	// Span is how many columns the cell covers.
	Span int `json:"span,omitempty"`
	// Muted prints the cell quietly; Strong prints it as a figure that
	// matters; Bad prints it as a figure that is wrong.
	Muted  bool `json:"muted,omitempty"`
	Strong bool `json:"strong,omitempty"`
	Bad    bool `json:"bad,omitempty"`
	// Lines carries a cell that is several lines, such as a description with a
	// style number under it.
	Lines []string `json:"lines,omitempty"`
}

// Signature is the block a document is signed in.
type Signature struct {
	// Blocks are the signature lines, left to right.
	Blocks []SignatureBlock `json:"blocks"`
}

// SignatureBlock is one signature line.
type SignatureBlock struct {
	// For is who signs: "For and on behalf of <exporter>".
	For string `json:"for"`
	// Who is the capacity: "Authorised signatory".
	Who string `json:"who"`
	// Note is anything under it: a date line, a stamp line.
	Note string `json:"note,omitempty"`
}

// Scale says how an asserted figure is to be compared and read back.
type Scale string

const (
	// ScaleCount is a plain whole number.
	ScaleCount Scale = "count"
	// ScaleQty is a quantity in thousandths.
	ScaleQty Scale = "qty"
	// ScaleWeight is a weight in grams.
	ScaleWeight Scale = "weight"
	// ScaleVolume is a volume in cubic millimetres.
	ScaleVolume Scale = "volume"
	// ScaleMoney is an amount in ten-thousandths of a major unit.
	ScaleMoney Scale = "money"
	// ScaleText is a figure that is not a number, such as a currency code.
	ScaleText Scale = "text"
)

// Assertion is one figure a document states.
type Assertion struct {
	// Figure names the figure, in the words the tie-out sheet uses.
	Figure string `json:"figure"`
	Scale  Scale  `json:"scale"`
	// Raw is the figure as an integer on its scale, which is what the
	// comparison is done on.
	Raw int64 `json:"raw"`
	// Shown is the figure as the document prints it, which is what a
	// disagreement is reported in.
	Shown string `json:"shown"`
}

// assertCount records a whole number.
func assertCount(figure string, n int64, shown string) Assertion {
	return Assertion{Figure: figure, Scale: ScaleCount, Raw: n, Shown: shown}
}

// assertQty records a quantity.
func assertQty(figure string, q Qty, shown string) Assertion {
	return Assertion{Figure: figure, Scale: ScaleQty, Raw: int64(q), Shown: shown}
}

// assertWeight records a weight.
func assertWeight(figure string, w Weight, shown string) Assertion {
	return Assertion{Figure: figure, Scale: ScaleWeight, Raw: int64(w), Shown: shown}
}

// assertVolume records a volume.
func assertVolume(figure string, v Volume, shown string) Assertion {
	return Assertion{Figure: figure, Scale: ScaleVolume, Raw: int64(v), Shown: shown}
}

// assertMoney records an amount.
func assertMoney(figure string, m Money, shown string) Assertion {
	return Assertion{Figure: figure, Scale: ScaleMoney, Raw: int64(m), Shown: shown}
}

// assertText records a figure that is not a number.
func assertText(figure, value string) Assertion {
	return Assertion{Figure: figure, Scale: ScaleText, Shown: value}
}

// difference renders the gap between two figures on the same scale, for a
// clash report. A figure that cannot be subtracted — a currency code — has no
// difference.
func (a Assertion) difference(other Assertion) string {
	if a.Scale != other.Scale || a.Scale == ScaleText {
		return ""
	}
	gap := a.Raw - other.Raw
	if gap < 0 {
		gap = -gap
	}
	switch a.Scale {
	case ScaleCount:
		return fmt.Sprintf("%d", gap)
	case ScaleQty:
		return Qty(gap).Decimal()
	case ScaleWeight:
		return Weight(gap).Decimal() + " kg"
	case ScaleVolume:
		return Volume(gap).Decimal() + " CBM"
	case ScaleMoney:
		return Money(gap).Decimal()
	}
	return ""
}

// agrees reports whether two assertions of the same figure agree. For a
// numeric figure that is the integer, not the printed text, because two
// documents can print the same figure to a different number of places and
// still agree. For text it is the text.
func (a Assertion) agrees(other Assertion) bool {
	if a.Scale != other.Scale {
		return false
	}
	if a.Scale == ScaleText {
		return a.Shown == other.Shown
	}
	return a.Raw == other.Raw
}

// figureOfLine names a per-line figure the same way everywhere it appears.
func figureOfLine(ref string) string { return "quantity of line " + ref }

// field builds a labelled field, dropping it where there is nothing to show.
func field(label, value string) (Field, bool) {
	if value == "" {
		return Field{}, false
	}
	return Field{Label: label, Value: value}, true
}

// addField appends a field when it has a value.
func addField(into []Field, label, value string) []Field {
	if f, ok := field(label, value); ok {
		return append(into, f)
	}
	return into
}

// addFieldNote appends a field with a note when it has a value.
func addFieldNote(into []Field, label, value, note string) []Field {
	if f, ok := field(label, value); ok {
		f.Note = note
		return append(into, f)
	}
	return into
}

// text builds a left-aligned cell.
func text(s string) Cell { return Cell{Text: s} }

// num builds a right-aligned cell, which every figure is.
func num(s string) Cell { return Cell{Text: s, Align: "right"} }

// strongNum builds a right-aligned cell that carries a total.
func strongNum(s string) Cell { return Cell{Text: s, Align: "right", Strong: true} }

// muted builds a cell printed quietly.
func muted(s string) Cell { return Cell{Text: s, Muted: true} }

// row builds a row of cells.
func row(cells ...Cell) Row { return Row{Cells: cells} }

// totalRow builds a row that carries a total.
func totalRow(cells ...Cell) Row { return Row{Cells: cells, Strong: true, Rule: true} }

// dash is what a document prints where a figure does not apply, so an empty
// cell is never mistaken for a zero.
const dash = "—"

// orDash returns a figure, or a dash where there is none.
func orDash(s string) string {
	if s == "" {
		return dash
	}
	return s
}
