// The window's start, loaded last: app.js, the plugins' pages and the
// scripts after app.js are all there, so the first page shown has its
// code (the Usage page's is a plugin's, run after app.js).
// the plugins' pages wired up (kernel.js), before the first is shown
magpie.start();
navHides(); // the pages built-in plugins switched off have, from boot.js
const OPEN_VIEWS = ["providers", "settings", ...magpie.pages()];
function keptView() {
  const asked = params.get("view");
  if (OPEN_VIEWS.includes(asked)) return asked;
  let v = "";
  try { v = localStorage.getItem("magpie.lastView") || ""; } catch { /* none kept */ }
  return OPEN_VIEWS.includes(v) && !navMine().includes(v) ? v : "";
}
if (mode === "window") show(keptView() || "providers");
else $("#view-panel").hidden = false;
load();
