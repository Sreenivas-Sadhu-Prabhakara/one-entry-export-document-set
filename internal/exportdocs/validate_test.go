package exportdocs

import (
	"strings"
	"testing"
)

// found indexes findings by code.
func found(findings []Finding) map[string]Finding {
	out := make(map[string]Finding, len(findings))
	for _, f := range findings {
		out[f.Code] = f
	}
	return out
}

// codeList renders the codes found, for a failure message.
func codeList(findings []Finding) string {
	out := make([]string, 0, len(findings))
	for _, f := range findings {
		out = append(out, string(f.Severity)+":"+f.Code)
	}
	return strings.Join(out, " ")
}

func TestValidateTheWorkedSamplesAreClean(t *testing.T) {
	for _, market := range []Market{MarketIN, MarketPH} {
		t.Run(string(market), func(t *testing.T) {
			findings := Validate(Sample(market))
			if blockers := Blockers(findings); len(blockers) > 0 {
				t.Fatalf("the %s sample has %d blockers: %s", market, len(blockers), codeList(blockers))
			}
			if checks := Count(findings, Check); checks > 0 {
				t.Fatalf("the %s sample has %d things to check: %s", market, checks, codeList(findings))
			}
		})
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name     string
		shape    func(s *Shipment)
		want     string
		severity Severity
		absent   string
	}{
		// Parties.
		{"the exporter has no name", func(s *Shipment) { s.Parties.Exporter.Name = "" }, "PARTY-EXPORTER-NAME", Blocker, ""},
		{"the exporter has no address", func(s *Shipment) { s.Parties.Exporter.Address = "" }, "PARTY-EXPORTER-ADDRESS", Blocker, ""},
		{"the consignee has no name", func(s *Shipment) { s.Parties.Consignee.Name = "" }, "PARTY-CONSIGNEE-NAME", Blocker, ""},
		{"the consignee has no country", func(s *Shipment) { s.Parties.Consignee.Country = "" }, "PARTY-CONSIGNEE-COUNTRY", Blocker, ""},
		{"a buyer with no name", func(s *Shipment) { s.Parties.Buyer = Party{Address: "somewhere"} }, "PARTY-BUYER-NAME", Blocker, ""},
		{"a notify party with no name", func(s *Shipment) { s.Parties.Notify = Party{Address: "somewhere"} }, "PARTY-NOTIFY-NAME", Blocker, ""},
		{"a country code of the wrong shape", func(s *Shipment) { s.Parties.Consignee.CountryCode = "DEU" }, "PARTY-COUNTRY-CODE", Check, ""},

		// Registrations.
		{"a GSTIN that fails its check digit", func(s *Shipment) { s.Parties.Exporter.GSTIN = "29ABCDE1234F1ZX" }, "REG-GSTIN", Blocker, ""},
		{"a GSTIN belonging to another PAN", func(s *Shipment) { s.Parties.Exporter.IEC = "ZZZZZ9999Z" }, "REG-IEC-GSTIN-MISMATCH", Blocker, ""},
		{"no Importer-Exporter Code", func(s *Shipment) { s.Parties.Exporter.IEC = "" }, "REG-IEC-MISSING", Check, ""},
		{"an IEC of the wrong shape", func(s *Shipment) { s.Parties.Exporter.IEC = "0512345678"; s.Parties.Exporter.GSTIN = "" }, "REG-IEC-SHAPE", Blocker, ""},
		{"no GSTIN", func(s *Shipment) { s.Parties.Exporter.GSTIN = "" }, "REG-GSTIN-MISSING", Check, ""},

		// References and dates.
		{"no invoice number", func(s *Shipment) { s.References.InvoiceNo = "" }, "REF-INVOICE-NO", Blocker, ""},
		{"no invoice date", func(s *Shipment) { s.References.InvoiceDate = Date{} }, "REF-INVOICE-DATE", Blocker, ""},
		{"an invoice date that is not a date", func(s *Shipment) { s.References.InvoiceDate = Date{2026, 2, 30} }, "REF-INVOICE-DATE-BAD", Blocker, ""},
		{"an invoice dated before its order", func(s *Shipment) { s.References.InvoiceDate = NewDate(2026, 9, 1) }, "REF-INVOICE-BEFORE-ORDER", Check, ""},
		{"an invoice dated before its proforma", func(s *Shipment) {
			s.References.PurchaseOrderDate = Date{}
			s.References.InvoiceDate = NewDate(2026, 9, 1)
		}, "REF-INVOICE-BEFORE-PROFORMA", Check, ""},
		{"no proforma number", func(s *Shipment) { s.References.ProformaNo = "" }, "REF-PROFORMA-NO", Check, ""},
		{"no buyer's order number", func(s *Shipment) { s.References.PurchaseOrderNo = "" }, "REF-ORDER-NO", Check, ""},

		// Delivery term, mode and currency.
		{"no delivery term", func(s *Shipment) { s.Terms.Incoterm = "" }, "TERM-MISSING", Blocker, ""},
		{"a term that is not an Incoterms rule", func(s *Shipment) { s.Terms.Incoterm = "CANDF" }, "TERM-UNKNOWN", Blocker, ""},
		{"a term with no named place", func(s *Shipment) { s.Terms.NamedPlace = "" }, "TERM-NO-PLACE", Blocker, ""},
		{"a sea-only term on an air shipment", func(s *Shipment) { s.Terms.Mode = ModeAir }, "TERM-MODE", Blocker, ""},
		{"a sea-only term on a multimodal movement", func(s *Shipment) { s.Terms.Mode = ModeMulti }, "TERM-MODE-MULTIMODAL", Check, "TERM-MODE"},
		{"a mode this tool does not know", func(s *Shipment) { s.Terms.Mode = Mode("barge") }, "TERM-MODE-UNKNOWN", Check, ""},
		{"no currency", func(s *Shipment) { s.Terms.Currency = ""; s.Credit = Credit{} }, "CUR-MISSING", Blocker, ""},
		{"a currency code of the wrong shape", func(s *Shipment) { s.Terms.Currency = "DOLLARS"; s.Credit = Credit{} }, "CUR-SHAPE", Blocker, ""},
		{"a currency this build does not carry", func(s *Shipment) { s.Terms.Currency = "XTS"; s.Credit = Credit{} }, "CUR-UNKNOWN", Check, ""},
		{"no country of origin", func(s *Shipment) { s.Terms.CountryOfOrigin = "" }, "ORIGIN-MISSING", Blocker, ""},
		{"no country of final destination", func(s *Shipment) { s.Terms.CountryOfFinalDestination = "" }, "DESTINATION-MISSING", Check, ""},
		{"no port of loading", func(s *Shipment) { s.Terms.PortOfLoading = "" }, "ROUTE-POL", Check, ""},
		{"no port of discharge", func(s *Shipment) { s.Terms.PortOfDischarge = "" }, "ROUTE-POD", Check, ""},
		{"no payment terms", func(s *Shipment) { s.Terms.PaymentTerms = "" }, "PAY-TERMS", Check, ""},
		{"a tenor in both days and months", func(s *Shipment) { s.Terms.TenorDays = 30; s.Terms.TenorMonths = 1 }, "PAY-TENOR-BOTH", Check, ""},

		// Tax treatment.
		{"no tax treatment for an Indian exporter", func(s *Shipment) { s.Tax = Tax{} }, "TAX-NO-ENDORSEMENT", Blocker, ""},
		{"no rate on an export made on payment of tax", func(s *Shipment) { s.Tax = Tax{Treatment: TreatmentINWithIGST} }, "TAX-IGST-RATE", Blocker, ""},
		{"no letter of undertaking reference", func(s *Shipment) { s.Parties.Exporter.LUTNumber = "" }, "TAX-LUT-REF", Check, ""},
		{"the wrong market's endorsement", func(s *Shipment) { s.Tax = Tax{Treatment: TreatmentPHZeroRated} }, "TAX-TREATMENT-MARKET", Check, ""},

		// The goods.
		{"no goods at all", func(s *Shipment) { s.Lines = nil }, "LINE-NONE", Blocker, ""},
		{"two lines with one reference", func(s *Shipment) { s.Lines[1].Ref = "1" }, "LINE-REF-DUPLICATE", Blocker, ""},
		{"a line with no description", func(s *Shipment) { s.Lines[0].Description = "" }, "LINE-DESCRIPTION", Blocker, ""},
		{"a line with no unit of quantity", func(s *Shipment) { s.Lines[0].Unit = "" }, "LINE-UNIT", Blocker, ""},
		{"a line with no quantity", func(s *Shipment) { s.Lines[0].Qty = 0 }, "LINE-QTY", Blocker, ""},
		{"a negative unit price", func(s *Shipment) { s.Lines[0].UnitPrice = -100 }, "LINE-PRICE-NEGATIVE", Blocker, ""},
		{"a unit price of nothing", func(s *Shipment) { s.Lines[0].UnitPrice = 0 }, "LINE-PRICE-ZERO", Check, ""},
		{"goods not classified", func(s *Shipment) { s.Lines[0].HSCode = "" }, "LINE-HS-MISSING", Check, ""},
		{"a tariff code of four digits", func(s *Shipment) { s.Lines[0].HSCode = "6109" }, "LINE-HS-SHAPE", Blocker, ""},
		{"a six-digit code where eight are filed", func(s *Shipment) { s.Lines[0].HSCode = "610910" }, "LINE-HS-SHORT", Check, ""},
		{"one description classified two ways", func(s *Shipment) {
			s.Lines[1].Description = s.Lines[0].Description
		}, "LINE-HS-INCONSISTENT", Check, ""},

		// Packing, and the tie-out that matters most.
		{"nothing packed", func(s *Shipment) { s.Packages = nil }, "PACK-NONE", Blocker, ""},
		{"packed against a line that is not there", func(s *Shipment) { s.Packages[0].LineRef = "9" }, "PACK-NO-LINE", Blocker, ""},
		{"a group with no packages in it", func(s *Shipment) { s.Packages[0].Count = 0 }, "PACK-COUNT", Blocker, ""},
		{"a group with nothing in each package", func(s *Shipment) { s.Packages[0].QtyEach = 0 }, "PACK-QTY-EACH", Blocker, ""},
		{"a package with no net weight", func(s *Shipment) { s.Packages[0].NetEach = 0 }, "PACK-NET-EACH", Blocker, ""},
		{"gross and net the wrong way round", func(s *Shipment) {
			s.Packages[0].NetEach, s.Packages[0].GrossEach = s.Packages[0].GrossEach, s.Packages[0].NetEach
		}, "PACK-GROSS-BELOW-NET", Blocker, ""},
		{"packing that weighs nothing", func(s *Shipment) { s.Packages[0].GrossEach = s.Packages[0].NetEach }, "PACK-NO-TARE", Check, ""},
		{"a package not measured", func(s *Shipment) { s.Packages[0].Height = 0 }, "PACK-NOT-MEASURED", Check, ""},
		{"a measurement left incomplete", func(s *Shipment) { s.Packages[0].Height = 0 }, "TIE-CUBE-INCOMPLETE", Check, ""},
		{"two groups with one reference", func(s *Shipment) { s.Packages[1].Ref = "P1" }, "PACK-REF-DUPLICATE", Blocker, ""},
		{"more packed than invoiced", func(s *Shipment) { s.Packages[0].Count = 121 }, "TIE-LINE-QTY", Blocker, ""},
		{"less packed than invoiced", func(s *Shipment) { s.Packages[0].Count = 119 }, "TIE-LINE-QTY", Blocker, ""},
		{"a line invoiced and not packed", func(s *Shipment) { s.Packages = s.Packages[:1] }, "TIE-LINE-UNPACKED", Blocker, ""},

		// Money against the delivery term.
		{"a CIF invoice with no freight in it", func(s *Shipment) { s.Charges.Freight = 0 }, "MONEY-FREIGHT-MISSING", Blocker, ""},
		{"freight both in the price and beside it", func(s *Shipment) { s.Charges.FreightInPrice = true }, "MONEY-FREIGHT-BOTH", Check, ""},
		{"a CIF sale with nothing insured", func(s *Shipment) { s.Insurance = Insurance{} }, "MONEY-INSURANCE-MISSING", Blocker, ""},
		{"insured for less than the rules require", func(s *Shipment) { s.Insurance.Value = 572050000 }, "MONEY-INSURANCE-SHORT", Check, ""},
		{"the cover not stated", func(s *Shipment) { s.Insurance.Cover = "" }, "MONEY-INSURANCE-COVER", Check, ""},
		{"insurance charged both ways", func(s *Shipment) { s.Insurance.PremiumInPrice = true }, "MONEY-INSURANCE-BOTH", Check, ""},
		{"a discount larger than the shipment", func(s *Shipment) { s.Charges.Discount = 9999999999 }, "MONEY-TOTAL-NEGATIVE", Blocker, ""},

		// The letter of credit.
		{"a credit in another currency", func(s *Shipment) { s.Credit.Currency = "EUR" }, "LC-CURRENCY", Blocker, ""},
		{"an invoice over the credit", func(s *Shipment) { s.Credit.Amount = 10000000; s.Credit.TolerancePct = 0 }, "LC-OVERDRAWN", Blocker, ""},
		{"shipping after the latest shipment date", func(s *Shipment) { s.Terms.ShipmentDate = NewDate(2026, 12, 1) }, "LC-LATE-SHIPMENT", Blocker, ""},
		{"an invoice dated after the credit expired", func(s *Shipment) { s.Credit.Expiry = NewDate(2026, 11, 1) }, "LC-EXPIRED", Blocker, ""},
		{"the presentation deadline", func(s *Shipment) {}, "LC-PRESENTATION", Note, ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Sample(MarketIN)
			c.shape(&s)
			findings := Validate(s)
			index := found(findings)

			got, ok := index[c.want]
			if !ok {
				t.Fatalf("%s was not reported; got: %s", c.want, codeList(findings))
			}
			if got.Severity != c.severity {
				t.Fatalf("%s reported as %s, want %s", c.want, got.Severity, c.severity)
			}
			if got.What == "" {
				t.Fatalf("%s says nothing about what is wrong", c.want)
			}
			if got.Where == "" {
				t.Fatalf("%s does not say where it is", c.want)
			}
			if c.absent != "" {
				if _, clash := index[c.absent]; clash {
					t.Fatalf("%s should not have been reported as well", c.absent)
				}
			}
		})
	}
}

