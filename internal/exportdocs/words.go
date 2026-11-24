package exportdocs

import "strings"

// Every invoice states its total twice: once in figures and once in words. The
// words are there because the figures are the part that gets altered, and a
// bank checking documents under a letter of credit reads both. They have to
// agree, and they have to be right for the currency: an amount in Japanese yen
// has no minor unit to write out, an amount in Kuwaiti dinars has three digits
// of fils, and an amount in rupees is grouped in lakhs rather than millions.

var onesWords = [...]string{
	"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine",
	"ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen",
	"seventeen", "eighteen", "nineteen",
}

var tensWords = [...]string{
	"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety",
}

// scaleName is a group a numbering system names, and the size of the group
// below it.
type scaleName struct {
	name string
	size int64
}

// indianScales and westernScales are the groups each system names, largest
// first.
var indianScales = []scaleName{
	{"crore", 10000000},
	{"lakh", 100000},
	{"thousand", 1000},
}

var westernScales = []scaleName{
	{"trillion", 1000000000000},
	{"billion", 1000000000},
	{"million", 1000000},
	{"thousand", 1000},
}

// AmountInWords writes an amount out as an invoice writes it: the currency's
// major unit, the figure in words, the minor unit where the currency has one
// and the amount uses it, and "only" to close the line so nothing can be added
// to it.
//
// The amount is rounded to the currency's minor unit first, so the words are
// the words for the figure that is printed, never for the figure before
// rounding.
func AmountInWords(m Money, c Currency) string {
	rounded := c.Round(m)

	negative := rounded < 0
	rounded = rounded.Abs()

	major := int64(rounded) / moneyScale
	minor := minorUnits(rounded, c)

	var parts []string
	if negative {
		parts = append(parts, "minus")
	}
	parts = append(parts, c.Major, numberWords(major, c.Grouping))
	if minor > 0 && c.Digits > 0 {
		parts = append(parts, "and", c.Minor, numberWords(minor, c.Grouping))
	}
	parts = append(parts, "only")

	out := strings.Join(parts, " ")
	return strings.ToUpper(out[:1]) + out[1:]
}

// minorUnits returns the minor-unit part of an amount: 0 to 99 for a two-place
// currency, 0 to 999 for a three-place one, and nothing at all for a currency
// with no minor unit.
func minorUnits(m Money, c Currency) int64 {
	if c.Digits <= 0 {
		return 0
	}
	scale := c.minorScale()
	if scale <= 0 {
		return 0
	}
	return (int64(m) % moneyScale) / scale
}

// numberWords writes a whole number out in the given grouping. It is not
// currency-aware: the caller says what the number counts.
func numberWords(n int64, grouping Grouping) string {
	if n == 0 {
		return onesWords[0]
	}
	if n < 0 {
		return "minus " + numberWords(-n, grouping)
	}

	scales := westernScales
	if grouping == GroupingIndian {
		scales = indianScales
	}

	var parts []string
	for _, scale := range scales {
		if n >= scale.size {
			group := n / scale.size
			n %= scale.size
			parts = append(parts, numberWords(group, grouping), scale.name)
		}
	}
	if n >= 100 {
		parts = append(parts, onesWords[n/100], "hundred")
		n %= 100
	}
	switch {
	case n == 0:
	case n < 20:
		parts = append(parts, onesWords[n])
	default:
		word := tensWords[n/10]
		if n%10 != 0 {
			word += "-" + onesWords[n%10]
		}
		parts = append(parts, word)
	}
	return strings.Join(parts, " ")
}

// CountInWords writes a plain count out in words, for the number of packages a
// packing list declares. It is written the western way in both markets,
// because a package count is small and a carton count in lakhs is not a thing.
func CountInWords(n int64) string {
	return numberWords(n, GroupingWestern)
}
