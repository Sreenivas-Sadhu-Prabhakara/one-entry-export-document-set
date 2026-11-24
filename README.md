# Export document set from one entry of the shipment

A free, offline, single-binary tool for small exporters in **India** and the **Philippines**.

Enter the shipment once — the parties, the delivery term, the currency, the goods and the
packing — and it derives the proforma invoice, the commercial invoice, the packing list, the
weight and measurement list, the shipping marks and the forwarding instructions from that one
record. Before it hands the set over it works out every figure that appears on more than one
document a second time, by a different route, and compares them. **A set whose documents
disagree is not produced.** The disagreement is named instead.

Explainer site: <https://sreenivas-sadhu-prabhakara.github.io/one-entry-export-document-set/>

## What it does

The commonest reason a set of export documents is sent back is not a missing stamp. It is that
the invoice says a hundred and twenty cartons and the packing list says a hundred and eighteen:
the same shipment, typed into three documents on three different afternoons.

Deriving every document from one record stops most of that by construction. It does not stop
all of it, because a mistake in the deriving would put the same wrong figure on all six
documents, consistently. So the arithmetic is done twice, by two different routes, and the
answers are compared:

- **Each document records what it printed.** As it is built, every document notes the figures on
  it that also appear elsewhere in the set — the number of packages, the net and gross weights,
  the cubic measurement, the currency, the sum of the line values, the invoice total, the highest
  package number, and the quantity of every line.
- **The shipment is then added up again, separately** — a plain walk over the lines and the
  packages, using none of the machinery the documents were built with. That second derivation
  takes part in the comparison as though it were another document.
- **Every figure is compared against every other statement of it**, as a whole number on its own
  scale rather than as printed text, so two documents that print a figure to a different number
  of places still agree.
- **A disagreement stops the set.** Not a warning: the documents a buyer, a bank or a customs
  broker would read are not produced at all. What comes out instead is the figure in dispute, the
  two documents, what each one says, and the difference between them.

The tie-out sheet is produced either way, because it is the sheet that names the problem.

Alongside that, the shipment is checked against itself first. The checks that stop a set are the
ones that would make a document wrong rather than merely incomplete: a line invoiced and not
packed, packages against a line that is not on the invoice, a gross weight below its net, a
sea-only delivery term on an air shipment, a CIF sale with nothing insured, an invoice drawn over
its letter of credit or in another currency, a GSTIN that fails its own check digit. The rest are
listed as things to look at.

## Who it's for

The exporter who makes their own documents: a small manufacturer or merchant exporter in India
or the Philippines, typing the same order into a Word invoice, an Excel packing list and a
forwarder's booking form. It assumes a shipment with a buyer, goods at a price, and packing you
can weigh and measure. It needs no accounting system and no internet connection.

## The named regulations

Most of an export document set has no prescribed form: a commercial invoice and a packing list
are commercial documents whose content is set by the buyer, the bank and the importing country's
customs. What *is* prescribed, and what this tool applies, is narrower.

**India**

- **Rule 46 of the CGST Rules, 2017** — the particulars of a tax invoice, and the proviso
  requiring an export invoice to be endorsed **"SUPPLY MEANT FOR EXPORT ON PAYMENT OF INTEGRATED
  TAX"** or **"SUPPLY MEANT FOR EXPORT UNDER BOND OR LETTER OF UNDERTAKING WITHOUT PAYMENT OF
  INTEGRATED TAX"**, as the case may be. Printed in the rule's own words, on the commercial
  invoice and not on the proforma. The rule's full form also covers a supply to an SEZ unit or
  developer for authorised operations; use that form of words if that is your case.
- The rate of integrated tax on an export made on payment of it depends on the goods, so
  **no default rate is shipped**: the set is refused until you enter one.
- **Importer-Exporter Code** — the exporter's ten-character PAN. **GSTIN** — fifteen characters
  carrying their own check digit, which is computed and compared; the PAN inside the GSTIN is
  also checked against the IEC, since both are tied to the same PAN.
- **ITC(HS)** — eight digits, which is what a shipping bill is filed at.

**The Philippines**

- **National Internal Revenue Code, s.113** — an export sale of goods is a zero-rated sale, and
  the term **"ZERO-RATED SALE"** must be written or printed prominently on the invoice. A sales
  invoice also carries the seller's registered name, address and TIN.
- **AHTN** — eight digits.

**Both markets**

- **Harmonized System (WCO)** — goods are identified internationally at six digits; national
  tariffs add digits beyond that.
- **Incoterms 2020 (ICC)** — eleven rules. FAS, FOB, CFR and CIF are for sea and inland waterway
  carriage only and are refused on an air or road shipment, with the rule to use instead. The
  named port or place that completes a rule is required. Which rules put the main carriage on the
  seller decides whether freight belongs in the invoice value and whether the transport document
  says freight prepaid or freight collect. CIF obliges minimum cover and CIP all-risks cover — a
  difference the 2020 edition introduced — for at least **110%** of the contract value. The tool
  names the rules and applies these consequences; it does not reproduce them.
- **UCP 600 art. 14(c)** — documents must be presented not later than **21 calendar days** after
  shipment where the credit states no period, and not after the credit expires.
