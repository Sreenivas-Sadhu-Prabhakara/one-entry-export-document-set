package exportdocs

import (
	"fmt"
	"strings"
)

// An export document set carries a handful of codes that a customs system
// reads by machine and a person reads by eye. Three of them can be checked
// before the documents leave the office, and all three are worth checking,
// because each one wrong stops the shipment somewhere different: a tariff code
// at assessment, a registration number at the gateway, a tax number at the
// refund.

// Market is where the exporter is registered, which decides what the invoice
// has to carry.
type Market string

const (
	// MarketIN is India.
	MarketIN Market = "IN"
	// MarketPH is the Philippines.
	MarketPH Market = "PH"
	// MarketOther is anywhere else. The document set is still produced; the
	// market-specific invoice endorsements are not applied.
	MarketOther Market = "other"
)

// Name describes the market.
func (m Market) Name() string {
	switch m {
	case MarketIN:
		return "India"
	case MarketPH:
		return "the Philippines"
	default:
		return "elsewhere"
	}
}

// Valid reports whether the market is one this tool knows.
func (m Market) Valid() bool { return m == MarketIN || m == MarketPH || m == MarketOther }

// Markets lists the markets, for the interface to offer.
func Markets() []Market { return []Market{MarketIN, MarketPH, MarketOther} }

// HSMinimumDigits is the shortest tariff code that identifies goods
// internationally: the six-digit subheading of the Harmonized System, which the
// World Customs Organization maintains and which some two hundred countries
// classify against. Anything shorter is a chapter or a heading, not a
// classification.
const HSMinimumDigits = 6

// HSDigitsIN and HSDigitsPH are the lengths the two markets' own tariffs add
// national detail to: India's ITC(HS) and the ASEAN Harmonised Tariff
// Nomenclature are both eight digits, and an Indian shipping bill is filed at
// eight. Confirm the length your own filing needs: some tariff lines are
// published longer still.
const (
	HSDigitsIN = 8
	HSDigitsPH = 8
)

