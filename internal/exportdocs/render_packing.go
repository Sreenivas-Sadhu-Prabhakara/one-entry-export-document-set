package exportdocs

import (
	"fmt"
	"strings"
)

// The packing list says what is in the boxes. The weight and measurement list
// says what the boxes weigh and how much room they take. The marking sheet
// says what is written on the outside of them. All three are the same packing,
// looked at three ways, and all three are built from the same tally — so the
// figure on one is the figure on the others, without anybody adding anything up
// twice.
//
// A packing list carries no prices. It travels with the goods, it is opened by
// a warehouse and read by a customs officer at the gateway, and the commercial
// terms of the sale are nobody's business there. Leaving the values off is not
// an omission; it is what the document is.

// buildPackingList builds the packing list.
func buildPackingList(s Shipment, t Tally) Document {
	doc := Document{
		Kind:        KindPacking,
		Code:        "Packing list",
		Title:       "Packing list",
		Heading:     "PACKING LIST",
		Purpose:     "What is in each package. It travels with the goods and carries no prices.",
		Reference:   s.References.InvoiceNo,
		Date:        s.References.InvoiceDate,
		ShowsValues: false,
	}
	doc.FileName = fileName("packing-list", s.References.InvoiceNo)

	doc.Parties = append(doc.Parties, PartyBlock{
		Label: "Exporter / shipper",
		Lines: s.Parties.Exporter.Lines(),
	})
	doc.Parties = append(doc.Parties, PartyBlock{
		Label: "Consignee",
		Lines: s.Parties.Consignee.Lines(),
	})
	notify, notifySame := s.Parties.ResolvedNotify()
	notifyNote := ""
	if notifySame {
		notifyNote = "No separate notify party: the carrier notifies the consignee."
	}
	doc.Parties = append(doc.Parties, PartyBlock{Label: "Notify party", Lines: notify.Lines(), Note: notifyNote})
	if s.Parties.BuyerDiffers() {
		buyer, _ := s.Parties.ResolvedBuyer()
		doc.Parties = append(doc.Parties, PartyBlock{
			Label: "Buyer (invoiced separately)",
			Lines: buyer.Lines(),
			Note:  "The invoice is made out to this party; the goods go to the consignee above.",
		})
	}

	doc.Meta = addField(doc.Meta, "Invoice no.", reference(s.References.InvoiceNo, s.References.InvoiceDate))
	doc.Meta = addField(doc.Meta, "Buyer's order no.", reference(s.References.PurchaseOrderNo, s.References.PurchaseOrderDate))
	doc.Meta = addField(doc.Meta, "Exporter's reference", s.References.ExportRef)
	doc.Meta = append(doc.Meta, Field{Label: "Total packages", Value: orDash(packagesShown(t)), Strong: true})
	doc.Meta = addField(doc.Meta, "Package numbers", numberedRange(t))
	doc.Meta = addField(doc.Meta, "Shipping marks", oneLine(mainMark(s)))
	doc.Meta = addField(doc.Meta, "Mode of transport", s.Terms.Mode.Name())
	doc.Meta = addField(doc.Meta, "Port / airport of loading", s.Terms.PortOfLoading)
	doc.Meta = addField(doc.Meta, "Port / airport of discharge", s.Terms.PortOfDischarge)
	doc.Meta = addField(doc.Meta, "Place of delivery", s.Terms.PlaceOfDelivery)
	doc.Meta = addField(doc.Meta, "Vessel / flight", joinRef(s.Terms.VesselFlight, s.Terms.VoyageNo))
	doc.Meta = addField(doc.Meta, "Container no(s).", s.Terms.Containers)
	doc.Meta = addField(doc.Meta, "Country of origin of goods", s.Terms.CountryOfOrigin)
	doc.Meta = addField(doc.Meta, "Country of final destination", s.Terms.CountryOfFinalDestination)

	packages := Table{
		Columns: []Column{
			{Label: "Package nos."},
			{Label: "Line"},
			{Label: "Description of goods", Wrap: true},
			{Label: "Packages", Align: "right"},
			{Label: "Per package", Align: "right"},
			{Label: "Total quantity", Align: "right"},
			{Label: "Net kg", Align: "right"},
			{Label: "Gross kg", Align: "right"},
			{Label: "CBM", Align: "right"},
		},
	}

	for _, group := range t.Groups {
		line, known := s.Line(group.LineRef)
		description := []string{line.Description}
		if !known {
			description = []string{"no invoice line " + group.LineRef}
		}
		if group.Note != "" {
			description = append(description, group.Note)
		}
		if group.Dimensions != "" {
			description = append(description, group.Dimensions)
		}

		cube := num(group.CubeTotal.CBM())
		if !group.Measured {
			cube = Cell{Text: "not measured", Align: "right", Muted: true}
		}

		packages.Rows = append(packages.Rows, row(
			text(orDash(group.Range())),
			text(group.LineRef),
			Cell{Text: description[0], Lines: description},
			num(fmt.Sprintf("%d %s", group.Count, plural(group.Kind, group.Count))),
			num(group.QtyEach.Decimal()+" "+orUnit(group.Unit)),
			num(group.QtyTotal.Decimal()+" "+orUnit(group.Unit)),
			num(group.NetTotal.Decimal()),
			num(group.GrossTotal.Decimal()),
			cube,
		))
	}

	cubeTotal := strongNum(t.Cube.CBM())
	if !t.Measured {
		cubeTotal = Cell{Text: "incomplete", Align: "right", Muted: true}
	}
	packages.Foot = append(packages.Foot, totalRow(
		Cell{Text: "Total", Span: 3},
		strongNum(fmt.Sprintf("%d", t.Packages)),
		text(""),
		text(""),
		strongNum(t.Net.Decimal()),
		strongNum(t.Gross.Decimal()),
		cubeTotal,
	))
	packages.Note = "The dimensions of each kind of package are given with its description. Where a package has not been measured on all three sides it adds nothing to the cubic measurement and says so."
	doc.Tables = append(doc.Tables, packages)

	// By invoice line, which is where the packing list is read against the
	// invoice. Showing it on the document itself is what lets a checker see
	// the tie rather than add it up.
	byLine := Table{
		Caption: "By invoice line",
		Columns: []Column{
			{Label: "Line"},
			{Label: "Description of goods", Wrap: true},
			{Label: "Packed as"},
			{Label: "Quantity on the invoice", Align: "right"},
			{Label: "Quantity packed", Align: "right"},
		},
	}
	for _, lineTally := range t.Lines {
		line, _ := s.Line(lineTally.Ref)
		rowOut := row(
			text(lineTally.Ref),
			Cell{Text: line.Description, Lines: []string{line.Description}},
			text(orDash(lineTally.Kinds)),
			num(lineTally.Invoiced.Decimal()+" "+orUnit(lineTally.Unit)),
			num(lineTally.Packed.Decimal()+" "+orUnit(lineTally.Unit)),
		)
		if !lineTally.Ties() {
			rowOut.Bad = true
			rowOut.Cells[4].Bad = true
		}
		byLine.Rows = append(byLine.Rows, rowOut)
	}
	byLine.Note = "The two quantity columns are one figure entered once. They are printed side by side so a checker can see that, rather than take it on trust."
	doc.Tables = append(doc.Tables, byLine)

	doc.Notes = append(doc.Notes,
		"No prices appear on this document. A packing list travels with the goods and is read where the commercial terms of the sale are not in question.",
		"Said to contain "+strings.ToLower(orDash(packagesShown(t)))+" — "+CountInWords(t.Packages)+" packages in all.")
	if !t.Measured && t.Packages > 0 {
		doc.Notes = append(doc.Notes, incompleteCubeSentence(t))
	}

	doc.Signature = Signature{Blocks: []SignatureBlock{
		{For: "For and on behalf of " + orDash(s.Parties.Exporter.Name), Who: "Authorised signatory", Note: "Date and place"},
		{For: "Packed and checked by", Who: "Name and signature", Note: "Date"},
	}}

	doc.Asserts = append(doc.Asserts,
		assertCount("number of packages", t.Packages, packagesShown(t)),
		assertCount("highest package number", t.LastNo, fmt.Sprintf("%d", t.LastNo)),
		assertWeight("net weight", t.Net, t.Net.Decimal()+" kg"),
		assertWeight("gross weight", t.Gross, t.Gross.Decimal()+" kg"),
	)
	if t.Measured {
		doc.Asserts = append(doc.Asserts, assertVolume("cubic measurement", t.Cube, t.Cube.CBM()+" CBM"))
	}
	for _, lineTally := range t.Lines {
		doc.Asserts = append(doc.Asserts,
			assertQty(figureOfLine(lineTally.Ref), lineTally.Packed, lineTally.Packed.Decimal()+" "+orUnit(lineTally.Unit)))
	}

	return doc
}

