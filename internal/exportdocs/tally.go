package exportdocs

import (
	"fmt"
	"strings"
)

// The tally is the packing, added up. Every figure that appears on more than
// one document in the set comes from here: the number of packages, the net and
// gross weights, the cubic measurement, and how much of each invoice line is
// actually in the boxes.
//
// It is computed once, from the packing alone, and handed to each document to
// print. Nothing re-adds it per document, so no document can print a different
// total — and the cross-check then re-derives it a second way from the finished
// documents, so a mistake in the printing is caught too.

// GroupTally is one package group, added up, with its package numbers worked
// out from the groups before it.
type GroupTally struct {
	Ref     string `json:"ref"`
	LineRef string `json:"lineRef"`
	Kind    string `json:"kind"`
	Count   int64  `json:"count"`
	// FirstNo and LastNo are the package numbers this group carries, which are
	// what goes in the shipping mark as "C/NO. 1-60".
	FirstNo int64 `json:"firstNo"`
	LastNo  int64 `json:"lastNo"`

	Unit     string `json:"unit"`
	QtyEach  Qty    `json:"qtyEach"`
	QtyTotal Qty    `json:"qtyTotal"`

	NetEach    Weight `json:"netEach"`
	NetTotal   Weight `json:"netTotal"`
	GrossEach  Weight `json:"grossEach"`
	GrossTotal Weight `json:"grossTotal"`
	TareEach   Weight `json:"tareEach"`

	Measured   bool   `json:"measured"`
	Dimensions string `json:"dimensions"`
	Length     Dim    `json:"length"`
	Width      Dim    `json:"width"`
	Height     Dim    `json:"height"`
	CubeEach   Volume `json:"cubeEach"`
	CubeTotal  Volume `json:"cubeTotal"`

	Note string `json:"note"`
}

// Range renders the group's package numbers the way a mark writes them.
func (g GroupTally) Range() string {
	if g.Count <= 0 {
		return ""
	}
	if g.FirstNo == g.LastNo {
		return fmt.Sprintf("%d", g.FirstNo)
	}
	return fmt.Sprintf("%d-%d", g.FirstNo, g.LastNo)
}

// LineTally is one invoice line's packing, added up: what is invoiced, what is
// actually packed, and the weights and volume behind it.
type LineTally struct {
	Ref      string `json:"ref"`
	Unit     string `json:"unit"`
	Invoiced Qty    `json:"invoiced"`
	Packed   Qty    `json:"packed"`
	Packages int64  `json:"packages"`
	Net      Weight `json:"net"`
	Gross    Weight `json:"gross"`
	Cube     Volume `json:"cube"`
	// Measured reports whether every group holding this line has been measured
	// on all three sides.
	Measured bool `json:"measured"`
	// Kinds describes the packages, as "60 CARTONS".
	Kinds string `json:"kinds"`
}

// Ties reports whether what is packed equals what is invoiced, which is the
// single most common reason a document set is rejected.
func (l LineTally) Ties() bool { return l.Invoiced == l.Packed }

// KindCount is a number of packages of one kind, for describing the shipment
// as "120 CARTONS" or "118 CARTONS AND 2 CRATES".
type KindCount struct {
	Kind  string `json:"kind"`
	Count int64  `json:"count"`
}

// Tally is the whole packing, added up.
type Tally struct {
	Groups []GroupTally `json:"groups"`
	Lines  []LineTally  `json:"lines"`

	Packages int64  `json:"packages"`
	Net      Weight `json:"net"`
	Gross    Weight `json:"gross"`
	Cube     Volume `json:"cube"`
	Tare     Weight `json:"tare"`

	FirstNo int64 `json:"firstNo"`
	LastNo  int64 `json:"lastNo"`

	// Measured reports whether every package in the shipment has been measured
	// on all three sides. Where it is false the cubic measurement is
	// incomplete, and every document in the set says so rather than printing a
	// figure that is short by the packages nobody measured.
	Measured         bool  `json:"measured"`
	MeasuredPackages int64 `json:"measuredPackages"`

	// Kinds is the package count broken down by kind, for the description of
	// packages on the documents.
	Kinds []KindCount `json:"kinds"`
}

