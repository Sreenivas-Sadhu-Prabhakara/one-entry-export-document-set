package exportdocs

import (
	"strings"
	"testing"
)

// documentText is every word a document would print, so an invariant about
// what must or must not appear on it can be checked over the whole thing.
func documentText(doc Document) string {
	var b strings.Builder
	write := func(s string) { b.WriteString(s); b.WriteString("\n") }

	write(doc.Heading)
	write(doc.Reference)
	write(doc.Words)
	write(doc.Endorsement)
	for _, block := range doc.Parties {
		write(block.Label)
		write(block.Note)
		for _, line := range block.Lines {
			write(line)
		}
	}
	for _, f := range doc.Meta {
		write(f.Label)
		write(f.Value)
		write(f.Note)
	}
	for _, f := range doc.Totals {
		write(f.Label)
		write(f.Value)
		write(f.Note)
	}
	for _, table := range doc.Tables {
		write(table.Caption)
		write(table.Note)
		for _, column := range table.Columns {
			write(column.Label)
		}
		for _, r := range append(append([]Row(nil), table.Rows...), table.Foot...) {
			for _, cell := range r.Cells {
				write(cell.Text)
				for _, line := range cell.Lines {
					write(line)
				}
			}
		}
	}
	for _, note := range append(append([]string(nil), doc.Notes...), doc.Declarations...) {
		write(note)
	}
	return b.String()
}

func TestAPackingListCarriesNoPrices(t *testing.T) {
	// A packing list travels with the goods and is opened by a warehouse. The
	// commercial terms of the sale are not its business, and leaving them off
	// is what the document is rather than an omission.
	set := Build(Sample(MarketIN))

	for _, kind := range []Kind{KindPacking, KindWeights, KindMarks} {
		doc, ok := set.Document(kind)
		if !ok {
			t.Fatalf("no %s in the set", kind)
		}
		t.Run(string(kind), func(t *testing.T) {
			if doc.ShowsValues {
				t.Fatal("this document is marked as carrying values")
			}
			text := documentText(doc)
			for _, forbidden := range []string{"USD", "57,205", "55,200", "41,400", "13,800", "Unit price", "Amount", "in words"} {
				if strings.Contains(text, forbidden) {
					t.Fatalf("a price reached the %s: %q appears on it", kind, forbidden)
				}
			}
			if doc.Words != "" {
				t.Fatal("an amount in words reached a document that carries no amounts")
			}
			if len(doc.Totals) > 0 {
				for _, f := range doc.Totals {
					if strings.Contains(f.Value, "USD") {
						t.Fatalf("%s: %s", f.Label, f.Value)
					}
				}
			}
		})
	}
}

func TestTheInvoiceAndProformaCarryTheMoney(t *testing.T) {
	set := Build(Sample(MarketIN))
	for _, kind := range []Kind{KindInvoice, KindProforma} {
		doc, _ := set.Document(kind)
		t.Run(string(kind), func(t *testing.T) {
			if !doc.ShowsValues {
				t.Fatal("this document should carry values")
			}
			text := documentText(doc)
			for _, want := range []string{"USD 57,205.00", "USD 55,200.00", "3.45", "US dollars fifty-seven thousand two hundred five only"} {
				if !strings.Contains(text, want) {
					t.Fatalf("%q does not appear on the %s", want, kind)
				}
			}
			if doc.Words != set.Totals.Words {
				t.Fatalf("the amount in words is %q, want %q", doc.Words, set.Totals.Words)
			}
		})
	}
}

func TestTheTaxEndorsementGoesOnTheInvoiceAndNotTheProforma(t *testing.T) {
	cases := []struct {
		name      string
		market    Market
		treatment Treatment
		rate      Pct
		want      string
	}{
		{"India, under a letter of undertaking", MarketIN, TreatmentINUnderLUT, 0, EndorsementINWithoutTax},
		{"India, on payment of integrated tax", MarketIN, TreatmentINWithIGST, 500, EndorsementINWithTax},
		{"the Philippines, a zero-rated sale", MarketPH, TreatmentPHZeroRated, 0, MarkingPHZeroRated},
		{"no treatment", MarketOther, TreatmentNone, 0, ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Sample(c.market)
			s.Parties.Exporter.Market = c.market
			s.Tax = Tax{Treatment: c.treatment, RatePct: c.rate}

			set := Build(s)
			invoice, _ := set.Document(KindInvoice)
			if invoice.Endorsement != c.want {
				t.Fatalf("the invoice is endorsed %q, want %q", invoice.Endorsement, c.want)
			}

			// A proforma invoice is an offer, not a tax invoice. Endorsing it
			// would be stating a tax position about a sale that has not
			// happened.
			proforma, _ := set.Document(KindProforma)
			if proforma.Endorsement != "" {
				t.Fatalf("the proforma invoice is endorsed %q", proforma.Endorsement)
			}
		})
	}
}

