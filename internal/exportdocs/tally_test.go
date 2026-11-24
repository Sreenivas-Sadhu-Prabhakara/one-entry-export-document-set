package exportdocs

import (
	"strings"
	"testing"
)

// twoLineShipment is the smallest shipment the tally tests need: two lines and
// two groups of packages, with everything else left out.
func twoLineShipment() Shipment {
	return Shipment{
		Lines: []Line{
			{Ref: "1", Unit: "PCS", Qty: 12000000, UnitPrice: 34500},
			{Ref: "2", Unit: "PCS", Qty: 2400000, UnitPrice: 57500},
		},
		Packages: []PackageGroup{
			{Ref: "P1", LineRef: "1", Kind: "CARTON", Count: 120, QtyEach: 100000,
				NetEach: 22500, GrossEach: 23800, Length: 600, Width: 400, Height: 350},
			{Ref: "P2", LineRef: "2", Kind: "CARTON", Count: 48, QtyEach: 50000,
				NetEach: 18000, GrossEach: 19200, Length: 600, Width: 400, Height: 300},
		},
		Terms: Terms{Currency: "USD", Incoterm: "FOB", NamedPlace: "Chennai", Mode: ModeSea},
	}
}

func TestTalliedTotals(t *testing.T) {
	tally, err := Tallied(twoLineShipment().Normalise())
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}

	cases := []struct {
		name string
		got  string
		want string
	}{
		{"packages", itoa(tally.Packages), "168"},
		{"net weight", tally.Net.Decimal(), "3564.000"},
		{"gross weight", tally.Gross.Decimal(), "3777.600"},
		{"weight of the packing", tally.Tare.Decimal(), "213.600"},
		{"cubic measurement", tally.Cube.CBM(), "13.536"},
		{"described", tally.Describe(), "168 CARTONS"},
		{"first package number", itoa(tally.FirstNo), "1"},
		{"last package number", itoa(tally.LastNo), "168"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("%s = %q, want %q", c.name, c.got, c.want)
			}
		})
	}

	if !tally.Measured || tally.MeasuredPackages != 168 {
		t.Fatalf("every package was measured, but Measured = %v and MeasuredPackages = %d", tally.Measured, tally.MeasuredPackages)
	}
}

func TestTalliedNumbersThePackagesConsecutively(t *testing.T) {
	cases := []struct {
		name   string
		start  int64
		ranges []string
		first  int64
		last   int64
	}{
		{"from one", 1, []string{"1-120", "121-168"}, 1, 168},
		{"from a continuing series", 501, []string{"501-620", "621-668"}, 501, 668},
		{"a start below one is taken as one", 0, []string{"1-120", "121-168"}, 1, 168},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := twoLineShipment()
			s.Marks.StartNumber = c.start
			tally, err := Tallied(s.Normalise())
			if err != nil {
				t.Fatalf("Tallied: %v", err)
			}
			if len(tally.Groups) != len(c.ranges) {
				t.Fatalf("%d groups, want %d", len(tally.Groups), len(c.ranges))
			}
			for i, want := range c.ranges {
				if got := tally.Groups[i].Range(); got != want {
					t.Fatalf("group %d numbered %q, want %q", i+1, got, want)
				}
			}
			if tally.FirstNo != c.first || tally.LastNo != c.last {
				t.Fatalf("numbered %d-%d, want %d-%d", tally.FirstNo, tally.LastNo, c.first, c.last)
			}
			// The numbering has to cover every package exactly once, which is
			// what makes the marks and the packing list the same document.
			if covered := tally.LastNo - tally.FirstNo + 1; covered != tally.Packages {
				t.Fatalf("the numbering covers %d packages and there are %d", covered, tally.Packages)
			}
		})
	}
}

