package exportdocs

import (
	"fmt"
	"strings"
)

// Validate reports everything wrong with a shipment, worst first. It is the
// first of the two passes that stand between a shipment and a document set:
// this one reads the shipment, and CrossCheck reads the finished documents.
//
// It is a pure function of the shipment. Nothing here looks at a file, a clock
// or a network, which is why every rule below can be put in a table and tested.
func Validate(s Shipment) []Finding {
	s = s.Normalise()

	var out []Finding
	out = append(out, s.Parties.Validate()...)
	out = append(out, validateReferences(s)...)
	out = append(out, validateTerms(s)...)
	out = append(out, validateTax(s)...)
	out = append(out, validateLines(s)...)
	out = append(out, validatePacking(s)...)
	out = append(out, validateMoney(s)...)
	out = append(out, validateCredit(s)...)
	return SortFindings(out)
}

// validateReferences checks the numbers and dates that identify the set.
func validateReferences(s Shipment) []Finding {
	var out []Finding
	r := s.References

	if r.InvoiceNo == "" {
		out = append(out, Finding{
			Code: "REF-INVOICE-NO", Severity: Blocker, Where: "References",
			What: "The invoice has no number.",
			Fix:  "Give the invoice a number from your own series. Every document in the set refers to it, and so will the shipping bill, the bill of lading and the bank's record of the proceeds.",
		})
	}
	if r.InvoiceDate.IsZero() {
		out = append(out, Finding{
			Code: "REF-INVOICE-DATE", Severity: Blocker, Where: "References",
			What: "The invoice has no date.",
			Fix:  "Date the invoice. The date is a required particular, and the credit period and the presentation period are both counted from a date.",
		})
	} else if !r.InvoiceDate.Valid() {
		out = append(out, Finding{
			Code: "REF-INVOICE-DATE-BAD", Severity: Blocker, Where: "References",
			What: "The invoice date is not a real date: " + r.InvoiceDate.String(),
			Fix:  "Enter the date as YYYY-MM-DD.",
		})
	}

	if !r.PurchaseOrderDate.IsZero() && !r.InvoiceDate.IsZero() && r.InvoiceDate.Before(r.PurchaseOrderDate) {
		out = append(out, Finding{
			Code: "REF-INVOICE-BEFORE-ORDER", Severity: Check, Where: "References",
			What: fmt.Sprintf("The invoice is dated %s, which is before the order it is against (%s).", r.InvoiceDate.Long(), r.PurchaseOrderDate.Long()),
			Fix:  "An invoice dated before its own order is the sort of thing a bank queries. Check which of the two dates is wrong.",
		})
	}
	if !r.ProformaDate.IsZero() && !r.InvoiceDate.IsZero() && r.InvoiceDate.Before(r.ProformaDate) {
		out = append(out, Finding{
			Code: "REF-INVOICE-BEFORE-PROFORMA", Severity: Check, Where: "References",
			What: fmt.Sprintf("The invoice is dated %s, before the proforma invoice it follows (%s).", r.InvoiceDate.Long(), r.ProformaDate.Long()),
			Fix:  "Check the two dates. The proforma is the offer and comes first.",
		})
	}
	if r.ProformaNo == "" {
		out = append(out, Finding{
			Code: "REF-PROFORMA-NO", Severity: Check, Where: "References",
			What: "The proforma invoice has no number of its own.",
			Fix:  "A proforma invoice is a document in its own right and is numbered separately from the commercial invoice — a buyer opening a letter of credit quotes its number in the credit. Number it, or ignore the proforma in this set if the order was placed without one.",
		})
	}
	if r.PurchaseOrderNo == "" {
		out = append(out, Finding{
			Code: "REF-ORDER-NO", Severity: Check, Where: "References",
			What: "No buyer's order number has been entered.",
			Fix:  "Almost every buyer asks for their own order or contract number on the invoice and the packing list, and a letter of credit usually requires it. Enter it if you have one.",
		})
	}

	return out
}

