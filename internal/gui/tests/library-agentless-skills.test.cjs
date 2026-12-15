// With no local clients, the Skills page still supports managing installed skills.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { strings } = require("./strings.cjs");

const assets = path.resolve(__dirname, "../assets");
const HOME = "/srv/mg";
const fixture = (st) => ({
  dir: `${HOME}/.magpie/library`, backups: `${HOME}/.magpie/backups`, home: HOME,
  mcpHub: false, hubPath: "/mcp/magpie/hub/",
  agents: [], foundSkills: [], projects: [],
  skills: [{ name: "pdf", description: "PDFs", kind: "github", agents: [], source: "https://github.com/owner/repo/tree/main/pdf" }],
  problems: [], foundServers: [], servers: [],
  autoUpdateSkills: !!st.on,
});

let I18N;
function tr(lang, key, vars = {}) {
  let s = key;
  if (lang !== "en") {
    assert.equal(typeof I18N[lang][key], "string", `${lang} has no ${JSON.stringify(key)}`);
    s = I18N[lang][key];
  }
  return s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? String(vars[k]) : m));
}

function server(lang, st) {
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:${st.web}${st.gateway ? ",gateway:true" : ""}};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light", gateway: "http://127.0.0.1:3425" } });
    if (url.pathname === "/api/library") return json(fixture(st));
    if (url.pathname.startsWith("/api/library/market/")) return json({ items: [] });
    if (url.pathname === "/api/library/skills/check") return json({ ...fixture(st) });
    if (url.pathname === "/api/library/skills/auto-update") {
      const body = req.postDataJSON();
      st.posts.push(body);
      st.on = body.on;
      return json({ ...fixture(st), result: { changed: [], updated: [] } });
    }
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], gateway: { running: true } });
    if (url.pathname.startsWith("/api/")) return json({});
    if (url.host !== "magpie.test") return route.fulfill({ status: 404, body: "" });
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const sideways = (page) => page.evaluate(() => {
  const over = [];
  const w = document.documentElement.clientWidth;
  if (document.documentElement.scrollWidth > w) over.push("page " + document.documentElement.scrollWidth);
  for (const e of document.querySelectorAll("#view-library .lib-tabs, #view-library .lib-intro, #view-library .lib-row, #view-library .lib-sets")) {
    const r = e.getBoundingClientRect();
    if (r.width && (r.right > w + 0.5 || r.left < -0.5)) over.push((e.className || e.tagName) + " " + Math.round(r.left) + "–" + Math.round(r.right));
  }
  return over;
});

