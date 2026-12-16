"use strict";
// The afk graphical client. It shows what afkd reports and sends what the user
// does; the same file runs in the native window and in a browser.

const $ = (id) => document.getElementById(id);
function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

const icons = {
  edit: '<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>',
  menu: '<path d="M4 7h16M4 12h16M4 17h16"/>',
  up: '<path d="M12 19V5M5 12l7-7 7 7"/>',
  stop: '<rect x="7" y="7" width="10" height="10" rx="1.5" fill="currentColor"/>',
  chevron: '<path d="m9 6 6 6-6 6"/>',
  refresh: '<path d="M21 12a9 9 0 1 1-2.6-6.4L21 8"/><path d="M21 3v5h-5"/>',
  brain: '<path d="M12 5a3 3 0 0 0-6 .5A3.5 3.5 0 0 0 4 12a3.5 3.5 0 0 0 3 5.5A2.6 2.6 0 0 0 12 19zM12 5a3 3 0 0 1 6 .5 3.5 3.5 0 0 1 2 6.500 3.500 3.500 0 0 1-3 5.5A2.6 2.6 0 0 1 12 19z"/>',
  code: '<path d="m8 8-5 4 5 4M16 8l5 4-5 4"/>',
  bug: '<rect x="7" y="7" width="10" height="13" rx="5"/><path d="M12 11v9M3 13h4M17 13h4M4 6l4 3M20 6l-4 3M4 20l4-3M20 20l-4-3"/>',
  db: '<ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v14c0 1.7 3.6 3 8 3s8-1.3 8-3V5M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>',
  terminal: '<path d="m5 7 5 5-5 5M12 19h7"/>',
  bolt: '<path d="M13 2 4 14h7l-1 8 9-12h-7z"/>',
  flask: '<path d="M9 3h6M10 3v6l-6 10a1.5 1.5 0 0 0 1.3 2h13.4a1.5 1.5 0 0 0 1.3-2L14 9V3M7 15h10"/>',
  cog: '<circle cx="12" cy="12" r="3.5"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M19 5l-2 2M7 17l-2 2"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.3 3 14.7 0 18M12 3c-3 3.3-3 14.7 0 18"/>',
  lock: '<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>',
  send: '<path d="M22 2 11 13M22 2l-7 20-4-9-9-4z"/>',
  chat: '<path d="M21 12a8 8 0 0 1-11.6 7.1L3 21l1.9-6.4A8 8 0 1 1 21 12z"/>',
};
function icon(name, into) {
  const s = into || el("span", "icon");
  s.innerHTML = '<svg viewBox="0 0 24 24">' + (icons[name] || icons.chat) + "</svg>";
  return s;
}
document.querySelectorAll("[data-icon]").forEach((e) => icon(e.dataset.icon, e));

// ---- connection -------------------------------------------------------------

const native = location.protocol === "wails:" || location.hostname === "wails.localhost";

const rpc = {
  next: 1,
  waiting: new Map(),
  send: null,
  close: null,
  call(method, params) {
    if (!this.send) return Promise.reject(new Error("connection closed"));
    const id = this.next++;
    return new Promise((ok, fail) => {
      this.waiting.set(id, { ok, fail });
      this.send(JSON.stringify({ id, method, params }));
    });
  },
  receive(line) {
    const m = JSON.parse(line);
    if (m.id && !m.method) {
      const w = this.waiting.get(m.id);
      this.waiting.delete(m.id);
      if (!w) return;
      if (m.error) w.fail(new Error(m.error.message));
      else w.ok(m.result);
      return;
    }
    onNotification(m.method, m.params);
  },
  dropped() {
    this.send = this.close = null;
    for (const w of this.waiting.values()) w.fail(new Error("connection closed"));
    this.waiting.clear();
  },
};

function token() {
  const m = location.hash.match(/token=([0-9a-f]+)/);
  if (m) {
    localStorage.setItem("afk-token", m[1]);
    history.replaceState(null, "", location.pathname);
  }
  return localStorage.getItem("afk-token") || "";
}

let nativeGen = 0;
function open() {
  if (native) {
    return window.go.main.App.Connect().then((gen) => {
      nativeGen = gen;
      rpc.send = (line) => window.go.main.App.Send(line);
    });
  }
  return new Promise((ok, fail) => {
    const scheme = location.protocol === "https:" ? "wss://" : "ws://";
    const ws = new WebSocket(scheme + location.host + "/ws?token=" + encodeURIComponent(token()));
    ws.onopen = () => {
      rpc.send = (line) => ws.send(line);
      rpc.close = () => ws.close();
      ok();
    };
    ws.onmessage = (e) => rpc.receive(e.data);
    ws.onclose = () => {
      fail(new Error("connection closed"));
      if (rpc.close) lost();
    };
  });
}