func TestTalliedASinglePackageGroupNumbersAsOne(t *testing.T) {
	s := twoLineShipment()
	s.Packages = []PackageGroup{{Ref: "P1", LineRef: "1", Kind: "CRATE", Count: 1, QtyEach: 12000000,
		NetEach: 400000, GrossEach: 450000, Length: 1200, Width: 1000, Height: 900}}
	tally, err := Tallied(s.Normalise())
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}
	if got := tally.Groups[0].Range(); got != "1" {
		t.Fatalf("one package is numbered %q, want %q", got, "1")
	}
	if got := tally.Describe(); got != "1 CRATE" {
		t.Fatalf("described as %q, want %q", got, "1 CRATE")
	}
}

func TestTalliedPerLine(t *testing.T) {
	tally, err := Tallied(twoLineShipment().Normalise())
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}

	cases := []struct {
		ref      string
		invoiced Qty
		packed   Qty
		packages int64
		net      string
		gross    string
		kinds    string
		ties     bool
	}{
		{"1", 12000000, 12000000, 120, "2700.000", "2856.000", "120 CARTONS", true},
		{"2", 2400000, 2400000, 48, "864.000", "921.600", "48 CARTONS", true},
	}
	for _, c := range cases {
		t.Run("line "+c.ref, func(t *testing.T) {
			row, known := tally.Line(c.ref)
			if !known {
				t.Fatalf("no tally for line %s", c.ref)
			}
			if row.Invoiced != c.invoiced || row.Packed != c.packed {
				t.Fatalf("invoiced %s packed %s, want %s and %s", row.Invoiced, row.Packed, c.invoiced, c.packed)
			}
			if row.Packages != c.packages {
				t.Fatalf("%d packages, want %d", row.Packages, c.packages)
			}
			if row.Net.Decimal() != c.net || row.Gross.Decimal() != c.gross {
				t.Fatalf("net %s gross %s, want %s and %s", row.Net, row.Gross, c.net, c.gross)
			}
			if row.Kinds != c.kinds {
				t.Fatalf("packed as %q, want %q", row.Kinds, c.kinds)
			}
			if row.Ties() != c.ties {
				t.Fatalf("Ties() = %v, want %v", row.Ties(), c.ties)
			}
		})
	}
}

func TestTalliedMixedKindsAndOddPackages(t *testing.T) {
	s := twoLineShipment()
	// The odd carton at the end of a run, which is the case a packing list has
	// to show and a spreadsheet usually loses.
	s.Packages = []PackageGroup{
		{Ref: "P1", LineRef: "1", Kind: "CARTON", Count: 119, QtyEach: 100000,
			NetEach: 22500, GrossEach: 23800, Length: 600, Width: 400, Height: 350},
		{Ref: "P2", LineRef: "1", Kind: "CARTON", Count: 1, QtyEach: 100000,
			NetEach: 22500, GrossEach: 23800, Length: 600, Width: 400, Height: 350},
		{Ref: "P3", LineRef: "2", Kind: "CRATE", Count: 2, QtyEach: 1200000,
			NetEach: 180000, GrossEach: 195000, Length: 1200, Width: 800, Height: 600},
	}
	tally, err := Tallied(s.Normalise())
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}
	if got := tally.Describe(); got != "120 CARTONS AND 2 CRATES" {
		t.Fatalf("described as %q", got)
	}
	if tally.Packages != 122 {
		t.Fatalf("%d packages, want 122", tally.Packages)
	}
	line, _ := tally.Line("1")
	if line.Packed != 12000000 {
		t.Fatalf("line 1 packed %s, want 12,000", line.Packed)
	}
	if line.Kinds != "120 CARTONS" {
		t.Fatalf("line 1 packed as %q", line.Kinds)
	}
}

func TestTalliedUnmeasuredPackages(t *testing.T) {
	s := twoLineShipment()
	s.Packages[1].Height = 0
	tally, err := Tallied(s.Normalise())
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}
	if tally.Measured {
		t.Fatal("a group with a dimension missing should leave the measurement incomplete")
	}
	if tally.MeasuredPackages != 120 {
		t.Fatalf("%d packages measured, want 120", tally.MeasuredPackages)
	}
	// The cube is the measured packages only — which is why it must not be
	// printed as a total.
	if got := tally.Cube.CBM(); got != "10.080" {
		t.Fatalf("cube of the measured packages = %s, want 10.080", got)
	}
	line, _ := tally.Line("2")
	if line.Measured {
		t.Fatal("line 2 is not fully measured")
	}
}