// validateTerms checks the delivery term, the mode, the currency and the
// routing against each other.
func validateTerms(s Shipment) []Finding {
	var out []Finding
	t := s.Terms

	rule, known := t.Rule()
	switch {
	case t.Incoterm == "":
		out = append(out, Finding{
			Code: "TERM-MISSING", Severity: Blocker, Where: "Terms",
			What: "No delivery term has been chosen.",
			Fix:  "Choose the Incoterms rule the sale is on. Without it the invoice total says nothing about what it includes, and neither party knows where cost and risk pass.",
		})
	case !known:
		out = append(out, Finding{
			Code: "TERM-UNKNOWN", Severity: Blocker, Where: "Terms",
			What: fmt.Sprintf("%q is not one of the eleven Incoterms %s rules.", t.Incoterm, IncotermsEdition),
			Fix:  "Use one of " + strings.Join(IncotermCodes(), ", ") + ".",
		})
	default:
		if t.NamedPlace == "" {
			out = append(out, Finding{
				Code: "TERM-NO-PLACE", Severity: Blocker, Where: "Terms",
				What: fmt.Sprintf("%s has been chosen with no %s.", rule.Code, rule.PlaceLabel),
				Fix:  fmt.Sprintf("An Incoterms rule is the code and a place: %q, not %q. Name the %s.", rule.Code+" Nhava Sheva", rule.Code, rule.PlaceLabel),
			})
		}
		if !rule.SuitsMode(t.Mode) {
			fix := fmt.Sprintf("%s is for sea and inland waterway carriage: it puts delivery alongside or on board a vessel.", rule.Code)
			if alt := rule.Alternative(); alt != "" {
				fix += fmt.Sprintf(" For carriage by %s the corresponding rule is %s.", strings.ToLower(t.Mode.Name()), alt)
			}
			out = append(out, Finding{
				Code: "TERM-MODE", Severity: Blocker, Where: "Terms",
				What: fmt.Sprintf("%s has been used for a shipment by %s.", rule.Code, strings.ToLower(t.Mode.Name())),
				Fix:  fix,
			})
		}
		if rule.SeaOnly && t.Mode == ModeMulti {
			out = append(out, Finding{
				Code: "TERM-MODE-MULTIMODAL", Severity: Check, Where: "Terms",
				What: fmt.Sprintf("%s is a sea and inland waterway rule, and the carriage is multimodal.", rule.Code),
				Fix: fmt.Sprintf("It is allowed where the goods really do go on board a vessel at the named port. Where they are containerised and handed over to the carrier inland, the ICC's guidance is to use %s instead, because the seller's risk ends at the handover and not at the ship's rail.",
					rule.Alternative()),
			})
		}
	}

	if !t.Mode.Valid() {
		out = append(out, Finding{
			Code: "TERM-MODE-UNKNOWN", Severity: Check, Where: "Terms",
			What: fmt.Sprintf("%q is not a mode of transport this tool knows.", t.Mode),
			Fix:  "Choose sea, air, road or rail, multimodal, or courier.",
		})
	}

	currency, currencyKnown := t.Money()
	switch {
	case t.Currency == "":
		out = append(out, Finding{
			Code: "CUR-MISSING", Severity: Blocker, Where: "Terms",
			What: "No invoice currency has been chosen.",
			Fix:  "Choose the currency the invoice is drawn in. Without it the figures on the invoice are numbers and not amounts.",
		})
	case !ValidCurrencyCode(t.Currency):
		out = append(out, Finding{
			Code: "CUR-SHAPE", Severity: Blocker, Where: "Terms",
			What: fmt.Sprintf("%q is not a currency code.", t.Currency),
			Fix:  "Use the three-letter ISO 4217 code: USD, EUR, INR, PHP.",
		})
	case !currencyKnown:
		out = append(out, Finding{
			Code: "CUR-UNKNOWN", Severity: Check, Where: "Terms",
			What: fmt.Sprintf("%s is not a currency this build carries, so the documents assume it has two decimal places and name its units generically in the amount in words.", currency.Code),
			Fix:  "Check how many decimal places the currency has, and read the amount in words before the documents go out.",
		})
	}

	if t.CountryOfOrigin == "" {
		out = append(out, Finding{
			Code: "ORIGIN-MISSING", Severity: Blocker, Where: "Terms",
			What: "The country of origin of the goods is missing.",
			Fix:  "Enter where the goods were produced. It is a required particular on an export invoice, it is what the importing country assesses duty and preference against, and it is not the same thing as the country the goods are being shipped from.",
		})
	}
	if t.CountryOfFinalDestination == "" {
		out = append(out, Finding{
			Code: "DESTINATION-MISSING", Severity: Check, Where: "Terms",
			What: "The country of final destination has not been stated.",
			Fix:  "State it. It is not always the country of the port of discharge, and customs on both sides ask for it.",
		})
	}
	if t.PortOfLoading == "" {
		out = append(out, Finding{
			Code: "ROUTE-POL", Severity: Check, Where: "Terms",
			What: "No port or airport of loading has been entered.",
			Fix:  "Enter it. The transport document and the forwarding instructions both need it.",
		})
	}
	if t.PortOfDischarge == "" {
		out = append(out, Finding{
			Code: "ROUTE-POD", Severity: Check, Where: "Terms",
			What: "No port or airport of discharge has been entered.",
			Fix:  "Enter it.",
		})
	}
	if t.PaymentTerms == "" {
		out = append(out, Finding{
			Code: "PAY-TERMS", Severity: Check, Where: "Terms",
			What: "The payment terms have not been stated.",
			Fix:  "State them on the invoice in your own words — \"100% advance\", \"at sight against documents\", \"30 days from bill of lading date\". A buyer's accounts department pays against what the invoice says.",
		})
	}
	if t.TenorDays > 0 && t.TenorMonths > 0 {
		out = append(out, Finding{
			Code: "PAY-TENOR-BOTH", Severity: Check, Where: "Terms",
			What: fmt.Sprintf("The credit period is entered both as %d days and as %d months.", t.TenorDays, t.TenorMonths),
			Fix:  "Enter one or the other. The months are used and the days ignored, which may not be what you meant.",
		})
	}

	return out
}