function lost() {
  rpc.dropped();
  state.running = false;
  $("offline").hidden = false;
}

let connecting = false;
async function connect() {
  if (connecting) return;
  connecting = true;
  const b = $("reconnect");
  b.textContent = "Connecting";
  try {
    await open();
    state.cfg = await rpc.call("config.get");
    applyTheme(state.cfg.Theme);
    state.sessions = (await rpc.call("session.list")) || [];
    if (state.sid) await attach(state.sid);
    $("offline").hidden = true;
    draw();
    renderSessions();
  } catch (e) {
    $("offline").hidden = false;
  }
  b.textContent = "Reconnect";
  connecting = false;
}

// ---- state ------------------------------------------------------------------

const state = {
  cfg: { Theme: "dark", Model: "", Thinking: "medium" },
  sessions: [],
  sid: "",
  info: null,
  items: [],
  work: -1,
  running: false,
  meter: null,
  meterAt: 0,
  expand: false,
  efforts: {},
  menu: null, // {kind, cmd, items, cur, stage, target, confirm, url, code}
  pal: 0,
};

function outputText(s) {
  return s.split("\n").filter((l) => !l.startsWith("[afk] ")).join("\n").replace(/\s+$/, "");
}
function commandOf(args) {
  if (args && typeof args === "object") return args.command || JSON.stringify(args);
  try {
    return JSON.parse(args).command || args;
  } catch {
    return String(args);
  }
}
const textOf = (m) => (m.parts || []).filter((p) => p.kind === "text").map((p) => p.text || "").join("");

function itemsFromMessages(msgs) {
  const out = [];
  let work = null;
  const newWork = (at) => {
    work = { kind: "work", start: Date.parse(at), secs: 0, kids: [] };
    out.push(work);
  };
  const bump = (at) => {
    if (work && work.start > 0) work.secs = Math.max(0, (Date.parse(at) - work.start) / 1000);
  };
  for (const m of msgs || []) {
    if (m.role === "user") {
      if (textOf(m).startsWith("[afk]")) {
        out.push({ kind: "notice", text: "earlier conversation compacted" });
        work = null;
        continue;
      }
      out.push({ kind: "user", text: textOf(m) });
      newWork(m.at);
    } else if (m.role === "assistant") {
      if (!work) newWork(m.at);
      let text = "";
      const calls = [];
      for (const p of m.parts || []) {
        if (p.kind === "thinking" && !p.redacted && p.text) work.kids.push({ kind: "think", text: p.text });
        else if (p.kind === "text") text += p.text || "";
        else if (p.kind === "tool_call") calls.push({ kind: "bash", id: p.id, text: commandOf(p.args), out: null });
      }
      if (calls.length) {
        if (text.trim()) work.kids.push({ kind: "narr", text });
        work.kids.push(...calls);
      } else if (text.trim()) {
        out.push({ kind: "assistant", text });
      }
      if (m.stop === "error" && m.err) out.push({ kind: "error", text: m.err });
      bump(m.at);
    } else if (m.role === "tool" && work) {
      for (const k of work.kids) if (k.kind === "bash" && k.id === m.tool_call_id) k.out = outputText(textOf(m));
      bump(m.at);
    }
  }
  return out;
}

function applyEvent(e) {
  const w = state.items[state.work];
  const last = state.items[state.items.length - 1];
  const touch = (it) => { if (it) it.dirty = true; };
  switch (e.type) {
    case "user":
      state.items.push({ kind: "user", text: e.text }, { kind: "work", start: Date.now(), secs: 0, kids: [] });
      state.work = state.items.length - 1;
      state.running = true;
      touch(w);
      scrollToEnd();
      break;
    case "thinking": {
      if (!w) break;
      const k = w.kids[w.kids.length - 1];
      if (k && k.kind === "think") k.text += e.text;
      else w.kids.push({ kind: "think", text: e.text });
      touch(w);
      break;
    }
    case "text":
      if (!last || last.kind !== "assistant" || state.items.length - 1 <= state.work) state.items.push({ kind: "assistant", text: "" });
      state.items[state.items.length - 1].text += e.text;
      touch(state.items[state.items.length - 1]);
      break;
    case "tool":
      if (!w) break;
      if (last && last.kind === "assistant" && state.items.length - 1 > state.work) {
        w.kids.push({ kind: "narr", text: last.text });
        state.items.pop();
      }
      w.kids.push({ kind: "bash", id: e.id, text: commandOf(e.text), out: null });
      touch(w);
      break;
    case "tool_result":
      if (!w) break;
      for (const k of w.kids) if (k.kind === "bash" && k.id === e.id) k.out = outputText(e.text || "");
      touch(w);
      break;
    case "notice":
    case "error":
      state.items.push({ kind: e.type, text: e.text });
      break;
    case "idle":
      state.running = false;
      if (w && w.start > 0) w.secs = (Date.now() - w.start) / 1000;
      touch(w);
      break;
    case "resync":
      attach(state.sid);
      return;
  }
  if (e.meter) {
    state.meter = e.meter;
    state.meterAt = Date.now();
  }
  draw();
}

