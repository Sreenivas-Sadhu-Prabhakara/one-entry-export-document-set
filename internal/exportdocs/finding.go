package exportdocs

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// A finding is something wrong with the shipment, or something the documents
// would disagree about. It carries enough to act on: where it is, what it is,
// and what to do. Every finding has a code so that it can be referred to
// without being quoted.

// Severity says what a finding does to the document set.
type Severity string

const (
	// Blocker stops the set being produced. A blocker is either a figure that
	// does not tie out across the documents, or something without which a
	// document would be wrong rather than merely incomplete.
	Blocker Severity = "blocker"
	// Check lets the set be produced but needs an eye over it. Usually
	// something the buyer or the bank may require and this tool cannot know
	// about.
	Check Severity = "check"
	// Note is worth knowing and nothing more.
	Note Severity = "note"
)

// Rank orders severities worst first, for listing.
func (s Severity) Rank() int {
	switch s {
	case Blocker:
		return 0
	case Check:
		return 1
	default:
		return 2
	}
}

// Label describes the severity in a word.
func (s Severity) Label() string {
	switch s {
	case Blocker:
		return "Stops the set"
	case Check:
		return "Check before sending"
	default:
		return "Note"
	}
}

// Finding is one problem with the shipment or the document set.
type Finding struct {
	// Code identifies the rule that found it.
	Code string `json:"code"`
	// Severity says what it does to the set.
	Severity Severity `json:"severity"`
	// Where is the part of the shipment, or the document, it is about.
	Where string `json:"where"`
	// What it is, in a sentence.
	What string `json:"what"`
	// Fix is what to do about it.
	Fix string `json:"fix,omitempty"`
	// Clash is filled when the finding is two documents disagreeing about the
	// same figure, which is the finding this whole tool exists to produce.
	Clash *Clash `json:"clash,omitempty"`
}

// Clash is one figure, as two different documents state it.
type Clash struct {
	// Figure is the name of the figure in dispute.
	Figure string `json:"figure"`
	// LeftDoc and RightDoc are the documents that disagree.
	LeftDoc  string `json:"leftDoc"`
	RightDoc string `json:"rightDoc"`
	// Left and Right are the figure as each document states it.
	Left  string `json:"left"`
	Right string `json:"right"`
	// Difference is the gap between them, where the figure is one that can be
	// subtracted.
	Difference string `json:"difference,omitempty"`
}

// String renders the clash as one line.
func (c Clash) String() string {
	out := fmt.Sprintf("%s: the %s says %s, the %s says %s", c.Figure, c.LeftDoc, c.Left, c.RightDoc, c.Right)
	if c.Difference != "" {
		out += " (a difference of " + c.Difference + ")"
	}
	return out
}

// Blockers returns only the findings that stop the set.
func Blockers(findings []Finding) []Finding {
	var out []Finding
	for _, f := range findings {
		if f.Severity == Blocker {
			out = append(out, f)
		}
	}
	return out
}

// Count returns how many findings there are of a severity.
func Count(findings []Finding, s Severity) int {
	n := 0
	for _, f := range findings {
		if f.Severity == s {
			n++
		}
	}
	return n
}

// SortFindings orders findings worst first, and within a severity in the order
// they were found, so the list is stable between runs.
func SortFindings(findings []Finding) []Finding {
	out := append([]Finding(nil), findings...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Severity.Rank() < out[j].Severity.Rank()
	})
	return out
}

// ErrDoesNotTieOut is the error a refused document set carries. The message
// names every disagreement, because the whole point of refusing is to say what
// disagreed.
var ErrDoesNotTieOut = errors.New("the documents in this set do not tie out")

// blockerError builds the error a refused set is returned with.
func blockerError(findings []Finding) error {
	blockers := Blockers(findings)
	if len(blockers) == 0 {
		return nil
	}

	var lines []string
	for _, f := range blockers {
		line := "  - " + f.Where + ": " + f.What
		if f.Clash != nil {
			line = "  - " + f.Clash.String()
		}
		lines = append(lines, line)
	}

	what := "problem"
	if len(blockers) > 1 {
		what = "problems"
	}
	return fmt.Errorf("%w — %d %s:\n%s", ErrDoesNotTieOut, len(blockers), what, strings.Join(lines, "\n"))
}