// validateTax checks that the invoice will carry the endorsement its market
// requires.
func validateTax(s Shipment) []Finding {
	var out []Finding

	switch s.Parties.Exporter.Market {
	case MarketIN:
		switch s.Tax.Treatment {
		case TreatmentINUnderLUT:
			if s.Parties.Exporter.LUTNumber == "" {
				out = append(out, Finding{
					Code: "TAX-LUT-REF", Severity: Check, Where: "Tax treatment",
					What: "The export is being made under a letter of undertaking, but no LUT reference has been entered.",
					Fix:  "Enter the reference of the letter of undertaking in force for this financial year. Shipping under bond or LUT without a current one is what turns a refund claim into a demand.",
				})
			}
		case TreatmentINWithIGST:
			if s.Tax.RatePct <= 0 {
				out = append(out, Finding{
					Code: "TAX-IGST-RATE", Severity: Blocker, Where: "Tax treatment",
					What: "The export is being made on payment of integrated tax, but no rate has been entered.",
					Fix:  "Enter the rate that applies to these goods, from the rate notification for the tariff heading. This tool ships no default, because the rate depends on the goods and not on the fact of export.",
				})
			}
		case TreatmentPHZeroRated:
			out = append(out, Finding{
				Code: "TAX-TREATMENT-MARKET", Severity: Check, Where: "Tax treatment",
				What: "The exporter is in India but the invoice is marked as a Philippine zero-rated sale.",
				Fix:  "Choose the treatment that matches the exporter's registration.",
			})
		default:
			out = append(out, Finding{
				Code: "TAX-NO-ENDORSEMENT", Severity: Blocker, Where: "Tax treatment",
				What: "No tax treatment has been chosen, so the invoice will carry no export endorsement.",
				Fix:  "An export invoice raised by a person registered in India carries the endorsement rule 46 of the CGST Rules prescribes — under bond or letter of undertaking, or on payment of integrated tax, as the case may be. Choose which, or set the exporter's market to \"elsewhere\" if they are not registered in India.",
			})
		}

	case MarketPH:
		switch s.Tax.Treatment {
		case TreatmentPHZeroRated:
		case TreatmentINUnderLUT, TreatmentINWithIGST:
			out = append(out, Finding{
				Code: "TAX-TREATMENT-MARKET", Severity: Check, Where: "Tax treatment",
				What: "The exporter is in the Philippines but the invoice is marked with an Indian integrated-tax endorsement.",
				Fix:  "Choose the treatment that matches the exporter's registration.",
			})
		default:
			out = append(out, Finding{
				Code: "TAX-NO-MARKING", Severity: Check, Where: "Tax treatment",
				What: "No tax treatment has been chosen, so the invoice will not be marked as a zero-rated sale.",
				Fix:  "An export sale of goods is a zero-rated sale, and the National Internal Revenue Code requires the term to be written or printed prominently on the invoice. Choose it unless you have been advised otherwise.",
			})
		}
	}

	return out
}