- **ISO 4217** for the currency's decimal places and units; **ISO 3166-1 alpha-2** for the shape
  of a country code.

## Install and run

One binary, standard library only, no external dependencies at all.

```sh
git clone https://github.com/sreenivas-sadhu-prabhakara/one-entry-export-document-set.git
cd one-entry-export-document-set
go build -o export-documents .
./export-documents

# or, without building first
go run .
```

Then open <http://127.0.0.1:8080>.

```sh
./export-documents -addr 127.0.0.1:9000 -data /path/to/shipment.json
```

Load one of the two worked shipments to see the whole set before typing anything of your own: a
knitwear consignment from Tiruppur to Hamburg on CIF terms against a letter of credit, and rattan
furniture from Cebu to California on FOB terms where the buyer and the consignee are different
parties.

## Where the data is stored

One JSON file beside the binary — `./export-documents-data.json` unless `-data` says otherwise.
It is written atomically (a temporary file in the same directory, flushed, then renamed over the
old one), private to your user, and readable in any text editor: it is your record, not a
database. It holds the shipment you are working on and up to a hundred kept copies, so the next
shipment to the same buyer starts from the last one.

Nothing leaves the machine. The tool binds to `127.0.0.1`, makes no outbound network call of any
kind, and has no telemetry, no analytics and no fonts or scripts from anywhere else.

## Which documents it produces, and which it does not

**Produced here, in full, from the shipment you enter:** proforma invoice · commercial invoice ·
packing list · weight and measurement list · shipping marks and numbers · forwarding instructions
· cross-document tie-out sheet. None of these has a prescribed form.

**Not produced here** — most are somebody else's document to issue, and the rest are on forms this
tool will not invent:

| Document | Why not |
| --- | --- |
| Certificate of origin, preferential or non-preferential | On a prescribed form, issued by a chamber of commerce or other designated authority; the form differs by agreement and destination |
| Bill of lading, sea waybill, air waybill | The contract of carriage, issued by the carrier on its own form; a bill of lading is also a document of title |
| Shipping bill / export declaration | Filed electronically with the customs system |
| Insurance policy or certificate | Issued by the insurer against the cover actually taken out |
| Inspection, phytosanitary, fumigation, health, analysis certificates | Issued by an authority or laboratory after an inspection or test |
| Dangerous-goods declaration | A prescribed form under the rules for the mode, signed by a trained and certified person |
| Beneficiary's certificate, and anything an LC dictates the wording of | The credit states the words; wording of this tool's invention would be a discrepancy |
| Bill of exchange or draft | Its form depends on the drawee, the bank and local law |

The tool lists both sets on screen, from the same place the code reads them, so the list cannot
drift out of date.

## Scope and accuracy

This tool prepares documents and checks them against each other. It is **not advice, not a filing
and not connected to any portal, customs system or bank.** It cannot tell you whether a figure is
*right*: a quantity entered wrong once will be on every document in the set, consistently.

- Check every quantity against what was actually packed, and every tariff code against the tariff.
- **Check the whole set against your buyer's and your bank's stated requirements.** They, not this
  tool, decide what the documents have to say.
- Where a statutory figure is involved, confirm the current position with the authority or your own
  adviser. The explainer site states what this build assumes; rules change.
- The conventions the tool uses are stated where they are used and are settings rather than law:
  the air volumetric divisor of 6,000 cm³/kg (overridable per shipment, for a courier that quotes
  on 5,000), chargeable weight rounded up to the next half kilogramme, a sea freight ton of one
  cubic metre or 1,000 kg, insurance at 110%, and a presentation period of 21 days (overridable
  by the credit's own).
- It computes no duty, no drawback, no refund and no freight rate, and decides nothing about
  classification, valuation or origin.

## Layout

```
main.go                 flags, the embedded interface, the local server
api.go                  the JSON interface the page talks to
store.go                the shipment file: atomic writes, kept copies
contract_test.go        holds the interface and the shipment to the same field names
internal/exportdocs/    the rules, as pure functions with table-driven tests
  num.go                exact money, quantity, weight, volume and percentage arithmetic
  currency.go           ISO 4217 minor units, rounding, grouping
  words.go              the amount in words, correct for the currency
  date.go               calendar months that clamp to month ends, and days
  codes.go              tariff codes, the GSTIN check digit, IEC, TIN, country codes
  incoterms.go          the eleven rules and what each one obliges
  party.go              the party set, and which documents show which parties
  shipment.go           the one record every document is derived from
  tally.go              the packing added up: packages, weights, cube, freight basis
  totals.go             the money: line values rounded once, charges, tax, total
  validate.go           every rule the shipment is checked against
  document.go           a document as data, and the figures it asserts
  render_invoice.go     the proforma and commercial invoices
  render_packing.go     the packing list, weight list and marking sheet
  render_instructions.go the forwarding instructions and the tie-out sheet
  crosscheck.go         the second derivation, and the comparison that refuses a set
  build.go              the whole set, and what is produced or withheld
  csv.go                the lines, the packing, the tie-out and the checks as files
  sample.go             two worked shipments
web/                    the interface and the printable documents, embedded in the binary
docs/                   the explainer site
```

Run the tests with `go test ./...`.

MIT licensed.
