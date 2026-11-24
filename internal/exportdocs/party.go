package exportdocs

import (
	"fmt"
	"strings"
)

// A shipment has more parties than most people expect, and the documents do
// not all show the same ones. The invoice is addressed to the party that owes
// the money. The packing list and the transport document are addressed to the
// party that receives the goods. Those are often the same party and sometimes
// are not: a buying house in Hong Kong orders and pays, and the goods go to a
// distribution centre in Rotterdam. The notify party is a third thing again —
// whoever the carrier telephones when the vessel arrives, which is frequently
// the consignee's customs broker and not the consignee.
//
// Get these crossed and the documents are internally inconsistent in a way
// that a bank spots at once: an invoice made out to one party and a packing
// list consigned to another, with nothing on either saying why.

// Party is a name and an address, which is what a document shows of a party.
type Party struct {
	// Name is the party's legal name as it should appear on the documents.
	Name string `json:"name"`
	// Address is the postal address, one line per line.
	Address string `json:"address"`
	// Country is the country's name, as a document prints it.
	Country string `json:"country"`
	// CountryCode is the ISO 3166-1 alpha-2 code, where one has been given.
	CountryCode string `json:"countryCode"`
	// Contact, Phone and Email are for the forwarding instructions and the
	// proforma invoice. They do not belong on a commercial invoice.
	Contact string `json:"contact"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	// Reference is whatever identifier this party is known by at the other
	// end: an EORI number, a VAT number, an importer's code. The label is
	// given with it because it differs by country.
	ReferenceLabel string `json:"referenceLabel"`
	Reference      string `json:"reference"`
}

// Normalise trims every field and collapses blank lines out of the address.
func (p Party) Normalise() Party {
	p.Name = strings.TrimSpace(p.Name)
	p.Address = normaliseLines(p.Address)
	p.Country = strings.TrimSpace(p.Country)
	p.CountryCode = NormaliseCountryCode(p.CountryCode)
	p.Contact = strings.TrimSpace(p.Contact)
	p.Phone = strings.TrimSpace(p.Phone)
	p.Email = strings.TrimSpace(p.Email)
	p.ReferenceLabel = strings.TrimSpace(p.ReferenceLabel)
	p.Reference = NormaliseRegistration(p.Reference)
	return p
}

// Empty reports whether the party has been left blank.
func (p Party) Empty() bool {
	return p.Name == "" && p.Address == "" && p.Country == ""
}

// Lines returns the party as a document shows it: the name, the address, the
// country, and the reference where there is one.
func (p Party) Lines() []string {
	var out []string
	if p.Name != "" {
		out = append(out, p.Name)
	}
	for _, line := range strings.Split(p.Address, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	if p.Country != "" {
		out = append(out, p.Country)
	}
	if p.Reference != "" {
		label := p.ReferenceLabel
		if label == "" {
			label = "Reference"
		}
		out = append(out, label+": "+p.Reference)
	}
	return out
}

// ContactLines returns the party's contact details, for the documents that
// carry them.
func (p Party) ContactLines() []string {
	var out []string
	if p.Contact != "" {
		out = append(out, "Attn: "+p.Contact)
	}
	if p.Phone != "" {
		out = append(out, "Tel: "+p.Phone)
	}
	if p.Email != "" {
		out = append(out, p.Email)
	}
	return out
}

// Exporter is the party shipping the goods, with the registrations its market
// requires on an export invoice.
type Exporter struct {
	Party
	// Market is where the exporter is registered, which decides which of the
	// registrations below apply and what the invoice has to endorse.
	Market Market `json:"market"`
	// IEC is the Importer-Exporter Code, for an exporter in India. It is the
	// exporter's PAN.
	IEC string `json:"iec"`
	// GSTIN is the Goods and Services Tax identification number, for an
	// exporter in India.
	GSTIN string `json:"gstin"`
	// TIN is the Taxpayer Identification Number, for an exporter in the
	// Philippines.
	TIN string `json:"tin"`
	// LUTNumber is the reference of the letter of undertaking an Indian
	// exporter shipping without payment of integrated tax holds.
	LUTNumber string `json:"lutNumber"`
	// ADCode is the authorised dealer code of the exporter's bank branch,
	// which an Indian shipping bill carries so the export proceeds can be
	// matched to the shipment.
	ADCode string `json:"adCode"`
	// Bank is where the proceeds are to be remitted, for the invoice's payment
	// instructions.
	Bank BankAccount `json:"bank"`
}

// Normalise trims the exporter's fields.
func (e Exporter) Normalise() Exporter {
	e.Party = e.Party.Normalise()
	if !e.Market.Valid() {
		e.Market = MarketIN
	}
	e.IEC = NormaliseRegistration(e.IEC)
	e.GSTIN = NormaliseRegistration(e.GSTIN)
	e.TIN = NormaliseRegistration(e.TIN)
	e.LUTNumber = strings.TrimSpace(e.LUTNumber)
	e.ADCode = NormaliseRegistration(e.ADCode)
	e.Bank = e.Bank.Normalise()
	return e
}

// RegistrationLines returns the registrations the exporter's market puts on an
// export invoice.
func (e Exporter) RegistrationLines() []string {
	var out []string
	switch e.Market {
	case MarketIN:
		if e.IEC != "" {
			out = append(out, "IEC: "+e.IEC)
		}
		if e.GSTIN != "" {
			out = append(out, "GSTIN: "+e.GSTIN)
		}
		if e.LUTNumber != "" {
			out = append(out, "LUT: "+e.LUTNumber)
		}
		if e.ADCode != "" {
			out = append(out, "AD code: "+e.ADCode)
		}
	case MarketPH:
		if e.TIN != "" {
			formatted, err := CheckPHTIN(e.TIN)
			if err != nil {
				formatted = e.TIN
			}
			out = append(out, "TIN: "+formatted)
		}
	default:
		if e.Reference != "" && e.ReferenceLabel == "" {
			out = append(out, "Reference: "+e.Reference)
		}
	}
	return out
}

// BankAccount is where the proceeds are to be remitted. It goes on the
// invoice, because a buyer paying by transfer pays against the invoice.
type BankAccount struct {
	Name    string `json:"name"`
	Branch  string `json:"branch"`
	Account string `json:"account"`
	SWIFT   string `json:"swift"`
	IFSC    string `json:"ifsc"`
	ADCode  string `json:"adCode"`
}

// Normalise trims the bank's fields.
func (b BankAccount) Normalise() BankAccount {
	b.Name = strings.TrimSpace(b.Name)
	b.Branch = normaliseLines(b.Branch)
	b.Account = NormaliseRegistration(b.Account)
	b.SWIFT = NormaliseRegistration(b.SWIFT)
	b.IFSC = NormaliseRegistration(b.IFSC)
	b.ADCode = NormaliseRegistration(b.ADCode)
	return b
}

// Empty reports whether no bank has been given.
func (b BankAccount) Empty() bool {
	return b.Name == "" && b.Account == "" && b.SWIFT == ""
}

// Lines returns the bank as the invoice shows it.
func (b BankAccount) Lines() []string {
	var out []string
	if b.Name != "" {
		out = append(out, b.Name)
	}
	for _, line := range strings.Split(b.Branch, "\n") {
		if strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	if b.Account != "" {
		out = append(out, "Account: "+b.Account)
	}
	if b.SWIFT != "" {
		out = append(out, "SWIFT: "+b.SWIFT)
	}
	if b.IFSC != "" {
		out = append(out, "IFSC: "+b.IFSC)
	}
	if b.ADCode != "" {
		out = append(out, "AD code: "+b.ADCode)
	}
	return out
}

// Parties is the whole party set of a shipment. Only the exporter and the
// consignee are required; the other three are resolved against them, and the
// documents say which way they were resolved rather than leaving a reader to
// work it out.
type Parties struct {
	Exporter  Exporter `json:"exporter"`
	Consignee Party    `json:"consignee"`
	// Notify is whoever the carrier notifies on arrival. Left blank it is the
	// consignee, and the transport document says so.
	Notify Party `json:"notify"`
	// Buyer is the party that placed the order and owes the money, where that
	// is not the consignee. Left blank the invoice is made out to the
	// consignee.
	Buyer Party `json:"buyer"`
	// Forwarder is the freight forwarder or customs broker the forwarding
	// instructions are addressed to.
	Forwarder Party `json:"forwarder"`
}

// Normalise trims every party.
func (p Parties) Normalise() Parties {
	p.Exporter = p.Exporter.Normalise()
	p.Consignee = p.Consignee.Normalise()
	p.Notify = p.Notify.Normalise()
	p.Buyer = p.Buyer.Normalise()
	p.Forwarder = p.Forwarder.Normalise()
	return p
}

// ResolvedBuyer returns the party the invoice is made out to, and reports
// whether that is the consignee. A buyer that is not the consignee is a third
// party the invoice has to name explicitly, because the goods are being
// delivered to someone who is not paying for them.
func (p Parties) ResolvedBuyer() (Party, bool) {
	if p.Buyer.Empty() {
		return p.Consignee, true
	}
	return p.Buyer, false
}

// ResolvedNotify returns the notify party, and reports whether that is the
// consignee.
func (p Parties) ResolvedNotify() (Party, bool) {
	if p.Notify.Empty() {
		return p.Consignee, true
	}
	return p.Notify, false
}

// BuyerDiffers reports whether the invoice is made out to a party other than
// the one receiving the goods.
func (p Parties) BuyerDiffers() bool {
	_, same := p.ResolvedBuyer()
	return !same
}

// Validate reports what is missing from the party set. A document set cannot
// be produced without an exporter and a consignee: between them they are the
// shipper and the receiver on every document in it.
func (p Parties) Validate() []Finding {
	var out []Finding

	if p.Exporter.Name == "" {
		out = append(out, Finding{
			Code: "PARTY-EXPORTER-NAME", Severity: Blocker, Where: "Parties",
			What: "The exporter has no name.",
			Fix:  "Enter the exporter's legal name as it is registered — it is the shipper on every document in the set.",
		})
	}
	if p.Exporter.Address == "" {
		out = append(out, Finding{
			Code: "PARTY-EXPORTER-ADDRESS", Severity: Blocker, Where: "Parties",
			What: "The exporter has no address.",
			Fix:  "Enter the exporter's address. An invoice without the seller's address is not a valid invoice in either market.",
		})
	}
	if p.Consignee.Name == "" {
		out = append(out, Finding{
			Code: "PARTY-CONSIGNEE-NAME", Severity: Blocker, Where: "Parties",
			What: "The consignee has no name.",
			Fix:  "Enter the consignee — the party the goods are being shipped to. If the buyer and the consignee are the same party, enter it here and leave the buyer blank.",
		})
	}
	if p.Consignee.Address == "" {
		out = append(out, Finding{
			Code: "PARTY-CONSIGNEE-ADDRESS", Severity: Blocker, Where: "Parties",
			What: "The consignee has no address.",
			Fix:  "Enter the consignee's full address, including the country. The address of delivery is a required particular on an export invoice.",
		})
	}
	if p.Consignee.Country == "" {
		out = append(out, Finding{
			Code: "PARTY-CONSIGNEE-COUNTRY", Severity: Blocker, Where: "Parties",
			What: "The consignee's country is missing.",
			Fix:  "Enter the country. An export invoice has to name the country of destination.",
		})
	}
	if !p.Buyer.Empty() && p.Buyer.Name == "" {
		out = append(out, Finding{
			Code: "PARTY-BUYER-NAME", Severity: Blocker, Where: "Parties",
			What: "A buyer has been entered without a name.",
			Fix:  "Give the buyer a name, or clear the buyer so the invoice is made out to the consignee.",
		})
	}
	if !p.Notify.Empty() && p.Notify.Name == "" {
		out = append(out, Finding{
			Code: "PARTY-NOTIFY-NAME", Severity: Blocker, Where: "Parties",
			What: "A notify party has been entered without a name.",
			Fix:  "Give the notify party a name, or clear it so the carrier notifies the consignee.",
		})
	}

	for _, check := range []struct {
		label string
		party Party
	}{
		{"exporter", p.Exporter.Party},
		{"consignee", p.Consignee},
		{"buyer", p.Buyer},
		{"notify party", p.Notify},
		{"forwarder", p.Forwarder},
	} {
		if check.party.CountryCode == "" {
			continue
		}
		if _, err := CheckCountryCode(check.party.CountryCode); err != nil {
			out = append(out, Finding{
				Code: "PARTY-COUNTRY-CODE", Severity: Check, Where: "Parties",
				What: fmt.Sprintf("The %s's country code does not look like a country code: %s", check.label, err),
				Fix:  "Use the two-letter ISO 3166-1 code, or leave it blank and let the country's name stand on its own.",
			})
		}
	}

	out = append(out, p.Exporter.validateRegistrations()...)
	return out
}

// validateRegistrations checks the exporter's registration numbers against
// their own shapes and check digits, and against each other.
func (e Exporter) validateRegistrations() []Finding {
	var out []Finding

	switch e.Market {
	case MarketIN:
		if e.IEC == "" {
			out = append(out, Finding{
				Code: "REG-IEC-MISSING", Severity: Check, Where: "Parties",
				What: "No Importer-Exporter Code has been entered.",
				Fix:  "An exporter in India needs an IEC to file a shipping bill, and buyers routinely ask to see it on the invoice. Enter it, or leave it off deliberately.",
			})
		} else if _, err := CheckIEC(e.IEC); err != nil {
			out = append(out, Finding{
				Code: "REG-IEC-SHAPE", Severity: Blocker, Where: "Parties",
				What: "The Importer-Exporter Code is not the right shape: " + err.Error(),
				Fix:  "An IEC is the exporter's ten-character PAN: five letters, four digits, a letter.",
			})
		}

		if e.GSTIN != "" {
			if _, err := CheckGSTIN(e.GSTIN); err != nil {
				out = append(out, Finding{
					Code: "REG-GSTIN", Severity: Blocker, Where: "Parties",
					What: "The GSTIN does not check out: " + err.Error(),
					Fix:  "Re-read the GSTIN off the registration certificate. A GSTIN carries its own check digit, so a mistyped or transposed character is caught here rather than at the portal.",
				})
			} else if pan := PANFromGSTIN(e.GSTIN); pan != "" && e.IEC != "" && pan != e.IEC {
				out = append(out, Finding{
					Code: "REG-IEC-GSTIN-MISMATCH", Severity: Blocker, Where: "Parties",
					What: fmt.Sprintf("The GSTIN belongs to PAN %s but the Importer-Exporter Code is %s.", pan, e.IEC),
					Fix:  "Both are tied to the same PAN. One of the two has been entered from another entity's paperwork — a sister concern, or a merchant exporter.",
				})
			}
		} else {
			out = append(out, Finding{
				Code: "REG-GSTIN-MISSING", Severity: Check, Where: "Parties",
				What: "No GSTIN has been entered.",
				Fix:  "An export invoice raised by a registered person carries the supplier's GSTIN. Enter it unless the exporter is genuinely unregistered.",
			})
		}

	case MarketPH:
		if e.TIN == "" {
			out = append(out, Finding{
				Code: "REG-TIN-MISSING", Severity: Check, Where: "Parties",
				What: "No Taxpayer Identification Number has been entered.",
				Fix:  "A Philippine sales invoice carries the seller's registered name, address and TIN. Enter it.",
			})
		} else if _, err := CheckPHTIN(e.TIN); err != nil {
			out = append(out, Finding{
				Code: "REG-TIN-SHAPE", Severity: Blocker, Where: "Parties",
				What: "The TIN is not the right shape: " + err.Error(),
				Fix:  "A TIN is nine digits, with a three-to-five-digit branch code after it where one applies.",
			})
		}
	}

	return out
}

// normaliseLines trims each line of a block of text and drops the blank ones,
// so an address pasted out of an email does not carry its spacing onto a
// document.
func normaliseLines(s string) string {
	raw := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