function onNotification(method, p) {
  if (method === "event") {
    if (p.session === state.sid) applyEvent(p.event);
  } else if (method === "session.changed") {
    const i = state.sessions.findIndex((s) => s.id === p.id);
    if (i < 0) state.sessions.unshift(p);
    else state.sessions[i] = p;
    state.sessions.sort((a, b) => b.updated - a.updated);
    if (p.id === state.sid && state.info) {
      state.info.name = p.name;
      state.info.icon = p.icon;
    }
    renderSessions();
    if (state.menu && state.menu.kind === "sessions") {
      state.menu.items = sessionItems();
      renderPanel();
    }
    draw();
  } else if (method === "auth.oauth.done") {
    const mn = state.menu;
    if (!mn || mn.stage !== "oauth" || mn.target.id !== p.provider) return;
    closeMenu();
    if (p.error) notify("Sign-in to " + mn.target.label + " failed: " + p.error, true);
    else notify("Signed in to " + mn.target.label);
  }
}

async function attach(id) {
  const res = await rpc.call("session.attach", { id });
  state.sid = id;
  state.info = res.info;
  state.items = itemsFromMessages(res.messages);
  state.work = -1;
  for (let i = state.items.length - 1; i >= 0; i--) {
    if (state.items[i].kind === "work") { state.work = i; break; }
  }
  state.running = res.info.running;
  state.meter = res.info.meter;
  state.meterAt = Date.now();
  draw();
  renderSessions();
  scrollToEnd();
}

function newSession() {
  if (state.sid) rpc.call("session.detach").catch(() => {});
  Object.assign(state, { sid: "", info: null, items: [], work: -1, running: false, meter: null });
  draw();
  renderSessions();
  input.focus();
}

function openSession(id) {
  $("app").classList.remove("drawer");
  if (id === "new") return newSession();
  attach(id).catch((e) => notify(e.message, true));
}

function modelKey() {
  if (state.info && state.info.provider) return state.info.provider + "/" + state.info.model;
  return state.cfg.Model;
}
const thinkingNow = () => (state.info && state.info.thinking) || state.cfg.Thinking;

let sending = false;
async function submit(text) {
  if (state.running || sending) return;
  sending = true;
  input.value = "";
  fit();
  try {
    if (!state.sid) {
      const key = modelKey();
      const cut = key.indexOf("/");
      const info = await rpc.call("session.new", cut > 0 ? { provider: key.slice(0, cut), model: key.slice(cut + 1) } : {});
      await attach(info.id);
      const think = state.cfg.Thinking;
      if (think && think !== info.thinking) {
        await rpc.call("session.thinking", { id: info.id, level: think }).then(() => { state.info.thinking = think; }, () => {});
      }
    }
    await rpc.call("session.send", { id: state.sid, text });
  } catch (e) {
    let msg = e.message;
    if (msg.includes("no model chosen")) msg += " (/login, then /model)";
    notify(msg, true);
    input.value = text;
    fit();
  }
  sending = false;
  draw();
}

function interrupt() {
  if (state.running && state.sid) rpc.call("session.interrupt", { id: state.sid }).catch((e) => notify(e.message, true));
}

// ---- chat -------------------------------------------------------------------

const md = window.markdownit({ linkify: true, breaks: true }).disable("image");
const scroller = $("scroll"), chat = $("chat");
let stick = true;
scroller.addEventListener("scroll", () => {
  stick = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 60;
});
function scrollToEnd() {
  stick = true;
  requestAnimationFrame(() => { scroller.scrollTop = scroller.scrollHeight; });
}
new ResizeObserver(() => { if (stick) scroller.scrollTop = scroller.scrollHeight; }).observe(chat);

function dur(s) {
  s = Math.round(s);
  return s < 60 ? s + "s" : Math.floor(s / 60) + "m " + String(s % 60).padStart(2, "0") + "s";
}

