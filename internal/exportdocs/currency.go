package exportdocs

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// A currency decides two things no other part of the shipment can: how many
// decimal places a figure on the invoice has, and what the amount in words
// calls its units. Both are wrong often enough to matter. An invoice drawn in
// Japanese yen with two decimal places is a document a bank will query, because
// the yen has no minor unit; an invoice in Kuwaiti dinars with two is short a
// place, because the dinar has three.
//
// The minor units below are those of ISO 4217. The code is what belongs on the
// invoice — "USD 42,675.50", not "$42,675.50" — because a dollar sign on an
// invoice to Singapore says nothing about which dollar is owed.

// Currency describes an invoice currency.
type Currency struct {
	// Code is the ISO 4217 three-letter code, which is what an invoice, a
	// letter of credit and a bill of exchange all name the money by.
	Code string `json:"code"`
	// Name is the currency's name, for the amount in words.
	Name string `json:"name"`
	// Major and Minor name the units in the amount in words: "US dollars" and
	// "cents".
	Major string `json:"major"`
	Minor string `json:"minor"`
	// Digits is the number of decimal places the currency's minor unit gives
	// it: 2 for most, 3 for the Gulf dinars, 0 for the yen.
	Digits int `json:"digits"`
	// Symbol is shown in the interface only, never on a document.
	Symbol string `json:"symbol"`
	// Grouping is how the amount in words groups digits. Only the rupee reads
	// in lakhs and crores.
	Grouping Grouping `json:"grouping"`
}

// Grouping is a system for naming groups of digits.
type Grouping string

const (
	// GroupingWestern names thousands, millions and billions.
	GroupingWestern Grouping = "western"
	// GroupingIndian names thousands, lakhs and crores.
	GroupingIndian Grouping = "indian"
)

// currencies are the currencies small exporters in India and the Philippines
// actually invoice in, with the minor units ISO 4217 gives them. A currency
// that is not here is still usable: the code is carried through and the amount
// in words falls back to naming the units generically, which is stated on the
// document rather than guessed at.
var currencies = []Currency{
	{Code: "USD", Name: "US dollar", Major: "US dollars", Minor: "cents", Digits: 2, Symbol: "$", Grouping: GroupingWestern},
	{Code: "EUR", Name: "euro", Major: "euro", Minor: "cents", Digits: 2, Symbol: "€", Grouping: GroupingWestern},
	{Code: "GBP", Name: "pound sterling", Major: "pounds sterling", Minor: "pence", Digits: 2, Symbol: "£", Grouping: GroupingWestern},
	{Code: "INR", Name: "Indian rupee", Major: "rupees", Minor: "paise", Digits: 2, Symbol: "₹", Grouping: GroupingIndian},
	{Code: "PHP", Name: "Philippine peso", Major: "pesos", Minor: "centavos", Digits: 2, Symbol: "₱", Grouping: GroupingWestern},
	{Code: "AED", Name: "UAE dirham", Major: "dirhams", Minor: "fils", Digits: 2, Symbol: "AED", Grouping: GroupingWestern},
	{Code: "SAR", Name: "Saudi riyal", Major: "riyals", Minor: "halalas", Digits: 2, Symbol: "SAR", Grouping: GroupingWestern},
	{Code: "KWD", Name: "Kuwaiti dinar", Major: "dinars", Minor: "fils", Digits: 3, Symbol: "KWD", Grouping: GroupingWestern},
	{Code: "BHD", Name: "Bahraini dinar", Major: "dinars", Minor: "fils", Digits: 3, Symbol: "BHD", Grouping: GroupingWestern},
	{Code: "OMR", Name: "Omani rial", Major: "rials", Minor: "baisa", Digits: 3, Symbol: "OMR", Grouping: GroupingWestern},
	{Code: "JPY", Name: "Japanese yen", Major: "yen", Minor: "", Digits: 0, Symbol: "¥", Grouping: GroupingWestern},
	{Code: "AUD", Name: "Australian dollar", Major: "Australian dollars", Minor: "cents", Digits: 2, Symbol: "A$", Grouping: GroupingWestern},
	{Code: "CAD", Name: "Canadian dollar", Major: "Canadian dollars", Minor: "cents", Digits: 2, Symbol: "C$", Grouping: GroupingWestern},
	{Code: "SGD", Name: "Singapore dollar", Major: "Singapore dollars", Minor: "cents", Digits: 2, Symbol: "S$", Grouping: GroupingWestern},
	{Code: "HKD", Name: "Hong Kong dollar", Major: "Hong Kong dollars", Minor: "cents", Digits: 2, Symbol: "HK$", Grouping: GroupingWestern},
	{Code: "CHF", Name: "Swiss franc", Major: "francs", Minor: "centimes", Digits: 2, Symbol: "CHF", Grouping: GroupingWestern},
	{Code: "CNY", Name: "Chinese yuan", Major: "yuan", Minor: "fen", Digits: 2, Symbol: "CNY", Grouping: GroupingWestern},
	{Code: "MYR", Name: "Malaysian ringgit", Major: "ringgit", Minor: "sen", Digits: 2, Symbol: "RM", Grouping: GroupingWestern},
	{Code: "ZAR", Name: "South African rand", Major: "rand", Minor: "cents", Digits: 2, Symbol: "R", Grouping: GroupingWestern},
	{Code: "NZD", Name: "New Zealand dollar", Major: "New Zealand dollars", Minor: "cents", Digits: 2, Symbol: "NZ$", Grouping: GroupingWestern},
}

