// Run against the release binary. No vendor, account, installed client or
// existing Magpie configuration is needed. See docs/subsystems/gateway-only.md.
const assert = require("node:assert/strict");
const { execFileSync, spawn } = require("node:child_process");
const { randomBytes } = require("node:crypto");
const { once } = require("node:events");
const fs = require("node:fs");
const http = require("node:http");
const os = require("node:os");
const path = require("node:path");
const { test } = require("node:test");
const { setTimeout: delay } = require("node:timers/promises");
const playwright = require("playwright");

const binary = process.env.MAGPIE_LITE_BIN && path.resolve(process.env.MAGPIE_LITE_BIN);
const labels = {
  zh: ["例如 My Relay", "添加"],
  en: ["e.g. My Relay", "Add"],
  "zh-TW": ["例如 My Relay", "新增"],
  ja: ["例：My Relay", "追加"],
  de: ["z. B. Mein Relay", "Hinzufügen"],
};
const views = ["providers", "routing", "groups", "gateway", "usage"];

async function listen(server) {
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  return "127.0.0.1:" + server.address().port;
}

async function freeAddress() {
  const server = http.createServer();
  const addr = await listen(server);
  await new Promise((done) => server.close(done));
  return addr;
}

function vendor(calls) {
  return http.createServer(async (req, res) => {
    res.setHeader("Content-Type", "application/json");
    if (req.url === "/v1/models") {
      res.end(JSON.stringify({ object: "list", data: [{ id: "gpt-4o-mini", object: "model" }] }));
      return;
    }
    if (req.url !== "/v1/chat/completions" || req.headers.authorization !== "Bearer sk-fixture") {
      res.writeHead(400).end("{}");
      return;
    }
    let data = "";
    for await (const chunk of req) data += chunk;
    const { stream, model } = JSON.parse(data);
    calls.push({ stream: !!stream, model });
    const msg = { role: "assistant", content: "local test response" };
    const reply = { id: "chatcmpl-local", created: Math.floor(Date.now() / 1000), model };
    if (stream) {
      res.setHeader("Content-Type", "text/event-stream");
      for (const choice of [{ delta: msg, finish_reason: null }, { delta: {}, finish_reason: "stop" }]) {
        res.write("data: " + JSON.stringify({ ...reply, object: "chat.completion.chunk", choices: [{ index: 0, ...choice }] }) + "\n\n");
      }
      res.end("data: [DONE]\n\n");
    } else {
      res.end(JSON.stringify({ ...reply, object: "chat.completion", choices: [{ index: 0, message: msg, finish_reason: "stop" }],
        usage: { prompt_tokens: 5, completion_tokens: 3, total_tokens: 8 } }));
    }
  });
}

