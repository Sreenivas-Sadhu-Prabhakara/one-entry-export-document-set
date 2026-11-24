package exportdocs

import (
	"errors"
	"strings"
	"testing"
)

func TestBuildTheWorkedSamplesTieOut(t *testing.T) {
	for _, market := range []Market{MarketIN, MarketPH} {
		t.Run(string(market), func(t *testing.T) {
			set, err := BuildSet(Sample(market))
			if err != nil {
				t.Fatalf("BuildSet: %v", err)
			}
			if set.Blocked {
				t.Fatalf("the %s sample was refused: %s", market, set.Problem)
			}
			if !set.Ties() {
				t.Fatal("Ties() is false on a set that was produced")
			}
			if len(set.Withheld) != 0 {
				t.Fatalf("documents were withheld from a set that ties out: %v", set.Withheld)
			}

			want := []Kind{KindProforma, KindInvoice, KindPacking, KindWeights, KindMarks, KindInstructions, KindTieOut}
			if got := set.Kinds(); len(got) != len(want) {
				t.Fatalf("the set has %d documents, want %d", len(got), len(want))
			}
			for _, kind := range want {
				doc, ok := set.Document(kind)
				if !ok {
					t.Fatalf("the set has no %s", kind)
				}
				if doc.Heading == "" || doc.Title == "" || doc.Purpose == "" {
					t.Fatalf("%s is missing its heading, title or purpose", kind)
				}
				if doc.FileName == "" {
					t.Fatalf("%s has no file name", kind)
				}
			}
		})
	}
}

func TestBuildEveryFigureIsCheckedAgainstAtLeastOneOtherStatementOfIt(t *testing.T) {
	set := Build(Sample(MarketIN))

	if len(set.TieOut) < 8 {
		t.Fatalf("only %d figures are being cross-checked", len(set.TieOut))
	}
	for _, line := range set.TieOut {
		if len(line.Values) < 2 {
			t.Fatalf("%q is stated on only %d document(s), so nothing is being compared", line.Figure, len(line.Values))
		}
		if !line.Agrees {
			t.Fatalf("%q does not agree across the set", line.Figure)
		}
		if line.Shown == "" {
			t.Fatalf("%q has no figure", line.Figure)
		}
	}

	// The figures the brief turns on, each stated by the shipment itself and by
	// at least two documents.
	wanted := map[string]int{
		"number of packages":     3,
		"net weight":             3,
		"gross weight":           3,
		"cubic measurement":      3,
		"invoice value":          3,
		"sum of the line values": 3,
		"quantity of line 1":     3,
	}
	for _, line := range set.TieOut {
		if least, ok := wanted[line.Figure]; ok {
			if len(line.Values) < least {
				t.Fatalf("%q is stated on %d documents, want at least %d", line.Figure, len(line.Values), least)
			}
			delete(wanted, line.Figure)
		}
	}
	if len(wanted) > 0 {
		for figure := range wanted {
			t.Errorf("%q is not being cross-checked at all", figure)
		}
		t.FailNow()
	}
}

func TestBuildRefusesASetThatDoesNotTieOut(t *testing.T) {
	cases := []struct {
		name string
		// shape breaks the shipment in one of the ways a re-typed document
		// breaks a real set.
		shape func(s *Shipment)
		// phrases must all appear in the refusal, so the refusal names the
		// disagreement rather than merely declining.
		phrases []string
	}{
		{
			name:    "a carton more packed than invoiced",
			shape:   func(s *Shipment) { s.Packages[0].Count = 121 },
			phrases: []string{"quantity of line 1", "commercial invoice", "packing list", "12000 PCS", "12100 PCS"},
		},
		{
			name:    "a carton short",
			shape:   func(s *Shipment) { s.Packages[0].Count = 119 },
			phrases: []string{"quantity of line 1", "11900 PCS", "a difference of 100 PCS"},
		},
		{
			name:    "a line invoiced and never packed",
			shape:   func(s *Shipment) { s.Packages = s.Packages[:1] },
			phrases: []string{"Line 2", "nothing has been packed"},
		},
		{
			name:    "packages against a line that is not on the invoice",
			shape:   func(s *Shipment) { s.Packages[1].LineRef = "9" },
			phrases: []string{"line \"9\"", "not on the invoice"},
		},
		{
			name: "net and gross the wrong way round",
			shape: func(s *Shipment) {
				s.Packages[0].NetEach, s.Packages[0].GrossEach = s.Packages[0].GrossEach, s.Packages[0].NetEach
			},
			phrases: []string{"gross weight", "net weight"},
		},
		{
			name:    "an invoice drawn over the credit",
			shape:   func(s *Shipment) { s.Credit.Amount = 10000000; s.Credit.TolerancePct = 0 },
			phrases: []string{"letter of credit", "USD 1,000.00", "USD 57,205.00"},
		},
		{
			name:    "an invoice drawn in another currency than the credit",
			shape:   func(s *Shipment) { s.Credit.Currency = "EUR" },
			phrases: []string{"currency", "EUR", "USD"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Sample(MarketIN)
			c.shape(&s)

			set, err := BuildSet(s)
			if err == nil {
				t.Fatal("the set should have been refused")
			}
			if !errors.Is(err, ErrDoesNotTieOut) {
				t.Fatalf("the refusal does not wrap ErrDoesNotTieOut: %v", err)
			}
			if !set.Blocked {
				t.Fatal("the set says it was not blocked")
			}

			for _, phrase := range c.phrases {
				if !strings.Contains(set.Problem, phrase) {
					t.Fatalf("the refusal does not name %q:\n%s", phrase, set.Problem)
				}
			}

			// The documents a buyer or a bank would read are not handed over.
			if len(set.Documents) != 1 || set.Documents[0].Kind != KindTieOut {
				t.Fatalf("a refused set handed over %d documents, want the tie-out sheet alone", len(set.Documents))
			}
			if _, ok := set.Document(KindInvoice); ok {
				t.Fatal("a refused set handed over the commercial invoice")
			}
			if len(set.Withheld) != 6 {
				t.Fatalf("%d documents named as withheld, want 6: %v", len(set.Withheld), set.Withheld)
			}
			if !strings.Contains(set.Summary(), "Not produced") {
				t.Fatalf("the summary reads %q", set.Summary())
			}
		})
	}
}