// NormaliseHS strips everything that is not a digit from a tariff code, so
// 6109.10.00, 6109 10 00 and 61091000 are one code.
func NormaliseHS(s string) string {
	var out strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// CheckHS normalises a tariff code and reports what is wrong with it. An empty
// code is not an error here — the document set is produced without it and the
// check flags it — because an exporter who has not yet classified the goods
// still needs a proforma invoice to quote from.
func CheckHS(s string) (string, error) {
	code := NormaliseHS(s)
	if code == "" {
		return "", nil
	}
	if len(code) < HSMinimumDigits {
		return code, fmt.Errorf("%s is %d digits; a tariff code identifies goods at %d digits or more", code, len(code), HSMinimumDigits)
	}
	if len(code)%2 != 0 {
		return code, fmt.Errorf("%s is %d digits; a tariff code runs in pairs of digits", code, len(code))
	}
	if len(code) > 12 {
		return code, fmt.Errorf("%s is %d digits, which is longer than any published tariff line", code, len(code))
	}
	return code, nil
}

// FormatHS writes a tariff code the way a tariff schedule prints it: the
// four-digit heading, then pairs. 61091000 becomes 6109.10.00.
func FormatHS(s string) string {
	code := NormaliseHS(s)
	if len(code) <= 4 {
		return code
	}
	parts := []string{code[:4]}
	for i := 4; i < len(code); i += 2 {
		end := i + 2
		if end > len(code) {
			end = len(code)
		}
		parts = append(parts, code[i:end])
	}
	return strings.Join(parts, ".")
}

// base36 is the alphabet the GSTIN check digit is computed over.
const base36 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// base36Value returns a character's value in the GSTIN alphabet, or -1.
func base36Value(r rune) int {
	return strings.IndexRune(base36, r)
}

// NormaliseRegistration trims a registration number and upper-cases it,
// dropping spaces and hyphens that have been typed for readability.
func NormaliseRegistration(s string) string {
	var out strings.Builder
	for _, r := range strings.ToUpper(s) {
		if r == ' ' || r == '-' || r == '\t' {
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

// GSTINCheckDigit returns the fifteenth character of a GSTIN, computed from the
// first fourteen. The algorithm is a weighted sum over the base-36 values of
// the characters, alternating weights of one and two from the right, with the
// two digits of each weighted value added separately — the same shape as the
// Luhn check on a card number, in base 36 rather than base 10.
func GSTINCheckDigit(first14 string) (byte, error) {
	first14 = NormaliseRegistration(first14)
	if len(first14) != 14 {
		return 0, fmt.Errorf("a GSTIN check digit is computed from the first 14 characters; %d given", len(first14))
	}
	factor := 2
	sum := 0
	for i := len(first14) - 1; i >= 0; i-- {
		value := base36Value(rune(first14[i]))
		if value < 0 {
			return 0, fmt.Errorf("%q is not a character a GSTIN may contain", string(first14[i]))
		}
		weighted := factor * value
		if factor == 2 {
			factor = 1
		} else {
			factor = 2
		}
		sum += weighted/36 + weighted%36
	}
	check := (36 - sum%36) % 36
	return base36[check], nil
}

// CheckGSTIN reports what is wrong with a GSTIN: its shape, or its check digit.
// A GSTIN is fifteen characters — a two-digit state code, the ten-character PAN
// of the registered person, a single character for the entity's registration
// number within the state, the letter Z, and a check character.
func CheckGSTIN(s string) (string, error) {
	gstin := NormaliseRegistration(s)
	if gstin == "" {
		return "", nil
	}
	if len(gstin) != 15 {
		return gstin, fmt.Errorf("a GSTIN is 15 characters; %s is %d", gstin, len(gstin))
	}
	if !allDigits(gstin[0:2]) {
		return gstin, fmt.Errorf("a GSTIN starts with a two-digit state code; %s starts %q", gstin, gstin[0:2])
	}
	if err := panShape(gstin[2:12]); err != nil {
		return gstin, fmt.Errorf("characters 3 to 12 of a GSTIN are the PAN of the registered person: %w", err)
	}
	if gstin[13] != 'Z' {
		return gstin, fmt.Errorf("the fourteenth character of a GSTIN is the letter Z; %s has %q", gstin, string(gstin[13]))
	}
	want, err := GSTINCheckDigit(gstin[:14])
	if err != nil {
		return gstin, err
	}
	if gstin[14] != want {
		return gstin, fmt.Errorf("%s fails its own check digit: the first 14 characters give %q, not %q — a digit has been mistyped or transposed",
			gstin, string(want), string(gstin[14]))
	}
	return gstin, nil
}

// PANFromGSTIN returns the PAN inside a GSTIN, which is the registration a
// shipping bill and an Importer-Exporter Code are both tied to.
func PANFromGSTIN(s string) string {
	gstin := NormaliseRegistration(s)
	if len(gstin) < 12 {
		return ""
	}
	return gstin[2:12]
}

// allDigits reports whether every character is a digit.
func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// panShape reports whether ten characters have the shape of a PAN: five
// letters, four digits and a letter.
func panShape(s string) error {
	if len(s) != 10 {
		return fmt.Errorf("a PAN is 10 characters; %s is %d", s, len(s))
	}
	for i, r := range s {
		switch {
		case i < 5 || i == 9:
			if r < 'A' || r > 'Z' {
				return fmt.Errorf("%s has %q where a PAN has a letter", s, string(r))
			}
		default:
			if r < '0' || r > '9' {
				return fmt.Errorf("%s has %q where a PAN has a digit", s, string(r))
			}
		}
	}
	return nil
}

// CheckIEC reports what is wrong with an Importer-Exporter Code. Since the
// Directorate General of Foreign Trade aligned the two, an IEC is the
// ten-character PAN of the exporter, so it is checked as a PAN.
func CheckIEC(s string) (string, error) {
	iec := NormaliseRegistration(s)
	if iec == "" {
		return "", nil
	}
	if err := panShape(iec); err != nil {
		return iec, fmt.Errorf("an Importer-Exporter Code is the exporter's PAN: %w", err)
	}
	return iec, nil
}

// CheckPHTIN reports what is wrong with a Philippine Taxpayer Identification
// Number as written on an invoice: nine digits, followed by a branch code of
// three to five digits where one is given — 000 for a head office. Only the
// shape is checked. This tool does not compute the check digit, so a number of
// the right shape may still not be the exporter's.
func CheckPHTIN(s string) (string, error) {
	raw := NormaliseRegistration(s)
	if raw == "" {
		return "", nil
	}
	if !allDigits(raw) {
		return raw, fmt.Errorf("a TIN is written in digits; %s is not", raw)
	}
	switch len(raw) {
	case 9:
		return raw[0:3] + "-" + raw[3:6] + "-" + raw[6:9], nil
	case 12, 13, 14:
		return raw[0:3] + "-" + raw[3:6] + "-" + raw[6:9] + "-" + raw[9:], nil
	default:
		return raw, fmt.Errorf("a TIN is 9 digits, with a branch code of 3 to 5 digits after it; %s is %d digits", raw, len(raw))
	}
}

// NormaliseCountryCode trims and upper-cases a country code.
func NormaliseCountryCode(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

// CheckCountryCode reports whether a code has the shape ISO 3166-1 alpha-2
// gives a country: two letters. The code itself is not looked up, because this
// build carries no country list; the country's name, which is what a document
// prints, is taken as typed.
func CheckCountryCode(s string) (string, error) {
	code := NormaliseCountryCode(s)
	if code == "" {
		return "", nil
	}
	if len(code) != 2 {
		return code, fmt.Errorf("a country code is two letters, as in IN or PH; %s is %d characters", code, len(code))
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return code, fmt.Errorf("a country code is two letters; %s is not", code)
		}
	}
	return code, nil
}
