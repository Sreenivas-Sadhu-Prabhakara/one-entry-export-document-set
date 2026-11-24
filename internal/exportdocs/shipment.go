package exportdocs

import (
	"fmt"
	"strings"
)

// Shipment is the one record the whole document set is derived from. Enter it
// once and every document in the set reads from it, so there is no second copy
// of a quantity to disagree with the first.
//
// It is deliberately a plain value with no pointers and no identity: it is
// copied, normalised and validated without surprising anybody, and the whole
// of it goes into one JSON file.
type Shipment struct {
	Parties    Parties        `json:"parties"`
	Terms      Terms          `json:"terms"`
	References References     `json:"references"`
	Tax        Tax            `json:"tax"`
	Credit     Credit         `json:"credit"`
	Insurance  Insurance      `json:"insurance"`
	Lines      []Line         `json:"lines"`
	Packages   []PackageGroup `json:"packages"`
	Charges    Charges        `json:"charges"`
	Marks      Marks          `json:"marks"`
	// Declarations are the lines the exporter adds at the foot of the invoice:
	// a statement of origin, a drawback declaration, whatever this buyer asks
	// for. They are the exporter's words, carried through as typed.
	Declarations []string `json:"declarations"`
}

// Line is one line of the invoice: goods of one description, at one price.
type Line struct {
	// Ref is how the line is referred to on the packing list and in the marks.
	// It is unique within the shipment.
	Ref string `json:"ref"`
	// Description is the goods as the invoice describes them. A customs
	// officer reads this against the tariff code, so "cotton knitted T-shirts,
	// men's, 180 GSM" beats "garments".
	Description string `json:"description"`
	// HSCode is the tariff classification.
	HSCode string `json:"hsCode"`
	// Origin is the country of origin of this line's goods, where it differs
	// from the shipment's. Left blank it is the shipment's.
	Origin string `json:"origin"`
	// Unit is the unit of quantity: PCS, KGS, SET, MTR. The same unit is used
	// on the invoice and in the packing, which is what lets the two tie.
	Unit string `json:"unit"`
	// Qty is the quantity invoiced.
	Qty Qty `json:"qty"`
	// UnitPrice is the price per unit, in the invoice currency, to four
	// decimal places.
	UnitPrice Money `json:"unitPrice"`
	// Note is anything else this line needs on the invoice: a style number, a
	// colour breakdown, "free of charge, value for customs purposes only".
	Note string `json:"note"`
}

// Key is the line's identity, which ignores how its reference was typed.
func (l Line) Key() string { return strings.ToUpper(strings.TrimSpace(l.Ref)) }

// Normalise trims the line's fields and puts its codes in standard form.
func (l Line) Normalise() Line {
	l.Ref = strings.TrimSpace(l.Ref)
	l.Description = normaliseLines(l.Description)
	l.HSCode = NormaliseHS(l.HSCode)
	l.Origin = strings.TrimSpace(l.Origin)
	l.Unit = strings.ToUpper(strings.TrimSpace(l.Unit))
	l.Note = strings.TrimSpace(l.Note)
	return l
}

// Value is the line's value: quantity times unit price, rounded once to the
// currency's minor unit. It is rounded here and nowhere else, so the figure
// printed on the invoice line is the figure added into the invoice total.
func (l Line) Value(c Currency) (Money, error) {
	raw, err := Extend(l.Qty, l.UnitPrice)
	if err != nil {
		return 0, fmt.Errorf("line %s: %w", l.Ref, err)
	}
	return c.Round(raw), nil
}

