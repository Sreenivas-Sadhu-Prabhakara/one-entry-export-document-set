package exportdocs

import "testing"

func TestAddMonthsHoldsTheDayOrFallsToTheMonthEnd(t *testing.T) {
	cases := []struct {
		name string
		from Date
		n    int
		want Date
	}{
		{"an ordinary month", NewDate(2026, 1, 15), 1, NewDate(2026, 2, 15)},
		{"31 January plus one month is the last day of February", NewDate(2026, 1, 31), 1, NewDate(2026, 2, 28)},
		{"and 29 February in a leap year", NewDate(2024, 1, 31), 1, NewDate(2024, 2, 29)},
		{"three months from 30 November", NewDate(2026, 11, 30), 3, NewDate(2027, 2, 28)},
		{"three months from 30 November into a leap year", NewDate(2023, 11, 30), 3, NewDate(2024, 2, 29)},
		{"a year from 29 February is 28 February", NewDate(2024, 2, 29), 12, NewDate(2025, 2, 28)},
		{"four years from 29 February is 29 February", NewDate(2024, 2, 29), 48, NewDate(2028, 2, 29)},
		{"31 May plus one month is 30 June", NewDate(2026, 5, 31), 1, NewDate(2026, 6, 30)},
		{"across the turn of the year", NewDate(2026, 12, 15), 1, NewDate(2027, 1, 15)},
		{"backwards across the turn of the year", NewDate(2026, 1, 15), -1, NewDate(2025, 12, 15)},
		{"backwards onto a short month", NewDate(2026, 3, 31), -1, NewDate(2026, 2, 28)},
		{"no months at all", NewDate(2026, 3, 31), 0, NewDate(2026, 3, 31)},
		{"twelve months back", NewDate(2026, 7, 4), -12, NewDate(2025, 7, 4)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.from.AddMonths(c.n); got != c.want {
				t.Fatalf("%s.AddMonths(%d) = %s, want %s", c.from, c.n, got, c.want)
			}
		})
	}
}

func TestAddDaysCountsCalendarDays(t *testing.T) {
	cases := []struct {
		name string
		from Date
		n    int
		want Date
	}{
		{"within a month", NewDate(2026, 11, 16), 5, NewDate(2026, 11, 21)},
		{"the presentation period across a 28-day February", NewDate(2026, 2, 20), 21, NewDate(2026, 3, 13)},
		{"and across a 29-day February", NewDate(2024, 2, 20), 21, NewDate(2024, 3, 12)},
		{"over the turn of the year", NewDate(2026, 12, 31), 1, NewDate(2027, 1, 1)},
		{"a tenor of ninety days", NewDate(2026, 11, 18), 90, NewDate(2027, 2, 16)},
		{"backwards", NewDate(2026, 3, 1), -1, NewDate(2026, 2, 28)},
		{"backwards in a leap year", NewDate(2024, 3, 1), -1, NewDate(2024, 2, 29)},
		{"no days at all", NewDate(2026, 3, 1), 0, NewDate(2026, 3, 1)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.from.AddDays(c.n); got != c.want {
				t.Fatalf("%s.AddDays(%d) = %s, want %s", c.from, c.n, got, c.want)
			}
		})
	}
}

func TestDaysInMonthAndLeapYears(t *testing.T) {
	cases := []struct {
		y, m int
		want int
	}{
		{2026, 1, 31},
		{2026, 2, 28},
		{2024, 2, 29},
		{2000, 2, 29},
		{1900, 2, 28},
		{2100, 2, 28},
		{2026, 4, 30},
		{2026, 12, 31},
		{2026, 13, 0},
		{2026, 0, 0},
	}
	for _, c := range cases {
		if got := DaysInMonth(c.y, c.m); got != c.want {
			t.Fatalf("DaysInMonth(%d, %d) = %d, want %d", c.y, c.m, got, c.want)
		}
	}

	leap := []struct {
		y    int
		want bool
	}{
		{2024, true}, {2025, false}, {2026, false}, {2000, true}, {1900, false}, {2100, false}, {2400, true},
	}
	for _, c := range leap {
		if got := IsLeapYear(c.y); got != c.want {
			t.Fatalf("IsLeapYear(%d) = %v, want %v", c.y, got, c.want)
		}
	}
}

func TestNewDateClampsRatherThanRollsOver(t *testing.T) {
	cases := []struct {
		name    string
		y, m, d int
		want    Date
	}{
		{"31 February is the last day of February", 2026, 2, 31, Date{2026, 2, 28}},
		{"31 February in a leap year", 2024, 2, 31, Date{2024, 2, 29}},
		{"31 April is 30 April", 2026, 4, 31, Date{2026, 4, 30}},
		{"a month beyond December", 2026, 13, 1, Date{2026, 12, 1}},
		{"a month below January", 2026, 0, 1, Date{2026, 1, 1}},
		{"a day below the first", 2026, 5, 0, Date{2026, 5, 1}},
		{"an ordinary date is left alone", 2026, 11, 24, Date{2026, 11, 24}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := NewDate(c.y, c.m, c.d); got != c.want {
				t.Fatalf("NewDate(%d, %d, %d) = %s, want %s", c.y, c.m, c.d, got, c.want)
			}
		})
	}
}