// validateLines checks the invoice lines.
func validateLines(s Shipment) []Finding {
	var out []Finding

	if len(s.Lines) == 0 {
		return append(out, Finding{
			Code: "LINE-NONE", Severity: Blocker, Where: "Goods",
			What: "There are no goods on the invoice.",
			Fix:  "Add at least one line: a description, a tariff code, a quantity and a unit price.",
		})
	}

	currency, _ := s.Currency()
	seen := map[string]string{}
	byDescription := map[string]string{}

	for _, line := range s.Lines {
		where := "Line " + line.Ref

		if other, clash := seen[line.Key()]; clash {
			out = append(out, Finding{
				Code: "LINE-REF-DUPLICATE", Severity: Blocker, Where: where,
				What: fmt.Sprintf("Two lines have the reference %s (%q and %q).", line.Ref, other, line.Description),
				Fix:  "Give each line its own reference. The packing list points at lines by reference, so two lines with one reference cannot be packed unambiguously.",
			})
		}
		seen[line.Key()] = line.Description

		if line.Description == "" {
			out = append(out, Finding{
				Code: "LINE-DESCRIPTION", Severity: Blocker, Where: where,
				What: "The line has no description of goods.",
				Fix:  "Describe the goods the way the tariff describes them: material, make, use. A customs officer reads the description against the tariff code you have declared.",
			})
		}
		if line.Unit == "" {
			out = append(out, Finding{
				Code: "LINE-UNIT", Severity: Blocker, Where: where,
				What: "The line has no unit of quantity.",
				Fix:  "Enter the unit — PCS, KGS, SET, MTR. The packing is entered in the same unit, which is what lets the packing list and the invoice tie.",
			})
		}
		if line.Qty <= 0 {
			out = append(out, Finding{
				Code: "LINE-QTY", Severity: Blocker, Where: where,
				What: "The line has no quantity.",
				Fix:  "Enter how much is being invoiced.",
			})
		}
		if line.UnitPrice < 0 {
			out = append(out, Finding{
				Code: "LINE-PRICE-NEGATIVE", Severity: Blocker, Where: where,
				What: "The unit price is below zero.",
				Fix:  "A negative price is not a price. Use the discount field for an allowance against the whole invoice.",
			})
		}
		if line.UnitPrice == 0 {
			out = append(out, Finding{
				Code: "LINE-PRICE-ZERO", Severity: Check, Where: where,
				What: "The unit price is zero.",
				Fix:  "Goods sent free of charge still have to be valued for customs. State the value for customs purposes in the line's note, and say on the invoice that the goods are free of charge.",
			})
		}
		if _, err := line.Value(currency); err != nil {
			out = append(out, Finding{
				Code: "LINE-VALUE-RANGE", Severity: Blocker, Where: where,
				What: "The line's value cannot be worked out: " + err.Error(),
				Fix:  "Check the quantity and the unit price for a misplaced decimal point.",
			})
		}

		switch code, err := CheckHS(line.HSCode); {
		case line.HSCode == "":
			out = append(out, Finding{
				Code: "LINE-HS-MISSING", Severity: Check, Where: where,
				What: "The line has no tariff code.",
				Fix:  "Classify the goods. An export declaration cannot be filed without a tariff code, and the importer's duty, preference and licensing all follow from it.",
			})
		case err != nil:
			out = append(out, Finding{
				Code: "LINE-HS-SHAPE", Severity: Blocker, Where: where,
				What: "The tariff code does not look like one: " + err.Error(),
				Fix:  fmt.Sprintf("A tariff code identifies goods at %d digits internationally, and both markets' own tariffs run to %d.", HSMinimumDigits, HSDigitsIN),
			})
		default:
			want := 0
			switch s.Parties.Exporter.Market {
			case MarketIN:
				want = HSDigitsIN
			case MarketPH:
				want = HSDigitsPH
			}
			if want > 0 && len(code) < want {
				out = append(out, Finding{
					Code: "LINE-HS-SHORT", Severity: Check, Where: where,
					What: fmt.Sprintf("The tariff code %s is %d digits; %s files at %d.", FormatHS(code), len(code), s.Parties.Exporter.Market.Name(), want),
					Fix:  fmt.Sprintf("The six-digit subheading is the international part. Add the national digits — %d in all — or the declaration will have to be classified again at the gateway.", want),
				})
			}

			if line.Description != "" {
				key := strings.ToLower(strings.Join(strings.Fields(line.Description), " "))
				if other, clash := byDescription[key]; clash && other != code {
					out = append(out, Finding{
						Code: "LINE-HS-INCONSISTENT", Severity: Check, Where: where,
						What: fmt.Sprintf("The same description of goods is classified two ways: %s on one line and %s on another.", FormatHS(other), FormatHS(code)),
						Fix:  "The same goods take one tariff code. If the lines really are different goods, describe them differently so the documents do not look self-contradicting.",
					})
				}
				byDescription[key] = code
			}
		}
	}

	return out
}

