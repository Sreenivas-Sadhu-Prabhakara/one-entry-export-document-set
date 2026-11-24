package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/one-entry-export-document-set/internal/exportdocs"
)

// openTestStore opens a store in a directory of its own.
func openTestStore(t *testing.T) *store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shipment.json")
	st, err := openStore(path)
	if err != nil {
		t.Fatalf("openStore: %v", err)
	}
	return st
}

func TestOpenStoreWithNoFileYet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "shipment.json")
	st, err := openStore(path)
	if err != nil {
		t.Fatalf("openStore: %v", err)
	}
	if len(st.shipment().Lines) != 0 {
		t.Fatal("a new store should hold an empty shipment")
	}
	// Nothing is written until something is saved.
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening a store should not create the file")
	}
}

func TestPutShipmentSavesAndReloads(t *testing.T) {
	st := openTestStore(t)

	if _, err := st.putShipment(exportdocs.Sample(exportdocs.MarketIN)); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	again, err := openStore(st.path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}

	before, after := st.shipment(), again.shipment()
	if before.References.InvoiceNo != after.References.InvoiceNo {
		t.Fatalf("the invoice number came back as %q", after.References.InvoiceNo)
	}
	if len(after.Lines) != len(before.Lines) || len(after.Packages) != len(before.Packages) {
		t.Fatalf("the shipment came back with %d lines and %d package groups", len(after.Lines), len(after.Packages))
	}
	if after.Lines[0].UnitPrice != before.Lines[0].UnitPrice {
		t.Fatalf("a four-place unit price came back as %s", after.Lines[0].UnitPrice)
	}
	if after.Packages[0].NetEach != before.Packages[0].NetEach {
		t.Fatalf("a weight came back as %s", after.Packages[0].NetEach)
	}
	if after.Terms.ShipmentDate != before.Terms.ShipmentDate {
		t.Fatalf("a date came back as %s", after.Terms.ShipmentDate)
	}

	// The set built from the reloaded shipment still ties out, which is the
	// only test of the round trip that matters.
	if set := exportdocs.Build(after); set.Blocked {
		t.Fatalf("the reloaded shipment no longer ties out: %s", set.Problem)
	}
}

func TestSaveIsAtomicAndPrivate(t *testing.T) {
	st := openTestStore(t)
	if _, err := st.putShipment(exportdocs.Sample(exportdocs.MarketIN)); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	info, err := os.Stat(st.path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("the shipment file is mode %o, want 600: it holds a buyer's prices", mode)
	}

	// No temporary file is left behind.
	entries, err := os.ReadDir(filepath.Dir(st.path))
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, entry := range entries {
		if entry.Name() != filepath.Base(st.path) {
			t.Fatalf("%s was left behind beside the shipment file", entry.Name())
		}
	}
}

func TestOpenStoreRefusesWhatItCannotRead(t *testing.T) {
	cases := []struct {
		name    string
		content string
		err     bool
	}{
		{"an empty file is an empty shipment", "", false},
		{"whitespace is an empty shipment", "   \n", false},
		{"a shipment", `{"version":1,"shipment":{}}`, false},
		{"not JSON at all", "this is not JSON", true},
		{"a newer format", `{"version":99,"shipment":{}}`, true},
		{"a figure that is not a figure", `{"version":1,"shipment":{"lines":[{"qty":"twelve"}]}}`, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "shipment.json")
			if err := os.WriteFile(path, []byte(c.content), 0o600); err != nil {
				t.Fatalf("writing: %v", err)
			}
			_, err := openStore(path)
			if c.err && err == nil {
				t.Fatal("this file should not have been accepted")
			}
			if !c.err && err != nil {
				t.Fatalf("openStore: %v", err)
			}
		})
	}
}