func TestTalliedIgnoresEmptyGroupsAndOrphans(t *testing.T) {
	s := twoLineShipment()
	s.Packages = append(s.Packages,
		PackageGroup{Ref: "P3", LineRef: "1", Kind: "CARTON", Count: 0, QtyEach: 100000},
		PackageGroup{Ref: "P4", LineRef: "9", Kind: "CARTON", Count: 3, QtyEach: 100000, NetEach: 1000, GrossEach: 2000})
	tally, err := Tallied(s.Normalise())
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}
	// An empty group adds nothing and takes no numbers.
	if tally.Packages != 171 {
		t.Fatalf("%d packages, want 171 (the orphan group is still cargo)", tally.Packages)
	}
	// The orphan group belongs to no line, so no line counts it.
	one, _ := tally.Line("1")
	if one.Packed != 12000000 {
		t.Fatalf("line 1 packed %s; a group pointing at line 9 must not land on line 1", one.Packed)
	}
	if len(tally.Lines) != 2 {
		t.Fatalf("%d line tallies, want 2", len(tally.Lines))
	}
}

func TestTalliedRefusesAFigureTooLargeToHold(t *testing.T) {
	s := twoLineShipment()
	s.Packages[0].Count = 1 << 40
	s.Packages[0].QtyEach = maxQty
	if _, err := Tallied(s.Normalise()); err == nil {
		t.Fatal("a quantity beyond the bound should be refused rather than wrapped around")
	}
}

func TestDescribePackages(t *testing.T) {
	cases := []struct {
		name  string
		kinds []KindCount
		want  string
	}{
		{"nothing", nil, ""},
		{"one carton", []KindCount{{"CARTON", 1}}, "1 CARTON"},
		{"many cartons", []KindCount{{"CARTON", 168}}, "168 CARTONS"},
		{"two kinds", []KindCount{{"CARTON", 118}, {"CRATE", 2}}, "118 CARTONS AND 2 CRATES"},
		{"three kinds", []KindCount{{"CARTON", 10}, {"CRATE", 2}, {"PALLET", 1}}, "10 CARTONS, 2 CRATES AND 1 PALLET"},
		{"a kind already plural", []KindCount{{"CARTONS", 4}}, "4 CARTONS"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DescribePackages(c.kinds); got != c.want {
				t.Fatalf("DescribePackages = %q, want %q", got, c.want)
			}
		})
	}
}

