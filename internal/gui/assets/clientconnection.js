// Loaded only by Providers → Connect client. The web page sends identifiers,
// never a file name, URL, configuration fragment or unmasked credential.
function explain(code, client) {
  switch (code) {
    case "local-only": return t("Open Magpie Lite on this computer to change client settings.");
    case "format": return t("Check the client configuration file. Magpie Lite could not edit it safely.");
    case "reserved": return t("Codex already has a provider named magpie_lite. Rename it before connecting.");
    case "profile": return t("A client profile or cloud setting overrides this connection. Check the client settings first.");
    case "providers": return t("Check the providers file before connecting.");
    case "model": return t("Select an enabled provider with a model.");
    case "protocol": return client === "claude"
      ? t("Claude Code needs a Messages endpoint. Choose another provider or use the gateway.")
      : t("Codex needs a Responses endpoint. Choose another provider or use the gateway.");
    case "key": return t("Direct connections need an enabled API key.");
    case "key-model": return t("Choose a key that serves this model.");
    case "gateway-address": return t("Set a local gateway address before connecting.");
    case "gateway-key": return t("Check the local gateway key in Settings.");
    case "gateway-required": return t("This provider needs the gateway. Switch to Gateway to use it.");
    case "endpoint": return t("Use an HTTPS or localhost address without embedded credentials or query parameters.");
    case "read": return t("Cannot read the client configuration. Check permissions and symbolic links.");
    case "write": return t("Could not save the connection. Check file permissions and try again.");
    case "changed": return t("The client connection was edited outside Magpie Lite. Your changes have been kept.");
    case "backup": return t("The saved settings do not match this client file. Check the original file location.");
    case "stale": return t("The configuration changed. Review the new preview before applying.");
    default: return t("Could not load the connection. Try again.");
  }
}

let savedNotice = "";

