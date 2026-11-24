package main

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/one-entry-export-document-set/internal/exportdocs"
)

// The interface and the shipment have to agree about what the fields are
// called. They are two files, in two languages, and nothing but a test holds
// them together: a field renamed on one side goes on reading as empty on the
// other, the exporter types it in again, and the figure they thought they had
// entered is not on the documents.
//
// So these tests read the interface's own source, pull out every field it binds
// to, and look each one up in the shipment as the tool sends it.

// bindingPattern finds the paths the interface binds fields to: { p: "a.b.c" }.
var bindingPattern = regexp.MustCompile(`\bp:\s*"([a-zA-Z0-9_.]+)"`)

// rowKeyPattern finds the keys the interface binds table cells to:
// cellInput(list, index, "key", …).
var rowKeyPattern = regexp.MustCompile(`cellInput\((shipment\.\w+), index, "(\w+)"`)

func readInterface(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("web/assets/app.js")
	if err != nil {
		t.Fatalf("reading the interface: %v", err)
	}
	return string(raw)
}

// shipmentJSON is the sample shipment as the tool sends it to the interface.
func shipmentJSON(t *testing.T) map[string]any {
	t.Helper()

	raw, err := json.Marshal(exportdocs.Sample(exportdocs.MarketIN).Normalise())
	if err != nil {
		t.Fatalf("encoding the shipment: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decoding the shipment: %v", err)
	}
	return out
}

// resolve follows a dotted path through decoded JSON.
func resolve(at any, path string) (any, bool) {
	for _, part := range strings.Split(path, ".") {
		object, ok := at.(map[string]any)
		if !ok {
			return nil, false
		}
		at, ok = object[part]
		if !ok {
			return nil, false
		}
	}
	return at, true
}

func TestEveryFieldTheInterfaceBindsExistsInTheShipment(t *testing.T) {
	source := readInterface(t)
	shipment := shipmentJSON(t)

	matches := bindingPattern.FindAllStringSubmatch(source, -1)
	if len(matches) < 40 {
		t.Fatalf("only %d bound fields found in the interface; the pattern has probably stopped matching", len(matches))
	}

	var missing []string
	seen := map[string]bool{}
	for _, match := range matches {
		path := match[1]
		if seen[path] {
			continue
		}
		seen[path] = true
		if _, ok := resolve(shipment, path); !ok {
			missing = append(missing, path)
		}
	}

	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("the interface binds %d field(s) the shipment does not have under that name:\n  %s",
			len(missing), strings.Join(missing, "\n  "))
	}
}