// validatePacking is the heart of it: what is in the boxes against what is on
// the invoice. A document set whose packing list and invoice state different
// quantities is the commonest rejected set there is, and the disagreement is
// almost always a line that was re-typed.
func validatePacking(s Shipment) []Finding {
	var out []Finding

	if len(s.Packages) == 0 {
		return append(out, Finding{
			Code: "PACK-NONE", Severity: Blocker, Where: "Packing",
			What: "Nothing has been packed.",
			Fix:  "Enter the packing: how many cartons of each line, how much in each, and what each one weighs. There is no packing list without it, and the invoice's own package count comes from it.",
		})
	}

	tally, err := Tallied(s)
	if err != nil {
		return append(out, Finding{
			Code: "PACK-RANGE", Severity: Blocker, Where: "Packing",
			What: "The packing cannot be added up: " + err.Error(),
			Fix:  "Check the package counts, weights and sizes for a misplaced decimal point.",
		})
	}

	seen := map[string]bool{}
	for _, group := range s.Packages {
		where := "Package group " + group.Ref

		if seen[group.Key()] {
			out = append(out, Finding{
				Code: "PACK-REF-DUPLICATE", Severity: Blocker, Where: where,
				What: fmt.Sprintf("Two package groups have the reference %s.", group.Ref),
				Fix:  "Give each group its own reference.",
			})
		}
		seen[group.Key()] = true

		line, known := s.Line(group.LineRef)
		if !known {
			out = append(out, Finding{
				Code: "PACK-NO-LINE", Severity: Blocker, Where: where,
				What: fmt.Sprintf("The group is packed against line %q, which is not on the invoice.", group.LineRef),
				Fix:  "Point the group at a line that exists, or remove it. Packages against no line are goods on the vessel and not on the invoice, which is the kind of discrepancy customs treats as undeclared cargo.",
			})
			continue
		}

		if group.Count <= 0 {
			out = append(out, Finding{
				Code: "PACK-COUNT", Severity: Blocker, Where: where,
				What: "The group has no packages in it.",
				Fix:  "Enter how many packages there are, or remove the group.",
			})
		}
		if group.QtyEach <= 0 {
			out = append(out, Finding{
				Code: "PACK-QTY-EACH", Severity: Blocker, Where: where,
				What: "The group says nothing about how much is in each package.",
				Fix:  fmt.Sprintf("Enter the quantity per package, in %s — the same unit line %s is invoiced in.", orUnit(line.Unit), line.Ref),
			})
		}
		if group.NetEach <= 0 {
			out = append(out, Finding{
				Code: "PACK-NET-EACH", Severity: Blocker, Where: where,
				What: "The net weight of a package in the group is zero.",
				Fix:  "Weigh the goods. A packing list with no net weight is refused at the gateway, and the carrier's weight certificate is checked against it.",
			})
		}
		if group.GrossEach < group.NetEach {
			out = append(out, Finding{
				Code: "PACK-GROSS-BELOW-NET", Severity: Blocker, Where: where,
				What: fmt.Sprintf("A package's gross weight (%s kg) is below its net weight (%s kg).", group.GrossEach, group.NetEach),
				Fix:  "Gross weight is the goods plus the packing, so it cannot be less than the net. The two have almost certainly been entered the wrong way round.",
			})
		} else if group.GrossEach == group.NetEach && group.NetEach > 0 {
			out = append(out, Finding{
				Code: "PACK-NO-TARE", Severity: Check, Where: where,
				What: "A package's gross and net weights are the same, so the packing itself weighs nothing.",
				Fix:  "Unless the goods really are shipped loose, add the weight of the carton, the liner and the pallet to the gross.",
			})
		}
		if !group.Measured() {
			out = append(out, Finding{
				Code: "PACK-NOT-MEASURED", Severity: Check, Where: where,
				What: "The group has not been measured on all three sides, so it adds nothing to the cubic measurement.",
				Fix:  "Measure the package. Without it the cubic measurement on every document in the set is short, and a sea LCL or air quotation worked out on it will be wrong.",
			})
		}
		if group.Count == 1 && group.Kind == "" {
			out = append(out, Finding{
				Code: "PACK-KIND", Severity: Check, Where: where,
				What: "The group does not say what kind of package it is.",
				Fix:  "Say whether they are cartons, crates, drums or pallets. The bill of lading and the packing list both describe the packages.",
			})
		}
	}

	// The tie-out itself, line by line.
	for _, row := range tally.Lines {
		line, _ := s.Line(row.Ref)
		where := "Line " + row.Ref

		if row.Packages == 0 {
			out = append(out, Finding{
				Code: "TIE-LINE-UNPACKED", Severity: Blocker, Where: where,
				What: fmt.Sprintf("Line %s is on the invoice (%s %s) but nothing has been packed against it.", row.Ref, line.Qty, orUnit(row.Unit)),
				Fix:  "Pack it, or take the line off the invoice. Goods invoiced and not shipped is a short shipment; the buyer's bank will find it and the insurer will not cover it.",
			})
			continue
		}

		if !row.Ties() {
			difference := row.Packed - row.Invoiced
			more := "more"
			if difference < 0 {
				more = "less"
				difference = -difference
			}
			out = append(out, Finding{
				Code: "TIE-LINE-QTY", Severity: Blocker, Where: where,
				What: fmt.Sprintf("Line %s is invoiced as %s %s but packed as %s %s — %s %s %s in the boxes than on the invoice.",
					row.Ref, row.Invoiced, orUnit(row.Unit), row.Packed, orUnit(row.Unit), difference, orUnit(row.Unit), more),
				Fix: fmt.Sprintf("One of the two is wrong. %s is %s, which is the figure to check first.",
					row.Kinds, packingArithmetic(s, row.Ref)),
				Clash: &Clash{
					Figure:     fmt.Sprintf("quantity of line %s", row.Ref),
					LeftDoc:    "commercial invoice",
					RightDoc:   "packing list",
					Left:       row.Invoiced.Decimal() + " " + orUnit(row.Unit),
					Right:      row.Packed.Decimal() + " " + orUnit(row.Unit),
					Difference: difference.Decimal() + " " + orUnit(row.Unit),
				},
			})
		}
	}

	if tally.Gross < tally.Net {
		out = append(out, Finding{
			Code: "TIE-GROSS-BELOW-NET", Severity: Blocker, Where: "Packing",
			What: fmt.Sprintf("The shipment's gross weight (%s kg) is below its net weight (%s kg).", tally.Gross, tally.Net),
			Fix:  "Net is the goods, gross is the goods plus the packing. Some group has them the wrong way round.",
			Clash: &Clash{
				Figure:     "net against gross weight",
				LeftDoc:    "packing list (net)",
				RightDoc:   "packing list (gross)",
				Left:       tally.Net.Decimal() + " kg",
				Right:      tally.Gross.Decimal() + " kg",
				Difference: (tally.Net - tally.Gross).Decimal() + " kg",
			},
		})
	}

	if tally.Packages > 0 && !tally.Measured {
		out = append(out, Finding{
			Code: "TIE-CUBE-INCOMPLETE", Severity: Check, Where: "Packing",
			What: fmt.Sprintf("Only %d of the %d packages have been measured, so the cubic measurement is incomplete.", tally.MeasuredPackages, tally.Packages),
			Fix:  "The documents will say the measurement is incomplete rather than print a figure that is short. Measure the rest before quoting freight on it.",
		})
	}

	return out
}

