"use strict"
const $ = (id) => document.getElementById(id)
const paths = {
  copy: '<rect x="8" y="8" width="13" height="13" rx="3"/><path d="M15 5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2"/>',
  key: '<circle cx="8" cy="15" r="5"/><path d="m12 12 9-9m-4 4 3 3m-1-5 2 2"/>',
  terminal: '<rect x="2" y="4" width="20" height="16" rx="3"/><path d="m6 9 3 3-3 3m6 0h5"/>',
  moon: '<path d="M20.8 14a9 9 0 0 1-11-11A9.2 9.2 0 1 0 20.8 14Z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.4 1.4m11.2 11.2L19 19M5 19l1.4-1.4M17.6 6.4 19 5"/>',
  github:
    '<path d="M8 21v-3c-4 1.3-4-2-5-2.5M16 21v-3.5c0-1-.25-1.5-1-2 3-.5 5.5-1.8 5.5-6.1a5 5 0 0 0-1.4-3.5c.2-1 .4-2-.2-3.5-1.6 0-3.3.9-4.2 1.5a14 14 0 0 0-5.5 0C8.4 3.3 6.8 2.4 5 2.4c-.6 1.5-.4 2.5-.2 3.5a5.2 5.2 0 0 0-1.4 3.5c0 4.3 2.6 5.6 5.6 6.1-.8.6-1 1-1 2V21"/>',
  activity: '<path d="M2 12h5l3-9 4 18 3-9h5"/>',
  layers: '<path d="M2 7 12 2l10 5-10 5L2 7Zm0 5 10 5 10-5M2 17l10 5 10-5"/>',
  checkcircle: '<circle cx="12" cy="12" r="9.5"/><path d="m8 12 3 3 5-6"/>',
  server:
    '<rect x="3" y="3" width="18" height="7" rx="2"/><rect x="3" y="14" width="18" height="7" rx="2"/><path d="M7 6.5h1m-1 11h1"/>',
  route:
    '<circle cx="6" cy="6" r="3"/><circle cx="18" cy="18" r="3"/><path d="M9 6h8a3 3 0 0 1 0 6H7a3 3 0 0 0 0 6h8"/>',
  link: '<path d="M10 13a4.5 4.5 0 0 0 7 .5l3-3a4.6 4.6 0 0 0-6.5-6.5L12 5.5m2 5.5a4.5 4.5 0 0 0-7-.5l-3 3A4.6 4.6 0 0 0 10.5 20l1.5-1.5"/>',
  list: '<path d="M8 5h13M8 12h13M8 19h13M3 5h.5M3 12h.5M3 19h.5"/>',
  plus: '<path d="M5 12h14M12 5v14"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  edit: '<path d="m4 16 13-13 4 4L8 20l-5 1 1-5ZM14 6l4 4"/>',
  lock: '<rect x="5" y="10" width="14" height="11" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3m-4 5v2"/>',
  arrow: '<path d="M4 12h16m-6-6 6 6-6 6"/>',
  right: '<path d="m9 6 6 6-6 6"/>',
  play: '<path d="M6 4v16l14-8Z"/>',
  refresh: '<path d="M3 10a9 9 0 0 1 16-4l2 3m0-6v6h-6M21 14a9 9 0 0 1-16 4l-2-3m0 6v-6h6"/>',
  openai: Array.from(
    { length: 6 },
    (_, i) =>
      `<path transform="rotate(${60 * i} 12 12)" d="M12 8.2 8.8 10v5.6L6 14a5.7 5.7 0 0 1 6-9.8L15.4 6" stroke-width="1.25"/>`,
  ).join(""),
  anthropic:
    '<path fill="currentColor" stroke="none" d="m2 20 6-16h4l6 16h-3.7L13 16H7l-1.3 4Zm6-7h4l-2-5.8ZM14 4h3.6l6 16H20Z"/>',
  gemini:
    '<path fill="currentColor" stroke="none" d="M12 0c1.2 7 5 10.9 12 12-7 1.2-10.8 5-12 12C10.9 17 7 13.2 0 12 7 10.9 10.8 7 12 0Z"/>',
  deepseek:
    '<path fill="currentColor" stroke="none" d="M1 10c4-5 8-5 13 0 2 2 3 2 4 1-1-3 1-6 5-6-1 1-1 3-1 4 .4 1.4 1.3 2 2 3-1 .7-2.8 1.3-4.6 1C16 20 8 22 4 16L0 11l6 4c4 2 7 1 8 0-6-1-6-8-13-5Z"/><circle fill="white" stroke="none" cx="8" cy="10" r="1"/>',
  ollama:
    '<path d="M6 12 5 4q0-5 4 1l1 3h4l1-3q4-6 4-1l-1 8q4 3 1 7-7 6-14 0-3-4 1-7Z" stroke-width="1.5"/><path d="M9 14v.3m6-.3v.3M10 18q2-3 4 0m-2-1v2" stroke-width="1.6"/>',
  custom: '<path d="M8 8V3m8 5V3M5 8h14v3a7 7 0 0 1-14 0ZM12 18v4"/>',
}
const icon = (name) =>
  `<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">${paths[name]}</svg>`
