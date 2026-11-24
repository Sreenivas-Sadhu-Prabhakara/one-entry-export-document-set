package exportdocs

import (
	"fmt"
	"strings"
)

// Two more documents come out of the same record.
//
// The forwarding instructions are the exporter telling their forwarder what to
// book and how to make the transport document out. They are not a prescribed
// form — every forwarder has its own — but the figures on it are the same
// figures as everywhere else, and a transport document made out from a second
// set of them is how a bill of lading ends up marked "freight collect" on a
// CIF sale.
//
// The tie-out sheet is for the exporter alone. It is every figure that appears
// on more than one document in the set, as each document states it, with the
// second derivation beside them. It does not go to the buyer; it is the proof
// that the set hangs together, and it is worth keeping with the file.

// buildInstructions builds the exporter's instructions to their forwarder.
func buildInstructions(s Shipment, t Tally, totals Totals) Document {
	currency, _ := s.Currency()
	rule, ruleKnown := s.Terms.Rule()
	freight := FreightBasis(t, s.Terms.Mode, s.Terms.Divisor())

	doc := Document{
		Kind:        KindInstructions,
		Code:        "Instructions",
		Title:       "Forwarding instructions",
		Heading:     "INSTRUCTIONS TO THE FREIGHT FORWARDER",
		Purpose:     "What to book, and how the transport document is to be made out. The figures are the same ones the invoice and the packing list carry.",
		Reference:   s.References.ExportRef,
		Date:        s.References.InvoiceDate,
		ShowsValues: true,
	}
	if doc.Reference == "" {
		doc.Reference = s.References.InvoiceNo
	}
	doc.FileName = fileName("forwarding-instructions", doc.Reference)

	forwarder := s.Parties.Forwarder
	forwarderLines := forwarder.Lines()
	if len(forwarderLines) == 0 {
		forwarderLines = []string{"(forwarder not entered)"}
	}
	doc.Parties = append(doc.Parties,
		PartyBlock{Label: "To — freight forwarder", Lines: append(forwarderLines, forwarder.ContactLines()...)},
		PartyBlock{Label: "Shipper", Lines: append(s.Parties.Exporter.Lines(), s.Parties.Exporter.RegistrationLines()...)},
		PartyBlock{Label: "Consign the transport document to", Lines: s.Parties.Consignee.Lines()})

	notify, notifySame := s.Parties.ResolvedNotify()
	notifyNote := ""
	if notifySame {
		notifyNote = "No separate notify party has been given: notify the consignee."
	}
	doc.Parties = append(doc.Parties, PartyBlock{Label: "Notify party", Lines: notify.Lines(), Note: notifyNote})

	doc.Meta = addField(doc.Meta, "Exporter's reference", s.References.ExportRef)
	doc.Meta = addField(doc.Meta, "Booking reference", s.References.BookingRef)
	doc.Meta = addField(doc.Meta, "Invoice no.", reference(s.References.InvoiceNo, s.References.InvoiceDate))
	doc.Meta = append(doc.Meta, Field{Label: "Delivery term", Value: orDash(s.Terms.Term()), Strong: true})
	doc.Meta = append(doc.Meta, Field{
		Label:  "Freight to be shown as",
		Value:  freightMarking(rule, ruleKnown),
		Strong: true,
		Note:   freightMarkingReason(rule, ruleKnown),
	})
	doc.Meta = addField(doc.Meta, "Mode of transport", s.Terms.Mode.Name())
	doc.Meta = addField(doc.Meta, "Place of receipt", s.Terms.PlaceOfReceipt)
	doc.Meta = addField(doc.Meta, "Pre-carriage by", s.Terms.PreCarriageBy)
	doc.Meta = addField(doc.Meta, "Port / airport of loading", s.Terms.PortOfLoading)
	doc.Meta = addField(doc.Meta, "Port / airport of discharge", s.Terms.PortOfDischarge)
	doc.Meta = addField(doc.Meta, "Place of delivery", s.Terms.PlaceOfDelivery)
	doc.Meta = addField(doc.Meta, "Required shipment date", s.Terms.ShipmentDate.Long())
	doc.Meta = addField(doc.Meta, "Partial shipment", s.Terms.PartialShipment)
	doc.Meta = addField(doc.Meta, "Transhipment", s.Terms.Transhipment)
	doc.Meta = addField(doc.Meta, "Container no(s).", s.Terms.Containers)
	if !s.Credit.Empty() {
		doc.Meta = addField(doc.Meta, "Letter of credit", reference(s.Credit.Number, s.Credit.Date))
		doc.Meta = addField(doc.Meta, "Latest shipment under the credit", s.Credit.LatestShipment.Long())
		if deadline := s.PresentationDeadline(); !deadline.IsZero() {
			doc.Meta = append(doc.Meta, Field{
				Label: "Documents needed by",
				Value: deadline.Long(),
				Note:  fmt.Sprintf("%d days from shipment, and not after the credit expires.", s.Credit.Days()),
			})
		}
	}
	if s.Insurance.Covered() {
		doc.Meta = addField(doc.Meta, "Insurance", insuranceSentence(s, currency))
	} else if ruleKnown && !rule.SellerPaysFreight {
		doc.Meta = append(doc.Meta, Field{
			Label: "Insurance",
			Value: "arranged by the buyer under " + rule.Code,
		})
	}

	goods := Table{
		Caption: "Cargo",
		Columns: []Column{
			{Label: "Line"},
			{Label: "Description of goods", Wrap: true},
			{Label: "Tariff code"},
			{Label: "Packages", Align: "right"},
			{Label: "Gross kg", Align: "right"},
			{Label: "CBM", Align: "right"},
		},
	}
	for _, lineTally := range t.Lines {
		line, _ := s.Line(lineTally.Ref)
		cube := num(lineTally.Cube.CBM())
		if !lineTally.Measured {
			cube = Cell{Text: dash, Align: "right", Muted: true}
		}
		goods.Rows = append(goods.Rows, row(
			text(lineTally.Ref),
			Cell{Text: line.Description, Lines: []string{line.Description}},
			text(orDash(FormatHS(line.HSCode))),
			num(orDash(lineTally.Kinds)),
			num(lineTally.Gross.Decimal()),
			cube,
		))
	}
	cubeFoot := strongNum(t.Cube.CBM())
	if !t.Measured {
		cubeFoot = Cell{Text: "incomplete", Align: "right", Muted: true}
	}
	goods.Foot = append(goods.Foot, totalRow(
		Cell{Text: "Total", Span: 3},
		strongNum(orDash(packagesShown(t))),
		strongNum(t.Gross.Decimal()),
		cubeFoot,
	))
	doc.Tables = append(doc.Tables, goods)
	doc.Tables = append(doc.Tables, packingSummaryTable(t, "What is being handed over"))

	doc.Totals = append(doc.Totals,
		Field{Label: "Packages", Value: orDash(packagesShown(t)), Strong: true},
		Field{Label: "Gross weight", Value: t.Gross.Decimal() + " kg", Strong: true})
	if t.Measured {
		doc.Totals = append(doc.Totals, Field{Label: "Cubic measurement", Value: t.Cube.CBM() + " CBM", Strong: true})
	} else {
		doc.Totals = append(doc.Totals, Field{Label: "Cubic measurement", Value: "incomplete", Muted: true})
	}
	switch s.Terms.Mode {
	case ModeAir, ModeCourier:
		doc.Totals = append(doc.Totals, Field{
			Label: "Chargeable weight", Value: freight.Chargeable.Decimal() + " kg",
			Note: fmt.Sprintf("charged on the %s, at %d cm³/kg", freight.ChargedOn, freight.Divisor)})
	case ModeSea:
		doc.Totals = append(doc.Totals, Field{
			Label: "Freight tons", Value: freight.FreightTonsDecimal(),
			Note: "charged on the " + freight.ChargedOn})
	}
	doc.Totals = append(doc.Totals, Field{Label: "Invoice value", Value: currency.Format(totals.InvoiceValue)})
	if totals.FOBDerivable {
		doc.Totals = append(doc.Totals, Field{
			Label: "Free-on-board value of the goods",
			Value: currency.Format(totals.FOBValue),
			Note:  "the invoice value less the freight and insurance shown on it",
		})
	} else {
		doc.Totals = append(doc.Totals, Field{
			Label: "Free-on-board value of the goods",
			Value: "cannot be derived",
			Muted: true,
			Note:  "freight or insurance is inside the unit prices, so it cannot be taken back out",
		})
	}

	doc.Notes = append(doc.Notes,
		"Your own booking form may ask for more than this. Everything here comes from one record, so what is on this sheet is what is on the invoice and the packing list — please make the transport document out to match it, and come back to us rather than re-typing a figure that looks wrong.",
		"This sheet is an instruction, not a booking. It confirms nothing until you do.")
	if ruleKnown && rule.SellerInsures != CoverNone && !s.Insurance.Covered() {
		doc.Notes = append(doc.Notes, fmt.Sprintf("The sale is on %s, under which the seller insures. No cover has been recorded yet.", rule.Code))
	}

	doc.Signature = Signature{Blocks: []SignatureBlock{
		{For: "For and on behalf of " + orDash(s.Parties.Exporter.Name), Who: "Authorised signatory", Note: "Date"},
		{For: "Received by", Who: "Forwarder's signature", Note: "Date"},
	}}

	doc.Asserts = append(doc.Asserts,
		assertCount("number of packages", t.Packages, packagesShown(t)),
		assertWeight("gross weight", t.Gross, t.Gross.Decimal()+" kg"),
		assertMoney("invoice value", totals.InvoiceValue, currency.Format(totals.InvoiceValue)),
		assertText("currency", currency.Code))
	if t.Measured {
		doc.Asserts = append(doc.Asserts, assertVolume("cubic measurement", t.Cube, t.Cube.CBM()+" CBM"))
	}

	return doc
}