func TestParseDate(t *testing.T) {
	cases := []struct {
		in   string
		want Date
		err  bool
	}{
		{"2026-11-24", Date{2026, 11, 24}, false},
		{" 2026-11-24 ", Date{2026, 11, 24}, false},
		{"", Date{}, false},
		{"2024-02-29", Date{2024, 2, 29}, false},
		{"2026-02-30", Date{}, true},
		{"24/11/2026", Date{}, true},
		{"24 November 2026", Date{}, true},
		{"2026-13-01", Date{}, true},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			got, err := ParseDate(c.in)
			if c.err {
				if err == nil {
					t.Fatalf("ParseDate(%q) should have refused, got %s", c.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDate(%q): %v", c.in, err)
			}
			if got != c.want {
				t.Fatalf("ParseDate(%q) = %s, want %s", c.in, got, c.want)
			}
		})
	}
}

func TestDateRendering(t *testing.T) {
	cases := []struct {
		date  Date
		short string
		long  string
	}{
		{Date{2026, 11, 24}, "2026-11-24", "24 November 2026"},
		{Date{2026, 1, 1}, "2026-01-01", "1 January 2026"},
		{Date{}, "", ""},
	}
	for _, c := range cases {
		if got := c.date.String(); got != c.short {
			t.Fatalf("String = %q, want %q", got, c.short)
		}
		if got := c.date.Long(); got != c.long {
			t.Fatalf("Long = %q, want %q", got, c.long)
		}
	}
}

func TestDateComparisonAndSpan(t *testing.T) {
	early, late := Date{2026, 11, 16}, Date{2026, 12, 15}

	if !early.Before(late) || late.Before(early) {
		t.Fatal("Before is the wrong way round")
	}
	if !late.After(early) || early.After(late) {
		t.Fatal("After is the wrong way round")
	}
	if !early.Equal(Date{2026, 11, 16}) || early.Equal(late) {
		t.Fatal("Equal is wrong")
	}
	if got := early.DaysUntil(late); got != 29 {
		t.Fatalf("DaysUntil = %d, want 29", got)
	}
	if got := late.DaysUntil(early); got != -29 {
		t.Fatalf("DaysUntil backwards = %d, want -29", got)
	}

	// Across a leap day, so the span is one longer than the same months in an
	// ordinary year.
	if got := (Date{2024, 2, 1}).DaysUntil(Date{2024, 3, 1}); got != 29 {
		t.Fatalf("February 2024 is %d days long, want 29", got)
	}
	if got := (Date{2026, 2, 1}).DaysUntil(Date{2026, 3, 1}); got != 28 {
		t.Fatalf("February 2026 is %d days long, want 28", got)
	}
}

func TestDateValidAndZero(t *testing.T) {
	cases := []struct {
		date  Date
		zero  bool
		valid bool
	}{
		{Date{}, true, false},
		{Date{2026, 11, 24}, false, true},
		{Date{2026, 2, 30}, false, false},
		{Date{2024, 2, 29}, false, true},
		{Date{2026, 13, 1}, false, false},
		{Date{0, 11, 24}, false, false},
	}
	for _, c := range cases {
		if got := c.date.IsZero(); got != c.zero {
			t.Fatalf("%v.IsZero() = %v, want %v", c.date, got, c.zero)
		}
		if got := c.date.Valid(); got != c.valid {
			t.Fatalf("%v.Valid() = %v, want %v", c.date, got, c.valid)
		}
	}
}

func TestDateJSON(t *testing.T) {
	var d Date
	if err := d.UnmarshalJSON([]byte(`"2026-11-24"`)); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if d != (Date{2026, 11, 24}) {
		t.Fatalf("read %s", d)
	}
	out, err := d.MarshalJSON()
	if err != nil || string(out) != `"2026-11-24"` {
		t.Fatalf("MarshalJSON = %q, %v", out, err)
	}

	if err := d.UnmarshalJSON([]byte(`""`)); err != nil || !d.IsZero() {
		t.Fatalf("an empty string should be a date not set, got %s, %v", d, err)
	}
	if err := d.UnmarshalJSON([]byte("null")); err != nil || !d.IsZero() {
		t.Fatalf("null should be a date not set, got %s, %v", d, err)
	}
	if err := d.UnmarshalJSON([]byte(`"24/11/2026"`)); err == nil {
		t.Fatal("a date written the other way round should be refused rather than guessed at")
	}

	zero, err := Date{}.MarshalJSON()
	if err != nil || string(zero) != `""` {
		t.Fatalf("a date not set writes as %q, %v", zero, err)
	}
}