func TestTheEndorsementWordingIsTheWordingTheRuleGives(t *testing.T) {
	// Paraphrased, the endorsement is missing. These two strings are the whole
	// of what rule 46 requires of an export invoice, and a change to either of
	// them changes what the documents claim.
	cases := []struct {
		got  string
		want string
	}{
		{EndorsementINWithoutTax, "SUPPLY MEANT FOR EXPORT UNDER BOND OR LETTER OF UNDERTAKING WITHOUT PAYMENT OF INTEGRATED TAX"},
		{EndorsementINWithTax, "SUPPLY MEANT FOR EXPORT ON PAYMENT OF INTEGRATED TAX"},
		{MarkingPHZeroRated, "ZERO-RATED SALE"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Fatalf("the endorsement reads %q, want %q", c.got, c.want)
		}
	}

	endorsements := []struct {
		tax  Tax
		want string
	}{
		{Tax{Treatment: TreatmentINUnderLUT}, EndorsementINWithoutTax},
		{Tax{Treatment: TreatmentINWithIGST}, EndorsementINWithTax},
		{Tax{Treatment: TreatmentPHZeroRated}, MarkingPHZeroRated},
		{Tax{}, ""},
		{Tax{Treatment: Treatment("something else")}.Normalise(), ""},
	}
	for _, c := range endorsements {
		if got := c.tax.Endorsement(); got != c.want {
			t.Fatalf("%q endorses %q, want %q", c.tax.Treatment, got, c.want)
		}
	}
}

func TestTheDocumentsShowTheRightParties(t *testing.T) {
	t.Run("the buyer and the consignee are the same party", func(t *testing.T) {
		set := Build(Sample(MarketIN))
		invoice, _ := set.Document(KindInvoice)
		labels := partyLabels(invoice)
		if !has(labels, "Buyer and consignee") {
			t.Fatalf("the invoice's party blocks are %v", labels)
		}
		if has(labels, "Consignee — goods delivered to") {
			t.Fatal("the invoice shows a separate consignee when there is not one")
		}
	})

	t.Run("the buyer is not the consignee", func(t *testing.T) {
		// The Philippine sample is a buying house in Singapore ordering goods
		// delivered to California: the invoice has to name both, because the
		// party receiving the goods is not the party paying for them.
		set := Build(Sample(MarketPH))
		invoice, _ := set.Document(KindInvoice)
		labels := partyLabels(invoice)
		if !has(labels, "Buyer") {
			t.Fatalf("the invoice's party blocks are %v", labels)
		}
		if !has(labels, "Consignee — goods delivered to") {
			t.Fatalf("the invoice does not name the consignee separately: %v", labels)
		}

		packing, _ := set.Document(KindPacking)
		labels = partyLabels(packing)
		if !has(labels, "Consignee") {
			t.Fatalf("the packing list's party blocks are %v", labels)
		}
		if !has(labels, "Buyer (invoiced separately)") {
			t.Fatalf("the packing list does not say the buyer is somebody else: %v", labels)
		}
	})

	t.Run("a notify party left blank is the consignee", func(t *testing.T) {
		s := Sample(MarketIN)
		s.Parties.Notify = Party{}
		set := Build(s)

		packing, _ := set.Document(KindPacking)
		for _, block := range packing.Parties {
			if block.Label == "Notify party" {
				if !strings.Contains(block.Note, "notifies the consignee") {
					t.Fatalf("the notify block says %q", block.Note)
				}
				if len(block.Lines) == 0 || block.Lines[0] != s.Parties.Consignee.Name {
					t.Fatalf("the notify block reads %v", block.Lines)
				}
				return
			}
		}
		t.Fatal("the packing list has no notify party at all")
	})

	t.Run("a separate notify party is shown on the invoice", func(t *testing.T) {
		set := Build(Sample(MarketIN))
		invoice, _ := set.Document(KindInvoice)
		if !has(partyLabels(invoice), "Notify party") {
			t.Fatalf("the invoice does not show the notify party: %v", partyLabels(invoice))
		}
	})

	t.Run("the proforma invoice is addressed to the buyer alone", func(t *testing.T) {
		set := Build(Sample(MarketIN))
		proforma, _ := set.Document(KindProforma)
		if has(partyLabels(proforma), "Notify party") {
			t.Fatal("a proforma invoice has no notify party: nothing is being carried yet")
		}
	})
}

