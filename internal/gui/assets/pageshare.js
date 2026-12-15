window.pageShare = async function (save, params) {
  const png = params?.png;
  if (!(png instanceof Blob) || png.type !== "image/png" || !png.size || png.size > 16 << 20) throw new Error(t("A picture is a PNG of 16 MB at most"));
  const name = String(params?.name || "").slice(0, 120);
  if (save) {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(png);
    a.download = (name.replace(/[<>:"/\\|?*\u0000-\u001f]/g, "-").replace(/\.png$/i, "").trim() || "magpie") + ".png";
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 60e3);
    return { path: "" };
  }
  // navigator.clipboard is missing on plain http (a LAN address) and in
  // some webviews: the picture is copied as a selected <img> instead, and
  // when neither works the page is told to save, not handed a TypeError
  if (navigator.clipboard?.write && window.ClipboardItem) {
    try { await navigator.clipboard.write([new ClipboardItem({ "image/png": png })]); return { ok: true }; } catch {}
  }
  if (await copyPicture(png)) return { ok: true };
  throw new Error(t("This browser can't copy a picture on this address (it needs https or localhost). Save it instead."));
};

async function copyPicture(png) {
  const url = await new Promise((res) => { const r = new FileReader(); r.onload = () => res(String(r.result)); r.onerror = () => res(""); r.readAsDataURL(png); });
  if (!url) return false;
  const was = document.activeElement;
  const box = document.createElement("div");
  box.contentEditable = "true";
  box.style.cssText = "position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;overflow:hidden;pointer-events:none";
  const img = new Image();
  img.src = url;
  box.append(img);
  document.body.append(box);
  let ok = false;
  try {
    await img.decode().catch(() => {});
    box.focus({ preventScroll: true });
    const sel = getSelection();
    const r = document.createRange();
    r.selectNode(img);
    sel.removeAllRanges();
    sel.addRange(r);
    ok = document.execCommand("copy");
    sel.removeAllRanges();
  } catch { ok = false; }
  box.remove();
  was?.focus?.({ preventScroll: true });
  return ok;
}