// freightMarking says how the transport document is to show the freight, which
// follows from the delivery term and from nothing else: a term that puts the
// main carriage on the seller means the freight has been paid, and the document
// says prepaid.
func freightMarking(rule Incoterm, known bool) string {
	if !known {
		return dash
	}
	if rule.SellerPaysFreight {
		return "FREIGHT PREPAID"
	}
	return "FREIGHT COLLECT"
}

// freightMarkingReason explains the marking, because it is the kind of thing
// that gets queried.
func freightMarkingReason(rule Incoterm, known bool) string {
	if !known {
		return "Choose a delivery term and this follows from it."
	}
	if rule.SellerPaysFreight {
		return fmt.Sprintf("%s puts the main carriage on the seller, so the freight is paid at origin.", rule.Code)
	}
	return fmt.Sprintf("%s leaves the main carriage to the buyer, so the freight is payable at destination.", rule.Code)
}

// buildTieOut builds the reconciliation sheet from the cross-check.
func buildTieOut(s Shipment, lines []TieLine, findings []Finding) Document {
	doc := Document{
		Kind:        KindTieOut,
		Code:        "Tie-out",
		Title:       "Cross-document tie-out",
		Heading:     "CROSS-DOCUMENT TIE-OUT",
		Purpose:     "Every figure that appears on more than one document in this set, as each document states it. For the exporter's own file — not for the buyer.",
		Reference:   s.References.InvoiceNo,
		Date:        s.References.InvoiceDate,
		ShowsValues: true,
	}
	doc.FileName = fileName("tie-out", s.References.InvoiceNo)

	doc.Meta = addField(doc.Meta, "Invoice no.", reference(s.References.InvoiceNo, s.References.InvoiceDate))
	doc.Meta = addField(doc.Meta, "Exporter", s.Parties.Exporter.Name)
	doc.Meta = addField(doc.Meta, "Consignee", s.Parties.Consignee.Name)

	agreed, disputed := 0, 0
	for _, line := range lines {
		if line.Agrees {
			agreed++
		} else {
			disputed++
		}
	}
	verdict := fmt.Sprintf("%d figures checked across the set, all in agreement", len(lines))
	if disputed > 0 {
		verdict = fmt.Sprintf("%d of %d figures disagree across the set", disputed, len(lines))
	}
	doc.Meta = append(doc.Meta, Field{Label: "Result", Value: verdict, Strong: true})

	table := Table{
		Columns: []Column{
			{Label: "Figure", Wrap: true},
			{Label: "Stated as"},
			{Label: "On these documents", Wrap: true},
			{Label: "Agrees"},
		},
	}
	for _, line := range lines {
		stated := line.Shown
		if !line.Agrees {
			var seen []string
			for _, v := range line.Values {
				seen = append(seen, v.Document+": "+v.Shown)
			}
			stated = strings.Join(seen, " / ")
		}
		rowOut := row(
			text(line.Figure),
			Cell{Text: stated, Strong: line.Agrees, Bad: !line.Agrees},
			Cell{Text: strings.Join(line.Documents(), ", "), Lines: line.Documents(), Muted: true},
			Cell{Text: tick(line.Agrees), Bad: !line.Agrees},
		)
		rowOut.Bad = !line.Agrees
		table.Rows = append(table.Rows, rowOut)
	}
	table.Note = "Each figure is compared as a whole number on its own scale, not as printed text, so two documents that print it to a different number of places still agree. The \"" + sourceDocument + "\" column is a second derivation straight from the data, done a different way from the one the documents were built with."
	doc.Tables = append(doc.Tables, table)

	if blockers := Blockers(findings); len(blockers) > 0 {
		problems := Table{
			Caption: "What stops this set",
			Columns: []Column{
				{Label: "Where"},
				{Label: "What", Wrap: true},
				{Label: "What to do", Wrap: true},
			},
		}
		for _, f := range blockers {
			what := f.What
			if f.Clash != nil {
				what = f.Clash.String()
			}
			problems.Rows = append(problems.Rows, Row{
				Cells: []Cell{text(f.Where), Cell{Text: what, Lines: []string{what}}, Cell{Text: f.Fix, Lines: []string{f.Fix}, Muted: true}},
				Bad:   true,
			})
		}
		doc.Tables = append(doc.Tables, problems)
	}

	if checks := countChecks(findings); checks > 0 {
		doc.Notes = append(doc.Notes, fmt.Sprintf(
			"There are also %d things to look at before the set goes out. They do not stop the documents being produced, and they are listed in the tool.", checks))
	}
	doc.Notes = append(doc.Notes,
		"This sheet proves the documents agree with each other. It cannot prove they are right: a quantity entered wrong once is on every document in the set, consistently.")

	return doc
}

// countChecks counts the findings that need an eye but do not stop the set.
func countChecks(findings []Finding) int { return Count(findings, Check) }

// tick renders agreement as a word rather than a mark, so it survives being
// photocopied and read aloud.
func tick(ok bool) string {
	if ok {
		return "yes"
	}
	return "NO"
}