func TestArchiveRestoreAndForget(t *testing.T) {
	st := openTestStore(t)

	if _, err := st.archive(); err == nil {
		t.Fatal("there is nothing to keep yet")
	}

	first := exportdocs.Sample(exportdocs.MarketIN)
	if _, err := st.putShipment(first); err != nil {
		t.Fatalf("putShipment: %v", err)
	}
	saved, err := st.archive()
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	if saved.Reference != first.References.InvoiceNo {
		t.Fatalf("kept under %q, want %q", saved.Reference, first.References.InvoiceNo)
	}
	if saved.Consignee != first.Parties.Consignee.Name {
		t.Fatalf("kept against %q", saved.Consignee)
	}

	// A second shipment, then back to the first.
	second := exportdocs.Sample(exportdocs.MarketPH)
	if _, err := st.putShipment(second); err != nil {
		t.Fatalf("putShipment: %v", err)
	}
	if _, err := st.archive(); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if got := len(st.snapshot().Archive); got != 2 {
		t.Fatalf("%d shipments kept, want 2", got)
	}

	restored, err := st.restore(first.References.InvoiceNo)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if restored.References.InvoiceNo != first.References.InvoiceNo {
		t.Fatalf("restored %q", restored.References.InvoiceNo)
	}
	if st.shipment().Parties.Consignee.Name != first.Parties.Consignee.Name {
		t.Fatal("the restored shipment is not the one being worked on")
	}

	// Keeping the same reference twice replaces rather than piles up.
	if _, err := st.archive(); err != nil {
		t.Fatalf("archive: %v", err)
	}
	if got := len(st.snapshot().Archive); got != 2 {
		t.Fatalf("%d shipments kept after re-keeping one, want 2", got)
	}

	if err := st.forget(first.References.InvoiceNo); err != nil {
		t.Fatalf("forget: %v", err)
	}
	if got := len(st.snapshot().Archive); got != 1 {
		t.Fatalf("%d shipments kept after forgetting one", got)
	}
	if err := st.forget("not a reference"); err == nil {
		t.Fatal("forgetting something that was never kept should be refused")
	}
	if _, err := st.restore("not a reference"); err == nil {
		t.Fatal("restoring something that was never kept should be refused")
	}
}

func TestArchiveIsCappedAndNewestFirst(t *testing.T) {
	st := openTestStore(t)
	base := exportdocs.Sample(exportdocs.MarketIN)

	for i := 0; i < maxArchive+5; i++ {
		s := base
		s.References.InvoiceNo = "INV-" + itoa(i)
		if _, err := st.putShipment(s); err != nil {
			t.Fatalf("putShipment: %v", err)
		}
		if _, err := st.archive(); err != nil {
			t.Fatalf("archive: %v", err)
		}
	}

	kept := st.snapshot().Archive
	if len(kept) != maxArchive {
		t.Fatalf("%d shipments kept, want the cap of %d", len(kept), maxArchive)
	}
	if kept[0].Reference != "INV-"+itoa(maxArchive+4) {
		t.Fatalf("the newest kept shipment is %q", kept[0].Reference)
	}
}

func TestClearKeepsWhatIsTheSameEveryTime(t *testing.T) {
	st := openTestStore(t)
	first := exportdocs.Sample(exportdocs.MarketIN)
	if _, err := st.putShipment(first); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	next, err := st.clear()
	if err != nil {
		t.Fatalf("clear: %v", err)
	}

	cases := []struct {
		name string
		got  string
		want string
	}{
		{"the exporter is kept", next.Parties.Exporter.Name, first.Parties.Exporter.Name},
		{"the exporter's GSTIN is kept", next.Parties.Exporter.GSTIN, first.Parties.Exporter.GSTIN},
		{"the forwarder is kept", next.Parties.Forwarder.Name, first.Parties.Forwarder.Name},
		{"the country of origin is kept", next.Terms.CountryOfOrigin, first.Terms.CountryOfOrigin},
		{"the port of loading is kept", next.Terms.PortOfLoading, first.Terms.PortOfLoading},
		{"the origin marking is kept", next.Marks.OriginMark, first.Marks.OriginMark},
		{"the currency is kept", next.Terms.Currency, first.Terms.Currency},
		{"the consignee is not", next.Parties.Consignee.Name, ""},
		{"the invoice number is not", next.References.InvoiceNo, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.got != c.want {
				t.Fatalf("got %q, want %q", c.got, c.want)
			}
		})
	}

	if len(next.Lines) != 0 || len(next.Packages) != 0 {
		t.Fatal("the goods and the packing should not carry over to the next shipment")
	}
	if next.References.InvoiceDate.IsZero() {
		t.Fatal("a new shipment should be dated today")
	}
	if next.Tax.Treatment != first.Tax.Treatment {
		t.Fatal("the tax treatment is the same shipment to shipment and should be kept")
	}
}