func TestBuildAProducedSetSummarisesWhatItProduced(t *testing.T) {
	set := Build(Sample(MarketIN))
	summary := set.Summary()
	for _, want := range []string{"Produced", "commercial invoice", "packing list", "weight and measurement list"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("the summary does not mention %q: %s", want, summary)
		}
	}
}

func TestCrossCheckCatchesADocumentThatPrintsAFigureOfItsOwn(t *testing.T) {
	// The documents are built from one tally, so in ordinary use they cannot
	// disagree. This doctors one document's figure after the fact, which is
	// what a bug in a renderer would do, and checks that the comparison finds
	// it and names both documents.
	s := Sample(MarketIN).Normalise()
	tally, err := Tallied(s)
	if err != nil {
		t.Fatalf("Tallied: %v", err)
	}
	totals, err := Totalled(s)
	if err != nil {
		t.Fatalf("Totalled: %v", err)
	}

	invoice := buildInvoice(s, tally, totals, false)
	packing := buildPackingList(s, tally)

	doctored := false
	for i, assertion := range packing.Asserts {
		if assertion.Figure == "gross weight" {
			packing.Asserts[i].Raw -= 4000 // four kilogrammes light
			packing.Asserts[i].Shown = "3773.600 kg"
			doctored = true
		}
	}
	if !doctored {
		t.Fatal("the packing list does not state a gross weight, so there is nothing to compare")
	}

	lines, findings := CrossCheck(s, []Document{invoice, packing})

	var clash *Clash
	for _, f := range findings {
		if f.Clash != nil && f.Clash.Figure == "gross weight" {
			clash = f.Clash
			if f.Severity != Blocker {
				t.Fatalf("a figure that disagrees across documents is %s, want a blocker", f.Severity)
			}
		}
	}
	if clash == nil {
		t.Fatalf("the doctored gross weight was not caught; findings: %s", codeList(findings))
	}
	if clash.LeftDoc != sourceDocument || clash.RightDoc != "packing list" {
		t.Fatalf("the clash names %q against %q", clash.LeftDoc, clash.RightDoc)
	}
	if clash.Left != "3777.600 kg" || clash.Right != "3773.600 kg" {
		t.Fatalf("the clash reads %s against %s", clash.Left, clash.Right)
	}
	if clash.Difference != "4.000 kg" {
		t.Fatalf("the difference reads %q, want 4.000 kg", clash.Difference)
	}

	for _, line := range lines {
		if line.Figure == "gross weight" && line.Agrees {
			t.Fatal("the tie-out says the gross weight agrees")
		}
	}
}

func TestCrossCheckComparesFiguresAndNotPrintedText(t *testing.T) {
	// Two documents may print the same figure differently — three places
	// against four — without disagreeing about it. The comparison is on the
	// figure.
	s := Sample(MarketIN).Normalise()
	tally, _ := Tallied(s)
	totals, _ := Totalled(s)

	weights := buildWeightList(s, tally)
	packing := buildPackingList(s, tally)
	for i, assertion := range weights.Asserts {
		if assertion.Figure == "cubic measurement" {
			weights.Asserts[i].Shown = Volume(assertion.Raw).Decimal() + " CBM" // four places
		}
	}

	_, findings := CrossCheck(s, []Document{packing, weights, buildInvoice(s, tally, totals, false)})
	for _, f := range findings {
		if f.Clash != nil {
			t.Fatalf("a difference of printed places was read as a disagreement: %s", f.Clash)
		}
	}
}

