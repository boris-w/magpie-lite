// The Usage page's code (client.js has its markup and hooks): run after
// app.js, whose helpers and state it shares, and before start.js shows the
// first page.
let usageHidOpen = false; // the hidden agents shown under their line


function headersPanel(label, first, headers) {
  const panel = el("section", "call-body");
  const head = el("div", "call-body-head");
  const lines = [first, ...Object.keys(headers || {}).sort().flatMap((k) => headers[k].map((v) => `${k}: ${v}`))].filter(Boolean);
  head.append(el("span", "call-body-label", label), el("span", "grow"), copyBtn(lines.join("\n"), label));
  const pre = el("pre");
  pre.append(el("code", "", lines.join("\n")));
  panel.append(head, pre);
  return panel;
}

// A call's HTTP headers both ways (usrname1833 on Discord: 查看原始请求和
// 原始响应的http头, to debug what a capture would show), as the gateway
// read them out, secrets taken out: the client's, then each request magpie
// sent upstream for it and the head of its answer. Folded under the bodies
// on the Gateway page's recent calls and on Routing; open when open is.
// h is /api/gateway/call's headers, or the archive's upstream ones.
function wireHeadersView(h, open, toggle) {
  const box = el("section", "call-wire" + (open ? " open" : ""));
  const b = el("button", "text call-wire-toggle");
  b.setAttribute("aria-expanded", String(open));
  const chev = el("span", "call-chev");
  chev.append(svg(CHEV_R, 11, 1.6));
  b.append(el("span", "", t("HTTP headers")), chev);
  b.onclick = (ev) => { ev.stopPropagation(); toggle(); };
  box.append(b);
  if (!open) return box;
  box.append(wireHeadersGrid(h, true));
  return box;
}

// the panels: the client's request (when withClient), and each upstream
// request with its answer
function wireHeadersGrid(h, withClient) {
  const grid = el("div", "call-details call-wire-grid");
  if (withClient) {
    const client = headersPanel(t("From the client"), "", h.request);
    client.classList.add("call-wire-wide");
    grid.append(client);
  }
  const ups = h.upstream || [];
  if (!ups.length) grid.append(el("p", "call-wire-note", t("No request went upstream.")));
  for (const u of ups) {
    grid.append(
      headersPanel(t("Sent upstream"), `${u.method} ${u.url}`, u.request),
      headersPanel(t("Upstream response"), u.error ? u.error : `${u.proto || "HTTP"} ${u.status} · ${ledTook(u.ms)}`, u.response),
    );
  }
  if (h.more) grid.append(el("p", "call-wire-note", t("{n} more requests upstream, not kept", { n: h.more })));
  return grid;
}

// "24 hours" is the day up to now rather than since midnight (mahiro233 on
// Discord), the server's rolling window (#2075). The reader's pick of these
// is kept for the next time the page opens; picked days are not, as they
// go stale.
const PERIODS = [["today", "Today"], ["last:24h", "24 hours"], ["7d", "7 days"], ["30d", "30 days"], ["all", "All"]];
// Hours of the reader's own (eachg0 on X): the last N hours, up to now, so
// yesterday needn't be dug out of the calendar each time the date rolls
// over. The range menu sets N; the pick and N are kept on this device.
const HOURS_MAX = 720;
function periodHours(p) {
  const m = /^last:(\d+)h$/.exec(p || "");
  const n = m ? +m[1] : 0;
  return n >= 1 && n <= HOURS_MAX ? n : 0;
}
const keptPeriod = (id) => PERIODS.some(([p]) => p === id) || periodHours(id) > 0 || usagePins.includes(id);
// The Custom menu's spans, each of which can be shown as a tab beside the
// presets (iXerol on X), kept on this device. A span's days are counted
// each time it is read: a tab of This month is the month it is then, not
// the one it was pinned in. periodPin is the span the period is, while
// period is still the days it was read as (periodPinned); a period set
// any other way (a route from Routing, the tray's link) leaves it.
const PIN_TAB = "M6 2.5h4M7 2.5v4.2L5 9.5h6L9 6.7V2.5M8 9.5v4";
const QUICKS = [["yesterday", "Yesterday"], ["month", "This month"], ["lastmonth", "Last month"], ["90d", "90 days"]];
let usagePins = [], periodPin = "", periodPinned = "";
try { const v = JSON.parse(localStorage.getItem("magpie.usagePins") || "[]"); usagePins = QUICKS.map(([id]) => id).filter((id) => v.includes(id)); } catch {}
const pinOn = () => !!periodPin && period === periodPinned;
const hoursName = (n) => (n === 1 ? t("Last hour") : t("Last {n} hours", { n }));
try { const v = localStorage.getItem("magpie.usagePeriod"); if (keptPeriod(v)) period = v; } catch {}

// The reader's time zone, which magpie reads the period's days, the chart's
// hours and a picked day in: magpie web may be read from another zone than
// the computer's, whose days put a call at 9:00 in UTC+8 under 1:00 (Outvi V
// on Discord). None, and magpie reads its own.
function usageZone() {
  try { return Intl.DateTimeFormat().resolvedOptions().timeZone || ""; } catch { return ""; }
}
const usageZoneQ = () => (usageZone() ? "&tz=" + encodeURIComponent(usageZone()) : "");

// asked: the reader opened the page, so a Claude account's usage is read
// at once, by running Claude Code's own /usage, rather than when its last
// reading is due (every 5 to 15 minutes, at random, once Claude Code was used).
// The Overview's reads share one count: only the newest draws, and only for the
// period and tab the page is on, whether a pick or the timer asked for it.
let usageRead = 0;
async function loadUsage(asked, range) {
  pinNow();
  renderUsageTab();
  renderUsageEvery(); // the refresh's tooltip says what it reads on this tab
  // only the Overview shows the allowances: the page opened on another
  // tab asks no vendor, nor reads their history, beside its own read and
  // the page's way in (#4064)
  if (asked && usageTab === "usage") quotasOpened();
  // the Requests' read waiting left for another tab: the head's sum is that tab's
  if (usageTab !== "requests") ledPending(false);
  if (usageTab === "requests") return loadLedger(asked && ledger && ledgerWant === ledParams({ offset: ledOffset, limit: LED_PAGE }) ? "open" : false);
  // the figures on hand are this period's: opened again (its tab pressed
  // while on it, the Overview's tab) they stay, and are read again behind
  // them as the timer reads them, so the page neither empties nor moves
  // (jiabubu on Discord)
  if (asked && usage && usageFor === usageKey() && !$("#view-usage").classList.contains("loading")) return refreshUsage();
  renderUsageLoading();
  // a range picked reads its own figures alone: the allowances go by
  // each provider's own periods
  if (!asked && !(range && quotas)) loadQuotas();
  const p = period, k = usageKey(), read = ++usageRead;
  const next = await readOnce("usage?period=" + encodeURIComponent(p) + usageZoneQ());
  if (read !== usageRead || view !== "usage" || usageTab !== "usage" || period !== p) return;
  usage = next; usageFor = k;
  renderUsage();
}
// usageFor: the period and zone the figures on hand (usage) were read for
let usageFor = "";
const usageKey = () => period + usageZoneQ();
// A read past a moment shows as one: the refresh turns (on the Overview each
// card's with it), and nothing on the page is taken out (jiabubu on Discord)
const readingN = new WeakMap();
function usageReading(p, box) {
  let on = false;
  const tm = setTimeout(() => { on = true; readingN.set(box, (readingN.get(box) || 0) + 1); box.classList.add("reading"); }, 200);
  const done = () => {
    clearTimeout(tm);
    if (!on) return;
    const n = readingN.get(box) - 1;
    readingN.set(box, n);
    if (!n) box.classList.remove("reading");
  };
  p.then(done, done);
}
// the allowances' whole read (loadQuotas, app.js)
function quotaReading(p) {
  const b = $("#subscriptionUsage");
  if (b) usageReading(p, b);
}

// the period picker, in the page's head, for the Overview and Requests
function renderPeriod(loading) {
  const seg = $("#period");
  seg.replaceChildren();
  // the spans shown as tabs go before All; a right-click on the strip
  // picks them, as the Custom menu's pin does
  const on = pinOn() ? periodPin : period;
  for (const [id, name] of [...PERIODS.slice(0, -1), ...QUICKS.filter(([id]) => usagePins.includes(id)), PERIODS.at(-1)]) {
    const b = el("button", "opt" + (id === on ? " on" : ""), t(name));
    b.disabled = !!loading;
    if (quickSpan(id)) b.title = rangeName(quickSpan(id));
    b.onclick = () => { for (const x of seg.querySelectorAll(".opt")) x.classList.toggle("on", x === b); slide(seg, "period"); pickPeriod(id); };
    seg.append(b);
  }
  seg.oncontextmenu = (e) => { e.preventDefault(); openPins(e.target.closest(".opt") || seg); };
  // days of the reader's own (#1492): the last opt names them once picked,
  // and opens the range menu to pick them, or others
  const days = periodDays(period), range = pinOn() ? null : days;
  // hours other than the 24 the preset has name the same chip
  const hours = PERIODS.some(([id]) => id === period) ? 0 : periodHours(period);
  const b = el("button", "opt range-opt" + (range || hours ? " on" : ""));
  b.type = "button";
  b.disabled = !!loading;
  b.setAttribute("aria-haspopup", "dialog");
  b.setAttribute("aria-expanded", "false");
  b.setAttribute("aria-label", hours ? t("Hours picked: {hours}", { hours: hoursName(hours) }) : range ? t("Days picked: {days}", { days: rangeName(range) }) : t("Pick days"));
  b.append(svg("M3 4.5h10v8.5H3zM3 7h10M5.5 3v3M10.5 3v3", 12, 1.4), el("span", "", hours ? hoursName(hours) : range ? rangeName(range) : t("Custom")));
  if (range) b.title = t("Days picked: {days}", { days: rangeName(range) });
  b.onclick = () => {
    if (b.classList.contains("open")) return closeProtoMenu();
    // on a phone the strip is hidden behind the head's menu, which opens it
    const at = b.offsetParent ? b : $("#usageRangeMenu");
    openRangeMenu(at, days, hours, (from, to, id) => {
      if (usagePins.includes(id)) return pickPeriod(id);
      const picked = periodDays(from + ".." + to);
      for (const x of seg.querySelectorAll(".opt")) x.classList.toggle("on", x === b);
      b.lastChild.textContent = rangeName(picked);
      b.title = t("Days picked: {days}", { days: rangeName(picked) });
      b.setAttribute("aria-label", b.title);
      slide(seg, "period");
      pickPeriod(from + ".." + to);
    }, (n) => {
      for (const x of seg.querySelectorAll(".opt")) x.classList.toggle("on", x === b);
      b.lastChild.textContent = hoursName(n);
      slide(seg, "period");
      pickPeriod("last:" + n + "h");
    }, () => openPins(at));
  };
  seg.append(b);
  slide(seg, "period");
}

// On a phone the head's period, Sessions' range and Context's days are
// one menu, "7 days ⌄", over whichever of them the tab shows, so the tabs
// are the head's one strip there (app.css hides the strips). It follows
// that strip as each tab redraws its own, and a pick clicks the strip's
// option, so every choice keeps the one handler it has.
{
  const b = $("#usageRangeMenu");
  const strips = ["#period"].map((q) => $(q));
  const shown = () => {
    const box = strips.find((x) => !x.hidden);
    const seg = box && (box.matches(".segs") ? box : box.querySelector(".segs"));
    return seg ? [...seg.querySelectorAll(":scope > .opt")] : [];
  };
  const draw = () => {
    const opts = shown();
    b.hidden = !opts.length;
    if (!opts.length) return;
    const on = opts.find((o) => o.classList.contains("on")) || opts[0];
    b.disabled = opts.every((o) => o.disabled);
    b.replaceChildren(el("span", "", on.textContent.trim()), svg(CHEV, 11, 1.8));
  };
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    const opts = shown();
    const on = opts.findIndex((o) => o.classList.contains("on"));
    openProtoMenu(b, opts.map((o, i) => ({ v: String(i), name: o.textContent.trim(), literalName: true, note: "" })), String(on), (v) => opts[+v]?.click(), "Time range", "sess-menu");
  };
  const watch = new MutationObserver(draw);
  for (const x of strips) watch.observe(x, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ["class", "hidden", "disabled"] });
  draw();
}

function pickPeriod(id) {
  period = periodOf(id); ledDay = ""; ledOffset = 0;
  if (keptPeriod(id)) try { localStorage.setItem("magpie.usagePeriod", id); } catch {}
  // the allowances aren't read again for a range (loadUsage), but their
  // credits a day are drawn for it: drawn again now (#8876)
  if (quotas) renderQuotas(true);
  loadUsage(false, true).catch((e) => status(e.message, "err"));
}

const dayKeyOf = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
// rangeName says picked days short: "Oct 1 – Oct 7", the year only when it
// isn't this one, one day alone as itself, and the minutes an end names
// after its day: "Oct 1 09:30 – 18:00" within one day
function rangeName({ from, to, fromAt = "", toAt = "" }) {
  const year = new Date().getFullYear();
  const name = (k) => dayOfKey(k).toLocaleDateString(intlLang(), { month: "short", day: "numeric", ...(dayOfKey(k).getFullYear() !== year ? { year: "numeric" } : {}) });
  if (!fromAt && !toAt) return from === to ? name(from) : name(from) + " – " + name(to);
  const end = from === to ? toAt || "24:00" : name(to) + (toAt ? " " + toAt : "");
  return name(from) + " " + (fromAt || "00:00") + " – " + end;
}
// quickSpan: a span of the Custom menu's, as days counted now
function quickSpan(id) {
  const now = new Date();
  now.setHours(12, 0, 0, 0);
  const back = (n) => { const d = new Date(now); d.setDate(d.getDate() - n); return d; };
  const s = {
    yesterday: [back(1), back(1)],
    month: [new Date(now.getFullYear(), now.getMonth(), 1, 12), now],
    lastmonth: [new Date(now.getFullYear(), now.getMonth() - 1, 1, 12), new Date(now.getFullYear(), now.getMonth(), 0, 12)],
    "90d": [back(89), now],
  }[id];
  return s ? { from: dayKeyOf(s[0]), to: dayKeyOf(s[1]) } : null;
}
// periodOf: the period id stands for, a span shown as a tab as its days
function periodOf(id) {
  const r = usagePins.includes(id) && quickSpan(id);
  periodPin = r ? id : "";
  return (periodPinned = r ? r.from + ".." + r.to : id);
}
// pinNow: a span shown as a tab read again has its days counted again,
// a day or a month having turned over since
function pinNow() {
  if (!pinOn() || !usagePins.includes(periodPin)) return;
  const p = periodOf(periodPin);
  if (p !== period) { period = p; ledDay = ""; ledOffset = 0; }
}
if (usagePins.includes(period)) period = periodOf(period);
// openPins: which of the Custom menu's spans are tabs too. Pinning the
// span the page is on lights its tab.
function openPins(anchor) {
  openProtoMenu(anchor, QUICKS.map(([v, name]) => ({ v, name, note: "" })), [...usagePins], (ids) => {
    usagePins = ids;
    try { localStorage.setItem("magpie.usagePins", JSON.stringify(ids)); } catch {}
    if (!ids.includes(periodPin)) periodPin = "";
    const hit = !pinOn() && ids.find((id) => { const r = quickSpan(id); return period === r.from + ".." + r.to; });
    if (hit) {
      periodOf(hit);
      try { localStorage.setItem("magpie.usagePeriod", hit); } catch {}
    }
    renderPeriod($("#view-usage").classList.contains("loading"));
  }, "Show as tabs");
}
// typedTime reads a time typed into the range menu, "9:30", "0930" or "09:30",
// as "09:30"; "" when empty, null when it isn't one. The end's "24:00" is
// its day's end, which is no minute of its own.
function typedTime(v, end) {
  v = v.trim();
  if (!v || (end && /^24:?00$/.test(v))) return "";
  const m = /^([01]?\d|2[0-3]):?([0-5]\d)$/.exec(v);
  return m ? m[1].padStart(2, "0") + ":" + m[2] : null;
}
// readsNote: on an empty page, whether magpie is not yet allowed to read the
// agents' session files, the only reason Claude Code's and Codex's own calls
// (tokens, time, speed) are missing with no provider set up (simonzyzy on X).
// It asks once what the Sessions page's consent knows, and says so with the
// one button that grants it for the agents found.
async function readsNote(host) {
  return;
}

async function readsLater() {
  return;
}

// noCallsIn is what an empty page says of the period it is on
function noCallsIn(p) {
  if (periodDays(p)) return "No calls on the days picked.";
  if (periodHours(p) && p !== "last:24h") return periodHours(p) === 1 ? "No calls in the last hour." : "No calls in the last {n} hours.";
  return { today: "No calls today.", "last:24h": "No calls in the last 24 hours.", "7d": "No calls in the last 7 days.", "30d": "No calls in the last 30 days.", all: "No calls yet." }[p] || "No calls yet.";
}

// openRangeMenu is the app's own menu for picking days (#1492): a few
// spans a click away, and a month to pick the first day on, then the last.
// Days after today can't be picked. choose gets the two days, in order.
// hours is the last N hours the page is on, 0 when it is not; chooseHours
// gets N from the row at the menu's top; pins, the pin at the spans' end,
// which of them are tabs.
function openRangeMenu(anchor, current, hours, choose, chooseHours, pins) {
  closeProtoMenu();
  const today = dayKeyOf(new Date());
  let start = null; // the first day clicked, waiting for the last
  let shown = dayOfKey(current?.to || today);
  shown = new Date(shown.getFullYear(), shown.getMonth(), 1, 12);
  const box = el("div", "pop proto-menu range-menu");
  box.setAttribute("role", "dialog");
  box.setAttribute("aria-label", t("Pick days"));
  const head = el("div", "pm-head");
  const quick = el("div", "rm-quick");
  for (const [id, name] of QUICKS) {
    const r = quickSpan(id);
    const b = el("button", "rm-span" + (current && !current.fromAt && !current.toAt && current.from === r.from && current.to === r.to ? " on" : ""), t(name));
    b.type = "button";
    b.title = rangeName(r);
    b.onclick = (e) => { e.stopPropagation(); closeProtoMenu(); choose(r.from, r.to, id); };
    quick.append(b);
  }
  if (pins) {
    const pin = el("button", "rm-pin" + (usagePins.length ? " on" : ""));
    pin.type = "button";
    pin.setAttribute("aria-label", t("Show as tabs"));
    pin.setAttribute("aria-haspopup", "menu");
    pin.dataset.tt = t("Show as tabs");
    pin.append(svg(PIN_TAB, 12, 1.4));
    pin.onclick = (e) => { e.stopPropagation(); pins(); };
    quick.append(pin);
  }
  // the last N hours, up to now: N is kept on this device
  const lastH = el("label", "rm-times rm-hours");
  const hin = el("input", "rm-time");
  let keptH = 0;
  try { keptH = periodHours("last:" + localStorage.getItem("magpie.usageHours") + "h"); } catch {}
  Object.assign(hin, { type: "text", inputMode: "numeric", maxLength: 3, placeholder: "24", value: String(hours || keptH || ""), spellcheck: false, autocomplete: "off" });
  hin.setAttribute("aria-label", t("hours back"));
  hin.oninput = () => hin.removeAttribute("aria-invalid");
  hin.onkeydown = (e) => {
    if (e.key !== "Enter") return;
    e.preventDefault();
    e.stopPropagation();
    const n = periodHours("last:" + hin.value.trim() + "h");
    if (!n) return hin.setAttribute("aria-invalid", "true");
    try { localStorage.setItem("magpie.usageHours", String(n)); } catch {}
    closeProtoMenu();
    chooseHours(n);
  };
  lastH.append(svg("M8 2.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11zM8 5v3.2l2 1.3", 12, 1.4), hin, el("span", "rm-dash", t("hours back")));
  const nav = el("div", "rm-nav");
  const prev = el("button", "rm-step"), next = el("button", "rm-step"), month = el("span", "rm-month");
  prev.type = next.type = "button";
  prev.setAttribute("aria-label", t("Previous month"));
  next.setAttribute("aria-label", t("Next month"));
  prev.append(svg("M10 4 6 8l4 4", 12, 1.6));
  next.append(svg("m6 4 4 4-4 4", 12, 1.6));
  nav.append(prev, month, next);
  const grid = el("div", "rm-grid");
  grid.setAttribute("role", "grid");
  // the minutes the first day begins at and the last ends at, a whole day
  // each when left empty; Enter applies them to the days already picked
  const times = el("div", "rm-times");
  const timeIn = (v, hint, label) => {
    const i = el("input", "rm-time");
    Object.assign(i, { type: "text", inputMode: "numeric", maxLength: 5, placeholder: hint, value: v || "", spellcheck: false, autocomplete: "off" });
    i.setAttribute("aria-label", t(label));
    i.oninput = () => i.removeAttribute("aria-invalid");
    i.onkeydown = (e) => {
      if (e.key !== "Enter") return;
      e.preventDefault();
      const r = start ? null : current;
      if (r) withTimes(r.from, r.to);
    };
    return i;
  };
  const fromT = timeIn(current?.fromAt, "00:00", "Start time"), toT = timeIn(current?.toAt, "24:00", "End time");
  times.append(svg("M8 2.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11zM8 5v3.2l2 1.3", 12, 1.4), fromT, el("span", "rm-dash", "–"), toT);
  // the two days with the minutes typed, chosen; false when a time isn't
  // one or the range would end before it begins
  const withTimes = (fromDay, toDay) => {
    const a = typedTime(fromT.value, false), z = typedTime(toT.value, true);
    if (a == null) fromT.setAttribute("aria-invalid", "true");
    if (z == null) toT.setAttribute("aria-invalid", "true");
    if (a == null || z == null) return false;
    if (fromDay === toDay && z && (a || "00:00") >= z) { toT.setAttribute("aria-invalid", "true"); return false; }
    closeProtoMenu();
    choose(fromDay + (a ? "T" + a : ""), toDay + (z ? "T" + z : ""));
    return true;
  };
  box.append(head, quick, nav, grid, times);
  if (chooseHours) head.after(lastH);
  const draw = (focusDay) => {
    head.textContent = start ? t("Now the last day") : t("Pick the first day, then the last");
    month.textContent = shown.toLocaleDateString(intlLang(), { year: "numeric", month: "long" });
    next.disabled = dayKeyOf(new Date(shown.getFullYear(), shown.getMonth() + 1, 1, 12)) > today;
    const cells = [];
    // the weekdays, Monday first, as the app's weeks are
    for (let i = 0; i < 7; i++) cells.push(el("span", "rm-wd", new Date(2024, 0, 1 + i, 12).toLocaleDateString(intlLang(), { weekday: "narrow" })));
    const first = new Date(shown);
    const lead = (first.getDay() + 6) % 7;
    for (let i = 0; i < lead; i++) cells.push(el("span", "rm-pad"));
    const lo = start || current?.from, hi = start ? null : current?.to;
    for (let d = new Date(first); d.getMonth() === shown.getMonth(); d.setDate(d.getDate() + 1)) {
      const k = dayKeyOf(d);
      const b = el("button", "rm-day", String(d.getDate()));
      b.type = "button";
      b.dataset.day = k;
      b.setAttribute("aria-label", d.toLocaleDateString(intlLang(), { year: "numeric", month: "long", day: "numeric" }));
      if (k === today) b.classList.add("today");
      if (lo && (k === lo || k === hi)) b.classList.add("end");
      if (lo && hi && k > lo && k < hi) b.classList.add("in");
      b.disabled = k > today;
      b.onclick = (e) => {
        e.stopPropagation();
        if (!start) { start = k; draw(k); return; }
        const [from, to] = start <= k ? [start, k] : [k, start];
        if (!withTimes(from, to)) { start = null; draw(); }
      };
      cells.push(b);
    }
    grid.replaceChildren(...cells);
    (focusDay && grid.querySelector(`[data-day="${focusDay}"]`))?.focus({ preventScroll: true });
  };
  const turn = (by) => (e) => { e.stopPropagation(); shown = new Date(shown.getFullYear(), shown.getMonth() + by, 1, 12); draw(); };
  prev.onclick = turn(-1);
  next.onclick = turn(1);
  draw();
  document.body.append(box);
  placeMenu(box, anchor);
  anchor.classList.add("open");
  anchor.setAttribute("aria-expanded", "true");
  const scroll = (e) => { if (scrollCloses(box, e)) closeProtoMenu(); };
  // Escape closes (holdMenu); arrows walk the days, a week up or down
  const keys = (e) => {
    const at = document.activeElement?.dataset?.day;
    const by = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }[e.key];
    if (!at || !by || !box.contains(document.activeElement)) return;
    e.preventDefault(); e.stopPropagation();
    const d = dayOfKey(at);
    d.setDate(d.getDate() + by);
    const k = dayKeyOf(d);
    if (k > today) return;
    if (d.getMonth() !== shown.getMonth() || d.getFullYear() !== shown.getFullYear()) shown = new Date(d.getFullYear(), d.getMonth(), 1, 12);
    draw(k);
  };
  // the hours and the times typed in bring a phone's keyboard up: holdMenu
  // keeps the menu open for it
  holdMenu(box, anchor, keys, scroll);
  (grid.querySelector(".rm-day.end") || grid.querySelector(".rm-day.today") || quick.firstChild).focus({ preventScroll: true });
}

function renderUsageLoading() {
  const view = $("#view-usage");
  view.classList.add("loading");
  view.setAttribute("aria-busy", "true");
  renderPeriod(true);
  $("#usageCost").replaceChildren(el("span", "skeleton sk-cost"));
  // cards drawn already stay as they are: the read of the allowances that
  // goes with every load (loadQuotas) draws them again once it answers.
  // Drawn here as well, every card and curve was built twice, the first
  // time inside the click that opened the page, so its motion stuttered
  // (_hii11 on Discord)
  if (!quotas || !$("#subscriptionUsage").hasChildNodes()) renderQuotas();
  const stats = $("#stats");
  stats.classList.remove("empty");
  stats.replaceChildren();
  for (let i = 0; i < 4; i++) {
    const tile = el("div", "kpi loading-kpi");
    tile.append(el("span", "skeleton sk-number"), el("span", "skeleton sk-label"));
    stats.append(tile);
  }
  $("#chart").hidden = true;
  for (const id of ["usageAgents", "usageAgentsHid", "usageModels", "usageKeys"]) $("#" + id).hidden = true;
  // the allowances' head is renderQuotas' alone: the quotas it heads are
  // still there while the period loads (#809, Hu9956: 用量界面红框这行会延迟几秒才会出现)
  for (const h of $$("#view-usage .row-head:not(#quotaHead)")) h.hidden = true;
  $("#usageNote").textContent = "";
  $("#usageClear").hidden = true;
}

// costHead is the Usage head's sum: the cost at effective prices, or, when
// some of what it sums has no known price, how many beside it (#1856) — a
// total never reads as if those cost nothing — and with none priced, the
// count alone. note is that count in words ("" when everything was
// priced), title the tooltip.
// models, those it couldn't price ([{model, n}]), makes the note a way to
// price them (unpricedPick)
function costHead(c, note, title, models) {
  const cost = $("#usageCost");
  cost.replaceChildren();
  cost.title = "";
  if (!c && !note) return;
  if (c) cost.append(el("b", "", c));
  const s = el("span", note ? "unpriced" : "", note || t("effective prices"));
  if (note && models?.length) {
    s.classList.add("pick");
    s.setAttribute("role", "button");
    s.tabIndex = 0;
    unpricedPick(s, models);
    s.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); s.click(); } };
  }
  cost.append(s);
  cost.title = title;
}
// a request magpie sent a provider by itself to test it (SourceProbe)
const probeWhy = () => t("magpie sent this itself to test the provider (Test, Detect APIs or a model list), not for an agent. It is not counted in any total.");
const unpricedCalls = (n) => t(n === 1 ? "{n} call unpriced" : "{n} calls unpriced", { n: ledNum(n) });
const unpricedCallsWhy = (n) => n ? t(n === 1 ? "{n} call had no known price and is not counted" : "{n} calls had no known price and are not counted", { n }) : t("Estimated at effective model prices. A model's price at one provider is set in that provider's Model settings and counts over its list price");
// renderCosts redraws whatever on the Usage page shows a cost, once the
// currency changes — the numbers alone, not the page around them, so a
// click on the setting never moves anything it isn't showing (#212)
function renderCosts() {
  if (usage) renderUsage();
  if (ledger && usageTab === "requests") renderLedger();
  document.dispatchEvent(new Event("magpie-costs-changed"));
}
// sharedBalances (keyCards): the keys magpie found to read one account's
// balance (sharedBalance, the first one's name) as one card, the first's,
// with the keys it stands for (sharedKeys): mimi on Discord, a site's three
// keys each showing the account's $8.39 and its curve. Keys that read
// their own, or another account's, stay each its own.
function sharedBalances(list) {
  if (!list.some((q) => q.sharedBalance)) return list;
  const same = (a, b) => a.provider === b.provider && (a.from || "") === (b.from || "") && a.sharedBalance === b.sharedBalance;
  const out = [];
  for (const q of list) {
    if (!q.sharedBalance) { out.push(q); continue; }
    const of = list.filter((x) => x.sharedBalance && same(x, q));
    if (of[0] !== q) continue;
    out.push(of.length > 1 ? { ...q, sharedKeys: of.map((x) => x.user) } : q);
  }
  return out;
}
// balanceRepeated: q's balance is what one of these windows has left, the
// same money told twice (FrankYa25198244 on X: a relay's balance beside
// its monthly quota group's left, each with a curve; Copilot's premium
// requests, a GCP promo's credits): a window's limit less its amount, or
// a wallet window's own, at the balance's decimals and in its currency
// when both name one. One told apart (a ChatGPT account's credits, a
// ClinePass or Devin account's beside percentage limits) is no window's.
const SIGN_UNIT = { $: "USD", "¥": "CNY", "€": "EUR", "£": "GBP" };
function balanceRepeated(q, ws = q.windows) {
  const m = !q.error && !q.balanceParts?.length && (q.balance || "").match(/^([^\d-]*)(-?\d[\d,]*)(?:\.(\d+))?(\D*)$/);
  if (!m || /^\s*[kmb万亿]/i.test(m[4])) return false;
  const n = Number(m[2].replace(/,/g, "") + "." + (m[3] || 0)), near = 0.5 / 10 ** (m[3]?.length || 0) + 1e-9;
  const cur = SIGN_UNIT[(m[1] + m[4]).trim()], money = Object.values(SIGN_UNIT);
  return (ws || []).some((w) => {
    // requests left are never money (OpenRouter's free models, #4599)
    if (cur && w.unit === "requests") return false;
    const left = w.balance ?? (w.limit > 0 && !w.text && !w.unlimited ? w.limit - (w.amount || 0) : NaN);
    return Math.abs(left - n) <= near && (!cur || !money.includes(w.unit) || w.unit === cur);
  });
}
// withoutRepeat: the card as drawn less such a balance, its row and its
// curve, its windows saying it; the Overview's, the panel's and the
// table's alike. Only what is shown: routing, keys' sums on Providers and
// the balance's history keep it. repeats keeps the card's kind for its
// hide menu (cardHideKind)
const withoutRepeat = (q, ws) => balanceRepeated(q, ws)
  ? { ...q, windows: q.windows || [], balance: "", balanceSplit: null, balanceTrend: null, repeats: q.balance } : q;
// keyCards (renderQuotas, the panel's and the table's) puts a key's balance on its plan's card (#1658); a failed one
// keeps its own. balanceCard is its id, for the menu bar.
function keyCards(list) {
  list = sharedBalances(list);
  const plan = (q) => q.windows?.length && !q.balance && !q.error;
  const bal = (q) => q.balance && !q.windows?.length && !q.plan;
  const merged = new Map(), gone = new Set();
  for (const p of list) {
    if (!plan(p)) continue;
    const of = list.filter((b) => b.provider === p.provider && (b.from || "") === (p.from || "") && bal(b));
    // a key's by its fingerprint: two keys can be named alike (#9103)
    const b = of.find((x) => p.user && (p.key && x.key ? x.key === p.key : x.user === p.user))
      || (!p.user && of.length === 1 && list.filter((x) => x.provider === p.provider && plan(x)).length === 1 ? of[0] : null);
    if (!b || b.error || b.asOf || gone.has(b)) continue;
    gone.add(b);
    merged.set(p, { ...p, balance: b.balance, balanceParts: b.balanceParts, balanceSplit: b.balanceSplit, balanceTrend: b.balanceTrend, balanceCard: trayCardID(b) });
  }
  return (gone.size ? list.filter((q) => !gone.has(q)).map((q) => merged.get(q) || q) : list).map((q) => withoutRepeat(q));
}
// beside such a card's key, how many more keys its balance is for, and on
// hover which
function sharedKeysNote(q) {
  const n = q.sharedKeys.length - 1;
  const s = el("span", "quota-of quota-shared", t(n === 1 ? "+1 key" : "+{n} keys", { n }));
  s.title = t("One balance for the account these keys share: {keys}", { keys: q.sharedKeys.join(", ") });
  return s;
}
// keysSum: the keys' balances added up, written as theirs are ("$12.50"),
// when each is one amount in the same currency; "" otherwise
function keysSum(subs) {
  let total = 0, unit = null;
  for (const q of subs) {
    const m = !q.error && !q.balanceParts?.length && (q.balance || "").match(/^([^\d-]*)(-?\d[\d,]*(?:\.\d+)?)(\D*)$/);
    if (!m) return "";
    const u = m[1] + "|" + m[3];
    if (unit != null && u !== unit) return "";
    unit = u;
    total += Number(m[2].replace(/,/g, ""));
  }
  return balanceAmount(subs[0], total);
}
// A key's balance, as Usage last read it, beside the row's models (lyj1115
// on X: found, but shown on Usage only); several keys' added up as Usage's
// card adds them, else the key in use's.
function rowBalance(p) {
  const cards = sharedBalances((quotas || []).filter((q) => q.provider === p.id && !q.from && q.balance && !q.error));
  if (cards.length < 2) return cards[0]?.balance || "";
  const on = p.keyList?.find((k) => k.active), own = on && cards.find((q) => q.key ? q.key === on.id : q.user === keyShown(on));
  return keysSum(cards) || own?.balance || "";
}
// markBalances puts it on the rows drawn, after the list or a read of
// Usage's (app.js)
function markBalances() {
  const byId = new Map((providers?.providers || []).map((p) => [p.id, p]));
  for (const row of document.querySelectorAll(PV_ROWS + "[data-id]")) {
    const sub = row.querySelector(".who > .sub"), p = byId.get(row.dataset.id);
    if (!sub || !p) continue;
    const amount = rowBalance(p), had = sub.querySelector(":scope > .pv-bal");
    if (had?.dataset.amount === amount) continue;
    had?.remove();
    if (!amount) continue;
    const b = el("span", "pv-bal", " · " + amount);
    b.title = t("Balance") + " " + amount;
    b.dataset.amount = amount;
    sub.append(b);
  }
}

