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

// Most of these are bb's own icons (MIT, see asset/bb-license).
const icons = {
  toggle: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M2 12C2 8.31087 2 6.4663 2.81382 5.15877C3.1149 4.67502 3.48891 4.25427 3.91891 3.91554C5.08116 3 6.72077 3 10 3H14C17.2792 3 18.9188 3 20.0811 3.91554C20.5111 4.25427 20.8851 4.67502 21.1862 5.15877C22 6.4663 22 8.31087 22 12C22 15.6891 22 17.5337 21.1862 18.8412C20.8851 19.325 20.5111 19.7457 20.0811 20.0845C18.9188 21 17.2792 21 14 21H10C6.72077 21 5.08116 21 3.91891 20.0845C3.48891 19.7457 3.1149 19.325 2.81382 18.8412C2 17.5337 2 15.6891 2 12Z\" stroke=\"currentColor\" stroke-width=\"1.5\"></path><path d=\"M9.5 3L9.5 21\" stroke=\"currentColor\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M5 7H6M5 10H6\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  home: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M12.8924 2.80982L21.4876 9.59547C21.8112 9.85095 22 10.2405 22 10.6528C22 11.3969 21.3969 12 20.6528 12H20V15.5C20 18.3284 20 19.7426 19.1213 20.6213C18.2426 21.5 16.8284 21.5 14 21.5H10C7.17157 21.5 5.75736 21.5 4.87868 20.6213C4 19.7426 4 18.3284 4 15.5V12H3.34716C2.60315 12 2 11.3969 2 10.6528C2 10.2405 2.1888 9.85095 2.5124 9.59547L11.1076 2.80982C11.3617 2.60915 11.6761 2.5 12 2.5C12.3239 2.5 12.6383 2.60915 12.8924 2.80982Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M14.5 21.5V17C14.5 16.0654 14.5 15.5981 14.299 15.25C14.1674 15.022 13.978 14.8326 13.75 14.701C13.4019 14.5 12.9346 14.5 12 14.5C11.0654 14.5 10.5981 14.5 10.25 14.701C10.022 14.8326 9.83261 15.022 9.70096 15.25C9.5 15.5981 9.5 16.0654 9.5 17V21.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  search: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M17 17L21 21\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M19 11C19 6.58172 15.4183 3 11 3C6.58172 3 3 6.58172 3 11C3 15.4183 6.58172 19 11 19C15.4183 19 19 15.4183 19 11Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  settings: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M3.95631 10.5829L3.03254 9.07084C2.74505 8.60024 2.7389 8.00978 3.01652 7.5333L3.63533 6.47124C3.90953 6.00064 4.41721 5.71571 4.96162 5.7269L6.69131 5.76245C6.92616 5.76728 7.15379 5.68727 7.34333 5.54846C7.79531 5.21745 8.28334 4.93276 8.80042 4.70139C9.01191 4.60675 9.19222 4.45165 9.30469 4.24903L10.1203 2.77965C10.3847 2.30328 10.8865 2.00781 11.4312 2.00781H12.6937C13.2384 2.00781 13.7403 2.30329 14.0047 2.77966L14.8202 4.24902C14.9327 4.45165 15.113 4.60675 15.3245 4.70139C15.8416 4.93274 16.3296 5.2174 16.7815 5.54838C16.9711 5.68718 17.1987 5.76718 17.4336 5.76235L19.1634 5.72676C19.7078 5.71557 20.2155 6.00049 20.4897 6.47111L21.1085 7.53314C21.3862 8.00963 21.38 8.60009 21.0925 9.07068L20.1687 10.5828C20.0481 10.7803 20.002 11.0134 20.0235 11.2439C20.0707 11.7486 20.0707 12.267 20.0235 12.7717C20.002 13.0022 20.0481 13.2353 20.1687 13.4329L21.0924 14.9448C21.3799 15.4154 21.3861 16.0058 21.1084 16.4823L20.4896 17.5444C20.2154 18.015 19.7077 18.2999 19.1633 18.2887L17.4338 18.2531C17.1989 18.2483 16.9713 18.3283 16.7817 18.4671C16.3297 18.7982 15.8416 19.0829 15.3245 19.3142C15.113 19.4089 14.9327 19.564 14.8202 19.7666L14.0047 21.236C13.7403 21.7123 13.2384 22.0078 12.6937 22.0078H11.4312C10.8866 22.0078 10.3847 21.7123 10.1203 21.236L9.30468 19.7665C9.19222 19.5639 9.01191 19.4088 8.80042 19.3142C8.28329 19.0828 7.79519 18.798 7.34316 18.467C7.15362 18.3282 6.92597 18.2482 6.69111 18.253L4.96175 18.2886C4.41733 18.2998 3.90963 18.0148 3.63543 17.5442L3.01663 16.4822C2.739 16.0057 2.74515 15.4152 3.03264 14.9446L3.95631 13.4327C4.07699 13.2351 4.12309 13.002 4.10154 12.7715C4.05437 12.267 4.05438 11.7486 4.10154 11.244C4.12308 11.0135 4.07699 10.7805 3.95631 10.5829Z\" stroke=\"currentColor\" stroke-width=\"1.5\"></path><circle cx=\"12.0625\" cy=\"12.0078\" r=\"3.5\" stroke=\"currentColor\" stroke-width=\"1.5\"></circle></svg>",
  usage: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M8 9V17\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M13 5V17\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M18 13V17\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M3 3V13C3 16.7712 3 18.6569 4.17157 19.8284C5.34315 21 7.22876 21 11 21H21\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  new: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M12 21.5C17.2467 21.5 21.5 17.2467 21.5 12C21.5 6.75329 17.2467 2.5 12 2.5C6.75329 2.5 2.5 6.75329 2.5 12C2.5 13.3377 2.66372 14.5604 3.1189 15.6954C3.81756 17.4374 3.68195 18.9241 2.5 20.5C3.86146 21.1644 5.86811 21.1419 7 20.0725C8.45323 20.9748 10.1636 21.5 12 21.5Z\" stroke=\"currentColor\" stroke-linecap=\"square\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M15.5 12H8.5M12 8.5V15.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  dots: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M6.00449 12.5V12M18.0045 12.5V12M12.0045 12.5V12M7.00449 12.5C7.00449 11.9477 6.55677 11.5 6.00449 11.5C5.4522 11.5 5.00449 11.9477 5.00449 12.5C5.00449 13.0523 5.4522 13.5 6.00449 13.5C6.55677 13.5 7.00449 13.0523 7.00449 12.5ZM19.0045 12.5C19.0045 11.9477 18.5568 11.5 18.0045 11.5C17.4522 11.5 17.0045 11.9477 17.0045 12.5C17.0045 13.0523 17.4522 13.5 18.0045 13.5C18.5568 13.5 19.0045 13.0523 19.0045 12.5ZM13.0045 12.5C13.0045 11.9477 12.5568 11.5 12.0045 11.5C11.4522 11.5 11.0045 11.9477 11.0045 12.5C11.0045 13.0523 11.4522 13.5 12.0045 13.5C12.5568 13.5 13.0045 13.0523 13.0045 12.5Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  spinner: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M7.5 7.5L8.72654 8.55719C9.24218 9.00163 9.5 9.22386 9.5 9.5C9.5 9.77614 9.24218 9.99836 8.72654 10.4428L7.5 11.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M11.5 12.5H15.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M12 21C15.7497 21 17.6246 21 18.9389 20.0451C19.3634 19.7367 19.7367 19.3634 20.0451 18.9389C21 17.6246 21 15.7497 21 12C21 8.25027 21 6.3754 20.0451 5.06107C19.7367 4.6366 19.3634 4.26331 18.9389 3.95491C17.6246 3 15.7497 3 12 3C8.25027 3 6.3754 3 5.06107 3.95491C4.6366 4.26331 4.26331 4.6366 3.95491 5.06107C3 6.3754 3 8.25027 3 12C3 15.7497 3 17.6246 3.95491 18.9389C4.26331 19.3634 4.6366 19.7367 5.06107 20.0451C6.3754 21 8.25027 21 12 21Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  chevdown: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M18 9.00005C18 9.00005 13.5811 15 12 15C10.4188 15 6 9 6 9\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  send: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M20 3V5.07692C20 7.07786 20 8.07833 19.8547 8.91545C19.0547 13.5235 15.0934 17.1376 10.0426 17.8674C9.12509 18 7.19318 18 5 18\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M7 21C6.39316 20.4102 4 18.8403 4 18C4 17.1597 6.39316 15.5898 7 15\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  copy: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M7.5 14.5C7.5 11.2002 7.5 9.55025 8.52513 8.52513C9.55025 7.5 11.2002 7.5 14.5 7.5C17.7998 7.5 19.4497 7.5 20.4749 8.52513C21.5 9.55025 21.5 11.2002 21.5 14.5C21.5 17.7998 21.5 19.4497 20.4749 20.4749C19.4497 21.5 17.7998 21.5 14.5 21.5C11.2002 21.5 9.55025 21.5 8.52513 20.4749C7.5 19.4497 7.5 17.7998 7.5 14.5Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M7.5 16.5C6.10355 16.5 5.40533 16.5 4.84402 16.3036C3.83866 15.9518 3.0482 15.1613 2.69641 14.156C2.5 13.5947 2.5 12.8964 2.5 11.5V9.5C2.5 6.20017 2.5 4.55025 3.52513 3.52513C4.55025 2.5 6.20017 2.5 9.5 2.5H11.5C12.8964 2.5 13.5947 2.5 14.156 2.69641C15.1613 3.0482 15.9518 3.83866 16.3036 4.84402C16.5 5.40533 16.5 6.10355 16.5 7.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  terminal: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M7.5 7.5L8.72654 8.55719C9.24218 9.00163 9.5 9.22386 9.5 9.5C9.5 9.77614 9.24218 9.99836 8.72654 10.4428L7.5 11.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M11.5 12.5H15.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M12 21C15.7497 21 17.6246 21 18.9389 20.0451C19.3634 19.7367 19.7367 19.3634 20.0451 18.9389C21 17.6246 21 15.7497 21 12C21 8.25027 21 6.3754 20.0451 5.06107C19.7367 4.6366 19.3634 4.26331 18.9389 3.95491C17.6246 3 15.7497 3 12 3C8.25027 3 6.3754 3 5.06107 3.95491C4.6366 4.26331 4.26331 4.6366 3.95491 5.06107C3 6.3754 3 8.25027 3 12C3 15.7497 3 17.6246 3.95491 18.9389C4.26331 19.3634 4.6366 19.7367 5.06107 20.0451C6.3754 21 8.25027 21 12 21Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  chevright: "<svg viewBox=\"0 0 16 16\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M6 4l4 4-4 4\"></path></svg>",
  magnify: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M17 17L21 21\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M19 11C19 6.58172 15.4183 3 11 3C6.58172 3 3 6.58172 3 11C3 15.4183 6.58172 19 11 19C15.4183 19 19 15.4183 19 11Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  check: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"m5 13 4.5 4.5L19 7\"/></svg>",
  stop: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><rect x=\"6.5\" y=\"6.5\" width=\"11\" height=\"11\" rx=\"2\" fill=\"currentColor\"/></svg>",
  refresh: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M20 12a8 8 0 1 1-2.3-5.6L20 8.5\"/><path d=\"M20 3.5v5h-5\"/></svg>",
  brain: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M12 5a3 3 0 0 0-6 .5A3.5 3.5 0 0 0 4 12a3.5 3.5 0 0 0 3 5.5A2.6 2.6 0 0 0 12 19zM12 5a3 3 0 0 1 6 .5 3.5 3.5 0 0 1 2 6.5 3.5 3.5 0 0 1-3 5.5A2.6 2.6 0 0 1 12 19z\"/></svg>",
  key: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><circle cx=\"8\" cy=\"15\" r=\"4.5\"/><path d=\"m11.5 11.5 8-8M16 7l3 3\"/></svg>",
  compact: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M5 4h14M5 20h14M12 7v4M12 17v-4M9 9l3 3 3-3M9 15l3-3 3 3\"/></svg>",
  run: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><circle cx=\"12\" cy=\"12\" r=\"8.5\" stroke-dasharray=\"3.2 3.5\"/></svg>",
};
function icon(name, cls) {
  const s = el("span", "icon " + (cls || "icon16"));
  s.innerHTML = icons[name];
  return s;
}
document.querySelectorAll("[data-icon]").forEach((e) => {
  e.insertAdjacentHTML("afterbegin", icons[e.dataset.icon]);
  e.classList.add("has-icon");
});

