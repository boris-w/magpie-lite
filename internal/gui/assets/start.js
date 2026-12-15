// Start the built-in pages once all their scripts have loaded.
magpie.start();
navHides();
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