// the keys' sum's tooltip: an account several keys share counted once
function keysSumTip(subs) {
  return subs.some((q) => q.sharedKeys) ? t("The balances added up, each account's once") : t("The {n} keys' balances added up", { n: subs.length });
}
// quotaWho is how an account's card names it (#1515): by the name the user
// gave it, the account beside it, else the account; and the key plan it
// stands in for (seat) when that isn't already its name. A team's GLM
// seats read as the user tells them apart, not as 31****36@qq.com.
function quotaWho(q) {
  const out = [];
  // a key's card: the key as it is shown now (its name, the user's own,
  // else its mask), a rename since the card was read too
  const ks = q.key && !q.from ? quotaShown(q) : null;
  if (ks && (ks.own || !q.alias)) {
    const u = el("span", "user" + (ks.own ? " own-name" : ""), ks.text);
    u.title = ks.text;
    out.push(u);
  } else if (q.alias) {
    const a = el("span", "user quota-alias" + (q.named ? " own-name" : ""), q.alias);
    a.title = q.user ? q.alias + " · " + q.user : q.alias;
    out.push(a);
    if (q.user) {
      const u = el("span", "quota-of", q.user);
      u.title = q.user;
      out.push(u);
    }
  } else if (q.user) {
    const u = el("span", "user", q.user);
    u.title = q.user;
    out.push(u);
  }
  if (q.seat && q.seat !== q.alias) {
    const s = el("span", "quota-seat", "≡ " + q.seat);
    s.title = t("The same seat as the key plan {name}, shown once, on this account's card", { name: q.seat });
    out.push(s);
  } else if (q.seat) out[0].title += "\n" + t("The same seat as the key plan {name}, shown once, on this account's card", { name: q.seat });
  if (q.sharedKeys) out.push(sharedKeysNote(q));
  // a key's own name hides nothing to show
  if ((q.user || q.alias) && !(ks?.own && ks.text !== q.alias)) out.push(hideAccounts.eye(q.user || q.alias, q.provider));
  return out;
}


function ownCalls(n) {
  return t("{n} by magpie itself", { n: fmtN(n) });
}
// quotaReadings: a line's last eight readings, newest first, each what was
// left and when it was read (#802), a line each, ↻ where the window
// started again; for its legend key's title
function quotaReadings(l, now) {
  const pts = l.points.slice(-8);
  return pts.map((p, i) => (i > 0 && quotaCycleBreak(pts[i - 1], p) ? "↻ " : "") + Math.round(p.left) + "% · " + quotaTimeText(p.at, now)).reverse();
}
// Keep the last date and as many earlier dates as fit, without clipping their
// text. Visibility keeps each label aligned to its bar; resizing restores them.
function fitChartLabels() {
  const narrow = web && matchMedia("(max-width: 760px), (pointer: coarse) and (max-width: 1024px)").matches;
  for (const labels of document.querySelectorAll(".chart .labels")) {
    const spans = [...labels.children];
    for (const span of spans) span.style.visibility = "";
    if (!narrow || !labels.offsetWidth) continue;
    const box = labels.getBoundingClientRect();
    let right = box.right + 8;
    for (const span of spans.reverse()) {
      if (!span.textContent) continue;
      const range = document.createRange();
      range.selectNodeContents(span);
      const r = range.getBoundingClientRect();
      if (r.right + 8 > right + 1 || r.left < box.left - 1) span.style.visibility = "hidden";
      else right = r.left;
    }
  }
}
new ResizeObserver(fitChartLabels).observe($("#view-usage"));

// The allowances' cards come in at different times, each vendor's read
// and the curves' history apart, and each one drawn grows the page above
// what's below it (liuzhengdong99 on X: 滑到上面看某张卡片，视图会被拽回下面).
// The Overview keeps where the reader is on what they read: the card, or
// the part of the page under the cards, nearest the view's top, found again
// by its data-key once the cards are drawn anew (keepInView in app.js). At
// the page's top, while the cards are arranged by hand (unpin in app.js),
// or on another tab, nothing is kept and the browser's own anchoring is
// left as it was.
keepInView($("#view-usage"), () => {
  const v = $("#view-usage"), pane = $("#usagePane");
  if (pane.hidden || !pane.offsetParent || usageArranging) return null;
  // the highest that starts in sight, else the one cut by the view's top
  const top = v.getBoundingClientRect().top, foot = top + v.clientHeight;
  let best = null, at = Infinity, cut = null;
  for (const n of [...$("#subscriptionUsage").children, ...[...pane.children].filter((c) => c.id !== "subscriptionUsage")]) {
    if (!n.offsetParent) continue;
    const r = n.getBoundingClientRect();
    if (r.bottom <= top + 1 || !r.height || r.top >= foot) continue;
    if (r.top >= top - 0.5) { if (r.top < at) { at = r.top; best = n; } } else if (!cut || r.top > cut.getBoundingClientRect().top) cut = n;
  }
  return best || cut;
}, true);

// The Overview's lists — Agents, Models, Accounts, Gateway keys — each fold
// away under their heading (#2378: 日常看账号维度较多，都要拉到最底下), and
// stay folded across a reload (magpie.usageFolded, the folded ones' names).
let usageFolded = new Set();
try { usageFolded = new Set(JSON.parse(localStorage.getItem("magpie.usageFolded") || "[]")); } catch {}
const USAGE_FOLDS = { agents: ["usageAgents", "usageAgentsHid"], models: ["usageModels"], accounts: ["usageAccounts"], keys: ["usageKeys"] };
const USAGE_FOLD_TITLES = {
  agents: ["Show the agents", "Fold the agents away"],
  models: ["Show the models", "Fold the models away"],
  accounts: ["Show the accounts", "Fold the accounts away"],
  keys: ["Show the gateway keys", "Fold the gateway keys away"],
};
function mountUsageFolds() {
  // how the allowances are shown, and their alerts, are set in
  // Settings › Allowances
  const toSet = $("#usageToSet");
  if (toSet) toSet.onclick = (e) => openSettingsAt(e, "usage", "#quotaLeftRow");
  for (const b of $$("#usagePane .row-head .fold[data-fold]")) {
    b.append(svg(CHEV_R, 11, 1.6));
    b.after(el("span", "grow us-sort-gap"), usageSortPick(b.dataset.fold));
    b.onclick = () => {
      const id = b.dataset.fold;
      if (usageFolded.has(id)) usageFolded.delete(id); else usageFolded.add(id);
      try { localStorage.setItem("magpie.usageFolded", JSON.stringify([...usageFolded])); } catch {}
      showUsageFolds();
      backToReader($("#view-usage"));
    };
  }
  showUsageFolds();
}
// a folded list is out of sight by its class, so the page's own hidden
// (no calls, no accounts) is left as it is
function showUsageFolds() {
  for (const b of $$("#usagePane .row-head .fold[data-fold]")) {
    const id = b.dataset.fold, folded = usageFolded.has(id);
    b.setAttribute("aria-expanded", String(!folded));
    b.title = t(USAGE_FOLD_TITLES[id][folded ? 0 : 1]);
    // a folded list has nothing to order
    const pick = b.parentElement.querySelector(".us-sort");
    if (pick) pick.hidden = folded;
    for (const box of USAGE_FOLDS[id]) $("#" + box)?.classList.toggle("folded", folded);
  }
}

// The Overview's lists are a ranking (onducoder on X: 能为 agent、模型、
// 网关密钥、账号的消耗量增加一个排序): most tokens first, as the server
// sends them, or by cost, by calls or by name, a pick at the right of each
// list's heading, kept across a reload (magpie.usageSort, a list's name to
// its order). Tokens count as the tokens tile counts them, the cache in or
// out; an unpriced row's cost is unknown and goes last by cost.
const USAGE_SORTS = [["tokens", "Tokens"], ["cost", "Cost"], ["calls", "Calls"], ["name", "Name"]];
let usageSort = {};
try { usageSort = JSON.parse(localStorage.getItem("magpie.usageSort") || "{}") || {}; } catch {}
const usageSortOf = (id) => USAGE_SORTS.some(([v]) => v === usageSort[id]) ? usageSort[id] : "tokens";
function usageSorted(groups, id) {
  const by = usageSortOf(id);
  // the server sends each list most tokens first (cache left out)
  if (by === "tokens" && !usageWithCache) return groups;
  const name =(g) => g.name || g.id || "";
  const cost = (g) => typeof g.cost === "number" && !(g.unpriced && !g.cost) ? g.cost : -1;
  const key = { tokens: (g) => usageTokens(g), cost, calls: (g) => g.calls || 0 }[by];
  return [...groups].sort((a, b) => {
    if (by === "name") return !a.name - !b.name || name(a).localeCompare(name(b), intlLang(), { numeric: true, sensitivity: "base" });
    return key(b) - key(a) || usageTokens(b) - usageTokens(a) || (b.calls || 0) - (a.calls || 0);
  });
}
function usageSortPick(id) {
  const b = el("button", "us-sort");
  b.type = "button";
  b.dataset.sort = id;
  b.setAttribute("aria-haspopup", "menu");
  const paint = () => {
    const by = usageSortOf(id);
    b.replaceChildren(el("span", "", t(USAGE_SORTS.find(([v]) => v === by)[1])), svg(CHEV, 10, 1.6));
  };
  paint();
  b.title = t("Order this list");
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    openProtoMenu(b, USAGE_SORTS.map(([v, name]) => ({ v, name, note: "" })), usageSortOf(id), (v) => {
      if (v === "tokens") delete usageSort[id]; else usageSort[id] = v;
      try { localStorage.setItem("magpie.usageSort", JSON.stringify(usageSort)); } catch {}
      paint();
      if (usage) renderUsage();
    }, "Order by", "sess-menu", "right");
  };
  return b;
}

// usageParts: a line of counts, each kept whole in a span of its own and
// " · " between them, where the line may wrap ("{a} in · {b} out" is two)
function usageParts(texts) {
  const out = [];
  for (const x of texts.flatMap((s) => s.split(" · "))) out.push(...(out.length ? [" · "] : []), el("span", "", x));
  return out;
}

// The Usage pages' token totals count what went in and out; the cache's
// tokens, read and written, can be counted in them too (#2378), as the
// Requests tab's total always has them — the Overview's tiles, chart and
// lists and, since #2591, the Sessions tab's alike. Kept as the reader
// left it (magpie.usageWithCache).
let usageWithCache = false;
try { usageWithCache = localStorage.getItem("magpie.usageWithCache") === "1"; } catch {}
const cacheOf = (x) => (x.cache_read || 0) + (x.cache_write || 0);
const usageTokens = (x) => tokensOf(x) + (usageWithCache ? cacheOf(x) : 0);
// the tokens tile's label: a pop-up of the two ways to count
function usageTokensPick() {
  const b = el("button", "kpi-pick");
  b.type = "button";
  b.setAttribute("aria-haspopup", "menu");
  b.append(el("span", "", t(usageWithCache ? "tokens with cache" : "tokens")), svg(CHEV, 10, 1.6));
  b.title = t("Count the cache's tokens in the totals, or leave them out");
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    openProtoMenu(b, [
      { v: "", name: "Without cache", note: "Input and output" },
      { v: "1", name: "With cache", note: "Cache read and written counted too" },
    ], usageWithCache ? "1" : "", (v) => {
      usageWithCache = v === "1";
      try { localStorage.setItem("magpie.usageWithCache", usageWithCache ? "1" : "0"); } catch {}
      // the tab it was picked on follows; the pick lives on the Overview's
      // and the Sessions tab's tokens tiles (#2591)
      (renderUsage)();
      // and the account cards' whole-window estimates (holdsLine)
      if (quotas) renderQuotas();
    }, "Token totals", "sess-menu");
  };
  return b;
}

// holdsLine: a window's whole (WindowHolds), how in its tooltip. With a
// baseCost (#5861, no long-context premium) its figure switches every card.
let holdsBase = kept("holdsBase", false);
// an estimate's cost, whole from 100 up: its cents would claim a precision
// the estimate hasn't
const wholeCost = (c, prov) => fmtCost({ cost: c }, prov).replace(/\d{3,}\.\d+/, (n) => Math.round(n));
function holdsCostText(h, prov) {
  const c = wholeCost(holdsBase ? h.baseCost : h.cost, prov);
  return holdsBase ? t("≈ {cost} base", { cost: c }) : t("≈ {cost} API", { cost: c });
}
function holdsLine(h, prov) {
  const cost = (c) => wholeCost(c, prov);
  const line = el("span", "quota-holds");
  // its API price, unless Settings' card details leave it off (cardHide);
  // the tooltip still says it
  const priced = h.priced && !cardHide.includes("cost");
  const r = h.routed || {};
  // with the tokens tiles' "with cache" pick, the cache's tokens, read and
  // written, scaled by the same share used (Anotiaww on X)
  const cache = usageWithCache && h.used > 0 ? Math.round(((r.cacheRead || 0) + (r.cacheWrite || 0)) * 100 / h.used) : 0;
  const tokens = fmtN(h.tokens + cache);
  line.append(el("span", "", t(usageWithCache ? "Whole ≈ {n} tokens with cache" : "Whole ≈ {n} tokens", { n: tokens }) + (priced ? " ·" : "")));
  const two = priced && h.baseCost > 0;
  if (two) {
    const b = el("button", "quota-holds-cost", holdsCostText(h, prov));
    b.type = "button";
    b._holds = h;
    b._prov = prov;
    b.onclick = (e) => {
      e.preventDefault();
      e.stopPropagation();
      holdsBase = !holdsBase;
      keep("holdsBase", holdsBase);
      for (const o of document.querySelectorAll(".quota-holds-cost")) if (o._holds) o.textContent = holdsCostText(o._holds, o._prov);
    };
    line.append(" ", b);
  } else if (priced) line.append(" ", el("span", "", "≈ " + cost(h.cost)));
  // the last figure told before the window ran out, kept once its calls
  // may have been paid from credits or a bonus instead (Norethcy on X),
  // says when it was reckoned
  if (h.asOf) {
    const last = line.lastChild;
    if (last.nodeType === 1 && last.tagName === "SPAN") last.textContent += " ·";
    else line.append(" ·");
    line.append(" ", el("span", "", t("as of {at}", { at: quotaCycleDate(h.asOf) })));
  }
  line.title = [
    ...(h.asOf ? [t("Reckoned {at}, before the window ran out: calls since may have been paid from credits, a bonus or extra usage, so they aren't in it", { at: quotaCycleDate(h.asOf) })] : []),
    usageWithCache ? (h.priced ? t("The whole window ≈ {tokens} tokens, cache read and written included, ≈ {cost} at API list prices", { tokens, cost: cost(h.cost) })
      : t("The whole window ≈ {tokens} tokens, cache read and written included; some of its models have no API price", { tokens }))
      : h.priced ? t("The whole window ≈ {tokens} tokens of input and output, ≈ {cost} at API list prices", { tokens, cost: cost(h.cost) })
      : t("The whole window ≈ {tokens} tokens of input and output; some of its models have no API price", { tokens }),
    ...(two ? [
      t("≈ {cost} at base rates, without long-context premiums: for comparing cycles", { cost: cost(h.baseCost) }),
      t("Neither is an official dollar allowance or a fixed quota; click the figure to switch"),
    ] : []),
    t("Reckoned from what magpie routed through this account in this window: {tokens} tokens in {calls} calls, {cache} cache reads, over the {used} the vendor says is used", { tokens: fmtN(r.tokens || 0), calls: r.calls || 0, cache: fmtN(r.cacheRead || 0), used: Math.round(h.used) + "%" }),
    t("Only magpie's calls are counted: if this account is also used elsewhere, this reads low"),
    t("A heavier model fills a window sooner: this holds for the models used so far"),
  ].join("\n");
  return line;
}

// holdsWhy: why a whole isn't told (provider.Holds*); one not listed says nothing.
const holdsWhy = {
  low: () => t("Under {n}% of it is used: a rounded share that small is too coarse to scale up", { n: 5 }),
  clock: () => t("Its reset time isn't known, so neither is when it began"),
  span: () => t("How long it runs isn't known, so neither is when it began"),
  log: () => t("It began before magpie's request log, so some of its calls weren't seen"),
  none: () => t("magpie hasn't routed a call through this account in it yet"),
  credits: () => t("A call in it may have been paid from credits or extra usage, not from the window"),
};
// holdsUnknownLine: a window whose whole the server couldn't reckon
// (#2045): "not enough data", muted, and why in its tooltip, where it said
// nothing before and a reader couldn't tell a gap from a fault.
function holdsUnknownLine(why) {
  const line = el("span", "quota-holds-why", t("Whole: not enough data"));
  line.title = t("The whole window can't be estimated from magpie's calls yet") + "\n" + holdsWhy[why]();
  return line;
}

// magpie's own requests (#1839): the ones it made by itself, not an agent —
// a routing group's classifier, a web search, an image description — which
// go to the same keys and accounts as the agents' and count against them,
// told apart wherever usage is shown: a mark on magpie's rows, and how many
// of a model's, a key's or an account's calls were its own. Only usage
// says them (here and ownline.js), and this file is loaded beside app.js in
// every window, so they live with it, out of the core's budget.
function ownWhy() {
  return t("Requests magpie made by itself, not an agent: a routing group's classifier, a web search, an image description, or the Plugins page's and the Library's listings translated. They count against the key or account like any other request.");
}
// ownAsk: what one of magpie's own requests was for, and the setting that
// picks its model or turns it off, null for an agent's. freefcw on X saw a
// request under Magpie's own requests translating the listings and asked
// what it was and where to turn it off: Settings › Models › Advanced ›
// Translation, which nothing on it named. r is a route or a ledger row:
// its kind is the one callKind tagged it with (the magpie-*/1
// User-Agents), and Magpie Memory's requests are agent "memory"'s.
// [Settings' tab, its row, the words after Settings › Models]
const OWN_ASKS = {
  translate: ["models", "#translateRow", "Advanced", "Translation"],
  group_draft: ["models", "#groupDraftRow", "Advanced", "Group drafting"],
  vision: ["models", "#visionRow", "Image recognition"],
  web_search: ["models", "#searcherRow", "Web search"],
  web_fetch: ["models", "#searchReaderRow", "Web search", "Advanced", "Read pages with"],
};
function ownAsk(r) {
  // a page whose feature is switched off has no link
  const page = (v, name, then) => {
    const nav = $(`#nav button[data-view="${v}"]`);
    return nav ? { name, where: [nav.textContent.trim()], go: async () => { jumpFrom(v); if (await show(v) !== false) then?.(); } } : { name, where: [] };
  };
  // Magpie Memory's own: its name stands for the agent's id
  if (r?.agent === "memory") return { ...page("library", t("Memory"), () => magpie.call("library", "memory")), agent: true };
  if (!r?.kind || !/^magpie($|-)/.test(r.agent || "")) return null;
  const name = Object.hasOwn(REQUEST_KINDS, r.kind) ? t(REQUEST_KINDS[r.kind].name) : r.kind;
  // a group's classifier and review are set in its editor
  if (r.kind === "routing" || r.kind === "group_review") return page("groups", name);
  const a = OWN_ASKS[r.kind];
  return a ? { name, where: [t("Settings"), t("Models"), ...a.slice(2).map((w) => t(w))], go: (e) => openSettingsAt(e, a[0], a[1]) } : { name, where: [] };
}
// ownAskLink: the link to that setting, or null
function ownAskLink(own, cls) {
  if (!own?.where.length) return null;
  const b = el("button", "link " + (cls || ""), own.where.join(" › "));
  b.type = "button";
  b.title = t("Where its model is picked or it is turned off");
  b.onclick = (e) => { e.stopPropagation(); own.go(e); };
  return b;
}
// ownFoot: the context window's foot for one of magpie's own requests, null
// for an agent's: its feature's name put into the crumbs cr (for Magpie
// Memory's, in place of the agent), and the link to its setting
function ownFoot(r, cr) {
  const own = ownAsk(r);
  if (!own) return null;
  if (own.agent) cr[0] = own.name;
  else if (!cr.includes(own.name)) cr.splice(1, 0, own.name);
  return { link: ownAskLink(own, "ctx-own") };
}
window.ownAsk = ownAsk;
window.ownAskLink = ownAskLink;
window.ownFoot = ownFoot;
function ownBadge() {
  const b = el("span", "own-badge", t("magpie's own"));
  b.title = ownWhy();
  return b;
}

// The Agents list folds the clients that are small and idle into one
// Other row (WJaunita45604 on X: dozens of randomly named test clients of
// ~10K tokens each, every one a row laid out again at each refresh, slowed
// the page down). A client folds when it is past the 5 with the most
// tokens, under 1% of the period's tokens, and either has made no call in
// the last 3 days or is past the top 20; two or more fold, or none do.
// Their sum is the Other row's, so every total stays exact.
const USAGE_FOLD_TOP = 5, USAGE_FOLD_LONG = 20, USAGE_FOLD_SHARE = 0.01, USAGE_FOLD_IDLE = 3 * 864e5;
const USAGE_OTHER_PAGE = 100;
let usageOtherOpen = false, usageOtherShown = USAGE_OTHER_PAGE;
function usageFoldAgents(groups, total, now = Date.now()) {
  const rank = new Map([...groups].sort((a, b) => usageTokens(b) - usageTokens(a)).map((g, i) => [g, i]));
  const idle = (g) => {
    const at = Date.parse(g.last || "");
    return at > 0 && now - at >= USAGE_FOLD_IDLE;
  };
  const folds = (g) => {
    const i = rank.get(g);
    return i >= USAGE_FOLD_TOP && usageTokens(g) < USAGE_FOLD_SHARE * total && (i >= USAGE_FOLD_LONG || idle(g));
  };
  const folded = groups.filter(folds);
  if (folded.length < 2) return { kept: groups, folded: [] };
  return { kept: groups.filter((g) => !folds(g)), folded };
}
// a sum's histograms of its replies' own speeds and floors (usage.Rates)
// with another's counted in, for a row that adds rows up
function ledRatesPlus(a = {}, b) {
  const out = { s: { ...a.s }, f: { ...a.f } };
  for (const k in out) for (const bin in b[k]) out[k][bin] = (out[k][bin] || 0) + b[k][bin];
  return out;
}
// usageSum adds groups' counts up, as one group
function usageSum(groups) {
  const add = (s, g) => {
    for (const [k, v] of Object.entries(g)) {
      if (typeof v === "number") s[k] = (s[k] || 0) + v;
      else if (k === "own" && v) s.own = add(s.own || {}, v);
      // the speeds' histograms too: Other's speed is the median of all its
      // replies, not of their medians (#8806)
      else if (k === "rates" && v) s.rates = ledRatesPlus(s.rates, v);
    }
    return s;
  };
  return groups.reduce(add, {});
}

function renderUsage() {
  const u = usage;
  const view = $("#view-usage");
  redrawSpendCards();
  showUsageFolds();
  view.classList.remove("loading");
  view.removeAttribute("aria-busy");
  renderPeriod();
  costHead(fmtCost(u), u.unpriced ? unpricedCalls(u.unpriced) : "", unpricedCallsWhy(u.unpriced), (u.models || []).filter((g) => g.unpriced && (g.asked || g.model)).map((g) => ({ model: g.asked || g.model, n: usageTokens(g) })));

  const stats = $("#stats");
  stats.replaceChildren();
  const empty = !u.calls;
  // an empty period says the same itself, beside why it is empty
  $("#chart").hidden = empty;
  for (const id of ["usageAgents", "usageModels"]) $("#" + id).hidden = empty;
  if (empty) $("#usageAgentsHid").hidden = true;
  for (const h of $$("#view-usage .row-head:not(#quotaHead)")) h.hidden = empty;
  $("#usageKeysHead").hidden = $("#usageKeys").hidden = empty || !u.callerKeys?.length;
  // each subscription account's share, by the account that answered (#557)
  $("#usageAccountsHead").hidden = $("#usageAccounts").hidden = empty || !u.accounts?.length;
  if (empty) {
    stats.classList.add("empty");
    const none = noCallsIn(period);
    stats.append(el("div", "none", t(none, { n: periodHours(period) }) + " " + t("Calls through magpie are counted here. Agents' own calls are under Requests › not through magpie.")));
    readsNote(stats);
    $("#usageNote").textContent = "";
    $("#usageClear").hidden = true;
    return;
  }
  stats.classList.remove("empty");
  const tile = (n, label, sub, title) => {
    const t = el("div", "kpi");
    if (title) t.title = title;
    t.append(el("b", "", n), typeof label === "string" ? el("span", "", label) : label);
    // a line in parts keeps each whole, wrapping between them rather than
    // cutting the last off
    if (Array.isArray(sub)) {
      const s = el("small", "parts");
      s.append(...usageParts(sub));
      t.append(s);
    } else if (sub) t.append(el("small", "", sub));
    stats.append(t);
  };
  tile(fmtN(usageTokens(u)), usageTokensPick(), [t("{a} in · {b} out", { a: fmtN(u.input), b: fmtN(u.output) }), ...(usageWithCache && cacheOf(u) ? [t("{a} cache", { a: fmtN(cacheOf(u)) })] : [])]);
  // cache reads are billed at a fraction of input, so how much of the prompt
  // came from cache is the number that explains the bill; input here already
  // excludes the cached tokens, read and written (the gateway subtracts
  // them), so what was written counts in the prompt too: left out, a prompt
  // written to the cache again at every turn showed a rate near 100%. The
  // written count is secondary and only fits in the tooltip.
  // a vendor that counts no cache (cache_unknown) is left out (#3464)
  const hitRate = cacheHitOf(u);
  const hit = u.cache_read && hitRate !== null ? t("hit rate {p}", { p: hitPct(hitRate) }) : "";
  tile(fmtN(u.cache_read), t("cache read"), hit, tipOf(hit && cacheHitTip(u), u.cache_write ? t("{n} written", { n: fmtN(u.cache_write) }) + cacheTTLs(u, fmtN) : ""));
  tile(fmtN(u.reasoning), t("reasoning"), t("inside output"));
  tile(String(u.calls), t(u.calls === 1 ? "call" : "calls"), [u.credited ? ledCredits(u).textContent : "", u.errors ? t("{n} failed", { n: u.errors }) : "", u.retried ? t("{n} answered on a retry", { n: u.retried }) : "", u.canceled ? t("{n} canceled", { n: u.canceled }) : "", u.unpriced ? unpricedCalls(u.unpriced) : ""].filter(Boolean).join(" · "), u.unpriced ? unpricedCallsWhy(u.unpriced) : "");

  // the timeline: one bar per hour, day or week; output sits on top of input
  const chart = $("#chart");
  chart.replaceChildren();
  const bars = el("div", "bars");
  const peak = Math.max(1, ...u.series.map(usageTokens));
  const labels = el("div", "labels");
  const n = u.series.length;
  const every = n <= 8 ? 1 : n <= 31 ? Math.ceil(n / 6) : Math.ceil(n / 5);
  // the day in the reader's language (the label comes as "Sep 5" in every one)
  const dayOf = (p) => u.bucket === "hour" || !p.time ? p.label : new Date(p.time).toLocaleDateString(intlLang(), { month: "short", day: "numeric" });
  u.series.forEach((p, i) => {
    const b = el("div", "bar");
    const inp = el("i", "in"), out = el("i", "out");
    // counted with the cache, its tokens are in the prompt's part
    inp.style.height = (100 * (usageTokens(p) - p.output) / peak).toFixed(1) + "%";
    out.style.height = (100 * p.output / peak).toFixed(1) + "%";
    b.append(out, inp);
    const when = u.bucket === "hour" ? `${p.label}:00` : u.bucket === "week" ? t("week of {label}", { label: dayOf(p) }) : dayOf(p);
    b.title = p.calls ? t(p.calls === 1 ? "{when} · {tokens} tokens · {n} call" : "{when} · {tokens} tokens · {n} calls", { when, tokens: fmtN(usageTokens(p)), n: p.calls }) + (fmtCost(p) ? " · " + fmtCost(p) : "") : t("{when} · nothing", { when });
    bars.append(b);
    const last = i === n - 1 && (n - 1) % every >= every / 2;
    labels.append(el("span", "", i % every === 0 || last ? dayOf(p) : ""));
  });
  chart.append(el("div", "peak", fmtN(peak)), bars, labels);
  fitChartLabels();

  const total = Math.max(1, usageTokens(u));
  // list draws a list's rows anew; more adds what follows them while the
  // logos drawn before are still kept
  const list = (id, groups, act, more) => {
    const box = typeof id === "string" ? $("#" + id) : id;
    keepIcons(box); // a logo made again blinks (keepIcons)
    box.replaceChildren();
    for (const g of groups) box.append(row(id, g, act));
    if (more) more(box);
    keptIcons = null;
    return box;
  };
  // a model's or an account's cache read for under half of its prompt,
  // over five calls or more, is drawn red (KaCli on Discord): a provider
  // whose cache works reads most of an agent's prompt back, so under half
  // is a cache that isn't working, and the prompt is billed in full. Fewer
  // calls are a conversation's first turns, which only write it. A
  // decision model's (System One's) short asks are left out: they are
  // meant to be cached little
  const lowHit = (id, g, h) => {
    if (h >= 0.5 || g.calls < 5 || id !== "usageModels" && id !== "usageAccounts") return false;
    const p = provById(g.provider);
    return !p || !(decideOnly(p) || g.model && decidesModel(p, g.model));
  };
  const row = (id, g, act) => {
    const r = el("div", "row stat");
    r.dataset.id = g.id || "";
    r.append(icon(g.icon || "generic"));
    const who = el("div", "who");
    // a gateway key's name is the user's own label (own-name), not an
    // account Hide accounts hides
    // so is the name the user gave an account (Name is AccountShownOf)
    const own = id === "usageKeys" || id === "usageAccounts" && !!g.account && !!accountNameOf(provById(g.provider), g.account);
    who.append(el("div", "name" + (g.name ? own ? " own-name" : "" : " faint"), g.name || t("account not recorded")));
    const sub = [];
    if (g.sub) sub.push(g.sub);
    sub.push(t(g.calls === 1 ? "{n} call" : "{n} calls", { n: g.calls }));
    // what the calls cost in their plan's credits, as the replies said
    // (WorkBuddy's 积分): an account's, a model's, an agent's (lcyksp
    // on Discord), not only their tokens
    if (g.credited) sub.push(ledCredits(g).textContent);
    // magpie's own calls apart from the agents' (#1839): magpie's row
    // says it is, and a model's, a key's or an account's how many of
    // its calls were
    if (id === "usageAgents" && g.id === "magpie") who.firstChild.append(ownBadge());
    else if (g.own?.calls) sub.push(ownCalls(g.own.calls));
    if (g.errors) sub.push(t("{n} failed", { n: g.errors }));
    // of those, the replies magpie ended stuck in a loop (#1858)
    if (g.loops) sub.push(t("{n} looped", { n: g.loops }));
    if (g.retried) sub.push(t("{n} answered on a retry", { n: g.retried }));
    // how long the streamed replies took to begin, and how fast they
    // wrote after (#196)
    if (g.timed) {
      sub.push(t("TTFT {ms}", { ms: ledTook(Math.round(g.ttft_ms / g.timed)) }));
    }
    const gs = ledGroupSpeed(g);
    if (gs) sub.push(gs.text);
    const subLine = el("div", "sub", sub.join(" · "));
    if (g.own?.calls) subLine.title = ownWhy();
    who.append(subLine);
    r.append(who);
    const share = el("div", "share");
    const fill = el("i");
    fill.style.width = Math.max(1.5, 100 * usageTokens(g) / total).toFixed(1) + "%";
    share.append(fill);
    share.title = t("{n}% of tokens", { n: Math.round(100 * usageTokens(g) / total) });
    r.append(share);
    const num = el("div", "num");
    // how much of its prompt came from the cache, counted as the cache
    // read tile counts it (#925)
    const hitRate = cacheHitOf(g);
    const hit = g.cache_read && hitRate !== null ? t("hit rate {p}", { p: hitPct(hitRate) }) : "";
    const small = el("small", "", t("{a} in · {b} out", { a: fmtN(g.input), b: fmtN(g.output) }) + (g.cache_read ? " · " + t("{n} cached", { n: fmtN(g.cache_read) }) : ""));
    if (hit) small.append(" · ", el("span", lowHit(id, g, hitRate) ? "us-hit-low" : "", hit));
    num.append(el("b", "", fmtN(usageTokens(g))), Object.assign(small, { title: hit && cacheHitTip(g) }));
    r.append(num);
    r.append(el("div", "cost", fmtCost(g, g.provider) || ""));
    if (act) act(r, g);
    return r;
  };
  // a client hidden from the Agents list (ikunbots on X: curl,
  // Go-http-client, python-httpx beside the agents in use) is left out of
  // it, and only of it: the totals, the chart and every share above still
  // count its calls. One line under the list says how many, and opens them.
  const hid = new Set(state.settings?.usageAgentsHidden || []);
  const agents = usageSorted(u.agents, "agents");
  const hidden = agents.filter((g) => hid.has(g.id));
  const agentAct = (r, g) => {
    r.classList.add("acts");
    const b = el("button", "icon us-more");
    b.type = "button";
    b.setAttribute("aria-haspopup", "menu");
    b.setAttribute("aria-label", t("Actions for {name}", { name: g.name || g.id }));
    b.append(svg(DOTS, 14, 2.2));
    // a client magpie doesn't know can be counted as one of the agents
    // it does (#1958, NorethSea): a bridge that starts Codex under a name
    // of its own; the agent counting one has it put back on its own
    const counted = Object.entries(state.settings?.clientAgents || {}).filter(([, as]) => as === g.id).map(([c]) => c);
    const menu = () => {
      const again = agentMenu?.anchor === b;
      closeAgentMenu();
      if (again) return;
      openRowMenu(b, [
        ...(countable(g.id) ? [{ name: "Count as an agent…", icon: COUNT_AS, run: () => pickCountAs(b, g) }] : []),
        ...counted.map((c) => ({ name: t("Count {client} on its own", { client: c }), icon: OUT, run: () => countClientAs(c, "") })),
        { name: "Hide from this list", icon: EYE_OFF, sep: countable(g.id) || counted.length > 0, run: () => hideUsageAgent(g.id, true) },
        ...(hidden.length ? [{ name: t("Show {n} Hidden", { n: hidden.length }), literal: true, icon: EYE, sep: true, run: (e) => openHidden(e, "usageAgentsHid", () => { usageHidOpen = true; renderUsage(); }) }] : []),
      ]);
    };
    if (counted.length) {
      const sub = r.querySelector(".who .sub");
      sub.textContent = t("with {clients}", { clients: counted.join(", ") }) + " · " + sub.textContent;
    }
    b.onclick = (e) => { e.stopPropagation(); menu(); };
    r.oncontextmenu = (e) => { e.preventDefault(); menu(); };
    r.querySelector(".share").after(b);
  };
  // the small clients idle for days fold into one Other row at the
  // list's foot (usageFoldAgents), drawn only while it is open
  const { kept, folded } = usageFoldAgents(agents.filter((g) => !hid.has(g.id)), total);
  if (!folded.length) usageOtherOpen = false;
  list("usageAgents", kept, agentAct, (box) => {
    if (!folded.length) return;
    // a page at a time: every row drawn is laid out again at each refresh.
    // The folded rows are made before the Other row, so their logos are
    // the ones kept from the last draw
    let inner = null;
    if (usageOtherOpen) {
      const shown = folded.slice(0, usageOtherShown);
      inner = el("div", "us-folded");
      for (const g of shown) inner.append(row("usageAgents", g, agentAct));
      if (folded.length > shown.length) {
        const more = el("button", "text us-folded-more", t("Show {n} more", { n: folded.length - shown.length }));
        more.type = "button";
        more.onclick = (e) => { e.stopPropagation(); usageOtherShown += USAGE_OTHER_PAGE; renderUsage(); };
        inner.append(more);
      }
    }
    const other = row("usageAgents", { ...usageSum(folded), id: "", name: t("Other"), sub: t(folded.length === 1 ? "{n} client" : "{n} clients", { n: folded.length }), icon: "generic" });
    other.classList.add("us-other");
    const chev = el("span", "us-other-chev");
    chev.append(svg(CHEV_R, 11, 1.6));
    other.firstChild.replaceWith(chev);
    other.tabIndex = 0;
    other.setAttribute("role", "button");
    other.setAttribute("aria-expanded", String(usageOtherOpen));
    other.title = t("Clients under 1% of the tokens, idle for 3 days or past the top 20. Their calls still count in every total.");
    const flip = () => {
      usageOtherOpen = !usageOtherOpen;
      usageOtherShown = USAGE_OTHER_PAGE;
      renderUsage();
      $("#usageAgents .us-other")?.focus({ preventScroll: true });
    };
    other.onclick = flip;
    other.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); flip(); } };
    box.append(other);
    if (inner) box.append(inner);
  });
  const hb = $("#usageAgentsHid");
  hb.hidden = !hidden.length;
  if (!hidden.length) usageHidOpen = false;
  const line = hb.querySelector(".us-hidline"), hl = hb.querySelector(".list");
  line.replaceChildren(el("span", "", t("{n} hidden", { n: hidden.length })), svg(CHEV, 11, 1.6));
  line.title = t("Hidden from this list only: their calls still count in the totals and the chart. Click to see them.");
  line.setAttribute("aria-expanded", String(usageHidOpen));
  line.onclick = () => { usageHidOpen = !usageHidOpen; renderUsage(); };
  hl.hidden = !usageHidOpen;
  list(hl, usageHidOpen ? hidden : [], (r, g) => {
    r.classList.add("hid", "acts");
    const b = el("button", "text us-unhide", t("Unhide"));
    b.type = "button";
    b.onclick = (e) => { e.stopPropagation(); hideUsageAgent(g.id, false); };
    r.append(b);
  });
  // a model's usage cleared (CrazyMouse_TT on X: a local model deployed
  // again, its requests, speed and cache wanted from nothing)
  list("usageModels", usageSorted(u.models, "models"), (r, g) => {
    if (!g.model) return;
    r.classList.add("acts");
    const b = el("button", "icon us-more");
    b.type = "button";
    b.setAttribute("aria-haspopup", "menu");
    b.setAttribute("aria-label", t("Actions for {name}", { name: g.name || g.model }));
    b.append(svg(DOTS, 14, 2.2));
    const menu = () => {
      const again = agentMenu?.anchor === b;
      closeAgentMenu();
      if (again) return;
      // a router's row (auto → the model it picked) prices and clears
      // the router's calls: they were made, and are priced, under it
      const asked = g.asked ? { ...g, model: g.asked, name: g.asked } : g;
      openRowMenu(b, [{ name: "Set price…", icon: PRICE_TAG, run: () => setModelPrice(asked.model) }, { name: "Clear usage…", icon: USAGE_CLEAR, run: () => clearUsage(asked) }]);
    };
    b.onclick = (e) => { e.stopPropagation(); menu(); };
    r.oncontextmenu = (e) => { e.preventDefault(); menu(); };
    r.querySelector(".share").after(b);
  });
  list("usageAccounts", usageSorted(u.accounts || [], "accounts"));
  list("usageKeys", usageSorted(u.callerKeys || [], "keys"));
  $("#usageNote").textContent = t("Counted from the providers' own usage reports on every call through the gateway · {path}", { path: u.path });
  const clear = $("#usageClear");
  clear.hidden = false;
  clear.onclick = () => clearUsage();
  // the account cards say how many of this period's requests were
  // magpie's own (ownLine), which they could only once the summary came
  if (quotas && (u.accounts?.some((g) => g.own?.calls) || $("#subscriptionUsage .quota-own"))) renderQuotas();
}

