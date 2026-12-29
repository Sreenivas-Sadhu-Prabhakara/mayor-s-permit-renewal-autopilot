/* Mayor's-Permit Renewal Autopilot — client.
   One page, same-origin JSON API. No framework, no inline styles (the CSP
   blocks them), no money parsing here: every peso figure the user types is sent
   to the server as a string and parsed there by the one parser, so a figure the
   server writes back into a field round-trips. */
"use strict";
(function () {
  var $ = function (id) { return document.getElementById(id); };
  var ST = null;          // last state from the server
  var loadedToday = "";   // the "today" the server gave at load

  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  }
  function flash(msg, level) {
    var f = $("flash");
    f.textContent = msg;
    f.hidden = false;
    if (level) f.setAttribute("data-level", level); else f.removeAttribute("data-level");
    if (level !== "bad") setTimeout(function () { f.hidden = true; }, 4000);
  }
  function clearFlash() { $("flash").hidden = true; }

  function asOfValue() {
    var v = $("asof").value;
    // If the field still shows the day the server called today, send nothing so
    // the server recomputes today fresh — a page left open past midnight then
    // counts from the new day, not the old one.
    if (!v || v === loadedToday) return "";
    return v;
  }

  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    return fetch(path, opts).then(function (res) {
      return res.text().then(function (txt) {
        var data = {};
        try { data = txt ? JSON.parse(txt) : {}; } catch (e) { throw new Error("The tool sent back something unreadable."); }
        if (!res.ok) throw new Error(data.error || ("Request failed (" + res.status + ")."));
        return data;
      });
    });
  }

  function load() {
    var q = asOfValue();
    return api("GET", "/api/state" + (q ? ("?asOf=" + encodeURIComponent(q)) : ""))
      .then(function (st) { ST = st; afterState(); })
      .catch(function (e) { flash(e.message, "bad"); });
  }

  // A write endpoint returns the full fresh state; adopt it and re-render.
  function applyState(st) { ST = st; afterState(); }

  function afterState() {
    if (!loadedToday && ST.today) {
      loadedToday = ST.today;
      if (!$("asof").value) $("asof").value = ST.today;
    }
    renderReady();
    renderDocs();
    renderFeesInputsOnce();
    renderEstimate(ST.estimate);
    renderSettings();
    $("st-datafile").textContent = "Data file: " + ST.dataFile;
  }

  /* ---------- tabs ---------- */
  function showTab(name) {
    var btns = document.querySelectorAll(".tabs [data-tab]");
    for (var i = 0; i < btns.length; i++) btns[i].setAttribute("aria-pressed", btns[i].getAttribute("data-tab") === name ? "true" : "false");
    var panels = document.querySelectorAll("[data-panel]");
    for (var j = 0; j < panels.length; j++) panels[j].hidden = panels[j].getAttribute("data-panel") !== name;
  }

  /* ---------- readiness ---------- */
  function renderReady() {
    var rd = ST.readiness;
    $("rd-days").textContent = rd.daysToDeadline >= 0 ? rd.daysToDeadline : "—";
    $("rd-deadline").textContent = "days to the renewal deadline (" + rd.deadline + ")";
    $("rd-deadline-note").textContent = rd.deadlineNote;

    // counts strip
    var c = ST.counts, cells = [
      ["expired", c.expired, "red"], ["urgent", c.urgent, "red"], ["warn", c.warn, "amber"],
      ["notice", c.notice, "amber"], ["ok", c.ok, "green"], ["no date", c.unknown, "amber"],
      ["no expiry", c.noExpiry, "grey"]
    ];
    var html = "";
    for (var i = 0; i < cells.length; i++) {
      html += '<div class="c ' + cells[i][2] + '"><div class="n">' + cells[i][1] + '</div><div class="l">' + cells[i][0] + '</div></div>';
    }
    $("rd-counts").innerHTML = html;

    var panel = $("rd-panel");
    panel.className = "ready " + (!rd.hasDocuments || !rd.allGatesInHand ? "bad" : (rd.lapsed && rd.lapsed.length ? "warn" : "ok"));
    $("rd-title").textContent = !rd.hasDocuments ? "Nothing recorded yet"
      : (rd.allGatesInHand ? "Every gate document is in hand" : (rd.blocking.length + " document(s) still in the way"));
    $("rd-msg").textContent = rd.message;
    $("rd-progress").textContent = rd.hasDocuments ? (rd.obtained + " of " + rd.total + " documents marked obtained") : "";

    var b = "";
    (rd.blocking || []).forEach(function (x) {
      b += '<li><div class="t">' + esc(x.title) + '</div><div class="r">' + esc(x.reason) + '</div><div class="b">' + esc(x.office) + ' · ' + esc(basisLabel(x.basis)) + '</div></li>';
    });
    $("rd-blockers").innerHTML = b;

    // board
    var board = ST.board || [];
    $("rd-empty").hidden = board.length > 0;
    $("rd-board").innerHTML = board.map(docCard).join("");
    wireChecklists("rd-board");

    // gaps
    var g = ST.gaps || [];
    $("rd-gaps").innerHTML = g.length
      ? ('<span class="g">Not yet added:</span>' + g.map(function (s) { return '<span class="g">' + esc(s.title) + '</span>'; }).join(""))
      : "";

    $("rd-export").href = "/api/documents.csv" + (asOfValue() ? ("?asOf=" + encodeURIComponent(asOfValue())) : "");
  }

  function basisLabel(b) {
    return b === "statute" ? "fixed by law" : b === "convention" ? "convention — check locally" : "you set this";
  }

  function docCard(row) {
    var d = row.document, s = row.status;
    var h = '<div class="doc"><div class="top"><div><h4>' + esc(d.title) + '</h4><div class="office">' + esc(d.office) + '</div></div>';
    h += '<span class="chip ' + esc(s.colour) + '">' + esc(s.label) + '</span></div>';
    if (d.blocks) h += '<div class="gate">Gates the business permit · ' + esc(basisLabel(d.blockBasis)) + '</div>';
    h += '<dl>';
    h += '<dt>Status</dt><dd>' + esc(statusLabel(d.status)) + '</dd>';
    if (d.number) h += '<dt>Number</dt><dd>' + esc(d.number) + '</dd>';
    if (d.issuedOn) h += '<dt>Issued</dt><dd>' + esc(d.issuedOn) + '</dd>';
    if (!d.noExpiry) h += '<dt>Expires</dt><dd>' + esc(d.expiresOn || "— not recorded —") + '</dd>';
    if (d.vault) h += '<dt>Kept</dt><dd>' + esc(d.vault) + '</dd>';
    if (d.notes) h += '<dt>Notes</dt><dd>' + esc(d.notes) + '</dd>';
    h += '</dl>';
    if (d.note) h += '<p class="note">' + esc(d.note) + '</p>';
    if (d.checklist && d.checklist.length) {
      h += '<ul class="cl">';
      d.checklist.forEach(function (it, idx) {
        var id = "cl-" + d.kind + "-" + idx;
        h += '<li><input type="checkbox" id="' + esc(id) + '" data-kind="' + esc(d.kind) + '" data-idx="' + idx + '"' + (it.done ? " checked" : "") + '>' +
          '<label for="' + esc(id) + '" class="' + (it.done ? "done" : "") + '">' + esc(it.text) + '</label></li>';
      });
      h += '</ul>';
    }
    h += '</div>';
    return h;
  }
  function statusLabel(s) { return s === "obtained" ? "Obtained" : s === "in-progress" ? "In progress" : "Not started"; }

  function wireChecklists(containerId) {
    var boxes = $(containerId).querySelectorAll('.cl input[type=checkbox]');
    for (var i = 0; i < boxes.length; i++) {
      boxes[i].addEventListener("change", function (ev) {
        var t = ev.target;
        api("PUT", "/api/checklist", { kind: t.getAttribute("data-kind"), index: parseInt(t.getAttribute("data-idx"), 10), done: t.checked })
          .then(applyState).catch(function (e) { flash(e.message, "bad"); load(); });
      });
    }
  }

  /* ---------- documents tab ---------- */
  function renderDocs() {
    // kind dropdown: presets + any already-added custom kinds
    var sel = $("doc-kind");
    if (!sel.dataset.filled) {
      var opts = "";
      (ST.presets || []).forEach(function (p) { opts += '<option value="' + esc(p.kind) + '">' + esc(p.title) + '</option>'; });
      sel.innerHTML = opts;
      sel.dataset.filled = "1";
      fillDocForm(sel.value);
    }
    var board = ST.board || [];
    $("doc-empty").hidden = board.length > 0;
    $("doc-board").innerHTML = board.map(function (row) {
      return docCard(row).replace("</div>", '<div class="acts"><button class="btn ghost tiny" data-edit="' + esc(row.document.kind) + '">Edit</button><button class="btn ghost tiny" data-del="' + esc(row.document.kind) + '">Remove</button></div></div>');
    }).join("");
    wireChecklists("doc-board");
    var board2 = $("doc-board");
    board2.querySelectorAll("[data-edit]").forEach(function (b) {
      b.addEventListener("click", function () { $("doc-kind").value = b.getAttribute("data-edit"); fillDocForm(b.getAttribute("data-edit")); showTab("docs"); window.scrollTo(0, 0); });
    });
    board2.querySelectorAll("[data-del]").forEach(function (b) {
      b.addEventListener("click", function () {
        api("DELETE", "/api/document?kind=" + encodeURIComponent(b.getAttribute("data-del"))).then(function (st) { applyState(st); flash("Removed.", "ok"); }).catch(function (e) { flash(e.message, "bad"); });
      });
    });
  }

  function findDoc(kind) {
    var b = ST.board || [];
    for (var i = 0; i < b.length; i++) if (b[i].document.kind === kind) return b[i].document;
    return null;
  }
  function fillDocForm(kind) {
    var d = findDoc(kind);
    $("doc-number").value = d ? d.number : "";
    $("doc-status").value = d ? d.status : "not-started";
    $("doc-issued").value = d ? d.issuedOn : "";
    $("doc-expires").value = d ? d.expiresOn : "";
    $("doc-vault").value = d ? d.vault : "";
    $("doc-notes").value = d ? d.notes : "";
  }

  function saveDoc(ev) {
    ev.preventDefault();
    var kind = $("doc-kind").value;
    var existing = findDoc(kind);
    var preset = (ST.presets || []).filter(function (p) { return p.kind === kind; })[0] || {};
    var body = {
      kind: kind,
      title: existing ? existing.title : (preset.title || ""),
      office: existing ? existing.office : (preset.office || ""),
      blocks: existing ? existing.blocks : !!preset.blocks,
      blockBasis: existing ? existing.blockBasis : (preset.blockBasis || "owner"),
      noExpiry: existing ? existing.noExpiry : !!preset.noExpiry,
      note: existing ? existing.note : (preset.note || ""),
      number: $("doc-number").value,
      issuedOn: $("doc-issued").value,
      expiresOn: $("doc-expires").value,
      vault: $("doc-vault").value,
      status: $("doc-status").value,
      notes: $("doc-notes").value,
      checklist: existing ? existing.checklist : ((preset.checklist || []).map(function (t) { return { text: t, done: false }; }))
    };
    api("PUT", "/api/document", body).then(function (st) { applyState(st); flash("Saved.", "ok"); }).catch(function (e) { flash(e.message, "bad"); });
  }

  /* ---------- fee estimate ---------- */
  var feesInited = false;
  function renderFeesInputsOnce() {
    if (feesInited) return;
    feesInited = true;
    var e = ST.settings.estimate || {};
    (e.revenue && e.revenue.length ? e.revenue : [{}]).forEach(addRevRow);
    (e.fees && e.fees.length ? e.fees : [{}]).forEach(addFeeRow);
    $("fee-city").checked = !!e.cityAddOn;
    $("fee-barangay").checked = !!e.barangayOnly;
    $("fee-confirm").checked = !!e.ratesConfirmed;
    $("fee-due").value = e.dueOn || "";
    $("fee-paid").value = e.paidOn || "";
  }

  function classOptions(selected) {
    var o = "";
    (ST.classes || []).forEach(function (c) { o += '<option value="' + esc(c.code) + '"' + (c.code === selected ? " selected" : "") + '>' + esc(c.label) + '</option>'; });
    return o;
  }
  function ppmToPct(ppm) { return ppm ? (ppm / 10000) : ""; }

  function addRevRow(r) {
    r = r || {};
    var wrap = document.createElement("div");
    wrap.className = "line-editor rev";
    wrap.innerHTML =
      '<div class="grid">' +
      '<div class="field"><label>Label</label><div class="inp"><input type="text" class="r-label" aria-label="Revenue line label" maxlength="120" placeholder="e.g. Room receipts"></div></div>' +
      '<div class="field"><label>Class</label><select class="r-class" aria-label="Revenue line tax class">' + classOptions(r.class || "contractor") + '</select></div>' +
      '<div class="field"><label>Last year gross (₱)</label><div class="inp"><input type="text" class="r-gross" aria-label="Last year gross in pesos" inputmode="decimal" placeholder="e.g. 1,500,000"></div></div>' +
      '<div class="field"><label>Your rate % <span class="hint">blank = ceiling</span></label><div class="inp has-suf"><input type="number" class="r-rate" aria-label="Your rate percent (blank uses the Code ceiling)" min="0" max="100" step="0.001"><span class="suf">%</span></div></div>' +
      '</div>' +
      '<div class="chkrow"><label><input type="checkbox" class="r-halved"> Exporter / essential goods (half rate, s.143(c))</label>' +
      '<button type="button" class="btn ghost tiny r-del">Remove line</button></div>';
    $("fee-revenue").appendChild(wrap);
    wrap.querySelector(".r-label").value = r.label || "";
    wrap.querySelector(".r-gross").value = r.gross || "";       // server-formatted string, round-trips
    wrap.querySelector(".r-rate").value = ppmToPct(r.ratePpm);
    wrap.querySelector(".r-halved").checked = !!r.halved;
    wrap.querySelector(".r-del").addEventListener("click", function () { wrap.parentNode.removeChild(wrap); });
  }
  function addFeeRow(f) {
    f = f || {};
    var wrap = document.createElement("div");
    wrap.className = "line-editor fee";
    wrap.innerHTML =
      '<div class="grid">' +
      '<div class="field"><label>Fee</label><div class="inp"><input type="text" class="f-label" aria-label="Fee name" maxlength="120" placeholder="e.g. Fire inspection fee"></div></div>' +
      '<div class="field"><label>Amount (₱)</label><div class="inp"><input type="text" class="f-amount" aria-label="Fee amount in pesos" inputmode="decimal" placeholder="e.g. 1,200.00"></div></div>' +
      '<div class="field"><button type="button" class="btn ghost tiny f-del">Remove</button></div>' +
      '</div>';
    $("fee-fees").appendChild(wrap);
    wrap.querySelector(".f-label").value = f.label || "";
    wrap.querySelector(".f-amount").value = f.amount || "";
    wrap.querySelector(".f-del").addEventListener("click", function () { wrap.parentNode.removeChild(wrap); });
  }

  function collectEstimate() {
    var rev = [];
    document.querySelectorAll("#fee-revenue .rev").forEach(function (w) {
      var gross = w.querySelector(".r-gross").value.trim();
      var pct = w.querySelector(".r-rate").value.trim();
      if (!gross && !w.querySelector(".r-label").value.trim()) return;
      rev.push({
        label: w.querySelector(".r-label").value,
        class: w.querySelector(".r-class").value,
        gross: gross,                                   // string: the server parses it
        ratePpm: pct === "" ? 0 : Math.round(parseFloat(pct) * 10000),
        halved: w.querySelector(".r-halved").checked
      });
    });
    var fees = [];
    document.querySelectorAll("#fee-fees .fee").forEach(function (w) {
      var amt = w.querySelector(".f-amount").value.trim();
      if (!amt && !w.querySelector(".f-label").value.trim()) return;
      fees.push({ label: w.querySelector(".f-label").value, amount: amt });
    });
    return {
      revenue: rev, fees: fees,
      cityAddOn: $("fee-city").checked, barangayOnly: $("fee-barangay").checked,
      ratesConfirmed: $("fee-confirm").checked,
      dueOn: $("fee-due").value, paidOn: $("fee-paid").value
    };
  }

  function computeEstimate() {
    api("POST", "/api/estimate", collectEstimate())
      .then(function (est) { renderEstimate(est); flash("Estimate updated and saved.", "ok"); })
      .catch(function (e) { flash(e.message, "bad"); });
  }

  function renderEstimate(est) {
    if (!est) return;
    var db = $("fee-draft");
    if (est.draft) { db.className = "draft-banner"; db.textContent = "DRAFT — rates not confirmed against your ordinance. A worst-case planning figure, not a bill."; }
    else { db.className = "draft-banner clear"; db.textContent = "Confirmed against your ordinance — still an estimate; the LGU's assessment is what you pay."; }

    var rows = "";
    (est.lines || []).forEach(function (l) {
      rows += '<tr><td data-l="Line">' + esc(l.label || "(unnamed)") + '<div class="rule">' + esc(l.rule) + '</div></td>' +
        '<td class="num" data-l="Gross">' + esc(l.gross) + '</td><td class="num" data-l="Tax">' + esc(l.tax) + '</td></tr>';
    });
    rows += '<tr class="sub"><td colspan="2" data-l="">Business tax</td><td class="num" data-l="">' + esc(est.businessTax) + '</td></tr>';
    if (est.cityAddOn && est.cityAddOn !== "0.00") rows += '<tr class="sub"><td colspan="2" data-l="">City add-on (up to +50%)</td><td class="num">' + esc(est.cityAddOn) + '</td></tr>';
    (est.fees || []).forEach(function (f) {
      rows += '<tr><td colspan="2" data-l="Fee">' + esc(f.label || "(fee)") + '</td><td class="num" data-l="Amount">' + esc(f.amount) + '</td></tr>';
    });
    if (est.fees && est.fees.length) rows += '<tr class="sub"><td colspan="2">Regulatory fees</td><td class="num">' + esc(est.feesTotal) + '</td></tr>';
    rows += '<tr class="sub"><td colspan="2">Subtotal</td><td class="num">' + esc(est.subtotal) + '</td></tr>';
    if (est.late && est.late.applies) {
      rows += '<tr class="late"><td colspan="2" data-l="">Surcharge (late)</td><td class="num">' + esc(est.late.surcharge) + '</td></tr>';
      rows += '<tr class="late"><td colspan="2" data-l="">Interest (' + est.late.interestMonths + ' mo' + (est.late.capped ? ", capped" : "") + ')</td><td class="num">' + esc(est.late.interest) + '</td></tr>';
    }
    rows += '<tr class="total"><td colspan="2">Estimated total</td><td class="num">₱' + esc(est.total) + '</td></tr>';
    $("fee-table").querySelector("tbody").innerHTML = rows;

    $("fee-warns").innerHTML = (est.warnings || []).map(function (w) { return "<li>" + esc(w) + "</li>"; }).join("");
    $("fee-notes").innerHTML = (est.notes || []).map(function (n, i) { return '<li class="' + (i === 0 && est.draft ? "draft" : "") + '">' + esc(n) + "</li>"; }).join("");
    $("fee-confirm").checked = !est.draft;
  }

  /* ---------- settings ---------- */
  function renderSettings() {
    var p = ST.profile, s = ST.settings;
    $("pf-business").value = p.business || "";
    $("pf-lgu").value = p.lgu || "";
    $("pf-lgutype").value = p.lguIsCity ? "city" : "muni";
    var tsel = $("pf-type");
    if (!tsel.dataset.filled) { tsel.innerHTML = (ST.types || []).map(function (t) { return '<option value="' + esc(t.code) + '">' + esc(t.label) + '</option>'; }).join(""); tsel.dataset.filled = "1"; }
    tsel.value = p.type || "other";
    $("pf-year").value = p.priorYear || "";

    var msel = $("st-month");
    if (!msel.dataset.filled) {
      var names = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
      msel.innerHTML = names.map(function (n, i) { return '<option value="' + (i + 1) + '">' + n + '</option>'; }).join("");
      msel.dataset.filled = "1";
    }
    msel.value = s.deadlineMonth;
    $("st-day").value = s.deadlineDay;
    $("st-notice").value = s.tiers.noticeDays; $("st-warn").value = s.tiers.warnDays; $("st-urgent").value = s.tiers.urgentDays;
    $("st-surcharge").value = s.late.surchargePpm / 10000;
    $("st-interest").value = s.late.interestPpm / 10000;
    $("st-cap").value = s.late.interestCapMonths;
  }

  function saveProfile(ev) {
    ev.preventDefault();
    var body = {
      business: $("pf-business").value, lgu: $("pf-lgu").value,
      lguIsCity: $("pf-lgutype").value === "city",
      type: $("pf-type").value,
      priorYear: parseInt($("pf-year").value, 10) || 0
    };
    api("PUT", "/api/profile", body).then(function (st) { applyState(st); flash("Saved.", "ok"); }).catch(function (e) { flash(e.message, "bad"); });
  }
  function saveSettings(ev) {
    ev.preventDefault();
    var body = {
      deadlineMonth: parseInt($("st-month").value, 10),
      deadlineDay: parseInt($("st-day").value, 10),
      tiers: { noticeDays: int("st-notice"), warnDays: int("st-warn"), urgentDays: int("st-urgent") },
      late: { surchargePpm: Math.round(parseFloat($("st-surcharge").value || "0") * 10000), interestPpm: Math.round(parseFloat($("st-interest").value || "0") * 10000), interestCapMonths: int("st-cap") }
    };
    api("PUT", "/api/settings", body).then(function (st) { applyState(st); flash("Saved.", "ok"); }).catch(function (e) { flash(e.message, "bad"); });
  }
  function int(id) { return parseInt($(id).value, 10) || 0; }

  /* ---------- wiring ---------- */
  function init() {
    document.querySelectorAll(".tabs [data-tab]").forEach(function (b) {
      b.addEventListener("click", function () { clearFlash(); showTab(b.getAttribute("data-tab")); });
    });
    $("asof").addEventListener("change", load);
    $("doc-add-all").addEventListener("click", function () { api("POST", "/api/preset?all=1").then(function (st) { applyState(st); flash("Starting set added.", "ok"); }).catch(function (e) { flash(e.message, "bad"); }); });
    $("doc-kind").addEventListener("change", function () { fillDocForm($("doc-kind").value); });
    $("doc-form").addEventListener("submit", saveDoc);
    $("fee-add-rev").addEventListener("click", function () { addRevRow({}); });
    $("fee-add-fee").addEventListener("click", function () { addFeeRow({}); });
    $("fee-compute").addEventListener("click", computeEstimate);
    $("fee-confirm").addEventListener("change", computeEstimate);
    $("fee-export").addEventListener("click", function (ev) { computeEstimateThen(ev); });
    $("profile-form").addEventListener("submit", saveProfile);
    $("settings-form").addEventListener("submit", saveSettings);
    // Re-fetch when the page regains focus, so a page left open overnight shows today.
    window.addEventListener("focus", function () { if (ST) load(); });
    load();
  }
  // Save the estimate before letting the CSV download link proceed, so the file
  // matches what is on screen.
  function computeEstimateThen(ev) {
    ev.preventDefault();
    api("POST", "/api/estimate", collectEstimate()).then(function (est) { renderEstimate(est); window.location.href = "/api/estimate.csv"; }).catch(function (e) { flash(e.message, "bad"); });
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init); else init();
})();
