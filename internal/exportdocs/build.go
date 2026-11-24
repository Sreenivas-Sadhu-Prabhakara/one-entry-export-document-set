package exportdocs

import "strings"

// Build is the whole of it: take the shipment, derive every document, compare
// the figures the documents share, and hand over the set only if they agree.
//
// A set that does not tie out is not produced. The tie-out sheet still is,
// because it is what names the disagreement, and an exporter who has just been
// refused a document set is owed the reason rather than a blank page.

// Set is a document set, or the reason there isn't one.
type Set struct {
	Shipment Shipment `json:"shipment"`
	Tally    Tally    `json:"tally"`
	Totals   Totals   `json:"totals"`
	Freight  Freight  `json:"freight"`

	// Documents is the set. When Blocked is true it holds the tie-out sheet
	// alone: the documents a buyer, a bank or a customs broker would read are
	// withheld, because a set whose figures disagree is worse than no set.
	Documents []Document `json:"documents"`
	// Withheld names the documents that were not handed over, so the refusal
	// is specific.
	Withheld []string `json:"withheld,omitempty"`

	// TieOut is every figure that appears on more than one document, as each
	// one states it.
	TieOut []TieLine `json:"tieOut"`
	// Findings is everything wrong, worst first.
	Findings []Finding `json:"findings"`
	// Blocked reports whether the set was refused.
	Blocked bool `json:"blocked"`
	// Problem is the refusal, naming every disagreement. It is empty when the
	// set was produced.
	Problem string `json:"problem,omitempty"`

	// NotGenerated is the list of export documents this tool does not produce,
	// with the reason for each. It is part of the output and not a footnote: an
	// exporter needs to know what is still missing from the file.
	NotGenerated []NotGenerated `json:"notGenerated"`
}

// NotGenerated is a document this tool does not produce, and why.
type NotGenerated struct {
	Name string `json:"name"`
	Why  string `json:"why"`
	// Who issues it, where it is somebody else's document to issue.
	Who string `json:"who,omitempty"`
}

// Build derives the document set and checks it. It never returns an error:
// every problem is a finding, and a set that does not tie out comes back
// blocked with its reason, which is more use than an error.
func Build(s Shipment) Set {
	s = s.Normalise()

	out := Set{
		Shipment:     s,
		Findings:     Validate(s),
		NotGenerated: NotGeneratedHere(),
	}

	tally, err := Tallied(s)
	if err != nil {
		out.Findings = append(out.Findings, Finding{
			Code: "BUILD-TALLY", Severity: Blocker, Where: "Packing",
			What: "The packing cannot be added up: " + err.Error(),
			Fix:  "Check the package counts, weights and sizes for a misplaced decimal point.",
		})
	}
	totals, totalsErr := Totalled(s)
	if totalsErr != nil {
		out.Findings = append(out.Findings, Finding{
			Code: "BUILD-TOTALS", Severity: Blocker, Where: "Money",
			What: "The invoice total cannot be worked out: " + totalsErr.Error(),
			Fix:  "Check the quantities and unit prices for a misplaced decimal point.",
		})
	}

	out.Tally = tally
	out.Totals = totals
	out.Freight = FreightBasis(tally, s.Terms.Mode, s.Terms.Divisor())

	// Every document is built, whatever state the shipment is in, because the
	// cross-check reads the finished documents and cannot check what was not
	// built. What happens to them afterwards depends on whether they agree.
	documents := []Document{
		buildInvoice(s, tally, totals, true),
		buildInvoice(s, tally, totals, false),
		buildPackingList(s, tally),
		buildWeightList(s, tally),
		buildMarkingSheet(s, tally),
		buildInstructions(s, tally, totals),
	}

	tieOut, crossFindings := CrossCheck(s, documents)
	out.TieOut = tieOut
	out.Findings = SortFindings(dedupeClashes(append(out.Findings, crossFindings...)))

	tieOutDoc := buildTieOut(s, tieOut, out.Findings)

	if blockers := Blockers(out.Findings); len(blockers) > 0 {
		out.Blocked = true
		out.Problem = blockerError(out.Findings).Error()
		for _, doc := range documents {
			out.Withheld = append(out.Withheld, doc.Title)
		}
		out.Documents = []Document{tieOutDoc}
		return settled(out)
	}

	out.Documents = append(documents, tieOutDoc)
	return settled(out)
}

// settled gives a set the empty lists rather than the missing ones, so whatever
// reads the set does not have to tell the difference between "nothing wrong"
// and "nothing said".
func settled(out Set) Set {
	if out.Findings == nil {
		out.Findings = []Finding{}
	}
	if out.TieOut == nil {
		out.TieOut = []TieLine{}
	}
	if out.Documents == nil {
		out.Documents = []Document{}
	}
	return out
}

// dedupeClashes keeps one finding per figure in dispute.
//
// A figure that does not tie out is found twice over, and on purpose: the
// shipment's own rules catch it where it arises — a line packed short of what
// is invoiced — and the cross-check catches it again where it shows, as two
// documents stating different things. Both are worth having, and reporting both
// would tell the exporter the same thing twice in slightly different words. The
// first one found is the one that says where the figure came from, so that is
// the one kept; the tie-out sheet still lists what every document said.
func dedupeClashes(findings []Finding) []Finding {
	seen := map[string]bool{}
	out := make([]Finding, 0, len(findings))

	for _, f := range findings {
		if f.Clash == nil || f.Severity != Blocker {
			out = append(out, f)
			continue
		}
		if seen[f.Clash.Figure] {
			continue
		}
		seen[f.Clash.Figure] = true
		out = append(out, f)
	}
	return out
}