const tabName = async (v) => (await v.locator(".lib-tabs .opt.on").textContent()).trim().replace(/ · \d+$/, "");
// the page's tabs, or the side nav's at a wide window
const tabs = (page) => page.locator(":is(#view-library .lib-tabs .opt, .nav-s):visible");
const pick = async (page, name) => {
  await page.waitForFunction(() => !document.querySelector(".nav-sub .nav-s") || window.navSections);
  // a tab's count follows its name: "Skills · 1", or "Skills1" in the side nav
  const names = (await tabs(page).allTextContents()).map((x) => x.trim().replace(/\s*(· )?\d+$/, ""));
  const i = names.indexOf(name);
  assert.ok(i >= 0, `no ${name} tab in ${JSON.stringify(names)}`);
  await tabs(page).nth(i).click();
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": skills with no local client", async (t) => {
    assert(["chromium", "webkit"].includes(engine), "BROWSER must be chromium or webkit");
    I18N = strings().I18N;
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: process.env.PLAYWRIGHT_CHANNEL || "chromium" }));
    t.after(() => browser.close());

    for (const width of [1100, 420]) for (const lang of ["en", "zh", "zh-TW", "ja", "de"]) {
      await t.test(`${lang} ${width}px`, async () => {
        const w = (key, vars) => tr(lang, key, vars);
        const web = width < 800;
        const st = { web, gateway: web, on: false, posts: [] };
        const where = web ? "gateway mode" : "no agents";
        const errors = [];
        const ctx = await browser.newContext({ viewport: { width, height: 900 }, reducedMotion: "reduce" });
        const page = await ctx.newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", server(lang, st));
        await page.goto("http://magpie.test/");
        await page.locator('button[data-view="library"]').click();
        const v = page.locator("#view-library");
        await tabs(page).first().waitFor();

        // the tabs a client takes from, opened on MCP with none picked
        assert.deepEqual((await v.locator(".lib-tabs .opt").allTextContents()).map((x) => x.trim().replace(/ · \d+$/, "")), [w("MCP servers"), w("Skills")], `${where}: the tabs`);
        assert.equal(await tabName(v), w("MCP servers"), `${where}: opened on`);

        // Skills: the skill, who takes it, and nothing of agents
        await pick(page, w("Skills"));
        await page.waitForFunction(() => !!document.querySelector("#view-library .lib-row:not(.lib-hub)"));
        assert.equal(await tabName(v), w("Skills"));
        assert.equal((await v.locator(".lib-intro").first().textContent()).trim(), w("No local clients were found. You can still install, edit and update skills here."), where);
        assert.ok((await v.textContent()).includes("pdf"), `${where}: the skill isn't listed`);
        assert.equal(await v.locator(".lib-ag").count(), 0, `${where}: agent chips`);
        let text = await v.textContent();
        for (const gone of [w("In your agents"), w("Project skills"), "Claude Code", "agent-own"]) assert.ok(!text.includes(gone), `${where}: ${gone} is shown`);
        assert.ok(await v.locator('.mk[data-market="skills"]').count(), `${where}: no Discover`);
        assert.equal(await page.locator("select").count(), 0);
        assert.deepEqual(await sideways(page), [], `${where}: sideways scroll, skills`);

        // Advanced under the list: Update by themselves, and nothing of agents
        const more = v.locator(".lib-skillmore");
        await more.waitFor({ state: "attached" });
        assert.equal(await more.evaluate((d) => d.open), false, `${where}: Advanced open with the switch off`);
        await more.locator("> summary").click();
        const auto = v.locator(".lib-skillauto .lib-row");
        await auto.waitFor();
        assert.equal((await auto.locator(".name").textContent()).trim(), w("Update by themselves"), where);
        for (const gone of ["#lib-skillhow", "#lib-skillwhere", ".lib-ownway"]) assert.equal(await more.locator(gone).count(), 0, `${where}: ${gone} is shown`);
        assert.deepEqual(await sideways(page), [], `${where}: sideways scroll, Advanced`);
        const box = await auto.boundingBox();
        assert.ok(box.x >= 0 && box.x + box.width <= width, `${where}: the switch's row out of the window: ${JSON.stringify(box)}`);
        await auto.locator('[role="switch"]').click();
        await page.waitForFunction(() => document.querySelector('#view-library .lib-skillauto [role="switch"]')?.getAttribute("aria-checked") === "true");
        assert.equal(await page.locator(".lib-ownwayask").count(), 0, `${where}: asked about agents' own skills`);
        assert.deepEqual(st.posts, [{ on: true }], where);

        // the pick is kept: the page opens on it again
        await page.reload();
        // the Library may be the view the page comes back on already
        await page.locator('button[data-view="library"]').waitFor();
        if (!(await v.isVisible())) await page.locator('button[data-view="library"]').click();
        await v.locator(".lib-skillmore").waitFor();
        assert.equal(await tabName(v), w("Skills"), `${where}: the pick wasn't kept`);
        // the tabs shown, the side nav's at a wide window, are the same two
        if (!web) {
          await page.waitForFunction(() => !document.querySelector(".nav-sub .nav-s") || window.navSections);
          await tabs(page).first().waitFor();
          const side = (await tabs(page).allTextContents()).map((x) => x.trim().replace(/\s*(· )?\d+$/, ""));
          for (const n of [w("MCP servers"), w("Skills")]) assert.ok(side.includes(n), `${where}: no ${n} tab: ${side}`);
        }

        assert.deepEqual(errors, []);
        await ctx.close();
      });
    }
  });
}
