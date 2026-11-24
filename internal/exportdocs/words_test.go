package exportdocs

import "testing"

func TestAmountInWords(t *testing.T) {
	cases := []struct {
		name string
		code string
		in   Money
		want string
	}{
		// The awkward ones first: zero, exactly one, and the boundaries where a
		// hand-written amount in words usually goes wrong.
		{"zero", "USD", 0, "US dollars zero only"},
		{"exactly one", "USD", 10000, "US dollars one only"},
		{"exactly one hundred", "USD", 1000000, "US dollars one hundred only"},
		{"one hundred and one", "USD", 1010000, "US dollars one hundred one only"},
		{"one hundred and ten", "USD", 1100000, "US dollars one hundred ten only"},
		{"nineteen", "USD", 190000, "US dollars nineteen only"},
		{"twenty", "USD", 200000, "US dollars twenty only"},
		{"twenty-one", "USD", 210000, "US dollars twenty-one only"},
		{"the thousands boundary", "USD", 10000000, "US dollars one thousand only"},
		{"nine hundred and ninety-nine", "USD", 9990000, "US dollars nine hundred ninety-nine only"},

		// Two decimal places, including the ones that look like nothing.
		{"fifty cents and no dollars", "USD", 5000, "US dollars zero and cents fifty only"},
		{"one cent", "USD", 100, "US dollars zero and cents one only"},
		{"a figure with both parts", "USD", 9999000, "US dollars nine hundred ninety-nine and cents ninety only"},
		{"the worked example", "USD", 572050000, "US dollars fifty-seven thousand two hundred five only"},

		// Grouping: lakhs and crores against millions and billions.
		{"lakh grouping", "INR", 12345678900, "Rupees twelve lakh thirty-four thousand five hundred sixty-seven and paise eighty-nine only"},
		{"the same figure the western way", "USD", 12345678900, "US dollars one million two hundred thirty-four thousand five hundred sixty-seven and cents eighty-nine only"},
		{"a crore", "INR", 1000000000000, "Rupees ten crore only"},
		{"crore, lakh and thousand together", "INR", 12345678905000, "Rupees one hundred twenty-three crore forty-five lakh sixty-seven thousand eight hundred ninety and paise fifty only"},
		{"a billion", "USD", 12345678901230000, "US dollars one trillion two hundred thirty-four billion five hundred sixty-seven million eight hundred ninety thousand one hundred twenty-three only"},

		// Currencies whose minor unit is not two places.
		{"the yen has no minor unit to write", "JPY", 15000000, "Yen one thousand five hundred only"},
		{"a fraction of a yen is rounded before it is written", "JPY", 15004900, "Yen one thousand five hundred only"},
		{"half a yen rounds up before it is written", "JPY", 15005000, "Yen one thousand five hundred one only"},
		{"a dinar has three places of fils", "KWD", 10050, "Dinars one and fils five only"},
		{"a dinar rounded at the third place", "KWD", 10005, "Dinars one and fils one only"},

		// Signs and unknown currencies.
		{"a negative amount", "USD", -10000, "Minus US dollars one only"},
		{"a currency this build does not carry", "XTS", 12345600, "XTS one thousand two hundred thirty-four and minor units fifty-six only"},
		{"the peso", "PHP", 2193500000, "Pesos two hundred nineteen thousand three hundred fifty only"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			currency, _ := FindCurrency(c.code)
			if got := AmountInWords(c.in, currency); got != c.want {
				t.Fatalf("AmountInWords(%s, %s):\n got %q\nwant %q", c.in, c.code, got, c.want)
			}
		})
	}
}

func TestAmountInWordsMatchesTheFigurePrinted(t *testing.T) {
	// The words are of the figure the document prints, not of the figure before
	// rounding. If these two ever part company the invoice contradicts itself
	// in the one place a bank always reads.
	cases := []struct {
		code string
		in   Money
	}{
		{"USD", 12345678},
		{"USD", 12345650},
		{"JPY", 15004900},
		{"JPY", 15005000},
		{"KWD", 10005},
		{"INR", 999994999},
	}
	for _, c := range cases {
		t.Run(c.code+" "+c.in.Decimal(), func(t *testing.T) {
			currency, _ := FindCurrency(c.code)
			rounded := currency.Round(c.in)
			if AmountInWords(c.in, currency) != AmountInWords(rounded, currency) {
				t.Fatalf("the words for %s differ before and after rounding:\n %q\n %q",
					c.in, AmountInWords(c.in, currency), AmountInWords(rounded, currency))
			}
		})
	}
}

func TestNumberWords(t *testing.T) {
	cases := []struct {
		n        int64
		grouping Grouping
		want     string
	}{
		{0, GroupingWestern, "zero"},
		{1, GroupingWestern, "one"},
		{15, GroupingWestern, "fifteen"},
		{40, GroupingWestern, "forty"},
		{99, GroupingWestern, "ninety-nine"},
		{100, GroupingWestern, "one hundred"},
		{1000, GroupingWestern, "one thousand"},
		{1000, GroupingIndian, "one thousand"},
		{100000, GroupingIndian, "one lakh"},
		{100000, GroupingWestern, "one hundred thousand"},
		{10000000, GroupingIndian, "one crore"},
		{10000000, GroupingWestern, "ten million"},
		{-5, GroupingWestern, "minus five"},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			if got := numberWords(c.n, c.grouping); got != c.want {
				t.Fatalf("numberWords(%d, %s) = %q, want %q", c.n, c.grouping, got, c.want)
			}
		})
	}
}

func TestCountInWords(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{0, "zero"},
		{1, "one"},
		{168, "one hundred sixty-eight"},
		{235, "two hundred thirty-five"},
		{1200, "one thousand two hundred"},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			if got := CountInWords(c.n); got != c.want {
				t.Fatalf("CountInWords(%d) = %q, want %q", c.n, got, c.want)
			}
		})
	}
}