// clearUsage clears the Usage page's figures, after the reader confirms:
// one model's (g, from the Models list) or everything's (no g). The calls
// up to now stop being counted on the usage pages, here and on the
// computers this one syncs with; the request log keeps them, so a key's
// spending limit and the allowances still count them
// (settings.UsageCleared).
const USAGE_CLEAR = "M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.6 8.5h5.8l.6-8.5M7 7v3.5M9 7v3.5";
async function clearUsage(g) {
  const ok = await confirmAction(
    g ? t("Clear the usage of {model}?", { model: g.name || g.model }) : t("Clear all usage?"),
    (g
      ? t("Every call to {model} at {provider} so far stops being counted on the Usage page: its requests, tokens, cost, speed and cache, in every period, on this computer and those it syncs with.", { model: g.name || g.model, provider: (g.sub || g.provider || "").split(" · ")[0] })
      : t("Every call so far stops being counted on the Usage page: the requests, tokens, cost, speed and cache of every agent and model, in every period, on this computer and those it syncs with."))
      + " " + t("Gateway keys' spending limits and the allowances still count these calls. This can't be undone."),
    t("Clear"),
  );
  if (!ok) return;
  try {
    await api("usage/clear", g ? { provider: g.provider || "", model: g.model } : {});
    status(g ? t("The usage of {model} is cleared", { model: g.name || g.model }) : t("All usage is cleared"), "ok");
    ledger = null;
    await loadUsage();
  } catch (e) {
    status(e.message, "err");
  }
}

// setModelPrice: a model's price from any provider (*/model), from its row
// on the Usage page (soilzhu80 on X): a model an agent ran is often in no
// provider's list, so no provider's Model settings can price it. Empty
// boxes take the maker's list price, shown greyed; Restore default takes
// the set price away. The pages count past calls at it too.
const PRICE_TAG = "M8.5 2.5H13.5V7.5L7.5 13.5L2.5 8.5ZM10.8 5.2h.01";
async function setModelPrice(model) {
  let now;
  try { now = await api("model-price?model=" + encodeURIComponent(model)); } catch (e) { return status(e.message, "err"); }
  const shown = (n) => String(Math.round(n * 1e6) / 1e6);
  const ed = el("div", "editor price-ask");
  const head = el("div", "ehead");
  head.append(el("b", "", t("Price of {model}", { model })));
  ed.append(head, el("p", "lib-confirm", t("What {model} costs from every provider that has no price of its own for it. The Usage and Sessions pages count its calls at it, past ones too.", { model })));
  const box = el("div", "price-ask-parts");
  box.append(el("span", "price-ask-unit", t("Price, $ / 1M tokens")));
  const cells = [["input", "Input"], ["output", "Output"], ["cache_read", "Cache read"], ["cache_write", "Cache write"]].map(([k, l]) => {
    const part = el("label", "mpart");
    const i = input(now.price ? shown(now.price[k]) : "", now.maker ? shown(now.maker[k]) : "");
    i.inputMode = "decimal";
    i.dataset.part = k;
    part.append(el("span", "", t(l)), i);
    box.append(part);
    return i;
  });
  const bad = el("p", "hint price-ask-bad");
  bad.hidden = true;
  const send = async (price, said, like) => {
    try {
      await api("model-price", like === undefined ? { model, price } : { model, like });
      closeConfirmAsk();
      status(said, "ok");
      ledger = null;
      loadUsage();
    } catch (e) { bad.textContent = e.message; bad.hidden = false; }
  };
  // a model no list prices, often a relay's renaming of a known one
  // (Kelen_Yc on X: gemini-4-neon-cc-format), can be counted at a known
  // model's price: the likeliest one offered, any other searched for
  const likeRow = priceLikeRow(model, now, shown, (like) => send(undefined, t("{model} is counted at the price of {like}", { model, like }), like));
  ed.append(...(likeRow ? [likeRow] : []), box, bad);
  const go = el("button", "text primary", t("Save"));
  go.onclick = (e) => {
    e.stopPropagation();
    const typed = cells.map((i) => i.value.trim());
    if (typed.every((v) => !v)) return now.price ? send(null, t("{model} is counted at its list price again", { model })) : closeConfirmAsk();
    const price = {};
    for (const [n, i] of cells.entries()) {
      const k = i.dataset.part, v = typed[n] ? decimalOf(typed[n]) : now.maker ? now.maker[k] : n < 2 ? NaN : 0;
      if (!(v >= 0)) {
        bad.textContent = typed[n] || now.maker ? t("A price is a number of dollars, 0 or more") : t("{id} has no list price: give its input and output prices", { id: model });
        bad.hidden = false;
        return i.focus(NO_SCROLL);
      }
      price[k] = v;
    }
    send(price, t("{model} is counted at the price you set", { model }));
  };
  for (const i of cells) i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") go.click(); else if (e.key === "Escape") closeConfirmAsk(); };
  const bar = el("div", "bar");
  if (now.price || now.like) {
    const back = el("button", "text", t("Restore default"));
    back.onclick = (e) => { e.stopPropagation(); send(null, t("{model} is counted at its list price again", { model })); };
    bar.append(back);
  }
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = (e) => { e.stopPropagation(); closeConfirmAsk(); };
  bar.append(el("span", "grow"), cancel, go);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  cells[0].focus(NO_SCROLL);
}

// priceLikeRow: the Set price sheet's way to count a model at a known
// model's price (provider.SetPriceLike): the model it is priced like now,
// or, while it has no price at all, the one it most likely is, a click
// away; Other model… searches every model its maker prices. null when the
// model has a price of its own or a list's.
let pricedModels = null;
function priceLikeRow(model, now, shown, link) {
  if (!now.like && (now.price || now.maker)) return null;
  const per = (p) => p ? "$" + shown(p.input) + " / $" + shown(p.output) : "";
  const row = el("div", "price-like");
  if (now.like) {
    row.append(el("span", "price-like-now", t("Counted at the price of {model}", { model: now.like.model })), el("span", "price-like-per", per(now.like.price)));
  } else if (now.likely) {
    const use = el("button", "text price-like-use", t("Use the price of {model}", { model: now.likely.model }));
    use.type = "button";
    use.append(el("span", "price-like-per", per(now.likely.price)));
    use.onclick = (e) => { e.stopPropagation(); link(now.likely.model); };
    row.append(use);
  }
  const other = el("button", "text price-like-other", t("Other model…"));
  other.type = "button";
  other.setAttribute("aria-haspopup", "menu");
  other.onclick = async (e) => {
    e.stopPropagation();
    if (other.classList.contains("open")) return closeProtoMenu();
    if (!pricedModels) {
      try {
        const got = await api("model-price/models");
        if (Array.isArray(got) && got.length) pricedModels = got;
      } catch {}
    }
    if (!pricedModels) return status(t("models.dev's list could not be read"), "warn");
    openProtoMenu(other, pricedModels.map((m) => ({ v: m.model, name: m.model, literalName: true, note: per(m.price), find: m.name || "" })),
      now.like?.model || "", (v) => link(v), "Count it at the price of", "sess-menu price-like-menu", "left", false, "Search models");
  };
  row.append(el("span", "grow"), other);
  return row;
}

// unpricedPick: the "N models unpriced" under a cost, a way to price them
// (oTcqqywFcEVlCqT on X: 31 of them, and only a right-click on a Models
// bar, for the six bars shown, could). models is [{model, n}], most tokens
// first: one opens its price, more a list of them to pick from, each to
// Set price… Each is priced at the id it is given, the one its page looks
// the price up by: the Overview's a model's own, namespace and all
// (qa-a/paperclip-qa, #9116), the Sessions page's the id after its last
// "/". The same id twice, the same model from two providers, is one.
function unpricedPick(b, models) {
  const byId = new Map();
  for (const m of models) {
    const id = m.model;
    if (id) byId.set(id, (byId.get(id) || 0) + (m.n || 0));
  }
  const list = [...byId].sort((x, y) => y[1] - x[1]);
  if (!list.length) return;
  b.setAttribute("aria-haspopup", list.length > 1 ? "menu" : "dialog");
  b.onclick = (e) => {
    e.stopPropagation();
    if (list.length === 1) return setModelPrice(list[0][0]);
    if (b.classList.contains("open")) return closeProtoMenu();
    openProtoMenu(b, list.map(([id, n]) => ({ v: id, name: id, literalName: true, note: n ? t("{n} tokens", { n: fmtN(n) }) : "" })), "",
      (id) => setModelPrice(id), "Set a price", "sess-menu", "left", false, list.length > 8 ? "Search models" : "");
  };
}

// countable is whether the Usage page's Agents list offers to count a
// client as an agent: one magpie doesn't know, not magpie's own (#1839)
// nor the calls that named no client.
const COUNT_AS = "M3 3v3.5A3.5 3.5 0 0 0 6.5 10H13M10 7l3 3-3 3";
function countable(id) {
  return !!id && id !== "other" && !/^magpie/i.test(id) && !(state.clients || []).some((a) => a.id === id);
}
// nameable is whether a request's caller can be given a name and an icon
// (settings.clientLooks): a client magpie doesn't know, "other" too (every
// caller magpie couldn't tell apart, TJHHHH on Discord), not one counted
// as an agent (r.client), whose agent's name stands
const nameable = (r) => !r.client && (r.agent === "other" || countable(r.agent));
// lookEditor is the Agent row of a request's details while its caller is
// named: its icon, which opens the ways to pick one, its name, and Save.
// An empty name gives the caller back its own; Escape leaves it as it was.
function lookEditor(r, done) {
  const look = state.settings?.clientLooks?.[r.agent] || {};
  let pic = look.icon || "";
  const box = el("span", "who-edit");
  const face = el("button", "who-face");
  face.type = "button";
  face.title = t("Icon");
  face.setAttribute("aria-label", t("Icon"));
  const draw = () => face.replaceChildren(icon(pic || "generic"));
  draw();
  const name = el("input", "words");
  name.value = look.name || "";
  name.placeholder = r.agent;
  name.maxLength = 48;
  name.setAttribute("aria-label", t("Name"));
  const file = el("input");
  file.type = "file";
  file.accept = "image/png,image/jpeg,image/gif,image/webp,image/x-icon,image/svg+xml,.ico,.svg";
  file.hidden = true;
  file.onchange = async () => {
    const f = file.files[0];
    if (!f) return;
    try {
      // as base64 in JSON: the app's web view drops a File sent as the body
      const bytes = new Uint8Array(await f.arrayBuffer());
      let bin = "";
      for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
      pic = (await api("icons", { data: btoa(bin) })).icon;
      draw();
    } catch (e) {
      status(e.message, "err");
    }
  };
  face.onclick = (e) => {
    e.stopPropagation();
    openProtoMenu(face, [
      { v: "letter", name: "Letter icon", note: "The name's first letters on a coloured tile" },
      { v: "file", name: "Choose a picture…", note: "" },
      { v: "", name: "Default", note: "" },
    ], pic ? "\x01" : "", async (v) => {
      if (v === "file") return file.click();
      if (v !== "letter") return (pic = "", draw());
      try {
        pic = (await api("icons/url", { url: "", name: name.value.trim() || r.agent, base: "" })).icon;
        draw();
      } catch (err) {
        status(err.message, "err");
      }
    }, "Icon");
  };
  const save = el("button", "text action", t("Save"));
  save.type = "button";
  save.onclick = async (e) => {
    e?.stopPropagation();
    save.disabled = true;
    try {
      const s = await api("usage/arrange", { look: { client: r.agent, name: name.value, icon: pic } });
      state.settings = { ...state.settings, clientLooks: s.clientLooks || {} };
      const now = s.clientLooks?.[r.agent];
      r.agentName = now?.name || r.agent;
      r.icon = now?.icon || "generic";
      renderLedReq();
      loadUsage();
    } catch (err) {
      save.disabled = false;
      status(err.message, "err");
    }
  };
  name.onkeydown = (e) => {
    if (e.key === "Enter" && !e.isComposing) save.onclick(e);
    else if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      done();
    }
  };
  box.append(face, name, save, file);
  requestAnimationFrame(() => name.focus());
  return box;
}
// pickCountAs opens the agents a client can be counted as, under its menu
// button.
function pickCountAs(anchor, g) {
  const opts = (state.clients || []).filter((a) => a.id !== "magpie").map((a) => ({ v: a.id, name: a.name, literalName: true, note: "" }));
  openProtoMenu(anchor, opts, "", (v) => countClientAs(g.id, v), "Count this client's calls as", "", "left", false, opts.length > 8 ? "Search agents…" : "");
}
// countClientAs counts a client's calls as an agent's on the Usage and
// Sessions pages, or on its own again (as ""), and draws the page again
// from the ledger read anew: the history is counted the new way too.
async function countClientAs(client, as) {
  try {
    const s = await api("usage/arrange", { count: { client, as } });
    state.settings = { ...state.settings, clientAgents: s.clientAgents || {} };
    status(as ? t("{client} is counted as {agent}", { client, agent: (state.clients || []).find((a) => a.id === as)?.name || as }) : t("{client} is counted on its own", { client }), "ok");
    await loadUsage();
  } catch (e) {
    status(e.message, "err");
  }
}

// openHidden opens a list's hidden ones from a row's menu (yuu003348 on
// Discord: 从概览中隐藏 后 无法取消隐藏): the line under the list, opened, with
// the keyboard on it, brought into sight when the menu's click asks
function openHidden(e, id, open) {
  open();
  const line = $("#" + id + " .us-hidline");
  if (!line || line.closest("[hidden]")) return;
  line.focus({ preventScroll: true });
  const box = $("#" + id), v = $("#view-usage"), r = box.getBoundingClientRect(), b = v.getBoundingClientRect();
  if ((r.top < b.top || r.bottom > b.bottom) && scrollOnPurpose(e, 400)) box.scrollIntoView({ block: "nearest" });
}

// hideUsageAgent takes a client out of the Usage page's Agents list, or
// puts it back: drawn at once, put back if the save fails. Its calls stay
// in the ledger and in every total.
async function hideUsageAgent(id, hide) {
  const prev = state.settings || {};
  const cur = (prev.usageAgentsHidden || []).filter((k) => k !== id);
  const agentsHidden = hide ? [...cur, id] : cur;
  state.settings = { ...prev, usageAgentsHidden: agentsHidden };
  const again = () => {
    if (!usage) return;
    renderUsage();
    // the focus stays on the list: the row put back, else the hidden line
    const to = hide ? $("#usageAgentsHid .us-hidline") : $(`#usageAgents .row.stat[data-id="${CSS.escape(id)}"] .us-more`);
    (to && !to.closest("[hidden]") ? to : null)?.focus({ preventScroll: true });
  };
  again();
  try {
    const s = await api("usage/arrange", { agentsHidden });
    state.settings = { ...state.settings, usageAgentsHidden: s.usageAgentsHidden || [] };
  } catch (e) {
    state.settings = prev;
    again();
    status(e.message, "err");
  }
}