// PackageGroup is a number of identical packages holding one line's goods.
// Packing is entered this way because that is how it is done: so many cartons
// of so many pieces each, at a weight and a size each. A part carton at the end
// of a run is its own group, which is also how it has to appear on the packing
// list.
type PackageGroup struct {
	// Ref is how the group is referred to.
	Ref string `json:"ref"`
	// LineRef is the invoice line this group holds. Every package belongs to a
	// line, which is what makes the packing list and the invoice two views of
	// one fact rather than two documents to reconcile.
	LineRef string `json:"lineRef"`
	// Kind is what the packages are: CARTON, CRATE, PALLET, DRUM, BAG, BALE,
	// ROLL, CASE.
	Kind string `json:"kind"`
	// Count is how many packages there are in the group.
	Count int64 `json:"count"`
	// QtyEach is how much of the line's goods each package holds, in the
	// line's own unit of quantity.
	QtyEach Qty `json:"qtyEach"`
	// NetEach and GrossEach are the weights of one package in kilogrammes: the
	// goods alone, and the goods with their packing.
	NetEach   Weight `json:"netEach"`
	GrossEach Weight `json:"grossEach"`
	// Length, Width and Height are one package's outside dimensions in
	// centimetres. All three or none: a package measured on two sides has no
	// cubic measurement, and the documents say so rather than printing a zero.
	Length Dim `json:"length"`
	Width  Dim `json:"width"`
	Height Dim `json:"height"`
	// Note is anything the packing list needs about this group.
	Note string `json:"note"`
}

// Key is the group's identity.
func (g PackageGroup) Key() string { return strings.ToUpper(strings.TrimSpace(g.Ref)) }

// LineKey is the identity of the line this group holds.
func (g PackageGroup) LineKey() string { return strings.ToUpper(strings.TrimSpace(g.LineRef)) }

// Normalise trims the group's fields.
func (g PackageGroup) Normalise() PackageGroup {
	g.Ref = strings.TrimSpace(g.Ref)
	g.LineRef = strings.TrimSpace(g.LineRef)
	g.Kind = strings.ToUpper(strings.TrimSpace(g.Kind))
	if g.Kind == "" {
		g.Kind = DefaultPackageKind
	}
	g.Note = strings.TrimSpace(g.Note)
	return g
}

// DefaultPackageKind is what a package is called when nothing else is said.
const DefaultPackageKind = "CARTON"

// PackageKinds are the kinds of package the interface offers. Any other word
// is accepted as typed: the list is a convenience, not a restriction.
func PackageKinds() []string {
	return []string{"CARTON", "CASE", "CRATE", "PALLET", "DRUM", "BAG", "BALE", "ROLL", "BUNDLE", "BOX"}
}

// Units are the units of quantity the interface offers.
func Units() []string {
	return []string{"PCS", "NOS", "SET", "PRS", "DOZ", "KGS", "MTS", "MTR", "SQM", "CBM", "LTR", "BOX", "BAG", "ROL"}
}

// QtyTotal is how much of the line's goods the group holds altogether.
func (g PackageGroup) QtyTotal() (Qty, error) { return g.QtyEach.Times(g.Count) }

// NetTotal is the group's net weight.
func (g PackageGroup) NetTotal() (Weight, error) { return g.NetEach.Times(g.Count) }

// GrossTotal is the group's gross weight.
func (g PackageGroup) GrossTotal() (Weight, error) { return g.GrossEach.Times(g.Count) }

// TareEach is the weight of one package's own packing: its gross less its net.
func (g PackageGroup) TareEach() Weight { return g.GrossEach - g.NetEach }

// Measured reports whether the group has been measured on all three sides, and
// therefore has a cubic measurement at all.
func (g PackageGroup) Measured() bool { return g.Length > 0 && g.Width > 0 && g.Height > 0 }

// CubeEach is one package's volume.
func (g PackageGroup) CubeEach() (Volume, error) { return Cube(g.Length, g.Width, g.Height) }

// CubeTotal is the group's volume.
func (g PackageGroup) CubeTotal() (Volume, error) {
	each, err := g.CubeEach()
	if err != nil {
		return 0, err
	}
	return each.Times(g.Count)
}

// Dimensions renders the group's package size the way a packing list writes it.
func (g PackageGroup) Dimensions() string {
	if !g.Measured() {
		return ""
	}
	return g.Length.Decimal() + " × " + g.Width.Decimal() + " × " + g.Height.Decimal() + " cm"
}