function buildItem(it) {
  if (it.kind === "assistant") {
    const e = el("div", "md");
    e.innerHTML = md.render(it.text); // markdown-it escapes raw HTML
    return e;
  }
  if (it.kind !== "work") return el("div", it.kind, it.text);
  const e = el("div", "work");
  const head = el("button");
  head.append(el("span"), icon("chevron"));
  head.onclick = () => {
    it.open = !(it.open ?? state.expand);
    draw();
  };
  const fold = el("div", "fold"), inner = el("div");
  inner.append(el("div", "kids"));
  fold.append(inner);
  e.append(head, fold);
  return e;
}

function fillWork(e, it, live) {
  const label = e.querySelector("button > span");
  label.textContent = live ? "Working" : "Worked for " + dur(it.secs);
  label.classList.toggle("shimmer", live);
  e.classList.toggle("open", it.open ?? state.expand);
  if (!it.dirty && e.dataset.filled) return;
  e.dataset.filled = "1";
  const kids = e.querySelector(".kids");
  kids.replaceChildren(...it.kids.map((k) => {
    if (k.kind !== "bash") return el("div", k.kind, k.text);
    const b = el("div", "bash");
    b.append(el("div", "cmd", k.text));
    if (k.out === null) b.append(el("div", "out shimmer", "running"));
    else if (k.out) b.append(el("div", "out", k.out));
    return b;
  }));
}

function renderChat() {
  const kids = chat.children;
  state.items.forEach((it, i) => {
    let e = it.el;
    if (!e || (it.dirty && it.kind !== "work")) {
      e = it.el = buildItem(it);
    }
    if (kids[i] !== e) chat.insertBefore(e, kids[i] || null);
    if (it.kind === "work") fillWork(e, it, state.running && i === state.work);
    it.dirty = false;
  });
  while (kids.length > state.items.length) chat.lastElementChild.remove();
}

function tok(n) {
  if (n >= 1e6) return (n / 1e6).toFixed(1) + "M";
  if (n >= 1000) return Math.floor(n / 1000) + "k";
  return String(n);
}

function renderMeter() {
  const box = $("meter"), m = state.meter;
  if (!state.sid || !m) return box.replaceChildren();
  const pct = m.window > 0 ? Math.floor((m.ctx * 100) / m.window) : 0;
  const c = state.cfg.Context || {};
  let secs = m.secs || 0;
  if (state.running) secs += (Date.now() - state.meterAt) / 1000;
  box.replaceChildren(
    el("span", "", "turn " + m.turn),
    el("span", pct >= (c.StopPct || 95) ? "bad" : pct >= (c.NudgePct || 80) ? "warn" : "", pct + "% " + tok(m.ctx) + "/" + tok(m.window)),
    el("span", "", "cache " + m.cache_pct + "%"),
    el("span", "", "in " + tok(m.in)),
    el("span", "", "out " + tok(m.out)),
    el("span", "", "$" + (m.cost || 0).toFixed(2)),
    el("span", "", (secs / 60).toFixed(1) + "m"),
  );
}
setInterval(() => { if (state.running) renderMeter(); }, 1000);

let frame = 0;
function draw() {
  if (frame) return;
  frame = requestAnimationFrame(() => {
    frame = 0;
    renderChat();
    renderMeter();
    renderControls();
    $("main").classList.toggle("home", !state.sid && !state.items.length);
    $("title").textContent = (state.info && state.info.name) || "";
    document.title = (state.info && state.info.name) || "afk";
  });
}

function renderControls() {
  const chip = $("model"), key = modelKey(), cut = key.indexOf("/");
  if (cut > 0) {
    const cls = "lv-" + thinkingNow();
    chip.textContent = key.slice(cut + 1);
    if (chip.dataset.cls !== cls) {
      chip.className = "chip";
      const span = el("span", cls, chip.textContent);
      chip.replaceChildren(span);
    } else {
      chip.replaceChildren(el("span", cls, chip.textContent));
    }
  } else {
    chip.replaceChildren(el("span", "lv-off", "no model"));
  }
  const send = $("send");
  const stop = state.running && !state.menu;
  if (send.dataset.icon !== (stop ? "stop" : "up")) {
    send.dataset.icon = stop ? "stop" : "up";
    icon(send.dataset.icon, send.querySelector(".icon"));
  }
  send.setAttribute("aria-label", stop ? "Stop" : "Send");
  send.disabled = !stop && !state.menu && !input.value.trim();
}

// ---- sessions ---------------------------------------------------------------

function ago(unix) {
  const s = Date.now() / 1000 - unix;
  if (s < 60) return "now";
  if (s < 3600) return Math.floor(s / 60) + "m";
  if (s < 172800) return Math.floor(s / 3600) + "h";
  return Math.floor(s / 86400) + "d";
}

