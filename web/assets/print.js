/* The documents, laid out for printing.

   It asks the tool on this machine for one document of the set and draws it.
   Every figure on it was worked out and formatted by the tool: this file knows
   nothing about currencies, rounding or weights, and does no arithmetic of any
   kind. That is deliberate. A page that formatted an amount for itself would be
   a second opinion about what the invoice says.

   Everything is built as text nodes, so a description of goods cannot be read
   as markup, and nothing is sent anywhere: the exporter prints this and sends
   it themselves. */
(function () {
  "use strict";

  // The set, in the order an exporter uses it: the offer, then the invoice, then
  // what travels with the goods, then the instructions, then the exporter's own
  // proof that the figures agree.
  var DOCUMENTS = [
    { kind: "proforma", name: "Proforma invoice" },
    { kind: "invoice", name: "Commercial invoice" },
    { kind: "packing", name: "Packing list" },
    { kind: "weights", name: "Weight and measurement list" },
    { kind: "marks", name: "Shipping marks" },
    { kind: "instructions", name: "Forwarding instructions" },
    { kind: "tieout", name: "Tie-out (your file copy)" }
  ];

  var current = "invoice";
  var available = {};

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

  function show(node, on) {
    if (!node) { return; }
    if (on) { node.removeAttribute("hidden"); } else { node.setAttribute("hidden", ""); }
  }

  /* ---------- the picker ---------- */

  function renderPicker() {
    var into = $("p-picker");
    clear(into);

    for (var i = 0; i < DOCUMENTS.length; i++) {
      (function (entry) {
        var button = el("button", null, entry.name);
        button.type = "button";
        button.setAttribute("aria-pressed", entry.kind === current ? "true" : "false");
        if (available[entry.kind] === false) {
          button.disabled = true;
          button.title = "Not produced: the documents in this set do not agree with each other yet.";
        }
        button.addEventListener("click", function () {
          current = entry.kind;
          load();
        });
        into.appendChild(button);
      })(DOCUMENTS[i]);
    }
  }

  /* ---------- the document ---------- */

  function alignClass(align) {
    if (align === "right") { return "right"; }
    if (align === "centre" || align === "center") { return "centre"; }
    return "";
  }

  function renderParties(doc) {
    var into = $("p-parties");
    clear(into);

    var blocks = doc.parties || [];
    for (var i = 0; i < blocks.length; i++) {
      var block = blocks[i];
      var box = el("div", "party");
      box.appendChild(el("div", "label", block.label));
      var lines = block.lines || [];
      for (var j = 0; j < lines.length; j++) {
        box.appendChild(el("div", "line", lines[j]));
      }
      if (lines.length === 0) { box.appendChild(el("div", "line", "—")); }
      if (block.note) { box.appendChild(el("div", "note", block.note)); }
      into.appendChild(box);
    }
  }

  function renderMeta(doc) {
    var body = $("p-meta");
    clear(body);

    var fields = doc.meta || [];
    for (var i = 0; i < fields.length; i++) {
      var field = fields[i];
      var tr = el("tr");
      tr.appendChild(el("td", "k", field.label));

      var value = el("td", "v" + (field.strong ? " strong" : ""));
      value.appendChild(document.createTextNode(field.value));
      if (field.note) {
        value.appendChild(document.createTextNode(" "));
        value.appendChild(el("span", "n", field.note));
      }
      tr.appendChild(value);
      body.appendChild(tr);
    }
  }

  function renderCell(cell, column, tag) {
    var node = document.createElement(tag || "td");
    var classes = [];

    var align = cell.align || (column ? column.align : "");
    if (alignClass(align)) { classes.push(alignClass(align)); }
    if (column && column.wrap && !cell.align) { classes.push("wrap"); }
    if (cell.muted) { classes.push("muted"); }
    if (cell.strong) { classes.push("strong"); }
    if (cell.bad) { classes.push("bad"); }
    if (classes.length > 0) { node.className = classes.join(" "); }
    if (cell.span && cell.span > 1) { node.colSpan = cell.span; }

    var lines = cell.lines || [];
    if (lines.length > 1) {
      node.appendChild(document.createTextNode(lines[0]));
      for (var i = 1; i < lines.length; i++) {
        node.appendChild(el("span", "sub", lines[i]));
      }
      return node;
    }
    node.appendChild(document.createTextNode(cell.text === undefined || cell.text === null ? "" : cell.text));
    return node;
  }

  function renderRow(row, columns) {
    var classes = [];
    if (row.strong) { classes.push("strong"); }
    if (row.rule) { classes.push("rule"); }
    if (row.bad) { classes.push("bad"); }

    var tr = el("tr", classes.length > 0 ? classes.join(" ") : null);
    var cells = row.cells || [];
    var column = 0;
    for (var i = 0; i < cells.length; i++) {
      tr.appendChild(renderCell(cells[i], columns[column], "td"));
      column += cells[i].span && cells[i].span > 1 ? cells[i].span : 1;
    }
    return tr;
  }

  function renderTables(doc) {
    var into = $("p-tables");
    clear(into);

    var tables = doc.tables || [];
    for (var t = 0; t < tables.length; t++) {
      var spec = tables[t];
      var section = el("section");

      if (spec.caption) { section.appendChild(el("h2", null, spec.caption)); }

      var scroller = el("div", "scroller");
      var table = el("table", "acct");
      var columns = spec.columns || [];

      var head = el("thead");
      var headRow = el("tr");
      for (var c = 0; c < columns.length; c++) {
        var th = el("th", alignClass(columns[c].align) || null, columns[c].label);
        headRow.appendChild(th);
      }
      head.appendChild(headRow);
      table.appendChild(head);

      var body = el("tbody");
      var rows = spec.rows || [];
      for (var r = 0; r < rows.length; r++) {
        body.appendChild(renderRow(rows[r], columns));
      }
      if (rows.length === 0) {
        var empty = el("tr");
        var cell = el("td", "muted", "Nothing entered.");
        cell.colSpan = Math.max(columns.length, 1);
        empty.appendChild(cell);
        body.appendChild(empty);
      }
      table.appendChild(body);

      var foot = spec.foot || [];
      if (foot.length > 0) {
        var tfoot = el("tfoot");
        for (var f = 0; f < foot.length; f++) {
          tfoot.appendChild(renderRow(foot[f], columns));
        }
        table.appendChild(tfoot);
      }

      scroller.appendChild(table);
      section.appendChild(scroller);
      if (spec.note) { section.appendChild(el("p", "tablenote", spec.note)); }
      into.appendChild(section);
    }
  }

  function renderTotals(doc) {
    var body = $("p-totals");
    clear(body);

    var totals = doc.totals || [];
    for (var i = 0; i < totals.length; i++) {
      var field = totals[i];
      var tr = el("tr", field.strong ? "strong" : null);

      var key = el("td", "k");
      key.appendChild(document.createTextNode(field.label));
      if (field.note) {
        key.appendChild(document.createTextNode(" "));
        key.appendChild(el("span", "sub", field.note));
      }
      tr.appendChild(key);
      tr.appendChild(el("td", "v" + (field.muted ? " muted" : ""), field.value));
      body.appendChild(tr);
    }

    show($("p-totals-section"), totals.length > 0 || !!doc.words);

    var words = $("p-words");
    clear(words);
    if (doc.words) {
      words.appendChild(el("b", null, "Amount in words"));
      words.appendChild(document.createTextNode(doc.words));
    }
    show(words, !!doc.words);
  }

  function renderList(sectionId, listId, items) {
    var list = $(listId);
    clear(list);
    for (var i = 0; i < (items || []).length; i++) {
      list.appendChild(el("li", null, items[i]));
    }
    show($(sectionId), (items || []).length > 0);
  }

  function renderSignatures(doc) {
    var into = $("p-signatures");
    clear(into);

    var blocks = (doc.signature && doc.signature.blocks) || [];
    for (var i = 0; i < blocks.length; i++) {
      var block = el("div", "sig");
      block.appendChild(el("div", "line"));
      block.appendChild(el("div", "for", blocks[i]["for"]));
      block.appendChild(el("div", "who", blocks[i].who));
      if (blocks[i].note) { block.appendChild(el("div", "when", blocks[i].note)); }
      into.appendChild(block);
    }
  }

  function renderDocument(doc, shipment) {
    setText($("p-heading"), doc.heading);
    setText($("p-purpose"), doc.purpose);
    document.title = doc.title + " · Open MSME";

    setText($("p-endorsement"), doc.endorsement || "");
    show($("p-endorsement"), !!doc.endorsement);

    renderParties(doc);
    renderMeta(doc);
    renderTables(doc);
    renderTotals(doc);
    renderList("p-declarations-section", "p-declarations", doc.declarations);
    renderList("p-notes-section", "p-notes", doc.notes);
    renderSignatures(doc);

    var exporter = (shipment && shipment.parties && shipment.parties.exporter && shipment.parties.exporter.name) || "";
    var foot = doc.title + (doc.reference ? " · " + doc.reference : "") +
      (exporter ? " · " + exporter : "") +
      " · prepared on this machine from one record of the shipment. Check it against your buyer's and your bank's requirements before it goes out.";
    setText($("p-foot"), foot);

    show($("p-document"), true);
  }

  /* ---------- the refusal ---------- */

  function renderProblem(problem, withheld) {
    var box = $("p-problem");
    clear(box);

    box.appendChild(el("b", null, "This set has not been produced."));
    box.appendChild(document.createElement("br"));
    var lines = String(problem || "").split("\n");
    for (var i = 0; i < lines.length; i++) {
      box.appendChild(document.createTextNode(lines[i]));
      box.appendChild(document.createElement("br"));
    }
    if ((withheld || []).length > 0) {
      box.appendChild(document.createTextNode("Not produced: " + withheld.join(", ") + "."));
      box.appendChild(document.createElement("br"));
    }
    box.appendChild(document.createTextNode(
      "Put the disagreement right on the shipment and the documents follow. The tie-out sheet is produced anyway, because it is the sheet that names the problem."));

    show(box, true);
    show($("p-document"), false);
  }

  /* ---------- loading ---------- */

  function load() {
    fetch("/api/document?kind=" + encodeURIComponent(current), { headers: { "Accept": "application/json" } })
      .then(function (res) {
        return res.json().then(function (body) { return { ok: res.ok, body: body }; });
      })
      .then(function (result) {
        var body = result.body || {};

        var blocked = !!(body.set && body.set.blocked);
        for (var i = 0; i < DOCUMENTS.length; i++) {
          available[DOCUMENTS[i].kind] = !blocked || DOCUMENTS[i].kind === "tieout";
        }
        renderPicker();

        if (!result.ok || !body.document) {
          renderProblem(body.error, body.withheld);
          return;
        }
        show($("p-problem"), blocked);
        if (blocked) { renderProblem(body.set.problem, body.set.withheld); }
        renderDocument(body.document, body.shipment);
        if (blocked) { show($("p-document"), true); }
      })
      .catch(function () {
        renderProblem("The tool on this machine did not answer. Is it still running?", []);
      });
  }

  /* ---------- the buttons ---------- */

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

  function start() {
    $("p-print").addEventListener("click", function () { window.print(); });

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

    renderPicker();
    load();
  }

  start();
})();