// buildWeightList builds the weight and measurement list: the same packing
// again, with the weights and sizes per package rather than the contents. A
// buyer's forwarder asks for this one, because it is what a quotation and a
// loading plan are worked out from.
func buildWeightList(s Shipment, t Tally) Document {
	doc := Document{
		Kind:        KindWeights,
		Code:        "Weights",
		Title:       "Weight and measurement list",
		Heading:     "WEIGHT AND MEASUREMENT LIST",
		Purpose:     "What each package weighs and measures, and what the carrier will charge the shipment on.",
		Reference:   s.References.InvoiceNo,
		Date:        s.References.InvoiceDate,
		ShowsValues: false,
	}
	doc.FileName = fileName("weight-list", s.References.InvoiceNo)

	doc.Parties = append(doc.Parties,
		PartyBlock{Label: "Exporter / shipper", Lines: s.Parties.Exporter.Lines()},
		PartyBlock{Label: "Consignee", Lines: s.Parties.Consignee.Lines()})

	doc.Meta = addField(doc.Meta, "Invoice no.", reference(s.References.InvoiceNo, s.References.InvoiceDate))
	doc.Meta = addField(doc.Meta, "Exporter's reference", s.References.ExportRef)
	doc.Meta = append(doc.Meta, Field{Label: "Total packages", Value: orDash(packagesShown(t)), Strong: true})
	doc.Meta = addField(doc.Meta, "Package numbers", numberedRange(t))
	doc.Meta = addField(doc.Meta, "Mode of transport", s.Terms.Mode.Name())
	doc.Meta = addField(doc.Meta, "Port / airport of loading", s.Terms.PortOfLoading)
	doc.Meta = addField(doc.Meta, "Port / airport of discharge", s.Terms.PortOfDischarge)

	detail := Table{
		Columns: []Column{
			{Label: "Package nos."},
			{Label: "Kind"},
			{Label: "Packages", Align: "right"},
			{Label: "Size (cm)"},
			{Label: "Net each", Align: "right"},
			{Label: "Tare each", Align: "right"},
			{Label: "Gross each", Align: "right"},
			{Label: "Net total", Align: "right"},
			{Label: "Gross total", Align: "right"},
			{Label: "CBM each", Align: "right"},
			{Label: "CBM total", Align: "right"},
		},
	}
	for _, group := range t.Groups {
		cubeEach, cubeTotal := num(group.CubeEach.Decimal()), num(group.CubeTotal.CBM())
		if !group.Measured {
			cubeEach = Cell{Text: dash, Align: "right", Muted: true}
			cubeTotal = Cell{Text: dash, Align: "right", Muted: true}
		}
		detail.Rows = append(detail.Rows, row(
			text(orDash(group.Range())),
			text(group.Kind),
			num(fmt.Sprintf("%d", group.Count)),
			text(orDash(group.Dimensions)),
			num(group.NetEach.Decimal()),
			num(group.TareEach.Decimal()),
			num(group.GrossEach.Decimal()),
			num(group.NetTotal.Decimal()),
			num(group.GrossTotal.Decimal()),
			cubeEach,
			cubeTotal,
		))
	}
	cubeFoot := strongNum(t.Cube.CBM())
	if !t.Measured {
		cubeFoot = Cell{Text: "incomplete", Align: "right", Muted: true}
	}
	detail.Foot = append(detail.Foot, totalRow(
		Cell{Text: "Total", Span: 2},
		strongNum(fmt.Sprintf("%d", t.Packages)),
		text(""),
		text(""),
		text(""),
		text(""),
		strongNum(t.Net.Decimal()),
		strongNum(t.Gross.Decimal()),
		text(""),
		cubeFoot,
	))
	detail.Note = "Tare is the weight of the packing itself: the gross weight less the net. All weights are in kilogrammes."
	doc.Tables = append(doc.Tables, detail)

	freight := FreightBasis(t, s.Terms.Mode, s.Terms.Divisor())
	doc.Totals = append(doc.Totals,
		Field{Label: "Net weight", Value: t.Net.Decimal() + " kg"},
		Field{Label: "Weight of packing (tare)", Value: t.Tare.Decimal() + " kg"},
		Field{Label: "Gross weight", Value: t.Gross.Decimal() + " kg", Strong: true})
	if t.Measured {
		doc.Totals = append(doc.Totals, Field{Label: "Cubic measurement", Value: t.Cube.CBM() + " CBM", Strong: true})
	} else {
		doc.Totals = append(doc.Totals, Field{Label: "Cubic measurement", Value: "incomplete", Muted: true})
	}

	switch s.Terms.Mode {
	case ModeAir, ModeCourier:
		doc.Totals = append(doc.Totals,
			Field{Label: fmt.Sprintf("Volumetric weight at %d cm³/kg", freight.Divisor), Value: freight.Volumetric.Decimal() + " kg"},
			Field{Label: "Chargeable weight", Value: freight.Chargeable.Decimal() + " kg", Strong: true, Note: "the greater of gross and volumetric, rounded up"})
		doc.Notes = append(doc.Notes, fmt.Sprintf(
			"Air freight is charged on the greater of the gross and the volumetric weight. On this shipment that is the %s. The volumetric divisor of %d cubic centimetres to the kilogramme is the air cargo industry's standard figure; a courier or express service may use another, so check the quotation.",
			freight.ChargedOn, freight.Divisor))
	case ModeSea:
		doc.Totals = append(doc.Totals,
			Field{Label: "Freight tons (weight or measurement)", Value: freight.FreightTonsDecimal(), Strong: true,
				Note: "one cubic metre or " + fmt.Sprintf("%d", SeaFreightTonKg) + " kg, whichever is the greater"})
		doc.Notes = append(doc.Notes, fmt.Sprintf(
			"Sea freight on a part container load is quoted on a weight-or-measurement basis: one freight ton is one cubic metre or %d kilogrammes, whichever gives the carrier the greater figure. On this shipment it is the %s. It is a commercial convention, not a tariff, and a carrier may quote otherwise.",
			SeaFreightTonKg, freight.ChargedOn))
	}
	if !freight.Complete {
		doc.Notes = append(doc.Notes, incompleteCubeSentence(t)+" Any freight basis worked out from it is short by the packages that were not measured.")
	}

	doc.Signature = Signature{Blocks: []SignatureBlock{
		{For: "For and on behalf of " + orDash(s.Parties.Exporter.Name), Who: "Authorised signatory", Note: "Date and place"},
		{For: "Weighed by", Who: "Name and signature", Note: "Date"},
	}}

	doc.Asserts = append(doc.Asserts,
		assertCount("number of packages", t.Packages, packagesShown(t)),
		assertCount("highest package number", t.LastNo, fmt.Sprintf("%d", t.LastNo)),
		assertWeight("net weight", t.Net, t.Net.Decimal()+" kg"),
		assertWeight("gross weight", t.Gross, t.Gross.Decimal()+" kg"))
	if t.Measured {
		doc.Asserts = append(doc.Asserts, assertVolume("cubic measurement", t.Cube, t.Cube.CBM()+" CBM"))
	}

	return doc
}