func TestFreightBasis(t *testing.T) {
	cases := []struct {
		name       string
		gross      Weight
		cube       Volume
		mode       Mode
		divisor    int64
		volumetric string
		chargeable string
		chargedOn  string
		tons       string
	}{
		{
			name:  "a heavy air shipment is charged on its gross weight",
			gross: 3777600, cube: 13536000000, mode: ModeAir,
			volumetric: "2256.000", chargeable: "3778.000", chargedOn: "gross weight", tons: "13.536",
		},
		{
			name:  "a light and bulky air shipment is charged on its volume",
			gross: 100000, cube: 3000000000, mode: ModeAir,
			volumetric: "500.000", chargeable: "500.000", chargedOn: "volumetric weight", tons: "3.000",
		},
		{
			name:  "a courier divisor of five thousand gives a heavier figure",
			gross: 100000, cube: 3000000000, mode: ModeCourier, divisor: 5000,
			volumetric: "600.000", chargeable: "600.000", chargedOn: "volumetric weight", tons: "3.000",
		},
		{
			name:  "chargeable weight rounds up to the next half kilogramme",
			gross: 10100, cube: 0, mode: ModeAir,
			volumetric: "0.000", chargeable: "10.500", chargedOn: "gross weight", tons: "0.010",
		},
		{
			name:  "an exact half kilogramme is not rounded up again",
			gross: 10500, cube: 0, mode: ModeAir,
			volumetric: "0.000", chargeable: "10.500", chargedOn: "gross weight", tons: "0.010",
		},
		{
			name:  "sea freight on a bulky shipment is charged on its measurement",
			gross: 2097000, cube: 93690000000, mode: ModeSea,
			volumetric: "15615.000", chargeable: "15615.000", chargedOn: "cubic measurement", tons: "93.690",
		},
		{
			name:  "sea freight on a dense shipment is charged on its weight",
			gross: 5000000, cube: 2000000000, mode: ModeSea,
			volumetric: "333.333", chargeable: "5000.000", chargedOn: "gross weight", tons: "5.000",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := FreightBasis(Tally{Gross: c.gross, Cube: c.cube, Measured: true}, c.mode, c.divisor)
			if got.Volumetric.Decimal() != c.volumetric {
				t.Fatalf("volumetric = %s, want %s", got.Volumetric, c.volumetric)
			}
			if got.Chargeable.Decimal() != c.chargeable {
				t.Fatalf("chargeable = %s, want %s", got.Chargeable, c.chargeable)
			}
			if got.ChargedOn != c.chargedOn {
				t.Fatalf("charged on %q, want %q", got.ChargedOn, c.chargedOn)
			}
			if got.FreightTonsDecimal() != c.tons {
				t.Fatalf("freight tons = %s, want %s", got.FreightTonsDecimal(), c.tons)
			}
		})
	}
}

func TestFreightBasisDefaultsAndCompleteness(t *testing.T) {
	got := FreightBasis(Tally{Gross: 100000, Cube: 3000000000, Measured: true}, ModeAir, 0)
	if got.Divisor != AirVolumetricDivisor {
		t.Fatalf("divisor = %d, want the standard %d", got.Divisor, AirVolumetricDivisor)
	}
	if AirVolumetricDivisor != 6000 || AirChargeableStepGrams != 500 || SeaFreightTonKg != 1000 {
		t.Fatal("the shipped conventions have changed; the documentation states them and must be changed with them")
	}

	incomplete := FreightBasis(Tally{Gross: 100000, Cube: 3000000000, Measured: false}, ModeAir, 0)
	if incomplete.Complete {
		t.Fatal("a freight basis worked out from an incomplete measurement must say so")
	}
}

func TestPluralOfAPackageKind(t *testing.T) {
	cases := []struct {
		kind string
		n    int64
		want string
	}{
		{"CARTON", 1, "CARTON"},
		{"CARTON", 2, "CARTONS"},
		{"CARTONS", 2, "CARTONS"},
		{"CRATE", 3, "CRATES"},
		{"", 3, ""},
	}
	for _, c := range cases {
		if got := plural(c.kind, c.n); got != c.want {
			t.Fatalf("plural(%q, %d) = %q, want %q", c.kind, c.n, got, c.want)
		}
	}
}

func TestPackageGroupArithmetic(t *testing.T) {
	group := PackageGroup{Count: 120, QtyEach: 100000, NetEach: 22500, GrossEach: 23800,
		Length: 600, Width: 400, Height: 350}

	if got, _ := group.QtyTotal(); got != 12000000 {
		t.Fatalf("QtyTotal = %s", got)
	}
	if got, _ := group.NetTotal(); got != 2700000 {
		t.Fatalf("NetTotal = %s", got)
	}
	if got, _ := group.GrossTotal(); got != 2856000 {
		t.Fatalf("GrossTotal = %s", got)
	}
	if got := group.TareEach(); got != 1300 {
		t.Fatalf("TareEach = %s, want 1.300", got)
	}
	if !group.Measured() {
		t.Fatal("a group measured on three sides is measured")
	}
	if got := group.Dimensions(); got != "60 × 40 × 35 cm" {
		t.Fatalf("Dimensions = %q", got)
	}

	unmeasured := group
	unmeasured.Width = 0
	if unmeasured.Measured() {
		t.Fatal("a group with a side missing is not measured")
	}
	if got := unmeasured.Dimensions(); got != "" {
		t.Fatalf("Dimensions of an unmeasured group = %q, want empty", got)
	}
	if got, _ := unmeasured.CubeTotal(); got != 0 {
		t.Fatalf("CubeTotal of an unmeasured group = %s, want nothing", got)
	}
}

