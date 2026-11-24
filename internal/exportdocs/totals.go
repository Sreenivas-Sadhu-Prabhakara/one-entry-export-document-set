package exportdocs

import (
	"fmt"
	"strings"
)

// The invoice total is the figure everything else is checked against: the
// letter of credit's amount, the bank's realisation, the customs declaration's
// value. It is built here, once, as the sum of line values that have each been
// rounded exactly once — not as the rounding of a sum, which is how an invoice
// comes to disagree with the lines printed above its own total.

// LineValue is one invoice line with its value worked out.
type LineValue struct {
	Ref         string `json:"ref"`
	Description string `json:"description"`
	HSCode      string `json:"hsCode"`
	HSFormatted string `json:"hsFormatted"`
	Origin      string `json:"origin"`
	Unit        string `json:"unit"`
	Qty         Qty    `json:"qty"`
	UnitPrice   Money  `json:"unitPrice"`
	Value       Money  `json:"value"`
	// Shown is the line's value as a document prints it: the currency code, the
	// figure grouped, to the currency's own number of places. It is here so
	// that nothing downstream has to format an amount for itself.
	Shown string `json:"shown"`
	Note  string `json:"note"`
}

// Addition is one charge added to, or taken off, the value of the goods.
type Addition struct {
	Label string `json:"label"`
	// Amount is the figure. A deduction is negative.
	Amount Money `json:"amount"`
	// InPrice says the charge is already inside the unit prices, so it is
	// stated on the invoice but not added to the total.
	InPrice bool `json:"inPrice"`
}

// Totals is the money side of the shipment, worked out.
type Totals struct {
	Currency      string `json:"currency"`
	CurrencyKnown bool   `json:"currencyKnown"`
	Digits        int    `json:"digits"`

	Lines []LineValue `json:"lines"`
	// GoodsValue is the sum of the line values: the value of the goods
	// themselves, before anything is added to or taken off it.
	GoodsValue Money `json:"goodsValue"`

	// Additions are the charges and the discount, in the order the invoice
	// shows them.
	Additions []Addition `json:"additions"`
	// AddedTotal is the net of the additions that are actually added.
	AddedTotal Money `json:"addedTotal"`

	// InvoiceValue is the value of the invoice in its delivery term: the goods
	// plus whatever the term puts on the seller.
	InvoiceValue Money `json:"invoiceValue"`

	// TaxLabel, TaxRate and Tax are the integrated tax, where the export is
	// being made on payment of it.
	TaxLabel string `json:"taxLabel"`
	TaxRate  Pct    `json:"taxRate"`
	Tax      Money  `json:"tax"`

	// Total is the figure at the foot of the invoice, which is what the
	// amount in words is of.
	Total Money `json:"total"`
	// Words is the total written out, correct for the currency.
	Words string `json:"words"`

	// GoodsShown, InvoiceShown and TotalShown are the three figures above as a
	// document prints them, so the one place that formats an amount is the one
	// place that knows the currency.
	GoodsShown   string `json:"goodsShown"`
	InvoiceShown string `json:"invoiceShown"`
	TotalShown   string `json:"totalShown"`

	// FOBValue is the invoice value less the freight and insurance shown on
	// it: the free-on-board value of the goods, which a customs declaration
	// and a bank's export record both ask for. It is derivable only where
	// freight and insurance are shown as figures rather than buried in the
	// unit prices, and Derivable says which.
	FOBValue     Money `json:"fobValue"`
	FOBDerivable bool  `json:"fobDerivable"`

	// TermLabel is the delivery term in full, edition and all, as a document
	// states it. TermShort is the same term without the edition, for labelling
	// the total: "Total invoice value, CIF Hamburg".
	TermLabel string `json:"termLabel"`
	TermShort string `json:"termShort"`
}

