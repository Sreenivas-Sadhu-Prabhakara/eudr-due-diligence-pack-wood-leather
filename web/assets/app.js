/* EUDR supplier information pack: the interface. Every number, date and check
   is computed by the Go server; this file only shows it and sends forms. All
   text goes in through textContent, never innerHTML. */
(function () {
  "use strict";
  var $ = function (id) { return document.getElementById(id); };
  var state = null;

  // ---------- small helpers ----------
  function el(tag, attrs, kids) {
    var n = document.createElement(tag);
    Object.keys(attrs || {}).forEach(function (k) {
      if (k === "text") n.textContent = attrs[k];
      else if (k === "class") n.className = attrs[k];
      else if (k === "for") n.htmlFor = attrs[k];
      else n.setAttribute(k, attrs[k]);
    });
    (kids || []).forEach(function (c) { if (c != null) n.appendChild(typeof c === "string" ? document.createTextNode(c) : c); });
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); return n; }
  function milli(m) { // thousandths to text, exact: no float arithmetic on the value
    var neg = m < 0; m = Math.abs(m);
    var whole = Math.floor(m / 1000), frac = String(m % 1000).padStart(3, "0").replace(/0+$/, "");
    return (neg ? "-" : "") + whole.toLocaleString("en-IN") + (frac ? "." + frac : "");
  }
  function unit(u) { return u === "m3" ? "m³" : u; }
  function flash(text, level) {
    var f = $("flash"); f.textContent = text; f.dataset.level = level || ""; f.hidden = false;
    if (level !== "bad") setTimeout(function () { if (f.textContent === text) f.hidden = true; }, 6000);
  }
  function api(method, path, body) {
    var opt = { method: method, headers: { "Content-Type": "application/json" } };
    if (body !== undefined) opt.body = JSON.stringify(body);
    return fetch(path, opt).then(function (r) {
      return r.json().then(function (j) { if (!r.ok) throw new Error(j.error || ("request failed: " + r.status)); return j; });
    });
  }
  function opt(value, label, selected) {
    var o = el("option", { value: value, text: label }); if (selected) o.selected = true; return o;
  }
  function fillSelect(sel, map, order, keep) {
    var was = keep ? sel.value : "";
    order.forEach(function (k) { if (map[k]) sel.appendChild(opt(k, map[k], k === was)); });
  }
  function field(label, input, hint) {
    var id = "f" + Math.random().toString(36).slice(2);
    input.id = id;
    return el("div", { class: "field" }, [el("label", { for: id }, [label, hint ? el("span", { class: "hint", text: " " + hint }) : null]), input]);
  }
  function input(value, attrs) { var i = el("input", Object.assign({ type: "text" }, attrs || {})); i.value = value || ""; return i; }

  // ---------- tabs ----------
  var tabs = document.querySelectorAll("[data-tab]");
  tabs.forEach(function (b) {
    b.addEventListener("click", function () {
      tabs.forEach(function (o) { o.setAttribute("aria-pressed", String(o === b)); $("panel-" + o.dataset.tab).hidden = o !== b; });
      if (b.dataset.tab === "pack") assess();
    });
  });

  // ---------- state ----------
  function load() {
    return api("GET", "/api/state").then(function (s) {
      var first = state === null;
      state = s;
      $("data-file").textContent = s.dataFile;
      $("data-path").textContent = s.dataFile;
      if (first) setup();
      renderLots(); renderOrders(); renderPacks(); renderExporter();
    }).catch(function (e) { flash("Could not load the register: " + e.message, "bad"); });
  }

  function setup() {
    var r = state.rules;
    var mats = ["wood", "mixed", "bamboo", "rattan", "cane", "leather", "other"];
    var sizes = ["large", "medium", "small", "micro", "unknown"];
    fillSelect($("sc-material"), r.materials, mats);
    fillSelect($("sc-size"), r.buyerSizes, sizes);
    $("sc-size").value = "unknown";
    $("ord-size").appendChild(opt("", "Choose…"));
    fillSelect($("ord-size"), r.buyerSizes, sizes);
    $("layout-note").textContent = r.layoutNote;
    renderRules();
    resetLot(); resetOrder();
  }

  // ---------- scope ----------
  $("scope-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var q = new URLSearchParams({ material: $("sc-material").value, hs: $("sc-hs").value, buyerSize: $("sc-size").value, eutr: $("sc-eutr").value });
    var out = clear($("scope-result"));
    api("GET", "/api/scope?" + q).then(function (j) {
      var v = j.scope;
      var label = { "in": "Covered: your buyer needs a pack", out: "Not covered: no EUDR pack needed", "not-listed": "Not in this tool's list: check before you decide", unclear: "Cannot say yet" }[v.status];
      out.appendChild(el("div", { class: "verdict " + v.status }, [
        el("p", { class: "v", text: label }),
        v.heading ? el("p", { text: "Heading " + v.heading }) : null,
        el("p", { text: v.reason }),
        v.caution ? el("p", { class: "caution", text: v.caution }) : null,
        el("p", { class: "src" }, ["Rule: ", el("a", { href: v.source.url, rel: "noreferrer", text: v.source.title }), " (checked " + v.source.checked + ")"])
      ]));
      if (j.start) {
        out.appendChild(el("div", { class: "verdict info" }, [
          el("p", { class: "v", text: "Your buyer's duties start " + j.start.date }),
          el("p", { text: j.start.reason }),
          $("sc-eutr").value === "" ? el("p", { class: "hint", text: "EU Timber Regulation answer suggested from the code: " + j.eutrSuggestion + ". It is a suggestion from the 2010 list; ask your buyer." }) : null,
          el("p", { class: "hint", text: "The duty to file the due diligence statement normally falls on the EU buyer, using facts you supply." })
        ]));
      } else if (j.startError) {
        out.appendChild(el("p", { class: "hint", text: j.startError }));
      }
    }).catch(function (e) { out.appendChild(el("p", { class: "error", text: e.message })); });
  });

  // ---------- lots ----------
  function plotRow(p) {
    p = p || {};
    var row = el("div", { class: "rowcard plot" });
    var pts = el("textarea", { rows: "3", placeholder: "12.971599, 77.594566", spellcheck: "false" });
    pts.value = (p.points || []).map(function (c) { return c.lat + ", " + c.lon; }).join("\n");
    var rm = el("button", { class: "btn ghost small", type: "button", text: "Remove plot" });
    rm.addEventListener("click", function () { row.remove(); });
    row.appendChild(el("div", { class: "grid2" }, [
      field("Plot name", input(p.name, { "data-k": "name", placeholder: "survey or khasra number" })),
      field("Area, hectares", input(p.areaMilliHa ? milli(p.areaMilliHa).replace(/,/g, "") : "", { "data-k": "areaHa", inputmode: "decimal", placeholder: "1.2" }))
    ]));
    pts.setAttribute("data-k", "points");
    row.appendChild(field("Points, latitude then longitude", pts, "one per line"));
    row.appendChild(rm);
    $("plots").appendChild(row);
  }
  function docRow(d) {
    d = d || {};
    var row = el("div", { class: "rowcard doc" });
    var area = el("select", { "data-k": "area" }, [opt("", "Choose the area of law…")]);
    state.rules.legalityAreas.forEach(function (a) { area.appendChild(opt(a.code, "(" + a.code + ") " + a.label, a.code === d.area)); });
    var na = el("input", { type: "checkbox", "data-k": "notApplicable" }); na.checked = !!d.notApplicable;
    var rm = el("button", { class: "btn ghost small", type: "button", text: "Remove document" });
    rm.addEventListener("click", function () { row.remove(); });
    row.appendChild(field("Area of law", area));
    row.appendChild(el("div", { class: "grid3" }, [
      field("Document, or why none applies", input(d.title, { "data-k": "title", placeholder: "e.g. transit pass" })),
      field("Number", input(d.number, { "data-k": "number" })),
      field("Issued by", input(d.issuer, { "data-k": "issuer" })),
      field("Issued on", input(d.issued, { type: "date", "data-k": "issued" })),
      field("Valid until", input(d.validUntil, { type: "date", "data-k": "validUntil" })),
      field("Where the paper is kept", input(d.keptAt, { "data-k": "keptAt" }))
    ]));
    var id = "na" + Math.random().toString(36).slice(2); na.id = id;
    row.appendChild(el("label", { class: "check", for: id }, [na, " This area does not apply to this lot (say why in the first box)"]));
    row.appendChild(rm);
    $("docs").appendChild(row);
  }
  function rowValues(container) {
    return Array.prototype.map.call(container.children, function (row) {
      var v = {};
      row.querySelectorAll("[data-k]").forEach(function (i) { v[i.dataset.k] = i.type === "checkbox" ? i.checked : i.value; });
      return v;
    });
  }
  function renderRisk(risk) {
    var box = clear($("risk"));
    state.rules.riskQuestions.forEach(function (q) {
      var a = (risk || {})[q.code] || {};
      var sel = el("select", { "data-q": q.code }, [opt("", "Not answered"), opt("no", "No"), opt("yes", "Yes"), opt("unknown", "Not known")]);
      sel.value = a.value || "";
      var note = input(a.note, { "data-n": q.code, placeholder: "what backs your answer" });
      box.appendChild(el("div", { class: "rowcard risk" }, [
        el("p", { class: "q", text: q.text }), el("p", { class: "hint", text: q.rule }),
        el("div", { class: "grid2" }, [field("Answer", sel), field("Note", note)])
      ]));
    });
  }
  function resetLot(lot) {
    lot = lot || {};
    var s = lot.supplier || {};
    $("lot-id").value = lot.id || 0;
    $("lot-form-title").textContent = lot.id ? "Edit lot " + lot.code : "Add a lot";
    $("lot-code").value = lot.code || ""; $("lot-species").value = lot.species || "";
    $("lot-unit").value = lot.unit || "kg";
    $("lot-qty").value = lot.qtyMilli ? milli(lot.qtyMilli) : "";
    $("lot-from").value = lot.harvestFrom || ""; $("lot-to").value = lot.harvestTo || "";
    $("lot-country").value = lot.country || ""; $("lot-region").value = lot.region || "";
    $("sup-name").value = s.name || ""; $("sup-email").value = s.email || ""; $("sup-address").value = s.address || ""; $("sup-country").value = s.country || "";
    $("lot-to").max = state.today; $("lot-from").max = state.today; // today as of the last load
    clear($("plots")); (lot.plots && lot.plots.length ? lot.plots : [{}]).forEach(plotRow);
    clear($("docs")); (lot.docs && lot.docs.length ? lot.docs : [{}]).forEach(docRow);
    renderRisk(lot.risk);
  }
  $("add-plot").addEventListener("click", function () { plotRow(); });
  $("add-doc").addEventListener("click", function () { docRow(); });
  $("lot-reset").addEventListener("click", function () { resetLot(); });
  $("lot-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var risk = {};
    document.querySelectorAll("#risk [data-q]").forEach(function (s) {
      risk[s.dataset.q] = { value: s.value, note: document.querySelector('#risk [data-n="' + s.dataset.q + '"]').value };
    });
    var body = {
      id: Number($("lot-id").value), code: $("lot-code").value, species: $("lot-species").value, unit: $("lot-unit").value,
      qty: $("lot-qty").value, harvestFrom: $("lot-from").value, harvestTo: $("lot-to").value,
      country: $("lot-country").value, region: $("lot-region").value,
      supplier: { name: $("sup-name").value, email: $("sup-email").value, address: $("sup-address").value, country: $("sup-country").value },
      plots: rowValues($("plots")), docs: rowValues($("docs")), risk: risk
    };
    api("PUT", "/api/lot", body).then(function (lot) {
      flash("Lot " + lot.code + " saved.", "ok"); resetLot(); return load();
    }).catch(function (e) { flash("Not saved: " + e.message, "bad"); });
  });

  function renderLots() {
    var list = clear($("lot-list"));
    $("lot-empty").hidden = state.lots.length > 0;
    var looks = clear($("lot-lookalikes"));
    state.lookalikes.forEach(function (g) {
      looks.appendChild(el("p", { class: "note", text: "These names look like the same business typed two ways: " + g.join(" · ") + ". If they are, type them the same way." }));
    });
    state.lots.forEach(function (l) {
      var edit = el("button", { class: "btn ghost small", type: "button", text: "Edit" });
      edit.addEventListener("click", function () { resetLot(l); $("lot-form-title").scrollIntoView(); });
      var del = el("button", { class: "btn ghost small", type: "button", text: "Delete" });
      del.addEventListener("click", function () {
        if (!confirm("Delete lot " + l.code + "?")) return;
        api("DELETE", "/api/lot?id=" + l.id).then(function () { flash("Lot " + l.code + " deleted.", "ok"); load(); })
          .catch(function (e) { flash("Not deleted: " + e.message, "bad"); });
      });
      list.appendChild(el("article", { class: "item" }, [
        el("h4", { text: l.code + (l.species ? " · " + l.species : "") }),
        el("dl", {}, [
          el("dt", { text: "Supplier" }), el("dd", { text: l.supplier.name || "not recorded" }),
          el("dt", { text: "Grew in" }), el("dd", { text: (l.country || "not recorded") + (l.region ? ", " + l.region : "") }),
          el("dt", { text: "Quantity" }), el("dd", { text: milli(l.qtyMilli) + " " + unit(l.unit) }),
          el("dt", { text: "Still free" }), el("dd", { text: milli(l.remainingMilli) + " " + unit(l.unit) + (l.drawnBy.length ? " (drawn by " + l.drawnBy.join(", ") + ")" : "") }),
          el("dt", { text: "Harvest" }), el("dd", { text: (l.harvestFrom || "?") + " to " + (l.harvestTo || "?") }),
          el("dt", { text: "Plots, documents" }), el("dd", { text: l.plots.length + " plot(s), " + l.docs.length + " document row(s)" })
        ]),
        el("div", { class: "btnrow" }, [edit, del])
      ]));
    });
  }

  // ---------- orders ----------
  function lineRow(l) {
    l = l || {};
    var row = el("div", { class: "rowcard line" });
    var mat = el("select", { "data-k": "material" }, [opt("", "Choose…")]);
    fillSelect(mat, state.rules.materials, ["wood", "mixed", "bamboo", "rattan", "cane", "leather", "other"]);
    mat.value = l.material || "";
    var u = el("select", { "data-k": "unit" }, [opt("kg", "kg"), opt("m3", "m³")]); u.value = l.unit || "kg";
    var alloc = el("textarea", { rows: "2", "data-k": "allocations", placeholder: "L-014 120.5", spellcheck: "false" });
    alloc.value = (l.allocations || []).map(function (a) {
      var lot = state.lots.find(function (x) { return x.id === a.lotId; });
      return (lot ? lot.code : "?") + " " + milli(a.qtyMilli).replace(/,/g, "");
    }).join("\n");
    var rm = el("button", { class: "btn ghost small", type: "button", text: "Remove product" });
    rm.addEventListener("click", function () { row.remove(); });
    row.appendChild(el("div", { class: "grid3" }, [
      field("Description", input(l.description, { "data-k": "description", placeholder: "carved mango wood bowl" })),
      field("Trade name", input(l.tradeName, { "data-k": "tradeName" })),
      field("HS code", input(l.hs, { "data-k": "hs", inputmode: "decimal", placeholder: "4419.90" })),
      field("Made of", mat),
      field("Net mass, kg", input(l.netMassGrams ? milli(l.netMassGrams).replace(/,/g, "") : "", { "data-k": "netMassKg", inputmode: "decimal" })),
      field("Supplementary units", input(l.suppUnits, { "data-k": "suppUnits", placeholder: "e.g. 300 pieces" })),
      field("Wood used", input(l.woodMilli ? milli(l.woodMilli).replace(/,/g, "") : "", { "data-k": "wood", inputmode: "decimal" })),
      field("Wood measured in", u)
    ]));
    row.appendChild(field("Lots it came from", alloc, "lot code, space, quantity; one lot per row"));
    row.appendChild(rm);
    $("lines").appendChild(row);
  }
  function resetOrder(o) {
    o = o || {};
    var b = o.buyer || {};
    $("order-id").value = o.id || 0;
    $("order-form-title").textContent = o.id ? "Edit order " + o.ref : "Add an order";
    $("ord-ref").value = o.ref || ""; $("ord-ship").value = o.shipDate || ""; $("ord-size").value = o.buyerSize || "";
    $("ord-eutr").value = o.eutr || "unknown";
    $("buy-name").value = b.name || ""; $("buy-email").value = b.email || ""; $("buy-address").value = b.address || ""; $("buy-country").value = b.country || "";
    clear($("lines")); (o.lines && o.lines.length ? o.lines : [{}]).forEach(lineRow);
  }
  $("add-line").addEventListener("click", function () { lineRow(); });
  $("order-reset").addEventListener("click", function () { resetOrder(); });
  $("order-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = {
      id: Number($("order-id").value), ref: $("ord-ref").value, shipDate: $("ord-ship").value, buyerSize: $("ord-size").value, eutr: $("ord-eutr").value,
      buyer: { name: $("buy-name").value, email: $("buy-email").value, address: $("buy-address").value, country: $("buy-country").value },
      lines: rowValues($("lines"))
    };
    api("PUT", "/api/order", body).then(function (o) {
      flash("Order " + o.ref + " saved. Check it under Check and issue the pack.", "ok"); resetOrder(); return load();
    }).catch(function (e) { flash("Not saved: " + e.message, "bad"); });
  });
  function renderOrders() {
    var list = clear($("order-list"));
    $("order-empty").hidden = state.orders.length > 0;
    var sel = $("pack-order"), was = sel.value;
    while (sel.options.length > 1) sel.remove(1);
    state.orders.forEach(function (o) {
      sel.appendChild(opt(String(o.id), o.ref + " · " + (o.buyer.name || "buyer not recorded"), String(o.id) === was));
      var edit = el("button", { class: "btn ghost small", type: "button", text: "Edit" });
      edit.addEventListener("click", function () { resetOrder(o); $("order-form-title").scrollIntoView(); });
      var del = el("button", { class: "btn ghost small", type: "button", text: "Delete" });
      del.addEventListener("click", function () {
        if (!confirm("Delete order " + o.ref + "?")) return;
        api("DELETE", "/api/order?id=" + o.id).then(function () { flash("Order deleted.", "ok"); load(); })
          .catch(function (e) { flash("Not deleted: " + e.message, "bad"); });
      });
      list.appendChild(el("article", { class: "item" }, [
        el("h4", { text: o.ref }),
        el("dl", {}, [
          el("dt", { text: "Buyer" }), el("dd", { text: (o.buyer.name || "not recorded") + " · " + state.rules.buyerSizes[o.buyerSize] }),
          el("dt", { text: "Products" }), el("dd", { text: o.lines.map(function (l) { return l.description || "(no description)"; }).join("; ") || "none" })
        ]),
        el("div", { class: "btnrow" }, [edit, del])
      ]));
    });
  }

  // ---------- pack ----------
  var current = null, asked = 0;
  $("pack-order").addEventListener("change", assess);
  function assess() {
    var box = clear($("assessment")), id = $("pack-order").value, mine = ++asked;
    $("issue-box").hidden = true; current = null;
    if (!id) return;
    api("GET", "/api/assess?order=" + id).then(function (j) {
      if (mine !== asked) return; // a newer check has started; only the latest is shown
      clear(box);
      current = j;
      var a = j.assessment;
      var head = a.nothingToPack ? "No pack needed: nothing on this order is covered"
        : a.blocking ? "DRAFT · " + a.blocking + " blocking item(s) to fix before the pack can be issued"
          : "Ready to issue · " + a.open + " open item(s) will be printed in the pack";
      box.appendChild(el("div", { class: "verdict " + (a.nothingToPack ? "out" : a.blocking ? "blocked" : "ready") }, [
        el("p", { class: "v", text: head }),
        el("p", { text: "Ready to issue means every fact this tool asks for is recorded and consistent. It does not mean the wood is deforestation-free or legal: the tool cannot see the land." })
      ]));
      ["blocking", "open", "info"].forEach(function (lvl) {
        var fs = a.findings.filter(function (f) { return f.level === lvl; });
        if (!fs.length) return;
        box.appendChild(el("h3", { class: "sub", text: { blocking: "Blocking: fix these", open: "Open: printed in the pack for your buyer", info: "For your information" }[lvl] }));
        box.appendChild(el("ul", { class: "findings " + lvl }, fs.map(function (f) {
          return el("li", {}, [el("strong", { text: f.where + ": " }), f.text, f.rule ? el("span", { class: "rule", text: " · " + f.rule }) : null]);
        })));
      });
      $("issue-box").hidden = a.nothingToPack;
      $("issue").disabled = a.blocking > 0;
      $("issue-confirm").checked = false;
    }).catch(function (e) { box.appendChild(el("p", { class: "error", text: e.message })); });
  }
  $("issue").addEventListener("click", function () {
    if (!current) return;
    api("POST", "/api/issue", { order: current.assessment.orderId, confirmed: $("issue-confirm").checked }).then(function (p) {
      flash("Issued " + p.ref + ". Download it below.", "ok"); return load().then(assess);
    }).catch(function (e) { flash("Not issued: " + e.message, "bad"); });
  });
  $("print-draft").addEventListener("click", function () {
    if (!current) return;
    renderPrint(current.draft, null); window.print();
  });

  function renderPacks() {
    var list = clear($("pack-list"));
    $("pack-empty").hidden = state.packs.length > 0;
    var st = clear($("stale"));
    state.stale.forEach(function (f) { st.appendChild(el("p", { class: "note warn", text: f.text })); });
    state.packs.slice().reverse().forEach(function (p) {
      var print = el("button", { class: "btn ghost small", type: "button", text: "View and print" });
      print.addEventListener("click", function () {
        api("GET", "/api/pack?ref=" + encodeURIComponent(p.ref)).then(function (full) { renderPrint(full.body, full); window.print(); })
          .catch(function (e) { flash(e.message, "bad"); });
      });
      list.appendChild(el("article", { class: "item" }, [
        el("h4", { text: p.ref + " · order " + p.orderRef }),
        el("dl", {}, [
          el("dt", { text: "Recorded" }), el("dd", { text: p.issuedAt }),
          el("dt", { text: "Replaces" }), el("dd", { text: p.supersedes || "nothing (first version)" }),
          el("dt", { text: "Fingerprint" }), el("dd", { class: "mono", text: p.sha256 })
        ]),
        el("div", { class: "btnrow" }, [
          print,
          el("a", { class: "btn ghost small", href: "/api/pack.json?ref=" + encodeURIComponent(p.ref), download: "", text: "Pack (JSON)" }),
          el("a", { class: "btn ghost small", href: "/api/pack.geojson?ref=" + encodeURIComponent(p.ref), download: "", text: "Plots (GeoJSON)" })
        ])
      ]));
    });
  }

  // The printed pack. Plain blocks, no wide tables, so it reads on paper and on a phone.
  function renderPrint(b, issued) {
    var box = clear($("pack-print"));
    var party = function (p) { return [p.name, p.address, p.email, p.country].filter(Boolean).join(" · ") || "not recorded"; };
    box.appendChild(el("p", { class: "stamp", text: issued ? "ISSUED " + issued.ref + (issued.supersedes ? " · replaces " + issued.supersedes : "") + " · recorded " + issued.issuedAt : "DRAFT · NOT ISSUED · do not send" }));
    box.appendChild(el("h2", { text: b.title }));
    b.notices.forEach(function (n) { box.appendChild(el("p", { class: "hint", text: n })); });
    box.appendChild(el("dl", {}, [
      el("dt", { text: "Supplier (exporter)" }), el("dd", { text: party(b.exporter) }),
      el("dt", { text: "For (EU operator)" }), el("dd", { text: party(b.order.buyer) }),
      el("dt", { text: "Order" }), el("dd", { text: b.order.ref + (b.order.shipDate ? ", ships " + b.order.shipDate : "") }),
      el("dt", { text: "Buyer's duties apply from" }), el("dd", { text: b.start.date + ". " + b.start.reason }),
      el("dt", { text: "Facts as of" }), el("dd", { text: b.asOf })
    ]));
    box.appendChild(el("h3", { text: "Products" }));
    b.lines.forEach(function (lr) {
      var l = lr.line;
      box.appendChild(el("div", { class: "block" }, [
        el("p", { class: "strong", text: "Line " + lr.number + ": " + l.description + " (" + l.tradeName + ")" }),
        el("p", { text: "HS " + l.hs + " · " + (lr.scope.heading || lr.scope.status) + " · net mass " + milli(l.netMassGrams) + " kg" + (l.suppUnits ? " · " + l.suppUnits : "") }),
        el("p", { text: "Wood used " + milli(l.woodMilli) + " " + unit(l.unit) + ", from: " + l.allocations.map(function (a) {
          var lot = b.lots.find(function (x) { return x.lot.id === a.lotId; });
          return (lot ? lot.lot.code : "lot " + a.lotId) + " " + milli(a.qtyMilli) + " " + unit(l.unit);
        }).join(", ") })
      ]));
    });
    box.appendChild(el("h3", { text: "Lots and plots" }));
    b.lots.forEach(function (lr) {
      var l = lr.lot;
      var kids = [
        el("p", { class: "strong", text: "Lot " + l.code + (l.species ? " · " + l.species : "") }),
        el("p", { text: "Supplier: " + party(l.supplier) }),
        el("p", { text: "Country of production: " + l.country + (l.region ? ", " + l.region : "") + (lr.countryRisk ? " (" + lr.countryRisk.class + " risk, " + lr.countryRisk.listed + ")" : " (risk class not in this tool's data)") }),
        el("p", { text: "Harvested " + l.harvestFrom + " to " + l.harvestTo })
      ];
      l.plots.forEach(function (p, i) {
        var s = lr.shapes[i] || {};
        kids.push(el("p", { class: "mono", text: "Plot " + p.name + ", " + milli(p.areaMilliHa) + " ha, " + (s.kind === "polygon" ? "outline of " + s.ring.length + " corners (about " + s.areaHa.toFixed(2) + " ha drawn)" : "point") + ": " + p.points.map(function (c) { return c.lat + ", " + c.lon; }).join(" | ") }));
      });
      l.docs.forEach(function (d) {
        kids.push(el("p", { text: "(" + d.area + ") " + (d.notApplicable ? "Does not apply: " + d.title : [d.title, d.number, d.issuer, d.issued && "issued " + d.issued, d.validUntil && "valid until " + d.validUntil, d.keptAt && "kept at " + d.keptAt].filter(Boolean).join(" · ")) }));
      });
      state.rules.riskQuestions.forEach(function (q) {
        var a = l.risk[q.code] || {};
        kids.push(el("p", { text: q.text + " " + ({ no: "No", yes: "YES", unknown: "Not known" }[a.value] || "Not answered") + (a.note ? " (" + a.note + ")" : "") }));
      });
      box.appendChild(el("div", { class: "block" }, kids));
    });
    box.appendChild(el("h3", { text: "Open items for the buyer" }));
    box.appendChild(el("ul", {}, b.openItems.filter(function (f) { return f.level === "open"; }).map(function (f) { return el("li", { text: f.where + ": " + f.text }); })));
    if (issued) box.appendChild(el("p", { class: "mono", text: "Fingerprint (SHA-256, " + issued.format + "): " + issued.sha256 }));
    box.appendChild(el("p", { class: "hint", text: "Sources: " + b.sources.map(function (s) { return s.title + " " + s.url; }).join("; ") }));
  }

  // ---------- settings ----------
  function renderExporter() {
    var x = state.exporter;
    $("exp-name").value = x.name; $("exp-email").value = x.email; $("exp-address").value = x.address; $("exp-country").value = x.country;
  }
  $("exp-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "/api/exporter", { name: $("exp-name").value, email: $("exp-email").value, address: $("exp-address").value, country: $("exp-country").value })
      .then(function () { flash("Your details are saved.", "ok"); load(); })
      .catch(function (e) { flash("Not saved: " + e.message, "bad"); });
  });
  function renderRules() {
    var r = state.rules, tb = clear(document.querySelector("#rules-table tbody"));
    var src = function (s) { return el("td", { "data-label": "Source" }, [el("a", { href: s.url, rel: "noreferrer", text: s.title }), " (checked " + s.checked + ")"]); };
    var row = function (rule, does, s) { tb.appendChild(el("tr", {}, [el("td", { "data-label": "Rule", text: rule }), el("td", { "data-label": "What the tool does", text: does }), src(s)])); };
    var find = function (part) { return r.sources.find(function (s) { return s.title.indexOf(part) >= 0; }); };
    row("Wood craft headings still covered: " + r.covered.map(function (h) { return h.code; }).join(", "), "Asks for a pack only for goods of wood under these headings. Any other code reads \"not in this tool's list\", never \"not covered\".", find("2026/2102"));
    row("Removed: " + r.removed.map(function (h) { return h.code; }).join(", ") + "; bamboo, rattan and similar materials outside", "Tells leather, rattan, cane and bamboo exporters that no pack is needed.", find("2026/2102"));
    row("Cut-off date " + r.cutOff + " (Art. 2(13))", "Asked as a self-assessment question. The tool cannot check land cover.", find("2023/1115"));
    row("Geolocation: six decimals; a polygon for plots over 4 ha (Art. 2(28))", "Refuses to issue a pack with a point short of six decimals, or a plot over 4 ha given as a point.", find("2023/1115"));
    row("Information to collect (Art. 9(1)(a) to (h))", "Each item the tool records (description, trade name, species, net mass, country, plots, harvest dates, supplier, buyer, legality papers) blocks the pack while missing. Point (g), that the wood is deforestation-free, is your own answer to a self-assessment question: the tool cannot check it.", find("2023/1115"));
    row("Duties apply from " + r.startGeneral + " (large and medium; micro and small for EU Timber Regulation products) or " + r.startMicroSmall + " (other micro and small)", "Chooses the date from the buyer's size and the product.", find("2025/2650"));
    row("India and the Philippines: low risk", "Prints the class with the list's date. Any other country reads \"not in this tool's data\".", find("2025/1093"));
    row("EU Timber Regulation Annex: 4414 and some 9403 wooden furniture codes", "Suggests the EU Timber Regulation answer for the start date. The buyer confirms it.", find("995/2010"));
  }

  load();
})();
