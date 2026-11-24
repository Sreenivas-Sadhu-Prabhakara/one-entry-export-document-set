// Package exportdocs builds a shipment's export document set from one record.
//
// An export document set is rejected for arithmetic far more often than for
// anything else. The invoice says 120 cartons and the packing list says 118.
// The net weight on the weight list is the gross weight on the packing list.
// The invoice's own line values do not add up to the total it asks to be paid.
// None of those are hard sums; they are the result of the same shipment being
// typed into three documents by hand, on three different afternoons.
//
// So this package holds the shipment once, derives every document from it, and
// then — this is the part that matters — re-derives the figures that appear on
// more than one document and refuses to hand over a set whose documents
// disagree, naming the disagreement.
//
// Nothing here holds a figure as a floating-point number. Money is in
// ten-thousandths of a major unit, because an export unit price is routinely
// quoted to four decimals; quantity is in thousandths; weight is in grams;
// volume is in cubic millimetres, which is what a carton measured in
// centimetres to one decimal place multiplies out to exactly. Every figure is
// rounded once, at the point where it becomes a figure on a document, and the
// rounding is to the minor unit of the invoice currency — which is two digits
// for most currencies, three for the Gulf dinars, and none at all for the yen.
package exportdocs

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

// Money is an amount in ten-thousandths of a major unit of the invoice
// currency. Four decimal places is what an export price list is written to:
// USD 0.1275 per piece is an ordinary unit price, and rounding it to the cent
// before multiplying by 240,000 pieces moves the invoice total by USD 1,200.
type Money int64

// Qty is a quantity in thousandths of the line's unit of quantity. It holds
// 1,250.500 KGS and 12.000 SET exactly.
type Qty int64

// Weight is a weight in grams. A packing list is written in kilogrammes to
// three decimals, and a carton weighed at 12.450 KGS is held exactly.
type Weight int64

// Volume is a volume in cubic millimetres. A carton measured in centimetres to
// one decimal place has a volume that is a whole number of cubic millimetres,
// so cubic measurement never drifts.
type Volume int64

// Dim is one dimension of a package in millimetres, which is a carton measured
// in centimetres to one decimal place.
type Dim int64

// Pct is a percentage in hundredths of a percent: 2.5% is 250 and 110% is
// 11000.
type Pct int64

const (
	// moneyScale is the number of Money units in one major unit of currency.
	moneyScale = 10000
	// moneyPlaces is the number of decimal places Money holds.
	moneyPlaces = 4
	// qtyScale is the number of Qty units in one unit of quantity.
	qtyScale = 1000
	// qtyPlaces is the number of decimal places Qty holds.
	qtyPlaces = 3
	// weightScale is the number of grams in one kilogramme.
	weightScale = 1000
	// weightPlaces is the number of decimal places a weight in kilogrammes is
	// written to.
	weightPlaces = 3
	// dimScale is the number of Dim units in one centimetre.
	dimScale = 10
	// dimPlaces is the number of decimal places a dimension in centimetres is
	// written to.
	dimPlaces = 1
	// volumeScale is the number of cubic millimetres in one cubic metre.
	volumeScale = 1_000_000_000
	// volumePlaces is the number of decimal places a cubic measurement is
	// written to. Freight is quoted on three; four is kept for the figure a
	// forwarder's own system shows.
	volumePlaces = 4
	// pctScale is the number of Pct units in 100%.
	pctScale = 10000
	// pctPlaces is the number of decimal places a percentage holds.
	pctPlaces = 2

	// These bounds catch the misplaced digit — a quantity typed with the
	// decimal point in the wrong place, a unit price with an extra zero —
	// before it reaches a document. They are not there to protect the
	// arithmetic, which is done on a 128-bit intermediate and cannot overflow
	// at any figure a person can type.
	maxMoney  = Money(1_000_000_000 * moneyScale) // 1,000,000,000.0000
	maxQty    = Qty(1_000_000_000 * qtyScale)     // 1,000,000,000.000
	maxWeight = Weight(1_000_000 * weightScale)   // 1,000,000.000 kg
	maxDim    = Dim(100_000 * dimScale)           // 100,000.0 cm = 1 km
	maxPct    = Pct(100_000 * pctScale / 100)     // 100,000%
)

// ErrOutOfRange is returned when a figure is too large for the exact
// arithmetic this package promises, rather than losing precision in silence.
var ErrOutOfRange = errors.New("figure is too large for this tool to hold exactly")

// magnitude returns the size of a signed integer without the trouble that
// negating the most negative int64 would cause.
func magnitude(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}

// mulDiv returns a × b ÷ d rounded half away from zero, worked out on a
// 128-bit intermediate so the product cannot overflow whatever a price and a
// quantity are. It reports false only when the answer itself will not fit in a
// 64-bit integer.
//
// Half away from zero — 2.5 to 3 and -2.5 to -3 — is how an invoice clerk
// rounds and what a bank checking an invoice total expects to find.
func mulDiv(a, b, d int64) (int64, bool) {
	if d <= 0 {
		panic("exportdocs: mulDiv needs a positive divisor")
	}
	negative := (a < 0) != (b < 0)
	hi, lo := bits.Mul64(magnitude(a), magnitude(b))

	// Adding half the divisor before dividing turns truncation into rounding
	// half away from zero.
	lo, carry := bits.Add64(lo, uint64(d)/2, 0)
	hi += carry

	if hi >= uint64(d) {
		return 0, false // the quotient would not fit in 64 bits at all
	}
	q, _ := bits.Div64(hi, lo, uint64(d))

	if negative {
		if q > 1<<63 {
			return 0, false
		}
		return -int64(q), true
	}
	if q > math.MaxInt64 {
		return 0, false
	}
	return int64(q), true
}

// divRound divides by a positive divisor, rounding half away from zero.
func divRound(n, d int64) int64 {
	q, ok := mulDiv(n, 1, d)
	if !ok {
		panic("exportdocs: divRound overflowed")
	}
	return q
}

// divUp divides by a positive divisor, rounding away from zero. Chargeable
// weight is rounded up, never down: a carrier does not give the half kilo back.
func divUp(n, d int64) int64 {
	if d <= 0 {
		panic("exportdocs: divUp needs a positive divisor")
	}
	if n >= 0 {
		return (n + d - 1) / d
	}
	return -((-n + d - 1) / d)
}

// Extend returns quantity × unit price, held to the full four places Money
// carries. It is not yet a figure on a document: Currency.Round makes it one.
func Extend(q Qty, price Money) (Money, error) {
	if q.Abs() > maxQty {
		return 0, fmt.Errorf("quantity %s: %w", q, ErrOutOfRange)
	}
	if price.Abs() > maxMoney {
		return 0, fmt.Errorf("unit price %s: %w", price, ErrOutOfRange)
	}
	v, ok := mulDiv(int64(q), int64(price), qtyScale)
	if !ok {
		return 0, fmt.Errorf("%s at %s: %w", q, price, ErrOutOfRange)
	}
	return Money(v), nil
}

// Of returns the given percentage of an amount, held to four places.
func (m Money) Of(p Pct) Money {
	v, ok := mulDiv(int64(m), int64(p), pctScale)
	if !ok {
		return 0
	}
	return Money(v)
}

// PercentOf returns an amount as a percentage of another, or zero when there
// is nothing to be a percentage of.
func PercentOf(part, whole Money) Pct {
	if whole == 0 {
		return 0
	}
	v, ok := mulDiv(int64(part), pctScale, int64(whole))
	if !ok {
		return 0
	}
	return Pct(v)
}

// Abs returns the amount without its sign.
func (m Money) Abs() Money {
	if m < 0 {
		return -m
	}
	return m
}

// Decimal renders the amount to four places, with no grouping and no currency
// symbol: the form a spreadsheet and a JSON number both read the same way.
func (m Money) Decimal() string { return scaledDecimal(int64(m), moneyScale, moneyPlaces) }

// String renders the amount the way Decimal does.
func (m Money) String() string { return m.Decimal() }

// MarshalJSON writes the amount as a JSON number.
func (m Money) MarshalJSON() ([]byte, error) { return []byte(m.Decimal()), nil }

// UnmarshalJSON reads an amount from a JSON number or from a quoted string, so
// a data file edited by hand still loads.
func (m *Money) UnmarshalJSON(b []byte) error {
	v, err := parseScaled(b, moneyScale, moneyPlaces, "amount")
	if err != nil {
		return err
	}
	*m = Money(v)
	return nil
}

// ParseMoney reads an amount written the way people write it: with a currency
// symbol or without, grouped in lakhs or in thousands, negative with a minus
// sign or in brackets.
func ParseMoney(s string) (Money, error) {
	v, err := parseHuman(s, moneyScale, moneyPlaces, "amount")
	if err != nil {
		return 0, err
	}
	return Money(v), nil
}

// Abs returns the quantity without its sign.
func (q Qty) Abs() Qty {
	if q < 0 {
		return -q
	}
	return q
}

// Decimal renders the quantity to at most three places, dropping zeros that
// carry nothing, the way a packing list is written.
func (q Qty) Decimal() string { return trimZeros(scaledDecimal(int64(q), qtyScale, qtyPlaces)) }

// String renders the quantity the way Decimal does.
func (q Qty) String() string { return q.Decimal() }

// MarshalJSON writes the quantity as a JSON number.
func (q Qty) MarshalJSON() ([]byte, error) { return []byte(q.Decimal()), nil }

// UnmarshalJSON reads a quantity from a JSON number or quoted string.
func (q *Qty) UnmarshalJSON(b []byte) error {
	v, err := parseScaled(b, qtyScale, qtyPlaces, "quantity")
	if err != nil {
		return err
	}
	*q = Qty(v)
	return nil
}

// ParseQty reads a quantity written the way people write it.
func ParseQty(s string) (Qty, error) {
	v, err := parseHuman(s, qtyScale, qtyPlaces, "quantity")
	if err != nil {
		return 0, err
	}
	return Qty(v), nil
}

// Times returns the quantity multiplied by a whole number of packages.
func (q Qty) Times(n int64) (Qty, error) {
	if n < 0 {
		return 0, errors.New("a number of packages cannot be below zero")
	}
	v, ok := mulDiv(int64(q), n, 1)
	if !ok || Qty(v).Abs() > maxQty {
		return 0, fmt.Errorf("%s × %d: %w", q, n, ErrOutOfRange)
	}
	return Qty(v), nil
}

// Decimal renders the weight in kilogrammes to three places.
func (w Weight) Decimal() string { return scaledDecimal(int64(w), weightScale, weightPlaces) }

// String renders the weight the way Decimal does.
func (w Weight) String() string { return w.Decimal() }

// MarshalJSON writes the weight as a JSON number of kilogrammes.
func (w Weight) MarshalJSON() ([]byte, error) { return []byte(w.Decimal()), nil }

// UnmarshalJSON reads a weight in kilogrammes from a JSON number or string.
func (w *Weight) UnmarshalJSON(b []byte) error {
	v, err := parseScaled(b, weightScale, weightPlaces, "weight")
	if err != nil {
		return err
	}
	*w = Weight(v)
	return nil
}

// ParseWeight reads a weight in kilogrammes.
func ParseWeight(s string) (Weight, error) {
	v, err := parseHuman(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "kg"), weightScale, weightPlaces, "weight")
	if err != nil {
		return 0, err
	}
	return Weight(v), nil
}

// Times returns the weight multiplied by a whole number of packages.
func (w Weight) Times(n int64) (Weight, error) {
	if n < 0 {
		return 0, errors.New("a number of packages cannot be below zero")
	}
	v, ok := mulDiv(int64(w), n, 1)
	if !ok || Weight(v) > maxWeight {
		return 0, fmt.Errorf("%s kg × %d: %w", w, n, ErrOutOfRange)
	}
	return Weight(v), nil
}

// Decimal renders the dimension in centimetres to one place.
func (d Dim) Decimal() string { return trimZeros(scaledDecimal(int64(d), dimScale, dimPlaces)) }

// String renders the dimension the way Decimal does.
func (d Dim) String() string { return d.Decimal() }

// MarshalJSON writes the dimension as a JSON number of centimetres.
func (d Dim) MarshalJSON() ([]byte, error) { return []byte(d.Decimal()), nil }

// UnmarshalJSON reads a dimension in centimetres.
func (d *Dim) UnmarshalJSON(b []byte) error {
	v, err := parseScaled(b, dimScale, dimPlaces, "dimension")
	if err != nil {
		return err
	}
	*d = Dim(v)
	return nil
}

// ParseDim reads a dimension in centimetres.
func ParseDim(s string) (Dim, error) {
	v, err := parseHuman(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "cm"), dimScale, dimPlaces, "dimension")
	if err != nil {
		return 0, err
	}
	return Dim(v), nil
}

// Cube returns the volume of a package measured in centimetres. A package with
// any dimension left unmeasured has no volume, which is reported as zero and
// is not the same thing as a volume of nothing: Tally says which it is.
func Cube(length, width, height Dim) (Volume, error) {
	for _, d := range []Dim{length, width, height} {
		if d < 0 {
			return 0, errors.New("a dimension cannot be below zero")
		}
		if d > maxDim {
			return 0, fmt.Errorf("dimension %s cm: %w", d, ErrOutOfRange)
		}
	}
	if length == 0 || width == 0 || height == 0 {
		return 0, nil
	}
	area, ok := mulDiv(int64(length), int64(width), 1)
	if !ok {
		return 0, fmt.Errorf("%s × %s cm: %w", length, width, ErrOutOfRange)
	}
	v, ok := mulDiv(area, int64(height), 1)
	if !ok {
		return 0, fmt.Errorf("%s × %s × %s cm: %w", length, width, height, ErrOutOfRange)
	}
	return Volume(v), nil
}

// Times returns the volume multiplied by a whole number of packages.
func (v Volume) Times(n int64) (Volume, error) {
	if n < 0 {
		return 0, errors.New("a number of packages cannot be below zero")
	}
	out, ok := mulDiv(int64(v), n, 1)
	if !ok {
		return 0, fmt.Errorf("%s CBM × %d: %w", v, n, ErrOutOfRange)
	}
	return Volume(out), nil
}

// Decimal renders the volume in cubic metres to four places.
func (v Volume) Decimal() string { return scaledDecimal(int64(v), volumeScale, volumePlaces) }

// CBM renders the volume in cubic metres to three places, the way a bill of
// lading states cubic measurement.
func (v Volume) CBM() string { return scaledDecimal(int64(v), volumeScale, 3) }

// String renders the volume the way Decimal does.
func (v Volume) String() string { return v.Decimal() }

// MarshalJSON writes the volume as a JSON number of cubic metres.
func (v Volume) MarshalJSON() ([]byte, error) { return []byte(v.Decimal()), nil }

// UnmarshalJSON reads a volume in cubic metres.
func (v *Volume) UnmarshalJSON(b []byte) error {
	n, err := parseScaled(b, volumeScale, volumePlaces, "cubic measurement")
	if err != nil {
		return err
	}
	*v = Volume(n)
	return nil
}

// Decimal renders the percentage, dropping zeros that carry nothing.
func (p Pct) Decimal() string { return trimZeros(scaledDecimal(int64(p), pctScale/100, pctPlaces)) }

// String renders the percentage the way Decimal does.
func (p Pct) String() string { return p.Decimal() }

// MarshalJSON writes the percentage as a JSON number of percent.
func (p Pct) MarshalJSON() ([]byte, error) { return []byte(p.Decimal()), nil }

// UnmarshalJSON reads a percentage from a JSON number or string of percent.
func (p *Pct) UnmarshalJSON(b []byte) error {
	v, err := parseScaled(b, pctScale/100, pctPlaces, "percentage")
	if err != nil {
		return err
	}
	*p = Pct(v)
	return nil
}

// ParsePct reads a percentage, with or without a trailing percent sign.
func ParsePct(s string) (Pct, error) {
	v, err := parseHuman(strings.TrimSuffix(strings.TrimSpace(s), "%"), pctScale/100, pctPlaces, "percentage")
	if err != nil {
		return 0, err
	}
	if Pct(v) > maxPct {
		return 0, fmt.Errorf("percentage %q: %w", s, ErrOutOfRange)
	}
	return Pct(v), nil
}

// scaledDecimal renders a value held on one scale as a decimal string with a
// given number of places, which need not be the scale's own: a volume is held
// in cubic millimetres and printed in cubic metres to three places, and an
// amount is held to four places and printed to however many the currency has.
// The rescaling rounds half away from zero and is done on a 128-bit
// intermediate, so neither a large volume nor a small one loses its figure.
func scaledDecimal(v, scale int64, places int) string {
	sign := ""
	if v < 0 {
		sign = "-"
		v = -v
	}

	pow := pow10(places)
	units, ok := mulDiv(v, pow, scale)
	if !ok {
		// Only reachable for a figure far beyond the bounds every entry point
		// holds its inputs to.
		return sign + "0"
	}

	whole := units / pow
	if places == 0 {
		return sign + strconv.FormatInt(whole, 10)
	}
	frac := units % pow
	return sign + strconv.FormatInt(whole, 10) + "." + padLeft(strconv.FormatInt(frac, 10), places)
}

// pow10 returns ten to the given power, for powers a decimal place count can
// reach.
func pow10(places int) int64 {
	out := int64(1)
	for i := 0; i < places; i++ {
		out *= 10
	}
	return out
}

// padLeft pads a string of digits with leading zeros to a width.
func padLeft(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return strings.Repeat("0", width-len(s)) + s
}

// trimZeros drops a decimal point and the zeros after it when they carry
// nothing, so 12.500 reads as 12.5 and 12.000 as 12.
func trimZeros(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// parseScaled reads a JSON number or quoted string into a scaled integer.
func parseScaled(b []byte, scale int64, places int, what string) (int64, error) {
	text := strings.TrimSpace(string(b))
	if text == "null" {
		return 0, nil
	}
	if len(text) >= 2 && text[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return 0, fmt.Errorf("%s %s did not read as a number", what, text)
		}
		text = s
	}
	return parseHuman(text, scale, places, what)
}

// parseHuman reads a decimal figure into a scaled integer, accepting the
// punctuation people type: currency symbols, commas or spaces for grouping, a
// leading or trailing minus, brackets around a negative figure. Anything
// beyond the places the scale holds is rounded, not cut short.
func parseHuman(s string, scale int64, places int, what string) (int64, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return 0, nil
	}

	negative := false
	if strings.HasPrefix(raw, "(") && strings.HasSuffix(raw, ")") {
		negative = true
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "("), ")")
	}

	var digits strings.Builder
	seenDot := false
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case r == '.':
			if seenDot {
				return 0, fmt.Errorf("%s %q has more than one decimal point", what, s)
			}
			seenDot = true
			digits.WriteRune(r)
		case r == '-':
			negative = !negative
		case r == ',' || r == ' ' || r == ' ' || r == '\'' || r == '_':
			// grouping, ignored
		case r == '₹' || r == '₱' || r == '$' || r == '€' || r == '£' || r == '¥' || r == '%':
			// a currency or percent sign the typist left in
		case r == '+':
			// an explicit plus
		default:
			return 0, fmt.Errorf("%s %q contains %q, which is not part of a number", what, s, string(r))
		}
	}

	text := digits.String()
	if text == "" || text == "." {
		return 0, fmt.Errorf("%s %q has no digits in it", what, s)
	}

	whole, frac, _ := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	wholeVal, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s %q is too large to read", what, s)
	}

	// Carry one extra place so the figure can be rounded rather than cut short.
	if len(frac) > places+1 {
		frac = frac[:places+1]
	}
	for len(frac) < places+1 {
		frac += "0"
	}
	fracVal, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s %q is not a number", what, s)
	}

	if wholeVal > math.MaxInt64/(scale*10) {
		return 0, fmt.Errorf("%s %q is too large to read", what, s)
	}
	scaled := divRound(wholeVal*scale*10+fracVal, 10)
	if negative {
		scaled = -scaled
	}
	return scaled, nil
}