export function openConnection(providerID) {
  // The last client's notice can still be over the buttons on a small
  // screen. Dismiss only this dialog's notice, leaving other errors alone.
  if (savedNotice && $("#status").textContent === savedNotice) status("");
  savedNotice = "";
  const ed = el("div", "editor framed client-connection");
  const head = el("div", "ehead"), body = el("div", "ebody");
  head.append(el("b", "", t("Connect client")));
  const bar = el("div", "bar");
  const undo = el("button", "text client-undo", t("Restore previous settings"));
  const cancel = el("button", "text", t("Cancel"));
  const apply = el("button", "text primary client-apply", t("Apply"));
  const retry = el("button", "text", t("Try again"));
  const message = el("div", "client-preview");
  message.setAttribute("role", "status");
  const clients = segs([["claude", "Claude Code"], ["codex", "Codex"]], "claude", (v) => load(v));
  clients.setAttribute("aria-label", t("Client"));
  const first = field(t("Client"), clients);
  bar.append(undo, el("span", "grow"), retry, cancel, apply);
  ed.append(head, body, bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");

  let generation = 0, data, client, mode, provider, model, key;
  const active = (id) => confirmAsk === ed && ed.isConnected && generation === id;
  const loading = () => {
    apply.disabled = true;
    retry.hidden = true;
    message.replaceChildren(el("span", "faint", t("Loading…")));
    return ++generation;
  };
  function error(code) {
    apply.disabled = true;
    retry.hidden = !["read", "write", "stale", "changed", "providers", "backup", "format", "invalid", "gateway-key"].includes(code);
    message.replaceChildren(el("span", "client-problem", explain(code, client)));
  }

  // Choices and previews can complete out of order when moving quickly
  // between clients or models. Only the last selection can enable Apply.
  async function load(which) {
    client = which;
    const id = loading();
    undo.hidden = true;
    apply.textContent = t("Apply");
    body.replaceChildren(...first, message);
    try {
      const result = await api("client-connection", { action: "list", client });
      if (!active(id)) return;
      data = result;
      const current = data.current;
      mode = current?.mode || "direct";
      model = current?.model || "";
      const selected = data.models.find((m) => m.id === model);
      provider = providerID || (selected ? selected.provider || "" : null);
      key = current?.keyID || "";
      draw();
    } catch (e) { if (active(id)) error(e.message); }
  }

  function pick(label, cls, options, value, select, search = "") {
    const b = el("button", "sess-pick set client-" + cls);
    b.setAttribute("aria-haspopup", "menu");
    const name = options.find((o) => o.v === value).name;
    b.setAttribute("aria-label", t(label) + " · " + name);
    b.append(el("span", "", name), svg(CHEV, 11, 1.6));
    b.onclick = (e) => {
      e.stopPropagation();
      if (b.classList.contains("open")) return closeProtoMenu();
      openProtoMenu(b, options, value, (v) => {
        select(v);
        draw();
        body.querySelector(".client-" + cls)?.focus(NO_SCROLL);
      }, label, "", "left", false, options.length > 7 ? search : "");
    };
    body.append(...field(t(label), b));
  }

  function draw() {
    const id = loading();
    const restoring = mode === "restore";
    undo.hidden = !data.current || data.changed || restoring;
    apply.textContent = restoring ? t("Restore") : t("Apply");
    body.replaceChildren(...first);
    if (data.current) {
      const current = data.current.mode === "direct" ? t("Direct") : t("Gateway");
      body.append(el("p", "lib-confirm client-current", t("Current connection · {mode} · {model}", { mode: current, model: data.current.model })));
    }
    if (data.changed) {
      body.append(message);
      return error("changed");
    }
    const selection = { client, mode };
    if (restoring) {
      body.append(el("p", "lib-confirm", t("Restore the model and connection settings from before the first change. Keep other edits, including MCP servers.")));
    } else {
      const direct = mode === "direct";
      const modes = segs([["direct", t("Direct")], ["gateway", t("Gateway")]], mode, (v) => {
        if (mode === v) return;
        mode = v;
        draw();
        body.querySelector(".client-mode .on")?.focus(NO_SCROLL);
      });
      modes.classList.add("client-mode");
      modes.setAttribute("aria-label", t("Connection"));
      body.append(...field(t("Connection"), modes, direct
        ? t("The API key is saved as plain text in the client file. You can quit Magpie Lite. Routing and usage tracking are off.")
        : t("Keep Magpie Lite running for routing, failover and usage tracking. The client uses the local gateway key.")));
      const models = data.models.filter((m) => !direct || !m.group);
      const sources = new Map();
      for (const m of models) {
        const v = m.provider || "";
        if (!sources.has(v)) sources.set(v, { v, name: m.group ? t("Routing groups") : m.label || v, literalName: true });
      }
      if (!sources.size || (providerID && provider === providerID && !sources.has(provider))) {
        body.append(message);
        return error(data.unavailable ? "providers" : "model");
      }
      if (!sources.has(provider)) provider = models[0].provider || "";
      pick("Provider", "provider", [...sources.values()], provider, (v) => { provider = v; model = key = ""; }, "Find a provider");
      const group = models.filter((m) => (m.provider || "") === provider);
      if (!group.some((m) => m.id === model)) model = group[0].id;
      const opts = group.map((m) => ({ v: m.id, name: m.name || m.id, literalName: true, find: m.id, note: m.name && m.name !== m.id ? m.id : "" }));
      pick("Model", "model", opts, model, (v) => { model = v; }, "Search models");
      selection.model = model;
      if (direct) {
        const keys = data.keys[provider] || [];
        if (!keys.length) { body.append(message); return error("key"); }
        if (!keys.some((k) => k.id === key)) key = keys[0].id;
        pick("API key", "key", keys.map((k) => ({ v: k.id, name: [k.name, k.masked].filter(Boolean).join(" · "), literalName: true })), key, (v) => { key = v; });
        selection.keyID = key;
      }
    }
    body.append(message);
    preview(id, selection);
  }

  async function preview(id, selection) {
    try {
      const p = await api("client-connection", { action: "preview", ...selection });
      if (!active(id)) return;
      message.replaceChildren(el("span", "", p.create ? t("Create {file}", { file: p.file }) : p.file));
      if (p.base) message.append(el("span", "mono client-target", p.base + " · " + p.model));
      apply.disabled = false;
      apply.onclick = () => save(id, selection, p.revision);
    } catch (e) { if (active(id)) error(e.message); }
  }

  async function save(id, selection, revision) {
    if (!active(id)) return;
    ++generation;
    body.inert = true;
    undo.disabled = cancel.disabled = apply.disabled = true;
    apply.textContent = t("Saving…");
    const label = client === "claude" ? "Claude Code" : "Codex";
    try {
      await api("client-connection", { action: "apply", ...selection, revision });
      if (confirmAsk === ed) closeConfirmAsk();
      savedNotice = t("Settings saved. Restart {client} to use them.", { client: label });
      status(savedNotice);
    } catch (e) {
      if (confirmAsk !== ed) return status(explain(e.message, client), "err");
      body.inert = false;
      undo.disabled = cancel.disabled = false;
      apply.textContent = mode === "restore" ? t("Restore") : t("Apply");
      error(e.message);
      retry.hidden = false;
    }
  }
  cancel.onclick = cancelAsk;
  undo.onclick = () => { mode = "restore"; draw(); cancel.focus(NO_SCROLL); };
  retry.onclick = () => load(client);
  load("claude");
  clients.querySelector(".on").focus(NO_SCROLL);
}
