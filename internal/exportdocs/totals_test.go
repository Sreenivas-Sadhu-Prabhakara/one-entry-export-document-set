package exportdocs

import "testing"

func TestTotalledLineValuesAreRoundedOnce(t *testing.T) {
	// Three lines whose values are each half a cent. Rounded one at a time
	// they come to three cents; rounding their sum instead gives two. The
	// invoice prints the three lines, so the total has to be the sum of what
	// is printed.
	s := Shipment{
		Terms: Terms{Currency: "USD", Incoterm: "FOB", NamedPlace: "Chennai", Mode: ModeSea},
		Lines: []Line{
			{Ref: "1", Unit: "PCS", Qty: 1000, UnitPrice: 50},
			{Ref: "2", Unit: "PCS", Qty: 1000, UnitPrice: 50},
			{Ref: "3", Unit: "PCS", Qty: 1000, UnitPrice: 50},
		},
	}

	totals, err := Totalled(s.Normalise())
	if err != nil {
		t.Fatalf("Totalled: %v", err)
	}
	for i, line := range totals.Lines {
		if line.Value != 100 {
			t.Fatalf("line %d printed as %s, want 0.01", i+1, line.Value)
		}
	}
	if totals.GoodsValue != 300 {
		t.Fatalf("value of goods = %s, want 0.03 (the sum of the lines as printed)", totals.GoodsValue)
	}
}

func TestTotalledWorkedExample(t *testing.T) {
	totals, err := Totalled(Sample(MarketIN).Normalise())
	if err != nil {
		t.Fatalf("Totalled: %v", err)
	}

	cases := []struct {
		name string
		got  string
		want string
	}{
		{"line 1", totals.Lines[0].Value.Decimal(), "41400.0000"},
		{"line 2", totals.Lines[1].Value.Decimal(), "13800.0000"},
		{"value of goods", totals.GoodsValue.Decimal(), "55200.0000"},
		{"invoice value", totals.InvoiceValue.Decimal(), "57205.0000"},
		{"total", totals.Total.Decimal(), "57205.0000"},
		{"free-on-board value", totals.FOBValue.Decimal(), "55200.0000"},
		{"term", totals.TermLabel, "CIF Hamburg Incoterms 2020"},
		{"in words", totals.Words, "US dollars fifty-seven thousand two hundred five only"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("%s = %q, want %q", c.name, c.got, c.want)
			}
		})
	}

	if !totals.FOBDerivable {
		t.Fatal("freight and insurance are both figures on this invoice, so the FOB value is derivable")
	}
	if len(totals.Additions) != 2 {
		t.Fatalf("%d additions, want freight and insurance", len(totals.Additions))
	}
	if totals.Additions[0].Label != "Freight to Hamburg" {
		t.Fatalf("the freight line reads %q", totals.Additions[0].Label)
	}
}

func TestTotalledCharges(t *testing.T) {
	base := func() Shipment {
		return Shipment{
			Terms: Terms{Currency: "USD", Incoterm: "CIF", NamedPlace: "Hamburg", Mode: ModeSea},
			Lines: []Line{{Ref: "1", Unit: "PCS", Qty: 1000000, UnitPrice: 10000}}, // 1,000 x 1.00
		}
	}

	cases := []struct {
		name     string
		shape    func(s *Shipment)
		goods    Money
		added    Money
		invoice  Money
		total    Money
		fobKnown bool
		fob      Money
	}{
		{
			name:  "nothing added",
			shape: func(s *Shipment) {},
			goods: 10000000, added: 0, invoice: 10000000, total: 10000000, fobKnown: true, fob: 10000000,
		},
		{
			name:  "freight and insurance added",
			shape: func(s *Shipment) { s.Charges.Freight = 1000000; s.Insurance.Premium = 100000 },
			goods: 10000000, added: 1100000, invoice: 11100000, total: 11100000, fobKnown: true, fob: 10000000,
		},
		{
			name:  "freight already inside the unit prices is not added",
			shape: func(s *Shipment) { s.Charges.FreightInPrice = true; s.Insurance.Premium = 100000 },
			goods: 10000000, added: 100000, invoice: 10100000, total: 10100000, fobKnown: false,
		},
		{
			name: "packing, haulage and documentation",
			shape: func(s *Shipment) {
				s.Charges.Packing = 450000
				s.Charges.Inland = 280000
				s.Charges.Documentation = 120000
			},
			goods: 10000000, added: 850000, invoice: 10850000, total: 10850000, fobKnown: true, fob: 10850000,
		},
		{
			name:  "a discount comes off",
			shape: func(s *Shipment) { s.Charges.Discount = 500000 },
			goods: 10000000, added: -500000, invoice: 9500000, total: 9500000, fobKnown: true, fob: 9500000,
		},
		{
			name:  "a discount entered as a negative still comes off",
			shape: func(s *Shipment) { s.Charges.Discount = -500000 },
			goods: 10000000, added: -500000, invoice: 9500000, total: 9500000, fobKnown: true, fob: 9500000,
		},
		{
			name: "integrated tax on an export made on payment of it",
			shape: func(s *Shipment) {
				s.Tax = Tax{Treatment: TreatmentINWithIGST, RatePct: 500}
			},
			goods: 10000000, added: 0, invoice: 10000000, total: 10500000, fobKnown: true, fob: 10000000,
		},
		{
			name: "no tax is added under a letter of undertaking",
			shape: func(s *Shipment) {
				s.Tax = Tax{Treatment: TreatmentINUnderLUT, RatePct: 500}
			},
			goods: 10000000, added: 0, invoice: 10000000, total: 10000000, fobKnown: true, fob: 10000000,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := base()
			c.shape(&s)
			totals, err := Totalled(s.Normalise())
			if err != nil {
				t.Fatalf("Totalled: %v", err)
			}
			if totals.GoodsValue != c.goods {
				t.Fatalf("goods = %s, want %s", totals.GoodsValue, c.goods)
			}
			if totals.AddedTotal != c.added {
				t.Fatalf("added = %s, want %s", totals.AddedTotal, c.added)
			}
			if totals.InvoiceValue != c.invoice {
				t.Fatalf("invoice value = %s, want %s", totals.InvoiceValue, c.invoice)
			}
			if totals.Total != c.total {
				t.Fatalf("total = %s, want %s", totals.Total, c.total)
			}
			if totals.FOBDerivable != c.fobKnown {
				t.Fatalf("FOBDerivable = %v, want %v", totals.FOBDerivable, c.fobKnown)
			}
			if c.fobKnown && totals.FOBValue != c.fob {
				t.Fatalf("FOB value = %s, want %s", totals.FOBValue, c.fob)
			}
		})
	}
}

