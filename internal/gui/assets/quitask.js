window.askQuitSheet = async function () {
  const ed = el("div", "editor quit-ask");
  const head = el("div", "ehead");
  head.append(el("b", "", t("Quit magpie?")));
  ed.append(head);
  const mac = document.body.classList.contains("mac");
  ed.append(el("p", "ag-note", mac ? t("Closing the window keeps magpie running in the menu bar.")
    : t("Closing the window keeps magpie running in the system tray.")));
  // Don't ask again goes with the Quit chosen (noAsk=1 saves it), not with a Cancel
  const [never, box] = tick(t("Don't ask again"), false);
  never.classList.add("quit-never");
  never.title = t("Settings › General › Ask before quitting turns it back on");
  ed.append(never);
  const bye = () => api("window/quit?now=1" + (box.checked ? "&noAsk=1" : ""), {});
  const bar = el("div", "bar");
  const quit = el("button", "text primary", t("Quit"));
  const cancel = el("button", "text", t("Cancel"));
  const busy = (b, on) => {
    for (const x of [quit, cancel, box]) x.disabled = on;
    b.classList.toggle("busy", on);
  };
  quit.onclick = async (e) => {
    e.stopPropagation();
    busy(quit, true);
    try { await bye(); } catch (err) { busy(quit, false); statusErr(err); }
  };
  cancel.onclick = cancelAsk;
  bar.append(el("span", "grow"), cancel, quit);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  quit.focus(NO_SCROLL);
};
