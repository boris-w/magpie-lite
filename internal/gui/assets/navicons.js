// Draw the original sidebar icon for each built-in tab.
window.navSubIc = (v, b) => {
  const ic = window.NAV_SUB_IC[v]?.[b.dataset.seg || b.dataset.set];
  return ic && svg(ic, 14, 1.4);
};
// The open page's row folds its list and unfolds it, as a Mac sidebar's
// disclosure (hkwok06 on X: Settings' list unrolled, and only another page
// put it away). Its chevron turns to the list while the list shows; a list
// folded stays folded, per page, until it is opened again.
window.navFoldRows = (at, folds, shut) => {
  for (const r of document.querySelectorAll("#nav button[data-view], #prefs")) {
    const on = !!folds && r === at;
    r.classList.toggle("can-fold", on);
    if (!on) { r.removeAttribute("aria-expanded"); continue; }
    if (!r.querySelector(":scope > .nav-fold")) {
      const m = el("i", "nav-fold");
      m.setAttribute("aria-hidden", "true");
      m.append(svg("m6.5 4.5 3.5 3.5-3.5 3.5", 12, 1.5));
      r.append(m);
    }
    r.setAttribute("aria-expanded", String(!shut));
  }
};
// the list's rows changed while it unrolls: it unrolls on to their height
// now, not the one it had when it began. Library's tabs drop from a dozen
// to three once the library is read with no agent here, and the list held
// the dozen's height, empty, until it was done (chen on Discord). Rows gone
// fold it at once, so no frame of it is taller than its rows. Watched here,
// since the lists are drawn again (app.js navSubs) once this file has come
const navSubOpening = (a) => a.playState === "running" && (a.id === "nav-sub-open" || a.effect?.getKeyframes()[0]?.height === "0px");
window.navSubRefit = (box) => {
  const a = box.getAnimations().find(navSubOpening);
  if (!a) return;
  const cs = getComputedStyle(box), keys = a.effect.getKeyframes();
  const from = { height: box.getBoundingClientRect().height + "px", marginTop: cs.marginTop, marginBottom: cs.marginBottom, opacity: cs.opacity };
  const d = a.effect.getComputedTiming().duration || 0, at = a.currentTime || 0;
  a.cancel();
  const end = getComputedStyle(box), h = box.offsetHeight;
  if (h <= parseFloat(from.height) || d - at < 16) { box.classList.remove("moving"); return; }
  // the same rows' height: it goes on as it was; else on from here to theirs
  const same = keys.at(-1)?.height === h + "px";
  const n = same ? box.animate(keys, { id: "nav-sub-open", duration: d, easing: NAV_EASE })
    : box.animate([from, { height: h + "px", marginTop: end.marginTop, marginBottom: end.marginBottom, opacity: 1 }], { id: "nav-sub-open", duration: d - at, easing: NAV_EASE });
  if (same) n.currentTime = at;
  n.finished.then(() => box.classList.remove("moving"), () => {});
};
{
  const side = document.getElementById("side");
  if (side) new MutationObserver((recs) => {
    for (const box of new Set(recs.map((r) => r.target).filter((x) => x.classList?.contains("nav-sub") && !x.classList.contains("leaving")))) window.navSubRefit(box);
  }).observe(side, { childList: true, subtree: true });
}
// v's row clicked: folded or unfolded when its list is the one there, else false
window.navFold = (v) => {
  const r = v === "settings" ? $("#prefs") : $(`#nav button[data-view="${v}"]`);
  if (v !== view || !r?.classList.contains("can-fold")) return false;
  const f = navList("Folded").filter((x) => x !== v);
  if (r.getAttribute("aria-expanded") === "true") f.push(v);
  try { localStorage.setItem("magpie.navFolded", JSON.stringify(f)); } catch { /* this time only */ }
  navSubs();
  return true;
};
window.NAV_SUB_IC = {
  library: {
    mcp: "M6 2.5v3 M10 2.5v3 M4.5 5.5h7v2a3.5 3.5 0 0 1-7 0z M8 11v2.5",
    skills: "M8 3l1.4 3.6 3.6 1.4-3.6 1.4L8 13 6.6 9.4 3 8l3.6-1.4z",
  },
  usage: {
    usage: "M3.5 12.25V8.25 M6.5 12.25V3.75 M9.5 12.25v-3 M12.5 12.25V6.25",
    requests: "M3 5.5h9.5 M10.5 3.5l2 2-2 2 M13 10.5H3.5 M5.5 8.5l-2 2 2 2",
  },
  settings: {
    general: "M3 5h10 M3 11h10 M6 3.5v3 M10 9.5v3",
    usage: "M2.5 10.75a5.5 5.5 0 1 1 11 0 M8 10.75l2.5-3",
    network: "M8 2.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11z M2.5 8h11 M8 2.5c1.6 1.7 2.3 3.5 2.3 5.5S9.6 11.8 8 13.5 M8 2.5C6.4 4.2 5.7 6 5.7 8s.7 3.8 2.3 5.5",
    models: "M4.5 4.5h7v7h-7z M6.5 2.5v2 M9.5 2.5v2 M6.5 11.5v2 M9.5 11.5v2 M2.5 6.5h2 M2.5 9.5h2 M11.5 6.5h2 M11.5 9.5h2",
    privacy: "M8 2.5l4.5 1.8V8c0 2.8-2 4.6-4.5 5.5C5.5 12.6 3.5 10.8 3.5 8V4.3z",
    about: "M8 2.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11z M8 7.5v3.5 M8 5h.01",
  },
};