func TestEveryTableKeyTheInterfaceBindsExistsInItsRows(t *testing.T) {
	source := readInterface(t)
	shipment := shipmentJSON(t)

	matches := rowKeyPattern.FindAllStringSubmatch(source, -1)
	if len(matches) < 10 {
		t.Fatalf("only %d bound table keys found; the pattern has probably stopped matching", len(matches))
	}

	lists := map[string]string{"shipment.lines": "lines", "shipment.packages": "packages"}

	for _, match := range matches {
		listName, ok := lists[match[1]]
		if !ok {
			t.Fatalf("the interface binds a table to %q, which is not a list of the shipment", match[1])
		}
		rows, ok := shipment[listName].([]any)
		if !ok || len(rows) == 0 {
			t.Fatalf("the sample shipment has no %s to check against", listName)
		}
		row, ok := rows[0].(map[string]any)
		if !ok {
			t.Fatalf("%s does not hold objects", listName)
		}
		if _, ok := row[match[2]]; !ok {
			keys := make([]string, 0, len(row))
			for key := range row {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			t.Fatalf("the interface binds %s.%s, and a %s row has: %s", listName, match[2], listName, strings.Join(keys, ", "))
		}
	}
}

func TestTheShipmentSurvivesTheRoundTripTheInterfaceMakes(t *testing.T) {
	// The interface reads the shipment the tool sent, changes a field or two
	// and sends the whole thing back. The tool refuses unknown fields, so
	// anything it sends must be something it will take back.
	sent, err := json.Marshal(exportdocs.Sample(exportdocs.MarketIN).Normalise())
	if err != nil {
		t.Fatalf("encoding: %v", err)
	}

	decoder := json.NewDecoder(strings.NewReader(string(sent)))
	decoder.DisallowUnknownFields()

	var back exportdocs.Shipment
	if err := decoder.Decode(&back); err != nil {
		t.Fatalf("the tool will not take back what it sent: %v", err)
	}

	before := exportdocs.Sample(exportdocs.MarketIN).Normalise()
	if back.References.InvoiceNo != before.References.InvoiceNo {
		t.Fatalf("the invoice number came back as %q", back.References.InvoiceNo)
	}
	if back.Parties.Exporter.GSTIN != before.Parties.Exporter.GSTIN {
		t.Fatalf("the GSTIN came back as %q", back.Parties.Exporter.GSTIN)
	}
	if back.Parties.Exporter.Bank.SWIFT != before.Parties.Exporter.Bank.SWIFT {
		t.Fatalf("the bank came back as %q", back.Parties.Exporter.Bank.SWIFT)
	}
	if back.Lines[0].UnitPrice != before.Lines[0].UnitPrice {
		t.Fatalf("a four-place unit price came back as %s", back.Lines[0].UnitPrice)
	}
	if back.Packages[0].Length != before.Packages[0].Length {
		t.Fatalf("a dimension came back as %s", back.Packages[0].Length)
	}

	// And the set built from the round trip is the same set.
	if exportdocs.Build(back).Blocked {
		t.Fatal("the round-tripped shipment no longer ties out")
	}
}

func TestTheInterfaceReadsFiguresTheToolSendsAsTypedText(t *testing.T) {
	// Figures go back as the text that was typed, because the tool is the only
	// thing here that knows how many decimal places a currency has. These are
	// the forms an exporter actually types.
	cases := []struct {
		name  string
		typed string
		want  exportdocs.Money
	}{
		{"plain", "3.45", 34500},
		{"grouped", "1,234.56", 12345600},
		{"grouped in lakhs", "12,34,567.89", 12345678900},
		{"with a symbol", "$1,850.00", 18500000},
		{"four places", "0.1275", 1275},
		{"empty", "", 0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := `{"terms":{"currency":"USD"},"charges":{"freight":"` + c.typed + `"}}`
			var into exportdocs.Shipment
			decoder := json.NewDecoder(strings.NewReader(body))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&into); err != nil {
				t.Fatalf("the tool would not read %q: %v", c.typed, err)
			}
			if into.Charges.Freight != c.want {
				t.Fatalf("%q read as %s, want %s", c.typed, into.Charges.Freight, c.want)
			}
		})
	}
}

func TestTheInterfaceAndTheDocumentsUseTheSameDocumentNames(t *testing.T) {
	// The printable page has a picker, and the kinds in it have to be the kinds
	// the tool produces.
	raw, err := os.ReadFile("web/assets/print.js")
	if err != nil {
		t.Fatalf("reading the printable page: %v", err)
	}

	pattern := regexp.MustCompile(`kind:\s*"(\w+)"`)
	matches := pattern.FindAllStringSubmatch(string(raw), -1)
	if len(matches) != 7 {
		t.Fatalf("the picker offers %d documents; the set has 7", len(matches))
	}

	set := exportdocs.Build(exportdocs.Sample(exportdocs.MarketIN))
	produced := map[string]bool{}
	for _, kind := range set.Kinds() {
		produced[string(kind)] = true
	}

	for _, match := range matches {
		if !produced[match[1]] {
			t.Fatalf("the picker offers %q, which the tool does not produce", match[1])
		}
		delete(produced, match[1])
	}
	if len(produced) > 0 {
		for kind := range produced {
			t.Errorf("the tool produces %q and the picker does not offer it", kind)
		}
		t.FailNow()
	}
}

// elementPattern finds the elements the interface looks up by name: $("id").
var elementPattern = regexp.MustCompile(`\$\("([a-zA-Z0-9-]+)"\)`)

// assetPattern finds the files a page loads.
var assetPattern = regexp.MustCompile(`(?:href|src)="(assets/[^"]+)"`)