// Totalled works the money out. It reports an error only when a figure is too
// large to hold exactly.
func Totalled(s Shipment) (Totals, error) {
	currency, known := s.Currency()

	out := Totals{
		Currency:      currency.Code,
		CurrencyKnown: known,
		Digits:        currency.Digits,
	}

	for _, line := range s.Lines {
		value, err := line.Value(currency)
		if err != nil {
			return Totals{}, err
		}
		out.Lines = append(out.Lines, LineValue{
			Ref:         line.Ref,
			Description: line.Description,
			HSCode:      line.HSCode,
			HSFormatted: FormatHS(line.HSCode),
			Origin:      s.OriginOf(line),
			Unit:        line.Unit,
			Qty:         line.Qty,
			UnitPrice:   line.UnitPrice,
			Value:       value,
			Shown:       currency.Format(value),
			Note:        line.Note,
		})
		out.GoodsValue += value
	}

	rule, _ := s.Terms.Rule()

	// A charge marked as already inside the unit prices is stated on the
	// invoice and not added to it, whatever figure has been entered beside it.
	// Entering both is a contradiction, and the checks name it rather than
	// this quietly picking one.
	add := func(label string, amount Money, inPrice bool) {
		if amount == 0 && !inPrice {
			return
		}
		rounded := currency.Round(amount)
		out.Additions = append(out.Additions, Addition{Label: label, Amount: rounded, InPrice: inPrice})
		if !inPrice {
			out.AddedTotal += rounded
		}
	}

	freightLabel := "Freight"
	if rule.Code != "" && rule.SellerPaysFreight {
		freightLabel = "Freight to " + place(s.Terms.NamedPlace, rule.PlaceLabel)
	}
	add(freightLabel, s.Charges.Freight, s.Charges.FreightInPrice)
	add("Insurance", s.Insurance.Premium, s.Insurance.PremiumInPrice)
	add("Packing and crating", s.Charges.Packing, false)
	add("Inland haulage and terminal handling", s.Charges.Inland, false)
	add("Documentation and certification", s.Charges.Documentation, false)
	if label := s.Charges.OtherLabel; s.Charges.Other != 0 {
		if label == "" {
			label = "Other charges"
		}
		add(label, s.Charges.Other, false)
	}
	if s.Charges.Discount != 0 {
		label := s.Charges.DiscountLabel
		if label == "" {
			label = "Discount"
		}
		add("Less: "+label, -s.Charges.Discount.Abs(), false)
	}

	out.InvoiceValue = out.GoodsValue + out.AddedTotal
	out.Total = out.InvoiceValue

	if s.Tax.Treatment == TreatmentINWithIGST && s.Tax.RatePct > 0 {
		out.TaxLabel = fmt.Sprintf("Integrated tax at %s%%", s.Tax.RatePct)
		out.TaxRate = s.Tax.RatePct
		out.Tax = currency.Round(out.InvoiceValue.Of(s.Tax.RatePct))
		out.Total = out.InvoiceValue + out.Tax
	}

	out.Words = AmountInWords(out.Total, currency)
	out.GoodsShown = currency.Format(out.GoodsValue)
	out.InvoiceShown = currency.Format(out.InvoiceValue)
	out.TotalShown = currency.Format(out.Total)

	// The free-on-board value can only be got at by subtraction, so it is
	// derivable only where both freight and insurance are figures on the
	// invoice rather than amounts folded into the unit prices.
	out.FOBDerivable = !s.Charges.FreightInPrice && !s.Insurance.PremiumInPrice
	if out.FOBDerivable {
		out.FOBValue = out.InvoiceValue - currency.Round(s.Charges.Freight) - currency.Round(s.Insurance.Premium)
	}

	out.TermLabel = s.Terms.Term()
	out.TermShort = strings.TrimSpace(rule.Code + " " + s.Terms.NamedPlace)
	return out, nil
}

// place returns a named place, or a description of the place that is missing.
func place(named, label string) string {
	if named != "" {
		return named
	}
	return "the " + label
}

// Line returns a line's value.
func (t Totals) Line(ref string) (LineValue, bool) {
	for _, row := range t.Lines {
		if row.Ref == ref {
			return row, true
		}
	}
	return LineValue{}, false
}

// Coverage is the sum insured as a percentage of the invoice value, which is
// what an insuring Incoterm and most letters of credit set a floor under.
func (t Totals) Coverage(insuredValue Money) Pct {
	return PercentOf(insuredValue, t.InvoiceValue)
}