// Tallied adds the packing up. It reports an error only when a figure is too
// large to hold exactly; everything that is merely wrong — a group pointing at
// no line, a gross weight below its net — is a finding, not an error, because
// the tool has to be able to show the document set's problems rather than
// refuse to look at it.
func Tallied(s Shipment) (Tally, error) {
	var t Tally

	units := map[string]string{}
	for _, line := range s.Lines {
		units[line.Key()] = line.Unit
	}

	next := s.Marks.StartNumber
	if next < 1 {
		next = 1
	}
	t.FirstNo = next
	t.Measured = true

	kinds := map[string]int64{}
	var kindOrder []string

	for _, group := range s.Packages {
		qtyTotal, err := group.QtyTotal()
		if err != nil {
			return Tally{}, fmt.Errorf("package group %s: %w", group.Ref, err)
		}
		netTotal, err := group.NetTotal()
		if err != nil {
			return Tally{}, fmt.Errorf("package group %s: %w", group.Ref, err)
		}
		grossTotal, err := group.GrossTotal()
		if err != nil {
			return Tally{}, fmt.Errorf("package group %s: %w", group.Ref, err)
		}
		cubeEach, err := group.CubeEach()
		if err != nil {
			return Tally{}, fmt.Errorf("package group %s: %w", group.Ref, err)
		}
		cubeTotal, err := cubeEach.Times(group.Count)
		if err != nil {
			return Tally{}, fmt.Errorf("package group %s: %w", group.Ref, err)
		}

		row := GroupTally{
			Ref:        group.Ref,
			LineRef:    group.LineRef,
			Kind:       group.Kind,
			Count:      group.Count,
			Unit:       units[group.LineKey()],
			QtyEach:    group.QtyEach,
			QtyTotal:   qtyTotal,
			NetEach:    group.NetEach,
			NetTotal:   netTotal,
			GrossEach:  group.GrossEach,
			GrossTotal: grossTotal,
			TareEach:   group.TareEach(),
			Measured:   group.Measured(),
			Dimensions: group.Dimensions(),
			Length:     group.Length,
			Width:      group.Width,
			Height:     group.Height,
			CubeEach:   cubeEach,
			CubeTotal:  cubeTotal,
			Note:       group.Note,
		}
		if group.Count > 0 {
			row.FirstNo = next
			row.LastNo = next + group.Count - 1
			next = row.LastNo + 1
		}

		t.Groups = append(t.Groups, row)
		t.Packages += group.Count
		t.Net += netTotal
		t.Gross += grossTotal
		t.Cube += cubeTotal
		if row.Measured {
			t.MeasuredPackages += group.Count
		} else if group.Count > 0 {
			t.Measured = false
		}

		if group.Count > 0 {
			if _, seen := kinds[group.Kind]; !seen {
				kindOrder = append(kindOrder, group.Kind)
			}
			kinds[group.Kind] += group.Count
		}
	}

	t.Tare = t.Gross - t.Net
	t.LastNo = next - 1
	if t.Packages == 0 {
		t.FirstNo = 0
		t.LastNo = 0
		t.Measured = false
	}

	for _, kind := range kindOrder {
		t.Kinds = append(t.Kinds, KindCount{Kind: kind, Count: kinds[kind]})
	}

	t.Lines = lineTallies(s, t.Groups)
	return t, nil
}

// lineTallies gathers each invoice line's packing.
func lineTallies(s Shipment, groups []GroupTally) []LineTally {
	byLine := map[string]*LineTally{}
	order := make([]string, 0, len(s.Lines))
	kinds := map[string]map[string]int64{}
	kindOrder := map[string][]string{}

	for _, line := range s.Lines {
		key := line.Key()
		byLine[key] = &LineTally{Ref: line.Ref, Unit: line.Unit, Invoiced: line.Qty, Measured: true}
		order = append(order, key)
		kinds[key] = map[string]int64{}
	}

	for _, group := range groups {
		key := strings.ToUpper(strings.TrimSpace(group.LineRef))
		row, known := byLine[key]
		if !known {
			// A group pointing at no line is reported as a finding; it is not
			// counted into any line's packing, because there is no line to
			// count it into.
			continue
		}
		row.Packed += group.QtyTotal
		row.Packages += group.Count
		row.Net += group.NetTotal
		row.Gross += group.GrossTotal
		row.Cube += group.CubeTotal
		if !group.Measured && group.Count > 0 {
			row.Measured = false
		}
		if group.Count > 0 {
			if _, seen := kinds[key][group.Kind]; !seen {
				kindOrder[key] = append(kindOrder[key], group.Kind)
			}
			kinds[key][group.Kind] += group.Count
		}
	}

	out := make([]LineTally, 0, len(order))
	for _, key := range order {
		row := byLine[key]
		if row.Packages == 0 {
			row.Measured = false
		}
		counts := make([]KindCount, 0, len(kindOrder[key]))
		for _, kind := range kindOrder[key] {
			counts = append(counts, KindCount{Kind: kind, Count: kinds[key][kind]})
		}
		row.Kinds = DescribePackages(counts)
		out = append(out, *row)
	}
	return out
}

