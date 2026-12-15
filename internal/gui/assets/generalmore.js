// picked from the same list as Interface font; none by default.
window.drawFallbackFont = function drawFallbackFont(s) {
  const row = $("#fallbackFontRow"), pick = row.querySelector(".pick");
  // a browser tab's is its own (fonts.js), never the app's
  const chosen = (web ? window.desktopFonts.own()?.fallbackFont : fontChoices(s).fallbackFont) || "";
  pick.replaceChildren(el("span", "", chosen || t("None")), svg(CHEV, 11, 1.6));
  pick.title = chosen || t("None");
  pick.setAttribute("aria-label", t("Fallback font") + ": " + (chosen || t("None")));
  pick.onclick = async (e) => {
    e.stopPropagation();
    if (pick.classList.contains("open")) return closeProtoMenu();
    if (web) await window.webFonts?.ask();
    const options = [{ v: "", name: t("None"), note: "", literalName: true },
      ...(fontList || []).map((f) => ({ v: "family:" + f.name, name: f.name, note: "", literalName: true })),
      { v: "refresh", name: t("Refresh fonts"), note: fontListError ? t("Couldn't read installed fonts") : "", literalName: true, always: true }];
    openProtoMenu(pick, options, chosen ? "family:" + chosen : "", (v) => {
      if (v === "refresh") { loadFonts(true); return; }
      chooseFont("fallbackFont", v ? v.slice("family:".length) : "");
    }, "Fallback font", "sess-menu font-menu", "right", false, "Search fonts…");
    if (web) window.webFonts?.typing("fallbackFont");
  };
  return chosen;
};

window.drawGeneralMore = function drawGeneralMore(s, keep) {
  // Linux's app alone: whether WebKitGTK draws on the GPU, read at the
  // next start (webkit_linux.go; ZDegress on X). Unchosen it follows
  // magpie's pick, and a choice equal to it is saved as none, so a
  // later pick (a driver changed) still applies. WEBKIT_* variables the
  // user set are theirs, and the row says so instead.
  const gpu = !web && s.gpu;
  $("#gpuRow").hidden = !gpu;
  if (gpu) {
    $("#gpuSub").textContent = gpu.env?.length ? t("Set by {vars} in the environment; magpie leaves it as it is", { vars: gpu.env.join(", ") }) : t("Takes effect when magpie next starts");
    $("#gpuSegs").replaceChildren(gpu.env?.length ? "" : segs([["off", t("Off")], ["on", t("On")]], (s.gpuRendering ?? gpu.auto) ? "on" : "off",
      (v) => savePrefs({ ...keep, gpuRendering: (v === "on") === gpu.auto ? null : v === "on" })));
  }
  // Show window when magpie opens (Alex on Discord, whose updater opens
  // magpie again after each update): Off, a plain open shows the menu
  // bar or tray icon alone, as at login, and the icon or opening magpie
  // again shows the window (settings.OpenInTray). The app's own
  const tray = !web && !!s.openInTray;
  $("#openWindowRow").hidden = web;
  $("#openWindowRow .who").title = t(document.body.classList.contains("mac")
    ? "Off: magpie opens in the menu bar. Click its icon, or open magpie again, for the window"
    : "Off: magpie opens in the tray. Click its icon, or open magpie again, for the window");
  $("#openWindowSegs").replaceChildren(web ? "" : segsOO(!tray, (on) =>
    writingPrefs(api("settings/open-window", { on }))
      .then((ns) => { prefs = state.settings = ns; renderSettings(); })
      .catch(settingsErr)));
  // turns it off and says to come here. Routing savings Off hides it too
  const groupsOff = !!s.noGroupSavings;
  $("#groupSavingsSegs").replaceChildren(segsOO(!groupsOff, (on) =>
    writingPrefs(api("settings/savings", { groups: on }))
      .then((ns) => { prefs = state.settings = ns; renderSettings(); window.routingSavedShown?.(); })
      .catch(settingsErr)));
  // Tokens on group cards: every routing group's Tokens row (chen on
  // Discord, 12-09); the row's right-click Hide this line turns it off
  // and says to come here
  const tokensOff = !!s.noGroupTokens;
  $("#groupTokensSegs").replaceChildren(segsOO(!tokensOff, (on) =>
    writingPrefs(api("settings/group-tokens", { on }))
      .then((ns) => { prefs = state.settings = ns; renderSettings(); window.routingSavedShown?.(); })
      .catch(settingsErr)));
  // the fallback font's row is in every mode, so the fold is too
  const fallback = drawFallbackFont(s);
  $("#generalMore").hidden = false;
  if (fallback || groupsOff || tokensOff || tray) $("#generalMore").open = true;
};