// Terms is how, where and on what basis the goods are being sold and carried.
type Terms struct {
	// Incoterm is the three-letter rule, and NamedPlace the port or place that
	// completes it. Neither is any use without the other.
	Incoterm   string `json:"incoterm"`
	NamedPlace string `json:"namedPlace"`
	// Currency is the ISO 4217 code the invoice is drawn in.
	Currency string `json:"currency"`
	// Mode is how the goods travel.
	Mode Mode `json:"mode"`
	// PaymentTerms is how the exporter is to be paid, in the exporter's own
	// words: "100% advance", "irrevocable LC at sight", "30 days from bill of
	// lading date".
	PaymentTerms string `json:"paymentTerms"`
	// TenorDays and TenorMonths are the credit period, where there is one, for
	// working out the due date. One or the other, not both.
	TenorDays   int `json:"tenorDays"`
	TenorMonths int `json:"tenorMonths"`
	// TenorFrom is what the tenor runs from: the invoice date or the shipment
	// date.
	TenorFrom TenorBasis `json:"tenorFrom"`
	// CountryOfOrigin is where the goods were produced, which is a required
	// particular on an export invoice and is not the same thing as where they
	// are being shipped from.
	CountryOfOrigin string `json:"countryOfOrigin"`
	// CountryOfFinalDestination is where the goods are finally bound for,
	// which is not always the country of the port of discharge.
	CountryOfFinalDestination string `json:"countryOfFinalDestination"`
	// PortOfLoading, PortOfDischarge and PlaceOfDelivery are the routing.
	PortOfLoading   string `json:"portOfLoading"`
	PortOfDischarge string `json:"portOfDischarge"`
	PlaceOfDelivery string `json:"placeOfDelivery"`
	// PreCarriageBy and PlaceOfReceipt are how the goods reach the port.
	PreCarriageBy  string `json:"preCarriageBy"`
	PlaceOfReceipt string `json:"placeOfReceipt"`
	// VesselFlight, VoyageNo and Containers are filled in once they are known.
	VesselFlight string `json:"vesselFlight"`
	VoyageNo     string `json:"voyageNo"`
	Containers   string `json:"containers"`
	// PartialShipment and Transhipment are what the contract or the credit
	// allows, carried onto the documents as stated.
	PartialShipment string `json:"partialShipment"`
	Transhipment    string `json:"transhipment"`
	// ShipmentDate is when the goods went or are going on board, for the due
	// date and the presentation period.
	ShipmentDate Date `json:"shipmentDate"`
	// VolumetricDivisor overrides the volumetric divisor the chargeable weight
	// is worked out on, in cubic centimetres to the kilogramme. The air cargo
	// industry's standard figure is a commercial convention rather than a
	// tariff: a courier or an express service may quote on 5,000 or on a figure
	// of its own, and a forwarder's rate sheet says which. Left at nothing, the
	// standard figure applies.
	VolumetricDivisor int64 `json:"volumetricDivisor"`
}

// TenorBasis is what a credit period runs from.
type TenorBasis string

const (
	// FromInvoice runs the tenor from the invoice date.
	FromInvoice TenorBasis = "invoice"
	// FromShipment runs it from the shipment date, which is what "days from
	// B/L date" means.
	FromShipment TenorBasis = "shipment"
)