func partyLabels(doc Document) []string {
	out := make([]string, 0, len(doc.Parties))
	for _, block := range doc.Parties {
		out = append(out, block.Label)
	}
	return out
}

func has(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func TestFreightMarkingFollowsTheDeliveryTerm(t *testing.T) {
	cases := []struct {
		code string
		want string
	}{
		{"CIF", "FREIGHT PREPAID"},
		{"CIP", "FREIGHT PREPAID"},
		{"CFR", "FREIGHT PREPAID"},
		{"CPT", "FREIGHT PREPAID"},
		{"DAP", "FREIGHT PREPAID"},
		{"DDP", "FREIGHT PREPAID"},
		{"EXW", "FREIGHT COLLECT"},
		{"FCA", "FREIGHT COLLECT"},
		{"FOB", "FREIGHT COLLECT"},
		{"FAS", "FREIGHT COLLECT"},
	}
	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			rule, known := FindIncoterm(c.code)
			if got := freightMarking(rule, known); got != c.want {
				t.Fatalf("%s is marked %q, want %q", c.code, got, c.want)
			}
			if reason := freightMarkingReason(rule, known); !strings.Contains(reason, c.code) {
				t.Fatalf("the reason does not name the rule: %q", reason)
			}
		})
	}

	unknown, known := FindIncoterm("CANDF")
	if got := freightMarking(unknown, known); got != dash {
		t.Fatalf("with no rule the marking reads %q", got)
	}

	// On the document itself.
	set := Build(Sample(MarketIN))
	instructions, _ := set.Document(KindInstructions)
	if got := fieldValue(instructions.Meta, "Freight to be shown as"); got != "FREIGHT PREPAID" {
		t.Fatalf("the CIF instructions say %q", got)
	}
	set = Build(Sample(MarketPH))
	instructions, _ = set.Document(KindInstructions)
	if got := fieldValue(instructions.Meta, "Freight to be shown as"); got != "FREIGHT COLLECT" {
		t.Fatalf("the FOB instructions say %q", got)
	}
}

func TestTheMarkingSheetNumbersEveryPackage(t *testing.T) {
	set := Build(Sample(MarketIN))
	marks, _ := set.Document(KindMarks)
	text := documentText(marks)

	for _, want := range []string{"C/NO. 1-120", "C/NO. 121-168", "MADE IN INDIA", "NORDWIND HANDEL GMBH", "ORDER NO. NWH-2026-4471", "HAMBURG (DEHAM)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("%q does not appear on the marking sheet", want)
		}
	}
}

func TestMainMarkIsBuiltWhenNoneIsEntered(t *testing.T) {
	cases := []struct {
		name  string
		shape func(s *Shipment)
		want  []string
	}{
		{
			name:  "from the consignee, the order and the port",
			shape: func(s *Shipment) {},
			want:  []string{"NORDWIND HANDEL GMBH", "ORDER NO. NWH-2026-4471", "HAMBURG (DEHAM)"},
		},
		{
			name:  "the invoice number stands in for an order number",
			shape: func(s *Shipment) { s.References.PurchaseOrderNo = "" },
			want:  []string{"INVOICE NO. VKE/EXP/2026-27/0184"},
		},
		{
			name:  "the exporter's own mark is used as entered",
			shape: func(s *Shipment) { s.Marks.Block = "NWH\nHAMBURG\nSTYLE VK-184" },
			want:  []string{"NWH", "HAMBURG", "STYLE VK-184"},
		},
		{
			name: "the buyer stands in for a missing consignee name",
			shape: func(s *Shipment) {
				s.Parties.Buyer = Party{Name: "Harborline Trading", Address: "Singapore", Country: "SINGAPORE"}
				s.Parties.Consignee.Name = ""
			},
			want: []string{"HARBORLINE TRADING"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Sample(MarketIN)
			c.shape(&s)
			mark := mainMark(s.Normalise())
			for _, want := range c.want {
				if !strings.Contains(mark, want) {
					t.Fatalf("the mark is %q, which does not contain %q", mark, want)
				}
			}
		})
	}
}

func TestNumberPrefix(t *testing.T) {
	cases := []struct {
		kind string
		want string
	}{
		{"CARTON", "C/NO."},
		{"CARTONS", "C/NO."},
		{"", "C/NO."},
		{"CRATE", "CRATE NO."},
		{"PALLET", "PALLET NO."},
	}
	for _, c := range cases {
		if got := numberPrefix(c.kind); got != c.want {
			t.Fatalf("numberPrefix(%q) = %q, want %q", c.kind, got, c.want)
		}
	}
}