// ---------- allowance cards hidden from the Overview ----------
//
// An allowance card can be hidden from the Overview (whqtian_07012 on
// Discord: StepFun's plan card wanted, its balance card not), from the
// card's own menu (quotaCardMenus). Only from what is shown: routing, caps
// and the counting never hear of it; the tray panel's Allowances tab
// (panelPageCut) and the menu bar (trayShown, onkashiko on X) leave it out
// too. Each is kept by its tray card id (a key's by its fingerprint,
// #9103) and its kind (cardHideKey), in magpie's settings (usageCardsHidden), so every window
// and magpie web agree; one line at the section's end says how many, and
// has them back.
let quotaHidOpen = false; // the hidden cards listed under their line
let usagePeek = ""; // a card a menu bar cell asked for, shown though hidden
new MutationObserver(() => { if ($("#view-usage").hidden) usagePeek = ""; }).observe($("#view-usage"), { attributes: true, attributeFilter: ["hidden"] });
const cardHideKind = (q) => q.spend ? "spend" : (q.balance || q.repeats) && !q.windows?.length && !q.plan ? "balance" : "plan";
const cardHideKey = (q) => trayCardID(q) + "|" + cardHideKind(q);
// the keys a card as drawn stands for: a plan's card carrying its key's
// balance (keyCards) hides both
const cardHideKeys = (q) => [cardHideKey(q), ...(q.balanceCard ? [q.balanceCard + "|balance"] : [])];
// trayCardWas: a key's card as a magpie before kept it, by the key's name
// (provider.QuotaCardWas, #9103)
const trayCardWas = (q) => q.key && q.user ? q.provider + "|" + q.user : "";
// the keys kept, a key's card kept by its name before read as its
// fingerprint's too; was gets those names
function hiddenCards(was) {
  const hid = new Set(state.settings?.usageCardsHidden || []);
  if (hid.size) for (const q of quotas || []) for (const kind of ["plan", "balance"]) {
    const w = trayCardWas(q) && trayCardWas(q) + "|" + kind;
    if (w && hid.has(w)) { hid.add(trayCardID(q) + "|" + kind); was?.add(w); }
  }
  return hid;
}
const cardPeeked = (q) => !!usagePeek && (trayCardID(q) === usagePeek || q.provider === usagePeek);
// spendCards: a card for each provider the period's calls went to that
// has none of its own, no balance or plan to read (Puremilk_chun on X: a
// pay-as-you-go DashScope key had no card at all): what magpie counted of
// it, from the summary (usage.providers). One with no call in the period
// has nothing to say, as in the Models list.
function spendCards(list) {
  const has = new Set(list.map((q) => q.provider));
  return (usage?.providers || []).filter((g) => g.calls && !has.has(g.id))
    .map((g) => ({ provider: g.id, name: g.name, icon: g.icon, windows: [], spend: g }));
}
const withSpendCards = (list) => list && [...list, ...spendCards(list)];
// spendRow: such a card's figures, laid out as a balance's: what the calls
// cost (their count when no price is known), then the calls and tokens
function spendRow(sub) {
  const g = sub.spend, cost = fmtCost(g, sub.provider), tokens = usageTokens(g);
  const b = el("div", "quota-balance quota-spend");
  b.title = t("Calls through magpie in this period: the provider tells no balance magpie can read");
  b.append(el("span", "", t(cost ? "Cost" : "Requests")), el("b", "", cost || fmtN(g.calls)));
  const line = [cost && spendCalls(g), tokens && t("{n} tokens", { n: fmtN(tokens) })].filter(Boolean);
  if (line.length) b.append(el("div", "quota-read", line.join(" · ")));
  return b;
}
const spendCalls = (g) => t(g.calls === 1 ? "{n} call" : "{n} calls", { n: fmtN(g.calls) });
// spendText: the same in one line, for the table
const spendText = (sub) => [fmtCost(sub.spend, sub.provider), spendCalls(sub.spend)].filter(Boolean).join(" · ");
// the cards follow the summary: drawn again when its providers' figures
// change, a period picked or a call made
let spendDrawn = "";
function redrawSpendCards() {
  const now = JSON.stringify(usage?.providers || []);
  if (now === spendDrawn) return;
  spendDrawn = now;
  if (quotas) renderQuotas();
}
// overviewCards: the cards the Overview draws (withSpendCards), a
// provider's keys sharing one balance already one card (sharedBalances),
// the hidden left out
function overviewCards(list) {
  const hid = hiddenCards();
  list = sharedBalances(list.filter((q) => !modelsAllOff(q)));
  list = hid.size ? list.filter((q) => !hid.has(cardHideKey(q)) || cardPeeked(q)) : list;
  return list.map(withoutHiddenRows);
}
// A provider's cards can be shown inside another's on the Overview
// (FrankYa25198244 on X: a relay's own quota source, a custom provider
// kept for its numbers, on the card of the provider it pays for), from the
// card's menu (Merge into…), kept in magpie's settings (usageBound, from's
// provider id to the one whose card takes it). Only what the Overview
// draws: routing, keys, alerts and the quota history keep each apart, and
// the table, the tray panel and the menu bar draw them apart. Each keeps
// its own rows, resets and curves in a box of its own under the card's;
// the card adds what magpie counted of its provider in the period, which a
// range picked draws again while the allowances stay as read.
// knownProviders: the providers magpie has, the Providers page's list or
// the one read in the background since the start (prefetchProviders), the
// page not opened yet; null until one is in
const knownProviders = () => (providers || providersEarly?.got)?.providers || null;
// usageBoundTo: the provider q's card goes on, or "": one bound to itself,
// to one bound on, or to one magpie no longer has is shown on its own
function usageBoundTo(q) {
  const on = state.settings?.usageBound || {}, to = !q.spend && on[q.provider], list = knownProviders();
  return to && to !== q.provider && !on[to] && (!list || list.some((p) => p.id === to) || quotas?.some((x) => x.provider === to)) ? to : "";
}
// boundCards: the Overview's cards in order, each bound provider's on the
// first card of the one it is bound to, as bound (a list a provider);
// that one hidden, they go with it; with no card of its own, one is made
// for it where the first of them was (made: its Hide hides theirs)
function boundCards(list, all) {
  if (!list.some(usageBoundTo)) return remoteGroups(list);
  const by = new Map();
  for (const q of list) {
    const to = usageBoundTo(q);
    if (!to) continue;
    const of = by.get(to) || by.set(to, new Map()).get(to);
    of.set(q.provider, [...(of.get(q.provider) || []), q]);
  }
  const out = [], done = new Set();
  for (const q of list) {
    let to = usageBoundTo(q), host = q;
    if (to) {
      if (done.has(to) || list.some((x) => x.provider === to) || all?.some((x) => x.provider === to)) continue;
      const p = knownProviders()?.find((x) => x.id === to) || quotas?.find((x) => x.provider === to) || {};
      host = { provider: to, name: p.name || to, icon: p.icon || "generic", windows: [], made: true };
    } else to = !done.has(q.provider) && by.has(q.provider) && q.provider;
    if (to) {
      done.add(to);
      const bound = [...by.get(to).values()];
      host = { ...host, bound };
      // a provider's balance one bound into it tells as a group's left: the
      // groups say it, the card not again (one of several keys keeps it,
      // for their sum)
      if (list.filter((x) => x.provider === to).length < 2) host = withoutRepeat(host, bound.flat().flatMap((s) => s.windows || []));
    }
    out.push(host);
  }
  return remoteGroups(out);
}
// remoteGroups: a Remote magpie's cards of several providers on one card
// of its own, named for that computer, each provider in a box there as a
// bound one is (huige545 on X: they stood among this computer's). Where
// its first card was, so the order the user dragged holds (byUsageOrder
// ranks them by the computer's id once the card is dragged). The remote's
// own card, saying why nothing was read, never comes with others
// (remoteCards). A card the user merged into another, or with others
// merged into it, stays as they put it.
function remoteGroups(list) {
  const rid = (q) => q.from && q.provider.includes("/") && !q.bound && !usageBoundTo(q) && q.provider.split("/")[0];
  if (!list.some(rid)) return list;
  const out = [], by = new Map();
  for (const q of list) {
    const r = rid(q);
    if (!r) { out.push(q); continue; }
    if (!by.has(r)) by.set(r, out.push({ provider: r, name: q.from, icon: "magpie", windows: [], made: true, bare: true, remote: true, of: new Map() }) - 1);
    const of = out[by.get(r)].of;
    of.set(q.provider, [...(of.get(q.provider) || []), q]);
  }
  for (const i of by.values()) { out[i].bound = [...out[i].of.values()]; delete out[i].of; }
  // a computer with one provider's cards: its card, named for both already
  // ("Codex · Office"), the one it would hold
  return out.flatMap((q) => q.remote && q.bound.length < 2 ? q.bound[0] : [q]);
}
// fromName: a remote's card named on its computer's card, less that
// computer's name, which the card's head says ("Codex · magpie1" of
// "Codex · magpie1 · magpie2" on magpie2's); any other, quotaName's
function fromName(q) {
  if (!q.from) return quotaName(q);
  if (isKeyCard(q)) return t("Gateway keys");
  if (/\/~groups$/.test(q.provider || "")) return t("Routing groups");
  const end = " · " + q.from;
  return q.name.endsWith(end) ? q.name.slice(0, -end.length) : q.name;
}
// drawBound: under the card's own (renderQuotas' part), each bound
// provider in a box named in its head, drawn as its own card would be,
// folded with the card; then the card's provider's cost, calls and tokens
// through magpie in the period, once the period is read
function drawBound(card, first, part) {
  if (first.remote) {
    card.classList.add("subscription-remote");
    card.style.setProperty("--remote-providers", first.bound.length);
  }
  for (const subs of first.bound) {
    const q = subs[0];
    const box = card.appendChild(el("div", "subscription-acct subscription-bound"));
    box.dataset.bound = q.provider;
    const head = el("div", "subscription-account");
    head.append(first.remote ? remoteUsageHandle(q, box, card) : icon(q.icon), el("b", "", first.remote ? fromName(q) : quotaName(q)));
    if (!q.user && (q.plan || q.until)) head.append(planSpan(q));
    box.append(head);
    for (const s of subs) part(s, subs, box, !!card.dataset.folded || !usageAcctOpen(s, subs));
  }
  // a remote's card: its accounts' figures alone
  if (!usage || first.remote) return;
  card.querySelector(".quota-spend")?.remove();
  const row = spendRow({ provider: first.provider, spend: usage.providers?.find((g) => g.id === first.provider) || { calls: 0 } });
  row.title = t("Calls through magpie in this period");
  card.append(row);
}
// remoteUsageHandle: a provider's logo on a remote's card is its handle,
// as a card's is (usageHandle): it moves among that remote's providers
// only, the card's heading staying where it is
const remoteUsageBoxes = (card) => [...card.querySelectorAll(":scope > .subscription-bound")];
function remoteUsageHandle(q, box, card) {
  const b = el("button", "ag-handle us-handle");
  b.type = "button";
  b.setAttribute("aria-label", t("Arrange {agent}", { agent: fromName(q) }));
  b.title = t("Drag to reorder · Alt+arrow keys to move");
  b.append(icon(q.icon));
  const focus = () => $(`#subscriptionUsage [data-bound="${CSS.escape(q.provider)}"] .us-handle`)?.focus(NO_SCROLL);
  b.onkeydown = (e) => {
    const step = { ArrowUp: -1, ArrowLeft: -1, ArrowDown: 1, ArrowRight: 1 }[e.key];
    if (!e.altKey || !step || usageArranging) return;
    e.preventDefault();
    const keys = remoteUsageBoxes(card).map((c) => c.dataset.bound);
    const saved = moveRemoteUsage(keys, q.provider, keys.indexOf(q.provider) + step);
    // drawn anew, and again should the save fail: the keyboard stays here
    focus();
    saved.then(() => { if (document.activeElement === document.body) focus(); });
  };
  b.onpointerdown = (e) => {
    if (usageArranging) return;
    const boxes = remoteUsageBoxes(card), keys = boxes.map((c) => c.dataset.bound);
    const gap = parseFloat(getComputedStyle(card).rowGap) || 0;
    usageArranging = dragCards(e, b, box, card, boxes, (to) => moveRemoteUsage(keys, q.provider, to), () => {
      usageArranging = false;
      if (usageRenderPending) { usageRenderPending = false; renderQuotas(); }
    }, (rects) => remoteUsageLayout(rects, gap));
    if (usageArranging) unpin($("#view-usage"));
  };
  return b;
}
// remoteUsageLayout: dragCards' layout for a remote's providers, a grid
// row as tall as its tallest box in the order tried
function remoteUsageLayout(rects, gap) {
  const left = [...new Set(rects.map((r) => r.left))];
  return (order) => {
    const at = [];
    let top = rects[0].top;
    for (let i = 0; i < order.length; i += left.length) {
      const row = order.slice(i, i + left.length);
      row.forEach((k, col) => { at[k] = { left: left[col], top }; });
      top += Math.max(...row.map((k) => rects[k].height)) + gap;
    }
    return at;
  };
}
// moveRemoteUsage is moveUsage for a remote's providers: saved after the
// cards on the page, so the remote's card keeps its place (byUsageOrder),
// what isn't on the page after them. Put back if the save fails.
async function moveRemoteUsage(keys, key, to) {
  const from = keys.indexOf(key);
  if (from < 0 || to < 0 || to >= keys.length || from === to) return;
  keys = [...keys];
  keys.splice(to, 0, ...keys.splice(from, 1));
  const prev = state.settings.usageOrder || [], shown = [...usageKeys(), ...keys];
  const order = [...shown, ...prev.filter((k) => !shown.includes(k))];
  state.settings = { ...state.settings, usageOrder: order };
  unpin($("#view-usage"));
  renderQuotas();
  try {
    const s = await api("usage/arrange", { order });
    state.settings = { ...state.settings, usageOrder: s.usageOrder || [] };
  } catch (e) {
    state.settings = { ...state.settings, usageOrder: prev };
    renderQuotas();
    statusErr(e);
  }
}
// A card's quota rows can be hidden one by one (wangshaowei39 on X:
// Antigravity's Claude & GPT rows unwanted), by provider and row group, a
// pool's or family's name else the window's (windowGroup), in
// settings.usageWindowsHidden, every account of the provider alike. Only
// the Overview's copy loses them; a card is never left with none.
const windowGroup = (w) => w.pool || w.family || w.name;
const windowHideKey = (q, g) => q.provider + "|" + g;
const hiddenRows = () => new Set(state.settings?.usageWindowsHidden || []);
function withoutHiddenRows(q) {
  q = withoutModelsOff(q);
  const hid = hiddenRows();
  if (!hid.size || q.error || !q.windows?.length) return q;
  const gone = (w) => hid.has(windowHideKey(q, windowGroup(w)));
  const ws = q.windows.filter((w) => !gone(w));
  if (!ws.length || ws.length === q.windows.length) return q;
  // a window's credits a day go with its row (Will on Discord: Kiro's
  // us-east-1 rows hidden, their days still drawn)
  const pools = [q.daily, ...(q.moreDaily || [])].filter((d) => d && !q.windows.some((w) => w.name === d.window && gone(w)));
  return { ...q, windows: ws, daily: pools[0], moreDaily: pools.slice(1) };
}
// withoutModelsOff: q less the windows that count only models its account
// was set not to serve (modelsOff, provider.WithModelsOff; Axel Burks on
// Discord), on the Overview and in the tray panel alone. Unlike a row the
// user hid, these go even when none is left, and a card left with no row
// and no balance goes with them (modelsAllOff): the account serves none of
// what they count. Never a provider's every card: the server leaves those
// unmarked (keepEachProvider). The windows gone stay with it
// (modelsOffWindows), for a provider's accounts together to know who else
// has them (mergeQuotas).
const modelsAllOff = (q) => !q.error && !q.balance && q.windows?.length > 0 && q.windows.every((w) => w.modelsOff);
function withoutModelsOff(q) {
  if (!q.windows?.some((w) => w.modelsOff)) return q;
  const ws = q.windows.filter((w) => !w.modelsOff);
  // a window's credits a day go with it, as with a row hidden
  const pools = [q.daily, ...(q.moreDaily || [])].filter((d) => d && (ws.some((w) => w.name === d.window) || !q.windows.some((w) => w.name === d.window)));
  return { ...q, windows: ws, modelsOffWindows: q.windows.filter((w) => w.modelsOff), daily: pools[0], moreDaily: pools.slice(1) };
}
// hiddenRowList: the rows the Overview leaves out, one a provider and group,
// those of a card with every row named showing again excepted
function hiddenRowList() {
  const hid = hiddenRows(), out = [], seen = new Set();
  if (!hid.size) return out;
  for (const raw of quotas || []) {
    const q = withoutModelsOff(raw);
    if (q.error || !q.windows?.length) continue;
    const gone = q.windows.filter((w) => hid.has(windowHideKey(q, windowGroup(w))));
    if (gone.length === q.windows.length) continue;
    for (const w of gone) {
      const key = windowHideKey(q, windowGroup(w));
      if (!seen.has(key)) { seen.add(key); out.push({ key, q, group: windowGroup(w) }); }
    }
  }
  return out;
}
// quotaRowMenuItems: Hide for the row under the pointer, else for each row
// of the card, when it has more than one
function quotaRowMenuItems(card, target, of) {
  const q = of[0];
  const groups = [...new Set((q.windows || []).map(windowGroup))];
  if (q.error || groups.length < 2) return [];
  // the row under the pointer, told by its name: a pool's window is named
  // "Pool · 5 hours", a family's and a model's by their own
  const row = target?.closest?.(".quota");
  const name = row && card.contains(row) && row.querySelector(".quota-name")?.textContent;
  const own = name && [...familyWindows(q.windows), ...q.windows].find((w) => winName(w) === name);
  const pick = own ? [windowGroup(own)] : groups;
  return pick.map((g, i) => ({ name: t("Hide {name} from Overview", { name: t(g) }), literal: true, icon: EYE_OFF, sep: i === 0, run: () => hideQuotaRows([windowHideKey(q, g)], true) }));
}
// quotaCardMenus gives a card its menu: a right-click, the keyboard's menu
// key on its handle, or on a touch screen a long press (iOS Safari sends
// no contextmenu for one), for the account whose section it was on, or
// the whole card from its head
// when a long press last opened a card's menu; never, at first (from 0, a
// menu opened in the page's first second ate every click outside it)
let quotaPressed = -Infinity;
// the mouse events a phone makes up once the finger lifts don't close it,
// nor press what the finger was on
const quotaPressing = () => !!agentMenu && performance.now() - quotaPressed < 1000;
for (const k of ["mousedown", "click"]) addEventListener(k, (e) => { if (quotaPressing() && !e.target.closest?.(".row-menu")) { e.stopImmediatePropagation(); e.preventDefault(); } }, true);
function quotaCardMenus(card, subs) {
  let press = null;
  card.oncontextmenu = (e) => {
    if (e.target.closest("input, textarea")) return;
    e.preventDefault();
    // Android sends one after the long press that opened it already
    if (quotaPressing()) return;
    quotaCardMenu(e.target, card, subs);
  };
  const stop = () => { clearTimeout(press?.timer); press = null; };
  card.addEventListener("pointerdown", (e) => {
    stop();
    if (e.pointerType !== "touch" || usageArranging || e.target.closest(".us-handle, .us-more, input, textarea")) return;
    const at = e.target;
    press = { x: e.clientX, y: e.clientY, timer: setTimeout(() => { press = null; quotaPressed = performance.now(); quotaCardMenu(at, card, subs); }, 550) };
  });
  card.addEventListener("pointermove", (e) => { if (press && Math.hypot(e.clientX - press.x, e.clientY - press.y) > 8) stop(); });
  for (const k of ["pointerup", "pointercancel", "pointerleave"]) card.addEventListener(k, stop);
}
// quotaCardMore: the card's ⋯ at its head's end, the same menu where it
// is seen (jen_celeus on X: OpenCode Zen's card, with no usage to show,
// wanted hiding, and a right-click is nowhere to be seen); shown as the
// card is hovered, as an Agents row's is, and always where nothing hovers
function quotaCardMore(card, subs) {
  const b = el("button", "icon us-more");
  b.type = "button";
  b.setAttribute("aria-haspopup", "menu");
  b.setAttribute("aria-label", t("Actions for {name}", { name: quotaName(subs[0]) }));
  b.title = b.getAttribute("aria-label");
  b.append(svg(DOTS, 14, 2.2));
  b.onclick = (e) => { e.stopPropagation(); quotaCardMenu(b, card, subs, b); };
  return b;
}
function quotaCardMenu(target, card, subs, from) {
  // a provider bound into the card: its own menu, from its box
  const box = target.closest?.(".subscription-bound");
  const bound = box && subs[0].bound?.find((g) => g[0].provider === box.dataset.bound);
  if (bound) {
    const anchor = from || box.firstElementChild, again = agentMenu?.anchor === anchor;
    closeAgentMenu();
    if (!again) openRowMenu(anchor, [
      // a remote's card holds its own (remoteGroups), never another's
      ...(subs[0].remote ? [] : [{ name: "Show on its own", icon: MOVE_UP, run: () => bindQuotaCard(box.dataset.bound, "") }]),
      { name: "Hide from Overview", icon: EYE_OFF, run: () => hideQuotaCards(bound.flatMap(cardHideKeys), true) },
    ]);
    return;
  }
  let part = [...card.children].find((c) => c.contains(target));
  // an account's own card in the provider's: its first row names it
  if (part?.classList.contains("subscription-acct")) part = part.firstElementChild;
  while (part && !part.classList.contains("subscription-account") && !part.classList.contains("subscription-head")) part = part.previousElementSibling;
  const who = part?.classList.contains("subscription-account") && subs.find((q) => trayCardID(q) === part.dataset.card);
  const of = who ? [who] : subs;
  const anchor = from || card.querySelector(":scope > .subscription-head .us-handle") || card.querySelector(".subscription-head");
  const again = agentMenu?.anchor === anchor;
  closeAgentMenu();
  if (again) return;
  const one = of.length === 1 && of[0];
  // a card shown though hidden, a menu bar cell having asked for it
  // (usagePeek): its way back, not Hide again
  const hid = hiddenCards(), peeked = of.flatMap(cardHideKeys).filter((k) => hid.has(k));
  const others = hiddenQuotas().length + hiddenRowList().length;
  const rows = peeked.length ? [] : quotaRowMenuItems(card, target, of);
  openRowMenu(anchor, [
    ...(peeked.length ? [{ name: "Show in Overview", icon: EYE, run: () => hideQuotaCards(peeked, false) }]
      : [{ name: who && subs.length > 1 ? "Hide this account from Overview" : "Hide from Overview", icon: EYE_OFF, run: () => hideQuotaCards((one?.made ? one.bound.flat() : of).flatMap(cardHideKeys), true) }]),
    // a plan's card showing its key's balance: the balance alone
    ...(one?.balanceCard && !peeked.length ? [{ name: "Hide its balance from Overview", icon: EYE_OFF, run: () => hideQuotaCards([one.balanceCard + "|balance"], true) }] : []),
    ...rows,
    // a card shown inside another's, or the ones shown inside this one
    // their way back (boundCards)
    ...(subs[0].remote ? [] : subs[0].bound || []).map((g, i) => ({ name: t("Show {name} on its own", { name: quotaName(g[0]) }), literal: true, icon: MOVE_UP, sep: !i, run: () => bindQuotaCard(g[0].provider, "") })),
    ...(subs[0].bound || subs[0].spend || who || peeked.length ? [] : [{ name: "Merge into…", icon: MERGE_INTO, sep: true, run: () => pickBound(anchor, subs[0]) }]),
    // the ones hidden already, from the menu that hid them
    ...(others ? [{ name: t("Show {n} Hidden", { n: others }), literal: true, icon: EYE, sep: true, run: (e) => openHidden(e, "quotaHid", () => { quotaHidOpen = true; renderQuotaHid(); }) }] : []),
  ]);
}
// keysMore: a provider's card of many keys, the rest behind "Show {n}
// more keys" (usageKeysAll, kept in app.js beside keysFolded)
function keysMore(provider, n) {
  const b = el("button", "text quota-keys-more", n ? t("Show {n} more keys", { n }) : t("Show fewer keys"));
  b.type = "button";
  b.setAttribute("aria-expanded", String(!n));
  b.onclick = () => {
    if (n) usageKeysAll.add(provider); else usageKeysAll.delete(provider);
    keep("usageKeysAll", [...usageKeysAll]);
    renderQuotas();
    backToReader($("#view-usage"));
  };
  return b;
}
// hiddenQuotas: the cards the Overview leaves out, those the line lists
function hiddenQuotas() {
  const hid = hiddenCards();
  return quotas && hid.size ? sharedBalances(withSpendCards(quotas)).filter((q) => hid.has(cardHideKey(q)) && !cardPeeked(q)) : [];
}
// renderQuotaHid: the line under the cards saying how many are hidden,
// opening them, each with Unhide, and Show all
function renderQuotaHid() {
  const hb = $("#quotaHid");
  const cards = hiddenQuotas(), rowList = hiddenRowList();
  const hidden = [...cards, ...rowList];
  hb.hidden = !hidden.length;
  if (!hidden.length) { quotaHidOpen = false; return; }
  const line = hb.querySelector(".us-hidline"), hl = hb.querySelector(".list");
  let all = hb.querySelector(".us-showall");
  if (!all) {
    all = el("button", "text us-showall", t("Show all"));
    all.type = "button";
    hb.append(all);
  }
  all.textContent = t("Show all");
  all.hidden = !quotaHidOpen || hidden.length < 2;
  all.onclick = () => { if (cards.length) hideQuotaCards(cards.map(cardHideKey), false); if (rowList.length) hideQuotaRows(rowList.map((r) => r.key), false); };
  line.replaceChildren(el("span", "", t("{n} hidden", { n: hidden.length })), svg(CHEV, 11, 1.6));
  line.title = t("Hidden from the Overview only: they are still used and counted. Click to see them.");
  line.setAttribute("aria-expanded", String(quotaHidOpen));
  line.onclick = () => { quotaHidOpen = !quotaHidOpen; renderQuotaHid(); };
  hl.hidden = !quotaHidOpen;
  hl.replaceChildren();
  if (!quotaHidOpen) return;
  for (const q of cards) {
    const r = el("div", "row stat hid acts");
    r.dataset.id = cardHideKey(q);
    r.append(icon(q.icon));
    const who = el("div", "who");
    who.append(el("div", "name", quotaName(q)), el("div", "sub", [quotaShown(q).text, t({ balance: "Balance", spend: "Cost" }[cardHideKind(q)] || "Plan")].filter(Boolean).join(" · ")));
    const b = el("button", "text us-unhide", t("Unhide"));
    b.type = "button";
    b.onclick = (e) => { e.stopPropagation(); hideQuotaCards([cardHideKey(q)], false); };
    r.append(who, b);
    hl.append(r);
  }
  for (const { key, q, group } of rowList) {
    const r = el("div", "row stat hid acts");
    r.dataset.id = key;
    r.append(icon(q.icon));
    const who = el("div", "who");
    who.append(el("div", "name", quotaName(q)), el("div", "sub", t(group)));
    const b = el("button", "text us-unhide", t("Unhide"));
    b.type = "button";
    b.onclick = (e) => { e.stopPropagation(); hideQuotaRows([key], false); };
    r.append(who, b);
    hl.append(r);
  }
}
// The switched-off providers' accounts a daily check-in reaches, in a
// folded line at the cards' end (wxkwxk666 on X: 禁用的供应商也要能签到):
// the page leaves their cards out and the daily check-in leaves them
// alone, so each is checked in here by hand, which switches nothing on.
// Asked again whenever the cards come in.
// hideQuotaRows hides a card's rows from the Overview, or has them back:
// drawn at once, put back if the save fails
async function hideQuotaRows(keys, hide) {
  const prev = state.settings || {};
  const cur = (prev.usageWindowsHidden || []).filter((k) => !keys.includes(k));
  const windowsHidden = hide ? [...cur, ...keys] : cur;
  state.settings = { ...prev, usageWindowsHidden: windowsHidden };
  const again = () => {
    renderQuotas();
    const to = $("#quotaHid .us-hidline");
    (hide && to && !to.closest("[hidden]") ? to : null)?.focus({ preventScroll: true });
  };
  again();
  try {
    const s = await api("usage/arrange", { windowsHidden });
    state.settings = { ...state.settings, usageWindowsHidden: s.usageWindowsHidden || [] };
  } catch (e) {
    state.settings = prev;
    again();
    status(e.message, "err");
  }
}
// hideQuotaCards hides cards from the Overview, or has them back: drawn at
// once, put back if the save fails
async function hideQuotaCards(keys, hide) {
  const prev = state.settings || {}, was = new Set();
  // a key's card kept by its name is kept by its fingerprint from now on,
  // so Unhide has it back and another key of that name keeps its own
  const cur = [...hiddenCards(was)].filter((k) => !was.has(k) && !keys.includes(k));
  const cardsHidden = hide ? [...cur, ...keys] : cur;
  usagePeek = "";
  state.settings = { ...prev, usageCardsHidden: cardsHidden };
  const again = () => {
    renderQuotas();
    // the keyboard stays near: on the hidden line, or the card put back
    const to = $("#quotaHid .us-hidline");
    (hide && to && !to.closest("[hidden]") ? to : null)?.focus({ preventScroll: true });
  };
  again();
  try {
    const s = await api("usage/arrange", { cardsHidden });
    state.settings = { ...state.settings, usageCardsHidden: s.usageCardsHidden || [] };
  } catch (e) {
    state.settings = prev;
    again();
    status(e.message, "err");
  }
}

// pickBound: the providers q's card can go inside, from the provider
// picker; one shown inside another, or this one, isn't offered
const MERGE_INTO = "M3 3h4v4H3zM9 9h4v4H9zM5 7v3a1 1 0 0 0 1 1h3";
async function pickBound(anchor, q) {
  const on = state.settings?.usageBound || {}, seen = new Set([q.provider]);
  const list = knownProviders() || (await (providersEarly?.read || api("providers")).catch(() => null))?.providers || [];
  const items = [...list.map((p) => ({ id: p.id, name: p.name, icon: p.icon })), ...(quotas || []).map((x) => ({ id: x.provider, name: x.name, icon: x.icon }))]
    .filter((x) => !seen.has(x.id) && !on[x.id] && seen.add(x.id))
    .map((x) => ({ ...x, note: x.name === x.id ? "" : x.id }));
  provCombo("provPop", anchor, { items, head: "Merge into", pick: (to) => bindQuotaCard(q.provider, to) });
}
// bindQuotaCard shows from's cards inside to's on the Overview, or on
// their own again (to ""): drawn at once, put back if the save fails
async function bindQuotaCard(from, to) {
  const prev = state.settings || {}, usageBound = { ...prev.usageBound };
  if (to) usageBound[from] = to; else delete usageBound[from];
  state.settings = { ...prev, usageBound };
  renderQuotas();
  try {
    const s = await api("usage/arrange", { bound: { from, to } });
    state.settings = { ...state.settings, usageBound: s.usageBound || {} };
  } catch (e) {
    state.settings = prev;
    status(e.message, "err");
  }
  renderQuotas();
}

// ---------- requests ----------
//
// The ledger: every request of the period, one row each, newest first —
// what the agent asked for, where it went, the model sent and the one the
// reply says answered, the tokens, what they cost at effective prices, how long
// it took and how it ended — to set beside a vendor's own bill. The
// server pages it (/api/usage/requests) and saves it whole as CSV.

let ledger = null; // the page shown: { rows, offset, total, agents, …totals }
let ledgerWant = ""; // the ledParams it was read with
let ledOffset = 0, ledPurpose = "", ledAgent = "", ledProvider = "", ledAccount = "", ledCallerKey = "", ledFailed = false, ledRetried = false, ledQuery = "", ledModel = "", ledRoute = 0, ledComputer = "", ledDay = "", ledVia = "";

const LED_PAGE = 100;
// Remember the chart metric; start each app load split by model.
let ledMetric = "tokens", ledSplit = "model";
try {
  const m = localStorage.getItem("magpie.ledMetric");
  if (["tokens", "cost", "calls", "speed", "ttft", "traffic"].includes(m)) ledMetric = m;
} catch {}
// Columns or lines (molvqingtai on Discord), kept per viewer as the metric
// is; anything but "line", or a read that fails, is columns.
let ledLine = false;
try { ledLine = localStorage.getItem("magpie.ledChart") === "line"; } catch {}

// The filters a click set for the reader rather than one they picked in a
// filter's menu: someone in the chart's ranking or a day of its columns
// ("a click lists only theirs"), or a way in from elsewhere (the tray
// panel's Open Usage, a route Routing sent here). They last while the
// Requests are looked at, and go when the reader leaves them, for another
// tab or page (TJHHHH on Discord: a click on Codex in the ranking had
// every later visit list only Codex's requests). A filter picked in its
// menu stays, as one picked in a Mac app's does.
const ledLent = new Set();
const LED_UNLEND = {
  agent: () => { ledAgent = ""; },
  provider: () => { ledProvider = ""; },
  model: () => { ledModel = ""; ledQuery = ""; $("#ledQ").value = ""; },
  callerKey: () => { ledCallerKey = ""; },
  day: () => { ledDay = ""; },
  purpose: () => { ledPurpose = ""; },
  computer: () => { ledComputer = ""; },
  via: () => { ledVia = ""; },
};
// the reader picked this filter themselves: it stays
const ledOwn = (k) => ledLent.delete(k);

let ledRouteInfo = null, ledBeforeRoute = null;
window.openUsageRoute = (route) => {
  if (!ledBeforeRoute) ledBeforeRoute = { period, ledOffset, ledPurpose, ledAgent, ledProvider, ledAccount, ledCallerKey, ledFailed, ledRetried, ledQuery, ledModel, ledComputer, ledDay, ledVia, lent: [...ledLent] };
  ledRoute = route.id;
  ledRouteInfo = route;
  ledReq = null;
  ledOffset = 0; ledPurpose = ""; ledAgent = ""; ledProvider = ""; ledAccount = ""; ledCallerKey = ""; ledFailed = false; ledRetried = false; ledQuery = ""; ledModel = ""; ledComputer = ""; ledVia = "";
  ledDay = "";
  ledLent.clear();
  $("#ledQ").value = "";
  period = "all";
  usageTab = "requests";
  ledger = null;
  show("usage");
};
// Routing's account list sends its reader to each account's
// allowances in full: the Overview, its tab not kept as the reader's own
window.openUsageOverview = () => {
  if (usageTab === "requests") ledLeave();
  usageTab = "usage";
  show("usage");
};
// the Library's MCP activity sends its reader to the calls themselves:
// the Requests of MCP tool calls over its period, the filter lent, so it
// goes once the Requests are left (the owner, 11-27)
window.openUsageMCP = (p) => {
  if (ledRoute) ledRouteOff();
  if (usageTab === "requests") ledLeave();
  ledReq = null;
  ledOffset = 0;
  ledPurpose = "kind:mcp";
  ledLent.add("purpose");
  period = p === "24h" ? "last:24h" : p === "30d" ? "30d" : "7d";
  usageTab = "requests";
  ledger = null;
  show("usage");
};
// the one request a route from Routing listed gives way to the list as it
// was before it
function ledRouteOff() {
  ledRoute = 0; ledRouteInfo = null;
  if (ledBeforeRoute) {
    ({ period, ledOffset, ledPurpose = "", ledAgent, ledProvider, ledAccount = "", ledCallerKey, ledFailed, ledRetried = false, ledQuery, ledModel, ledComputer = "", ledDay = "", ledVia = "" } = ledBeforeRoute);
    ledLent.clear();
    for (const k of ledBeforeRoute.lent || []) ledLent.add(k);
  }
  ledBeforeRoute = null;
  $("#ledQ").value = ledQuery;
}
// ledLeave: the reader leaves the Requests; what a click lent them goes
// (the rows drawn for them aren't shown again on the way back)
function ledLeave(away) {
  // a request's own page goes with the list it was opened from; leaving
  // the page, the list keeps its place for the way back (Routing's View
  // usage)
  if (ledReq) {
    ledReq = null;
    $("#ledReqPane").replaceChildren();
    ledReqShown();
    if (away) { const v = $("#view-usage"); v.scrollTop = ledReqAt; window.arrived?.(v); }
  }
  const routed = !!ledRoute;
  if (routed) ledRouteOff();
  if (!ledLent.size && !routed) return;
  for (const k of ledLent) LED_UNLEND[k]();
  ledLent.clear();
  ledOffset = 0;
  ledger = null;
}

function ledParams(extra) {
  const q = new URLSearchParams({ period });
  if (usageZone()) q.set("tz", usageZone());
  if (ledDay) q.set("day", ledDay);
  if (ledAgent) q.set("agent", ledAgent);
  if (ledPurpose) q.set("purpose", ledPurpose);
  if (ledProvider) q.set("provider", ledProvider);
  if (ledAccount) q.set("account", ledAccount);
  if (ledComputer) q.set("computer", ledComputer);
  if (ledCallerKey) q.set("callerKey", ledCallerKey);
  if (ledVia) q.set("via", ledVia);
  if (ledRoute) q.set("route", ledRoute);
  if (ledFailed) q.set("failed", "1");
  if (ledRetried) q.set("retried", "1");
  if (ledModel) q.set("model", ledModel);
  else if (ledQuery.trim()) q.set("q", ledQuery.trim());
  if (extra) for (const k in extra) q.set(k, extra[k]);
  return q.toString();
}

// One read of the ledger at a time (Vantiboo1ean, ~750k requests): the page
// asked again while it is read (the refresh button, the timer) waits for
// that read, and another page or filter cancels it. Each pick and press
// used to send one more, and a long history's reads, all still running,
// took the browser's few connections to magpie, so the page never came.
// flight: { want, ctl, p }
const ledFlights = { page: null, heat: null };
function ledRead(kind, path, want) {
  const was = ledFlights[kind];
  if (was?.want === want) return was.p;
  was?.ctl.abort();
  const ctl = new AbortController();
  const f = { want, ctl, p: api(path + want, undefined, undefined, ctl.signal) };
  ledFlights[kind] = f;
  const done = () => { if (ledFlights[kind] === f) ledFlights[kind] = null; };
  f.p.then(done, done);
  return f.p;
}
const ledAborted = (e) => e?.name === "AbortError";

// quiet: a refresh while it's looked at, redrawn only on a change.
// "open": the page opened again on the rows it showed (#4064, xisdumpling):
// they stay as they are while read, are drawn again only on a change, and
// that redraw (a hundred rows, their chart and heatmap) waits for the
// sidebar to settle on the page, not stopping it halfway
async function loadLedger(quiet) {
  if (!ledger && !quiet) renderLedgerLoading();
  // a pick over rows shown: they stay, dimmed, till its answer comes, so
  // the pick is seen taken (#1990, overstarry: over a long history the
  // read takes seconds, and the table sat as it was, as if the pick
  // hadn't been)
  else if (!quiet) ledPending(true);
  loadLedHeat().catch(() => {});
  const want = ledParams({ offset: ledOffset, limit: LED_PAGE });
  const read = ledRead("page", "usage/requests?", want);
  // a pick, or the page opened, read past a moment turns the refresh, as
  // the timer's read does (a timer's own read is turned by refreshUsage)
  if (quiet !== true) usageReading(read, $("#usageReload"));
  let l;
  try { l = await read; } catch (e) {
    if (ledAborted(e)) return; // another page or filter was picked, and is read instead
    ledPending(false);
    throw e;
  }
  if (want !== ledParams({ offset: ledOffset, limit: LED_PAGE })) return; // another page or filter was picked meanwhile
  ledPending(false);
  if (quiet && JSON.stringify(l) === JSON.stringify(ledger)) return;
  if (quiet === "open") {
    const was = ledger;
    await navSettled();
    if (ledger !== was || want !== ledParams({ offset: ledOffset, limit: LED_PAGE })) return; // read again or drawn meanwhile
  }
  ledger = l;
  ledgerWant = want;
  if (view === "usage" && usageTab === "requests") renderLedger();
}
// navSettled: the sidebar's move to a page opened (navTopStep's spring,
// navSubEnter's tabs coming in) has run its course, or 700ms have passed
function navSettled() {
  const until = performance.now() + 700;
  return new Promise((done) => {
    const look = () => performance.now() < until && (window.navTop?.raf || document.querySelector("#nav .nav-sub.moving")) ? requestAnimationFrame(look) : done();
    look();
  });
}

// The figures of the range on hand wait dimmed too, the sum in the head
// with them: a 7 days' were left as they were while the 30 days' took a
// minute to read, as if the pick hadn't been (@xiaoyuZorro on X). The
// heatmap stays: it is the year's, whatever the range.
function ledPending(on) {
  const wrap = $("#ledWrap");
  for (const e of [wrap, $("#ledDash"), $("#ledSum"), $("#ledVia"), $("#usageCost")]) e.classList.toggle("led-pending", on);
  if (on) wrap.setAttribute("aria-busy", "true");
  else wrap.removeAttribute("aria-busy");
}

function renderLedgerLoading() {
  const view = $("#view-usage");
  view.classList.add("loading");
  view.setAttribute("aria-busy", "true");
  renderPeriod(true);
  $("#usageCost").replaceChildren(el("span", "skeleton sk-cost"));
  $("#ledSum").textContent = "";
  $("#ledPager").hidden = true;
  const wrap = $("#ledWrap");
  wrap.classList.remove("none");
  wrap.replaceChildren();
  $("#ledHScroll").hidden = true;
  for (let i = 0; i < 5; i++) {
    const r = el("div", "led-sk");
    r.append(el("span", "skeleton sk-line"));
    wrap.append(r);
  }
}

// callerLine: a request's agent (as at says it), then its gateway key's
// name in a span of its own: the name is the user's own label (own-name),
// so Hide accounts doesn't hide it as an account of the same text
// (0xBCD18E on X)
function callerLine(r, at) {
  const s = el("span", "", r.via ? t("{agent} · via {host}", { agent: at, host: r.via }) : at);
  const key = r.callerKeyLabel || r.callerKeyName;
  if (key) s.append(s.textContent ? " · " : "", el("span", "own-name", key));
  return s;
}

function ledTime(when) {
  const d = new Date(when), now = new Date();
  const opts = { hour: "2-digit", minute: "2-digit", second: "2-digit", ...hourClock() };
  if (d.toDateString() !== now.toDateString()) Object.assign(opts, { month: "short", day: "numeric" });
  return d.toLocaleString(intlLang(), opts);
}
// a model id of the row as the Providers page names the model (its
// model_name), when it is the row's model; the id itself otherwise
const ledNamed = (r, id) => (r.model_name && id && String(id).toLowerCase() === String(r.model || "").toLowerCase() ? r.model_name : id);
// the model the reply named: amber, as the Routing page's tag, when it is
// another than the one sent; plain when it is that one under a dated name,
// or the member a remote magpie's routing group sent it to, said in its title,
// by the name the Providers page shows when it is the model sent, its id on hover
function ledServed(r) {
  if (!r.served) return el("span", "faint", "—");
  if (r.routed && !r.swapped) {
    const k = el("span", "muted model-value routed", r.served);
    k.title = window.routedWhy ? window.routedWhy({ model: r.model, served: r.served }) : "";
    return k;
  }
  if (!r.swapped) {
    const k = el("span", "model-value", ledNamed(r, r.served));
    if (k.textContent !== r.served) k.title = r.served;
    return k;
  }
  const k = el("span", "swap", r.served);
  k.title = window.swapWhy ? window.swapWhy({ model: r.model, served: r.served }) : "";
  return k;
}

// the protocol a request was sent upstream in, told by the path it went
// out on, and the one its agent spoke when that was another: the
// endpoint reads "/v1/chat/completions → /v1/messages" for a request
// translated, the agent's own path alone for one sent as it came (蓝猫 on
// Discord). null for a request with no path kept, a session file's. Gemini's
// is generateContent, or streamGenerateContent streamed (Gemini CLI's,
// Vertex AI's).
const ledProtoOf = (path) => /\/messages\b/.test(path) ? "Anthropic" : /\/responses\b/.test(path) ? "Responses"
  : /\/chat\/completions\b/.test(path) ? "Chat" : /[gG]enerateContent|\/generate\b/.test(path) ? "Gemini" : "";
function ledProtos(r) {
  if (!r.ep) return null;
  const [a, b] = String(r.ep).split(" → ");
  const from = ledProtoOf(a), to = b ? ledProtoOf(b) : from;
  if (!to) return null;
  return { from: from || to, to };
}
function ledProtoBadge(r) {
  const p = ledProtos(r);
  if (!p) return null;
  // "· WS" for one that went over the Responses WebSocket (matrix0487)
  const k = el("span", "src proto proto-" + p.to.toLowerCase(), (p.from !== p.to ? p.from + " → " + p.to : p.to) + (r.ws ? " · WS" : ""));
  k.title = p.from !== p.to ? t("The agent spoke {from}; sent upstream as {to}", p) : t("Sent upstream as {to}, as the agent spoke it", p);
  return k;
}

// a request that failed: told by its status, or, for one read from a
// session file, which records none, by the error that ended it. One its
// agent canceled (r.canceled: a reply stopped, or the next message sent
// while it came) saw no error, and is no failure
const ledFailed_ = (r) => !r.canceled && (r.status >= 400 || !!r.err);
const ledKey = (r) => [r.t, r.agent, r.model, r.rid, r.session, r.computer || ""].join("|");
// the address a request came from, as the gateway's connection gave it:
// loopback is this computer
const ledFromHere = (ip) => /^(127\.|::1$|::ffff:127\.)/.test(ip);
const ledSource = (ip) => ledFromHere(ip) ? t("This computer") + " · " + ip : ip;

// One request on a page of its own (geesehowardt7 on X: a click on a
// request took them to Routing, which wasn't what they asked; they wanted
// that request's own record, and where it came from). A row's click or
// Enter pushes the page over the list, as a Mac app's list pushes an
// item's, with Requests ‹ (or Escape) back to the list where it was left.
// Routing is a link inside it. It lasts across a refresh, and goes with
// the Requests (ledLeave).
let ledReq = null; // { key, r }
let ledReqAt = 0; // where the page was scrolled in the list
function ledReqShown() {
  const on = usageTab === "requests" && !!ledReq;
  $("#ledgerPane").hidden = usageTab !== "requests" || on;
  $("#ledReqPane").hidden = !on;
  $("#view-usage").classList.toggle("led-req-on", on);
  if (usageTab === "requests") $("#period").hidden = on;
  // the list's sideways scrollbar at once, not a frame later: the room
  // it takes is in the place the list goes back to
  if (usageTab === "requests" && !on) ledHScroll();
}
function ledReqOpen(r, e) {
  const v = $("#view-usage");
  ledReqAt = v.scrollTop;
  ledReq = { key: ledKey(r), r };
  renderLedReq();
  ledReqShown();
  // the page starts at its top, the list's place kept for the way back
  if (window.scrollOnPurpose?.(e)) { v.scrollTop = 0; window.arrived?.(v); }
  $("#ledReqPane .led-req-back")?.focus({ preventScroll: true });
}
function ledReqClose(e) {
  if (!ledReq) return;
  const key = ledReq.key;
  ledReq = null;
  $("#ledReqPane").replaceChildren();
  ledReqShown();
  const v = $("#view-usage");
  if (e && window.scrollOnPurpose?.(e)) {
    v.scrollTop = ledReqAt;
    window.arrived?.(v);
  }
  // the row it was opened from has the keyboard again
  const row = [...document.querySelectorAll("#ledWrap .led-row")].find((x) => x.dataset.key === key);
  row?.focus({ preventScroll: true });
}
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape" || e.defaultPrevented || e.repeat || !ledReq || $("#view-usage").hidden || $("#ledReqPane").hidden) return;
  // a menu, a dialog or a field takes its own Escape first
  if (document.querySelector(".proto-menu, dialog[open]") || e.target.closest?.("input, textarea, [contenteditable]")) return;
  e.preventDefault();
  ledReqClose(e);
});
function renderLedReq() {
  const pane = $("#ledReqPane");
  if (!pane || !ledReq) return;
  const r = ledReq.r;
  const bar = el("div", "led-req-bar");
  const back = el("button", "text led-req-back");
  back.type = "button";
  back.append(svg("m9.5 3.5-4.5 4.5 4.5 4.5", 12, 1.7), el("span", "", t("Requests")));
  back.onclick = (e) => ledReqClose(e);
  // the mouse's Back takes it, and Forward opens it again (backforward.js)
  back.dataset.back = "";
  back.forward = () => (e) => ledReqOpen(r, e);
  bar.append(back);
  const head = el("div", "led-req-head");
  const title = el("h2", "led-req-title", ledNamed(r, r.served || r.model) || r.req_name || r.req || t(r.agentName || r.agent || "—"));
  const bad = ledFailed_(r);
  head.classList.toggle("bad", bad);
  head.classList.toggle("gone", !bad && !!r.canceled);
  const st = el("span", "st");
  st.append(el("i", "dot"), document.createTextNode(r.status ? String(r.status) : bad ? t("Failed") : t("Succeeded")));
  head.append(title, st);
  pane.replaceChildren(bar, head, ledDetail(r));
}

