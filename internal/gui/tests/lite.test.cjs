// Run against the release binary. No vendor, account, installed client or
// existing Magpie configuration is needed. See README.md.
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
const views = ["library", "providers", "routing", "groups", "gateway", "usage"];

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
    if (req.url === "/mcp" || req.url === "/updated") {
      if (req.method !== "POST") return res.writeHead(405).end();
      let data = "";
      for await (const c of req) data += c;
      const { method, params, id } = JSON.parse(data);
      if (id == null) return res.writeHead(202).end();
      const result = {
        initialize: { protocolVersion: params?.protocolVersion, capabilities: { tools: {} }, serverInfo: { name: "demo", version: "1" } },
        "tools/list": { tools: [{ name: "echo", description: "Echo", inputSchema: { type: "object", properties: { line: { type: "string" } } } }] },
        "tools/call": { content: [{ type: "text", text: params?.arguments?.line }] },
      }[method] || {};
      res.end(JSON.stringify({ jsonrpc: "2.0", id, result }));
      return;
    }
    if (req.url === "/v1/models") {
      res.end(JSON.stringify({ object: "list", data: [{ id: "gpt-4o-mini", object: "model" }] }));
      return;
    }
    if (req.url === "/direct/v1/messages" || req.url === "/direct/v1/responses") {
      let data = "";
      for await (const chunk of req) data += chunk;
      const key = req.url.endsWith("/messages") ? "sk-second-direct" : "sk-first-direct";
      if (req.headers.authorization !== "Bearer " + key || JSON.parse(data).model !== "fixture-model") {
        return res.writeHead(400).end("{}");
      }
      return res.end(JSON.stringify({ model: "fixture-model", direct: true }));
    }
    if (req.url !== "/v1/chat/completions" || !["Bearer sk-fixture", "Bearer sk-backup-fixture"].includes(req.headers.authorization)) {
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

// Keep all client paths in the disposable home. No installed client is run.
async function checkLibrary(page, gateway, temp, url, cli, shot) {
  const lib = page.locator("#view-library");
  const saveWith = async (button, action) => {
    const r = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/library/" + action);
    await button.click();
    const res = await r;
    assert.ok(res.ok(), action + " status " + res.status());
  };
  const request = (part, body = {}) => page.evaluate(([p, b]) => api("library/" + p, b), [part, body]);
  const cursor = path.join(temp, ".cursor"), conf = path.join(cursor, "mcp.json");
  const servers = () => JSON.parse(fs.readFileSync(conf, "utf-8")).mcpServers;
  const name = "lite-sample", agents = ["cursor"];
  const server = { name, transport: "http", url: url + "/mcp", agents };
  await request("servers/hub", { on: false });
  await lib.locator(".lib-empty button.action, .after-list > button").first().click();
  const editor = page.locator(".lib-editor").filter({ has: page.locator(".lib-serverhead") });
  await editor.locator('[data-seg="json"]').click();
  await editor.locator(".lib-json").fill(JSON.stringify({ mcpServers: { [name]: { url: server.url } } }));
  await saveWith(editor.locator(":scope > .bar .primary"), "servers/save");
  await editor.waitFor({ state: "hidden" });
  assert.equal(servers()[name]?.url, server.url);
  assert.match(cli("library", "mcp", "show", name), /lite-sample/);
  await lib.locator(".lib-server", { hasText: name }).first().waitFor();
  await shot("mcp");
  server.url = url + "/updated";
  await request("servers/save", { old: name, server });
  assert.equal(servers()[name]?.url, server.url);
  await request("servers/on", { name, on: false });
  assert.equal(servers()[name], undefined);
  await request("servers/on", { name, on: true });
  assert.equal(servers()[name]?.url, server.url);

  await request("servers/hub", { on: true });
  await request("servers/hub-tools", { on: true });
  const hub = Object.values(servers()).find((s) => s.url?.includes("/mcp/magpie/hub/cursor"));
  assert.ok(hub);
  async function rpc(method, params) {
    const r = await fetch("http://" + gateway + "/mcp/magpie/hub/cursor", {
      method: "POST", headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream", Authorization: "Bearer magpie" },
      body: JSON.stringify({ jsonrpc: "2.0", id: 1, method, params }), signal: AbortSignal.timeout(10000),
    });
    const body = await r.text();
    assert.equal(r.status, 200, body);
    const { result, error } = JSON.parse(body);
    assert.equal(error, undefined, body);
    return result;
  }
  const { tools } = await rpc("tools/list", {});
  const tool = tools.find((t) => t.name.endsWith("echo"));
  assert.ok(tool, JSON.stringify(tools));
  const result = await rpc("tools/call", { name: tool.name, arguments: { line: "tool verified" } });
  assert.equal(result.content[0].text, "tool verified");
  assert.ok(tools.some((t) => t.name === "run_code"));
  const code = 'return await tools[' + JSON.stringify(tool.name) + ']({line: "helper verified"});';
  const script = await rpc("tools/call", { name: "run_code", arguments: { code } });
  assert.ok(!script.isError, JSON.stringify(script));
  assert.match(script.content[0].text, /helper verified/);
  await page.waitForFunction(async (name) => {
    const a = await api("usage/mcp?period=7d");
    return a.servers.some((s) => s.name === name && s.calls > 0 && s.tools.some((t) => t.name === "echo" && t.calls > 0));
  }, name, { polling: 300 });
  await request("servers/hub-code", { on: false });
  const disabled = await rpc("tools/list", {});
  assert.ok(!disabled.tools.some((t) => t.name === "run_code"));
  await request("servers/remove", { name });
  await request("servers/hub", { on: false });
  assert.deepEqual(servers(), { untouched: { url: url + "/existing" } });

  const file = path.join(cursor, "skills", name, "SKILL.md");
  const read = () => fs.readFileSync(file, "utf8");
  const skillsTab = lib.locator('.lib-tabs [data-seg="skills"]');
  if (await skillsTab.isVisible()) await skillsTab.click();
  else await page.locator('.nav-sub[data-view="library"] .nav-s').nth(1).click();
  await lib.locator('.lib-tabs [data-seg="skills"].on').waitFor({ state: "attached" });
  await lib.locator('[data-lib="new-skill"]').click();
  const create = page.locator(".lib-editor.lib-newskill");
  await create.locator("input.mono").fill(name);
  await create.locator(".lib-newskilldesc").fill("Demo skill");
  await saveWith(create.locator(".bar .primary"), "skills/create");
  const reader = page.locator(".lib-reader.lib-skillfile");
  await reader.locator(".bar > button:not(.danger):visible").first().click();
  await reader.locator("textarea.lib-skilltext").waitFor();
  const was = read();
  assert.match(was, /Demo skill/);
  const text = was + "\nOnly for this fixture.\n";
  const area = reader.locator("textarea.lib-skilltext");
  assert.equal(await area.inputValue(), was);
  await area.fill(text);
  await saveWith(reader.locator(".bar .primary"), "skills/save");
  await reader.locator(".bar > button:not(.danger):visible").nth(1).click();
  await reader.waitFor({ state: "hidden" });
  assert.equal(read(), text);
  await lib.locator(".lib-skill", { hasText: name }).first().waitFor();
  await shot("skills");
  await request("skills/agents", { name, agents: [] });
  assert.ok(!fs.existsSync(file));
  await request("skills/agents", { name, agents });
  await request("all/sync");
  assert.equal(read(), text);
  await request("skills/remove", { name });
  assert.ok(!fs.existsSync(file));
  assert.deepEqual(servers(), { untouched: { url: url + "/existing" } });
}

// Only synthetic client homes are used. Read back each client's native
// configuration and exercise both destinations once the gateway is gone.
async function checkConnections(page, temp, url, gateway, shot) {
  const claude = path.join(temp, ".claude", "settings.json");
  const codex = path.join(temp, ".codex", "config.toml");
  const login = path.join(temp, ".codex", "auth.json");
  for (const file of [claude, codex]) fs.mkdirSync(path.dirname(file), { recursive: true });
  const original = { env: { OTHER: "preserve", ANTHROPIC_MODEL: "old-model" }, permissions: { allow: [] } };
  fs.writeFileSync(claude, JSON.stringify(original));
  fs.writeFileSync(codex, "# keep this\nmodel = 'old'\n[mcp_servers.demo]\ncommand = 'fixture'\n");
  fs.writeFileSync(login, "untouched");
  const read = (file) => fs.readFileSync(file, "utf8");
  const readTOML = () => JSON.parse(execFileSync("python3", ["-c",
    "import json,sys,tomllib;print(json.dumps(tomllib.loads(sys.stdin.read())))"], { input: read(codex), encoding: "utf8" }));
  const dialog = page.locator("#modal .client-connection");
  const ready = dialog.locator(".client-apply:enabled");
  const open = async (which) => {
    await page.locator("#connectClient").click();
    await ready.waitFor();
    if (which === "codex") {
      await dialog.locator('[data-seg="codex"]').click();
      await ready.waitFor();
    }
  };
  const save = async () => {
    const applied = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/client-connection" &&
      r.request().postDataJSON().action === "apply");
    await ready.click();
    assert.equal((await applied).status(), 204);
    await dialog.waitFor({ state: "hidden" });
  };
  const undo = async () => {
    await dialog.locator(".client-undo").click();
    await ready.waitFor();
    assert.equal(await dialog.locator(".client-target").count(), 0);
    await save();
  };
  const chooseKey = async () => {
    await dialog.locator(".client-key").click();
    await page.locator(".proto-menu .pm-item").nth(1).click();
    await ready.waitFor();
  };

  await page.locator(".row.provider", { hasText: "Direct Demo" }).first().click({ button: "right" });
  const connect = await page.evaluate(() => t("Connect client"));
  await page.locator(".row-menu").getByRole("menuitem", { name: connect, exact: true }).click();
  await ready.waitFor();
  assert.equal(await dialog.locator(".client-provider").textContent(), "Direct Demo");
  await chooseKey();
  assert.doesNotMatch(await dialog.textContent(), /sk-second-direct|sk-first-direct/);
  assert.deepEqual(JSON.parse(read(claude)), original);
  await shot("connection");
  await save();
  const env = JSON.parse(read(claude)).env;
  assert.equal(env.ANTHROPIC_BASE_URL, url);
  assert.equal(env.ANTHROPIC_MODEL, "fixture-model");
  assert.equal(env.ANTHROPIC_AUTH_TOKEN, "sk-second-direct");
  assert.equal(env.OTHER, "preserve");

  await open("claude");
  await dialog.locator('[data-seg="gateway"]').click();
  await ready.waitFor();
  await dialog.locator(".client-provider").click();
  const groups = await page.evaluate(() => t("Routing groups"));
  await page.locator(".proto-menu").getByText(groups, { exact: true }).click();
  await ready.waitFor();
  assert.match(await dialog.locator(".client-target").textContent(), /group\/demo/);
  await shot("connection-gateway");
  await save();
  const routed = JSON.parse(read(claude)).env;
  assert.equal(routed.ANTHROPIC_BASE_URL, "http://" + gateway);
  assert.equal(routed.ANTHROPIC_MODEL, "group/demo");
  assert.equal(routed.ANTHROPIC_AUTH_TOKEN, "magpie");
  await open("claude");
  await undo();
  assert.deepEqual(JSON.parse(read(claude)), original);

  await open("codex");
  await page.setViewportSize({ width: 420, height: 640 });
  assert.doesNotMatch(await page.locator("#status").textContent(), /Claude Code/);
  await shot("connection-narrow");
  assert.ok(await dialog.evaluate((e) => e.scrollWidth <= e.clientWidth + 1 &&
    e.querySelector(".ebody").scrollWidth <= e.querySelector(".ebody").clientWidth + 1));
  await save();
  await page.setViewportSize({ width: 1200, height: 806 });
  const written = readTOML();
  assert.equal(written.model_provider, "magpie_lite");
  assert.equal(written.model_providers.magpie_lite.base_url, url + "/v1");
  assert.equal(written.model_providers.magpie_lite.wire_api, "responses");
  assert.equal(written.model_providers.magpie_lite.experimental_bearer_token, "sk-first-direct");
  assert.equal(written.mcp_servers.demo.command, "fixture");
  await open("codex");
  await dialog.locator('[data-seg="gateway"]').click();
  await ready.waitFor();
  await save();
  assert.equal(readTOML().model_providers.magpie_lite.base_url, "http://" + gateway + "/v1");
  await open("codex");
  await page.setViewportSize({ width: 420, height: 640 });
  await shot("connection-managed-narrow");
  assert.ok(await dialog.locator(".bar").evaluate((e) => e.scrollWidth <= e.clientWidth + 1));
  await undo();
  await page.setViewportSize({ width: 1200, height: 806 });
  assert.deepEqual(readTOML(), { model: "old", mcp_servers: { demo: { command: "fixture" } } });
  assert.ok(read(codex).includes("# keep this"));
  assert.equal(read(login), "untouched");

  await open("claude");
  await chooseKey();
  await save();
  await open("codex");
  await save();
  return async () => {
    const cc = JSON.parse(read(claude)).env, cx = readTOML();
    const vendor = cx.model_providers[cx.model_provider];
    for (const [endpoint, model, token] of [
      [cc.ANTHROPIC_BASE_URL + "/v1/messages", cc.ANTHROPIC_MODEL, cc.ANTHROPIC_AUTH_TOKEN],
      [vendor.base_url + "/responses", cx.model, vendor.experimental_bearer_token],
    ]) {
      assert.equal(new URL(endpoint).origin, new URL(url).origin);
      const result = await fetch(endpoint, { method: "POST", headers: { Authorization: "Bearer " + token },
        body: JSON.stringify({ model }) });
      assert.deepEqual(await result.json(), { model: "fixture-model", direct: true });
    }
  };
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
  const web = await freeAddress();
  let gateway = await freeAddress();
  while (web === gateway) gateway = await freeAddress();
  const key = randomBytes(24).toString("hex");
  const config = path.join(temp, ".config", "magpie-lite");
  fs.mkdirSync(config, { recursive: true });
  fs.writeFileSync(path.join(config, "settings.json"), JSON.stringify({
    lang, theme: process.env.THEME || "light", gatewayMode: "off", noStats: true,
  }));
  fs.mkdirSync(path.join(temp, ".cursor"));
  fs.writeFileSync(path.join(temp, ".cursor/mcp.json"), JSON.stringify({
    mcpServers: { untouched: { url: new URL(url).origin + "/existing" } },
  }));
  const env = {
    HOME: temp, USERPROFILE: temp, XDG_CONFIG_HOME: path.dirname(config),
    XDG_CACHE_HOME: path.join(temp, ".cache"), XDG_DATA_HOME: path.join(temp, "data"),
    XDG_STATE_HOME: path.join(temp, "state"), PATH: "/usr/bin:/bin",
    MAGPIE_ADDR: gateway, MAGPIE_WEB_KEY: key, MAGPIE_NO_STATS: "1",
    HTTP_PROXY: "http://127.0.0.1:1", HTTPS_PROXY: "http://127.0.0.1:1", NO_PROXY: "127.0.0.1,localhost",
  };
  const cli = (...args) => execFileSync(binary, args, { cwd: temp, env, timeout: 15000, encoding: "utf8", stdio: "pipe" });
  for (const removed of ["plugins", "login", "sessions", "agents", "sync"]) {
    assert.throws(() => cli(removed), /command .* is not available in Magpie Lite/);
  }
  const direct = new URL(url).origin + "/direct";
  cli("provider", "add", "Direct Demo", "id=direct-demo", "anthropic=" + direct, "responses=" + direct + "/v1",
    "key=sk-first-direct", "models=fixture-model", "list=off");
  cli("provider", "keys", "direct-demo", "add", "sk-second-direct");
  cli("provider", "add", "Local Demo", "id=local-demo", "url=" + url, "key=sk-fixture", "models=gpt-4o-mini,gpt-4.1", "list=off");
  cli("provider", "keys", "local-demo", "add", "sk-backup-fixture");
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
  page.on("pageerror", (e) => { errors.push(e.message); console.error(e.stack); });
  page.on("console", (m) => { if (m.type() === "error") console.error(m.text().slice(0, 240)); });
  page.on("response", (r) => {
    if (r.status() >= 400) {
      errors.push(r.status() + " " + new URL(r.url()).pathname);
      console.error(errors.at(-1));
    }
  });
  await page.route("**/*", (r) => r.request().url().startsWith(base + "/") ? r.continue() : r.abort());
  // The offline fixture has no access to the upstream registry or icon CDN.
  await page.route("**/api/library/icon?*", (r) => r.fulfill({ contentType: "image/svg+xml", body: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8" fill="#888"/></svg>' }));
  await context.request.get(base + "/?k=" + key);
  // Exercise the authenticated server independently of visible navigation.
  for (const path of ["agents/cli", "importapps/discovery", "sessions", "davsync", "autobackup", "update", "artifacts", "plugins/builtin", "memory/stats", "library/plugin-tags", "login/usage"]) {
    const res = await context.request.get(base + "/api/" + path);
    assert.equal(res.status(), 404, "retired API still registered: " + path);
  }
  for (const path of ["backup/export", "update/using", "library/plugins/probe", "library/ctxmode/update", "update/check"]) {
    const res = await context.request.post(base + "/api/" + path, { data: {}, headers: { Origin: base } });
    assert.equal(res.status(), 404, "retired API still registered: " + path);
  }
  const shot = async (view) => {
    if (!process.env.ARTIFACT_DIR) return;
    fs.mkdirSync(process.env.ARTIFACT_DIR, { recursive: true });
    await delay(600);
    if (view === "skills" || view === "mcp") {
      // The editor scrolls the new entry into view. Show the page from the top.
      await page.mouse.move(0, 0);
      await page.locator("#view-library").evaluate((el) => el.scrollTop = 0);
      await page.waitForFunction(() => !document.querySelector("#status").textContent, null, { timeout: 18000 });
    }
    await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, [engine, lang, view].join("-") + ".png"), animations: "disabled" });
  };
  await page.goto(base + "/");
  await page.locator("#providers").getByText("Local Demo", { exact: true }).first().waitFor();
  const nav = page.locator("#nav [data-view]:visible");
  assert.deepEqual(await nav.evaluateAll((ns) => ns.map((n) => n.dataset.view)), views);
  await shot("providers");

  await page.evaluate(() => {
    const say = status;
    status = (...args) => { if (args[1] === "err") console.error(args[0]); return say(...args); };
  });
  await page.locator('#nav [data-view="library"]').click();
  const lib = page.locator('#view-library');
  await lib.locator(".lib-body").waitFor();
  const tabsInLibrary = lib.locator(".lib-tabs [data-seg]");
  assert.deepEqual(await tabsInLibrary.evaluateAll((ns) => ns.map((n) => n.dataset.seg)), ["mcp", "skills"]);
  await checkLibrary(page, gateway, temp, new URL(url).origin, cli, shot);
  await page.locator('#nav [data-view="providers"]').click();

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
  for (const v of views.slice(2)) {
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
  for (const v of ["agents", "sessions", "artifacts", "plugins", "masking"]) {
    await page.evaluate((v) => show(v).then(() => {}), v);
    assert.equal(await page.evaluate(() => view), "providers", "old link " + v);
  }
  // Reloading an open provider editor restores that editor. Open the
  // connection menu while Providers still has the foreground.
  const afterQuit = await checkConnections(page, temp, direct, gateway, shot).catch(async (err) => {
    await shot("connection-failed");
    throw err;
  });
  // Use the real editor and read back the saved order from a fresh process.
  const keys = () => cli("provider", "keys", "local-demo").trim().split("\n");
  assert.deepEqual(keys(), ["sk-fixture", "sk-backup-fixture"]);
  await page.locator(".row.provider", { hasText: "Local Demo" }).first().click();
  const second = page.locator(".editor .accts .acc[data-account-id]").nth(1);
  await second.focus();
  const sorted = page.waitForResponse((r) => new URL(r.url()).pathname === "/api/provider/arrange");
  await second.press("Alt+ArrowUp");
  assert.equal((await sorted).status(), 200);
  assert.deepEqual(keys(), ["sk-backup-fixture", "sk-fixture"]);
  assert.deepEqual(errors, []);
  await context.close();
  const exited = once(app, "exit");
  app.kill("SIGTERM");
  await exited;
  await afterQuit();
}

for (const engine of process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"]) {
  for (const lang of process.env.LANGS ? process.env.LANGS.split(",") : Object.keys(labels)) {
    test(engine + " " + lang + " Lite gateway and library", {
      skip: binary ? false : "set MAGPIE_LITE_BIN to a built Lite executable", timeout: 90000,
    }, (t) => check(t, engine, lang));
  }
}