// Normalise trims the terms and puts the codes in standard form.
func (t Terms) Normalise() Terms {
	t.Incoterm = NormaliseIncotermCode(t.Incoterm)
	t.NamedPlace = strings.TrimSpace(t.NamedPlace)
	t.Currency = NormaliseCurrencyCode(t.Currency)
	t.PaymentTerms = strings.TrimSpace(t.PaymentTerms)
	if t.TenorFrom != FromInvoice && t.TenorFrom != FromShipment {
		t.TenorFrom = FromShipment
	}
	t.CountryOfOrigin = strings.TrimSpace(t.CountryOfOrigin)
	t.CountryOfFinalDestination = strings.TrimSpace(t.CountryOfFinalDestination)
	t.PortOfLoading = strings.TrimSpace(t.PortOfLoading)
	t.PortOfDischarge = strings.TrimSpace(t.PortOfDischarge)
	t.PlaceOfDelivery = strings.TrimSpace(t.PlaceOfDelivery)
	t.PreCarriageBy = strings.TrimSpace(t.PreCarriageBy)
	t.PlaceOfReceipt = strings.TrimSpace(t.PlaceOfReceipt)
	t.VesselFlight = strings.TrimSpace(t.VesselFlight)
	t.VoyageNo = strings.TrimSpace(t.VoyageNo)
	t.Containers = strings.TrimSpace(t.Containers)
	t.PartialShipment = strings.TrimSpace(t.PartialShipment)
	t.Transhipment = strings.TrimSpace(t.Transhipment)
	if t.Mode == "" {
		t.Mode = ModeSea
	}
	if t.VolumetricDivisor < 0 {
		t.VolumetricDivisor = 0
	}
	return t
}

// Divisor is the volumetric divisor that applies: the shipment's own where one
// has been entered, and the standard one where it has not.
func (t Terms) Divisor() int64 {
	if t.VolumetricDivisor > 0 {
		return t.VolumetricDivisor
	}
	return AirVolumetricDivisor
}

// Rule returns the Incoterm the terms name.
func (t Terms) Rule() (Incoterm, bool) { return FindIncoterm(t.Incoterm) }

// Money returns the invoice currency.
func (t Terms) Money() (Currency, bool) { return FindCurrency(t.Currency) }

// Term renders the delivery term as it belongs on a document.
func (t Terms) Term() string {
	rule, ok := t.Rule()
	if !ok {
		if t.Incoterm == "" {
			return ""
		}
		return strings.TrimSpace(t.Incoterm + " " + t.NamedPlace)
	}
	return rule.Term(t.NamedPlace)
}

// References are the numbers that let the buyer, the bank and the customs
// broker match this set of documents to an order and to each other.
type References struct {
	InvoiceNo    string `json:"invoiceNo"`
	InvoiceDate  Date   `json:"invoiceDate"`
	ProformaNo   string `json:"proformaNo"`
	ProformaDate Date   `json:"proformaDate"`
	// ProformaValidUntil is how long the offer stands. A proforma invoice
	// without it is an open-ended offer, which is not what the exporter meant
	// when prices move.
	ProformaValidUntil Date   `json:"proformaValidUntil"`
	PurchaseOrderNo    string `json:"purchaseOrderNo"`
	PurchaseOrderDate  Date   `json:"purchaseOrderDate"`
	// ExportRef is the exporter's own reference for the shipment, which ties
	// the set to their own file.
	ExportRef string `json:"exportRef"`
	// BookingRef is the forwarder's or carrier's booking reference.
	BookingRef string `json:"bookingRef"`
}

// Normalise trims the references.
func (r References) Normalise() References {
	r.InvoiceNo = strings.TrimSpace(r.InvoiceNo)
	r.ProformaNo = strings.TrimSpace(r.ProformaNo)
	r.PurchaseOrderNo = strings.TrimSpace(r.PurchaseOrderNo)
	r.ExportRef = strings.TrimSpace(r.ExportRef)
	r.BookingRef = strings.TrimSpace(r.BookingRef)
	return r
}

// Tax is how the export is being treated for tax, which decides the
// endorsement the invoice has to carry.
type Tax struct {
	Treatment Treatment `json:"treatment"`
	// RatePct is the rate of integrated tax charged, for an Indian export made
	// on payment of it. It depends on the goods, so this tool ships no default
	// for it: it is read off the rate notification for the tariff heading.
	RatePct Pct `json:"ratePct"`
}

// Treatment is a tax treatment of an export.
type Treatment string