// the service tier of a request (OpenAI's words: priority, flex, default…):
// what the client asked for, what went out to the vendor when that differs
// (a fast pick, a plan without Ultrafast), and what the vendor's reply said
// it ran at. Each is told only when the row has it: a tier the reply never
// named is not said to have been served.
function ledTierText(r) {
  const parts = [];
  if (r.tier_asked) parts.push(t("asked {tier}", { tier: r.tier_asked }));
  if (r.tier_sent && r.tier_sent !== r.tier_asked) parts.push(t("sent {tier}", { tier: r.tier_sent }));
  // a fast tier that went out without it: the upstream turned it away and
  // it was asked again at the usual speed (#8107), or its provider isn't
  // sent tiers
  else if (!r.tier_sent && ["priority", "ultrafast", "fast"].includes(r.tier_asked)) parts.push(t("not sent fast"));
  if (r.tier_served) parts.push(t("answered {tier}", { tier: r.tier_served }));
  return parts.join(" · ");
}

// ledShown: the account or key a request went out on, by the name it has
// now (shownOf, app.js): a row keeps the vendor's user, or the key's id
// and its name at the time of the call.
const ledShown = (r) => shownOf(r.provider, r.providerAccount, !r.providerAccount && r.providerKeyId, r.providerKeyName);
// ledHost: where it went, its account by that name: chatgpt.com as Work
function ledHost(r) {
  const a = r.providerAccount, h = r.host || "", i = h.toLowerCase().lastIndexOf(" as ");
  return a && i >= 0 && h.slice(i + 4).toLowerCase() === a.toLowerCase() ? h.slice(0, i + 4) + ledShown(r).text : h;
}