func TestValidateAlsoRunsOnThePhilippineSample(t *testing.T) {
	cases := []struct {
		name     string
		shape    func(s *Shipment)
		want     string
		severity Severity
	}{
		{"a TIN of the wrong shape", func(s *Shipment) { s.Parties.Exporter.TIN = "12345" }, "REG-TIN-SHAPE", Blocker},
		{"no TIN", func(s *Shipment) { s.Parties.Exporter.TIN = "" }, "REG-TIN-MISSING", Check},
		{"not marked as a zero-rated sale", func(s *Shipment) { s.Tax = Tax{} }, "TAX-NO-MARKING", Check},
		{"an Indian endorsement on a Philippine invoice", func(s *Shipment) { s.Tax = Tax{Treatment: TreatmentINUnderLUT} }, "TAX-TREATMENT-MARKET", Check},
		{"freight charged on an FOB sale", func(s *Shipment) { s.Charges.Freight = 1000000 }, "MONEY-FREIGHT-UNEXPECTED", Check},
		{"insurance charged on an FOB sale", func(s *Shipment) { s.Insurance.Premium = 100000 }, "MONEY-INSURANCE-UNEXPECTED", Check},
		{"a six-digit tariff code", func(s *Shipment) { s.Lines[0].HSCode = "940153" }, "LINE-HS-SHORT", Check},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Sample(MarketPH)
			c.shape(&s)
			index := found(Validate(s))
			got, ok := index[c.want]
			if !ok {
				t.Fatalf("%s was not reported; got: %s", c.want, codeList(Validate(s)))
			}
			if got.Severity != c.severity {
				t.Fatalf("%s reported as %s, want %s", c.want, got.Severity, c.severity)
			}
		})
	}
}

