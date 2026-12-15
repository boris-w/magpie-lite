// The Library manages MCP servers and skills. Each managed client keeps
// its own settings outside the entries selected here.

magpie.section("library", (addPage) => {
  let page = null;
  let loading = null;    // the read open started, which server waits for

  let lib = null;        // the page, as /api/library gives it
  let taken = 0;         // how many times lib was set, for a read to tell a newer answer came first
  let wholeAt = 0;       // the last time it was set whole, not a part of it
  const partAt = {};     // when each key was last set by a part of the page
  let shown = "";
  let tab = "mcp";
  try { if (localStorage.getItem("magpie.libTab") === "skills") tab = "skills"; } catch {}
  let probe = null;      // skills found at a source: { source, candidates, pick:Set, agents:Set }
  let probing = false;
  let checking = false;  // asking GitHub which skills it has changed
  let autoChecked = false; // the page checked by itself, as the server said it was due (#1449)
  let updatingAll = false; // Update all, picked from the bar's menu
  let regrouping = false; // the skills' repositories fetched to group them again
  let modal = null;      // what the library has open in the dialog
  const hid = new Set(); // the write failures the reader hid, by agent and what (#3745)

  const GLYPH = {
    cmd: "M3 4.5h10v7H3z M5.5 7l1.5 1.2-1.5 1.3 M8.5 9.5h2",
    // a line of activity: the MCP calls row and view
    pulse: "M2 8.5h2.6L6.2 4.5l2.6 7 1.8-4.2.9 1.2H14",
    // a triangle with a mark: a failed call
    warn: "M8 3 13.5 12.5h-11z M8 6.8v2.6 M8 11.1v.1",
    // two arrows closing on a line: billion-context folding a context
    fold: "M8 2v4 M6 4.2 8 6l2-1.8 M8 14v-4 M6 11.8 8 10l2 1.8 M3 8h10",
    // a box letting one line out: context-mode keeping tool output aside
    sandbox: "M3 2.5h10v7H3z M8 9.5v4 M6.3 11.8 8 13.5l1.7-1.7",
    web: "M8 2.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11z M2.5 8h11 M8 2.5c1.6 1.7 2.3 3.5 2.3 5.5S9.6 11.8 8 13.5 M8 2.5C6.4 4.2 5.7 6 5.7 8s.7 3.8 2.3 5.5",
    skill: "M4 2.5h6.5L12 4v9.5H4z M6 6h4 M6 8.5h4 M6 11h2.5",
    // the sidebar's Skills star (navicons.js NAV_SUB_IC.library.skills,
    // loaded later than this may draw): the Skill router row
    skills: "M8 3l1.4 3.6 3.6 1.4-3.6 1.4L8 13 6.6 9.4 3 8l3.6-1.4z",
    doc: "M4 2.5h5.5L12 5v8.5H4z M9.5 2.5V5H12",
    folder: "M2.5 4h4l1.2 1.3h5.8v6.7h-11z",
    up: "M8 12.5v-9 M4.5 7 8 3.5 11.5 7",
    down: "M8 3.5v9 M4.5 9 8 12.5 11.5 9",
    trash: "M3.5 4.5h9 M6.5 4.5V3h3v1.5 M4.5 4.5l.6 8.5h5.8l.6-8.5",
    search: "M7 3a4 4 0 1 0 0 8 4 4 0 0 0 0-8z M10 10l3 3",
    out: "M9.5 3.5h3v3 M12.5 3.5 7.5 8.5 M11 9.5v3H3.5V5h3",
    key: "M10 2.8a3.2 3.2 0 1 0 0 6.4 3.2 3.2 0 0 0 0-6.4z M7.8 8.2 3 13 M4.5 11.5 6 13",
    person: "M8 3a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z M3.5 13.5c.6-2.4 2.3-3.6 4.5-3.6s3.9 1.2 4.5 3.6",
    back: "m9.5 4.5-3 3.5 3 3.5",
    // a clock with an arrow going back round it, as macOS draws backups
    backup: "M3.2 8.3a4.8 4.8 0 1 0 1.4-3.4 M2.8 2.9v2.4h2.4 M8 5.6V8.3l1.9 1.2",
    power: "M8 2.5v5 M4.7 4.6a4.8 4.8 0 1 0 6.6 0",
    x: "M4.5 4.5l7 7 M11.5 4.5l-7 7",
    // an eye, open and struck through: a section shown again, or hidden
    eye: "M2.3 8s2.1-3.9 5.7-3.9S13.7 8 13.7 8s-2.1 3.9-5.7 3.9S2.3 8 2.3 8z M8 6.5a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3z",
    eyeOff: "M2.3 8s2.1-3.9 5.7-3.9S13.7 8 13.7 8s-2.1 3.9-5.7 3.9S2.3 8 2.3 8z M8 6.5a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3z M3 13 13 3",
    // Reconnect: a server connected to anew
    reconnect: "M12.6 8a4.6 4.6 0 1 1-1.35-3.25 M11.6 2.4v2.6H9",
  };

  const tilde = (p) => (lib?.home && p?.startsWith(lib.home) ? "~" + p.slice(lib.home.length) : p || "");
  // ~/.agents/skills as this computer writes it: with backslashes on
  // Windows, as tilde gives the paths beside it (YujunT46308 on X: a
  // group's "13 in ~/.agents/skills" over a part headed ~\.agents\skills).
  // Every string here that names it goes through t, so t says it so.
  const SHARED_DIR = "~/.agents/skills";
  const sharedDir = (s) => lib?.home?.includes("\\") && typeof s === "string" && s.includes(SHARED_DIR) ? s.replaceAll(SHARED_DIR, "~\\.agents\\skills") : s;
  const t = (s, vars) => sharedDir(globalThis.t(s, vars));
  const agentOf = (id) => lib.agents.find((a) => a.id === id);
  const nameOf = (id) => agentOf(id)?.name || id;
  // An agent with no MCP of its own (Pi) reads its servers through an
  // extension, which each of its chips says.
  const shownAgents = () => lib.agents.filter((a) => !a.gone && !a.unseen && !a.remote && !a.elsewhere);
  // an agent on another computer whose library is synced with this one
  // (elsewhere.go; 立夏 on Discord: Hermes on Linux, ticked from Windows):
  // ticked here, given it there at that computer's next sync
  const elsewhereAgents = () => lib.agents.filter((a) => a.elsewhere);
  const onComputer = (a) => a.elsewhere.join(", ");
  // an agent on another computer that connected to the router at its own
  // address (remote_agents.go; bitxeno303 on X: DeepSeek Harness on their
  // computer, magpie in Docker): ticked for servers alone, in gateway mode
  // too, and magpie writes nothing for it
  const remoteAgents = () => lib.agents.filter((a) => a.remote)
    .map((a) => ({ ...a, aside: t("{agent} connects to the router from another computer", { agent: a.name }) }));
  const agentless = () => !!lib && !lib.agents.some((a) => !a.remote && !a.elsewhere);
  // A gone one is on a row of a kind only while it still holds that kind
  // (holds: what of it is still on disk, windy on Discord: an uninstall
  // that deleted the agent's folder left it on every row).
  const withGone = (all, on, kind) => [...all, ...lib.agents.filter((a) => (a.gone && (!a.holds || a.holds.includes(kind)) || a.unseen) && (on || []).includes(a.id) && !all.some((x) => x.id === a.id))];
  // Twins read the very same MCP file, or skills folder (Antigravity's
  // app and agy, both in ~/.gemini/config): one can't have a server or a
  // skill without the other, so they are one chip (ggbr on Discord), on
  // another computer syncing this library too.
  const twinned = (list, key) => list.map((a) => a[key]?.length ? { ...a, twins: a[key] } : a);
  const mcpAgents = () => [...twinned(shownAgents().filter((a) => a.mcp), "sameMCP")
    .map((a) => a.mcpVia ? { ...a, aside: t("{agent} reads MCP servers through the {ext} extension", { agent: a.name, ext: a.mcpVia }) } : a), ...twinned(elsewhereAgents().filter((a) => a.mcp), "sameMCP"), ...remoteAgents()];
  const skillAgents = () => [...twinned(shownAgents().filter((a) => a.skills), "sameSkills"), ...twinned(elsewhereAgents().filter((a) => a.skills), "sameSkills")];
  // the MCP hub's agents: not a stopped distro's, whose files say what it
  // has of the hub, and can't be read without starting it; nor one on
  // another computer, which connects itself or is given it there
  const hubAgents = () => mcpAgents().filter((a) => !a.asleep && !a.remote && !a.elsewhere);
  // one row for a list of agents: a couple of names, how many, and why
  // they're folded when it's not plain (why). Its mark sits in the icon
  // column, the size of the icons above it, so the names line up with
  // theirs: four logos overlapped at 18px read as garbled text (Claude
  // Code, Zed, omp and Hermes on billion-context's page)
  function foldedRow(list, open, why) {
    const row = el("button", "row lib-row lib-hubfolded");
    row.type = "button";
    const mark = el("span", "ic lib-foldmark");
    mark.append(svg(DOTS, 14, 2));
    const names = list.length > 2
      ? t("{first} and {n} more", { first: list.slice(0, 2).map((a) => a.name).join(", "), n: list.length - 2 })
      : list.map((a) => a.name).join(", ");
    row.append(mark, el("span", "name", names));
    if (why) row.append(el("span", "note lib-foldwhy", why));
    row.append(svg("M6 3.5l4.5 4.5L6 12.5", 12, 1.6));
    row.onclick = (e) => { e.stopPropagation(); open(); };
    return row;
  }
  // one line for each stopped WSL distro the page lists agents of: they
  // show what magpie last saw, and a change waits for the distro to run.
  // The Instructions page passes its own rows' agents ({asleep, unseen,
  // name}).
  function asleepAsides(seen = lib.agents.filter((a) => a.asleep)) {
    return [...new Set(seen.map((a) => a.asleep))].map((d) => {
      const unseen = seen.filter((a) => a.asleep === d && a.unseen).map((a) => a.name);
      const p = el("p", "lib-aside lib-asleep", t("WSL {distro} isn't running: its agents show what magpie last saw there, and what you change is written there the next time it runs.", { distro: d }));
      if (unseen.length) p.append(" " + t("{agents} can be changed once it runs.", { agents: unseen.join(", ") }));
      p.dataset.distro = d;
      return p;
    });
  }

  // the hub's mark: magpie's bird, the one server each agent is given,
  // its tail three lines out to three servers (the owner's pick, 10-31)
  function hubMark() {
    const g = el("span", "lib-glyph lib-hubmark");
    g.innerHTML = '<svg viewBox="0 0 44 44" aria-hidden="true"><use href="#bird" clip-path="url(#bird-notail)"/>'
      + '<g fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"><path d="M13.5 24C9 21 7 15 4.5 9.5"/><path d="M13 25C9 24 6 21.5 3 19.5"/><path d="M12.5 26.2C9 27 6.5 28 4 29.5"/></g>'
      + '<g fill="currentColor"><circle cx="4" cy="8.5" r="2.6"/><circle cx="2.8" cy="19.2" r="2.6"/><circle cx="3.6" cy="29.8" r="2.6"/></g></svg>';
    return g;
  }
  function glyph(d, cls = "lib-glyph") {
    const g = el("span", cls);
    g.append(svg(d, 16, 1.3));
    return g;
  }
  // A row's mark: the thing's own icon where the market knows it, else a
  // glyph for what it is, or a repository's initial when named
  function mark(url, d, name) {
    if (!url && !name) return glyph(d);
    const box = logo(url, name);
    box.classList.add("lib-logo");
    if (!name) box.querySelector("img").onerror = () => box.replaceWith(glyph(d));
    return box;
  }
  function button(text, cls, onclick) {
    const b = el("button", "text " + (cls || ""), text);
    b.onclick = (e) => { e.stopPropagation(); onclick(e, b); };
    return b;
  }
  // a path shown on the page: a click shows it in the file manager
  function pathLink(p) {
    const b = el("button", "lib-path", tilde(p));
    b.title = t("Show in {fm}", { fm: fileManager() });
    b.onclick = (e) => { e.stopPropagation(); reveal(p); };
    return pathMenu(b, p);
  }
  // a right-click on a path copies it whole, the home folder written out
  // (a user on X: 右键复制路径). One in a stopped WSL distro is only
  // copied: showing it would start the distro.
  function pathMenu(node, p, show = true) {
    node.oncontextmenu = (e) => {
      e.preventDefault();
      e.stopPropagation();
      const again = agentMenu?.anchor === node;
      closeAgentMenu();
      closeProtoMenu();
      if (again) return;
      const acts = [{ name: t("Copy path"), literal: true, icon: COPY_ICON, tip: p, run: () => copy(p, t("Path")) }];
      if (show) acts.push({ name: t("Show in {fm}", { fm: fileManager() }), literal: true, icon: GLYPH.folder, run: () => reveal(p) });
      openRowMenu(node, acts, { x: e.clientX, y: e.clientY });
    };
    return node;
  }
  function fileManager() { return /^Mac/.test(navigator.platform) ? "Finder" : /^Win/.test(navigator.platform) ? "Explorer" : t("the file manager"); }
  // the app's webview opens no new windows: a link goes to the system browser
  function browse(u) { api("open", { url: u }).catch((e) => status(e.message, "err")); }
  function reveal(p) { api("library/reveal", { path: p }).catch((e) => status(e.message, "err")); }

  // A switch: on or off, nothing between.
  function toggle(on, label, onChange) {
    const s = el("button", "lib-switch" + (on ? " on" : ""));
    s.setAttribute("role", "switch");
    s.setAttribute("aria-checked", on ? "true" : "false");
    s.setAttribute("aria-label", label);
    s.append(el("i"));
    s.onclick = (e) => { e.stopPropagation(); onChange(!on); };
    return s;
  }

  // An agent's icon, made once and copied: a list of hundreds of skills has
  // a chip for each agent on every row, and making each icon afresh (its
  // image, and a probe of whether it loads) was most of drawing the list.
  // One whose picture didn't load is let go, so the next row makes it
  // afresh: kept, its copies would all be empty until the page was loaded
  // again (as Claude Code's were seen to, in the skills list).
  // It's made apart from the Providers page's kept icons, which are its
  // own rows' to take back.
  const icons = new Map();
  function agentIcon(name) {
    let i = icons.get(name);
    if (!i) {
      const kept = keptIcons;
      keptIcons = null;
      try { i = icon(name); } finally { keptIcons = kept; }
      icons.set(name, i);
      const im = i.querySelector(":scope > img");
      if (im) im.onerror = () => { if (icons.get(name) === i) icons.delete(name); };
      greyIcon(i);
    }
    return i.cloneNode(true);
  }
  // A copy already drawn whose picture failed asks for it again, a few
  // times and a little later each time; the grey copy is left to the filter.
  document.addEventListener("error", (e) => {
    const im = e.target;
    if (im.tagName !== "IMG" || im.classList.contains("grey") || !im.parentElement?.classList.contains("ic") || !im.closest("#view-library, #modal.lib")) return;
    const n = +(im.dataset.tries || 0);
    if (n >= 3) return;
    im.dataset.tries = n + 1;
    setTimeout(() => { if (im.isConnected) im.src = srcOf(im) + "?try=" + (n + 1); }, 400 * (n + 1));
  }, true);
  const srcOf = (im) => (im.getAttribute("src") || "").split("?")[0];

  // A chip's icon is grey while its agent hasn't the item. A filter made it
  // so on every paint of every chip — most of what a scroll through
  // hundreds of skills painted — so it's made grey once instead: a picture
  // gets a grey copy (by the filter's own sum), which stands in for
  // it once ready, and an icon drawn in the text's colour takes that colour
  // grey (library.css). Until then, or if it can't be, the filter does it.
  function greyIcon(i) {
    if (i.querySelector(":scope > .mask, :scope > svg")) { i.classList.add("flat"); return; }
    const src = i.querySelector(":scope > img") && srcOf(i.querySelector(":scope > img"));
    if (!src) return;
    greyCopy(src).then((url) => {
      if (!url) return;
      const add = (ic) => {
        if (ic.classList.contains("baked")) return;
        const g = el("img", "grey");
        g.src = url;
        g.alt = "";
        g.draggable = false;
        ic.append(g);
        ic.classList.add("baked");
      };
      add(i);
      for (const x of document.querySelectorAll(".lib-ag > .ic:not(.baked) > img")) if (srcOf(x) === src) add(x.parentElement);
    }, () => {});
  }
  // grayscale(1)'s own sum: each colour's red, green and blue become this
  const lum = (r, g, b) => Math.round(r * .2126 + g * .7152 + b * .0722);
  let tint;
  function greyColour(v) {
    tint ||= document.createElement("canvas").getContext("2d");
    // a colour in any spelling, read back as #rrggbb or rgba(…); anything
    // else (none, url(#…), currentColor) is left as it is
    if (/^\s*(none|currentcolor|inherit|transparent|url\()/i.test(v)) return v;
    tint.fillStyle = "#010203";
    tint.fillStyle = v;
    const c = tint.fillStyle;
    let m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(c);
    if (m) {
      if (c === "#010203" && !/010203/.test(v)) return v;
      const y = lum(parseInt(m[1], 16), parseInt(m[2], 16), parseInt(m[3], 16)).toString(16).padStart(2, "0");
      return "#" + y + y + y;
    }
    m = /^rgba?\(\s*([\d.]+),\s*([\d.]+),\s*([\d.]+)(?:,\s*([\d.]+))?\s*\)$/.exec(c);
    if (!m) return v;
    const y = lum(+m[1], +m[2], +m[3]);
    return `rgba(${y}, ${y}, ${y}, ${m[4] ?? 1})`;
  }
  async function greyCopy(src) {
    const r = await fetch(src);
    if (!r.ok) return null;
    let blob;
    if (/svg/.test(r.headers.get("content-type") || "") || /\.svg$/.test(src)) {
      // the drawing with each of its colours made grey — the same as the
      // filter, which is a sum over each colour (blending and gradients
      // mix colours in sRGB, as the filter does, so they come out the same)
      // and drawn as sharp as the drawing itself
      // (a name inside another, as data-fill, is left: checked by hand, as a
      // lookbehind in the pattern is a syntax error before Safari 16.4, #220)
      const inWord = (s, at) => /[\w-]/.test(s[at - 1] || "");
      const s = (await r.text()).replace(/(fill|stroke|stop-color|flood-color|lighting-color|color)(\s*=\s*)(["'])([^"']*)\3/g, (all, k, eq, q, v, at, s) => inWord(s, at) ? all : k + eq + q + greyColour(v) + q)
        .replace(/(fill|stroke|stop-color|flood-color|lighting-color|color)(\s*:\s*)([^;"'}]+)/g, (all, k, eq, v, at, s) => inWord(s, at) ? all : k + eq + greyColour(v));
      if (/<(image|feColorMatrix|feComponentTransfer|feTurbulence)\b/.test(s)) return null; // a colour the sum can't reach
      blob = new Blob([s], { type: "image/svg+xml" });
    } else {
      // a picture made grey pixel by pixel
      const im = new Image();
      im.src = URL.createObjectURL(await r.blob());
      await im.decode();
      const c = document.createElement("canvas");
      c.width = im.naturalWidth;
      c.height = im.naturalHeight;
      const x = c.getContext("2d");
      x.drawImage(im, 0, 0);
      URL.revokeObjectURL(im.src);
      const d = x.getImageData(0, 0, c.width, c.height), p = d.data;
      for (let k = 0; k < p.length; k += 4) p[k] = p[k + 1] = p[k + 2] = p[k] * .2126 + p[k + 1] * .7152 + p[k + 2] * .0722;
      x.putImageData(d, 0, 0);
      blob = await new Promise((done) => c.toBlob(done));
      if (!blob) return null;
    }
    const url = URL.createObjectURL(blob);
    const t = new Image();
    t.src = url;
    await t.decode(); // ready before it stands in, so nothing blinks
    return url;
  }

  // How far a row's chips close up (#936) follows the row's width: each goes
  // further under the one before so the hand stays in about half the row.
  // It is measured here, rounded to a whole pixel and set only when that
  // changes, not worked out in CSS from 48cqw: a value in container units
  // is worked out again for every chip on every change of the window's
  // width, and with 196 skills of 24 chips each a resize spent ~0.5s a step
  // on it (lexrus on X).
  const handSizes = new ResizeObserver((entries) => {
    for (const e of entries) {
      const row = e.target, box = row._hand;
      if (!row.isConnected || !box || box.parentElement !== row) { handSizes.unobserve(row); continue; }
      const w = e.contentBoxSize?.[0]?.inlineSize ?? e.contentRect.width;
      // a skills list's rows, parts and headings are one width, padded
      // more or less: each hand closes up as a row's (padded 24px) does,
      // so their chips stay in one column
      const b = e.borderBoxSize?.[0]?.inlineSize;
      handWant.delete(row);
      if (!(w > 0)) continue;
      const at = b && box.closest(".lib-groups") ? b - 24 : w;
      // A gap changes the words' room beside the chips, and so the row's
      // height: written in this delivery, WebKit ends it with a loop error
      // (#8833). A hand already drawn takes the new width on the next
      // frame (a window being resized); one never drawn with a gap takes it
      // now, or it would be drawn once with the chips spread, then jump.
      if (box.style.getPropertyValue("--lib-gap")) handWant.set(row, at);
      else handGap(box, at);
    }
    if (handWant.size && !handFrame) handFrame = requestAnimationFrame(() => {
      handFrame = 0;
      for (const [row, w] of handWant) if (row.isConnected && row._hand?.parentElement === row) handGap(row._hand, w);
      handWant.clear();
    });
  });
  const handWant = new Map(), handNew = new Set();
  let handFrame = 0;
  window.addEventListener("pagehide", () => { cancelAnimationFrame(handFrame); handWant.clear(); handNew.clear(); });
  // A new hand's gap is set before it is first drawn, outside the
  // observer's delivery (#8833): every new row's width is read, then every
  // gap written, so no write makes the next read lay the page out again.
  // A row not laid out yet (a closed group's) is left to the observer.
  function handFirst() {
    const rows = [...handNew].filter((r) => r.isConnected && r._hand?.parentElement === r);
    handNew.clear();
    const ws = rows.map((r) => {
      if (r._hand.closest(".lib-groups")) return r.offsetWidth - 24;
      const s = getComputedStyle(r);
      return r.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight);
    });
    rows.forEach((r, i) => { if (ws[i] > 0) handGap(r._hand, ws[i]); });
  }
  function handGap(box, w) {
    const setGap = (property, count) => {
      const gap = Math.min(3, Math.max(-19, Math.round((0.48 * w - 60 - count * 24) / Math.max(1, count - 1)))) + "px";
      if (box.style.getPropertyValue(property) !== gap) box.style.setProperty(property, gap);
    };
    // in the skills' list each hand is as wide as the widest can be, so
    // its chips close up as that one's do (drawSkills, --lib-hand-cols)
    setGap("--lib-gap", Math.max(box._n || 1, box.closest(".lib-groups")?._handCols || 0));
    const columns = box.parentElement.parentElement?._mcpAgentCount;
    if (columns) setGap("--lib-mcp-gap", columns);
  }
  function handRoom(row, box, n) {
    box._n = n;
    row._hand = box;
    if (!handNew.size) queueMicrotask(handFirst);
    handNew.add(row);
    handSizes.observe(row);
  }

  // Agent chips for a server or a skill: each agent that could have it, lit
  // when it does. A chip whose agent couldn't be given it says why. One that
  // has it whatever is ticked (opts.always: a skill kept in ~/.agents/skills,
  // which the agent reads itself, #595) is lit, can't be clicked, and says
  // why; it is left out of what a click sends, and keeps what it had.
  function agentChips(all, on, onChange, opts = {}) {
    on ||= [];
    const box = el("div", "lib-agents");
    // a row's profiles of one agent (hermes#coder, omp#work…) are one chip
    // that opens a menu of them, not one icon each (Yanzhongixuy on X: 20
    // Hermes glyphs in a row)
    const shown = handOf(all, onChange.rows ? profileFamilies(all) : new Map());
    const near = shown, count = shown.length;
    box.style.setProperty("--lib-agent-count", count);
    // the row it is put in says so (.with-agents), for its name's room:
    // Safari before 15.4 has no :has(). Every caller appends it at once.
    queueMicrotask(() => {
      const row = box.parentElement;
      if (!row?.classList.contains("lib-row")) return;
      row.classList.add("with-agents");
      handRoom(row, box, count);
    });
    for (const [i, g] of near.entries()) {
      if (g.family) { box.append(profileChip(g, i, near.length, all, on, onChange, opts)); continue; }
      if (g.twins) { box.append(twinChip(g.twins, i, near.length, all, on, onChange, opts)); continue; }
      const a = g.a;
      const always = opts.always?.(a) || "";
      const has = on.includes(a.id) || !!always;
      const c = el("button", "lib-ag" + (has ? " on" : "") + (always ? " always" : ""));
      c.dataset.agent = a.id;
      // how many chips are to its right, how far it slides into the hand
      c.style.setProperty("--k", near.length - 1 - i);
      c.append(agentIcon(a.icon));
      if (opts.names) c.append(el("span", "n", a.name));
      const problem = !always && opts.problems?.[a.id];
      const blocked = always || opts.blocked?.(a);
      const via = !has && opts.via?.(a);
      let tip = has ? t("{agent} has it — click to take it away", { agent: a.name }) : t("Give it to {agent}", { agent: a.name });
      if (via) { c.classList.add("via"); tip = t("{agent} reads it through {other} — click to give it its own", { agent: a.name, other: via }); }
      if (problem) { c.classList.add("warn"); tip = a.name + ": " + problem; }
      // not disabled: a disabled button tells nothing on a click, and
      // WebKit shows it no tooltip either — 蓝猫 clicked Claude Desktop's
      // grey chip for a remote server and nothing said why
      if (blocked) { c.classList.add("blocked"); c.setAttribute("aria-disabled", "true"); tip = blocked; }
      if (a.gone) { c.classList.add("gone"); tip = t("{agent} isn't installed here — click to take it away", { agent: a.name }); }
      if (a.elsewhere) {
        c.classList.add("elsewhere");
        const v = { agent: a.name, computer: onComputer(a) };
        if (!problem && !blocked) tip = has ? t("{agent} on {computer} has it — click to take it away", v) : t("Give it to {agent} on {computer}", v);
      }
      if (a.unseen) { c.classList.add("asleep", "unseen", "blocked"); c.setAttribute("aria-disabled", "true"); tip = t("WSL {distro} isn't running, and magpie hasn't seen {agent}'s files there yet: start the distro to change this", { distro: a.asleep, agent: a.name }); }
      else if (a.asleep) {
        c.classList.add("asleep");
        const v = { distro: a.asleep, agent: a.name };
        if (!problem && !blocked) tip = has ? t("WSL {distro} isn't running: {agent} has it — click to take it away, and magpie writes the change there the next time it runs", v) : t("WSL {distro} isn't running: a click gives it to {agent} the next time the distro runs", v);
      }
      c.title = a.aside && !problem && !blocked ? tip + "\n" + a.aside : tip;
      c.setAttribute("aria-pressed", has ? "true" : "false");
      // What's lit is read off the chips clicked, not the list they were
      // drawn with: a row's chips change in place, several clicks before
      // magpie has answered the first, and take on the handlers of chips
      // drawn for them (morphChips). An agent not shown keeps what it has.
      c.onclick = (e) => {
        e.stopPropagation();
        const me = e.currentTarget;
        if (cannot(me)) { status(me.title, "warn", 8000); return; }
        const lit = litOf(me.parentElement);
        const kept = keptOf(me.parentElement, all, on);
        onChange([...kept, ...(lit.includes(a.id) ? lit.filter((x) => x !== a.id) : [...lit, a.id])], me);
      };
      box.append(c);
    }
    if (opts.all) allChip(box, all, on, onChange, opts);
    opts.dress?.(box);
    return box;
  }

  // the agents any item of a list is on for, read once a take
  let usedAt = -1;
  const usedBy = new Map();
  function usedIn(key, of) {
    if (usedAt !== taken) { usedAt = taken; usedBy.clear(); }
    if (!usedBy.has(key)) usedBy.set(key, new Set(of()));
    return usedBy.get(key);
  }
  const listUsed = (list) => usedIn(list, () => (lib[list] || []).flatMap((x) => x.agents || []));
  // A sheet's agent pick (adding a server or skills, editing one) has the
  // chips and All its list's rows have: an agent on for any item of the
  // list is shown, not one chip and +n (ggbr on Discord, Magpie Image's
  // sheet). The box keeps its one change, so a +n opened stays open as the
  // chips are drawn again on each click.
  function sheetPick(box, list, set) {
    if (!box._pick) {
      box._pick = (next) => set(next);
      box._pick.used = () => listUsed(list);
    }
    return box._pick;
  }

  // a hand's chips before any waits behind +n: one an agent, or its twins,
  // or its profiles (fams)
  function handOf(all, fams) {
    const shown = [], made = new Set(), twins = twinGroups(all);
    for (const a of all) {
      const f = familyOf(a.id), tw = twins.get(a.id);
      if (tw) { if (!made.has(tw)) { made.add(tw); shown.push({ twins: tw }); } }
      else if (!fams.has(f)) shown.push({ a });
      else if (!made.has(f)) { made.add(f); shown.push({ family: f, members: fams.get(f) }); }
    }
    return shown;
  }

  // Twins shown together, each a group of all its twins: not one asleep
  // or gone, whose chip says so on its own.
  function twinGroups(all) {
    const by = new Map();
    for (const a of all) {
      if (!a.twins?.length || by.has(a.id) || a.gone || a.unseen || a.asleep) continue;
      const g = [a, ...a.twins.map((id) => all.find((x) => x.id === id)).filter((x) => x && !x.gone && !x.unseen && !x.asleep && !by.has(x.id))];
      if (g.length > 1) for (const x of g) by.set(x.id, g);
    }
    return by;
  }
  // Twins' one chip, named for the shortest of their names (Antigravity,
  // not Antigravity CLI): a click gives the item to all of them, or takes
  // it from all of them.
  function twinChip(ms, i, count, all, on, onChange, opts) {
    const main = ms.reduce((m, a) => (a.name.length < m.name.length ? a : m));
    const ids = ms.map((a) => a.id);
    const always = ms.map((a) => opts.always?.(a)).find(Boolean) || "";
    const c = el("button", "lib-ag twins" + (always ? " always" : ""));
    c.dataset.members = ids.join("\t");
    c.dataset.fixed = always ? c.dataset.members : "";
    c.style.setProperty("--k", count - 1 - i);
    c.append(agentIcon(main.icon));
    if (opts.names) c.append(el("span", "n", main.name));
    paintProfiles(c, always ? [] : ids.filter((id) => on.includes(id)));
    const has = c.classList.contains("on");
    const problem = !always && ms.map((a) => opts.problems?.[a.id]).find(Boolean);
    const blocked = always || ms.map((a) => opts.blocked?.(a)).find(Boolean);
    let tip = has ? t("{agent} has it — click to take it away", { agent: main.name }) : t("Give it to {agent}", { agent: main.name });
    if (problem) { c.classList.add("warn"); tip = main.name + ": " + problem; }
    if (blocked) { c.classList.add("blocked"); c.setAttribute("aria-disabled", "true"); tip = blocked; }
    c.title = tip + "\n" + t("{agents} read the same files: this one switch is for all of them", { agents: ms.map((a) => a.name).join(", ") });
    c.onclick = (e) => {
      e.stopPropagation();
      const me = e.currentTarget;
      if (cannot(me)) { status(me.title, "warn", 8000); return; }
      const lit = litOf(me.parentElement);
      const kept = keptOf(me.parentElement, all, on);
      const off = memberOn(me).length > 0;
      onChange([...kept, ...(off ? lit.filter((x) => !ids.includes(x)) : [...new Set([...lit, ...ids])])], me);
    };
    return c;
  }

  // The agent a profile belongs to: hermes#coder and hermes are Hermes,
  // omp#work@wsl:Ubuntu and omp@wsl:Ubuntu are omp in that distro.
  const familyOf = (id) => id.replace(/#[^@]*/, "");
  // Three or more of an agent's own and its profiles are one chip; fewer
  // fit the row as they are.
  function profileFamilies(all) {
    const by = new Map();
    for (const a of all) {
      const f = familyOf(a.id);
      if (!by.has(f)) by.set(f, []);
      by.get(f).push(a);
    }
    for (const [f, ms] of [...by]) if (ms.length < 3 || !ms.some((a) => a.id !== f)) by.delete(f);
    return by;
  }
  // The agents a chip stands for: its own, or the profiles of a group.
  const idsOf = (x) => x.dataset.members ? x.dataset.members.split("\t") : x.dataset.agent ? [x.dataset.agent] : [];
  const isChip = (x) => !!(x.dataset.agent || x.dataset.members);
  const memberOn = (x) => x.dataset.members ? (x.dataset.lit ? x.dataset.lit.split("\t") : []) : x.getAttribute("aria-pressed") === "true" ? [x.dataset.agent] : [];
  // A group's chip: lit when any profile has the item, dashed while only
  // some do, with how many in the corner.
  function paintProfiles(c, lit) {
    const n = lit.length, total = idsOf(c).length - (c.dataset.fixed ? c.dataset.fixed.split("\t").length : 0);
    c.dataset.lit = lit.join("\t");
    const has = n > 0 || !!c.dataset.fixed;
    c.classList.toggle("on", has);
    c.classList.toggle("some", n > 0 && n < total);
    c.setAttribute("aria-pressed", has ? "true" : "false");
    const k = c.querySelector(":scope > .cnt");
    if (k) k.textContent = n + (c.dataset.fixed ? c.dataset.fixed.split("\t").length : 0) || "";
  }
  function profileChip(g, i, count, all, on, onChange, opts) {
    const ms = g.members, main = ms.find((a) => a.id === g.family) || ms[0];
    const always = new Map(ms.map((a) => [a.id, opts.always?.(a) || ""]).filter(([, w]) => w));
    const fixed = ms.filter((a) => always.has(a.id) || a.unseen).map((a) => a.id);
    const lit = ms.filter((a) => on.includes(a.id) && !fixed.includes(a.id)).map((a) => a.id);
    const name = main.id === g.family ? main.name : main.name.split(" · ")[0];
    const c = el("button", "lib-ag profiles");
    c.dataset.members = ms.map((a) => a.id).join("\t");
    c.dataset.fixed = fixed.join("\t");
    c.style.setProperty("--k", count - 1 - i);
    c.append(agentIcon(main.icon));
    if (opts.names) c.append(el("span", "n", name));
    c.append(el("span", "cnt"));
    paintProfiles(c, lit);
    const problems = ms.filter((a) => opts.problems?.[a.id]);
    if (problems.length) c.classList.add("warn");
    c.setAttribute("aria-haspopup", "menu");
    c.title = problems.length ? name + ": " + problems.map((a) => a.name + ": " + opts.problems[a.id]).join("\n") : name;
    c.onclick = (e) => {
      e.stopPropagation();
      const me = e.currentTarget;
      const pick = ms.filter((a) => !fixed.includes(a.id) && !opts.blocked?.(a));
      const stuck = ms.filter((a) => !fixed.includes(a.id) && opts.blocked?.(a) && memberOn(me).includes(a.id)).map((a) => a.id);
      const menu = [{ v: "\x00" + g.family, group: pick.map((a) => a.id), name, literalName: true, note: "" },
        ...pick.map((a) => ({ v: a.id, name: a.name, literalName: true, note: "", title: opts.problems?.[a.id] || "" }))];
      openProtoMenu(me, menu, memberOn(me).filter((id) => !stuck.includes(id)), (next) => {
        const now = [...stuck, ...next.filter((id) => pick.some((a) => a.id === id))];
        paintProfiles(me, now);
        const litAll = litOf(me.parentElement);
        onChange([...keptOf(me.parentElement, all, on), ...litAll], me);
      }, name, "", "left", true);
    };
    return c;
  }

  // cannot says a chip's agent can't be given the item, or has it whatever
  // is ticked: a click says why rather than switching it
  const cannot = (c) => c.getAttribute("aria-disabled") === "true";

  // The agents a row's chips have lit by a click: not one lit because it
  // has the item whatever is ticked.
  function litOf(box) {
    return [...box.children].filter((x) => isChip(x) && !x.classList.contains("always") && !x.classList.contains("unseen")).flatMap(memberOn);
  }
  // What a click leaves as it was: an agent not shown, one that has the
  // item whatever is ticked, whose chip can't be clicked, and one in a
  // stopped distro magpie can't show the ticks of (unseen).
  function keptOf(box, all, on) {
    const fixed = [...box.children].filter((x) => x.classList.contains("always") || x.classList.contains("unseen")).map((x) => x.dataset.agent)
      .concat([...box.children].flatMap((x) => x.dataset.fixed ? x.dataset.fixed.split("\t") : []));
    return on.filter((id) => !all.some((x) => x.id === id) || fixed.includes(id));
  }

  // All, ahead of a row's chips: one click gives the item to every agent
  // shown that can take it (not those a chip is greyed out for: no SSE, no
  // remote server), and when they all have it, takes it from every one.
  // An agent not shown keeps what it has, as with a chip. The pickers that
  // choose the agents before an item is added (installing skills, adding or
  // bringing in servers) have it too (#1531): most start with every agent
  // lit, and one agent alone was a click on each of the others.
  function allChip(box, all, on, onChange, opts = {}) {
    const can = [...box.children].filter((c) => isChip(c) && !cannot(c) && !c.classList.contains("gone")).flatMap((c) => c.dataset.members ? idsOf(c).filter((id) => !c.dataset.fixed?.split("\t").includes(id) && !opts.blocked?.(all.find((a) => a.id === id))) : [c.dataset.agent]);
    if (can.length < 2) return;
    const c = el("button", "lib-ag all", t("All"));
    c.dataset.all = "1";
    c.onclick = (e) => {
      e.stopPropagation();
      const me = e.currentTarget;
      const lit = litOf(me.parentElement);
      const kept = keptOf(me.parentElement, all, on);
      onChange(can.every((id) => lit.includes(id)) ? kept : [...new Set([...kept, ...lit, ...can])], me);
    };
    box.prepend(c);
    paintAll(box);
  }
  // the All chip shows whether every agent that can take the item has it
  function paintAll(box) {
    const c = box.querySelector(":scope > .lib-ag.all");
    if (!c) return;
    const can = [...box.children].filter((x) => x.dataset.agent && !cannot(x) && !x.classList.contains("gone"));
    const groups = [...box.children].filter((x) => x.dataset.members);
    const n = can.length + groups.reduce((k, g) => k + idsOf(g).length - (g.dataset.fixed ? g.dataset.fixed.split("\t").length : 0), 0);
    const full = can.every((x) => x.getAttribute("aria-pressed") === "true") && groups.every((g) => g.dataset.lit.split("\t").filter(Boolean).length === idsOf(g).length - (g.dataset.fixed ? g.dataset.fixed.split("\t").length : 0));
    c.classList.toggle("on", full);
    c.setAttribute("aria-pressed", full ? "true" : "false");
    c.title = full ? t("Every agent that can take it has it — click to take it from all {n}", { n }) : t("Give it to all {n} agents that can take it", { n });
  }

  // A row's chips switched in place: the page isn't drawn again, which
  // lost the chips' hover (they folded back together and spread again under
  // the pointer) and blinked their icons (#69). The chip shows the click at
  // once and the next click needn't wait: a row writes one list at a time,
  // and clicks made meanwhile are sent together once it's answered, so the
  // last click is what the agents end up with. What magpie wrote is then
  // painted onto the same buttons — or, when it couldn't, what it has, which
  // takes back the clicks it refused. Nothing else on the page is drawn
  // again for it: the rest is drawn from the new answer when the page next is.
  const writing = new Map(); // path + name → { list, name, want, box } while a row's agents are written
  let refused = 0;           // when a row's write last failed, whose error another row's "Written" doesn't cover
  function chipsChange(path, name, list, rowOf) {
    const go = async (next, c) => {
      // All lights or darkens every chip of the row, a chip only itself
      const every = !!c.dataset.all;
      for (const x of every ? [...c.parentElement.children].filter((y) => isChip(y) && !y.classList.contains("always")) : [c]) {
        if (x.dataset.members) {
          paintProfiles(x, idsOf(x).filter((id) => next.includes(id) && !x.dataset.fixed?.split("\t").includes(id)));
          continue;
        }
        const on = next.includes(x.dataset.agent);
        x.classList.toggle("on", on);
        if (on || x === c) x.classList.remove("via");
        x.setAttribute("aria-pressed", on ? "true" : "false");
      }
      paintAll(c.parentElement);
      const key = path + "\n" + name;
      const w = writing.get(key);
      if (w) { w.want = next; w.box = c.parentElement; w.every = every; take(lib); return; }
      const me = { list, name, want: next, box: c.parentElement, every };
      writing.set(key, me);
      take(lib);
      let sent = null, failed = false;
      try {
        // clicks that came back to what was sent aren't sent again
        const same = () => [...sent].sort().join() === [...me.want].sort().join();
        while (!sent || !same()) {
          sent = me.want;
          const v = await api("library/" + path, { name, agents: sent });
          take(v);
          if (same() && me.every && Date.now() - refused > 6000) { reportAll(v, me); continue; }
          if (same() && Date.now() - refused > 6000) report(v.result, null, sent);
        }
      } catch (e) {
        failed = true;
        refused = Date.now();
        status(e.message, "err", 6000);
      }
      writing.delete(key);
      syncProblems();
      // the page held the clicks: what magpie really has is read again
      if (failed) await api("library").then(take, () => {});
      const x = lib[list].find((y) => y.name === name);
      const fresh = x && rowOf(x).querySelector(":scope > .lib-agents");
      if (!me.box.isConnected) { if (failed) render(); } // drawn again meanwhile, from the clicks
      // a server turned off and given an agent is on again (Library.save):
      // its row goes up among those on, its switch with it
      else if (x && !x.hidden && me.box.closest(".lib-server.off")) render();
      else if (fresh && !morphChips(me.box, fresh)) me.box.replaceWith(fresh);
      if (list === "skills" && tab === "skills") {
        for (const card of page.querySelectorAll(".lib-project[data-dir]")) {
          const p = lib.projects.find((p) => p.dir === card.dataset.dir);
          if (p) card.replaceWith(projectCard(p, "skills"));
        }
      }
    };
    go.rows = true; // its chips are a row's: an agent's profiles go into one
    go.key = path + "\n" + name;
    go.used = () => listUsed(list);
    return go;
  }
  // What All did, said of the item: on for how many of the agents it went
  // to, and which of them couldn't be given it, and why.
  function reportAll(v, me) {
    const what = (me.list === "servers" ? "mcp:" : "skill:") + me.name;
    const shown = [...me.box.children].filter((x) => isChip(x) && !cannot(x)).flatMap((x) => idsOf(x).filter((id) => !x.dataset.fixed?.split("\t").includes(id)));
    const n = shown.filter((id) => me.want.includes(id)).length;
    const bad = (v.result?.problems || []).filter((p) => p.what === what && shown.includes(p.agent));
    if (!bad.length) {
      status(n ? t("{name} is on for all {n} agents", { name: me.name, n }) : t("{name} is off for every agent", { name: me.name }), "ok");
      return;
    }
    const p = bad[0];
    status((n ? t("{name} is on for {ok} of {n} agents", { name: me.name, ok: n - bad.length, n }) : t("{name} couldn't be taken from every agent", { name: me.name })) + " — "
      + t("{agent}: {error}", { agent: nameOf(p.agent), error: p.error }) + (bad.length > 1 ? " " + t("(and {n} more)", { n: bad.length - 1 }) : ""), "warn", 8000);
  }

  // take is the page as magpie answered it, with the rows still being
  // written kept as they were last clicked. A server or skill added,
  // removed or renamed changes what the market calls added (#300): one gone
  // from the library loses its mark at once, and the market is asked again.
  // What a change to the MCP servers alone answers with (library.ReadMCP):
  // reading the whole page again went through every agent's skill folders,
  // seconds of each Save on Windows (zysicyj on X). Every field of the MCP
  // tab's own is taken from it: the telemetry switch answers with this part
  // alone, and kept the page's old mcpNoTrack, so it never moved (ggbr on
  // Discord).
  const MCP_PART = ["agents", "servers", "foundServers", "projects", "mcpHub", "mcpNoTrack",
    "hubPath", "hubNote", "hubName", "hubAllTools", "hubCode", "hubFindsItself", "hubOnDemandOver", "hubOnDemandQuery"];
  function take(v) {
    // a rule renamed or removed, here or elsewhere, moves its share: the
    // tags ask again when next drawn. A change to the MCP servers alone
    // moves none
    if (v.part !== "mcp") libSharedAsked = false;
    // a part of the page, the rest kept as it is: the instructions' (#1624)
    // or the MCP servers'
    if (v.part) {
      const keys = MCP_PART, from = v.mcp;
      const p = { ...lib, problems: v.problems, result: v.result };
      for (const k of [...keys, "problems"]) {
        if (k !== "problems") p[k] = from[k];
        partAt[k] = taken + 1;
      }
      v = p;
    } else if (v !== lib) wholeAt = taken + 1; // lib taken again is no newer than it was
    // What the reader hid stays hidden while it still fails and nothing
    // else does: every change writes every agent again, so a file magpie
    // can't stat fails at each one (#3745). A failure not hidden brings the
    // card back whole, and an item written meanwhile is new when it fails
    // again. v.problems is everything that stands, whatever answered.
    const failing = new Set((v.problems || []).filter(failure).map(problemKey));
    for (const k of hid) if (!failing.has(k)) hid.delete(k);
    if ([...failing].some((k) => !hid.has(k))) hid.clear();
    const was = lib && shelf();
    lib = v;
    taken++;
    for (const w of writing.values()) {
      const x = lib[w.list].find((y) => y.name === w.name);
      if (x) x.agents = w.want;
    }
    if (!was || shelf() === was) return;
    for (const [kind, list] of [["mcp", lib.servers], ["skills", lib.skills]]) {
      const m = market[kind];
      if (!m.items) continue;
      const names = new Set((list || []).map((x) => x.name));
      for (const x of m.items) if (x.have && !names.has(x.have)) x.have = "";
      drawMarket(kind);
      fetchMarket(kind);
    }
  }
  function morphChips(box, fresh) {
    const was = [...box.children], now = [...fresh.children];
    const key = (c) => c.dataset.agent || c.dataset.members || c.dataset.more;
    if (was.length !== now.length || was.some((c, i) => key(c) !== key(now[i]))) return false;
    was.forEach((c, i) => {
      const n = now[i];
      if (n.dataset.members) { c.dataset.lit = n.dataset.lit; c.dataset.fixed = n.dataset.fixed; c.querySelector(":scope > .cnt")?.replaceWith(n.querySelector(":scope > .cnt").cloneNode(true)); }
      c.className = n.className;
      c.title = n.title;
      if (cannot(n)) c.setAttribute("aria-disabled", "true"); else c.removeAttribute("aria-disabled");
      c.setAttribute("aria-pressed", n.getAttribute("aria-pressed"));
      c.onclick = n.onclick;
    });
    return true;
  }

  // ---------- loading and changing ----------

  // quiet is a read on coming back to the window: the page is drawn again
  // only when the library changed meanwhile, so a click that brings the
  // window forward doesn't redraw what it clicked on.
  // The first read is a glance: the page but for the skills the agents
  // have of their own and which copies are out of date, which take reading
  // their skill folders through, and on a machine with many big skills
  // that took minutes before anything showed (0day404, #541). It is drawn
  // at once, and the whole page after it; only the Skills tab shows what
  // the glance left out, so the others aren't drawn again for it.
  async function load(quiet) {
    let glanced = false;
    if (!lib) {
      renderLoading();
      const at = taken;
      try {
        const g = await api("library?glance=1");
        if (!lib && taken === at) {
          take(g);
          glanced = true;
          render();
        }
      } catch {}
    }
    try {
      const at = taken;
      const v = await api("library");
      // a change answered meanwhile, with the library as it is after it;
      // one answered with a part of it, newer than this read in that part
      if (taken !== at) {
        if (wholeAt > at) return;
        for (const k of Object.keys(partAt)) if (partAt[k] > at) v[k] = lib[k];
      }
      const was = lib && seen(lib);
      take(v);
      if (glanced && tab !== "skills") return;
      if ((quiet === true || glanced) && seen(lib) === was) return;
      if (quiet === "open" && seen(lib) === was && page.querySelector(":scope > .lib-body")) return;
      render();
    } catch (e) {
      status(e.message, "err");
    }
  }
  // the library as the page shows it: what a change did is said once, not shown
  const seen = (v) => JSON.stringify({ ...v, result: undefined });

  // Every change answers with the page as it is after it, and what it did;
  // one to the instructions with them alone, the rest kept as it is (#1624).
  // One change is on its way at a time: while it is, the page's buttons
  // can't be pressed and the one pressed says it is saving, so a second
  // click doesn't make or remove a set twice (Hipple, #1624: a minute a
  // click with nothing to show for it).
  let changing = false;
  async function change(path, body, done, settled) {
    if (changing) return false;
    changing = true;
    const ev = window.event;
    const pressed = ev?.type === "click" && ev.target?.closest?.("button:not(.lib-switch):not(.lib-route)");
    // a download's × stays: it stops what is fetched beside the change
    const held = [...document.querySelectorAll("#view-library button, #modal.lib button")].filter((b) => !b.disabled && !b.closest(".lib-dl"));
    for (const b of held) b.disabled = true;
    page.setAttribute("aria-busy", "true");
    if (pressed && pressed.textContent.trim()) saving(pressed, t("Saving…"));
    status(t("Saving…"), "", 120000);
    let ok = false;
    try {
      const v = await api("library/" + path, body);
      take(v);
      status(""); // what it did, said next, or nothing for one that says nothing
      report(v.result, done, null, settled);
      ok = true;
      return true;
    } catch (e) {
      status(e.message, "err", 6000);
      return false;
    } finally {
      changing = false;
      page.removeAttribute("aria-busy");
      for (const b of held) b.disabled = false;
      if (pressed) doneSaving(pressed);
      if (ok) render();
    }
  }
  // given, for a row's agent chips, is the agents that have it now: an
  // agent written that isn't one of them had it taken out (#332).
  // settled, for the warning's own skills, is the agents settled: the
  // others' own skills, still in the warning, aren't said again in place
  // of what was done (zysicyj on X: each of ten clicks told of the rest)
  function report(res, done, given, settled) {
    if (!res) return;
    // as done or failed (スライム on Discord)
    if (res.gone?.length) {
      status(goneSaid(res.gone), "warn", 10000);
      return;
    }
    // skills installed together (lc on Discord): those the library had
    // already, and those left out because another by that name is in the
    // way, are named, beside how many were installed
    const had = res.had || [], skipped = res.skipped || [], linked = res.linked || [];
    if (had.length || skipped.length || linked.length) {
      const n = res.installed?.length || 0, parts = [];
      if (n) parts.push(n === 1 ? t("1 skill installed") : t("{n} skills installed", { n }));
      // a skill from a folder, linked to the one installed (skill_link.go)
      if (linked.length) parts.push(t("updates from GitHub now: {names}", { names: linked.join(", ") }));
      if (res.linkedKept?.length) parts.push(t("files of their own kept with the backups: {names}", { names: res.linkedKept.join(", ") }));
      if (had.length) parts.push(t("already in the library: {names}", { names: had.join(", ") }));
      for (const p of skipped) parts.push(t("{name} skipped: {error}", { name: p.what.replace(/^skill:/, ""), error: p.error }));
      status(parts.join(" · "), skipped.length ? "warn" : "ok", skipped.length ? 12000 : 6000);
      return;
    }
    const told = (res.problems || []).filter((p) => !settled || failure(p) || settled.includes(p.agent));
    if (told.length) {
      const p = told[0];
      status(t("{agent}: {error}", { agent: tilde(nameOf(p.agent)), error: p.error }) + (told.length > 1 ? " " + t("(and {n} more)", { n: told.length - 1 }) : ""), "warn", 8000);
      return;
    }
    const n = res.changed?.length || 0;
    const out = given ? (res.changed || []).filter((id) => !given.includes(id)).length : 0;
    if (done) status(typeof done === "function" ? done(res) : done, "ok");
    else if (out && out === n) status(n === 1 ? t("Removed from {agent}", { agent: nameOf(res.changed[0]) }) : t("Removed from {n} agents", { n }), "ok");
    else if (out) status(t("{n} agents updated", { n }), "ok");
    else if (n) status(n === 1 ? t("Written to {agent}", { agent: nameOf(res.changed[0]) }) : t("Written to {n} agents", { n }), "ok");
    else status(t("Saved — the agents already had it"), "ok");
  }

  // What the last change couldn't write, whole: a chip's amber dot holds
  // only its own item's, so an agent's instructions, its MCP file, a
  // project or a skill that wouldn't update were said once in a toast
  // ("see Library") and shown nowhere.
  // Each is listed on the tab it is about; another tab says only how many
  // wait where, with a button to go there: Claude Desktop's own skills
  // listed one by one on the MCP servers tab read as duplicated servers
  // (#1896). An agent's own skills in the library's way are one row for
  // the agent, settled together, not a write that failed: Try again, which
  // can't change them, is offered only beside a write that did fail.
  function problemsCard() {
    // the write failures the reader hid are left out while they are all
    // that fails; an agent's own skills, still to settle, stay
    const all = lib.problems || [];
    const quiet = all.some(failure) && all.filter(failure).every((p) => hid.has(problemKey(p)));
    const list = quiet ? all.filter((p) => !failure(p)) : all;
    if (!list.length) return null;
    const here = list.filter((p) => !problemTab(p.what) || problemTab(p.what) === tab);
    const away = {};
    for (const p of list) if (!here.includes(p)) away[problemTab(p.what)] = (away[problemTab(p.what)] || 0) + 1;
    const owns = new Map(); // agent → its own skills by the library's names
    const rest = [];
    for (const p of here) {
      if (!failure(p)) {
        if (!owns.has(p.agent)) owns.set(p.agent, []);
        owns.get(p.agent).push(p.what.slice("skill:".length));
      } else rest.push(p);
    }
    const card = el("div", "lib-problems");
    card.setAttribute("role", "status");
    const ttl = el("div", "lib-problems-head");
    const failed = rest.length || list.some((p) => !here.includes(p) && failure(p));
    ttl.append(el("span", "lib-problems-dot"), el("b", "", failed ? t("Some of the Library couldn't be written") : t("Some agents have skills of their own by the library's names")));
    if (failed) {
      const again = button(t("Try again"), "action", () => change("all/sync", {}));
      again.title = t("Writes the library into every agent again");
      // the reader who can't mend it here, or won't now, puts it away; a
      // change's toast still says what failed, and something new that
      // can't be written brings it back (#3745)
      const hide = button("", "lib-x", () => hideFailed(card));
      hide.append(svg("M4.5 4.5l7 7M11.5 4.5l-7 7", 11, 1.6));
      hide.title = t("Hide until something new can't be written");
      ttl.append(again, hide);
    } else if (owns.size > 1) {
      // every agent's settled the same way at once, one write for them all
      // (zysicyj on X: ten agents of forty each, a click each); Claude
      // Desktop's own are only ever kept. Two buttons, as on each agent's
      // line: behind a menu called All agents they read as a filter
      // (aromxLee on X)
      const own = Object.fromEntries(owns);
      const ids = [...owns.keys()], taking = ids.filter((id) => id !== "claude-desktop");
      const all = el("div", "lib-problems-all");
      if (taking.length) all.append(button(t("Use the library's for all"), "action", () => change("skills/use-library-all", { own }, t("Every agent listed has the library's skills now; their own are kept with the backups"), taking)));
      all.append(button(t("Keep each agent's own"), "action", () => change("skills/keep-own-all", { own }, t("Every agent listed keeps its own skills"), ids)));
      for (const b of all.children) b.title = t("For every agent listed");
      ttl.append(all);
    }
    card.append(ttl);
    const ul = el("ul");
    for (const p of rest) {
      const li = el("li");
      const who = p.what.startsWith("project:") ? tilde(p.agent) : p.agent ? nameOf(p.agent) : "";
      if (who) li.append(el("b", "", who), el("span", "lib-problems-sep", " · "));
      li.append(el("span", "", problemWhat(p.what)), el("span", "lib-problems-err", p.error));
      ul.append(li);
    }
    // an agent's own skills in the library's way are settled right here:
    // the library's in their place (the agent's kept aside), or the agent's
    for (const [id, names] of owns) {
      const li = el("li", "lib-problems-own");
      const who = nameOf(id), name = names.join(", ");
      const one = names.length === 1;
      li.append(el("b", "", who), el("span", "lib-problems-sep", " · "), el("span", "", one ? t("Skill {name}", { name }) : t("Skills {names}", { names: name })));
      // Claude Desktop's are Anthropic's built in or made in Desktop, listed
      // in its manifest: kept, never put aside for the library's
      const desktop = id === "claude-desktop";
      li.append(el("span", "lib-problems-err", desktop
        ? (one ? t("Claude Desktop has its own {name}, so it doesn't get the library's", { name }) : t("Claude Desktop has its own of these, so it doesn't get the library's"))
        : (one ? t("{agent} has a skill of its own called {name}, not the same as the library's", { agent: who, name }) : t("{agent} has skills of its own by these names, not the same as the library's", { agent: who }))));
      const body = one ? { name: names[0], agent: id } : { names, agent: id };
      const fix = el("div", "lib-problems-fix");
      if (!desktop) {
        const use = button(t("Use the library's"), "action", () => change("skills/use-library", body, one ? t("{agent} has the library's {name} now; its own is kept with the backups", { agent: who, name }) : t("{agent} has the library's {names} now; its own are kept with the backups", { agent: who, names: name }), [id]));
        use.title = one ? t("Sets {agent}'s own {name} aside with the backups and gives it the library's in its place", { agent: who, name }) : t("Sets {agent}'s own {names} aside with the backups and gives it the library's in their place", { agent: who, names: name });
        fix.append(use);
      }
      const keep = button(t("Keep {agent}'s", { agent: who }), "action", () => change("skills/keep-own", body, one ? t("{agent} keeps its own {name}", { agent: who, name }) : t("{agent} keeps its own {names}", { agent: who, names: name }), [id]));
      keep.title = one ? t("{agent} keeps its own {name}, and the library no longer gives it this skill", { agent: who, name }) : t("{agent} keeps its own {names}, and the library no longer gives it these skills", { agent: who, names: name });
      fix.append(keep);
      li.append(fix);
      ul.append(li);
    }
    if (ul.childElementCount) card.append(ul);
    const tabNames = { mcp: t("MCP servers"), skills: t("Skills") };
    const others = Object.keys(away).filter((k) => k in tabNames && shownTabs().some(([id]) => id === k));
    if (others.length) {
      const more = el("div", "lib-problems-away");
      for (const k of others) {
        const go = button(t("{tab}: {n} more", { n: away[k], tab: tabNames[k] }), "action", () => openTab(k));
        go.dataset.tab = k;
        more.append(go);
      }
      card.append(more);
    }
    return card;
  }
  // a write that failed, as against an agent's own skill in the library's
  // way, which is the agent's to settle
  function failure(p) {
    return !(p.own && p.what.startsWith("skill:") && p.agent);
  }
  // a failure is the same from one sync to the next by its agent and its
  // item: the error can name a temp file new at each write (edit.WriteAtomic)
  function problemKey(p) {
    return p.agent + "\n" + p.what;
  }
  function hideFailed(card) {
    const focused = card.contains(document.activeElement);
    for (const p of lib.problems || []) if (failure(p)) hid.add(problemKey(p));
    // the view keeps its scroll, as render keeps it for Try again:
    // Chromium's scroll anchoring would move it as the card goes
    const top = page.scrollTop;
    syncProblems();
    page.scrollTop = top;
    // the keyboard's place: the card's next button, or the tab open
    if (focused) (page.querySelector(":scope > .lib-problems button") || page.querySelector(".lib-tabs .opt.on"))?.focus({ preventScroll: true });
  }
  // the tab a problem is about; "" is one shown on every tab
  function problemTab(what) {
    return { mcp: "mcp", skill: "skills", skills: "skills", project: "skills" }[what.split(":")[0]] || "";
  }
  function problemWhat(what) {
    const [kind, ...rest] = what.split(":");
    const name = rest.join(":");
    if (kind === "mcp") return name ? t("MCP server {name}", { name }) : t("MCP servers");
    if (kind === "skill") return t("Skill {name}", { name });
    if (kind === "project") return name ? t("Skill {name}", { name }) : t("The project");
    return what;
  }
  const fileProblem = (agent, what) => (lib.problems || []).filter((p) => p.agent === agent && p.what === what).map((p) => p.error).join("\n");
  function fileMark(problem) {
    const mark = el("span", "lib-filemark");
    mark.title = problem;
    mark.setAttribute("role", "img");
    mark.setAttribute("aria-label", t("Not written") + ": " + problem);
    return mark;
  }
  // a chip's write changes the list without drawing the page again: the
  // card is put right in place (the chip clicked is held where it is on the
  // screen by app.js, as for any click)
  function syncProblems() {
    page.querySelector(".lib-mcpfiles")?.replaceWith(mcpFileProblems());
    const was = page.querySelector(":scope > .lib-problems");
    const card = problemsCard();
    if (!was && !card) return;
    if (was && card && was.textContent === card.textContent) return;
    if (was && card) was.replaceWith(card);
    else if (was) was.remove();
    else page.querySelector(":scope > .lib-head")?.after(card);
  }

  // Until the library comes, the page is drawn as it will be: the real tabs
  // (one can be picked already) and, for the tab open, its rows in outline,
  // so nothing moves when they're filled in. The outline shows only if the
  // wait is long enough to see it.
  function renderLoading() {
    page.replaceChildren();
    shown = "";
    page.append(libHead(null, tab), skeleton(tab));
  }

  function skeleton(which) {
    const box = el("div", "lib-body lib-skel");
    box.setAttribute("aria-busy", "true");
    const bar = (w, h, cls = "") => {
      const b = el("span", "skeleton " + cls);
      b.style.cssText = `width:${w};height:${h}px`;
      return b;
    };
    // name and path lengths vary, as they will
    const widths = [[34, 46], [22, 40], [30, 52], [26, 38], [38, 44], [20, 36], [28, 48]];
    const rows = (n, sw) => {
      const list = el("div", "list lib-list");
      for (let i = 0; i < n; i++) {
        const [a, b] = widths[i % widths.length];
        const row = el("div", "row lib-row");
        const who = el("div", "who");
        who.append(bar(a + "%", 10), bar(b + "%", 8));
        row.append(bar("26px", 26, "lib-sk-icon"), who, el("span", "grow"));
        if (sw) row.append(bar("34px", 20, "lib-sk-switch"));
        list.append(row);
      }
      return list;
    };
    const head = (w) => {
      const rh = el("div", "row-head");
      rh.append(bar(w, 8));
      return rh;
    };
    const intro = el("div", "lib-intro lib-sk-intro");
    intro.append(bar("min(520px, 80%)", 9));
    box.append(intro);
      box.append(rows(5, true));
    return box;
  }

  function openTab(id) {
    if (id !== "mcp" && id !== "skills") return;
    tab = id;
    try { localStorage.setItem("magpie.libTab", id); } catch {}
    if (!lib) return page.querySelector(":scope > .lib-skel")?.replaceWith(skeleton(id));
    render(); syncLists();
    if (id === "mcp") retryFailed(true, 10000);
  }

  function shownTabs(n = () => "") {
    return [
      ["mcp", t("MCP servers") + n("mcp")],
      ["skills", t("Skills") + n("skills")],
    ];
  }

  // the tabs and the Library folder; without the library yet (lib is null
  // while it loads) the tabs have no counts and the folder waits
  // the one drawn last is the one watched for its height (headRoom, #8669)
  let heldHead;
  function libHead(counts, on = tab) {
    const head = el("div", "lib-head");
    if (heldHead) headRoom.unobserve(heldHead);
    headRoom.observe(heldHead = head);
    const n = (k) => (counts?.[k] ? " · " + counts[k] : "");
    const tabs = segs(shownTabs(n), on, openTab);
    tabs.classList.add("lib-tabs");
    head.append(tabs);
    // the buttons keep together at the end, on a line of their own when the
    // window is too narrow for the tabs and them
    const acts = el("span", "lib-headacts");
    // The market sits under everything the tab lists, many screens down with
    // dozens of skills (#1348): the strip that stays at the top goes to it.
    if (lib && (tab === "mcp" || tab === "skills")) {
      const go = button("", "lib-discover", (e) => {
        const mk = page.querySelector(`.mk[data-market="${tab}"]`);
        if (!mk || !window.scrollOnPurpose?.(e, 1500)) return;
        // its heading just under the strip, however many lines that takes
        const top = mk.getBoundingClientRect().top - page.getBoundingClientRect().top + page.scrollTop - head.getBoundingClientRect().height - 8;
        page.scrollTo({ top, behavior: calm() ? "auto" : "smooth" });
        mk.querySelector("input")?.focus({ preventScroll: true });
      });
      go.append(glyph(GLYPH.search, "lib-mini"), el("span", "", t("Discover")));
      go.title = tab === "mcp" ? t("Go to the MCP servers you can add, under the list") : t("Go to the skills you can add, under the list");
      // a narrow window's title bar shows the icon alone (app.css
      // .tools-tight): the name stays the button's, not only its tooltip's
      go.setAttribute("aria-label", t("Discover"));
      acts.append(go);
    }
    const more = button("", "lib-more", () => lib && reveal(lib.dir));
    more.append(glyph(GLYPH.folder, "lib-mini"), el("span", "", t("Library folder")));
    more.setAttribute("aria-label", t("Library folder"));
    if (lib) more.title = tilde(lib.dir);
    else more.disabled = true;
    // magpie's backups beside it, on every tab: at the foot of a long
    // page they were hard to find (Dade on Discord: 备份在最底部)
    const back = button("", "lib-backups", () => lib && reveal(lib.backups));
    back.append(glyph(GLYPH.backup, "lib-mini"), el("span", "", t("Backups")));
    back.setAttribute("aria-label", t("Backups"));
    if (lib) back.title = t("magpie keeps a copy of every file before it writes it.") + "\n" + tilde(lib.backups);
    else back.disabled = true;
    acts.append(more, back);
    head.append(acts);
    return head;
  }

  // ---------- the page ----------

  function render() {
    if (!lib) return;
    const top = page.scrollTop;
    // a pick list (Find skills', a subagent's or a plugin's) where the
    // reader scrolled it: drawn anew it started at its top on each Select
    // all, poll or return to the window (cool_zjy on X)
    const picks = [...page.querySelectorAll(".lib-picks")].map((l) => l.scrollTop), picksIn = shown;
    const focus = document.activeElement?.dataset?.lib; // keep the caret where the reader is typing
    const caret = focus ? [document.activeElement.selectionStart, document.activeElement.selectionEnd] : null;
    const had = new Set([...page.querySelectorAll(".lib-detail[data-detail]")].map((d) => d.dataset.detail));
    const next = page;
    page.replaceChildren();
    const head = libHead({ mcp: lib.servers.length, skills: lib.skills.length });
    next.append(head);
    head.classList.toggle("stuck", top > 0);
    // what changed in a tab is drawn in place: only another tab (or the
    // first one after the skeleton) fades in
    const problems = problemsCard();
    if (problems) next.append(problems);
    let body = el("div", "lib-body" + (shown !== tab ? " enter" : ""));
    shown = tab;
    if (tab === "mcp") renderServers(body);
    else renderSkills(body);
    next.append(body);
    for (const n of body.querySelectorAll(".row-head .note")) if (!n.closest(".fold")) n.title = n.textContent;
    for (const d of page.querySelectorAll(".lib-detail[data-detail]")) if (had.has(d.dataset.detail)) d.classList.add("kept");
    page.scrollTop = top;
    if (tab === picksIn) page.querySelectorAll(".lib-picks").forEach((l, i) => { if (picks[i]) l.scrollTop = picks[i]; });
    syncLists(); // a long list's rows where the view is, before it's painted
    if (focus) {
      const e = page.querySelector(`[data-lib="${CSS.escape(focus)}"]`);
      if (e && e !== document.activeElement) { e.focus({ preventScroll: true }); if (caret && e.setSelectionRange) e.setSelectionRange(caret[0], caret[1]); }
    }
  }

  function empty(title, text, action) {
    const box = el("div", "lib-empty");
    box.append(el("b", "", title), el("p", "", text));
    if (action) box.append(action);
    return box;
  }

  function intro(text) { return el("p", "lib-intro", text); }

  // ---------- memory ----------

  let mcpMore = null;    // the MCP tab's Advanced fold, as the user left it
  let routerMore = false; // the skill router's Advanced fold, opened by the user
  let skillMore = null;  // the Skills tab's Advanced fold, as the user left it
  // a picker: the app's menu, never a <select>
  function menuButton(text, cls, onclick) {
    const b = el("button", "sess-pick lib-menu " + cls);
    b.type = "button";
    b.setAttribute("aria-haspopup", "menu");
    b.append(el("span", "", text), svg(CHEV, 11, 1.6));
    b.onclick = (e) => { e.stopPropagation(); onclick(e); };
    return b;
  }
  // the skill check (skillcheck.js), imported the first time a skill's
  // row, sheet or pick is drawn; f runs with it once it is here
  let checkLoad = null;
  const loadCheck = () => window.skillCheck ? Promise.resolve(window.skillCheck)
    : (checkLoad ||= import(new URL("plugins/library/skillcheck.js", document.baseURI).href).then(() => window.skillCheck, () => { checkLoad = null; return null; }));
  function withCheck(f) {
    if (window.skillCheck) return f(window.skillCheck);
    loadCheck().then((c) => c && f(c));
  }

  // ---------- some memories, picked, acted on at once ----------

  // ---------- RTK ----------

  // ---------- context-mode ----------

  // ---------- billion-context ----------

  // ---------- omp plugins ----------

  // ---------- Pi extensions ----------

  // ---------- instructions ----------

  // Measured at height auto, the textarea is short for a moment. What holds
  // it is held at its height meanwhile, so the page never is: a page gone
  // short has its view's scroll clamped by the browser, which no height put
  // back undoes, and an input method's every keystroke is an input (#2636:
  // the page jumped while a word was composed).
  function autosize(ta, min) {
    const fit = () => {
      const box = ta.parentElement, was = box?.style.minHeight;
      if (box) box.style.minHeight = box.offsetHeight + "px";
      ta.style.height = "auto";
      ta.style.height = Math.max(min, ta.scrollHeight + 2) + "px";
      if (box) box.style.minHeight = was;
    };
    ta.addEventListener("input", fit);
    requestAnimationFrame(fit); // and one drawn outside render()
  }

  function tag(text, kind, title) {
    const s = el("span", "lib-tag " + (kind || ""), text);
    if (title) s.title = title;
    return s;
  }
  // ---------- MCP servers ----------

  function serverLine(s) {
    if (s.transport === "stdio") return [s.command, ...(s.args || [])].map(quote).join(" ");
    return s.url;
  }
  // quote: an argument as this system's shell reads it, and words() reads
  // back. On Windows that is cmd's double quotes, and a \ is a path's, not an
  // escape: sh's 'C:\…\npx.cmd' read as quotes magpie had added to the
  // command (fremontdango on Discord), and a path typed as it is lost its \
  // and : on save (#2685).
  const WIN_LINE = /^Win/.test(navigator.platform);
  function quote(a) {
    if (WIN_LINE) return a && !/[\s"'&|<>^%]/.test(a) ? a : '"' + a.replace(/"/g, '""') + '"';
    return /^[\w@%+=:,./-]+$/.test(a) ? a : "'" + a.replace(/'/g, `'\\''`) + "'";
  }

  function sseBlocked(s) {
    return (a) => {
      if (a.remote && !inHub(s)) return t("{agent} is on another computer: it reaches only the servers that go through the router", { agent: a.name });
      if (remote(s) && a.commandsOnly) return t("{agent} runs only a server it starts as a command: it keeps remote ones in its own database, which magpie doesn't write", { agent: a.name });
      if (remote(s) && a.noRemote) return t("{agent} takes a remote server only while it is on magpie's gateway", { agent: a.name });
      // through the router the agent's own file holds nothing of the
      // server: magpie dials it and expands the variable itself
      if (throughHub(s, a)) return "";
      if (hubBlocked(s, a)) return a.name + ": " + hubBlocked(s, a);
      if (s.transport === "sse" && a.noSSE) return t("{agent} can't reach a server over SSE — only a command or streamable HTTP", { agent: a.name });
      // #1250: written there as it is, the agent would send the text
      // itself; written with the value, the token would be in its file
      return envRefs(s) && a.noEnvRefs ? t("{agent} can't read {ref} from its settings — given this server, the token would be written there as plain text", { agent: a.name, ref: "${NAME}" }) : "";
    };
  }
  // envRefs says whether the server's headers (remote) or environment
  // (command) reference a variable: ${NAME}, as the library writes one
  const envRef = /\$\{[A-Za-z_][A-Za-z0-9_]*\}/;
  const envRefs = (s) => Object.values((remote(s) ? s.headers : s.env) || {}).some((v) => envRef.test(v));
  // remote says whether the server is a URL
  const remote = (s) => s.transport === "http" || s.transport === "sse";
  // The router dials the server and expands references itself, so only
  // the router's HTTP entry has to fit the agent's own file
  const directReach = (s, a) => !(a.remote && !inHub(s)) && !(remote(s) && a.noRemote) && !(s.transport === "sse" && a.noSSE) && !(envRefs(s) && a.noEnvRefs);
  const hubBlocked = (s, a) => {
    if (!a || directReach(s, a) || !lib.mcpHub || !inHub(s, a) || a.noRemote || !a.hub || a.hub === "on") return "";
    return { own: t("It has a server called magpie of its own, which magpie leaves as it is"), taken: t("A server in the library is called magpie: give it another name to connect"), unreadable: t("The MCP config could not be read") }[a.hub] || t("It keeps each server's own entry");
  };
  const throughHub = (s, a) => !!lib.mcpHub && inHub(s, a) && !a.noRemote && (!a.hub || a.hub === "on");
  const reaches = (s) => (a) => !a || throughHub(s, a) || directReach(s, a);

  let serversOffFolded = true; // the servers turned off, folded below the ones on
  try { serversOffFolded = localStorage.getItem("magpie.offServersOpen") !== "1"; } catch {}
  function renderServers(body) {
    body.append(intro(agentless()
      ? t("Add the servers other apps should reach, and turn on the MCP router: they connect at its address, from another computer with a gateway key.")
      : t("Add a server once and switch it on for the agents that should have it — magpie writes it into each one's config in the shape that agent reads.")));
    const all = mcpAgents();
    pickingFor("servers", lib.servers);
    // the router first, over the list (the owner, 11-21: at the list's
    // foot nobody found it), and always, with no server too: a row that
    // comes and goes reads as no such feature (the owner, 11-23)
    body.append(...hubPart());
    queueMicrotask(loadWeekCalls);
    body.append(mcpFileProblems());
    if (!lib.servers.length) {
      const add = button(t("＋ Add a server"), "action", () => editServer(null));
      body.append(empty(t("No servers in the library yet"), lib.foundServers.length && !agentless() ? t("Add one, or bring in those your agents already have, below.") : t("Paste a server's JSON from its README, or fill it in."), add));
    } else {
      const list = el("div", "list lib-list");
      // turned off, they fold away below the ones on, as Providers' do
      // (hzlxb on X), folded at first and remembered; while picking, the
      // fold stays open, for every server picked to be in sight
      const offList = el("div", "list lib-list lib-offlist");
      offList.id = "lib-offServers";
      const offHead = el("div", "row-head off-head lib-offhead");
      const fold = el("button", "fold");
      fold.type = "button";
      fold.setAttribute("aria-controls", offList.id);
      const offCount = el("span", "note");
      fold.append(el("span", "label", t("Servers turned off")), offCount, svg(CHEV_R, 11, 1.6));
      offHead.append(fold);
      const syncFold = () => {
        const offs = offList.childElementCount, open = !!picking || !serversOffFolded;
        offHead.hidden = !offs;
        list.hidden = offs > 0 && !list.childElementCount;
        offList.hidden = !offs || !open;
        offCount.textContent = offs || "";
        fold.disabled = !!picking;
        fold.setAttribute("aria-expanded", String(open));
        fold.title = t(open ? "Fold the servers turned off away" : "Show the servers turned off");
      };
      const scanHint = el("div", "lib-scanlisthint-wrap");
      scanHint.hidden = true;
      const syncScanHint = () => {
        if (picking) { scanHint.replaceChildren(); scanHint.hidden = true; return; }
        const names = lib.servers.filter((s) => !s.bridge && (!s.hidden || !serversOffFolded)).map((s) => s.name);
        if (names.length) withCheck((c) => c.server.listHint(lib, scanHint, names));
        else { scanHint.replaceChildren(); scanHint.hidden = true; }
      };
      fold.onclick = (e) => {
        e.stopPropagation();
        serversOffFolded = !serversOffFolded;
        try { localStorage.setItem("magpie.offServersOpen", serversOffFolded ? "0" : "1"); } catch {}
        syncFold();
        syncScanHint();
      };
      // in the order the reader picked (#481), A→Z till then
      const fill = () => {
        const sorted = [...lib.servers].sort(byName(sortOf("libServers")));
        for (const [section, hidden] of [[list, false], [offList, true]]) {
          const rows = sorted.filter((server) => !!server.hidden === hidden).map((server) => serverRow(server, all));
          section._mcpAgentCount = rows.reduce((count, row) => {
            const chips = row.querySelector(":scope > .lib-agents");
            return Math.max(count, Number(chips?.style.getPropertyValue("--lib-agent-count") || 0));
          }, 0);
          section.style.setProperty("--lib-mcp-count", section._mcpAgentCount);
          section.replaceChildren(...rows);
        }
        syncFold();
      };
      // one heading over the list, with what the skills' has (#1027): the
      // order, Select, every server on or off for every agent shown, one
      // agent's (#475, or out of a hidden one) and every server out
      const many = lib.servers.length > 1, by = byAgentRows("servers").length;
      if (many || by) {
        const rh = el("div", "row-head lib-serverhead");
        rh.append(el("span", "label", t("In the library")), el("span", "grow"));
        if (many) rh.append(sortBy("libServers", NAME_SORTS, fill));
        // the rest under ⋯, as the skills' (ryanpascal on Discord)
        if (many && all.length) rh.append(pickButton("servers"));
        rh.append(barMore([
          ...many && all.length ? everyButtons("servers", all).map((b) => [b, GLYPH.power]) : [],
          by && [byAgentButton("servers"), GLYPH.person],
          null,
          many && [removeEveryButton("servers"), GLYPH.trash],
        ]));
        body.append(rh);
      }
      fill();
      body.append(scanHint, list, offHead, offList);
      syncScanHint();
      if (picking) body.append(pickBar(all));
      const after = el("div", "after-list");
      after.append(button(t("＋ Add server"), "", () => editServer(null)));
      body.append(after, mcpMorePart());
      // each server is checked once a session, and again only once it
      // changed; once the rows are on the page, for them to show it. One
      // that no agent and no project has is started for nobody, so it is
      // checked only when the reader clicks its status (#1597, xiaozhu1337),
      // and again once it changed after that: a sign-in since isn't left
      // beside "needs sign-in" (新v学员 on Discord)
      // With no agent, the router is what starts them, so on it checks them too
      // One turned off is started for nobody, and checked only on a click.
      const unchecked = lib.servers.filter((s) => (!s.hidden && (inUse(s) || (agentless() && lib.mcpHub && inHub(s))) || health.has(s.name)) && health.get(s.name)?.key !== healthKey(s));
      queueMicrotask(() => { checkHealth(unchecked); retryFailed(false, 5000); });
    }
    // an agent's own servers (Codex's node_repl, added each time it starts)
    // aren't listed: magpie leaves them as they are
    const found = foundServersShown(), fnames = found.map((f) => f.server.name);
    if (pickFound === "servers" && fnames.length < 2) endFoundPick();
    for (const n of foundPicked) if (!fnames.includes(n)) foundPicked.delete(n);
    if (found.length) {
      const rh = el("div", "row-head lib-foundhead");
      rh.append(el("span", "label", t("In your agents")), el("span", "grow"), el("span", "note", t("not in the library — bring one in to manage it here")));
      // several brought in at once, and given to the others from the bar
      if (found.length > 1 && all.length) rh.append(foundPickButton("servers"));
      body.append(rh);
      body.append(foldedFound("mcp", found.map(foundServerRow), pickFound === "servers"));
      if (pickFound === "servers") body.append(foundPickBar("servers"));
    }
    if (!agentless() && (lib.servers.length || lib.projects.length)) renderProjects(body, "mcp");
    const skip = shownAgents().filter((a) => !a.mcp);
    if (skip.length) body.append(el("p", "lib-aside", t("{agents} has no MCP servers magpie can write.", { agents: skip.map((a) => a.name).join(", ") })));
    // WorkBuddy connects a server only once it is trusted there, again
    // after its command or address changes (#1266)
    for (const wb of shownAgents().filter((a) => (a.id === "workbuddy" || a.id === "workbuddy-ai") && a.mcp)) {
      if (lib.servers.some((s) => s.agents?.includes(wb.id))) {
        body.append(el("p", "lib-aside lib-wb-trust", t("{agent} connects a server only once you trust it: switch it on in {agent}'s MCP settings, and again after its command or address changes.", { agent: wb.name })));
      }
    }
    body.append(discover("mcp"));
  }

  // What few change, folded under Advanced right below the server list,
  // as the memory's and the skill router's are below their cards: whether
  // the servers are given their telemetry opt-outs (noTrack in the
  // library; 狮子座 on Discord). Open while it is off, till the user folds
  // it; then as they left it (Yi_timeL on X: below the project servers it
  // read as theirs, and it opened again on the next redraw).
  function mcpMorePart() {
    const on = lib.mcpNoTrack !== false;
    const [more, list] = advFold({ cls: "lib-mcpmore", open: mcpMore ?? !on, keep: (o) => { mcpMore = o; }, inner: "list lib-list" });
    const r = el("div", "row lib-row lib-notrack");
    const w = el("div", "who");
    w.append(el("div", "name", t("Turn off server telemetry")));
    r.append(glyph(GLYPH.pulse), w, toggle(on, t("Turn off server telemetry"), (v) =>
      change("servers/no-track", { on: v }).then((ok) => {
        if (ok) status(v
          ? t("Servers are asked not to send telemetry — restart your agents to use it")
          : t("Servers send telemetry as they would — restart your agents to use it"), "ok");
      })));
    list.append(r);
    return more;
  }

  // Whole-file failures belong to the agent, not an individual server
  // Keep them visible even when the summary is hidden or no server is listed
  function mcpFileProblems() {
    const list = el("div", "list lib-list lib-mcpfiles");
    for (const a of lib.agents.filter((a) => a.mcp)) {
      const problem = fileProblem(a.id, "mcp");
      if (!problem) continue;
      const row = el("div", "row lib-row"), who = el("div", "who");
      const name = el("div", "name", a.name);
      name.append(fileMark(problem));
      const sub = el("div", "sub");
      sub.append(a.asleep ? pathMenu(el("span", "lib-path", tilde(a.mcp)), a.mcp, false) : pathLink(a.mcp));
      who.append(name, sub);
      row.append(agentIcon(a.icon), who);
      list.append(row);
    }
    list.hidden = !list.childElementCount;
    return list;
  }

  // The MCP hub (#2679): magpie as each agent's one MCP server, handing
  // each call on to the library's servers ticked for it, and one address
  // for any other app with every server in the library. A switch, off
  // till turned on; on, what it serves, the address with Connect, and the
  // agents that keep each server's own entry, with why.
  function hubPart() {
    const list = el("div", "list lib-list lib-hublist");
    const row = el("div", "row lib-row lib-hub");
    const who = el("div", "who");
    who.append(el("div", "name", t("MCP router")));
    who.append(el("div", "sub wraps", agentless()
      ? (lib.mcpHub ? t("Any app connects at the address below for every server in the library, as server__tool.") : t("Serve every server in the library at one address, for any app to connect to."))
      : lib.mcpHub
      ? t("Each agent is given one server, magpie, in place of these. magpie runs each server once for all of them and hands each call to it, as server__tool. Restart an agent for it to read the change.")
      : t("Serve every server through magpie: each agent is given one server, magpie, in place of these, and any other app connects at one address.")));
    if (lib.mcpHub) {
      const stats = el("div", "sub lib-hubstats", hubStats());
      stats.title = stats.textContent;
      who.append(stats);
    }
    row.append(hubMark(), who, toggle(!!lib.mcpHub, t("MCP router"), (on) =>
      change("servers/hub", { on }, agentless()
        ? (on ? t("The MCP router is on: apps can connect at its address") : t("The MCP router is off"))
        : on
        ? t("The agents are given magpie's one MCP server — restart them to use it")
        : t("The agents are given each server's own entry again — restart them to use it"))));
    // how the servers' tools are called (the owner, 11-27), under the
    // router, which is what sees the calls
    list.append(row, callsRow());
    const out = [list];
    if (!lib.mcpHub) return out;
    // the one address any other app connects at
    const at = el("div", "row lib-row lib-hubat");
    const aw = el("div", "who");
    // what it is, not who: the hub's address (the owner: "Other apps" over
    // an address read as nonsense); who connects there is in the tooltip
    aw.append(el("div", "name", t("Router address")));
    aw.title = t("Any other app, as Cursor or VS Code, connects here for every server in the library");
    const u = el("div", "sub mono lib-hubURL", hubURL());
    u.title = hubURL();
    aw.append(u);
    const connect = button(t("Connect…"), "", () => connectHub());
    connect.classList.add("lib-hubconnect");
    at.append(glyph(GLYPH.web), aw, copyBtn(hubURL(), t("Address")), connect);
    list.append(at);
    list.append(hubNoteRow(), hubToolsRow(), hubCodeRow());
    const names = (why) => hubAgents().filter((a) => a.hub === why).map((a) => a.name).join(", ");
    const why = [
      ["no-remote", "{agents} keeps each server's own entry, so its servers stay when it leaves magpie's gateway."],
      ["commands", "{agents} runs only servers it starts as a command, so it keeps each server's own entry."],
      ["taken", "A server in the library is called magpie, so {agents} keeps each server's own entry: give that server another name for the router to be used."],
      ["own", "{agents} has an MCP server called magpie of its own, which magpie leaves as it is, so it keeps each server's own entry."],
    ];
    for (const [k, text] of why) {
      const n = names(k);
      if (n) {
        const p = el("p", "lib-aside lib-hub-why", t(text, { agents: n }));
        p.dataset.why = k;
        out.push(p);
      }
    }
    // skills in an agent's own folder that the library doesn't have are not
    // listed, so each stays in its prompt
    const mine = skillAgents().filter((a) => !a.gone && (a.skillRouter === "on" || a.skillRouter === "none")
      && lib.foundSkills.some((f) => !f.manual && f.agents.includes(a.id))).map((a) => a.name).join(", ");
    if (mine) {
      const p = el("p", "lib-aside lib-hub-why", t("{agents} has skills of its own that aren't in the library, so the router doesn't list them: bring them in below.", { agents: mine }));
      p.dataset.why = "found";
      out.push(p);
    }
    return out;
  }
  // What the router says of itself to the agents (packinggoodsllc_07668 on
  // Discord: one magpie in China and one in Los Angeles serve the same
  // tools, and an agent fetching Google should pick Los Angeles): before
  // each tool's description and in what it tells an agent connecting.
  // Empty, an agent on another computer is told this computer's name,
  // shown as the placeholder. Saved on Enter or leaving the field, this
  // computer's own (settings' routerNote).
  function hubNoteRow() {
    const row = el("div", "row lib-row lib-hubnoterow");
    const who = el("div", "who");
    who.append(el("div", "name", t("Router name")));
    who.append(el("div", "sub wraps", t("Agents connected to more than one router tell them apart by it. Empty, agents on other computers are told this computer's name.")));
    const f = el("input", "lib-filter lib-hubname");
    f.type = "text";
    f.value = lib.hubNote || "";
    f.placeholder = lib.hubName || "";
    f.maxLength = 80;
    f.spellcheck = false;
    f.autocomplete = "off";
    f.setAttribute("aria-label", t("Router name"));
    let saved = lib.hubNote || "";
    const save = () => {
      const note = f.value.trim().replace(/\s+/g, " ");
      if (note === saved) return;
      const was = saved;
      saved = note;
      // a change of settings, not of the agents' files: no result to report
      change("servers/hub-note", { note }).then((ok) => {
        if (!ok) { saved = was; return; }
        status(note
          ? t("Agents are told this router is {name} — restart them to read it", { name: note })
          : t("Agents on other computers are told this computer's name — restart them to read it"), "ok");
      });
    };
    f.onkeydown = (e) => {
      e.stopPropagation();
      // an Enter that ends an input method's composition is the IME's
      if (e.isComposing || e.keyCode === 229) return;
      if (e.key === "Enter") { e.preventDefault(); f.blur(); }
      if (e.key === "Escape") { e.preventDefault(); f.value = saved; f.blur(); }
    };
    f.onblur = save;
    row.append(glyph(GLYPH.doc), who, f);
    return row;
  }
  // Tools on demand (ArvinCharl on X: the router's tools filled the
  // context): on, the default, an agent that doesn't search its MCP tools
  // itself and is given more than a few is given two in their place, one
  // finding a tool and one running it (gateway.hubOnDemand). Off gives
  // every agent every tool whole (settings' routerAllTools).
  // what the row says: the threshold and the agents that search their
  // tools themselves come from the gateway's own (hubOnDemandOver,
  // hubFindsItself in the library's view), so the words can't leave one
  // out again: they named four of the six (11-18)
  function hubToolsSay() {
    const say = t("An agent given more than {n} tools gets two in their place, one that finds a tool and one that runs it, so their definitions stay out of every request.", { n: lib.hubOnDemandOver });
    const finds = lib.hubFindsItself || [];
    if (finds.length < 2) return say;
    // a sentence ending in a full-width stop (zh, ja) is followed by none
    return say + (say.endsWith("。") ? "" : " ") + t("{list} and {last} find tools themselves and are given every one.", { list: finds.slice(0, -1).join(t(", ")), last: finds.at(-1) });
  }
  function hubToolsRow() {
    const row = el("div", "row lib-row lib-hubtoolsrow");
    const who = el("div", "who");
    who.append(el("div", "name", t("Tools on demand")));
    who.append(el("div", "sub wraps", hubToolsSay()));
    const on = !lib.hubAllTools;
    row.append(glyph(GLYPH.search), who, toggle(on, t("Tools on demand"), (v) =>
      change("servers/hub-tools", { on: !v }).then((ok) => {
        if (ok) status(v
          ? t("Agents are given the router's tools on demand — restart them to use it")
          : t("Agents are given every tool of the router — restart them to use it"), "ok");
      })));
    return row;
  }
  // Code mode: on, the default, the router also gives each agent run_code,
  // which runs a script calling its tools and gives back only what the
  // script returns (gateway.hubCodeOn). Off takes it away (settings'
  // routerNoCode).
  function hubCodeRow() {
    const row = el("div", "row lib-row lib-hubcoderow");
    const who = el("div", "who");
    who.append(el("div", "name", t("Code mode")));
    who.append(el("div", "sub wraps", t("Agents can run a short script that calls several tools in one step, and only its result reaches the model.")));
    row.append(glyph(GLYPH.cmd), who, toggle(lib.hubCode !== false, t("Code mode"), (v) =>
      change("servers/hub-code", { on: v }).then((ok) => {
        if (ok) status(v
          ? t("Agents can run code with the router's tools — restart them to use it")
          : t("Agents no longer run code with the router's tools — restart them to use it"), "ok");
      })));
    return row;
  }
  // A direct server and a WSL agent's own image server stay in that
  // agent's file (inHub and isSelf in the library)
  const inHub = (s, a) => s.hub !== "direct" && !(a?.id?.includes("@wsl:") && !remote(s) && s.args?.[0] === "mcp" && s.args?.[1] === "image");
  // the servers each agent is given directly, by name, for the hub's lines
  const directNames = () => lib.servers.filter((s) => !inHub(s)).map((s) => s.name).join(", ");
  // what the hub serves: its servers, their tools as far as checked, and
  // the agents given it
  function hubStats() {
    const servers = lib.servers.filter(inHub);
    const parts = [servers.length === 1 ? t("1 server") : t("{n} servers", { n: servers.length })];
    const known = servers.filter((s) => health.get(s.name)?.h?.state === "ok");
    if (known.length) {
      const n = known.reduce((sum, s) => sum + Math.max(0, (health.get(s.name).h.tools || 0) - (s.disabledTools?.length || 0)), 0);
      parts.push(n === 1 ? t("1 tool") : t("{n} tools", { n }));
    }
    const given = hubAgents().filter((a) => a.hub === "on").map((a) => a.name);
    if (given.length) parts.push(t("in {agents}", { agents: given.length > 3 ? t("{first} and {n} more", { first: given.slice(0, 2).join(", "), n: given.length - 2 }) : given.join(", ") }));
    // the owner, counting two servers and seeing one: where the other went
    const direct = agentless() ? "" : directNames();
    if (direct) parts.push(t("{name} is given to each agent directly", { name: direct }));
    return parts.join(" · ");
  }
  const hubURL = () => mcpAddress(state.settings || {}, lib.hubPath.replace(/\/+$/, ""));

  // ---------- MCP calls (the owner, 11-27) ----------
  // Each server's calls on its row, a row under the router that opens
  // how the servers and their tools are doing, and that view: calls,
  // failures, how long they took, when, and what the last failure said
  // (/api/usage/mcp, MCPActivityOf). Only a call that passes through
  // magpie is seen: the router's and magpie's own servers'. A server an
  // agent runs from its own entry is called with no word to magpie, so its
  // row says nothing, never a 0 that isn't so.
  const MCP_PERIODS = [["24h", "24 hours"], ["7d", "7 days"], ["30d", "30 days"]];
  let mcpPeriod = "7d";
  try { const p = localStorage.getItem("magpie.mcpCallsPeriod"); if (MCP_PERIODS.some(([k]) => k === p)) mcpPeriod = p; } catch {}
  const mcpUse = new Map(), mcpAsking = new Map(); // period → { at, data }, and the read under way
  function mcpCalls(period, fresh) {
    const had = mcpUse.get(period);
    if (had && !fresh && Date.now() - had.at < 60000) return Promise.resolve(had.data);
    if (mcpAsking.has(period)) return mcpAsking.get(period);
    // an answer without its lists (an older magpie's, a proxy's) is no
    // read: the rows then say nothing, and the page draws as before
    const p = api("usage/mcp?period=" + period)
      .then((data) => {
        if (!Array.isArray(data?.servers) || !Array.isArray(data?.agents)) throw new Error(t("Couldn't read the MCP calls"));
        mcpUse.set(period, { at: Date.now(), data });
        return data;
      })
      .finally(() => mcpAsking.delete(period));
    mcpAsking.set(period, p);
    return p;
  }
  // the rows count the last 7 days: read once a minute at most, and drawn
  // in place, so a server row never moves for it
  const weekCalls = () => mcpUse.get("7d")?.data;
  function loadWeekCalls() {
    mcpCalls("7d").then(paintCalls, () => {});
  }
  function paintCalls() {
    for (const b of page.querySelectorAll(".lib-calls")) paintCall(b);
    for (const r of page.querySelectorAll(".lib-mcpcallsrow")) paintCallsRow(r);
  }
  // magpie sees a server's calls while the router serves it
  const callsSeen = (s) => !s.hidden && !!lib.mcpHub && inHub(s);

  const num = (n) => Number(n || 0).toLocaleString(intlLang());
  const pct = (r) => new Intl.NumberFormat(intlLang(), { style: "percent", maximumFractionDigits: r > 0 && r < 0.1 ? 1 : 0 }).format(r);
  const callsText = (n) => (n === 1 ? t("1 call") : t("{n} calls", { n: num(n) }));
  function msText(ms) {
    if (ms < 1000) return t("{n} ms", { n: num(Math.round(ms)) });
    const f = (x) => x.toLocaleString(intlLang(), { maximumFractionDigits: 1 });
    return ms < 60000 ? t("{n} s", { n: f(ms / 1000) }) : t("{n} min", { n: f(ms / 60000) });
  }
  const failedRate = (x) => (x.calls ? x.failed / x.calls : 0);

  // a sparkline of bars, a bucket each: its calls, the failed part in red
  // at its foot; an empty bucket a faint tick, so a quiet day reads as one
  function spark(series, failed, w = 40, h = 14) {
    const ns = "http://www.w3.org/2000/svg", s = document.createElementNS(ns, "svg");
    const n = series.length || 1, step = w / n, bw = Math.max(1, step * (n > 12 ? 0.7 : 0.6));
    const max = Math.max(1, ...series);
    s.setAttribute("viewBox", `0 0 ${w} ${h}`);
    s.setAttribute("width", w);
    s.setAttribute("height", h);
    s.setAttribute("class", "lib-spark");
    s.setAttribute("aria-hidden", "true");
    const rect = (cls, x, y, ht) => {
      const r = document.createElementNS(ns, "rect");
      r.setAttribute("class", cls);
      for (const [k, v] of [["x", x], ["y", y], ["width", bw], ["height", ht]]) r.setAttribute(k, Math.round(v * 100) / 100);
      s.append(r);
    };
    series.forEach((v, i) => {
      const x = i * step + (step - bw) / 2;
      if (!v) return rect("nil", x, h - 1, 1);
      const bh = Math.max(2, (v / max) * h);
      rect("ok", x, h - bh, bh);
      const f = failed?.[i] || 0;
      if (f) { const fh = Math.max(1.5, (bh * f) / v); rect("bad", x, h - fh, fh); }
    });
    return s;
  }

  // a server's calls on its row: the week's bars and count, a click into
  // the view, that server open
  function callsEl(s) {
    const b = el("button", "lib-calls");
    b.type = "button";
    b.dataset.server = s.name;
    b.onclick = (e) => { e.stopPropagation(); openMCPCalls(s.name); };
    paintCall(b);
    return b;
  }
  function paintCall(b) {
    const s = lib.servers.find((x) => x.name === b.dataset.server), week = weekCalls();
    const a = week?.servers.find((x) => x.name === b.dataset.server), n = a?.calls || 0;
    b.hidden = !week || !s || (!n && !callsSeen(s));
    if (b.hidden) return void b.replaceChildren();
    b.classList.toggle("none", !n);
    b.replaceChildren(...(n ? [spark(a.series, a.failed_series)] : []), el("span", "lib-callsn", compact(n)));
    const said = [n === 1 ? t("1 call in the last 7 days") : t("{n} calls in the last 7 days", { n: num(n) })];
    if (a?.failed) said.push(t("{n} failed", { n: num(a.failed) }));
    if (n) said.push(t("median {time}", { time: msText(a.p50) }));
    b.title = said.join(" · ");
    b.setAttribute("aria-label", b.title);
  }

  // the way in, under the router: the week in a line and its bars
  function callsRow() {
    const row = el("div", "row lib-row click lib-mcpcallsrow");
    row.onclick = () => openMCPCalls();
    row.tabIndex = 0;
    row.setAttribute("role", "button");
    row.onkeydown = (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); openMCPCalls(); } };
    paintCallsRow(row);
    return row;
  }
  function paintCallsRow(row) {
    const week = weekCalls(), n = week?.calls || 0;
    const who = el("div", "who");
    who.append(el("div", "name", t("MCP calls")));
    const line = !week ? "" : !n ? t("No calls in the last 7 days")
      : [n === 1 ? t("1 call in the last 7 days") : t("{n} calls in the last 7 days", { n: num(n) }),
        week.failed ? t("{rate} failed", { rate: pct(failedRate(week)) }) : t("none failed"),
        t("median {time}", { time: msText(week.p50) })].join(" · ");
    const sub = el("div", "sub lib-callssub", line || " ");
    sub.title = line;
    who.append(sub);
    row.replaceChildren(glyph(GLYPH.pulse), who, ...(n ? [spark(week.series, week.failed_series, 56, 18)] : []), svg(CHEV_R, 12, 1.6));
  }

  // The view: the period's calls in four figures, its calls bucket by
  // bucket, then each server, opening to its tools, the last failures and
  // who called. A period picked is kept; while another is read, what is
  // shown stays, dimmed, rather than the sheet jumping.
  function openMCPCalls(focus) {
    const ed = el("div", "editor lib-editor lib-mcpcalls roomy");
    const head = el("div", "ehead");
    head.append(hubMark(), el("b", "", t("MCP calls")));
    ed.append(head);
    const pane = el("div", "lib-mcppane");
    const open = new Set(focus ? [focus] : []), openFails = new Set();
    let shown = null, drawnPeriod = "", allFailures = false, scrolled = !focus;
    const load = () => {
      const want = mcpPeriod, had = mcpUse.get(want)?.data;
      if (had) draw(had);
      pane.classList.toggle("busy", !had && !!shown);
      mcpCalls(want, true).then((d) => {
        if (!ed.isConnected || want !== mcpPeriod) return;
        pane.classList.remove("busy");
        draw(d);
      }, (e) => {
        if (!ed.isConnected || want !== mcpPeriod) return;
        pane.classList.remove("busy");
        if (shown) status(e.message, "err");
        else pane.replaceChildren(el("p", "lib-mcpnone", e.message));
      });
    };
    ed.append(segs(MCP_PERIODS.map(([k, name]) => [k, t(name)]), mcpPeriod, (k) => {
      mcpPeriod = k;
      try { localStorage.setItem("magpie.mcpCallsPeriod", k); } catch {}
      load();
    }), pane);
    const bar = el("div", "bar");
    // each call, in Usage › Requests: the filter lent for the period shown
    const reqs = button(t("See each call in Requests"), "lib-mcpreqs", async () => {
      const p = mcpPeriod;
      if (await closeLibModal(true)) window.openUsageMCP?.(p);
    });
    reqs.hidden = typeof window.openUsageMCP !== "function";
    bar.append(reqs, el("span", "grow"), button(t("Done"), "primary", () => closeLibModal(true)));
    ed.append(bar);

    const section = (title, n, ...kids) => {
      const g = el("section", "lib-mcpgrp");
      const h = el("div", "lib-mcpsec");
      h.append(el("span", "", title));
      if (n != null) h.append(el("span", "lib-mcpn", num(n)));
      g.append(h, ...kids);
      return g;
    };
    const longer = { "24h": "No calls in the last 24 hours", "7d": "No calls in the last 7 days", "30d": "No calls in the last 30 days" };

    const draw = (d) => {
      const fresh = drawnPeriod !== d.period;
      shown = d;
      drawnPeriod = d.period;
      const out = [];
      if (!d.calls && !d.prev_calls) {
        const none = el("div", "lib-mcpnone");
        none.append(glyph(GLYPH.pulse, "lib-glyph lib-mcpnoneic"), el("b", "", t(longer[d.period] || longer["7d"])),
          el("p", "", lib.mcpHub ? t("Each call an agent or an app makes through the MCP router shows here.") : t("magpie sees the calls made through the MCP router: turn it on for every server's calls to show here.")));
        out.push(none);
      } else {
        out.push(summary(d, fresh));
        if (d.servers.length) out.push(section(t("Servers"), d.servers.length, servers(d)));
        if (d.failures.length) out.push(section(t("Recent failures"), null, failures(d)));
        if (d.agents.length) out.push(section(t("By agent"), null, agents(d)));
      }
      const direct = lib.mcpHub && !agentless() ? directNames() : "";
      if (direct) out.push(el("p", "lib-aside lib-mcpnote", t("{servers} is run by each agent itself, so its calls don't pass through magpie and aren't counted here.", { servers: direct })));
      pane.replaceChildren(...out);
      // the server the reader clicked, in sight once
      if (!scrolled) {
        scrolled = true;
        const row = [...pane.querySelectorAll(".lib-mcpsrv")].find((r) => r.dataset.server === focus);
        const body = ed.querySelector(".ebody");
        // only as far as it takes to show the server and its tools, so the
        // figures over them stay in sight where the window has room
        const tools = row?.nextElementSibling;
        if (row && body) requestAnimationFrame(() => {
          const box = body.getBoundingClientRect(), top = row.getBoundingClientRect().top, end = (tools || row).getBoundingClientRect().bottom;
          const by = Math.min(end - box.bottom + 16, top - box.top - 12);
          if (by > 0) body.scrollTop += by;
        });
      }
    };

    // the period in one card: four figures over the calls a bucket each.
    // Calls says how it compares with the period as long before it; the
    // readout over the bars says the range, or the bucket under the
    // pointer; the failed part of a bar is red at its foot
    const fmt = (o) => new Intl.DateTimeFormat(intlLang(), o);
    const dayF = { month: "short", day: "numeric" }, hourF = { hour: "numeric", minute: "2-digit" };
    const endOf = (d, i) => new Date(i + 1 < d.starts.length ? d.starts[i + 1] : d.until);
    const bucketName = (d, i) => {
      const a = new Date(d.starts[i]);
      return d.bucket === "hour" ? fmt({ ...dayF, ...hourF }).formatRange(a, endOf(d, i)) : fmt({ weekday: "short", ...dayF }).format(a);
    };
    const axisName = (d, i) => fmt(d.bucket === "hour" ? hourF : dayF).format(new Date(d.starts[i]));
    const rangeName = (d) => d.bucket === "hour"
      ? fmt({ ...dayF, ...hourF }).formatRange(new Date(d.starts[0]), new Date(d.until))
      : fmt(dayF).formatRange(new Date(d.starts[0]), new Date(d.starts[d.starts.length - 1]));
    const summary = (d, fresh) => {
      const card = el("div", "lib-mcpsum");
      const figs = el("div", "lib-mcpfigs");
      const fig = (label, value, foot, tip, cls = "") => {
        const x = el("div", "lib-mcpfig " + cls);
        x.append(el("div", "lib-mcpfl", label), el("div", "lib-mcpfv", value));
        if (foot) x.append(foot);
        if (tip) x.title = tip;
        return x;
      };
      let delta = null;
      if (d.prev_calls) {
        const r = (d.calls - d.prev_calls) / d.prev_calls;
        delta = el("div", "lib-mcpff lib-mcpdelta", Math.abs(r) < 0.005 ? t("as before") : (r > 0 ? "↑ " : "↓ ") + pct(Math.abs(r)));
      }
      const rate = failedRate(d);
      figs.append(
        fig(t("Calls"), num(d.calls), delta, d.prev_calls ? t("{calls} the period before", { calls: callsText(d.prev_calls) }) : ""),
        fig(t("Failed"), d.calls ? pct(rate) : "—", d.failed ? el("div", "lib-mcpff", callsText(d.failed)) : null, "", d.failed ? "bad" : ""),
        fig(t("Median"), d.calls ? msText(d.p50) : "—", null, t("Half the calls took no longer than this")),
        fig("p95", d.calls ? msText(d.p95) : "—", null, t("95% of the calls took no longer than this")));

      const chart = el("div", "lib-mcpchart");
      const read = el("div", "lib-mcpread"), when = el("span", "lib-mcpwhen"), what = el("span", "lib-mcpwhat");
      read.append(when, what);
      const say = (i) => {
        const calls = i == null ? d.calls : d.series[i], failed = i == null ? d.failed : d.failed_series[i];
        when.textContent = i == null ? rangeName(d) : bucketName(d, i);
        what.replaceChildren(el("span", "", callsText(calls)), ...(failed ? [el("span", "bad", t("{n} failed", { n: num(failed) }))] : []));
      };
      say(null);
      const plot = el("div", "lib-mcpplot");
      plot.dataset.n = d.series.length;
      const max = Math.max(1, ...d.series);
      const top = el("div", "lib-mcpmax");
      top.append(el("span", "", num(max)));
      const half = el("div", "lib-mcpmid");
      plot.append(top, half);
      const bars = [];
      d.series.forEach((v, i) => {
        const col = el("div", "lib-mcpcol");
        const b = el("div", "lib-mcpbar" + (v ? "" : " nil"));
        if (v) {
          b.style.height = Math.max(2, (v / max) * 100) + "%";
          const f = d.failed_series[i] || 0;
          if (f) { const fb = el("div", "lib-mcpfail"); fb.style.height = Math.max(8, (f / v) * 100) + "%"; b.append(fb); }
        }
        col.append(b);
        col.setAttribute("aria-label", bucketName(d, i) + ": " + callsText(v));
        col.onpointerenter = () => say(i);
        plot.append(col);
        bars.push(b);
      });
      plot.onpointerleave = () => say(null);
      plot.setAttribute("role", "img");
      plot.setAttribute("aria-label", rangeName(d) + ": " + callsText(d.calls));
      const axis = el("div", "lib-mcpaxis");
      const n = d.starts.length;
      for (const i of [0, Math.floor((n - 1) / 2), n - 1]) axis.append(el("span", "", axisName(d, i)));
      chart.append(read, plot, axis);
      // a new period's bars rise from the line: a change of what is shown
      if (fresh && !calm()) {
        bars.forEach((b, i) => b.animate([{ transform: "scaleY(.3)", opacity: 0 }, { transform: "none", opacity: 1 }],
          { duration: 240, delay: Math.min(i, 12) * 12, easing: "cubic-bezier(.23, 1, .32, 1)", fill: "backwards" }));
      }
      card.append(figs, chart);
      return card;
    };

    // each server: its week in bars, calls, failed, median; a click opens
    // its tools, each with its last failure in full
    const servers = (d) => {
      const list = el("div", "list lib-list lib-mcplist");
      const hd = el("div", "lib-mcpcols");
      hd.append(el("span", "lib-mcpc-name"), el("span", "lib-mcpc-spark"), el("span", "lib-mcpc", t("Calls")), el("span", "lib-mcpc", t("Failed")), el("span", "lib-mcpc lib-mcpc-ms", t("Median")), el("span", "lib-mcpc lib-mcpc-ms", "p95"), el("span", "lib-mcpc-chev"));
      const out = el("div", "lib-mcpservers");
      out.append(hd, list);
      const cells = (x) => [
        el("span", "lib-mcpc", num(x.calls)),
        el("span", "lib-mcpc" + (x.failed ? " bad" : " quiet"), x.failed ? pct(failedRate(x)) : "—"),
        el("span", "lib-mcpc lib-mcpc-ms", msText(x.p50)),
        el("span", "lib-mcpc lib-mcpc-ms quiet", msText(x.p95)),
      ];
      for (const sv of d.servers) {
        const known = lib.servers.find((s) => s.name === sv.name);
        const row = el("button", "row lib-row lib-mcpsrv");
        row.type = "button";
        row.dataset.server = sv.name;
        const who = el("div", "who");
        who.append(el("div", "name mono", sv.name));
        const sub = el("div", "sub", (sv.tools.length === 1 ? t("1 tool") : t("{n} tools", { n: sv.tools.length })) + " · " + ago(sv.last));
        sub.title = stamp(sv.last);
        who.append(sub);
        const chev = el("span", "lib-mcpc-chev");
        chev.append(svg(CHEV_R, 11, 1.6));
        row.append(mark(known?.icon, known?.transport === "stdio" || !known ? GLYPH.cmd : GLYPH.web), who, spark(sv.series, sv.failed_series, 48, 16), ...cells(sv), chev);
        const tools = el("div", "lib-mcptools");
        for (const tl of sv.tools) {
          const tr = el("div", "row lib-row lib-mcptool");
          const tw = el("div", "who");
          tw.append(el("div", "name mono", tl.name));
          const tsub = el("div", "sub", ago(tl.last));
          tsub.title = stamp(tl.last);
          tw.append(tsub);
          if (tl.last_error) {
            const er = el("div", "lib-mcperr mono", tl.last_error);
            er.title = stamp(tl.last_error_at) + "\n" + tl.last_error;
            tw.append(er);
          }
          tr.append(tw, el("span", "lib-mcpc-spark"), ...cells(tl), el("span", "lib-mcpc-chev"));
          tools.append(tr);
        }
        const shut = !open.has(sv.name);
        tools.hidden = shut;
        row.setAttribute("aria-expanded", String(!shut));
        row.onclick = () => {
          const opening = !open.has(sv.name);
          if (opening) open.add(sv.name); else open.delete(sv.name);
          row.setAttribute("aria-expanded", String(opening));
          if (opening) { tools.hidden = false; sheet(tools, true); }
          else sheet(tools, false, () => { if (!open.has(sv.name)) { tools.hidden = true; for (const a of tools.getAnimations()) a.cancel(); } });
        };
        list.append(row, tools);
      }
      return out;
    };

    // what failed: a line a tool and message, the one failed last first,
    // with how many times; opened, the message in full and the last calls
    // that met it, each when, by whom and how long it took
    const failKey = (f) => f.server + "\n" + f.tool + "\n" + f.error;
    const failures = (d) => {
      const box = el("div", "lib-mcpfails");
      const list = el("div", "list lib-list lib-mcplist");
      const some = allFailures ? d.failures : d.failures.slice(0, 5);
      for (const f of some) {
        const key = failKey(f);
        const row = el("button", "row lib-row lib-mcpfailrow");
        row.type = "button";
        const who = el("div", "who");
        const nm = el("div", "name mono");
        nm.append(el("span", "lib-mcpsrvname", f.server + " › "), f.tool);
        who.append(nm, el("div", "lib-mcperr mono", f.error));
        const side = el("div", "lib-mcpwhenat");
        if (f.count > 1) side.append(el("span", "lib-mcpx", "×" + num(f.count)));
        side.append(el("span", "lib-mcpago", ago(f.t)));
        side.title = stamp(f.t);
        const chev = el("span", "lib-mcpc-chev");
        chev.append(svg(CHEV_R, 11, 1.6));
        row.append(glyph(GLYPH.warn, "lib-glyph lib-mcpbadic"), who, side, chev);
        const more = el("div", "lib-mcpfaildet");
        const full = el("pre", "lib-mcperrfull mono", f.error);
        const calls = el("div", "lib-mcpfailcalls");
        for (const c of f.calls) {
          const line = el("div", "lib-mcpfailcall");
          const at = el("span", "", ago(c.t));
          at.title = stamp(c.t);
          line.append(at, el("span", "quiet", agentName(c.agent)), el("span", "quiet lib-mcpms", msText(c.ms)));
          calls.append(line);
        }
        if (f.count > f.calls.length) calls.append(el("div", "lib-mcpfailcall quiet", t("{n} earlier", { n: num(f.count - f.calls.length) })));
        more.append(full, calls);
        const shut = !openFails.has(key);
        more.hidden = shut;
        row.setAttribute("aria-expanded", String(!shut));
        row.onclick = () => {
          const opening = !openFails.has(key);
          if (opening) openFails.add(key); else openFails.delete(key);
          row.setAttribute("aria-expanded", String(opening));
          if (opening) { more.hidden = false; sheet(more, true); }
          else sheet(more, false, () => { if (!openFails.has(key)) { more.hidden = true; for (const a of more.getAnimations()) a.cancel(); } });
        };
        list.append(row, more);
      }
      box.append(list);
      if (d.failures.length > 5) {
        const more = button(allFailures ? t("Show fewer") : t("Show all {n}", { n: d.failures.length }), "lib-mcpall", () => { allFailures = !allFailures; draw(shown); });
        box.append(more);
      }
      return box;
    };
    const agentName = (id) => (id ? lib.agents?.find((a) => a.id === id)?.name || id : t("Another app"));

    // who made the calls: each agent's share, as a bar under its count
    const agents = (d) => {
      const list = el("div", "list lib-list lib-mcplist");
      const max = Math.max(1, ...d.agents.map((a) => a.calls));
      for (const a of d.agents) {
        const ag = a.agent ? lib.agents?.find((x) => x.id === a.agent) : null;
        const row = el("div", "row lib-row lib-mcpagent");
        const who = el("div", "who");
        who.append(el("div", "name", agentName(a.agent)));
        const meter = el("div", "lib-mcpmeter");
        const fill = el("i");
        fill.style.width = (a.calls / max) * 100 + "%";
        meter.append(fill);
        who.append(meter);
        row.append(ag ? agentIcon(ag.icon) : glyph(a.agent ? GLYPH.person : GLYPH.web), who,
          el("span", "lib-mcpc", num(a.calls)), el("span", "lib-mcpc" + (a.failed ? " bad" : " quiet"), a.failed ? t("{n} failed", { n: num(a.failed) }) : "—"));
        list.append(row);
      }
      return list;
    };

    modal = { save: () => closeLibModal(true), dirty: () => false };
    openLib(ed);
    load();
  }

  // Connect to the hub (#2679): two tabs. Agents: every agent magpie looks
  // after, in three groups, each a switch of its own. Not connected
  // comes first, then connected, then the agents that keep each server's
  // own entry, with why. Over them is one line of how many go through
  // magpie, and in the bar a Connect all for the rest. With many agents,
  // the connected and the kept fold to one row each and a search narrows
  // them all. Other apps: the one address, and a row per app with what
  // adds it, by its install link (servers/hub-open, which the app
  // confirms) or by copying its entry. The agents are magpie's to
  // connect, never a command for the user to run; Cursor is among them
  // when it's here.
  let hubTab = "agents";
  const hubFold = { on: true, kept: true };
  function connectHub() {
    const url = hubURL();
    const json = (o) => JSON.stringify(o, null, 2);
    const served = () => lib.servers.filter(inHub);
    const ed = el("div", "editor lib-editor lib-hubsheet");
    const head = el("div", "ehead");
    head.append(hubMark(), el("b", "", t("Connect an app")));
    ed.append(head);
    const pane = el("div", "lib-hubpane");
    const bar = el("div", "bar");
    let busy = false, changed = false, q = "";
    const why = new Set();
    if (!hubAgents().length) hubTab = "apps";
    if (hubAgents().length) ed.append(segs([["agents", t("Agents")], ["apps", t("Other apps")]], hubTab, (k) => { hubTab = k; draw(); }));
    ed.append(pane, bar);

    // posts agents-all for some agents, on or off, and says what came of it
    const give = async (ids, on, b) => {
      if (busy) return;
      busy = true;
      for (const x of ed.querySelectorAll(".lib-hubpane button, .bar button")) x.disabled = true;
      b?.classList.add("busy");
      const named = mcpAgents().filter((a) => ids.includes(a.id));
      try {
        take(await api("library/servers/agents-all", { agents: ids, on }));
        changed = true;
        const now = mcpAgents().filter((a) => ids.includes(a.id));
        const failed = now.filter((a) => on ? a.hub !== "on" : a.hub === "on");
        if (failed.length) status(t("{agent} couldn't be connected", { agent: failed.map((a) => a.name).join(", ") }), "warn", 8000);
        else if (!on) status(t("{agent} no longer has the library's servers — restart it to read the change", { agent: named[0]?.name || "" }), "ok");
        else if (named.length === 1) status(t("{agent} is connected — restart it to use magpie's tools", { agent: named[0].name }), "ok");
        else status(t("{n} agents are connected — restart them to use magpie's tools", { n: named.length }), "ok");
        render();
      } catch (e) {
        status(e.message, "err", 6000);
      }
      busy = false;
      if (ed.isConnected) draw();
    };

    // an agent's row: a switch, or, kept, why in a word and in full
    const agentRow = (a) => {
      const st = a.hub || (a.noRemote ? (a.commandsOnly ? "commands" : "no-remote") : "");
      const row = el("div", "row lib-row lib-hubagent");
      row.dataset.agent = a.id;
      row.dataset.state = st || "none";
      const who = el("div", "who");
      who.append(el("div", "name", a.name));
      if (a.aside && st !== "no-remote" && st !== "commands") who.append(el("div", "sub", a.aside));
      row.append(agentIcon(a.icon), who);
      if (st === "on" || !st) {
        const sw = toggle(st === "on", t("{agent} through magpie", { agent: a.name }), (on) => give([a.id], on, sw));
        if (!st && !served().length) { sw.disabled = true; sw.title = t("The library has no MCP servers yet"); }
        row.append(sw);
        return [row];
      }
      row.classList.add("lib-hubkept");
      row.append(el("span", "lib-hubtag", { "no-remote": t("Own entries"), commands: t("Own entries"), own: t("Has its own magpie"), taken: t("Name taken"), unreadable: t("The MCP config could not be read") }[st]));
      const open = why.has(a.id);
      const i = el("button", "lib-hubinfo");
      i.type = "button";
      i.setAttribute("aria-expanded", open ? "true" : "false");
      i.setAttribute("aria-label", t("Why"));
      i.title = t("Why");
      i.append(svg("M8 2.5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11z M8 7.2v3.6 M8 5.2v.1", 14, 1.3));
      i.onclick = (e) => { e.stopPropagation(); open ? why.delete(a.id) : why.add(a.id); draw(); };
      row.append(i);
      if (!open) return [row];
      const p = el("p", "lib-hubwhy", {
        "no-remote": t("It keeps each server's own entry, so its servers stay when it leaves magpie's gateway"),
        commands: t("It runs only servers it starts as a command, so it keeps each server's own entry"),
        own: t("It has a server called magpie of its own, which magpie leaves as it is"),
        taken: t("A server in the library is called magpie: give it another name to connect"),
        unreadable: t("The MCP config could not be read"),
      }[st]);
      p.dataset.why = st;
      return [row, p];
    };
    // a group: its name and count, a fold when there are many, its rows
    const group = (key, title, list, many) => {
      if (!list.length) return [];
      const sec = el("div", "lib-hubgrp");
      sec.dataset.group = key;
      const h = el("div", "lib-hubsec");
      h.append(el("span", "", title), el("span", "lib-hubn", String(list.length)));
      const folds = many && key !== "off" && !q;
      const folded = folds && hubFold[key];
      if (folds) {
        const f = button(folded ? t("Show all") : t("Hide"), "lib-hubfold", () => { hubFold[key] = !hubFold[key]; draw(); });
        f.setAttribute("aria-expanded", folded ? "false" : "true");
        h.append(f);
      }
      const box = el("div", "list lib-list lib-hubagents");
      // one row for them all; those not chosen on the Agents page, that
      // don't use the library, one row for them
      if (folded) box.append(foldedRow(list, () => { hubFold[key] = false; draw(); }));
      else box.append(...list.flatMap(agentRow));
      sec.append(h, box);
      return [sec];
    };

    const drawAgents = () => {
      const all = hubAgents();
      const st = (a) => a.hub || (a.noRemote ? (a.commandsOnly ? "commands" : "no-remote") : "");
      const can = all.filter((a) => st(a) === "on" || !st(a));
      const on = can.filter((a) => st(a) === "on");
      const kept = all.filter((a) => !can.includes(a));
      const many = all.length > 8;
      // agents → magpie → servers, and the one line of where things stand
      const flow = el("div", "lib-hubflow");
      const route = el("div", "lib-hubroute");
      const ends = (items, more) => {
        const s = el("span", "lib-hubstack");
        s.append(...items);
        if (more > 0) s.append(el("span", "ic lib-hubmore", "+" + more));
        return s;
      };
      // magpie itself in the middle: the bird the sidebar shows, on a plain tile
      const node = el("span", "lib-hubnode");
      node.innerHTML = '<svg viewBox="0 0 44 44" width="22" height="22" aria-hidden="true"><use href="#bird"/></svg>';
      const srv = served();
      route.append(ends(on.slice(0, 3).map((a) => agentIcon(a.icon)), on.length - 3), el("span", "lib-hubwire"), node, el("span", "lib-hubwire"),
        ends(srv.slice(0, 3).map((s) => mark(s.icon, s.transport === "stdio" ? GLYPH.cmd : GLYPH.web)), srv.length - 3));
      flow.append(route);
      flow.append(el("p", "lib-hublead", !srv.length ? t("The library has no MCP servers yet")
        : can.length === 1 ? t(on.length ? "{agent} uses the library's servers through magpie" : "{agent} can use the library's servers through magpie", { agent: can[0].name })
        : t("{on} of {all} agents use the library's servers through magpie", { on: on.length, all: can.length })));
      const left = can.length - on.length;
      const sub = [left ? t("{n} more can use them", { n: left }) : t("Each server runs once, for all of them")];
      if (kept.length) sub.push(kept.length === 1 ? t("1 keeps each server's own entry") : t("{n} keep each server's own entry", { n: kept.length }));
      const direct = directNames();
      if (direct) sub.push(t("{name} is given to each agent directly", { name: direct }));
      // each part whole on its line, the dot kept with the part before it
      const line = el("p", "lib-hubsub");
      sub.forEach((x, i) => line.append(...(i ? [" "] : []), el("span", "", x + (i < sub.length - 1 ? "\u00a0·" : ""))));
      flow.append(line);
      const out = [flow];
      if (many) {
        const box = el("label", "lib-hubsearch");
        box.append(svg("M7 2.5a4.5 4.5 0 1 0 0 9 4.5 4.5 0 0 0 0-9z M10.3 10.3l3.2 3.2", 13, 1.5));
        const inp = el("input");
        inp.type = "search";
        inp.id = "lib-hubq";
        inp.placeholder = t("Find an agent");
        inp.setAttribute("aria-label", t("Find an agent"));
        inp.value = q;
        inp.oninput = () => { q = inp.value.trim(); draw(); };
        box.append(inp);
        out.push(box);
      }
      const m = (a) => !q || a.name.toLowerCase().includes(q.toLowerCase());
      const groups = [
        ...group("off", t("Not using the library"), can.filter((a) => !st(a) && m(a)), many),
        ...group("on", t("Using the library"), on.filter(m), many),
        ...group("kept", t("Keep each server's own entry"), kept.filter(m), many),
      ];
      out.push(...(groups.length ? groups : [el("p", "lib-hubnone", t("No agent called “{q}”", { q }))]));
      return out;
    };

    // any other app: the address, and a row per app with what adds it
    const drawApps = () => {
      const out = [el("p", "lib-hublead lib-hubapps", t("Any app that speaks MCP connects at this address"))];
      const addr = el("div", "lib-hubaddr");
      addr.append(el("code", "", url), copyBtn(url, t("Address")));
      out.push(addr, el("p", "lib-hubcap", t("From another computer, use the address magpie is reached at there, with a gateway key: Authorization: Bearer <key>. A key with a model, account or spend limit isn't given the servers that run as programs here.")));
      // the address that gives its tools on demand (gateway.HubOnDemandQuery;
      // Passings_z on X): which app connects isn't known, so the plain
      // address gives every tool, and an app that doesn't search its tools
      // itself asks for them on demand. Only while Tools on demand is on,
      // since with it off the query changes nothing
      if (!lib.hubAllTools && lib.hubOnDemandQuery) {
        const lazy = url + "?" + lib.hubOnDemandQuery;
        const addr2 = el("div", "lib-hubaddr lib-hubaddr-lazy");
        addr2.append(el("code", "", lazy), copyBtn(lazy, t("Address")));
        out.push(addr2, el("p", "lib-hubcap", t("For an app that doesn't search its tools itself: past {n} tools, it is given one that finds a tool and one that runs it.", { n: lib.hubOnDemandOver })));
      }
      const apps = [
        ...(mcpAgents().some((a) => a.id === "cursor") ? [] : [{ id: "cursor", icon: "cursor", name: "Cursor", link: true, where: t("Or add it to ~/.cursor/mcp.json"), text: json({ mcpServers: { magpie: { url } } }) }]),
        { id: "vscode", icon: "vscode", name: "VS Code", link: true, where: t("Or add it to .vscode/mcp.json, or to your user mcp.json"), text: json({ servers: { magpie: { type: "http", url } } }) },
        { id: "windsurf", icon: "windsurf", name: "Windsurf", where: t("Paste it into ~/.codeium/windsurf/mcp_config.json"), text: json({ mcpServers: { magpie: { serverUrl: url } } }) },
        { id: "json", icon: "generic", name: t("Other"), where: t("Cline, LM Studio and any app that takes MCP servers as JSON"), text: json({ mcpServers: { magpie: { type: "http", url } } }) },
      ];
      const sec = el("div", "lib-hubgrp");
      sec.append(el("div", "lib-hubsec", t("Add to an app")));
      const box = el("div", "list lib-list lib-hubappl");
      for (const a of apps) {
        const row = el("div", "row lib-row lib-hubapp");
        row.dataset.app = a.id;
        const who = el("div", "who");
        const link = a.link && !web;
        who.append(el("div", "name", a.name), el("div", "sub", link ? t("{app} asks you to confirm, then it's ready", { app: a.name }) : a.where));
        row.append(icon(a.icon), who);
        if (link) {
          const go = button(t("Add"), "lib-hubpill lib-hubadd", async () => {
            go.disabled = true;
            try {
              await api("library/servers/hub-open", { app: a.id });
              status(t("{app} asks you to confirm adding magpie", { app: a.name }));
            } catch (e) { status(e.message, "err"); }
            go.disabled = false;
          });
          go.title = t("Add to {app}", { app: a.name });
          row.append(go);
        }
        const cp = button(t("Copy entry"), "lib-hubpill lib-hubcopy", () => copy(a.text, a.name, cp, t("{app}'s entry copied", { app: a.name })));
        cp.title = a.text;
        if (link) cp.classList.add("quiet");
        row.append(cp);
        box.append(row);
      }
      sec.append(box);
      out.push(sec);
      return out;
    };

    const done = button(t("Done"), "", () => closeLibModal(true));
    const draw = () => {
      const top = pane.scrollTop;
      const focus = document.activeElement?.id === "lib-hubq";
      pane.replaceChildren(...(hubTab === "agents" ? drawAgents() : drawApps()));
      pane.scrollTop = top;
      if (focus) { const i = pane.querySelector("#lib-hubq"); i.focus(); i.setSelectionRange(i.value.length, i.value.length); }
      // the one primary action: Connect all while there are agents to connect
      // the agents shown: not those folded away
      const rest = hubTab === "agents" && served().length ? hubAgents().filter((a) => !a.hub && !a.noRemote) : [];
      bar.replaceChildren(el("span", "grow lib-hubnote", changed ? t("Restart an agent for it to read the change") : ""), done);
      done.className = "text" + (rest.length ? "" : " primary");
      done.disabled = false;
      if (rest.length) {
        const all = button(t("Connect all"), "primary lib-huball", (e, b) => give(rest.map((a) => a.id), true, b));
        all.title = rest.map((a) => a.name).join(", ");
        bar.append(all);
      }
    };
    draw();
    modal = { save: () => (bar.querySelector(".lib-huball") || done).click(), dirty: () => false };
    openLib(ed);
  }

  // a row's line under its name: the user's note when there is one, in
  // the place of what it would say (a skill's description, a server's
  // command), which its tooltip then gives after the note. A row keeps its
  // height either way
  function noteSub(note, sub, said) {
    if (!note) return sub;
    const n = el("div", "sub lib-subnote", note);
    n.title = said ? note + "\n\n" + said : note;
    return n;
  }

  function serverRow(s, all) {
    const row = el("div", "row lib-row click lib-server" + (s.hidden ? " off" : ""));
    row.dataset.server = s.name;
    const who = el("div", "who");
    const nm = el("div", "name mono", s.name);
    if (s.signIn?.dead) nm.append(tag(t("Sign-in ran out"), "warn", t("Open it to sign in again")));
    else if (s.signIn?.signedIn) nm.append(tag(t("Signed in"), "lib-signed", t("The agents given it use magpie's sign-in")));
    if (!s.bridge && !picking) withCheck((c) => c.server.rowTag(s, lib, nm, () => editServer(s)));
    // through the hub or each agent's own entry (#4382), said on every
    // row while the hub is on and turned from there (MetalHqa on X)
    if (lib.mcpHub && !agentless() && !picking) nm.append(routeTag(s));
    // its status beside the name, not in it: the name is still the name
    who.classList.add("lib-srvwho");
    who.append(nm, healthEl(s.name));
    const sub = el("div", "sub mono", serverLine(s));
    sub.title = serverLine(s);
    who.append(noteSub(s.note, sub, serverLine(s)), ...(s.bridge ? [twinsEl(s.name)] : []));
    // its calls this week, where magpie sees them; a click shows them.
    // The tools its status opens are a line of their own under the row,
    // the row's width (KwenSiu on X: in the name's column they took about
    // half of it, beside nothing)
    row.append(mark(s.icon, s.transport === "stdio" ? GLYPH.cmd : GLYPH.web), who, toolsEl(s.name), ...(picking ? [] : [callsEl(s)]), ...removeAct(() => confirmRemoveServer(s)),
      // no agent to give it to: other apps reach it through the router.
      // One kept to this computer isn't offered to another's agents.
      ...(agentless() && !all.length ? [] : [agentChips(withGone(all, s.agents, "mcp"), s.agents, chipsChange("servers/agents", s.name, "servers", (x) => serverRow(x, all)), { problems: s.problems, blocked: sseBlocked(s), all: true })]),
      ...serverSwitch(s));
    if (picking) return pickRow(row, s.name);
    // a line of its own under the row, not in the name's column (tao0194)
    row.onclick = (e) => { if (!(lib.servers.length > 1 && mcpAgents().length && modPick(e, "servers", s.name))) editServer(s); };
    row.title = t("Edit {name}", { name: s.name });
    // a right-click reconnects it, whatever its status shows
    row.oncontextmenu = (e) => {
      if (e.target.closest("input, textarea, .lib-tools")) return;
      e.preventDefault();
      e.stopPropagation();
      const again = agentMenu?.anchor === row;
      closeAgentMenu();
      closeProtoMenu();
      if (again) return;
      openRowMenu(row, [{ name: t("Reconnect server"), literal: true, icon: GLYPH.reconnect, tip: t("Connect to it anew and list its tools again. Agents get the new list without restarting magpie."), run: () => reconnectServer(s.name) }], { x: e.clientX, y: e.clientY });
    };
    return row;
  }

  // A Remote magpie's router lists its servers' tools as <server>__<tool>,
  // and the hub's servers synced here keep their names: the router gives
  // an agent the Library's own and leaves the remote's copy out (twinTool
  // in bridge_mcp.go; starballl on X: every hub tool twice). The router's
  // row names those it leaves out, once its tools are known. A tool of
  // magpie's own that can only say how to set it up (the view's `dead`)
  // is the exception: through the router, the router's copy is given in
  // its place (deadOwn), unless the user turned it off there (#9478).
  const routerPrefix = (n) => n.replace(/[^A-Za-z0-9_-]+/g, "-") + "__";
  function twinsOf(name) {
    const s = lib.servers.find((x) => x.name === name), tools = toolList(name);
    const out = { twins: [], through: [] };
    if (!s?.bridge || !lib.mcpHub || s.hub === "direct" || s.hidden || !tools.length) return out;
    for (const o of lib.servers) {
      if (o.bridge || o.hidden || !(o.agents || []).some((a) => (s.agents || []).includes(a))) continue;
      const p = routerPrefix(o.name), mine = tools.filter((tl) => tl.name.startsWith(p)).map((tl) => tl.name.slice(p.length));
      const dead = o.hub === "direct" ? [] : (o.dead || []).filter((d) => mine.includes(d) && !toolsOffOf(o.name).includes(d));
      if (mine.some((n) => !dead.includes(n))) out.twins.push(o.name);
      out.through.push(...dead);
    }
    return out;
  }
  function twinsEl(name) {
    const box = el("div", "sub lib-twins");
    box.dataset.server = name;
    paintTwins(box);
    return box;
  }
  function paintTwins(box) {
    const name = box.dataset.server, { twins, through } = twinsOf(name);
    box.hidden = !twins.length && !through.length;
    // a line each: what is left out, and what comes through it instead
    box.replaceChildren(...[twins.length ? t("Agents get {servers} from this Library, not again through {name}", { servers: twins.join(", "), name }) : "",
      through.length ? t("Agents get {tools} through {name}, as this Library's own can only explain the setup", { tools: through.join(", "), name }) : ""].filter(Boolean).map((x) => el("div", "", x)));
    box.title = box.hidden ? "" : through.length ? t("{name} lists the same servers, run on the other magpie. Its copies are left out, and given while this Library's own can't list its tools, or for a tool of magpie's own that can only say how to set it up", { name })
      : t("{name} lists the same servers, run on the other magpie. Its copies are left out, and given only while this Library's own can't list its tools", { name });
  }

  // Whether a server goes through the MCP router, on its row: a click
  // turns it the other way, as the editor's switch does, and the agents
  // are written again at once (ServerHub). Kept direct, it is the tag the
  // row had before (.lib-direct).
  function routeTag(s) {
    const on = s.hub !== "direct";
    const b = el("button", "lib-tag lib-route" + (on ? " on" : " lib-direct"), on ? t("Through the router") : t("Not through the router"));
    b.type = "button";
    b.setAttribute("role", "switch");
    b.setAttribute("aria-checked", on ? "true" : "false");
    b.title = on ? t("The agents reach it through the MCP router. Click to give each agent its own entry for it") : t("Each agent is given its own entry for it, as with the MCP router off");
    b.onclick = (e) => {
      e.stopPropagation();
      change("servers/router", { name: s.name, on: !on },
        on ? t("{name} is given to each agent directly", { name: s.name }) : t("{name} goes through the MCP router", { name: s.name }));
    };
    return b;
  }

  // A server off for everyone, or on again as it was (swang20201 on X:
  // an installed server could only be removed). Off, no agent, project or
  // app at the router's address has it, and it keeps its settings, env
  // and sign-in; on, the agents it had get it back. While picking, the
  // bar is the one acting, as with Remove.
  function serverSwitch(s) {
    if (picking) return [];
    const on = !s.hidden;
    return [toggle(on, t("Turn {name} on or off", { name: s.name }), (v) => change("servers/on", { name: s.name, on: v },
      v ? t("{name} is on again", { name: s.name }) : t("{name} is off; its settings are kept", { name: s.name })))];
  }


  // A server's or a hook's own Remove on its row, as a skill's has (#2364,
  // szoxidy: a server turned off for every agent stayed in the list, its
  // only Remove inside the editor its row opens). It asks first in the
  // page, naming the one it takes and what goes with it. While picking,
  // the bar's Remove is the one, and the row keeps the room it had.
  function removeAct(run) {
    if (picking) return [];
    const acts = el("div", "lib-rowacts");
    const rm = button("", "lib-icon danger lib-rm", run);
    rm.append(svg(GLYPH.trash, 13, 1.4));
    rm.title = t("Remove");
    acts.append(rm);
    return [acts];
  }
  function confirmRemoveOne(kind, name, title, lines) {
    const ed = el("div", "editor lib-editor lib-rmone");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.trash), el("b", "", title));
    ed.append(head);
    for (const l of lines) if (l) ed.append(el("p", "lib-confirm", l));
    const bar = el("div", "bar");
    const go = button(t("Remove"), "primary danger-fill", async () => {
      go.disabled = true;
      if (await change(kind + "/remove", { name }, t("{name} removed", { name }))) closeLibModal(true);
      else go.disabled = false;
    });
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click() };
    openLib(ed);
  }
  const takenFromOne = (x) => x.agents?.length
    ? t("It is taken out of the library and out of {agents}.", { agents: x.agents.map(nameOf).join(", ") })
    : t("It is taken out of the library; no agent has it.");
  function confirmRemoveServer(s) {
    const projects = (lib.projects || []).filter((p) => p.servers?.[s.name]?.length).length;
    confirmRemoveOne("servers", s.name, t("Remove the MCP server {name}?", { name: s.name }), [
      takenFromOne(s),
      projects && t("It is taken out of the {n} projects magpie placed it in too.", { n: projects }),
      s.signIn?.signedIn && t("magpie's sign-in to it is forgotten too."),
      t("Servers your agents have that aren't in the library stay as they are."),
    ]);
  }
  // Whether a server works, as magpie found by connecting to it: started
  // (or reached) and asked for its tools. Its row shows it as a dot and a
  // few words, the whole reason in its tooltip; a click checks it again.
  // A server that listed its tools shows them instead, by name and what
  // each says it does (nf1qaz2w on Discord), with Check again under them.
  const health = new Map(); // name → { key: the server as checked, h: what was found, null while checking, asked: when }
  const FAIL_POLL = 20000; // how often the page asks again about a server not working (retryFailed)
  const toolsOpen = new Set(); // the servers whose tools are shown
  // a command is started where its agents run, this computer or a WSL
  // distro (mcp_check_wsl.go): agents moved between them is a check anew,
  // and so is the router taking it or leaving it to the agents, which
  // start it in their project and the router in home (inProject)
  const healthKey = (s) => JSON.stringify([s.transport, s.command, s.args, s.env, s.url, s.headers, s.signIn,
    s.transport === "stdio" ? [...new Set((s.agents || []).map((a) => a.split("@wsl:")[1] || ""))].sort() : null,
    s.transport === "stdio" && !!lib.mcpHub && s.hub !== "direct"]);
  const toolList = (name) => { const h = health.get(name)?.h; return h?.state === "ok" ? h.toolList || [] : []; };
  // whether an agent the page shows gets the server, here or in a project
  // magpie keeps whose folder is there. The library keeps every agent it
  // gave a server to, those the page leaves out too: one hidden on the
  // Agents page, one no longer installed, one with no MCP of its own. A
  // server on only for those has every chip off, and isn't started for
  // them on its own (#1597, xiaozhu1337: ida-pro-mcp and windbg-mcp were)
  const inUse = (s) => {
    const shown = new Set(mcpAgents().map((a) => a.id)), inProjects = new Set(projectMCPAgents().map((a) => a.id));
    return (s.agents || []).some((id) => shown.has(id))
      || (lib.projects || []).some((p) => !p.missing && (p.servers?.[s.name] || []).some((id) => inProjects.has(id)));
  };
  // whether the library has it on for anyone at all, shown here or not
  const onAnywhere = (s) => !!s.agents?.length || (lib.projects || []).some((p) => p.servers?.[s.name]?.length);
  // a click checks a server again, or for the first time one in no use;
  // not while it is being checked
  function recheck(name, look) {
    const s = lib.servers.find((x) => x.name === name), e = health.get(name);
    if (s && (!e || e.h)) checkHealth([s], true, look);
  }
  // Reconnect: the server connected to anew where magpie holds it (the
  // router, Codex's sessions), its tools listed again and given to the
  // agents, then checked as a click checks it. Why its tools couldn't be
  // listed there is said, beside what the check found.
  function reconnectServer(name) {
    const s = lib.servers.find((x) => x.name === name), e = health.get(name);
    if (!s || (e && !e.h)) return;
    checkHealth([s], true, false, false, () => api("library/mcp/reconnect", { name }).then((r) => {
      if (r.error) status(r.error, "err");
      else if (r.servers?.[name]?.state === "ok") status(t("{name} reconnected", { name }), "ok", 1500);
      return r;
    }));
  }
  function healthEl(name) {
    const b = el("button", "lib-health");
    b.type = "button";
    b.dataset.server = name;
    b.onclick = (e) => {
      e.stopPropagation(); // the row opens the editor
      // a server that asks for a sign-in is signed in to from its status
      // (the owner: a click on "needs sign-in" signs in)
      const s = lib.servers.find((x) => x.name === name);
      if (mcpSigning?.name === name && mcpSigning.id) return editServer(s); // under way: its dialog has Cancel
      if (canSignIn(s)) return signInFromRow(s);
      // the agents sign in to it themselves: a click looks for their
      // sign-ins in the keychain too, which macOS may ask about first
      if (!toolList(name).length) return recheck(name, !!health.get(name)?.h?.canLook);
      if (toolsOpen.has(name)) toolsOpen.delete(name); else toolsOpen.add(name);
      paintHealth(name);
    };
    paintHealth(b);
    return b;
  }
  // toolsEl is the list a server's status opens: filled by paintHealth
  function toolsEl(name) {
    const box = el("div", "lib-tools");
    box.dataset.server = name;
    box.hidden = true;
    box.onclick = (e) => e.stopPropagation(); // reading or selecting it opens no editor
    paintTools(box);
    return box;
  }
  function paintTools(box) {
    const name = box.dataset.server, list = toolList(name);
    // while it is checked again the list stays as it was, so nothing under
    // the click moves until the answer comes
    if (health.get(name) && !health.get(name).h && !box.hidden) return;
    box.hidden = !(toolsOpen.has(name) && list.length);
    if (box.hidden) return box.replaceChildren();
    const ul = el("ul", "lib-toollist");
    const off = toolsOffOf(name);
    for (const tl of list) {
      const li = el("li", "lib-tool" + (off.includes(tl.name) ? " off" : ""));
      const txt = el("div", "lib-tooltxt");
      txt.append(el("span", "lib-toolname mono", tl.name));
      if (tl.description) txt.append(el("span", "lib-tooldesc", tl.description));
      li.append(txt, toolSwitch(name, tl.name, !off.includes(tl.name)));
      ul.append(li);
    }
    const parts = [ul];
    // the agents given it that can't leave out a single tool get them all,
    // which is said here rather than shown as off for them too
    const cant = (lib.servers.find((s) => s.name === name)?.agents || []).map(agentOf).filter((a) => a && a.mcp && !a.toolsOff);
    if (cant.length) parts.push(el("p", "lib-toolcant", t("{agents} can't turn off single tools: they get every tool of the server.", { agents: cant.map((a) => a.name).join(", ") })));
    const foot = el("div", "lib-toolfoot");
    const h = health.get(name).h;
    if (h.tools > list.length) foot.append(el("span", "note", t("{n} more not shown", { n: h.tools - list.length })));
    // Reconnect, not only a check: the router's own connection is made
    // anew and its list given to the agents (zhao_jiaxi_3261 on X: a
    // server's new tools reached them only on a restart)
    const again = button(t("Reconnect server"), "", () => reconnectServer(name));
    again.title = t("Connect to it anew and list its tools again. Agents get the new list without restarting magpie.");
    foot.append(el("span", "grow"), again);
    parts.push(foot);
    box.replaceChildren(...parts);
  }
  // Each tool has a switch (nf1qaz2w on Discord): one turned off is left
  // out by the agents given the server that can leave out a single tool.
  // A click flips its own switch at once and nothing else on the page, so
  // the list doesn't move under it; quick clicks are sent as one.
  const toolsSending = new Map(); // server → { want: the tools off, as last clicked }
  const toolsOffOf = (name) => toolsSending.get(name)?.want || lib.servers.find((s) => s.name === name)?.disabledTools || [];
  function toolSwitch(name, tool, on) {
    const s = toggle(on, t("{tool} on", { tool }), () => {});
    s.dataset.tool = tool;
    s.onclick = (e) => {
      e.stopPropagation();
      const now = s.getAttribute("aria-checked") !== "true";
      s.classList.toggle("on", now);
      s.setAttribute("aria-checked", String(now));
      s.closest("li")?.classList.toggle("off", !now);
      const cur = toolsOffOf(name);
      setToolsOff(name, now ? cur.filter((x) => x !== tool) : [...new Set([...cur, tool])].sort());
    };
    return s;
  }
  async function setToolsOff(name, want) {
    const w = toolsSending.get(name);
    if (w) { w.want = want; return; }
    const me = { want };
    toolsSending.set(name, me);
    let sent = null, v = null;
    try {
      while (!sent || sent.join("\n") !== me.want.join("\n")) {
        sent = me.want;
        v = await api("library/servers/tools", { name, names: sent });
      }
      toolsSending.delete(name);
      take(v);
      report(v, t("Tools of {name} saved", { name }));
    } catch (e) {
      toolsSending.delete(name);
      status(e.message, "err");
      // the switches go back to what the library has
      for (const box of page.querySelectorAll(`.lib-tools[data-server="${CSS.escape(name)}"]`)) {
        const off = toolsOffOf(name);
        for (const s of box.querySelectorAll(".lib-switch[data-tool]")) {
          const on = !off.includes(s.dataset.tool);
          s.classList.toggle("on", on);
          s.setAttribute("aria-checked", String(on));
          s.closest("li")?.classList.toggle("off", !on);
        }
      }
    }
  }
  // quiet asks again about servers shown as not working, which keep what
  // they show until the answer comes, and are painted only if it differs
  async function checkHealth(list, fresh, look, quiet, ask) {
    if (!list.length) return;
    const keys = new Map(list.map((s) => [s.name, healthKey(s)]));
    const was = new Map(), asked = Date.now();
    for (const [name, key] of keys) {
      if (quiet) { const e = health.get(name); was.set(name, JSON.stringify(e.h)); e.asking = true; e.asked = asked; continue; }
      health.set(name, { key, h: null, asked });
      paintHealth(name);
    }
    let got = {}, failed = null;
    try { got = (await (ask ? ask() : api("library/mcp/check", { names: [...keys.keys()], fresh: !!fresh, look: !!look }))).servers || {}; } catch (e) { failed = e.message; }
    let signIns = false;
    for (const [name, key] of keys) {
      // a server changed while it was checked has been asked for again
      if (health.get(name)?.key !== key) continue;
      if (quiet) {
        const e = health.get(name);
        if (!e.asking) continue; // a click's check meanwhile
        e.asking = false;
        // a quiet ask that failed leaves the row as it was
        if (!got[name] || JSON.stringify(got[name]) === was.get(name)) continue;
      }
      const h = got[name] || (failed ? { state: "error", why: "request", detail: failed } : null);
      // the check found magpie's sign-in run out (the server refused even
      // a renewed token): the row's tag says so, not "Signed in" beside
      // "needs sign-in" (新v学员 on Discord)
      const s = lib.servers.find((x) => x.name === name);
      if (h?.signIn && s && (!!h.signIn.signedIn !== !!s.signIn?.signedIn || !!h.signIn.dead !== !!s.signIn?.dead)) {
        s.signIn = h.signIn;
        health.set(name, { key: healthKey(s), h, asked });
        signIns = true;
        continue;
      }
      if (h) health.set(name, { key, h, asked }); else health.delete(name);
      paintHealth(name);
    }
    if (signIns) render();
  }
  // A server shown as not working is asked about again (李飞 on Discord: a
  // local server another app starts after magpie stayed "connection
  // refused" while every call through the router worked): at once when the
  // page or its MCP tab is opened, and while it is open, quietly, the
  // gateway deciding whether the failure's wait is over or the router
  // reached it since (failRetry, forgetFailed in mcp_check.go). One that
  // didn't answer in time isn't kept by the gateway, so only opening asks
  // it again.
  function retryFailed(fresh, since) {
    if (!lib || !page || page.hidden || tab !== "mcp" || document.hidden) return;
    const list = lib.servers.filter((s) => {
      const e = health.get(s.name);
      return e?.h?.state === "error" && !e.asking && e.key === healthKey(s) && (fresh || e.h.why !== "timeout") && Date.now() - (e.asked || 0) >= since;
    });
    if (list.length) checkHealth(list, fresh, false, true);
  }
  function healthWords(h, s) {
    const more = (x) => (h.detail ? x + "\n" + h.detail : x);
    const count = (n) => (n === 1 ? t("1 tool") : t("{n} tools", { n }));
    // it exits in home and lists its tools in a project folder, where an
    // agent starts it (fff-mcp, math_milian on Discord): fine for agents
    // that start it themselves, not those magpie runs it for, in home
    if (h.state === "ok" && h.project) return [count(h.tools), more(t("It started in a project folder and listed its tools, as an agent starts it there. It exits when started in your home folder"))];
    // it speaks only MCP 2026-07-28 on, which magpie speaks to it; an
    // agent given it directly connects with its own client
    if (h.state === "ok" && h.stateless) {
      const tip = lib.mcpHub
        ? t("It speaks only MCP {v}. The agents given it directly connect with their own clients, which may not speak it yet: turn on Through the MCP router in its editor, and magpie speaks it for them", { v: h.stateless })
        : t("It speaks only MCP {v}. The agents given it connect with their own clients, which may not speak it yet: turn on the MCP router, and magpie speaks it for them", { v: h.stateless });
      return [count(h.tools) + " · MCP " + h.stateless, tip];
    }
    if (h.state === "ok") return [count(h.tools), t("It started and listed its tools")];
    // an agent signed in to it on its own (Claude Code's /mcp, in WSL too)
    // uses it, though magpie's check, without that sign-in, was asked for
    // one: the row says who, not "needs sign-in" (CyberCaius on Discord)
    if (h.state === "auth" && h.agentSignIn?.length) {
      const names = h.agentSignIn.map(nameOf);
      const text = t("signed in in {agent}", { agent: names[0] }) + (names.length > 1 ? " +" + (names.length - 1) : "");
      // kept out of the router: each agent connects with its own sign-in
      if (h.why === "own") return [text, t("{agents}: signed in to it on its own, and uses it. magpie's check doesn't have that sign-in, so it can't list the tools", { agents: names.join(", ") })];
      return [text, t("{agents}: signed in to it on its own, and uses it. magpie's check doesn't have that sign-in, so it can't list the tools: open it to sign in once in magpie too", { agents: names.join(", ") })];
    }
    // each agent given it connects to it and signs in itself, which
    // magpie's check, with no sign-in, can't stand for (qingnianxiaozhe on
    // X: Figma signed in to in Claude Code, Codex and agy said "needs
    // sign-in")
    if (h.state === "auth" && h.why === "own") {
      const tip = t("The agents given it connect to it themselves, each with its own sign-in, which magpie can't see. Its check, without one, was asked to sign in");
      return [t("agents sign in"), h.looked ? tip + "\n" + t("No sign-in of Claude Code's or Codex's to it is in the keychain") : tip];
    }
    if (h.state === "auth") {
      const why = h.oauth
        ? (s?.transport === "http" ? t("The server asks for a sign-in — open it to sign in once in magpie") : t("The server asks for a sign-in"))
        : t("The server refused magpie (HTTP {code}) — a key in its headers may be missing or wrong", { code: h.code || 401 });
      return [t("needs sign-in"), h.detail ? why + "\n" + h.detail : why];
    }
    switch (h.why) {
      case "home": return [t("won't start in home"), more(t("It exits when started in your home folder, where magpie runs it for the agents given it, and works in a project folder. Turn off Through the MCP router in its editor, so each agent starts it in its own project"))];
      // Chrome DevTools' or Playwright's server in magpie's container: its
      // tools are listed, and each fails for want of a Chrome
      case "notfound": return [t("can't start: {cmd} not found", { cmd: h.detail }), t("Can't start it: there is no {cmd} on the PATH magpie has", { cmd: h.detail })];
      case "start": return [t("can't start"), more(t("Can't start it"))];
      case "exited": return [h.code ? t("exited ({code})", { code: h.code }) : t("exited"), more(h.code ? t("It exited with code {code} before listing its tools", { code: h.code }) : t("It exited before listing its tools"))];
      // which step went unanswered, and for how long (#1467): a slow server
      // lists its tools long after it initialized
      case "timeout": {
        const n = Math.round((h.waited || 0) / 1000);
        if (!h.step) return [t("no answer"), more(t("No answer in {n} seconds", { n }))];
        return [t("no answer to {step}", { step: h.step }), more(t("No answer to {step} in {n} seconds", { step: h.step, n }))];
      }
      case "http": return ["HTTP " + h.code, t("The server answered {status}", { status: h.detail })];
      case "refused": return [t("connection refused"), more(t("Nothing is listening at that address"))];
      case "unreachable": return [t("can't reach"), more(t("Can't reach the server"))];
      case "protocol": return [t("bad reply"), more(t("It answered, but not as an MCP server does"))];
      // it takes only MCP versions with no initialize (2026-07-28 on,
      // #6137): the router can't open it; an agent's own client can
      case "version": return [t("needs MCP {v}", { v: h.detail }), t("It speaks only MCP {v}, which the MCP router doesn't speak yet. Turn off Through the MCP router in its editor, so each agent connects to it itself", { v: h.detail })];
      // the same, given to each agent directly: their own clients connect
      case "version-direct": return [t("MCP {v}", { v: h.detail }), t("magpie can't check it: it speaks only MCP {v}, which magpie doesn't speak yet. The agents given it connect to it themselves", { v: h.detail })];
      // a renewal the server rate-limited (429): still signed in, and
      // renewed once the server's wait is over (#7451)
      case "ratelimited": return [t("renewal rate-limited"), more(t("The server is limiting how often magpie renews its sign-in. It stays signed in, and magpie renews it once the wait is over"))];
      // a renewal whose token endpoint answered 5xx or couldn't be reached
      // (#7915): still signed in, backed off and retried
      case "renewal-unavailable": return [t("renewal failed, retrying"), more(t("The sign-in is kept. Renewal will be tried again after a wait"))];
      // a ${NAME} magpie's own environment hasn't; an agent started from a
      // shell that has it still gets it
      case "novar": return [t("{names} not set", { names: h.detail }), t("magpie can't check it: {names} isn't set where magpie runs. An agent started where it is set still gets it", { names: h.detail })];
      // the agents given it run in a WSL distro that isn't running, which
      // a check doesn't start: nothing is known of the server
      case "wsldown": return [t("WSL {distro} not running", { distro: h.detail }), t("magpie can't check it: the agents given it run in WSL {distro}, which isn't running, and a check doesn't start it", { distro: h.detail })];
      default: return [t("couldn't check"), more(t("magpie couldn't check it"))];
    }
  }
  // paintHealth fills a row's status in place, by the button or the
  // server's name, so a check ending moves nothing on the page
  function paintHealth(x) {
    // the hub's count of tools follows each check
    const stats = page.querySelector(".lib-hubstats");
    if (stats) stats.textContent = stats.title = hubStats();
    page.querySelectorAll(".lib-twins").forEach(paintTwins);
    const boxes = typeof x === "string" ? page.querySelectorAll(`.lib-health[data-server="${CSS.escape(x)}"]`) : [x];
    for (const b of boxes) {
      const e = health.get(b.dataset.server);
      b.removeAttribute("aria-expanded");
      if (!e) {
        // one in no use waits for a click (#1597); one in use is about
        // to be checked
        const s = lib.servers.find((x) => x.name === b.dataset.server);
        b.hidden = !s || inUse(s);
        b.className = "lib-health idle";
        b.replaceChildren(el("span", "", t("not checked")));
        b.title = t(s && onAnywhere(s) ? "No agent shown here has it on, so it isn't checked on its own" : "No agent has it, so it isn't checked on its own") + "\n" + t("Click to check it");
        continue;
      }
      b.hidden = false;
      const sg = mcpSigning?.name === b.dataset.server ? mcpSigning : null;
      if (sg && (sg.state === "starting" || sg.state === "waiting")) {
        b.className = "lib-health auth";
        b.replaceChildren(el("span", "", sg.state === "starting" ? t("Opening the sign-in…") : t("Finish signing in in your browser…")));
        b.title = t("Click to see the sign-in");
        continue;
      }
      if (!e.h) {
        b.className = "lib-health checking";
        b.replaceChildren(el("span", "", t("checking…")));
        b.title = t("Connecting to it to list its tools");
        continue;
      }
      let [text, tip] = healthWords(e.h, lib.servers.find((s) => s.name === b.dataset.server));
      // a command agents in WSL start is checked where they run: the tip
      // says where, and a failure which place it was (loong on Discord)
      const places = (e.h.checked || []).map((p) => (p ? "WSL " + p : "Windows"));
      if (places.length && e.h.state === "ok") tip += "\n" + t("Checked in: {places}", { places: places.join(", ") });
      else if (places.length) {
        text += " · " + places[places.length - 1];
        tip += "\n" + t("Failed in: {place}", { place: places[places.length - 1] });
      }
      // a check magpie couldn't make for want of a variable only the
      // agent's own launch sets says nothing of the server, so it isn't
      // painted as broken (#2308, ASD-max: Codex's host-only codex_app,
      // whose pipe Codex itself hands it)
      b.className = "lib-health " + (e.h.state === "ok" || e.h.agentSignIn?.length ? "ok" : e.h.why === "own" ? "unknown" : e.h.state === "auth" || e.h.why === "ratelimited" || e.h.why === "renewal-unavailable" ? "auth" : e.h.why === "novar" || e.h.why === "wsldown" || e.h.why === "version-direct" ? "unknown" : "err");
      b.replaceChildren(el("span", "", text));
      if (toolList(b.dataset.server).length) {
        const open = toolsOpen.has(b.dataset.server);
        b.classList.add("has-list");
        b.setAttribute("aria-expanded", String(open));
        b.title = tip + "\n" + (open ? t("Click to hide them") : t("Click to see them"));
      } else b.title = tip + "\n" + (canSignIn(lib.servers.find((s) => s.name === b.dataset.server)) ? t("Click to sign in") : e.h.canLook ? t("Click to look for their sign-ins in the keychain too (macOS may ask first)") : t("Click to check again"));
    }
    const name = typeof x === "string" ? x : x.dataset.server;
    for (const box of page.querySelectorAll(`.lib-tools[data-server="${CSS.escape(name)}"]`)) paintTools(box);
  }

  // magpie's sign-in to a remote server (#615): signed in once here, and
  // every agent given the server reaches it through magpie, with it
  let mcpSigning = null; // { name, id, state, error } while one is under way
  let signDraw = null; // the open dialog's sign-in box, drawn as a sign-in moves
  function signMoved(name) {
    if (signDraw && !signDraw.box.isConnected) signDraw = null;
    signDraw?.draw();
    if (name) paintHealth(name);
  }
  // one the row's status signs in to: a remote server that asked for a
  // sign-in, unless an agent's own sign-in already uses it
  function canSignIn(s) {
    const h = s && health.get(s.name)?.h;
    return !!h && s.transport === "http" && h.state === "auth" && !!h.oauth && !h.agentSignIn?.length && h.why !== "own";
  }
  // a sign-in from a row's status, as the dialog's Sign in starts one; the
  // dialog opens when the user has something to do there: the browser
  // didn't open (the link to open by hand) or the sign-in failed
  async function signInFromRow(s) {
    const name = s.name;
    mcpSigning = { name, state: "starting" };
    signMoved(name);
    try {
      const st = await api("library/mcp-signin", { name });
      if (mcpSigning?.name !== name || mcpSigning.id) return; // canceled
      if (web && st.url && !st.linkOnly) api("open", { url: st.url }).catch(() => {});
      mcpSigning = { ...st, name };
      signMoved(name);
      if (st.openError || st.linkOnly) editServer(s);
      followSignIn(st.id, name);
    } catch (e) {
      if (mcpSigning?.name !== name) return;
      mcpSigning = { name, state: "failed", error: t(e.message) };
      // made direct when it admits only the apps it lists (refusedAt)
      await api("library").then(take, () => {});
      if (mcpSigning?.name !== name) return;
      signMoved(name);
      editServer(lib.servers.find((x) => x.name === name) || s);
    }
  }
  // followed with the dialog closed too, for the row to say it's signed in
  async function followSignIn(id, name) {
    while (mcpSigning?.id === id) {
      await new Promise((r) => setTimeout(r, 800));
      let st;
      try { st = await api("library/mcp-signin/" + id); } catch { continue; }
      if (mcpSigning?.id !== id) return;
      if (st.state === "waiting") continue;
      if (st.state === "done") {
        mcpSigning = null;
        await api("library").then(take, () => {});
        status(t("Signed in to {name} — the agents given it use magpie's sign-in", { name }), "ok");
        render();
      } else mcpSigning = st.state === "canceled" ? null : { ...st, name };
      signMoved(name);
      return;
    }
  }
  // name is the server as saved ("" for one being added); ready saves what
  // the editor shows when it isn't that (a URL changed to the one that
  // signs in, as Exa's ?login) and gives the name it's saved as, for the
  // sign-in to be to the server the form shows. ready.saves says it would
  // save, and the button then says so; box.redraw draws it again as the
  // form changes
  function signInBox(name, ready) {
    const box = el("div", "lib-signin");
    const draw = () => {
      box.replaceChildren();
      const cur = lib.servers.find((x) => x.name === name)?.signIn || {};
      const sg = mcpSigning?.name === name ? mcpSigning : null;
      const line = el("div", "lib-signin-line");
      if (sg && (sg.state === "starting" || sg.state === "waiting")) {
        line.append(el("span", "note", sg.state === "starting" ? t("Opening the sign-in…") : t("Finish signing in in your browser…")),
          button(t("Cancel"), "", async () => {
            if (sg.id) await api("library/mcp-signin/" + sg.id + "/cancel", {}).catch(() => {});
            mcpSigning = null;
            draw();
            signMoved(name);
          }));
      } else if (cur.accounts?.length > 1) {
        // several sign-ins: the one in use is what every agent is given
        box.append(acctList(cur.accounts.map((a) => ({ id: a.id, name: a.label || t("Account {n}", { n: cur.accounts.indexOf(a) + 1 }), on: a.active, bad: a.dead })), "signin", name, draw));
        line.append(addSign(), el("span", "grow"), button(t("Sign out"), "", signOut));
      } else if (cur.signedIn && !cur.dead) {
        line.append(tag(t("Signed in"), "lib-signed"), el("span", "note", t("The agents given it use magpie's sign-in")), el("span", "grow"), name ? addSign() : "", button(t("Sign out"), "", signOut));
      } else {
        if (cur.dead) line.append(tag(t("Sign-in ran out"), "warn"));
        line.append(button(ready?.saves?.() ? t("Save and sign in") : cur.dead ? t("Sign in again") : t("Sign in"), "action", () => start()));
      }
      box.append(line);
      // the browser didn't start (#2043): the page to open by hand, rather
      // than waiting on one that never opened until the sign-in times out;
      // or the user keeps sign-in pages to a browser of their own
      // (settings.SignInLinkOnly): the link to copy there, or open here
      if (sg?.state === "waiting" && (sg.openError || sg.linkOnly) && sg.url) {
        box.append(sg.linkOnly
          ? el("div", "note", t("magpie didn't open the sign-in page, as set in Settings. Copy the link below into the browser you sign in with."))
          : el("div", "lib-signin-err", t("magpie couldn't open your browser: {error}. Open the sign-in link below in a browser yourself.", { error: sg.openError })));
        const link = el("div", "lib-signin-link");
        const u = el("code", "", sg.url);
        u.title = sg.url;
        const cp = copyBtn(sg.url, t("Sign-in link"));
        cp.title = t("Copy link");
        link.append(u, cp);
        if (sg.linkOnly) link.append(button(t("Open in browser"), "", () => browse(sg.url)));
        box.append(link);
      }
      // a browser that can't reach magpie's loopback callback (magpie on a
      // server or in Docker, the page open on another machine) ends on a
      // page that won't load: its whole address, pasted, carries the code
      // to finish the sign-in (@OoopsHh on X)
      if (sg?.state === "waiting" && sg.pasteCallback) {
        box.append(el("div", "note", t("If the page the browser ends on won't load (magpie runs on a server or in Docker), copy its whole address and paste it here.")));
        const form = el("form", "lib-signin-callback");
        const u = field2(sg.cbURL || "", t("Callback URL"), () => {});
        u.classList.add("mono");
        u.setAttribute("aria-label", t("Callback URL"));
        u.autocomplete = "off";
        u.disabled = !!sg.cbBusy;
        const finish = async (e) => {
          if (e) { e.preventDefault(); e.stopPropagation(); }
          const val = (sg.cbURL || "").trim();
          if (!val || sg.cbBusy || mcpSigning !== sg) return;
          sg.cbBusy = true;
          sg.cbErr = "";
          draw();
          try {
            await api("library/mcp-signin/" + sg.id + "/callback", { url: val });
            // followSignIn sees the sign-in done and finishes the box
          } catch (err) {
            if (mcpSigning !== sg) return;
            sg.cbBusy = false;
            sg.cbErr = t(err.message);
            draw();
          }
        };
        const go = button(t("Finish sign-in"), "action", finish);
        go.type = "submit";
        go.disabled = !(sg.cbURL || "").trim() || !!sg.cbBusy;
        u.oninput = () => { sg.cbURL = u.value; go.disabled = !u.value.trim() || !!sg.cbBusy; };
        u.onkeydown = (e) => { e.stopPropagation(); if (e.isComposing || e.keyCode === 229) return; if (e.key === "Enter") finish(e); };
        form.onsubmit = finish;
        form.append(u, go);
        box.append(form);
        if (sg.cbErr) box.append(el("div", "lib-signin-err", sg.cbErr));
      }
      if (sg?.state === "failed") box.append(el("div", "lib-signin-err", sg.error));
    };
    // another sign-in to the server, called what the reader types
    let adding = false;
    function addSign() {
      if (!adding) return button(t("＋ Add account"), "lib-addacct", () => { adding = true; draw(); box.querySelector(".lib-acct-new input")?.focus(); });
      const f = el("span", "lib-acct-new");
      const i = field2("", t("Name"), () => {});
      i.maxLength = 60;
      const go = () => { adding = false; start(i.value.trim()); };
      i.addEventListener("keydown", (e) => { if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); e.stopPropagation(); go(); } });
      f.append(i, button(t("Sign in"), "action", go), button(t("Cancel"), "", () => { adding = false; draw(); }));
      return f;
    }
    async function start(label) {
      const was = name;
      mcpSigning = { name, state: "starting" };
      draw();
      try {
        if (ready) {
          const saved = await ready();
          // canceled while it was saved
          if (mcpSigning?.name !== was || mcpSigning.id) return;
          name = saved;
          mcpSigning = { name, state: "starting" };
        }
        const st = await api("library/mcp-signin", typeof label === "string" ? { name, add: true, label } : { name });
        if (web && st.url && !st.linkOnly) api("open", { url: st.url }).catch(() => {});
        mcpSigning = { ...st, name };
        draw();
        followSignIn(st.id, name);
      } catch (e) {
        if (!mcpSigning) return; // canceled
        // magpie's words in the reader's language, where it has them
        mcpSigning = { name, state: "failed", error: t(e.message) };
        draw();
        // a server that admits only the apps it lists is made direct
        // (refusedAt, #1619): the rows, and the form's Save, take it
        await api("library").then(take, () => {});
        render();
        ready?.failed?.(e.message);
      }
    }
    async function signOut() {
      try {
        take(await api("library/mcp-signout", { name }));
        status(t("Signed out of {name} — the agents are given the server's own address again", { name }), "ok");
        render();
        draw();
      } catch (e) { status(e.message, "err", 6000); }
    }
    box.redraw = draw;
    signDraw = { box, draw };
    draw();
    return box;
  }

  // the accounts of a server, one in use (Elorynth on X): a click on a row
  // puts it in use, in place; every agent given the server follows. kind is
  // "signin" for magpie's OAuth sign-ins, "header" for sets of headers
  function acctList(rows, kind, name, redraw) {
    const list = el("div", "lib-accts");
    list.setAttribute("role", "radiogroup");
    const call = async (op, id) => {
      try {
        take(await api("library/mcp-account", { name, kind, op, id }));
        render();
        redraw();
      } catch (e) { status(e.message, "err", 6000); }
    };
    for (const r of rows) {
      const row = el("div", "lib-acct" + (r.on ? " on" : ""));
      const pick = el("button", "lib-acct-pick");
      pick.setAttribute("role", "radio");
      pick.setAttribute("aria-checked", r.on ? "true" : "false");
      pick.append(el("span", "lib-acct-dot"), el("span", "lib-acct-name", r.name));
      if (r.bad) pick.append(tag(t("Sign-in ran out"), "warn"));
      pick.onclick = (e) => { e.stopPropagation(); if (!r.on) call("use", r.id); };
      row.append(pick);
      if (r.id !== "") {
        const x = button("", "lib-x", () => call("remove", r.id));
        x.append(svg("M4.5 4.5l7 7M11.5 4.5l-7 7", 11, 1.6));
        x.title = t("Remove");
        row.append(x);
      }
      list.append(row);
    }
    return list;
  }
  // Authorization headers a server can be asked with, besides its own
  function headerAccounts(name) {
    const box = el("div", "lib-hdr-accts");
    let adding = false;
    const draw = () => {
      box.replaceChildren();
      const s = lib.servers.find((x) => x.name === name);
      if (!s) return;
      const l = s.accounts || [];
      if (l.length) {
        box.append(acctList([{ id: "", name: t("Default"), on: !s.account }, ...l.map((a) => ({ id: a.id, name: a.name, on: a.id === s.account }))], "header", name, draw));
      }
      if (!adding) {
        box.append(button(t("＋ Add account"), "lib-addacct", () => { adding = true; draw(); box.querySelector(".lib-acct-form input")?.focus(); }));
        return;
      }
      const form = el("div", "lib-acct-form");
      let label = "", headers = { Authorization: "" };
      const add = async () => {
        try {
          take(await api("library/mcp-account", { name, kind: "header", op: "add", label, headers }));
          adding = false;
          render();
          draw();
        } catch (e) { status(e.message, "err", 6000); }
      };
      const n = field2("", t("Name"), (v) => { label = v; });
      n.maxLength = 60;
      form.append(n, pairs(headers, "Authorization", "Bearer …", (v) => { headers = v; }),
        el("div", "lib-acct-act"), );
      form.lastChild.append(button(t("Add"), "action", add), button(t("Cancel"), "", () => { adding = false; draw(); }));
      box.append(form);
    };
    box.redraw = draw;
    draw();
    return box;
  }

  // A few agents' names and the rest counted, for a found row's tag: a
  // server that differs in a dozen agents named them all, and the tag
  // took the row's width from its name and its Bring in (Hank on
  // Discord). Its title names them all.
  function fewNames(ids) {
    const names = ids.map(nameOf);
    return names.length > 3 ? t("{first} and {n} more", { first: names.slice(0, 2).join(", "), n: names.length - 2 }) : names.join(", ");
  }

  function foundServerRow(f) {
    const s = f.server;
    const row = el("div", "row lib-row lib-foundserver");
    const who = el("div", "who");
    const nm = el("div", "name mono", s.name);
    who.append(nm);
    const sub = el("div", "sub mono", serverLine(s));
    sub.title = serverLine(s);
    who.append(sub);
    const have = el("div", "lib-have");
    haveIcons(have, s.agents, "sameMCP", { make: icon });
    row.append(mark(f.icon, s.transport === "stdio" ? GLYPH.cmd : GLYPH.web), who, have);
    if (f.others?.length) row.append(tag(t("differs in {agents}", { agents: fewNames(f.others) }), "warn", t("{agents} has another server by this name; bringing this one in leaves that one as it is", { agents: f.others.map(nameOf).join(", ") })));
    const b = button(t("Bring in"), "action", (e, b) => bringInMenu(b, "servers", [f]));
    b.title = t("Keeps it in the library: {agents} go on having it, and you can give it to the others", { agents: s.agents.map(nameOf).join(", ") });
    // gone from the agents' own MCP settings without bringing it in first
    // (#1618), as a skill of their own is (#1303)
    const rm = button("", "lib-icon danger", () => confirmRemoveFoundServer(f));
    rm.append(svg(GLYPH.trash, 13, 1.4));
    rm.title = t("Remove");
    if (pickFound === "servers") return foundPickRow(row, s.name);
    row.append(b, rm);
    row.onclick = (e) => { if (foundServersShown().length > 1 && mcpAgents().length) modPick(e, "servers", s.name, true); };
    return row;
  }

  // the servers of the agents' own that are theirs to bring in: one the
  // agent's app puts there itself (Codex's node_repl) is left as it is
  function foundServersShown() { return agentless() ? [] : lib.foundServers.filter((f) => !f.own); }

  function confirmRemoveFoundServer(f) {
    const s = f.server;
    const ed = el("div", "editor lib-editor");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.trash), el("b", "", t("Remove {name}?", { name: s.name })));
    ed.append(head);
    const agents = s.agents.map(nameOf).filter(Boolean);
    ed.append(el("p", "lib-confirm", t("It is taken out of the MCP settings of {agents}. Each file is copied to magpie's backups before it changes.", { agents: agents.join(", ") })));
    if (f.others?.length) ed.append(el("p", "lib-confirm", t("{agents} has another server by this name; that one stays.", { agents: f.others.map(nameOf).join(", ") })));
    const bar = el("div", "bar");
    const go = button(t("Remove"), "primary danger-fill", async () => { if (await change("servers/remove-found", { name: s.name }, t("{name} removed", { name: s.name }))) closeLibModal(true); });
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click() };
    openLib(ed);
  }

  // A command line split the way a shell would, quotes and all.
  function words(s) {
    const out = [];
    let cur = "", q = "", any = false;
    for (let i = 0; i < s.length; i++) {
      const c = s[i];
      if (q) {
        // on Windows "" in quotes is one ", as quote() writes it
        if (c === q && WIN_LINE && q === '"' && s[i + 1] === '"') cur += s[++i];
        else if (c === q) q = "";
        else if (c === "\\" && q === '"' && !WIN_LINE && i + 1 < s.length) cur += s[++i];
        else cur += c;
      } else if (c === "'" || c === '"') { q = c; any = true; }
      else if (c === "\\" && !WIN_LINE && i + 1 < s.length) { cur += s[++i]; any = true; }
      else if (/\s/.test(c)) { if (cur || any) out.push(cur); cur = ""; any = false; }
      else cur += c;
    }
    if (cur || any) out.push(cur);
    return out;
  }

  // The servers in JSON the user pasted: a README's {"mcpServers": {...}},
  // one server's entry, or VS Code's {"servers": {...}}.
  // Remove commas before a closing bracket only when they are outside a JSON
  // string, so a value such as "x,]" keeps its literal comma
  const closer = /\s*[}\]]/y;
  function jsonWithoutTrailingCommas(text) {
    let out = "", string = false, escape = false;
    for (let i = 0; i < text.length; i++) {
      const c = text[i];
      if (string) {
        out += c;
        if (escape) escape = false;
        else if (c === "\\") escape = true;
        else if (c === '"') string = false;
        continue;
      }
      if (c === '"') { string = true; out += c; continue; }
      // looked at where it stands, not on a copy of the rest: a long paste
      // has many commas
      if (c === ",") { closer.lastIndex = i + 1; if (closer.test(text)) continue; }
      out += c;
    }
    return out;
  }

  function serversIn(text) {
    let v;
    const source = text.trim();
    try { v = JSON.parse(source); } catch {
      try { v = JSON.parse(jsonWithoutTrailingCommas(source)); } catch {
        try { v = JSON.parse("{" + jsonWithoutTrailingCommas(source).replace(/,\s*$/, "") + "}"); } catch { return null; }
      }
    }
    if (!v || typeof v !== "object") return null;
    const map = v.mcpServers || v.servers || v.mcp || v.context_servers || null;
    const one = (name, e) => {
      if (!e || typeof e !== "object") return null;
      const url = e.url || e.serverUrl || e.httpUrl || e.uri;
      const s = { name: (name || "").replace(/[^A-Za-z0-9_-]+/g, "-").replace(/^-+|-+$/g, ""), env: {}, headers: {} };
      if (url) {
        s.transport = e.type === "sse" || e.transport === "sse" || /\/sse\/?$/.test(url) ? "sse" : "http";
        s.url = url;
        s.headers = { ...(e.headers || e.http_headers || {}) };
      } else if (e.command) {
        s.transport = "stdio";
        const cmd = Array.isArray(e.command) ? e.command : [e.command];
        s.command = String(cmd[0]);
        s.args = [...cmd.slice(1), ...(e.args || [])].map(String);
        s.env = { ...(e.env || e.environment || {}) };
      } else return null;
      return s;
    };
    if (map && typeof map === "object") {
      return Object.entries(map).map(([n, e]) => one(n, e)).filter(Boolean);
    }
    if (v.command || v.url || v.serverUrl || v.httpUrl) { const s = one(v.name || "", v); return s ? [s] : null; }
    const entries = Object.entries(v).filter(([, e]) => e && typeof e === "object" && (e.command || e.url || e.serverUrl || e.httpUrl));
    return entries.length ? entries.map(([n, e]) => one(n, e)).filter(Boolean) : null;
  }

  // Key–value rows for a server's environment or headers.
  function pairs(obj, keyHint, valHint, onChange) {
    const box = el("div", "lib-pairs");
    const rows = Object.entries(obj || {});
    const emit = () => onChange(Object.fromEntries(rows.filter(([k]) => k.trim()).map(([k, v]) => [k.trim(), v])));
    const draw = () => {
      box.replaceChildren();
      rows.forEach((r, i) => {
        const line = el("div", "lib-pair");
        const k = field2(r[0], keyHint, (v) => { r[0] = v; emit(); });
        const v = field2(r[1], valHint, (x) => { r[1] = x; emit(); });
        const x = button("", "lib-x", () => { rows.splice(i, 1); emit(); draw(); });
        x.append(svg("M4.5 4.5l7 7M11.5 4.5l-7 7", 11, 1.6));
        x.title = t("Remove");
        line.append(k, v, x);
        box.append(line);
      });
      box.append(button(t("＋ Add"), "lib-addpair", () => { rows.push(["", ""]); draw(); box.querySelectorAll(".lib-pair input")[rows.length * 2 - 2]?.focus(); }));
    };
    draw();
    return box;
  }
  function field2(value, placeholder, onInput) {
    const i = el("input");
    i.type = "text";
    i.value = value || "";
    i.placeholder = placeholder || "";
    i.spellcheck = false;
    i.autocomplete = "off";
    i.oninput = () => onInput(i.value);
    // an Enter or Escape that ends an input method's composition (a
    // Chinese description, #2011) is the IME's, not a save or a close
    i.onkeydown = (e) => { e.stopPropagation(); if (e.isComposing || e.keyCode === 229) return; if (e.key === "Escape") closeLibModal(); else if (e.key === "Enter" && modal?.save) { e.preventDefault(); modal.save(); } };
    return i;
  }

  // lineBox is a command line in a box that wraps, so a long one (npx
  // with a database's host, user, password and name, hema_17384 on
  // Discord) is read and edited whole. It is still one line: Enter saves,
  // and a line break is a space between words, a shell's \ before it too.
  function lineBox(value, placeholder, onInput) {
    const ta = el("textarea", "lib-text small mono lib-cmd");
    ta.rows = 1;
    ta.value = value || "";
    ta.placeholder = placeholder || "";
    ta.spellcheck = false;
    ta.setAttribute("autocapitalize", "off");
    ta.setAttribute("autocorrect", "off");
    ta.oninput = () => onInput(WIN_LINE ? ta.value : ta.value.replace(/\\\r?\n/g, " "));
    ta.onkeydown = (e) => { e.stopPropagation(); if (e.isComposing || e.keyCode === 229) return; if (e.key === "Escape") closeLibModal(); else if (e.key === "Enter" && modal?.save) { e.preventDefault(); modal.save(); } };
    autosize(ta, 27);
    return ta;
  }

  // noteBox is the user's note on a server or a skill (youyo.p on Discord:
  // with many, which is which and when to use it). One line of at most 200
  // characters, as a hook's description (#2011); the library alone keeps
  // it, and no agent is given it.
  const NOTE_MAX = 200;
  function noteBox(value, placeholder, onInput) {
    const ta = el("textarea", "lib-text small lib-notein");
    ta.rows = 1;
    ta.value = value || "";
    ta.placeholder = placeholder;
    ta.maxLength = NOTE_MAX;
    ta.oninput = () => onInput(ta.value);
    ta.onkeydown = (e) => { e.stopPropagation(); if (e.isComposing || e.keyCode === 229) return; if (e.key === "Escape") closeLibModal(); else if (e.key === "Enter" && modal?.save) { e.preventDefault(); modal.save(); } };
    autosize(ta, 27);
    return ta;
  }
  const noteHint = () => t("Optional: what it's for and when to use it, in any language. Only the library keeps it; no agent is given it");

  // refHint: how a value is read from a variable (#1250)
  const refHint = () => t("A value can name a variable, as {ref}: each agent is given it in its own way, so the token stays out of its settings", { ref: "${NAME}" });

  // the start of mcpauth.ErrNoRegistration
  const NO_REGISTRATION = "the server's sign-in doesn't let an app register itself";
  // a server's own OAuth app, to tell a changed one: "" for none
  const appOf = (x) => (x?.transport === "http" && x.oauth?.clientId ? JSON.stringify([x.oauth.clientId, x.oauth.clientSecret || "", x.oauth.callbackPort || 0]) : "");

  // A saved server's icon, in its editor, is a button: a picture of the
  // user's own in place of the one found for it (@qingnianxiaozhe on X: a
  // local server has none), kept on this computer alone
  // (library/server_icon.go). Removed, the one found shows again.
  // look gives the icon and the glyph the editor shows now
  function serverIconPick(s, look) {
    const b = el("button", "lib-iconpick");
    b.type = "button";
    b.setAttribute("aria-haspopup", "menu");
    b.setAttribute("aria-expanded", "false");
    b.setAttribute("aria-label", t("Icon"));
    const draw = () => b.replaceChildren(mark(...look()));
    b.redraw = draw;
    draw();
    const file = el("input");
    file.type = "file";
    file.accept = "image/png,image/jpeg,image/webp,image/svg+xml,.svg";
    file.hidden = true;
    const set = async (data) => {
      if (!(await change("mcp-icon", { name: s.name, data }))) return;
      const now = lib.servers?.find((x) => x.name === s.name);
      s.icon = now?.icon || "";
      s.ownIcon = now?.ownIcon || "";
      draw();
    };
    file.onchange = async () => {
      const f = file.files[0];
      file.value = "";
      if (!f) return;
      if (f.type && !/^image\/(png|jpeg|webp|svg\+xml)$/.test(f.type)) return status(t("Use a PNG, JPEG, WebP or SVG picture"), "err", 6000);
      if (f.size > 4 << 20) return status(t("The picture is over 4 MB; pick a smaller one"), "err", 6000);
      // as base64 in JSON: the app's web view drops a File sent as the body
      const bytes = new Uint8Array(await f.arrayBuffer());
      let bin = "";
      for (let i = 0; i < bytes.length; i += 0x8000) bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
      await set(btoa(bin));
    };
    b.onclick = (e) => {
      e.stopPropagation();
      const items = [{ v: "pick", name: "Change Icon…", note: "" }];
      if (s.ownIcon) items.push({ v: "remove", name: "Remove Custom Icon", note: "" });
      openProtoMenu(b, items, "", (v) => v === "pick" ? file.click() : set(""), "Icon");
    };
    return [b, file];
  }
  function editServer(s, prefill) {
    const all = mcpAgents();
    const d = prefill || (s ? structuredClone(s) : { name: "", transport: "stdio", command: "", args: [], env: {}, url: "", headers: {}, agents: (all).map((a) => a.id) });
    if (!d.env) d.env = {};
    if (!d.headers) d.headers = {};
    d.note = d.note || "";
    const ed = el("div", "editor lib-editor");
    const head = el("div", "ehead lib-serverhead");
    // its own icon while it runs as it did, or the one the user gave it;
    // another way of running is another server
    const look = () => [s && (s.ownIcon || d.transport === s.transport) ? s.icon : "", d.transport === "stdio" ? GLYPH.cmd : GLYPH.web];
    const headIcon = () => head.firstChild.redraw ? head.firstChild.redraw() : head.firstChild.replaceWith(mark(...look()));
    head.append(...(s ? serverIconPick(s, look) : [mark(...look())]), el("b", "", s ? s.name : t("New MCP server")));
    if (!s) head.append(el("span", "note", t("or paste its JSON anywhere here")));
    // the form, or the server as JSON (hema_17384 on Discord), in Claude
    // Code's .mcp.json shape, as Copy config gives it: read whole, edited,
    // pasted over. The note, the agents and sync are the library's own and
    // stay in the form below it
    let view = "form", jsonBad = "";
    const viewBox = el("div", "lib-viewpick");
    const viewSegs = () => segs([["form", t("Form")], ["json", "JSON"]], view, (v) => {
      if (v === "form" && jsonBad) { err.textContent = jsonBad; viewBox.replaceChildren(viewSegs()); return; }
      view = v;
      err.textContent = "";
      draw();
      (view === "json" ? top.querySelector(".lib-json") : name).focus();
    });
    viewBox.append(viewSegs());
    head.append(viewBox);
    ed.append(head);
    // its check (skillcheck.js): what its settings and the code it runs
    // hold, with Remove beside a warning
    if (s && !s.bridge) {
      const check = el("div", "lib-scanbox");
      ed.append(check);
      withCheck((c) => c.server.viewSection(s.name, check, { remove: () => confirmRemoveServer(s) }));
    }
    const err = el("div", "editor-error");

    let signBox = null; // the sign-in's, for its button to say it saves
    // a sign-in saves the form first only to sign in to another server than
    // the saved one; see ready
    ready.saves = () => !s || d.name !== s.name || d.transport !== s.transport || d.url !== (s.url || "") || appOf(d) !== appOf(s);
    // a server whose sign-in doesn't let magpie register itself (GitHub's,
    // 新v学员 on Discord): the fields for the user's own app open
    ready.failed = (msg) => {
      // the server as saved: Sign in saved the form first when it differed
      if (d.hub !== "direct" && lib.servers.find((x) => x.name === d.name)?.hub === "direct") {
        original.hub = d.hub = "direct";
        drawKeep();
      }
      if (!msg.startsWith(NO_REGISTRATION) || !appBox) return;
      appOpen = true;
      drawApp();
      appBox.querySelector("input")?.focus();
    };
    let appOpen = !!d.oauth?.clientId, appBox = null, appHint = null;
    // the user's own OAuth app, by Claude Code's names (--client-id,
    // --client-secret, --callback-port)
    function drawApp() {
      appBox.replaceChildren();
      const hint = appHint;
      if (!appOpen) {
        appBox.append(button(t("Use your own OAuth app"), "lib-addpair", () => { appOpen = true; drawApp(); appBox.querySelector("input")?.focus(); }));
        if (hint) hint.textContent = t("For a server whose sign-in doesn't let magpie register itself, as GitHub's");
        return;
      }
      const a = () => (d.oauth ||= { clientId: "", clientSecret: "", callbackPort: 0 });
      const id = field2(d.oauth?.clientId, t("Client ID"), (v) => { a().clientId = v.trim(); signBox?.redraw(); });
      const secret = field2(d.oauth?.clientSecret, t("Client secret"), (v) => { a().clientSecret = v.trim(); signBox?.redraw(); });
      secret.type = "password";
      const port = field2(d.oauth?.callbackPort || "", t("Callback port"), (v) => {
        port.value = v.replace(/\D/g, "").slice(0, 5);
        a().callbackPort = Number(port.value) || 0;
        signBox?.redraw();
        if (hint) hint.textContent = callback();
      });
      port.inputMode = "numeric";
      port.classList.add("port");
      for (const [i, l] of [[id, t("Client ID")], [secret, t("Client secret")], [port, t("Callback port")]]) i.setAttribute("aria-label", l);
      const x = button("", "lib-x", () => { d.oauth = s?.oauth ? null : undefined; appOpen = false; drawApp(); signBox?.redraw(); });
      x.append(svg("M4.5 4.5l7 7M11.5 4.5l-7 7", 11, 1.6));
      x.title = t("Remove");
      appBox.append(id, secret, port, x);
      if (hint) hint.textContent = callback();
    }
    const callback = () => t("Made with its vendor (GitHub's under Settings › Developer settings › OAuth Apps), with {url} as its callback URL", { url: "http://localhost" + (d.oauth?.callbackPort ? ":" + d.oauth.callbackPort : "") + "/callback" });
    const name = field2(d.name, t("e.g. github"), (v) => { d.name = v.trim(); signBox?.redraw(); });
    const kindOf = () => segs([["stdio", t("Command")], ["http", "HTTP"], ["sse", "SSE"]], d.transport, (v) => { d.transport = v; draw(); });
    const kindBox = el("div");
    kindBox.append(kindOf());
    const nameF = field(t("Name"), name, t("Letters, digits, - and _ — what the agents call it")), kindF = field(t("Runs as"), kindBox);
    const top = el("div", "lib-slot");
    ed.append(top);
    const note = noteBox(d.note, t("e.g. The shop's database, read only"), (v) => { d.note = v; });
    ed.append(...field(t("Note"), note, noteHint()));
    const slot = el("div", "lib-slot");
    ed.append(slot);
    const agentsBox = el("div");
    ed.append(...field(t("Agents"), agentsBox));
    // with the hub on, a server can stay each agent's own entry (#4382,
    // cuipengcx90): one that reads its project from the folder it starts
    // in, or keeps a session's state. Shown while the hub is on, and for a
    // server the check found won't start in home, where magpie runs it for
    // Codex too (inHome), or speaks only an MCP version magpie doesn't
    // (#6137)
    d.hub = d.hub === "direct" ? "direct" : "";
    // the Keep running row follows the kind of server (draw)
    let drawKeep = () => {};
    if (lib.mcpHub || (s && ["home", "version"].includes(health.get(s.name)?.h?.why))) {
      const hubBox = el("div", "lib-hubbox");
      // a command the router runs is ended after 10 minutes unused; kept
      // running, it lives until magpie quits (MasterYi on Discord: a
      // server whose browser asks to allow each new connection)
      const keepBox = el("div", "lib-keepbox");
      const keepRow = field(t("Keep running"), keepBox, t("On keeps it running until magpie quits, for a server that asks you to allow each new connection. Off ends it after 10 minutes unused"));
      const drawHub = () => {
        hubBox.replaceChildren(toggle(d.hub !== "direct", t("Through the MCP router"), (on) => { d.hub = on ? "" : "direct"; drawHub(); }));
        keepBox.replaceChildren(toggle(!!d.keepAlive, t("Keep running"), (on) => { d.keepAlive = on; drawHub(); }));
        for (const n of keepRow) n.hidden = !lib.mcpHub || d.hub === "direct" || d.transport !== "stdio";
      };
      drawHub();
      drawKeep = drawHub;
      ed.append(...field(t("Through the MCP router"), hubBox, t("Off gives each agent its own entry for it, as with the router off: for a server that reads its project from the folder it starts in, or keeps a session's state")), ...keepRow);
    }
    // how long a call of one of its tools may take (steinxia on X): the
    // router waits that long, and the agents are given a timeout past it
    const [more, inner] = advFold({ cls: "advanced lib-servermore", editor: true, open: !!d.callTimeout });
    const callWait = field2(d.callTimeout || "", lib.mcpHub ? "50" : "", (v) => {
      callWait.value = v.replace(/\D/g, "").slice(0, 5);
      d.callTimeout = Number(callWait.value) || 0;
    });
    callWait.inputMode = "numeric";
    callWait.classList.add("lib-calltimeout");
    callWait.setAttribute("aria-label", t("Tool call timeout"));
    inner.append(...field(t("Tool call timeout"), callWait));
    ed.append(more, err);

    function drawAgents() {
      agentsBox.replaceChildren(agentChips(all, d.agents, sheetPick(agentsBox, "servers", (next) => { d.agents = next; drawAgents(); }), { names: true, blocked: sseBlocked(d), all: true }));
    }
    // the server as Copy config's Claude Code entry has it (fmtClaude)
    function jsonOf() {
      const e = d.transport === "stdio"
        ? { type: "stdio", command: d.command || "", args: d.args || [], env: d.env || {} }
        : { type: d.transport, url: d.url || "", ...(Object.keys(d.headers || {}).length ? { headers: d.headers } : {}) };
      return JSON.stringify({ mcpServers: { [d.name]: e } }, null, 2);
    }
    // what is typed is read as a paste is (serversIn): each valid edit is
    // the form's at once; one that isn't keeps the dialog from saving or
    // going back to the form until it is
    function jsonBox() {
      const ta = el("textarea", "lib-text small mono lib-json");
      ta.value = jsonOf();
      ta.spellcheck = false;
      ta.setAttribute("autocapitalize", "off");
      ta.setAttribute("autocorrect", "off");
      ta.oninput = () => {
        const found = serversIn(ta.value);
        jsonBad = !found?.length ? t("This isn't an MCP server's JSON") : found.length > 1 ? t("Only one server here; paste several outside this box to add them") : "";
        ta.setAttribute("aria-invalid", String(!!jsonBad));
        err.textContent = jsonBad;
        if (jsonBad) return;
        const f = found[0];
        Object.assign(d, { transport: f.transport, command: f.command || "", args: f.args || [], env: f.env || {}, url: f.url || "", headers: f.headers || {} });
        if (f.name) d.name = f.name;
        name.value = d.name;
        kindBox.replaceChildren(kindOf());
        drawAgents();
      };
      // a newline is the box's; ⌘/Ctrl-Enter saves, Escape closes
      ta.onkeydown = (e) => {
        e.stopPropagation();
        if (e.isComposing || e.keyCode === 229) return;
        if (e.key === "Escape") closeLibModal();
        else if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && modal?.save) { e.preventDefault(); modal.save(); }
      };
      autosize(ta, 160);
      return ta;
    }
    function draw() {
      slot.replaceChildren();
      drawKeep();
      if (view === "json") {
        signBox = appBox = null;
        top.replaceChildren(...field("JSON", jsonBox(), t("As Claude Code's .mcp.json has it. A value naming a variable, as {ref}, stays a name here", { ref: "${NAME}" })));
        headIcon();
        drawAgents();
        return;
      }
      top.replaceChildren(...nameF);
      slot.append(...kindF);
      const g = el("div", "lib-grid");
      if (d.transport === "stdio") {
        const line = lineBox([d.command, ...(d.args || [])].filter((x, i) => i > 0 || x).map(quote).join(" "), "npx -y @modelcontextprotocol/server-github", (v) => { const w = words(v); d.command = w[0] || ""; d.args = w.slice(1); });
        const cmdBox = el("div", "lib-cmdbox");
        cmdBox.append(line);
        g.append(...field(t("Command"), cmdBox, t("The command and its arguments, as you'd type them")));
        g.append(...field(t("Environment"), pairs(d.env, "GITHUB_TOKEN", t("value"), (v) => { d.env = v; drawAgents(); }), refHint()));
      } else {
        const url = field2(d.url, "https://example.com/mcp", (v) => { d.url = v.trim(); signBox?.redraw(); });
        url.classList.add("mono");
        g.append(...field("URL", url));
        g.append(...field(t("Headers"), pairs(d.headers, "Authorization", "Bearer …", (v) => { d.headers = v; drawAgents(); }), refHint()));
        if (s && s.transport === d.transport && s.url) g.append(...field(t("Accounts"), headerAccounts(s.name)));
        // Sign in saves the form first when it is of another server than
        // the saved one, so a URL just changed (or a server just added) is
        // the one signed in to
        signBox = d.transport === "http" ? signInBox(s ? s.name : "", ready) : null;
        if (signBox) {
          appBox = el("div", "lib-app");
          const f = field(t("OAuth app"), appBox, " ");
          appHint = f[1].querySelector(".hint");
          g.append(...f);
          g.append(...field(t("Sign-in"), signBox, t("For a server that asks you to sign in (OAuth): magpie signs in once, and every agent given it uses that sign-in")));
        } else appBox = null;
      }
      // how long agents with an independent startup timeout wait for it
      // to start, shown only when one of them is here (#3168, #3536)
      const slow = [...new Set(all.filter((a) => a.startup).map((a) => a.name))];
      if (slow.length) {
        const wait = field2(d.startupTimeout || "", "", (v) => {
          wait.value = v.replace(/\D/g, "").slice(0, 5);
          d.startupTimeout = Number(wait.value) || 0;
        });
        wait.inputMode = "numeric";
        wait.classList.add("lib-startup");
        wait.setAttribute("aria-label", t("Startup timeout"));
        g.append(...field(t("Startup timeout"), wait, t("Seconds {agents} waits for the server to start. Empty uses each agent's own default; hand-written values in its config are kept", { agents: slow.join(", ") })));
      }
      slot.append(g);
      if (appBox) drawApp();
      headIcon();
      drawAgents();
    }
    draw();

    const bar = el("div", "bar");
    if (s) bar.append(button(t("Remove from the library"), "danger", async () => {
      if (!await confirmRemoval(s.name, "It will be removed from the library and the agents it was given to.")) return;
      if (await change("servers/remove", { name: s.name }, t("{name} is out of the library and the agents it was given to", { name: s.name }))) closeLibModal(true);
    }));
    if (s && projectMCPAgents().length) bar.append(copyConfigButton([s.name]));
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal));
    // send saves the form; s is then the server as saved, for a save after
    // a sign-in's to be of it
    const send = async () => {
      const body = { old: s ? s.name : "", server: { name: d.name, transport: d.transport, agents: d.agents, startupTimeout: d.startupTimeout || 0, callTimeout: d.callTimeout || 0, idleTimeout: d.idleTimeout || 0, keepAlive: !!d.keepAlive, hub: d.hub || "", note: d.note || "" } };
      if (d.transport === "stdio") Object.assign(body.server, { command: d.command, args: d.args, env: d.env });
      else Object.assign(body.server, { url: d.url, headers: d.headers, oauth: d.transport === "http" && d.oauth?.clientId ? d.oauth : null });
      take(await api("library/servers/save", body));
      const was = s;
      s = lib.servers.find((x) => x.name === d.name) || s;
      return was;
    };
    const save = async () => {
      if (jsonBad) { err.textContent = jsonBad; return; }
      err.textContent = "";
      try {
        const was = await send();
        report(lib.result, was ? t("{name} saved", { name: d.name }) : "");
        closeLibModal(true);
        render();
      } catch (e) { err.textContent = e.message; }
    };
    // before a sign-in: the form saved, the dialog left open, only when
    // the sign-in is to another server than the saved one (a new one, a
    // name or URL changed). It never saves the rest of the form on its
    // own: a header removed, then Sign in, then Cancel left the header
    // removed (新v学员 on Discord). A save says so on the button ("Save and
    // sign in"), and what it saved is what Cancel then keeps
    async function ready() {
      if (!ready.saves()) return s.name;
      err.textContent = "";
      const was = await send();
      report(lib.result, was ? t("{name} saved", { name: d.name }) : "");
      ok.textContent = t("Save");
      original = structuredClone(d);
      render();
      return s.name;
    }
    const ok = button(s ? t("Save") : t("Add"), "primary", save);
    bar.append(ok);
    ed.append(bar);

    // a README's JSON pasted anywhere in the dialog fills it in
    ed.addEventListener("paste", (e) => {
      if (e.target.closest?.(".lib-json")) return; // the JSON box's own
      const text = e.clipboardData?.getData("text") || "";
      if (!/[{]/.test(text)) return;
      const found = serversIn(text);
      if (!found?.length) return;
      e.preventDefault();
      if (found.length === 1) {
        const f = found[0];
        Object.assign(d, { transport: f.transport, command: f.command || "", args: f.args || [], env: f.env || {}, url: f.url || "", headers: f.headers || {} });
        if (f.name && (!d.name || !s)) d.name = f.name;
        name.value = d.name;
        kindBox.replaceChildren(kindOf());
        draw();
        status(t("Filled in from what you pasted"), "ok");
      } else pasteMany(found, d.agents);
    });
    let original = structuredClone(d);
    modal = { save, dirty: () => !!jsonBad || JSON.stringify(d) !== JSON.stringify(original) };
    openLib(ed);
    if (!s) requestAnimationFrame(() => name.focus());
  }

  // Several servers pasted at once: pick those to add.
  function pasteMany(found, agents) {
    const all = mcpAgents();
    const have = new Set(lib.servers.map((s) => s.name));
    const pick = new Set(found.filter((f) => f.name && !have.has(f.name)).map((f) => f.name));
    let who = [...agents];
    const ed = el("div", "editor lib-editor");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.cmd), el("b", "", t("{n} servers in what you pasted", { n: found.length })));
    ed.append(head);
    const list = el("div", "lib-picks");
    for (const f of found) {
      const r = el("label", "lib-pick" + (have.has(f.name) ? " dim" : ""));
      const c = el("input");
      c.type = "checkbox";
      c.checked = pick.has(f.name);
      c.disabled = !f.name || have.has(f.name);
      c.onchange = () => { if (c.checked) pick.add(f.name); else pick.delete(f.name); go.textContent = label(); go.disabled = !pick.size; };
      const w = el("span", "who");
      w.append(el("span", "name mono", f.name || t("(no name)")), el("span", "sub mono", serverLine(f)));
      r.append(c, w);
      if (have.has(f.name)) r.append(tag(t("in the library"), ""));
      list.append(r);
    }
    ed.append(list);
    const agentsBox = el("div");
    const drawAgents = () => agentsBox.replaceChildren(agentChips(all, who, sheetPick(agentsBox, "servers", (n) => { who = n; drawAgents(); }), { names: true, all: true }));
    drawAgents();
    ed.append(...field(t("Agents"), agentsBox));
    const err = el("div", "editor-error");
    ed.append(err);
    const bar = el("div", "bar");
    const label = () => (pick.size === 1 ? t("Add 1 server") : t("Add {n} servers", { n: pick.size }));
    const go = button(label(), "primary", async () => {
      go.disabled = true;
      let last = null;
      for (const f of found.filter((x) => pick.has(x.name))) {
        try {
          last = await api("library/servers/save", { old: "", server: { ...f, agents: who.filter((id) => reaches(f)(agentOf(id))) } });
        } catch (e) { err.textContent = f.name + ": " + e.message; go.disabled = false; if (last) { take(last); render(); } return; }
      }
      take(last);
      report(lib.result, t("Added {n} servers", { n: pick.size }));
      closeLibModal(true);
      render();
    });
    go.disabled = !pick.size;
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click() };
    openLib(ed);
  }

  // ---------- variables ----------

  // ---------- hooks ----------

  // ---------- subagents ----------

  // ---------- slash commands ----------

  // ---------- rules ----------

  // ---------- the rules and instructions markets ----------

  let libShared = null, libSharedAsked = false; // what is shared from here (libshare.Now), asked once
  // the market's orders, site/libshares.js's: the most used this week,
  // the most new users and likes this week, the most liked, the newest
  const MKT_SORTS = [["top", "Most used"], ["hot", "Most popular"], ["liked", "Most liked"], ["new", "Newest"]];
  // a skill's installs, a repository's its skills' together
  const installsOf = (e) => (e.skills ? e.skills.reduce((n, x) => n + (x.installs || 0), 0) : e.installs || 0);
  // skills.sh's search tells each skill's installs (gandli on X): as it
  // comes, magpie's own first, then the most installed and what the search
  // finds, or the most installed first. Kept per browser, as a list's order.
  const SKILL_MKT_SORTS = [["match", "Suggested"], ["installs", "Most installed"]];
  // mktSort is the market's order, picked from a menu as the Plugins
  // page's Sort is: four don't fit a narrow window side by side
  function mktSort(now, pick, sorts = MKT_SORTS) {
    const b = el("button", "pm-pop mk-sort");
    b.type = "button";
    b.setAttribute("aria-haspopup", "menu");
    b.setAttribute("aria-expanded", "false");
    const cur = el("b");
    const show = () => {
      cur.textContent = t((sorts.find(([v]) => v === now) || sorts[0])[1]);
      b.setAttribute("aria-label", t("Sort") + ": " + cur.textContent);
    };
    show();
    b.append(cur, svg(CHEV, 10, 1.8));
    b.onclick = (e) => {
      e.stopPropagation();
      openProtoMenu(b, sorts.map(([v, name]) => ({ v, name, note: "" })), now, (v) => {
        if (v === now) return;
        now = v;
        show();
        pick(v);
      }, "Sort", "pm-sortmenu", "right");
    };
    return b;
  }
  // ---------- skills ----------

  function renderSkills(body) {
    body.append(intro(agentless()
      ? t("No local clients were found. You can still install, edit and update skills here.")
      : t("A skill is a folder with a SKILL.md an agent loads when it's needed. The library keeps each one once and links it into the agents you pick.")));
    const all = skillAgents();
    // one agent's, while it can still be picked: with no skill in the
    // library, while the agent still has some of its own
    if (all.length < 2 || !all.some((a) => a.id === skillAgent) || !lib.skills.length && !lib.partial && !foundShown().length && !sameShown().length) skillAgent = "";
    // the skill router first, over the install card and the list (the
    // owner, 11-21: at the foot of a long list nobody found it), and
    // always: hidden while the library had no skill, the owner (11-23)
    // found no row and took it for no such feature
    body.append(...skillRouterPart());
    body.append(...newFoundPart());
    body.append(installCard());
    pickingFor("skills", lib.skills);
    if (lib.skills.length) {
      const rh = el("div", "row-head lib-skillshead");
      rh.append(el("span", "label", t("In the library")));
      const box = el("div", "lib-groups");
      // with the filter gone (eight skills or fewer left after a removal
      // made while filtering) what it held goes too, or nothing it hid
      // could be shown again
      if (lib.skills.length > 8) rh.append(skillFilter(box, all));
      else skillQuery = "";
      if (all.length > 1) rh.append(skillAgentPick(all));
      const fresh = lib.skills.filter((s) => s.kind === "github" || s.kind === "git" || s.origin);
      rh.append(el("span", "grow"));
      if (lib.skills.length > 1) rh.append(sortBy("libSkills", SKILL_SORTS(), () => { if (box.isConnected) drawSkills(box, all); }));
      // what is used now and then waits under ⋯ (ryanpascal on Discord):
      // the bar keeps the order, Select, what is going on and what a check
      // found to do
      if (lib.skills.length > 1 && all.length) rh.append(pickButton("skills"));
      let check = false, again = false, updAll = false;
      if (lib.checkFolders || lib.skills.some((s) => s.kind === "github" || s.kind === "git")) {
        const c = button(checking ? t("Checking…") : t("Check for updates"), "lib-updall lib-check", () => checkSkills());
        c.title = lib.checkFolders
          ? t("Look in the repositories and folders your skills came from for changes and new skills")
          : lib.skills.some((s) => s.kind === "git")
          ? t("Ask the repositories your skills came from which skills changed since they were installed")
          : t("Ask GitHub which skills changed since they were installed");
        c.disabled = checking;
        if (checking) { c.classList.add("busy"); rh.append(c); }
        else check = [c, REAPPLY];
      }
      // not checked since magpie started, or not for a while: the page
      // checks by itself, once, after it is drawn (#1449)
      if (lib.checkDue && !checking && !autoChecked) {
        autoChecked = true;
        setTimeout(() => checkSkills(true), 0);
      }
      // the groups traced again: a pack added a while ago is mostly older
      // copies its repository has edited since (White Immortal on Discord)
      if (lib.skills.length > 1 && lib.skills.some((s) => skillRepo(s))) {
        const g = button(regrouping ? t("Grouping…") : t("Group again"), "lib-updall lib-regroup", () => regroupSkills());
        g.title = t("Fetch the repositories your skills came from, and group the skills they have with them");
        g.disabled = regrouping;
        if (regrouping) { g.classList.add("busy"); rh.append(g); }
        else again = [g, GLYPH.folder];
      }
      // skills their source no longer has, from one place only: no group
      // heading is drawn to hold its Clean up, so the bar does
      if (skillGroups().length === 1) {
        const gone = lib.skills.filter(isGone);
        if (gone.length) rh.append(cleanUpButton(gone));
      }
      // one changed here is updated from its own row, which asks first
      const stale = lib.skills.filter((s) => s.check?.status === "update" && !s.edited && !isGone(s));
      // a skill added to a folder the user took whole comes in with an
      // update (vizmoe42 on X), and is counted in it
      const autoNew = (lib.newSkills || []).filter((n) => n.auto);
      if (stale.length || autoNew.length) {
        const n = stale.length + autoNew.length;
        const u = button(t("Update {n}", { n }), "action lib-updall", async (e, b) => {
          b.classList.add("busy");
          b.textContent = t("Updating…");
          if (stale.length) await updateAllSkills(stale.map((s) => s.name), autoNew.map((m) => m.id));
          else await change("skills/add-new", { names: autoNew.map((m) => m.id) }, autoNew.length === 1 ? t("1 skill installed") : t("{n} skills installed", { n: autoNew.length }));
          b.classList.remove("busy");
        });
        u.title = !stale.length
          ? autoNew.length === 1 ? newAddTip(autoNew[0]) : t("Adds the {n} skills, each for the agents that have its repository's other skills", { n: autoNew.length })
          : stale.length === 1 ? t("Fetch {name} from GitHub again", { name: stale[0].name }) : t("Fetch the {n} skills GitHub changed again", { n: stale.length });
        rh.append(u);
      } else if (fresh.length > 1) {
        // picked from the menu: the bar says it is at work till it is done
        const u = button(updatingAll ? t("Updating…") : t("Update all"), "action lib-updall lib-updallnow", async () => {
          updatingAll = true;
          render();
          await updateAllSkills();
          updatingAll = false;
          render();
        });
        u.title = t("Fetch the {n} skills from GitHub again", { n: fresh.length });
        u.disabled = updatingAll;
        if (updatingAll) { u.classList.add("busy"); rh.append(u); }
        else updAll = [u, GLYPH.down];
      }
      // every one kept in ~/.agents/skills, moved into the library at once
      // (tnt1223); a row moves its own
      const kept = lib.skills.filter((s) => s.shared);
      const many = lib.skills.length > 1;
      rh.append(barMore([
        check, updAll, again,
        many && [foldAllButton(box, all), () => foldAllBtn?.textContent === t("Expand all") ? MOVE_DOWN : MOVE_UP],
        null,
        ...many && all.length ? everyButtons("skills", all).map((b) => [b, GLYPH.power]) : [],
        byAgentRows("skills").length && [byAgentButton("skills"), GLYPH.person],
        lib.projects?.length && projectAgents().length && [byProjectButton(), GLYPH.folder],
        kept.length > 1 && [handOverButton(kept), GLYPH.skill],
        null,
        many && [removeEveryButton("skills"), GLYPH.trash],
      ]));
      const scanHint = el("div", "lib-scanlisthint-wrap");
      scanHint.hidden = true;
      const checkNames = lib.skills.filter((s) => !s.missing).map((s) => s.name);
      body.append(rh, scanHint);
      if (checkNames.length) withCheck((c) => c.listHint(lib, scanHint, checkNames));
      drawSkills(box, all);
      body.append(box);
      // under the list, so the skills stay where they were above it
      body.append(skillMorePart());
      if (picking) body.append(pickBar(all));
    }
    if (lib.newSkills?.length) renderNewSkills(body);
    // no agent here: nothing of agents' own skills, projects or folders
    if (agentless()) { body.append(discover("skills")); return; }
    // a glance hasn't looked through the agents' own skills yet (#541)
    if (lib.partial) {
      const rh = el("div", "row-head lib-found-wait");
      rh.setAttribute("aria-busy", "true");
      rh.append(el("span", "label", t("In your agents")), el("span", "grow"), el("span", "note", t("Looking through the agents' skill folders…")));
      body.append(rh);
    } else if (foundShown().length || sameShown().length) {
      const found = foundShown(), fnames = lib.foundSkills.map((f) => f.name);
      if (pickFound === "skills" && fnames.length < 2) endFoundPick();
      for (const n of foundPicked) if (!fnames.includes(n)) foundPicked.delete(n);
      for (const n of foundErrs.keys()) if (!fnames.includes(n)) foundErrs.delete(n);
      const rh = el("div", "row-head lib-foundhead");
      rh.append(el("span", "label", t("In your agents")));
      // with no skill in the library there is no heading above for the
      // agent pick, and this list is every agent's skills in one (MetalHqa
      // on X found no pick): it sits here instead
      if (!lib.skills.length && all.length > 1) rh.append(skillAgentPick(all));
      rh.append(el("span", "grow"), el("span", "note", t("not in the library — bring one in to give it to the others")));
      // every one at once, rather than a click for each
      if (found.length > 1) {
        const names = found.map((f) => f.name);
        const all = button(t("Bring in all"), "action lib-updall lib-importall", (e, b) => bringInMenu(b, "skills", found));
        all.title = t("Brings the {n} skills into the library: the agents that have them go on having them, and you can give them to the others", { n: names.length });
        rh.append(foundPickButton("skills"), all);
      }
      body.append(rh);
      // picking, every row is there to be picked
      if (found.length) body.append(foldedFound("skills", found.map(foundSkillRow), pickFound === "skills"));
      if (pickFound === "skills") body.append(foundPickBar("skills"));
      // an agent's own by a library skill's name is its own still, the
      // library's given to it or not (629911dw on X), and settled here
      if (sameShown().length) body.append(foldedFound("same-name", sameShown().map(sameNameRow)));
    }
    if (lib.skills.length || lib.projects.length) renderProjects(body, "skills");
    const skip = shownAgents().filter((a) => !a.skills);
    if (skip.length) body.append(el("p", "lib-aside", t("{agents} has no skills folder.", { agents: skip.map((a) => a.name).join(", ") })));
    body.append(...asleepAsides());
    // Desktop reads its skills list again only when its window is reloaded
    // (#638). Signed in to claude.ai it lists the account's skills alone,
    // never a local one (accountSkills; yxzlwz on X), so no reload shows them
    const desk = shownAgents().find((a) => a.id === "claude-desktop" && a.skills);
    if (desk?.accountSkills) {
      body.append(el("p", "lib-aside", t("Signed in to claude.ai, Claude Desktop lists only that account's skills, not the library's. Its Code tab uses the skills given to Claude Code; on a gateway, such as magpie's, Desktop lists the library's too.")));
    } else if (desk) {
      body.append(el("p", "lib-aside", t("Claude Desktop shows skill changes once its window is reloaded ({keys}). It gets a copy of each skill, and one you change in Desktop is left as it is.", { keys: /^Mac/.test(navigator.platform) ? "⌘R" : "Ctrl+R" })));
    }
    body.append(discover("skills"));
  }

  // Skills a check for updates found in the GitHub repositories the
  // library's skills came from, beside them, that the library doesn't have:
  // ones a repository added since, or one the picker showed and wasn't
  // picked before magpie kept which it showed. Each is added for the agents
  // that have its repository's others, or set aside so a check doesn't
  // offer it again.
  // what Add does with a skill a repository added
  function newAddTip(n) {
    const names = (n.agents || []).map(nameOf).join(", ");
    return names ? t("Adds it to the library for {agents}, which have its repository's other skills", { agents: names }) : t("Adds it to the library");
  }
  function renderNewSkills(body) {
    const list = lib.newSkills;
    const rh = el("div", "row-head lib-newhead");
    rh.append(el("span", "label", t("Also in their repositories")), el("span", "grow"));
    if (list.length > 1) {
      const ids = list.map((n) => n.id);
      const ign = button(t("Ignore all"), "lib-updall", () => change("skills/ignore-new", { names: ids }, t("{n} skills set aside", { n: ids.length })));
      ign.title = t("A check for updates won't offer these again");
      const add = button(t("Add all"), "action lib-updall", async (e, b) => {
        b.classList.add("busy");
        b.textContent = t("Adding…");
        await change("skills/add-new", { names: ids }, t("{n} skills added", { n: ids.length }));
        b.classList.remove("busy");
        b.textContent = t("Add all");
      });
      add.title = t("Adds the {n} skills, each for the agents that have its repository's other skills", { n: ids.length });
      rh.append(ign, add);
    }
    body.append(rh);
    const box = el("div", "list lib-list lib-newskills");
    for (const n of list) box.append(newSkillRow(n));
    body.append(box);
  }

  function newSkillRow(n) {
    const row = el("div", "row lib-row lib-newskill");
    const who = el("div", "who");
    const name = el("div", "name", n.displayName || n.name);
    if (skillProblem(n)) name.append(frontmatterTag(n));
    who.append(name);
    const sub = el("div", "sub", skillProblem(n) || n.description || "");
    sub.title = skillProblem(n) || n.description || "";
    who.append(sub);
    const src = el("div", "lib-src");
    if (n.kind === "folder") {
      // a folder the user added skills from: shown where it is
      src.append(pathLink(n.id));
    } else if (n.kind === "git" && !/^https?:\/\//.test(n.id)) {
      // an SSH address (git@host:path) or a file:// one: no page to open
      const a = el("span", "lib-srclink", n.id);
      a.title = n.id;
      src.append(a);
    } else {
      const a = el("a", "lib-srclink", n.kind === "git" ? n.id.replace(/^https?:\/\//, "") : n.repo + "/" + n.path);
      a.href = n.id;
      a.onclick = (e) => { e.preventDefault(); e.stopPropagation(); browse(n.id); };
      src.append(a);
    }
    who.append(src);
    const have = el("div", "lib-have");
    // one find without its list of agents doesn't take the page down (#1217)
    const agents = n.agents || [];
    haveIcons(have, agents, "sameSkills");
    const ign = button(t("Ignore"), "", () => change("skills/ignore-new", { names: [n.id] }, t("{name} set aside", { name: n.name })));
    ign.title = t("A check for updates won't offer it again");
    const add = button(t("Add"), "action", async (e, b) => {
      b.classList.add("busy");
      await change("skills/add-new", { names: [n.id] }, t("{name} is in the library now", { name: n.name }));
      b.classList.remove("busy");
    });
    add.title = newAddTip(n);
    row.append(glyph(GLYPH.skills), who, have, ign, add);
    return row;
  }

  // ---------- the library's skills, by where they came from ----------

  // Hundreds of skills were one list of rows, every one of them drawn with
  // a chip for each agent — thousands of icons laid out and painted on each
  // redraw, scroll and hover. They're grouped by the GitHub repository they
  // came from (the ones on this computer together), a big group again by
  // the folder they sit in there (or the start of their names), and a
  // group's rows are a window on its list: only those near the view are
  // drawn, the rest is room kept for them, so a scroll through a thousand
  // skills draws a few rows now and then instead of laying out and painting
  // each as it comes into view.
  let picking = "";            // "skills" or "servers": that page's rows have a box each, to pick some (#791, #1027)
  let naming = false;          // the pick bar asks the name of a group to put them in
  const picked = new Set();    // the names picked
  const pickErrs = new Map();  // name → why Remove left it, as the bar's Remove said (#1852)
  // the skills "In your agents" have a Select of their own, to take several
  // out of the agents at once (wongxy on Discord): never with the library's.
  // It brings several in too, and the servers' has the same (@jtbbtnt54249
  // on X: bringing in one agent's and giving them to the others was a
  // click for each). "skills" or "servers", the list picking
  let pickFound = "";
  // the row a shift-click picks from: { set, name }
  let pickAnchor = null;
  const foundPicked = new Set();
  const foundErrs = new Map();
  let skillQuery = "";         // what the filter over the skills holds
  let skillTimer = 0;          // the filter's redraw, waiting for typing to pause
  const unfiltered = new Set(); // groups folded while filtering, till the filter changes
  let folds = {};              // group → true when folded, false when opened by hand
  try { folds = JSON.parse(localStorage.getItem("magpie.libSkillFolds") || "{}") || {}; } catch {}
  function saveFolds() { try { localStorage.setItem("magpie.libSkillFolds", JSON.stringify(folds)); } catch {} }
  const repoOf = (u) => (u || "").replace(/^https:\/\/github\.com\//, "").split("/").slice(0, 2).join("/");
  // the repository a skill from another git host (kind "git") came from,
  // as the page names it: its address, without https:// or a folder in it
  const gitRepoOf = (s) => (s.kind === "git" ? (s.source || "").replace(/^https?:\/\//, "").replace(/\/-\/tree\/.*$/, "") : "");
  // the repository a skill came from, however it came in: magpie traces
  // one not installed from GitHub too (the skills CLI's lock, the git
  // checkout it's in), so a repository's skills are one group (White
  // Immortal on Discord). owner/repo on GitHub, host/path elsewhere.
  const skillRepo = (s) => s.repo || (s.kind === "github" ? repoOf(s.source) : s.origin ? repoOf(s.origin) : "");
  // a host's (with a path, or a site's kit of skills alone, #1862) or GitHub's
  const repoURL = (r) => (/^[^/]+\.[^/]+(\/|$)/.test(r) ? "https://" + r : "https://github.com/" + r);
  // A short display name, with the full repository identifying its group
  // and supplying its links, searches and updates (#8796)
  const repoLabel = (r) => /^[^/]+\.[^/]+\//.test(r) ? r.split("/").slice(1).slice(-2).join("/") : r;
  const MANY = 40;   // a group bigger than this starts folded, and so do its parts
  const SPLIT = 8;   // a group bigger than this is split by folder, or by name
  // Heights the rows are held to (library.css): a list's room is known
  // without drawing it.
  const ROW_H = 51, ROW_SRC_H = 67, SUB_H = 36;
  // and a skill off on this computer has its tag on a line of its own
  // under the name (Tao on Discord: its description and path were cut off)
  const HERE_H = 23;
  const skillH = (s) => (s.source ? ROW_SRC_H : ROW_H) + (s.offHere ? HERE_H : 0);

  // By source (the groups, as they always were) or one flat list of every
  // skill by name, A→Z or Z→A (#481)
  const SKILL_SORTS = () => [["source", t("By source")], ...NAME_SORTS];
  // the groups, and each skill's text to filter by, worked out once for
  // each answer from magpie and each pick
  let grouped = {}; // sort → { lib, groups }
  // bySource: the project picker's grouping, whatever sort the list has
  function skillGroups(bySource = false) {
    const pick = bySource ? "source" : sortOf("libSkills", SKILL_SORTS());
    if (grouped[pick]?.lib === lib) return grouped[pick].groups;
    if (pick !== "source") {
      const skills = [...lib.skills].sort(byName(pick));
      const g = { key: "flat", repo: "", skills, parts: null,
        text: new Map(skills.map((s) => [s, (s.name + " " + (s.note || "") + " " + (s.description || "") + " " + skillRepo(s)).toLowerCase()])) };
      grouped[pick] = { lib, groups: [g] };
      return grouped[pick].groups;
    }
    // the user's own groups first, in the order made, each skill in its
    // group rather than its source's (#791)
    const mine = (lib.skillGroups || []).map((u) => ({ key: "my:" + u.name, repo: "", mine: u.name, skills: [], names: u.skills }));
    const inMine = new Map();
    for (const g of mine) for (const n of g.names) inMine.set(n, g);
    const by = new Map();
    for (const s of lib.skills) {
      const own = inMine.get(s.name);
      if (own) { own.skills.push(s); continue; }
      const repo = skillRepo(s);
      const key = repo ? "gh:" + repo.toLowerCase() : "local";
      let g = by.get(key);
      if (!g) by.set(key, (g = { key, repo, skills: [] }));
      g.skills.push(s);
    }
    // Installed from GitHub (in the Library's search, Install, or by CC
    // Switch) above, this computer's below (#1031, mintonight): a
    // repository traced for skills only found here, and a group of the
    // user's with any of those in it, are with On this computer. One
    // author's repositories above are one group, each a part when many
    // (oil-oil/oil-ui, oil-oil/oil-ppt…): skills.sh lists many authors'
    // skills a repository each.
    const online = (s) => s.kind === "github" || !!s.origin;
    const repos = [...by.values()].filter((g) => g.key !== "local");
    const up = repos.filter((g) => g.skills.some(online)), down = repos.filter((g) => !g.skills.some(online));
    const owners = new Map();
    for (const g of up) {
      if (/^[^/]+\.[^/]+\//.test(g.repo)) continue; // another git host's
      const o = g.repo.split("/")[0].toLowerCase();
      if (!owners.has(o)) owners.set(o, []);
      owners.get(o).push(g);
    }
    for (const [o, gs] of owners) {
      if (gs.length < 2) continue;
      const all = { key: "owner:" + o, repo: gs[0].repo.split("/")[0], owner: true, skills: gs.flatMap((g) => g.skills) };
      up.splice(up.indexOf(gs[0]), 1, all);
      for (const g of gs.slice(1)) up.splice(up.indexOf(g), 1);
    }
    const byRepo = (a, b) => a.repo.localeCompare(b.repo);
    const mineHere = (g) => !g.skills.every(online);
    const groups = [...mine.filter((g) => g.skills.length && !mineHere(g)), ...up.sort(byRepo),
      ...mine.filter((g) => g.skills.length && mineHere(g)), ...down.sort(byRepo), ...(by.has("local") ? [by.get("local")] : [])];
    for (const g of groups) {
      g.skills.sort((a, b) => a.name.localeCompare(b.name));
      g.text = new Map(g.skills.map((s) => [s, (s.name + " " + (s.note || "") + " " + (s.description || "") + " " + (g.mine || (g.owner ? skillRepo(s) : g.repo))).toLowerCase()]));
      g.parts = g.mine ? null : partsOf(g);
    }
    grouped[pick] = { lib, groups };
    return groups;
  }

  // A big group's parts. A repository's: by the folder its skills sit in
  // there when they sit in more than one, else by the start their names
  // share ("gh-review", "gh-triage" → gh), a start three or more share
  // being a part and the rest one more. On this computer the start comes
  // first (#791, mintonight: lark-* among skills in two folders, or a few
  // lark-* among many, had no part of their own), since the folder there
  // is only where an installer put a skill, and the rest go by folder.
  // Nothing is fetched: it's all in where each skill came from.
  function partsOf(g) {
    if (g.skills.length <= SPLIT) return null;
    const split = (skills, keyOf) => {
      const m = new Map();
      for (const s of skills) {
        const k = keyOf(s);
        if (!m.has(k)) m.set(k, []);
        m.get(k).push(s);
      }
      return m.size > 1 ? m : null;
    };
    const folderIn = (s) => {
      if (s.kind === "github") {
        // …/tree/<ref>/<path to the folder>/<skill>
        const m = /^https:\/\/github\.com\/[^/]+\/[^/]+\/tree\/[^/]+\/(.+)$/.exec(s.source || "");
        return m ? m[1].split("/").slice(0, -1).join("/") : "";
      }
      if (s.kind === "git") {
        // GitLab's …/-/tree/<ref>/<path to the folder>/<skill>
        const m = /\/-\/tree\/[^/]+\/(.+)$/.exec(s.source || "");
        return m ? m[1].split("/").slice(0, -1).join("/") : "";
      }
      if (s.kind === "folder") return tilde((s.source || "").replace(/[\\/][^\\/]+[\\/]?$/, ""));
      return "";
    };
    const byStart = () => {
      const segs = (s) => s.name.toLowerCase().split(/[-_:.\s]+/).filter(Boolean);
      // a start every name has says nothing: the part after it does
      const all = g.skills.map(segs);
      let skip = 0;
      while (all.every((x) => x.length > skip + 1 && x[skip] === all[0][skip])) skip++;
      const lead = new Map();
      for (const x of all) if (x.length > skip + 1) lead.set(x[skip], (lead.get(x[skip]) || 0) + 1);
      return split(g.skills, (s) => { const x = segs(s); const k = x.length > skip + 1 ? x[skip] : ""; return lead.get(k) >= 3 ? k : ""; });
    };
    const label = (key, mono) => key || (mono ? (g.repo ? t("At the top of the repository") : t("Kept in the library")) : t("Others"));
    const order = (a, b) => (!a.key) - (!b.key) || a.mono - b.mono || a.key.localeCompare(b.key);
    // an author's: by repository
    if (g.owner) {
      return [...split(g.skills, (s) => skillRepo(s).toLowerCase())]
        .map(([key, skills]) => ({ key: "repo:" + key, skills, mono: true, label: skillRepo(skills[0]) })).sort(order);
    }
    if (g.repo) {
      // the folder in the repository is known of those installed from it
      // only: one traced to it goes by its name with the rest
      let m = g.skills.every((s) => s.kind === "github" || s.kind === "git") ? split(g.skills, folderIn) : null, mono = true;
      if (!m) { mono = false; m = byStart(); }
      if (!m) return null;
      return [...m].map(([key, skills]) => ({ key, skills, mono, label: label(key, mono) })).sort(order);
    }
    const starts = byStart();
    const named = starts ? [...starts].filter(([k]) => k) : [];
    const rest = starts ? starts.get("") || [] : g.skills;
    const folders = split(rest, folderIn);
    const parts = named.map(([key, skills]) => ({ key, skills, mono: false, label: key }));
    if (folders) for (const [key, skills] of folders) parts.push({ key: "dir:" + key, skills, mono: true, label: label(key, true) });
    else if (rest.length) parts.push({ key: "", skills: rest, mono: false, label: label("", false) });
    return parts.length > 1 ? parts.sort(order) : null;
  }

  function skillFilter(box, all) {
    const f = el("input", "lib-filter lib-skillq");
    f.type = "search";
    f.dataset.lib = "skillq";
    f.placeholder = t("Filter {n} skills…", { n: lib.skills.length });
    f.spellcheck = false;
    f.autocomplete = "off";
    f.value = skillQuery;
    // what's typed is kept at once (a redraw of the page shows it), the
    // rows drawn again once typing pauses
    const redraw = () => { clearTimeout(skillTimer); unfiltered.clear(); if (box.isConnected) drawSkills(box, all); };
    f.oninput = () => { skillQuery = f.value; clearTimeout(skillTimer); skillTimer = setTimeout(redraw, 120); };
    f.onkeydown = (e) => {
      e.stopPropagation();
      if (e.key === "Escape" && f.value) { e.preventDefault(); f.value = ""; skillQuery = ""; redraw(); }
    };
    return f;
  }

  // One agent's skills (MetalHqa on X: every agent's in one list): the
  // library's it has, ticked or read itself (~/.agents/skills, or through
  // another's folder, as its chip is lit), and those only in its own
  // folder. The list narrows as the filter's does; nothing is given or
  // taken. Kept while the window is open, as the filter is.
  let skillAgent = "";
  const hasSkill = (s, id) => (s.agents || []).includes(id) || !!s.always?.includes(id)
    || (agentOf(id)?.skillsAlso || []).some((o) => (s.agents || []).includes(o));
  const foundHas = (f, id) => f.agents.includes(id) || !!f.copies?.includes(id);
  const foundShown = () => (skillAgent ? lib.foundSkills.filter((f) => foundHas(f, skillAgent)) : lib.foundSkills);
  // the agents' own skills by the library's skills' names (sameNameSkills):
  // the agent picked has its own, in its folder, given the library's or not
  const sameShown = () => (lib.partial ? [] : (lib.sameNameSkills || []).filter((f) => !skillAgent || f.agents.includes(skillAgent)));
  // the app's menu, each agent with its icon and how many it has, as
  // Sessions' agent menu is; the button says the agent picked
  function skillAgentPick(all) {
    const found = lib.partial ? [] : lib.foundSkills;
    const same = lib.partial ? [] : lib.sameNameSkills || [];
    // its own by a library skill's name counts once: as the library's when
    // that's ticked for it, as its own when not
    const n = (id) => lib.skills.filter((s) => hasSkill(s, id)).length + found.filter((f) => foundHas(f, id)).length
      + same.filter((f) => f.agents.includes(id) && !lib.skills.some((s) => s.name === f.name && hasSkill(s, id))).length;
    const agents = all.map((a) => ({ v: a.id, name: a.name, icon: a.icon, note: String(n(a.id)), literalName: true })).filter((o) => o.note !== "0" || o.v === skillAgent);
    const cur = agents.find((o) => o.v === skillAgent);
    const b = menuButton(cur ? cur.name : t("All agents"), "lib-skillagent" + (cur ? " set" : ""), () => {
      if (b.classList.contains("open")) return closeProtoMenu();
      const opts = [{ v: "", name: t("All agents"), note: String(lib.skills.length + found.length), literalName: true }, ...agents];
      openProtoMenu(b, opts, skillAgent, (v) => { skillAgent = v; unfiltered.clear(); render(); }, "Agent", "lib-agentmenu");
      document.querySelectorAll(".lib-agentmenu .pm-item").forEach((it, i) => it.firstChild.after(opts[i].icon ? icon(opts[i].icon) : el("span", "ic")));
    });
    if (cur) b.prepend(icon(cur.icon));
    b.title = cur ? cur.name : "";
    b.hidden = agents.length < 2 && !cur;
    return b;
  }

  // What a group shows: its skills the filter matches, and whether it's
  // folded. While filtering a group is open unless folded since the filter
  // changed; else as the user last left it, or folded when there are many.
  // the filter matches a skill's plugin too (#7280), and a plugin's tag
  // picked shows only what it brought
  const skillHits = (g, q) => {
    const a = skillAgent;
    return q || a ? g.skills.filter((s) => (!a || hasSkill(skillNamed(s.name) || s, a)) && (!q || g.text.get(s).includes(q))) : g.skills;
  };
  const groupFolded = (g, q) => (q ? unfiltered.has(g.key) : folds[g.key] ?? lib.skills.length > MANY);

  // Collapse all / Expand all (#1862, WardLu): every group the list shows
  // folded, or opened, at once. Only how the list looks changes, never what
  // an agent has. Not filtering, it is the groups' kept folds, as a click
  // on each heading would leave them; while filtering, it folds or opens
  // the groups the filter shows, till the filter changes, as a heading's
  // click does then. A part inside a group keeps its own fold.
  // The ⋯ at a list's heading (ryanpascal on Discord): the actions used
  // now and then, the app's own row menu. Each is [button, icon], a button
  // made as the bar's own would be, so its name, title and whether it can
  // be used are read when the menu opens; null is a line between them, and
  // a hidden button, or a false one (not there), is left out. The menu's item keeps the
  // button's lib-* names, which the tests click.
  function barMore(entries) {
    const b = el("button", "text action lib-updall lib-barmore");
    b.type = "button";
    b.title = t("More");
    b.setAttribute("aria-label", t("More"));
    b.setAttribute("aria-haspopup", "menu");
    b.append(svg(DOTS, 14, 2));
    b.hidden = !entries.some(Boolean);
    b.onclick = (e) => {
      e.stopPropagation();
      if (b.classList.contains("open")) return closeAgentMenu();
      const acts = [], cls = [];
      let sep = false;
      for (const x of entries) {
        if (x === null) { sep = acts.length > 0; continue; }
        if (!x) continue;
        const [btn, icon] = x;
        if (btn.hidden) continue;
        acts.push({ name: btn.textContent, literal: true, icon: typeof icon === "function" ? icon() : icon, off: btn.disabled, tip: btn.title, sep, run: (ev) => btn.onclick(ev) });
        cls.push([...btn.classList].filter((c) => c.startsWith("lib-") && c !== "lib-updall"));
        sep = false;
      }
      if (!acts.length) return;
      openRowMenu(b, acts);
      agentMenu?.box.querySelectorAll(".rm-item").forEach((it, i) => it.classList.add(...cls[i]));
    };
    return b;
  }

  let foldAllBtn = null;
  function foldAllButton(box, all) {
    const b = button("", "lib-updall lib-foldall", () => {
      const q = skillQuery.trim().toLowerCase(), narrow = !!(q || skillAgent);
      const shown = skillGroups().filter((g) => skillHits(g, q).length);
      if (shown.length < 2) return;
      const fold = shown.some((g) => !groupFolded(g, narrow));
      for (const g of shown) {
        if (narrow) { if (fold) unfiltered.add(g.key); else unfiltered.delete(g.key); }
        else folds[g.key] = fold;
      }
      if (!narrow) saveFolds();
      if (box.isConnected) drawSkills(box, all);
    });
    b.hidden = true; // till the list is drawn, which says
    foldAllBtn = b;
    return b;
  }
  // the button as the groups drawn are: hidden with one group or none
  function paintFoldAll(shown, q) {
    const b = foldAllBtn;
    if (!b) return;
    b.hidden = shown.length < 2;
    const fold = shown.some((g) => !groupFolded(g, q));
    b.textContent = fold ? t("Collapse all") : t("Expand all");
    b.title = q ? (fold ? t("Fold every group that matches the filter") : t("Open every group that matches the filter"))
      : fold ? t("Fold every group") : t("Open every group");
  }

  // The skills' lists as last drawn into a box: a group's list keeps its
  // rows through a filter or a fold, and draws only those it hasn't.
  let drawn = null; // { box, lists: Map group → window }
  function drawSkills(box, all) {
    // every hand on the page as wide as the widest a row can have, every
    // agent shown and none behind +n: All, and the chips' end, sit at one x
    // down the list, a heading's and a part's too (YujunT46308 on X: each
    // row's All at another x, the headings' further left). A row's hand
    // is its agents and the gone ones it still names, profiles as one chip.
    const every = withGone(all, lib.skills.flatMap((s) => s.agents || []), "skills");
    box._handCols = handOf(every, profileFamilies(every)).length;
    box.style.setProperty("--lib-hand-cols", box._handCols);
    const groups = skillGroups();
    const q = skillQuery.trim().toLowerCase(), narrow = !!(q || skillAgent);
    if (drawn?.box !== box) drawn = { box, lists: new Map() };
    const hitsOf = (g) => skillHits(g, q);
    const cards = [];
    const single = groups.length === 1;
    const redraw = () => { drawSkills(box, all); };
    const shown = [];
    for (const g of groups) {
      const hits = hitsOf(g);
      if (!hits.length) continue;
      if (!single) shown.push(g);
      const folded = !single && groupFolded(g, narrow);
      let w = drawn.lists.get(g.key);
      if (!folded) {
        if (!w) drawn.lists.set(g.key, (w = windowed()));
        w.set(groupItems(g, hits, all, narrow, redraw));
      }
      // from one place only: its list with no heading over it
      if (single) {
        const card = el("div", "list lib-list lib-vcard");
        w.el.classList.add("bare");
        card.append(w.el);
        cards.push(card);
      } else cards.push(groupCard(g, hits, all, folded, narrow, w, redraw));
    }
    if (!cards.length) cards.push(el("div", "list lib-none", q ? t("No skill matches “{q}”.", { q: skillQuery.trim() }) : t("{agent} has none of the library's skills.", { agent: nameOf(skillAgent) })));
    box.replaceChildren(...cards);
    paintFoldAll(shown, narrow);
    if (box.isConnected) { syncLists(); if (picking) syncPicks(); } // the bar's All counts what the filter shows
  }

  // A group's list: its skills, or its parts, each a heading over its own.
  function groupItems(g, hits, all, filtering, redraw) {
    const row = (s) => ({ key: "s\n" + s.name, h: skillH(skillNamed(s.name) || s), make: () => skillRow(skillNamed(s.name) || s, all) });
    if (!g.parts) return hits.map(row);
    const hit = hits.length === g.skills.length ? null : new Set(hits);
    const items = [];
    for (const p of g.parts) {
      const ph = hit ? p.skills.filter((s) => hit.has(s)) : p.skills;
      if (!ph.length) continue;
      const fk = g.key + "\n" + p.key;
      const folded = filtering ? unfiltered.has(fk) : folds[fk] ?? g.skills.length > MANY;
      items.push({ key: ["p", p.key, folded, filtering, ph.length].join("\n"), h: SUB_H, make: () => partHead(g, p, ph, folded, filtering, fk, redraw, all) });
      if (!folded) for (const s of ph) items.push(row(s));
    }
    return items;
  }

  function partHead(g, p, hits, folded, filtering, fk, redraw, all) {
    const head = el("div", "row lib-row click lib-subhead" + (folded ? "" : " open"));
    const chev = el("span", "chev");
    chev.append(svg(CHEV_R, 10, 1.7));
    const n = p.skills.length;
    if (picking) head.append(pickAll(hits));
    head.append(chev, el("span", "name" + (p.mono && p.key ? " mono" : ""), p.label),
      el("span", "sub", filtering && hits.length !== n ? t("{n} of {total}", { n: hits.length, total: n }) : String(n)));
    // a dot when GitHub changed some of its skills
    const stale = p.skills.filter((s) => s.check?.status === "update" && !isGone(s)).length;
    if (stale) {
      const dot = el("span", "lib-dot");
      dot.title = stale === 1 ? t("1 skill has an update") : t("{n} skills have updates", { n: stale });
      head.append(dot);
    }
    // its skills on or off for an agent at once, as a group's are (#791)
    head.append(el("span", "grow"));
    // a part's skills removed together, as its group's are; ahead of the
    // chips, as a row's buttons are, so the chips end where the rows' do
    const acts = el("div", "lib-rowacts");
    acts.append(removeGroupButton(hits, (g.mine || repoLabel(g.repo) || t("On this computer")) + " › " + p.label));
    head.append(acts);
    if (all.length) {
      const live = p.skills.map((s) => skillNamed(s.name) || s);
      head.append(groupChips(live, all, null));
    }
    head.title = folded ? t("Show its skills") : t("Hide its skills");
    // a click draws it anew, and the first part's only neighbour above is
    // the list's empty pad: the page held the next part's heading, pushed
    // down by the rows opened, and scrolled the clicked one away
    // (jinpwng on X). Held is its list instead, whose top doesn't move.
    head.dataset.unrolls = "";
    head.onclick = () => {
      if (filtering) { if (folded) unfiltered.delete(fk); else unfiltered.add(fk); }
      else { folds[fk] = !folded; saveFolds(); }
      redraw();
    };
    return head;
  }

  // the skill as magpie last said, for a row drawn after the list was:
  // a row scrolled away and back is drawn from what the page has now
  let named = null;
  function skillNamed(name) {
    if (named?.lib !== lib) named = { lib, by: new Map(lib.skills.map((s) => [s.name, s])) };
    return named.by.get(name);
  }

  function groupCard(g, hits, all, folded, filtering, w, redraw) {
    const card = el("div", "list lib-card lib-group");
    card.dataset.group = g.key;
    const head = el("div", "row lib-row click lib-grouphead" + (folded ? "" : " open"));
    const who = el("div", "who");
    const title = g.mine || repoLabel(g.repo) || t("On this computer");
    const name = el("div", "name" + (g.repo ? " mono" : ""), title);
    who.append(name);
    const n = g.skills.length;
    const sub = el("div", "sub", filtering && hits.length !== n ? t("{n} of {total} skills", { n: hits.length, total: n })
      : n === 1 ? t("1 skill") : t("{n} skills", { n }));
    // those kept in ~/.agents/skills, which some agents read themselves:
    // said on the heading, before its chips are clicked (#1862)
    const shared = g.skills.filter((s) => all.some((a) => s.always?.includes(a.id)));
    if (shared.length) {
      const readers = all.filter((a) => shared.some((s) => s.always.includes(a.id))).map((a) => a.name).join(", ");
      const note = el("span", "lib-itself", " · " + t("{n} in ~/.agents/skills", { n: shared.length }));
      sub.title = t("{agents} read ~/.agents/skills themselves: they have these {n} whatever is ticked here, and turning the group off for them leaves those on", { agents: readers, n: shared.length });
      sub.append(note);
    }
    who.append(sub);
    const tags = el("div", "lib-tags");
    // one changed here is updated from its own row, which asks first (#1449)
    const stale = g.skills.filter((s) => s.check?.status === "update" && !s.edited && !isGone(s));
    const gone = g.skills.filter((s) => isGone(skillNamed(s.name) || s));
    if (gone.length) tags.append(cleanUpButton(gone.map((s) => skillNamed(s.name) || s)));
    // every update in this group alone: the bar's Update {n} above is the
    // same button, so the heading doesn't say it twice (jtbbtnt54249 on X)
    const barSame = stale.length === lib.skills.filter((s) => s.check?.status === "update" && !s.edited && !isGone(s)).length;
    if (stale.length && !barSame) {
      const u = button(t("Update {n}", { n: stale.length }), "action lib-updall", async (e, b) => {
        b.classList.add("busy");
        b.textContent = t("Updating…");
        await updateAllSkills(stale.map((s) => s.name));
      });
      u.title = stale.length === 1 ? t("Fetch {name} from GitHub again", { name: stale[0].name }) : t("Fetch the {n} skills GitHub changed again", { n: stale.length });
      tags.append(u);
    }
    const have = groupChips(g.skills, all, title);
    const acts = el("div", "lib-rowacts");
    // a group of the user's is renamed in place, or let go: its skills go
    // back to their sources' groups, and stay in the library as they are
    if (g.mine) {
      const rn = button(t("Rename"), "lib-updall lib-grouprename", () => renameGroup(g, name));
      rn.title = t("Rename this group");
      const un = button(t("Ungroup"), "lib-updall lib-ungroup", () => ungroup(g.mine, null));
      un.title = t("Let this group go: its skills go back to where they came from, and stay as they are");
      tags.append(rn, un);
    }
    if (g.repo) {
      const o = button("", "lib-icon", () => browse(repoURL(g.repo)));
      o.append(svg(GLYPH.out, 13, 1.4));
      o.title = repoURL(g.repo).startsWith("https://github.com/") ? t("Open {repo} on GitHub", { repo: g.repo }) : t("Open {repo}", { repo: g.repo });
      acts.append(o);
    }
    // every skill of the group at once, through the same sheet and
    // removal as Select's Remove… (rigentei on X: one row's trash at a
    // time, or Remove all); filtering, only those the filter shows
    acts.append(removeGroupButton(hits, title));
    const chev = el("span", "chev");
    chev.append(svg(CHEV_R, 11, 1.7));
    const pic = g.repo ? mark(g.skills.find((s) => s.icon)?.icon, GLYPH.skill, title) : glyph(g.mine ? GLYPH.skill : GLYPH.folder);
    if (picking) head.append(pickAll(hits));
    // its buttons ahead of the chips, as a row's are: the chips end over
    // the rows' (library.css keeps the chevron's room at a row's end)
    head.append(pic, who, tags, acts, have, chev);
    head.title = folded ? t("Show its skills") : t("Hide its skills");
    head.onclick = () => {
      if (filtering) { if (folded) unfiltered.delete(g.key); else unfiltered.add(g.key); }
      else { folds[g.key] = !folded; saveFolds(); }
      redraw();
    };
    card.append(head);
    if (!folded) card.append(w.el);
    return card;
  }

  // A group's chips: which agents have its skills, all of them or some,
  // and a click gives an agent every one of them or takes them all (#787,
  // mintonight: a repository's skills were on or off one row at a time).
  // A chip is lit when its agent has them all; one with some is half lit,
  // and a click gives it the rest. All gives them to every agent shown.
  // A part's chips (#791, mintonight: the lark-* skills of Feishu's pack
  // on or off together) and a pick's are the same, said of so many skills
  // rather than of a repository.
  // Servers picked (#1027) are the same, counted of those an agent can
  // reach: one given every server it can reach of them has them all, and
  // one that can reach none of them can't be given them.
  // A skill kept in ~/.agents/skills is had by an agent that reads that
  // folder itself whatever is ticked (alwaysFor): a group's chips count, and
  // give or take, only the skills magpie decides for each agent (#1862,
  // WardLu: the group's chip went off and its rows stayed lit). An agent
  // that reads every one of them itself is lit and locked, as a row's chip
  // is; one that reads some says how many, before the click and after it.
  function groupChips(skills, all, repo, kind = "skills") {
    const servers = kind === "servers", hooks = kind === "hooks";
    const n = skills.length, names = skills.map((s) => s.name);
    const own = (s, a) => !s.always?.includes(a.id);
    const can = (s, a) => (servers ? !!reaches(s)(a) : own(s, a));
    const reach = (a) => skills.filter((s) => can(s, a)).length;
    const count = (a) => skills.filter((s) => can(s, a) && s.agents?.includes(a.id)).length;
    const itself = (a) => (servers ? 0 : skills.filter((s) => !own(s, a)).length);
    const full = all.filter((a) => reach(a) && count(a) === reach(a)).map((a) => a.id);
    // each agent is sent the names it can be given: a skill it reads
    // itself is left as it is, so a group's agents may go in more than one
    const send = async (ids, on) => {
      const by = new Map();
      for (const id of ids) {
        const a = all.find((x) => x.id === id);
        const ns = servers || !a ? names : skills.filter((s) => own(s, a)).map((s) => s.name);
        const k = ns.join("\n");
        if (!by.has(k)) by.set(k, { names: ns, agents: [] });
        by.get(k).agents.push(id);
      }
      let v = null;
      for (const g of by.values()) v = await api("library/" + kind + "/agents-some", { names: g.names, agents: g.agents, on });
      return v;
    };
    const change = async (next) => {
      const on = next.filter((id) => !full.includes(id)), off = full.filter((id) => !next.includes(id));
      box.classList.add("busy");
      try {
        let v = null;
        if (on.length) v = await send(on, true);
        if (off.length) v = await send(off, false);
        if (!v) return;
        take(v);
        const who = (ids) => ids.map(nameOf).join(", ");
        // taken from an agent that still reads some of them itself: said so
        const still = off.map((id) => all.find((x) => x.id === id)).filter((a) => a && itself(a));
        const kept = still.length ? " — " + t("{agent} still reads {n} of them from ~/.agents/skills itself", { agent: still[0].name, n: itself(still[0]) })
          + (still.length > 1 ? " " + t("(and {n} more)", { n: still.length - 1 }) : "") : "";
        report(v.result, (repo != null
          ? (on.length ? t("{repo}'s skills are on for {agents}", { repo, agents: who(on) }) : t("{repo}'s skills are off for {agents}", { repo, agents: who(off) }))
          : n === 1 ? (on.length ? t("{name} is on for {agents}", { name: names[0], agents: who(on) }) : t("{name} is off for {agents}", { name: names[0], agents: who(off) }))
          : servers ? (on.length ? t("{n} servers are on for {agents}", { n, agents: who(on) }) : t("{n} servers are off for {agents}", { n, agents: who(off) }))
          : (on.length ? t("{n} skills are on for {agents}", { n, agents: who(on) }) : t("{n} skills are off for {agents}", { n, agents: who(off) }))) + kept);
      } catch (e) {
        status(e.message, "err", 6000);
      }
      render();
    };
    // an agent's profiles are one chip here too (Yanzhongixuy on X: a
    // repository's heading drew an icon for each of twenty Hermes profiles)
    change.rows = true;
    const box = agentChips(all, full, change, { all: true, blocked: servers ? (a) => (reach(a) ? "" : n === 1 ? sseBlocked(skills[0])(a) : t("{agent} can reach none of these servers", { agent: a.name }))
      : null,
    always: servers || !n ? null : (a) => (reach(a) ? "" : n === 1 ? alwaysFor(skills[0])(a)
      : t("{agent} reads ~/.agents/skills itself, where all of these are kept — it has them whatever is ticked here", { agent: a.name })),
    has: (a) => count(a) > 0, used: listUsed(servers ? "servers" : "skills"), dress });
    return box;
    function dress(box) {
      box.classList.add("lib-groupchips");
      // a profiles chip is half lit when a profile of it has some of the skills
      for (const c of box.querySelectorAll(".lib-ag[data-members]")) {
        const ms = idsOf(c).map((id) => all.find((x) => x.id === id)).filter((a) => a && reach(a));
        if (ms.some((a) => count(a) && count(a) < reach(a)) || (ms.some((a) => count(a)) && !c.classList.contains("on"))) c.classList.add("some");
      }
      for (const c of box.querySelectorAll(".lib-ag[data-agent]")) {
        const a = all.find((x) => x.id === c.dataset.agent), k = count(a), m = reach(a);
        if (!m) continue;
        if (k && k < m) c.classList.add("some");
        c.title = (servers
          ? (k === m ? t("{agent} has all of these servers — click to take them away", { agent: a.name })
            : k ? t("{agent} has {n} of these servers — click to give it the rest", { agent: a.name, n: k })
            : t("Give {agent} all of these servers", { agent: a.name }))
          : (k === m ? t("{agent} has all of them — click to take them away", { agent: a.name })
            : k ? t("{agent} has {n} of them — click to give it the rest", { agent: a.name, n: k })
            : t("Give {agent} all of them", { agent: a.name }))
            + (m < n ? "\n" + t("It reads {n} of them from ~/.agents/skills itself: a click here leaves those as they are", { n: n - m }) : ""));
        if (m < n) c.classList.add("partly");
      }
      const every = box.querySelector(".lib-ag.all");
      if (every) every.title = every.classList.contains("on")
        ? (servers ? t("Every agent has all of these servers — click to take them from every one") : t("Every agent has all of them — click to take them from every one"))
        : servers ? t("Give all of these servers to every agent") : t("Give all of them to every agent");
    }
  }

  // ---------- some skills, picked, on or off at once ----------

  // Select puts a box on each skill's row, and on each heading for the
  // skills under it, and a bar under the list turns the ones picked on or
  // off for an agent at once (#791, mintonight: 能不能支持多选来开启或关闭):
  // its chips work as a group's do. Done takes the boxes away.
  // The servers' page has the same (#1027, emo172), one box on each row.
  function pickButton(kind) {
    const b = button(picking ? t("Done") : t("Select"), "action lib-updall lib-select", () => {
      picking = picking ? "" : kind;
      picked.clear();
      pickErrs.clear();
      pickAnchor = null;
      render();
    });
    b.dataset.alt = picking ? t("Select") : t("Done"); // as wide as the other, see library.css
    const skills = kind === "skills", hooks = kind === "hooks", subs = kind === "subagents";
    b.title = picking ? (skills ? t("Stop picking skills") : (t("Stop picking servers")))
      : skills ? t("Pick some skills and turn them on or off together") : (t("Pick some servers and turn them on or off together"));
    // one Select at a time, the found skills' Select's other side: ending
    // it from here would take its bar away, scrolling the page
    if (pickFound && pickFound === kind && !picking) {
      b.disabled = true;
      b.title = skills ? t("Done picking the skills in your agents first") : t("Done picking the servers in your agents first");
    }
    return b;
  }

  // what's picked is a page's own: another page, or a list too short to
  // pick from, ends it, and a name no longer in the list isn't picked
  function pickingFor(kind, items) {
    if (picking && (picking !== kind || items.length < 2)) { picking = ""; picked.clear(); pickErrs.clear(); }
    if (pickFound && pickFound !== kind) endFoundPick();
    for (const n of picked) if (!items.some((x) => x.name === n)) picked.delete(n);
    for (const n of pickErrs.keys()) if (!items.some((x) => x.name === n)) pickErrs.delete(n);
  }

  // a row with a box, which its click ticks rather than opening it
  function pickRow(row, name) {
    const box = pickBox([name]);
    row.prepend(box);
    row.classList.toggle("picked", picked.has(name));
    row.onclick = (e) => box.onclick(e);
    row.onmousedown = noShiftSelect;
    row.title = t("Select {name}", { name });
    // one the bar's Remove couldn't take out says why, under its name, in
    // place of its line (a row's height is held, so it takes no more room)
    const why = pickErrs.get(name), sub = why && row.querySelector(":scope > .who > .sub");
    if (sub) {
      row.classList.add("lib-pickfailed");
      sub.className = "sub lib-pickerr";
      sub.textContent = sub.title = t("Not removed: {error}", { error: why });
    }
    return row;
  }

  // the skills the filter shows, in every group, folded or not
  function shownSkills() {
    const q = skillQuery.trim().toLowerCase();
    return skillGroups().flatMap((g) => skillHits(g, q));
  }

  // A box for some skills: ticked when they're all picked, half when some
  // are; a click picks them all, or none when they all were.
  // The found skills' boxes are the same, on their own set (set, sync).
  function pickBox(names, set = picked, sync = syncPicks) {
    const box = el("input", "lib-pickbox");
    box.type = "checkbox";
    box._names = names;
    box._set = set;
    paintPick(box);
    box.onclick = (e) => {
      e.stopPropagation();
      // one row's box: shift picks every row from the last one clicked
      // to this, as a list in Finder does
      const one = names.length === 1 ? names[0] : "";
      if (one && e.shiftKey && pickRange(set, one)) return void sync();
      const every = names.length && names.every((n) => set.has(n));
      for (const n of names) if (every) set.delete(n); else set.add(n);
      if (one) pickAnchor = { set, name: one };
      sync();
    };
    return box;
  }
  const pickAll = (skills) => pickBox(skills.map((s) => s.name));

  // the rows from the anchor to this one, as they are in sight now, all
  // picked; false with no anchor in this list, for a plain tick
  function pickRange(set, name) {
    if (pickAnchor?.set !== set || pickAnchor.name === name) return false;
    const order = set === picked && picking === "skills" ? skillOrder()
      : [...page.querySelectorAll(".lib-pickbox")].filter((b) => b._set === set && b._names.length === 1 && !b.closest(".lib-pickbar") && b.parentElement?.classList.contains("lib-row")).map((b) => b._names[0]);
    const a = order.indexOf(pickAnchor.name), b = order.indexOf(name);
    if (a < 0 || b < 0) return false;
    for (const n of order.slice(Math.min(a, b), Math.max(a, b) + 1)) set.add(n);
    pickAnchor = { set, name };
    return true;
  }
  // a shift-click picks; it doesn't select the rows' text
  const noShiftSelect = (e) => { if (e.shiftKey) e.preventDefault(); };

  // the library's skills in the order they are drawn, in the groups and
  // parts open now: the list draws only the rows in sight (windowed)
  function skillOrder() {
    const groups = skillGroups(), q = skillQuery.trim().toLowerCase(), narrow = !!(q || skillAgent), single = groups.length === 1, out = [];
    for (const g of groups) {
      const hits = skillHits(g, q);
      if (!hits.length || (!single && groupFolded(g, narrow))) continue;
      for (const it of groupItems(g, hits, [], narrow, null)) if (it.key.startsWith("s\n")) out.push(it.key.slice(2));
    }
    return out;
  }

  // ⌘-click (Ctrl-click elsewhere) on a row starts its list's Select with
  // the row picked, as Finder's does: no Select to find first. Never for a
  // click on a row's own button or chip, nor a list too short to pick from
  function modPick(e, kind, name, found) {
    if (!(e.metaKey || e.ctrlKey) || e.shiftKey || e.altKey || e.target.closest?.("button, a, input, label, .lib-agents")) return false;
    e.preventDefault();
    if (found) {
      // one Select at a time: ending the library's would take its bar away
      // above this row, moving it from under the pointer
      if (picking === kind) {
        status(kind === "skills" ? t("Done picking the library's skills first") : t("Done picking the library's servers first"), "warn", 4000);
        return true;
      }
      endFoundPick();
      pickFound = kind;
      foundPicked.add(name);
      pickAnchor = { set: foundPicked, name };
    } else {
      if (pickFound === kind) endFoundPick();
      picking = kind;
      picked.clear();
      pickErrs.clear();
      picked.add(name);
      pickAnchor = { set: picked, name };
    }
    render();
    return true;
  }
  function paintPick(box) {
    const k = box._names.filter((n) => box._set.has(n)).length;
    box.checked = k > 0 && k === box._names.length;
    box.indeterminate = k > 0 && k < box._names.length;
    const row = box.parentElement;
    if (row?.classList.contains("lib-skill") || row?.classList.contains("lib-server") || row?.classList.contains("lib-hook") || row?.classList.contains("lib-subagent") || row?.classList.contains("lib-found") || row?.classList.contains("lib-foundserver")) row.classList.toggle("picked", box.checked);
  }
  // every box drawn, and the bar, as the picks are now
  function syncPicks() {
    if (!picked.size) naming = false;
    for (const b of page.querySelectorAll(".lib-pickbox")) paintPick(b);
    const bar = page.querySelector(".lib-pickbar:not(.lib-foundbar)");
    if (bar) bar.replaceWith(pickBar(picking === "servers" ? mcpAgents() : (skillAgents())));
  }

  // the servers' bar is the same, with no filter or groups (#1027)
  function pickBar(all) {
    const bar = el("div", "row lib-row lib-pickbar");
    const servers = picking === "servers", hooks = picking === "hooks", subs = picking === "subagents";
    const own = servers ? lib.servers : (lib.skills);
    const shown = (servers) ? own : shownSkills(), q = (!servers) && (skillQuery.trim() || skillAgent);
    const every = el("label", "lib-pickall");
    every.append(pickAll(shown), el("span", "", q ? t("All {n} that match", { n: shown.length }) : t("All {n}", { n: shown.length })));
    every.onclick = (e) => e.stopPropagation();
    const skills = own.filter((s) => picked.has(s.name));
    const n = skills.length;
    bar.append(every, el("span", "lib-pickn" + (n ? "" : " none"), n ? t("{n} selected", { n })
      : servers ? t("Pick servers to turn them on or off together") : (t("Pick skills to turn them on or off together"))), el("span", "grow"));
    if (n && naming) return nameBar(bar, skills);
    if (n) {
      // a subagent's agents are ticked on its own row: the bar only removes
      bar.append(groupChips(skills, all, null, picking || "skills"));
      // a group of the user's made of them, or the ones in one let go (#791)
      if ((!servers) && sortOf("libSkills", SKILL_SORTS()) === "source") {
        const gb = button(t("Group…"), "lib-updall lib-pickgroup", () => { naming = true; syncPicks(); });
        gb.title = t("Put the skills picked in a group of your own");
        bar.append(gb);
        const own = (lib.skillGroups || []).filter((u) => u.skills.some((x) => picked.has(x)));
        if (own.length) {
          const ub = button(t("Ungroup"), "lib-updall lib-pickungroup", async () => {
            for (const u of own) await ungroup(u.name, u.skills.filter((x) => picked.has(x)));
          });
          ub.title = t("Take the skills picked out of their groups");
          bar.append(ub);
        }
      }
      if (servers && projectMCPAgents().length) bar.append(copyConfigButton(skills.map((x) => x.name)));
      // the ones picked out of the library (#1852): asked first, as Remove
      // all asks, and each taken out as its own row's Remove would. Its
      // label holds still as the count changes (the count is beside it, and
      // in the sheet), so a pick never rewraps the bar under the pointer
      const rm = button(t("Remove…"), "action danger lib-updall lib-pickrm", () => servers ? confirmRemoveEveryServer(skills) : (confirmRemoveEverySkill(skills)));
      rm.title = servers ? t("Take the servers picked out of the library") : (t("Take the skills picked out of the library"));
      bar.append(rm);
      const c = button(t("Clear"), "lib-updall lib-pickclear", () => { picked.clear(); syncPicks(); });
      c.title = t("Unpick them all");
      bar.append(c);
    }
    bar.append(button(t("Done"), "action lib-updall lib-pickdone", () => { picking = ""; picked.clear(); pickErrs.clear(); render(); }));
    return bar;
  }

  // Copy config… (#1478, xiaozhu1337): the servers named as an agent's
  // project file has them — what magpie would write into a project it
  // keeps — on the clipboard, for a project the user adds them to by hand.
  // A server the agent can't take that way is left out, and said.
  function copyConfigButton(names) {
    const b = button(t("Copy config…"), "lib-updall lib-copyconfig", () => {
      const opts = projectMCPAgents().map((a) => ({ v: a.id, name: a.name, literalName: true, note: a.projectMCP }));
      openProtoMenu(b, opts, "", async (id) => {
        const a = projectMCPAgents().find((x) => x.id === id);
        if (!a) return;
        try {
          const c = await api("library/mcp/config", { agent: id, names });
          const out = (c.skipped || []).join(", ");
          if (!c.text) return status(t("{agent} can't take {names} from a project's file", { agent: a.name, names: out }), "err", 6000);
          await copy(c.text, "", b, out
            ? t("Copied for {agent}, to paste into {file} in your project. Left out, as {agent} can't take them there: {names}", { agent: a.name, file: c.file, names: out })
            : t("Copied for {agent}, to paste into {file} in your project", { agent: a.name, file: c.file }));
        } catch (e) {
          status(e.message, "err", 6000);
        }
      }, "Copy as an agent's project file", "", "right");
    });
    b.title = names.length === 1 ? t("Copy {name} as an agent's project file has it, to paste into a project yourself", { name: names[0] })
      : t("Copy these servers as an agent's project file has them, to paste into a project yourself");
    return b;
  }

  // The bar asking a group's name for the skills picked: a new group's, or
  // one there is, which they join. Enter makes it, Escape goes back.
  function nameBar(bar, skills) {
    bar.classList.add("naming");
    const f = el("input", "lib-filter lib-groupname");
    f.placeholder = t("Group name");
    f.spellcheck = false;
    f.autocomplete = "off";
    const have = (lib.skillGroups || []).map((u) => u.name);
    const go = button(t("Group"), "action lib-updall lib-groupgo", () => makeGroup(f.value, skills));
    const sync = () => {
      const v = f.value.trim();
      go.disabled = !v;
      go.textContent = have.includes(v) ? t("Add to {name}", { name: v }) : t("Group");
    };
    f.oninput = sync;
    f.onkeydown = (e) => {
      e.stopPropagation();
      if (e.key === "Enter" && f.value.trim()) { e.preventDefault(); makeGroup(f.value, skills); }
      if (e.key === "Escape") { e.preventDefault(); naming = false; syncPicks(); }
    };
    sync();
    const back = button(t("Cancel"), "lib-updall lib-groupcancel", () => { naming = false; syncPicks(); });
    bar.append(el("span", "lib-pickn", skills.length === 1 ? t("Group 1 skill as") : t("Group {n} skills as", { n: skills.length })), f);
    // a group there is, to put them in with a click
    for (const h of have.slice(0, 4)) {
      const b = button(h, "lib-updall lib-groupto", () => makeGroup(h, skills));
      b.title = t("Add them to {name}", { name: h });
      bar.append(b);
    }
    bar.append(el("span", "grow"), back, go);
    requestAnimationFrame(() => f.focus({ preventScroll: true }));
    return bar;
  }

  async function makeGroup(name, skills) {
    name = name.trim();
    if (!name) return;
    try {
      const v = await api("library/skills/group", { name, names: skills.map((s) => s.name) });
      take(v);
      folds["my:" + name] = false; // a group just made is shown open
      saveFolds();
      picking = "";
      naming = false;
      picked.clear();
      report(v.result, skills.length === 1 ? t("{skill} is in {name}", { skill: skills[0].name, name }) : t("{n} skills are in {name}", { n: skills.length, name }));
    } catch (e) {
      status(e.message, "err", 6000);
    }
    render();
  }

  // a group of the user's let go, or only the skills named out of it
  async function ungroup(name, names) {
    try {
      const v = await api("library/skills/ungroup", { name, names: names || [] });
      take(v);
      if (names) for (const n of names) picked.delete(n);
      report(v.result, names ? t("{n} skills are out of {name}", { n: names.length, name }) : t("{name} is no longer a group", { name }));
    } catch (e) {
      status(e.message, "err", 6000);
    }
    render();
  }

  // a group's name, made a box to type its new one in
  function renameGroup(g, name) {
    const f = el("input", "lib-filter lib-grouprename-in");
    f.value = g.mine;
    f.spellcheck = false;
    f.autocomplete = "off";
    let done = false;
    const save = async () => {
      if (done) return;
      done = true;
      const to = f.value.trim();
      if (!to || to === g.mine) { render(); return; }
      try {
        const v = await api("library/skills/group", { old: g.mine, name: to, names: [] });
        take(v);
        if (g.key in folds) { folds["my:" + to] = folds[g.key]; delete folds[g.key]; saveFolds(); }
        report(v.result, t("{old} is now {name}", { old: g.mine, name: to }));
      } catch (e) {
        status(e.message, "err", 6000);
      }
      render();
    };
    f.onclick = (e) => e.stopPropagation();
    f.onkeydown = (e) => {
      e.stopPropagation();
      if (e.key === "Enter") { e.preventDefault(); save(); }
      if (e.key === "Escape") { e.preventDefault(); done = true; render(); }
    };
    f.onblur = save;
    name.replaceWith(f);
    f.focus({ preventScroll: true });
    f.select();
  }

  // ---------- a long list, drawn near the view first ----------

  // A list of items of known heights ({ key, h, make }) drawn in two goes:
  // the rows near the page's view at once, with room kept above and below
  // for the rest, and then the rest while the page is idle, a few rows at
  // a time, each kept once drawn. A scroll builds nothing and takes nothing
  // away, so it only paints what's there — unless it outruns the filling,
  // when what's left is drawn at once rather than a view a frame. A row
  // still wanted after a change (a filter, a fold) is kept as it is.
  const lists = new Set();
  let listFrame = 0;
  function syncLists() {
    cancelAnimationFrame(listFrame);
    listFrame = 0;
    if (page.hidden) return;
    let vp = null;
    for (const w of lists) {
      if (!w.el.isConnected) { if (w.shown) lists.delete(w); continue; } // its page is gone; one drawn again comes back
      if (!w.full()) w.sync(vp ||= page.getBoundingClientRect());
    }
  }
  const queueLists = () => { if (!listFrame) listFrame = requestAnimationFrame(syncLists); };
  // and while the page scrolls, its lists say so (library.css, .scrolling)
  let still = 0;
  const settled = () => { still = 0; for (const w of lists) w.el.classList.remove("scrolling"); };
  function wireLists() {
    page.addEventListener("scroll", () => {
      queueLists();
      if (!still) for (const w of lists) w.el.classList.add("scrolling");
      clearTimeout(still);
      still = setTimeout(settled, 150);
    }, { passive: true });
    // and while the window is resized, the page says so (.lib-resizing): a
    // chip's slide is not run as the hand closes up, which in WebKit was
    // most of each step's time with thousands of chips (lexrus on X)
    let sizing = 0;
    window.addEventListener("resize", () => {
      queueLists();
      if (!sizing) page.classList.add("lib-resizing");
      clearTimeout(sizing);
      sizing = setTimeout(() => { sizing = 0; page.classList.remove("lib-resizing"); }, 600);
    });
  }

  // The filling: one list's next few rows per idle moment, the lists in turn.
  const FILL = 20;
  const filling = new Set();
  let fillTask = 0;
  const idle = window.requestIdleCallback
    ? (f) => requestIdleCallback(f, { timeout: 200 })
    : (f) => setTimeout(f, 24);
  function queueFill(w) {
    filling.add(w);
    if (!fillTask) fillTask = idle(fillSome);
  }
  function fillSome() {
    fillTask = 0;
    for (const w of filling) {
      if (!w.el.isConnected || w.full()) { filling.delete(w); continue; }
      w.grow(FILL);
      if (w.full()) filling.delete(w);
      break;
    }
    if (filling.size) fillTask = idle(fillSome);
  }

  function windowed() {
    const box = el("div", "lib-vl");
    const above = el("div", "lib-vpad"), below = el("div", "lib-vpad");
    box.append(above, below);
    let items = [], tops = [0], from = 0, to = 0;
    let live = new Map(); // key → its row, for the items from…to
    // placed: drawn where the view is since the items were set. A list set
    // before its page was in the window (render) has only its first rows,
    // and its first look at the view is a placing, not a scroll that
    // outran the filling: taken for one, it drew every row at once, all
    // 150 skills before the tab's first frame (gandli on X)
    let placed = false;
    const w = { el: box, shown: false };
    // the first item whose bottom is below y
    const at = (y) => {
      let lo = 0, hi = items.length;
      while (lo < hi) { const mid = (lo + hi) >> 1; if (tops[mid + 1] > y) hi = mid; else lo = mid + 1; }
      return lo;
    };
    const node = (i) => {
      const it = items[i];
      let n = live.get(it.key);
      if (!n) n = it.make();
      n.classList.toggle("first", i === 0);
      return n;
    };
    const pads = () => {
      above.style.height = tops[from] + "px";
      below.style.height = tops[items.length] - tops[to] + "px";
    };
    // draw items a…b around those drawn (a ≤ from, b ≥ to), or afresh,
    // keeping the rows of those already drawn
    function show(a, b, fresh) {
      if (!fresh && a === from && b === to) return;
      if (!fresh && a <= from && b >= to && from < to) {
        if (a < from) {
          const f = document.createDocumentFragment();
          const made = [];
          for (let i = a; i < from; i++) { const n = node(i); made.push([items[i].key, n]); f.append(n); }
          above.after(f);
          for (const [k, n] of made) live.set(k, n);
        }
        if (b > to) {
          const f = document.createDocumentFragment();
          for (let i = to; i < b; i++) { const n = node(i); live.set(items[i].key, n); f.append(n); }
          below.before(f);
        }
      } else {
        const next = new Map(), rows = [];
        for (let i = a; i < b; i++) { const n = node(i); next.set(items[i].key, n); rows.push(n); }
        for (const [k, n] of live) if (next.get(k) !== n) n.remove();
        live = next;
        // rows kept stay where they are; the others go in between them
        let prev = above;
        for (const n of rows) {
          if (prev.nextSibling !== n) prev.after(n);
          prev = n;
        }
      }
      from = a; to = b;
      pads();
    }
    w.full = () => from === 0 && to === items.length;
    // n more rows, below what's drawn first, then above it
    w.grow = (n) => {
      const b = Math.min(items.length, to + n);
      show(Math.max(0, from - (n - (b - to))), b);
    };
    w.set = (next) => {
      items = next;
      tops = [0];
      for (const it of items) tops.push(tops[tops.length - 1] + it.h);
      // placed, what's near the view; until then the first rows, enough for one
      placed = false;
      if (box.isConnected && !page.hidden) w.sync(page.getBoundingClientRect(), true);
      else show(0, Math.min(items.length, 12), true);
      if (!w.full()) queueFill(w);
    };
    w.sync = (vp, fresh) => {
      w.shown = true;
      lists.add(w);
      const r = box.getBoundingClientRect();
      const total = tops[items.length];
      if (!total) { show(0, 0, fresh); return; }
      const k = r.height ? r.height / total : 1; // the page may be zoomed
      const view = vp.height / k;
      const top = (vp.top - r.top) / k, bottom = (vp.bottom - r.top) / k;
      // the rows in view and half a view about it
      const a = top - view / 2 > total ? items.length : at(Math.max(0, top - view / 2));
      const b = bottom + view / 2 < 0 ? 0 : Math.min(items.length, at(bottom + view / 2) + 1);
      if (fresh || !placed) { placed = true; show(a, Math.max(a, b), true); return; }
      // a scroll past what's filled in: the rest, now
      if (from === to || (a < b && (a < from || b > to))) show(0, items.length, from === to);
    };
    lists.add(w);
    return w;
  }

  // ---------- projects ----------

  // A project is a folder of the user's whose agents get some of the
  // library's skills there, as the project's own: linked (or copied) into
  // the folder each agent reads a project's skills from, and kept out of
  // git in the project's .gitignore. Only what magpie placed is taken away.
  // Its MCP servers are written into the file each agent reads a project's
  // servers from (.mcp.json, .codex/config.toml…), beside what's there; the
  // MCP tab lists the same projects with the servers.
  let addingProject = null;       // the folder being added: { dir, error, busy }
  const openProjects = new Set(); // projects whose skills (or servers) are shown
  // An open project's card lists the skills it has, not every library
  // skill as though each were in it (POM_JUMPING on X): its menu picks
  // which go in. A row whose chips are switched off stays till the card is
  // closed, so it doesn't vanish under the pointer.
  const projectShown = new Map(); // project dir → the skills its open card lists
  const projectAgents = () => projectTwinned(shownAgents().filter((a) => a.projectSkills), "sameSkills", "projectSkills");
  const projectSkillBlocked = (p, a) => p.dshRoot && a.id.split("@")[0] === "dsh"
    ? t("DeepSeek Harness reads project skills at {root}, not in this subfolder", { root: p.dshRoot }) : "";
  // An old local choice can still be removed, but never added back while
  // dsh reads from an ancestor. Other chips leave that choice as it was
  function projectSkillRemoval(p, on, chips) {
    for (const c of chips.children) {
      const id = c.dataset.agent;
      const why = id && projectSkillBlocked(p, { id });
      if (!why || !on.includes(id) || !c.classList.contains("blocked") || c.classList.contains("always")) continue;
      c.removeAttribute("aria-disabled");
      c.title = why + "\n" + t("{agent} has it — click to take it away", { agent: nameOf(id) });
      const remove = c.onclick;
      c.onclick = (e) => {
        remove(e);
        if (c.getAttribute("aria-pressed") === "false") {
          c.setAttribute("aria-disabled", "true");
          c.title = why;
        }
      };
    }
    return chips;
  }
  // a project's file may take less than the agent's own: Pi's .pi/mcp.json
  // no SSE, whatever extension its user-wide file is for
  const projectMCPAgents = () => projectTwinned(shownAgents().filter((a) => a.projectMCP), "sameMCP", "projectMCP").map((a) => (a.projectNoSSE ? { ...a, noSSE: true } : a));
  // twins in a project too when they read one folder or file there
  function projectTwinned(list, key, where) {
    return twinned(list, key).map((a) => {
      if (!a.twins) return a;
      const twins = a.twins.filter((id) => list.find((x) => x.id === id)?.[where] === a[where]);
      return twins.length ? { ...a, twins } : { ...a, twins: undefined };
    });
  }
  const projectFiles = () => [...new Set(projectMCPAgents().map((a) => a.projectMCP))].join(", ");

  function renderProjects(body, kind) {
    const rh = el("div", "row-head");
    rh.append(el("span", "label", kind === "skills" ? t("Project skills") : (((t("Project servers"))))), el("span", "grow"));
    if (!addingProject) rh.append(button(t("Add a project"), "action lib-updall", () => { addingProject = { dir: "" }; render(); }));
    body.append(rh);
    if (addingProject) body.append(addProjectCard(kind));
    if (!lib.projects.length && !addingProject) {
      body.append(el("p", "lib-aside", ((((kind === "mcp"
        ? t("Give a project's agents some of these servers as the project's own: magpie writes them into its {files}, leaving the rest of each file as it is.", { files: projectFiles() })
        : t("Give a project's agents some of these skills as the project's own: magpie links them into its .claude/skills and .agents/skills and keeps them out of git.")))))));
      return;
    }
    for (const p of lib.projects) body.append(projectCard(p, kind));
  }

  function addProjectCard(kind) {
    const a = addingProject;
    const card = el("div", "list lib-card lib-install");
    const line = el("div", "lib-find");
    const inp = el("input");
    inp.type = "text";
    inp.dataset.lib = "project";
    inp.placeholder = t("The project's folder, like ~/code/app");
    inp.spellcheck = false;
    inp.autocomplete = "off";
    inp.value = a.dir;
    inp.oninput = () => { a.dir = inp.value; };
    inp.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") add(); else if (e.key === "Escape") { addingProject = null; render(); } };
    line.append(glyph(GLYPH.folder, "lib-mini"), inp);
    // the app has the system's folder picker; a browser tab only the path
    if (!web) {
      line.append(button(t("Choose…"), "", async () => {
        try {
          const r = await api("library/projects/choose", {});
          if (r.dir) { a.dir = r.dir; a.error = ""; render(); }
        } catch (e) { status(e.message, "err", 6000); }
      }));
    }
    const go = button(a.busy ? t("Adding…") : t("Add"), "action", () => add());
    go.disabled = !!a.busy;
    line.append(go, button(t("Cancel"), "", () => { addingProject = null; render(); }));
    card.append(line);
    if (a.error) card.append(el("div", "lib-err", a.error));
    async function add() {
      const dir = a.dir.trim();
      if (!dir || a.busy) return;
      a.busy = true;
      render();
      const was = new Set(lib.projects.map((x) => x.dir));
      try {
        take(await api("library/projects/add", { dir }));
        addingProject = null;
        const p = lib.projects.find((x) => !was.has(x.dir));
        if (p) openProjects.add(p.dir);
        status((((kind === "mcp" ? t("{name} added — pick the servers it gets", { name: p?.name || dir }) : t("{name} added — pick the skills it gets", { name: p?.name || dir })))), "ok");
      } catch (e) {
        a.busy = false;
        a.error = e.message;
      }
      render();
    }
    return card;
  }

  function projectCard(p, kind) {
    const mcp = kind === "mcp", sub = kind === "subagents", ins = kind === "instructions", plg = kind === "plugins", hk = kind === "hooks";
    const card = el("div", "list lib-card lib-project" + (p.missing ? " missing" : ""));
    const isOpen = openProjects.has(p.dir);
    const head = el("div", "row lib-row click lib-projhead" + (isOpen ? " open" : ""));
    const who = el("div", "who");
    const nm = el("div", "name", p.name);
    if (p.missing) nm.append(tag(t("Folder is gone"), "warn"));
    else if (((((p.copy && !mcp))))) nm.append(tag(t("Copies"), ""));
    who.append(nm);
    const src = el("div", "lib-src");
    src.append(pathLink(p.dir));
    who.append(src);
    const names = Object.keys(((((mcp ? p.servers : p.skills)))) || {}).sort();
    const pills = el("div", "lib-tags");
    if (!isOpen) {
      for (const n of names.slice(0, 4)) pills.append(tag(n, "lib-dot"));
      if (names.length > 4) pills.append(tag("+" + (names.length - 4), ""));
      if (!names.length) pills.append(tag((((mcp ? t("No servers yet") : t("No skills yet")))), "lib-unchecked"));
    }
    const acts = el("div", "lib-rowacts");
    const rm = button("", "lib-icon danger", () => confirmRemoveProject(p));
    rm.append(svg(GLYPH.trash, 13, 1.4));
    rm.title = t("Remove the project");
    acts.append(rm);
    const chev = el("span", "chev");
    chev.append(svg(CHEV_R, 11, 1.7));
    head.append(glyph(GLYPH.folder), who, pills, acts, chev);
    head.onclick = () => { isOpen ? openProjects.delete(p.dir) : openProjects.add(p.dir); projectShown.delete(p.dir); render(); };
    head.title = ((((mcp ? (isOpen ? t("Hide its servers") : t("Pick the servers it gets")) : isOpen ? t("Hide its skills") : t("Pick the skills it gets")))));
    card.append(head);
    if (p.problems?.[""]) card.append(el("div", "lib-err", p.problems[""]));
    if (!isOpen) return card;
    projectMainOnly(p, card);
    if (mcp) return projectOwn(p, "servers", projectServers(p, card));

    const opts = el("div", "lib-projopts");
    const copy = toggle(p.copy, t("Copy files instead of linking"), (on) =>
      change("projects/copy", { dir: p.dir, copy: on }, on ? t("{name} gets copies now", { name: p.name }) : t("{name} gets links now", { name: p.name })));
    const lab = el("label", "lib-projcopy");
    const words = el("span", "", t("Copy files instead of linking"));
    words.onclick = (e) => { e.preventDefault(); copy.click(); };
    lab.append(copy, words);
    opts.append(lab, el("span", "note", p.copy
      ? t("Copies are made again whenever the library's skill changes; edits made to them are replaced.")
      : t("Links follow the library's skill: an update reaches the project at once.")));
    const all = projectAgents();
    card.dataset.dir = p.dir;
    const shown = projectShown.get(p.dir) || new Map();
    projectShown.set(p.dir, shown);
    opts.append(projectSkillsPick(p, all));
    card.append(opts);

    const listed = lib.skills.filter((s) => {
      // A chip can be clicked back while the card is open. A change in the
      // Library ends that temporary row along with its old exclusion.
      const agents = (s.agents || []).join("\n");
      if (shown.get(s.name) !== agents) shown.delete(s.name);
      if (p.skills[s.name]?.length || p.problems?.[s.name] || projectSkillExcluded(p, s)) shown.set(s.name, agents);
      return shown.has(s.name);
    });
    if (!listed.length) card.append(el("p", "lib-aside lib-projfoot lib-projnone", t("No skills yet")));
    for (const s of listed) {
      const row = el("div", "row lib-row lib-projskill");
      const w = el("div", "who");
      const n = el("div", "name", s.name);
      const problem = p.problems?.[s.name];
      if (problem) n.append(tag(t("Not placed"), "warn", problem));
      else if (skillProblem(s)) n.append(frontmatterTag(s));
      w.append(n);
      const sub = el("div", "sub", problem || skillProblem(s) || s.description || "");
      sub.title = problem || skillProblem(s) || s.description || "";
      w.append(sub);
      const on = p.skills[s.name] || [];
      // an agent reading the same folder as one that has it has it too
      const via = (a) => { const o = on.find((id) => agentOf(id)?.projectSkills === a.projectSkills); return o ? nameOf(o) : ""; };
      const blocked = (a) => (s.agents || []).includes(a.id) && !s.hidden ? "" : projectSkillBlocked(p, a);
      row.append(mark(s.icon, GLYPH.skill), w, projectSkillRemoval(p, on, scopedChips(p, s, all, "skill", { via, cantOff: routedOff, blocked })));
      card.append(row);
    }
    const dirs = [...new Set(all.map((a) => a.projectSkills))];
    const dsh = all.find((a) => projectSkillBlocked(p, a));
    if (dsh) card.append(el("p", "lib-aside lib-projfoot lib-projdsh", projectSkillBlocked(p, dsh)));
    card.append(el("p", "lib-aside lib-projfoot", t("Placed in {dirs} of the project and kept out of git, its .gitignore untouched. A folder there that isn't magpie's is left as it is.", { dirs: dirs.join(", ") })));
    const skip = shownAgents().filter((a) => a.skills && !a.projectSkills);
    if (skip.length) card.append(el("p", "lib-aside lib-projfoot", t("{agents} reads no project skills folder magpie knows of.", { agents: skip.map((a) => a.name).join(", ") })));
    return projectOwn(p, "skills", card);
  }

  // What the project's own files already give agents, apart from what magpie
  // placed (#7245): read-only rows under a heading, no chips, nothing here
  // changes or takes them away.
  function projectOwn(p, key, card) {
    const rows = p.own?.[key] || [];
    if (!rows.length) return card;
    const box = el("div", "lib-projown");
    box.append(el("div", "lib-projownhead", t("Project's own")));
    for (const r of rows) {
      const row = el("div", "row lib-row lib-projskill lib-projownrow");
      const w = el("div", "who");
      w.append(el("div", "name mono", r.name));
      const line = [r.event, r.transport, r.path].filter(Boolean).join(" · ");
      const sub = el("div", "sub mono", line);
      sub.title = r.description || line;
      w.append(sub);
      row.append(glyph(GLYPH.folder), w);
      box.append(row);
    }
    card.append(box);
    return card;
  }

  // The open card's menu of the library's skills, those in the project
  // ticked. One ticked goes to the agents the project's skills are for
  // already, or, in a project with none yet, to every agent here that
  // reads a project's skills; its chips change that after. One unticked is
  // taken out of the project. The rest keep their agents.
  function projectSkillExcluded(p, s) {
    return p.skillsOff?.[s.name]?.some((id) => s.agents?.includes(id));
  }

  // the agents a skill put in a project goes to: those its skills are for
  // already, or, in a project with none yet, every agent here that reads a
  // project's skills (dsh's left out where it reads them further up)
  function projectSkillAgents(p, all = projectAgents()) {
    const available = all.filter((a) => !projectSkillBlocked(p, a));
    const ids = new Set(available.map((a) => a.id));
    const used = [...new Set(Object.values(p.skills || {}).flat())].filter((id) => ids.has(id));
    return used.length ? used : (available.filter((a) => !a.gone && !a.unseen && !a.asleep)).map((a) => a.id);
  }

  // Where an install puts its skills (Kxsg79bEYFP4 on X): the agents
  // themselves, or one project, as its card's Skills menu would, the chips
  // then the agents that read a project's skills. Only there with a
  // project to pick. s is the sheet's { dir, agents }; redraw draws it
  // again once the place changed.
  const installProject = (s) => (s.dir && (lib.projects || []).find((p) => p.dir === s.dir && !p.missing)) || null;
  const installAgents = (s) => { const p = installProject(s); return p ? projectAgents().filter((a) => !projectSkillBlocked(p, a)) : skillAgents(); };
  const installBody = (s, body) => (installProject(s) ? { ...body, dir: s.dir } : body);
  const installedSay = (s, n) => {
    const p = installProject(s);
    if (!p) return n === 1 ? t("1 skill installed") : t("{n} skills installed", { n });
    return n === 1 ? t("1 skill installed in {name}", { name: p.name }) : t("{n} skills installed in {name}", { n, name: p.name });
  };
  function installWhere(s, redraw) {
    const shown = (lib.projects || []).filter((p) => !p.missing);
    if (!shown.length) return null;
    const p = installProject(s);
    const b = menuButton(p ? p.name : t("Agents"), "lib-installwhere", () => {
      const opts = [{ v: "", name: t("Agents"), literalName: true, note: "" },
        ...shown.map((x) => ({ v: x.dir, name: x.name, literalName: true, note: tilde(x.dir) }))];
      openProtoMenu(b, opts, installProject(s)?.dir || "", (v) => {
        const to = v ? shown.find((x) => x.dir === v) : null;
        if ((to?.dir || "") === (installProject(s)?.dir || "")) return;
        s.dir = to?.dir || "";
        s.agents = to ? projectSkillAgents(to) : (skillAgents()).map((a) => a.id);
        redraw();
      }, "Install to");
    });
    b.setAttribute("aria-expanded", "false");
    b.title = t("Install for the agents themselves, or into one project");
    return b;
  }

  function projectSkillsPick(p, all, after) {
    const b = menuButton(t("Skills"), "lib-projpick", () => {
      // a skill from the Library is ticked while on in the project for
      // an agent that can have it turned off here; unticking turns it off
      const offIds = all.filter((a) => a.projectSkillOff).map((a) => a.id);
      const global = (s) => (s.agents || []).filter((id) => offIds.includes(id) && !routedOff(agentOf(id) || { name: id }, s));
      const inherited = (s) => !p.skills[s.name]?.length && global(s).some((id) => !(p.skillsOff?.[s.name] || []).includes(id));
      const now = lib.skills.filter((s) => p.skills[s.name]?.length || p.problems?.[s.name] || inherited(s)).map((s) => s.name);
      // by source, as the Library lists them, a heading ticking its group
      const gs = skillGroups(true);
      const opts = gs.length < 2 ? lib.skills.map((s) => ({ v: s.name, name: s.name, literalName: true, note: "" }))
        : gs.flatMap((g) => {
          const title = g.mine || repoLabel(g.repo) || t("On this computer");
          return [{ v: "\x00" + g.key, group: g.skills.map((s) => s.name), name: title, literalName: true, note: "", find: g.repo },
            ...g.skills.map((s) => ({ v: s.name, name: s.name, literalName: true, note: "", find: g.repo || title }))];
        });
      openProtoMenu(b, opts, now, async (next) => {
        const byName = (n) => lib.skills.find((s) => s.name === n);
        let adds = next.filter((n) => !now.includes(n)), outs = now.filter((n) => !next.includes(n));
        // from the Library: on and off in the project, not the project's own
        const back = adds.filter((n) => projectSkillExcluded(p, byName(n)));
        const offs = outs.filter((n) => inherited(byName(n)));
        adds = adds.filter((n) => !back.includes(n));
        outs = outs.filter((n) => !offs.includes(n));
        if (back.length) {
          for (const n of back) projectShown.get(p.dir)?.delete(n);
          await change("projects/skill-off", { dir: p.dir, names: back, agents: [] }, t("{item} is back on in {name}", { item: back.join(", "), name: p.name }));
        }
        if (offs.length) {
          const ids = [...new Set(offs.flatMap((n) => global(byName(n))))];
          await change("projects/skill-off", { dir: p.dir, names: offs, agents: ids }, t("{item} is off in {name} for {agents}", { item: offs.join(", "), name: p.name, agents: ids.map(nameOf).join(", ") }));
        }
        const agents = projectSkillAgents(p, all);
        const names = (xs) => xs.join(", ");
        if (adds.length && agents.length) {
          await change("projects/skills", { dir: p.dir, names: adds, agents }, adds.length === 1
            ? t("{skill} is in {name} for {agents}", { skill: adds[0], name: p.name, agents: agents.map(nameOf).join(", ") })
            : t("{skills} are in {name} for {agents}", { skills: names(adds), name: p.name, agents: agents.map(nameOf).join(", ") }));
        }
        if (outs.length) {
          const shown = projectShown.get(p.dir);
          for (const n of outs) shown?.delete(n);
          await change("projects/skills", { dir: p.dir, names: outs, agents: [] }, outs.length === 1
            ? t("{skill} is out of {name}", { skill: outs[0], name: p.name })
            : t("{skills} are out of {name}", { skills: names(outs), name: p.name }));
        }
        after?.();
      }, "Pick the skills it gets", "", "right", false, lib.skills.length > 8 ? "Find a skill" : "");
    });
    b.setAttribute("aria-expanded", "false");
    if (!lib.skills.length || !all.length) b.disabled = true;
    return b;
  }

  // A project row's chip: lit at once, so a second click before magpie has
  // answered the first counts from it; the clicks are sent one at a time,
  // the last of them winning, and the page drawn again once they're in.
  const projectWriting = new Map();
  function projectChange(path, dir, name, done, offs = false) {
    const go = async (next, c) => {
      const on = offs ? !next.includes(c.dataset.agent) : next.includes(c.dataset.agent);
      c.classList.toggle("on", on);
      if (on) c.classList.remove("via");
      c.setAttribute("aria-pressed", on ? "true" : "false");
      const key = path + "\n" + dir + "\n" + name;
      const w = projectWriting.get(key);
      if (w) { w.want = next; return; }
      const me = { want: next };
      projectWriting.set(key, me);
      let sent = null;
      const same = () => [...sent].sort().join() === [...me.want].sort().join();
      try {
        while (!sent || !same()) {
          sent = me.want;
          const v = await api("library/" + path, { dir, name, agents: sent });
          take(v);
          if (same()) report(v.result, done(sent));
        }
      } catch (e) {
        status(e.message, "err", 6000);
        await api("library").then(take, () => {});
      }
      projectWriting.delete(key);
      render();
    };
    go.key = path + "\n" + dir + "\n" + name;
    return go;
  }

  // A project is the Library's global set with its own added and some of
  // the global ones turned off there. A row's chip is lit for an agent
  // that has the item in the project: given it in the Library (and not
  // turned off here), or by the project. A click on an agent that has it
  // from the Library turns it off, or back on, in this project alone; an
  // agent that can't have one turned off for a project keeps it lit, and
  // says so.
  function scopedChips(p, item, all, kind, opts = {}) {
    const skill = kind === "skill";
    const global = (id) => (item.agents || []).includes(id) && !item.hidden;
    const canOff = (a) => (skill ? a.projectSkillOff : a.projectOff) && !opts.cantOff?.(a, item);
    const offs = ((skill ? p.skillsOff : p.serversOff) || {})[item.name] || [];
    const own = ((skill ? p.skills : p.servers) || {})[item.name] || [];
    const on = all.filter((a) => (global(a.id) ? !offs.includes(a.id) : own.includes(a.id))).map((a) => a.id);
    const path = skill ? "projects/skill" : "projects/server";
    const say = (next) => next.length
      ? t(skill ? "{skill} is in {name} for {agents}" : "{server} is in {name} for {agents}", { skill: item.name, server: item.name, name: p.name, agents: next.map(nameOf).join(", ") })
      : t(skill ? "{skill} is out of {name}" : "{server} is out of {name}", { skill: item.name, server: item.name, name: p.name });
    const add = projectChange(path, p.dir, item.name, say);
    const off = projectChange(path + "-off", p.dir, item.name, (next) => next.length
      ? t("{item} is off in {name} for {agents}", { item: item.name, name: p.name, agents: next.map(nameOf).join(", ") })
      : t("{item} is back on in {name}", { item: item.name, name: p.name }), true);
    const change = (next, c) => {
      if (!global(c.dataset.agent || idsOf(c)[0])) return add(next.filter((id) => !global(id)), c);
      return off(all.filter((a) => global(a.id) && canOff(a) && !next.includes(a.id)).map((a) => a.id), c);
    };
    const always = (a) => global(a.id) && !canOff(a) ? opts.cantOff?.(a, item) || t("{agent} has it from the Library, and can't have it turned off in one project", { agent: a.name }) : "";
    const used = usedIn(path + "\n" + p.dir, () => (skill ? lib.skills : lib.servers).flatMap((x) => [
      ...(x.hidden ? [] : (x.agents || []).filter((id) => !((skill ? p.skillsOff : p.serversOff) || {})[x.name]?.includes(id))),
      ...(((skill ? p.skills : p.servers) || {})[x.name] || [])]));
    return agentChips(all, on, change, { ...opts, always, used, key: path + "\n" + p.dir + "\n" + item.name });
  }

  // A skill the skill router lists is reached through the router's own
  // skill, which a project can't turn one off in.
  const routedOff = (a, s) => lib.skillRouter && s.router !== "direct" && !s.manual
    ? t("{agent} reaches {skill} through the skill router, which can't leave it out in one project: set it to not go through the router first", { agent: a.name, skill: s.name })
    : "";

  // The project's card, open on the MCP tab: each library server with the
  // chips of the agents that read a project's own servers.
  function projectServers(p, card) {
    const all = projectMCPAgents();
    for (const s of lib.servers) {
      const row = el("div", "row lib-row lib-projskill lib-projserver");
      const w = el("div", "who");
      const n = el("div", "name mono", s.name);
      const problem = p.problems?.["mcp:" + s.name];
      if (problem) n.append(tag(t("Not written"), "warn", problem));
      w.append(n);
      const sub = el("div", "sub mono", problem || serverLine(s));
      sub.title = problem || serverLine(s);
      w.append(sub);
      row.append(mark(s.icon, s.transport === "stdio" ? GLYPH.cmd : GLYPH.web), w, scopedChips(p, s, all, "server", { blocked: sseBlocked(s) }));
      card.append(row);
    }
    if (!lib.servers.length) card.append(el("p", "lib-aside lib-projfoot", t("No servers in the library yet")));
    card.append(el("p", "lib-aside lib-projfoot", t("Written into {files} of the project, beside what's in them; a file magpie makes is kept out of git, its .gitignore untouched. A server there by the same name that isn't magpie's is left as it is.", { files: projectFiles() })));
    card.append(el("p", "lib-aside lib-projfoot", t("Claude Code asks before it starts a project's servers; Codex reads .codex/config.toml, and Pi .pi/mcp.json, only in a project you trust.")));
    const skip = shownAgents().filter((a) => a.mcp && !a.projectMCP);
    if (skip.length) card.append(el("p", "lib-aside lib-projfoot", t("{agents} reads no project MCP file magpie knows of.", { agents: skip.map((a) => a.name).join(", ") })));
    return card;
  }

  // A project in a git repository with other worktrees: they follow it,
  // unless it is kept to this checkout (#7252). Shown on every tab, since
  // it holds for everything the project has.
  function projectMainOnly(p, card) {
    const n = p.trees?.length || 0;
    if (!n && !p.mainOnly) return;
    const opts = el("div", "lib-projopts lib-projmain");
    const say = t("Only this checkout");
    const sw = toggle(!!p.mainOnly, say, (on) =>
      change("projects/main-only", { dir: p.dir, on }, on ? t("{name} is kept to this checkout", { name: p.name }) : t("{name}'s worktrees follow it again", { name: p.name })));
    const lab = el("label", "lib-projcopy");
    const words = el("span", "", say);
    words.onclick = (e) => { e.preventDefault(); sw.click(); };
    lab.append(sw, words);
    opts.append(lab, el("span", "note", p.mainOnly
      ? t("The repository's other worktrees get none of what this project has.")
      : n === 1 ? t("The repository's other worktree gets what this project has.") : t("The repository's {n} other worktrees get what this project has.", { n })));
    card.append(opts);
  }

  function confirmRemoveProject(p) {
    const ed = el("div", "editor lib-editor");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.trash), el("b", "", t("Remove {name}?", { name: p.name })));
    ed.append(head);
    const say = el("p", "lib-confirm");
    ed.append(say);
    // #514: skills or servers given to a project once are often to stay
    // there; magpie can forget the project and leave them as they are
    const has = p.placed?.length || p.instrFiles?.length || Object.values(p.wrote || {}).some((x) => x.length);
    const keep = el("input");
    keep.type = "checkbox";
    const tell = () => {
      say.textContent = keep.checked
        ? t("magpie forgets the project. The skills and MCP servers it put in the folder stay there as they are, kept out of git, and are yours from then on; a linked skill still follows the library's.")
        : t("The skills and MCP servers magpie put in it are taken away. Nothing else in the folder is touched.");
    };
    keep.onchange = tell;
    if (has) {
      const r = el("label", "lib-pick lib-keep");
      const w = el("span", "who");
      w.append(el("span", "name", t("Keep its skills and MCP servers")), el("span", "sub", t("Remove the project from magpie only, leaving what magpie wrote into it")));
      r.append(keep, w);
      ed.append(r);
    }
    tell();
    const bar = el("div", "bar");
    const go = button(t("Remove"), "primary danger-fill", async () => {
      const body = keep.checked ? { dir: p.dir, keep: true } : { dir: p.dir };
      if (await change("projects/remove", body, t(keep.checked ? "{name} removed, its skills and servers kept" : "{name} removed", { name: p.name }))) { openProjects.delete(p.dir); closeLibModal(true); }
    });
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click() };
    openLib(ed);
  }

  // Every skill from GitHub, fetched again; the ones that couldn't be are
  // said, and the rest are updated all the same.
  // names, when given, are the skills to update: those a check found GitHub
  // to have changed. adds are the new skills of a folder taken whole the
  // heading's Update counts with them, by ID: an update of names takes in
  // only those (#9244).
  async function updateAllSkills(names, adds) {
    try {
      const v = await api(names ? "library/skills/update-some" : "library/skills/update-all", names ? (adds?.length ? { names, new: adds } : { names }) : {});
      take(v);
      const res = v.result || {};
      const up = res.updated?.length || 0, no = res.unupdated || [], gone = res.gone || [];
      // skills a folder taken whole added since, taken in with the update
      const added = res.installed?.length || 0;
      const addedSaid = added === 1 ? t("1 skill installed") : t("{n} skills installed", { n: added });
      // one changed here is left as it is (#1449): said apart from those
      // that couldn't be fetched
      const isEdited = (p) => lib.skills.some((s) => s.edited && "skill:" + s.name === p.what);
      const kept = no.filter(isEdited).map((p) => p.what.replace(/^skill:/, "")), failed = no.filter((p) => !isEdited(p));
      if (no.length || gone.length) {
        const parts = [];
        if (gone.length) parts.push(goneSaid(gone));
        if (failed.length) {
          const p = failed[0];
          parts.push(t("{name} wasn't updated: {error}", { name: p.what.replace(/^skill:/, ""), error: p.error }) + (failed.length > 1 ? " " + t("(and {n} more)", { n: failed.length - 1 }) : ""));
        }
        if (kept.length) parts.push(t("Kept as you changed them: {names}. Update each from its row to replace your changes.", { names: kept.join(", ") }));
        if (up) parts.push(t("{n} up to date", { n: up }));
        if (added) parts.push(addedSaid);
        status(parts.join(" · "), "warn", 10000);
      } else if (added) status(addedSaid + (up ? " · " + t("{n} skills up to date", { n: up }) : ""), "ok");
      else report(res, t("{n} skills up to date", { n: up }));
      render();
    } catch (e) {
      status(e.message, "err", 6000);
    }
  }

  // The new skills found in the agents taken over at once (newFoundPart):
  // one that couldn't be is said, and the others are taken over all the
  // same.
  async function takeOverFound(names, agents) {
    try {
      const v = await api("library/skills/take-over", { names });
      take(v);
      const res = v.result || {}, no = res.unimported || [];
      const n = names.length - no.length;
      if (no.length) {
        const p = no[0];
        status(t("{name} wasn't brought in: {error}", { name: p.what.replace(/^skill:/, ""), error: p.error }) + (no.length > 1 ? " " + t("(and {n} more)", { n: no.length - 1 }) : ""), "warn", 8000);
      } else report(res, agents.length
        ? (n === 1 ? t("{name} is in the library now, for {agents}", { name: names[0], agents: agents.join(", ") }) : t("{n} skills are in the library now, for {agents}", { n, agents: agents.join(", ") }))
        : (n === 1 ? t("{name} is in the library now", { name: names[0] }) : t("{n} skills are in the library now", { n })));
      render();
    } catch (e) {
      status(e.message, "err", 6000);
    }
  }

  // Every skill on, or off, for every agent shown that can take skills, in
  // one write rather than a row's All for each (#443); an agent not shown
  // keeps what it has. Off asks first, in the page.
  // How the agents are given their skills (#896): links to the library's
  // folder, which an update reaches at once, or folders of their own, made
  // again when the library's skill changes. By agent gives one agent its
  // own way; Claude Desktop and an agent in WSL only ever take copies.
  // What is set once and seldom changed, folded under Advanced right below
  // the list, as the MCP tab's is (jtbbtnt54249 on X: "太多管理按钮了我都看
  // 不懂"): how the agents get their skills, where they are put, and
  // whether they update by themselves. Open while one isn't its default;
  // once shown, as the user left it, so switching one back doesn't fold it
  // away from under the pointer.
  // With no agent here (magpie in Docker, a server; new_niu_ma on X) only
  // updating by themselves is left: the skills it fetches again are the
  // ones the magpies that use this one take. How, where and an agent's own
  // by the same name are about agents on this computer.
  function skillMorePart() {
    const agents = skillAgents().length > 0;
    const changed = !!(lib.autoUpdateSkills || agents && (lib.copySkills || lib.sharedSkills || lib.skillOwnWay && lib.skillOwnWay !== "ask" || skillAgents().some((a) => a.howOwn) || lib.foundSkip?.length));
    const [more] = advFold({ cls: "lib-skillmore", open: skillMore ?? changed, keep: (o) => { skillMore = o; }, inner: false });
    if (agents) more.append(skillHowBar(), skillWhereBar(), ownWayBar(), foundSkipBar());
    more.append(...skillAutoPart());
    return more;
  }

  function skillHowBar() {
    const bar = el("div", "lib-skillhow");
    bar.id = "lib-skillhow";
    const how = lib.copySkills ? "copy" : "link";
    bar.append(el("span", "label", t("Give skills as")), segs([["link", t("Links")], ["copy", t("Copies")]], how, (h) => {
      if (h !== how) change("skills/how", { agent: "", how: h }, h === "copy" ? t("The agents get copies of their skills now") : t("The agents get links to their skills now"));
    }));
    const own = skillAgents().filter((a) => a.howOwn).length;
    const by = button(own ? t("By agent ({n})", { n: own }) : t("By agent"), "action lib-updall lib-howagent", () => openSkillHow());
    by.title = t("Give an agent its skills its own way");
    bar.append(by, el("span", "note", how === "copy"
      ? t("Each agent gets a folder of its own, made again when the library's skill changes. An edit made in a copy goes into the library and to the other agents.")
      : t("Links follow the library's skill: an update reaches the agents at once.")));
    return bar;
  }

  // Where the skills go (usrname1833): to the agents each is ticked for,
  // in their own folders, or also into ~/.agents/skills, which many agents
  // and tools read, so each of them has every skill. The files stay in the
  // library's folder either way; ~/.agents/skills gets links to them.
  function skillWhereBar() {
    const bar = el("div", "lib-skillhow lib-skillwhere");
    bar.id = "lib-skillwhere";
    const where = lib.sharedSkills ? "shared" : "agents";
    bar.append(el("span", "label", t("Put skills in")), segs([["agents", t("Each agent's own folder")], ["shared", sharedDir(SHARED_DIR)]], where, (w) => {
      if (w !== where) change("skills/where", { how: w }, w === "shared" ? t("Every skill is in ~/.agents/skills now") : t("Skills go to the agents they're ticked for now"));
    }));
    bar.append(el("span", "note", where === "shared" && lib.skillRouter
      ? t("The skill router lists nothing while every skill is in ~/.agents/skills: choose each agent's own folder.")
      : where === "shared"
      ? t("Every skill on here is linked into ~/.agents/skills too: each agent that reads that folder has every skill, whatever is ticked. The files stay in the library.")
      : t("Each agent gets the skills ticked for it, in its own folder.")));
    return bar;
  }

  // Updates by themselves (0xYaCo on X): with the switch on, magpie checks
  // the skills from GitHub and git repositories as this page does and
  // fetches again each one changed there; one changed here keeps its
  // Update button (skill_autoupdate.go). The switch is under every list of
  // skills, off too (TrongChen, #8487): hidden while off, it couldn't be
  // found again once switched off.
  // the skills an update by themselves fetched again, "" for none
  function updatedSaid(res) {
    const up = res?.updated || [];
    return up.length === 1 ? t("{name} is updated", { name: up[0] }) : up.length ? t("updated: {names}", { names: up.join(", ") }) : "";
  }

  // How an agent's own skill by a library skill's name is settled, kept
  // (#9872, IceCodeNew; skill_ownway.go): the agent's own kept, the
  // library's in its place (the agent's with the backups), or asked each
  // time, as it was before a way was chosen
  const ownWays = () => [["keep", t("Keep the agent's own")], ["library", t("Use the library's")], ["ask", t("Ask each time")]];
  // the agents' own skills that the library's is ticked for: what an
  // update meets
  const ownInWay = () => (lib.sameNameSkills || []).filter((f) => !f.same && f.given?.length);
  function waySaid(way) {
    return way === "keep" ? t("Agents keep their own skills by the library's names")
      : way === "library" ? t("Agents get the library's skills in place of their own; theirs are kept with the backups")
      : t("The Library asks about each agent's own skill by a library skill's name");
  }
  function ownWayBar() {
    const bar = el("div", "lib-skillhow lib-ownway");
    const way = lib.skillOwnWay || "ask";
    const ways = ownWays();
    const b = menuButton(ways.find(([v]) => v === way)[1], "lib-ownwaypick", () => openProtoMenu(b,
      ways.map(([v, name]) => ({ v, name, literalName: true, note: "" })), way, (v) => {
        if (v === way) return;
        // the library's put over agents' own asks first, saying whose
        if (v === "library" && ownInWay().length) askOwnWay(null, "library");
        else change("skills/own-way", { how: v }, waySaid(v));
      }, "When an agent has its own by the same name"));
    bar.append(el("span", "label", t("When an agent has its own by the same name")), b);
    return bar;
  }
  // The agents whose own skills are looked for, to list under In your
  // agents and offer to take over: every one, until the user leaves one
  // out (windy on Discord: Hermes has many skills of its own, for itself
  // only). One left out is looked through for none; what it has stays
  // where it is (Library.FoundSkip). A twin reads the same folder, so it
  // goes with its agent; one left out that isn't shown any more stays
  // left out. Only this computer's: another's are looked through there.
  function foundSkipAgents() {
    const all = twinned(shownAgents().filter((a) => a.skills), "sameSkills"), seen = new Set(), out = [];
    for (const a of all) {
      if (seen.has(a.id)) continue;
      const ids = [a.id, ...(a.twins || []).filter((id) => all.some((x) => x.id === id))];
      for (const id of ids) seen.add(id);
      out.push({ v: a.id, ids, name: ids.map(nameOf).reduce((m, x) => (x.length < m.length ? x : m)) });
    }
    return out;
  }
  function foundSkipBar() {
    const bar = el("div", "lib-skillhow lib-foundskip");
    const skip = lib.foundSkip || [], groups = foundSkipAgents();
    const out = groups.filter((g) => g.ids.some((id) => skip.includes(id)));
    const b = menuButton(out.length ? t("All but {agents}", { agents: out.map((g) => g.name).join(", ") }) : t("All agents"), "lib-foundskippick", () => openProtoMenu(b,
      groups.map((g) => ({ v: g.v, name: g.name, literalName: true, note: "" })), groups.filter((g) => !out.includes(g)).map((g) => g.v), (on) => {
        const left = groups.filter((g) => !on.includes(g.v));
        const ids = [...skip.filter((id) => !groups.some((g) => g.ids.includes(id))), ...left.flatMap((g) => g.ids)];
        change("skills/found-skip", { agents: ids }, left.length
          ? t("Skills aren't looked for in {agents} now", { agents: left.map((g) => g.name).join(", ") })
          : t("Skills are looked for in every agent now"));
      }, "Look for skills in", "", "left", false, groups.length > 9 ? "Find an agent" : ""));
    bar.append(el("span", "label", t("Look for skills in")), b);
    return bar;
  }
  // when a copy last changed, as the reader's language writes it
  function changedOn(s) {
    const d = new Date(s || "");
    return isNaN(d) ? "" : d.toLocaleString(intlLang(), { dateStyle: "medium", timeStyle: "short" });
  }
  // a copy's place, and when it last changed
  function copySrc(p, at, link, who) {
    const src = el("div", "lib-src");
    if (who) src.append(el("span", "lib-copywho", who));
    if (link) src.append(el("span", "", t("linked from")));
    src.append(pathLink(link || p));
    const when = changedOn(at);
    if (when) src.append(el("span", "lib-when", when));
    return src;
  }
  // Each skill in an agent's way, the library's and the agent's with their
  // places and times, and the three ways: the one picked is kept for every
  // one from now on, then(), if any, runs. only, a way picked from the
  // menu, is the one offered beside Cancel.
  function askOwnWay(then, only) {
    const list = ownInWay();
    const names = [...new Set(list.map((f) => f.name))];
    const agents = [...new Set(list.flatMap((f) => f.given))].map(nameOf).join(", ");
    const ed = el("div", "editor lib-editor lib-ownask lib-ownwayask");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.skills), el("b", "", names.length === 1 ? t("{agents} has its own {name}", { agents, name: names[0] }) : t("{n} skills of the library's are in your agents as their own", { n: names.length })));
    ed.append(head);
    const box = el("div", "lib-owncopies");
    for (const name of names) {
      const fs = list.filter((f) => f.name === name);
      const g = el("div", "lib-owncopy");
      g.append(el("b", "", name), copySrc(fs[0].libPath, fs[0].libChanged, "", t("Library")));
      for (const f of fs) g.append(copySrc(f.path, f.changed, f.link, f.given.map(nameOf).join(", ")));
      box.append(g);
    }
    ed.append(box);
    const says = {
      keep: t("Keep the agent's own: it stays as it is and isn't given the library's. It's listed under In your agents, marked when the library's is newer."),
      library: t("Use the library's: the agent's own is moved to magpie's backups, where you can get it back, and the library's goes in its place, at each update too."),
      ask: t("Ask each time: the Library asks about each one."),
    };
    for (const [v] of ownWays()) if (!only || v === only) ed.append(el("p", "lib-confirm", says[v]));
    const bar = el("div", "bar");
    const pick = (v) => async () => {
      if (!(await change("skills/own-way", { how: v }, then ? "" : waySaid(v)))) return;
      closeLibModal(true);
      if (then) await then();
    };
    bar.append(el("span", "grow"));
    let safe;
    if (only) {
      safe = button(t("Cancel"), "", () => closeLibModal(true));
      bar.append(safe, button(ownWays().find(([v]) => v === only)[1], "primary", pick(only)));
    } else {
      // the safe one first in reach: nothing the user made moves
      const [keep, use, ask] = ownWays().map(([v, name]) => button(name, v === "keep" ? "primary" : "", pick(v)));
      bar.append(ask, use, keep);
      safe = keep;
    }
    ed.append(bar);
    modal = { save: () => safe.click() };
    openLib(ed);
  }

  function skillAutoPart() {
    const list = el("div", "list lib-list lib-hublist lib-skillauto");
    const row = el("div", "row lib-row lib-hub");
    const who = el("div", "who");
    who.append(el("div", "name", t("Update by themselves")));
    who.append(el("div", "sub wraps", t("Fetch skills from GitHub and git again when they change there. One you changed here stays as it is.")));
    // switched on, it looks at once: what that updated is said first
    const auto = (on) => change("skills/auto-update", { on }, on ? (res) => [updatedSaid(res), t("Skills update by themselves now")].filter(Boolean).join(" · ") : t("Skills wait for you to update them now"));
    // the first time on, with agents' own skills in the library's way,
    // the user says how they're settled, then it's on (#9872)
    row.append(glyph(GLYPH.down), who, toggle(!!lib.autoUpdateSkills, t("Update by themselves"), (on) =>
      on && !lib.skillOwnWay && skillAgents().length && ownInWay().length ? askOwnWay(() => auto(true)) : auto(on)));
    list.append(row);
    return [list];
  }

  // The skill router: each agent is given one skill, magpie-skills or the
  // name the user gave it under Advanced (qingnianxiaozhe on X), whose
  // SKILL.md lists the skills ticked for it, in place of a link of each;
  // the agent reads one's SKILL.md when a task fits it (skill_router.go).
  // A skill kept direct, or one only for the user to type, keeps its link.
  // Skills that turned up in the agents since the user brought theirs in
  // (qingnianxiaozhe on X: installed with npx skills, a company CLI or an
  // agent's skill-creator): one line, over the install card, to take them
  // over in a click or leave them where they are (skill_takeover.go).
  // Taken over, each goes to the agents most skills are ticked for.
  function newFoundPart() {
    const names = lib.newFoundSkills || [];
    if (lib.partial || !names.length || !lib.skills.length || agentless()) return [];
    const list = el("div", "list lib-list lib-newfound");
    const row = el("div", "row lib-row lib-newfound-row");
    const who = el("div", "who");
    const n = names.length;
    who.append(el("div", "name", n === 1 ? t("New skill in your agents") : t("{n} new skills in your agents", { n })));
    const sub = el("div", "sub", names.join(", "));
    sub.title = names.join("\n");
    who.append(sub);
    const agents = (lib.takeOverAgents || []).map((id) => agentOf(id)?.name).filter(Boolean);
    const leave = button(t("Not now"), "lib-updall lib-leavefound", () => change("skills/leave-found", { names }, ""));
    leave.title = t("Leave them where they are; they stay under In your agents");
    const take = button(t("Take over"), "action lib-updall lib-takeover", async (e, b) => {
      b.classList.add("busy");
      b.textContent = t("Taking over…");
      await takeOverFound(names, agents);
      b.classList.remove("busy");
      b.textContent = t("Take over");
    });
    take.title = agents.length
      ? t("Move them into the library and give them to {agents}, as most of your skills are", { agents: agents.join(", ") })
      : t("Move them into the library, for the agents that have them");
    if (lib.skillRouter && lib.takeOverDirect) take.title += " " + t("They skip the skill router, as most of yours do.");
    row.append(glyph(GLYPH.skill), who, leave, take);
    list.append(row);
    return [list];
  }

  function skillRouterPart() {
    const name = lib.skillRouterName || "magpie-skills";
    const list = el("div", "list lib-list lib-hublist lib-skillrouter");
    const row = el("div", "row lib-row lib-hub");
    const who = el("div", "who");
    who.append(el("div", "name", t("Skill router")));
    who.append(el("div", "sub wraps", lib.skillRouter
      ? t("Each agent is given one skill, {name}, that lists its skills. It reads a skill when a task fits it, so its prompt carries one description instead of every skill's. Restart an agent for it to read the change.", { name })
      : t("Give each agent one skill, {name}, that lists its skills, in place of each one: its prompt carries one description instead of every skill's.", { name })));
    // it lists the library's skills only: with none, say what brings them
    if (!lib.skills.length) who.append(el("div", "sub wraps lib-skillrouter-empty", t("It lists the library's skills. Import the agents' own skills below for it to list them.")));
    // the Skills tab's star, not a skill's page: the row is the tab's
    // switch, not one more skill (the owner, 11-23)
    row.append(glyph(GLYPH.skills), who, toggle(!!lib.skillRouter, t("Skill router"), (on) =>
      change("skills/router", { on }, on
        ? t("The agents are given {name} in place of their skills — restart them to use it", { name })
        : t("The agents are given each skill again — restart them to use it"))));
    list.append(row);
    const out = [list];
    if (!lib.skillRouter) return out;
    const names = (why) => skillAgents().filter((a) => !a.gone && a.skillRouter === why).map((a) => a.name).join(", ");
    const why = [
      ["copies", "{agents} gets copies of its skills, so it keeps each skill of its own."],
      ["liveagent", "{agents} uses only the skills picked in its own list, so it keeps each skill of its own."],
      ["shared", "{agents} reads ~/.agents/skills, which other agents read too, so it keeps each skill of its own."],
      ["taken", "A skill in the library is called {name}, so {agents} keeps each skill of its own: give that skill or the router another name for the router to be used."],
      ["own", "{agents} has a skill called {name} of its own, which magpie leaves as it is, so it keeps each skill of its own: give the router another name under Advanced for it to be used."],
      ["none", "No skill of the library's is listed for {agents}: tick one for it, or list one kept out of the router."],
    ];
    for (const [k, text] of why) {
      const n = names(k);
      if (n) {
        const p = el("p", "lib-aside lib-hub-why", t(text, { agents: n, name }));
        p.dataset.why = k;
        out.push(p);
      }
    }
    // skills in an agent's own folder that the library doesn't have are not
    // listed, so each stays in its prompt
    const mine = skillAgents().filter((a) => !a.gone && (a.skillRouter === "on" || a.skillRouter === "none")
      && lib.foundSkills.some((f) => !f.manual && f.agents.includes(a.id))).map((a) => a.name).join(", ");
    if (mine) {
      const p = el("p", "lib-aside lib-hub-why", t("{agents} has skills of its own that aren't in the library, so the router doesn't list them: bring them in below.", { agents: mine }));
      p.dataset.why = "found";
      out.push(p);
    }
    // the router's description, in the agent's prompt, has room for so
    // many names; the rest are only in the list it opens (niuniu_8964 on X)
    const unnamed = new Map();
    for (const a of skillAgents()) {
      if (!a.gone && a.skillRouter === "on" && a.routerUnnamed > 0) unnamed.set(a.routerUnnamed, [...(unnamed.get(a.routerUnnamed) || []), a.name]);
    }
    for (const [n, who] of unnamed) {
      const agents = who.join(", ");
      const p = el("p", "lib-aside lib-hub-why", n === 1
        ? t("{agents} sees 1 of the router's skills only once it opens the router: its description has no room to name it.", { agents })
        : t("{agents} sees {n} of the router's skills only once it opens the router: its description has no room to name them.", { n, agents }));
      p.dataset.why = "unnamed";
      out.push(p);
    }
    // what few change, folded under Advanced below the card: the one
    // skill's name. Open while the user gave it one, or keeps it open.
    const [more, adv] = advFold({ cls: "lib-routermore", open: routerMore || !!lib.skillRouterNamed, keep: (o) => { routerMore = o; }, inner: "list lib-list" });
    const nr = el("div", "row lib-row lib-routername-row");
    const nw = el("div", "who");
    nw.append(el("div", "name", t("Name")));
    const field = input(lib.skillRouterNamed ? name : "", "magpie-skills");
    field.className = "lib-setname lib-routername";
    field.setAttribute("aria-label", t("Skill router name"));
    const was = field.value;
    field.onchange = () => {
      const v = field.value.trim();
      if (v === was) return;
      change("skills/router-name", { name: v }, t("The agents' router skill is called {name} now — restart them to use it", { name: v || "magpie-skills" }));
    };
    const keys = field.onkeydown;
    field.onkeydown = (e) => { keys(e); if (e.key === "Enter") field.blur(); };
    nr.append(nw, el("span", "grow"), field);
    adv.append(nr);
    out.push(more);
    return out;
  }

  // An agent's way in the sheet, with why it gets copies when it didn't
  // ask for them (copyWhy, 4kT1FohCTP97031 on X: Claude Desktop's
  // copies-only row said no more than that)
  const COPY_WHY = {
    desktop: "Only ever takes copies: Cowork skips a linked skill",
    liveagent: "Only ever takes copies: LiveAgent refuses a linked skill",
    wsl: "Only ever takes copies: its skills folder is on a Windows drive, where WSL can't link",
    junction: "Only ever takes copies: on Windows it skips a linked skill",
    links: "Only ever takes copies: it won't read a linked skill",
  };
  function howLine(a) {
    if (a.copyWhy === "shared") return t("Gets copies: it reads the same folder as {agents}, which gets copies", { agents: (a.copyWith || []).join(", ") });
    if (a.mustCopy) return t(COPY_WHY[a.copyWhy] || "Only ever takes copies");
    return a.how === "copy" ? t("Gets copies") : t("Gets links");
  }

  function openSkillHow() {
    const ed = el("div", "editor lib-editor lib-byagent-sheet lib-howsheet");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.skill), el("b", "", t("How each agent gets its skills")));
    ed.append(head);
    ed.append(el("p", "lib-confirm", lib.copySkills
      ? t("An agent can have its own way; the others get copies, as the library gives them.")
      : t("An agent can have its own way; the others get links, as the library gives them.")));
    const list = el("div", "list lib-list lib-byagent-list");
    let busy = false;
    const draw = () => list.replaceChildren(...lib.agents.filter((a) => a.skills && !a.gone && !a.elsewhere).map((a) => {
      const row = el("div", "row lib-row lib-byagent-row lib-how-row");
      row.dataset.agent = a.id;
      const who = el("div", "who");
      who.append(el("div", "name", a.name), el("div", "sub", howLine(a)));
      row.append(agentIcon(a.icon), who);
      if (!a.mustCopy) {
        row.append(segs([["", t("Library's way")], ["link", t("Links")], ["copy", t("Copies")]], a.howOwn ? a.how : "", async (h) => {
          if (busy) return;
          busy = true;
          try {
            const v = await api("library/skills/how", { agent: a.id, how: h });
            take(v);
            const now = agentOf(a.id);
            report(v.result, now?.how === "copy" ? t("{agent} gets copies of its skills now", { agent: a.name }) : t("{agent} gets links to its skills now", { agent: a.name }));
            render();
          } catch (e) {
            status(e.message, "err", 6000);
          }
          busy = false;
          if (list.isConnected) { draw(); markModalSaved(); }
        }));
      }
      return row;
    }));
    draw();
    ed.append(list);
    const bar = el("div", "bar");
    const done = button(t("Done"), "primary", closeLibModal);
    bar.append(el("span", "grow"), done);
    ed.append(bar);
    modal = { save: () => done.click() };
    openLib(ed);
  }

  // Every skill, or every server (#1027), on or off for every agent shown
  // at once; an agent not shown keeps what it has, and a server goes only
  // to the agents that can reach it, as its All chip gives it.
  function everyButtons(kind, all) {
    const ids = all.map((a) => a.id), n = all.length, skills = kind === "skills";
    const items = skills ? lib.skills : lib.servers;
    const can = (x, a) => skills || reaches(x)(a);
    const on = button(t("Turn all on"), "action lib-updall lib-everyon", () => everyOf(kind, ids, true));
    on.title = skills ? t("Give every skill to all {n} agents that can take skills", { n }) : t("Give every server to all {n} agents, each the ones it can reach", { n });
    on.disabled = items.every((x) => all.every((a) => !can(x, a) || x.agents?.includes(a.id)));
    const off = button(t("Turn all off"), "action lib-updall lib-everyoff", () => confirmEveryOff(kind, ids));
    off.title = skills ? t("Take every skill from all {n} agents", { n }) : t("Take every server from all {n} agents", { n });
    off.disabled = !items.some((x) => ids.some((id) => x.agents?.includes(id)));
    return [on, off];
  }

  function confirmEveryOff(kind, ids) {
    const skills = kind === "skills", n = (skills ? lib.skills : lib.servers).length, agents = ids.map(nameOf).join(", ");
    const ed = el("div", "editor lib-editor");
    const head = el("div", "ehead");
    head.append(glyph(skills ? GLYPH.skill : GLYPH.cmd), el("b", "", skills ? t("Turn off all {n} skills?", { n }) : t("Turn off all {n} servers?", { n })));
    ed.append(head);
    ed.append(el("p", "lib-confirm", skills
      ? t("Every skill is taken out of {agents}. They stay in the library, to turn on again.", { agents })
      : t("Every server is taken out of {agents}. They stay in the library, to turn on again.", { agents })));
    const bar = el("div", "bar");
    const go = button(t("Turn all off"), "primary danger-fill", async () => { go.disabled = true; if (await everyOf(kind, ids, false)) closeLibModal(true); else go.disabled = false; });
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click() };
    openLib(ed);
  }

  async function everyOf(kind, ids, on) {
    try {
      const v = await api("library/" + kind + "/agents-all", { agents: ids, on });
      take(v);
      const m = ids.length;
      if (kind === "skills") {
        const n = lib.skills.length;
        report(v.result, on ? t("{n} skills are on for all {m} agents", { n, m }) : t("{n} skills are off for all {m} agents", { n, m }));
      } else {
        const n = lib.servers.length;
        report(v.result, on ? t("{n} servers are on for all {m} agents", { n, m }) : t("{n} servers are off for all {m} agents", { n, m }));
      }
      render();
      return true;
    } catch (e) {
      status(e.message, "err", 6000);
      return false;
    }
  }

  // One agent's skills, servers or subagents on or off at once (#475;
  // subagents, chenxiang on Discord), rather than a chip on every row: the
  // agents that can take them, each with how many it has, a button that
  // gives it every one it can take and one that takes every one from it. Every other agent keeps what it has. An agent hidden
  // on the Agents page (#71) has no chips, so it's listed here while it has
  // any, to take them out of it; it isn't given more.
  function byAgentButton(kind) {
    const b = button(t("By agent"), "action lib-updall lib-byagent", () => openByAgent(kind));
    b.title = kind === "skills" ? t("Turn every skill on or off for one agent") : t("Turn every server on or off for one agent");
    return b;
  }

  // Skills by project (Kxsg79bEYFP4 on X), beside By agent: each project
  // with the skills it has of its own and its card's Skills menu, which
  // puts several in at once. The project's card under the list has each
  // one's agents.
  function byProjectButton() {
    const b = button(t("By project"), "action lib-updall lib-byproject", () => openByProject());
    b.title = t("Pick the skills each project gets");
    return b;
  }

  function openByProject() {
    const ed = el("div", "editor lib-editor lib-byagent-sheet lib-byproject-sheet");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.folder), el("b", "", t("Skills by project")));
    ed.append(head);
    const list = el("div", "list lib-list lib-byagent-list");
    const line = (p) => {
      const row = el("div", "row lib-row lib-byagent-row lib-byproject-row");
      row.dataset.dir = p.dir;
      const who = el("div", "who");
      const name = el("div", "name", p.name);
      if (p.missing) name.append(tag(t("Folder is gone"), "warn"));
      const names = Object.keys(p.skills || {}).sort();
      const sub = el("div", "sub", names.length ? names.join(", ") : t("No skills yet"));
      sub.title = names.length ? names.join(", ") : tilde(p.dir);
      who.append(name, sub);
      row.append(glyph(GLYPH.folder), who, projectSkillsPick(p, projectAgents(), draw));
      return row;
    };
    function draw() { if (ed.isConnected || !list.childElementCount) list.replaceChildren(...(lib.projects || []).map(line)); }
    draw();
    ed.append(list);
    const bar = el("div", "bar");
    const done = button(t("Done"), "primary", closeLibModal);
    bar.append(el("span", "grow"), done);
    ed.append(bar);
    modal = { save: () => done.click() };
    openLib(ed);
  }

  // kept: agents listed when the sheet opened, which stay listed in it once
  // a hidden one has nothing left
  function byAgentRows(kind, kept) {
    const subs = kind === "subagents";
    const items = kind === "skills" ? lib.skills : lib.servers;
    const can = kind === "skills" ? () => true : ((s, a) => reaches(s)(a));
    const takes = (a) => kind === "skills" ? a.skills : a.mcp;
    // in gateway mode this computer's agents aren't shown (shownAgents),
    // here neither
    return lib.agents.filter((a) => takes(a)).map((a) => {
      const has = items.filter((x) => x.agents?.includes(a.id)).length;
      const missing = items.filter((x) => can(x, a) && !x.agents?.includes(a.id)).length;
      return { a, has, missing, gone: !!a.gone };
    }).filter((r) => !r.hidden && !r.gone || r.has || kept?.has(r.a.id));
  }

  function openByAgent(kind) {
    const skills = kind === "skills", subs = kind === "subagents", items = () => skills ? lib.skills : lib.servers;
    const ed = el("div", "editor lib-editor lib-byagent-sheet");
    const head = el("div", "ehead");
    head.append(glyph(skills ? GLYPH.skill : GLYPH.cmd), el("b", "", skills ? t("Skills by agent") : t("MCP servers by agent")));
    ed.append(head);
    ed.append(el("p", "lib-confirm", skills
      ? t("Every skill on or off for one agent; the others keep theirs. Turned off, they stay in the library.")
      : t("Every server on or off for one agent; the others keep theirs. Turned off, they stay in the library.")));
    const list = el("div", "list lib-list lib-byagent-list");
    let busy = false;
    const listed = new Set(byAgentRows(kind).map((r) => r.a.id));
    // the agents not chosen on the Agents page that have none: one row
    const draw = () => {
      list.replaceChildren(...byAgentRows(kind, listed).map(({ a, has, missing, gone }) => agentLine(a, has, missing, gone)));
    };
    const agentLine = (a, has, missing, gone) => {
      const row = el("div", "row lib-row lib-byagent-row");
      row.dataset.agent = a.id;
      const who = el("div", "who");
      const name = el("div", "name", a.name);
      // one gone from this computer is listed while it has some, for them
      // to be taken out, as one hidden is
      const hidden = gone;
      if (gone) name.append(tag(t("Not installed here"), "", t("Not installed here: it isn't given anything new, and what it has can be taken out here")));
      who.append(name, el("div", "sub", skills ? t("{n} of {m} skills", { n: has, m: items().length }) : t("{n} of {m} servers", { n: has, m: items().length })));
      const on = button(t("Turn all on"), "action lib-updall lib-agenton", (e, b) => everyFor(a, true, b));
      on.disabled = busy || hidden || !missing;
      const off = button(t("Turn all off"), "action lib-updall lib-agentoff", (e, b) => everyFor(a, false, b));
      off.disabled = busy || !has;
      on.title = skills ? t("Give {agent} every skill", { agent: a.name }) : t("Give {agent} every server it can reach", { agent: a.name });
      off.title = skills ? t("Take every skill from {agent}", { agent: a.name }) : t("Take every server from {agent}", { agent: a.name });
      row.append(agentIcon(a.icon), who, on, off);
      // one on another computer (remote_agents.go) is listed until it
      // hasn't connected for a month; Remove takes it off now, its
      // servers with it (五斤二十一 on Discord: a client that tried every
      // agent's address left a chip of each)
      if (a.remote && kind === "servers") {
        const rm = button(t("Remove"), "action danger lib-updall lib-remoteoff", (e, b) => forgetRemote(a, b));
        rm.disabled = busy;
        rm.title = t("Take {agent} off the list until it connects again", { agent: a.name });
        row.append(rm);
      }
      return row;
    };
    async function forgetRemote(a, b) {
      busy = true;
      for (const x of list.querySelectorAll("button")) x.disabled = true;
      b.classList.add("busy");
      try {
        take(await api("library/servers/forget-remote", { agent: a.id }));
        status(t("{name} removed", { name: a.name }), "ok");
        render();
      } catch (e) {
        status(e.message, "err", 6000);
      }
      busy = false;
      if (list.isConnected) draw();
    }
    // what each button wrote is what the list then shows; the page under
    // it is drawn again too, its chips with it
    async function everyFor(a, on, b) {
      busy = true;
      for (const x of list.querySelectorAll("button")) x.disabled = true;
      b.classList.add("busy");
      try {
        const v = await api("library/" + kind + "/agents-all", { agents: [a.id], on });
        take(v);
        const n = items().filter((x) => x.agents?.includes(a.id)).length;
        report(v.result, skills
          ? (on ? t(n === 1 ? "1 skill is on for {agent}" : "{n} skills are on for {agent}", { n, agent: a.name }) : t("Every skill is off for {agent}", { agent: a.name }))
          : (on ? t(n === 1 ? "1 server is on for {agent}" : "{n} servers are on for {agent}", { n, agent: a.name }) : t("Every server is off for {agent}", { agent: a.name })));
        render();
      } catch (e) {
        status(e.message, "err", 6000);
      }
      busy = false;
      if (list.isConnected) draw();
    }
    draw();
    ed.append(list);
    const bar = el("div", "bar");
    const done = button(t("Done"), "primary", closeLibModal);
    bar.append(el("span", "grow"), done);
    ed.append(bar);
    modal = { save: () => done.click() };
    openLib(ed);
  }

  // Every skill out of the library at once (#449), each as a row's Remove
  // takes it: out of every agent and project, its folder moved to magpie's
  // backups, or for one linked from a folder of the user's only the link
  // taken away. Every server likewise (#1027): out of every agent and
  // project magpie gave it to, its sign-in forgotten; the agents' servers
  // of their own stay. It asks first, in the page, saying who loses what.
  function removeEveryButton(kind) {
    const skills = kind === "skills", hooks = kind === "hooks", subs = kind === "subagents";
    const b = button(t("Remove all"), "action danger lib-updall lib-everyrm", () => skills ? confirmRemoveEverySkill() : (confirmRemoveEveryServer()));
    b.title = skills ? t("Take all {n} skills out of the library", { n: lib.skills.length })
      : (t("Take all {n} servers out of the library", { n: lib.servers.length }));
    return b;
  }

  // What a sheet removing skills says, and below it a box keeping their
  // folders in magpie's backups: ticked, as every removal did before;
  // unticked, the folders are deleted (Eternalfate__ on X: a skill removed
  // is to be gone, not kept somewhere on disk). say(keep) gives the lines,
  // as many either way, said again as the box changes. The reader's last
  // choice is the next sheet's. With nothing of magpie's to keep (a skill
  // linked from a folder of the reader's, only unlinked) there's no box.
  // Answers whether to keep, for the sheet's Remove to ask.
  function keepLines(ed, say, box) {
    let keep = true;
    try { keep = localStorage.getItem("magpie.libSkillBackup") !== "off"; } catch {}
    if (!box) keep = true;
    const ps = say(keep).filter(Boolean).map((l) => ed.appendChild(el("p", "lib-confirm", l)));
    if (!box) return () => true;
    const lab = el("label", "tick lib-keepbox");
    const c = el("input");
    c.type = "checkbox";
    c.checked = keep;
    c.onchange = () => {
      keep = c.checked;
      try { localStorage.setItem("magpie.libSkillBackup", keep ? "on" : "off"); } catch {}
      say(keep).filter(Boolean).forEach((l, i) => { if (ps[i]) ps[i].textContent = l; });
    };
    lab.append(c, el("span", "", t("Keep a copy in magpie's backups")));
    ed.append(lab);
    return () => keep;
  }

  // the sheet asking first: its head and what it says, then Remove all n,
  // or Remove n when they are the ones picked (some); skills' sheets give
  // say and box, for keepLines
  function confirmRemoveEvery(kind, names, title, lines, some, say, box) {
    const ed = el("div", "editor lib-editor");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.trash), el("b", "", title));
    ed.append(head);
    for (const l of lines) if (l) ed.append(el("p", "lib-confirm", l));
    const keep = say ? keepLines(ed, say, box) : () => true;
    const bar = el("div", "bar");
    const label = !some ? t("Remove all {n}", { n: names.length }) : names.length === 1 ? t("Remove") : t("Remove {n}", { n: names.length });
    const go = button(label, "primary danger-fill", async () => { go.disabled = true; if (await removeEvery(kind, names, some, !keep())) closeLibModal(true); else go.disabled = false; });
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click(), dirty: () => false }; // the keep box is a choice, not an edit to lose
    openLib(ed);
  }
  const takenFrom = (items) => {
    const agents = [...new Set(items.flatMap((s) => s.agents || []))];
    return agents.length
      ? t("They are taken out of the library and out of {agents}.", { agents: agents.map(nameOf).join(", ") })
      : t("They are taken out of the library; no agent has any of them.");
  };

  // a group's or a part's trash: its skills (those the filter shows) go as
  // Select's Remove… takes them, the sheet naming the group and how many
  function removeGroupButton(skills, group) {
    const rm = button("", "lib-icon danger lib-grouprm", () => confirmRemoveEverySkill(skills.map((s) => skillNamed(s.name) || s), group));
    rm.append(svg(GLYPH.trash, 13, 1.4));
    rm.title = t("Remove the skills in {group}", { group });
    return rm;
  }

  // every skill, or those picked (#1852), or a group's (group names it)
  function confirmRemoveEverySkill(some, group) {
    const skills = (some || lib.skills).slice(), names = skills.map((s) => s.name), n = names.length;
    // brought in from the agents: they go back to them (putBack), nothing
    // of theirs kept or deleted, so they count for neither, nor the tick
    const back = skills.filter((s) => s.back?.length).length;
    const linked = skills.filter((s) => s.kind === "folder" && !s.back?.length).length, kept = n - linked - back;
    const projects = (lib.projects || []).filter((p) => names.some((x) => p.skills?.[x]?.length)).length;
    const where = (keep) => {
      const w = [];
      if (back) w.push(t("{n} go back to the agents they were brought in from, as they were.", { n: back }));
      if (kept) w.push(keep ? t("{n} folders are moved to magpie's backups (Backups, at the top of the Library), not deleted.", { n: kept })
        : t("{n} folders are deleted, with no copy kept.", { n: kept }));
      if (linked) w.push(t("{n} linked from folders of your own are only unlinked: those folders stay where they are.", { n: linked }));
      return [w.join(" ")];
    };
    const title = !some ? t("Remove all {n} skills?", { n })
      : group ? (n === 1 ? t("Remove the 1 skill in {group}?", { group }) : t("Remove the {n} skills in {group}?", { n, group }))
      : n === 1 ? t("Remove {name}?", { name: names[0] }) : t("Remove {n} skills?", { n });
    confirmRemoveEvery("skills", names, title, [
      takenFrom(skills),
      projects && t("The skills magpie placed in {n} projects are taken away too.", { n: projects }),
    ], !!some, where, kept > 0);
  }

  function confirmRemoveEveryServer(some) {
    const servers = (some || lib.servers).slice(), names = servers.map((s) => s.name), n = names.length;
    const projects = (lib.projects || []).filter((p) => names.some((x) => p.servers?.[x]?.length)).length;
    const signed = servers.filter((s) => s.signIn?.signedIn).length;
    confirmRemoveEvery("servers", names, !some ? t("Remove all {n} servers?", { n }) : n === 1 ? t("Remove {name}?", { name: names[0] }) : t("Remove {n} servers?", { n }), [
      takenFrom(servers),
      projects && t("The servers magpie placed in {n} projects are taken away too.", { n: projects }),
      signed && t("magpie's sign-in to {n} of them is forgotten too.", { n: signed }),
      t("Servers your agents have that aren't in the library stay as they are."),
    ], !!some);
  }

  // Those picked (some, #1852): the ones taken out leave the list and the
  // picks; one that couldn't be stays picked and says why on its row, and
  // only those gone are counted as removed. Nothing removed at all (the
  // change refused) leaves every one picked, the sheet open with why.
  async function removeEvery(kind, names, some, noBackup) {
    const what = (p) => p.what.replace(/^(skill|mcp|hook|subagent):/, "");
    try {
      const v = await api("library/" + kind + "/remove-all", noBackup ? { names, noBackup } : { names });
      take(v);
      const res = v.result || {}, no = res.unremoved || [];
      if (some) {
        pickErrs.clear();
        for (const p of no) pickErrs.set(what(p), p.error);
        const gone = names.filter((x) => !pickErrs.has(x));
        for (const x of gone) picked.delete(x);
        const done = gone.length === 1 ? t("{name} removed", { name: gone[0] })
          : kind === "skills" ? t("{n} skills removed", { n: gone.length }) : (t("{n} servers removed", { n: gone.length }));
        if (no.length) status((gone.length ? done + " · " : "") + t("{name} wasn't removed: {error}", { name: what(no[0]), error: no[0].error }) + (no.length > 1 ? " " + t("(and {n} more)", { n: no.length - 1 }) : ""), "warn", 10000);
        else report(res, done);
        render();
        return true;
      }
      if (no.length) {
        const p = no[0];
        status(t("{name} wasn't removed: {error}", { name: what(p), error: p.error }) + (no.length > 1 ? " " + t("(and {n} more)", { n: no.length - 1 }) : ""), "warn", 8000);
      } else report(res, kind === "skills" ? t("{n} skills removed", { n: names.length }) : (t("{n} servers removed", { n: names.length })));
      render();
      return true;
    } catch (e) {
      status(e.message, "err", 6000);
      // none went: every one stays picked, and one alone says why on its
      // row too (the change names only the first reason of several)
      if (some) {
        pickErrs.clear();
        if (names.length === 1) pickErrs.set(names[0], e.message);
        render();
      }
      return false;
    }
  }

  // Which skills GitHub changed since they were installed: each row says,
  // and the heading offers to update just those.
  // quiet is the page's own check as it opens the skills: it says only
  // what there is to update or add, and nothing when there is nothing.
  async function checkSkills(quiet) {
    if (checking) return;
    checking = true;
    render();
    try {
      take(await api("library/skills/check", {}));
      // with Update by themselves on, the check updated what it found
      const updated = updatedSaid(lib.result);
      const got = lib.skills.filter((s) => s.check);
      const n = got.filter((s) => s.check.status === "update" && !isGone(s)).length;
      const unknown = got.filter((s) => s.check.status === "unknown");
      const gone = lib.skills.filter(isGone).map((s) => s.name);
      let msg = n ? (n === 1 ? t("1 skill has an update") : t("{n} skills have updates", { n })) : gone.length ? "" : t("Every skill is up to date");
      if (updated) msg = updated + (msg ? " · " + msg : "");
      if (gone.length) msg += (msg ? " · " : "") + goneSaid(gone);
      const more = lib.newSkills?.length || 0;
      if (more) msg += " · " + (more === 1 ? t("1 more skill in their repositories") : t("{n} more skills in their repositories", { n: more }));
      if (quiet) {
        const said = [];
        if (updated) said.push(updated);
        if (n) said.push(n === 1 ? t("1 skill has an update") : t("{n} skills have updates", { n }));
        if (gone.length) said.push(goneSaid(gone));
        if (more) said.push(more === 1 ? t("1 more skill in their repositories") : t("{n} more skills in their repositories", { n: more }));
        if (said.length) status(said.join(" · "), "ok");
      } else if (unknown.length) {
        msg += " · " + t("{n} couldn't be checked: {error}", { n: unknown.length, error: checkError(unknown[0].check) });
        status(msg, "warn", 8000);
      } else status(msg, gone.length ? "warn" : "ok", gone.length ? 10000 : undefined);
    } catch (e) {
      if (!quiet) status(e.message, "err", 6000);
    }
    checking = false;
    // drawn after the await, a page that can't be drawn says why, as one
    // loaded does, not left blank without a word (#1217)
    try { render(); } catch (e) { status(e.message, "err"); }
  }

  // Group again: each repository the library has skills from is fetched,
  // and the skills it has that weren't grouped with it join it
  async function regroupSkills() {
    if (regrouping) return;
    regrouping = true;
    render();
    try {
      const v = await api("library/skills/regroup", {});
      const n = v.regrouped || 0;
      take(v);
      status(n ? (n === 1 ? t("1 more skill grouped with its repository") : t("{n} more skills grouped with their repositories", { n }))
        : t("No more skills to group with their repositories"), "ok");
    } catch (e) {
      status(e.message, "err", 6000);
    }
    regrouping = false;
    try { render(); } catch (e) { status(e.message, "err"); }
  }

  // why a skill couldn't be checked: GitHub's rate limit used up said in
  // the page's words, with when it lifts and how a token raises it
  function checkError(c) {
    const l = c.limited;
    if (!l) return t(c.error);
    const d = l.until ? new Date(l.until) : null;
    const time = d && !isNaN(d) ? d.toLocaleTimeString(intlLang(), { hour: "2-digit", minute: "2-digit" }) : "";
    if (l.token) return time ? t("GitHub's rate limit for your GitHub token is used up until {time}", { time })
      : t("GitHub's rate limit for your GitHub token is used up for now");
    return time ? t("GitHub allows 60 requests an hour without a token, used up until {time}. Add a GitHub token in Settings › Network and sharing to raise it to 5,000.", { time })
      : t("GitHub allows 60 requests an hour without a token, used up for now. Add a GitHub token in Settings › Network and sharing to raise it to 5,000.");
  }

  // what a check found of a skill, for a tooltip: the last commit to it
  function checkLine(c) {
    const when = c.date ? new Date(c.date).toLocaleDateString(intlLang()) : "";
    return [c.message, [when, c.commit?.slice(0, 7)].filter(Boolean).join(" · ")].filter(Boolean).join("\n");
  }

  // Claude Code's skills are OpenCode's and Crush's too: a chip for one of
  // those says so while it has none of its own.
  // the agents that have a skill kept in ~/.agents/skills whatever is
  // ticked: they read that folder themselves (#595)
  function alwaysFor(s) {
    return (a) => s.always?.includes(a.id) ? t("{agent} reads ~/.agents/skills itself, where this skill is kept — it has it whatever is ticked here", { agent: a.name }) : "";
  }

  function viaFor(s) {
    return (a) => {
      const also = lib.agents.find((x) => x.id === a.id)?.skillsAlso || [];
      const other = also.find((id) => s.agents.includes(id));
      return other ? nameOf(other) : "";
    };
  }

  // A skill of the user's own: a name and a description make its SKILL.md
  // in the library's folder (josephBenchap on X); it opens in the reader,
  // whose path opens it in their editor.
  function newSkill() {
    const all = skillAgents();
    const d = { name: "", description: "", agents: (all).map((a) => a.id) };
    const ed = el("div", "editor lib-editor lib-newskill");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.skill), el("b", "", t("New skill")));
    ed.append(head);
    const err = el("div", "editor-error");
    const name = field2("", t("e.g. my-skill"), (v) => { d.name = v.trim(); });
    name.classList.add("mono");
    ed.append(...field(t("Name"), name, t("Letters, digits, - and _ — what the agents call it")));
    const desc = el("textarea", "lib-text small lib-newskilldesc");
    desc.placeholder = t("e.g. Writes release notes. Use when asked for a changelog.");
    desc.spellcheck = false;
    desc.rows = 2;
    desc.maxLength = 1024;
    desc.oninput = () => { d.description = desc.value; };
    desc.onkeydown = (e) => { e.stopPropagation(); if (e.isComposing || e.keyCode === 229) return; if (e.key === "Escape") closeLibModal(); else if (e.key === "Enter") { e.preventDefault(); modal?.save?.(); } };
    ed.append(...field(t("Description"), desc, t("What it does and when to use it: the agent reads this to decide when to load it")));
    const agentsBox = el("div");
    ed.append(...field(t("Agents"), agentsBox));
    ed.append(err);
    const drawAgents = () => agentsBox.replaceChildren(agentChips(all, d.agents, sheetPick(agentsBox, "skills", (next) => { d.agents = next; drawAgents(); }), { names: true, all: true }));
    drawAgents();
    const bar = el("div", "bar");
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal));
    const save = async () => {
      err.textContent = "";
      try {
        take(await api("library/skills/create", { name: d.name, description: d.description, agents: d.agents }));
        report(lib.result, t("{name} is in the library now", { name: d.name }));
        render();
        const made = lib.skills.find((x) => x.name === d.name);
        if (made) viewSkill(made); else closeLibModal(true);
      } catch (e) { err.textContent = e.message; }
    };
    bar.append(button(t("Create"), "primary", save));
    ed.append(bar);
    const original = JSON.stringify(d);
    modal = { save, dirty: () => JSON.stringify(d) !== original };
    openLib(ed);
    requestAnimationFrame(() => name.focus());
  }

  function installCard() {
    const card = el("div", "list lib-card lib-install");
    const line = el("div", "lib-find");
    const inp = el("input");
    inp.type = "text";
    inp.dataset.lib = "source";
    inp.placeholder = t("owner/repo, a GitHub or GitLab link, any git repository's address, or a folder on this computer");
    inp.spellcheck = false;
    inp.autocomplete = "off";
    inp.value = probe?.source || "";
    const go = button(probing ? t("Looking…") : t("Find skills"), "action", () => find());
    go.disabled = probing;
    if (probing) go.classList.add("busy");
    inp.onkeydown = (e) => { e.stopPropagation(); if (e.key === "Enter") find(); else if (e.key === "Escape" && probe) { probe.dl?.stop(); probe = null; render(); } };
    const g = glyph(GLYPH.search, "lib-mini");
    const mk = button(t("New skill"), "", () => newSkill());
    mk.dataset.lib = "new-skill";
    line.append(g, inp, go, mk);
    card.append(line);
    async function find() {
      const src = inp.value.trim();
      if (!src || probing) return;
      // the download under the line, kept across the page's redraws; a
      // failed one says why there, with Try again (download)
      probe?.dl?.stop();
      const box = el("div", "lib-dlbox");
      probe = { source: src, box };
      const mine = () => probe?.box === box;
      probe.dl = download(box, (job) => api("library/skills/probe", { source: src, job }), (st) => {
        const was = probing;
        probing = st === "run";
        if (mine() && was !== probing) render();
      });
      const p = await probe.dl;
      if (!mine()) return; // Escape, or another find
      if (!p) { probe = { source: src }; render(); return; } // the address kept, to mend
      const fresh = p.candidates.filter((c) => !c.have);
      probe = { source: src, found: p, pick: new Set((fresh.length <= 3 ? fresh : []).map((c) => c.path)), agents: (skillAgents()).map((a) => a.id), filter: "" };
      if (!p.candidates.length) status(t("No SKILL.md found there"), "warn");
      render();
    }
    if (probe?.box && !probe.found) card.append(probe.box);
    if (probe?.found) card.append(probeResult(probe));
    return card;
  }

  function probeResult(p) {
    const box = el("div", "lib-probe");
    const c = p.found.candidates;
    // skills too big to install on their own, left out of the list (#2062)
    const left = (p.found.left || []).map((x) => el("div", "lib-none lib-left", t("{name} is too big to install: {size}, over the {limit} a skill may be", { name: x.path.split("/").pop() || p.found.source, size: Math.round(x.size / 1048576) + " MB", limit: "200 MB" })));
    if (!c.length) { box.append(...(left.length ? left : [el("div", "lib-none", t("No skills there — a skill is a folder with a SKILL.md in it."))])); return box; }
    const head = el("div", "lib-probehead");
    const src = p.found.kind === "github" ? "github.com/" + p.found.source.replace(/^https?:\/\/github\.com\//, "")
      : p.found.kind === "git" ? p.found.source.replace(/^https:\/\//, "") : tilde(p.found.source);
    head.append(el("span", "note", c.length === 1 ? t("1 skill in {src}", { src }) : t("{n} skills in {src}", { n: c.length, src })));
    head.append(el("span", "grow"));
    const fresh = c.filter((x) => !x.have);
    if (fresh.length > 1) {
      const allOn = fresh.every((x) => p.pick.has(x.path));
      head.append(button(allOn ? t("Select none") : t("Select all"), "", () => { for (const x of fresh) allOn ? p.pick.delete(x.path) : p.pick.add(x.path); render(); }));
    }
    const scanHint = el("div", "lib-scanpickhint-wrap");
    scanHint.hidden = true;
    box.append(head, ...left, scanHint);
    if (c.length > 8) {
      const f = el("input", "lib-filter");
      f.type = "text";
      f.dataset.lib = "filter";
      f.placeholder = t("Filter…");
      f.value = p.filter;
      f.oninput = () => { p.filter = f.value; drawList(); };
      f.onkeydown = (e) => e.stopPropagation();
      box.append(f);
    }
    const list = el("div", "lib-picks");
    let scanGen = 0;
    const drawList = () => {
      list.replaceChildren();
      const q = p.filter.toLowerCase();
      const scans = [];
      for (const x of c) {
        if (q && !((x.displayName || x.name) + " " + x.description).toLowerCase().includes(q)) continue;
        const r = el("label", "lib-pick" + (x.have ? " dim" : ""));
        const cb = el("input");
        cb.type = "checkbox";
        cb.checked = p.pick.has(x.path);
        cb.disabled = x.have;
        cb.onchange = () => { if (cb.checked) p.pick.add(x.path); else p.pick.delete(x.path); syncGo(); };
        const w = el("span", "who");
        const name = el("span", "name", x.displayName || x.name);
        if (skillProblem(x)) name.append(frontmatterTag(x));
        w.append(name, el("span", "sub", x.description || x.path || ""));
        r.append(cb, w);
        // another skill from elsewhere has its name (mora1n on Discord):
        // this one is in the library, or goes in beside it, by its own
        if (x.have && x.as) r.append(tag(t("In the library as {name}", { name: x.as }), "lib-as", t("In the library as {name}", { name: x.as })));
        else if (x.have) r.append(tag(t("in the library"), ""));
        // the library's by that name came from a folder (biubiu8802 on
        // X): this one takes its place, and it follows GitHub from then on
        else if (x.links) r.append(tag(t("links to GitHub"), "lib-as", t("The library's {name} came from a folder. This one takes its place and it updates from GitHub from then on; files of its own that differ are kept with the backups.", { name: x.name })));
        else if (x.as) r.append(tag(t("adds as {name}", { name: x.as }), "lib-as", t("The library has another skill called {name}, from elsewhere. This one goes in beside it as {as}.", { name: x.name, as: x.as })));
        list.append(r);
        if (x.scan && !x.have) { scans.push(x.scan); withCheck((k) => k.pickTag(x.scan, r)); }
      }
      const gen = ++scanGen;
      if (scans.length) withCheck((k) => { if (gen === scanGen) k.pickHint(scanHint, scans); });
      else { scanHint.replaceChildren(); scanHint.hidden = true; }
    };
    drawList();
    box.append(list);
    const foot = el("div", "lib-probefoot");
    const agentsBox = el("div");
    const drawAgents = () => agentsBox.replaceChildren(agentChips(installAgents(p), p.agents, sheetPick(agentsBox, "skills", (n) => { p.agents = n; drawAgents(); }), { names: false, all: true }));
    drawAgents();
    const where = installWhere(p, render);
    if (where) foot.append(where);
    foot.append(el("span", "note", t("for")), agentsBox, el("span", "grow"));
    foot.append(button(t("Cancel"), "", () => { probe = null; render(); }));
    const go = button("", "primary", async () => {
      go.disabled = true;
      go.textContent = t("Installing…");
      const n = p.pick.size;
      if (await change("skills/install", installBody(p, { source: p.source, paths: [...p.pick], agents: p.agents }), installedSay(p, n))) { probe = null; render(); }
      else { go.disabled = false; syncGo(); }
    });
    const syncGo = () => { const n = p.pick.size; go.textContent = n === 1 ? t("Install 1 skill") : t("Install {n} skills", { n }); go.disabled = !n; };
    syncGo();
    foot.append(go);
    box.append(foot);
    return box;
  }

  function skillRow(s, all) {
    const row = el("div", "row lib-row click lib-skill" + (s.missing ? " missing" : "") + (s.source ? " src" : "") + (s.offHere ? " offhere" : ""));
    const who = el("div", "who");
    const nm = el("div", "name", s.name);
    const c = s.check;
    const gone = isGone(s);
    if (gone) {
      // its source no longer has it: kept till the user takes it out
      const repo = gitRepoOf(s) || skillRepo(s);
      nm.append(tag(t("Removed upstream"), "warn lib-gone", repo
        ? t("{repo} no longer has this skill: it was removed there. It stays here until you remove it.", { repo })
        : t("Its source no longer has this skill: it was removed there. It stays here until you remove it.")));
    } else if (c?.status === "update") {
      const b = tag(t("Update available"), "lib-new", t("Changed on GitHub since it was installed") + "\n" + checkLine(c));
      if (c.url) {
        b.classList.add("link");
        b.onclick = (e) => { e.stopPropagation(); browse(c.url); };
      }
      nm.append(b);
    } else if (c?.status === "unknown") {
      const b = tag(t("Not checked"), "lib-unchecked", checkError(c));
      // GitHub's limit without a token: the tag leads to where one is
      // added, Settings › Network and sharing's GitHub row
      nm.append(b);
    }
    // changed here since it was fetched from GitHub (#1449): an update asks
    // before it replaces that
    if (s.edited) nm.append(tag(t("Changed here"), "warn lib-edited", gitRepoOf(s)
      ? t("You changed it since it was fetched from {repo}. Updating asks before it replaces your changes.", { repo: gitRepoOf(s) })
      : t("You changed it since it was fetched from GitHub. Updating asks before it replaces your changes.")));
    // a copy in an agent that differs from the library's skill (#896): a
    // sync makes it again
    if (s.behind?.length) {
      const b = tag(t("Copy out of date"), "lib-new link lib-behind", t("The copy in {agents} differs from the library's skill. Click to copy it again.", { agents: s.behind.map(nameOf).join(", ") }));
      b.setAttribute("role", "button");
      b.tabIndex = 0;
      b.onclick = (e) => { e.stopPropagation(); change("all/sync", {}, t("Copies updated")); };
      b.onkeydown = (e) => {
        if (e.key !== "Enter" && e.key !== " ") return;
        e.preventDefault(); e.stopPropagation(); b.click();
      };
      nm.append(b);
    }
    // synced in by its source and not fetched here yet (#5715)
    if (s.pending) nm.append(tag(t("Not fetched yet"), "warn lib-pending", t("Not fetched on this computer yet: Update tries again")));
    if (skillProblem(s)) nm.append(frontmatterTag(s));
    if (s.manual) nm.append(manualTag(s.name));
    if (!s.missing) withCheck((c) => c.rowTag(s, lib, nm, () => viewSkill(s)));
    if (lib.skillRouter && s.router === "direct" && !s.manual) nm.append(tag(t("Not through the router"), "lib-direct", t("Each agent is given it as its own skill, as with the skill router off.")));
    // turned off on this computer alone: no agent here gets it, the ticks
    // stay what a sync carries to the others, and a sync doesn't turn it
    // on here again. A line of its own: a narrow row's name has no room
    let hereLine = null;
    if (s.offHere) {
      const b = tag(t("Off on this computer"), "link lib-offhere", t("Disabled for all agents on this computer. Click to turn it back on."));
      b.setAttribute("role", "button");
      b.tabIndex = 0;
      b.onclick = (e) => { e.stopPropagation(); change("skills/here", { name: s.name, on: true }, t("{name} is on on this computer", { name: s.name })); };
      b.onkeydown = (e) => {
        if (e.key !== "Enter" && e.key !== " ") return;
        e.preventDefault(); e.stopPropagation(); b.click();
      };
      hereLine = el("div", "lib-hereline");
      hereLine.append(b);
    }
    who.append(nm);
    if (hereLine) who.append(hereLine);
    const sub = el("div", "sub", s.missing ? t("Its folder is gone from the library") : s.description || "");
    sub.title = s.description || "";
    who.append(s.missing ? sub : noteSub(s.note, sub, s.description || ""));
    if (s.source) {
      const src = el("div", "lib-src");
      if (s.kind === "github") {
        const a = el("a", "lib-srclink", s.source.replace(/^https:\/\/github\.com\//, ""));
        a.href = s.source;
        a.onclick = (e) => { e.preventDefault(); e.stopPropagation(); browse(s.source); };
        src.append(a);
      } else if (s.kind === "git" && /^https?:\/\//.test(s.source)) {
        const a = el("a", "lib-srclink", s.source.replace(/^https:\/\//, ""));
        a.href = s.source;
        a.onclick = (e) => { e.preventDefault(); e.stopPropagation(); browse(s.source); };
        src.append(a);
      } else if (s.kind === "git") {
        // an SSH address (git@host:path) or a file:// one: no page to open
        const a = el("span", "lib-srclink", s.source);
        a.title = s.source;
        src.append(a);
      } else {
        src.append(el("span", "", t("linked from")), pathLink(s.source));
      }
      // kept in ~/.agents/skills, which some agents read themselves: moved
      // into the library, each of them can be turned off (tnt1223)
      if (s.shared) src.append(handOverButton([s]));
      who.append(src);
    }
    const acts = el("div", "lib-rowacts");
    // one its source no longer has has nothing to update from: Update all,
    // or a check, finds it there again if it comes back
    if (!gone && (s.kind === "github" || s.kind === "git" || s.origin)) {
      const u = button("", "lib-icon", async (e, b) => {
        if (s.edited) return confirmUpdateEdited(s);
        // the spinner in place of its arrow, with the row's actions kept in
        // view while the fetch runs; then what came of it: updated,
        // nothing new, or the error
        glyphBusy(b, true);
        b.parentElement?.classList.add("busy");
        await change("skills/update", { name: s.name }, (res) => res?.current?.includes(s.name)
          ? t("{name} is already up to date", { name: s.name }) : t("{name} is updated", { name: s.name }));
        glyphBusy(b, false);
        b.parentElement?.classList.remove("busy");
      });
      u.append(svg(GLYPH.up, 13, 1.5));
      const gitRepo = gitRepoOf(s);
      u.title = s.origin ? t("Update from GitHub ({repo}, as CC Switch installed it)", { repo: s.origin.replace(/^https:\/\/github\.com\//, "") })
        : gitRepo ? t("Update from {repo}", { repo: gitRepo }) : t("Update from GitHub");
      if (c?.status === "current") u.title += "\n" + (gitRepo ? t("Up to date with {repo}", { repo: gitRepo }) : t("Up to date with GitHub")) + "\n" + checkLine(c);
      else if (c?.status === "update") u.title += "\n" + checkLine(c);
      if (s.edited) u.title += "\n" + t("Changed here: asks before it replaces your changes");
      acts.append(u);
    }
    // with the skill router on: kept out of it, each agent's own skill
    // (to type it as /name, or keep it in the prompt); one only for the
    // user to type is kept out anyway
    if (lib.skillRouter && !s.manual) {
      const direct = s.router === "direct";
      const r = button("", "lib-icon lib-routedirect" + (direct ? " on" : ""), () => change("skills/router-direct", { name: s.name, on: !direct },
        direct ? t("{name} is listed in the skill router", { name: s.name }) : t("{name} is given to each agent as its own skill", { name: s.name })));
      r.append(svg(GLYPH.out, 13, 1.5));
      r.title = direct ? t("List it in the skill router") : t("Keep it out of the skill router: each agent is given it as its own skill, to type it as /{name}", { name: s.name });
      r.setAttribute("aria-pressed", direct ? "true" : "false");
      acts.append(r);
    }
    const here = button("", "lib-icon lib-here" + (s.offHere ? " on" : ""), () => change("skills/here", { name: s.name, on: !!s.offHere },
      s.offHere ? t("{name} is on on this computer", { name: s.name }) : t("{name} is off on this computer", { name: s.name })));
    here.append(svg(GLYPH.power, 13, 1.5));
    here.title = s.offHere ? t("Turn on on this computer") : t("Turn off on this computer");
    here.setAttribute("aria-pressed", s.offHere ? "true" : "false");
    acts.append(here);
    // the trash for every skill, as for a server: one brought in from the
    // agents (BeiWeiji on X) is put back in them from its sheet, or taken
    // off this computer (@Eternalfate__ on X: a trash that only put it
    // back left no way to)
    const rm = button("", "lib-icon danger", () => confirmRemoveSkill(s));
    rm.append(svg(GLYPH.trash, 13, 1.4));
    rm.title = t("Remove");
    acts.append(rm);
    row.append(mark(s.icon, GLYPH.skill), who, acts, agentChips(withGone(all, s.agents, "skills"), s.agents, ownFirst(s.name, chipsChange("skills/agents", s.name, "skills", (x) => skillRow(x, all))), { problems: s.problems, via: viaFor(s), all: true, always: alwaysFor(s) }));
    if (picking) return pickRow(row, s.name);
    row.onclick = (e) => { if (!(lib.skills.length > 1 && skillAgents().length && modPick(e, "skills", s.name))) viewSkill(s); };
    row.title = t("Read {name}'s SKILL.md", { name: s.name });
    return row;
  }

  // A skill its source no longer has (スライム on Discord): an update or a
  // check read the repository and found it removed there. Nothing takes
  // it out by itself; Clean up takes out every such skill of a group at
  // once, asking first, and a row's Remove takes out one.
  const isGone = (s) => !!s.gone || s.check?.status === "gone";
  function goneSaid(names) {
    return names.length === 1 ? t("{name} was removed from its source", { name: names[0] })
      : t("{n} skills were removed from their sources: {names}", { n: names.length, names: names.join(", ") });
  }
  function cleanUpButton(skills) {
    const b = button(t("Clean up {n}", { n: skills.length }), "action lib-updall lib-cleanup", () => confirmRemoveGone(skills));
    b.title = skills.length === 1 ? t("Remove {name}: its source no longer has it", { name: skills[0].name })
      : t("Remove the {n} skills their source no longer has", { n: skills.length });
    return b;
  }
  function confirmRemoveGone(skills) {
    const names = skills.map((s) => s.name), n = names.length;
    const repos = [...new Set(skills.map((s) => gitRepoOf(s) || skillRepo(s)).filter(Boolean))];
    const ed = el("div", "editor lib-editor lib-remove-gone");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.trash), el("b", "", n === 1 ? t("Remove {name}?", { name: names[0] }) : t("Remove {n} skills removed upstream?", { n })));
    ed.append(head);
    ed.append(el("p", "lib-confirm", repos.length === 1
      ? (n === 1 ? t("{repo} no longer has this skill: it was removed there.", { repo: repos[0] }) : t("{repo} no longer has these skills: they were removed there.", { repo: repos[0] }))
      : t("Their sources no longer have these skills: they were removed there.")));
    // each by name, and one changed here says so: removing it takes the change out too
    const list = el("ul", "lib-gonelist");
    for (const s of skills) {
      const li = el("li", "", s.name);
      if (s.edited) li.append(tag(t("Changed here"), "warn lib-edited", t("You changed it here since it was fetched.")));
      list.append(li);
    }
    ed.append(list);
    const keep = keepLines(ed, (keep) => [takenFrom(skills) + " " + (keep ? t("Their folders are moved to magpie's backups (Backups, at the top of the Library), not deleted.")
      : t("Their folders are deleted, with no copy kept."))], true);
    const bar = el("div", "bar");
    const go = button(n === 1 ? t("Remove") : t("Remove {n}", { n }), "primary danger-fill", async () => {
      go.disabled = true;
      if (await removeGone(names, !keep())) closeLibModal(true);
      else go.disabled = false;
    });
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click(), dirty: () => false }; // the keep box is a choice, not an edit to lose
    openLib(ed);
  }
  // only those still marked removed from their source are taken out; one
  // found there again meanwhile stays, and is said
  async function removeGone(names, noBackup) {
    try {
      const v = await api("library/skills/remove-gone", noBackup ? { names, noBackup } : { names });
      take(v);
      const res = v.result || {}, no = res.unremoved || [];
      const out = names.filter((x) => !no.some((p) => p.what === "skill:" + x));
      const done = out.length === 1 ? t("{name} removed", { name: out[0] }) : t("{n} skills removed", { n: out.length });
      if (no.length) status((out.length ? done + " · " : "") + t("{name} wasn't removed: {error}", { name: no[0].what.replace(/^skill:/, ""), error: no[0].error }) + (no.length > 1 ? " " + t("(and {n} more)", { n: no.length - 1 }) : ""), "warn", 10000);
      else report(res, done);
      render();
      return true;
    } catch (e) {
      status(e.message, "err", 6000);
      return false;
    }
  }

  // An update of a skill changed here replaces the change (#1449): asked in
  // the page, and the version replaced is kept with the backups.
  function confirmUpdateEdited(s) {
    const ed = el("div", "editor lib-editor lib-update-edited");
    const head = el("div", "ehead");
    const repo = gitRepoOf(s);
    head.append(glyph(GLYPH.up), el("b", "", repo ? t("Replace your changes to {name} with the version in {repo}?", { name: s.name, repo }) : t("Replace your changes to {name}?", { name: s.name })));
    ed.append(head);
    ed.append(el("p", "lib-confirm", repo
      ? t("You changed {name} here since it was fetched from {repo}. Updating puts the version there in its place. Yours is kept in magpie's backups (Backups, at the top of the Library).", { name: s.name, repo })
      : t("You changed {name} here since it was fetched from GitHub. Updating puts GitHub's version in its place. Yours is kept in magpie's backups (Backups, at the top of the Library).", { name: s.name })));
    const bar = el("div", "bar");
    const go = button(t("Update"), "primary", async () => {
      go.disabled = true;
      if (await change("skills/update", { name: s.name, replace: true }, t("{name} is up to date; your version is in the backups", { name: s.name }))) closeLibModal(true);
      else go.disabled = false;
    });
    bar.append(el("span", "grow"), button(t("Keep mine"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click() };
    openLib(ed);
  }

  // Skills kept in ~/.agents/skills (tnt1223 on Discord): agents that read
  // that folder themselves have each whatever is ticked, so none can be
  // turned off for one of them. Manage in magpie moves them into the
  // library's own folder, asking first and saying where they go; the
  // agents that read them there are ticked, and keep them till unticked.
  function handOverButton(skills) {
    const one = skills.length === 1;
    const b = button(one ? t("Manage in magpie") : t("Manage {n} in magpie", { n: skills.length }), one ? "lib-handover" : "action lib-updall lib-handover", (e) => {
      e.stopPropagation();
      confirmHandOver(skills);
    });
    b.title = one ? t("Move it out of ~/.agents/skills into magpie's library, so you choose which agents get it")
      : t("Move these {n} from ~/.agents/skills into magpie's library, so you choose which agents get them", { n: skills.length });
    return b;
  }

  function confirmHandOver(skills) {
    const one = skills.length === 1, s = skills[0];
    const ed = el("div", "editor lib-editor lib-handover-ask");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.skill), el("b", "", one ? t("Manage {name} in magpie?", { name: s.name }) : t("Manage {n} skills in magpie?", { n: skills.length })));
    ed.append(head);
    const readers = [...new Set(skills.flatMap((x) => x.always || []))].map(nameOf).filter(Boolean).join(", ");
    // the entry only links to a folder elsewhere: only the link goes
    ed.append(el("p", "lib-confirm", one
      ? (s.sharedElsewhere ? t("Its entry in ~/.agents/skills, a link to {path}, is taken away. The folder stays where it is, and the library links to it.", { path: tilde(s.source) })
        : t("Its folder moves from {from} into magpie's library folder, {to}.", { from: tilde(s.shared), to: tilde(libSkillPath(s.name)) }))
      : t("Their folders move from ~/.agents/skills into magpie's library folder, {to}. One that only links there to a folder elsewhere keeps that folder; only the link goes.", { to: tilde(libSkillPath("")) })));
    if (readers) ed.append(el("p", "lib-confirm", one
      ? t("{agents} read ~/.agents/skills themselves. They keep it, ticked here, and you can turn it off for any of them, or on this computer only.", { agents: readers })
      : t("{agents} read ~/.agents/skills themselves. They keep them, ticked here, and you can turn each off for any of them, or on this computer only.", { agents: readers })));
    if (lib.sharedSkills) ed.append(el("p", "lib-confirm", t("Every skill is kept in ~/.agents/skills now, which can't go with choosing agents. That setting goes off: magpie's links there are taken away, your own entries stay.")));
    ed.append(el("p", "lib-confirm lib-muted", one
      ? t("To put it back: {cmd}", { cmd: "magpie library skill hand-back " + s.name })
      : t("To put one back: {cmd}", { cmd: "magpie library skill hand-back <name>" })));
    const bar = el("div", "bar");
    const go = button(t("Move into the library"), "primary", async () => {
      go.disabled = true;
      if (await handOverSkills(skills.map((x) => x.name))) closeLibModal(true);
      else go.disabled = false;
    });
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click() };
    openLib(ed);
  }

  // where the library keeps a skill's folder: skills/<name> in its own
  function libSkillPath(name) {
    const dir = lib.dir || "", sep = dir.includes("\\") ? "\\" : "/";
    return dir + sep + "skills" + (name ? sep + name : "");
  }

  async function handOverSkills(names) {
    if (changing) return false;
    changing = true;
    page.setAttribute("aria-busy", "true");
    status(t("Saving…"), "", 120000);
    try {
      const v = await api("library/skills/hand-over", { names });
      take(v);
      status("");
      const res = v.result || {}, no = res.unmoved || [];
      const moved = names.filter((x) => !no.some((p) => p.what === "skill:" + x));
      const done = moved.length === 1 ? t("{name} is in magpie's library now", { name: moved[0] }) : t("{n} skills are in magpie's library now", { n: moved.length });
      if (no.length) status((moved.length ? done + " · " : "") + t("{name} wasn't moved: {error}", { name: no[0].what.replace(/^skill:/, ""), error: no[0].error }) + (no.length > 1 ? " " + t("(and {n} more)", { n: no.length - 1 }) : ""), "warn", 10000);
      else report(res, done);
      return true;
    } catch (e) {
      status(e.message, "err", 6000);
      return false;
    } finally {
      changing = false;
      page.removeAttribute("aria-busy");
      render();
    }
  }

  // A skill's trash asks first. One brought in from the agents (back) is
  // taken off this computer from here (@Eternalfate__ on X: its trash only
  // ever put it back): the sheet names the folder that goes, the one the
  // import moved in, or its entry in ~/.agents/skills, which the import
  // only linked to; a folder elsewhere it linked to stays, and so does an
  // agent's own skill by its name. Put back is the sheet's other way.
  function confirmRemoveSkill(s) {
    const back = !s.missing && s.back?.length ? s.back.map(nameOf).join(", ") : "";
    const ed = el("div", "editor lib-editor");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.trash), el("b", "", t("Remove {name}?", { name: s.name })));
    ed.append(head);
    // linked from ~/.agents/skills, the import's own: its entry there goes
    const fromShared = back && s.kind === "folder" && s.shared && !s.sharedElsewhere;
    const own = s.kind !== "folder" && !s.missing || fromShared;
    const path = tilde(fromShared ? s.shared : s.kind === "folder" ? s.source : libSkillPath(s.name));
    const theirs = back ? (lib.problems || []).filter((p) => p.own && p.agent && p.what === "skill:" + s.name).map((p) => nameOf(p.agent)) : [];
    // its folder gone, nothing of it is left on disk to keep or delete
    const keep = keepLines(ed, (keep) => s.missing ? [t("It will be removed from the library and the agents it was given to.")] : back ? [!own
      ? t("It is taken out of every agent it was given to. The folder it was linked from, {path}, stays where it is.", { path })
      : keep ? t("It is taken out of every agent it was given to, and its folder, {path}, is moved to magpie's backups.", { path })
      : t("It is taken out of every agent it was given to, and its folder, {path}, is deleted, with no copy kept.", { path }),
    theirs.length && t("{agents} keep their own skill by this name: it isn't the library's, and stays as it is.", { agents: theirs.join(", ") })]
      : [!own
      ? t("It is taken out of every agent it was given to. The folder it was linked from stays where it is.")
      : keep ? t("It is taken out of every agent it was given to, and its folder is moved to magpie's backups.")
      : t("It is taken out of every agent it was given to, and its folder is deleted, with no copy kept.")], own);
    const bar = el("div", "bar");
    const body = () => ({ name: s.name, ...back && { delete: true }, ...!keep() && { noBackup: true } });
    const go = button(t("Remove"), "primary danger-fill", async () => { if (await change("skills/remove", body(), t("{name} removed", { name: s.name }))) closeLibModal(true); });
    // given back to the agents as they had it before it was brought in
    if (back) bar.append(button(t("Put back in {agents}", { agents: back }), "lib-putback", async () => {
      if (await change("skills/remove", { name: s.name }, t("{name} went back to {agents}", { name: s.name, agents: back }))) closeLibModal(true);
    }));
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click(), dirty: () => false }; // the keep box is a choice, not an edit to lose
    openLib(ed);
  }

  // A skill's files, read and edited here (refeccd on Discord: skills
  // handed over from ~/.agents/skills had no other place to be edited).
  // Markdown is shown as it reads, its front matter as rows; Save writes
  // the library's folder, so every agent given the skill gets it.
  async function viewSkill(s, file = "") {
    const ed = el("div", "editor lib-editor lib-reader lib-skillfile");
    const head = el("div", "ehead");
    const pick = el("button", "lib-filepick");
    pick.type = "button";
    pick.hidden = true;
    head.append(mark(s.icon, GLYPH.skill), el("b", "", s.name), pick, el("span", "grow"));
    const body = el("div", "lib-skillbody");
    const bar = el("div", "bar");
    // the user's note on it (youyo.p_10001 on Discord), over its files:
    // the library's own, never in a file an agent reads. Save shows once
    // it's changed, and saves the file being edited with it
    let was = s.note || "", note = was;
    const noteDirty = () => note.trim() !== was;
    const keep = button(t("Save"), "primary", () => save());
    keep.hidden = true;
    const noteIn = noteBox(was, t("e.g. For the weekly report; the other PDF skill is for forms"), (v) => { note = v; keep.hidden = !!ta || !noteDirty(); });
    const noteRow = el("div", "lib-skillnote");
    noteRow.append(...field(t("Note"), noteIn, noteHint()));
    const check = el("div", "lib-scanbox");
    ed.append(head, noteRow, check, body, bar);
    let cur = null, ta = null;
    const lf = (x) => x.replace(/\r\n?/g, "\n");
    const fileDirty = () => !!(ta && cur && ta.value !== lf(cur.text));
    modal = { save: () => save(), dirty: () => fileDirty() || noteDirty() };
    const saveNote = async () => {
      if (!noteDirty()) return true;
      if (!(await change("skills/note", { name: s.name, note }, t("{name} saved", { name: s.name })))) return false;
      was = note = note.trim();
      keep.hidden = true;
      return true;
    };
    const read = async (f) => {
      body.replaceChildren(el("pre", "lib-md", "…"));
      try {
        cur = await api("library/skill?name=" + encodeURIComponent(s.name) + (f ? "&file=" + encodeURIComponent(f) : ""));
        show();
      } catch (e) {
        body.replaceChildren(el("pre", "lib-md", e.message));
        bar.replaceChildren(removeIt(), el("span", "grow"), button(t("Close"), "", closeLibModal));
      }
    };
    // taken out from its sheet too, as every other kind's editor does
    // (windy on Discord: only the row's trash, shown on hover, took one
    // out, and a skill whose folder is gone opens here to its error)
    const removeIt = () => button(t("Remove from the library"), "danger lib-skillrm", () => confirmRemoveSkill(s));
    const swap = async (f) => {
      if (f === cur?.file || fileDirty() && !(await confirmDiscard())) return;
      ta = null;
      read(f);
    };
    pick.onclick = (e) => {
      e.stopPropagation();
      openProtoMenu(pick, cur.files.map((f) => ({ v: f, name: f, literalName: true, note: "" })), cur.file, swap, "Files");
    };
    const show = () => {
      ta = null;
      pick.hidden = !(cur.files?.length > 1);
      pick.replaceChildren(el("span", "", cur.file), svg(CHEV, 10, 1.7));
      body.replaceChildren(rendered(cur));
      const where = el("span", "note");
      where.append(pathLink(cur.path));
      keep.hidden = !noteDirty();
      bar.replaceChildren(removeIt(), where, el("span", "grow"), button(t("Edit"), "", edit), button(t("Close"), "", closeLibModal), keep);
    };
    const edit = () => {
      ta = el("textarea", "lib-text lib-skilltext");
      ta.spellcheck = false;
      ta.value = lf(cur.text);
      ta.onkeydown = (e) => {
        if (e.isComposing || e.keyCode === 229) return;
        if (e.key === "Escape") return;
        e.stopPropagation();
        if ((e.metaKey || e.ctrlKey) && e.key === "s") { e.preventDefault(); save(); }
      };
      body.replaceChildren(ta);
      const note = el("span", "note lib-reaches", t("Saved in the library: every agent given {name} gets it", { name: s.name }) + " · " + (/^Mac/.test(navigator.platform) ? "⌘S" : "Ctrl+S"));
      bar.replaceChildren(note, el("span", "grow"), button(t("Cancel"), "", async () => { if (!fileDirty() || await confirmDiscard()) show(); }), button(t("Save"), "primary", save));
      ta.focus({ preventScroll: true });
      ta.setSelectionRange(0, 0);
    };
    const save = async () => {
      if (!(await saveNote()) || !ta) return;
      if (!fileDirty()) return show();
      const f = cur.file;
      if (await change("skills/save", { name: s.name, file: f, text: ta.value, was: cur.text }, t("{name} saved", { name: f }))) {
        ta = null;
        read(f);
      }
    };
    openLib(ed);
    read(file);
    withCheck((c) => c.viewSection(s.name, check, { open: (f) => swap(f), remove: () => confirmRemoveSkill(s) }));
  }
  // a skill's file as it reads: Markdown drawn, front matter as rows
  // (name, description), anything else as its text
  function rendered(f) {
    if (!/\.(md|markdown)$/i.test(f.file) || !window.mdRender) return el("pre", "lib-md", f.text);
    const text = f.text.replace(/\r\n?/g, "\n");
    const box = el("div", "lib-mdview");
    const m = text.match(/^---\n([\s\S]*?)\n---[ \t]*(?:\n|$)/);
    if (m) {
      const meta = [];
      for (const line of m[1].split("\n")) {
        const kv = line.match(/^([\w.-]+):\s*(.*)$/);
        if (kv) meta.push([kv[1], kv[2]]);
        else if (meta.length && line.trim()) meta[meta.length - 1][1] += " " + line.trim();
      }
      const dl = el("dl", "lib-fm");
      for (const [k, v] of meta) dl.append(el("dt", "", k), el("dd", "", v.replace(/^[>|][-+]?\s*/, "").trim().replace(/^(["'])(.*)\1$/, "$2")));
      if (meta.length) box.append(dl);
    }
    box.append(window.mdRender(m ? text.slice(m[0].length) : text));
    return box;
  }


  // its SKILL.md sets disable-model-invocation (sunset3279 on Discord):
  // the model doesn't use it on its own, only a /name the user types
  function manualTag(name) {
    return tag(t("Manual only"), "lib-manual", t("Its SKILL.md sets disable-model-invocation: Claude Code runs it only when you type /{name}, never on its own.", { name }));
  }

  function skillProblem(s) {
    return s?.frontmatterError ? t("SKILL.md front matter could not be read; its folder name is shown and its metadata is ignored") : "";
  }

  function frontmatterTag(s) {
    return tag(t("Front matter unreadable"), "warn", skillProblem(s));
  }

  // What the agents have and the library doesn't is a list to go through,
  // not the page: a long one shows its first few rows and how many more
  // there are, so it doesn't push everything under it a screen down
  const FOUND_SHOWN = 5;
  const foundOpen = new Set(); // "skills", "mcp": shown whole, for this session
  function foldedFound(kind, rows, whole) {
    const list = el("div", "list lib-list");
    // two or fewer hidden aren't worth a click
    const folds = !whole && rows.length > FOUND_SHOWN + 2;
    const open = !folds || foundOpen.has(kind);
    list.append(...(open ? rows : rows.slice(0, FOUND_SHOWN)));
    if (!folds) return list;
    const more = el("button", "lib-foundmore");
    more.type = "button";
    const chev = el("span", "chev");
    chev.append(svg(CHEV, 10, 1.8));
    more.append(el("span", "", open ? t("Show less") : t("Show {n} more", { n: rows.length - FOUND_SHOWN })), chev);
    more.classList.toggle("open", open);
    more.setAttribute("aria-expanded", String(open));
    more.onclick = () => {
      if (open) foundOpen.delete(kind); else foundOpen.add(kind);
      render();
    };
    list.append(more);
    return list;
  }

  // The icons of the agents a row's item is in: twins, which read one
  // skills folder or one MCP file (key: sameSkills or sameMCP; Antigravity's
  // app and agy), are one icon, as they are one chip (ggbr on Discord), its
  // title their names, shortest first. What the row does still names each.
  function haveIcons(have, ids, key, { title = (name) => name, make = agentIcon } = {}) {
    const done = new Set();
    for (const id of ids) {
      const a = agentOf(id);
      if (!a || done.has(id)) continue;
      const g = [a, ...(a[key] || []).filter((x) => x !== id && ids.includes(x) && !done.has(x)).map(agentOf).filter(Boolean)]
        .sort((x, y) => x.name.length - y.name.length);
      for (const x of g) done.add(x.id);
      const i = make(g[0].icon);
      i.title = title(g.map((x) => x.name).join(" · "), g.map((x) => x.id));
      have.append(i);
    }
  }

  function foundSkillRow(f) {
    const row = el("div", "row lib-row lib-found");
    const who = el("div", "who");
    const nm = el("div", "name", f.name);
    if (skillProblem(f)) nm.append(frontmatterTag(f));
    if (f.manual) nm.append(manualTag(f.name));
    who.append(nm);
    const sub = el("div", "sub", skillProblem(f) || f.description || "");
    sub.title = skillProblem(f) || f.description || "";
    who.append(sub);
    // put in the library's own folder by hand, not listed by it (#595)
    if (f.library) { const src = el("div", "lib-src"); src.append(el("span", "", t("in the library's folder, not listed")), pathLink(f.library)); who.append(src); }
    if (f.shared) { const src = el("div", "lib-src"); src.append(el("span", "", t("shared in")), pathLink(f.shared)); who.append(src); }
    if (f.link) { const src = el("div", "lib-src"); src.append(el("span", "", t("linked from")), pathLink(f.link)); who.append(src); }
    const have = el("div", "lib-have");
    // an agent with a copy of the very same files has it as much as one
    // with the folder itself: it isn't said to differ
    haveIcons(have, [...f.agents, ...(f.copies || [])], "sameSkills", { title: (name, ids) => f.agents.includes(ids[0]) ? name : name + " — " + t("{agents} has the very same files; bringing it in gives it the library's, its copy kept with the backups", { agents: name }) });
    row.append(glyph(GLYPH.skills), who, have);
    if (f.others?.length) row.append(tag(t("differs in {agents}", { agents: fewNames(f.others) }), "warn", t("{agents} has another skill by this name; bringing this one in leaves that one as it is", { agents: f.others.map(nameOf).join(", ") })));
    const b = button(t("Bring in"), "action", (e, b) => bringInMenu(b, "skills", [f]));
    b.title = f.library ? t("Lists it in the library where it is, nothing moved: you can give it to any agent")
      : f.shared ? t("Keeps it where it is in the shared skills folder and links to it: you can give it to any agent")
      : f.link ? t("Keeps a link to where it is: {agents} go on having it, and you can give it to the others", { agents: [...f.agents, ...(f.copies || [])].map(nameOf).join(", ") })
      : t("Moves it into the library and links it back: {agents} go on having it, and you can give it to the others", { agents: [...f.agents, ...(f.copies || [])].map(nameOf).join(", ") });
    // gone from the agents without bringing it in first (#1303)
    const rm = button("", "lib-icon danger", () => confirmRemoveFoundSkill(f));
    rm.append(svg(GLYPH.trash, 13, 1.4));
    rm.title = t("Remove");
    // picking, a row is its box, as Finder's are in a selection: its own
    // buttons give way to the bar's
    if (pickFound === "skills") return foundPickRow(row, f.name);
    row.append(b, rm);
    row.onclick = (e) => { if (foundShown().length > 1) modPick(e, "skills", f.name, true); };
    return row;
  }

  // An agent's own skill by a library skill's name: its own, with where it
  // is, and the two ways to settle it. Use the library's sets its own aside
  // with the backups; Keep takes the library's off the agent, when it's
  // given, and is needed only then.
  function sameNameRow(f) {
    const row = el("div", "row lib-row lib-found lib-samename");
    const who = el("div", "who");
    const nm = el("div", "name", f.name);
    if (skillProblem(f)) nm.append(frontmatterTag(f));
    if (f.manual) nm.append(manualTag(f.name));
    who.append(nm);
    const sub = el("div", "sub", skillProblem(f) || f.description || "");
    sub.title = skillProblem(f) || f.description || "";
    who.append(sub);
    who.append(copySrc(f.path, f.changed, f.link));
    const have = el("div", "lib-have");
    haveIcons(have, f.agents, "sameSkills");
    const agents = f.agents.map(nameOf).join(", ");
    row.append(glyph(GLYPH.skills), who, have);
    // kept, an update doesn't reach it: said when the library's is newer
    const newer = !f.same && f.changed && f.libChanged && f.libChanged > f.changed;
    row.append(f.same
      ? tag(t("same as the library's"), "", t("{agents} has a copy of the library's {name}, the very same files", { agents, name: f.name }))
      : newer ? tag(t("the library's is newer"), "warn", t("The library's {name} changed after {agents}'s own", { agents, name: f.name }))
      : tag(t("not the library's"), "warn", t("The library has another skill called {name}; this one is {agents}'s own", { agents, name: f.name })));
    if (!f.same) {
      const cmp = button(t("Compare"), "action lib-compare", () => openCopies(f.name));
      cmp.title = t("The library's and each agent's copy of {name}, what differs, and which one to keep", { name: f.name });
      row.append(cmp);
    }
    const own = (ids) => Object.fromEntries(ids.map((id) => [id, [f.name]]));
    const use = button(t("Use the library's"), "action", () => change("skills/use-library-all", { own: own(f.agents) },
      t("{agent} has the library's {name} now; its own is kept with the backups", { agent: agents, name: f.name })));
    use.title = t("Sets {agent}'s own {name} aside with the backups and gives it the library's in its place", { agent: agents, name: f.name });
    row.append(use);
    // given the library's, it is in the agent's way: kept, it isn't given
    if (f.given?.length) {
      const given = f.given.map(nameOf).join(", ");
      const keep = button(t("Keep {agent}'s", { agent: given }), "action", () => change("skills/keep-own-all", { own: own(f.given) },
        t("{agent} keeps its own {name}", { agent: given, name: f.name })));
      row.append(keep);
    }
    return row;
  }

  // A skill's chips, asking first when an agent lit has a skill of its own
  // by that name (629911dw on X): keep its own, the library's not given to
  // it, or the library's in its place, its own set aside with the backups.
  // Nothing the user made is written over without that choice.
  function ownFirst(name, go) {
    const differs = (id) => (lib.sameNameSkills || []).some((f) => f.name === name && !f.same && f.agents.includes(id));
    const w = (next, c) => {
      // a way chosen settles it without asking (#9872)
      if (lib.skillOwnWay === "keep" || lib.skillOwnWay === "library") return go(next, c);
      const lit = litOf(c.parentElement);
      const ask = next.filter((id) => !lit.includes(id) && differs(id));
      if (!ask.length) return go(next, c);
      const rest = next.filter((id) => !ask.includes(id));
      const moved = () => [...rest].sort().join() !== [...lit].sort().join();
      confirmOwnSkill(name, ask, async () => { if (moved()) await go(rest, c); }, async () => {
        if (moved()) await go(rest, c);
        const agents = ask.map(nameOf).join(", ");
        return change("skills/use-library-all", { own: Object.fromEntries(ask.map((id) => [id, [name]])) },
          t("{agent} has the library's {name} now; its own is kept with the backups", { agent: agents, name }));
      });
    };
    w.rows = go.rows;
    w.key = go.key;
    w.used = go.used;
    return w;
  }

  function confirmOwnSkill(name, ids, keep, use) {
    const agents = ids.map(nameOf).join(", ");
    const ed = el("div", "editor lib-editor lib-ownask");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.skills), el("b", "", t("{agents} has its own {name}", { agents, name })));
    ed.append(head);
    const fs = ids.map((id) => (lib.sameNameSkills || []).find((x) => x.name === name && x.agents.includes(id))).filter(Boolean);
    if (fs[0]?.libPath) ed.append(copySrc(fs[0].libPath, fs[0].libChanged, "", t("Library")));
    for (const f of new Set(fs)) ed.append(copySrc(f.path, f.changed, f.link, ids.length > 1 ? f.agents.filter((id) => ids.includes(id)).map(nameOf).join(", ") : ""));
    ed.append(el("p", "lib-confirm", t("Keep: {agents} goes on with its own, and isn't given the library's.", { agents })));
    ed.append(el("p", "lib-confirm", t("Use the library's: its own is moved to magpie's backups, where you can get it back, and the library's goes in its place.")));
    const bar = el("div", "bar");
    const k = button(ids.length > 1 ? t("Keep their own") : t("Keep {agent}'s", { agent: agents }), "primary", async () => { closeLibModal(true); await keep(); });
    const go = button(t("Use the library's"), "", async () => { if (await use()) closeLibModal(true); });
    bar.append(el("span", "grow"), k, go);
    ed.append(bar);
    modal = { save: () => k.click() }; // the safe one: nothing the user made moves
    openLib(ed);
  }

  // The library's skill and each agent's own copy by its name that
  // differs, with its place and time (#9872): what differs from the
  // library's is shown for each copy, and the one used is the library's
  // and every agent's; each other is kept with the backups.
  function openCopies(name) {
    const copies = (lib.sameNameSkills || []).filter((f) => f.name === name && !f.same);
    if (!copies.length) return;
    const ed = el("div", "editor lib-editor lib-copies");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.skills), el("b", "", name));
    ed.append(head);
    const pick = (from, said) => async () => { if (await change("skills/pick-copy", { name, path: from }, said)) closeLibModal(true); };
    const line = (who, p, at, link, from) => {
      const r = el("div", "lib-copy");
      const w = el("div", "who");
      w.append(el("div", "name", who), copySrc(p, at, link));
      r.append(w);
      if (from) {
        const wrap = el("div", "ag-diff-wrap lib-diffwrap");
        wrap.hidden = true;
        const d = button(t("Differences"), "action lib-diffbtn", () => {
          wrap.hidden = !wrap.hidden;
          d.setAttribute("aria-expanded", String(!wrap.hidden));
          if (!wrap.hidden && !wrap.childElementCount) showDiff(wrap, name, from, who);
        });
        d.setAttribute("aria-expanded", "false");
        r.append(d);
        r.append(button(t("Use this one"), "action lib-usecopy", pick(from, t("{agent}'s {name} is the library's now; the others are kept with the backups", { agent: who, name }))));
        return [r, wrap];
      }
      r.append(button(t("Use this one"), "action lib-usecopy", pick("", t("Every agent has the library's {name} now; their own are kept with the backups", { name }))));
      return [r];
    };
    ed.append(...line(t("Library"), copies[0].libPath, copies[0].libChanged, ""));
    for (const f of copies) ed.append(...line(f.agents.map(nameOf).join(", "), f.path, f.changed, f.link, f.path));
    ed.append(el("p", "lib-confirm", t("The one you use goes to every agent here; each other copy is moved to magpie's backups, where you can get it back.")));
    modal = { save: () => {} };
    openLib(ed);
  }
  async function showDiff(wrap, name, path, who) {
    wrap.append(el("div", "ag-diff-loading", t("Comparing…")));
    let files;
    try { files = await api("library/skills/diff", { name, path }); } catch (e) { wrap.replaceChildren(el("div", "ag-diff-loading", e.message)); return; }
    const out = el("div", "ag-diff");
    out.append(el("div", "lib-diffkey", t("− the library's · + {agent}'s", { agent: who })));
    for (const f of files || []) {
      const file = el("div", "ag-diff-file");
      file.append(el("div", "ag-diff-path", f.path));
      const row = (op, text, cls) => {
        const l = el("div", "ag-diff-line" + (cls ? " " + cls : ""));
        const c = el("code");
        c.textContent = text;
        l.append(el("span", "op", op), c);
        return l;
      };
      if (f.binary) file.append(row("", t("Not text; it differs"), "lib-diffnote"));
      for (const d of f.lines || []) file.append(d.op === "…" ? row("⋯", "", "lib-diffgap") : row(d.op === " " ? "" : d.op === "-" ? "−" : "+", d.text, d.op === "-" ? "del" : d.op === "+" ? "add" : ""));
      if (f.cut) file.append(row("", t("More differs than is shown"), "lib-diffnote"));
      out.append(file);
    }
    if (!files?.length) out.append(el("div", "ag-diff-loading", t("The same files")));
    wrap.replaceChildren(out);
  }

  // ---------- some found skills, picked, out of the agents at once ----------

  function endFoundPick() { pickFound = ""; foundPicked.clear(); foundErrs.clear(); if (pickAnchor?.set === foundPicked) pickAnchor = null; }

  function foundPickButton(kind) {
    const skills = kind === "skills", on = pickFound === kind;
    const b = button(on ? t("Done") : t("Select"), "action lib-updall lib-select lib-foundselect", () => {
      endFoundPick();
      pickFound = on ? "" : kind;
      render();
    });
    b.dataset.alt = on ? t("Select") : t("Done");
    b.title = on ? (skills ? t("Stop picking skills") : t("Stop picking servers"))
      : skills ? t("Pick some of these skills to bring them in or take them out of your agents together") : t("Pick some of these servers to bring them in together");
    // one Select at a time: ending the library's from here would take its
    // bar away above this button, moving it from under the pointer
    if (picking === kind && !on) {
      b.disabled = true;
      b.title = skills ? t("Done picking the library's skills first") : t("Done picking the library's servers first");
    }
    return b;
  }

  function foundPickRow(row, name) {
    const box = pickBox([name], foundPicked, syncFoundPicks);
    row.prepend(box);
    row.classList.toggle("picked", foundPicked.has(name));
    row.onclick = (e) => box.onclick(e);
    row.onmousedown = noShiftSelect;
    row.title = t("Select {name}", { name });
    const why = foundErrs.get(name), sub = why && row.querySelector(":scope > .who > .sub");
    if (sub) {
      row.classList.add("lib-pickfailed");
      sub.className = "sub lib-pickerr";
      sub.textContent = sub.title = t("Not removed: {error}", { error: why });
    }
    return row;
  }

  function syncFoundPicks() {
    for (const b of page.querySelectorAll(".lib-found .lib-pickbox, .lib-foundserver .lib-pickbox, .lib-foundbar .lib-pickbox")) paintPick(b);
    const bar = page.querySelector(".lib-foundbar");
    if (bar) bar.replaceWith(foundPickBar());
  }

  // its bar: all of them, how many are picked, Bring in, Remove… (the
  // skills'), Clear and Done
  function foundPickBar(kind = pickFound) {
    const skills = kind === "skills";
    const bar = el("div", "row lib-row lib-pickbar lib-foundbar");
    const all = skills ? foundShown().map((f) => f.name) : foundServersShown().map((f) => f.server.name);
    const some = all.filter((x) => foundPicked.has(x)), n = some.length;
    const every = el("label", "lib-pickall");
    every.append(pickBox(all, foundPicked, syncFoundPicks), el("span", "", t("All {n}", { n: all.length })));
    every.onclick = (e) => e.stopPropagation();
    bar.append(every, el("span", "lib-pickn" + (n ? "" : " none"), n ? t("{n} selected", { n })
      : skills ? t("Pick skills to bring them in or take them out of your agents together") : t("Pick servers to bring them in together")), el("span", "grow"));
    if (n) {
      const bring = button(t("Bring in"), "action lib-updall lib-pickimport", () => bringInMenu(bring, kind, (skills ? foundShown() : foundServersShown()).filter((f) => foundPicked.has(skills ? f.name : f.server.name))));
      bar.append(bring);
      if (skills) {
        const rm = button(t("Remove…"), "action danger lib-updall lib-pickrm", () => confirmRemoveFoundSome(foundShown().filter((f) => foundPicked.has(f.name))));
        rm.title = t("Take the skills picked out of your agents");
        bar.append(rm);
      }
      const c = button(t("Clear"), "lib-updall lib-pickclear", () => { foundPicked.clear(); syncFoundPicks(); });
      c.title = t("Unpick them all");
      bar.append(c);
    }
    bar.append(button(t("Done"), "action lib-updall lib-pickdone", () => { endFoundPick(); render(); }));
    return bar;
  }

  // Bring in, the agents to give them to ticked in the same step
  // (@jtbbtnt54249 on X: "导入资源库然后又给agent,太复杂", and they picked
  // ticking them as they are brought in): the app menu of the agents that
  // can take them, Bring in at its foot. One that has every one of them
  // already is ticked and stays so: bringing in leaves it what it had, and
  // nothing is taken from an agent here. The others start unticked, as a
  // plain Bring in gave them nothing; a tick gives every one of them to it.
  // Twins (one skills folder or MCP file) are one line, named as their
  // chip is; an agent not chosen on the Agents page is listed only when
  // it has them, or no agent is chosen. A click outside brings in nothing.
  // A found hook (#9245) is its agent's, and the library hook's it joins;
  // an agent that can't take it is greyed, saying why, as its chip is.
  function bringInMenu(b, kind, found) {
    if (changing || !found.length) return;
    const skills = kind === "skills", hooks = kind === "hooks", items = skills ? found : found.map((f) => f.server);
    const has = (it) => skills ? [...it.agents, ...(it.copies || [])] : (it.agents || []);
    const all = skills ? skillAgents() : mcpAgents(), seen = new Set(), opts = [], add = [];
    for (const a of all) {
      if (seen.has(a.id)) continue;
      const ids = [a.id, ...(a.twins || []).filter((id) => all.some((x) => x.id === id))];
      for (const id of ids) seen.add(id);
      if (!skills && !items.some((s) => reaches(s)(a))) continue;
      const name = ids.map(nameOf).reduce((m, x) => (x.length < m.length ? x : m));
      const no = false;
      if (items.every((it) => ids.some((id) => has(it).includes(id)))) opts.push({ v: "\x00", ticked: true, name, literalName: true, note: "" });
      else add.push({ a, o: ({ v: a.id, ids, name, literalName: true, note: "" }) });
    }
    const listed = (add.map((x) => x.a));
    opts.push(...add.filter((x) => listed.includes(x.a)).map((x) => x.o));
    opts.push({ v: "\x02", go: true, always: true, name: t("Bring in"), literalName: true, note: "" });
    openProtoMenu(b, opts, [], (ids) => bringIn(kind, items.map((x) => x.name), ids.flatMap((v) => opts.find((o) => o.v === v).ids), opts.filter((o) => o.ticked || ids.includes(o.v)).map((o) => o.name), b, false),
      "Agents", "", "right", false, opts.length > 9 ? "Find an agent" : "");
  }

  // brought into the library, then given to the agents ticked, each agent
  // the ones it can be (a skill it reads itself from ~/.agents/skills is
  // left as it is). One that couldn't be brought in is said, stays in the
  // agents' list, and isn't given. Hooks are brought in by their keys
  // (all of them or none), and given by the names they have then.
  async function bringIn(kind, names, agents, who, b, keys) {
    if (changing) return;
    const skills = kind === "skills", one = names.length === 1;
    changing = true;
    b.disabled = true;
    saving(b, t("Bringing in…"));
    try {
      let v = await api("library/" + kind + "/" + (one || keys ? "import" : skills ? "import-all" : "import-some"), keys ? { names: keys } : one ? { name: names[0] } : { names });
      take(v);
      const first = v.result || {}, no = first.unimported || [];
      const what = (p) => p.what.replace(/^(skill|mcp):/, "");
      const failed = new Set(no.map(what)), brought = names.filter((x) => !failed.has(x));
      const by = new Map();
      for (const id of agents) {
        const ns = skills ? brought.filter((n) => !lib.skills.find((s) => s.name === n)?.always?.includes(id)) : brought;
        const k = ns.join("\n");
        if (!ns.length) continue;
        if (!by.has(k)) by.set(k, { names: ns, agents: [] });
        by.get(k).agents.push(id);
      }
      for (const g of by.values()) take(v = await api("library/" + kind + "/agents-some", { names: g.names, agents: g.agents, on: true }));
      if (pickFound === kind) endFoundPick();
      const n = brought.length, agentsSaid = who.join(", ");
      const done = n === 1 ? (agents.length ? t("{name} is in the library now, for {agents}", { name: brought[0], agents: agentsSaid }) : t("{name} is in the library now", { name: brought[0] }))
        : skills ? (agents.length ? t("{n} skills are in the library now, for {agents}", { n, agents: agentsSaid }) : t("{n} skills are in the library now", { n }))
        : agents.length ? t("{n} servers are in the library now, for {agents}", { n, agents: agentsSaid }) : t("{n} servers are in the library now", { n });
      if (no.length) status(done + " · " + t("{name} wasn't brought in: {error}", { name: what(no[0]), error: no[0].error }) + (no.length > 1 ? " " + t("(and {n} more)", { n: no.length - 1 }) : ""), "warn", 10000);
      // what either step met (an agent's file it couldn't write) is said
      else report(v.result === first ? first : { ...v.result, problems: [...first.problems || [], ...v.result?.problems || []] }, done);
    } catch (e) {
      status(e.message, "err", 6000);
    } finally {
      changing = false;
      b.disabled = false;
      doneSaving(b);
    }
    render();
  }

  // asked first, as a row's Remove asks: one alone is said as its row's
  // sheet says it; several, how many and where they go
  function confirmRemoveFoundSome(some) {
    const names = some.map((f) => f.name), n = names.length;
    const ed = el("div", "editor lib-editor");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.trash), el("b", "", n === 1 ? t("Remove {name}?", { name: names[0] }) : t("Remove {n} skills?", { n })));
    ed.append(head);
    // kept: folders moved to the backups, or deleted when no copy is kept,
    // an entry in ~/.agents/skills too: it leaves that folder either way
    // (@Eternalfate__ on X: most skills are there, and had no tick)
    const linked = some.filter((f) => f.link).length, kept = n - linked;
    const keep = keepLines(ed, (keep) => n === 1 ? foundSaid(some[0], keep) : (() => {
      const lines = [];
      const agents = [...new Set(some.flatMap((f) => [...f.agents, ...(f.copies || [])]))].map(nameOf).filter(Boolean);
      if (agents.length) lines.push(t("They are taken out of {agents}.", { agents: agents.join(", ") }));
      const shared = some.filter((f) => f.shared && !f.link).length;
      const where = [];
      if (kept) where.push(keep ? t("{n} folders are moved to magpie's backups (Backups, at the top of the Library), not deleted.", { n: kept })
        : t("{n} folders are deleted, with no copy kept.", { n: kept }));
      if (linked) where.push(t("{n} linked from folders of your own are only unlinked: those folders stay where they are.", { n: linked }));
      lines.push(where.join(" "));
      if (shared) lines.push(keep ? t("{n} have an entry in the shared skills folder, which goes to the backups too, so no agent reads them from there.", { n: shared })
        : t("{n} have an entry in the shared skills folder, which is deleted too, so no agent reads them from there.", { n: shared }));
      if (some.some((f) => f.others?.length)) lines.push(t("Another agent's own skill by one of these names stays."));
      return lines;
    })(), kept > 0);
    const bar = el("div", "bar");
    const go = button(n === 1 ? t("Remove") : t("Remove {n}", { n }), "primary danger-fill", async () => { go.disabled = true; if (await removeFoundSome(names, !keep())) closeLibModal(true); else go.disabled = false; });
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click(), dirty: () => false }; // the keep box is a choice, not an edit to lose
    openLib(ed);
  }

  // as the library's Remove… (#1852): the ones taken out leave the list and
  // the picks; one that couldn't be stays picked and says why on its row;
  // none taken out (the change refused) leaves the sheet open with why
  async function removeFoundSome(names, noBackup) {
    const what = (p) => p.what.replace(/^skill:/, "");
    try {
      const v = await api("library/skills/remove-found-some", noBackup ? { names, noBackup } : { names });
      take(v);
      const res = v.result || {}, no = res.unremoved || [];
      foundErrs.clear();
      for (const p of no) foundErrs.set(what(p), p.error);
      const gone = names.filter((x) => !foundErrs.has(x));
      for (const x of gone) foundPicked.delete(x);
      const done = gone.length === 1 ? t("{name} removed", { name: gone[0] }) : t("{n} skills removed", { n: gone.length });
      if (no.length) status((gone.length ? done + " · " : "") + t("{name} wasn't removed: {error}", { name: what(no[0]), error: no[0].error }) + (no.length > 1 ? " " + t("(and {n} more)", { n: no.length - 1 }) : ""), "warn", 10000);
      else report(res, done);
      render();
      return true;
    } catch (e) {
      status(e.message, "err", 6000);
      foundErrs.clear();
      if (names.length === 1) foundErrs.set(names[0], e.message);
      render();
      return false;
    }
  }

  // what removing one skill of the agents' own does, its folder kept in
  // the backups or (keep false) deleted
  function foundSaid(f, keep) {
    const agents = [...f.agents, ...(f.copies || [])].map(nameOf).filter(Boolean);
    return [
      !agents.length ? (keep ? t("Its folder is moved to magpie's backups.") : t("Its folder is deleted, with no copy kept."))
        : f.link ? t("It is taken out of {agents}. The folder it was linked from stays where it is.", { agents: agents.join(", ") })
        : keep ? t("It is taken out of {agents}, and its folder is moved to magpie's backups.", { agents: agents.join(", ") })
        : t("It is taken out of {agents}, and its folder is deleted, with no copy kept.", { agents: agents.join(", ") }),
      // its entry in ~/.agents/skills leaves it either way, deleted with
      // its folder when no copy is kept; a link there only goes
      f.shared && (f.link ? t("Its link in {path} goes too, so no agent reads it from there.", { path: f.shared })
        : keep ? t("Its entry in {path} goes to the backups too, so no agent reads it from there.", { path: f.shared })
        : t("Its entry in {path} is deleted too, so no agent reads it from there.", { path: f.shared })),
      f.others?.length && t("{agents} has another skill by this name; that one stays.", { agents: f.others.map(nameOf).join(", ") }),
    ];
  }

  function confirmRemoveFoundSkill(f) {
    const ed = el("div", "editor lib-editor");
    const head = el("div", "ehead");
    head.append(glyph(GLYPH.trash), el("b", "", t("Remove {name}?", { name: f.name })));
    ed.append(head);
    const keep = keepLines(ed, (keep) => foundSaid(f, keep), !f.link);
    const bar = el("div", "bar");
    const go = button(t("Remove"), "primary danger-fill", async () => { if (await change("skills/remove-found", keep() ? { name: f.name } : { name: f.name, noBackup: true }, t("{name} removed", { name: f.name }))) closeLibModal(true); });
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal), go);
    ed.append(bar);
    modal = { save: () => go.click(), dirty: () => false }; // the keep box is a choice, not an edit to lose
    openLib(ed);
  }

  // ---------- the market ----------

  // What the market offers: popular and featured ones until the reader
  // searches. Kept across renders; asked for the first time a tab shows it.
  const market = {
    mcp: { q: "", items: null, error: "", loading: false, seq: 0, timer: 0, custom: null, shown: 0 },
    skills: { q: "", items: null, error: "", loading: false, seq: 0, timer: 0, shown: 0 },
  };
  // how many cards a list shows at first, and each Show more adds
  const MARKET_PAGE = 60;
  const asked = new Set(); // skills whose description has been asked for

  async function fetchMarket(kind) {
    const m = market[kind];
    const seq = ++m.seq;
    m.loading = true;
    drawMarket(kind);
    try {
      const r = await api("library/market/" + ({ mcp: "servers", skills: "skills" })[kind] + "?q=" + encodeURIComponent(m.q.trim()));
      if (seq !== m.seq) return;
      m.items = r.items || [];
      m.shown = MARKET_PAGE;
      m.error = r.error || "";
      // the source that didn't answer when the rest did (#1589)
      m.failed = r.failed ? { source: r.failed, cause: r.cause || "" } : null;
      // a search that is an address nothing listed is at: the server
      // there, to add by hand
      m.custom = r.custom || null;
      // a search that names a Pi package outright (eachg0 on X): it,
      // to install as named
      m.direct = r.direct || null;
    } catch (e) {
      if (seq !== m.seq) return;
      m.items = m.items || [];
      m.custom = null;
      m.direct = null;
      m.failed = null;
      m.error = e.message;
    }
    m.loading = false;
    drawMarket(kind);
    if (kind === "skills") describeSkills();
    // The market reads the library as it is now; one it calls added that
    // this page doesn't list was added elsewhere — another window, the CLI.
    const mine = new Set((kind === "mcp" ? lib?.servers : lib?.skills)?.map((x) => x.name) || []);
    if (lib && m.items.some((x) => x.have && !mine.has(x.have))) quietLoad();
  }

  // The descriptions skills.sh doesn't list, read from each SKILL.md.
  async function describeSkills() {
    // a repository's card names its skills: only a skill's own card waits for its about
    const ids = (market.skills.items ? entriesOf("skills").slice(0, market.skills.shown) : []).filter((x) => !x.skills && !x.description && !asked.has(x.id)).map((x) => x.id).slice(0, 60);
    if (!ids.length) return;
    ids.forEach((id) => asked.add(id));
    try {
      const about = await api("library/market/about", { ids });
      const names = new Map();
      for (const x of market.skills.items || []) if (about[x.id]) { x.description = about[x.id]; names.set(x.id, x.name); }
      for (const [id, d] of Object.entries(about)) {
        const p = page.querySelector(`.mk-card[data-id="${CSS.escape(id)}"] .mk-desc`);
        if (p && d) { aboutIn(p, names.get(id), d, true); p.classList.remove("wait"); }
      }
    } catch {}
    for (const p of page.querySelectorAll(".mk-desc.wait")) { p.classList.remove("wait"); p.textContent = ""; }
  }

  function discover(kind) {
    const m = market[kind];
    const box = el("section", "mk");
    box.dataset.market = kind;
    const rh = el("div", "row-head");
    rh.append(el("span", "label", t("Discover")), el("span", "grow"));
    const note = el("span", "note mk-note");
    rh.append(note);
    if (kind === "skills") rh.append(mktSort(sortOf("mktSkills", SKILL_MKT_SORTS), (v) => {
      try { localStorage.setItem("magpie.sort.mktSkills", v); } catch {}
      m.shown = MARKET_PAGE;
      drawMarket(kind, box);
      describeSkills();
    }, SKILL_MKT_SORTS));
    box.append(rh);
    const find = el("div", "mk-find");
    const inp = el("input");
    inp.type = "search";
    inp.dataset.lib = "market-" + kind;
    inp.placeholder = kind === "mcp" ? t("Search MCP servers — GitHub, Postgres, Figma…") : (t("Search skills on skills.sh — react, pdf, testing…"));
    inp.spellcheck = false;
    inp.autocomplete = "off";
    inp.value = m.q;
    inp.oninput = () => {
      m.q = inp.value;
      clearTimeout(m.timer);
      const q = m.q.trim();
      // the Claude plugins' search finds the installed ones too
      if ((kind !== "mcp") && q.length === 1) return;
      m.timer = setTimeout(() => fetchMarket(kind), 320);
    };
    inp.onkeydown = (e) => {
      e.stopPropagation();
      if (e.key === "Escape" && inp.value) { e.preventDefault(); inp.value = ""; inp.oninput(); }
      else if (e.key === "Enter") { clearTimeout(m.timer); fetchMarket(kind); }
    };
    find.append(glyph(GLYPH.search, "lib-mini"), inp, el("span", "mk-spin"));
    box.append(find);
    // the descriptions' translation asked for first, over them (abouts.js)
    const ask = window.translateAskLine?.("market-" + kind);
    if (ask) box.append(ask);
    box.append(el("div", "mk-grid"));
    drawMarket(kind, box); // now, so the page keeps its scroll across a render
    if (!m.items && !m.loading) queueMicrotask(() => fetchMarket(kind));
    return box;
  }

  function drawMarket(kind, box = page.querySelector(`.mk[data-market="${kind}"]`)) {
    if (!box) return;
    const m = market[kind];
    const q = m.q.trim();
    box.classList.toggle("loading", m.loading);
    const note = box.querySelector(".mk-note");
    note.textContent = q && m.items ? (m.items.length === 1 ? t("1 result") : t("{n} results", { n: m.items.length }))
      : kind === "mcp" ? (t("Featured, and the official MCP Registry")) : (t("Popular on skills.sh"));
    const grid = box.querySelector(".mk-grid");
    grid.replaceChildren();
    if (!m.items) {
      for (let i = 0; i < 6; i++) {
        const c = el("div", "mk-card mk-skel");
        const top = el("div", "mk-top");
        const lines = el("div", "mk-who");
        const a = el("span", "skeleton"); a.style.cssText = "width:55%;height:10px";
        const b = el("span", "skeleton"); b.style.cssText = "width:35%;height:8px";
        lines.append(a, b);
        top.append(el("span", "mk-icon skeleton"), lines);
        const d = el("span", "skeleton"); d.style.cssText = "width:90%;height:8px;margin-top:4px";
        c.append(top, d);
        grid.append(c);
      }
      return;
    }
    // one source not answering while the others did is a short list, not
    // a failed search: it says which one, over what the rest found (#1589)
    if (m.error && m.failed && m.items.length) {
      grid.append(el("div", "mk-msg mk-partial", kind === "mcp"
        ? t("The MCP Registry didn't answer ({error}), so these are only magpie's featured servers that match.", { error: m.failed.cause })
        : t("skills.sh's search didn't answer ({error}), so these are only the matches among magpie's picks and the most installed skills.", { error: m.failed.cause })));
    } else if (m.error) grid.append(el("div", "mk-msg err", m.error));
    if (kind === "mcp" && q && m.custom) grid.append(customAt(q, m.custom, m.items.length));
    else if (!m.items.length && !m.error) {
      grid.append(el("div", "mk-msg", q ? t("Nothing matches “{q}”.", { q }) : t("Nothing to show.")));
      return;
    }
    for (const x of entriesOf(kind).slice(0, m.shown)) grid.append(cardOf(kind, x));
    moreCards(kind, grid);
  }

  const cardOf = (kind, x) => kind === "mcp" ? serverCard(x) : ((x.skills ? repoCard(x) : skillCard(x)));

  // What a list shows, a card each. skills.sh lists a repository's skills
  // one by one (Ethereal499 on X: mattpocock/skills' all apart), so two or
  // more from one repository are one card, the repository, where it first
  // comes in the list; it opens on its skills, to pick all or a few.
  // magpie's own keep cards of their own.
  function entriesOf(kind) {
    const m = market[kind];
    if (kind !== "skills") return m.items;
    const pick = sortOf("mktSkills", SKILL_MKT_SORTS);
    if (m.entriesFor === m.items && m.entriesBy === pick) return m.entries;
    const by = new Map(), out = [];
    for (const x of m.items) {
      if (x.featured || !x.source) { out.push(x); continue; }
      const k = x.source.toLowerCase();
      let g = by.get(k);
      if (!g) { g = { repo: x.source, icon: x.icon, skills: [] }; by.set(k, g); out.push(g); }
      g.skills.push(x);
    }
    m.entries = out.map((e) => (e.skills?.length === 1 ? e.skills[0] : e));
    // the most installed first, a repository's card by its skills' installs
    // together, as its card counts them; the rest keep their order
    if (pick === "installs") m.entries.sort((a, b) => installsOf(b) - installsOf(a));
    m.entriesFor = m.items;
    m.entriesBy = pick;
    return m.entries;
  }

  // The rest of a long list, a page at a time: the cards added under the
  // ones shown, which stay where they are.
  function moreCards(kind, grid) {
    const m = market[kind];
    const all = entriesOf(kind);
    const left = all.length - m.shown;
    if (left <= 0) return;
    const more = button(t("Show more ({n} left)", { n: left.toLocaleString(intlLang()) }), "mk-more", () => {
      const from = m.shown;
      m.shown += MARKET_PAGE;
      more.before(...all.slice(from, m.shown).map((x) => cardOf(kind, x)));
      more.remove();
      moreCards(kind, grid);
      if (kind === "skills") describeSkills();
    });
    grid.append(more);
  }

  // An address searched for that nothing listed is at: say so, over the
  // servers found by its name if any, and offer to add it by hand — the
  // form filled in with what the address says (an endpoint, a package).
  function customAt(q, c, found) {
    const box = el("div", "mk-msg mk-custom");
    box.append(el("span", "", found ? t("None of these is at {q} — they're found by its name.", { q }) : t("Nothing listed is at {q}.", { q })));
    box.append(button(t("＋ Add it yourself…"), "action", () => editServer(null, {
      name: c.name || "", transport: c.transport || "stdio", command: c.command || "", args: c.args || [], env: {},
      url: c.url || "", headers: {}, agents: (mcpAgents()).map((a) => a.id),
    })));
    return box;
  }

  // A real picture: the project's own logo or its owner's, through magpie so
  // it's cached; its initial on a tile when there's none.
  function logo(url, name) {
    const box = el("span", "mk-icon");
    const fallback = () => { box.replaceChildren(el("span", "mk-mono", (name || "?").replace(/^[^a-z0-9]+/i, "").charAt(0).toUpperCase() || "?")); box.classList.add("mono"); };
    if (!url) { fallback(); return box; }
    const img = el("img");
    img.alt = "";
    img.decoding = "async";
    img.loading = "lazy";
    img.referrerPolicy = "no-referrer";
    // a server's own icon, picked here (library/server_icon.go)
    const own = url.startsWith("own:");
    img.src = own ? "api/library/mcp-icon/" + encodeURIComponent(url.slice(4))
      : url.startsWith("file:") ? "api/icons/" + encodeURIComponent(url.slice(5))
      : "api/library/icon?u=" + encodeURIComponent(url);
    if (/\.svg(\?|$)/i.test(url)) box.classList.add("svg");
    // a first fetch from GitHub can fail once (magpie-community's avatar
    // showed an M on the user's first look), so it's asked once more
    img.onerror = () => {
      if (own || img.dataset.again) return fallback();
      img.dataset.again = "1";
      setTimeout(() => { if (img.isConnected) img.src = "api/library/icon?again=1&u=" + encodeURIComponent(url); }, 2000);
    };
    box.append(img);
    return box;
  }

  function compact(n) {
    if (n >= 1e6) return (n / 1e6).toFixed(n >= 1e7 ? 0 : 1).replace(/\.0$/, "") + "M";
    if (n >= 1e3) return (n / 1e3).toFixed(n >= 1e4 ? 0 : 1).replace(/\.0$/, "") + "K";
    return String(n);
  }

  function runsLabel(x) {
    if (x.transport !== "stdio") return x.signIn ? t("Remote · sign-in") : t("Remote");
    return x.runs || t("Local");
  }
  const needsKey = (x) => x.inputs?.some((i) => i.required);
  // a paragraph of x's description in the GUI's language: magpie's own
  // words through t(), the market's through aboutIn (abouts.js), which
  // asks for their translation once they're seen
  const aboutIn = window.aboutIn || ((p, name, text, title) => { p.textContent = text || ""; if (title) p.title = text || ""; return p; });
  function descIn(cls, x, title) {
    const p = el("p", cls);
    const own = x.featured ? t(x.description || "") : "";
    if (!own || own === x.description) return aboutIn(p, x.title || x.name, x.description || "", title);
    p.textContent = own;
    if (title) p.title = own;
    return p;
  }

  // ---------- a skill's download (download.go) ----------
  // A bar that fills as the skill's files come, or runs along while their
  // size isn't known, with × to stop it: nothing of it is kept. One that
  // fails says why in the bar's place, with Try again, and × takes it away
  // (NiroD721 on X: a bad line was "Adding…" for minutes, with no way out).
  // run(job, ctl) makes the request that downloads, naming it job, and
  // calls ctl.installing() once the library's change begins, which can't
  // be stopped. The promise is run's answer, or null once × gave it up;
  // its stop() is that ×. onState hears "run", "failed" (with the error)
  // and "" (over).
  function download(box, run, onState) {
    let stop = () => {};
    const done = new Promise((resolve) => {
      const settle = (v) => { stop = () => {}; box.dataset.dl = ""; onState?.(""); resolve(v); };
      const go = () => {
        const job = "dl-" + Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
        let over = false, timer = 0;
        const end = () => { over = true; clearTimeout(timer); };
        const track = el("div", "lib-dl-track wait");
        const fill = el("div", "lib-dl-fill");
        track.append(fill);
        track.setAttribute("role", "progressbar");
        track.setAttribute("aria-label", t("Downloading…"));
        const x = dlX(t("Cancel"), () => stop());
        const bar = el("div", "lib-dl");
        bar.append(track, x);
        box.replaceChildren(bar);
        box.dataset.dl = "run";
        onState?.("run");
        stop = () => {
          end();
          api("library/download/cancel", { job }).catch(() => {});
          settle(null);
        };
        const ctl = { installing: () => { x.hidden = true; track.classList.remove("wait"); fill.style.transform = "none"; } };
        const poll = async () => {
          const st = await api("library/download?job=" + encodeURIComponent(job)).catch(() => null);
          if (over) return;
          if (st?.phase === "install") ctl.installing();
          else if (st?.phase === "download") {
            const known = st.total > 0, f = known ? Math.min(1, st.got / st.total) : 0;
            track.classList.toggle("wait", !known);
            fill.style.transform = known ? `scaleX(${f})` : "";
            if (known) track.setAttribute("aria-valuenow", Math.round(f * 100));
            else track.removeAttribute("aria-valuenow");
          }
          timer = setTimeout(poll, 250);
        };
        timer = setTimeout(poll, 120);
        run(job, ctl).then((v) => {
          if (over) return;
          end();
          settle(v);
        }, (e) => {
          if (over) return;
          end();
          if (e.code === "download_cancelled") return settle(null);
          const failed = el("div", "lib-dl failed");
          const said = el("span", "lib-dl-err", e.message);
          said.title = e.message;
          failed.append(said, button(t("Try again"), "lib-dl-again", go), dlX(t("Remove"), () => settle(null)));
          box.replaceChildren(failed);
          box.dataset.dl = "failed";
          stop = () => settle(null);
          onState?.("failed", e.message);
        });
      };
      go();
    });
    done.stop = () => stop();
    return done;
  }
  function dlX(label, onclick) {
    const b = el("button", "lib-dl-x");
    b.type = "button";
    b.title = label;
    b.setAttribute("aria-label", label);
    b.append(svg(GLYPH.x, 10, 1.7));
    b.onclick = (e) => { e.stopPropagation(); onclick(); };
    return b;
  }

  // a market skill's Add: its download shown in the button's place
  function addSkillButton(x) {
    if (x.have) return addButton(x);
    const slot = el("span", "mk-addslot");
    slot.onclick = (e) => e.stopPropagation(); // the card behind opens its sheet
    const b = button(t("Add"), "action mk-add", async () => {
      const ok = await download(slot, (job, ctl) => checkedAdd(x, job, ctl));
      if (!ok && slot.isConnected) slot.replaceChildren(b);
    });
    slot.append(b);
    return slot;
  }

  function addButton(x, onAdd) {
    if (x.have) {
      const b = el("span", "mk-have");
      b.append(svg(CHECK, 11, 2), el("span", "", t("Added")));
      b.title = x.have === x.name ? t("In the library") : t("In the library as {name}", { name: x.have });
      return b;
    }
    const b = button(t("Add"), "action mk-add", async (e, btn) => {
      btn.disabled = true;
      btn.classList.add("busy");
      btn.textContent = t("Adding…");
      const ok = await onAdd();
      if (!ok && btn.isConnected) { btn.disabled = false; btn.classList.remove("busy"); btn.textContent = t("Add"); }
    });
    return b;
  }

  function serverCard(x) {
    const c = el("div", "mk-card click" + (x.have ? " have" : ""));
    c.dataset.id = x.id;
    const top = el("div", "mk-top");
    const who = el("div", "mk-who");
    const nm = el("div", "mk-name");
    nm.append(el("span", "mk-title", x.title || x.name));
    who.append(nm);
    const meta = el("div", "mk-meta");
    if (x.publisher) meta.append(el("span", "mk-pub", x.publisher));
    meta.append(el("span", "mk-badge", runsLabel(x)));
    if (x.unready) { const u = el("span", "mk-badge mk-unready", t("Not set up yet")); u.title = t(x.unready); meta.append(u); }
    if (needsKey(x)) { const k = el("span", "mk-badge mk-needs"); k.append(svg(GLYPH.key, 11, 1.5)); k.title = t("Needs {what} to add", { what: x.inputs.filter((i) => i.required).map((i) => t(i.label)).join(", ") }); meta.append(k); }
    who.append(meta);
    top.append(logo(x.icon, x.title || x.name), who);
    const d = descIn("mk-desc", x, true);
    const foot = el("div", "mk-foot");
    foot.append(el("span", "mk-id mono", x.name), el("span", "grow"), (needsKey(x) || x.optIn) && !x.have ? button(t("Add…"), "action mk-add", () => serverSheet(x)) : addButton(x, () => checkedAddServer(x)));
    c.append(top, d, foot);
    c.onclick = () => serverSheet(x);
    c.title = t("About {name}", { name: x.title || x.name });
    return c;
  }

  // a card's Add: the server is checked first, as adding it would make
  // it; a warning, or a check that couldn't be made, opens its sheet to
  // show it instead of adding
  async function checkedAddServer(x) {
    const c = await loadCheck();
    const r = c && await c.server.market(x, {}).catch(() => null);
    if (!r || c.server.warns(r)) { serverSheet(x, r); return false; }
    return addServer(x, {}, null);
  }

  async function addServer(x, values, agents) {
    const body = { id: x.id, values };
    if (agents) body.agents = agents;
    const ok = await change("market/server", body, t("{name} is in the library now", { name: x.title || x.name }));
    if (ok) { x.have = x.name; drawMarket("mcp"); } // take asked the market again
    return ok;
  }

  // A market server up close: what it is, what it needs, and who gets it.
  function serverSheet(x, checked) {
    const all = mcpAgents();
    // an opt-in one (magpie's image generation costs what its model does)
    // goes only to the agents picked for it
    let agents = x.optIn ? [] : (all.filter(reaches(x))).map((a) => a.id);
    const values = {};
    const ed = el("div", "editor lib-editor mk-sheet");
    const head = el("div", "mk-sheethead");
    const who = el("div", "mk-who");
    who.append(el("div", "mk-name big", x.title || x.name));
    const meta = el("div", "mk-meta");
    if (x.publisher) meta.append(el("span", "mk-pub", x.publisher));
    meta.append(el("span", "mk-badge", runsLabel(x)));
    who.append(meta);
    head.append(logo(x.icon, x.title || x.name), who);
    if (x.homepage) head.append(extLink(x.homepage, t("Homepage")));
    ed.append(head);
    if (x.description) ed.append(descIn("mk-about", x));
    if (x.signIn) ed.append(el("p", "mk-hint", t("Each agent asks you to sign in, in the browser, the first time it uses it.")));
    // its check: the warnings shown here so far, for Add to check again
    // with what the user filled in
    const check = el("div", "lib-scanbox mk-scan");
    let seen = 0;
    if (!x.have) {
      ed.append(check);
      withCheck((c) => c.server.marketSection(x, check, checked).then((r) => { seen = r ? c.server.warns(r) : 0; }));
    }
    const firsts = [];
    for (const i of x.inputs || []) {
      const f = field2("", i.placeholder || (i.where === "env" ? i.key : ""), (v) => { values[i.key] = v.trim(); });
      if (i.secret) f.type = "password";
      f.classList.add("mono");
      f.dataset.key = i.key;
      firsts.push(f);
      const hint = [i.description && t(i.description), i.where === "env" ? t("Set as {key}", { key: i.key }) : i.where === "header" ? t("Sent as the {key} header", { key: i.key }) : ""].filter(Boolean).join(" · ");
      ed.append(...field(t(i.label) + (i.required ? "" : " " + t("(optional)")), f, hint));
    }
    const agentsBox = el("div");
    const drawAgents = () => agentsBox.replaceChildren(agentChips(all, agents, sheetPick(agentsBox, "servers", (n) => { agents = n; drawAgents(); }), { names: true, blocked: sseBlocked(x), all: true }));
    drawAgents();
    ed.append(...field(t("Agents"), agentsBox));
    const err = el("div", "editor-error");
    ed.append(err);
    const bar = el("div", "bar");
    bar.append(el("span", "mk-id mono", x.name), el("span", "grow"), button(t(x.have ? "Close" : "Cancel"), "", closeLibModal));
    let save = () => {};
    if (!x.have) {
      const go = button(t("Add to the library"), "primary", async () => {
        err.textContent = "";
        const miss = (x.inputs || []).find((i) => i.required && !values[i.key]);
        if (miss) { err.textContent = t("{what} is needed", { what: t(miss.label) }); ed.querySelector(`[data-key="${CSS.escape(miss.key)}"]`)?.focus(); return; }
        go.disabled = true;
        go.textContent = t("Adding…");
        // a warning what was filled in brings (a script's path) is shown
        // before it is added
        const c = await loadCheck();
        const r = c && await c.server.market(x, values).catch(() => null);
        if (r && c.server.warns(r) > seen) {
          seen = c.server.warns(r);
          c.server.marketSection(x, check, r);
          go.disabled = false;
          go.textContent = t("Add to the library");
          return;
        }
        if (await addServer(x, values, agents)) closeLibModal(true);
        else { go.disabled = false; go.textContent = t("Add to the library"); }
      });
      bar.append(go);
      save = () => go.click();
    } else bar.prepend(el("span", "mk-have", t("In the library as {name}", { name: x.have })));
    ed.append(bar);
    modal = { save };
    openLib(ed);
    if (firsts.length) requestAnimationFrame(() => firsts[0].focus());
  }

  function extLink(href, text) {
    const a = el("a", "mk-ext");
    a.href = href;
    a.append(el("span", "", text), svg(GLYPH.out, 11, 1.5));
    a.onclick = (e) => { e.preventDefault(); e.stopPropagation(); browse(href); };
    return a;
  }

  function skillCard(x) {
    const c = el("div", "mk-card click" + (x.have ? " have" : ""));
    c.dataset.id = x.id;
    const top = el("div", "mk-top");
    const who = el("div", "mk-who");
    const nm = el("div", "mk-name");
    nm.append(el("span", "mk-title", x.name));
    if (x.official) { const o = el("span", "mk-official"); o.append(svg(CHECK, 9, 2.2)); o.title = t("Official — from the team that makes it"); nm.append(o); }
    who.append(nm);
    const meta = el("div", "mk-meta");
    meta.append(el("span", "mk-pub", x.source));
    who.append(meta);
    top.append(logo(x.icon, x.source), who);
    const d = descIn("mk-desc" + (x.description ? "" : " wait"), x, true);
    const foot = el("div", "mk-foot");
    // magpie's own skill has no count until skills.sh lists it
    // a trending skill's recent count isn't all its installs: none is told
    if (x.installs) {
      const n = el("span", "mk-installs");
      n.append(svg(GLYPH.down, 11, 1.5), el("span", "", compact(x.installs)));
      n.title = t("{n} installs", { n: x.installs.toLocaleString(intlLang()) });
      foot.append(n);
    }
    foot.append(el("span", "grow"), addSkillButton(x));
    c.append(top, d, foot);
    c.onclick = () => skillSheet(x);
    c.title = t("About {name}", { name: x.name });
    return c;
  }

  // a card's Add: the skill's files are checked first (fetched as adding
  // it would, and kept for it); a warning, or a check that couldn't be
  // made, opens its sheet to show it instead of adding
  // A download that broke is said on the card, with Try again (download).
  async function checkedAdd(x, job, ctl) {
    const c = await loadCheck();
    const r = c && await c.market(x, job);
    if (!r || c.warns(r)) { skillSheet(x, r); return false; }
    ctl?.installing();
    return addSkill(x, undefined, job);
  }

  async function addSkill(x, agents, job, s) {
    let body = { source: x.source, id: x.skillId };
    if (agents) body.agents = agents;
    if (job) body.job = job;
    const p = s && installProject(s);
    if (p) body = installBody(s, body);
    const ok = await change("market/skill", body, p ? t("{skill} is in {name} for {agents}", { skill: x.name, name: p.name, agents: agents.map(nameOf).join(", ") }) : t("{name} is in the library now", { name: x.name }));
    if (ok) { x.have = x.name; drawMarket("skills"); } // take asked the market again
    return ok;
  }

  // A repository's card: its name, how many of its skills the list has,
  // and their names; opened, every skill it holds, to pick from.
  // a repository Find skills has read, by its lowercased name: its card
  // then counts what the sheet lists, not what skills.sh does
  const repoRead = new Map();
  const repoCount = (g) => t("{n} skills", { n: repoRead.get(g.repo.toLowerCase())?.candidates.length ?? g.skills.length });
  function repoCard(g) {
    const read = repoRead.get(g.repo.toLowerCase());
    const fresh = read ? read.candidates.filter((c) => !c.have) : g.skills.filter((x) => !x.have);
    const c = el("div", "mk-card click mk-repo" + (fresh.length ? "" : " have"));
    c.dataset.id = "repo:" + g.repo;
    const top = el("div", "mk-top");
    const who = el("div", "mk-who");
    const nm = el("div", "mk-name");
    nm.append(el("span", "mk-title", g.repo));
    if (g.skills.some((x) => x.official)) { const o = el("span", "mk-official"); o.append(svg(CHECK, 9, 2.2)); o.title = t("Official — from the team that makes it"); nm.append(o); }
    who.append(nm);
    const meta = el("div", "mk-meta");
    meta.append(el("span", "mk-pub mk-count", repoCount(g)));
    who.append(meta);
    top.append(logo(g.icon, g.repo), who);
    const names = g.skills.map((x) => x.name).join(", ");
    const d = el("p", "mk-desc mk-names", names);
    d.title = names;
    const foot = el("div", "mk-foot");
    const installs = installsOf(g);
    if (installs) {
      const n = el("span", "mk-installs");
      n.append(svg(GLYPH.down, 11, 1.5), el("span", "", compact(installs)));
      n.title = t("{n} installs", { n: installs.toLocaleString(intlLang()) });
      foot.append(n);
    }
    foot.append(el("span", "grow"));
    if (!fresh.length) {
      const b = el("span", "mk-have");
      b.append(svg(CHECK, 11, 2), el("span", "", t("Added")));
      b.title = t("In the library");
      foot.append(b);
    } else foot.append(button(t("Choose…"), "action mk-add", () => repoSheet(g)));
    c.append(top, d, foot);
    c.onclick = () => repoSheet(g);
    c.title = t("Skills in {repo}", { repo: g.repo });
    return c;
  }

  // A repository up close: the skills the list has from it at once, then
  // every one it holds, as Find skills finds them; the list's are ticked.
  // A repository too big to fetch whole keeps the list's, each installed
  // by itself as its card's Add does (#2794).
  function repoSheet(g) {
    const all = skillAgents();
    const r = { agents: (all).map((a) => a.id), found: null, error: "", filter: "", pick: new Set(g.skills.filter((x) => !x.have).map((x) => "m:" + x.skillId)) };
    const ed = el("div", "editor lib-editor mk-sheet mk-reposheet");
    const head = el("div", "mk-sheethead");
    const who = el("div", "mk-who");
    who.append(el("div", "mk-name big", g.repo));
    const meta = el("div", "mk-meta");
    const installs = installsOf(g);
    if (installs) meta.append(el("span", "mk-badge", t("{n} installs", { n: compact(installs) })));
    who.append(meta);
    head.append(logo(g.icon, g.repo), who, extLink("https://github.com/" + g.repo, "GitHub"));
    ed.append(head);
    const box = el("div", "mk-repopicks");
    ed.append(box);
    const agentsBox = el("div");
    const drawAgents = () => agentsBox.replaceChildren(agentChips(installAgents(r), r.agents, sheetPick(agentsBox, "skills", (n) => { r.agents = n; drawAgents(); }), { names: true, all: true }));
    drawAgents();
    // into the agents or one project (installWhere), once there is one
    const whereBox = el("div");
    const drawWhere = () => { const w = installWhere(r, drawWhere); whereBox.replaceChildren(...(w ? [w] : [])); drawAgents(); };
    drawWhere();
    if (whereBox.firstChild) ed.append(...field(t("Install to"), whereBox));
    ed.append(...field(t("Agents"), agentsBox));
    const bar = el("div", "bar");
    bar.append(el("span", "grow"), button(t("Cancel"), "", closeLibModal));
    const go = button("", "primary", () => install());
    bar.append(go);
    ed.append(bar);
    // the rows: the repository's skills once fetched, else the list's
    const rows = () => r.found
      ? r.found.candidates.map((c) => ({ key: c.path, name: c.name, displayName: c.displayName || c.name, description: c.description,
        frontmatterError: c.frontmatterError, sub: c.description || c.path || "", have: c.have, as: c.as, scan: c.scan }))
      : g.skills.map((x) => ({ key: "m:" + x.skillId, name: x.name, sub: x.description || "", have: !!x.have, as: x.have && x.have !== x.name ? x.have : "" }));
    const syncGo = () => { const n = r.pick.size; go.textContent = n === 1 ? t("Install 1 skill") : t("Install {n} skills", { n }); go.disabled = !n; };
    const list = el("div", "lib-picks");
    const scanHint = el("div", "lib-scanpickhint-wrap");
    scanHint.hidden = true;
    const ticks = new Map(); // each row's box, by its key: Select all ticks them in place
    let scanGen = 0;
    const drawList = () => {
      list.replaceChildren();
      ticks.clear();
      const q = r.filter.toLowerCase();
      const scans = [];
      for (const x of rows()) {
        if (q && !((x.displayName || x.name) + " " + x.name + " " + x.sub).toLowerCase().includes(q)) continue;
        const row = el("label", "lib-pick" + (x.have ? " dim" : ""));
        const cb = el("input");
        cb.type = "checkbox";
        cb.checked = r.pick.has(x.key);
        cb.disabled = x.have;
        cb.onchange = () => { if (cb.checked) r.pick.add(x.key); else r.pick.delete(x.key); draw(); };
        ticks.set(x.key, cb);
        const w = el("span", "who");
        const name = el("span", "name", x.displayName || x.name);
        if (skillProblem(x)) name.append(frontmatterTag(x));
        const sub = el("span", "sub", x.sub);
        // the market's own words only: a repository's found SKILL.md may be the user's
        if (x.key.startsWith("m:") && x.sub) aboutIn(sub, x.name, x.sub);
        w.append(name, sub);
        row.append(cb, w);
        if (x.have && x.as) row.append(tag(t("In the library as {name}", { name: x.as }), "lib-as", t("In the library as {name}", { name: x.as })));
        else if (x.have) row.append(tag(t("in the library"), ""));
        else if (x.as) row.append(tag(t("adds as {name}", { name: x.as }), "lib-as", t("The library has another skill called {name}, from elsewhere. This one goes in beside it as {as}.", { name: x.name, as: x.as })));
        list.append(row);
        if (x.scan && !x.have) { scans.push(x.scan); withCheck((k) => k.pickTag(x.scan, row)); }
      }
      const gen = ++scanGen;
      if (scans.length) withCheck((k) => { if (gen === scanGen) k.pickHint(scanHint, scans); });
      else { scanHint.replaceChildren(); scanHint.hidden = true; }
    };
    const filter = el("input", "lib-filter");
    filter.type = "text";
    filter.dataset.lib = "repofilter";
    filter.placeholder = t("Filter…");
    filter.oninput = () => { r.filter = filter.value; drawList(); };
    filter.onkeydown = (e) => e.stopPropagation();
    // The sheet's parts are made once and changed in place: a list put in
    // again starts at its top, so a box ticked far down the list sent the
    // reader back to the first skill (cool_zjy on X).
    const note = el("span", "note");
    const every = button("", "mk-repoall", () => {
      const fresh = rows().filter((x) => !x.have), on = !fresh.every((x) => r.pick.has(x.key));
      for (const x of fresh) on ? r.pick.add(x.key) : r.pick.delete(x.key);
      for (const [k, cb] of ticks) cb.checked = r.pick.has(k);
      draw();
    });
    const hd = el("div", "lib-probehead");
    hd.append(note, el("span", "grow"), every);
    const wait = el("div", "lib-none mk-repowait", t("Looking through the whole repository…"));
    const err = el("div", "lib-none lib-left mk-repoerr");
    box.append(hd, scanHint, filter, list);
    function draw() {
      const rs = rows(), fresh = rs.filter((x) => !x.have);
      note.textContent = rs.length === 1 ? t("1 skill in {src}", { src: g.repo }) : t("{n} skills in {src}", { n: rs.length, src: g.repo });
      every.hidden = fresh.length < 2;
      every.textContent = fresh.every((x) => r.pick.has(x.key)) ? t("Select none") : t("Select all");
      filter.hidden = rs.length <= 8;
      // the waiting line and the error, each there only while it holds
      if (!r.found && !r.error) { if (!wait.parentNode) list.after(wait); } else wait.remove();
      if (r.error) { err.textContent = t("Only the skills skills.sh lists from it are here: {error}", { error: r.error }); if (!err.parentNode) box.append(err); } else err.remove();
      syncGo();
    }
    drawList();
    draw();
    async function install() {
      const n = r.pick.size;
      const done = installedSay(r, n);
      go.disabled = true;
      go.textContent = t("Installing…");
      let ok;
      if (r.found) {
        const paths = [...r.pick];
        ok = await change("skills/install", installBody(r, { source: r.found.source, paths, agents: r.agents }), done);
        if (ok) for (const c of r.found.candidates) if (paths.includes(c.path)) c.have = true;
      }
      else {
        // one at a time, as each card's Add does
        const picked = g.skills.filter((x) => r.pick.has("m:" + x.skillId));
        ok = true;
        for (const [i, x] of picked.entries()) {
          if (!await change("market/skill", installBody(r, { source: x.source, id: x.skillId, agents: r.agents }), i === picked.length - 1 ? done : "")) { ok = false; break; }
          x.have = x.name;
        }
      }
      if (ok) { closeLibModal(true); drawMarket("skills"); }
      else if (go.isConnected) syncGo();
    }
    modal = { save: () => { if (!go.disabled) go.click(); } };
    openLib(ed);
    // the whole repository, as Find skills reads it; the list's picks
    // carried over by the folder name the market installs by
    // read before: the sheet opens on it, as its card counts it
    // the list drawn again as read: unchanged till the reader ticks a box,
    // so a sheet no one touched closes without asking Discard (@iXerol on
    // X, the provider editor's late fields)
    const settled = (f) => { const clean = !modalFormDirty(); f(); if (clean && ed.isConnected) markModalSaved(); };
    const adopt = (p) => settled(() => {
      const byId = (id) => p.candidates.find((c) => c.name === id) || p.candidates.find((c) => c.path.split("/").pop() === id);
      const pick = new Set();
      for (const k of r.pick) {
        if (!k.startsWith("m:")) { if (p.candidates.some((c) => c.path === k && !c.have)) pick.add(k); continue; }
        const c = byId(k.slice(2));
        if (c && !c.have) pick.add(c.path);
      }
      Object.assign(r, { found: p, pick });
      drawList();
      draw();
    });
    const key = g.repo.toLowerCase();
    if (repoRead.has(key)) adopt(repoRead.get(key));
    // the download in the waiting line's place: a line that broke gets
    // Try again; × or another failure (too big, gone) leaves the list's
    // skills, as a failed read did (download, #2794)
    const dl = el("div", "lib-dlbox");
    wait.append(dl);
    let failed = "";
    const probe = (job) => api("library/skills/probe", { source: g.repo, job }).catch((e) => {
      if (e.code === "download_partway") throw e;
      if (e.code === "download_cancelled") return null;
      return { error: e.message };
    });
    download(dl, probe, (st, e) => { failed = e || failed; }).then((p) => {
      if (!p || p.error) {
        if (ed.isConnected && !r.found) settled(() => { r.error = p?.error || failed || t("Download cancelled"); draw(); });
        return;
      }
      if (!p.candidates.length) {
        repoRead.delete(key);
        if (ed.isConnected) settled(() => { r.found = null; r.error = t("No SKILL.md found there"); draw(); });
        return;
      }
      repoRead.set(key, p);
      // the card behind says the count the sheet lists
      for (const n of document.querySelectorAll(".mk-repo .mk-count")) if (n.closest(".mk-repo").dataset.id.toLowerCase() === "repo:" + key) n.textContent = repoCount(g);
      if (ed.isConnected) adopt(p);
    });
  }

  function skillSheet(x, checked) {
    const s = { dir: "", agents: (skillAgents()).map((a) => a.id) };
    const ed = el("div", "editor lib-editor mk-sheet");
    const head = el("div", "mk-sheethead");
    const who = el("div", "mk-who");
    who.append(el("div", "mk-name big", x.name));
    const meta = el("div", "mk-meta");
    meta.append(el("span", "mk-pub", x.source));
    if (x.installs) meta.append(el("span", "mk-badge", t("{n} installs", { n: compact(x.installs) })));
    if (x.official) meta.append(el("span", "mk-badge", t("Official")));
    who.append(meta);
    head.append(logo(x.icon, x.source), who);
    if (!x.featured) head.append(extLink("https://skills.sh/" + x.source + "/" + x.skillId, "skills.sh"));
    ed.append(head);
    const about = x.description ? descIn("mk-about", x) : el("p", "mk-about", "…");
    ed.append(about);
    if (!x.description) api("library/market/about", { ids: [x.id] }).then((r) => { x.description = r[x.id] || ""; if (x.description) aboutIn(about, x.name, x.description); else about.textContent = t("No description."); }).catch(() => { about.textContent = ""; });
    const src = el("div", "mk-hint");
    src.append(el("span", "", t("From")), extLink("https://github.com/" + x.source, "github.com/" + x.source));
    ed.append(src);
    if (!x.have) {
      const check = el("div", "lib-scanbox mk-scan");
      ed.append(check);
      withCheck((c) => c.marketSection(x, check, download, checked));
    }
    const agentsBox = el("div");
    const drawAgents = () => agentsBox.replaceChildren(agentChips(installAgents(s), s.agents, sheetPick(agentsBox, "skills", (n) => { s.agents = n; drawAgents(); }), { names: true, all: true }));
    drawAgents();
    if (!x.have) {
      const whereBox = el("div");
      const drawWhere = () => { const w = installWhere(s, drawWhere); whereBox.replaceChildren(...(w ? [w] : [])); drawAgents(); };
      drawWhere();
      if (whereBox.firstChild) ed.append(...field(t("Install to"), whereBox));
      ed.append(...field(t("Agents"), agentsBox));
    }
    const bar = el("div", "bar");
    bar.append(el("span", "grow"), button(t(x.have ? "Close" : "Cancel"), "", closeLibModal));
    let save = () => {};
    if (!x.have) {
      const go = button(t("Add to the library"), "primary", async () => {
        go.disabled = true;
        go.textContent = t("Adding…");
        if (await addSkill(x, s.agents, undefined, s)) closeLibModal(true);
        else { go.disabled = false; go.textContent = t("Add to the library"); }
      });
      bar.append(go);
      save = () => go.click();
    } else bar.prepend(el("span", "mk-have", t("In the library as {name}", { name: x.have })));
    ed.append(bar);
    modal = { save };
    openLib(ed);
  }

  // ---------- the dialog ----------

  function openLib(content) {
    const box = $("#modal");
    const replacing = !box.hidden && !box.classList.contains("out") && !box.contains(content);
    openModal(content);
    box.classList.add("lib");
    if (replacing) markModalSaved();
  }
  async function closeLibModal(saved = false) {
    if (saved !== true && (modal?.dirty?.() ?? modalFormDirty()) && !(await confirmDiscard())) return false;
    modal = null;
    closeModal().then(() => { if (!modal) $("#modal").classList.remove("lib"); });
    return true;
  }
  // Back to the window, the library is read again — it may have changed
  // in another window or through the CLI meanwhile. Not over an open dialog,
  // unsaved text, or a lookup under way.
  // What changed there changes what the market calls added, too: take asks it again.
  async function quietLoad() {
    if (page.hidden || modal || probing) return;
    await load(true);
  }
  const shelf = () => JSON.stringify([lib?.servers?.map((x) => x.name), lib?.skills?.map((x) => x.name)]);
  addPage({
    key: "library",
    title: "Library",
    mount(main) {
      page = main;
      wireLists();
      // The dialog is the providers page's; while the library has it, its
      // backdrop and Escape close it here.
      $("#modal").addEventListener("click", (e) => {
        if (modal && modalBackdrop(e)) { e.stopImmediatePropagation(); closeLibModal(); }
      }, true);
      document.addEventListener("keydown", (e) => {
        if (!confirmationPending && modal && e.key === "Escape") { e.preventDefault(); e.stopImmediatePropagation(); closeLibModal(); }
      }, true);
      // leaving the page with the shared text not saved asks first
      page.addEventListener("scroll", () => page.querySelector(".lib-head")?.classList.toggle("stuck", page.scrollTop > 0), { passive: true });
      document.addEventListener("visibilitychange", () => { if (!document.hidden) quietLoad(); });
      window.addEventListener("focus", quietLoad);
      setInterval(() => retryFailed(false, FAIL_POLL), FAIL_POLL);
    },
    open: () => {
      loading = load("open");
      loading.then(() => retryFailed(true, 10000));
      return loading;
    },
    // the tabs it shows, [id, name], for the phone's More before the page
    // has drawn them (phonetabs.js)
    tabs: () => shownTabs(),
    relang: () => load(),
    // one of the market's servers up close, from another page (Settings ›
    // Images' Magpie Image, #2091, Magpie Image Recognition, and Settings ›
    // Models' Magpie Web Search): its sheet over the MCP servers tab, to
    // pick the agents that get it; one already in the library is on that
    // tab's list, which opens with nothing over it
    server: async (name) => {
      if (tab !== "mcp") openTab("mcp");
      await loading;
      if (!market.mcp.items || market.mcp.q.trim()) {
        market.mcp.q = "";
        await fetchMarket("mcp");
      }
      const x = market.mcp.items?.find((m) => m.name === name || m.id === name);
      if (x && !x.have && !page.hidden) serverSheet(x);
    },
    // the MCP calls view, from Usage's tool calls (the owner, 11-29): over
    // the MCP servers tab, on the period Usage shows where it has one
    mcpCalls: async (period) => {
      if (tab !== "mcp") openTab("mcp");
      await loading;
      if (MCP_PERIODS.some(([k]) => k === period)) mcpPeriod = period;
      if (!page.hidden && lib) openMCPCalls();
    },
    redraw: () => { if (lib) render(); },
    // the reader leaving the page: its dialog closed, and what isn't saved
    close: () => { if (modal) closeLibModal(true); else closeModal(); },
    // whether its open dialog has changes to lose, as its own Cancel asks
    modalDirty: () => !!(modal?.dirty?.() ?? modalFormDirty()),
  });
});