// unknownCurrencyDigits is the number of decimal places assumed for a currency
// code this build does not carry. Two is right for all but a handful of the
// world's currencies, and the document says the assumption was made.
const unknownCurrencyDigits = 2

// FindCurrency returns the currency a code names. A code of the right shape
// that this build does not carry comes back with generic unit names, two
// decimal places and Known false, so the document can say so rather than quote
// a figure to the wrong precision in silence.
func FindCurrency(code string) (Currency, bool) {
	code = NormaliseCurrencyCode(code)
	for _, c := range currencies {
		if c.Code == code {
			return c, true
		}
	}
	return Currency{
		Code:     code,
		Name:     code,
		Major:    code,
		Minor:    "minor units",
		Digits:   unknownCurrencyDigits,
		Symbol:   code,
		Grouping: GroupingWestern,
	}, false
}

// NormaliseCurrencyCode trims and upper-cases a currency code.
func NormaliseCurrencyCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// ValidCurrencyCode reports whether a code has the shape ISO 4217 gives:
// exactly three letters.
func ValidCurrencyCode(code string) bool {
	code = NormaliseCurrencyCode(code)
	if len(code) != 3 {
		return false
	}
	for _, r := range code {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// CurrencyCodes lists the currencies this build carries, in code order, for
// the interface to offer.
func CurrencyCodes() []Currency {
	out := append([]Currency(nil), currencies...)
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// minorScale is the number of Money units in one minor unit of this currency:
// 100 for a two-place currency, 10 for three places, 10,000 for the yen, which
// has no minor unit at all and is therefore rounded to the whole major unit.
func (c Currency) minorScale() int64 {
	scale := int64(moneyScale)
	for i := 0; i < c.Digits && i < moneyPlaces; i++ {
		scale /= 10
	}
	return scale
}

// Round rounds an amount to the currency's minor unit, half away from zero.
// This is the only place a figure becomes a figure on a document: everything
// upstream is held to four places, and everything downstream is already
// rounded, so a total is the sum of figures that were each rounded exactly
// once. Round the total of unrounded line values instead and the invoice total
// can differ from the sum of the lines printed above it by a cent per line —
// which is the discrepancy a bank raises.
func (c Currency) Round(m Money) Money {
	scale := c.minorScale()
	if scale <= 1 {
		return m
	}
	return Money(divRound(int64(m), scale) * scale)
}

// Rounded reports whether an amount is already a figure this currency can
// show, which is to say whether rounding it would change it.
func (c Currency) Rounded(m Money) bool { return c.Round(m) == m }

// Format renders an amount the way it appears on a document: the ISO code, a
// space, the figure grouped for reading, to the currency's own number of
// decimal places.
func (c Currency) Format(m Money) string {
	return c.Code + " " + c.Figure(m)
}

// Figure renders an amount with grouping but without the currency code.
func (c Currency) Figure(m Money) string {
	plain := c.Plain(m)

	sign := ""
	if strings.HasPrefix(plain, "-") {
		sign, plain = "-", plain[1:]
	}
	whole, frac, hasFrac := strings.Cut(plain, ".")

	n, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return sign + plain
	}
	out := sign + groupDigits(n, c.Grouping)
	if hasFrac {
		out += "." + frac
	}
	return out
}

// Plain renders an amount to the currency's own number of decimal places,
// without grouping: the form a CSV file and a machine both read.
func (c Currency) Plain(m Money) string {
	return scaledDecimal(int64(c.Round(m)), moneyScale, c.Digits)
}

// ParseAmount reads an amount and reports an error when it carries more
// decimal places than the currency has, which is how a price list quoted in
// one currency ends up on an invoice drawn in another.
func (c Currency) ParseAmount(s string) (Money, error) {
	m, err := ParseMoney(s)
	if err != nil {
		return 0, err
	}
	if !c.Rounded(m) {
		return 0, fmt.Errorf("%s is not an amount in %s, which has %s", strings.TrimSpace(s), c.Code, placesPhrase(c.Digits))
	}
	return m, nil
}

// placesPhrase describes a number of decimal places in words.
func placesPhrase(digits int) string {
	switch digits {
	case 0:
		return "no decimal places"
	case 1:
		return "one decimal place"
	default:
		return fmt.Sprintf("%d decimal places", digits)
	}
}

// groupDigits groups a whole number for reading: 1,234,567 in most of the
// world and 12,34,567 in India.
func groupDigits(n int64, grouping Grouping) string {
	text := fmt.Sprintf("%d", n)
	if len(text) <= 3 {
		return text
	}

	head, tail := text[:len(text)-3], text[len(text)-3:]
	if grouping == GroupingIndian {
		var groups []string
		for len(head) > 2 {
			groups = append([]string{head[len(head)-2:]}, groups...)
			head = head[:len(head)-2]
		}
		if head != "" {
			groups = append([]string{head}, groups...)
		}
		return strings.Join(groups, ",") + "," + tail
	}

	var groups []string
	for len(head) > 3 {
		groups = append([]string{head[len(head)-3:]}, groups...)
		head = head[:len(head)-3]
	}
	if head != "" {
		groups = append([]string{head}, groups...)
	}
	return strings.Join(groups, ",") + "," + tail
}
