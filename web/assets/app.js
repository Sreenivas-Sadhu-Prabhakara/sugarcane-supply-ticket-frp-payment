/* Sugarcane FRP tracker — the local interface.
 *
 * Every rule and every sum lives in the Go package behind /api. This page sends
 * what was typed, as text, and draws the answers. It does no money arithmetic:
 * formatting an integer number of paise is all it does with amounts.
 *
 * Everything is built with createElement and textContent, never innerHTML, and
 * no inline style attributes (the page's CSP would silently drop them). */
(function () {
  "use strict";

  /* ---------- helpers ---------- */
  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function byId(id) { return document.getElementById(id); }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function val(id) { return byId(id).value.trim(); }
  function setVal(id, v) { byId(id).value = v === undefined || v === null ? "" : v; }

  function flash(msg, level) {
    var box = byId("flash");
    box.textContent = msg || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !msg;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var opt = { method: method, headers: {} };
    if (body !== undefined) { opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (res) {
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool answered " + res.status));
        return p;
      });
    });
  }

  function group(d) {
    if (d.length <= 3) return d;
    var head = d.slice(0, -3), tail = d.slice(-3), parts = [];
    while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
    parts.unshift(head);
    return parts.join(",") + "," + tail;
  }
  /* Paise (an integer) to rupees text, by integer arithmetic only. */
  function rs(paise) {
    var neg = paise < 0, a = Math.abs(paise), f = String(a % 100);
    return (neg ? "−" : "") + "₹" + group(String((a - a % 100) / 100)) + "." + (f.length < 2 ? "0" + f : f);
  }
  function plain(paise) { return rs(paise).replace("₹", ""); }
  function kg(n) { return group(String(n)); }
  function pct(h) { var r = String(h % 100); return ((h - h % 100) / 100) + "." + (r.length < 2 ? "0" + r : r); }

  /* table(columns, rows): columns are [label, numeric?]; each row is an array of
     cells (text, a Node, or {node|text, cls}) plus an optional row class. */
  function table(cols, rows, rowClass, cls) {
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    var t = el("table", "list" + (cls ? " " + cls : "")), thead = el("thead"), hr = el("tr"), tb = el("tbody");
    cols.forEach(function (c) { hr.appendChild(el("th", c[1] ? "num" : "", c[0])); });
    thead.appendChild(hr); t.appendChild(thead);
    rows.forEach(function (row, i) {
      var tr = el("tr", rowClass ? rowClass(i) : "");
      row.forEach(function (cell, j) {
        var td = el("td", cols[j][1] ? "num" : "");
        td.setAttribute("data-label", cols[j][0]);
        if (cell instanceof Node) td.appendChild(cell);
        else if (cell !== "" && cell !== null && cell !== undefined) td.textContent = String(cell);
        tr.appendChild(td);
      });
      tb.appendChild(tr);
    });
    t.appendChild(tb); wrap.appendChild(t);
    return wrap;
  }
  function badge(text, level) { return el("span", "badge " + (level || ""), text); }
  function statusBadge(s) {
    var lv = { "overdue": "bad", "price unknown": "bad", "paid late": "warn", "paid on time": "ok" }[s] || "";
    return badge(s, lv);
  }
  function list(items) { var ul = el("ul"); items.forEach(function (x) { ul.appendChild(el("li", "", x)); }); return ul; }

  /* ---------- state ---------- */
  var S = null;

  function load() {
    return api("GET", "/api/state").then(function (s) {
      S = s;
      byId("data-file").textContent = s.dataFile;
      fillList("mills", s.mills); fillList("growers", s.growers);
      fillAccounts(); drawPrices(); drawTerms(); drawLaw(); drawRegister();
      ["d-date", "p-date"].forEach(function (id) { byId(id).max = s.today; });
    });
  }
  function fillList(id, names) {
    var dl = byId(id); clear(dl);
    names.forEach(function (n) { var o = el("option"); o.value = n; dl.appendChild(o); });
  }
  function accountLabel(a) { return a.grower + (a.growerCode ? " (" + a.growerCode + ")" : "") + " at " + a.mill; }
  function fillAccounts() {
    var sel = byId("st-account"), was = sel.value; clear(sel);
    if (!S.accounts.length) { var o = el("option", "", "No accounts yet"); o.value = ""; sel.appendChild(o); }
    S.accounts.forEach(function (a) { var o = el("option", "", accountLabel(a)); o.value = a.key; sel.appendChild(o); });
    if (was && S.accounts.some(function (a) { return a.key === was; })) sel.value = was;
  }

  /* ---------- tabs ---------- */
  var tabs = document.querySelectorAll("[data-tab]");
  function show(name) {
    tabs.forEach(function (b) { b.setAttribute("aria-pressed", String(b.getAttribute("data-tab") === name)); });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
    flash("");
    // "today" is taken when a tab opens, never kept from when the page loaded.
    api("GET", "/api/state").then(function (s) {
      S = s;
      ["st-asof", "ov-asof"].forEach(function (id) { if (!byId(id).dataset.touched) setVal(id, s.today); });
      ["d-date", "p-date"].forEach(function (id) { byId(id).max = s.today; if (!byId(id).value) setVal(id, s.today); });
      if (name === "statement") { fillAccounts(); drawStatement(); }
      if (name === "overdue") drawOverdue();
      if (name === "register") drawRegister();
      if (name === "prices") { drawPrices(); drawTerms(); drawLaw(); }
    }).catch(fail);
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- statement ---------- */
  // Each redraw takes a number; an answer that arrives after a newer request is dropped, so a
  // quick change of date or tab can never leave two sets of rows on the page.
  var drawn = { statement: 0, overdue: 0 };
  function drawStatement() {
    var box = byId("statement"), key = byId("st-account").value, mine = ++drawn.statement;
    clear(box);
    byId("st-empty").hidden = !!key;
    byId("st-csv").hidden = !key;
    if (!key) return;
    var q = "?account=" + encodeURIComponent(key) + "&asof=" + encodeURIComponent(val("st-asof"));
    byId("st-csv").href = "/api/statement.csv" + q;
    api("GET", "/api/statement" + q).then(function (st) { if (mine !== drawn.statement) return; clear(box); box.appendChild(sheet(st)); }).catch(fail);
  }

  function sheet(st) {
    var s = el("div", "sheet");
    s.appendChild(el("h3", "", st.grower + (st.growerCode ? " (code " + st.growerCode + ")" : "") + " — " + st.mill));
    s.appendChild(el("p", "meta", "Statement as of " + st.asOf + ". Rules: " + S.order + " " + S.paymentClause + " (pay within " +
      st.law.paymentDays + " days of delivery) and " + S.interestClause + " (interest at " + pct(st.law.interestBp) +
      "% a year for the days beyond, counted on " + S.daysPerYear + " days a year)."));
    if (st.draft) {
      var d = el("div", "stamp"); d.appendChild(el("strong", "", "DRAFT — not checked"));
      d.appendChild(list(st.draftWhy)); s.appendChild(d);
    }
    var warn = st.warnings.slice();
    if (st.spellings.length > 1) warn.push("Counted as one grower, typed " + st.spellings.length + " ways: " + st.spellings.join(" · ") + ".");
    if (warn.length) { var w = el("div", "warnings"); w.appendChild(el("strong", "", "Read before relying on these figures")); w.appendChild(list(warn)); s.appendChild(w); }

    var t = st.totals, c = el("div", "counts");
    [["Cane price due", rs(t.due)], ["Paid against it", rs(t.paidPrice)], ["Unpaid", rs(t.unpaid)],
      ["Past the payment date", rs(t.overdue) + " · " + t.overdueTickets + " ticket(s)", t.overdue > 0],
      ["Interest outstanding", rs(t.interestOutstanding), t.interestOutstanding > 0]].forEach(function (x) {
      var b = el("div", "c" + (x[2] ? " bad" : "")); b.appendChild(el("div", "n", x[1])); b.appendChild(el("div", "l", x[0])); c.appendChild(b);
    });
    s.appendChild(c);
    if (t.unknownTickets) s.appendChild(el("p", "stamp", t.unknownTickets + " ticket(s) have no price. The totals above leave them out and are incomplete."));

    s.appendChild(el("h4", "", "Price by season"));
    s.appendChild(table([["Season"], ["Recovery %", 1], ["FRP ₹/qtl", 1], ["Applied ₹/qtl", 1], ["How it was reached"], ["Figures"]],
      st.bases.map(function (b) {
        return [b.season, b.recovery ? pct(b.recovery) : "not entered", b.frp ? plain(b.frp) : "—", b.applied ? plain(b.applied) : "unknown",
          b.why, b.hasSeason ? (b.confirmed ? badge("confirmed by you", "ok") : badge("unconfirmed", "warn")) : badge("none", "bad")];
      })));

    s.appendChild(el("h4", "", "Supply tickets"));
    s.appendChild(table([["Ticket"], ["Delivered"], ["Net kg", 1], ["₹/qtl", 1], ["Amount ₹", 1], ["Due by"], ["Paid ₹", 1], ["Unpaid ₹", 1], ["Days late", 1], ["Interest ₹", 1], ["Status"]],
      st.tickets.map(function (k) {
        var tk = el("span", "", k.ticket);
        var sub = [k.permit ? "permit " + k.permit : "", k.variety || "", k.supersedes ? "corrects entry " + k.supersedes : ""].filter(Boolean).join(" · ");
        if (sub) tk.appendChild(el("span", "sub2", sub));
        var net = el("span", "", kg(k.netKg));
        net.appendChild(el("span", "sub2", kg(k.grossKg) + " − " + kg(k.tareKg)));
        if (k.gapKg) net.appendChild(el("span", "sub2", "slip says " + kg(k.slipNetKg) + ": " + kg(k.gapKg) + " kg" + (k.priceKnown ? " (" + rs(k.gapValue) + ")" : "") + " to query"));
        var interest = el("span", "", k.priceKnown ? plain(k.interest) : "—");
        if (k.tinyLate) interest.appendChild(el("span", "sub2", "under 1 paisa"));
        return [tk, k.date, net, k.priceKnown ? plain(k.price) : "unknown", k.priceKnown ? plain(k.amount) : "unknown", k.dueBy,
          k.priceKnown ? plain(k.paid) : "—", k.priceKnown ? plain(k.unpaid) : "—", k.daysLate ? k.daysLate : "", interest, statusBadge(k.status)];
      })));

    s.appendChild(el("h4", "", "Payments received"));
    if (!st.payments.length) s.appendChild(el("p", "empty", "No payments recorded up to this date."));
    else s.appendChild(table([["Date"], ["Amount ₹", 1], ["For"], ["Reference"], ["Set against"]],
      st.payments.map(function (p) {
        var parts = p.allocs.map(function (a) { return "ticket " + a.ticket + " " + rs(a.amount) + (a.daysLate ? " (" + a.daysLate + " days late)" : " (on time)"); });
        if (p.unapplied) parts.push(rs(p.unapplied) + " held as credit");
        if (p.for === "interest") parts = ["interest"];
        return [p.date, plain(p.amount), p.for === "interest" ? "interest" : "cane price", [p.reference || "", p.note || ""].filter(Boolean).join(" · "), parts.join("; ")];
      })));

    s.appendChild(el("h4", "", "Totals"));
    s.appendChild(table([["Line"], ["₹", 1]], [
      ["Cane price due on " + kg(t.netKg) + " kg", plain(t.due)], ["Paid against cane price", plain(t.paidPrice)],
      ["Unpaid", plain(t.unpaid)], ["Of which past the payment date", plain(t.overdue)],
      ["Interest counted to " + st.asOf, plain(t.interestAccrued)], ["Interest received", plain(t.interestPaid)],
      ["Interest outstanding", plain(t.interestOutstanding)], ["Paid beyond the cane recorded", plain(t.credit)]
    ], function (i) { return i === 2 || i === 6 ? "total" : ""; }, "kv"));
    s.appendChild(el("p", "meta", "Interest is worked out ticket by ticket on each amount for the days it was late, rounded to the paisa, and then added up. It is what " + S.interestClause + " gives on these figures, not a demand the mill has accepted."));
    return s;
  }

  byId("st-account").addEventListener("change", drawStatement);
  ["st-asof", "ov-asof"].forEach(function (id) {
    byId(id).addEventListener("change", function () { byId(id).dataset.touched = "1"; id === "st-asof" ? drawStatement() : drawOverdue(); });
  });
  byId("st-print").addEventListener("click", function () { window.print(); });

  /* ---------- overdue ---------- */
  // A payment typed under a look-alike account is not set against this ticket: say so beside it.
  function lookAlike(r) {
    var n = el("span", "", accountLabel(r.account));
    (r.lookAlikes || []).forEach(function (a) { n.appendChild(el("span", "sub2 warntext", "Look-alike account " + accountLabel(a) + " is counted apart: a payment recorded there is not set against this ticket.")); });
    return n;
  }
  function drawOverdue() {
    var box = byId("overdue"), mine = ++drawn.overdue; clear(box);
    api("GET", "/api/overdue?asof=" + encodeURIComponent(val("ov-asof"))).then(function (o) {
      if (mine !== drawn.overdue) return;
      clear(box);
      if (!o.tickets) { box.appendChild(el("p", "empty", "No deliveries recorded, so there is nothing to judge. This is not a finding that the mill has paid.")); return; }
      var judged = o.rows.filter(function (r) { return !r.unjudged; }), unj = o.rows.filter(function (r) { return r.unjudged; });
      if (unj.length) {
        box.appendChild(el("p", "stamp", unj.length + " ticket(s) past their payment date have no price, so the tool cannot tell whether they are paid. Add the mill's recovery or the season figures under Prices & terms."));
        box.appendChild(table([["Account"], ["Ticket"], ["Delivered"], ["Due by"]], unj.map(function (r) { return [lookAlike(r), r.ticket.ticket, r.ticket.date, r.ticket.dueBy]; })));
      }
      if (!judged.length) {
        box.appendChild(el("p", "empty", "Of the " + o.tickets + " ticket(s) recorded, none with a known price is unpaid past its payment date as of " + o.asOf + ". That holds only for the deliveries and payments in this register."));
        return;
      }
      box.appendChild(table([["Account"], ["Ticket"], ["Delivered"], ["Due by"], ["Unpaid ₹", 1], ["Days late", 1], ["Interest so far ₹", 1], ["Figures"]],
        judged.map(function (r) {
          return [lookAlike(r), r.ticket.ticket, r.ticket.date, r.ticket.dueBy, plain(r.ticket.unpaid), r.ticket.daysLate, plain(r.ticket.interest),
            r.draft ? badge("DRAFT", "warn") : badge("checked", "ok")];
        })));
    }).catch(fail);
  }

  /* ---------- delivery ---------- */
  var dFix = 0, pFix = 0;
  function liveNet() {
    var g = val("d-gross").replace(/,/g, ""), t = val("d-tare").replace(/,/g, ""), n = val("d-slipnet").replace(/,/g, "");
    var out = "Net weight = gross − tare.";
    if (/^\d+$/.test(g) && /^\d+$/.test(t)) {
      var net = parseInt(g, 10) - parseInt(t, 10);
      out = net > 0 ? "Net weight " + kg(net) + " kg (" + kg(parseInt(g, 10)) + " − " + kg(parseInt(t, 10)) + ")." : "Gross must be more than tare.";
      if (net > 0 && /^\d+$/.test(n) && parseInt(n, 10) !== net) out += " The slip says " + kg(parseInt(n, 10)) + " kg: the difference will be flagged.";
    }
    byId("d-net").textContent = out;
  }
  ["d-gross", "d-tare", "d-slipnet"].forEach(function (id) { byId(id).addEventListener("input", liveNet); });

  function deliveryMode(entry) {
    dFix = entry ? entry.seq : 0;
    var d = entry ? entry.delivery : null;
    byId("d-title").textContent = d ? "Correct delivery entry " + entry.seq : "Add a delivery from the weighment slip";
    byId("d-correcting").hidden = !d;
    byId("d-correcting").textContent = d ? "Saving adds a new entry that supersedes entry " + entry.seq + " (ticket " + d.ticket + "). Entry " + entry.seq + " stays in the register, marked superseded." : "";
    byId("d-reason-field").hidden = !d; byId("d-cancel").hidden = !d;
    byId("d-submit").textContent = d ? "Save the correction" : "Add delivery";
    if (d) {
      setVal("d-mill", d.mill); setVal("d-grower", d.grower); setVal("d-code", d.growerCode); setVal("d-permit", d.permit);
      setVal("d-ticket", d.ticket); setVal("d-date", d.date); setVal("d-variety", d.variety); setVal("d-gross", d.grossKg);
      setVal("d-tare", d.tareKg); setVal("d-slipnet", d.slipNetKg || ""); setVal("d-vehicle", d.vehicle); setVal("d-note", d.note);
    }
    setVal("d-reason", "");
    liveNet();
  }
  byId("d-cancel").addEventListener("click", function () { deliveryMode(null); });
  byId("form-delivery").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "/api/delivery", {
      mill: val("d-mill"), grower: val("d-grower"), growerCode: val("d-code"), permit: val("d-permit"), ticket: val("d-ticket"),
      date: val("d-date"), gross: val("d-gross"), tare: val("d-tare"), slipNet: val("d-slipnet"), variety: val("d-variety"),
      vehicle: val("d-vehicle"), note: val("d-note"), supersedes: dFix, reason: val("d-reason")
    }).then(function (r) {
      var e = r.entry;
      flash("Saved as entry " + e.seq + ": ticket " + e.delivery.ticket + ", net " + kg(e.delivery.grossKg - e.delivery.tareKg) + " kg." + (dFix ? " Entry " + dFix + " is now superseded." : ""), "ok");
      ["d-ticket", "d-gross", "d-tare", "d-slipnet", "d-vehicle", "d-note"].forEach(function (id) { setVal(id, ""); });
      deliveryMode(null);
      return load();
    }).catch(fail);
  });

  /* ---------- payment ---------- */
  function paymentMode(entry) {
    pFix = entry ? entry.seq : 0;
    var p = entry ? entry.payment : null;
    byId("p-title").textContent = p ? "Correct payment entry " + entry.seq : "Add a payment from the mill";
    byId("p-correcting").hidden = !p;
    byId("p-correcting").textContent = p ? "Saving adds a new entry that supersedes entry " + entry.seq + ". Entry " + entry.seq + " stays in the register, marked superseded." : "";
    byId("p-reason-field").hidden = !p; byId("p-cancel").hidden = !p;
    byId("p-submit").textContent = p ? "Save the correction" : "Add payment";
    if (p) {
      setVal("p-mill", p.mill); setVal("p-grower", p.grower); setVal("p-code", p.growerCode); setVal("p-date", p.date);
      setVal("p-amount", plain(p.amount).replace(/,/g, "")); byId("p-for").value = p.for; setVal("p-ref", p.reference); setVal("p-note", p.note);
    }
    setVal("p-reason", "");
  }
  byId("p-cancel").addEventListener("click", function () { paymentMode(null); });
  byId("form-payment").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "/api/payment", {
      mill: val("p-mill"), grower: val("p-grower"), growerCode: val("p-code"), date: val("p-date"), amount: val("p-amount"),
      for: byId("p-for").value, reference: val("p-ref"), note: val("p-note"), supersedes: pFix, reason: val("p-reason")
    }).then(function (r) {
      flash("Saved as entry " + r.entry.seq + ": " + rs(r.entry.payment.amount) + " on " + r.entry.payment.date + "." + (pFix ? " Entry " + pFix + " is now superseded." : ""), "ok");
      ["p-amount", "p-ref", "p-note"].forEach(function (id) { setVal(id, ""); });
      paymentMode(null);
      return load();
    }).catch(fail);
  });

  /* ---------- prices, terms, law ---------- */
  function drawPrices() {
    var box = byId("prices"); clear(box);
    box.appendChild(table([["Season"], ["Base ₹/qtl", 1], ["At recovery %", 1], ["Step per 0.1", 1], ["Floor below %", 1], ["Floor ₹/qtl", 1], ["Source"], ["Status"], [""]],
      S.prices.map(function (p) {
        var b = el("button", "", "Edit or confirm"); b.type = "button";
        b.addEventListener("click", function () { fillPrice(p); });
        var src = el("span", "", p.source);
        if (p.floorNote) src.appendChild(el("span", "sub2", p.floorNote));
        return [p.season, plain(p.base), pct(p.baseRecovery), plain(p.step), pct(p.floorRecovery), plain(p.floor), src,
          p.confirmed ? badge("confirmed by you", "ok") : badge("unconfirmed: check current rules", "warn"), b];
      })));
  }
  function fillPrice(p) {
    setVal("pr-season", p.season); setVal("pr-base", plain(p.base).replace(/,/g, "")); setVal("pr-baserec", pct(p.baseRecovery));
    setVal("pr-step", plain(p.step).replace(/,/g, "")); setVal("pr-floorrec", pct(p.floorRecovery)); setVal("pr-floor", plain(p.floor).replace(/,/g, ""));
    setVal("pr-source", p.source); byId("pr-confirmed").checked = p.confirmed; clear(byId("pr-changes"));
    byId("pr-title").scrollIntoView({ block: "start" });
  }
  function priceBody(preview) {
    return { season: val("pr-season"), base: val("pr-base"), baseRecovery: val("pr-baserec"), step: val("pr-step"),
      floorRecovery: val("pr-floorrec"), floor: val("pr-floor"), source: val("pr-source"), confirmed: byId("pr-confirmed").checked, preview: preview };
  }
  function drawChanges(box, changes) {
    clear(box);
    if (!changes.length) { box.appendChild(el("p", "note", "This changes the amount, due date or interest of no ticket now in the register.")); return; }
    box.appendChild(el("p", "note", "Saving this changes " + changes.length + " ticket(s), counted to today:"));
    box.appendChild(table([["Ticket"], ["Grower"], ["Mill"], ["Amount now ₹", 1], ["Amount after ₹", 1], ["Due by now"], ["Due by after"], ["Interest now ₹", 1], ["Interest after ₹", 1]], changes.map(function (c) {
      return [c.ticket, c.grower, c.mill, c.before ? plain(c.before) : "unknown", c.after ? plain(c.after) : "unknown", c.dueBefore, c.dueAfter,
        plain(c.interestBefore), plain(c.interestAfter)];
    })));
  }
  function wire(formId, previewId, path, body, changesId, done) {
    byId(previewId).addEventListener("click", function () {
      api("POST", path, body(true)).then(function (r) { drawChanges(byId(changesId), r.changes); flash(""); }).catch(fail);
    });
    byId(formId).addEventListener("submit", function (ev) {
      ev.preventDefault();
      api("POST", path, body(false)).then(function (r) {
        flash("Saved as entry " + r.entry.seq + ".", "ok"); clear(byId(changesId)); if (done) done(); return load();
      }).catch(fail);
    });
  }
  wire("form-price", "pr-preview", "/api/price", priceBody, "pr-changes");

  function drawTerms() {
    var box = byId("terms"); clear(box);
    if (!S.terms || !S.terms.length) { box.appendChild(el("p", "empty", "No mill terms yet. Without a recovery no ticket at that mill can be priced.")); return; }
    var names = { unknown: "not known", none: "none", written: "written agreement" };
    box.appendChild(table([["Mill"], ["Season"], ["Recovery %", 1], ["Higher price", 1], ["Agreement"], [""]], S.terms.map(function (t) {
      var b = el("button", "", "Change"); b.type = "button";
      b.addEventListener("click", function () {
        setVal("t-mill", t.mill); setVal("t-season", t.season); setVal("t-recovery", t.recovery ? pct(t.recovery) : "");
        setVal("t-higher", t.higherPrice ? plain(t.higherPrice).replace(/,/g, "") : ""); setVal("t-basis", t.higherBasis);
        byId("t-agreement").value = t.agreement; clear(byId("t-changes"));
      });
      return [t.mill, t.season, t.recovery ? pct(t.recovery) : "not entered", t.higherPrice ? plain(t.higherPrice) + " " + t.higherBasis : "", names[t.agreement], b];
    })));
  }
  wire("form-terms", "t-preview", "/api/terms", function (preview) {
    return { mill: val("t-mill"), season: val("t-season"), recovery: val("t-recovery"), higherPrice: val("t-higher"),
      higherBasis: val("t-basis"), agreement: byId("t-agreement").value, preview: preview };
  }, "t-changes");
  // A different mill or season has its own terms: clear what belonged to the last one.
  ["t-mill", "t-season"].forEach(function (id) {
    byId(id).addEventListener("change", function () { ["t-recovery", "t-higher", "t-basis"].forEach(function (f) { setVal(f, ""); }); byId("t-agreement").value = "unknown"; clear(byId("t-changes")); });
  });

  function drawLaw() {
    var box = byId("law"); clear(box);
    var l = S.law, d = S.defaultLaw, changed = l.paymentDays !== d.paymentDays || l.interestBp !== d.interestBp;
    box.appendChild(el("p", changed ? "note" : "hint", "In use: pay within " + l.paymentDays + " days of delivery; interest " + pct(l.interestBp) +
      "% a year for the days beyond. " + S.order + ", " + S.paymentClause + " and " + S.interestClause + " say 14 days and 15% (read in the Order's text: " +
      S.orderSource + "). A draft Sugarcane (Control) Order, 2026 was open for comment until 20 May 2026; no final version was found when this tool was built." +
      (changed ? " Your figures differ from the Order's." : "")));
    if (!byId("l-days").value) { setVal("l-days", l.paymentDays); setVal("l-rate", pct(l.interestBp)); }
  }
  wire("form-law", "l-preview", "/api/law", function (preview) {
    return { paymentDays: parseInt(byId("l-days").value, 10) || 0, interest: val("l-rate"), reason: val("l-reason"), preview: preview };
  }, "l-changes", function () { setVal("l-reason", ""); });

  /* ---------- register ---------- */
  function describe(e) {
    switch (e.kind) {
      case "delivery": var d = e.delivery;
        return "Delivery: ticket " + d.ticket + ", " + d.grower + (d.growerCode ? " (" + d.growerCode + ")" : "") + " at " + d.mill + ", delivered " + d.date +
          ", " + kg(d.grossKg) + " − " + kg(d.tareKg) + " = " + kg(d.grossKg - d.tareKg) + " kg";
      case "payment": var p = e.payment;
        return "Payment: " + rs(p.amount) + " for " + (p.for === "interest" ? "interest" : "cane price") + ", " + p.grower + " at " + p.mill + ", received " + p.date + (p.reference ? ", ref " + p.reference : "");
      case "void": return "Withdraws entry " + e.target;
      case "price": return "Season " + e.price.season + " FRP figures: base " + rs(e.price.base) + " at " + pct(e.price.baseRecovery) + "%" + (e.price.confirmed ? ", confirmed" : ", unconfirmed");
      case "terms": return "Terms: " + e.terms.mill + " " + e.terms.season + ", recovery " + (e.terms.recovery ? pct(e.terms.recovery) + "%" : "not entered") +
        (e.terms.higherPrice ? ", " + e.terms.higherBasis + " " + rs(e.terms.higherPrice) : "") + ", agreement " + e.terms.agreement;
      case "law": return "Payment period " + e.law.paymentDays + " days, interest " + pct(e.law.interestBp) + "% a year";
    }
    return e.kind;
  }
  function drawRegister() {
    var box = byId("register"); clear(box);
    byId("reg-empty").hidden = S.entries.length > 0;
    if (!S.entries.length) return;
    var rows = S.entries.slice().reverse();
    box.appendChild(table([["No."], ["What"], ["Typed in"], ["Standing"], [""]], rows.map(function (e) {
      var what = el("span", "", describe(e));
      if (e.supersedes) what.appendChild(el("span", "sub2", "corrects entry " + e.supersedes + ": " + e.reason));
      else if (e.reason) what.appendChild(el("span", "sub2", "reason: " + e.reason));
      var standing = "", acts = el("span");
      if (e.state && e.state.state) {
        standing = e.state.state === "active" ? badge("counts", "ok") : badge(e.state.state + " by " + e.state.by, "");
        if (e.state.state === "active") {
          var c = el("button", "", "Correct"); c.type = "button";
          c.addEventListener("click", function () {
            if (e.kind === "delivery") { show("delivery"); deliveryMode(e); } else { show("payment"); paymentMode(e); }
          });
          var v = el("button", "", "Withdraw"); v.type = "button";
          v.addEventListener("click", function () {
            var why = window.prompt("Why is entry " + e.seq + " being withdrawn? It stays in the register, marked void.");
            if (!why) return;
            api("POST", "/api/void", { target: e.seq, reason: why }).then(function (r) { flash("Entry " + e.seq + " withdrawn by entry " + r.entry.seq + ".", "ok"); return load(); }).catch(fail);
          });
          acts.appendChild(c); acts.appendChild(v);
        }
      }
      return [e.seq, what, e.recordedAt.replace("T", " ").slice(0, 16), standing, acts];
    }, null), function (i) { return rows[i].state && rows[i].state.state && rows[i].state.state !== "active" ? "gone" : ""; }));
  }

  /* ---------- start ---------- */
  load().then(function () { show("statement"); }).catch(fail);
})();