function regen(id) {
  const s = state.sessions.find((x) => x.id === id);
  if (!s || s.naming) return;
  s.naming = true;
  renderSessions();
  rpc.call("session.regen", { id }).catch((e) => {
    s.naming = false;
    renderSessions();
    notify(e.message, true);
  });
}

function renderSessions() {
  $("sessions").replaceChildren(...state.sessions.map((s) => {
    const row = el("div", "row session" + (s.id === state.sid ? " on" : ""));
    row.append(icon(s.icon));
    row.append(el("span", "name" + (s.naming ? " shimmer" : ""), s.naming ? "naming" : s.name || "unnamed"));
    if (s.running || (s.id === state.sid && state.running)) row.append(el("span", "dot"));
    else row.append(el("span", "when", ago(s.updated)));
    const b = el("button", "ghost regen");
    b.title = "Rename";
    b.append(icon("refresh"));
    b.onclick = (ev) => {
      ev.stopPropagation();
      regen(s.id);
    };
    row.append(b);
    row.onclick = () => openSession(s.id);
    return row;
  }));
}

// ---- panel ------------------------------------------------------------------

const commands = [
  ["/login", "sign in with an API key or an account"],
  ["/model", "switch model"],
  ["/thinking", "set thinking level"],
  ["/theme", "change theme"],
  ["/compact", "ask the model to compact its context"],
  ["/sessions", "switch to another session"],
  ["/usage", "subscription limits"],
  ["/clear", "clear the screen"],
];
const themes = {
  dark: ["#a78bfa", "#86efac", "#fcd34d", "#f87171"],
  light: ["#6d28d9", "#15803d", "#b45309", "#b91c1c"],
  gray: ["#98a2b3", "#9bb5a3", "#c2b38c", "#c48d8d"],
  mono: ["#e4e4e7", "#a1a1aa", "#71717a", "#52525b"],
};
const levels = ["off", "minimal", "low", "medium", "high", "xhigh"];
const compactAsk = "Your context is being compacted: write what must survive into a summary file and run `afk compact --summary FILE --keep N`.";

function applyTheme(name) {
  document.documentElement.dataset.theme = themes[name] ? name : "dark";
  const bg = getComputedStyle(document.body).backgroundColor;
  document.querySelector('meta[name="theme-color"]').content = bg;
}

const input = $("input"), secret = $("secret"), panel = $("panel"), list = $("list");

function fit() {
  input.style.height = "auto";
  input.style.height = input.scrollHeight + "px";
}

function paletteMatches() {
  const v = input.value;
  if (state.menu || !v.startsWith("/") || /\s/.test(v)) return [];
  return commands.filter((c) => c[0].startsWith(v));
}

function openMenu(kind, cmd, items, sel) {
  state.menu = { kind, cmd, items, cur: 0, stage: "" };
  const i = visible().filter(selectable).findIndex((it) => it.id === sel);
  if (i > 0) state.menu.cur = i;
  renderPanel(true);
}

function closeMenu() {
  state.menu = null;
  setStage();
  input.value = "";
  fit();
  renderPanel();
}

const selectable = (it) => !it.header;

function visible() {
  const mn = state.menu;
  const words = input.value.slice(mn.cmd.length).toLowerCase().split(/\s+/).filter(Boolean);
  const out = [];
  let header = null, shown = false;
  for (const it of mn.items) {
    if (it.header) {
      header = it;
      shown = false;
      continue;
    }
    const hay = (it.label + " " + it.id + " " + (header ? header.label : "")).toLowerCase();
    if (!words.every((w) => hay.includes(w))) continue;
    if (header && !shown) {
      out.push(header);
      shown = true;
    }
    out.push(it);
  }
  return out;
}

function setStage() {
  const key = state.menu && state.menu.stage === "apikey";
  secret.hidden = !key;
  input.hidden = key;
  secret.value = "";
  if (key) secret.focus();
  else input.focus();
}