func TestTotalledChargeAlreadyInThePriceIsStatedNotAdded(t *testing.T) {
	s := Shipment{
		Terms:     Terms{Currency: "USD", Incoterm: "CIF", NamedPlace: "Hamburg", Mode: ModeSea},
		Lines:     []Line{{Ref: "1", Unit: "PCS", Qty: 1000000, UnitPrice: 10000}},
		Charges:   Charges{FreightInPrice: true},
		Insurance: Insurance{PremiumInPrice: true},
	}
	totals, err := Totalled(s.Normalise())
	if err != nil {
		t.Fatalf("Totalled: %v", err)
	}
	if len(totals.Additions) != 2 {
		t.Fatalf("%d additions; both should be stated on the invoice", len(totals.Additions))
	}
	for _, addition := range totals.Additions {
		if !addition.InPrice {
			t.Fatalf("%q should be marked as inside the unit prices", addition.Label)
		}
	}
	if totals.AddedTotal != 0 {
		t.Fatalf("added = %s; a charge inside the prices is not added again", totals.AddedTotal)
	}
}

func TestTotalledWordsFollowTheTotal(t *testing.T) {
	cases := []struct {
		name     string
		currency string
		qty      Qty
		price    Money
		want     string
	}{
		{"a round figure", "USD", 1000, 10000, "US dollars one only"},
		{"nothing at all", "USD", 1000, 0, "US dollars zero only"},
		{"with cents", "USD", 1000, 12345, "US dollars one and cents twenty-three only"},
		{"in rupees", "INR", 1000, 12345678900, "Rupees twelve lakh thirty-four thousand five hundred sixty-seven and paise eighty-nine only"},
		{"in yen", "JPY", 1000, 15004900, "Yen one thousand five hundred only"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Shipment{
				Terms: Terms{Currency: c.currency, Incoterm: "FOB", NamedPlace: "Chennai", Mode: ModeSea},
				Lines: []Line{{Ref: "1", Unit: "PCS", Qty: c.qty, UnitPrice: c.price}},
			}
			totals, err := Totalled(s.Normalise())
			if err != nil {
				t.Fatalf("Totalled: %v", err)
			}
			if totals.Words != c.want {
				t.Fatalf("words = %q, want %q", totals.Words, c.want)
			}
			currency, _ := FindCurrency(c.currency)
			if AmountInWords(totals.Total, currency) != totals.Words {
				t.Fatal("the words on the invoice are not the words for the total on it")
			}
		})
	}
}

func TestTotalledRefusesAFigureTooLargeToHold(t *testing.T) {
	s := Shipment{
		Terms: Terms{Currency: "USD", Incoterm: "FOB", NamedPlace: "Chennai", Mode: ModeSea},
		Lines: []Line{{Ref: "1", Unit: "PCS", Qty: maxQty + 1, UnitPrice: 10000}},
	}
	if _, err := Totalled(s.Normalise()); err == nil {
		t.Fatal("a quantity beyond the bound should be refused")
	}
}

