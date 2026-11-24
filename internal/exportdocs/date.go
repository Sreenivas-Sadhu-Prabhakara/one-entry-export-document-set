package exportdocs

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Dates on an export document set are read against each other more often than
// they are read on their own: the invoice must not predate the order, the
// documents must be presented within the period the credit allows, and a draft
// drawn at a tenor falls due a number of days or months after shipment. A month
// added to 31 January is the last day of February, and 21 days added to 20
// February in a leap year is 12 March rather than 13.

// Date is a calendar date with no time and no zone, written the way every
// trade document and every customs system writes it: YYYY-MM-DD.
type Date struct {
	Y int
	M int
	D int
}

// Today returns the date on the machine the tool is running on.
func Today() Date {
	now := time.Now()
	return Date{Y: now.Year(), M: int(now.Month()), D: now.Day()}
}

// NewDate builds a date, normalising a day beyond the end of its month to the
// last day of that month rather than rolling into the next one. A date typed as
// 31 February is a typing mistake, not 3 March.
func NewDate(y, m, d int) Date {
	if m < 1 {
		m = 1
	}
	if m > 12 {
		m = 12
	}
	if d < 1 {
		d = 1
	}
	if last := DaysInMonth(y, m); d > last {
		d = last
	}
	return Date{Y: y, M: m, D: d}
}

// IsZero reports whether the date has not been set.
func (d Date) IsZero() bool { return d.Y == 0 && d.M == 0 && d.D == 0 }

// Valid reports whether the date is a real calendar date.
func (d Date) Valid() bool {
	if d.IsZero() {
		return false
	}
	if d.Y < 1 || d.M < 1 || d.M > 12 || d.D < 1 {
		return false
	}
	return d.D <= DaysInMonth(d.Y, d.M)
}

// String renders the date as YYYY-MM-DD, or empty when it has not been set.
func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Y, d.M, d.D)
}

// monthNames are the month names a document spells out, because 03/04/2026 is
// one date in Mumbai and another in Manila and a third in Chicago.
var monthNames = [...]string{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// Long renders the date the way a document should carry it, with the month
// spelled out so it cannot be read the wrong way round.
func (d Date) Long() string {
	if d.IsZero() || d.M < 1 || d.M > 12 {
		return d.String()
	}
	return fmt.Sprintf("%d %s %d", d.D, monthNames[d.M-1], d.Y)
}

// MarshalJSON writes the date as a quoted YYYY-MM-DD string, or null.
func (d Date) MarshalJSON() ([]byte, error) {
	if d.IsZero() {
		return []byte(`""`), nil
	}
	return json.Marshal(d.String())
}

// UnmarshalJSON reads a date from a quoted YYYY-MM-DD string. An empty string
// is a date not set, which many of these dates are allowed to be.
func (d *Date) UnmarshalJSON(b []byte) error {
	text := strings.TrimSpace(string(b))
	if text == "null" {
		*d = Date{}
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("%s is not a date; a date is written as YYYY-MM-DD", text)
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// ParseDate reads a date written as YYYY-MM-DD. An empty string is a date not
// set.
func ParseDate(s string) (Date, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Date{}, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date; a date is written as YYYY-MM-DD", s)
	}
	return Date{Y: t.Year(), M: int(t.Month()), D: t.Day()}, nil
}

// time converts the date to a time at midnight UTC, for arithmetic that is
// easier done on a calendar than by hand.
func (d Date) time() time.Time {
	return time.Date(d.Y, time.Month(d.M), d.D, 0, 0, 0, 0, time.UTC)
}

// Before reports whether the date falls before another.
func (d Date) Before(other Date) bool {
	if d.Y != other.Y {
		return d.Y < other.Y
	}
	if d.M != other.M {
		return d.M < other.M
	}
	return d.D < other.D
}

// After reports whether the date falls after another.
func (d Date) After(other Date) bool { return other.Before(d) }

// Equal reports whether two dates are the same day.
func (d Date) Equal(other Date) bool { return d == other }

// AddDays returns the date a number of days later, which is how a presentation
// period and a tenor in days are counted.
func (d Date) AddDays(n int) Date {
	t := d.time().AddDate(0, 0, n)
	return Date{Y: t.Year(), M: int(t.Month()), D: t.Day()}
}

// AddMonths returns the date a number of calendar months later, holding the day
// of the month where the later month has one and falling back to that month's
// last day where it does not. Three months from 30 November is 28 February, or
// 29 February in a leap year; one month from 31 January is the last day of
// February. Go's own AddDate rolls over instead — one month from 31 January
// comes out as 3 March — which is not how a tenor is counted.
func (d Date) AddMonths(n int) Date {
	total := d.Y*12 + (d.M - 1) + n
	y := total / 12
	m := total%12 + 1
	if m < 1 {
		y--
		m += 12
	}
	day := d.D
	if last := DaysInMonth(y, m); day > last {
		day = last
	}
	return Date{Y: y, M: m, D: day}
}

// DaysUntil returns the number of days from this date to another. It is
// negative when the other date is earlier.
func (d Date) DaysUntil(other Date) int {
	return int(other.time().Sub(d.time()).Hours() / 24)
}

// DaysInMonth returns the number of days in a month, taking leap years as the
// Gregorian calendar does.
func DaysInMonth(y, m int) int {
	switch m {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if IsLeapYear(y) {
			return 29
		}
		return 28
	}
	return 0
}

// IsLeapYear reports whether a year is a leap year: every fourth year, except
// every hundredth, except every four-hundredth.
func IsLeapYear(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }
