package exportdocs

import (
	"errors"
	"testing"
)

func TestMulDivRoundsHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		name    string
		a, b, d int64
		want    int64
		ok      bool
	}{
		{"exact", 10, 10, 1, 100, true},
		{"rounds a half up", 5, 1, 2, 3, true},
		{"rounds a half away from zero when negative", -5, 1, 2, -3, true},
		{"rounds below a half down", 4, 1, 3, 1, true},
		{"rounds above a half up", 2, 1, 3, 1, true},
		{"zero stays zero", 0, 1234, 7, 0, true},
		{"a huge product still divides", 1 << 62, 4, 8, 1 << 61, true},
		{"a quotient that will not fit is refused", 1 << 62, 1 << 62, 1, 0, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := mulDiv(c.a, c.b, c.d)
			if ok != c.ok {
				t.Fatalf("mulDiv(%d, %d, %d) ok = %v, want %v", c.a, c.b, c.d, ok, c.ok)
			}
			if ok && got != c.want {
				t.Fatalf("mulDiv(%d, %d, %d) = %d, want %d", c.a, c.b, c.d, got, c.want)
			}
		})
	}
}

func TestMulDivRefusesANonPositiveDivisor(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("mulDiv with a zero divisor should panic rather than return a wrong figure")
		}
	}()
	mulDiv(1, 1, 0)
}

func TestDivUpRoundsAwayFromZero(t *testing.T) {
	cases := []struct {
		name string
		n, d int64
		want int64
	}{
		{"exact", 1000, 500, 2},
		{"one over rounds up", 1001, 500, 3},
		{"one under rounds up", 499, 500, 1},
		{"zero stays zero", 0, 500, 0},
		{"negative rounds away from zero", -501, 500, -2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := divUp(c.n, c.d); got != c.want {
				t.Fatalf("divUp(%d, %d) = %d, want %d", c.n, c.d, got, c.want)
			}
		})
	}
}

func TestExtend(t *testing.T) {
	cases := []struct {
		name  string
		qty   Qty
		price Money
		want  Money
		err   bool
	}{
		{"whole units at a whole price", 12000000, 34500, 414000000, false},
		{"zero quantity", 0, 34500, 0, false},
		{"zero price", 12000000, 0, 0, false},
		{"one unit at one major unit", 1000, 10000, 10000, false},
		{
			name: "a four-place unit price is not rounded before it is multiplied",
			// 240,000 pieces at 0.1275 is 30,600.00 exactly. Rounding the price
			// to 0.13 first would make it 31,200.00 — out by 600.
			qty: 240000000, price: 1275, want: 306000000, err: false,
		},
		{"a third of a unit", 333, 30000, 9990, false},
		{"a quantity beyond the bound is refused", maxQty + 1, 10000, 0, true},
		{"a price beyond the bound is refused", 1000, maxMoney + 1, 0, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Extend(c.qty, c.price)
			if c.err {
				if err == nil {
					t.Fatalf("Extend(%s, %s) should have refused", c.qty, c.price)
				}
				if !errors.Is(err, ErrOutOfRange) {
					t.Fatalf("Extend refused with %v, want it to wrap ErrOutOfRange", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Extend(%s, %s): %v", c.qty, c.price, err)
			}
			if got != c.want {
				t.Fatalf("Extend(%s, %s) = %s, want %s", c.qty, c.price, got, c.want)
			}
		})
	}
}

func TestCube(t *testing.T) {
	cases := []struct {
		name    string
		l, w, h Dim
		want    Volume
		cbm     string
		err     bool
	}{
		{"a 60 x 40 x 35 cm carton", 600, 400, 350, 84000000, "0.084", false},
		{"a cubic metre", 1000, 1000, 1000, 1000000000, "1.000", false},
		{"a dimension left unmeasured gives no volume", 600, 0, 350, 0, "0.000", false},
		{"all three unmeasured", 0, 0, 0, 0, "0.000", false},
		{"a tenth of a centimetre is held exactly", 1, 1, 1, 1, "0.000", false},
		{"a negative dimension is refused", -600, 400, 350, 0, "", true},
		{"a dimension beyond the bound is refused", maxDim + 1, 400, 350, 0, "", true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Cube(c.l, c.w, c.h)
			if c.err {
				if err == nil {
					t.Fatalf("Cube(%s, %s, %s) should have refused", c.l, c.w, c.h)
				}
				return
			}
			if err != nil {
				t.Fatalf("Cube: %v", err)
			}
			if got != c.want {
				t.Fatalf("Cube(%s, %s, %s) = %d mm3, want %d", c.l, c.w, c.h, got, c.want)
			}
			if cbm := got.CBM(); cbm != c.cbm {
				t.Fatalf("CBM = %q, want %q", cbm, c.cbm)
			}
		})
	}
}

func TestDecimalRendering(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"money to four places", Money(574325000).Decimal(), "57432.5000"},
		{"money below one", Money(1275).Decimal(), "0.1275"},
		{"negative money", Money(-10000).Decimal(), "-1.0000"},
		{"zero money", Money(0).Decimal(), "0.0000"},
		{"quantity drops zeros that carry nothing", Qty(12500).Decimal(), "12.5"},
		{"a whole quantity has no point", Qty(12000).Decimal(), "12"},
		{"a thousandth of a unit", Qty(1).Decimal(), "0.001"},
		{"weight always shows three places", Weight(22500).Decimal(), "22.500"},
		{"a gramme", Weight(1).Decimal(), "0.001"},
		{"volume to four places", Volume(13536000000).Decimal(), "13.5360"},
		{"volume as cubic measurement", Volume(13536000000).CBM(), "13.536"},
		{"a volume that rounds at the third place", Volume(84000000).CBM(), "0.084"},
		{"a dimension to one place", Dim(605).Decimal(), "60.5"},
		{"a whole dimension has no point", Dim(600).Decimal(), "60"},
		{"a percentage drops zeros", Pct(250).Decimal(), "2.5"},
		{"a whole percentage", Pct(11000).Decimal(), "110"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %q, want %q", c.got, c.want)
			}
		})
	}
}

func TestParseHumanFigures(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want Money
		err  bool
	}{
		{"plain", "1234.56", 12345600, false},
		{"empty is zero", "", 0, false},
		{"grouped in thousands", "1,234,567.89", 12345678900, false},
		{"grouped in lakhs", "12,34,567.89", 12345678900, false},
		{"with a currency symbol left in", "$1,234.56", 12345600, false},
		{"with a rupee sign left in", "₹1,234.56", 12345600, false},
		{"four decimal places are kept", "0.1275", 1275, false},
		{"a fifth decimal place is rounded, not cut", "0.12755", 1276, false},
		{"a fifth place below a half rounds down", "0.12754", 1275, false},
		{"negative with a minus", "-1234.56", -12345600, false},
		{"negative in brackets", "(1234.56)", -12345600, false},
		{"a bare decimal point", ".5", 5000, false},
		{"two decimal points are refused", "1.2.3", 0, true},
		{"letters are refused", "12 cartons", 0, true},
		{"no digits at all", ".", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseMoney(c.in)
			if c.err {
				if err == nil {
					t.Fatalf("ParseMoney(%q) should have refused, got %s", c.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseMoney(%q): %v", c.in, err)
			}
			if got != c.want {
				t.Fatalf("ParseMoney(%q) = %s, want %s", c.in, got, c.want)
			}
		})
	}
}

func TestParseWeightAndQtyAndPct(t *testing.T) {
	weight, err := ParseWeight("22.5 kg")
	if err != nil || weight != 22500 {
		t.Fatalf("ParseWeight(\"22.5 kg\") = %s, %v; want 22.500", weight, err)
	}
	if _, err := ParseWeight("22.4567"); err != nil {
		t.Fatalf("ParseWeight should round a fourth place: %v", err)
	}
	if got, _ := ParseWeight("22.4567"); got != 22457 {
		t.Fatalf("ParseWeight(\"22.4567\") = %s, want 22.457", got)
	}

	qty, err := ParseQty("12,000")
	if err != nil || qty != 12000000 {
		t.Fatalf("ParseQty(\"12,000\") = %s, %v", qty, err)
	}

	pct, err := ParsePct("2.5%")
	if err != nil || pct != 250 {
		t.Fatalf("ParsePct(\"2.5%%\") = %s, %v", pct, err)
	}
	if _, err := ParsePct("200000"); err == nil {
		t.Fatal("ParsePct should refuse a percentage beyond any sensible bound")
	}
}

func TestTimesMultipliesWholePackages(t *testing.T) {
	if got, err := Qty(100000).Times(120); err != nil || got != 12000000 {
		t.Fatalf("Qty.Times = %s, %v; want 12,000", got, err)
	}
	if got, err := Weight(22500).Times(120); err != nil || got != 2700000 {
		t.Fatalf("Weight.Times = %s, %v; want 2700.000", got, err)
	}
	if got, err := Volume(84000000).Times(120); err != nil || got != 10080000000 {
		t.Fatalf("Volume.Times = %s, %v; want 10.0800", got, err)
	}
	if _, err := Qty(1000).Times(-1); err == nil {
		t.Fatal("a negative number of packages should be refused")
	}
	if _, err := Weight(1000).Times(-1); err == nil {
		t.Fatal("a negative number of packages should be refused")
	}
	if _, err := Volume(1000).Times(-1); err == nil {
		t.Fatal("a negative number of packages should be refused")
	}
}

func TestPercentOf(t *testing.T) {
	cases := []struct {
		name        string
		part, whole Money
		want        Pct
	}{
		{"a tenth", 1000000, 10000000, 1000},
		{"all of it", 10000000, 10000000, 10000},
		{"more than all of it", 11000000, 10000000, 11000},
		{"nothing to be a part of", 1000000, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := PercentOf(c.part, c.whole); got != c.want {
				t.Fatalf("PercentOf(%s, %s) = %s%%, want %s%%", c.part, c.whole, got, c.want)
			}
		})
	}
}

func TestMoneyJSONRoundTrip(t *testing.T) {
	var m Money
	if err := m.UnmarshalJSON([]byte("1234.5678")); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if m != 12345678 {
		t.Fatalf("read %s, want 1234.5678", m)
	}
	out, err := m.MarshalJSON()
	if err != nil || string(out) != "1234.5678" {
		t.Fatalf("MarshalJSON = %q, %v", out, err)
	}
	if err := m.UnmarshalJSON([]byte(`"1,234.56"`)); err != nil {
		t.Fatalf("a quoted figure should still read: %v", err)
	}
	if m != 12345600 {
		t.Fatalf("read %s from a quoted figure, want 1234.56", m)
	}
	if err := m.UnmarshalJSON([]byte("null")); err != nil || m != 0 {
		t.Fatalf("null should read as zero, got %s, %v", m, err)
	}
	if err := m.UnmarshalJSON([]byte(`"twelve"`)); err == nil {
		t.Fatal("a word should not read as an amount")
	}
}