func TestEveryElementTheInterfaceLooksUpIsOnItsPage(t *testing.T) {
	// The interface finds its own parts by name. A name changed on one side and
	// not the other leaves a panel that silently never fills in.
	cases := []struct {
		script string
		page   string
	}{
		{"web/assets/app.js", "web/index.html"},
		{"web/assets/print.js", "web/print.html"},
	}

	for _, c := range cases {
		t.Run(c.script, func(t *testing.T) {
			script, err := os.ReadFile(c.script)
			if err != nil {
				t.Fatalf("reading %s: %v", c.script, err)
			}
			page, err := os.ReadFile(c.page)
			if err != nil {
				t.Fatalf("reading %s: %v", c.page, err)
			}

			matches := elementPattern.FindAllStringSubmatch(string(script), -1)
			if len(matches) < 8 {
				t.Fatalf("only %d element lookups found; the pattern has probably stopped matching", len(matches))
			}

			var missing []string
			seen := map[string]bool{}
			for _, match := range matches {
				id := match[1]
				if seen[id] {
					continue
				}
				seen[id] = true
				// A name the interface creates for itself is not on the page.
				if strings.HasPrefix(id, "section-") || strings.HasPrefix(id, "f-") {
					continue
				}
				if !strings.Contains(string(page), `id="`+id+`"`) {
					missing = append(missing, id)
				}
			}
			sort.Strings(missing)
			if len(missing) > 0 {
				t.Fatalf("%s looks up %d element(s) that are not on %s:\n  %s",
					c.script, len(missing), c.page, strings.Join(missing, "\n  "))
			}
		})
	}
}

func TestEveryAssetThePagesLoadIsInTheBinary(t *testing.T) {
	for _, page := range []string{"web/index.html", "web/print.html", "docs/index.html"} {
		t.Run(page, func(t *testing.T) {
			raw, err := os.ReadFile(page)
			if err != nil {
				t.Fatalf("reading %s: %v", page, err)
			}
			matches := assetPattern.FindAllStringSubmatch(string(raw), -1)
			if len(matches) < 4 {
				t.Fatalf("%s loads only %d files of its own", page, len(matches))
			}
			dir := strings.SplitN(page, "/", 2)[0]
			for _, match := range matches {
				if _, err := os.Stat(dir + "/" + match[1]); err != nil {
					t.Fatalf("%s loads %s, which is not there: %v", page, match[1], err)
				}
			}
		})
	}
}

func TestTheServedPagesKeepTheirProtections(t *testing.T) {
	// Byte-exact, because a content-security policy that has quietly lost a
	// directive protects nothing and looks as though it does.
	const base = "default-src 'self'; base-uri 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; font-src 'self'; form-action 'self'"

	cases := []struct {
		page string
		// The interface pages fetch from the tool on the same machine, so they
		// need that one addition and nothing else.
		connect bool
	}{
		{"web/index.html", true},
		{"web/print.html", true},
		{"docs/index.html", false},
	}

	for _, c := range cases {
		t.Run(c.page, func(t *testing.T) {
			raw, err := os.ReadFile(c.page)
			if err != nil {
				t.Fatalf("reading %s: %v", c.page, err)
			}
			page := string(raw)

			want := base
			if c.connect {
				want += "; connect-src 'self'"
			}
			if !strings.Contains(page, `content="`+want+`"`) {
				t.Fatalf("%s does not carry the policy byte for byte", c.page)
			}

			for _, forbidden := range []string{"<style", `style="`, "onclick=", "oninput=", "onchange=", "onsubmit=", "onload="} {
				if strings.Contains(strings.ToLower(page), forbidden) {
					t.Fatalf("%s contains %q, which the policy forbids", c.page, forbidden)
				}
			}
			if !strings.Contains(page, `<script src="assets/theme-init.js"></script>`) {
				t.Fatalf("%s does not load the theme before it paints", c.page)
			}
			if !strings.HasSuffix(titleOf(page), " \u00b7 Open MSME") {
				t.Fatalf("%s is titled %q", c.page, titleOf(page))
			}
		})
	}
}

// titleOf pulls a page's title out.
func titleOf(page string) string {
	match := regexp.MustCompile(`<title>([^<]*)</title>`).FindStringSubmatch(page)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}
