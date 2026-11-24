package exportdocs

import "fmt"

// The set goes out as paper, but the figures are wanted as a file too: a
// forwarder's own system asks for the packing as a spreadsheet, and the
// exporter's accounts want the invoice lines. These are the same figures again,
// out of the same tally, written plainly — no grouping, no currency symbols,
// each amount to the currency's own number of decimal places — so whatever
// reads them reads them the same way.

// LineCSVHeader is the heading row of the invoice-lines file.
func LineCSVHeader() []string {
	return []string{
		"line", "description", "tariff code", "country of origin", "unit",
		"quantity", "unit price", "amount", "currency", "note",
	}
}

// LineCSVRows is the invoice lines as rows.
func LineCSVRows(totals Totals) [][]string {
	currency, _ := FindCurrency(totals.Currency)
	out := make([][]string, 0, len(totals.Lines)+1)
	for _, line := range totals.Lines {
		out = append(out, []string{
			line.Ref,
			line.Description,
			FormatHS(line.HSCode),
			line.Origin,
			line.Unit,
			line.Qty.Decimal(),
			line.UnitPrice.Decimal(),
			currency.Plain(line.Value),
			currency.Code,
			line.Note,
		})
	}
	out = append(out, []string{
		"", "Total value of goods", "", "", "", "", "",
		currency.Plain(totals.GoodsValue), currency.Code, "",
	})
	return out
}

// PackingCSVHeader is the heading row of the packing file.
func PackingCSVHeader() []string {
	return []string{
		"package group", "package numbers from", "package numbers to", "kind",
		"packages", "invoice line", "unit", "quantity per package", "quantity total",
		"net kg each", "net kg total", "gross kg each", "gross kg total",
		"length cm", "width cm", "height cm", "cbm each", "cbm total", "measured", "note",
	}
}

// PackingCSVRows is the packing as rows, with a total row under it.
func PackingCSVRows(s Shipment, t Tally) [][]string {
	out := make([][]string, 0, len(t.Groups)+1)
	for _, group := range t.Groups {
		packed, _ := s.Line(group.LineRef)
		measured := "no"
		cubeEach, cubeTotal := "", ""
		if group.Measured {
			measured = "yes"
			cubeEach = group.CubeEach.Decimal()
			cubeTotal = group.CubeTotal.Decimal()
		}
		out = append(out, []string{
			group.Ref,
			itoa(group.FirstNo),
			itoa(group.LastNo),
			group.Kind,
			itoa(group.Count),
			group.LineRef,
			packed.Unit,
			group.QtyEach.Decimal(),
			group.QtyTotal.Decimal(),
			group.NetEach.Decimal(),
			group.NetTotal.Decimal(),
			group.GrossEach.Decimal(),
			group.GrossTotal.Decimal(),
			group.Length.Decimal(), group.Width.Decimal(), group.Height.Decimal(),
			cubeEach, cubeTotal, measured,
			group.Note,
		})
	}

	cube := ""
	if t.Measured {
		cube = t.Cube.Decimal()
	}
	out = append(out, []string{
		"", itoa(t.FirstNo), itoa(t.LastNo), "TOTAL",
		itoa(t.Packages), "", "", "", "",
		"", t.Net.Decimal(), "", t.Gross.Decimal(),
		"", "", "", "", cube, boolWord(t.Measured), t.Describe(),
	})
	return out
}

// TieOutCSVHeader is the heading row of the tie-out file.
func TieOutCSVHeader() []string {
	return []string{"figure", "document", "as stated", "agrees across the set"}
}

// TieOutCSVRows is the tie-out as rows: one row per document per figure, so a
// spreadsheet can pivot it.
func TieOutCSVRows(lines []TieLine) [][]string {
	var out [][]string
	for _, line := range lines {
		for _, value := range line.Values {
			out = append(out, []string{line.Figure, value.Document, value.Shown, boolWord(line.Agrees)})
		}
	}
	return out
}

// FindingCSVHeader is the heading row of the checks file.
func FindingCSVHeader() []string {
	return []string{"severity", "code", "where", "what", "what to do"}
}

// FindingCSVRows is every check as rows, for a file note.
func FindingCSVRows(findings []Finding) [][]string {
	out := make([][]string, 0, len(findings))
	for _, f := range findings {
		what := f.What
		if f.Clash != nil {
			what = f.Clash.String()
		}
		out = append(out, []string{string(f.Severity), f.Code, f.Where, what, f.Fix})
	}
	return out
}

// itoa renders a whole number.
func itoa(n int64) string { return fmt.Sprintf("%d", n) }

// boolWord renders a yes or a no, which is what a spreadsheet column of these
// wants to be read as.
func boolWord(ok bool) string {
	if ok {
		return "yes"
	}
	return "no"
}