func TestValidateQuantityClashNamesBothDocumentsAndFigures(t *testing.T) {
	s := Sample(MarketIN)
	s.Packages[0].Count = 119 // one carton short of the invoiced quantity

	index := found(Validate(s))
	finding, ok := index["TIE-LINE-QTY"]
	if !ok {
		t.Fatal("a short-packed line was not reported")
	}
	if finding.Clash == nil {
		t.Fatal("a quantity that does not tie out must come with the clash on it")
	}

	clash := finding.Clash
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"the figure", clash.Figure, "quantity of line 1"},
		{"the invoice's figure", clash.Left, "12000 PCS"},
		{"the packing list's figure", clash.Right, "11900 PCS"},
		{"the difference", clash.Difference, "100 PCS"},
		{"the left document", clash.LeftDoc, "commercial invoice"},
		{"the right document", clash.RightDoc, "packing list"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("%s = %q, want %q", c.name, c.got, c.want)
			}
		})
	}
	if !strings.Contains(finding.Fix, "119 CARTONS") {
		t.Fatalf("the fix should show how the packed quantity was arrived at; it says %q", finding.Fix)
	}
}

func TestValidateOrdersWorstFirst(t *testing.T) {
	s := Sample(MarketIN)
	s.Packages[0].Count = 119   // a blocker
	s.Terms.PaymentTerms = ""   // a check
	s.Parties.Exporter.IEC = "" // another check

	findings := Validate(s)
	seen := map[Severity]bool{}
	rank := -1
	for _, f := range findings {
		if f.Severity.Rank() < rank {
			t.Fatalf("findings are out of order: %s after a worse one", f.Severity)
		}
		rank = f.Severity.Rank()
		seen[f.Severity] = true
	}
	if !seen[Blocker] || !seen[Check] {
		t.Fatalf("expected both blockers and checks, got %s", codeList(findings))
	}
}

