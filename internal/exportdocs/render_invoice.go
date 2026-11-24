package exportdocs

import (
	"fmt"
	"strings"
)

// The invoice is the document everything else in the set is checked against.
// It carries the parties, the goods, the delivery term, the money and the
// total in words. The proforma invoice is the same document issued before the
// sale rather than after it: an offer the buyer opens a credit against. They
// are built by one function here, because the moment they are built by two the
// prices on one stop matching the prices on the other.

// buildInvoice builds the commercial invoice or the proforma invoice.
func buildInvoice(s Shipment, t Tally, totals Totals, proforma bool) Document {
	currency, _ := s.Currency()
	rule, ruleKnown := s.Terms.Rule()

	doc := Document{
		Kind:        KindInvoice,
		Code:        "Invoice",
		Title:       "Commercial invoice",
		Heading:     "COMMERCIAL INVOICE",
		Purpose:     "The seller's demand for payment, and the document customs on both sides values the goods from.",
		Reference:   s.References.InvoiceNo,
		Date:        s.References.InvoiceDate,
		ShowsValues: true,
	}
	if proforma {
		doc = Document{
			Kind:        KindProforma,
			Code:        "Proforma",
			Title:       "Proforma invoice",
			Heading:     "PROFORMA INVOICE",
			Purpose:     "An offer, in the form of an invoice, for the buyer to accept and to open a letter of credit against. It is not a demand for payment.",
			Reference:   s.References.ProformaNo,
			Date:        s.References.ProformaDate,
			ShowsValues: true,
		}
	}
	doc.FileName = fileName(doc.Code, doc.Reference)

	// Parties. The invoice is made out to whoever owes the money, and shows
	// the consignee separately where the goods are going somewhere else.
	buyer, buyerIsConsignee := s.Parties.ResolvedBuyer()
	doc.Parties = append(doc.Parties, PartyBlock{
		Label: "Exporter / seller",
		Lines: append(s.Parties.Exporter.Lines(), s.Parties.Exporter.RegistrationLines()...),
	})

	buyerLabel := "Buyer"
	buyerNote := ""
	if buyerIsConsignee {
		buyerLabel = "Buyer and consignee"
		buyerNote = "The buyer and the consignee are the same party."
	}
	buyerLines := buyer.Lines()
	if proforma {
		buyerLines = append(buyerLines, buyer.ContactLines()...)
	}
	doc.Parties = append(doc.Parties, PartyBlock{Label: buyerLabel, Lines: buyerLines, Note: buyerNote})

	if !buyerIsConsignee {
		doc.Parties = append(doc.Parties, PartyBlock{
			Label: "Consignee — goods delivered to",
			Lines: s.Parties.Consignee.Lines(),
			Note:  "The goods are consigned to this party, who is not the party being invoiced.",
		})
	}
	if !proforma {
		if notify, same := s.Parties.ResolvedNotify(); !same {
			doc.Parties = append(doc.Parties, PartyBlock{Label: "Notify party", Lines: notify.Lines()})
		}
	}
	if !s.Parties.Exporter.Bank.Empty() {
		doc.Parties = append(doc.Parties, PartyBlock{
			Label: "Proceeds to be remitted to",
			Lines: s.Parties.Exporter.Bank.Lines(),
		})
	}

	// Head fields.
	if proforma {
		doc.Meta = addField(doc.Meta, "Proforma invoice no.", s.References.ProformaNo)
		doc.Meta = addField(doc.Meta, "Date", s.References.ProformaDate.Long())
		doc.Meta = addFieldNote(doc.Meta, "Offer valid until", s.References.ProformaValidUntil.Long(),
			"After this date the prices are open to revision.")
	} else {
		doc.Meta = addField(doc.Meta, "Invoice no.", s.References.InvoiceNo)
		doc.Meta = addField(doc.Meta, "Date", s.References.InvoiceDate.Long())
		doc.Meta = addField(doc.Meta, "Proforma invoice", reference(s.References.ProformaNo, s.References.ProformaDate))
	}
	doc.Meta = addField(doc.Meta, "Buyer's order no.", reference(s.References.PurchaseOrderNo, s.References.PurchaseOrderDate))
	doc.Meta = addField(doc.Meta, "Exporter's reference", s.References.ExportRef)
	doc.Meta = append(doc.Meta, Field{Label: "Delivery term", Value: orDash(s.Terms.Term()), Strong: true})
	if ruleKnown {
		doc.Meta = addField(doc.Meta, "What the term covers", coverSentence(rule))
	}
	doc.Meta = addField(doc.Meta, "Currency", currency.Code+" — "+currency.Name)
	doc.Meta = addField(doc.Meta, "Payment terms", s.Terms.PaymentTerms)
	if due := s.DueDate(); !due.IsZero() {
		doc.Meta = addFieldNote(doc.Meta, "Payment due", due.Long(), tenorSentence(s))
	}
	if !s.Credit.Empty() && !proforma {
		doc.Meta = addField(doc.Meta, "Letter of credit", reference(s.Credit.Number, s.Credit.Date))
		doc.Meta = addField(doc.Meta, "Issuing bank", oneLine(s.Credit.IssuingBank))
	}
	doc.Meta = addField(doc.Meta, "Country of origin of goods", s.Terms.CountryOfOrigin)
	doc.Meta = addField(doc.Meta, "Country of final destination", s.Terms.CountryOfFinalDestination)
	doc.Meta = addField(doc.Meta, "Mode of transport", s.Terms.Mode.Name())
	doc.Meta = addField(doc.Meta, "Port / airport of loading", s.Terms.PortOfLoading)
	doc.Meta = addField(doc.Meta, "Port / airport of discharge", s.Terms.PortOfDischarge)
	doc.Meta = addField(doc.Meta, "Place of delivery", s.Terms.PlaceOfDelivery)
	if !proforma {
		doc.Meta = addField(doc.Meta, "Pre-carriage by", s.Terms.PreCarriageBy)
		doc.Meta = addField(doc.Meta, "Vessel / flight", joinRef(s.Terms.VesselFlight, s.Terms.VoyageNo))
		doc.Meta = addField(doc.Meta, "Container no(s).", s.Terms.Containers)
		doc.Meta = addField(doc.Meta, "Date of shipment", s.Terms.ShipmentDate.Long())
	}
	doc.Meta = addField(doc.Meta, "Partial shipment", s.Terms.PartialShipment)
	doc.Meta = addField(doc.Meta, "Transhipment", s.Terms.Transhipment)

	// The goods.
	goods := Table{
		Columns: []Column{
			{Label: "Line"},
			{Label: "Description of goods", Wrap: true},
			{Label: "Tariff code"},
			{Label: "Origin"},
			{Label: "Quantity", Align: "right"},
			{Label: "Unit"},
			{Label: "Unit price", Align: "right"},
			{Label: "Amount " + currency.Code, Align: "right"},
		},
	}
	for _, line := range totals.Lines {
		description := []string{line.Description}
		if line.Note != "" {
			description = append(description, line.Note)
		}
		goods.Rows = append(goods.Rows, row(
			text(line.Ref),
			Cell{Text: line.Description, Lines: description},
			text(orDash(line.HSFormatted)),
			text(orDash(line.Origin)),
			num(line.Qty.Decimal()),
			text(line.Unit),
			num(unitPrice(line.UnitPrice, currency)),
			num(currency.Figure(line.Value)),
		))
	}
	goods.Foot = append(goods.Foot, totalRow(
		Cell{Text: "Total value of goods", Span: 4},
		num(totalQuantity(totals)),
		text(""),
		text(""),
		strongNum(currency.Figure(totals.GoodsValue)),
	))
	goods.Note = "The quantity on each line is the quantity packed against it on the packing list; the two are one figure, entered once."
	doc.Tables = append(doc.Tables, goods)

	// The packing, summarised, because the invoice states the number of
	// packages and the weights too, and they have to be the same figures the
	// packing list states.
	doc.Tables = append(doc.Tables, packingSummaryTable(t, "How the goods are packed"))

	// The money.
	doc.Totals = append(doc.Totals, Field{Label: "Value of goods", Value: currency.Format(totals.GoodsValue)})
	for _, addition := range totals.Additions {
		f := Field{Label: addition.Label, Value: currency.Format(addition.Amount)}
		if addition.InPrice {
			f.Value = "included in the unit prices"
			f.Muted = true
		}
		doc.Totals = append(doc.Totals, f)
	}
	invoiceLabel := "Total invoice value"
	if totals.TermShort != "" {
		invoiceLabel = "Total invoice value, " + totals.TermShort
	}
	doc.Totals = append(doc.Totals, Field{Label: invoiceLabel, Value: currency.Format(totals.InvoiceValue), Strong: totals.Tax == 0})
	if totals.Tax != 0 {
		doc.Totals = append(doc.Totals, Field{Label: totals.TaxLabel, Value: currency.Format(totals.Tax)})
		doc.Totals = append(doc.Totals, Field{Label: "Total including integrated tax", Value: currency.Format(totals.Total), Strong: true})
	}
	doc.Words = totals.Words

	// A proforma invoice is an offer and not a tax invoice, so it carries no
	// tax endorsement. Putting one on it would be stating a tax position about
	// a sale that has not happened.
	if !proforma {
		doc.Endorsement = s.Tax.Endorsement()
	}

	doc.Declarations = append(doc.Declarations, s.Declarations...)
	if s.Insurance.Covered() && ruleKnown && rule.SellerInsures != CoverNone {
		doc.Notes = append(doc.Notes, insuranceSentence(s, currency))
	}
	if proforma {
		doc.Notes = append(doc.Notes,
			"This is a proforma invoice. It is an offer to sell on the terms stated and is not a demand for payment, a tax invoice or a document of title.")
		if !s.References.ProformaValidUntil.IsZero() {
			doc.Notes = append(doc.Notes, "The prices stand until "+s.References.ProformaValidUntil.Long()+".")
		}
	}
	if !currencyIsKnown(totals) {
		doc.Notes = append(doc.Notes, fmt.Sprintf(
			"%s is not a currency this build carries, so amounts are shown to two decimal places and the amount in words names its units generically. Check both before this invoice goes out.", currency.Code))
	}
	if !t.Measured && t.Packages > 0 {
		doc.Notes = append(doc.Notes, incompleteCubeSentence(t))
	}

	doc.Signature = Signature{Blocks: []SignatureBlock{{
		For:  "For and on behalf of " + orDash(s.Parties.Exporter.Name),
		Who:  "Authorised signatory",
		Note: "Date and place",
	}}}

	// What this document asserts. Everything here appears on at least one other
	// document in the set, and CrossCheck compares them.
	doc.Asserts = append(doc.Asserts,
		assertText("currency", currency.Code),
		assertMoney("sum of the line values", totals.GoodsValue, currency.Format(totals.GoodsValue)),
		assertMoney("invoice value", totals.InvoiceValue, currency.Format(totals.InvoiceValue)),
		assertMoney("total of the invoice", totals.Total, currency.Format(totals.Total)),
		assertCount("number of packages", t.Packages, packagesShown(t)),
		assertWeight("net weight", t.Net, t.Net.Decimal()+" kg"),
		assertWeight("gross weight", t.Gross, t.Gross.Decimal()+" kg"),
	)
	if t.Measured {
		doc.Asserts = append(doc.Asserts, assertVolume("cubic measurement", t.Cube, t.Cube.CBM()+" CBM"))
	}
	for _, line := range totals.Lines {
		doc.Asserts = append(doc.Asserts, assertQty(figureOfLine(line.Ref), line.Qty, line.Qty.Decimal()+" "+line.Unit))
	}

	return doc
}

