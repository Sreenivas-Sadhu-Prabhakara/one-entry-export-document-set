/* The interface to the tool running on this machine.

   One rule governs this file: it does no arithmetic. Every figure shown here —
   a line's value, a group's weights, the packed quantity against the invoiced
   one, the totals, the amount in words — comes back from the tool itself. A
   page that worked any of them out for itself would be the second copy of the
   shipment that this whole tool exists to do away with, and the two copies
   would differ the first time a rounding rule was written slightly differently
   on each side.

   So: the form reads and writes one record, the record is sent to the tool, and
   everything the tool sends back is drawn as text. Nothing is computed here.

   Everything is built as text nodes, so a description of goods cannot be read
   as markup, and nothing is sent anywhere but to this machine. */
(function () {
  "use strict";

  var state = null;    // everything the tool sent last
  var shipment = null; // the record being edited
  var saveTimer = null;
  var saving = false;
  var pending = false;

  /* ---------- small DOM helpers ---------- */

  function $(id) { return document.getElementById(id); }

  function el(tag, cls, text) {
    var node = document.createElement(tag);
    if (cls) { node.className = cls; }
    if (text !== undefined && text !== null && text !== "") {
      node.appendChild(document.createTextNode(String(text)));
    }
    return node;
  }

  function clear(node) { while (node && node.firstChild) { node.removeChild(node.firstChild); } }

  function setText(node, s) { if (node) { node.textContent = s === undefined || s === null ? "" : String(s); } }

  /* ---------- reading and writing one field of the record ---------- */

  function get(path) {
    var parts = path.split(".");
    var at = shipment;
    for (var i = 0; i < parts.length; i++) {
      if (at === null || at === undefined) { return undefined; }
      at = at[parts[i]];
    }
    return at;
  }

  function put(path, value) {
    var parts = path.split(".");
    var at = shipment;
    for (var i = 0; i < parts.length - 1; i++) {
      if (at[parts[i]] === null || at[parts[i]] === undefined) { at[parts[i]] = {}; }
      at = at[parts[i]];
    }
    at[parts[parts.length - 1]] = value;
  }

  /* ---------- the fields, as data ---------- */

  function inIndia() { return get("parties.exporter.market") === "IN"; }
  function inPhilippines() { return get("parties.exporter.market") === "PH"; }

  function sections() {
    return [
      {
        id: "exporter",
        title: "Exporter",
        blurb: "The shipper on every document in the set. Entered once and kept when you start the next shipment.",
        rows: [
          [{ p: "parties.exporter.market", l: "Registered in", t: "select", opts: "markets", hint: "decides which registrations and which invoice endorsement apply" }],
          [{ p: "parties.exporter.name", l: "Legal name", hint: "as registered" }],
          [{ p: "parties.exporter.address", l: "Address", t: "area", hint: "one line per line" }],
          [{ p: "parties.exporter.country", l: "Country" }, { p: "parties.exporter.countryCode", l: "Country code", hint: "two letters, ISO 3166-1" }],
          [{ p: "parties.exporter.iec", l: "Importer-Exporter Code", hint: "the exporter's PAN", when: inIndia },
           { p: "parties.exporter.gstin", l: "GSTIN", hint: "checked against its own check digit", when: inIndia }],
          [{ p: "parties.exporter.lutNumber", l: "Letter of undertaking", hint: "reference of the LUT in force", when: inIndia },
           { p: "parties.exporter.adCode", l: "AD code", hint: "authorised dealer code of your bank branch", when: inIndia }],
          [{ p: "parties.exporter.tin", l: "Taxpayer Identification Number", hint: "nine digits and a branch code", when: inPhilippines }],
          [{ p: "parties.exporter.contact", l: "Contact" }, { p: "parties.exporter.phone", l: "Telephone" }, { p: "parties.exporter.email", l: "Email" }]
        ],
        extra: [
          {
            heading: "Where the proceeds are to be remitted",
            rows: [
              [{ p: "parties.exporter.bank.name", l: "Bank" }, { p: "parties.exporter.bank.account", l: "Account" }],
              [{ p: "parties.exporter.bank.branch", l: "Branch", t: "area" }],
              [{ p: "parties.exporter.bank.swift", l: "SWIFT" }, { p: "parties.exporter.bank.ifsc", l: "IFSC", when: inIndia },
               { p: "parties.exporter.bank.adCode", l: "AD code", when: inIndia }]
            ]
          }
        ]
      },

      {
        id: "parties",
        title: "Buyer, consignee and notify party",
        blurb: "The invoice is made out to whoever owes the money. The packing list and the transport document go to whoever receives the goods. Leave the buyer blank when they are the same party, and the documents will say so.",
        rows: [
          [{ p: "parties.consignee.name", l: "Consignee", hint: "the party the goods are shipped to" }],
          [{ p: "parties.consignee.address", l: "Address", t: "area" }],
          [{ p: "parties.consignee.country", l: "Country" }, { p: "parties.consignee.countryCode", l: "Country code" }],
          [{ p: "parties.consignee.referenceLabel", l: "Their reference is a", hint: "EORI, importer's code, VAT number" },
           { p: "parties.consignee.reference", l: "Reference" }],
          [{ p: "parties.buyer.name", l: "Buyer, if not the consignee", hint: "leave blank when the buyer is the consignee" }],
          [{ p: "parties.buyer.address", l: "Buyer's address", t: "area" }],
          [{ p: "parties.buyer.country", l: "Buyer's country" }, { p: "parties.buyer.countryCode", l: "Country code" }],
          [{ p: "parties.notify.name", l: "Notify party", hint: "left blank, the carrier notifies the consignee" }],
          [{ p: "parties.notify.address", l: "Notify address", t: "area" }],
          [{ p: "parties.notify.country", l: "Notify country" }, { p: "parties.notify.phone", l: "Notify telephone" }],
          [{ p: "parties.forwarder.name", l: "Freight forwarder", hint: "who the forwarding instructions are addressed to" }],
          [{ p: "parties.forwarder.address", l: "Forwarder's address", t: "area" }],
          [{ p: "parties.forwarder.contact", l: "Forwarder's contact" }, { p: "parties.forwarder.phone", l: "Forwarder's telephone" }]
        ]
      },

      {
        id: "sale",
        title: "The sale",
        blurb: "The delivery term is three letters and a place: “CIF Hamburg”, not “CIF”. It decides what the invoice total includes, who insures the goods, and whether the transport document says freight prepaid or freight collect.",
        rows: [
          [{ p: "terms.incoterm", l: "Delivery term", t: "select", opts: "incoterms" },
           { p: "terms.namedPlace", l: "Named port or place", hint: "the place that completes the term" }],
          [{ p: "terms.currency", l: "Invoice currency", t: "select", opts: "currencies", hint: "sets the decimal places and the amount in words" },
           { p: "terms.mode", l: "Mode of transport", t: "select", opts: "modes" }],
          [{ p: "terms.paymentTerms", l: "Payment terms", hint: "in your own words, as the invoice will carry them" }],
          [{ p: "terms.tenorDays", l: "Credit period, days", t: "int" },
           { p: "terms.tenorMonths", l: "or months", t: "int" },
           { p: "terms.tenorFrom", l: "counted from", t: "select", opts: "tenorFrom" }],
          [{ p: "terms.countryOfOrigin", l: "Country of origin of the goods", hint: "where they were produced" },
           { p: "terms.countryOfFinalDestination", l: "Country of final destination" }],
          [{ p: "terms.portOfLoading", l: "Port or airport of loading" }, { p: "terms.portOfDischarge", l: "Port or airport of discharge" }],
          [{ p: "terms.placeOfReceipt", l: "Place of receipt" }, { p: "terms.placeOfDelivery", l: "Place of delivery" },
           { p: "terms.preCarriageBy", l: "Pre-carriage by" }],
          [{ p: "terms.vesselFlight", l: "Vessel or flight" }, { p: "terms.voyageNo", l: "Voyage no." },
           { p: "terms.containers", l: "Container no(s)." }],
          [{ p: "terms.shipmentDate", l: "Date of shipment", t: "date" },
           { p: "terms.partialShipment", l: "Partial shipment" }, { p: "terms.transhipment", l: "Transhipment" }],
          [{ p: "terms.volumetricDivisor", l: "Volumetric divisor, cm\u00b3 per kg", t: "int", hint: "leave blank for the standard 6,000; a courier may quote on 5,000" }]
        ]
      },

      {
        id: "references",
        title: "References and dates",
        blurb: "Every document in the set refers to these, and so will the transport document, the customs declaration and the bank's record of the proceeds.",
        rows: [
          [{ p: "references.invoiceNo", l: "Invoice no." }, { p: "references.invoiceDate", l: "Invoice date", t: "date" }],
          [{ p: "references.proformaNo", l: "Proforma invoice no." }, { p: "references.proformaDate", l: "Proforma date", t: "date" },
           { p: "references.proformaValidUntil", l: "Offer valid until", t: "date" }],
          [{ p: "references.purchaseOrderNo", l: "Buyer's order no." }, { p: "references.purchaseOrderDate", l: "Order date", t: "date" }],
          [{ p: "references.exportRef", l: "Your own reference" }, { p: "references.bookingRef", l: "Booking reference" }]
        ]
      },

      {
        id: "tax",
        title: "Tax treatment",
        blurb: "This decides the endorsement the commercial invoice carries. A proforma invoice is an offer and carries none.",
        rows: [
          [{ p: "tax.treatment", l: "Treatment", t: "select", opts: "treatments" }],
          [{ p: "tax.ratePct", l: "Rate of integrated tax, per cent", t: "pct", hint: "from the rate notification for the tariff heading — this tool ships no default" }]
        ],
        after: renderEndorsement
      },

      {
        id: "goods",
        title: "Goods",
        blurb: "One line per description of goods at one price. The quantity here is the quantity the packing below has to come to.",
        render: renderLines
      },

      {
        id: "packing",
        title: "Packing",
        blurb: "So many packages of so much each, at a weight and a size each. A part package at the end of a run is its own group, which is how it has to appear on the packing list too.",
        render: renderPackages
      },

      {
        id: "money",
        title: "Charges, discount and insurance",
        blurb: "A charge marked as already inside the unit prices is stated on the invoice and not added to it.",
        rows: [
          [{ p: "charges.freight", l: "Freight", t: "amount" }],
          [{ p: "charges.freightInPrice", l: "Freight is already inside the unit prices", t: "check" }],
          [{ p: "charges.packing", l: "Packing and crating", t: "amount" },
           { p: "charges.inland", l: "Inland haulage and handling", t: "amount" },
           { p: "charges.documentation", l: "Documentation", t: "amount" }],
          [{ p: "charges.otherLabel", l: "Other charge, described" }, { p: "charges.other", l: "Other charge", t: "amount" }],
          [{ p: "charges.discountLabel", l: "Discount, described" }, { p: "charges.discount", l: "Discount", t: "amount", hint: "taken off the total" }],
          [{ p: "insurance.premium", l: "Insurance premium", t: "amount" },
           { p: "insurance.value", l: "Sum insured", t: "amount", hint: "CIF and CIP call for 110% of the invoice value" }],
          [{ p: "insurance.premiumInPrice", l: "The premium is already inside the unit prices", t: "check" }],
          [{ p: "insurance.policy", l: "Policy or certificate no." }, { p: "insurance.insurer", l: "Insurer" }],
          [{ p: "insurance.cover", l: "Cover taken out", hint: "the clauses the certificate will state" }]
        ]
      },

      {
        id: "credit",
        title: "Letter of credit",
        blurb: "Leave this empty for a shipment on advance payment or open account. Filled in, the invoice is read against the credit: its currency, its amount and its dates.",
        rows: [
          [{ p: "credit.number", l: "Credit no." }, { p: "credit.date", l: "Credit date", t: "date" }],
          [{ p: "credit.issuingBank", l: "Issuing bank", t: "area" }, { p: "credit.advisingBank", l: "Advising bank", t: "area" }],
          [{ p: "credit.currency", l: "Credit currency", t: "select", opts: "currencies" },
           { p: "credit.amount", l: "Credit amount", t: "amount" },
           { p: "credit.tolerancePct", l: "Tolerance, per cent", t: "pct" }],
          [{ p: "credit.latestShipment", l: "Latest shipment", t: "date" }, { p: "credit.expiry", l: "Expiry", t: "date" }],
          [{ p: "credit.presentationDays", l: "Presentation period, days", t: "int", hint: "left at nothing, the 21 days the uniform customs and practice allows" },
           { p: "credit.placeOfExpiry", l: "Place of expiry" }]
        ]
      },

      {
        id: "marks",
        title: "Shipping marks",
        blurb: "What is stencilled on the outside of the packages. Left blank, a mark is built from the consignee, the order number and the port of discharge, and the package numbers are added to it group by group.",
        rows: [
          [{ p: "marks.block", l: "Main mark", t: "area", hint: "one line per line; leave blank to have one built" }],
          [{ p: "marks.originMark", l: "Country-of-origin marking", hint: "MADE IN …" },
           { p: "marks.startNumber", l: "First package number", t: "int" }]
        ]
      },

      {
        id: "declarations",
        title: "Declarations on the invoice",
        blurb: "The lines you sign at the foot of the commercial invoice. These are your words, carried through as typed. The wording below is a common form and not a prescribed one — check what your buyer, your bank and the importing country ask for.",
        render: renderDeclarations
      },

      {
        id: "archive",
        title: "Kept shipments",
        blurb: "An exporter ships the same goods to the same buyer over and over. Keep a copy, bring it back next time, and change what changed — which is safe because the copy goes through the same checks.",
        render: renderArchive
      }
    ];
  }

  /* ---------- building a field ---------- */

  function optionsFor(name) {
    var ref = state.reference;
    var out = [];
    var i;

    if (name === "markets") {
      for (i = 0; i < ref.markets.length; i++) {
        out.push({ v: ref.markets[i].value, t: ref.markets[i].name });
      }
      return out;
    }
    if (name === "modes") {
      for (i = 0; i < ref.modes.length; i++) {
        out.push({ v: ref.modes[i].value, t: ref.modes[i].name });
      }
      return out;
    }
    if (name === "currencies") {
      out.push({ v: "", t: "— choose a currency —" });
      for (i = 0; i < ref.currencies.length; i++) {
        out.push({ v: ref.currencies[i].code, t: ref.currencies[i].code + " — " + ref.currencies[i].name });
      }
      return out;
    }
    if (name === "incoterms") {
      out.push({ v: "", t: "— choose a rule —" });
      for (i = 0; i < ref.incoterms.length; i++) {
        var rule = ref.incoterms[i];
        out.push({ v: rule.code, t: rule.code + " — " + rule.name + (rule.seaOnly ? " (sea only)" : "") });
      }
      return out;
    }
    if (name === "treatments") {
      for (i = 0; i < ref.treatments.length; i++) {
        out.push({ v: ref.treatments[i].value, t: ref.treatments[i].name });
      }
      return out;
    }
    if (name === "tenorFrom") {
      return [{ v: "shipment", t: "the date of shipment" }, { v: "invoice", t: "the invoice date" }];
    }
    if (name === "lines") {
      for (i = 0; i < shipment.lines.length; i++) {
        out.push({ v: shipment.lines[i].ref, t: shipment.lines[i].ref });
      }
      return out;
    }
    if (name === "kinds") {
      for (i = 0; i < ref.packageKinds.length; i++) {
        out.push({ v: ref.packageKinds[i], t: ref.packageKinds[i] });
      }
      return out;
    }
    if (name === "units") {
      for (i = 0; i < ref.units.length; i++) {
        out.push({ v: ref.units[i], t: ref.units[i] });
      }
      return out;
    }
    return out;
  }

  // valueToInput renders what the tool sent into something an input can show.
  function valueToInput(raw, type) {
    if (raw === null || raw === undefined) { return ""; }
    if (type === "check") { return raw ? "on" : ""; }
    if (type === "int") { return raw === 0 ? "" : String(raw); }
    if (type === "amount" || type === "qty" || type === "weight" || type === "dim" || type === "pct") {
      return raw === 0 ? "" : String(raw);
    }
    return String(raw);
  }

  // inputToValue turns what was typed into what the tool reads. Figures go over
  // as the text that was typed, because the tool reads "12,000" and "$1,234.56"
  // and is the only thing here that knows how many places a currency has.
  // Counts go over as whole numbers, because they are counts.
  function inputToValue(text, type) {
    if (type === "check") { return !!text; }
    if (type === "int") {
      var n = parseInt(String(text).replace(/[^0-9-]/g, ""), 10);
      return isNaN(n) ? 0 : n;
    }
    return String(text);
  }

  function buildField(spec) {
    var wrap = el("div", "field");
    var id = "f-" + spec.p.replace(/[^a-zA-Z0-9]/g, "-");
    var type = spec.t || "text";

    if (type === "check") {
      var label = el("label", "check");
      var box = document.createElement("input");
      box.type = "checkbox";
      box.id = id;
      box.checked = !!get(spec.p);
      box.addEventListener("change", function () {
        put(spec.p, box.checked);
        queueSave();
      });
      label.appendChild(box);
      label.appendChild(document.createTextNode(" " + spec.l));
      return label;
    }

    var caption = el("label", null, spec.l);
    caption.setAttribute("for", id);
    if (spec.hint) {
      caption.appendChild(document.createTextNode(" "));
      caption.appendChild(el("span", "hint", spec.hint));
    }
    wrap.appendChild(caption);

    var control;
    if (type === "select") {
      control = document.createElement("select");
      var options = optionsFor(spec.opts);
      var current = String(get(spec.p) === undefined || get(spec.p) === null ? "" : get(spec.p));
      var seen = false;
      for (var i = 0; i < options.length; i++) {
        var option = el("option", null, options[i].t);
        option.value = options[i].v;
        if (options[i].v === current) { option.selected = true; seen = true; }
        control.appendChild(option);
      }
      if (!seen && current !== "") {
        var stray = el("option", null, current + " (not one of the above)");
        stray.value = current;
        stray.selected = true;
        control.appendChild(stray);
      }
      control.addEventListener("change", function () {
        put(spec.p, control.value);
        if (spec.p === "parties.exporter.market") { queueSave(); renderForm(); return; }
        queueSave();
      });
    } else if (type === "area") {
      control = document.createElement("textarea");
      control.rows = 3;
      control.value = valueToInput(get(spec.p), type);
      control.addEventListener("input", function () {
        put(spec.p, inputToValue(control.value, type));
        queueSave();
      });
    } else {
      control = document.createElement("input");
      control.type = type === "date" ? "date" : "text";
      if (type === "int" || type === "amount" || type === "qty" || type === "weight" || type === "dim" || type === "pct") {
        control.inputMode = "decimal";
      }
      control.value = valueToInput(get(spec.p), type);
      control.addEventListener("input", function () {
        put(spec.p, inputToValue(control.value, type));
        queueSave();
      });
    }

    control.id = id;
    var holder = el("div", "inp");
    holder.appendChild(control);
    wrap.appendChild(holder);
    return wrap;
  }

  function buildRows(rows, into) {
    for (var i = 0; i < rows.length; i++) {
      var specs = [];
      for (var j = 0; j < rows[i].length; j++) {
        var spec = rows[i][j];
        if (spec.when && !spec.when()) { continue; }
        specs.push(spec);
      }
      if (specs.length === 0) { continue; }

      var holder = specs.length === 1 ? into : el("div", "row" + specs.length);
      for (var k = 0; k < specs.length; k++) {
        holder.appendChild(buildField(specs[k]));
      }
      if (holder !== into) { into.appendChild(holder); }
    }
  }

  /* ---------- the tables that have rows of their own ---------- */

  function lineValue(ref) {
    var lines = (state.set && state.set.totals && state.set.totals.lines) || [];
    for (var i = 0; i < lines.length; i++) {
      if (String(lines[i].ref) === String(ref)) { return lines[i]; }
    }
    return null;
  }

  function groupTally(ref) {
    var groups = (state.set && state.set.tally && state.set.tally.groups) || [];
    for (var i = 0; i < groups.length; i++) {
      if (String(groups[i].ref) === String(ref)) { return groups[i]; }
    }
    return null;
  }

  // cellInput builds an input inside a table cell, bound to one field of one row.
  function cellInput(list, index, key, type, cls, opts) {
    var cell = el("td", cls || null);
    var control;

    if (type === "select") {
      control = document.createElement("select");
      var options = optionsFor(opts);
      var current = String(list[index][key] === undefined || list[index][key] === null ? "" : list[index][key]);
      var seen = false;
      for (var i = 0; i < options.length; i++) {
        var option = el("option", null, options[i].t);
        option.value = options[i].v;
        if (options[i].v === current) { option.selected = true; seen = true; }
        control.appendChild(option);
      }
      if (!seen) {
        var stray = el("option", null, current === "" ? "—" : current);
        stray.value = current;
        stray.selected = true;
        control.insertBefore(stray, control.firstChild);
      }
      control.addEventListener("change", function () {
        list[index][key] = control.value;
        queueSave();
      });
    } else {
      control = document.createElement("input");
      control.type = "text";
      if (type !== "text") { control.inputMode = "decimal"; control.className = "num"; }
      control.value = valueToInput(list[index][key], type);
      control.addEventListener("input", function () {
        list[index][key] = inputToValue(control.value, type);
        queueSave();
      });
    }

    cell.appendChild(control);
    return cell;
  }

  function derivedCell(text, mood) {
    var cell = el("td", "derived" + (mood ? " " + mood : ""), text);
    return cell;
  }

  function renderLines(into) {
    var totals = (state.set && state.set.totals) || {};
    var currency = totals.currency || "";

    var scroll = el("div", "table-scroll");
    var table = el("table", "rows");

    var head = el("thead");
    var headRow = el("tr");
    var columns = ["Line", "Description of goods", "Tariff code", "Origin", "Unit", "Quantity", "Unit price", "Amount " + currency, ""];
    for (var i = 0; i < columns.length; i++) {
      headRow.appendChild(el("th", i >= 5 && i <= 7 ? "num" : null, columns[i]));
    }
    head.appendChild(headRow);
    table.appendChild(head);

    for (var r = 0; r < shipment.lines.length; r++) {
      table.appendChild(lineRow(r));
    }

    if (shipment.lines.length > 0) {
      var foot = el("tfoot");
      var footRow = el("tr");
      var label = el("td", "label", "Total value of goods");
      label.colSpan = 7;
      footRow.appendChild(label);
      footRow.appendChild(el("td", null, totals.goodsShown || ""));
      footRow.appendChild(el("td"));
      foot.appendChild(footRow);
      table.appendChild(foot);
    }

    scroll.appendChild(table);
    into.appendChild(scroll);

    if (shipment.lines.length === 0) {
      into.appendChild(el("p", "empty", "No goods yet. Add a line."));
    }

    var row = el("div", "btnrow");
    var add = el("button", "btn ghost", "Add a line");
    add.type = "button";
    add.addEventListener("click", function () {
      shipment.lines.push({
        ref: String(shipment.lines.length + 1), description: "", hsCode: "", origin: "",
        unit: "PCS", qty: 0, unitPrice: 0, note: ""
      });
      queueSave();
      renderForm();
    });
    row.appendChild(add);
    into.appendChild(row);
  }

  function lineRow(index) {
    var line = shipment.lines[index];
    var tr = el("tr");

    tr.appendChild(cellInput(shipment.lines, index, "ref", "text", "w-ref"));
    tr.appendChild(cellInput(shipment.lines, index, "description", "text", "w-desc"));
    tr.appendChild(cellInput(shipment.lines, index, "hsCode", "text", "w-code"));
    tr.appendChild(cellInput(shipment.lines, index, "origin", "text", "w-small"));
    tr.appendChild(cellInput(shipment.lines, index, "unit", "select", "w-small", "units"));
    tr.appendChild(cellInput(shipment.lines, index, "qty", "qty", "w-small"));
    tr.appendChild(cellInput(shipment.lines, index, "unitPrice", "amount", "w-small"));

    var value = lineValue(line.ref);
    tr.appendChild(derivedCell(value ? value.shown : "—"));

    var actions = el("td");
    var remove = el("button", "rowbtn danger", "Remove");
    remove.type = "button";
    remove.addEventListener("click", function () {
      shipment.lines.splice(index, 1);
      queueSave();
      renderForm();
    });
    actions.appendChild(remove);
    tr.appendChild(actions);

    var note = el("tr");
    var noteCell = el("td");
    noteCell.colSpan = 9;
    var noteField = el("div", "field");
    var noteInput = document.createElement("input");
    noteInput.type = "text";
    noteInput.value = line.note || "";
    noteInput.placeholder = "Line " + line.ref + " note — style number, colours, “free of charge, value for customs purposes only”";
    noteInput.addEventListener("input", function () {
      shipment.lines[index].note = noteInput.value;
      queueSave();
    });
    noteField.appendChild(noteInput);
    noteCell.appendChild(noteField);
    note.appendChild(noteCell);

    var group = document.createDocumentFragment();
    group.appendChild(tr);
    group.appendChild(note);
    var holder = el("tbody");
    holder.appendChild(group);
    // Returning a tbody per line keeps the row and its note together, which is
    // what a browser does with a rowspan without any of the arithmetic.
    return holder;
  }

  function renderPackages(into) {
    var tally = (state.set && state.set.tally) || {};

    var scroll = el("div", "table-scroll");
    var table = el("table", "rows");

    var head = el("thead");
    var headRow = el("tr");
    var columns = ["Group", "Line", "Kind", "Packages", "Per package", "Net kg each", "Gross kg each",
      "L cm", "W cm", "H cm", "Packed", "Numbered", ""];
    for (var i = 0; i < columns.length; i++) {
      headRow.appendChild(el("th", i >= 3 && i <= 10 ? "num" : null, columns[i]));
    }
    head.appendChild(headRow);
    table.appendChild(head);

    for (var r = 0; r < shipment.packages.length; r++) {
      table.appendChild(packageRow(r));
    }

    if (shipment.packages.length > 0) {
      var foot = el("tfoot");
      var footRow = el("tr");
      var label = el("td", "label", "Whole shipment");
      label.colSpan = 3;
      footRow.appendChild(label);
      footRow.appendChild(el("td", null, tally.packages === undefined ? "" : String(tally.packages)));
      footRow.appendChild(el("td"));
      footRow.appendChild(el("td", null, tally.net === undefined ? "" : String(tally.net)));
      footRow.appendChild(el("td", null, tally.gross === undefined ? "" : String(tally.gross)));
      var cube = el("td", null, tally.measured ? String(tally.cube) + " CBM" : "measurement incomplete");
      cube.colSpan = 3;
      footRow.appendChild(cube);
      footRow.appendChild(el("td"));
      footRow.appendChild(el("td", null, tally.packages ? tally.firstNo + "-" + tally.lastNo : ""));
      footRow.appendChild(el("td"));
      foot.appendChild(footRow);
      table.appendChild(foot);
    }

    scroll.appendChild(table);
    into.appendChild(scroll);

    if (shipment.packages.length === 0) {
      into.appendChild(el("p", "empty", "Nothing packed yet. Add a group of packages."));
    }

    into.appendChild(packedAgainstInvoiced());

    var row = el("div", "btnrow");
    var add = el("button", "btn ghost", "Add a group of packages");
    add.type = "button";
    add.addEventListener("click", function () {
      var firstLine = shipment.lines.length > 0 ? shipment.lines[0].ref : "";
      shipment.packages.push({
        ref: "P" + (shipment.packages.length + 1), lineRef: firstLine, kind: "CARTON",
        count: 0, qtyEach: 0, netEach: 0, grossEach: 0, length: 0, width: 0, height: 0, note: ""
      });
      queueSave();
      renderForm();
    });
    row.appendChild(add);
    into.appendChild(row);
  }

  function packageRow(index) {
    var group = shipment.packages[index];
    var holder = el("tbody");
    var tr = el("tr");

    tr.appendChild(cellInput(shipment.packages, index, "ref", "text", "w-ref"));
    tr.appendChild(cellInput(shipment.packages, index, "lineRef", "select", "w-ref", "lines"));
    tr.appendChild(cellInput(shipment.packages, index, "kind", "select", "w-kind", "kinds"));
    tr.appendChild(cellInput(shipment.packages, index, "count", "int", "w-small"));
    tr.appendChild(cellInput(shipment.packages, index, "qtyEach", "qty", "w-small"));
    tr.appendChild(cellInput(shipment.packages, index, "netEach", "weight", "w-small"));
    tr.appendChild(cellInput(shipment.packages, index, "grossEach", "weight", "w-small"));
    tr.appendChild(cellInput(shipment.packages, index, "length", "dim", "w-small"));
    tr.appendChild(cellInput(shipment.packages, index, "width", "dim", "w-small"));
    tr.appendChild(cellInput(shipment.packages, index, "height", "dim", "w-small"));

    var tallied = groupTally(group.ref);
    tr.appendChild(derivedCell(tallied ? String(tallied.qtyTotal) : "—"));
    tr.appendChild(derivedCell(tallied && tallied.count ? tallied.firstNo + "-" + tallied.lastNo : "—"));

    var actions = el("td");
    var remove = el("button", "rowbtn danger", "Remove");
    remove.type = "button";
    remove.addEventListener("click", function () {
      shipment.packages.splice(index, 1);
      queueSave();
      renderForm();
    });
    actions.appendChild(remove);
    tr.appendChild(actions);
    holder.appendChild(tr);

    var note = el("tr");
    var noteCell = el("td");
    noteCell.colSpan = 13;
    var noteInput = document.createElement("input");
    noteInput.type = "text";
    noteInput.value = group.note || "";
    noteInput.placeholder = "Group " + group.ref + " note — how it is packed, what the liner is";
    noteInput.addEventListener("input", function () {
      shipment.packages[index].note = noteInput.value;
      queueSave();
    });
    noteCell.appendChild(noteInput);
    note.appendChild(noteCell);
    holder.appendChild(note);

    return holder;
  }

  // packedAgainstInvoiced is the figure this tool exists for, shown while the
  // packing is being typed in rather than after the documents are printed.
  function packedAgainstInvoiced() {
    var rows = (state.set && state.set.tally && state.set.tally.lines) || [];
    var card = el("div", "table-scroll");
    var table = el("table", "rows");

    var head = el("thead");
    var headRow = el("tr");
    var columns = ["Line", "Invoiced", "Packed", "Packages", "Net kg", "Gross kg", "Ties"];
    for (var i = 0; i < columns.length; i++) {
      headRow.appendChild(el("th", i >= 1 ? "num" : null, columns[i]));
    }
    head.appendChild(headRow);
    table.appendChild(head);

    var body = el("tbody");
    for (var r = 0; r < rows.length; r++) {
      var row = rows[r];
      var ties = String(row.invoiced) === String(row.packed);
      var tr = el("tr", ties ? null : "bad");
      tr.appendChild(el("td", null, row.ref));
      tr.appendChild(derivedCell(row.invoiced + " " + (row.unit || "")));
      tr.appendChild(derivedCell(row.packed + " " + (row.unit || ""), ties ? "good" : "bad"));
      tr.appendChild(derivedCell(row.kinds || "—"));
      tr.appendChild(derivedCell(String(row.net)));
      tr.appendChild(derivedCell(String(row.gross)));
      tr.appendChild(derivedCell(ties ? "yes" : "NO", ties ? "good" : "bad"));
      body.appendChild(tr);
    }
    table.appendChild(body);
    card.appendChild(table);

    if (rows.length === 0) { return el("p", "empty", "Add a line and some packing, and this shows whether the two agree."); }
    return card;
  }

  function renderDeclarations(into) {
    var area = document.createElement("textarea");
    area.rows = 4;
    area.value = (shipment.declarations || []).join("\n");
    area.addEventListener("input", function () {
      shipment.declarations = area.value.split("\n");
      queueSave();
    });

    var field = el("div", "field");
    var caption = el("label", null, "One declaration per line");
    field.appendChild(caption);
    field.appendChild(area);
    into.appendChild(field);

    var row = el("div", "btnrow");
    var add = el("button", "btn ghost", "Use the common wording");
    add.type = "button";
    add.addEventListener("click", function () {
      var lines = (shipment.declarations || []).slice();
      lines.push(state.conventions.defaultDeclaration);
      shipment.declarations = lines;
      queueSave();
      renderForm();
    });
    row.appendChild(add);
    into.appendChild(row);
  }

  function renderArchive(into) {
    var row = el("div", "btnrow");
    var save = el("button", "btn ghost", "Keep a copy of this shipment");
    save.type = "button";
    save.addEventListener("click", function () {
      send("POST", "/api/archive", null, function (body) {
        if (body && body.state) { adopt(body.state); renderAll(); }
      });
    });
    row.appendChild(save);
    into.appendChild(row);

    var kept = state.archive || [];
    if (kept.length === 0) {
      into.appendChild(el("p", "empty", "Nothing kept yet."));
      return;
    }

    var list = el("ul", "kept");
    for (var i = 0; i < kept.length; i++) {
      list.appendChild(keptRow(kept[i]));
    }
    into.appendChild(list);
  }

  function keptRow(saved) {
    var item = el("li");
    item.appendChild(el("span", "ref", saved.reference));
    item.appendChild(el("span", "who", saved.consignee || ""));
    item.appendChild(el("span", "who", "kept " + saved.savedOn));
    item.appendChild(el("span", "sp"));

    var restore = el("button", "rowbtn", "Bring back");
    restore.type = "button";
    restore.addEventListener("click", function () {
      send("POST", "/api/archive/restore?reference=" + encodeURIComponent(saved.reference), null, function (body) {
        if (body) { adopt(body); renderAll(); }
      });
    });
    item.appendChild(restore);

    var forget = el("button", "rowbtn danger", "Forget");
    forget.type = "button";
    forget.addEventListener("click", function () {
      send("DELETE", "/api/archive?reference=" + encodeURIComponent(saved.reference), null, function (body) {
        if (body) { adopt(body); renderAll(); }
      });
    });
    item.appendChild(forget);

    return item;
  }

  function renderEndorsement(into) {
    var treatments = state.reference.treatments || [];
    var current = shipment.tax ? shipment.tax.treatment : "";
    var words = "";
    for (var i = 0; i < treatments.length; i++) {
      if (treatments[i].value === current) { words = treatments[i].endorsement; }
    }
    var box = el("p", "endorsement");
    if (words) {
      box.appendChild(document.createTextNode("The commercial invoice will carry: " + words));
    } else {
      box.appendChild(document.createTextNode("The commercial invoice will carry no export endorsement."));
    }
    into.appendChild(box);
  }

  /* ---------- rendering the whole form ---------- */

  function renderForm() {
    var into = $("form");
    clear(into);

    var specs = sections();
    for (var i = 0; i < specs.length; i++) {
      var spec = specs[i];
      var card = el("section", "card");
      card.id = "section-" + spec.id;

      var heading = el("h2", null, spec.title);
      card.appendChild(heading);
      if (spec.blurb) { card.appendChild(el("p", "blurb", spec.blurb)); }

      if (spec.render) {
        spec.render(card);
      } else {
        buildRows(spec.rows, card);
        if (spec.extra) {
          for (var e = 0; e < spec.extra.length; e++) {
            card.appendChild(el("h2", "spaced", spec.extra[e].heading));
            buildRows(spec.extra[e].rows, card);
          }
        }
      }
      if (spec.after) { spec.after(card); }

      into.appendChild(card);
    }
  }

  /* ---------- rendering the verdict ---------- */

  function renderSide() {
    var set = state.set || {};
    var box = $("verdict-card").querySelector(".result-primary");
    var blocked = !!set.blocked;
    var tie = set.tieOut || [];
    var blockers = 0, checks = 0, notes = 0;
    var findings = set.findings || [];
    var i;

    for (i = 0; i < findings.length; i++) {
      if (findings[i].severity === "blocker") { blockers++; }
      else if (findings[i].severity === "check") { checks++; }
      else { notes++; }
    }

    box.className = "result-primary" + (blocked ? " bad" : (tie.length > 0 ? " good" : ""));

    if (blocked) {
      setText($("verdict"), "Not produced");
      setText($("verdict-sub"), blockers === 1
        ? "One thing stops this set. The documents a buyer or a bank would read are not produced until it is put right."
        : blockers + " things stop this set. The documents a buyer or a bank would read are not produced until they are put right.");
    } else if (tie.length === 0) {
      setText($("verdict"), "—");
      setText($("verdict-sub"), "Enter the shipment and this says whether the documents agree.");
    } else {
      setText($("verdict"), "The set ties out");
      setText($("verdict-sub"), tie.length + " figures appear on more than one document, and every one of them agrees. " +
        (checks > 0 ? checks + " things still want an eye over them." : "Nothing outstanding."));
    }

    var body = $("tie-body");
    clear(body);
    for (i = 0; i < tie.length; i++) {
      body.appendChild(tieRow(tie[i]));
    }
    if (tie.length === 0) {
      var none = el("tr");
      var cell = el("td", null, "Nothing to compare yet.");
      cell.colSpan = 3;
      none.appendChild(cell);
      body.appendChild(none);
    }

    var list = $("findings");
    clear(list);
    for (i = 0; i < findings.length; i++) {
      list.appendChild(findingRow(findings[i]));
    }
    if (findings.length === 0) {
      list.appendChild(el("li", "note", "Nothing to look at."));
    }

    renderGenerated();
    setText($("where"), "This shipment is kept in " + (state.dataFile || "") + " on this machine. Nothing is sent anywhere.");
  }

  function tieRow(line) {
    var tr = el("tr", line.agrees ? null : "bad");
    tr.appendChild(el("td", null, line.figure));

    var stated = el("td", "num");
    if (line.agrees) {
      stated.appendChild(el("span", "stated", line.shown));
      stated.appendChild(el("span", "on", (line.values || []).length + " documents"));
    } else {
      for (var i = 0; i < (line.values || []).length; i++) {
        stated.appendChild(el("span", "stated", line.values[i].shown));
        stated.appendChild(el("span", "on", line.values[i].document));
      }
    }
    tr.appendChild(stated);

    tr.appendChild(el("td", "num " + (line.agrees ? "agree" : "disagree"), line.agrees ? "yes" : "NO"));
    return tr;
  }

  function findingRow(finding) {
    var item = el("li", finding.severity);
    item.appendChild(el("span", "what", finding.severity === "blocker" ? "Stops the set · " + finding.where
      : (finding.severity === "check" ? "Check · " + finding.where : "Note · " + finding.where)));
    item.appendChild(document.createTextNode(finding.what));
    if (finding.clash) {
      var clash = finding.clash;
      var line = clash.figure + ": " + clash.leftDoc + " says " + clash.left + ", " + clash.rightDoc + " says " + clash.right;
      if (clash.difference) { line += " (a difference of " + clash.difference + ")"; }
      item.appendChild(el("span", "clash", line));
    }
    if (finding.fix) { item.appendChild(el("span", "fix", finding.fix)); }
    return item;
  }

  function renderGenerated() {
    var into = $("generated");
    clear(into);

    var made = el("p", "blurb", "Produced from the shipment you enter:");
    into.appendChild(made);
    var list = el("ul", "docs");
    var generated = state.generated || [];
    for (var i = 0; i < generated.length; i++) {
      var item = el("li");
      item.appendChild(el("b", null, generated[i].name + " — "));
      item.appendChild(el("span", null, generated[i].why));
      list.appendChild(item);
    }
    into.appendChild(list);

    var notMade = el("p", "blurb", "Not produced here, and still needed for the file:");
    into.appendChild(notMade);
    var other = el("ul", "docs");
    var missing = (state.set && state.set.notGenerated) || [];
    for (var j = 0; j < missing.length; j++) {
      var row = el("li");
      row.appendChild(el("b", null, missing[j].name + " — "));
      row.appendChild(el("span", null, missing[j].why + (missing[j].who ? " Issued by " + missing[j].who + "." : "")));
      other.appendChild(row);
    }
    into.appendChild(other);
  }

  function renderAll() {
    renderForm();
    renderSide();
  }

  /* ---------- talking to the tool ---------- */

  function send(method, path, body, then) {
    var options = { method: method, headers: { "Content-Type": "application/json" } };
    if (body !== null && body !== undefined) { options.body = JSON.stringify(body); }

    return fetch(path, options).then(function (res) {
      return res.json().then(function (parsed) { return { ok: res.ok, status: res.status, body: parsed }; });
    }).then(function (result) {
      if (!result.ok && result.body && result.body.error) {
        setText($("saving"), result.body.error);
        return;
      }
      if (then) { then(result.body); }
    }).catch(function () {
      setText($("saving"), "the tool on this machine did not answer");
    });
  }

  function adopt(payload) {
    state = payload;
    shipment = payload.shipment;
    if (!shipment.lines) { shipment.lines = []; }
    if (!shipment.packages) { shipment.packages = []; }
    if (!shipment.declarations) { shipment.declarations = []; }
  }

  function queueSave() {
    setText($("saving"), "…");
    if (saveTimer) { window.clearTimeout(saveTimer); }
    saveTimer = window.setTimeout(save, 400);
  }

  function save() {
    if (saving) { pending = true; return; }
    saving = true;

    var sending = shipment;
    send("PUT", "/api/shipment", sending, function (payload) {
      saving = false;
      if (!payload || !payload.shipment) { return; }

      // What came back is the record as the tool holds it, normalised. The form
      // keeps what is being typed; only the derived figures are taken from the
      // answer, which is why the side is redrawn and the form is not.
      state = payload;
      setText($("saving"), "saved");
      renderSide();
      refreshDerived();

      if (pending) { pending = false; queueSave(); }
    });
  }

  // refreshDerived redraws the figures inside the two tables without rebuilding
  // their inputs, so a figure updates while a field still has the cursor in it.
  function refreshDerived() {
    var goods = $("section-goods");
    var packing = $("section-packing");
    if (goods) {
      var keepGoods = document.activeElement;
      redrawSection("goods", renderLines);
      restoreFocus(keepGoods);
    }
    if (packing) {
      var keepPacking = document.activeElement;
      redrawSection("packing", renderPackages);
      restoreFocus(keepPacking);
    }
  }

  function redrawSection(id, render) {
    var card = $("section-" + id);
    if (!card) { return; }
    var kept = [];
    for (var i = 0; i < card.childNodes.length; i++) {
      var node = card.childNodes[i];
      if (node.nodeName === "H2" || (node.className && String(node.className).indexOf("blurb") === 0)) {
        kept.push(node);
      }
    }
    clear(card);
    for (var k = 0; k < kept.length; k++) { card.appendChild(kept[k]); }
    render(card);
  }

  // restoreFocus puts the cursor back where it was after a table is redrawn,
  // matched on the row and the column rather than on the node, which is gone.
  function restoreFocus(previous) {
    if (!previous || !previous.closest) { return; }
    var cell = previous.closest("td");
    var row = previous.closest("tr");
    if (!cell || !row || !row.parentNode) { return; }

    var cellIndex = Array.prototype.indexOf.call(row.children, cell);
    var table = row.closest("table");
    if (!table) { return; }

    var rows = table.querySelectorAll("tr");
    for (var i = 0; i < rows.length; i++) {
      if (rows[i] === row) {
        var target = rows[i].children[cellIndex];
        var control = target && target.querySelector("input, select, textarea");
        if (control) { control.focus(); }
        return;
      }
    }
  }

  /* ---------- the buttons at the top ---------- */

  function wireToolbar() {
    $("open-set").addEventListener("click", function () { window.location.href = "print.html"; });

    $("load-in").addEventListener("click", function () {
      send("POST", "/api/shipment/sample?market=IN", null, function (payload) { adopt(payload); renderAll(); });
    });
    $("load-ph").addEventListener("click", function () {
      send("POST", "/api/shipment/sample?market=PH", null, function (payload) { adopt(payload); renderAll(); });
    });
    $("start-new").addEventListener("click", function () {
      send("POST", "/api/shipment/clear", null, function (payload) { adopt(payload); renderAll(); });
    });

    var themer = document.querySelector("[data-themer]");
    if (themer) {
      paintThemer(themer);
      themer.addEventListener("click", function () {
        var next = currentTheme() === "dark" ? "light" : "dark";
        document.documentElement.setAttribute("data-theme", next);
        try { localStorage.setItem("omsme-theme", next); } catch (e) { /* a private window */ }
        paintThemer(themer);
      });
    }
  }

  function currentTheme() {
    var set = document.documentElement.getAttribute("data-theme");
    if (set) { return set; }
    return (window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches) ? "dark" : "light";
  }

  function paintThemer(button) {
    var dark = currentTheme() === "dark";
    button.textContent = dark ? "☀ Light" : "☾ Dark";
    button.setAttribute("aria-label", dark ? "Switch to light theme" : "Switch to dark theme");
  }

  /* ---------- start ---------- */

  function start() {
    var note = $("no-script");
    if (note) { note.parentNode.removeChild(note); }

    wireToolbar();
    send("GET", "/api/state", null, function (payload) {
      adopt(payload);
      renderAll();
      setText($("saving"), "");
    });
  }

  start();
})();