func TestAnIncompleteMeasurementIsSaidSoOnEveryDocument(t *testing.T) {
	s := Sample(MarketIN)
	s.Packages[1].Height = 0 // 48 cartons unmeasured

	set := Build(s)
	if set.Blocked {
		t.Fatalf("an unmeasured package should not stop the set: %s", set.Problem)
	}

	for _, kind := range []Kind{KindInvoice, KindPacking, KindWeights, KindInstructions} {
		doc, _ := set.Document(kind)
		t.Run(string(kind), func(t *testing.T) {
			text := documentText(doc)
			if !strings.Contains(text, "incomplete") && !strings.Contains(text, "not measured") {
				t.Fatalf("the %s prints a cubic measurement without saying it is incomplete", kind)
			}
			// 10.080 is the measured part. Printing it as the shipment's cube
			// would be a figure short by 48 cartons.
			if strings.Contains(text, "Cubic measurement\n10.080") {
				t.Fatalf("the %s prints a short cubic measurement as the total", kind)
			}
		})
	}

	// And the figure is not asserted at all, so nothing is cross-checked
	// against a measurement that was never taken.
	for _, line := range set.TieOut {
		if line.Figure == "cubic measurement" {
			t.Fatal("an incomplete cubic measurement should not be cross-checked as though it were the shipment's")
		}
	}
}

func TestReferenceAndJoinHelpers(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"a number and a date", reference("PO-4471", NewDate(2026, 10, 2)), "PO-4471 dated 2 October 2026"},
		{"a number alone", reference("PO-4471", Date{}), "PO-4471"},
		{"a date alone", reference("", NewDate(2026, 10, 2)), "dated 2 October 2026"},
		{"neither", reference("", Date{}), ""},
		{"two references", joinRef("MV Example Trader", "024W"), "MV Example Trader / 024W"},
		{"one reference", joinRef("MV Example Trader", ""), "MV Example Trader"},
		{"the other reference", joinRef("", "024W"), "024W"},
		{"no references", joinRef("", ""), ""},
		{"an address on one line", oneLine("Speicherstrasse 44\n20457 Hamburg"), "Speicherstrasse 44, 20457 Hamburg"},
		{"a figure or a dash", orDash(""), dash},
		{"a figure that is there", orDash("168 CARTONS"), "168 CARTONS"},
		{"a unit or a stand-in", orUnit(""), "units"},
		{"a unit that is there", orUnit("PCS"), "PCS"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %q, want %q", c.got, c.want)
			}
		})
	}
}

func TestFileNames(t *testing.T) {
	cases := []struct {
		code string
		ref  string
		want string
	}{
		{"Invoice", "VKE/EXP/2026-27/0184", "invoice-vke-exp-2026-27-0184"},
		{"packing-list", "MRW-2026-0338", "packing-list-mrw-2026-0338"},
		{"Invoice", "", "invoice"},
		{"Marks", "  ", "marks"},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			if got := fileName(c.code, c.ref); got != c.want {
				t.Fatalf("fileName(%q, %q) = %q, want %q", c.code, c.ref, got, c.want)
			}
		})
	}
}

func TestDueDateAndPresentationDeadline(t *testing.T) {
	cases := []struct {
		name      string
		shape     func(s *Shipment)
		due       Date
		deadline  Date
		creditDay int
	}{
		{
			name:      "no tenor, so nothing falls due",
			shape:     func(s *Shipment) {},
			due:       Date{},
			deadline:  NewDate(2026, 12, 9), // 18 November plus 21 days
			creditDay: UCPPresentationDays,
		},
		{
			name:      "thirty days from the bill of lading date",
			shape:     func(s *Shipment) { s.Terms.TenorDays = 30; s.Terms.TenorFrom = FromShipment },
			due:       NewDate(2026, 12, 18),
			deadline:  NewDate(2026, 12, 9),
			creditDay: UCPPresentationDays,
		},
		{
			name:      "thirty days from the invoice date",
			shape:     func(s *Shipment) { s.Terms.TenorDays = 30; s.Terms.TenorFrom = FromInvoice },
			due:       NewDate(2026, 12, 16),
			deadline:  NewDate(2026, 12, 9),
			creditDay: UCPPresentationDays,
		},
		{
			name:      "three months from shipment, landing on a short month",
			shape:     func(s *Shipment) { s.Terms.ShipmentDate = NewDate(2026, 11, 30); s.Terms.TenorMonths = 3 },
			due:       NewDate(2027, 2, 28),
			deadline:  NewDate(2026, 12, 15), // the credit expires before the 21 days are up
			creditDay: UCPPresentationDays,
		},
		{
			name:      "a credit with a presentation period of its own",
			shape:     func(s *Shipment) { s.Credit.PresentationDays = 10 },
			due:       Date{},
			deadline:  NewDate(2026, 11, 28),
			creditDay: 10,
		},
		{
			name:      "no credit, so no presentation deadline",
			shape:     func(s *Shipment) { s.Credit = Credit{} },
			due:       Date{},
			deadline:  Date{},
			creditDay: UCPPresentationDays,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Sample(MarketIN)
			c.shape(&s)
			s = s.Normalise()

			if got := s.DueDate(); got != c.due {
				t.Fatalf("DueDate = %s, want %s", got, c.due)
			}
			if got := s.PresentationDeadline(); got != c.deadline {
				t.Fatalf("PresentationDeadline = %s, want %s", got, c.deadline)
			}
			if got := s.Credit.Days(); got != c.creditDay {
				t.Fatalf("the credit allows %d days, want %d", got, c.creditDay)
			}
		})
	}

	if UCPPresentationDays != 21 {
		t.Fatalf("the default presentation period is %d days; the documentation states 21", UCPPresentationDays)
	}
}

