package exportdocs

import (
	"strings"
	"testing"
)

func TestCSVRowsAreNeverRagged(t *testing.T) {
	// A file whose rows are not all as wide as its heading opens in a
	// spreadsheet with the columns shifted, which is worse than not opening.
	s := Sample(MarketIN).Normalise()
	tally, err := Tallied(s)
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}
	totals, err := Totalled(s)
	if err != nil {
		t.Fatalf("Totalled: %v", err)
	}
	set := Build(s)

	cases := []struct {
		name   string
		header []string
		rows   [][]string
		least  int
	}{
		{"the invoice lines", LineCSVHeader(), LineCSVRows(totals), 3},
		{"the packing", PackingCSVHeader(), PackingCSVRows(s, tally), 3},
		{"the tie-out", TieOutCSVHeader(), TieOutCSVRows(set.TieOut), 11},
		{"the checks", FindingCSVHeader(), FindingCSVRows(set.Findings), 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if len(c.rows) < c.least {
				t.Fatalf("%d rows, want at least %d", len(c.rows), c.least)
			}
			for i, row := range c.rows {
				if len(row) != len(c.header) {
					t.Fatalf("row %d has %d columns and the heading has %d", i+1, len(row), len(c.header))
				}
			}
		})
	}
}

func TestLineCSVCarriesTheFiguresAsPrintedAndAsPlainText(t *testing.T) {
	s := Sample(MarketIN).Normalise()
	totals, err := Totalled(s)
	if err != nil {
		t.Fatalf("Totalled: %v", err)
	}
	rows := LineCSVRows(totals)

	cases := []struct {
		name   string
		column int
		row    int
		want   string
	}{
		{"the line reference", 0, 0, "1"},
		{"the tariff code as a tariff prints it", 2, 0, "6109.10.00"},
		{"the country of origin", 3, 0, "INDIA"},
		{"the unit", 4, 0, "PCS"},
		{"the quantity, ungrouped", 5, 0, "12000"},
		{"the unit price to four places", 6, 0, "3.4500"},
		{"the amount to the currency's places, ungrouped", 7, 0, "41400.00"},
		{"the currency", 8, 0, "USD"},
		{"the total row is labelled", 1, 2, "Total value of goods"},
		{"and carries the total", 7, 2, "55200.00"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := rows[c.row][c.column]; got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestPackingCSVCarriesTheWholeTally(t *testing.T) {
	s := Sample(MarketIN).Normalise()
	tally, err := Tallied(s)
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}
	rows := PackingCSVRows(s, tally)
	header := PackingCSVHeader()

	at := func(name string, row int) string {
		for i, label := range header {
			if label == name {
				return rows[row][i]
			}
		}
		t.Fatalf("there is no %q column", name)
		return ""
	}

	cases := []struct {
		name string
		got  string
		want string
	}{
		{"the first group's numbering", at("package numbers from", 0) + "-" + at("package numbers to", 0), "1-120"},
		{"its kind", at("kind", 0), "CARTON"},
		{"its count", at("packages", 0), "120"},
		{"its line", at("invoice line", 0), "1"},
		{"its unit", at("unit", 0), "PCS"},
		{"what each holds", at("quantity per package", 0), "100"},
		{"what the group holds", at("quantity total", 0), "12000"},
		{"a net weight each", at("net kg each", 0), "22.500"},
		{"a net weight in total", at("net kg total", 0), "2700.000"},
		{"the dimensions", at("length cm", 0) + "x" + at("width cm", 0) + "x" + at("height cm", 0), "60x40x35"},
		{"the cube each", at("cbm each", 0), "0.0840"},
		{"measured", at("measured", 0), "yes"},
		{"the total row", at("kind", 2), "TOTAL"},
		{"the total packages", at("packages", 2), "168"},
		{"the total net", at("net kg total", 2), "3564.000"},
		{"the total gross", at("gross kg total", 2), "3777.600"},
		{"the total cube", at("cbm total", 2), "13.5360"},
		{"described", at("note", 2), "168 CARTONS"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %q, want %q", c.got, c.want)
			}
		})
	}
}

func TestPackingCSVSaysWhenAGroupWasNotMeasured(t *testing.T) {
	s := Sample(MarketIN)
	s.Packages[1].Height = 0
	s = s.Normalise()

	tally, err := Tallied(s)
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}
	rows := PackingCSVRows(s, tally)
	header := PackingCSVHeader()

	column := func(name string) int {
		for i, label := range header {
			if label == name {
				return i
			}
		}
		t.Fatalf("there is no %q column", name)
		return -1
	}

	if got := rows[1][column("measured")]; got != "no" {
		t.Fatalf("the unmeasured group says %q", got)
	}
	if got := rows[1][column("cbm total")]; got != "" {
		t.Fatalf("the unmeasured group carries a cube of %q, want it left empty", got)
	}
	if got := rows[2][column("cbm total")]; got != "" {
		t.Fatalf("the total row carries a cube of %q when the measurement is incomplete", got)
	}
	if got := rows[2][column("measured")]; got != "no" {
		t.Fatalf("the total row says measured = %q", got)
	}
}

func TestTieOutCSVHasARowPerDocumentPerFigure(t *testing.T) {
	set := Build(Sample(MarketIN))
	rows := TieOutCSVRows(set.TieOut)

	expected := 0
	for _, line := range set.TieOut {
		expected += len(line.Values)
	}
	if len(rows) != expected {
		t.Fatalf("%d rows for %d statements", len(rows), expected)
	}

	var seen int
	for _, row := range rows {
		if row[0] == "number of packages" {
			seen++
			if row[3] != "yes" {
				t.Fatalf("the package count is marked %q", row[3])
			}
		}
	}
	if seen != 7 {
		t.Fatalf("the package count appears on %d documents in the file, want 7", seen)
	}
}

func TestFindingCSVCarriesAClashAsOneLine(t *testing.T) {
	s := Sample(MarketIN)
	s.Packages[0].Count = 119

	rows := FindingCSVRows(Build(s).Findings)
	var found bool
	for _, row := range rows {
		if row[1] == "TIE-LINE-QTY" {
			found = true
			if row[0] != "blocker" {
				t.Fatalf("it is recorded as %q", row[0])
			}
			if !strings.Contains(row[3], "the commercial invoice says 12000 PCS") {
				t.Fatalf("the clash reads %q", row[3])
			}
			if row[4] == "" {
				t.Fatal("it says nothing about what to do")
			}
		}
	}
	if !found {
		t.Fatal("the short-packed line is not in the file")
	}
}

func TestItoaAndBoolWord(t *testing.T) {
	cases := []struct {
		got  string
		want string
	}{
		{itoa(0), "0"},
		{itoa(168), "168"},
		{itoa(-1), "-1"},
		{boolWord(true), "yes"},
		{boolWord(false), "no"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Fatalf("got %q, want %q", c.got, c.want)
		}
	}
}
