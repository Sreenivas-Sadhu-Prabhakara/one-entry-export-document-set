package exportdocs

import "testing"

func TestTheElevenRules(t *testing.T) {
	cases := []struct {
		code        string
		placeLabel  string
		seaOnly     bool
		paysFreight bool
		insures     InsuranceCover
		clearsOut   bool
		clearsIn    bool
		alternative string
	}{
		{"EXW", "named place of delivery", false, false, CoverNone, false, false, ""},
		{"FCA", "named place of delivery", false, false, CoverNone, true, false, ""},
		{"CPT", "named place of destination", false, true, CoverNone, true, false, ""},
		{"CIP", "named place of destination", false, true, CoverAllRisks, true, false, ""},
		{"DAP", "named place of destination", false, true, CoverNone, true, false, ""},
		{"DPU", "named place of destination", false, true, CoverNone, true, false, ""},
		{"DDP", "named place of destination", false, true, CoverNone, true, true, ""},
		{"FAS", "named port of shipment", true, false, CoverNone, true, false, "FCA"},
		{"FOB", "named port of shipment", true, false, CoverNone, true, false, "FCA"},
		{"CFR", "named port of destination", true, true, CoverNone, true, false, "CPT"},
		{"CIF", "named port of destination", true, true, CoverMinimum, true, false, "CIP"},
	}

	if len(Incoterms()) != len(cases) {
		t.Fatalf("this build carries %d rules; Incoterms %s has %d", len(Incoterms()), IncotermsEdition, len(cases))
	}

	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			rule, known := FindIncoterm(c.code)
			if !known {
				t.Fatalf("%s is not carried", c.code)
			}
			if rule.PlaceLabel != c.placeLabel {
				t.Fatalf("%s is completed by a %q, want %q", c.code, rule.PlaceLabel, c.placeLabel)
			}
			if rule.SeaOnly != c.seaOnly {
				t.Fatalf("%s SeaOnly = %v, want %v", c.code, rule.SeaOnly, c.seaOnly)
			}
			if rule.SellerPaysFreight != c.paysFreight {
				t.Fatalf("%s SellerPaysFreight = %v, want %v", c.code, rule.SellerPaysFreight, c.paysFreight)
			}
			if rule.SellerInsures != c.insures {
				t.Fatalf("%s SellerInsures = %q, want %q", c.code, rule.SellerInsures, c.insures)
			}
			if rule.SellerClearsExport != c.clearsOut {
				t.Fatalf("%s SellerClearsExport = %v, want %v", c.code, rule.SellerClearsExport, c.clearsOut)
			}
			if rule.SellerClearsImport != c.clearsIn {
				t.Fatalf("%s SellerClearsImport = %v, want %v", c.code, rule.SellerClearsImport, c.clearsIn)
			}
			if got := rule.Alternative(); got != c.alternative {
				t.Fatalf("%s Alternative = %q, want %q", c.code, got, c.alternative)
			}
		})
	}
}

func TestOnlyTheTwoInsuringRulesInsure(t *testing.T) {
	insuring := map[string]bool{"CIF": true, "CIP": true}
	for _, rule := range Incoterms() {
		if (rule.SellerInsures != CoverNone) != insuring[rule.Code] {
			t.Fatalf("%s insures = %v, which is not right", rule.Code, rule.SellerInsures != CoverNone)
		}
	}
	// CIP requires all-risks cover and CIF only the minimum: the one change
	// Incoterms 2020 made to the insurance obligations.
	cip, _ := FindIncoterm("CIP")
	cif, _ := FindIncoterm("CIF")
	if cip.SellerInsures == cif.SellerInsures {
		t.Fatal("CIP and CIF should not call for the same cover under Incoterms 2020")
	}
}

func TestIncotermSuitsMode(t *testing.T) {
	cases := []struct {
		code string
		mode Mode
		want bool
	}{
		{"FOB", ModeSea, true},
		{"FOB", ModeAir, false},
		{"FOB", ModeRoad, false},
		{"FOB", ModeCourier, false},
		{"FOB", ModeMulti, true},
		{"FOB", "", true},
		{"CIF", ModeAir, false},
		{"CFR", ModeRoad, false},
		{"FAS", ModeAir, false},
		{"FCA", ModeAir, true},
		{"CIP", ModeAir, true},
		{"CPT", ModeRoad, true},
		{"DDP", ModeCourier, true},
		{"EXW", ModeAir, true},
	}
	for _, c := range cases {
		t.Run(c.code+" by "+string(c.mode), func(t *testing.T) {
			rule, _ := FindIncoterm(c.code)
			if got := rule.SuitsMode(c.mode); got != c.want {
				t.Fatalf("%s.SuitsMode(%q) = %v, want %v", c.code, c.mode, got, c.want)
			}
		})
	}
}