// BuildSet derives the document set and returns an error naming every
// disagreement when it does not tie out. The set comes back either way, so the
// caller can show the problems.
func BuildSet(s Shipment) (Set, error) {
	set := Build(s)
	if set.Blocked {
		return set, blockerError(set.Findings)
	}
	return set, nil
}

// Document returns one document of the set.
func (s Set) Document(kind Kind) (Document, bool) {
	for _, doc := range s.Documents {
		if doc.Kind == kind {
			return doc, true
		}
	}
	return Document{}, false
}

// Kinds lists the documents in the set.
func (s Set) Kinds() []Kind {
	out := make([]Kind, 0, len(s.Documents))
	for _, doc := range s.Documents {
		out = append(out, doc.Kind)
	}
	return out
}

// Ties reports whether every shared figure agrees across the set.
func (s Set) Ties() bool {
	for _, line := range s.TieOut {
		if !line.Agrees {
			return false
		}
	}
	return true
}

// Summary is a line for the interface: what was produced, or what stopped it.
func (s Set) Summary() string {
	if s.Blocked {
		return "Not produced: " + strings.TrimPrefix(s.Problem, ErrDoesNotTieOut.Error()+" — ")
	}
	titles := make([]string, 0, len(s.Documents))
	for _, doc := range s.Documents {
		titles = append(titles, strings.ToLower(doc.Title))
	}
	return "Produced: " + strings.Join(titles, ", ") + "."
}

// GeneratedHere lists the documents this tool produces, for the interface and
// the documentation to state without either of them keeping its own list.
func GeneratedHere() []NotGenerated {
	return []NotGenerated{
		{Name: "Proforma invoice", Why: "An offer in the form of an invoice. Its content is a matter between seller and buyer, so it can be produced in full."},
		{Name: "Commercial invoice", Why: "Its particulars are set by the buyer's requirements, the bank's and the importing country's, not by a prescribed form. The tax endorsement each market requires is applied."},
		{Name: "Packing list", Why: "There is no prescribed form. It states what is in each package, and carries no prices."},
		{Name: "Weight and measurement list", Why: "The same packing again, with the weights, the sizes and what the carrier will charge on."},
		{Name: "Shipping marks and numbers", Why: "What is stencilled on the packages, with the package numbers each mark carries."},
		{Name: "Forwarding instructions", Why: "The exporter's own instruction to their forwarder. Your forwarder may have a form of their own; this gives them the same figures."},
		{Name: "Cross-document tie-out", Why: "Not an export document at all. It is the proof that the set agrees with itself, for the exporter's file."},
	}
}

// NotGeneratedHere lists the export documents this tool does not produce, and
// why. Most of them are somebody else's document to issue, and the rest are on
// forms whose exact prescribed shape this tool will not invent. An exporter
// reading the set needs to know what is still missing from the file.
func NotGeneratedHere() []NotGenerated {
	return []NotGenerated{
		{
			Name: "Certificate of origin, preferential or non-preferential",
			Why:  "Issued on a prescribed form, and the form differs by agreement and by destination. It is not something to reproduce from memory.",
			Who:  "a chamber of commerce, an export promotion council or another designated authority, on application",
		},
		{
			Name: "Bill of lading, sea waybill or air waybill",
			Why:  "It is the contract of carriage, and a bill of lading is also a document of title. It is issued on the carrier's own form against the shipping instructions.",
			Who:  "the carrier or its agent",
		},
		{
			Name: "Shipping bill or export declaration",
			Why:  "Filed electronically with the customs system, not typed on a sheet of paper.",
			Who:  "the exporter or their customs broker, through the customs system",
		},
		{
			Name: "Insurance policy or certificate",
			Why:  "Issued by the insurer against the cover actually taken out. What this tool records is what you told it you insured, which is not evidence of cover.",
			Who:  "the insurer or its agent",
		},
		{
			Name: "Inspection, phytosanitary, fumigation, health or analysis certificates",
			Why:  "Each is issued by an authority or a laboratory after an inspection or a test, on its own form.",
			Who:  "the inspecting authority, agency or laboratory",
		},
		{
			Name: "Dangerous-goods declaration",
			Why:  "A prescribed form under the dangerous-goods rules for the mode of carriage, signed by a trained and certified person. Getting it wrong is a safety matter and not a paperwork one.",
			Who:  "a trained shipper's representative",
		},
		{
			Name: "Beneficiary's certificate, and anything else a letter of credit dictates the wording of",
			Why:  "The credit states the words. A document with wording of this tool's invention would be a discrepancy on its face.",
		},
		{
			Name: "Bill of exchange or draft",
			Why:  "Its form depends on the drawee, the bank and the law of the place it is drawn in.",
		},
		{
			Name: "Any document for a domestic sale",
			Why:  "This tool produces documents for a shipment leaving the country. A domestic tax invoice has different particulars and a different endorsement.",
		},
	}
}