// buildMarkingSheet builds the marking sheet: what is stencilled on the
// outside of the packages, group by group, with the package numbers each group
// carries. The marks are how the goods are identified at a terminal where the
// documents are in somebody's briefcase three time zones away.
func buildMarkingSheet(s Shipment, t Tally) Document {
	doc := Document{
		Kind:        KindMarks,
		Code:        "Marks",
		Title:       "Shipping marks and numbers",
		Heading:     "SHIPPING MARKS AND NUMBERS",
		Purpose:     "What goes on the outside of each package, and which package numbers carry it.",
		Reference:   s.References.InvoiceNo,
		Date:        s.References.InvoiceDate,
		ShowsValues: false,
	}
	doc.FileName = fileName("marks", s.References.InvoiceNo)

	doc.Parties = append(doc.Parties,
		PartyBlock{Label: "Exporter / shipper", Lines: s.Parties.Exporter.Lines()},
		PartyBlock{Label: "Consignee", Lines: s.Parties.Consignee.Lines()})

	doc.Meta = addField(doc.Meta, "Invoice no.", reference(s.References.InvoiceNo, s.References.InvoiceDate))
	doc.Meta = addField(doc.Meta, "Buyer's order no.", s.References.PurchaseOrderNo)
	doc.Meta = append(doc.Meta, Field{Label: "Total packages", Value: orDash(packagesShown(t)), Strong: true})
	doc.Meta = addField(doc.Meta, "Package numbers", numberedRange(t))
	doc.Meta = addField(doc.Meta, "Port / airport of discharge", s.Terms.PortOfDischarge)

	mark := mainMark(s)
	marks := Table{
		Caption: "Mark on each package",
		Columns: []Column{
			{Label: "Package nos."},
			{Label: "Kind"},
			{Label: "Packages", Align: "right"},
			{Label: "Line"},
			{Label: "Mark as stencilled", Wrap: true},
		},
	}
	for _, group := range t.Groups {
		lines := markLines(mark, s.Marks.OriginMark, group)
		marks.Rows = append(marks.Rows, row(
			text(orDash(group.Range())),
			text(group.Kind),
			num(fmt.Sprintf("%d", group.Count)),
			text(group.LineRef),
			Cell{Text: strings.Join(lines, " / "), Lines: lines},
		))
	}
	marks.Note = "Each package carries the same main mark; only the package number changes. A side mark with the net and gross weight on it is usual on a carton and is required by some buyers."
	doc.Tables = append(doc.Tables, marks)

	side := Table{
		Caption: "Side mark, where the buyer asks for one",
		Columns: []Column{
			{Label: "Package nos."},
			{Label: "Net kg", Align: "right"},
			{Label: "Gross kg", Align: "right"},
			{Label: "Size (cm)"},
		},
	}
	for _, group := range t.Groups {
		side.Rows = append(side.Rows, row(
			text(orDash(group.Range())),
			num(group.NetEach.Decimal()),
			num(group.GrossEach.Decimal()),
			text(orDash(group.Dimensions)),
		))
	}
	side.Note = "The weights here are per package, not per group: that is what a side mark states."
	doc.Tables = append(doc.Tables, side)

	if s.Marks.OriginMark == "" {
		doc.Notes = append(doc.Notes,
			"No country-of-origin marking has been entered. Most importing countries require the goods or their packaging to be marked with the country of origin, and the requirement is the importing country's. Check what this destination asks for.")
	}
	doc.Notes = append(doc.Notes,
		"The package numbers above are consecutive and cover every package in the shipment, which is what makes the marks and the packing list the same document in two forms.")

	doc.Signature = Signature{Blocks: []SignatureBlock{
		{For: "Marked and checked by", Who: "Name and signature", Note: "Date"},
	}}

	doc.Asserts = append(doc.Asserts,
		assertCount("number of packages", t.Packages, packagesShown(t)),
		assertCount("highest package number", t.LastNo, fmt.Sprintf("%d", t.LastNo)))

	return doc
}

