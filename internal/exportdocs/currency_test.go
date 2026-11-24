package exportdocs

import "testing"

func TestFindCurrencyMinorUnits(t *testing.T) {
	cases := []struct {
		code     string
		known    bool
		digits   int
		major    string
		minor    string
		grouping Grouping
	}{
		{"USD", true, 2, "US dollars", "cents", GroupingWestern},
		{"usd", true, 2, "US dollars", "cents", GroupingWestern},
		{" INR ", true, 2, "rupees", "paise", GroupingIndian},
		{"PHP", true, 2, "pesos", "centavos", GroupingWestern},
		{"JPY", true, 0, "yen", "", GroupingWestern},
		{"KWD", true, 3, "dinars", "fils", GroupingWestern},
		{"BHD", true, 3, "dinars", "fils", GroupingWestern},
		{"XTS", false, 2, "XTS", "minor units", GroupingWestern},
	}

	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			got, known := FindCurrency(c.code)
			if known != c.known {
				t.Fatalf("FindCurrency(%q) known = %v, want %v", c.code, known, c.known)
			}
			if got.Digits != c.digits {
				t.Fatalf("%s has %d decimal places, want %d", got.Code, got.Digits, c.digits)
			}
			if got.Major != c.major || got.Minor != c.minor {
				t.Fatalf("%s units = %q/%q, want %q/%q", got.Code, got.Major, got.Minor, c.major, c.minor)
			}
			if got.Grouping != c.grouping {
				t.Fatalf("%s groups %q, want %q", got.Code, got.Grouping, c.grouping)
			}
		})
	}
}

func TestValidCurrencyCode(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"USD", true},
		{"usd", true},
		{" php ", true},
		{"US", false},
		{"USDD", false},
		{"US1", false},
		{"", false},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			if got := ValidCurrencyCode(c.in); got != c.want {
				t.Fatalf("ValidCurrencyCode(%q) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}

func TestCurrencyRoundToItsOwnMinorUnit(t *testing.T) {
	cases := []struct {
		name string
		code string
		in   Money
		want Money
	}{
		{"a two-place currency rounds to the cent", "USD", 12345678, 12345700},
		{"half a cent rounds away from zero", "USD", 12345650, 12345700},
		{"just below half a cent rounds down", "USD", 12345649, 12345600},
		{"a negative half rounds away from zero", "USD", -12345650, -12345700},
		{"an exact figure is left alone", "USD", 574325000, 574325000},
		{"the yen rounds to the whole yen", "JPY", 15004900, 15000000},
		{"half a yen rounds up", "JPY", 15005000, 15010000},
		{"a three-place currency keeps its third place", "KWD", 10050, 10050},
		{"a fourth place is rounded off a three-place currency", "KWD", 10005, 10010},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			currency, _ := FindCurrency(c.code)
			if got := currency.Round(c.in); got != c.want {
				t.Fatalf("%s.Round(%s) = %s, want %s", c.code, c.in, got, c.want)
			}
		})
	}
}

func TestCurrencyFormatsForReadingAndForMachines(t *testing.T) {
	cases := []struct {
		name   string
		code   string
		in     Money
		figure string
		plain  string
		format string
	}{
		{"a western-grouped amount", "USD", 572050000, "57,205.00", "57205.00", "USD 57,205.00"},
		{"a rupee amount groups in lakhs", "INR", 12345678900, "12,34,567.89", "1234567.89", "INR 12,34,567.89"},
		{"a crore of rupees", "INR", 1000000000000, "10,00,00,000.00", "100000000.00", "INR 10,00,00,000.00"},
		{"the yen has no decimal places", "JPY", 15000000, "1,500", "1500", "JPY 1,500"},
		{"a dinar has three", "KWD", 10050, "1.005", "1.005", "KWD 1.005"},
		{"under a thousand is not grouped", "USD", 9999000, "999.90", "999.90", "USD 999.90"},
		{"zero", "USD", 0, "0.00", "0.00", "USD 0.00"},
		{"a negative amount keeps its sign in front", "USD", -12345600, "-1,234.56", "-1234.56", "USD -1,234.56"},
		{"an unrounded amount is rounded for showing", "USD", 12345678, "1,234.57", "1234.57", "USD 1,234.57"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			currency, _ := FindCurrency(c.code)
			if got := currency.Figure(c.in); got != c.figure {
				t.Fatalf("Figure = %q, want %q", got, c.figure)
			}
			if got := currency.Plain(c.in); got != c.plain {
				t.Fatalf("Plain = %q, want %q", got, c.plain)
			}
			if got := currency.Format(c.in); got != c.format {
				t.Fatalf("Format = %q, want %q", got, c.format)
			}
		})
	}
}

func TestCurrencyParseAmountRefusesTooManyPlaces(t *testing.T) {
	cases := []struct {
		name string
		code string
		in   string
		want Money
		err  bool
	}{
		{"two places in a two-place currency", "USD", "1234.56", 12345600, false},
		{"three places in a two-place currency", "USD", "1234.567", 0, true},
		{"a whole figure in the yen", "JPY", "1500", 15000000, false},
		{"a fraction of a yen", "JPY", "1500.50", 0, true},
		{"three places in a dinar", "KWD", "1.005", 10050, false},
		{"four places in a dinar", "KWD", "1.0055", 0, true},
		{"empty is zero", "USD", "", 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			currency, _ := FindCurrency(c.code)
			got, err := currency.ParseAmount(c.in)
			if c.err {
				if err == nil {
					t.Fatalf("%s.ParseAmount(%q) should have refused", c.code, c.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s.ParseAmount(%q): %v", c.code, c.in, err)
			}
			if got != c.want {
				t.Fatalf("%s.ParseAmount(%q) = %s, want %s", c.code, c.in, got, c.want)
			}
		})
	}
}

func TestGroupDigits(t *testing.T) {
	cases := []struct {
		name     string
		n        int64
		grouping Grouping
		want     string
	}{
		{"zero", 0, GroupingWestern, "0"},
		{"three digits", 999, GroupingWestern, "999"},
		{"the thousands boundary", 1000, GroupingWestern, "1,000"},
		{"the thousands boundary in India", 1000, GroupingIndian, "1,000"},
		{"a lakh", 100000, GroupingIndian, "1,00,000"},
		{"a lakh the western way", 100000, GroupingWestern, "100,000"},
		{"a crore", 10000000, GroupingIndian, "1,00,00,000"},
		{"a million", 1234567, GroupingWestern, "1,234,567"},
		{"the same figure in India", 1234567, GroupingIndian, "12,34,567"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := groupDigits(c.n, c.grouping); got != c.want {
				t.Fatalf("groupDigits(%d, %s) = %q, want %q", c.n, c.grouping, got, c.want)
			}
		})
	}
}

func TestCurrencyCodesAreListedInOrder(t *testing.T) {
	codes := CurrencyCodes()
	if len(codes) < 10 {
		t.Fatalf("only %d currencies listed", len(codes))
	}
	for i := 1; i < len(codes); i++ {
		if codes[i-1].Code >= codes[i].Code {
			t.Fatalf("currencies are not in code order: %s before %s", codes[i-1].Code, codes[i].Code)
		}
	}
}

func TestPlacesPhrase(t *testing.T) {
	cases := []struct {
		digits int
		want   string
	}{
		{0, "no decimal places"},
		{1, "one decimal place"},
		{2, "2 decimal places"},
		{3, "3 decimal places"},
	}
	for _, c := range cases {
		if got := placesPhrase(c.digits); got != c.want {
			t.Fatalf("placesPhrase(%d) = %q, want %q", c.digits, got, c.want)
		}
	}
}