const logos = { anthropic: "claude", claude: "claude", "claude-code": "claude", xai: "grok", grok: "grok", antigravity: "antigravity", google: "gemini", gemini: "gemini", "gemini-cli": "gemini" };
function logo(provider, cls) {
  const s = el("span", "logo " + cls), l = logos[provider];
  s.setAttribute("aria-hidden", "true");
  if (l) {
    s.style.maskImage = s.style.webkitMaskImage = "url(logo-" + l + ".svg)";
    s.classList.add("mask");
  } else {
    s.textContent = (provider || "?")[0].toUpperCase();
    s.classList.add("letter");
  }
  return s;
}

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
      out.push({ kind: "user", text: textOf(m), at: Date.parse(m.at) });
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
        out.push({ kind: "assistant", text, at: Date.parse(m.at) });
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
      state.items.push({ kind: "user", text: e.text, at: Date.now() }, { kind: "work", start: Date.now(), secs: 0, kids: [] });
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
      if (!last || last.kind !== "assistant" || state.items.length - 1 <= state.work) state.items.push({ kind: "assistant", text: "", at: Date.now() });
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
  drawer(false);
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
const mdClasses = {
  paragraph_open: "mb-2 last:mb-0",
  bullet_list_open: "mb-2 list-disc pl-5",
  ordered_list_open: "mb-2 list-decimal pl-5",
  list_item_open: "mb-1",
  link_open: "break-words [overflow-wrap:anywhere] underline underline-offset-2",
  heading_open: "mb-2 mt-3 text-sm font-semibold first:mt-0",
  blockquote_open: "my-1 border-l-2 border-border pl-3 text-muted-foreground",
  th_open: "border border-border px-2 py-1 text-left font-medium",
  td_open: "border border-border px-2 py-1",
  table_open: "border border-border",
};
md.core.ruler.push("bb", (st) => {
  for (const t of st.tokens) {
    if (mdClasses[t.type]) t.attrJoin("class", mdClasses[t.type]);
    for (const c of t.children || []) if (mdClasses[c.type]) c.attrJoin("class", mdClasses[c.type]);
  }
});
md.renderer.rules.code_inline = (t, i) => '<code class="rounded bg-muted/70 px-1.5 py-0.5 font-mono text-xs">' + md.utils.escapeHtml(t[i].content) + "</code>";
md.renderer.rules.fence = md.renderer.rules.code_block = (t, i) =>
  '<div class="my-2 overflow-hidden rounded-md border border-border bg-surface-recessed"><pre class="px-3 py-3 overflow-x-auto font-mono text-xs"><code>' + md.utils.escapeHtml(t[i].content) + "</code></pre></div>";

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