const (
	// TreatmentNone applies no endorsement. An exporter who is not registered,
	// or who is outside both markets, is here.
	TreatmentNone Treatment = ""
	// TreatmentINUnderLUT is an export from India under bond or letter of
	// undertaking, without payment of integrated tax.
	TreatmentINUnderLUT Treatment = "in-lut"
	// TreatmentINWithIGST is an export from India on payment of integrated
	// tax, to be refunded.
	TreatmentINWithIGST Treatment = "in-igst"
	// TreatmentPHZeroRated is an export sale from the Philippines, which is a
	// zero-rated sale for value-added tax.
	TreatmentPHZeroRated Treatment = "ph-zero"
)

// EndorsementINWithoutTax and EndorsementINWithTax are the endorsements rule 46
// of the Central Goods and Services Tax Rules, 2017 requires on an export
// invoice, one or the other as the case may be. They are reproduced here in the
// wording the rule gives, because an endorsement paraphrased is an endorsement
// missing. The rule's full form also covers a supply to a special economic zone
// unit or developer for authorised operations; an exporter shipping to an SEZ
// should use that form of words instead.
const (
	EndorsementINWithoutTax = "SUPPLY MEANT FOR EXPORT UNDER BOND OR LETTER OF UNDERTAKING WITHOUT PAYMENT OF INTEGRATED TAX"
	EndorsementINWithTax    = "SUPPLY MEANT FOR EXPORT ON PAYMENT OF INTEGRATED TAX"
)

// MarkingPHZeroRated is the marking the National Internal Revenue Code
// requires on an invoice for a zero-rated sale: the term written or printed
// prominently on the face of the invoice.
const MarkingPHZeroRated = "ZERO-RATED SALE"

// Endorsement returns the words the treatment puts on the invoice.
func (t Tax) Endorsement() string {
	switch t.Treatment {
	case TreatmentINUnderLUT:
		return EndorsementINWithoutTax
	case TreatmentINWithIGST:
		return EndorsementINWithTax
	case TreatmentPHZeroRated:
		return MarkingPHZeroRated
	default:
		return ""
	}
}

// Normalise puts the treatment in a known state.
func (t Tax) Normalise() Tax {
	switch t.Treatment {
	case TreatmentINUnderLUT, TreatmentINWithIGST, TreatmentPHZeroRated:
	default:
		t.Treatment = TreatmentNone
	}
	if t.Treatment != TreatmentINWithIGST {
		t.RatePct = 0
	}
	return t
}

// Credit is the letter of credit the shipment is being made under, where there
// is one. Everything here is optional: a shipment on open account or against
// advance payment has none of it.
type Credit struct {
	Number       string `json:"number"`
	Date         Date   `json:"date"`
	IssuingBank  string `json:"issuingBank"`
	AdvisingBank string `json:"advisingBank"`
	// Currency and Amount are the credit's own, to be read against the
	// invoice's.
	Currency string `json:"currency"`
	Amount   Money  `json:"amount"`
	// TolerancePct is the tolerance the credit allows on its amount, where it
	// states one.
	TolerancePct Pct `json:"tolerancePct"`
	// LatestShipment and Expiry are the dates the credit sets.
	LatestShipment Date `json:"latestShipment"`
	Expiry         Date `json:"expiry"`
	// PresentationDays is the period the credit allows for presenting
	// documents after shipment. Left at zero, the default of the uniform
	// customs and practice applies.
	PresentationDays int    `json:"presentationDays"`
	PlaceOfExpiry    string `json:"placeOfExpiry"`
}

// UCPPresentationDays is the period for presenting documents that article
// 14(c) of UCP 600 supplies when a credit states none: not later than
// twenty-one calendar days after the date of shipment, and in any event not
// later than the expiry date of the credit. A credit that states its own
// period overrides it, which is why this is a default and not a rule.
const UCPPresentationDays = 21