// packingSummaryTable is the packing as the invoice and the weight list both
// summarise it: so many packages of each kind, the weights, the cube.
func packingSummaryTable(t Tally, caption string) Table {
	table := Table{
		Caption: caption,
		Columns: []Column{
			{Label: "Packages"},
			{Label: "Numbered"},
			{Label: "Net weight kg", Align: "right"},
			{Label: "Gross weight kg", Align: "right"},
			{Label: "Measurement CBM", Align: "right"},
		},
	}
	cube := num(t.Cube.CBM())
	if !t.Measured {
		cube = Cell{Text: "incomplete", Align: "right", Muted: true}
	}
	table.Rows = append(table.Rows, row(
		text(orDash(packagesShown(t))),
		text(orDash(numberedRange(t))),
		num(t.Net.Decimal()),
		num(t.Gross.Decimal()),
		cube,
	))
	return table
}

// packagesShown describes the package count as the documents print it.
func packagesShown(t Tally) string {
	if t.Packages == 0 {
		return ""
	}
	return t.Describe()
}

// numberedRange renders the package numbering: "1-120".
func numberedRange(t Tally) string {
	if t.Packages == 0 {
		return ""
	}
	if t.FirstNo == t.LastNo {
		return fmt.Sprintf("%d", t.FirstNo)
	}
	return fmt.Sprintf("%d-%d", t.FirstNo, t.LastNo)
}