function copy(text) {
  const done = native ? window.runtime.ClipboardSetText(text) : navigator.clipboard.writeText(text);
  Promise.resolve(done).then(() => notify("Copied"), (e) => notify(e.message, true));
}

function actions(it, user) {
  const box = el("div", "relative w-full h-5" + (user ? " pr-[13px]" : ""));
  const row = el("div", "absolute top-0 flex w-max items-center gap-2 " + (user ? "right-[13px]" : "left-0 -ml-1"));
  const hover = "opacity-0 transition-opacity group-hover/message:opacity-100 group-focus-within/message:opacity-100 [@media(hover:none)]:opacity-100";
  const b = el("button", "inline-flex size-5 cursor-pointer items-center justify-center text-muted-foreground duration-150 hover:duration-0 hover:text-foreground " + hover);
  b.setAttribute("aria-label", "Copy message");
  b.append(icon("copy", "icon12"));
  b.onclick = () => copy(it.text);
  const t = el("time", "whitespace-nowrap text-xs text-subtle-foreground " + hover,
    it.at ? new Date(it.at).toLocaleString("en-US", { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" }) : "");
  row.append(...(user ? [t, b] : [b, t]));
  box.append(row);
  return box;
}

function buildItem(it) {
  if (it.kind === "user") {
    const e = el("div", "user group/message ml-auto flex w-fit max-w-[70%] flex-col items-end");
    e.append(el("div", "max-w-full rounded-xl border border-border-seam bg-surface-recessed px-4 py-2.5 text-sm leading-relaxed text-foreground break-words whitespace-pre-wrap [overflow-wrap:anywhere]", it.text), actions(it, true));
    return e;
  }
  if (it.kind === "assistant") {
    const e = el("div", "assistant group/message w-full text-sm font-normal leading-relaxed px-2");
    const body = el("div", "md max-w-none break-words text-sm leading-relaxed text-foreground");
    body.innerHTML = md.render(it.text); // markdown-it escapes raw HTML
    e.append(body, actions(it, false));
    return e;
  }
  if (it.kind !== "work") return el("div", it.kind + " px-2 text-sm leading-5 whitespace-pre-wrap break-words " + (it.kind === "error" ? "text-destructive" : "text-subtle-foreground"), it.text);
  const e = el("div", "work rounded-md text-muted-foreground w-full");
  const head = el("button", "items-center gap-1 overflow-hidden text-left text-sm text-subtle-foreground transition-colors hover:text-muted-foreground group/toggle cursor-pointer px-2 flex w-full max-w-full justify-start py-0 leading-5");
  head.append(el("span", "label min-w-0 truncate"), icon("chevright", chev));
  head.onclick = () => {
    it.open = !(it.open ?? state.expand);
    draw();
  };
  const f = fold();
  f.firstChild.firstChild.className += " kids px-2 pb-1 pt-0.5 flex min-w-0 flex-col";
  e.append(head, f);
  return e;
}

const chev = "icon12 pointer-events-none shrink-0 text-subtle-foreground/60 chev";
function fold() {
  const f = el("div", "fold grid transition-[grid-template-rows,opacity] duration-200 ease-out"), o = el("div", "overflow-hidden min-h-0");
  o.append(el("div"));
  f.append(o);
  return f;
}

function workRow(k, ic, verb, rest, body) {
  const e = el("div", "rounded-md text-muted-foreground w-full kid");
  const head = el("button", "items-center gap-1 overflow-hidden text-left text-sm text-muted-foreground transition-colors duration-150 hover:duration-0 hover:text-foreground group/toggle cursor-pointer px-0 flex w-full max-w-full justify-start py-0 leading-5");
  const line = el("span", "inline-flex min-w-0 items-center gap-1.5 kid-line");
  line.append(icon(ic, "icon14 shrink-0"));
  line.append(el("span", "shrink-0 whitespace-pre" + (k.kind === "bash" && k.out === null ? " shimmer" : ""), verb));
  line.append(el("span", "min-w-0 truncate whitespace-pre font-medium text-foreground opacity-70", rest));
  head.append(line, icon("chevright", chev));
  const f = fold();
  f.firstChild.firstChild.append(body);
  e.append(head, f);
  e.classList.toggle("open", !!k.open);
  head.onclick = () => {
    k.open = !k.open;
    e.classList.toggle("open", k.open);
  };
  return e;
}

function fillWork(e, it, live) {
  const label = e.querySelector("button > .label");
  label.textContent = live ? "Working" : "Worked for " + dur(it.secs);
  label.classList.toggle("shimmer", live);
  e.classList.toggle("open", it.open ?? state.expand);
  if (!it.dirty && e.dataset.filled) return;
  e.dataset.filled = "1";
  const kids = e.querySelector(".kids");
  kids.replaceChildren(...it.kids.map((k) => {
    if (k.kind === "narr") return el("div", "narr py-1 text-sm leading-relaxed text-foreground whitespace-pre-wrap break-words", k.text);
    if (k.kind === "think") return workRow(k, "brain", "Thought", k.text.trim().split("\n")[0], el("div", "py-1 pl-5 text-sm leading-relaxed whitespace-pre-wrap break-words", k.text));
    const body = el("div", "mt-1 rounded-md border border-border bg-surface-recessed px-3 py-2 font-mono text-xs whitespace-pre-wrap break-words");
    body.append(el("div", "cmd text-foreground", k.text));
    if (k.out) body.append(el("div", "out mt-2", k.out));
    return workRow(k, "terminal", k.out === null ? "Running" : "Ran", k.text.replace(/\s+/g, " "), body);
  }));
}

function renderChat() {
  const kids = chat.children;
  state.items.forEach((it, i) => {
    let e = it.el;
    if (!e || (it.dirty && it.kind !== "work")) {
      const old = e;
      e = it.el = buildItem(it);
      if (old && old.parentNode === chat) old.replaceWith(e);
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

const pctOf = (m) => (m.window > 0 ? Math.floor((m.ctx * 100) / m.window) : 0);

function renderMeter() {
  const ring = $("ring"), m = state.meter;
  ring.hidden = !state.sid || !m;
  if (ring.hidden) return;
  const pct = pctOf(m), c = state.cfg.Context || {}, len = 2 * Math.PI * 6.5;
  const colour = pct >= (c.StopPct || 95) ? "var(--afk-danger)" : pct >= (c.NudgePct || 80) ? "var(--afk-warn)" : "currentColor";
  ring.setAttribute("aria-label", "Context window " + pct + "% used");
  ring.innerHTML = '<svg viewBox="0 0 16 16" class="size-4 text-muted-foreground"><circle cx="8" cy="8" r="6.5" fill="none" stroke-width="3" class="stroke-border-hairline"/>' +
    '<circle cx="8" cy="8" r="6.5" fill="none" stroke-width="3" stroke-linecap="round" transform="rotate(-90 8 8)" stroke="' + colour + '" stroke-dasharray="' + len + '" stroke-dashoffset="' + len * (1 - Math.min(pct, 100) / 100) + '"/></svg>';
  if (pop.kind === "meter") fillMeter();
}
setInterval(() => { if (state.running) renderMeter(); }, 1000);

function fillMeter() {
  const m = state.meter;
  let secs = m.secs || 0;
  if (state.running) secs += (Date.now() - state.meterAt) / 1000;
  const g = el("div", "meter p-3 text-xs");
  for (const [k, v] of [
    ["context", pctOf(m) + "%   " + tok(m.ctx) + "/" + tok(m.window)],
    ["turn", String(m.turn)],
    ["cache", m.cache_pct + "%"],
    ["in", tok(m.in)],
    ["out", tok(m.out)],
    ["cost", "$" + (m.cost || 0).toFixed(2)],
    ["time", (secs / 60).toFixed(1) + "m"],
  ]) g.append(el("span", "text-muted-foreground", k), el("span", "tabular-nums", v));
  pop.box.replaceChildren(g);
}

let frame = 0;
function draw() {
  if (frame) return;
  frame = requestAnimationFrame(() => {
    frame = 0;
    renderChat();
    renderMeter();
    renderControls();
    const home = !state.sid && !state.items.length;
    $("main").classList.toggle("home", home);
    if (home) $("home").setAttribute("aria-current", "page");
    else $("home").removeAttribute("aria-current");
    $("actions").hidden = !state.sid;
    $("title").textContent = (state.info && state.info.name) || "";
    document.title = (state.info && state.info.name) || "afk";
  });
}

const levelName = (l) => ({ off: "Off", minimal: "Minimal", low: "Low", medium: "Medium", high: "High", xhigh: "Extra High", max: "Max" })[l] || l;

function renderControls() {
  const chip = $("model"), key = modelKey(), cut = key.indexOf("/");
  const parts = [];
  if (cut > 0) {
    parts.push(logo(key.slice(0, cut), "size-4 shrink-0"), el("span", "min-w-0 truncate", key.slice(cut + 1)), el("span", "shrink-0 text-subtle-foreground", levelName(thinkingNow())));
  } else parts.push(el("span", "min-w-0 truncate", "No model"));
  parts.push(icon("chevdown", "icon14 shrink-0 text-subtle-foreground/75"));
  chip.replaceChildren(...parts);
  const send = $("send");
  const stop = state.running && !state.menu;
  if (send.dataset.kind !== (stop ? "stop" : "send")) {
    send.dataset.kind = stop ? "stop" : "send";
    send.replaceChildren(icon(send.dataset.kind));
  }
  send.setAttribute("aria-label", stop ? "Stop" : "Send");
  send.disabled = !stop && !state.menu && !input.value.trim();
  $("sendbox").classList.toggle("opacity-50", send.disabled);
  input.placeholder = state.menu ? "" : state.sid ? "Ask for a follow-up..." : "Ask anything.";
}

// ---- popover ----------------------------------------------------------------

const pop = {
  box: $("pop"),
  kind: "",
  anchor: null,
  leave: null,
  open(kind, anchor, cls, place) {
    this.close();
    Object.assign(this, { kind, anchor });
    this.box.className = "fixed z-50 rounded-md border border-border bg-popover text-popover-foreground shadow-md outline-none overflow-hidden " + cls;
    this.box.replaceChildren();
    this.box.hidden = false;
    anchor.dataset.state = "open";
    this.place = place;
  },
  position() {
    if (!this.kind) return;
    const r = this.anchor.getBoundingClientRect(), b = this.box;
    let x = r.left, y;
    if (this.place === "above") y = r.top - b.offsetHeight - 4;
    else if (this.place === "above-end") { x = r.right - b.offsetWidth; y = r.top - b.offsetHeight - 4; }
    else if (this.place === "right") { x = r.right + 6; y = r.bottom - b.offsetHeight; }
    else y = r.bottom + 4;
    b.style.left = Math.max(4, Math.min(x, innerWidth - b.offsetWidth - 4)) + "px";
    b.style.top = Math.max(4, y) + "px";
  },
  close() {
    if (!this.kind) return;
    delete this.anchor.dataset.state;
    const leave = this.leave;
    Object.assign(this, { kind: "", anchor: null, leave: null });
    this.box.hidden = true;
    if (leave) leave();
  },
};
document.addEventListener("pointerdown", (ev) => {
  if (pop.kind && !pop.box.contains(ev.target) && !pop.anchor.contains(ev.target)) pop.close();
});
addEventListener("resize", () => pop.position());

const rowClass = "relative flex w-full cursor-default select-none items-center gap-2 rounded-sm px-2 text-xs outline-none hover:bg-state-hover hover:text-foreground transition-none py-[0.3125rem] text-left";
function menuRow(ic, label, fn) {
  const b = el("button", rowClass);
  b.type = "button";
  if (ic) b.append(icon(ic, "icon14 shrink-0"));
  b.append(el("span", "min-w-0 truncate flex-1", label));
  b.onclick = fn;
  return b;
}

// ---- model picker -----------------------------------------------------------

async function openPicker() {
  if (pop.kind === "model") return pop.close();
  let ps;
  try {
    ps = ((await rpc.call("catalog.models")) || []).filter((p) => p.models.length);
  } catch (e) {
    return notify(e.message, true);
  }
  if (!ps.length) return notify("No models: /login first", true);
  for (const p of ps) for (const m of p.models) if (m.reasoning) state.efforts[p.id + "/" + m.id] = m.efforts;
  const key = modelKey();
  let tab = ps.find((p) => key.startsWith(p.id + "/")) || ps[0], cur = -1, shown = [];
  pop.open("model", $("model"), "flex flex-col w-max min-w-64 max-w-80", "above");
  const tabs = el("div", "flex shrink-0 items-center gap-0.5 border-b border-border bg-background px-2.5 pt-1 tabs");
  const search = el("div", "shrink-0 border-b border-border px-1.5 py-1"), wrap = el("div", "relative");
  const q = el("input", "flex w-full rounded-md py-1 h-7 border-0 bg-transparent pl-8 pr-2 text-xs text-foreground outline-none");
  q.placeholder = "Search models";
  wrap.append(icon("magnify", "icon16 search-icon text-muted-foreground"), q);
  search.append(wrap);
  const listbox = el("div", "min-h-0 flex-1 overflow-y-auto overscroll-contain px-1 pb-1 pt-0 max-h-64");
  const think = el("div", "shrink-0 px-2 py-2.5 border-t border-border");
  pop.box.append(tabs, search, listbox, think);

  const pick = (it) => {
    setModel(it.id);
    renderThink();
    fillList();
  };
  function fillList() {
    const words = q.value.toLowerCase().split(/\s+/).filter(Boolean);
    shown = [];
    for (const p of words.length ? ps : [tab]) {
      for (const m of p.models) {
        const id = p.id + "/" + m.id;
        if (words.every((w) => (id + " " + p.name).toLowerCase().includes(w))) shown.push({ id, label: m.id });
      }
    }
    if (cur >= shown.length) cur = shown.length - 1;
    const rows = [el("div", "sticky top-0 z-10 bg-background px-2 text-xs font-medium text-muted-foreground pb-[0.3125rem] pt-2", "Model")];
    shown.forEach((it, i) => {
      const b = el("button", rowClass + " justify-between" + (i === cur ? " bg-state-hover text-foreground" : ""));
      b.type = "button";
      b.setAttribute("role", "option");
      b.append(el("span", "truncate", it.label), icon("check", "icon16 shrink-0 text-subtle-foreground" + (it.id === modelKey() ? "" : " opacity-0")));
      b.onclick = () => pick(it);
      rows.push(b);
    });
    listbox.replaceChildren(...rows);
    if (cur >= 0) rows[cur + 1].scrollIntoView({ block: "nearest" });
    pop.position();
  }
  function fillTabs() {
    tabs.replaceChildren(...ps.map((p) => {
      const b = el("button", "flex items-center justify-center border-b-2 h-7 w-6 " + (p === tab ? "border-foreground text-foreground" : "border-transparent text-muted-foreground hover:text-foreground"));
      b.type = "button";
      b.title = p.name;
      b.append(logo(p.id, "size-4"));
      b.onclick = () => {
        tab = p;
        q.value = "";
        cur = -1;
        fillTabs();
        fillList();
      };
      return b;
    }));
  }
  function renderThink() {
    const e = state.efforts[modelKey()];
    const ls = e && e.length ? ["off", ...e] : levels;
    const group = el("div", "items-center justify-center flex flex-wrap gap-1");
    for (const l of ls) {
      const b = el("button", "inline-flex items-center justify-center bg-transparent h-6 min-w-0 flex-auto shrink-0 whitespace-nowrap rounded-sm px-1 text-xs font-normal shadow-none hover:bg-state-hover hover:text-foreground data-[state=on]:bg-state-active data-[state=on]:text-foreground transition-none", levelName(l));
      b.type = "button";
      b.dataset.state = l === thinkingNow() ? "on" : "off";
      b.dataset.level = l;
      b.onclick = () => {
        setThinking(l);
        renderThink();
      };
      group.append(b);
    }
    think.replaceChildren(el("div", "text-xs font-medium text-muted-foreground mb-2 px-1", "Reasoning"), group);
  }
  q.oninput = () => {
    cur = q.value ? 0 : -1;
    fillList();
  };
  q.onkeydown = (ev) => {
    if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
      ev.preventDefault();
      if (shown.length) cur = (cur + (ev.key === "ArrowDown" ? 1 : -1) + shown.length) % shown.length;
      fillList();
    } else if (ev.key === "Enter") {
      ev.preventDefault();
      if (shown[cur]) pick(shown[cur]);
      pop.close();
    }
  };
  pop.leave = () => input.focus();
  fillTabs();
  renderThink();
  fillList();
  if (!matchMedia("(pointer: coarse)").matches) q.focus();
}

// ---- themes -----------------------------------------------------------------

function swatches(name) {
  const s = el("span", "swatch");
  for (const c of themes[name].swatch) {
    const sw = el("i");
    sw.style.background = c;
    s.append(sw);
  }
  return s;
}

function openSettings() {
  if (pop.kind === "settings") return pop.close();
  pop.open("settings", $("settings"), "p-1 w-52", "right");
  let choice = state.cfg.Theme;
  const names = Object.keys(themes), rows = [];
  const mark = () => rows.forEach((b, i) => b.classList.toggle("bg-state-hover", names[i] === choice));
  const preview = (t) => {
    choice = t;
    applyTheme(t);
    mark();
  };
  pop.box.append(el("div", "px-2 pt-1 pb-[0.3125rem] text-xs font-medium text-muted-foreground", "Theme"));
  for (const t of names) {
    const b = menuRow("", t, () => {
      preview(t);
      pop.close();
    });
    b.dataset.theme = t;
    b.append(swatches(t));
    b.onpointerenter = () => preview(t);
    b.onfocus = () => preview(t);
    rows.push(b);
    pop.box.append(b);
  }
  pop.box.append(el("div", "my-1 border-t border-border"), menuRow("key", "Login", () => {
    pop.close();
    drawer(false);
    run("/login");
  }));
  pop.box.onkeydown = (ev) => {
    if (ev.key !== "ArrowDown" && ev.key !== "ArrowUp") return;
    ev.preventDefault();
    const i = (names.indexOf(choice) + (ev.key === "ArrowDown" ? 1 : -1) + names.length) % names.length;
    rows[i].focus();
  };
  // whatever is on screen when the list goes away is the choice, as in the TUI
  pop.leave = () => {
    pop.box.onkeydown = null;
    if (choice !== state.cfg.Theme) setTheme(choice);
  };
  mark();
  pop.position();
  const at = rows[Math.max(0, names.indexOf(choice))];
  if (!matchMedia("(pointer: coarse)").matches) at.focus();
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
    const on = s.id === state.sid;
    const row = el("div", "session bb-sidebar-hover-actions-row group/thread-row flex w-full items-center gap-2 rounded-md pr-0 text-sm transition-none relative h-[var(--bb-sidebar-row-height)] cursor-pointer text-sidebar-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground bb-sidebar-accent-row select-none" + (on ? " on bg-sidebar-accent text-sidebar-accent-foreground" : ""));
    row.style.paddingLeft = "8px";
    const left = el("span", "relative flex min-w-0 flex-1 items-center self-stretch");
    const mark = el("span", "flex size-4 shrink-0 items-center justify-center mr-2 text-muted-foreground");
    mark.append(logo(s.provider, "size-3.5"));
    left.append(mark, el("span", "name min-w-0 truncate whitespace-pre" + (s.naming ? " shimmer" : ""), s.naming ? "naming" : s.name || "unnamed"));
    const slot = el("span", "relative shrink-0 h-7 w-7");
    if (s.running || (on && state.running)) {
      const spin = el("span", "bb-sidebar-hover-actions-fade absolute inset-0 flex items-center justify-center text-subtle-foreground");
      spin.append(icon("run", "icon16 spin running"));
      slot.append(spin);
    }
    const acts = el("div", "bb-sidebar-hover-actions absolute inset-y-0 right-0 z-10 flex items-center justify-end");
    const b = el("button", "regen inline-flex items-center justify-center h-7 w-7 text-subtle-foreground hover:text-muted-foreground hover:bg-state-hover relative m-0 shrink-0 cursor-pointer rounded-md p-0 outline-none");
    b.title = "Regenerate name";
    b.setAttribute("aria-label", "Regenerate name");
    b.append(icon("refresh"));
    b.onclick = (ev) => {
      ev.stopPropagation();
      regen(s.id);
    };
    acts.append(b);
    slot.append(acts);
    row.append(left, slot);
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
  dark: { dark: true, swatch: ["#a78bfa", "#86efac", "#fcd34d", "#f87171"], warn: "#fcd34d", danger: "#f87171" },
  light: { dark: false, swatch: ["#6d28d9", "#15803d", "#b45309", "#b91c1c"], warn: "#b45309", danger: "#b91c1c" },
  gray: { dark: true, canvas: "#17181a", ink: "#c9ccd1", swatch: ["#98a2b3", "#9bb5a3", "#c2b38c", "#c48d8d"], warn: "#c2b38c", danger: "#c48d8d" },
  mono: { dark: true, canvas: "#111111", ink: "#e4e4e7", swatch: ["#e4e4e7", "#a1a1aa", "#71717a", "#52525b"], warn: "#e4e4e7", danger: "#e4e4e7" },
};
const levels = ["off", "minimal", "low", "medium", "high", "xhigh"];
const compactAsk = "Your context is being compacted: write what must survive into a summary file and run `afk compact --summary FILE --keep N`.";

function applyTheme(name) {
  if (!themes[name]) name = "dark";
  const t = themes[name], root = document.documentElement;
  root.dataset.theme = name;
  root.classList.toggle("dark", t.dark);
  for (const k of ["canvas", "ink"]) {
    if (t[k]) root.style.setProperty("--" + k, t[k]);
    else root.style.removeProperty("--" + k);
  }
  root.style.setProperty("--afk-warn", t.warn);
  root.style.setProperty("--afk-danger", t.danger);
  const bg = getComputedStyle(document.body).backgroundColor;
  document.querySelector('meta[name="theme-color"]').content = bg;
}

const input = $("input"), secret = $("secret"), panel = $("panel"), list = $("list");

function fit() {
  input.style.height = "0";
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
  const say = () => el("div", "say px-2 py-1.5 text-xs leading-relaxed text-muted-foreground break-words");
  const row = (on) => {
    const b = el("button", "item " + rowClass + (on ? " sel bg-state-hover text-foreground" : ""));
    b.type = "button";
    return b;
  };
  if (!mn) {
    paletteMatches().forEach((c, i) => {
      const b = row(i === state.pal);
      b.append(el("span", "label shrink-0", c[0]), el("span", "hint min-w-0 truncate text-subtle-foreground", c[1]));
      b.onclick = () => run(c[0]);
      if (i === state.pal) selected = b;
      rows.push(b);
    });
  } else if (mn.stage === "apikey") {
    const d = say();
    d.textContent = "Paste your " + mn.target.label + " API key";
    rows.push(d);
  } else if (mn.stage === "confirm") {
    const d = say();
    d.textContent = "Signing in to " + mn.target.label + " with a subscription uses that vendor's own client identity. This may violate the provider's terms of service and the account can be suspended.";
    d.append(el("div", "ask mt-2 text-foreground", ["Type YES to continue", "Type SURE", "Type 100% to sign in"][mn.confirm]));
    rows.push(d);
  } else if (mn.stage === "oauth") {
    const d = say();
    if (!mn.url) d.append(el("span", "shimmer", "starting"));
    else {
      const a = el("a", "underline underline-offset-2 text-foreground", mn.url);
      a.href = mn.url;
      d.append(a);
      if (mn.code) {
        const c = el("div", "ask mt-2", "and enter ");
        c.append(el("code", "rounded bg-muted/70 px-1.5 py-0.5 font-mono text-xs text-foreground", mn.code));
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
        rows.push(el("div", "head px-2 pt-2 pb-[0.3125rem] text-xs font-medium text-muted-foreground", it.label));
        continue;
      }
      const i = n++;
      const b = row(i === mn.cur);
      if (mn.kind === "login") {
        b.classList.add(it.active ? "on" : "off");
        b.append(logo(it.provider, "size-3.5 shrink-0"));
      }
      b.append(el("span", "label min-w-0 truncate flex-1", it.label));
      if (it.hint) b.append(el("span", "hint shrink-0 text-subtle-foreground", it.hint));
      if (mn.kind === "login" && it.active) b.append(icon("check", "icon16 shrink-0 text-subtle-foreground"));
      if (mn.kind === "theme") {
        b.append(swatches(it.id));
        b.onpointermove = () => {
          if (state.menu !== mn || mn.cur === i) return;
          mn.cur = i;
          renderPanel();
        };
      }
      b.onclick = () => choose(it);
      if (i === mn.cur) {
        selected = b;
        if (mn.kind === "theme") applyTheme(it.id); // live preview
      }
      rows.push(b);
    }
  }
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
  const say = (text, cls) => el("div", "say px-2 py-1.5 text-xs text-muted-foreground" + (cls || ""), text);
  if (!list) return [say("fetching", " shimmer")];
  if (!list.length) return [say("no subscription signed in")];
  const num = (v) => (Number.isInteger(v) ? String(v) : v.toFixed(2));
  const amount = (v, unit) => (unit === "$" ? "$" + num(v) : num(v) + (unit ? " " + unit : ""));
  return list.map((u) => {
    const d = el("div", "usage px-2 py-1.5 text-xs");
    d.append(el("span", "font-medium text-foreground", u.name));
    if (u.plan) d.append(el("span", "ml-1.5 text-subtle-foreground", u.plan));
    if (u.error) d.append(el("div", "err mt-1 break-words", u.error));
    for (const w of u.windows || []) {
      const row = el("div", "win mt-1 text-muted-foreground"), p = w.used_pct;
      row.append(el("span", "", w.label));
      row.append(el("span", "pct tabular-nums" + (p >= 90 ? " bad" : p >= 70 ? " warn" : ""), p >= 0 ? Math.round(p) + "%" : ""));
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
      case "/model":
        closeMenu();
        return openPicker();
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

function setModel(id) {
  const cut = id.indexOf("/"), provider = id.slice(0, cut), model = id.slice(cut + 1);
  state.cfg.Model = id;
  remember("model", id);
  if (state.sid) {
    Object.assign(state.info, { provider, model });
    rpc.call("session.model", { id: state.sid, provider, model }).catch((e) => notify(e.message, true));
  }
  draw();
}

function setThinking(level) {
  state.cfg.Thinking = level;
  remember("thinking", level);
  if (state.sid) {
    state.info.thinking = level;
    rpc.call("session.thinking", { id: state.sid, level }).catch((e) => notify(e.message, true));
  }
  draw();
}

function setTheme(name) {
  state.cfg.Theme = name;
  applyTheme(name);
  remember("theme", name);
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
  switch (mn.kind) {
    case "thinking":
      return setThinking(it.id);
    case "theme":
      return setTheme(it.id);
    case "sessions":
      return openSession(it.id);
  }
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
  if (pop.kind) return pop.close();
  const mn = state.menu;
  if (mn && mn.kind === "theme") setTheme(document.documentElement.dataset.theme);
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

const mobile = matchMedia("(max-width: 767px)");
function drawer(open) {
  if (open) $("main").dataset.sidebarShelf = "open";
  else delete $("main").dataset.sidebarShelf;
  $("shell").classList.toggle("drawer", open);
}

$("toggle").onclick = () => {
  if (mobile.matches) return drawer(!$("main").dataset.sidebarShelf);
  const side = $("side");
  side.dataset.collapsible = side.dataset.collapsible ? "" : "rail";
  $("shell").classList.toggle("collapsed", !!side.dataset.collapsible);
};
$("main").addEventListener("pointerdown", (ev) => {
  if (!$("main").dataset.sidebarShelf) return;
  ev.preventDefault();
  ev.stopPropagation();
  drawer(false);
}, true);
$("new").onclick = $("home").onclick = () => {
  drawer(false);
  newSession();
};
$("search").onclick = () => {
  drawer(false);
  run("/sessions");
};
$("usage").onclick = () => {
  drawer(false);
  run("/usage");
};
$("settings").onclick = openSettings;
$("model").onclick = openPicker;
$("ring").onclick = () => {
  if (pop.kind === "meter") return pop.close();
  pop.open("meter", $("ring"), "", "above-end");
  fillMeter();
  pop.position();
};
$("actions").onclick = () => {
  if (pop.kind === "actions") return pop.close();
  pop.open("actions", $("actions"), "p-1 min-w-44", "below");
  pop.box.append(
    menuRow("refresh", "Regenerate name", () => { pop.close(); regen(state.sid); }),
    menuRow("compact", "Compact", () => { pop.close(); run("/compact"); }),
  );
  pop.position();
};
document.addEventListener("keydown", (ev) => {
  if (ev.key === "Escape" && pop.kind && ev.target !== input) pop.close();
});
$("composer").onsubmit = (ev) => {
  ev.preventDefault();
  if (state.running && !state.menu) return interrupt();
  if (state.menu || input.value.trim()) enter();
};
$("composer").onclick = (ev) => {
  if (ev.target === $("composer") && !input.hidden) input.focus();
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