// packingArithmetic describes how a line's packed quantity was arrived at, so
// the reader can see which number to look at: "60 × 100 + 1 × 40".
func packingArithmetic(s Shipment, lineRef string) string {
	key := strings.ToUpper(strings.TrimSpace(lineRef))
	var parts []string
	for _, group := range s.Packages {
		if group.LineKey() != key {
			continue
		}
		parts = append(parts, fmt.Sprintf("%d × %s", group.Count, group.QtyEach))
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return strings.Join(parts, " + ")
}

// orUnit returns a unit of quantity, or a stand-in where none has been given,
// so a message about quantities still reads.
func orUnit(unit string) string {
	if unit == "" {
		return "units"
	}
	return unit
}

// validateMoney checks the charges, the insurance and what the delivery term
// says about them. An Incoterm that puts freight on the seller and an invoice
// with no freight in it are a contradiction, and so is a CIF sale with nothing
// insured.
func validateMoney(s Shipment) []Finding {
	var out []Finding

	rule, known := s.Terms.Rule()
	if !known {
		return out
	}

	totals, err := Totalled(s)
	if err != nil {
		return append(out, Finding{
			Code: "MONEY-RANGE", Severity: Blocker, Where: "Money",
			What: "The invoice total cannot be worked out: " + err.Error(),
			Fix:  "Check the quantities and unit prices for a misplaced decimal point.",
		})
	}

	if s.Charges.FreightInPrice && s.Charges.Freight != 0 {
		out = append(out, Finding{
			Code: "MONEY-FREIGHT-BOTH", Severity: Check, Where: "Money",
			What: "Freight is marked as already inside the unit prices, and an amount has been entered for it as well.",
			Fix:  "The amount is being shown on the invoice and not added to the total. Clear one of the two so the invoice says one thing.",
		})
	}
	if s.Insurance.PremiumInPrice && s.Insurance.Premium != 0 {
		out = append(out, Finding{
			Code: "MONEY-INSURANCE-BOTH", Severity: Check, Where: "Money",
			What: "The insurance premium is marked as already inside the unit prices, and an amount has been entered for it as well.",
			Fix:  "The amount is being shown and not added. Clear one of the two.",
		})
	}

	if rule.SellerPaysFreight {
		if s.Charges.Freight == 0 && !s.Charges.FreightInPrice {
			out = append(out, Finding{
				Code: "MONEY-FREIGHT-MISSING", Severity: Blocker, Where: "Money",
				What: fmt.Sprintf("The sale is on %s, which puts the main carriage on the seller, but the invoice carries no freight at all.", rule.Code),
				Fix:  fmt.Sprintf("Either enter the freight as a figure on the invoice, or mark it as already inside the unit prices. A %s invoice whose total has no freight in it is understated by the freight, and the buyer's customs will assess it anyway.", rule.Code),
			})
		}
	} else if s.Charges.Freight != 0 && !s.Charges.FreightInPrice {
		out = append(out, Finding{
			Code: "MONEY-FREIGHT-UNEXPECTED", Severity: Check, Where: "Money",
			What: fmt.Sprintf("The sale is on %s, which leaves the main carriage to the buyer, but the invoice charges freight.", rule.Code),
			Fix:  "This is sometimes right — the seller books the carriage and bills it on at the buyer's request. Say so on the invoice, or the term and the total look inconsistent.",
		})
	}

	if rule.SellerInsures != CoverNone {
		if !s.Insurance.Covered() {
			out = append(out, Finding{
				Code: "MONEY-INSURANCE-MISSING", Severity: Blocker, Where: "Insurance",
				What: fmt.Sprintf("The sale is on %s, which obliges the seller to insure the goods, and nothing has been insured.", rule.Code),
				Fix:  fmt.Sprintf("Take out cover — %s obliges %s — and enter the policy and the sum insured. Then either show the premium on the invoice or mark it as already inside the unit prices.", rule.Code, rule.SellerInsures),
			})
		} else if s.Insurance.Value > 0 {
			minimum := totals.InvoiceValue.Of(InsuranceMinimumPct)
			if s.Insurance.Value < minimum {
				currency, _ := s.Currency()
				out = append(out, Finding{
					Code: "MONEY-INSURANCE-SHORT", Severity: Check, Where: "Insurance",
					What: fmt.Sprintf("The sum insured is %s, which is %s%% of the invoice value. %s calls for %s%%.",
						currency.Format(s.Insurance.Value), totals.Coverage(s.Insurance.Value), rule.Code, InsuranceMinimumPct),
					Fix: fmt.Sprintf("Insure for at least %s. A letter of credit frequently asks for the same figure, and occasionally for more.", currency.Format(minimum)),
				})
			}
		}
		if s.Insurance.Cover == "" {
			out = append(out, Finding{
				Code: "MONEY-INSURANCE-COVER", Severity: Check, Where: "Insurance",
				What: "The cover taken out has not been stated.",
				Fix:  fmt.Sprintf("%s obliges %s. State what the policy actually covers, because the certificate will have to say it.", rule.Code, rule.SellerInsures),
			})
		}
	} else if s.Insurance.Premium != 0 && !s.Insurance.PremiumInPrice {
		out = append(out, Finding{
			Code: "MONEY-INSURANCE-UNEXPECTED", Severity: Check, Where: "Insurance",
			What: fmt.Sprintf("The sale is on %s, which does not oblige the seller to insure, but the invoice charges an insurance premium.", rule.Code),
			Fix:  "This is fine if the buyer asked for cover to be arranged. Say so on the invoice so the term and the charge do not look inconsistent.",
		})
	}

	if totals.Total < 0 {
		out = append(out, Finding{
			Code: "MONEY-TOTAL-NEGATIVE", Severity: Blocker, Where: "Money",
			What: "The invoice total comes out below zero.",
			Fix:  "The discount is larger than the goods and the charges together. Check it.",
		})
	}
	if totals.Total == 0 && len(s.Lines) > 0 {
		out = append(out, Finding{
			Code: "MONEY-TOTAL-ZERO", Severity: Check, Where: "Money",
			What: "The invoice total is zero.",
			Fix:  "A no-charge shipment still needs a value for customs. State the value for customs purposes on the invoice and say why no payment is due.",
		})
	}

	return out
}

// validateCredit checks the shipment against the letter of credit it is being
// made under, where there is one.
func validateCredit(s Shipment) []Finding {
	var out []Finding
	c := s.Credit
	if c.Empty() {
		return out
	}

	totals, err := Totalled(s)
	if err != nil {
		return out
	}
	currency, _ := s.Currency()

	if c.Currency != "" && s.Terms.Currency != "" && c.Currency != s.Terms.Currency {
		out = append(out, Finding{
			Code: "LC-CURRENCY", Severity: Blocker, Where: "Letter of credit",
			What: fmt.Sprintf("The credit is in %s and the invoice is drawn in %s.", c.Currency, s.Terms.Currency),
			Fix:  "Draw the invoice in the credit's currency. A bank pays in the currency of the credit and nothing else; an invoice in another currency is a discrepancy that cannot be cured.",
			Clash: &Clash{
				Figure:   "currency",
				LeftDoc:  "letter of credit",
				RightDoc: "commercial invoice",
				Left:     c.Currency,
				Right:    s.Terms.Currency,
			},
		})
	}

	if c.Amount > 0 {
		ceiling := c.Amount
		if c.TolerancePct > 0 {
			ceiling = c.Amount + c.Amount.Of(c.TolerancePct)
		}
		if totals.Total > ceiling {
			over := totals.Total - ceiling
			what := fmt.Sprintf("The invoice is for %s and the credit is for %s", currency.Format(totals.Total), currency.Format(c.Amount))
			if c.TolerancePct > 0 {
				what += fmt.Sprintf(" with a tolerance of %s%%, giving %s", c.TolerancePct, currency.Format(ceiling))
			}
			out = append(out, Finding{
				Code: "LC-OVERDRAWN", Severity: Blocker, Where: "Letter of credit",
				What: what + ".",
				Fix:  fmt.Sprintf("The invoice is over the credit by %s. A bank will not pay more than the credit allows, whatever the invoice says. Reduce the shipment, or have the credit amended before the documents are presented.", currency.Format(over)),
				Clash: &Clash{
					Figure:     "amount",
					LeftDoc:    "commercial invoice",
					RightDoc:   "letter of credit",
					Left:       currency.Format(totals.Total),
					Right:      currency.Format(ceiling),
					Difference: currency.Format(over),
				},
			})
		}
	}

	if !c.LatestShipment.IsZero() && !s.Terms.ShipmentDate.IsZero() && s.Terms.ShipmentDate.After(c.LatestShipment) {
		out = append(out, Finding{
			Code: "LC-LATE-SHIPMENT", Severity: Blocker, Where: "Letter of credit",
			What: fmt.Sprintf("The goods ship on %s and the credit's latest shipment date is %s.", s.Terms.ShipmentDate.Long(), c.LatestShipment.Long()),
			Fix:  "A transport document dated after the latest shipment date is a discrepancy on its face. Ship earlier or have the credit extended.",
		})
	}

	if !c.Expiry.IsZero() && !s.References.InvoiceDate.IsZero() && s.References.InvoiceDate.After(c.Expiry) {
		out = append(out, Finding{
			Code: "LC-EXPIRED", Severity: Blocker, Where: "Letter of credit",
			What: fmt.Sprintf("The invoice is dated %s and the credit expired on %s.", s.References.InvoiceDate.Long(), c.Expiry.Long()),
			Fix:  "Documents cannot be presented after expiry. Have the credit extended.",
		})
	}

	if deadline := s.PresentationDeadline(); !deadline.IsZero() {
		days := c.Days()
		basis := fmt.Sprintf("%d days after shipment", days)
		if c.PresentationDays == 0 {
			basis = fmt.Sprintf("the %d days the uniform customs and practice allows where a credit states no period", UCPPresentationDays)
		}
		out = append(out, Finding{
			Code: "LC-PRESENTATION", Severity: Note, Where: "Letter of credit",
			What: fmt.Sprintf("Documents must reach the bank by %s — %s, and in any event not after the credit expires.", deadline.Long(), basis),
			Fix:  "Work back from that date for the transport document, the certificate of origin and anything the credit calls for from a third party.",
		})
	}

	return out
}