func TestIncotermTerm(t *testing.T) {
	cases := []struct {
		name  string
		code  string
		place string
		want  string
	}{
		{"with its named place", "CIF", "Hamburg", "CIF Hamburg Incoterms 2020"},
		{"with the place spaced", "FOB", "  Cebu  ", "FOB Cebu Incoterms 2020"},
		{"without its named place", "CIF", "", "CIF (named port of destination not stated) Incoterms 2020"},
		{"a place rule without its place", "DAP", "", "DAP (named place of destination not stated) Incoterms 2020"},
		{"no rule at all", "", "Hamburg", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rule, _ := FindIncoterm(c.code)
			if got := rule.Term(c.place); got != c.want {
				t.Fatalf("Term = %q, want %q", got, c.want)
			}
		})
	}
}

func TestFindIncotermNormalisesTheCode(t *testing.T) {
	cases := []struct {
		in    string
		code  string
		known bool
	}{
		{"cif", "CIF", true},
		{" FOB ", "FOB", true},
		{"CFR", "CFR", true},
		{"CF", "", false},
		{"DAF", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			rule, known := FindIncoterm(c.in)
			if known != c.known {
				t.Fatalf("FindIncoterm(%q) known = %v, want %v", c.in, known, c.known)
			}
			if rule.Code != c.code {
				t.Fatalf("FindIncoterm(%q) = %q, want %q", c.in, rule.Code, c.code)
			}
		})
	}

	codes := IncotermCodes()
	if len(codes) != 11 {
		t.Fatalf("IncotermCodes lists %d", len(codes))
	}
	for i := 1; i < len(codes); i++ {
		if codes[i-1] >= codes[i] {
			t.Fatalf("codes are not in order: %s before %s", codes[i-1], codes[i])
		}
	}
}

func TestInsuranceMinimumIsOneHundredAndTen(t *testing.T) {
	if InsuranceMinimumPct != 11000 {
		t.Fatalf("InsuranceMinimumPct = %s%%, want 110%%", InsuranceMinimumPct)
	}
	// 110% of an invoice value, which is what a CIF or CIP seller insures for.
	if got := Money(572050000).Of(InsuranceMinimumPct); got != 629255000 {
		t.Fatalf("110%% of USD 57,205.00 = %s, want 62,925.50", got)
	}
}

func TestModeNames(t *testing.T) {
	cases := []struct {
		mode  Mode
		name  string
		valid bool
	}{
		{ModeSea, "Sea", true},
		{ModeAir, "Air", true},
		{ModeRoad, "Road / rail", true},
		{ModeMulti, "Multimodal", true},
		{ModeCourier, "Courier / post", true},
		{Mode(""), "", false},
		{Mode("rocket"), "rocket", false},
	}
	for _, c := range cases {
		if got := c.mode.Name(); got != c.name {
			t.Fatalf("%q.Name() = %q, want %q", c.mode, got, c.name)
		}
		if got := c.mode.Valid(); got != c.valid {
			t.Fatalf("%q.Valid() = %v, want %v", c.mode, got, c.valid)
		}
	}
	if len(Modes()) != 5 {
		t.Fatalf("Modes() lists %d", len(Modes()))
	}
}

func TestCoverSentence(t *testing.T) {
	cases := []struct {
		code string
		want string
	}{
		{"EXW", "Ex Works: the main carriage is at the buyer's cost; export clearance is the buyer's."},
		{"FOB", "Free on Board: the main carriage is at the buyer's cost; export clearance is the seller's."},
		{"CIF", "Cost, Insurance and Freight: the main carriage is at the seller's cost; the seller insures the goods; export clearance is the seller's."},
		{"DDP", "Delivered Duty Paid: the main carriage is at the seller's cost; export clearance is the seller's; import clearance and duty are the seller's."},
	}
	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			rule, _ := FindIncoterm(c.code)
			if got := coverSentence(rule); got != c.want {
				t.Fatalf("coverSentence(%s):\n got %q\nwant %q", c.code, got, c.want)
			}
		})
	}
}