func TestTotalledCoverage(t *testing.T) {
	totals := Totals{InvoiceValue: 572050000}
	cases := []struct {
		insured Money
		want    Pct
	}{
		{629255000, 11000}, // exactly 110%
		{572050000, 10000},
		{630000000, 11013},
		{0, 0},
	}
	for _, c := range cases {
		if got := totals.Coverage(c.insured); got != c.want {
			t.Fatalf("Coverage(%s) = %s%%, want %s%%", c.insured, got, c.want)
		}
	}
}

func TestTotalQuantityOnlyAddsLikeUnits(t *testing.T) {
	cases := []struct {
		name  string
		lines []LineValue
		want  string
	}{
		{"nothing", nil, ""},
		{"one unit throughout", []LineValue{{Unit: "PCS", Qty: 12000000}, {Unit: "PCS", Qty: 2400000}}, "14400 PCS"},
		{"two different units", []LineValue{{Unit: "PCS", Qty: 12000000}, {Unit: "KGS", Qty: 2400000}}, dash},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := totalQuantity(Totals{Lines: c.lines}); got != c.want {
				t.Fatalf("totalQuantity = %q, want %q", got, c.want)
			}
		})
	}
}

func TestUnitPriceKeepsItsPlacesWhenItNeedsThem(t *testing.T) {
	usd, _ := FindCurrency("USD")
	cases := []struct {
		name  string
		price Money
		want  string
	}{
		{"a round price shows the currency's places", 34500, "3.45"},
		{"a four-place price keeps all four", 1275, "0.1275"},
		{"a price with a third place keeps four", 12750, "1.2750"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := unitPrice(c.price, usd); got != c.want {
				t.Fatalf("unitPrice(%s) = %q, want %q", c.price, got, c.want)
			}
		})
	}
}

func TestTheInvoiceAddsUpOnItsOwnFace(t *testing.T) {
	// The relation a bank's checker works through with a finger on the page:
	// the lines add to the value of goods, the charges shown add to the invoice
	// value, and the tax takes it to the total. Each of those has to hold on
	// the figures as printed, not on the figures before rounding.
	cases := []struct {
		name  string
		shape func(s *Shipment)
	}{
		{"the worked Indian shipment", func(s *Shipment) {}},
		{"with every charge and a discount", func(s *Shipment) {
			s.Charges.Packing = 4500000
			s.Charges.Inland = 2800000
			s.Charges.Documentation = 1200000
			s.Charges.OtherLabel = "Certification"
			s.Charges.Other = 650000
			s.Charges.DiscountLabel = "Early settlement"
			s.Charges.Discount = 5000000
		}},
		{"with integrated tax on top", func(s *Shipment) {
			s.Tax = Tax{Treatment: TreatmentINWithIGST, RatePct: 500}
		}},
		{"with freight inside the unit prices", func(s *Shipment) {
			s.Charges = Charges{FreightInPrice: true}
		}},
		{"with prices that each round up", func(s *Shipment) {
			for i := range s.Lines {
				s.Lines[i].Qty = 1000
				s.Lines[i].UnitPrice = 50
			}
		}},
		{"in a currency with no minor unit", func(s *Shipment) {
			s.Terms.Currency = "JPY"
			s.Credit = Credit{}
			for i := range s.Lines {
				s.Lines[i].UnitPrice = 4875000 // 487.50, which has no place in the yen
			}
		}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Sample(MarketIN)
			c.shape(&s)
			totals, err := Totalled(s.Normalise())
			if err != nil {
				t.Fatalf("Totalled: %v", err)
			}
			currency, _ := s.Currency()

			var lines Money
			for _, line := range totals.Lines {
				if !currency.Rounded(line.Value) {
					t.Fatalf("line %s is printed as %s, which is not a figure %s can show", line.Ref, line.Value, currency.Code)
				}
				lines += line.Value
			}
			if lines != totals.GoodsValue {
				t.Fatalf("the lines add to %s and the value of goods is printed as %s", lines, totals.GoodsValue)
			}

			added := Money(0)
			for _, addition := range totals.Additions {
				if addition.InPrice {
					continue
				}
				added += addition.Amount
			}
			if got := totals.GoodsValue + added; got != totals.InvoiceValue {
				t.Fatalf("the goods and the charges come to %s and the invoice value is printed as %s", got, totals.InvoiceValue)
			}
			if got := totals.InvoiceValue + totals.Tax; got != totals.Total {
				t.Fatalf("the invoice value and the tax come to %s and the total is printed as %s", got, totals.Total)
			}
			if !currency.Rounded(totals.Total) {
				t.Fatalf("the total is %s, which is not a figure %s can show", totals.Total, currency.Code)
			}
			if totals.Words != AmountInWords(totals.Total, currency) {
				t.Fatalf("the words are not the words for the total printed")
			}
		})
	}
}