func TestPackageKindsAndUnitsAreOffered(t *testing.T) {
	if len(PackageKinds()) < 5 {
		t.Fatal("too few package kinds offered")
	}
	if len(Units()) < 5 {
		t.Fatal("too few units of quantity offered")
	}
	if DefaultPackageKind != "CARTON" {
		t.Fatalf("DefaultPackageKind = %q", DefaultPackageKind)
	}
	// A group with no kind entered still has one, because every document
	// describes the packages.
	if got := (PackageGroup{Ref: "P1"}).Normalise().Kind; got != DefaultPackageKind {
		t.Fatalf("a group with no kind normalised to %q", got)
	}
}

func TestTheVolumetricDivisorCanBeOverridden(t *testing.T) {
	// The standard divisor is a commercial convention, not a tariff: a courier
	// quoting on 5,000 gives a heavier chargeable weight for the same cartons,
	// and the documents have to show the figure the quotation was made on.
	cases := []struct {
		name       string
		divisor    int64
		applied    int64
		volumetric string
		chargeable string
	}{
		{"left blank, the standard figure", 0, AirVolumetricDivisor, "192.000", "192.000"},
		{"a courier quoting on five thousand", 5000, 5000, "230.400", "230.500"},
		{"a divisor below zero is ignored", -1, AirVolumetricDivisor, "192.000", "192.000"},
		{"a generous divisor", 8000, 8000, "144.000", "144.000"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Sample(MarketIN)
			s.Terms.Mode = ModeAir
			s.Terms.Incoterm = "CIP"
			s.Terms.VolumetricDivisor = c.divisor
			// Twelve cartons of 60 x 40 x 40 cm: 1.152 CBM, light for its size.
			s.Lines = []Line{{Ref: "1", Description: "Samples", HSCode: "61091000", Unit: "PCS", Qty: 600000, UnitPrice: 42500}}
			s.Packages = []PackageGroup{{Ref: "P1", LineRef: "1", Kind: "CARTON", Count: 12, QtyEach: 50000,
				NetEach: 7400, GrossEach: 8600, Length: 600, Width: 400, Height: 400}}
			s = s.Normalise()

			if got := s.Terms.Divisor(); got != c.applied {
				t.Fatalf("the divisor applied is %d, want %d", got, c.applied)
			}

			tally, err := Tallied(s)
			if err != nil {
				t.Fatalf("Tallied: %v", err)
			}
			freight := FreightBasis(tally, s.Terms.Mode, s.Terms.Divisor())
			if freight.Volumetric.Decimal() != c.volumetric {
				t.Fatalf("volumetric = %s, want %s", freight.Volumetric, c.volumetric)
			}
			if freight.Chargeable.Decimal() != c.chargeable {
				t.Fatalf("chargeable = %s, want %s", freight.Chargeable, c.chargeable)
			}

			// And the figure reaches the documents, with the divisor beside it.
			set := Build(s)
			if set.Blocked {
				t.Fatalf("the shipment was refused: %s", set.Problem)
			}
			if set.Freight.Divisor != c.applied {
				t.Fatalf("the set worked the freight out on %d", set.Freight.Divisor)
			}
			weights, _ := set.Document(KindWeights)
			text := documentText(weights)
			if !strings.Contains(text, itoa(c.applied)+" cm") {
				t.Fatalf("the weight list does not state the divisor it used (%d)", c.applied)
			}
			if !strings.Contains(text, c.chargeable+" kg") {
				t.Fatalf("the weight list does not carry the chargeable weight %s", c.chargeable)
			}
		})
	}
}