// DescribePackages writes a package count out the way a document describes it:
// "120 CARTONS", or "118 CARTONS AND 2 CRATES" where the shipment is packed in
// more than one kind.
func DescribePackages(kinds []KindCount) string {
	if len(kinds) == 0 {
		return ""
	}
	parts := make([]string, 0, len(kinds))
	for _, k := range kinds {
		parts = append(parts, fmt.Sprintf("%d %s", k.Count, plural(k.Kind, k.Count)))
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " AND " + parts[len(parts)-1]
}

// Describe writes the whole shipment's packing out.
func (t Tally) Describe() string { return DescribePackages(t.Kinds) }

// plural puts an s on a package kind where there is more than one of it, which
// is right for every kind this tool offers.
func plural(kind string, n int64) string {
	if n == 1 || kind == "" {
		return kind
	}
	if strings.HasSuffix(kind, "S") {
		return kind
	}
	return kind + "S"
}

// Line returns a line's tally.
func (t Tally) Line(ref string) (LineTally, bool) {
	key := strings.ToUpper(strings.TrimSpace(ref))
	for _, row := range t.Lines {
		if strings.ToUpper(strings.TrimSpace(row.Ref)) == key {
			return row, true
		}
	}
	return LineTally{}, false
}

// Group returns a package group's tally.
func (t Tally) Group(ref string) (GroupTally, bool) {
	key := strings.ToUpper(strings.TrimSpace(ref))
	for _, row := range t.Groups {
		if strings.ToUpper(strings.TrimSpace(row.Ref)) == key {
			return row, true
		}
	}
	return GroupTally{}, false
}

// AirVolumetricDivisor is the volumetric divisor air freight is charged on:
// cubic centimetres per kilogramme. Six thousand is the figure the air cargo
// industry has used as standard for decades, and it is what a forwarder's
// quotation assumes unless it says otherwise. It is a commercial convention,
// not a regulation, and a courier or an express service may use 5,000 or
// another figure of its own, so it is a setting rather than a constant.
const AirVolumetricDivisor = 6000

// AirChargeableStepGrams is the step air freight's chargeable weight is
// rounded up to: the next half kilogramme. Rounding up, never down — the
// carrier does not return the half kilo.
const AirChargeableStepGrams = 500

// SeaFreightTonKg is the weight that makes one freight ton in the
// weight-or-measurement basis sea freight is quoted on: one cubic metre or one
// thousand kilogrammes, whichever gives the greater figure.
const SeaFreightTonKg = 1000

// Freight is what the carrier will charge the shipment on, which is a
// different figure from either the gross weight or the cubic measurement and
// is the figure the forwarding instructions need.
type Freight struct {
	Mode  Mode   `json:"mode"`
	Gross Weight `json:"gross"`
	Cube  Volume `json:"cube"`
	// Divisor is the volumetric divisor applied, in cubic centimetres per
	// kilogramme.
	Divisor int64 `json:"divisor"`
	// Volumetric is the shipment's volumetric weight for air carriage.
	Volumetric Weight `json:"volumetric"`
	// Chargeable is the weight air freight is charged on: the greater of gross
	// and volumetric, rounded up to the next half kilogramme.
	Chargeable Weight `json:"chargeable"`
	// ChargedOn says which of the two won, so the figure can be explained.
	ChargedOn string `json:"chargedOn"`
	// FreightTons is the weight-or-measurement figure sea freight is quoted
	// on, in thousandths of a freight ton.
	FreightTons int64 `json:"freightTons"`
	// Complete reports whether every package was measured. Where it is false
	// the volumetric and freight-ton figures are short and must not be quoted.
	Complete bool `json:"complete"`
}

// FreightBasis works out what the carrier charges on. The divisor may be
// overridden for a courier or an express service that uses its own; zero or
// less means the standard one.
func FreightBasis(t Tally, mode Mode, divisor int64) Freight {
	if divisor <= 0 {
		divisor = AirVolumetricDivisor
	}

	out := Freight{
		Mode:     mode,
		Gross:    t.Gross,
		Cube:     t.Cube,
		Divisor:  divisor,
		Complete: t.Measured,
	}

	// A volume in cubic millimetres divided by the divisor in cubic
	// centimetres per kilogramme gives grams directly: mm³ / 1000 = cm³, and
	// cm³ / divisor = kg, so mm³ / divisor = g.
	out.Volumetric = Weight(divRound(int64(t.Cube), divisor))

	heavier := out.Gross
	heavierIsVolume := false
	if out.Volumetric > heavier {
		heavier = out.Volumetric
		heavierIsVolume = true
	}
	out.Chargeable = Weight(divUp(int64(heavier), AirChargeableStepGrams) * AirChargeableStepGrams)

	// Freight tons, in thousandths: a thousandth of a cubic metre is a million
	// cubic millimetres, and a thousandth of a freight ton of weight is
	// SeaFreightTonKg grams.
	byVolume := int64(t.Cube) / (volumeScale / 1000)
	byWeight := int64(t.Gross) / SeaFreightTonKg
	out.FreightTons = byVolume
	tonsFromVolume := true
	if byWeight > byVolume {
		out.FreightTons = byWeight
		tonsFromVolume = false
	}

	// Which figure the carrier charges on depends on the mode: air freight is
	// charged on the greater of gross and volumetric weight, sea LCL on the
	// greater of cubic measurement and weight.
	switch mode {
	case ModeSea:
		if tonsFromVolume {
			out.ChargedOn = "cubic measurement"
		} else {
			out.ChargedOn = "gross weight"
		}
	default:
		if heavierIsVolume {
			out.ChargedOn = "volumetric weight"
		} else {
			out.ChargedOn = "gross weight"
		}
	}

	return out
}

// FreightTonsDecimal renders the freight-ton figure to three places.
func (f Freight) FreightTonsDecimal() string { return scaledDecimal(f.FreightTons, 1000, 3) }