// totalQuantity adds the invoiced quantities up where every line is in the
// same unit, and says nothing where they are not — a total of pieces and
// kilogrammes is not a quantity.
func totalQuantity(totals Totals) string {
	if len(totals.Lines) == 0 {
		return ""
	}
	unit := totals.Lines[0].Unit
	var sum Qty
	for _, line := range totals.Lines {
		if line.Unit != unit {
			return dash
		}
		sum += line.Qty
	}
	return sum.Decimal() + " " + unit
}

// unitPrice renders a unit price. It is shown to the currency's own places
// where it is a round figure in them, and to four places where it is not,
// because a price of USD 0.1275 rounded to the cent is a different price.
func unitPrice(m Money, c Currency) string {
	if c.Rounded(m) {
		return c.Figure(m)
	}
	return m.Decimal()
}

// coverSentence says in one line what a delivery term puts on the seller.
func coverSentence(rule Incoterm) string {
	var parts []string
	if rule.SellerPaysFreight {
		parts = append(parts, "the main carriage is at the seller's cost")
	} else {
		parts = append(parts, "the main carriage is at the buyer's cost")
	}
	if rule.SellerInsures != CoverNone {
		parts = append(parts, "the seller insures the goods")
	}
	if rule.SellerClearsExport {
		parts = append(parts, "export clearance is the seller's")
	} else {
		parts = append(parts, "export clearance is the buyer's")
	}
	if rule.SellerClearsImport {
		parts = append(parts, "import clearance and duty are the seller's")
	}
	return rule.Name + ": " + strings.Join(parts, "; ") + "."
}