// Normalise trims the credit's fields.
func (c Credit) Normalise() Credit {
	c.Number = strings.TrimSpace(c.Number)
	c.IssuingBank = normaliseLines(c.IssuingBank)
	c.AdvisingBank = normaliseLines(c.AdvisingBank)
	c.Currency = NormaliseCurrencyCode(c.Currency)
	c.PlaceOfExpiry = strings.TrimSpace(c.PlaceOfExpiry)
	if c.PresentationDays < 0 {
		c.PresentationDays = 0
	}
	return c
}

// Empty reports whether there is no credit.
func (c Credit) Empty() bool {
	return c.Number == "" && c.Amount == 0 && c.Expiry.IsZero() && c.IssuingBank == ""
}

// Days is the presentation period that applies: the credit's own where it
// states one, and the uniform customs and practice default where it does not.
func (c Credit) Days() int {
	if c.PresentationDays > 0 {
		return c.PresentationDays
	}
	return UCPPresentationDays
}

// Charges are what the invoice adds to, or takes off, the value of the goods.
// Whether each one is already inside the unit prices or added as its own line
// is the exporter's to say, and it has to be said, because an Incoterm that
// puts freight on the seller and an invoice with no freight in it are a
// contradiction a buyer's bank will find.
type Charges struct {
	// Freight is the main carriage, where the invoice carries it.
	Freight Money `json:"freight"`
	// FreightInPrice says the freight is already inside the unit prices rather
	// than added on. The invoice then says so instead of showing a figure.
	FreightInPrice bool `json:"freightInPrice"`
	// Packing, Inland, Documentation and Other are the charges an export
	// invoice commonly itemises.
	Packing       Money `json:"packing"`
	Inland        Money `json:"inland"`
	Documentation Money `json:"documentation"`
	// Other is anything else, with a label.
	OtherLabel string `json:"otherLabel"`
	Other      Money  `json:"other"`
	// Discount is taken off the total.
	Discount Money `json:"discount"`
	// DiscountLabel says what the discount is for.
	DiscountLabel string `json:"discountLabel"`
}

// Normalise trims the labels.
func (c Charges) Normalise() Charges {
	c.OtherLabel = strings.TrimSpace(c.OtherLabel)
	c.DiscountLabel = strings.TrimSpace(c.DiscountLabel)
	return c
}

// Insurance is the cover, where the seller is insuring. It is here rather than
// in Charges because the Incoterm asks two questions about it — is it covered,
// and for how much — and only one of them is an amount on the invoice.
type Insurance struct {
	// Premium is the insurance element of the invoice, where the invoice
	// carries it.
	Premium Money `json:"premium"`
	// PremiumInPrice says the premium is already inside the unit prices.
	PremiumInPrice bool `json:"premiumInPrice"`
	// Value is the sum insured.
	Value Money `json:"value"`
	// Policy, Insurer and Cover are what the certificate will say.
	Policy  string `json:"policy"`
	Insurer string `json:"insurer"`
	Cover   string `json:"cover"`
}

// Normalise trims the insurance fields.
func (i Insurance) Normalise() Insurance {
	i.Policy = strings.TrimSpace(i.Policy)
	i.Insurer = normaliseLines(i.Insurer)
	i.Cover = strings.TrimSpace(i.Cover)
	return i
}

// Covered reports whether the seller is insuring at all: either a premium on
// the invoice, a premium inside the prices, or a sum insured recorded.
func (i Insurance) Covered() bool {
	return i.Premium > 0 || i.PremiumInPrice || i.Value > 0 || i.Policy != ""
}

// Marks is the shipping mark — the block of text stencilled on the outside of
// every package, which is how the goods are identified when the documents are
// somewhere else entirely.
type Marks struct {
	// Block is the side mark, one line per line. Left blank, a mark is built
	// from the consignee, the order number and the destination.
	Block string `json:"block"`
	// OriginMark is the country-of-origin marking on the package: "MADE IN
	// INDIA". Many markets require it on the goods or the packaging, and the
	// requirement is the importing country's, not the exporter's.
	OriginMark string `json:"originMark"`
	// StartNumber is the number of the first package. It is 1 unless this
	// shipment continues a numbering that has already begun.
	StartNumber int64 `json:"startNumber"`
}