// what is known of one request: when, who sent it and from where, what
// it asked for and what answered, what it cost and took, the id its
// vendor gave it, the path it went to, and, if it failed, what the vendor
// said
function ledDetail(r) {
  const dl = el("dl", "led-dl");
  const add = (name, value, cls, title) => {
    if (value === "" || value == null) return;
    dl.append(el("dt", "", t(name)), Object.assign(el("dd", cls || "", value), { title: title || "" }));
  };
  add("Time", new Date(r.t).toLocaleString(intlLang(), { year: "numeric", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit", ...hourClock() }), "led-when");
  {
    const name = r.agentName || r.agent;
    const at = r.computerName ? t("{agent} · on {computer}", { agent: name, computer: r.computerName }) : name;
    const who = el("span", "who");
    who.append(icon(r.icon || "generic"), callerLine(r, at));
    add("Agent", who);
    // a caller magpie doesn't know is given a name and an icon here
    // (TJHHHH on Discord: an Edge extension's and an app's calls were
    // "other"), which Usage, Requests, Sessions and Routing then show
    if (nameable(r)) {
      const dd = dl.lastElementChild;
      const go = el("button", "text led-name", t("Rename…"));
      go.type = "button";
      go.onclick = (e) => {
        e.stopPropagation();
        dd.replaceChildren(lookEditor(r, () => dd.replaceChildren(who, " ", go)));
      };
      dd.append(" ", go);
    }
  }
  // where it came from: kept by the gateway since this version; a row from
  // before, or one read from a session file or reported, has none
  // behind a proxy, the client it says it passed on, by the proxy's
  // address, and that it is the proxy's word under the pointer
  if (r.client_fwd && r.client_ip) add("Source IP", t("{client} via {proxy}", { client: r.client_fwd, proxy: ledSource(r.client_ip) }), "led-ip", t("{client}, as the proxy at {proxy} reported it", { client: r.client_fwd, proxy: r.client_ip }));
  else if (r.client_ip) add("Source IP", ledSource(r.client_ip), "led-ip");
  else if (!r.source && !r.computer && !r.via && r.agent !== "magpie") add("Source IP", t("Not recorded"), "muted led-ip");
  add("Requested", r.req_name || r.req, "", r.req_name ? r.req : "");
  {
    const where = [r.providerName && t(r.providerName), ledHost(r)].filter(Boolean).join(" · ");
    add("Provider", where);
  }
  {
    const s = ledShown(r);
    if (s.text) dl.append(el("dt", "", t("Account")), shownEl("dd", "", s));
  }
  // the id it went out under, when another than the model's (a variant a
  // plugin picked for the effort, a name set upstream): the model's on hover
  add("Sent", r.wire || ledNamed(r, r.model), r.wire ? "led-wire" : "", r.wire ? r.model + " → " + r.wire : r.model_name ? r.model : "");
  if (r.served) add("Served", ledServed(r));
  // the model the vendor's usage said it was counted against (WorkBuddy's
  // usage.quota.model), which only its route keeps: told when another
  // than the one that answered (suspen on Discord: Flash served, counted
  // as deepseek-v4.1-flash-economy)
  if (r.route_id && !r.computer && window.routeOf) {
    const after = dl.lastElementChild;
    window.routeOf(r.route_id, r.t).then((route) => {
      const counted = typeof route?.counted === "string" ? route.counted : "";
      if (!counted || counted.toLowerCase() === String(r.served || r.wire || r.model || "").toLowerCase() || after.parentNode !== dl) return;
      after.after(el("dt", "", t("Quota model")), el("dd", "led-counted", counted));
    });
  }
  add("Effort", r.effort);
  add("Service tier", ledTierText(r));
  if (ledFailed_(r)) {
    add("Status", r.status ? String(r.status) : "—", "bad");
    add("Error type", r.err_type, "bad");
    add("Upstream said", r.err, "said");
  } else {
    // how it went, here as well as in the row's last column, which a narrow
    // window leaves out of sight (#799)
    add("Status", r.canceled ? `${r.status} · ${t("canceled")}` : r.status ? String(r.status) : "");
  }
  if (Number.isFinite(r.ms) && r.ms > 0) add("Duration", ledTook(r.ms));
  // the way it was routed, the one link to Routing a request has
  // (with the Routing page switched off there is nowhere to see it)
  if (r.route_id) {
    const go = el("button", "text led-route-link", t("View routing"));
    go.onclick = (e) => { e.stopPropagation(); window.openRoute(r.route_id, r.t).catch((err) => status(err.message, "err")); };
    const dd = el("dd");
    dd.append(go);
    dl.append(el("dt", "", t("Routing")), dd);
  }
  if (r.computerName) add("Computer", r.computerName);
  // the client's own name, for one the user counts as an agent (#1958)
  add("Client", r.client);
  add("Cache hit rate", ledHitText(ledCacheHit(r)), "", ledCacheHit(r) === null ? "" : ledHitTip(r));
  // its tokens at every width, the cache's beside in and out: a prompt read
  // from the cache is told from one that missed it, whose input is the
  // whole of it, where the row's cache columns are out of sight (#1839).
  // In leaves the cache out, as Anthropic counts it.
  if (r.in || r.out || r.cache_read || r.cache_write || !ledFailed_(r)) {
    add("Tokens", t("{i} in · {o} out · {r} cache read · {w} cache creation", { i: ledNum(r.in || 0), o: ledNum(r.out || 0), r: ledNum(r.cache_read || 0), w: ledNum(r.cache_write || 0) }) + cacheTTLs(r, ledNum) + (r.cache_unknown ? " · " + t("The vendor doesn't count the cache") : ""), "led-tokens");
  }
  if (r.priced) add("Cost", fmtCost({ cost: r.cost, unpriced: 0 }, r.provider));
  if (r.credits != null) add("Credits", ledCredits({ credits: r.credits, credited: 1 }).textContent);
  if (ledRowSpeed(r)) add("Speed", [t("{n} tok/s", { n: ledNum(Math.round(ledRowSpeed(r))) }), ledWholeSpeed(r)].filter(Boolean).join(" · "));
  else if (ledFloorSpeed(r)) add("Speed", "≥" + t("{n} tok/s", { n: ledNum(Math.round(ledFloorSpeed(r))) }));
  // none, and why in words, for a reader who can't hover the dash (ohblue
  // on X: "why do some show no speed?")
  else if (!ledFailed_(r) && !r.canceled) add("Speed", "— " + ledNoSpeed_(r), "led-nospeed");
  // what went up to the vendor and came back, its tries summed, and what
  // DeepSeek's image files kept out of it (#5407); a row from before has
  // none of them, and says nothing
  if (r.up_bytes > 0) add("Sent upstream", fmtBytes(r.up_bytes));
  // and what it was made of, for a row whose body magpie read
  if (r.up_bytes > 0 && r.up_parts) {
    const p = ledUpParts({ up_bytes: r.up_bytes, up_measured: r.up_bytes, up_system: r.up_parts.system, up_tools: r.up_parts.tools, up_images: r.up_parts.images });
    add("Made of", LED_UP_PARTS.filter(([k]) => p[k] > 0).map(([k, label]) => t(label) + " " + fmtBytes(p[k])).join(" · "));
  }
  if (r.down_bytes > 0) add("Received", fmtBytes(r.down_bytes));
  // and how many images they were, for a row that kept it (matrix0487)
  if (r.image_files_saved > 0) add("Saved by image files", r.image_files > 0 ? t(r.image_files === 1 ? "{size} ({n} image)" : "{size} ({n} images)", { size: fmtBytes(r.image_files_saved), n: ledNum(r.image_files) }) : fmtBytes(r.image_files_saved));
  add("Request ID", r.rid);
  add("Endpoint", r.ep);
  const protos = ledProtos(r);
  // and the Responses WebSocket it went over, whose Sent upstream is then
  // what the socket was sent: a kept one's new input (matrix0487)
  const proto = protos ? (protos.from !== protos.to ? protos.from + " → " + protos.to : protos.to) : "";
  if (proto || r.ws) add("Protocol", proto && r.ws ? proto + " · WebSocket" : proto || "WebSocket");
  // why the upstream said its reply ended, in its own words: a reply that
  // ended too soon is told apart by it (蓝猫 on Discord)
  add("Upstream stop reason", r.stop);
  // the provider an aggregator (OpenRouter …) said answered behind it
  add("Upstream provider", r.upstream);
  add("Session ID", r.session);
  // a call that isn't a turn of the conversation says what it was for, as
  // the agent named it: a subagent's, a title, an approval check… — a
  // model the conversation never picked reads as what it is (#714)
  if (r.kind) add("Called for", window.kindName ? window.kindName(r.kind) : r.kind);
  // one magpie made by itself names the setting that picks its model or
  // turns it off, a click away (freefcw on X)
  add("Set in", ownAskLink(ownAsk(r), "led-own"));
  if (r.ttft_ms) add("First token", ledTook(r.ttft_ms));
  // of it, what came before the request went to the vendor, and the
  // vendor's wait from then to its first token. Before it, magpie's own
  // time is told apart from the tries that failed first, a wait for a
  // slot and connecting and sending the body (#1532: a vendor that held a
  // try ~100 s before its 503 read as 104 s in magpie); a record from
  // before they were kept has only the whole
  if (r.ttft_ms && r.sent_ms) {
    const split = r.own_ms != null;
    // of magpie's own, what went on masking it (Settings → Privacy)
    const masking = split && r.masking_ms > 0 ? Math.min(r.masking_ms, r.own_ms) : 0;
    if (masking) add("Masking", ledTook(masking));
    add("In magpie", ledTook((split ? r.own_ms : r.sent_ms) - masking));
    // and of it, what a group's classifier kept it waiting, which only its
    // route has (the ledger keeps no field for it): asked for a group's
    // call that spent long enough in magpie to have asked one
    if (split && r.route_id && window.routeDeciding && /^(group|auto)\//.test(r.req || "") && r.own_ms - masking >= 50) {
      const own = dl.lastElementChild, ownDt = own.previousElementSibling;
      window.routeDeciding(r.route_id, r.t).then((ms) => {
        const dec = Math.min(Math.round(ms), r.own_ms - masking);
        if (!(dec > 0) || own.parentNode !== dl) return;
        dl.insertBefore(el("dt", "", t("Classifier")), ownDt);
        dl.insertBefore(Object.assign(el("dd", "led-deciding", ledTook(dec)), { title: t("How long the routing group's classifier took to say which member this turn goes to") }), ownDt);
        own.textContent = ledTook(r.own_ms - masking - dec);
      });
    }
    if (split) {
      if (r.retried_ms > 0) add("Tries that failed first", ledTook(r.retried_ms));
      if (r.queued_ms > 0) add("Waiting for a slot", ledTook(r.queued_ms));
      const sending = r.sent_ms - r.own_ms - (r.retried_ms || 0) - (r.queued_ms || 0);
      if (sending > 0) add("Connecting and sending", ledTook(sending));
    }
    add("Vendor's first token", ledTook(Math.max(0, r.ttft_ms - r.sent_ms)));
  }
  if (r.reasoning) add("Reasoning tokens", ledNum(r.reasoning));
  if (r.pricing_model) add("API price reference", r.pricing_model);
  const detail = el("div", "led-detail");
  const box = el("div", "led-box");
  box.append(dl.childElementCount ? dl : el("span", "faint", t("Nothing more was kept of this request")));
  detail.append(box);
  return detail;
}

// ---- the totals and the trend over the requests listed
//
// A strip of four totals, then the trend of one metric — tokens, cost or
// requests — as columns by the hour, day or week, each told apart by provider,
// agent or model, beside a ranking of the same: which is the chart's legend
// and a way in (a click on a provider or agent lists only its requests). The
// server sums it all (the ledger's "series" and "by"); the tray panel's Usage
// tab draws the same from the same answer.

// the window's chart can also say how fast the replies came (#860), how
// long they took to begin (GoForceX on X), and how many bytes went up to
// the vendors and came back (songlairui on X: a lot of calls with base64
// images weigh on the network)
const LED_TREND = [...LED_METRICS, ["speed", "Speed"], ["ttft", "First token"], ["traffic", "Traffic"]];
// "modelAt" is a model at the provider it went to, so one model's speed at
// each provider is ranked side by side (inaction on Discord); "callerKey"
// the gateway key that made it, "none" for calls with none, offered while
// the period has a key's calls (#2521)
const LED_SPLITS = [["model", "Model"], ["modelAt", "Model · provider"], ["provider", "Provider"], ["agent", "Agent"], ["callerKey", "Gateway key"]];
// a count said short (fmtN: 1.2M, 35K, 12.3 万) with its exact value for a
// tooltip, nothing when the two read the same (skyhuang1994 on Discord:
// "看这么长串的数字有点懵逼")
const exactN = (n) => fmtN(n ||= 0) == String(n) ? "" : ledNum(n);
const tipOf = (...lines) => lines.filter(Boolean).join("\n");
// cacheTTLs: a call's cache writes split by how long they are kept, where
// some were for an hour (Anthropic bills those at 2× input, 5 minutes'
// at 1.25×); nothing when none were
function cacheTTLs(x, fmt) {
  const h = Math.min(x.cache_write_1h || 0, x.cache_write || 0);
  return h ? " · " + t("{m} for 5 minutes, {h} for an hour", { m: fmt(x.cache_write - h), h: fmt(h) }) : "";
}
// the rail's thumb drags the ranking; a click on the rail takes it there
function ledRail(rail, box) {
  box.rail = rail;
  rail.onpointerdown = (e) => {
    if (e.button !== 0) return;
    e.preventDefault();
    const end = box.scrollHeight - box.clientHeight, thumb = rail.firstChild.offsetHeight, room = rail.clientHeight - thumb;
    if (end <= 0 || room <= 0) return;
    if (e.target !== rail.firstChild) {
      // the thumb's middle to where the rail was clicked
      const y = e.clientY - rail.getBoundingClientRect().top - thumb / 2;
      box.scrollTop = (Math.max(0, Math.min(room, y)) / room) * end;
    }
    const y0 = e.clientY, top0 = box.scrollTop;
    rail.setPointerCapture(e.pointerId);
    rail.classList.add("drag");
    rail.onpointermove = (m) => { box.scrollTop = top0 + ((m.clientY - y0) / room) * end; };
    rail.onpointerup = rail.onpointercancel = () => {
      rail.classList.remove("drag");
      rail.onpointermove = rail.onpointerup = rail.onpointercancel = null;
    };
  };
}

// the request list's status filter: "" for all, "failed" or "retried"
const ledStatusOf = () => ledFailed ? "failed" : ledRetried ? "retried" : "";
function ledShowStatus(to) {
  if (to === ledStatusOf()) return;
  ledFailed = to === "failed";
  ledRetried = to === "retried";
  ledOffset = 0;
  loadLedger().catch((e) => status(e.message, "err"));
}

// ---------- model speed ranking ----------
//
// Each model's median speed, first-token wait and whole request's time
// (Jiabubu on Discord) over the period's
// requests (@flying_crp on X: how slow is gpt, really), counted by the
// ledger with the page (usage.ModelSpeed): failed, canceled and short
// replies are left out. Sortable by any column; the fastest first.
let ledSpeedSort = { key: "tps", dir: -1 };
// by model, or each model on each provider it went to (skingstyle48487 on
// X, with a dozen relays: which one is slow, which one fails, which one
// answers with another model), kept as left
let ledSpeedBy = "model";
try { ledSpeedBy = localStorage.getItem("magpie.ledSpeedBy") === "provider" ? "provider" : "model"; } catch {}
const LED_SPEED_COLS = [
  { key: "name", label: "Model", dir: 1 },
  { key: "tps", label: "Speed", dir: -1 },
  { key: "ttft_ms", label: "First token", dir: 1 },
  { key: "ms", label: "Duration", dir: 1 },
  { key: "requests", label: "Requests", dir: -1 },
];
// a provider's row counts its tries, and how many failed or were answered
// by another model, beside the speed of those answered
const LED_PROV_COLS = [
  { key: "name", label: "Model", dir: 1 },
  { key: "tps", label: "Speed", dir: -1 },
  { key: "ttft_ms", label: "First token", dir: 1 },
  { key: "ms", label: "Duration", dir: 1 },
  { key: "tries", label: "Requests", dir: -1 },
  { key: "fail", label: "Failed", dir: -1 },
  { key: "swapped", label: "Other model", dir: -1 },
  { key: "right", label: "Answers", dir: -1 },
  { key: "tools", label: "Tool calls", dir: -1 },
];
const ledFail = (x) => x.tries ? (x.failed || 0) / x.tries : 0;
// the last check of each model on each provider (relaycheck.js relayKeep):
// its right answers and right tool calls, set beside the other providers'
function ledChecks() {
  try { return JSON.parse(localStorage.getItem("magpie.relayChecks") || "{}") || {}; } catch { return {}; }
}
const ledCheckShare = (x, key) => {
  const c = x.check, of = c && (key === "tools" ? c.tools_of : c.of);
  return of ? (key === "tools" ? c.tools : c.right) / of : -1;
};
let ledSpeedLast;
window.addEventListener("magpie-relay-checked", () => { if (ledSpeedLast && $("#ledSpeed")) drawLedSpeed(ledSpeedLast); });
function ledSpeedOrder(list) {
  const { key, dir } = ledSpeedSort;
  const nm = (x) => (x.name || x.model) + (x.provider_name ? "\u0000" + x.provider_name : "");
  return [...list].sort((a, b) => {
    // a model with nothing measured goes last, whichever way it is sorted
    if (key === "tps" || key === "ttft_ms" || key === "ms") {
      const x = a[key] || 0, y = b[key] || 0;
      if (!x !== !y) return x ? -1 : 1;
      if (x !== y) return dir * (x - y);
    } else if (key === "name") {
      const c = nm(a).localeCompare(nm(b));
      if (c) return dir * c;
    } else if (key === "fail") {
      const c = ledFail(a) - ledFail(b);
      if (c) return dir * c;
    } else if (key === "right" || key === "tools") {
      // a provider not checked goes last, whichever way it is sorted
      const x = ledCheckShare(a, key), y = ledCheckShare(b, key);
      if ((x < 0) !== (y < 0)) return x < 0 ? 1 : -1;
      if (x !== y) return dir * (x - y);
    } else if ((a[key] || 0) !== (b[key] || 0)) return dir * ((a[key] || 0) - (b[key] || 0));
    return (b.requests ?? b.tries) - (a.requests ?? a.tries) || nm(a).localeCompare(nm(b));
  });
}
function drawLedSpeed(l) {
  const box = $("#ledSpeed");
  ledSpeedLast = l;
  const byProv = ledSpeedBy === "provider";
  const checks = byProv ? ledChecks() : {};
  // a row of a model a router picked is checked as the router: the model
  // the check can ask for, as the Models list's actions act on it
  const list = ((byProv ? l.provider_speeds : l.speeds) || []).map((x) => byProv ? { ...x, check: checks[x.provider + "\u0000" + (x.asked || x.model)] } : x);
  box.hidden = !(l.speeds?.length || l.provider_speeds?.length);
  box.replaceChildren();
  if (box.hidden) return;
  const head = el("div", "led-bar");
  const title = el("b", "led-spd-t", t("Model speed"));
  title.title = t("Medians of the answered requests that wrote {n} tokens or more", { n: l.speed_min || 100 });
  const by = sessSegs([["model", "Models"], ["provider", "Providers"]], ledSpeedBy, (to) => {
    ledSpeedBy = to;
    try { localStorage.setItem("magpie.ledSpeedBy", to); } catch {}
    if (!LED_SPEED_COLS.concat(to === "provider" ? LED_PROV_COLS : []).some((c) => c.key === ledSpeedSort.key)) ledSpeedSort = { key: "tps", dir: -1 };
    drawLedSpeed(l);
    $("#ledSpeed .segs .opt.on")?.focus({ preventScroll: true });
  });
  by.classList.add("led-spd-by");
  head.append(title, el("span", "grow"), by);
  // Other model shows once a reply named another model than the one asked
  // for, and Answers and Tool calls once a provider was checked; nothing
  // to say before
  const checked = list.some((x) => x.check);
  const cols = byProv ? LED_PROV_COLS.filter((c) => (c.key !== "swapped" || list.some((x) => x.swapped)) && (!["right", "tools"].includes(c.key) || checked)) : LED_SPEED_COLS;
  if (!cols.some((c) => c.key === ledSpeedSort.key)) ledSpeedSort = { key: "tps", dir: -1 };
  const table = el("table", "led-spd" + (byProv ? " by-prov" : ""));
  const hr = el("tr");
  for (const c of cols) {
    const th = el("th", c.key === "name" ? "nm" : "n");
    const on = ledSpeedSort.key === c.key;
    th.setAttribute("aria-sort", on ? (ledSpeedSort.dir > 0 ? "ascending" : "descending") : "none");
    const b = el("button", "led-spd-h" + (on ? " on" : ""), t(c.label));
    b.type = "button";
    if (c.key === "fail") b.title = t("Tries that failed, those handed on to another provider too");
    if (c.key === "swapped") b.title = t("Replies that named another model than the one asked for");
    if (c.key === "right") b.title = t("Right answers in the last check of the model on this provider");
    if (c.key === "tools") b.title = t("Right tool calls in the last check of the model on this provider");
    b.onclick = () => {
      ledSpeedSort = on ? { key: c.key, dir: -ledSpeedSort.dir } : { key: c.key, dir: c.dir };
      drawLedSpeed(l);
      $("#ledSpeed .led-spd-h.on")?.focus({ preventScroll: true });
    };
    th.append(b);
    hr.append(th);
  }
  if (byProv) hr.append(el("th", "act"));
  const thead = el("thead");
  thead.append(hr);
  const body = el("tbody");
  for (const x of ledSpeedOrder(list)) {
    const tr = el("tr");
    const name = el("td", "nm", x.name || x.model);
    name.title = x.name || x.model;
    if (byProv) {
      const sub = el("div", "led-spd-prov", x.provider_name || x.provider);
      name.title += " · " + sub.textContent;
      name.append(sub);
    }
    tr.append(name,
      el("td", "n" + (x.tps ? "" : " faint"), x.tps ? t("{n} tok/s", { n: ledNum(Math.round(x.tps)) }) : "—"),
      el("td", "n" + (x.ttft_ms ? "" : " faint"), x.ttft_ms ? ledTook(x.ttft_ms) : "—"),
      el("td", "n" + (x.ms ? "" : " faint"), x.ms ? ledTook(x.ms) : "—"));
    if (!byProv) {
      tr.append(el("td", "n", ledNum(x.requests)));
      body.append(tr);
      continue;
    }
    const f = ledFail(x);
    const fail = el("td", "n" + (x.failed ? "" : " faint"), x.failed ? (f < 0.001 ? "<0.1%" : (f * 100).toFixed(f < 0.1 ? 1 : 0) + "%") : "0");
    fail.title = t("{n} of {m} failed", { n: ledNum(x.failed || 0), m: ledNum(x.tries) });
    tr.append(el("td", "n", ledNum(x.tries)), fail);
    if (cols.some((c) => c.key === "swapped")) {
      const sw = el("td", "n" + (x.swapped ? "" : " faint"), ledNum(x.swapped || 0));
      sw.title = t("{n} of {m} replies named another model", { n: ledNum(x.swapped || 0), m: ledNum(x.tries) });
      tr.append(sw);
    }
    for (const key of checked ? ["right", "tools"] : []) {
      const c = x.check, of = c && (key === "tools" ? c.tools_of : c.of), n = c && (key === "tools" ? c.tools : c.right);
      const td = el("td", "n" + (!of ? " faint" : n < of ? " off" : ""), of ? n + "/" + of : "—");
      if (of) td.title = t("{n} of {m} right, checked {when}", { n, m: of, when: ago(c.at) });
      tr.append(td);
    }
    // a check of this model on this provider: a few small real calls, made
    // only on the press (relaycheck.js)
    const act = el("td", "act");
    const go = el("button", "text led-spd-check", t("Check…"));
    go.type = "button";
    const checkName = x.asked ? (x.name || "").split(" \u2192 ")[0] || x.asked : x.name || x.model;
    go.title = t("Check {model} on {provider} with a few small real calls", { model: checkName, provider: x.provider_name || x.provider });
    go.onclick = async () => {
      try { window.relayCheck || await import(new URL("relaycheck.js", document.baseURI).href); } catch (err) { return status(err.message, "err"); }
      relayCheck(x.provider, x.asked || x.model, x.provider_name || x.provider, checkName);
    };
    act.append(go);
    tr.append(act);
    body.append(tr);
  }
  table.append(thead, body);
  const scroll = el("div", "led-spd-scroll");
  scroll.append(table);
  box.append(head, scroll);
}

// each MCP tool's calls in the period, while the purpose picks the tool
// calls (tomtanir and lyl50478600 on X): how many, how often, how many
// failed, the most called first (usage.ToolCalls). Their rows are below.
function drawLedTools(l) {
  const box = $("#ledTools");
  const list = l.tools || [];
  box.hidden = !list.length;
  box.replaceChildren();
  if (box.hidden) return;
  const head = el("div", "led-bar");
  head.append(el("b", "led-spd-t", t("Tool calls")), el("span", "grow"));
  // how each server and tool is doing, in the Library's MCP calls view
  // (the owner, 11-29), on this period where it has one
  {
    const more = el("button", "text led-tools-more", t("MCP calls"));
    more.type = "button";
    more.append(el("span", "led-tools-chev", "›"));
    more.onclick = async () => {
      const p = period === "last:24h" || period === "today" ? "24h" : period === "30d" ? "30d" : "7d";
      if (await window.show("library") !== false) magpie.call("library", "mcpCalls", p);
    };
    head.append(more);
  }
  const table = el("table", "led-spd led-tools by-prov");
  const hr = el("tr");
  for (const [label, cls] of [["Tool", "nm"], ["Calls", "n"], ["Per day", "n"], ["Failed", "n"]]) hr.append(el("th", cls, t(label)));
  const thead = el("thead");
  thead.append(hr);
  const body = el("tbody");
  const rate = (n) => n.toLocaleString(intlLang(), { maximumFractionDigits: n < 10 ? 1 : 0 });
  for (const x of list) {
    const tr = el("tr");
    const name = el("td", "nm", x.tool || "—");
    const server = el("div", "led-spd-prov", x.server || "magpie");
    name.append(server);
    name.title = (x.tool || "—") + " · " + server.textContent;
    const fail = el("td", "n" + (x.failed ? " off" : " faint"), ledNum(x.failed || 0));
    fail.title = t("{n} of {m} failed", { n: ledNum(x.failed || 0), m: ledNum(x.calls) });
    tr.append(name, el("td", "n", ledNum(x.calls)), el("td", "n", rate(x.per_day || 0)), fail);
    body.append(tr);
  }
  table.append(thead, body);
  const scroll = el("div", "led-spd-scroll");
  scroll.append(table);
  box.append(head, scroll);
}

// ---- what the bytes sent upstream were made of (theforeveriris on X:
// "8.6 GB up from plain-text projects?"). Every request sends the whole
// conversation again, so a request's bytes are about its context; the
// card says so, splits the bytes of the requests whose body magpie read
// into the system prompt, the tools' definitions, images and the
// conversation, and lists them by agent and by model, each with its bytes
// a request. Opened from the ↑ on the Requests card, kept open as left.
let ledUpOpen = false;
try { ledUpOpen = localStorage.getItem("magpie.ledUp") === "1"; } catch {}
const LED_UP_PARTS = [
  ["conv", "Conversation", "c1"],
  ["tools", "Tool definitions", "c2"],
  ["system", "System prompt", "c3"],
  ["images", "Images", "c4"],
  ["rest", "Not measured", ""],
];
function ledUpParts(x) {
  const sys = x.up_system || 0, tools = x.up_tools || 0, images = x.up_images || 0;
  const measured = Math.min(x.up_measured || 0, x.up_bytes || 0);
  return { conv: Math.max(0, measured - sys - tools - images), tools, system: sys, images, rest: Math.max(0, (x.up_bytes || 0) - measured) };
}
const ledUpEach = (x) => (x.up_calls > 0 ? (x.up_bytes || 0) / x.up_calls : 0);
function drawLedUp(l, entering) {
  const box = $("#ledUp");
  box.hidden = !ledUpOpen || !(l.up_bytes > 0);
  box.replaceChildren();
  if (box.hidden) return;
  const head = el("div", "led-bar");
  head.append(el("b", "led-spd-t", t("Sent upstream")), el("span", "grow"));
  const each = ledUpEach(l);
  if (each) head.append(el("span", "led-up-each", t("≈ {size} a request", { size: fmtBytes(each) })));
  const close = el("button", "text led-up-x", "×");
  close.type = "button";
  close.setAttribute("aria-label", t("Close"));
  close.onclick = () => ledUpToggle(false);
  head.append(close);
  const note = el("p", "led-up-note", t("Each request sends the whole conversation again, with the system prompt and the tools' definitions, so a request's bytes grow with its context."));
  const parts = ledUpParts(l);
  const bar = el("div", "led-up-bar");
  bar.setAttribute("role", "img");
  const legend = el("div", "led-up-legend");
  const said = [];
  for (const [key, label, c] of LED_UP_PARTS) {
    const n = parts[key];
    if (!(n > 0)) continue;
    const share = n / l.up_bytes;
    const seg = el("i", "led-up-seg " + key);
    if (c) seg.style.background = "var(--" + c + ")";
    seg.style.flexGrow = String(share);
    seg.title = t(label) + ": " + fmtBytes(n) + " (" + (100 * share).toFixed(1) + "%)";
    bar.append(seg);
    const item = el("span", "led-up-key " + key);
    const dot = el("i", "dot");
    if (c) dot.style.background = "var(--" + c + ")";
    item.append(dot, el("span", "", t(label)), el("b", "", fmtBytes(n)), el("span", "pc", (100 * share < 1 ? "<1" : Math.round(100 * share)) + "%"));
    if (key === "rest") item.title = t("Requests whose body magpie didn't read: a Responses WebSocket's turns, and bodies it couldn't take apart");
    legend.append(item);
    said.push(t(label) + " " + fmtBytes(n));
  }
  bar.setAttribute("aria-label", said.join(", "));
  const lists = el("div", "led-up-lists");
  for (const [dim, title] of [["agent", "Agent"], ["model", "Model"]]) {
    const rows = (l.by?.[dim] || []).filter((s) => s.up_bytes > 0).sort((a, b) => b.up_bytes - a.up_bytes);
    if (!rows.length) continue;
    const table = el("table", "led-spd led-up-by");
    const hr = el("tr");
    hr.append(el("th", "nm", t(title)), el("th", "n", t("Bytes sent")), el("th", "n", t("Per request")));
    const thead = el("thead");
    thead.append(hr);
    const body = el("tbody");
    const top = rows[0].up_bytes;
    for (const s of rows.slice(0, 8)) {
      const tr = el("tr");
      const nm = el("td", "nm");
      const name = s.name || s.id || "—";
      nm.append(el("span", "", dim === "agent" ? t(name) : name));
      nm.title = name;
      const meter = el("i", "led-up-meter");
      meter.style.width = (100 * s.up_bytes / top).toFixed(1) + "%";
      nm.append(meter);
      tr.append(nm, el("td", "", fmtBytes(s.up_bytes)), el("td", ledUpEach(s) ? "" : "faint", ledUpEach(s) ? fmtBytes(ledUpEach(s)) : "—"));
      body.append(tr);
    }
    table.append(thead, body);
    lists.append(table);
  }
  box.append(head, note, bar, legend, lists);
  if (entering && box.animate) {
    const still = calm();
    box.animate([{ opacity: 0, transform: still ? "none" : "translateY(-4px)" }, { opacity: 1, transform: "none" }], { duration: 200, easing: "cubic-bezier(.23, 1, .32, 1)" });
  }
}
let ledUpLast = null;
function ledUpToggle(open) {
  ledUpOpen = open;
  try { localStorage.setItem("magpie.ledUp", open ? "1" : "0"); } catch {}
  for (const b of document.querySelectorAll("#ledKpi .led-up-open")) b.setAttribute("aria-expanded", String(open));
  if (ledUpLast) drawLedUp(ledUpLast, open);
  if (!open) $("#ledKpi .led-up-open")?.focus({ preventScroll: true });
}

function renderLedgerDash(l) {
  const dash = $("#ledDash");
  dash.hidden = !l.total && !l.day;
  if (dash.hidden) return;
  drawLedSpeed(l);
  drawLedTools(l);
  ledUpLast = l;
  drawLedUp(l);
  const total = allTokens(l);
  // of the calls whose vendor counted the cache: none when no call's was (#3464)
  const rate = cacheHitOf(l);
  const strip = $("#ledKpi");
  strip.replaceChildren();
  const block = (label, value, sub, cls, title) => {
    const b = el("div", "blk");
    if (title) b.title = title;
    // a value in parts (an array) keeps each whole, wrapping between them
    const v = el("span", "v" + (cls ? " " + cls : "") + (Array.isArray(value) ? " parts" : ""), Array.isArray(value) ? undefined : value);
    // (a space between two stays out of them: one leading a part is dropped)
    if (Array.isArray(value)) value.forEach((x, i) => v.append(...(i && /^\s/.test(x) ? [" "] : []), el("span", "", x.trim())));
    b.append(el("span", "k", t(label)), v);
    if (sub) b.append(sub);
    strip.append(b);
    return b;
  };
  const line = (...parts) => { const s = el("span", "sub"); s.append(...parts); return s; };
  // a line holding a count's button wraps rather than cut the button off
  // (German's "nach erneutem Versuch beantwortet" runs past a narrow card)
  const jumps = (...parts) => { const s = line(...parts); s.classList.add("jumps"); return s; };
  // its parts kept whole, the cache's going under in a card too narrow for
  // all three rather than cut (#2378: 缓存 879… in a wide window's five cards)
  const tokParts = line(...usageParts([t("{a} in · {b} out", { a: fmtN(l.input), b: fmtN(l.output) }), t("{a} cache", { a: fmtN(l.cache_read + l.cache_write) })]));
  tokParts.classList.add("parts");
  block("Tokens", fmtN(total), tokParts, "", ledNum(total));
  // a request is counted once, by how it ended: one a later try answered
  // is not a failure, and is counted beside them as answered on a retry
  // (小一 on Discord). Each count is a button for its requests in the list.
  const jump = (text, to, title) => {
    const b = el("button", "led-jump" + (to === "failed" ? " bad" : "") + (ledStatusOf() === to ? " on" : ""), text);
    b.type = "button";
    b.title = title;
    b.setAttribute("aria-pressed", ledStatusOf() === to ? "true" : "false");
    b.onclick = () => ledShowStatus(ledStatusOf() === to ? "" : to);
    return b;
  };
  // the share that succeeded is of the requests that ended in an answer or
  // an error: not those their agent canceled, which are counted apart
  const settled = l.calls - (l.canceled || 0);
  block("Requests", fmtN(l.calls), l.errors
    ? jumps(jump(t("{n} failed", { n: fmtN(l.errors) }), "failed", t("Show the requests a try failed on, with those a later try answered")), " · " + t("{p} succeeded", { p: (100 * (1 - l.errors / settled)).toFixed(1) + "%" }))
    : line(t("none failed")), "", exactN(l.calls));
  if (l.retried) strip.lastChild.append(jumps(jump(t("{n} answered on a retry", { n: fmtN(l.retried) }), "retried", t("Show only the requests answered on a retry"))));
  if (l.canceled) {
    const c = line(t("{n} canceled", { n: fmtN(l.canceled) }));
    c.title = t("Canceled by the agent before an answer came: a reply stopped, or a message sent while it was coming. Not counted as failed.");
    strip.lastChild.append(c);
  }
  // the period's traffic, of the requests that kept it: up and down, and
  // what DeepSeek's image files saved on the way up. Its parts kept whole,
  // the saving going under in a card too narrow for all three rather than
  // cut (matrix0487 on Discord: "图片文件省下 44…")
  if (l.up_bytes > 0 || l.down_bytes > 0) {
    const io = line(...usageParts(["↑ " + fmtBytes(l.up_bytes || 0), "↓ " + fmtBytes(l.down_bytes || 0), ...(l.image_files_saved > 0 ? [t("{n} saved by image files", { n: fmtBytes(l.image_files_saved) })] : [])]));
    io.classList.add("parts", "led-io");
    io.title = t("Sent upstream") + ": " + ledNum(l.up_bytes || 0) + " B\n" + t("Received") + ": " + ledNum(l.down_bytes || 0) + " B";
    // the ↑ opens what those bytes were made of (drawLedUp)
    if (l.up_bytes > 0) {
      const up = io.firstElementChild;
      const b = el("button", "led-jump led-up-open", up.textContent);
      b.type = "button";
      b.title = t("What the bytes sent upstream were made of");
      b.setAttribute("aria-controls", "ledUp");
      b.setAttribute("aria-expanded", String(ledUpOpen));
      b.onclick = () => ledUpToggle(!ledUpOpen);
      up.replaceChildren(b);
    }
    strip.lastChild.append(io);
  }
  // and how fast it flows now, while requests are in flight (ledFlow)
  strip.lastChild.append(ledFlowLine());
  const c = fmtCost(l, l.provider);
  // the count in the words the quick panel uses too, the whole sentence on
  // hover (tenacious_eagle on Discord)
  block("Cost", c || "—", line(l.unpriced ? unpricedCalls(l.unpriced) : t("effective prices")), c ? "cost" : "", l.unpriced ? unpricedCallsWhy(l.unpriced) : "");
  const hit = block("Cache hit rate", rate === null ? "—" : hitPct(rate), cacheLeftOut(l) ? line(cacheLeftOut(l)) : null, "", tipOf(t("The share of the prompt read from the cache"), rate === null ? "" : cacheHitTip(l)));
  const meter = el("div", "meter"), fill = el("i");
  fill.style.width = (100 * (rate || 0)).toFixed(1) + "%";
  meter.append(fill);
  hit.append(meter);
  // how fast the streamed replies wrote, and how long they took to begin (#860):
  // the figure of more replies, its count beside it; the other under it; the
  // wait for the first token on a line of its own, with how many it is of
  // (Fallmonkey on Discord)
  const gs = ledGroupSpeed(l);
  const ttft = ledTTFT(l) ? t("first token in {ms} on average", { ms: ledTook(ledTTFT(l)) }) + " · " + t(l.timed === 1 ? "{k} timed reply" : "{k} timed replies", { k: ledNum(l.timed) }) : t("no streamed replies timed");
  const speedCard = block("Output speed", gs ? gs.mainParts : "—", gs?.other ? line(gs.other) : null,
    "", [gs?.title, t("All output tokens the vendor counted, reasoning and tool calls included, a second from the first output to the end, over the streamed replies") + ". " + t("A reply whose stream didn't show its reasoning being written is timed from when its request went out")].filter(Boolean).join("\n"));
  speedCard.append(Object.assign(line(ttft), { className: "sub ttft" }));
  drawLedTrend();
}

// ---- how fast the gateway's traffic flows now
//
// Under the period's "↑ up · ↓ down", while requests are in flight: the
// bytes the gateway's requests sent up and read back in the last few
// seconds, a second apart, as "↑ 1.2 MB/s · ↓ 40 KB/s" (songlairui on X).
// The gateway counts them as they go (/api/usage/traffic), a stream's
// reply as it comes, so nothing waits for a request to end. Read only
// while the Requests are looked at; nothing shown when another magpie
// serves the gateway, or when nothing is in flight and nothing flowed.
const LED_FLOW_EVERY = 1000, LED_FLOW_SPAN = 3000;
const ledFlow = { samples: [], timer: 0, text: "", reading: false };
function ledFlowLine() {
  const s = el("span", "sub led-rate");
  s.hidden = !ledFlow.text;
  s.textContent = ledFlow.text;
  ledFlowStart();
  return s;
}
function ledFlowShow(text) {
  ledFlow.text = text;
  for (const s of document.querySelectorAll("#ledKpi .led-rate")) {
    if (s.textContent !== text) s.textContent = text;
    s.hidden = !text;
  }
}
const ledFlowOn = () => view === "usage" && usageTab === "requests" && !document.hidden;
function ledFlowStart() {
  if (ledFlow.timer || !ledFlowOn()) return;
  ledFlow.timer = setInterval(ledFlowTick, LED_FLOW_EVERY);
  ledFlowTick();
}
function ledFlowStop() {
  clearInterval(ledFlow.timer);
  ledFlow.timer = 0;
  ledFlow.samples = [];
  ledFlowShow("");
}
async function ledFlowTick() {
  if (!ledFlowOn()) return ledFlowStop();
  if (ledFlow.reading) return;
  ledFlow.reading = true;
  let x;
  try { x = await api("usage/traffic"); } catch { x = null; } finally { ledFlow.reading = false; }
  if (!ledFlow.timer) return;
  if (!(x?.up >= 0 && x?.down >= 0)) { ledFlow.samples = []; return ledFlowShow(""); }
  const now = performance.now(), ss = ledFlow.samples;
  // a gateway started again counts from 0: what came before is gone
  if (ss.length && (x.up < ss.at(-1).up || x.down < ss.at(-1).down)) ss.length = 0;
  ss.push({ at: now, up: x.up, down: x.down });
  while (ss.length > 2 && now - ss[1].at >= LED_FLOW_SPAN) ss.shift();
  const a = ss[0], dt = (now - a.at) / 1000;
  const up = dt > 0 ? (x.up - a.up) / dt : 0, down = dt > 0 ? (x.down - a.down) / dt : 0;
  if (!(x.requests > 0) && !(up > 0) && !(down > 0)) return ledFlowShow("");
  const rate = (v) => t("{n}/s", { n: fmtBytes(Math.round(v)) });
  ledFlowShow(dt > 0 ? "↑ " + rate(up) + " · ↓ " + rate(down) : "");
}
document.addEventListener("visibilitychange", () => { if (document.hidden) ledFlowStop(); else if ($("#ledKpi .led-rate")) ledFlowStart(); });

// the chart's two looks, as a pair of icons beside the metrics: columns
// (the default) or lines
const LED_STYLES = [["bars", "Bar chart", "M3.5 13V8.5M8 13V3.5M12.5 13V6.5"], ["line", "Line chart", "M2.5 11.5 6 7.5l3 2.5 4.5-6"]];
function ledStyle(host) {
  const cur = ledLine ? "line" : "bars";
  host.setAttribute("role", "group");
  host.setAttribute("aria-label", t("Chart style"));
  host.replaceChildren();
  for (const [id, name, d] of LED_STYLES) {
    const b = el("button", "opt" + (id === cur ? " on" : ""));
    b.type = "button";
    b.dataset.style = id;
    b.title = t(name);
    b.setAttribute("aria-label", t(name));
    b.setAttribute("aria-pressed", id === cur ? "true" : "false");
    b.append(svg(d, 14, 1.7));
    b.onclick = () => {
      if (id === cur) return;
      ledLine = id === "line";
      try { localStorage.setItem("magpie.ledChart", id); } catch {}
      drawLedTrend();
    };
    host.append(b);
  }
  slide(host, "ledStyle");
}

// The chart as lines (drawLedColumns' box.drawn): the columns drawn on its
// axis are taken away and each one told apart becomes a line through its
// points. Tokens, cost and requests use each series' own value, with its
// band softly filled down to zero; speeds don't add up, so each
// model's line is at its own speed, broken where it had none, over the
// point's own speed dashed, and so is a first token's wait. The tooltip, the hover, a day's pick and the
// ranking's emphasis are drawLedColumns' own, over the same slots.
// A smooth line through points [x, y], as d3's curveMonotoneX draws it
// (Fritsch–Carlson): it bends between points but never past one, so a
// quiet hour isn't drawn dipping under zero or a peak over its value.
// "from" starts it ("M", or "L" to go on from where a path is).
function ledCurve(ps, from = "M") {
  const n = ps.length, f = (v) => v.toFixed(1);
  if (!n) return "";
  let d = from + f(ps[0][0]) + " " + f(ps[0][1]);
  if (n === 1) return d;
  const s = [], m = [];
  for (let i = 0; i < n - 1; i++) s.push((ps[i + 1][1] - ps[i][1]) / (ps[i + 1][0] - ps[i][0]));
  for (let i = 1; i < n - 1; i++) {
    const h0 = ps[i][0] - ps[i - 1][0], h1 = ps[i + 1][0] - ps[i][0], p = (s[i - 1] * h1 + s[i] * h0) / (h0 + h1);
    m[i] = s[i - 1] * s[i] <= 0 ? 0 : (Math.sign(s[i - 1]) + Math.sign(s[i])) * Math.min(Math.abs(s[i - 1]), Math.abs(s[i]), Math.abs(p) / 2);
  }
  m[0] = n > 2 ? (3 * s[0] - m[1]) / 2 : s[0];
  m[n - 1] = n > 2 ? (3 * s[n - 2] - m[n - 2]) / 2 : s[0];
  for (let i = 0; i < n - 1; i++) {
    const [xa, ya] = ps[i], [xb, yb] = ps[i + 1], dx = (xb - xa) / 3;
    d += "C" + f(xa + dx) + " " + f(ya + dx * m[i]) + " " + f(xb - dx) + " " + f(yb - dx * m[i + 1]) + " " + f(xb) + " " + f(yb);
  }
  return d;
}

function ledLines(g, Y, x0, slot, segs) {
  const l = ledger, pts = l?.series || [], metric = ledMetric, split = ledSplit;
  for (const r of segs) r.remove();
  segs.length = 0;
  if (!l) return;
  const speed = ledMean(metric);
  const { top, list } = ledCategories(l.chartBy ? { by: l.chartBy } : l, split, metric, true);
  const X = (i) => x0 + slot * i, dot = slot >= 12 ? 4.5 : 3;
  const at = (i, v) => [X(i), Y(v)];
  // each one goes under those before it, so a band never covers
  // the line under it
  let head = null;
  const totals = pts.map((p) => ledValue(metric, p));
  // one series: its line, the dots at its points and the band under it
  const series = (key, color, vals, base, dashed) => {
    const s = sv("g", { class: "col ln", "data-k": key, "data-day": l.day || "", "data-color": color }, { stroke: color });
    // each unbroken run is one smooth curve; a point alone in its run has
    // no line to sit on, so it is a dot
    let line = "", dots = "", run = [];
    const end = () => {
      if (run.length === 1 && !dashed) dots += "M" + run[0][0].toFixed(1) + " " + run[0][1].toFixed(1) + "h0";
      line += ledCurve(run);
      run = [];
    };
    vals.forEach((v, i) => { if (v == null) end(); else run.push(at(i, v)); });
    end();
    if (!line) return;
    if (base) {
      const up = ledCurve(vals.map((v, i) => at(i, v)));
      const down = ledCurve(base.map((v, i) => at(i, v)).reverse(), "L");
      s.append(sv("path", { d: up + down + "Z", class: "band" }, { fill: color }));
    }
    s.append(sv("path", { d: line, class: "line" + (dashed ? " all" : "") }));
    if (dots) s.append(sv("path", { d: dots, class: "dots" }, { strokeWidth: dot }));
    head = g.insertBefore(s, speed ? null : head);
    segs.push(s);
  };
  if (speed) {
    series("\0all", "var(--muted)", totals.map((v) => (v > 0 ? v : null)), null, true);
    const rest = new Map(pts.flatMap((p) => ledOthers(p.by?.[split] || {}, top, list, metric)).map((c) => [c.id, c]));
    for (const c of [...top, ...rest.values()]) series(c.id, c.color, pts.map((p) => ledPart(metric, p.by?.[split]?.[c.id] || {}) || null));
    return;
  }
  const under = pts.map(() => 0);
  const parts = top.map((c) => [c.id, c.color, pts.map((p) => ledPart(metric, p.by?.[split]?.[c.id] || {}))]);
  parts.push(["\0other", "var(--faint)", pts.map((p, i) => Math.max(0, totals[i] - parts.reduce((a, x) => a + x[2][i], 0)))]);
  for (const [key, color, vs] of parts) {
    if (vs.some((v) => v > 0)) series(key, color, vs, under);
  }
}

function drawLedTrend() {
  const l = ledger;
  if (!l || $("#ledDash").hidden) return;
  // the two switches
  const pill = (host, key, opts, cur, pick) => {
    host.replaceChildren();
    for (const [id, name] of opts) {
      const b = el("button", "opt" + (id === cur ? " on" : ""), t(name));
      b.onclick = () => { if (id !== cur) pick(id); };
      host.append(b);
    }
    slide(host, key);
  };
  pill($("#ledMetric"), "ledMetric", LED_TREND, ledMetric, (id) => { ledMetric = id; try { localStorage.setItem("magpie.ledMetric", id); } catch {} drawLedTrend(); });
  ledStyle($("#ledStyle"));
  const keyed = (l.callerKeys || []).length > 0;
  if (ledSplit === "callerKey" && !keyed) ledSplit = "model";
  pill($("#ledSplit"), "ledSplit", LED_SPLITS.filter(([id]) => id !== "callerKey" || keyed), ledSplit, (id) => { ledSplit = id; drawLedTrend(); });
  const chart = $("#ledChart"), rank = $("#ledRank");
  chart.drawn = ledLine ? ledLines : null;
  drawLedColumns(chart, l, ledSplit, ledMetric, false, (day) => {
    ledDay = ledDay === day ? "" : day;
    ledLent.add("day");
    ledOffset = 0;
    loadLedger().catch((e) => status(e.message, "err"));
  });
  rank.chart = chart;
  if (!rank.rail) ledRail($("#ledRail"), rank);
  const picked = ledSplit === "provider" ? ledProvider : ledSplit === "agent" ? ledAgent : ledSplit === "callerKey" ? ledCallerKey
    : ledSplit === "modelAt" ? (ledProvider && ledModel ? ledProvider + "/" + ledModel : "") : ledModel;
  drawLedRank(rank, l, ledSplit, ledMetric, picked, (x) => {
    // a click lists only that one's requests; on the one listed, all again
    if (ledSplit === "modelAt") {
      // provider/model: both filters, the provider's id has no "/"
      const q = $("#ledQ"), cut = x.id.indexOf("/"), off = picked === x.id;
      ledProvider = off ? "" : x.id.slice(0, cut);
      ledModel = off ? "" : x.id.slice(cut + 1);
      ledQuery = ledModel; q.value = ledQuery;
      ledLent.add("provider").add("model");
    } else if (ledSplit === "provider") { ledProvider = ledProvider === x.id ? "" : x.id; ledLent.add("provider"); }
    else if (ledSplit === "agent") { ledAgent = ledAgent === x.id ? "" : x.id; ledLent.add("agent"); }
    else if (ledSplit === "callerKey") { ledCallerKey = ledCallerKey === x.id ? "" : x.id; ledLent.add("callerKey"); }
    else { const q = $("#ledQ"); ledModel = ledModel === x.id ? "" : x.id; ledQuery = ledModel; q.value = ledQuery; ledLent.add("model"); }
    ledOffset = 0;
    loadLedger().catch((e) => status(e.message, "err"));
  }, false);
}
// ---------- the heatmap (#1369) ----------
//
// The last 53 weeks a day each, Monday on top, as a calendar of
// contributions lays them out: each day as dark as it is busy among the
// others, by tokens, requests or cost. It is of the requests the filters
// above keep, whatever the period (the server's /api/usage/heatmap, read
// from the same index as the page), its days in the gateway's time zone. A
// narrow window scrolls it sideways inside its card, the newest week in
// sight; the pointer on a day says its date and what it had.
let ledHeat = null, ledHeatWant = "", ledHeatMetric = "tokens";
try {
  const m = localStorage.getItem("magpie.ledHeatMetric");
  if (["tokens", "calls", "cost"].includes(m)) ledHeatMetric = m;
} catch {}
const LED_HEAT = [["tokens", "Tokens"], ["calls", "Requests"], ["cost", "Cost"]];
function ledHeatParams() {
  const q = new URLSearchParams(ledParams());
  q.delete("period");
  q.delete("day");
  return q.toString();
}
async function loadLedHeat() {
  const want = ledHeatParams();
  ledHeatWant = want;
  const h = await ledRead("heat", "usage/heatmap?", want).catch((e) => { if (ledAborted(e)) return ledAborted; throw e; });
  if (h === ledAborted) return;
  if (want !== ledHeatWant) return; // another filter was picked meanwhile
  if (ledHeat && ledHeat.want === want && JSON.stringify(ledHeat.data) === JSON.stringify(h)) return;
  ledHeat = { want, data: h };
  if (view === "usage" && usageTab === "requests") drawLedHeat();
}
const ledHeatDate = (s) => { const [y, m, d] = String(s).split("-").map(Number); return new Date(y, m - 1, d); };
// metric: what the heatmap is coloured by, shown first; provider: the one
// the heatmap is of, whose currency its costs are in, or none
function ledHeatTip(x, metric = ledHeatMetric, provider = new URLSearchParams(ledHeat?.want).get("provider") || "") {
  const loc = intlLang();
  const tip = el("div");
  tip.append(el("b", "", x.day.toLocaleDateString(loc, { year: "numeric", month: "short", day: "numeric", weekday: "short" })));
  if (!x.calls) {
    tip.append(el("span", "", t("No requests")));
    return tip;
  }
  const parts = [t("{n} tokens", { n: fmtN(x.tokens) }), t(x.calls === 1 ? "{n} request" : "{n} requests", { n: ledNum(x.calls) })];
  // of one provider's calls, while the filters keep only its
  const c = fmtCost(x, provider);
  if (c) parts.push(c);
  const order = { tokens: 0, calls: 1, cost: 2 }[metric];
  if (order && parts[order]) parts.unshift(...parts.splice(order, 1)); // the metric shown first
  tip.append(el("span", "", parts.join(" · ")));
  return tip;
}
function drawLedHeat() {
  const box = $("#ledHeat"), h = ledHeat?.data;
  const at = new Map((h?.days || []).map((d) => [d.date, d]));
  box.hidden = !h?.from || !h?.to || ![...at.values()].some((d) => d.calls > 0);
  if (box.hidden) return;
  const first = ledHeatDate(h.from), last = ledHeatDate(h.to);
  const days = [];
  for (const d = new Date(first); d <= last; d.setDate(d.getDate() + 1)) {
    const x = at.get(sessISO(d)) || { calls: 0, tokens: 0, cost: 0 };
    days.push({ ...x, day: new Date(d) });
  }
  const value = (x) => ledHeatMetric === "cost" ? x.cost : ledHeatMetric === "calls" ? x.calls : x.tokens;
  const lv = sessLevels(days.map(value));
  const seg = $("#ledHeatMetric");
  seg.replaceChildren();
  for (const [id, name] of LED_HEAT) {
    const b = el("button", "opt" + (id === ledHeatMetric ? " on" : ""), t(name));
    b.type = "button";
    b.onclick = () => {
      if (id === ledHeatMetric) return;
      ledHeatMetric = id;
      try { localStorage.setItem("magpie.ledHeatMetric", id); } catch {}
      drawLedHeat();
    };
    seg.append(b);
  }
  slide(seg, "ledHeatMetric");
  const scroll = $("#ledHeatScroll");
  // the same days in the same language keep their cells, coloured again, so
  // a refresh moves nothing and the scroll stays where the reader left it
  const shape = [h.from, h.to, locale].join("|");
  let grid = scroll.querySelector(".heat-grid");
  if (!grid || grid.dataset.shape !== shape) {
    grid = heatGridOf(days);
    grid.dataset.shape = shape;
    grid.onpointerover = (e) => { if (e.target.dataset?.date) ledHeatShow(e.target); };
    grid.onpointerleave = () => { $("#ledHeatTip").hidden = true; };
    scroll.replaceChildren(grid);
    if (!scroll.onscroll) {
      // the newest week in sight, by the card's own scroll, never the page's:
      // kept there as the card is laid out or resized, until the reader
      // scrolls it back, and again once they scroll to the end
      scroll.onscroll = () => {
        $("#ledHeatTip").hidden = true;
        // its own scroll to the end, seen after the card narrowed, is not the reader's
        if (scroll.clientWidth && scroll.scrollLeft !== ledHeatSetAt) ledHeatAtEnd = scroll.scrollLeft >= scroll.scrollWidth - scroll.clientWidth - 2;
      };
    }
    ledHeatSized.disconnect();
    ledHeatSized.observe(scroll);
    ledHeatSized.observe(grid);
    ledHeatKeepEnd();
  }
  grid.setAttribute("aria-label", t("Usage heatmap"));
  const cells = grid.querySelectorAll("i");
  days.forEach((x, i) => {
    const c = cells[i];
    c.className = "l" + lv(value(x));
    c.day = x;
  });
  const legend = box.querySelector(".heat-foot");
  legend.replaceChildren(sessLegend());
  const tip = $("#ledHeatTip");
  if (!tip.hidden && tip.cell?.isConnected) ledHeatShow(tip.cell);
  else tip.hidden = true;
}
// heatGridOf lays days, a Monday first, out as weeks of days, Monday on
// top: the weekdays named every other row at the edge, a month over the
// week it begins in, and a cell a day (its date in data-date), to colour
const heatGridOf = (days) => {
  const grid = el("div", "heat-grid");
  grid.setAttribute("role", "img");
  const names = sessWeekdays();
  // every row has its place at the edge, named every other day
  for (let i = 0; i < 7; i++) {
    const l = el("span", "wd", i % 2 ? "" : names[i]);
    l.style.gridArea = `${i + 2} / 1`;
    grid.append(l);
  }
  const loc = intlLang();
  const weeks = Math.ceil(days.length / 7), labels = [];
  grid.style.setProperty("--wk", weeks);
  let month = -1;
  days.forEach((x, i) => {
    const w = Math.floor(i / 7), wd = i % 7;
    if (wd === 0 && x.day.getMonth() !== month) {
      month = x.day.getMonth();
      // a month mostly gone in the first week is left unnamed, so as not
      // to crowd out the next one's name, and so is one begun in the last
      // week, with no room for its name
      if ((!labels.length || w - labels.at(-1).w >= 3) && !(w === 0 && x.day.getDate() > 14) && w < weeks - 1) {
        const m = el("span", "mo", x.day.toLocaleDateString(loc, { month: "short" }));
        labels.push({ m, w });
        grid.append(m);
      }
    }
    const c = el("i");
    c.dataset.date = sessISO(x.day);
    c.style.gridArea = `${wd + 2} / ${w + 2}`;
    grid.append(c);
  });
  // a month's name spans its weeks up to the next name, cut there, so a
  // long one never widens the grid past its last week
  labels.forEach(({ m, w }, i) => { m.style.gridArea = `1 / ${w + 2} / 2 / ${(labels[i + 1]?.w ?? weeks) + 2}`; });
  return grid;
};

// the tab drawn before this script ran is drawn again, with the card
if (mode === "panel" && panelUse && panelTab === "stats") renderPanelUse();
let ledHeatAtEnd = true, ledHeatSetAt = -1;
const ledHeatSized = new ResizeObserver(() => ledHeatKeepEnd());
function ledHeatKeepEnd() {
  const scroll = $("#ledHeatScroll");
  if (!ledHeatAtEnd || !scroll.clientWidth || scroll.scrollWidth <= scroll.clientWidth) return;
  scroll.scrollLeft = scroll.scrollWidth;
  ledHeatSetAt = scroll.scrollLeft;
}
// the tip over a day, above it, kept inside the card
function ledHeatShow(cell) {
  const box = $("#ledHeat"), tip = $("#ledHeatTip");
  if (!cell.day) return;
  tip.replaceChildren(...ledHeatTip(cell.day).children); // the date over the figures
  tip.cell = cell;
  tip.hidden = false;
  const b = box.getBoundingClientRect(), c = cell.getBoundingClientRect();
  const w = tip.offsetWidth, hgt = tip.offsetHeight;
  const left = Math.max(6, Math.min(b.width - w - 6, c.left - b.left + c.width / 2 - w / 2));
  let top = c.top - b.top - hgt - 6;
  if (top < 4) top = c.bottom - b.top + 6;
  tip.style.left = left + "px";
  tip.style.top = top + "px";
}
// Each follows the other, and the scroll a follow sets off is its own echo,
// never a move to pass back: WebKit tells it a frame later, and on a phone
// the finger has moved the table on by then, so the bar's echo wrote the
// table back a frame, every other frame of a swipe (Pluviophile on
// Discord: 左右滑动震颤, 粘滞卡顿)
const ledEcho = new WeakMap();
function ledFollow(to, from) {
  const was = to.scrollLeft;
  if (was === from.scrollLeft) return;
  to.scrollLeft = from.scrollLeft;
  // one held where it was (no room yet) tells no scroll
  if (to.scrollLeft !== was) ledEcho.set(to, to.scrollLeft);
}
function ledFollowed(e, other) {
  const box = e.currentTarget, echo = ledEcho.get(box);
  ledEcho.delete(box);
  if (box.scrollLeft !== echo) ledFollow(other(), box);
}
// the table's scrollbar, kept in view at the window's foot (#799): as wide
// as the table can go sideways, and moving it as the table moves it. A
// finger moves the table itself, and a touch screen draws no bar in the
// box, so there it stood as an empty band at the screen's foot (#4943)
const ledTouch = matchMedia("(hover: none) and (pointer: coarse)");
function ledHScroll() {
  const wrap = $("#ledWrap"), bar = $("#ledHScroll");
  const over = !!wrap.querySelector("table") && wrap.scrollWidth > wrap.clientWidth + 1 && !ledTouch.matches;
  bar.hidden = !over;
  if (!over) return;
  bar.firstElementChild.style.width = wrap.scrollWidth - wrap.clientWidth + bar.clientWidth + "px";
  ledFollow(bar, wrap);
  // a sticky box keeps clear of its scroller's padding, so at bottom 0 it
  // stood the view's bottom padding above the window's foot, the table
  // showing through the strip under it: it goes down over that padding
  const view = bar.closest(".view");
  const pad = view ? parseFloat(getComputedStyle(view).paddingBottom) || 0 : 0;
  bar.style.bottom = -pad + "px";
}
$("#ledWrap").addEventListener("scroll", (e) => ledFollowed(e, () => $("#ledHScroll")), { passive: true });
$("#ledHScroll").addEventListener("scroll", (e) => ledFollowed(e, () => $("#ledWrap")), { passive: true });
// a window that changes size redraws the chart at its new width
// a new width fits the table again, on the next frame, and so does the
// scrollbar: each changes the table's or the wrap's height, which this
// would be told of in its own call, and WebKit reports that as a
// ResizeObserver loop (number-units' page error). The width it was fit at
// is data-fit-w, which no style reads: a custom property set on the wrap
// (--ledw, read by nothing since 98c4b2e81) restyled every row of the table
// at each step of a window being dragged (Jiabubu on Discord: the page
// redraws slowly as the window is resized)
let ledFitW = 0, ledFitFrame = 0;
new ResizeObserver(() => {
  if (ledFitFrame) return;
  ledFitFrame = requestAnimationFrame(() => {
    ledFitFrame = 0;
    const wrap = $("#ledWrap");
    // out of sight it has no width: what was fit stays, so the page shown
    // again at the width it had fits nothing again (#4064: each fit of a
    // hundred rows restyles them twice and lays them out)
    if (!wrap.clientWidth) return;
    if (wrap.clientWidth !== ledFitW) { ledFitW = wrap.clientWidth; ledFit(true); }
    wrap.dataset.fitW = wrap.clientWidth;
    ledHScroll();
  });
}).observe($("#ledWrap"));
// a table that grows past the window when its width didn't change (a font
// arriving, a redraw while out of sight) leaves its columns out then too;
// and its scrollbar goes once a table left without them has come to fit,
// rather than staying under a table with nothing to scroll
let ledGrowFrame = 0;
const ledGrow = new ResizeObserver(() => {
  if (ledGrowFrame) return;
  ledGrowFrame = requestAnimationFrame(() => {
    ledGrowFrame = 0;
    const wrap = $("#ledWrap"), table = wrap.querySelector("table.led");
    if (table && !table.classList.contains("tight2") && wrap.clientWidth && wrap.scrollWidth > wrap.clientWidth + 1) ledFit();
    ledHScroll();
  });
});
new ResizeObserver(() => {
  if (!ledger || usageTab !== "requests" || view !== "usage" || $("#ledDash").hidden) return;
  drawLedColumns($("#ledChart"), ledger, ledSplit, ledMetric, false);
  ledRankEdges($("#ledRank"));
}).observe($("#ledChart"));

// the third: a column a narrow window leaves out, its value in the row's
// details (#860), 2 for one left out only when that isn't enough; the
// fourth, the header's tooltip
// a request's cache hit rate, as the Routing page's request list says it
// (teenux on Discord): what was read from the cache over its whole
// prompt, writes included; null for a vendor that counts no cache
// (#3464) or a request with no prompt counted
const ledCacheHit = (r) => r.cache_unknown ? null : cacheHitOf({ input: r.in, cache_read: r.cache_read, cache_write: r.cache_write });
const ledHitText = (h) => h === null ? "" : hitPct(h);
// its exact rate, on hover
const ledHitTip = (r) => cacheHitTip({ input: r.in, cache_read: r.cache_read, cache_write: r.cache_write });
const LED_COLS = [
  ["Time"], ["Agent"], ["Requested"], ["Provider · account"], ["Sent", "", true], ["Served"], ["Effort", "", true],
  ["In", "n", 0, "Input not read from or written to the cache. Where the cache columns are left out, the whole prompt"], ["Out", "n"], ["Cache write", "n", true], ["Cache read", "n", true], ["Cache hit rate", "n", 2, "The share of the prompt read from the cache"], ["Cost", "n"], ["TTFT", "n", 2, "Time to first token"], ["Duration", "n"], ["Speed", "n", 0, "Output tokens a second after the first, over the streamed replies"], ["Status"],
];

// a window under a second after a wait over four times longer: the reply came
// whole in a moment after a long silence, and what it was written over isn't
// seen (pluviophile714 on Discord: gpt-6.1-sol, 392 tokens 0.25 s after an
// 8.2 s first token, read 1,539 tok/s; usage.HeldWindowMs)
const ledHeldShort_ = (w, from) => w < 1000 && from > 4 * w;
// what a reply's speed counts, as usage.DecodeOf and routing/client.js's
// decodeOf count it: all its output tokens, reasoning and tool calls
// included (Archivemylife on X), from its first output of any kind, its
// first content or its first sign of reasoning, to its end (start); one
// that reasoned with no sign of when counts its answer from its first text
// (answer, tony on Discord), and none with no text. from is where the
// answer the burst is judged on starts. null when it counts none.
const ledSpan_ = (r) => {
  const think = r.reasoning > 0 ? r.reasoning : 0, fr = r.first_reasoning_ms > 0 ? r.first_reasoning_ms : 0, ft = r.first_text_ms > 0 ? r.first_text_ms : 0;
  const from = think && ft ? ft : r.ttft_ms;
  if (think && !fr) return ft ? { n: r.out - think, start: ft, from, think, answer: true } : null;
  if (think > r.out) return null;
  return { n: r.out, start: fr && fr < r.ttft_ms ? fr : r.ttft_ms, from, think };
};
// A reply held back and let go in a burst at its end tells none (John on
// Discord): its answer's content came in under a quarter of its window
// (flow_ms), or its answer at over 20 times the pace its reasoning came
// before it, or it came in under a second after a wait four times longer
// (ledHeldShort_)
const ledDecode = (r) => {
  if (ledFailed_(r) || r.canceled || r.reasoning_hidden && !(r.first_text_ms > 0) && !(r.first_reasoning_ms > 0) || !(r.ttft_ms > 0)) return null;
  const s = ledSpan_(r);
  if (!s) return null;
  const n = s.n, w = r.ms - s.start, tail = r.ms - s.from;
  if (!(n > 0 && w >= 100 && n * 1000 <= 10000 * w)) return null;
  if (r.flow_ms > 0 && r.flow_ms * 4 < tail) return null;
  if (ledHeldShort_(w, s.start)) return null;
  if (s.think && r.first_text_ms > 0 && (r.out - s.think) * (r.first_text_ms - r.ttft_ms) > 20 * s.think * tail) return null;
  return { n, w, answer: !!s.answer };
};
const LED_FLOOR_MS = 1000, LED_FLOOR_TOKENS = 100;
// how fast a reply wrote, in tokens a second: 0 when it can't tell
const ledRowSpeed = (r) => { const d = ledDecode(r); return d ? d.n / (d.w / 1000) : 0; };
// its output over the whole request, the wait for the first token counted
// too, beside a speed that leaves it out (renguangqian on Discord); said
// where the speed is, in its tooltip and the row's details
const ledWholeSpeed = (r) => ledRowSpeed(r) && r.out > 0 && r.ms > 0 ? t("{n} tok/s counting the wait for the first token", { n: ledNum(Math.round(r.out / (r.ms / 1000))) }) : "";
const ledWhole_ = (r) => r.out >= 1000 && r.ms >= 1000 && r.out * 1000 <= 10000 * r.ms;
const ledFloor_ = (r) => {
  if (ledFailed_(r) || r.canceled || ledRowSpeed(r)) return null;
    const n = r.out - (r.reasoning || 0), w = r.ms - r.ttft_ms;
    if (r.ttft_ms > 0 && r.reasoning > 0 && !(r.first_text_ms > 0) && n >= LED_FLOOR_TOKENS && w >= LED_FLOOR_MS && n * 1000 <= 10000 * w && !(r.flow_ms > 0 && r.flow_ms * 4 < w)) return { n, w, answer: true, gateway: true };
    return ledWhole_(r) ? { n: r.out, w: r.ms, gateway: true } : null;
};
// why a row tells no speed of its own, in words for its tooltip, so a dash
// is never left unexplained: ledDecode's reasons, in its order
const ledNoSpeed_ = (r) => {
  if (ledFailed_(r)) return t("A failed request tells no speed");
  if (r.canceled) return t("A canceled request tells no speed");
  if (!(r.ms > 0)) return t("No duration was recorded to time a speed from");
  if (!(r.out > 0)) return t("No output tokens to time a speed from");
  if (!(r.ttft_ms > 0)) return t("Not streamed: no first token to time a speed from");
  // a reply that reasoned with no sign of when and no text counts none:
  // why is said of its answer, all after its first token
  const s = ledSpan_(r) || { n: r.out - (r.reasoning || 0), start: r.ttft_ms, from: r.ttft_ms, think: r.reasoning || 0 }, n = s.n;
  if (!(n > 0)) return t("All its output was reasoning: no answer after it to time a speed from");
  const from = s.start, w = r.ms - from, tail = r.ms - s.from, burst = r.flow_ms > 0 && r.flow_ms * 4 < tail;
  const little = t("Too little came after the first token to time a speed by: {n} tokens in {ms}", { n: ledNum(n), ms: ledTook(Math.max(0, w)) });
  if (w < 100) return little;
  if (ledHeldShort_(w, from) && !(n * 1000 > 10000 * w || burst)) return t("It came in under a second after a wait of {wait}: it may have been written during the wait and let go at once, so how fast it was written isn't seen", { wait: ledTook(from) });
  if (n * 1000 > 10000 * w || burst || s.think && r.first_text_ms > 0 && (r.out - s.think) * (r.first_text_ms - r.ttft_ms) > 20 * s.think * tail) return t("It came in one burst at its end, not as it was written, so how fast it was written isn't seen");
  return little;
};
const ledFloorSpeed = (r) => { const f = ledFloor_(r); return f ? f.n / (f.w / 1000) : 0; };

// the table as wide as the window, when leaving out what the row's details
// say anyway makes it so: else it scrolls sideways (#799). The width decides
// it: fresh, a new width fits it from the start; else (the newest page read
// again, a filter, a row grown) it leaves out no less than it did at this
// width, so a refresh only ever takes a step further and never puts the
// cache columns back under the reader (supermc5657 on Discord: In and the
// cache apart, a refresh later together)
let ledFitLevel = 0, ledFitAt = 0;
const LED_FIT_STEPS = ["tight", "tighter", "tight2"];
function ledFit(fresh) {
  const wrap = $("#ledWrap"), table = wrap.querySelector("table.led");
  let hint = $("#ledTight");
  if (!table) { if (hint) hint.hidden = true; return; }
  const over = () => wrap.scrollWidth > wrap.clientWidth + 1;
  // In says the whole prompt where the cache columns are left out, and its
  // header says so too, so one word never means two numbers (supermc5657)
  const inHead = table.tHead.querySelector("th.in-all");
  const step = (n) => {
    LED_FIT_STEPS.forEach((c, i) => table.classList.toggle(c, i < n));
    const head = t(n ? "In + cache" : "In");
    if (inHead && inHead.textContent !== head) inHead.textContent = head;
  };
  const w = wrap.clientWidth;
  // out of sight it has no width to fit by: it keeps what it had
  let n = !w || (!fresh && w === ledFitAt) ? ledFitLevel : 0;
  // each step this table was too wide at, and the width it took there,
  // which a window's width doesn't change: a new width passes those still
  // too wide without restyling the hundred rows at each and laying them
  // out (Jiabubu on Discord: every frame of a window being dragged went
  // through each step from the first). A table told it grew (ledGrow)
  // measures them again.
  const need = !fresh || !table.fitNeed ? (table.fitNeed = []) : table.fitNeed;
  if (w) while (n < LED_FIT_STEPS.length && need[n] > w + 1) n++;
  step(n);
  // still too wide (#860: a Windows window at 175%, its wider fonts): the
  // price reference line goes too, in the cost's tooltip and the details
  // as well, names are cut shorter, whole in their tooltips, and headers
  // wrap. Only when that is still too wide does the first token's column
  // go (#2522), its value under the duration: a column is the larger loss,
  // and two Windows windows a little apart in width showed it on one and
  // not the other (unscientific9 on Discord)
  if (w) {
    while (n < LED_FIT_STEPS.length && over()) { need[n] = wrap.scrollWidth; step(++n); }
    ledFitLevel = n;
    ledFitAt = w;
  }
  const tight = n > 0;
  if (!hint) {
    hint = el("span", "led-tight");
    hint.id = "ledTight";
    $("#ledSum").after(hint);
  }
  // the first token's column, left out, reads under each duration
  hint.textContent = hint.title = t("Sent, Effort and the cache are in each row's details");
  hint.hidden = !tight;
}

// ledProviderMore is the menu beside the Provider filter while a deleted
// provider is picked in it (CyberCaius on Discord): its requests merged
// into a provider there is now, or shown by a name of the reader's. With
// a provider picked that has deleted ones merged in, it parts each again.
// Nothing in the log is rewritten (POST /api/usage/deleted), and a merged
// request costs what it did.
function ledProviderMore(p) {
  const b = $("#ledProviderMore");
  const merged = p?.merged || [];
  b.hidden = !p || (!p.deleted && !merged.length);
  if (b.hidden) return;
  b.replaceChildren(svg(DOTS, 14, 2));
  const tip = t(p.deleted ? "Merge or rename this deleted provider" : "Providers merged into this one");
  b.title = tip;
  b.setAttribute("aria-label", tip);
  const reload = () => { ledOffset = 0; return loadLedger(); };
  const send = (body) => api("usage/deleted", Object.assign({ id: p.id }, body));
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    if (!p.deleted) {
      provCombo("provPop", b, { items: merged.map((m) => ({ id: m.id, name: t("Separate {name}", { name: m.name }), note: t("List its requests on their own again") })), head: "Merged providers", align: "right", pick: async (id) => {
        const m = merged.find((x) => x.id === id);
        try {
          await api("usage/deleted", { id, into: "" });
          ledProvider = id;
          ledOwn("provider");
          await reload();
          status(t("{name}'s requests are listed on their own again", { name: m.name }));
        } catch (err) { status(err.message, "err"); }
      } });
      return;
    }
    openProtoMenu(b, [
      { v: "merge", name: "Merge into…", note: "List its requests under a provider you have" },
      { v: "rename", name: "Rename…", note: "The name this page shows it by" },
    ], "", (v) => (v === "merge" ? mergeInto() : renameDeleted()), "Deleted provider", "sess-menu", "right");
  };
  // a provider there is now, picked from a menu of them
  const mergeInto = async () => {
    let into;
    try { into = await api("usage/deleted/into"); } catch (err) { return status(err.message, "err"); }
    const items = into.map((x) => ({ id: x.id, name: x.name, icon: x.icon, note: x.name === x.id ? "" : x.id }));
    if (!items.length) return status(t("No provider to merge into"), "err");
    provCombo("provPop", b, { items, head: "Merge into", align: "right", pick: async (id) => {
      const to = items.find((x) => x.id === id);
      try {
        await send({ into: id });
        ledProvider = id;
        ledOwn("provider");
        await reload();
        status(t("{from}'s requests are listed under {to} now", { from: p.name, to: to.name }));
      } catch (err) { status(err.message, "err"); }
    } });
  };
  // the filter's own button takes the name, as a key's row does
  const renameDeleted = () => {
    const pick = $("#ledProvider");
    const i = input(p.name, t("Name"));
    i.className = "rename-in led-rename";
    i.setAttribute("aria-label", t("Rename"));
    let over = false;
    const done = async (save) => {
      if (over) return;
      over = true;
      i.remove();
      pick.hidden = false;
      b.hidden = false;
      if (!save || i.value.trim() === p.name) return;
      try {
        await send({ name: i.value });
        await reload();
      } catch (err) { status(err.message, "err"); }
    };
    i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") done(true); else if (e.key === "Escape") done(false); };
    i.onblur = () => done(true);
    pick.hidden = true;
    b.hidden = true;
    pick.after(i);
    i.focus();
    i.select();
  };
}

function renderLedger() {
  const l = ledger;
  readsLater();
  const callers = l.callerKeys || [];
  const providers = l.providers || [];
  const missingAgent = ledAgent && !l.agents.some((a) => a.id === ledAgent);
  const missingProvider = ledProvider && !providers.some((p) => p.id === ledProvider);
  const accounts = l.accounts || [];
  const missingAccount = ledAccount && !accounts.some((a) => a.id === ledAccount);
  // "none": the calls no gateway key made, a choice beside the keys when
  // there are such calls, so one key's are told from the rest (#2521)
  const noKey = callers.length > 0 && (ledCallerKey === "none" || (l.by?.callerKey || []).some((s) => s.id === "none"));
  const missingCaller = ledCallerKey && ledCallerKey !== "none" && !callers.some((k) => k.id === ledCallerKey);
  const computers = computerOpts(l.computers);
  const missingComputer = ledComputer && !computers.some((c) => c.v === ledComputer);
  if (missingAgent || missingProvider || missingAccount || missingCaller || missingComputer) {
    if (missingComputer) ledComputer = "";
    if (missingAccount) ledAccount = "";
    if (missingAgent) ledAgent = "";
    if (missingProvider) ledProvider = "";
    if (missingCaller) ledCallerKey = "";
    ledOffset = 0;
    // Reload the rows too: this response still belongs to the missing filters.
    loadLedger().catch((e) => status(e.message, "err"));
    return;
  }
  const view = $("#view-usage");
  view.classList.remove("loading");
  view.removeAttribute("aria-busy");
  renderPeriod();

  costHead(fmtCost(l, l.provider), l.unpriced ? unpricedCalls(l.unpriced) : "", unpricedCallsWhy(l.unpriced));

  // the filters: choices seen in the period, and failures alone
  sessPick($("#ledPurpose"), "All purposes", ledPurpose, purposeOptions(l.purposes || [], ledPurpose), "Purpose", (v) => { ledPurpose = v; ledOwn("purpose"); ledOffset = 0; loadLedger().catch((e) => status(e.message, "err")); });
  $("#ledPurpose").title = t("Purpose");
  sessPick($("#ledComputer"), "All computers", ledComputer, computers, "Computer", (v) => { ledComputer = v; ledOwn("computer"); ledOffset = 0; loadLedger().catch((e) => status(e.message, "err")); });
  sessPick($("#ledAgent"), "All agents", ledAgent, l.agents.map((a) => ({ v: a.id, name: a.name, note: "", icon: a.icon || "generic" })), "Agent", (v) => { ledAgent = v; ledOwn("agent"); ledOffset = 0; loadLedger().catch((e) => status(e.message, "err")); });
  provCombo("provPick", $("#ledProvider"), { items: providers.map((p) => ({ id: p.id, name: t(p.name), icon: p.icon, note: p.deleted ? t("Deleted {date}", { date: new Date(p.deleted).toLocaleDateString(intlLang(), { year: "numeric", month: "short", day: "numeric" }) }) : "" })), value: ledProvider, all: "All providers", head: "Provider", pick: (v) => { ledProvider = v; ledOwn("provider"); ledOffset = 0; loadLedger().catch((e) => status(e.message, "err")); } });
  ledProviderMore(providers.find((p) => p.id === ledProvider));
  // a model beside the provider (OHHHHHH05 on X): the models the other filters keep, by tokens;
  // the page's totals, cells and chart are then that model's, gateway and session-log calls alike
  sessPick($("#ledModel"), "All models", ledModel, (l.by?.model || []).filter((s) => s.id).map((s) => ({ v: s.id, name: s.name || s.id, note: t("{n} tokens", { n: fmtN(allTokens(s)) }) })), "Model", (v) => { ledModel = v; ledQuery = ""; $("#ledQ").value = ""; ledOwn("model"); ledOffset = 0; loadLedger().catch((e) => status(e.message, "err")); });
  sessPick($("#ledAccount"), "All accounts", ledAccount, accounts.map((a) => ({ v: a.id, name: a.name || a.id, note: [a.name && a.id, ...(a.providers || []).map((p) => t(p))].filter(Boolean).join(" · ") })), "Account", (v) => { ledAccount = v; ledOffset = 0; loadLedger().catch((e) => status(e.message, "err")); });
  sessPick($("#ledKey"), "All gateway keys", ledCallerKey, callers.map((k) => ({
    v: k.id, name: k.name, note: "",
  })).concat(noKey ? [{ v: "none", name: t("No gateway key"), note: "" }] : []), "Gateway keys", (v) => { ledCallerKey = v; ledOwn("callerKey"); ledOffset = 0; loadLedger().catch((e) => status(e.message, "err")); });
  const seg = $("#ledStatus");
  seg.replaceChildren();
  // every request, those the agent got an error for, and those answered
  // after a try that failed first
  const shown = ledStatusOf();
  for (const [on, name] of [["", "All"], ["failed", "Failed"], ["retried", "Retried"]]) {
    const b = el("button", "opt" + (on === shown ? " on" : ""), t(name));
    if (on === "retried") b.title = t("Show only the requests answered on a retry");
    // a request a later try answered is still one a try failed on, as
    // Routing shows it (maohy915 on X)
    if (on === "failed") b.title = t("Show the requests a try failed on, with those a later try answered");
    b.onclick = () => {
      if (on === ledStatusOf()) return;
      for (const x of seg.querySelectorAll(".opt")) x.classList.toggle("on", x === b);
      slide(seg, "ledStatus");
      ledShowStatus(on);
    };
    seg.append(b);
  }
  slide(seg, "ledStatus");
  $("#ledExport").disabled = !l.total;

  // each count short, and exact in the line's tooltip
  const sum = [], exact = [];
  const say = (k, n) => { sum.push(t(k, { n: fmtN(n || 0) })); exact.push(t(k, { n: ledNum(n) })); };
  say(l.total === 1 ? "{n} request" : "{n} requests", l.total);
  if (l.total) {
    say("{n} in", l.input); say("{n} out", l.output); say("{n} cache write", l.cache_write); say("{n} cache read", l.cache_read);
    if (l.errors) say("{n} failed", l.errors);
    if (l.retried) say("{n} answered on a retry", l.retried);
    if (l.canceled) say("{n} canceled", l.canceled);
  }
  $("#ledSum").textContent = sum.join(" · ");
  // the request that wrote the most to the cache, one click from its detail (recih on X, #6199)
  const big = l.big_write;
  if (l.total && big?.route) {
    const jump = el("button", "text", t("{n} largest write", { n: fmtN(big.n) }));
    jump.onclick = () => window.openUsageRoute({ id: big.route, time: big.at, model: big.model });
    $("#ledSum").append(" · ", jump);
  }
  $("#ledSum").title = sum.join() == exact.join() ? "" : exact.join(" · ");
  // the two sources and their total, in the same block of cells as the totals
  const via = $("#ledVia");
  const thru = l.through || { calls: 0 }, rep = l.reported || { calls: 0 };
  if (thru.calls + rep.calls > 0) {
    // the total is the two sources added up, not the page's own totals: those
    // are the rows the filter keeps, so with one source picked the total cell
    // would read that one's figures under the whole period's count
    const all = {};
    for (const k of ["calls", "errors", "input", "output", "cache_read", "cache_write", "cache_unknown", "cache_unknown_calls", "cost", "timed", "ttft_ms", "decode_ms", "decode_out"]) {
      all[k] = (thru[k] || 0) + (rep[k] || 0);
    }
    const tile = (b, label, calls, tot, pick) => {
      const on = ledVia === pick;
      b.className = "blk" + (on ? " on" : "");
      b.type = "button";
      b.setAttribute("aria-pressed", on ? "true" : "false");
      b.title = pick ? t("Show only these requests") : t("Show every request again");
      const v = el("span", "v", fmtN(calls));
      if (exactN(calls)) v.title = exactN(calls);
      // the unit, so a bare number isn't read as the tokens below it
      v.append(el("em", "", t(calls === 1 ? "request" : "requests")));
      b.replaceChildren(el("span", "k", t(label)), v,
        el("span", "sub", t("{n} tokens", { n: fmtN(allTokens(tot)) })));
      b.onclick = () => {
        const next = ledVia === pick ? "" : pick;
        if (next === ledVia) return;
        ledVia = next;
        ledOwn("via");
        ledOffset = 0;
        loadLedger().catch((e) => status(e.message, "err"));
      };
      return b;
    };
    // the calls apps reported themselves (#1874) are a third cell, once
    // there are some, or while they are the ones picked
    const n = rep.calls > 0 || ledVia === "reported" ? 3 : 2;
    // the cells are the same elements from one redraw to the next, so
    // one being pressed or focused is never swapped out from under a reader
    let cells = [...via.children];
    if (cells.length !== n) {
      cells = cells.slice(0, n);
      while (cells.length < n) cells.push(el("button"));
      via.replaceChildren(...cells);
    }
    via.style.setProperty("--vias", String(n));
    tile(cells[0], "all requests", thru.calls + rep.calls, all, "");
    tile(cells[1], "through magpie", thru.calls, thru, "through");
    if (n === 3) tile(cells[2], "reported by apps", rep.calls, rep, "reported");
    via.hidden = false;
  } else {
    via.replaceChildren();
    via.hidden = true;
  }
  const routeFilter = $("#ledRoute");
  routeFilter.hidden = !ledRoute;
  $("#ledRouteLabel").textContent = ledRouteInfo ? t("Request: {what}", { what: new Date(ledRouteInfo.time).toLocaleString(intlLang()) + " · " + ledRouteInfo.model }) : "";
  $("#ledRouteClear").title = t("Clear filter");
  $("#ledRouteClear").setAttribute("aria-label", t("Clear filter"));
  $("#ledRouteClear").onclick = () => {
    ledRouteOff();
    loadLedger().catch((e) => status(e.message, "err"));
  };
  renderLedgerDash(l);
  drawLedHeat();

  const wrap = $("#ledWrap");
  const pager = $("#ledPager");
  if (!l.total) {
    wrap.classList.add("none");
    const filtered = ledPurpose || ledDay || ledRoute || ledAgent || ledProvider || ledAccount || ledComputer || ledCallerKey || ledModel || ledVia || ledFailed || ledRetried || ledQuery.trim();
    const none = noCallsIn(period);
    wrap.replaceChildren(el("div", "led-none", filtered ? t("No requests match these filters.") : t(none, { n: periodHours(period) })));
    if (!filtered) readsNote(wrap.firstChild);
    ledFit();
    ledHScroll();
    pager.hidden = true;
    $("#ledNote").textContent = "";
    return;
  }
  wrap.classList.remove("none");
  const table = el("table", "led");
  const head = el("tr");
  const optCls = (opt) => opt === 2 ? " lc-opt2" : opt ? " lc-opt" : "";
  const uncachedIn = !!state.settings?.inUncached;
  for (const [name, cls, opt, tip] of LED_COLS) {
    // In as the whole prompt is In + cache (ledFit); as the vendor's in, In
    const th = el("th", (cls || "") + optCls(opt) + (name === "In" && !uncachedIn ? " in-all" : ""), t(name));
    if (tip) th.title = t(uncachedIn && name === "In" ? "Input not read from or written to the cache" : tip);
    head.append(th);
  }
  table.append(el("thead"), el("tbody"));
  table.tHead.append(head);
  for (const r of l.rows) {
    const bad = ledFailed_(r);
    const key = ledKey(r);
    // one its agent canceled is neither: muted, not the answered green
    const tr = el("tr", "led-row" + (bad ? " bad" : r.canceled ? " gone" : ""));
    tr.tabIndex = 0;
    tr.dataset.key = key;
    const td = (child, cls, title) => {
      const c = el("td", (cls || "") + optCls(LED_COLS[tr.childElementCount]?.[2]));
      if (typeof child === "string") c.textContent = child; else c.append(child);
      if (title) c.title = title;
      tr.append(c);
      return c;
    };
    // the time is the row's like every cell: a click opens the request
    // (it opened Routing, which the reader hadn't asked for: geesehowardt7)
    td(ledTime(r.t), "when", new Date(r.t).toLocaleString(intlLang()));
    const who = el("span", "who");
    // an agent on another computer, whose magpie passed the request on
    const name = r.agentName || r.agent;
    // one made on another computer, whose usage sync brought (#542)
    const at = r.computerName ? t("{agent} · on {computer}", { agent: name, computer: r.computerName }) : name;
    who.append(icon(r.icon || "generic"), callerLine(r, at));
    // a request magpie made by itself, apart from the agents' own (#1839);
    // one that tested the provider (the editor's Test, Detect APIs, a model
    // list) is counted nowhere, and says so (neiko on Discord)
    const probe = r.source === "probe";
    // an agent's call to a tool of magpie's MCP servers (ferock on Discord)
    const mcp = r.source === "mcp";
    // magpie's ask of a search API, for a search an agent's model made (cybercaius on Discord)
    const search = r.source === "search";
    if (r.agent === "magpie") {
      const own = ownBadge();
      if (probe) own.title = probeWhy();
      who.append(own);
    }
    td(who, "", [r.kind, r.session && t("session {id}", { id: r.session })].filter(Boolean).join(" · "));
    td(r.req_name || r.req || "—", "model" + (r.req ? "" : " faint"), r.req || (probe ? "" : t("Not kept for requests before this version")));
    const where = mcp ? [r.providerName && t(r.providerName), r.host].filter(Boolean).join(" · ") || "—"
      : search ? [r.providerName && t(r.providerName), r.host, r.providerKeyName].filter(Boolean).join(" · ") || "—"
      : t(r.providerName) + (r.host ? " · " + ledHost(r) : "");
    const face = providers.find((p) => p.id === r.provider);
    const line = el("div", "where-line");
    line.append(...(face ? [icon(face.icon || "generic")] : []), el("div", "where-name", where));
    const wc = td(line, "where", where);
    const badges = el("div", "source-badges");
    const access = r.access === "api" ? "API" : "";
    if (access) {
      const badge = el("span", "src access access-" + r.access, t(access));
      badge.title = t(access);
      badges.append(badge);
    }
    const proto = ledProtoBadge(r);
    if (proto) badges.append(proto);
    // a call an app reported itself (#1874): it went straight to its vendor
    if (r.source === "reported") {
      const k = el("span", "src reported", t("Reported"));
      k.title = t("Reported by the app that made it, through POST /v1/magpie/usage/requests: the call went straight to its vendor, not through magpie.");
      badges.append(k);
    }
    if (probe) {
      const k = el("span", "src probe", window.kindName ? window.kindName(r.kind) : r.kind);
      k.title = probeWhy();
      badges.append(k);
    }
    if (mcp) {
      const k = el("span", "src mcp", "MCP");
      k.title = t("{agent} called the tool {tool} of magpie's MCP server {server}. Its arguments are not kept, and it is not counted in any total: the model requests it made are rows of their own.", { agent: name, tool: r.req || "—", server: r.host || "magpie" });
      badges.append(k);
    }
    if (search) {
      // a search API's, or a plan's own search service's (r.provider)
      const k = el("span", "src search", t(r.provider ? "Web search" : "Search API"));
      k.title = t("magpie asked {api} to search the web for {agent}. The query is not kept, and it is not counted in any total.", { api: r.req || "—", agent: name });
      badges.append(k);
    }
    // a badge too long for the capped cell ends in an ellipsis inside it
    // (@moonnoon94237 on X: the cell's edge cut one mid-letter): its words
    // go in a box of their own, which text-overflow reaches and a flex
    // box's own words it doesn't, and its tooltip starts with them whole.
    // Only a long one gives way: a short one cut down to its floor showed
    // half a letter and no ellipsis, so it stays whole (a wide character
    // counts an em, any other about six tenths)
    for (const b of badges.children) {
      const words = b.textContent;
      b.replaceChildren(el("span", "src-t", words));
      if ([...words].reduce((n, c) => n + (c >= "\u2e80" && c <= "\uffef" ? 1 : 0.6), 0) > 3) b.classList.add("src-long");
      b.title = b.title && b.title !== words ? words + "\n" + b.title : words;
    }
    if (badges.childElementCount) wc.append(badges);
    // the model sent is what the gateway sent the vendor: a session file has none
    td(r.wire || ledNamed(r, r.model) || "—", "model " + (r.model ? "model-value" : "faint"), r.wire ? r.model + " → " + r.wire : r.model);
    td(ledServed(r), "model");
    td(r.effort || "—", r.effort ? "" : "faint");
    // Claude Code's in is what its prompt cache didn't hold, often 2 or 4
    // tokens of a long prompt; where a narrow window leaves the cache
    // columns out, the cell says the whole prompt instead, so a turn of a
    // long message doesn't read as 2 (shangyuan0818 on X)
    // Settings › Usage › In without cache keeps it the vendor's in
    // everywhere, as it was before (JonahFu on X)
    const cachedIn = r.cache_unknown || uncachedIn ? 0 : (r.cache_read || 0) + (r.cache_write || 0);
    if (cachedIn > 0) {
      const whole = (r.in || 0) + cachedIn;
      // the whole is drawn from data-all (app.css), so the cell's text
      // stays the vendor's in, as every other count's does
      const c = td(el("span", "in-own", fmtN(r.in || 0)), "n in-split", tipOf(ledNum(r.in || 0), t("Prompt {all}: {in} new · {read} cache read · {write} cache write", { all: ledNum(whole), in: ledNum(r.in || 0), read: ledNum(r.cache_read || 0), write: ledNum(r.cache_write || 0) })));
      c.dataset.all = fmtN(whole);
    } else td(fmtN(r.in || 0), "n", exactN(r.in));
    td(fmtN(r.out || 0), "n", tipOf(exactN(r.out), r.reasoning ? t("{n} reasoning, inside output", { n: ledNum(r.reasoning) }) : ""));
    // a vendor that counts no cache wrote and read none we know of, not 0 (#3464)
    if (r.cache_unknown) for (let i = 0; i < 2; i++) td("—", "n faint", t("The vendor doesn't count the cache"));
    else {
      td(fmtN(r.cache_write || 0), "n" + (r.cache_write ? "" : " faint"), tipOf(exactN(r.cache_write), cacheTTLs(r, ledNum).replace(/^ · /, "")));
      td(fmtN(r.cache_read || 0), "n" + (r.cache_read ? "" : " faint"), exactN(r.cache_read));
    }
    const hit = ledHitText(ledCacheHit(r));
    td(hit || "—", "n cache-hit" + (hit ? "" : " faint"), r.cache_unknown ? t("The vendor doesn't count the cache") : tipOf(hit && ledHitTip(r), t("Cache hit rate") + ": " + t("The share of the prompt read from the cache")));
    // what the reply said it cost in its plan's credits (WorkBuddy's
    // usage.credit, #2512), on its own row as on the ranking's line
    // (jiabubu on Discord): in place of the dash a plan's model has for a
    // price, or under the price; a reply that said none says nothing
    const credits = r.credits != null ? ledCredits({ credits: r.credits, credited: 1 }).textContent : "";
    const cost = td(r.priced ? fmtCost({ cost: r.cost, unpriced: 0 }, r.provider) : credits || "—", "n cost" + (r.priced || credits ? "" : " faint"), r.priced ? (r.pricing_model ? t("API price reference") + ": " + r.pricing_model : "") : credits ? t("What it cost in its plan's credits, as the reply said") : t("No known price for this model"));
    if (r.priced && r.pricing_model) {
      const reference = el("div", "price-reference", t("Price reference: {model}", { model: r.pricing_model }));
      reference.title = t("Model used for the API price estimate; this is not an observed model forwarding event.");
      cost.append(reference);
    }
    if (r.priced && credits) {
      const said = el("div", "row-credits", credits);
      said.title = t("What it cost in its plan's credits, as the reply said");
      cost.append(said);
    }
    // a session file has the times of its lines: a call took about from the line that
    // asked for it to its last; some have none, and are dashes, not 0 ms
    const untimed = !Number.isFinite(r.ms) || r.ms <= 0;
    // the wait for its first token, in a column of its own to compare down
    // the list: the duration holds it and the writing after it (#2522).
    // One not streamed, or that failed before any, has none
    td(r.ttft_ms > 0 ? ledTook(r.ttft_ms) : "—", "n ttft" + (r.ttft_ms > 0 ? "" : " faint"),
      r.ttft_ms > 0 ? [t("{n} ms", { n: ledNum(r.ttft_ms) })].filter(Boolean).join(" · ") : "");
    const durationBand = untimed ? "" : r.ms <= 10000 ? "fast" : r.ms <= 30000 ? "slow" : "long";
    const dur = td(untimed ? "—" : ledTook(r.ms), "n duration " + (untimed ? "faint" : "duration-" + durationBand),
      [!untimed ? t("{n} ms", { n: ledNum(r.ms) }) : "", !untimed ? t("Duration colors: ≤10 s green · 10–30 s amber · >30 s red") : "", r.ttft_ms ? t("TTFT {ms}", { ms: ledTook(r.ttft_ms) }) : ""].filter(Boolean).join(" · "));
    // where a narrow window leaves the first token's column out, it reads
    // under the duration it is part of, small, rather than only in the
    // details (unscientific9 on Discord); a row with none has no line.
    // Drawn by app.css from the attribute, out of the cell's text
    if (r.ttft_ms > 0) dur.dataset.ttft = t("TTFT {ms}", { ms: ledTook(r.ttft_ms) });
    // how fast it wrote once it began, as CC Switch's log has it (#860)
    const v = ledRowSpeed(r), floor = ledFloorSpeed(r), f = ledFloor_(r);
    const ttft = r.ttft_ms > 0 ? " · " + t("TTFT {ms}", { ms: ledTook(r.ttft_ms) }) : "";
    td(v ? t("{n} tok/s", { n: ledNum(Math.round(v)) }) : floor ? "≥" + t("{n} tok/s", { n: ledNum(Math.round(floor)) }) : "—", "n speed" + (v || floor ? "" : " faint"),
      v ? (ledDecode(r).answer ? t("{n} answer tokens in {ms} after the first text, the {r} reasoning tokens before it left out", { n: ledNum(ledDecode(r).n), ms: ledTook(ledDecode(r).w), r: ledNum(r.reasoning) })
        : t("{n} output tokens in {ms} after the first", { n: ledNum(ledDecode(r).n), ms: ledTook(ledDecode(r).w) })) + ttft + (ledWholeSpeed(r) && " · " + ledWholeSpeed(r))
        : floor && f.gateway && f.answer ? t("At least: {n} answer tokens in {ms} after the first token, the {r} reasoning tokens left out. No first text was recorded, so reasoning after the first token is counted too", { n: ledNum(f.n), ms: ledTook(f.w), r: ledNum(r.reasoning) }) + ttft
        : floor && f.gateway ? t("At least: {n} output tokens in {ms}, from the request to its last token, the wait for the first one counted too", { n: ledNum(r.out), ms: ledTook(r.ms) }) + ". " + ledNoSpeed_(r) + ttft
        : floor && f.answer ? t("At least: {n} answer tokens in {ms} after the first token, the {r} reasoning tokens left out. The session file has no first text, so reasoning after the first token is counted too", { n: ledNum(f.n), ms: ledTook(f.w), r: ledNum(r.reasoning) }) + ttft
        : floor && f.turn ? t("At least: {n} output tokens in {ms}, the whole turn. What came after the first token ({after}) is too little to time a speed by: under a second or under 100 tokens, so the wait for it is counted too", { n: ledNum(r.out), ms: ledTook(r.ms), after: ledTook(r.ms - r.ttft_ms) }) + ttft
        : floor ? t("At least: {n} output tokens in {ms}, from the line that asked for it to its last. The session file has no first token, so the wait for it is counted too", { n: ledNum(r.out), ms: ledTook(r.ms) })
        : ledNoSpeed_(r));
    const st = el("span", "st");
    // a status when the gateway logged the call; a session file has none,
    // and says only whether it went well
    let word = r.status ? String(r.status) : mcp || search ? (bad ? r.err_type || t("Failed") : t("Succeeded")) : "—";
    if (r.status && bad && r.err_type) word += " · " + r.err_type;
    if (r.canceled) word += " · " + t("canceled");
    if (r.handed_on) word += " · " + t("handed on");
    else if (r.tries > 1) word += " · " + t("{n} tries", { n: r.tries });
    st.append(el("i", "dot"), document.createTextNode(word));
    td(st, "", [r.handed_on && t("This try failed and the request was handed on to the next: the request is counted by how it ended, not by this try"),
      r.canceled && t("Canceled by the agent before an answer came: a reply stopped, or a message sent while it was coming. Not counted as failed."),
      bad ? (r.err || t("Failed: the agent was answered {status}", { status: r.status })) : ""].filter(Boolean).join("\n"));
    // a click that ends a text selection is the reader copying, not asking
    tr.onclick = (e) => { if (!String(getSelection() || "")) ledReqOpen(r, e); };
    tr.onkeydown = (e) => { if (e.target === tr && (e.key === "Enter" || e.key === " ")) { e.preventDefault(); ledReqOpen(r, e); } };
    table.tBodies[0].append(tr);
  }
  wrap.replaceChildren(table);
  ledFit();
  ledHScroll();
  ledGrow.disconnect();
  ledGrow.observe(table);

  // a page at a time: the newest first
  pager.hidden = l.total <= LED_PAGE;
  pager.replaceChildren();
  if (!pager.hidden) {
    const prev = el("button", "text", t("Newer"));
    const next = el("button", "text", t("Older"));
    prev.disabled = l.offset <= 0;
    next.disabled = l.offset + l.rows.length >= l.total;
    prev.onclick = () => { ledOffset = Math.max(0, l.offset - LED_PAGE); loadLedger().catch((e) => status(e.message, "err")); };
    next.onclick = () => { ledOffset = l.offset + LED_PAGE; loadLedger().catch((e) => status(e.message, "err")); };
    pager.append(prev, el("span", "", t("{a}–{b} of {n}", { a: ledNum(l.offset + 1), b: ledNum(l.offset + l.rows.length), n: ledNum(l.total) })), next);
  }
  $("#ledNote").textContent = t("Each request's tokens as its provider reported them; the cost estimated using effective model prices, including custom prices. Export CSV saves every page.");
}

{
  // read once typing pauses, at Enter, and never while an input method is
  // still composing its words (suetfungsit on X)
  let typing = 0, composing = false;
  const ledBy = () => { clearTimeout(typing); ledOffset = 0; loadLedger().catch((err) => status(err.message, "err")); };
  const ledTyped = () => { ledQuery = $("#ledQ").value; ledModel = ""; ledOwn("model"); };
  const later = () => { ledTyped(); clearTimeout(typing); typing = setTimeout(ledBy, 250); };
  $("#ledQ").oninput = (e) => { if (e.isComposing || composing) clearTimeout(typing); else later(); };
  $("#ledQ").addEventListener("compositionstart", () => { composing = true; clearTimeout(typing); });
  $("#ledQ").addEventListener("compositionend", () => { composing = false; later(); });
  $("#ledQ").onkeydown = (e) => {
    if (e.isComposing || e.keyCode === 229) return; // the input method's own Enter or Escape
    if (e.key === "Enter") { ledTyped(); ledBy(); }
    else if (e.key === "Escape" && e.target.value) { e.stopPropagation(); e.target.value = ""; ledQuery = ""; ledModel = ""; ledOwn("model"); ledBy(); }
  };
  $("#ledExport").onclick = async () => {
    const b = $("#ledExport");
    // in a browser the file comes to it; in the app it goes to Downloads
    if (web) {
      const a = el("a");
      a.href = "api/usage/requests.csv?" + ledParams();
      a.download = "";
      a.click();
      return;
    }
    b.classList.add("busy");
    try {
      const r = await api("usage/requests/export?" + ledParams(), {});
      status(t(r.rows === 1 ? "Saved {n} request to {path}" : "Saved {n} requests to {path}", { n: ledNum(r.rows), path: r.path }), "ok");
    } catch (e) {
      status(e.message, "err");
    } finally {
      b.classList.remove("busy");
    }
  };
}

// ---------- sessions ----------
//
// The agents' own sessions, read from their session files: what each cost,
// and the command that picks it up again. A segment of the Usage page.

// A session's row and details, as this list and the Sessions page's
// (plugins/sessions/client.js) both draw them.

const USAGE_TABS = [["usage", "Overview"], ["requests", "Requests"]].filter(([id]) => (id !== "sessions"));
let usageTab = "usage";
try { const k = localStorage.getItem("magpie.usageTab"); if (USAGE_TABS.some(([id]) => id === k)) usageTab = k; } catch {}
function renderUsageTab() {
  const seg = $("#usageTab");
  seg.replaceChildren();
  for (const [id, name] of USAGE_TABS) {
    const b = el("button", "opt" + (id === usageTab ? " on" : ""), t(name));
    b.dataset.seg = id;
    b.onclick = () => {
      if (id === usageTab) return;
      if (usageTab === "requests") ledLeave();
      usageTab = id;
      try { localStorage.setItem("magpie.usageTab", id); } catch {}
      $("#usageCost").replaceChildren();
      // to the Overview is to the allowances (#1588)
      loadUsage(id === "usage").catch((e) => status(e.message, "err"));
    };
    seg.append(b);
  }
  slide(seg, "usageTab");
  $("#usagePane").hidden = usageTab !== "usage";
  $("#ledgerPane").hidden = usageTab !== "requests";
  ledReqShown();
}

// readOnce reads path, once while a read of it is under way: each asker
// gets that read's answer. Over a long history each read is a long one,
// and every one held another of the six calls a browser sends to one
// address at a time.
const pageReads = new Map();
function readOnce(path) {
  let read = pageReads.get(path);
  if (!read) {
    read = api(path).finally(() => pageReads.delete(path));
    pageReads.set(path, read);
  }
  return read;
}
const sessISO = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
// sessLevels grades values 0 (none) to 4 by the quartiles of those above 0,
// as a calendar of contributions does. Under eight such values a quartile
// is one value or none, so two days 2% apart could be two shades apart and
// one twice another the same (#1921): a few are graded by their share of the
// busiest instead.
function sessLevels(values) {
  const nz = values.filter((v) => v > 0).sort((a, b) => a - b);
  if (!nz.length) return () => 0;
  if (nz.length < 8) {
    const most = nz[nz.length - 1];
    return (v) => v <= 0 ? 0 : Math.min(4, Math.max(1, Math.ceil(4 * v / most - 1e-9)));
  }
  const q = (p) => nz[Math.min(nz.length - 1, Math.floor(p * nz.length))];
  const [a, b, c, top] = [q(0.25), q(0.5), q(0.75), nz[nz.length - 1]];
  return (v) => v <= 0 ? 0 : v >= top ? 4 : v <= a ? 1 : v <= b ? 2 : v <= c ? 3 : 4;
}
function sessLegend() {
  const l = el("span", "sess-legend");
  l.append(el("span", "", t("Less")));
  for (let i = 0; i <= 4; i++) l.append(el("i", "l" + i));
  l.append(el("span", "", t("More")));
  return l;
}
// the short names of the days of the week, Monday first
function sessWeekdays() {
  const loc = intlLang();
  return Array.from({ length: 7 }, (_, i) => new Date(2024, 0, 1 + i).toLocaleDateString(loc, { weekday: "short" }));
}
function sessSegs(opts, cur, choose) {
  const seg = el("div", "segs");
  for (const [id, name, off] of opts) {
    const b = el("button", "opt" + (id === cur ? " on" : ""), t(name));
    if (off) { b.disabled = true; b.title = off; }
    b.onclick = () => { if (id !== cur) choose(id); };
    seg.append(b);
  }
  return seg;
}

// All sessions: the Sessions page, on the agent picked here if one is

// ---------- settings ----------
//
// Three choices (palette, language, what the tray icon opens) and the facts
// people come looking for:
// the version, where magpie keeps its files, the gateway's address.

// The Usage page reads its numbers again while it is looked at, as often as
// the reader says — off, or every 5 s to half an hour (a request through the
// gateway shows within that; the subscriptions' windows each minute at most, the
// vendors' answers being cached behind them, and the sessions each 15 s) —
// redrawn only on a change. The button beside it reads them now. The longer
// ones are for a page left open all day (114514 on Discord).
const USAGE_EVERY = [[0, "Off"], [5, "5 s"], [10, "10 s"], [30, "30 s"], [60, "1 min"], [300, "5 min"], [900, "15 min"], [1800, "30 min"]];
let usageEvery = 5; // seconds; 0 is off
try {
  const v = localStorage.getItem("magpie.usageEvery");
  if (USAGE_EVERY.some(([n]) => String(n) === v)) usageEvery = Number(v);
} catch {}
let usageLast = 0, usageReadAt = 0, quotasAsked = 0;

function renderUsageEvery() {
  const cur = USAGE_EVERY.find(([n]) => n === usageEvery);
  const b = $("#usageEvery");
  b.replaceChildren(el("span", "", t(cur[1])), svg(CHEV, 11, 1.6));
  b.classList.toggle("live", usageEvery > 0); // a phone's dot: it reads again by itself
  b.title = t("Refresh every");
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    openProtoMenu(b, USAGE_EVERY.map(([n, name]) => ({ v: String(n), name: t(name), note: "" })), String(usageEvery), (v) => {
      usageEvery = Number(v);
      try { localStorage.setItem("magpie.usageEvery", v); } catch {}
      usageLast = performance.now();
      renderUsageEvery();
    }, "Refresh every", "sess-menu");
  };
  const r = $("#usageReload");
  // on the Overview it reads the allowances again too (#486: they had a
  // Refresh of their own beside it)
  const what = t("Refresh now");
  r.title = usageReadAt ? what + " · " + t("Updated {time}", { time: new Date(usageReadAt).toLocaleTimeString(intlLang(), { ...hourClock() }) }) : what;
  r.setAttribute("aria-label", t("Refresh now"));
  r.onclick = async () => {
    r.classList.add("busy");
    try { await refreshUsage(true); } finally { r.classList.remove("busy"); r.blur(); }
  };
}

// refreshUsage reads what the tab shown draws; now is the reader asking, which
// reads the page it is on too, and the sessions and the allowances.
// A read that outlives its interval must not have another started behind it:
// one is in flight at a time, and a read asked for while one is (the timer, or
// the reader's button, which may not be swallowed) is served when it is done,
// the reader's own if either asked for it. The promise covers that second read
// too, so the button turns while the reader's own is still to come.
let usageFlight = null, usageQueued = false, usageQueuedNow = false;
// usageDrawn: the tab shown has its figures on the page already, which a
// quiet read (refreshUsage) only replaces when they changed
function usageDrawn() {
  if (usageTab === "requests") return !!ledger;
  return !!usage && !$("#view-usage").classList.contains("loading");
}
function refreshUsage(now = false) {
  usageLast = performance.now();
  if (usageFlight) {
    usageQueued = true;
    usageQueuedNow = usageQueuedNow || now;
    return usageFlight; // this promise includes the queued read
  }
  const run = async (want) => {
    try {
      pinNow();
      if (usageTab === "requests") {
        // the newest page takes the requests as they come; an older one stays put
        if (ledger && (want || !ledOffset)) await loadLedger(true);
      } else {
        // the reader asking reads the allowances afresh, a Claude account's by
        // running Claude Code's own /usage (the backend runs it at most once in 30s)
        let q = null;
        if (want) { quotasAsked = performance.now(); q = loadQuotas("all"); }
        else if (usage && performance.now() - quotasAsked > 60e3) { quotasAsked = performance.now(); loadQuotas(); }
        if (usage) {
          const p = period, k = usageKey(), read = ++usageRead;
          const u = await readOnce("usage?period=" + encodeURIComponent(p) + usageZoneQ());
          if (read === usageRead && view === "usage" && usageTab === "usage" && p === period) {
            usageFor = k;
            if (JSON.stringify(u) !== JSON.stringify(usage)) { usage = u; renderUsage(); }
            // this read claimed the newest one: a pick it superseded had put the
            // skeleton up, and the figures on hand are what ends it
            else if ($("#view-usage").classList.contains("loading")) renderUsage();
          }
        }
        await q;
      }
      usageReadAt = Date.now();
      renderUsageEvery();
    } catch {}
  };
  const flight = Promise.resolve().then(() => run(now)).then(() => {
    if (usageFlight !== flight) return;
    usageFlight = null;
    if (!usageQueued) return;
    const want = usageQueuedNow;
    usageQueued = usageQueuedNow = false;
    // one more read, the reader's own if either asked for it
    return refreshUsage(want);
  });
  usageFlight = flight;
  usageReading(flight, $("#usageReload"));
  return flight;
}
renderUsageEvery();
// the refresh is looked at each second only while the page is in sight: a
// look with nothing to do wakes the web content process all the same
// (#3185), so out of sight there is none until it is shown again
let usageSecond = 0;
function usageTicks() {
  if ($("#view-usage").hidden || document.hidden) { clearInterval(usageSecond); usageSecond = 0; return; }
  usageSecond ||= setInterval(() => {
    if ($("#view-usage").hidden || document.hidden) return usageTicks();
    if (!usageEvery || view !== "usage" || document.querySelector(".pop:not([hidden])")) return;
    if (performance.now() - usageLast >= usageEvery * 1000) refreshUsage();
  }, 1000);
}
new MutationObserver(usageTicks).observe($("#view-usage"), { attributes: true, attributeFilter: ["hidden"] });
document.addEventListener("visibilitychange", usageTicks);
window.addEventListener("focus", usageTicks);
usageTicks();
// opened from the tray panel's Usage tab: on the Requests of one provider or agent
if (mode === "window" && params.get("view") === "usage") {
  // An explicit destination takes precedence over the remembered tab.
  const tab = params.get("tab");
  if (tab === "requests" || tab === "usage") usageTab = tab;
  // a total in the menu bar opens the Overview at its period
  const per = params.get("period");
  if (keptPeriod(per)) period = per;
  quotaFocus = usageTab === "usage" ? (params.get("card") || params.get("provider") || "") : "";
  usagePeek = quotaFocus;
  quotaFocusUntil = performance.now() + 5000;
  ledProvider = params.get("provider") || "";
  ledAgent = params.get("agent") || "";
  ledPurpose = params.get("purpose") || "";
  ledComputer = params.get("computer") || "";
  const v = params.get("via") || "";
  ledVia = v === "through" || v === "reported" ? v : "";
  // a way in, not the reader's pick: they go once the Requests are left
  for (const [k, x] of [["provider", ledProvider], ["agent", ledAgent], ["purpose", ledPurpose], ["computer", ledComputer], ["via", ledVia]]) if (x) ledLent.add(k);
  const u = new URL(location.href);
  for (const k of ["tab", "provider", "agent", "computer", "card", "purpose", "via", "period"]) u.searchParams.delete(k);
  history.replaceState(null, "", u);
}

// The tray panel's Allowances tab leaves out what this page hides
// (onkashiko on X): cards are the ones it draws from list (the quotas as
// read), in this page's order, the cards hidden left out before a key's
// balance is put on its plan's card (keyCards), as the Overview has it, so
// a plan hidden leaves its balance and a balance hidden leaves its plan's
// card without it, and their hidden rows gone, but for what peek asks for;
// gone says whether this page hides a vendor's every card, which the
// panel's Arrange calls hidden, for list as read or as keyCards puts it
// (never one it has no card of);
// away is the vendors the panel leaves out, those and the ones its own
// Arrange hid (hidden). Here, not in the core, as page.js is in every
// window.
function panelPageCut(list, peek = () => false, hidden = new Set()) {
  const hid = hiddenCards();
  list = sharedBalances((list || []).filter((q) => !modelsAllOff(q))).filter((q) => q.balance || q.error || q.windows?.length);
  // only what this page hid: a vendor left with no card for another reason
  // isn't, as Show could bring nothing back (FakeshadowzZ on X)
  const gone = (p) => list.some((q) => q.provider === p) && list.every((q) => q.provider !== p || cardHideKeys(q).every((k) => hid.has(k)));
  const kept = list.filter((q) => !hid.has(cardHideKey(q)) || peek(q));
  // a row hidden first: a balance it repeated is the card's to tell then
  const cards = byUsageOrder(keyCards(kept.map(withoutHiddenRows))).sort(remoteLast);
  const peeked = (p) => list.some((q) => q.provider === p && peek(q));
  const away = new Set(list.map((q) => q.provider).filter((p) => (hidden.has(p) || gone(p)) && !peeked(p)));
  return { gone, away, cards };
}

// remoteLast: the Allowances tab's order: this computer's cards, then
// those of a Remote magpie that couldn't be read (its own card, why), then
// each read one's, under its name (panelFrom)
const fromRank = (q) => !q.from ? 0 : q.provider.includes("/") ? 2 : 1;
const remoteLast = (a, b) => fromRank(a) - fromRank(b);
// panelFrom: where the Allowances tab puts a card's group or balance: a
// Remote magpie's in a section of that computer's, under its name
// (huige545 on X), its groups named as on its Usage card (fromName); the
// remote's own card, saying why nothing was read, is named for it already
function panelFrom(box, q) {
  const r = q.from && q.provider.includes("/") && q.provider.split("/")[0];
  if (!r) return box;
  let sec = [...box.children].find((c) => c.dataset.from === r);
  if (!sec) {
    sec = box.appendChild(el("div", "pq-remote"));
    sec.dataset.from = r;
    const head = el("div", "pq-gh pq-rh");
    head.append(icon("magpie"), el("span", "pq-gn", q.from));
    sec.append(head);
  }
  return sec;
}

// usageCardsHidden with a vendor's every card shown again, for the panel's
// Arrange showing one this page hid
function cardsShownFor(p) {
  return (state.settings.usageCardsHidden || []).filter((k) => k.split("|")[0] !== p);
}

// The Usage cards' packing, moved from app.js (its renderQuotas calls
// packUsageNow once this file has run)
// packUsage lays the Usage cards in 260px columns, each card to the column
// that ends highest (#860), as tall as what it holds (jen_celeus on X).
const USAGE_MIN = 260, USAGE_GAP = 7;
let usagePacked = null, usagePackFrame = 0;
// usageTall: each card's height as last drawn in full, by its key, kept
// for the next start (magpie.usageCardTall). A card still
// waiting on its read or its curve (usageWaiting) is packed and
// held at least that tall, so the cards come in without the page around
// them moving (liuzhengdong99 on X: 先按固定高度占位、数据回来再填内容).
let usageTall = {}, usageTallSave = 0;
try { usageTall = JSON.parse(localStorage.getItem("magpie.usageCardTall") || "{}") || {}; } catch {}
for (const k in usageTall) if (!(usageTall[k] > 0)) delete usageTall[k];
// still to come for a card: an account the gateway is reading yet
// (X-Magpie-Reading, asked again), or its curve before the history's
// first answer (quotasReading, quotaHistV in app.js; history that never
// comes leaves the card as tall as it was)
function usageWaiting(k) {
  const subs = (quotas || []).filter((q) => q.provider === k);
  return quotasReading && subs.some((q) => q.error) || !quotaHistV && quotaRange !== "off" && subs.some((q) => !q.error && q.windows?.length);
}
function usageWaits(cards, hs) {
  const held = cards.map(() => false);
  let moved = false;
  cards.forEach((c, i) => {
    const k = c.dataset.key, was = usageTall[k];
    if (!k) return;
    if (usageWaiting(k)) {
      if (was > hs[i]) { hs[i] = was; held[i] = true; }
    } else if (was !== Math.ceil(hs[i])) {
      usageTall[k] = Math.ceil(hs[i]);
      moved = true;
    }
  });
  if (moved) usageTallKeep();
  return held;
}
function usageTallKeep() {
  if (!usageTallSave) usageTallSave = setTimeout(() => {
    usageTallSave = 0;
    const keys = Object.keys(usageTall);
    for (const k of keys.slice(0, Math.max(0, keys.length - 200))) delete usageTall[k];
    try { localStorage.setItem("magpie.usageCardTall", JSON.stringify(usageTall)); } catch {}
  }, 1000);
}
function packUsage() {
  const list = $("#subscriptionUsage");
  if (usagePackFrame) { cancelAnimationFrame(usagePackFrame); usagePackFrame = 0; }
  if (!list || list.classList.contains("sorting")) return;
  const cards = [...list.children], width = list.clientWidth;
  if (!width || !cards.length) {
    // out of sight: the grid as it is without packing, packed once it shows
    list.classList.remove("packed");
    list.style.gridTemplateColumns = "";
    for (const c of cards) { c.style.gridArea = ""; c.style.minHeight = ""; }
    usagePacked = null;
    return;
  }
  // sorted: a drag keeps the columns it was shown in
  const keys = cards.map((c) => c.dataset.key || "").sort().join();
  const most = Math.max(1, Math.min(cards.length, Math.floor((width + USAGE_GAP) / (USAGE_MIN + USAGE_GAP))));
  const place = (n, hs) => {
    const { at, ends } = usagePlace(n, hs);
    const tall = Math.max(...ends) - USAGE_GAP;
    // what stands empty under the columns' ends, by the columns' width
    const empty = ends.reduce((s, e) => s + tall - (e - USAGE_GAP), 0) * (width - (n - 1) * USAGE_GAP) / n;
    return { n, at, tall, empty };
  };
  let held = [];
  const heights = () => {
    for (const c of cards) c.style.minHeight = "";
    fitQuota([...list.querySelectorAll(".quota-windows")]);
    const hs = cards.map((c) => c.getBoundingClientRect().height);
    held = usageWaits(cards, hs);
    return foldedHeights(cards, hs);
  };
  const columns = (n) => { list.style.gridTemplateColumns = `repeat(${n}, minmax(0, 1fr))`; };
  let best;
  if (usagePacked && usagePacked.most === most && usagePacked.keys === keys && list.classList.contains("packed")) {
    // the same cards, as many columns fitting: the columns as they are
    best = place(usagePacked.n, heights());
  } else {
    list.classList.remove("packed");
    for (const c of cards) c.style.gridArea = "";
    // while cards are still to come, the columns they were last seen
    // whole in ("#" + how many fit): the heights kept are that width's
    const waits = cards.some((c) => usageWaiting(c.dataset.key)), kept = usageTall["#" + most];
    for (let n = most; n >= Math.max(1, most - 1); n--) {
      if (waits && kept && n !== kept && kept >= most - 1 && kept <= most) continue;
      columns(n);
      const p = place(n, heights());
      if (!best) best = p;
      else if (p.tall <= best.tall * 1.3 && p.empty < best.empty * 0.6) best = p;
    }
    // measured again: a count beside its name or under it is the width's
    columns(best.n);
    best = place(best.n, heights());
  }
  usagePacked = { most, keys, n: best.n };
  if (!held.some(Boolean) && !cards.some((c) => usageWaiting(c.dataset.key)) && usageTall["#" + most] !== best.n) { usageTall["#" + most] = best.n; usageTallKeep(); }
  list.classList.add("packed");
  best.at.forEach(([c, top, h], i) => {
    const area = `${top + 1} / ${c + 1} / span ${Math.max(1, h)} / span 1`;
    if (cards[i].style.gridArea !== area) cards[i].style.gridArea = area;
    const min = cards[i].dataset.folded || held[i] ? h + "px" : "";
    if (cards[i].style.minHeight !== min) cards[i].style.minHeight = min;
  });
  // the cards drawn anew or moved to another column: the one being read
  // stays where it was on the screen
  followPin($("#view-usage"));
}
// foldedHeights: a folded card as tall as the tallest folded one of one
// account, or whole rows of it, so folded cards line up in a grid; an
// open one stays as tall as itself (jen_celeus on X)
function foldedHeights(cards, hs) {
  const row = Math.max(0, ...hs.filter((h, i) => cards[i].dataset.folded == 1)) + USAGE_GAP;
  return hs.map((h, i) => row > USAGE_GAP && cards[i].dataset.folded ? Math.ceil((h + USAGE_GAP) / row - .01) * row - USAGE_GAP : h);
}
// usagePlace packs heights hs into n columns: [column, top, height] each
function usagePlace(n, hs) {
  const ends = Array(n).fill(0), at = [];
  for (const h of hs.map(Math.ceil)) {
    // the leftmost of those ending within a pixel of the highest
    const low = Math.min(...ends), c = ends.findIndex((e) => e <= low + 1);
    at.push([c, ends[c], h]);
    ends[c] += h + USAGE_GAP;
  }
  return { at, ends };
}
// usageLayout: dragCards' layout for the packed Usage cards
function usageLayout(rects) {
  const list = $("#subscriptionUsage");
  const n = usagePacked?.n;
  if (!n || !list?.classList.contains("packed")) return null;
  const hs = rects.map((r) => r.height), now = usagePlace(n, hs).at;
  const left = [];
  now.forEach(([c], i) => { left[c] ??= rects[i].left; });
  if (left.length < n || left.includes(undefined)) return null;
  const top0 = rects[0].top - now[0][1];
  return (order) => {
    const at = [];
    usagePlace(n, order.map((i) => hs[i])).at.forEach(([c, top], k) => { at[order[k]] = { left: left[c], top: top0 + top }; });
    return at;
  };
}

// a card's height or the page's width moved: packed on the next frame (in
// the observer's call WebKit reports a ResizeObserver loop). What is in a
// card is watched too, so one that only shrinks is packed again (#2059).
const usagePack = new ResizeObserver(() => { if (!usagePackFrame) usagePackFrame = requestAnimationFrame(packUsage); });
function packUsageNow(list) {
  packUsage();
  usagePack.disconnect();
  usagePack.observe(list);
  for (const card of list.children) {
    usagePack.observe(card);
    for (const part of card.children) usagePack.observe(part);
  }
}

// The allowances' trend pick in the page's head, and what a curve under a
// card reads out on a hover; app.js draws the curves.
const QUOTA_RANGES = [["off", "Off", "No curves on the cards"], ["2d", "2 days", "The last two days"], ["cycle", "Cycle", "The current cycle, from the window's start to its reset"], ["7d", "7 days", ""], ["30d", "30 days", ""]];
// renderQuotaTrend: the allowances' head's pick of the curves' range, there
// once some account has readings to draw
function renderQuotaTrend() {
  const b = $("#quotaTrend");
  if (!b || b.nextElementSibling?.classList.contains("qt-days")) return;
  b.hidden = !quotas?.some((q) => !q.error && (quotaLines(q).length || q.balanceTrend?.points?.length > 1));
  if (b.hidden) return;
  b.classList.toggle("set", quotaRange !== "off");
  b.replaceChildren(el("span", "", t("Trends: {range}", { range: quotaRangeName(quotaRange) })), svg(CHEV, 11, 1.6));
  b.title = t("What was left over time, under each account's meters");
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    const opts = QUOTA_RANGES.map(([v, name, note]) => ({ v, name, note }));
    // a number of days typed before is listed beside the presets
    if (!opts.some((o) => o.v === quotaRange)) opts.push({ v: quotaRange, name: quotaRangeName(quotaRange), literalName: true, note: "" });
    opts.push({ v: "days", name: "Other number of days…", note: "" });
    openProtoMenu(b, opts, quotaRange, (v) => v === "days" ? quotaDaysField(b) : setQuotaRange(v), "Left over time", "sess-menu");
  };
}

