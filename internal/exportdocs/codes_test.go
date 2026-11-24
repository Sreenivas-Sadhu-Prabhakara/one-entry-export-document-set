package exportdocs

import "testing"

func TestNormaliseAndCheckHS(t *testing.T) {
	cases := []struct {
		name string
		in   string
		code string
		err  bool
	}{
		{"eight digits with dots", "6109.10.00", "61091000", false},
		{"eight digits with spaces", "6109 10 00", "61091000", false},
		{"eight bare digits", "61091000", "61091000", false},
		{"the six-digit subheading", "610910", "610910", false},
		{"ten digits", "6109100010", "6109100010", false},
		{"not classified yet", "", "", false},
		{"a heading only", "6109", "6109", true},
		{"a chapter only", "61", "61", true},
		{"an odd number of digits", "6109100", "6109100", true},
		{"longer than any tariff line", "61091000123456", "61091000123456", true},
		{"letters are stripped out", "HS 6109.10.00", "61091000", false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, err := CheckHS(c.in)
			if code != c.code {
				t.Fatalf("CheckHS(%q) normalised to %q, want %q", c.in, code, c.code)
			}
			if c.err && err == nil {
				t.Fatalf("CheckHS(%q) should have reported a problem", c.in)
			}
			if !c.err && err != nil {
				t.Fatalf("CheckHS(%q): %v", c.in, err)
			}
		})
	}
}

func TestFormatHS(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"61091000", "6109.10.00"},
		{"610910", "6109.10"},
		{"6109", "6109"},
		{"61", "61"},
		{"", ""},
		{"6109100010", "6109.10.00.10"},
		{"6109.10.00", "6109.10.00"},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			if got := FormatHS(c.in); got != c.want {
				t.Fatalf("FormatHS(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestGSTINCheckDigit(t *testing.T) {
	cases := []struct {
		name    string
		first14 string
		want    byte
	}{
		{"a published example", "27AAPFU0939F1Z", 'V'},
		{"the worked sample", "29ABCDE1234F1Z", 'W'},
		{"spaces and hyphens are ignored", "29 ABCDE1234F 1Z", 'W'},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := GSTINCheckDigit(c.first14)
			if err != nil {
				t.Fatalf("GSTINCheckDigit(%q): %v", c.first14, err)
			}
			if got != c.want {
				t.Fatalf("GSTINCheckDigit(%q) = %q, want %q", c.first14, string(got), string(c.want))
			}
		})
	}

	if _, err := GSTINCheckDigit("27AAPFU0939F1"); err == nil {
		t.Fatal("thirteen characters should be refused")
	}
	if _, err := GSTINCheckDigit("27AAPFU0939F1*"); err == nil {
		t.Fatal("a character outside the alphabet should be refused")
	}
}

func TestCheckGSTIN(t *testing.T) {
	cases := []struct {
		name string
		in   string
		err  bool
	}{
		{"a published example", "27AAPFU0939F1ZV", false},
		{"the worked sample", "29ABCDE1234F1ZW", false},
		{"lower case and spaced", " 29abcde1234f1zw ", false},
		{"not entered", "", false},
		{"too short", "29ABCDE1234F1Z", true},
		{"too long", "29ABCDE1234F1ZWX", true},
		{"a transposed character fails the check digit", "29ABCED1234F1ZW", true},
		{"a wrong check digit", "29ABCDE1234F1ZX", true},
		{"a state code that is not digits", "AAABCDE1234F1ZW", true},
		{"the fourteenth character is not Z", "29ABCDE1234F1YW", true},
		{"the embedded PAN is the wrong shape", "29ABCDE12345ZZW", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := CheckGSTIN(c.in)
			if c.err && err == nil {
				t.Fatalf("CheckGSTIN(%q) should have reported a problem", c.in)
			}
			if !c.err && err != nil {
				t.Fatalf("CheckGSTIN(%q): %v", c.in, err)
			}
		})
	}
}

func TestPANFromGSTIN(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"29ABCDE1234F1ZW", "ABCDE1234F"},
		{"27AAPFU0939F1ZV", "AAPFU0939F"},
		{"short", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := PANFromGSTIN(c.in); got != c.want {
			t.Fatalf("PANFromGSTIN(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCheckIEC(t *testing.T) {
	cases := []struct {
		name string
		in   string
		err  bool
	}{
		{"a PAN", "ABCDE1234F", false},
		{"lower case", "abcde1234f", false},
		{"not entered", "", false},
		{"nine characters", "ABCDE1234", true},
		{"the last character is a digit", "ABCDE12345", true},
		{"a digit among the first five letters", "ABCD51234F", true},
		{"the old ten-digit numeric code", "0512345678", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := CheckIEC(c.in)
			if c.err && err == nil {
				t.Fatalf("CheckIEC(%q) should have reported a problem", c.in)
			}
			if !c.err && err != nil {
				t.Fatalf("CheckIEC(%q): %v", c.in, err)
			}
		})
	}
}

func TestCheckPHTIN(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		err  bool
	}{
		{"nine digits", "123456789", "123-456-789", false},
		{"with a three-digit branch code", "123456789000", "123-456-789-000", false},
		{"already punctuated", "123-456-789-000", "123-456-789-000", false},
		{"a five-digit branch code", "12345678900001", "123-456-789-00001", false},
		{"not entered", "", "", false},
		{"too short", "12345", "12345", true},
		{"ten digits", "1234567890", "1234567890", true},
		{"letters", "12345678A", "12345678A", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := CheckPHTIN(c.in)
			if c.err {
				if err == nil {
					t.Fatalf("CheckPHTIN(%q) should have reported a problem", c.in)
				}
				return
			}
			if err != nil {
				t.Fatalf("CheckPHTIN(%q): %v", c.in, err)
			}
			if got != c.want {
				t.Fatalf("CheckPHTIN(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestCheckCountryCode(t *testing.T) {
	cases := []struct {
		in   string
		want string
		err  bool
	}{
		{"IN", "IN", false},
		{"in", "IN", false},
		{" de ", "DE", false},
		{"", "", false},
		{"IND", "IND", true},
		{"I", "I", true},
		{"I1", "I1", true},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got, err := CheckCountryCode(c.in)
			if got != c.want {
				t.Fatalf("CheckCountryCode(%q) = %q, want %q", c.in, got, c.want)
			}
			if c.err && err == nil {
				t.Fatalf("CheckCountryCode(%q) should have reported a problem", c.in)
			}
			if !c.err && err != nil {
				t.Fatalf("CheckCountryCode(%q): %v", c.in, err)
			}
		})
	}
}

func TestMarket(t *testing.T) {
	cases := []struct {
		market Market
		name   string
		valid  bool
	}{
		{MarketIN, "India", true},
		{MarketPH, "the Philippines", true},
		{MarketOther, "elsewhere", true},
		{Market("ZZ"), "elsewhere", false},
	}
	for _, c := range cases {
		if got := c.market.Name(); got != c.name {
			t.Fatalf("%s.Name() = %q, want %q", c.market, got, c.name)
		}
		if got := c.market.Valid(); got != c.valid {
			t.Fatalf("%s.Valid() = %v, want %v", c.market, got, c.valid)
		}
	}
	if len(Markets()) != 3 {
		t.Fatalf("Markets() lists %d", len(Markets()))
	}
}

func TestNormaliseRegistration(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{" 29 abcde-1234f 1zw ", "29ABCDE1234F1ZW"},
		{"", ""},
		{"abc", "ABC"},
	}
	for _, c := range cases {
		if got := NormaliseRegistration(c.in); got != c.want {
			t.Fatalf("NormaliseRegistration(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