func TestLoadSample(t *testing.T) {
	st := openTestStore(t)
	for _, market := range []exportdocs.Market{exportdocs.MarketIN, exportdocs.MarketPH} {
		loaded, err := st.loadSample(market)
		if err != nil {
			t.Fatalf("loadSample(%s): %v", market, err)
		}
		if len(loaded.Lines) == 0 {
			t.Fatalf("the %s sample has no goods on it", market)
		}
		if set := exportdocs.Build(st.shipment()); set.Blocked {
			t.Fatalf("the %s sample does not tie out: %s", market, set.Problem)
		}
	}
}

func TestShipmentReference(t *testing.T) {
	today := exportdocs.Today().String()
	cases := []struct {
		name string
		s    exportdocs.Shipment
		want string
	}{
		{
			name: "the invoice number",
			s:    exportdocs.Shipment{References: exportdocs.References{InvoiceNo: "INV-1", ExportRef: "JOB-1"}},
			want: "INV-1",
		},
		{
			name: "the exporter's own reference",
			s:    exportdocs.Shipment{References: exportdocs.References{ExportRef: "JOB-1"}},
			want: "JOB-1",
		},
		{
			name: "the proforma number",
			s:    exportdocs.Shipment{References: exportdocs.References{ProformaNo: "PI-1"}},
			want: "PI-1",
		},
		{
			name: "the invoice date",
			s:    exportdocs.Shipment{References: exportdocs.References{InvoiceDate: exportdocs.NewDate(2026, 11, 16)}},
			want: "2026-11-16",
		},
		{
			name: "today, when there is nothing else",
			s:    exportdocs.Shipment{},
			want: today,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := shipmentReference(c.s); got != c.want {
				t.Fatalf("shipmentReference = %q, want %q", got, c.want)
			}
		})
	}
}

func TestTheFileIsReadableJSON(t *testing.T) {
	// The file is the exporter's record and has to be readable without this
	// tool: a person opening it in a text editor should be able to see what
	// their invoice said.
	st := openTestStore(t)
	if _, err := st.putShipment(exportdocs.Sample(exportdocs.MarketIN)); err != nil {
		t.Fatalf("putShipment: %v", err)
	}

	raw, err := os.ReadFile(st.path)
	if err != nil {
		t.Fatalf("reading: %v", err)
	}
	var into map[string]any
	if err := json.Unmarshal(raw, &into); err != nil {
		t.Fatalf("the file is not readable JSON: %v", err)
	}
	if into["version"] == nil || into["shipment"] == nil {
		t.Fatalf("the file has keys %v", keysOf(into))
	}
	if len(raw) < 2000 {
		t.Fatalf("the file is only %d bytes; it should be written out legibly", len(raw))
	}
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// itoa renders a whole number, for building test references.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

func TestAnEmptyShipmentAnswersWithEmptyListsNotNothing(t *testing.T) {
	// The interface reads these lists straight off the answer. A list that
	// comes back as nothing at all rather than as an empty list is something it
	// has to guess about, and a guess is how a field ends up silently dropped.
	st := openTestStore(t)

	raw, err := json.Marshal(st.snapshot())
	if err != nil {
		t.Fatalf("encoding: %v", err)
	}

	var into map[string]any
	if err := json.Unmarshal(raw, &into); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	shipment, _ := into["shipment"].(map[string]any)

	for _, key := range []string{"lines", "packages", "declarations"} {
		value, present := shipment[key]
		if !present {
			t.Fatalf("the shipment has no %q at all", key)
		}
		if value == nil {
			t.Fatalf("%q came back as nothing rather than as an empty list", key)
		}
		if list, ok := value.([]any); !ok || len(list) != 0 {
			t.Fatalf("%q came back as %v", key, value)
		}
	}
	if into["archive"] == nil {
		t.Fatal("the kept shipments came back as nothing rather than as an empty list")
	}

	// And after a shipment has been in and been cleared away again.
	if _, err := st.putShipment(exportdocs.Sample(exportdocs.MarketIN)); err != nil {
		t.Fatalf("putShipment: %v", err)
	}
	if _, err := st.clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	raw, _ = json.Marshal(st.snapshot())
	if err := json.Unmarshal(raw, &into); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	shipment, _ = into["shipment"].(map[string]any)
	if shipment["lines"] == nil || shipment["packages"] == nil {
		t.Fatal("a cleared shipment answers with nothing instead of with empty lists")
	}
}