func TestNormaliseFillsInWhatWasLeftOut(t *testing.T) {
	s := Shipment{
		Lines: []Line{
			{Description: " knitted t-shirts ", HSCode: "6109.10.00", Unit: " pcs ", Qty: 1000, UnitPrice: 10000},
			{Description: "polo shirts", Unit: "pcs", Qty: 1000, UnitPrice: 10000},
		},
		Packages: []PackageGroup{
			{LineRef: " 1 ", Count: 10, QtyEach: 100, NetEach: 1000, GrossEach: 2000},
			{LineRef: "2", Kind: " crate ", Count: 10, QtyEach: 100, NetEach: 1000, GrossEach: 2000},
		},
		Declarations: []string{" a declaration ", "", "   "},
		Terms:        Terms{Currency: " usd ", Incoterm: " cif "},
		Parties: Parties{
			Exporter:  Exporter{Party: Party{Name: " An Exporter ", Address: "one\n\n  two  \n"}},
			Consignee: Party{CountryCode: " de "},
		},
	}.Normalise()

	cases := []struct {
		name string
		got  string
		want string
	}{
		{"a line with no reference is numbered", s.Lines[0].Ref, "1"},
		{"and so is the next", s.Lines[1].Ref, "2"},
		{"a description is trimmed", s.Lines[0].Description, "knitted t-shirts"},
		{"a tariff code is reduced to digits", s.Lines[0].HSCode, "61091000"},
		{"a unit is upper-cased", s.Lines[0].Unit, "PCS"},
		{"a package group with no reference is numbered", s.Packages[0].Ref, "P1"},
		{"and so is the next", s.Packages[1].Ref, "P2"},
		{"a package kind defaults", s.Packages[0].Kind, "CARTON"},
		{"a package kind is upper-cased", s.Packages[1].Kind, "CRATE"},
		{"a line reference is trimmed", s.Packages[0].LineRef, "1"},
		{"a currency code is upper-cased", s.Terms.Currency, "USD"},
		{"an Incoterm is upper-cased", s.Terms.Incoterm, "CIF"},
		{"an address loses its blank lines", s.Parties.Exporter.Address, "one\ntwo"},
		{"a country code is upper-cased", s.Parties.Consignee.CountryCode, "DE"},
		{"a mode defaults to sea", string(s.Terms.Mode), "sea"},
		{"a market defaults", string(s.Parties.Exporter.Market), "IN"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %q, want %q", c.got, c.want)
			}
		})
	}

	if len(s.Declarations) != 1 || s.Declarations[0] != "a declaration" {
		t.Fatalf("declarations = %q", s.Declarations)
	}
	if s.Marks.StartNumber != 1 {
		t.Fatalf("package numbering starts at %d", s.Marks.StartNumber)
	}
}

func TestOriginOfALine(t *testing.T) {
	s := Shipment{
		Terms: Terms{CountryOfOrigin: "INDIA"},
		Lines: []Line{{Ref: "1"}, {Ref: "2", Origin: "BANGLADESH"}},
	}.Normalise()

	if got := s.OriginOf(s.Lines[0]); got != "INDIA" {
		t.Fatalf("a line with no origin of its own takes the shipment's, got %q", got)
	}
	if got := s.OriginOf(s.Lines[1]); got != "BANGLADESH" {
		t.Fatalf("a line with its own origin keeps it, got %q", got)
	}
}