// setQuotaRange: the trend's range, kept; only this page picks one, so it
// lives here and not in app.js
function setQuotaRange(id) {
  if (id === quotaRange) return;
  quotaRange = id;
  try { localStorage.setItem("magpie.quotaRange", id); } catch {}
  // A range also restores today's meters when leaving a historical cycle.
  renderQuotas();
}
// quotaDaysField: the trend head's button as a field for a number of days,
// 1 to 45; Enter picks it, Escape or a bad number leaves the range as it was
function quotaDaysField(b) {
  const i = input(quotaDays(quotaRange) ? String(quotaDays(quotaRange)) : "", "1–" + QUOTA_DAYS_MAX, "text");
  i.className = "rename-in qt-days";
  i.inputMode = "numeric";
  i.setAttribute("aria-label", t("Days back, 1 to {n}", { n: QUOTA_DAYS_MAX }));
  let done = false;
  const finish = (save) => {
    if (done) return;
    done = true;
    const s = i.value.trim(), n = Number(s);
    i.remove();
    b.hidden = false;
    if (save && s && !(Number.isInteger(n) && n >= 1 && n <= QUOTA_DAYS_MAX)) status(t("A number of days from 1 to {n}", { n: QUOTA_DAYS_MAX }), "err");
    else if (save && s) setQuotaRange(n + "d");
    b.focus(NO_SCROLL);
  };
  // the Enter is used up here: let through, it would press the button that
  // focus goes back to and open its menu again
  i.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter" || e.key === "Escape") { e.preventDefault(); finish(e.key === "Enter"); } };
  i.onblur = () => finish(true);
  b.hidden = true;
  b.after(i);
  i.focus(NO_SCROLL);
  i.select();
}