// tenorSentence explains how a due date was arrived at.
func tenorSentence(s Shipment) string {
	from := "the invoice date"
	if s.Terms.TenorFrom == FromShipment {
		from = "the date of shipment"
	}
	switch {
	case s.Terms.TenorMonths > 0:
		return fmt.Sprintf("%d month(s) from %s.", s.Terms.TenorMonths, from)
	case s.Terms.TenorDays > 0:
		return fmt.Sprintf("%d days from %s.", s.Terms.TenorDays, from)
	}
	return ""
}

// insuranceSentence states the cover on the invoice, because a buyer under a
// C-term invoice wants to read it there.
func insuranceSentence(s Shipment, c Currency) string {
	parts := []string{"Insurance"}
	if s.Insurance.Insurer != "" {
		parts = append(parts, "with "+oneLine(s.Insurance.Insurer))
	}
	if s.Insurance.Policy != "" {
		parts = append(parts, "under policy "+s.Insurance.Policy)
	}
	if s.Insurance.Value > 0 {
		parts = append(parts, "for "+c.Format(s.Insurance.Value))
	}
	if s.Insurance.Cover != "" {
		parts = append(parts, "covering "+s.Insurance.Cover)
	}
	return strings.Join(parts, " ") + "."
}

// incompleteCubeSentence says, on every document that would otherwise print a
// cubic measurement, why it does not.
func incompleteCubeSentence(t Tally) string {
	return fmt.Sprintf(
		"Cubic measurement is incomplete: %d of the %d packages have been measured. No figure is shown rather than one that is short.",
		t.MeasuredPackages, t.Packages)
}

// currencyIsKnown reports whether the invoice currency is one this build
// carries.
func currencyIsKnown(totals Totals) bool { return totals.CurrencyKnown }

// reference joins a number and a date the way a document refers to another
// document: "PO-4471 dated 2 October 2026".
func reference(number string, date Date) string {
	number = strings.TrimSpace(number)
	switch {
	case number == "" && date.IsZero():
		return ""
	case number == "":
		return "dated " + date.Long()
	case date.IsZero():
		return number
	default:
		return number + " dated " + date.Long()
	}
}

// joinRef joins two references with a slash where both are given.
func joinRef(a, b string) string {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	switch {
	case a == "":
		return b
	case b == "":
		return a
	default:
		return a + " / " + b
	}
}

// oneLine flattens a block of address lines onto one line.
func oneLine(s string) string {
	return strings.Join(strings.Split(normaliseLines(s), "\n"), ", ")
}

// fileName builds the name a document is saved under.
func fileName(code, reference string) string {
	name := slug(code)
	if tail := slug(reference); tail != "" {
		name += "-" + tail
	}
	return name
}

// slug reduces a reference to something that can be a file name.
func slug(s string) string {
	var out strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(s) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			out.WriteRune(r)
			lastDash = false
		default:
			if !lastDash {
				out.WriteRune('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(out.String(), "-")
}