func TestSeverityLabels(t *testing.T) {
	cases := []struct {
		severity Severity
		rank     int
		label    string
	}{
		{Blocker, 0, "Stops the set"},
		{Check, 1, "Check before sending"},
		{Note, 2, "Note"},
	}
	for _, c := range cases {
		if got := c.severity.Rank(); got != c.rank {
			t.Fatalf("%s ranks %d, want %d", c.severity, got, c.rank)
		}
		if got := c.severity.Label(); got != c.label {
			t.Fatalf("%s is labelled %q, want %q", c.severity, got, c.label)
		}
	}
}

func TestClashReadsAsOneLine(t *testing.T) {
	clash := Clash{
		Figure: "net weight", LeftDoc: "commercial invoice", RightDoc: "packing list",
		Left: "3564.000 kg", Right: "3560.000 kg", Difference: "4.000 kg",
	}
	want := "net weight: the commercial invoice says 3564.000 kg, the packing list says 3560.000 kg (a difference of 4.000 kg)"
	if got := clash.String(); got != want {
		t.Fatalf("Clash.String():\n got %q\nwant %q", got, want)
	}

	bare := Clash{Figure: "currency", LeftDoc: "invoice", RightDoc: "credit", Left: "USD", Right: "EUR"}
	if got := bare.String(); got != "currency: the invoice says USD, the credit says EUR" {
		t.Fatalf("a clash with no difference reads %q", got)
	}
}
