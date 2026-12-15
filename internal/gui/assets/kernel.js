// The built-in pages share mounting, navigation and error handling.
(() => {
  const pages = new Map(); // key → { section, part, main, mounted, broken }
  let started = false;

  function add(section, part) {
    if (!/^[a-z][a-z0-9-]*$/.test(part.key || "") || pages.has(part.key) || document.getElementById("view-" + part.key)) {
      throw new Error(`page ${part.key} is taken`);
    }
    const main = document.createElement("main");
    main.className = "view";
    main.id = "view-" + part.key;
    main.hidden = true;
    main.dataset.feature = section;
    main.innerHTML = part.html || "";
    const anchor = document.querySelector('template[data-slot="page"]');
    if (anchor) anchor.before(main);
    else document.body.append(main);
    const page = { section, part, main, mounted: false, broken: null };
    pages.set(part.key, page);
    if (started) run(page, "mount", [main]);
  }

  // The error boundary: a hook that throws (or whose promise fails) is
  // caught here, and the page shows what broke instead of what it had.
  function fail(page, hook, args, err) {
    console.error(`[magpie] ${page.section}: ${page.part.key}.${hook}`, err);
    page.broken = { hook, args };
    const card = document.createElement("div");
    card.className = "list slot-error";
    card.setAttribute("role", "alert");
    const row = document.createElement("div");
    row.className = "row";
    const who = document.createElement("div");
    who.className = "who";
    const name = document.createElement("div");
    name.className = "name";
    name.textContent = t("This page stopped working");
    const sub = document.createElement("div");
    sub.className = "sub";
    sub.textContent = String(err?.message || err);
    who.append(name, sub);
    const again = document.createElement("button");
    again.type = "button";
    again.className = "text slot-again";
    again.textContent = t("Try again");
    again.onclick = () => retry(page);
    row.append(who, again);
    card.append(row);
    page.main.classList.remove("loading");
    page.main.removeAttribute("aria-busy");
    page.main.replaceChildren(card);
  }

  // Try again: the page's markup as it came, mounted again, and the hook
  // that broke run again with what it was given.
  function retry(page) {
    const { hook, args } = page.broken;
    page.broken = null;
    page.mounted = false;
    page.main.innerHTML = page.part.html || "";
    window.translateStatic?.();
    if (hook !== "mount") run(page, "mount", [page.main]);
    run(page, hook, args);
  }

  function run(page, hook, args) {
    if (page.broken) return undefined;
    if (hook === "mount") {
      if (page.mounted) return undefined;
      page.mounted = true;
    } else if (!page.mounted && started) {
      run(page, "mount", [page.main]);
      if (page.broken) return undefined;
    }
    const fn = page.part[hook];
    if (typeof fn !== "function") return undefined;
    try {
      const out = fn.apply(page.part, args);
      if (out && typeof out.then === "function") {
        return out.catch((err) => { if (!page.broken) fail(page, hook, args, err); });
      }
      return out;
    } catch (err) {
      fail(page, hook, args, err);
      return undefined;
    }
  }

  window.magpie = {
    section(id, setup) {
      try {
        setup((part) => add(id, part));
      } catch (err) {
        console.error(`[magpie] ${id}: setup`, err);
      }
    },
    // app.js, once it is set up: every page is mounted
    start() {
      if (started) return;
      started = true;
      for (const page of pages.values()) run(page, "mount", [page.main]);
    },
    call(key, hook, ...args) {
      const page = pages.get(key);
      return page ? run(page, hook, args) : undefined;
    },
    strings(dict) {
      for (const [lang, words] of Object.entries(dict)) {
        const to = (I18N[lang] ||= {});
        for (const [k, v] of Object.entries(words)) {
          if (k in to) console.error(`[magpie] ${lang} ${JSON.stringify(k)} is said twice`);
          else to[k] = v;
        }
      }
    },
    page: (key) => pages.get(key)?.part,
    pages: () => [...pages.keys()],
  };
})();