const esc = (str) =>
  String(str ?? "").replace(
    /[&<>"']/g,
    (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[ch],
  )
const option = (v, label, current) =>
  `<option value="${esc(v)}" ${current === v ? "selected" : ""}>${esc(label)}</option>`
const button = (symbol, label, action, data = "") =>
  `<button type="button" class="icon-btn" aria-label="${esc(label)}" title="${esc(label)}" data-action="${action}" ${data}>${icon(symbol)}</button>`
const presets = {
  openai: { name: "OpenAI", protocol: "openai", url: "https://api.openai.com/v1" },
  anthropic: { name: "Anthropic", protocol: "anthropic", url: "https://api.anthropic.com/v1" },
  gemini: { name: "Gemini", protocol: "gemini", url: "https://generativelanguage.googleapis.com/v1beta" },
  deepseek: { name: "DeepSeek", protocol: "chat", url: "https://api.deepseek.com/v1" },
  ollama: { name: "Ollama", protocol: "chat", url: "http://127.0.0.1:11434/v1" },
  custom: { name: "自定义接口", protocol: "chat", url: "" },
}
const protocols = {
  openai: "Chat + Responses",
  chat: "Chat Completions",
  responses: "Responses",
  anthropic: "Messages",
  gemini: "Gemini",
}
const host = location.origin
const number = (n) => n.toLocaleString("zh-CN")
const compact = (n) =>
  n < 1000000
    ? number(n)
    : new Intl.NumberFormat("en", { notation: "compact", maximumFractionDigits: 1 }).format(n)
let cfg,
  stats,
  tab = "providers",
  timer,
  notice,
  revisionAtOpen
let admin = sessionStorage.getItem("ml-auth") || ""
function readLink() {
  if (!location.hash) return
  try {
    admin = decodeURIComponent(location.hash.slice(1))
  } catch {
    admin = ""
  }
  history.replaceState(null, "", location.pathname)
}
readLink()
window.addEventListener("hashchange", () => {
  if (!location.hash) return
  readLink()
  start()
})

function setTheme(dark) {
  document.documentElement.classList.toggle("dark", dark)
  $("theme").innerHTML = icon(dark ? "sun" : "moon")
}
setTheme(
  (localStorage.getItem("ml-theme") ||
    (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light")) === "dark",
)
$("theme").onclick = () => {
  const dark = !document.documentElement.classList.contains("dark")
  localStorage.setItem("ml-theme", dark ? "dark" : "light")
  setTheme(dark)
}
$("github").innerHTML = icon("github")
document.querySelectorAll("[data-icon]").forEach((el) => (el.innerHTML = icon(el.dataset.icon)))
$("copy-url").innerHTML = esc(host + "/v1") + icon("copy")
function toast(msg) {
  clearTimeout(notice)
  const el = $("toast")
  const parent = $("dialog").open ? $("dialog") : document.body
  parent.append(el)
  el.textContent = msg
  el.hidden = false
  notice = setTimeout(() => (el.hidden = true), 2400)
}
async function copy(s, msg = "已复制") {
  try {
    await navigator.clipboard.writeText(s)
    toast(msg)
  } catch {
    window.prompt("请手动复制", s)
  }
}
function showError(err) {
  if ($("dialog").open && $("form-error")) $("form-error").textContent = err.message
  else toast(err.message)
}
async function busy(btn, fn) {
  if (btn.disabled) return
  btn.disabled = true
  try {
    return await fn()
  } catch (e) {
    showError(e)
  } finally {
    btn.disabled = false
  }
}
function lock(message = "") {
  clearInterval(timer)
  sessionStorage.removeItem("ml-auth")
  admin = ""
  $("dialog").close()
  $("login").hidden = false
  $("app").hidden = $("connect").hidden = $("status").hidden = true
  $("auth-error").textContent = message
}
async function api(path, body, method = body ? "POST" : "GET") {
  let res
  try {
    res = await fetch("/api/" + path, {
      method,
      headers: { "X-Magpie-Admin": admin, "Content-Type": "application/json" },
      body: body ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw Error("无法连接网关，请检查本地服务")
  }
  if (res.status === 204) return null
  const data = await res.json()
  if (res.status === 401) lock(data.error)
  if (!res.ok) throw Error(data.error || "操作失败")
  return data
}
async function key() {
  return (await api("key")).key
}
$("copy-url").onclick = () => copy(host + "/v1", "已复制网关地址")
$("copy-key").onclick = () => busy($("copy-key"), async () => copy(await key(), "已复制网关密钥"))
function online(yes) {
  $("status").textContent = yes ? "网关在线" : "连接中断"
  $("status").classList.toggle("off", !yes)
}
function metrics(s) {
  if (stats && s.since === stats.since && s.requests < stats.requests) return
  stats = s
  $("requests").textContent = compact(s.requests)
  $("requests").title = "从 " + new Date(s.since).toLocaleString() + " 开始统计"
  $("tokens").textContent = compact(s.input + s.output)
  $("tokens").title = `输入 ${number(s.input)} · 输出 ${number(s.output)}`
  $("success").textContent = s.requests
    ? Number((((s.requests - s.failed) * 100) / s.requests).toFixed(1)) + "%"
    : "—"
  $("success").title = `成功 ${number(s.requests - s.failed)} · 失败 ${number(s.failed)}`
  if (tab === "logs") render()
}
async function load() {
  const data = await api("state")
  cfg = data.config
  $("login").hidden = true
  $("app").hidden = $("connect").hidden = $("status").hidden = false
  $("version").textContent = "Magpie Lite " + data.version
  sessionStorage.setItem("ml-auth", admin)
  online(true)
  metrics(data.stats)
  render()
}
async function refresh() {
  if (document.hidden || !admin) return
  try {
    metrics(await api("stats"))
    online(true)
  } catch {
    online(false)
  }
}
async function start() {
  if (!admin) {
    lock()
    return
  }
  try {
    await load()
    clearInterval(timer)
    timer = setInterval(refresh, 8000)
  } catch (e) {
    lock(e.message)
  }
}
$("auth-form").onsubmit = (e) => {
  e.preventDefault()
  admin = $("admin").value.trim().split("#").pop()
  $("admin").value = ""
  start()
}
document.addEventListener("visibilitychange", refresh)

function presetFor(p) {
  return (
    Object.keys(presets).find(
      (k) => presets[k].url && new URL(presets[k].url).host === new URL(p.baseURL).host,
    ) || "custom"
  )
}
function logo(id) {
  return `<span class="logo ${id}">${icon(id)}</span>`
}
function actions(kind, i, disabled = false) {
  return `<div class="actions">
        ${button("play", kind === "provider" ? "查看和测试模型" : "测试别名", "test-" + kind, `data-index="${i}" ${disabled ? "disabled" : ""}`)}
        ${button("edit", kind === "provider" ? "编辑供应商" : "编辑别名", "edit-" + kind, `data-index="${i}"`)}
    </div>`
}
function providerList() {
  if (!cfg.providers.length)
    return `<section class="empty panel">
        <div class="birdline"><span class="branch"></span><img class="bird" src="/bird.svg" alt=""><span class="branch"></span></div>
        <h2>连接第一个供应商</h2>
        <p>选择预设或填写自定义接口，所有模型都能通过同一个网关调用。</p>
        <div class="presets">${Object.entries(presets)
          .map(
            ([k, p]) =>
              `<button class="preset" data-preset="${k}">${logo(k)}${p.name}${icon("right")}</button>`,
          )
          .join("")}</div>
    </section>`
  return `<section class="panel table">
    <div class="item head"><span>供应商</span><span>上游协议</span><span>模型 · 点击复制 ID</span><span class="center">启用</span><span>操作</span></div>
    ${cfg.providers
      .map(
        (p, i) => `<div class="item ${p.disabled ? "disabled" : ""}">
        <div class="provider-info">${logo(presetFor(p))}<div>
            <span class="title ellipsis" title="${esc(p.name)}">${esc(p.name)}</span>
            <span class="muted ellipsis" title="${esc(p.baseURL)}">${esc(new URL(p.baseURL).host)}</span>
        </div></div>
        <div class="proto">${protocols[p.protocol]}</div>
        <div class="models">${p.models
          .slice(0, 2)
          .map(
            (m) =>
              `<button class="chip ellipsis" data-copy="${esc(p.id + "/" + m)}" title="复制 ${esc(p.id + "/" + m)}">${esc(m)}</button>`,
          )
          .join("")}
        ${p.models.length > 2 ? `<button class="chip" data-action="test-provider" data-index="${i}" title="查看全部模型">+${p.models.length - 2}</button>` : ""}</div>
        <button role="switch" aria-checked="${!p.disabled}" aria-label="${esc(p.name)} 启用状态" class="switch" data-action="toggle" data-index="${i}"></button>
        ${actions("provider", i)}
    </div>`,
      )
      .join("")}</section>`
}
function isOn(name) {
  return cfg.providers.some((p) => name.startsWith(p.id + "/") && !p.disabled)
}
function empty(symbol, title, text) {
  return `<section class="panel empty compact"><div class="glyph">${icon(symbol)}</div><h2>${title}</h2><p>${text}</p></section>`
}
function routeList() {
  if (!cfg.routes.length)
    return empty(
      "route",
      "给模型一个固定的名字",
      cfg.providers.length
        ? "例如把 daily 指向常用模型。随时更换目标或添加备用模型，客户端配置保持不变。"
        : "先添加供应商，再设置一个固定的模型名称，随时切换主模型和备用模型。",
    )
  return `<section class="panel table"><div class="item route-item head"><span>别名 · 点击复制</span><span>调用顺序</span><span>操作</span></div>
        ${cfg.routes
          .map(
            (r, i) => `<div class="item route-item">
        <button class="route-id" title="复制 ${esc(r.name)}" data-copy="${esc(r.name)}"><span class="ellipsis">${esc(r.name)}</span>${icon("copy")}</button>
        <div class="chain">${r.targets.map((t) => `<code class="${isOn(t) ? "" : "skip"}" title="${isOn(t) ? "" : "已停用"}">${esc(t)}</code>`).join(icon("arrow"))}</div>
        ${actions("route", i, !r.targets.some(isOn))}
        </div>`,
          )
          .join("")}</section>`
}
function duration(ms) {
  return ms < 1000 ? ms + " ms" : (ms / 1000).toFixed(2) + " s"
}
function logs() {
  if (!stats.recent.length)
    return empty(
      "activity",
      "还没有请求",
      "调用任一模型后，这里会显示请求状态、路由和用量。不会记录提示词或回复。",
    )
  return `<div class="muted-row"><span>最近 ${stats.recent.length} 条 · 仅保留在内存中</span><span>输入 ${number(stats.input)} · 输出 ${number(stats.output)} Token</span></div>
    <div class="panel records"><table><thead><tr><th>时间</th><th>模型 / 实际路由</th><th>协议</th><th>状态</th><th>耗时</th><th>输入 / 输出</th></tr></thead>
    <tbody>${stats.recent
      .map(
        (c) => `<tr>
        <td title="${new Date(c.time).toLocaleString()}">${new Date(c.time).toLocaleTimeString("zh-CN", { hour12: false })}</td>
        <td><code class="ellipsis" title="${esc(c.model)}">${esc(c.model)}</code>${c.model === c.target ? "" : `<small class="ellipsis" title="${esc(c.target)}">→ ${esc(c.target)}${c.attempts > 1 ? ` · 第 ${c.attempts} 次尝试` : ""}</small>`}</td>
        <td>${protocols[c.from]}${c.from === c.to ? "" : ` → ${protocols[c.to]}`}${c.stream ? " <small>SSE</small>" : ""}</td>
        <td><span class="badge ${c.status >= 400 ? "bad" : ""}">${c.status}</span></td><td>${duration(c.ms)}</td>
        <td>${c.input + c.output ? number(c.input) + " / " + number(c.output) : "—"}</td>
    </tr>`,
      )
      .join("")}</tbody></table></div>`
}
function render() {
  $("p-count").textContent = cfg.providers.length
  $("r-count").textContent = cfg.routes.length
  document
    .querySelectorAll("[data-tab]")
    .forEach((el) => el.setAttribute("aria-current", el.dataset.tab === tab ? "page" : "false"))
  const log = tab === "logs"
  const addProvider = tab === "providers" || !cfg.providers.length
  $("add").className = log ? "btn" : "btn primary"
  $("add").innerHTML = log
    ? icon("refresh") + "刷新"
    : icon("plus") + (addProvider ? "添加供应商" : "新建别名")
  $("content").innerHTML = log ? logs() : tab === "providers" ? providerList() : routeList()
}
function openDialog(title, html) {
  revisionAtOpen = cfg.revision
  $("dialog-title").textContent = title
  $("dialog-body").innerHTML = html
  $("dialog").showModal()
  $("dialog").scrollTop = 0
}
function closeDialog() {
  $("dialog").close()
}
$("close").onclick = closeDialog
$("dialog").addEventListener("close", () => {
  if (!$("dialog").open) {
    $("dialog-body").replaceChildren()
    if ($("toast").parentElement === $("dialog")) {
      $("toast").hidden = true
      document.body.append($("toast"))
    }
  }
})
function foot(type, label, editing) {
  return `<div class="error" id="form-error" role="alert"></div><div class="foot">
        ${editing ? `<button type="button" id="remove" class="text-btn red">删除${type}</button>` : ""}
        <button type="button" class="btn" data-action="cancel">取消</button>
        <button class="btn primary" type="submit" id="submit">${label}</button></div>`
}
async function save(next, message) {
  await api("config", next, "PUT")
  await load()
  closeDialog()
  toast(message)
}
function editData() {
  if (cfg.revision !== revisionAtOpen) throw Error("配置已更新，请重新打开编辑器")
  return structuredClone(cfg)
}
function removeItem(kind, index, label) {
  const name = kind === "providers" ? "供应商" : "别名"
  openDialog(
    "删除" + name,
    `<p>确认删除「${esc(label)}」？${kind === "providers" ? "已保存的密钥和模型会一并删除。" : "使用这个名称的客户端将无法继续调用。"}</p>
        <div class="error" id="form-error" role="alert"></div>
        <div class="foot"><button class="btn" data-action="cancel">取消</button><button class="btn danger" id="confirm-remove">确认删除</button></div>`,
  )
  $("confirm-remove").onclick = (e) =>
    busy(e.currentTarget, async () => {
      const next = editData()
      next[kind].splice(index, 1)
      await save(next, "已删除" + name)
    })
}

function uniqueID(base) {
  if (!cfg.providers.some((p) => p.id === base)) return base
  let n = 2
  while (cfg.providers.some((p) => p.id === base + "-" + n)) n++
  return base + "-" + n
}
function splitIDs(s) {
  return [
    ...new Set(
      s
        .trim()
        .split(/[\s,，]+/u)
        .filter(Boolean),
    ),
  ]
}
function providerEditor(preset = "custom", index = -1) {
  const p = cfg.providers[index]
  if (p) preset = presetFor(p)
  openDialog(
    p ? "编辑供应商" : "添加供应商",
    `<form id="provider-form">
    <div class="row">
        ${
          p
            ? ""
            : `<label class="field"><span class="label">预设</span><select id="preset">${Object.entries(
                presets,
              )
                .map(([v, a]) => option(v, a.name, preset))
                .join("")}</select></label>`
        }
        <label class="field"><span class="label">上游协议</span><select id="protocol">${Object.entries(
          protocols,
        )
          .map(([v, n]) => option(v, n, p?.protocol))
          .join("")}</select></label>
    </div>
    <div class="row">
        <label class="field"><span class="label">显示名称</span><input id="name" placeholder="例如 工作账号" maxlength="50" value="${esc(p?.name)}"></label>
        <label class="field"><span class="label">标识 <span class="muted">模型前缀</span></span><input id="id" required maxlength="40" autocomplete="off" spellcheck="false" placeholder="如 work" value="${esc(p?.id)}" ${p ? "readonly" : ""}></label>
    </div>
    <label class="field"><span class="label">API 根地址</span><input id="base" type="url" required autocomplete="off" spellcheck="false" placeholder="https://api.example.com/v1" value="${esc(p?.baseURL)}"></label>
    <label class="field"><span class="label">API Key <span class="muted">${p?.keepKey ? "已保存 · 留空保持不变" : "本地模型可留空"}</span></span>
        <input id="secret" type="password" spellcheck="false" autocomplete="new-password" placeholder="${p?.keepKey ? "••••••••••••••••" : "仅保存在本机的配置文件"}"></label>
    ${p?.keepKey ? '<label class="row field helper"><input id="clear" type="checkbox">清除已保存的密钥</label>' : ""}
    <div class="field"><div class="title-row"><label for="models">模型 ID</label><button type="button" class="text-btn" id="discover">获取模型列表</button></div>
        <textarea id="models" rows="3" class="mono" spellcheck="false" placeholder="每行一个，或用逗号分隔">${esc(p?.models.join("\n"))}</textarea>
        <div id="model-preview" class="helper"></div><div id="picker" hidden class="picker"></div>
    </div>
    ${foot("供应商", p ? "保存更改" : "添加供应商", !!p)}
    </form>`,
  )
  const form = $("provider-form")
  const updateHint = () => {
    const list = splitIDs($("models").value)
    const id = $("id").value.trim() || "provider"
    $("model-preview").textContent = list.length
      ? `已选 ${list.length} 个 · 调用示例 ${id}/${list[0]}`
      : "可以手动输入，也可以从供应商获取列表。"
  }
  function pick() {
    const k = $("preset").value
    const a = presets[k]
    $("protocol").value = a.protocol
    $("name").value = k === "custom" ? "" : a.name
    $("base").value = a.url
    $("id").value = k === "custom" ? "" : uniqueID(k)
    $("models").value = ""
    $("secret").value = ""
    $("picker").hidden = true
    updateHint()
  }
  if (!p) {
    $("preset").onchange = pick
    pick()
    let edited = preset !== "custom"
    $("id").oninput = () => {
      edited = true
      updateHint()
    }
    $("name").oninput = () => {
      if (edited) return
      const id = $("name")
        .value.toLowerCase()
        .replace(/[^a-z0-9]+/g, "-")
        .replace(/^-|-$/g, "")
        .slice(0, 35)
      if (id) $("id").value = uniqueID(id)
    }
  } else {
    $("remove").onclick = () => removeItem("providers", index, p.name)
    if (p.keepKey)
      $("clear").onchange = () => {
        $("secret").disabled = $("clear").checked
        $("secret").value = ""
      }
  }
  updateHint()
  $("models").oninput = updateHint
  const read = () => {
    const key = $("secret").value.trim()
    return {
      id: $("id").value.trim(),
      name: $("name").value.trim(),
      protocol: $("protocol").value,
      baseURL: $("base").value.trim(),
      key,
      keepKey: !!p?.keepKey && !key && !$("clear")?.checked,
      disabled: !!p?.disabled,
      models: splitIDs($("models").value),
    }
  }
  let seq = 0
  for (const id of ["base", "secret", "protocol", "preset", "clear"]) {
    $(id)?.addEventListener("input", () => {
      seq++
      $("picker").hidden = true
      $("form-error").textContent = ""
    })
  }
  $("discover").onclick = (e) => {
    if (!form.reportValidity()) return
    const btn = e.currentTarget
    const stamp = ++seq
    $("form-error").textContent = ""
    busy(btn, async () => {
      btn.textContent = "获取中…"
      try {
        const data = await api("discover", read())
        if (form.isConnected && seq === stamp) modelPicker(data.models, updateHint)
      } finally {
        btn.textContent = "获取模型列表"
      }
    })
  }
  form.onsubmit = (e) => {
    e.preventDefault()
    busy($("submit"), async () => {
      const data = read()
      const next = editData()
      if (p) next.providers[index] = data
      else next.providers.push(data)
      await save(next, p ? "供应商已更新" : "供应商已添加")
    })
  }
  if (!p) $(preset === "custom" ? "name" : preset === "ollama" ? "models" : "secret").focus()
}
function modelPicker(models, update) {
  const area = $("picker")
  area.hidden = false
  area.innerHTML = `<input id="filter" type="search" placeholder="搜索 ${models.length} 个模型" aria-label="搜索模型">
    <div class="options" id="options"></div><div class="row"><span id="matched" class="muted"></span><button type="button" class="text-btn" id="done">完成选择</button></div>`
  function show() {
    const selected = new Set(splitIDs($("models").value))
    const q = $("filter").value.toLowerCase()
    const list = models.filter((m) => m.toLowerCase().includes(q))
    $("options").innerHTML = list
      .slice(0, 120)
      .map(
        (m) =>
          `<label><input type="checkbox" value="${esc(m)}" ${selected.has(m) ? "checked" : ""}><span class="mono">${esc(m)}</span></label>`,
      )
      .join("")
    $("matched").textContent = list.length > 120 ? "仅展示前 120 个，请搜索" : `匹配 ${list.length} 个`
  }
  $("filter").oninput = show
  $("filter").onkeydown = (e) => {
    if (e.key === "Enter") e.preventDefault()
  }
  $("options").onchange = (e) => {
    const selected = new Set(splitIDs($("models").value))
    if (e.target.checked) selected.add(e.target.value)
    else selected.delete(e.target.value)
    $("models").value = Array.from(selected).join("\n")
    update()
  }
  $("models").oninput = () => {
    update()
    show()
  }
  $("done").onclick = () => (area.hidden = true)
  show()
  $("filter").focus()
  area.scrollIntoView({ block: "nearest" })
}
function targets(includeDisabled = false) {
  return cfg.providers
    .filter((p) => includeDisabled || !p.disabled)
    .flatMap((p) => p.models.map((m) => p.id + "/" + m))
}
function routeEditor(index = -1) {
  const route = cfg.routes[index]
  const ids = targets(true)
  openDialog(
    route ? "编辑模型别名" : "新建模型别名",
    `<form id="route-form">
        <label class="field"><span class="label">别名</span><input id="alias" required placeholder="例如 daily" autocomplete="off" spellcheck="false" value="${esc(route?.name)}" maxlength="100"></label>
        <div class="label">调用顺序</div><div id="chain"></div>
        <button class="text-btn" type="button" id="backup">＋ 添加备用模型</button>
        <div class="hint">按顺序尝试，仅在连接失败、限流或部分 5xx 错误时切换。停用的供应商会被跳过。请确保你允许将请求发送给这里的每个供应商。</div>
        ${foot("别名", route ? "保存更改" : "创建别名", !!route)}</form>`,
  )
  const read = () => Array.from($("chain").querySelectorAll("select"), (el) => el.value)
  const draw = (values) => {
    $("chain").innerHTML = values
      .map(
        (v, i) => `<div class="select-row"><span class="muted">${i ? "备用 " + i : "首选"}</span>
            <select aria-label="${i ? "备用 " + i : "首选"}">${ids.map((n) => option(n, n + (isOn(n) ? "" : "（已停用）"), v)).join("")}</select>
            ${values.length > 1 ? button("close", "移除此模型", "remove-target", `data-index="${i}"`) : ""}</div>`,
      )
      .join("")
    $("backup").hidden = values.length >= Math.min(ids.length, 4)
  }
  draw(route?.targets || [targets()[0] || ids[0]])
  $("chain").onclick = (e) => {
    const rm = e.target.closest('[data-action="remove-target"]')
    if (rm) draw(read().filter((_, i) => i !== Number(rm.dataset.index)))
  }
  $("backup").onclick = () => {
    const v = read()
    draw([...v, ids.find((id) => !v.includes(id))])
  }
  if (route) $("remove").onclick = () => removeItem("routes", index, route.name)
  $("route-form").onsubmit = (e) => {
    e.preventDefault()
    busy($("submit"), async () => {
      const next = editData()
      const value = { name: $("alias").value.trim(), targets: read() }
      if (route) next.routes[index] = value
      else next.routes.push(value)
      await save(next, route ? "别名已更新" : "别名已创建")
    })
  }
  $("alias").focus()
}

function codeRow(text, title) {
  return `<div class="code-row"><code>${esc(text)}</code>${button("copy", "复制" + title, "copy-code")}</div>`
}
function guide() {
  const ids = [...cfg.routes.filter((r) => r.targets.some(isOn)).map((r) => r.name), ...targets()]
  openDialog(
    "接入指南",
    `<div class="row">
        <label class="field"><span class="label">客户端协议</span><select id="client">
            ${Object.entries(protocols)
              .filter(([k]) => k !== "openai")
              .map(([k, v]) =>
                option(
                  k,
                  {
                    anthropic: "Anthropic Messages",
                    chat: "OpenAI Chat",
                    responses: "OpenAI Responses",
                    gemini: "Gemini",
                  }[k],
                ),
              )
              .join("")}
        </select></label>
        <label class="field"><span class="label">模型或别名</span><select id="sample" ${ids.length ? "" : "disabled"}>${ids.length ? ids.map((m) => option(m, m)).join("") : option("", "请先添加模型")}</select></label>
    </div>
    <div class="title-row">API Key<button class="text-btn" id="guide-copy">复制网关密钥</button></div>
    <p class="muted">客户端填写网关密钥。上游密钥仅由网关保管。</p>
    <div id="guide"></div>
    <div class="error" id="form-error" role="alert"></div>
    <div class="foot"><button class="text-btn red" id="rotate">重置网关密钥</button><button class="btn" data-action="cancel">完成</button></div>`,
  )
  const example = () => {
    const protocol = $("client").value
    const model = $("sample").value
    const escapedModel = encodeURIComponent(model).replaceAll("%2F", "/").replaceAll("'", "%27")
    const base = { chat: host + "/v1", responses: host + "/v1", anthropic: host, gemini: host }[protocol]
    const path = {
      chat: "/v1/chat/completions",
      responses: "/v1/responses",
      anthropic: "/v1/messages",
      gemini: "/v1beta/models/" + escapedModel + ":generateContent",
    }[protocol]
    const messages = [{ role: "user", content: "Hello" }]
    const body = {
      chat: { model, messages },
      responses: { model, input: "Hello" },
      anthropic: { model, max_tokens: 128, messages },
      gemini: { contents: [{ role: "user", parts: [{ text: "Hello" }] }] },
    }[protocol]
    const header =
      protocol === "gemini"
        ? "x-goog-api-key: "
        : protocol === "anthropic"
          ? "x-api-key: "
          : "Authorization: Bearer "
    const json = JSON.stringify(body).replaceAll("'", "'\\''")
    const command = `curl '${host}${path}' \\\n  -H "${header}$MAGPIE_KEY" \\\n  -H 'Content-Type: application/json' \\\n  -d '${json}'`
    $("guide").innerHTML =
      `<h3>Base URL</h3>${codeRow(base, "地址")}${model ? `<h3>模型 ID</h3>${codeRow(model, "模型 ID")}<div class="title-row">cURL 示例<span class="helper">先将密钥设为 MAGPIE_KEY</span></div>${codeRow(command, "示例")}` : '<div class="hint">添加并启用供应商后，这里会显示可直接使用的调用示例。</div>'}`
  }
  $("client").onchange = $("sample").onchange = example
  $("guide-copy").onclick = (e) => busy(e.currentTarget, async () => copy(await key(), "已复制网关密钥"))
  $("rotate").onclick = () => {
    openDialog(
      "重置网关密钥",
      `<p>旧密钥将立即失效。请在重置后更新所有客户端的 API Key。</p>
        <div class="error" id="form-error" role="alert"></div>
        <div class="foot"><button class="btn" data-action="cancel">取消</button><button id="confirm-rotate" class="btn danger">确认重置</button></div>`,
    )
    $("confirm-rotate").onclick = (e) =>
      busy(e.currentTarget, async () => {
        await api("rotate", { revision: revisionAtOpen })
        await load()
        guide()
        toast("已重置，请复制新密钥")
      })
  }
  example()
}
function testModels(ids, disabled = false) {
  openDialog(
    "模型测试",
    `<div class="hint">${disabled ? "供应商已停用。启用后可测试模型。" : "点击播放按钮会通过当前路由发送一条简短的测试请求，供应商可能收费。"}</div>
        <div id="test-output" role="status"></div><div class="error" id="form-error" role="alert"></div>
        ${ids
          .map(
            (id) => `<div class="menu-row"><code>${esc(id)}</code><div class="actions">
            ${button("copy", "复制模型 ID", "copy-code")}
            ${button("play", "测试 " + id, "run-test", disabled ? "disabled" : "")}</div></div>`,
          )
          .join("")}`,
  )
}
async function probe(id) {
  const label = $("test-output")
  label.textContent = "正在测试 " + id + "…"
  $("form-error").textContent = ""
  const begin = performance.now()
  const r = await fetch("/v1/chat/completions", {
    method: "POST",
    headers: { "Content-Type": "application/json", Authorization: "Bearer " + (await key()) },
    body: JSON.stringify({
      model: id,
      messages: [{ role: "user", content: "Reply with OK." }],
      max_tokens: 32,
      stream: false,
    }),
    signal: AbortSignal.timeout(60000),
  })
  const data = await r.json()
  if (!label.isConnected) return
  label.textContent = ""
  await refresh()
  if (!r.ok) throw Error(data.error?.message || "测试失败")
  if (!data.choices?.[0]?.message) throw Error("上游未返回可识别的回复")
  label.textContent = id + " 连接成功 · " + duration(Math.round(performance.now() - begin))
}
$("connect").onclick = guide
$("add").onclick = () => {
  if (tab === "logs") busy($("add"), load)
  else if (tab === "providers" || !cfg.providers.length) providerEditor()
  else routeEditor()
}
document.addEventListener("click", (e) => {
  const el = e.target.closest("button")
  if (!el || el.disabled) return
  const data = el.dataset
  if (data.tab) {
    tab = data.tab
    render()
    refresh()
  }
  if (data.preset) providerEditor(data.preset)
  if (data.copy) copy(data.copy, "已复制模型 ID")
  const i = Number(data.index)
  switch (data.action) {
    case "toggle":
      busy(el, async () => {
        const next = structuredClone(cfg)
        const p = next.providers[i]
        p.disabled = !p.disabled
        await save(next, p.disabled ? "已停用供应商" : "已启用供应商")
      })
      break
    case "edit-provider":
      providerEditor("custom", i)
      break
    case "edit-route":
      routeEditor(i)
      break
    case "test-provider": {
      const p = cfg.providers[i]
      testModels(
        p.models.map((m) => p.id + "/" + m),
        p.disabled,
      )
      break
    }
    case "test-route":
      testModels([cfg.routes[i].name])
      break
    case "copy-code":
      copy(el.closest(".code-row,.menu-row").querySelector("code").textContent)
      break
    case "run-test":
      busy(el, () => probe(el.closest(".menu-row").querySelector("code").textContent))
      break
    case "cancel":
      closeDialog()
      break
  }
})
start()