function openLink(url) {
  if (!/^https?:\/\//.test(url)) return;
  if (native) window.runtime.BrowserOpenURL(url);
  else window.open(url, "_blank", "noopener");
}
document.addEventListener("click", (ev) => {
  const a = ev.target.closest("a[href]");
  if (!a) return;
  ev.preventDefault();
  openLink(a.href);
});

function renderPanel(opening) {
  const mn = state.menu, rows = [];
  let selected = null;
  if (!mn) {
    paletteMatches().forEach((c, i) => {
      const b = el("button", "item" + (i === state.pal ? " sel" : ""));
      b.append(el("span", "label", c[0]), el("span", "hint", c[1]));
      b.onclick = () => run(c[0]);
      if (i === state.pal) selected = b;
      rows.push(b);
    });
  } else if (mn.stage === "apikey") {
    rows.push(el("div", "say", "Paste your " + mn.target.label + " API key"));
  } else if (mn.stage === "confirm") {
    const d = el("div", "say", "Signing in to " + mn.target.label + " with a subscription uses that vendor's own client identity. This may violate the provider's terms of service and the account can be suspended.");
    d.append(el("div", "ask", ["Type YES to continue", "Type SURE", "Type 100% to sign in"][mn.confirm]));
    rows.push(d);
  } else if (mn.stage === "oauth") {
    const d = el("div", "say");
    if (!mn.url) d.append(el("span", "shimmer", "starting"));
    else {
      const a = el("a", "", mn.url);
      a.href = mn.url;
      d.append(a);
      if (mn.code) {
        const c = el("div", "ask", "and enter ");
        c.append(el("code", "", mn.code));
        d.append(c);
      }
    }
    rows.push(d);
  } else if (mn.kind === "usage") {
    rows.push(...usageRows(mn.usage));
  } else {
    let n = 0;
    for (const it of visible()) {
      if (it.header) {
        rows.push(el("div", "head", it.label));
        continue;
      }
      const i = n++;
      let cls = "item" + (i === mn.cur ? " sel" : "");
      if (mn.kind === "login") cls += it.active ? " on" : " off";
      const b = el("button", cls);
      b.append(el("span", "label" + (mn.kind === "thinking" ? " lv-" + it.id : ""), it.label));
      if (it.hint) b.append(el("span", "hint", it.hint));
      if (mn.kind === "theme") {
        const s = el("span", "swatch");
        for (const c of themes[it.id]) {
          const sw = el("i");
          sw.style.background = c;
          s.append(sw);
        }
        b.append(s);
      }
      b.onclick = () => choose(it);
      if (i === mn.cur) selected = b;
      rows.push(b);
    }
  }
  // while the panel slides away it keeps its last content
  if (rows.length) list.replaceChildren(...rows);
  panel.classList.toggle("open", rows.length > 0);
  if (selected) requestAnimationFrame(() => selected.scrollIntoView({ block: opening ? "center" : "nearest" }));
  renderControls();
}

function resetsIn(unix) {
  const s = unix - Date.now() / 1000;
  if (s < 60) return "now";
  if (s < 3600) return Math.floor(s / 60) + "m";
  if (s < 172800) return Math.floor(s / 3600) + "h" + String(Math.floor(s / 60) % 60).padStart(2, "0") + "m";
  return Math.floor(s / 86400) + "d";
}

function usageRows(list) {
  if (!list) {
    const d = el("div", "say");
    d.append(el("span", "shimmer", "fetching"));
    return [d];
  }
  if (!list.length) return [el("div", "say", "no subscription signed in")];
  const num = (v) => (Number.isInteger(v) ? String(v) : v.toFixed(2));
  const amount = (v, unit) => (unit === "$" ? "$" + num(v) : num(v) + (unit ? " " + unit : ""));
  return list.map((u) => {
    const d = el("div", "usage");
    d.append(el("b", "", u.name));
    if (u.plan) d.append(el("span", "plan", u.plan));
    if (u.error) d.append(el("div", "err", u.error));
    for (const w of u.windows || []) {
      const row = el("div", "win"), p = w.used_pct;
      row.append(el("span", "", w.label));
      row.append(el("span", "pct" + (p >= 90 ? " bad" : p >= 70 ? " warn" : ""), p >= 0 ? Math.round(p) + "%" : ""));
      const rest = [];
      if (w.limit > 0) rest.push(amount(w.used || 0, w.unit === "$" ? "$" : "") + "/" + amount(w.limit, w.unit));
      else if (w.used > 0 || p < 0) rest.push(amount(w.used || 0, w.unit));
      if (w.resets > 0) rest.push("resets " + resetsIn(w.resets));
      row.append(el("span", "", rest.join("   ")));
      d.append(row);
    }
    return d;
  });
}

function sessionItems() {
  return [{ id: "new", label: "new" }].concat(state.sessions.map((s) => ({
    id: s.id,
    label: s.naming ? "naming" : s.name || "unnamed",
    hint: s.running ? "running" : ago(s.updated),
  })));
}

let request = 0;
async function run(name, arg) {
  const mine = ++request;
  state.menu = null;
  const keep = () => {
    input.value = name + " " + (arg || "");
    fit();
    input.focus();
  };
  try {
    switch (name) {
      case "/login": {
        keep();
        const ps = (await rpc.call("auth.list")) || [];
        if (mine !== request) return;
        const row = (p) => ({
          id: (p.account ? "acc:" : "api:") + p.id,
          provider: p.id,
          label: p.name,
          account: p.account,
          active: p.has,
          hint: p.has && !p.stored && p.env && p.env.length ? "$" + p.env[0] : "",
        });
        const api = ps.filter((p) => !p.account).map(row), acc = ps.filter((p) => p.account).map(row);
        openMenu("login", name, [{ header: true, label: "API" }, ...api, { header: true, label: "ACCOUNT" }, ...acc]);
        return;
      }
      case "/model": {
        keep();
        const ps = (await rpc.call("catalog.models")) || [];
        if (mine !== request) return;
        const items = [];
        for (const p of ps) {
          items.push({ header: true, label: p.name });
          for (const m of p.models) {
            const id = p.id + "/" + m.id;
            if (m.reasoning) state.efforts[id] = m.efforts;
            items.push({ id, label: m.id, hint: tok(m.window) });
          }
        }
        if (!items.length) {
          closeMenu();
          return notify("No models: /login first", true);
        }
        openMenu("model", name, items, modelKey());
        return;
      }
      case "/thinking": {
        keep();
        const e = state.efforts[modelKey()];
        const ls = e && e.length ? ["off", ...e] : levels;
        openMenu("thinking", name, ls.map((l) => ({ id: l, label: l })), thinkingNow());
        return;
      }
      case "/theme":
        keep();
        openMenu("theme", name, Object.keys(themes).map((t) => ({ id: t, label: t })), state.cfg.Theme);
        return;
      case "/sessions":
        keep();
        openMenu("sessions", name, sessionItems(), state.sid);
        return;
      case "/usage": {
        keep();
        openMenu("usage", name, []);
        const u = (await rpc.call("usage")) || [];
        if (mine !== request || !state.menu || state.menu.kind !== "usage") return;
        state.menu.usage = u;
        renderPanel();
        return;
      }
      case "/compact":
        closeMenu();
        if (state.sid && !state.running) submit(compactAsk);
        return;
      case "/clear":
        closeMenu();
        state.items = [];
        state.work = -1;
        draw();
        return;
      default:
        closeMenu();
        notify("Unknown command " + name, true);
    }
  } catch (e) {
    closeMenu();
    notify(e.message, true);
  }
}

function remember(key, value) {
  return rpc.call("config.set", { key, value }).catch((e) => notify(e.message, true));
}

function choose(it) {
  const mn = state.menu;
  if (mn.kind === "login") {
    Object.assign(mn, { stage: it.account ? "confirm" : "apikey", target: { id: it.provider, label: it.label }, confirm: 0 });
    input.value = "";
    fit();
    setStage();
    return renderPanel();
  }
  closeMenu();
  const fail = (e) => notify(e.message, true);
  switch (mn.kind) {
    case "model": {
      const cut = it.id.indexOf("/"), provider = it.id.slice(0, cut), model = it.id.slice(cut + 1);
      state.cfg.Model = it.id;
      remember("model", it.id);
      if (state.sid) {
        rpc.call("session.model", { id: state.sid, provider, model }).then(() => {
          Object.assign(state.info, { provider, model });
          draw();
        }, fail);
      }
      break;
    }
    case "thinking":
      state.cfg.Thinking = it.id;
      remember("thinking", it.id);
      if (state.sid) {
        rpc.call("session.thinking", { id: state.sid, level: it.id }).then(() => {
          state.info.thinking = it.id;
          draw();
        }, fail);
      }
      break;
    case "theme":
      state.cfg.Theme = it.id;
      applyTheme(it.id);
      remember("theme", it.id);
      break;
    case "sessions":
      openSession(it.id);
  }
  draw();
}

const confirmWords = ["YES", "SURE", "100%"];

async function submitStage() {
  const mn = state.menu;
  if (mn.stage === "apikey") {
    const key = secret.value.trim();
    if (!key) return;
    closeMenu();
    try {
      await rpc.call("auth.set", { provider: mn.target.id, key });
      notify(mn.target.label + " key saved");
    } catch (e) {
      notify(e.message, true);
    }
  } else if (mn.stage === "confirm") {
    const v = input.value.trim();
    input.value = "";
    if (v !== confirmWords[mn.confirm]) {
      closeMenu();
      return notify("Sign-in cancelled", true);
    }
    if (++mn.confirm < confirmWords.length) return renderPanel();
    Object.assign(mn, { stage: "oauth", url: "", code: "" });
    renderPanel();
    try {
      const res = await rpc.call("auth.oauth.start", { provider: mn.target.id });
      if (state.menu !== mn) return;
      Object.assign(mn, { url: res.url, code: res.code });
      renderPanel();
      openLink(res.url);
    } catch (e) {
      if (state.menu === mn) closeMenu();
      notify(e.message, true);
    }
  }
}

function escape() {
  const mn = state.menu;
  if (mn && mn.stage === "oauth") rpc.call("auth.oauth.cancel", { provider: mn.target.id }).catch(() => {});
  if (mn || input.value.startsWith("/")) {
    request++;
    closeMenu();
  } else interrupt();
}

function move(d) {
  const mn = state.menu;
  if (mn) {
    if (mn.kind === "usage" || mn.stage) return false;
    const n = visible().filter(selectable).length;
    if (n) mn.cur = (mn.cur + d + n) % n;
  } else {
    const n = paletteMatches().length;
    if (!n) return false;
    state.pal = (state.pal + d + n) % n;
  }
  renderPanel();
  return true;
}

function enter() {
  const mn = state.menu;
  if (mn) {
    if (mn.stage === "oauth") return;
    if (mn.stage) return submitStage();
    if (mn.kind === "usage") return closeMenu();
    const it = visible().filter(selectable)[mn.cur];
    if (it) choose(it);
    return;
  }
  const matches = paletteMatches();
  if (matches.length) return run(matches[state.pal][0]);
  const text = input.value.trim();
  if (text.startsWith("/")) {
    const sp = text.indexOf(" ");
    return run(sp < 0 ? text : text.slice(0, sp), sp < 0 ? "" : text.slice(sp + 1).trim());
  }
  if (text) submit(text);
}

function onKey(ev) {
  if (ev.isComposing) return;
  const mn = state.menu;
  switch (ev.key) {
    case "Enter":
      if (ev.shiftKey || ev.ctrlKey || ev.altKey) {
        if (ev.target === input && !ev.shiftKey) {
          input.setRangeText("\n", input.selectionStart, input.selectionEnd, "end");
          fit();
          ev.preventDefault();
        }
        return;
      }
      // a touch keyboard's Enter is a newline; the send button sends
      if (matchMedia("(pointer: coarse)").matches && !mn && !input.value.startsWith("/")) return;
      ev.preventDefault();
      return enter();
    case "ArrowUp":
      if (move(-1)) ev.preventDefault();
      return;
    case "ArrowDown":
      if (move(1)) ev.preventDefault();
      return;
    case "Escape":
      ev.preventDefault();
      return escape();
    case "Tab": {
      if (ev.shiftKey || ev.target !== input) return;
      ev.preventDefault();
      const matches = paletteMatches();
      if (matches.length) {
        input.value = matches[state.pal][0];
        return renderPanel();
      }
      if (mn) return;
      state.expand = !state.expand;
      for (const it of state.items) delete it.open;
      return draw();
    }
    case "r":
      if (mn && mn.kind === "sessions" && input.value === mn.cmd + " " && !ev.ctrlKey && !ev.metaKey) {
        const it = visible().filter(selectable)[mn.cur];
        ev.preventDefault();
        if (it && it.id !== "new") regen(it.id);
      }
  }
}

input.addEventListener("keydown", onKey);
secret.addEventListener("keydown", onKey);
input.addEventListener("input", () => {
  fit();
  const mn = state.menu;
  if (mn && !mn.stage) {
    if (!input.value.startsWith(mn.cmd + " ")) {
      request++;
      state.menu = null;
    } else mn.cur = 0;
  }
  state.pal = 0;
  renderPanel();
});

// ---- chrome -----------------------------------------------------------------

function notify(text, bad) {
  const t = el("div", "toast" + (bad ? " bad" : ""), text);
  const box = $("toasts");
  box.append(t);
  while (box.children.length > 3) box.firstElementChild.remove();
  setTimeout(() => {
    t.classList.add("gone");
    setTimeout(() => t.remove(), 300);
  }, 3600);
}

$("new").onclick = () => {
  $("app").classList.remove("drawer");
  newSession();
};
$("burger").onclick = () => $("app").classList.add("drawer");
$("scrim").onclick = () => $("app").classList.remove("drawer");
$("model").onclick = () => run("/model");
$("thinking").onclick = () => run("/thinking");
$("send").onclick = () => {
  if (state.running && !state.menu) return interrupt();
  if (state.menu || input.value.trim()) enter();
};
$("reconnect").onclick = connect;

window.addEventListener("load", () => {
  if (native) {
    window.runtime.EventsOn("rpc", (line) => rpc.receive(line));
    window.runtime.EventsOn("closed", (gen) => { if (gen === nativeGen) lost(); });
  }
  connect();
  draw();
});