// mainMark returns the fixed part of the shipping mark: the exporter's own
// block where they have entered one, and otherwise a mark built the way marks
// are built — who it is for, against what order, to which port.
func mainMark(s Shipment) string {
	if s.Marks.Block != "" {
		return s.Marks.Block
	}

	var lines []string
	consignee := s.Parties.Consignee.Name
	if consignee == "" {
		if buyer, _ := s.Parties.ResolvedBuyer(); buyer.Name != "" {
			consignee = buyer.Name
		}
	}
	if consignee != "" {
		lines = append(lines, strings.ToUpper(consignee))
	}
	if s.References.PurchaseOrderNo != "" {
		lines = append(lines, "ORDER NO. "+strings.ToUpper(s.References.PurchaseOrderNo))
	} else if s.References.InvoiceNo != "" {
		lines = append(lines, "INVOICE NO. "+strings.ToUpper(s.References.InvoiceNo))
	}
	if s.Terms.PortOfDischarge != "" {
		lines = append(lines, strings.ToUpper(s.Terms.PortOfDischarge))
	}
	return strings.Join(lines, "\n")
}

// markLines builds the mark one group of packages carries: the main mark, the
// package numbers, and the country-of-origin marking.
func markLines(mark, origin string, group GroupTally) []string {
	var out []string
	for _, line := range strings.Split(mark, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	if group.Count > 0 {
		out = append(out, numberPrefix(group.Kind)+" "+group.Range())
	}
	if origin != "" {
		out = append(out, strings.ToUpper(origin))
	}
	return out
}

// numberPrefix is how a stencil labels the package number: a carton is C/NO.,
// and every other kind is written out.
func numberPrefix(kind string) string {
	switch kind {
	case "CARTON", "CARTONS", "":
		return "C/NO."
	default:
		return kind + " NO."
	}
}