// an account's stretches with no new reading, and why (quota_misses.go),
// as numbers, read once for each read of the history
const quotaMissesRead = new WeakMap();
function quotaMisses(h) {
  let ms = quotaMissesRead.get(h);
  if (!ms) quotaMissesRead.set(h, ms = (h.misses || []).map((m) => ({
    from: Date.parse(m.from), to: Date.parse(m.to), why: m.why || "", held: m.held ? Date.parse(m.held) : null,
  })));
  return ms;
}
// quotaGaps: the stretches of [x0, x1] the lines leave empty, as {from,
// to}: between a cycle's last reading and the next cycle's first, far
// apart, where the line breaks, and, live, since the last reading. Two
// readings of one cycle are joined by a line, so nothing is left to say.
const QUOTA_GAP = 10 * 60e3;
function quotaGaps(lines, x0, x1, now, live) {
  const holes = [];
  for (const l of lines) {
    const pts = l.points;
    for (let i = 1; i < pts.length; i++) {
      const a = pts[i - 1], b = pts[i];
      if (b.at - a.at >= QUOTA_GAP && quotaCycleBreak(a, b)) holes.push([a.at, b.at]);
    }
    const last = pts[pts.length - 1];
    if (live && last && now - last.at >= QUOTA_GAP) holes.push([last.at, now]);
  }
  holes.sort((a, b) => a[0] - b[0]);
  const out = [];
  for (const [f, e] of holes) {
    const from = Math.max(f, x0), to = Math.min(e, x1);
    if (to - from <= 0) continue;
    const prev = out[out.length - 1];
    if (prev && from <= prev.to) prev.to = Math.max(prev.to, to);
    else out.push({ from, to });
  }
  return out;
}
// quotaGapWhy: what is known of a gap, a line each: each read that failed
// over it, in its own words, a reading that stood in for new ones, and,
// where nothing was noted, that magpie made no reading
function quotaGapWhy(gap, misses) {
  const out = [], over = [];
  for (const m of misses || []) {
    if (m.to < gap.from || m.from > gap.to) continue;
    over.push([Math.max(m.from, gap.from), Math.min(m.to, gap.to)]);
    const s = m.why ? t("Couldn't be read: {why}", { why: m.why })
      : m.held != null ? t("The reading from {when} stood; it wasn't read again", { when: quotaCycleDate(m.held) }) : "";
    if (s && !out.includes(s)) out.push(s);
  }
  let seen = 0, end = -Infinity;
  for (const [f, to] of over.sort((a, b) => a[0] - b[0])) {
    if (to > end) { seen += to - Math.max(f, end); end = to; }
  }
  if (gap.to - gap.from - seen >= QUOTA_GAP) out.push(t("magpie made no reading: it wasn't running, the computer slept, or nothing asked for one (Background refresh off)"));
  return out.length > 4 ? [...out.slice(0, 3), out[out.length - 1]] : out;
}
// quotaGapBands: shades a quota curve's stretches with no readings on g,
// each with what is known of why (h, the account's history), and gives them
// for the hover to name
function quotaGapBands(g, lines, x0, x1, W, H, now, live, h) {
  const gaps = quotaGaps(lines, x0, x1, now, live), misses = h && quotaMisses(h);
  for (const gp of gaps) gp.why = quotaGapWhy(gp, misses);
  g.prepend(...gaps.map((gp) => sv("rect", { x: ((gp.from - x0) / (x1 - x0)) * W, width: Math.max(0.5, ((gp.to - gp.from) / (x1 - x0)) * W), y: 0, height: H, class: "qc-gap" })));
  return gaps;
}

// curveHover: a curve's readings nearest the pointer, each line's with its
// figure and when it was read (shangyuan0818 on X), from what box.hover says
// was drawn last; a mouse's alone, a touch is the click that zooms
function curveHover(box, g, W, H) {
  const tip = el("div", "qc-tip");
  tip.hidden = true;
  const hot = sv("line", { y1: 0, y2: H, class: "qc-hot" });
  box.append(tip);
  // the curve's own tooltip (what the dashes mean) waits while it is read
  let title = null;
  const hide = () => {
    tip.hidden = true;
    hot.remove();
    if (title != null && !box.title) box.title = title;
    title = null;
  };
  g.addEventListener("pointerleave", hide);
  g.addEventListener("pointermove", (e) => {
    const h = box.hover;
    if (e.pointerType === "touch" || !h) return hide();
    const r = g.getBoundingClientRect();
    const at = h.x0 + ((e.clientX - r.left) / r.width) * (h.x1 - h.x0);
    // each line's reading nearest the pointer, of those drawn
    const near = h.lines.map((l) => {
      let best = null;
      for (const p of l.points) if (p.at >= h.x0 && p.at <= h.x1 && (!best || Math.abs(p.at - at) < Math.abs(best.at - at))) best = p;
      return best && { l, p: best };
    }).filter(Boolean);
    // a stretch with no readings says so, and why, over its whole width
    const gap = h.gaps?.find((gp) => at >= gp.from && at <= gp.to);
    if (!near.length && !gap) return hide();
    const first = gap ? { p: { at } } : near.reduce((a, b) => Math.abs(b.p.at - at) < Math.abs(a.p.at - at) ? b : a);
    const x = ((first.p.at - h.x0) / (h.x1 - h.x0)) * W;
    hot.setAttribute("x1", x);
    hot.setAttribute("x2", x);
    if (!hot.isConnected) g.append(hot);
    tip.replaceChildren(el("b", "", gap ? t("No readings, {from} – {to}", { from: quotaCycleDate(gap.from), to: quotaCycleDate(gap.to) }) : quotaCycleDate(first.p.at)));
    if (gap) for (const w of gap.why || []) tip.append(el("p", "qc-why", w));
    else for (const { l, p } of near) {
      const row = el("div"), sw = el("i");
      sw.style.background = l.color;
      row.append(sw, el("span", "", l.label), el("em", "", l.text(p)));
      tip.append(row);
    }
    tip.hidden = false;
    if (box.title) { title = box.title; box.removeAttribute("title"); }
    // beside the pointer, on whichever side has room
    const bx = box.getBoundingClientRect(), px = r.left - bx.left + (x / W) * r.width, w = tip.offsetWidth;
    tip.style.left = Math.max(0, px + 12 + w > bx.width ? px - w - 12 : px + 12) + "px";
    tip.style.top = r.top - bx.top + "px";
  });
}