func TestBuildTheTieOutSheetListsEveryFigureAndTheProblems(t *testing.T) {
	clean := Build(Sample(MarketIN))
	sheet, ok := clean.Document(KindTieOut)
	if !ok {
		t.Fatal("no tie-out sheet")
	}
	if len(sheet.Tables) != 1 {
		t.Fatalf("a clean set's tie-out sheet has %d tables, want the figures alone", len(sheet.Tables))
	}
	if rows := len(sheet.Tables[0].Rows); rows != len(clean.TieOut) {
		t.Fatalf("the sheet lists %d figures and %d were checked", rows, len(clean.TieOut))
	}
	if !strings.Contains(fieldValue(sheet.Meta, "Result"), "all in agreement") {
		t.Fatalf("the result reads %q", fieldValue(sheet.Meta, "Result"))
	}

	s := Sample(MarketIN)
	s.Packages[0].Count = 119
	broken := Build(s)
	sheet, _ = broken.Document(KindTieOut)
	if len(sheet.Tables) != 2 {
		t.Fatalf("a refused set's tie-out sheet has %d tables, want the figures and what stopped it", len(sheet.Tables))
	}
	if got := sheet.Tables[1].Caption; got != "What stops this set" {
		t.Fatalf("the second table is captioned %q", got)
	}
	if len(sheet.Tables[1].Rows) == 0 {
		t.Fatal("nothing is listed as stopping the set")
	}
	if !strings.Contains(fieldValue(sheet.Meta, "Result"), "disagree") {
		t.Fatalf("the result reads %q", fieldValue(sheet.Meta, "Result"))
	}
}

func TestBuildListsWhatItDoesAndDoesNotGenerate(t *testing.T) {
	set := Build(Sample(MarketIN))

	if len(set.NotGenerated) < 5 {
		t.Fatalf("only %d documents are named as not generated", len(set.NotGenerated))
	}
	for _, item := range set.NotGenerated {
		if item.Name == "" || item.Why == "" {
			t.Fatalf("%+v does not say what it is or why it is not generated", item)
		}
	}

	// The ones that matter: each is somebody else's document to issue, and an
	// exporter who thinks this tool produced them has an incomplete file.
	for _, want := range []string{"Certificate of origin", "Bill of lading", "Shipping bill", "Insurance policy"} {
		var seen bool
		for _, item := range set.NotGenerated {
			if strings.Contains(item.Name, want) {
				seen = true
			}
		}
		if !seen {
			t.Fatalf("%q is not named among the documents this tool does not generate", want)
		}
	}

	generated := GeneratedHere()
	if len(generated) != len(set.Kinds()) {
		t.Fatalf("GeneratedHere lists %d documents and the set has %d", len(generated), len(set.Kinds()))
	}
}

// fieldValue finds a field by label.
func fieldValue(fields []Field, label string) string {
	for _, f := range fields {
		if f.Label == label {
			return f.Value
		}
	}
	return ""
}

func TestBuildReportsAFigureInDisputeOnce(t *testing.T) {
	// The same disagreement is found twice over — once where it arises and
	// once where it shows — and the exporter is told about it once.
	s := Sample(MarketIN)
	s.Packages[0].Count = 119

	set := Build(s)
	seen := map[string]int{}
	for _, f := range Blockers(set.Findings) {
		if f.Clash != nil {
			seen[f.Clash.Figure]++
		}
	}
	for figure, times := range seen {
		if times != 1 {
			t.Fatalf("%q is reported %d times", figure, times)
		}
	}
	if seen["quantity of line 1"] != 1 {
		t.Fatalf("the short-packed line is reported %d times", seen["quantity of line 1"])
	}

	// The one that is kept is the one that says where the figure came from.
	for _, f := range Blockers(set.Findings) {
		if f.Clash != nil && f.Clash.Figure == "quantity of line 1" {
			if f.Clash.LeftDoc != "commercial invoice" || f.Clash.RightDoc != "packing list" {
				t.Fatalf("the disagreement is reported between %q and %q", f.Clash.LeftDoc, f.Clash.RightDoc)
			}
			if f.Clash.Difference != "100 PCS" {
				t.Fatalf("the difference reads %q, want it with its unit", f.Clash.Difference)
			}
			return
		}
	}
	t.Fatal("the short-packed line was not reported at all")
}

func TestBuildAnswersWithEmptyListsNotMissingOnes(t *testing.T) {
	for _, name := range []string{"a shipment that ties out", "a shipment with nothing in it"} {
		t.Run(name, func(t *testing.T) {
			s := Sample(MarketIN)
			if name == "a shipment with nothing in it" {
				s = Shipment{}
			}
			set := Build(s)
			if set.Findings == nil {
				t.Fatal("Findings is missing rather than empty")
			}
			if set.TieOut == nil {
				t.Fatal("TieOut is missing rather than empty")
			}
			if set.Documents == nil {
				t.Fatal("Documents is missing rather than empty")
			}
		})
	}

	// A clean shipment really does have nothing to report beyond its notes.
	set := Build(Sample(MarketPH))
	if len(Blockers(set.Findings)) != 0 || Count(set.Findings, Check) != 0 {
		t.Fatalf("the Philippine sample reports %s", codeList(set.Findings))
	}
}