// Normalise trims the marks and gives the numbering a start.
func (m Marks) Normalise() Marks {
	m.Block = normaliseLines(m.Block)
	m.OriginMark = strings.TrimSpace(m.OriginMark)
	if m.StartNumber < 1 {
		m.StartNumber = 1
	}
	return m
}

// Normalise puts the whole shipment in standard form. It is called on the way
// in and on the way out, so nothing downstream has to wonder whether a code
// has been upper-cased or an address trimmed.
func (s Shipment) Normalise() Shipment {
	s.Parties = s.Parties.Normalise()
	s.Terms = s.Terms.Normalise()
	s.References = s.References.Normalise()
	s.Tax = s.Tax.Normalise()
	s.Credit = s.Credit.Normalise()
	s.Insurance = s.Insurance.Normalise()
	s.Charges = s.Charges.Normalise()
	s.Marks = s.Marks.Normalise()

	lines := make([]Line, 0, len(s.Lines))
	for i, line := range s.Lines {
		line = line.Normalise()
		if line.Ref == "" {
			line.Ref = fmt.Sprintf("%d", i+1)
		}
		lines = append(lines, line)
	}
	s.Lines = lines

	groups := make([]PackageGroup, 0, len(s.Packages))
	for i, group := range s.Packages {
		group = group.Normalise()
		if group.Ref == "" {
			group.Ref = fmt.Sprintf("P%d", i+1)
		}
		groups = append(groups, group)
	}
	s.Packages = groups

	declarations := make([]string, 0, len(s.Declarations))
	for _, d := range s.Declarations {
		if d = strings.TrimSpace(d); d != "" {
			declarations = append(declarations, d)
		}
	}
	s.Declarations = declarations

	return s
}

// Currency returns the invoice currency, and whether this build carries it.
func (s Shipment) Currency() (Currency, bool) { return s.Terms.Money() }

// Line returns the line a reference names.
func (s Shipment) Line(ref string) (Line, bool) {
	key := strings.ToUpper(strings.TrimSpace(ref))
	for _, line := range s.Lines {
		if line.Key() == key {
			return line, true
		}
	}
	return Line{}, false
}

// OriginOf returns the country of origin that applies to a line: its own where
// it has one, and the shipment's otherwise.
func (s Shipment) OriginOf(l Line) string {
	if l.Origin != "" {
		return l.Origin
	}
	return s.Terms.CountryOfOrigin
}

// DueDate works out when payment falls due, from the tenor and what it runs
// from. It returns a zero date when there is no tenor to count.
func (s Shipment) DueDate() Date {
	from := s.References.InvoiceDate
	if s.Terms.TenorFrom == FromShipment && !s.Terms.ShipmentDate.IsZero() {
		from = s.Terms.ShipmentDate
	}
	if from.IsZero() {
		return Date{}
	}
	switch {
	case s.Terms.TenorMonths > 0:
		return from.AddMonths(s.Terms.TenorMonths)
	case s.Terms.TenorDays > 0:
		return from.AddDays(s.Terms.TenorDays)
	default:
		return Date{}
	}
}

// PresentationDeadline works out the last day documents may be presented under
// the credit: the presentation period after the date of shipment, or the
// credit's expiry, whichever falls first. It returns a zero date when there is
// no credit or no shipment date to count from.
func (s Shipment) PresentationDeadline() Date {
	if s.Credit.Empty() || s.Terms.ShipmentDate.IsZero() {
		return Date{}
	}
	deadline := s.Terms.ShipmentDate.AddDays(s.Credit.Days())
	if !s.Credit.Expiry.IsZero() && s.Credit.Expiry.Before(deadline) {
		return s.Credit.Expiry
	}
	return deadline
}