async function check(t, engine, lang) {
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), "magpie-lite-"));
  const calls = [], stub = vendor(calls);
  let browser, app;
  t.after(async () => {
    await browser?.close();
    if (app && app.exitCode === null && !app.signalCode) {
      const exited = once(app, "exit");
      app.kill("SIGTERM");
      const limit = setTimeout(() => app.kill("SIGKILL"), 5000);
      await exited;
      clearTimeout(limit);
    }
    stub.closeAllConnections();
    await new Promise((done) => stub.close(done));
    fs.rmSync(temp, { recursive: true, force: true });
  });
  const url = "http://" + await listen(stub) + "/v1";
  const web = await freeAddress(), gateway = await freeAddress();
  const key = randomBytes(24).toString("hex");
  const config = path.join(temp, ".config", "magpie-lite");
  fs.mkdirSync(config, { recursive: true });
  fs.writeFileSync(path.join(config, "settings.json"), JSON.stringify({
    lang, theme: process.env.THEME || "light", gatewayMode: "off", noStats: true,
    sessionReads: { asked: true, all: true },
  }));
  const env = {
    HOME: temp, USERPROFILE: temp, XDG_CONFIG_HOME: path.dirname(config),
    XDG_CACHE_HOME: path.join(temp, ".cache"), XDG_DATA_HOME: path.join(temp, "data"),
    XDG_STATE_HOME: path.join(temp, "state"), PATH: "/usr/bin:/bin",
    MAGPIE_ADDR: gateway, MAGPIE_WEB_KEY: key, MAGPIE_NO_KEYCHAIN: "1",
    MAGPIE_NO_ACCOUNTS: "1", MAGPIE_NO_STATS: "1", MAGPIE_NO_HANDOVER: "1",
    HTTP_PROXY: "http://127.0.0.1:1", HTTPS_PROXY: "http://127.0.0.1:1", NO_PROXY: "127.0.0.1,localhost",
  };
  const cli = (...args) => execFileSync(binary, args, { cwd: temp, env, timeout: 15000, encoding: "utf8" });
  cli("provider", "add", "Local Demo", "id=local-demo", "url=" + url, "key=sk-fixture", "models=gpt-4o-mini,gpt-4.1", "list=off");
  cli("group", "add", "demo", "models=local-demo/gpt-4o-mini,local-demo/gpt-4.1", "routing=order");
  app = spawn(binary, ["web", "--addr", web, "--no-open"], { cwd: temp, env, stdio: "ignore" });
  const base = "http://" + web;
  for (let i = 0; ; i++) {
    assert.equal(app.exitCode, null, "the web process exited");
    if (await fetch(base).catch(() => false)) break;
    assert.ok(i < 150, "management page did not start");
    await delay(100);
  }
  browser = await playwright[engine].launch();
  const context = await browser.newContext({ viewport: { width: 1200, height: 806 } });
  const page = await context.newPage();
  page.setDefaultTimeout(10000);
  page.setDefaultNavigationTimeout(60000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("response", (r) => {
    if (r.status() >= 400) errors.push(r.status() + " " + new URL(r.url()).pathname);
  });
  await page.route("**/*", (r) => r.request().url().startsWith(base + "/") ? r.continue() : r.abort());
  await context.request.get(base + "/?k=" + key);
  const shot = async (view) => {
    if (!process.env.ARTIFACT_DIR) return;
    fs.mkdirSync(process.env.ARTIFACT_DIR, { recursive: true });
    await delay(600);
    await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, [engine, lang, view].join("-") + ".png"), animations: "disabled" });
  };
  await page.goto(base + "/");
  await page.locator("#providers").getByText("Local Demo", { exact: true }).first().waitFor();
  const nav = page.locator("#nav [data-view]:visible");
  assert.deepEqual(await nav.evaluateAll((ns) => ns.map((n) => n.dataset.view)), views);
  await shot("providers");

  // Save through the real Add provider sheet and check the result after a reload.
  await page.locator("#addProvider").click();
  await page.locator("#addSheet .row-head .custom").click();
  const ed = page.locator(".editor.new");
  await ed.getByPlaceholder(labels[lang][0], { exact: true }).fill("Demo Relay");
  await ed.locator(".base-url").first().fill(url.replace("/v1", "/relay/v1"));
  await ed.locator('input[type="password"]').first().fill("sk-second-fixture");
  await ed.locator(".add-models .detect-row input").fill("gpt-4o-mini");
  const saved = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/provider/save");
  await ed.locator(":scope > .bar").getByRole("button", { name: labels[lang][1], exact: true }).click();
  const response = await saved;
  if (!response.ok()) assert.fail("provider save: " + await response.text());
  await page.reload();
  await page.locator("#providers").getByText("Demo Relay", { exact: true }).first().waitFor();
  assert.match(cli("providers"), /Demo Relay/);
  assert.equal(fs.existsSync(path.join(temp, ".config", "magpie", "providers.json")), false);

  const api = "http://" + gateway + "/v1";
  const models = (await (await fetch(api + "/models")).json()).data.map((m) => m.id);
  assert.ok(models.includes("local-demo/gpt-4o-mini"));
  assert.ok(models.includes("group/demo"));
  for (const stream of [false, true]) {
    const r = await fetch(api + "/chat/completions", {
      method: "POST", headers: { "Content-Type": "application/json", Authorization: "Bearer magpie" },
      body: JSON.stringify({ model: stream ? "group/demo" : "local-demo/gpt-4o-mini", stream, messages: [{ role: "user", content: "test" }] }),
    });
    const data = await r.text();
    assert.equal(r.status, 200);
    assert.match(data, /local test response/);
    if (stream) assert.match(data, /\[DONE\]/);
  }
  assert.deepEqual(calls, [{ stream: false, model: "gpt-4o-mini" }, { stream: true, model: "gpt-4o-mini" }]);
  for (const v of views.slice(1)) {
    await page.locator('#nav [data-view="' + v + '"]').click();
    await page.waitForFunction((v) => view === v, v);
    await shot(v);
  }
  const refresh = page.locator("#usageReload");
  await refresh.waitFor();
  assert.doesNotMatch((await refresh.getAttribute("title")) || "", /Claude|\/usage/i);
  const refreshed = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/usage/quotas" && r.ok());
  await refresh.click();
  await refreshed;
  await page.locator("#prefs").click();
  await page.locator("#view-settings").waitFor();
  const tabs = page.locator("#setTabs [data-set]:not([hidden])");
  assert.deepEqual(await tabs.evaluateAll((ns) => ns.map((n) => n.dataset.set)),
    ["general", "usage", "network", "models", "privacy", "about"]);
  for (const v of ["agents", "library", "sessions", "artifacts", "plugins", "masking"]) {
    await page.evaluate((v) => show(v).then(() => {}), v);
    assert.equal(await page.evaluate(() => view), "providers", "old link " + v);
  }
  assert.deepEqual(errors, []);
}

for (const engine of process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"]) {
  for (const lang of process.env.LANGS ? process.env.LANGS.split(",") : Object.keys(labels)) {
    test(engine + " " + lang + " gateway-only release", {
      skip: binary ? false : "set MAGPIE_LITE_BIN to a built Lite executable", timeout: 90000,
    }, (t) => check(t, engine, lang));
  }
}
