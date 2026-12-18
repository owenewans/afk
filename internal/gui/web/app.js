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
function setText(node, text) {
  if (node && node.textContent !== text) node.textContent = text;
}
// A row shows one line of a step. The engine lays out and paints the whole
// text even when all but 100 characters are cut off by the ellipsis, and a
// command can be a 40 KB heredoc, so the row gets a short head of it.
const ROW_TEXT_MAX = 220;
function firstLine(s) {
  if (!s) return "";
  let start = 0;
  while (start < s.length && (s.charCodeAt(start) <= 32)) start++;
  if (start >= s.length) return "";
  const nl = s.indexOf("\n", start);
  const end = Math.min(nl < 0 ? s.length : nl, start + ROW_TEXT_MAX * 2);
  return s.slice(start, end).replace(/^#+\s*/, "").trim().slice(0, ROW_TEXT_MAX);
}
function oneLine(s) {
  if (!s) return "";
  return s.slice(0, ROW_TEXT_MAX * 4).replace(/\s+/g, " ").trim().slice(0, ROW_TEXT_MAX);
}

// Pause CSS animations when window/tab is hidden so idle CPU stays at 0%.
document.addEventListener("visibilitychange", () => {
  document.documentElement.toggleAttribute("data-hidden", document.hidden);
});

// Icons are bb's (asset/bb-license) and Hugeicons (asset/hugeicons-license);
// provider logos are LobeHub's (asset/lobe-icons-license).
const icons = {
  plus: '<svg viewBox="0 0 24 24" fill="none"><path d="M12 4.5V19.5M19.5 12H4.5" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  file: '<svg viewBox="0 0 24 24" fill="none"><path d="M14 2.5H7C5.9 2.5 5 3.4 5 4.5V19.5C5 20.6 5.9 21.5 7 21.5H17C18.1 21.5 19 20.6 19 19.5V7.5L14 2.5ZM14 2.5V7.5H19" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  x: '<svg viewBox="0 0 24 24" fill="none"><path d="M18 6L6 18M6 6L18 18" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8"/></svg>',
  code: '<svg viewBox="0 0 24 24" fill="none"><path d="M17 8L18.84 9.85C19.61 10.63 20 11.02 20 11.5C20 11.98 19.61 12.37 18.84 13.15L17 15" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/><path d="M7 8L5.16 9.85C4.39 10.63 4 11.02 4 11.5C4 11.98 4.39 12.37 5.16 13.15L7 15" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/><path d="M14.5 4L9.5 20" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  bug: '<svg viewBox="0 0 24 24" fill="none"><path d="M3.01 4.99C2.89 6.05 3.55 8.42 6.49 8.42M17.6 8.38C18.84 8.58 21.11 7.5 21 5M20.99 21C21.05 19.94 20.18 17.55 17.6 17.42M6.45 17.47C5.65 17.23 3.01 18.33 3.01 21M9.33 6.12C9.35 5.1 9.85 3 12 3C13.92 3 14.59 4.62 14.68 6.12M6.26 9.42C6.38 8.64 7.29 6.81 9.37 6.63C11.46 6.56 14.34 6.59 14.88 6.67C15.59 6.73 17.3 7.44 17.75 9.42C17.91 10.44 17.83 11.88 17.85 12.72C17.82 13.56 17.92 15.26 17.76 16.14C17.64 17.1 16.99 18.47 16.1 19.31C14.78 20.72 11.16 22.21 8.04 19.45C6.42 17.89 6.31 16.38 6.19 15.78C6.16 15.46 6.16 13.88 6.17 12.36C6.14 11.05 6.17 9.78 6.26 9.42ZM3.01 12.9H5.95M20.99 12.9H18.12M12 16.5V20.28" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"/></svg>',
  db: '<svg viewBox="0 0 24 24" fill="none"><ellipse cx="12" cy="5" rx="8" ry="3" stroke="currentColor" stroke-width="1.5"/><path d="M20 12C20 13.66 16.42 15 12 15C7.58 15 4 13.66 4 12" stroke="currentColor" stroke-width="1.5"/><path d="M20 5V19C20 20.66 16.42 22 12 22C7.58 22 4 20.66 4 19V5" stroke="currentColor" stroke-width="1.5"/></svg>',
  terminal2: '<svg viewBox="0 0 24 24" fill="none"><path d="M7 8L9.5 10.25L7 12.5" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/><path d="M11.5 13H15" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/><rect x="3" y="3.5" width="18" height="17" rx="4" stroke="currentColor" stroke-width="1.5"/></svg>',
  bolt: '<svg viewBox="0 0 24 24" fill="none"><path d="M13 2.5L4.5 13.5H11.5L10.5 21.5L19.5 10.5H12.5L13 2.5Z" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  flask: '<svg viewBox="0 0 24 24" fill="none"><path d="M9.5 3V8.2L4.8 16.8C3.9 18.5 5.1 20.5 7 20.5H17C18.9 20.5 20.1 18.5 19.2 16.8L14.5 8.2V3" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/><path d="M8 3H16M7 13.5H17" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"/></svg>',
  cog: '<svg viewBox="0 0 24 24" fill="none"><circle cx="12" cy="12" r="3.25" stroke="currentColor" stroke-width="1.5"/><path d="M12 2.75V5M12 19V21.25M4.75 12H2.5M21.5 12H19.25M6.4 6.4L4.8 4.8M19.2 19.2L17.6 17.6M17.6 6.4L19.2 4.8M4.8 19.2L6.4 17.6" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"/></svg>',
  globe: '<svg viewBox="0 0 24 24" fill="none"><circle cx="12" cy="12" r="9.25" stroke="currentColor" stroke-width="1.5"/><path d="M8.2 12C8.2 17.2 12 21.25 12 21.25C12 21.25 15.8 17.2 15.8 12C15.8 6.8 12 2.75 12 2.75C12 2.75 8.2 6.8 8.2 12Z" stroke="currentColor" stroke-width="1.5"/><path d="M3.2 9H20.8M3.2 15H20.8" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"/></svg>',
  lock: '<svg viewBox="0 0 24 24" fill="none"><rect x="4.5" y="9.5" width="15" height="11.5" rx="3" stroke="currentColor" stroke-width="1.5"/><path d="M8 9.5V6.75C8 4.54 9.79 2.75 12 2.75C14.21 2.75 16 4.54 16 6.75V9.5M12 14V16.5" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"/></svg>',
  send2: '<svg viewBox="0 0 24 24" fill="none"><path d="M20.5 3.5L10.8 13.2M20.5 3.5L14.2 20.5L10.8 13.2L3.5 9.8L20.5 3.5Z" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  chat: '<svg viewBox="0 0 24 24" fill="none"><path d="M12 20.5C16.97 20.5 21 16.69 21 12C21 7.31 16.97 3.5 12 3.5C7.03 3.5 3 7.31 3 12C3 13.86 3.63 15.58 4.71 16.98L3.5 20.5L7.41 19.35C8.77 20.08 10.34 20.5 12 20.5Z" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  phone: '<svg viewBox="0 0 24 24" fill="none"><path d="M12 19H12.01" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="2"/><path d="M13.5 2H10.5C8.14 2 6.96 2 6.23 2.73C5.5 3.46 5.5 4.64 5.5 7V17C5.5 19.36 5.5 20.54 6.23 21.27C6.96 22 8.14 22 10.5 22H13.5C15.86 22 17.04 22 17.77 21.27C18.5 20.54 18.5 19.36 18.5 17V7C18.5 4.64 18.5 3.46 17.77 2.73C17.04 2 15.86 2 13.5 2Z" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  edit: '<svg viewBox="0 0 24 24" fill="none"><path d="M15.8 4.7L19.3 8.2M4.5 19.5L8.6 18.7L19.5 7.8C20.2 7.1 20.2 6 19.5 5.3L18.7 4.5C18 3.8 16.9 3.8 16.2 4.5L5.3 15.4L4.5 19.5Z" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  key: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="15" r="4.25"/><path d="m11.2 11.8 8.3-8.3M16 6.5l2.8 2.8"/></svg>',
  toggle: '<svg viewBox="0 0 24 24" fill="none"><path d="M2 12C2 8.31 2 6.47 2.81 5.16C3.11 4.68 3.49 4.25 3.92 3.92C5.08 3 6.72 3 10 3H14C17.28 3 18.92 3 20.08 3.92C20.51 4.25 20.89 4.68 21.19 5.16C22 6.47 22 8.31 22 12C22 15.69 22 17.53 21.19 18.84C20.89 19.33 20.51 19.75 20.08 20.08C18.92 21 17.28 21 14 21H10C6.72 21 5.08 21 3.92 20.08C3.49 19.75 3.11 19.33 2.81 18.84C2 17.53 2 15.69 2 12Z" stroke="currentColor" stroke-width="1.5"/><path d="M9.5 3V21" stroke="currentColor" stroke-linejoin="round" stroke-width="1.5"/><path d="M5 7H6M5 10H6" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  search: '<svg viewBox="0 0 24 24" fill="none"><circle cx="11" cy="11" r="7.25" stroke="currentColor" stroke-width="1.5"/><path d="M16.5 16.5L20.5 20.5" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"/></svg>',
  settings: '<svg viewBox="0 0 24 24" fill="none"><path d="M3.956 10.583L3.033 9.071a1.5 1.5 0 0 1-.016-1.538l.619-1.062a1.5 1.5 0 0 1 1.326-.744l1.73.035c.235.005.462-.075.652-.214.452-.331.94-.615 1.457-.847.211-.095.392-.25.504-.452l.816-1.47a1.5 1.5 0 0 1 1.311-.771h1.262a1.5 1.5 0 0 1 1.311.772l.816 1.469c.112.203.292.358.504.452.517.232 1.005.516 1.457.847.19.139.417.219.652.214l1.73-.035a1.5 1.5 0 0 1 1.326.744l.619 1.062a1.5 1.5 0 0 1-.016 1.538l-.924 1.512c-.12.197-.167.43-.145.661.047.505.047 1.023 0 1.528-.022.23.024.463.145.661l.924 1.512a1.5 1.5 0 0 1 .016 1.537l-.619 1.063a1.5 1.5 0 0 1-1.326.744l-1.73-.036a1.12 1.12 0 0 0-.652.214c-.452.331-.94.616-1.457.847-.212.095-.392.25-.504.453l-.816 1.469a1.5 1.5 0 0 1-1.311.772h-1.262a1.5 1.5 0 0 1-1.311-.772l-.816-1.47a1.12 1.12 0 0 0-.504-.452 8.2 8.2 0 0 1-1.457-.847 1.12 1.12 0 0 0-.652-.214l-1.73.036a1.5 1.5 0 0 1-1.326-.745l-.619-1.062a1.5 1.5 0 0 1 .016-1.537l.924-1.512c.12-.198.167-.431.145-.661a8.3 8.3 0 0 1 0-1.528c.022-.23-.024-.463-.145-.66Z" stroke="currentColor" stroke-width="1.5"/><circle cx="12.06" cy="12.01" r="3.25" stroke="currentColor" stroke-width="1.5"/></svg>',
  usage: '<svg viewBox="0 0 24 24" fill="none"><path d="M8 9V17M13 5V17M18 13V17" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/><path d="M3 3V13C3 16.77 3 18.66 4.17 19.83C5.34 21 7.23 21 11 21H21" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  new: '<svg viewBox="0 0 24 24" fill="none"><path d="M12 21.5C17.25 21.5 21.5 17.25 21.5 12C21.5 6.75 17.25 2.5 12 2.5C6.75 2.5 2.5 6.75 2.5 12C2.5 13.34 2.66 14.56 3.12 15.7C3.82 17.44 3.68 18.92 2.5 20.5C3.86 21.16 5.87 21.14 7 20.07C8.45 20.97 10.16 21.5 12 21.5Z" stroke="currentColor" stroke-linecap="square" stroke-linejoin="round" stroke-width="1.5"/><path d="M15.5 12H8.5M12 8.5V15.5" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/></svg>',
  dots: '<svg viewBox="0 0 24 24" fill="none"><circle cx="6" cy="12" r="1.35" fill="currentColor"/><circle cx="12" cy="12" r="1.35" fill="currentColor"/><circle cx="18" cy="12" r="1.35" fill="currentColor"/></svg>',
  chevdown: '<svg viewBox="0 0 16 16" fill="none"><path d="M4.25 6.25L8 10L11.75 6.25" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  chevright: '<svg viewBox="0 0 16 16" fill="none"><path d="M6 4.25L9.75 8L6 11.75" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  send: '<svg viewBox="0 0 24 24" fill="none"><path d="M20 3V5.08C20 7.08 20 8.08 19.85 8.92C19.05 13.52 15.09 17.14 10.04 17.87C9.13 18 7.19 18 5 18" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.6"/><path d="M7 21C6.39 20.41 4 18.84 4 18C4 17.16 6.39 15.59 7 15" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.6"/></svg>',
  arrowdown: '<svg viewBox="0 0 24 24" fill="none"><path d="M12 5V18.5M12 18.5L6.5 13M12 18.5L17.5 13" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>',
  copy: '<svg viewBox="0 0 24 24" fill="none"><rect x="8.5" y="8.5" width="11.5" height="11.5" rx="2.5" stroke="currentColor" stroke-width="1.5"/><path d="M15.5 8.5V6.5C15.5 5.12 14.38 4 13 4H6.5C5.12 4 4 5.12 4 6.5V13C4 14.38 5.12 15.5 6.5 15.5H8.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>',
  terminal: '<svg viewBox="0 0 24 24" fill="none"><path d="M7.5 8L10 10.25L7.5 12.5" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5"/><path d="M11.5 13H15.5" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"/><rect x="3" y="3.5" width="18" height="17" rx="3.5" stroke="currentColor" stroke-width="1.5"/></svg>',
  magnify: '<svg viewBox="0 0 24 24" fill="none"><circle cx="11" cy="11" r="7.25" stroke="currentColor" stroke-width="1.5"/><path d="M16.5 16.5L20.5 20.5" stroke="currentColor" stroke-linecap="round" stroke-width="1.5"/></svg>',
  check: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12.5 4.5 4.5L19 7.5"/></svg>',
  stop: '<svg viewBox="0 0 24 24" fill="none"><rect x="6.5" y="6.5" width="11" height="11" rx="2" fill="currentColor"/></svg>',
  pin: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"/><path d="M5 17h14v-1.8a2 2 0 0 0-1.1-1.8l-1.8-.9A2 2 0 0 1 15 10.8V6h1a2 2 0 0 0 0-4H8a2 2 0 0 0 0 4h1v4.8a2 2 0 0 1-1.1 1.8l-1.8.9A2 2 0 0 0 5 15.2Z"/></svg>',
  refresh: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M20 12a8 8 0 1 1-2.3-5.6L20 8.5"/><path d="M20 3.5v5h-5"/></svg>',
  brain: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5a3 3 0 0 0-6 .5A3.5 3.5 0 0 0 4 12a3.5 3.5 0 0 0 3 5.5A2.6 2.6 0 0 0 12 19zM12 5a3 3 0 0 1 6 .5 3.5 3.5 0 0 1 2 6.5 3.5 3.5 0 0 1-3 5.5A2.6 2.6 0 0 1 12 19z"/></svg>',
  compact: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5 4h14M5 20h14M12 7v4M12 17v-4M9 9l3 3 3-3M9 15l3-3 3 3"/></svg>',
  run: '<svg viewBox="0 0 24 24" fill="none"><circle cx="12" cy="12" r="8.25" stroke="currentColor" stroke-opacity="0.25" stroke-width="1.8"/><path d="M20.25 12A8.25 8.25 0 0 0 12 3.75" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>',
  wrap: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16M4 12h13a3 3 0 0 1 0 6h-4m0 0 2.5-2.5M13 18l2.5 2.5M4 18h5"/></svg>',
};

// An icon is one element painted through a CSS mask, in the text colour. An
// inline <svg> is five elements to style and lay out, which costs ten times
// more, and a long session shows hundreds of icons.
// .i-name is an icon element, .ib-name a button that is nothing but its icon,
// .ia-name puts the icon after the content.
{
  let css = "";
  for (const name in icons) {
    const svg = icons[name].replace("<svg ", '<svg xmlns="http://www.w3.org/2000/svg" ');
    const url = 'url("data:image/svg+xml,' + encodeURIComponent(svg) + '")';
    css += ".i-" + name + ",.ib-" + name + "::before,.ia-" + name + "::after{-webkit-mask-image:" + url + ";mask-image:" + url + "}\n";
  }
  const st = document.createElement("style");
  st.textContent = css;
  document.head.append(st);
}

function icon(name, cls) {
  return el("span", "icon " + (cls || "icon16") + " i-" + (icons[name] ? name : "chat"));
}
function iconButton(name, cls) {
  const b = el("button", cls + " ib ib-" + name);
  b.type = "button";
  return b;
}
document.querySelectorAll("[data-icon]").forEach((e) => {
  const name = e.dataset.icon;
  if (!icons[name]) return;
  if (e.tagName === "BUTTON") e.classList.add("ib", "ib-" + name);
  else e.classList.add("i-" + name);
});

const logos = {
  anthropic: "claude", antigravity: "antigravity", cerebras: "cerebras", copilot: "githubcopilot", deepseek: "deepseek",
  "fireworks-ai": "fireworks", "github-copilot": "githubcopilot", google: "gemini", "google-vertex": "gemini", groq: "groq",
  mistral: "mistral", moonshotai: "moonshot", nvidia: "nvidia", openai: "openai", "openai-codex": "openai", openrouter: "openrouter",
  togetherai: "together", xai: "grok", zai: "zai",
};

const sessionIcons = {
  code: "code", bug: "bug", db: "db", terminal: "terminal2", bolt: "bolt",
  flask: "flask", cog: "cog", globe: "globe", lock: "lock", send: "send2",
};

function logo(provider, cls) {
  const s = el("span", "logo " + (cls || "size-4")), l = logos[provider];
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

// ---- Interface Scale / DPI Zoom (snapped to integer root pixels) ------------

const SCALE_STEPS = [13, 14, 15, 16, 17, 18, 19, 20, 22];
const DEFAULT_ROOT_PX = 16;

function currentRootPx() {
  try {
    const saved = Number(localStorage.getItem("afk-root-px"));
    if (SCALE_STEPS.includes(saved)) return saved;
  } catch {}
  return DEFAULT_ROOT_PX;
}

function scalePct(px) {
  return Math.round((px / DEFAULT_ROOT_PX) * 100);
}

function applyScale(px, toastIt) {
  if (!SCALE_STEPS.includes(px)) px = DEFAULT_ROOT_PX;
  document.documentElement.style.setProperty("--afk-root-px", px + "px");
  try { localStorage.setItem("afk-root-px", String(px)); } catch {}
  fit();
  pop.position();
  if (toastIt) notify("Scale " + scalePct(px) + "%");
}

function stepScale(dir, toastIt) {
  const cur = currentRootPx();
  const idx = SCALE_STEPS.indexOf(cur);
  const next = SCALE_STEPS[Math.max(0, Math.min(SCALE_STEPS.length - 1, idx + dir))];
  if (next !== cur) applyScale(next, toastIt);
}

document.documentElement.style.setProperty("--afk-root-px", currentRootPx() + "px");

// ---- Resizable Sidebar Persistence ------------------------------------------

const DEFAULT_SIDEBAR_W = 260;
const sideSpacerEl = document.querySelector(".side-spacer");
const sidePanelEl = document.querySelector('[data-sidebar="panel"]');
function applySidebarWidth(w, save) {
  const clamped = Math.max(210, Math.min(420, Math.round(w)));
  const px = clamped + "px";
  if (sideSpacerEl) sideSpacerEl.style.setProperty("--sidebar-w", px);
  if (sidePanelEl) sidePanelEl.style.setProperty("--sidebar-w", px);
  if (save) {
    try { localStorage.setItem("afk-sidebar-w", String(clamped)); } catch {}
  }
}
try {
  const sw = Number(localStorage.getItem("afk-sidebar-w"));
  if (sw >= 210 && sw <= 420) applySidebarWidth(sw, false);
} catch {}

$("side-resize").addEventListener("dblclick", () => applySidebarWidth(DEFAULT_SIDEBAR_W, true));
$("side-resize").addEventListener("mousedown", (ev) => {
  if (ev.button !== 0) return;
  ev.preventDefault();
  const startX = ev.clientX;
  const startW = $("side").querySelector('[data-sidebar="panel"]').getBoundingClientRect().width;
  document.body.classList.add("resizing");
  let latest = startW;
  const onMove = (e) => {
    latest = startW + (e.clientX - startX);
    applySidebarWidth(latest, false);
  };
  const onUp = () => {
    document.body.classList.remove("resizing");
    window.removeEventListener("mousemove", onMove);
    window.removeEventListener("mouseup", onUp);
    applySidebarWidth(latest, true);
  };
  window.addEventListener("mousemove", onMove);
  window.addEventListener("mouseup", onUp);
});

// ---- Connection -------------------------------------------------------------

// appMode: the desktop window, which is Chromium showing what afk-gui serves
const appMode = new URLSearchParams(location.search).has("app");
const native = location.protocol === "afk:" || location.protocol === "wails:" || location.hostname === "wails.localhost" || !!(window.go && window.go.main);

const rpc = {
  next: 1,
  waiting: new Map(),
  send: null,
  close: null,
  call(method, params, timeoutMs) {
    if (!this.send) return Promise.reject(new Error("connection closed"));
    const id = this.next++;
    return new Promise((ok, fail) => {
      let timer = 0;
      const done = (fn, v) => {
        if (timer) clearTimeout(timer);
        fn(v);
      };
      this.waiting.set(id, { ok: (v) => done(ok, v), fail: (e) => done(fail, e) });
      if (timeoutMs > 0) {
        timer = setTimeout(() => {
          if (!this.waiting.delete(id)) return;
          fail(new Error("request timed out"));
        }, timeoutMs);
      }
      try {
        this.send(JSON.stringify({ id, method, params }));
      } catch (e) {
        this.waiting.delete(id);
        done(fail, e);
      }
    });
  },
  receive(line) {
    lastRx = Date.now();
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
    history.replaceState(null, "", location.pathname + (appMode ? "?app=1" : ""));
  }
  return localStorage.getItem("afk-token") || "";
}

let nativeGen = 0, wsGen = 0, activeWs = null, lastRx = 0, hiddenAt = 0;
let hadConnected = false, reconnTimer = 0, reconnAttempt = 0, offlineTimer = 0, probing = false;

function clearTimers() {
  if (reconnTimer) { clearTimeout(reconnTimer); reconnTimer = 0; }
  if (offlineTimer) { clearTimeout(offlineTimer); offlineTimer = 0; }
}

function closeActiveWs() {
  const ws = activeWs;
  activeWs = null;
  wsGen++;
  if (ws) {
    ws.onopen = ws.onmessage = ws.onclose = ws.onerror = null;
    try { ws.close(); } catch {}
  }
}

function open() {
  if (native) {
    return window.go.main.App.Connect().then((gen) => {
      nativeGen = gen;
      rpc.send = (line) => window.go.main.App.Send(line);
    });
  }
  closeActiveWs();
  const gen = wsGen;
  return new Promise((ok, fail) => {
    const scheme = location.protocol === "https:" ? "wss://" : "ws://";
    const ws = new WebSocket(scheme + location.host + "/ws?token=" + encodeURIComponent(token()));
    activeWs = ws;
    let settled = false;
    const dialTimer = setTimeout(() => {
      if (settled || gen !== wsGen) return;
      settled = true;
      closeActiveWs();
      fail(new Error("connection timed out"));
    }, 6000);
    ws.onopen = () => {
      if (gen !== wsGen) { try { ws.close(); } catch {} return; }
      clearTimeout(dialTimer);
      settled = true;
      lastRx = Date.now();
      rpc.send = (line) => {
        if (gen !== wsGen || ws.readyState !== WebSocket.OPEN) throw new Error("connection closed");
        ws.send(line);
      };
      rpc.close = () => {
        if (gen === wsGen) closeActiveWs();
      };
      ok();
    };
    ws.onmessage = (e) => {
      if (gen !== wsGen) return;
      rpc.receive(e.data);
    };
    ws.onclose = () => {
      if (gen !== wsGen) return;
      clearTimeout(dialTimer);
      activeWs = null;
      if (!settled) {
        settled = true;
        fail(new Error("connection closed"));
      } else if (rpc.send) {
        lost();
      }
    };
    ws.onerror = () => {};
  });
}

function scheduleReconnect(immediate) {
  if (native || document.hidden || reconnTimer || connecting) return;
  const delay = immediate ? 150 : Math.min(8000, Math.round(450 * Math.pow(1.6, Math.min(reconnAttempt, 7))));
  reconnAttempt++;
  reconnTimer = setTimeout(() => {
    reconnTimer = 0;
    if (!document.hidden && !rpc.send) connect();
  }, delay);
}

function lost(immediate) {
  closeActiveWs();
  rpc.dropped();
  state.running = false;
  if (native) {
    $("offline").hidden = false;
    return;
  }
  // Brief mobile Wi-Fi drops recover silently before showing the blocking overlay.
  if (hadConnected && !document.hidden) {
    if (!offlineTimer && $("offline").hidden) {
      offlineTimer = setTimeout(() => {
        offlineTimer = 0;
        if (!rpc.send) $("offline").hidden = false;
      }, 2500);
    }
  } else {
    $("offline").hidden = false;
  }
  scheduleReconnect(!!immediate);
}

let connecting = false;
async function connect(manual) {
  if (connecting) return;
  if (manual) {
    clearTimers();
    reconnAttempt = 0;
    if (window.afkAndroid?.resetProxy) {
      try { window.afkAndroid.resetProxy(); } catch {}
    }
  }
  connecting = true;
  const b = $("reconnect");
  b.textContent = "Connecting…";
  try {
    await open();
    state.cfg = await rpc.call("config.get", undefined, 8000);
    await systemTheme();
    applyTheme(state.cfg.Theme);
    state.sessions = (await rpc.call("session.list", undefined, 8000)) || [];
    loadNames();
    if (state.sid) await attach(state.sid, hadConnected);
    hadConnected = true;
    reconnAttempt = 0;
    clearTimers();
    $("offline").hidden = true;
    draw();
    renderSessions();
  } catch {
    if (!native) closeActiveWs();
    rpc.dropped();
    if (manual || !hadConnected || reconnAttempt >= 2) {
      if (offlineTimer) { clearTimeout(offlineTimer); offlineTimer = 0; }
      $("offline").hidden = false;
    }
    if (!native) scheduleReconnect(false);
  }
  b.textContent = "Reconnect";
  connecting = false;
}

// Verify an existing WebSocket is truly alive after sleep/network change, or reconnect at once.
function probeAlive(refreshSessions) {
  if (native || probing || connecting) return;
  if (!rpc.send) {
    clearTimers();
    reconnAttempt = 0;
    connect();
    return;
  }
  probing = true;
  rpc.call("ping", undefined, 2500).then(() => {
    probing = false;
    if (refreshSessions && rpc.send) {
      rpc.call("session.list", undefined, 6000).then((list) => {
        if (!list) return;
        state.sessions = list;
        sortSessions();
        renderSessions();
        if (state.sid) {
          const cur = list.find((x) => x.id === state.sid);
          if (cur && cur.running !== state.running) attach(state.sid, true).catch(() => {});
        }
      }, () => {});
    }
  }, () => {
    probing = false;
    if (rpc.send) lost(true);
    else {
      clearTimers();
      reconnAttempt = 0;
      connect();
    }
  });
}

window.afkResume = () => {
  if (native) return;
  const away = hiddenAt ? Date.now() - hiddenAt : 0;
  hiddenAt = 0;
  probeAlive(away > 4000);
};
window.afkOffline = () => {
  if (native) return;
  reconnAttempt = 0;
};

if (!native) {
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) {
      hiddenAt = Date.now();
      if (reconnTimer) { clearTimeout(reconnTimer); reconnTimer = 0; }
    } else {
      window.afkResume();
    }
  });
  window.addEventListener("online", () => window.afkResume());
  window.addEventListener("pageshow", (ev) => { if (ev.persisted) window.afkResume(); });
  // Client-side idle heartbeat detects half-open mobile sockets before the user hits Send.
  setInterval(() => {
    if (!document.hidden && rpc.send && !connecting && Date.now() - lastRx > 22000) probeAlive(false);
  }, 15000);
}

// ---- State & Event Stream ---------------------------------------------------

const state = {
  cfg: { Theme: "dark", Model: "", Thinking: "medium" },
  sessions: [],
  searchOpen: false,
  filter: "",
  sid: "",
  info: null,
  items: [],
  first: 0, // the oldest message that is built; earlier ones are built at idle
  work: -1,
  running: false,
  meter: null,
  meterAt: 0,
  expand: false,
  efforts: {},
  names: {},
  menu: null,
  pal: 0,
};

function stripAnsi(s) {
  return s.replace(/\x1b\[[0-9;?]*[a-zA-Z]/g, "");
}


function quickExitCode(raw) {
  if (!raw) return null;
  const tail = raw.slice(-96);
  const m = /\[exit (-?\d+)\]\s*(?:\[afk\][^\n]*\s*)?$/.exec(tail);
  return m ? Number(m[1]) : null;
}

function ensureParsedOut(k) {
  if (k.out === undefined && k.raw !== undefined) {
    const parsed = parseToolOutput(k.raw);
    k.out = parsed.out;
    k.outLen = parsed.out.length;
    k.raw = undefined;
    if (parsed.exit !== null) k.exit = parsed.exit;
  }
  return k.out;
}

function parseToolOutput(raw) {
  const lines = stripAnsi(raw || "")
    .split("\n")
    .filter((l) => !l.startsWith("[afk] "));
  while (lines.length && lines[lines.length - 1].trim() === "") lines.pop();
  let exit = null;
  if (lines.length) {
    const m = /^\[exit (-?\d+)\]$/.exec(lines[lines.length - 1].trim());
    if (m) {
      exit = Number(m[1]);
      lines.pop();
    }
  }
  return { out: lines.join("\n").replace(/\s+$/, ""), exit };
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
      out.push({
        kind: "user",
        text: textOf(m),
        files: (m.parts || []).filter((p) => p.kind === "file").map((p) => p.text),
        at: Date.parse(m.at),
      });
      newWork(m.at);
    } else if (m.role === "assistant") {
      if (!work) newWork(m.at);
      let text = "";
      const calls = [];
      for (const p of m.parts || []) {
        if (p.kind === "thinking" && !p.redacted && p.text) work.kids.push({ kind: "think", text: p.text });
        else if (p.kind === "text") text += p.text || "";
        else if (p.kind === "tool_call") calls.push({ kind: "bash", id: p.id, text: commandOf(p.args), out: null, exit: null });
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
      const raw = textOf(m);
      const ex = quickExitCode(raw);
      for (const k of work.kids) {
        if (k.kind === "bash" && k.id === m.tool_call_id) {
          k.raw = raw;
          k.out = undefined;
          k.exit = ex;
        }
      }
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
      state.items.push(
        { kind: "user", text: e.text || "", files: e.files || [], at: Date.now(), fresh: true },
        { kind: "work", start: Date.now(), secs: 0, kids: [], fresh: true }
      );
      state.work = state.items.length - 1;
      state.running = true;
      touch(w);
      scrollToEnd();
      sessionActive(state.sid, true);
      break;
    case "thinking": {
      if (!w) break;
      const k = w.kids[w.kids.length - 1];
      if (k && k.kind === "think") {
        k.text += e.text;
        k.streaming = true;
      } else {
        w.kids.push({ kind: "think", text: e.text, streaming: true });
      }
      touch(w);
      break;
    }
    case "text":
      if (w) for (const k of w.kids) if (k.streaming) k.streaming = false;
      if (!last || last.kind !== "assistant" || state.items.length - 1 <= state.work) {
        state.items.push({ kind: "assistant", text: "", at: Date.now(), fresh: true });
      }
      state.items[state.items.length - 1].text += e.text;
      touch(state.items[state.items.length - 1]);
      break;
    case "tool":
      if (!w) break;
      for (const k of w.kids) if (k.streaming) k.streaming = false;
      if (last && last.kind === "assistant" && state.items.length - 1 > state.work) {
        w.kids.push({ kind: "narr", text: last.text });
        state.items.pop();
      }
      w.kids.push({ kind: "bash", id: e.id, text: commandOf(e.text), out: null, exit: null });
      touch(w);
      break;
    case "tool_result": {
      if (!w) break;
      const raw = e.text || "";
      const ex = quickExitCode(raw);
      for (const k of w.kids) {
        if (k.kind === "bash" && k.id === e.id) {
          k.raw = raw;
          k.out = undefined;
          k.exit = ex;
        }
      }
      touch(w);
      break;
    }
    case "notice":
    case "error":
      state.items.push({ kind: e.type, text: e.text, fresh: true });
      break;
    case "idle":
      state.running = false;
      sessionActive(state.sid, false);
      if (canSee(state.sid)) markSeen(state.sid);
      if (w) for (const k of w.kids) if (k.streaming) k.streaming = false;
      retryPictures();
      if (w && w.start > 0) w.secs = (Date.now() - w.start) / 1000;
      touch(w);
      if (last && last.kind === "assistant") touch(last);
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
    if (p.session === want) early.push(p.event);
    else if (p.session === state.sid && !want) applyEvent(p.event);
  } else if (method === "session.changed") {
    const i = state.sessions.findIndex((s) => s.id === p.id);
    if (i < 0) state.sessions.unshift(p);
    else state.sessions[i] = p;
    if (p.id === state.sid && state.info) {
      state.info.name = p.name;
      state.info.icon = p.icon;
      state.info.pinned = p.pinned;
      state.info.unseen = p.unseen;
    }
    if (p.unseen && !p.running && canSee(p.id)) {
      p.unseen = false;
      if (state.info && state.info.id === p.id) state.info.unseen = false;
      rpc.call("session.seen", { id: p.id }).catch(() => {});
    }
    sortSessions();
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
    else {
      notify("Signed in to " + mn.target.label);
      loadNames();
    }
  }
}

let want = null, flight = null, early = [];

let wantKeepScroll = false;

function attach(id, keepScroll) {
  want = id;
  wantKeepScroll = !!keepScroll;
  state.sid = id;
  renderSessions();
  if (!flight) flight = pump().finally(() => { flight = null; });
  return flight;
}

async function pump() {
  while (want) {
    const id = want;
    const keepScroll = wantKeepScroll && state.info && state.info.id === id;
    wantKeepScroll = false;
    const wasStick = stick, prevTop = scroller.scrollTop;
    early = [];
    let res;
    try {
      res = await rpc.call("session.attach", { id }, 12000);
    } catch (e) {
      if (want !== id) continue;
      want = null;
      state.sid = state.info ? state.info.id : "";
      renderSessions();
      throw e;
    }
    if (want !== id) continue;
    want = null;
    state.info = res.info;
    state.items = itemsFromMessages(res.messages);
    state.first = Math.max(0, state.items.length - VIEW_FIRST);
    state.work = -1;
    for (let i = state.items.length - 1; i >= 0; i--) {
      if (state.items[i].kind === "work") { state.work = i; break; }
    }
    state.running = res.info.running;
    state.meter = res.info.meter;
    state.meterAt = Date.now();
    for (const e of early.splice(0)) if (e.type !== "resync") applyEvent(e);
    if (!state.running && !document.hidden) markSeen(id);
    draw();
    renderSessions();
    if (!keepScroll || wasStick) scrollToEnd();
    else requestAnimationFrame(() => { scroller.scrollTop = lastTop = prevTop; });
  }
}

function newSession() {
  want = null;
  if (state.sid) rpc.call("session.detach").catch(() => {});
  Object.assign(state, { sid: "", info: null, items: [], first: 0, work: -1, running: false, meter: null });
  draw();
  renderSessions();
  input.focus();
}

function openSession(id) {
  drawer(false);
  if (id === "new") return newSession();
  if (id === state.sid && !want) return;
  attach(id).catch((e) => notify(e.message, true));
}

function modelKey() {
  if (state.info && state.info.provider) return state.info.provider + "/" + state.info.model;
  return state.cfg.Model;
}
const thinkingNow = () => (state.info && state.info.thinking) || state.cfg.Thinking;

let sending = false;
async function submit(text) {
  if (state.running || sending || uploading()) return;
  sending = true;
  const files = attached.splice(0);
  renderFiles();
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
    await rpc.call("session.send", { id: state.sid, text, files: files.map((f) => f.path) });
    for (const f of files) if (f.url && f.url.startsWith("blob:")) URL.revokeObjectURL(f.url);
  } catch (e) {
    attached.unshift(...files);
    renderFiles();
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

// ---- Markdown, Rich Multi-Language Syntax Highlighting & Fast Images --------

const md = window.markdownit({ linkify: true, breaks: true });
const okLink = md.validateLink;
md.validateLink = (url) => /^file:\/\//i.test(url) || okLink(url);

const KW_SET = new Set([
  "func", "return", "var", "const", "let", "type", "struct", "interface", "package", "import", "from", "export",
  "default", "if", "else", "elif", "fi", "for", "while", "do", "done", "range", "switch", "case", "esac", "break",
  "continue", "defer", "go", "select", "chan", "map", "async", "await", "class", "extends", "implements", "new",
  "try", "catch", "except", "finally", "throw", "raise", "def", "lambda", "with", "as", "yield", "in", "not",
  "and", "or", "is", "fn", "pub", "use", "mod", "impl", "trait", "enum", "match", "mut", "where", "ref", "move",
  "unsafe", "extern", "crate", "super", "self", "Self", "this", "static", "void", "sizeof", "typedef", "namespace",
  "template", "typename", "virtual", "override", "private", "protected", "public", "readonly", "function", "typeof",
  "instanceof", "delete", "local", "then", "end", "set", "unset", "sudo", "doas",
]);

const TYPE_SET = new Set([
  "string", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
  "float32", "float64", "bool", "byte", "rune", "error", "any", "i8", "i16", "i32", "i64", "i128", "isize",
  "u8", "u16", "u32", "u64", "u128", "usize", "f32", "f64", "str", "char", "number", "boolean", "symbol",
  "bigint", "never", "unknown", "object", "Promise", "Array", "Map", "Set", "Record", "Option", "Result", "Vec",
  "Box", "String", "Error", "Context",
]);

const CONST_SET = new Set([
  "true", "false", "nil", "null", "undefined", "None", "True", "False", "NaN", "Infinity", "iota",
]);

const HL_TOKEN_RE = new RegExp(
  [
    "(<!--[^]*?-->|\\/\\/[^\\n]*|\\/\\*[^]*?\\*\\/|#(?!include|define|ifdef|ifndef|endif|pragma|\\[)[^\\n]*)", // 1: comment
    '("(?:\\\\.|[^"\\\\\\n])*"\\s*:)',                                                                          // 2: JSON/obj key
    '("(?:\\\\.|[^"\\\\\\n])*"|\'(?:\\\\.|[^\'\\\\\\n])*\'|`(?:\\\\.|[^`\\\\])*`)',                             // 3: string
    "(\\$\\{?[A-Za-z_][A-Za-z0-9_]*\\}?|\\$[0-9@#?*!$-])",                                                      // 4: shell/env var
    "((?:^|\\s)--?[A-Za-z][A-Za-z0-9_-]*)",                                                                     // 5: CLI flag
    "(<\\/?[A-Za-z][A-Za-z0-9:._-]*)",                                                                          // 6: HTML/JSX tag
    "(@[A-Za-z_][A-Za-z0-9_.]*)",                                                                               // 7: decorator
    "\\b(0x[0-9a-fA-F_]+|0b[01_]+|0o[0-7_]+|\\d+(?:\\.\\d+)?(?:e[+-]?\\d+)?)\\b",                               // 8: number
    "\\b([A-Za-z_][A-Za-z0-9_]*)\\b(\\s*\\()?",                                                                 // 9: ident, 10: call
  ].join("|"),
  "gm"
);
const hlCache = new Map();
const HL_CACHE_MAX = 512;
const HL_SIZE_CAP = 36000;

function highlightCode(raw, lang) {
  const esc = md.utils.escapeHtml;
  const code = raw.replace(/\n$/, "");
  if (code.length > HL_SIZE_CAP) return esc(code);
  const l = (lang || "").toLowerCase();
  const cacheKey = code.length <= 16384 ? l + "\0" + code : "";
  if (cacheKey) {
    const hit = hlCache.get(cacheKey);
    if (hit !== undefined) return hit;
  }

  if (l === "diff" || l === "patch") {
    const res = code.split("\n").map((line) => {
      if (line.startsWith("+") && !line.startsWith("+++")) return '<span class="sh-add">' + esc(line) + "</span>";
      if (line.startsWith("-") && !line.startsWith("---")) return '<span class="sh-del">' + esc(line) + "</span>";
      if (line.startsWith("@@")) return '<span class="sh-fn">' + esc(line) + "</span>";
      return esc(line);
    }).join("\n");
    if (cacheKey) {
      if (hlCache.size >= HL_CACHE_MAX) hlCache.delete(hlCache.keys().next().value);
      hlCache.set(cacheKey, res);
    }
    return res;
  }

  const tokenRe = HL_TOKEN_RE;
  tokenRe.lastIndex = 0;
  let out = "", last = 0, m;
  while ((m = tokenRe.exec(code)) !== null) {
    if (m.index > last) out += esc(code.slice(last, m.index));
    if (m[1]) {
      out += '<span class="sh-cmt">' + esc(m[1]) + "</span>";
    } else if (m[2]) {
      const colonIdx = m[2].lastIndexOf(":");
      out += '<span class="sh-prop">' + esc(m[2].slice(0, colonIdx)) + "</span>" + esc(m[2].slice(colonIdx));
    } else if (m[3]) {
      out += '<span class="sh-str">' + esc(m[3]) + "</span>";
    } else if (m[4]) {
      out += '<span class="sh-prop">' + esc(m[4]) + "</span>";
    } else if (m[5]) {
      const lead = m[5][0] !== "-" ? m[5][0] : "";
      const flag = lead ? m[5].slice(1) : m[5];
      out += esc(lead) + '<span class="sh-num">' + esc(flag) + "</span>";
    } else if (m[6]) {
      out += '<span class="sh-kw">' + esc(m[6]) + "</span>";
    } else if (m[7]) {
      out += '<span class="sh-fn">' + esc(m[7]) + "</span>";
    } else if (m[8]) {
      out += '<span class="sh-num">' + esc(m[8]) + "</span>";
    } else if (m[9]) {
      const id = m[9], call = m[10] || "";
      if (KW_SET.has(id)) out += '<span class="sh-kw">' + esc(id) + "</span>" + esc(call);
      else if (CONST_SET.has(id)) out += '<span class="sh-num">' + esc(id) + "</span>" + esc(call);
      else if (TYPE_SET.has(id) || (/^[A-Z][A-Za-z0-9_]*$/.test(id) && !/^[A-Z0-9_]+$/.test(id) && !call)) {
        out += '<span class="sh-type">' + esc(id) + "</span>" + esc(call);
      } else if (call) {
        out += '<span class="sh-fn">' + esc(id) + "</span>" + esc(call);
      } else {
        out += esc(id);
      }
    }
    last = tokenRe.lastIndex;
  }
  if (last < code.length) out += esc(code.slice(last));
  if (cacheKey) {
    if (hlCache.size >= HL_CACHE_MAX) hlCache.delete(hlCache.keys().next().value);
    hlCache.set(cacheKey, out);
  }
  return out;
}

md.renderer.rules.table_open = () => '<div class="table-wrap"><table>';
md.renderer.rules.table_close = () => "</table></div>";
md.renderer.rules.code_inline = (t, i) => '<code class="inline-code">' + md.utils.escapeHtml(t[i].content) + "</code>";
// The language label is drawn from data-lang and the two buttons draw their
// icons themselves: a card is five elements however it is styled.
function codeCard(label, highlighted) {
  return (
    '<div class="code-card" data-lang="' + label + '">' +
      '<button type="button" class="code-tool-btn code-wrap-btn ib ib-wrap" aria-pressed="false" title="Toggle word wrap"></button>' +
      '<button type="button" class="code-tool-btn code-copy-btn ib ib-copy" title="Copy code"></button>' +
      '<pre class="code-pre bb-code-highlight"><code>' + highlighted + "</code></pre>" +
    "</div>\n"
  );
}

md.renderer.rules.fence = md.renderer.rules.code_block = (t, i) => {
  const info = (t[i].info || "").trim().split(/\s+/)[0] || "";
  const label = md.utils.escapeHtml(info);
  const highlighted = highlightCode(t[i].content, info);
  return codeCard(label, highlighted);
};

md.renderer.rules.image = (t, i, o, env, self) => {
  const src = t[i].attrGet("src") || "", alt = self.renderInlineAsText(t[i].children || [], o, env);
  const esc = md.utils.escapeHtml;
  if (/^https?:/i.test(src)) return '<a href="' + esc(src) + '">' + esc(alt || src) + "</a>";
  let path = src;
  try { path = decodeURIComponent(src); } catch {}
  return '<span class="pic" data-path="' + esc(path) + '" data-alt="' + esc(alt) + '"></span>';
};

// Convert base64 payload once into a native Blob URL so WebKit caches decoded
// textures directly instead of re-parsing megabytes of base64 data: attributes.
function b64ToUrl(b64, mime) {
  try {
    const bin = atob(b64);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return URL.createObjectURL(new Blob([bytes], { type: mime || "image/png" }));
  } catch {
    return "data:" + mime + ";base64," + b64;
  }
}

const pictures = new Map(); // key -> { url, w, h, failed, wait }

function hydrate(body) {
  for (const box of body.querySelectorAll(".pic")) {
    const sid = state.sid, key = sid + "\n" + box.dataset.path;
    if (box.dataset.hydrated === key && box.querySelector("img")) continue;
    box.dataset.hydrated = key;

    let p = pictures.get(key);
    if (!p) {
      p = {};
      p.wait = rpc.call("session.image", { id: sid, path: box.dataset.path })
        .then((r) => { p.url = b64ToUrl(r.data, r.mime); }, () => { p.failed = true; });
      pictures.set(key, p);
    }
    const mount = () => {
      if (p.failed) {
        box.className = "pic-missing";
        box.textContent = box.dataset.alt || box.dataset.path;
        return;
      }
      const img = el("img");
      img.decoding = "async";
      img.alt = box.dataset.alt || "";
      if (p.w && p.h) {
        img.width = p.w;
        img.height = p.h;
      }
      img.onload = () => {
        if (img.naturalWidth && img.naturalHeight) {
          p.w = img.width = img.naturalWidth;
          p.h = img.height = img.naturalHeight;
        }
        box.classList.remove("loading");
        if (stick) toEnd();
      };
      img.onclick = (ev) => {
        ev.stopPropagation();
        lightbox(p.url, img.alt);
      };
      img.src = p.url;
      box.replaceChildren(img);
    };
    if (p.url || p.failed) mount();
    else {
      box.classList.add("loading");
      p.wait.then(mount);
    }
  }
}

function retryPictures() {
  let again = false;
  for (const [k, p] of pictures) if (p.failed) again = pictures.delete(k) || again;
  if (again) for (const it of state.items) if (it.kind === "assistant" && it.text.includes("![")) it.dirty = true;
}

// Zero-race lightbox: never hides the chat image, never divides by zero,
// pure CSS opacity/transform fade.
let closeLightbox = null;
function lightbox(src, alt) {
  if (!src) return;
  if (closeLightbox) closeLightbox(true);
  const back = el("div", "lightbox"), img = el("img");
  img.decoding = "async";
  img.src = src;
  img.alt = alt || "";
  back.append(img);
  document.body.append(back);
  requestAnimationFrame(() => back.classList.add("on"));

  let closed = false;
  closeLightbox = (instant) => {
    if (closed) return;
    closed = true;
    closeLightbox = null;
    back.classList.remove("on");
    if (instant) back.remove();
    else setTimeout(() => back.remove(), 160);
  };
  back.onclick = () => closeLightbox(false);
}

document.addEventListener("keydown", (ev) => {
  if (ev.key !== "Escape" || !closeLightbox) return;
  ev.preventDefault();
  ev.stopPropagation();
  closeLightbox(false);
}, true);

// Delegated handlers for code block Copy & Wrap buttons
const scroller = $("scroll"), chat = $("chat");
chat.addEventListener("click", (ev) => {
  const wrapBtn = ev.target.closest(".code-wrap-btn");
  if (wrapBtn) {
    const pre = wrapBtn.closest(".code-card")?.querySelector(".code-pre");
    if (!pre) return;
    const on = pre.classList.toggle("wrapped");
    wrapBtn.setAttribute("aria-pressed", String(on));
    return;
  }
  const copyBtn = ev.target.closest(".code-copy-btn");
  if (copyBtn) {
    const pre = copyBtn.closest(".code-card")?.querySelector(".code-pre");
    if (!pre) return;
    copyText(pre.textContent, copyBtn);
    return;
  }
  const head = ev.target.closest(".step-head");
  if (head && head.parentNode._toggle) head.parentNode._toggle();
});
chat.addEventListener("keydown", (ev) => {
  if ((ev.key !== "Enter" && ev.key !== " ") || !ev.target.classList.contains("step-head")) return;
  ev.preventDefault();
  if (ev.target.parentNode._toggle) ev.target.parentNode._toggle();
});

// ---- Scrolling ---------------------------------------------------------------
//
// The engine scrolls: with no wheel listener in its way a scroll runs on
// WebKit's scrolling thread and stays smooth while the page is busy with a
// streaming answer. The page only decides whether the view follows the end.

let stick = true, scrollRaf = 0, lastTop = 0, lastScrollAt = 0, letGoAt = 0, ownScroll = false;

function toEnd() {
  const top = scroller.scrollTop;
  scroller.scrollTop = scroller.scrollHeight;
  lastTop = scroller.scrollTop;
  if (lastTop !== top) ownScroll = true; // its scroll event is not the reader's
}

function maxScrollOf(node) {
  return Math.max(0, node.scrollHeight - node.clientHeight);
}

function syncScrollState() {
  scrollRaf = 0;
  const top = scroller.scrollTop;
  const dist = scroller.scrollHeight - top - scroller.clientHeight;
  // the end is reached by arriving there; any move up lets go of it. Right
  // after the wheel let go the view is still within those few pixels.
  // Coming down to within a few lines of it counts as arriving: an answer
  // that is streaming keeps moving the end away.
  if (dist < 4 || (top > lastTop + 1 && dist < 64)) stick = stick || performance.now() - letGoAt > 300;
  else if (top < lastTop - 1) stick = false;
  lastTop = top;
  $("jump-wrap").hidden = stick || dist < 72 || (!state.sid && !state.items.length);
  scheduleEarlier();
}

scroller.addEventListener("scroll", () => {
  if (ownScroll) ownScroll = false;
  else lastScrollAt = performance.now();
  if (!scrollRaf) scrollRaf = requestAnimationFrame(syncScrollState);
}, { passive: true });
// a wheel turned up lets go at once, before the answer that is streaming in
// pulls the view back down
scroller.addEventListener("wheel", (ev) => {
  if (ev.deltaY >= 0 || ev.ctrlKey) return;
  stick = false;
  letGoAt = performance.now();
}, { passive: true });
scroller.addEventListener("touchmove", () => { stick = false; }, { passive: true });

$("jump").onclick = () => {
  stick = true;
  $("jump-wrap").hidden = true;
  const end = maxScrollOf(scroller);
  // a smooth scroll through a whole session would paint all of it on the way
  const near = end - scroller.clientHeight * 1.5;
  if (scroller.scrollTop < near) scroller.scrollTop = near;
  scroller.scrollTo({ top: end, behavior: "smooth" });
};

function scrollToEnd() {
  stick = true;
  $("jump-wrap").hidden = true;
  requestAnimationFrame(toEnd);
}

function chatResized() {
  if (stick) toEnd();
  else if (!scrollRaf) scrollRaf = requestAnimationFrame(syncScrollState);
}
new ResizeObserver(chatResized).observe(chat);

// keepView adds content above the reader and leaves the reader where they
// were: the height that appeared is added to the scroll position.
function keepView(change) {
  const height = scroller.scrollHeight, top = scroller.scrollTop;
  change();
  const grown = scroller.scrollHeight - height;
  if (stick) toEnd();
  else if (grown) {
    scroller.scrollTop = top + grown;
    lastTop = scroller.scrollTop;
  }
}

// A session opens with its last few messages and a turn with its last steps:
// that is all the first screen needs. The rest is built here, a little at a
// time while nothing scrolls, as long as less than three screens of it wait
// above the reader.
const VIEW_FIRST = 12, VIEW_MORE = 6, KIDS_FIRST = 60, KIDS_MORE = 80;
let earlierTimer = 0;

function scheduleEarlier(ms) {
  if (!earlierTimer) earlierTimer = setTimeout(buildEarlier, ms === undefined ? 90 : ms);
}

// earlierSteps finds an open turn with steps still waiting, near the reader
// but out of sight: rows must not appear in the middle of what is being read.
function earlierSteps() {
  const box = scroller.getBoundingClientRect(), reach = box.height * 3;
  for (let i = state.items.length - 1; i >= state.first; i--) {
    const it = state.items[i];
    if (it.kind !== "work" || !it._from || !it.el || !it.el._more || !it.el._more.isConnected) continue;
    if (!(it.open ?? state.expand)) continue;
    const r = it.el._more.getBoundingClientRect();
    if (r.bottom <= box.top && r.bottom > box.top - reach) return { it, above: true };
    if (r.top >= box.bottom && r.top < box.bottom + reach) return { it, above: false };
  }
  return null;
}

function buildEarlier() {
  earlierTimer = 0;
  if (!state.items.length || $("main").classList.contains("home")) return;
  const now = performance.now(), top = scroller.scrollTop;
  // not under a moving scroll, unless its end is about to show
  if (now - lastScrollAt < 140 && top > 200) return scheduleEarlier(140);
  const found = earlierSteps();
  if (found) {
    const work = found.it;
    const more = () => {
      work._from = Math.max(0, work._from - KIDS_MORE);
      fillWork(work.el, work, state.running && state.items[state.work] === work);
    };
    if (found.above) keepView(more);
    else more();
    return scheduleEarlier(30);
  }
  if (state.first > 0 && top < scroller.clientHeight * 3) {
    keepView(() => {
      state.first = Math.max(0, state.first - VIEW_MORE);
      renderChat();
    });
    return scheduleEarlier(30);
  }
}

function dur(s) {
  s = Math.max(0, Math.round(s));
  return s < 60 ? s + "s" : Math.floor(s / 60) + "m " + String(s % 60).padStart(2, "0") + "s";
}

function copyText(text, btn) {
  const done = native && window.runtime?.ClipboardSetText
    ? window.runtime.ClipboardSetText(text)
    : navigator.clipboard.writeText(text);
  Promise.resolve(done).then(() => {
    if (btn) {
      btn.classList.add("copied");
      btn.classList.replace("ib-copy", "ib-check");
      setTimeout(() => {
        btn.classList.remove("copied");
        btn.classList.replace("ib-check", "ib-copy");
      }, 1300);
    } else {
      notify("Copied");
    }
  }, (e) => notify(e.message, true));
}

function actions(it, isUser) {
  const row = el("div", "msg-actions " + (isUser ? "is-user" : "is-assistant"));
  const b = iconButton("copy", "msg-act-btn");
  b.title = "Copy message";
  b.setAttribute("aria-label", "Copy message");
  b.onclick = () => copyText(it.text, b);
  const t = el("time", "msg-time",
    it.at ? new Date(it.at).toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }) : "");
  row.append(...(isUser ? [t, b] : [b, t]));
  return row;
}

// ---- Attachments, Paste & Drag-and-Drop -------------------------------------

const attached = [];
const uploading = () => attached.some((f) => !f.path);
const pictureName = (name) => /\.(png|jpe?g|gif|webp|svg|avif)$/i.test(name);
const baseName = (path) => path.slice(path.lastIndexOf("/") + 1);

function fileChip(name) {
  const c = el("span", "file");
  c.append(icon("file", "icon16"), el("span", "menu-row-label", name));
  return c;
}

function sentFiles(paths) {
  const box = el("div", "sent-files");
  for (const p of paths) {
    if (!pictureName(p)) {
      box.append(fileChip(baseName(p)));
      continue;
    }
    const pic = el("span", "pic");
    pic.dataset.path = p;
    pic.dataset.alt = baseName(p);
    box.append(pic);
  }
  hydrate(box);
  return box;
}

function renderFiles() {
  const box = $("files");
  box.hidden = !attached.length;
  box.replaceChildren(...attached.map((f) => {
    let c;
    if (f.url) {
      c = el("span", "thumb");
      const img = el("img");
      img.decoding = "async";
      img.src = f.url;
      img.alt = f.name;
      c.append(img);
    } else c = fileChip(f.name);
    c.classList.toggle("uploading", !f.path);
    const x = el("button", "remove");
    x.type = "button";
    x.setAttribute("aria-label", "Remove " + f.name);
    x.append(icon("x", "icon12"));
    x.onclick = () => drop(f);
    c.append(x);
    return c;
  }));
  renderControls();
}

function drop(f) {
  const i = attached.indexOf(f);
  if (i < 0) return;
  attached.splice(i, 1);
  if (f.url && f.url.startsWith("blob:")) URL.revokeObjectURL(f.url);
  renderFiles();
}

function base64(blob) {
  return new Promise((ok, fail) => {
    const r = new FileReader();
    r.onload = () => ok(r.result.slice(r.result.indexOf(",") + 1));
    r.onerror = () => fail(r.error);
    r.readAsDataURL(blob);
  });
}

async function upload(file) {
  const f = { name: file.name, path: null };
  if (/^image\//.test(file.type) && file.size < 32 << 20) {
    f.url = "data:" + file.type + ";base64," + (await base64(file));
  }
  attached.push(f);
  renderFiles();
  const step = 2 << 20;
  try {
    let path = "";
    for (let at = 0; at === 0 || at < file.size; at += step) {
      const data = await base64(file.slice(at, at + step));
      if (!attached.includes(f)) return;
      path = (await rpc.call("file.put", path ? { path, data } : { name: file.name, data })).path;
    }
    f.path = path;
    renderFiles();
  } catch (e) {
    drop(f);
    notify(file.name + ": " + e.message, true);
  }
}

$("input").addEventListener("paste", (ev) => {
  let files = [...(ev.clipboardData?.files || [])];
  if (!files.length && ev.clipboardData?.items) {
    files = [...ev.clipboardData.items].filter((i) => i.kind === "file").map((i) => i.getAsFile()).filter(Boolean);
  }
  if (!files.length) return;
  ev.preventDefault();
  for (const file of files) upload(file);
});

if (native && typeof window.go?.main?.App?.ClipboardPaste === "function") {
  $("input").addEventListener("keydown", async (ev) => {
    if (!(ev.ctrlKey && !ev.shiftKey && !ev.altKey && !ev.metaKey && ev.code === "KeyV")) return;
    ev.preventDefault();
    try {
      const res = await window.go.main.App.ClipboardPaste();
      if (!res || !res.kind) return;
      if (res.kind === "files" && res.files) {
        for (const f of res.files) {
          const raw = atob(f.data);
          const bytes = new Uint8Array(raw.length);
          for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
          upload(new File([bytes], f.name, { type: f.type }));
        }
      } else if (res.kind === "text" && res.text) {
        if (!document.execCommand("insertText", false, res.text)) {
          const t = $("input"), a = t.selectionStart, b = t.selectionEnd;
          t.setRangeText(res.text, a, b, "end");
          t.dispatchEvent(new Event("input", { bubbles: true }));
        }
      }
    } catch (e) {
      notify("paste: " + e.message, true);
    }
  });
}

let dragDepth = 0;
$("main").addEventListener("dragenter", (ev) => {
  if (!ev.dataTransfer?.types?.includes("Files")) return;
  ev.preventDefault();
  dragDepth++;
  $("composer").classList.add("drag-over");
  $("drop-hint").hidden = false;
});
$("main").addEventListener("dragover", (ev) => {
  if (!ev.dataTransfer?.types?.includes("Files")) return;
  ev.preventDefault();
});
$("main").addEventListener("dragleave", () => {
  if (dragDepth > 0 && --dragDepth === 0) {
    $("composer").classList.remove("drag-over");
    $("drop-hint").hidden = true;
  }
});
$("main").addEventListener("drop", (ev) => {
  dragDepth = 0;
  $("composer").classList.remove("drag-over");
  $("drop-hint").hidden = true;
  const files = [...(ev.dataTransfer?.files || [])];
  if (!files.length) return;
  ev.preventDefault();
  for (const file of files) upload(file);
});

$("attach").onclick = () => $("picker").click();
$("picker").onchange = () => {
  for (const file of $("picker").files) upload(file);
  $("picker").value = "";
};

// ---- Chat & Work Timeline Rendering -----------------------------------------

function buildItem(it) {
  if (it.kind === "user") {
    const e = el("div", "user");
    if (it.files && it.files.length) e.append(sentFiles(it.files));
    if (it.text) {
      const wrap = el("div", "user-bubble-wrap");
      const long = it.text.length > 720 || it.text.split("\n").length > 14;
      const bubble = el("div", "user-bubble" + (long ? " clamped" : ""), it.text);
      wrap.append(bubble);
      if (long) {
        const more = el("button", "overflow-toggle", "Show more");
        more.type = "button";
        more.onclick = () => {
          const clamped = bubble.classList.toggle("clamped");
          more.textContent = clamped ? "Show more" : "Show less";
        };
        wrap.append(more);
      }
      e.append(wrap);
    }
    e.append(actions(it, true));
    return e;
  }
  if (it.kind === "assistant") {
    const e = el("div", "assistant");
    const body = el("div", "md");
    body.innerHTML = md.render(it.text);
    hydrate(body);
    e._body = body;
    e.append(body, actions(it, false));
    return e;
  }
  if (it.kind !== "work") {
    return el("div", it.kind === "error" ? "error-row" : "notice-row", it.text);
  }
  const e = el("div", "work");
  const head = el("button", "work-head ia-chevright");
  head.type = "button";
  const wTitle = el("span", "work-title");
  const wMeta = el("span", "work-meta");
  head.append(wTitle, wMeta);
  head.onclick = () => {
    it.open = !(it.open ?? state.expand);
    it.dirty = true;
    draw();
  };
  const f = el("div", "fold");
  const kidsBox = el("div", "kids");
  f.append(kidsBox);
  e._workTitle = wTitle;
  e._workMeta = wMeta;
  e._kids = kidsBox;
  e.append(head, f);
  return e;
}

// streamText shows text that keeps growing. Finished lines stay as they are
// and only the last, unfinished one is laid out again.
function streamText(box, text) {
  let st = box._stream;
  if (!st || st.off > text.length) {
    box.textContent = "";
    st = box._stream = { off: 0, last: null };
  }
  const nl = text.lastIndexOf("\n");
  if (nl >= st.off) {
    const done = text.slice(st.off, nl);
    if (st.last) st.last.textContent = done;
    else box.append(el("div", "", done));
    st.last = null;
    st.off = nl + 1;
  }
  const rest = text.slice(st.off);
  if (!rest) return;
  if (!st.last) box.append(st.last = el("div", "", rest));
  else if (st.last.firstChild) st.last.firstChild.data = rest;
  else st.last.textContent = rest;
}

// One step of a turn: a row, and under it what the step said or printed,
// built when the row is first opened.
function buildKid(k) {
  if (k.kind === "narr") {
    const e = el("div", "narr md");
    e._sync = (cur) => {
      if (e._txt === cur.text) return;
      e._txt = cur.text;
      e.innerHTML = md.render(cur.text);
      hydrate(e);
    };
    e._sync(k);
    return e;
  }

  const e = el("div", "kid");
  const head = el("div", "step-head ia-chevright");
  head.setAttribute("role", "button");
  head.tabIndex = 0;
  const verb = el("span", "step-verb");
  const rest = el("span", "step-rest" + (k.kind === "bash" ? " is-cmd" : ""));
  head.append(icon(k.kind === "think" ? "brain" : "terminal", "icon14 step-ic"), verb, rest);
  e.append(head);
  let f = null, exitEl = null;

  const renderBody = () => {
    if (!f) e.append(f = el("div", "fold"));
    if (k.kind === "think") {
      let box = f.firstChild;
      if (!box) f.append(box = el("div", "think-box md"));
      if (k.streaming) {
        box.classList.add("streaming");
        streamText(box, k.text);
      } else if (box._txt !== k.text) {
        box._txt = k.text;
        box._stream = null;
        box.classList.remove("streaming");
        box.innerHTML = md.render(k.text);
      }
      return;
    }
    const running = k.out === null && k.raw === undefined;
    const outText = running ? null : ensureParsedOut(k);
    const sig = (running ? "r" : "d") + k.exit + ":" + (outText ? outText.length : 0) + ":" + !!k._fullOut;
    if (f._sig === sig) return;
    f._sig = sig;
    const card = el("div", "term-card");
    const th = el("div", "term-head");
    const cmd = el("div", "term-cmd bb-code-highlight");
    cmd.innerHTML = highlightCode(k.text, "bash");
    const tools = el("div", "term-tools");
    if (!running && k.exit !== null) {
      tools.append(el("span", "term-exit" + (k.exit !== 0 ? " bad" : ""), "exit " + k.exit));
    }
    const cp = iconButton("copy", "code-tool-btn");
    cp.title = "Copy command";
    cp.onclick = () => copyText(k.text, cp);
    tools.append(cp);
    th.append(cmd, tools);
    card.append(th);
    if (outText) {
      const CAP = 24000;
      if (outText.length > CAP && !k._fullOut) {
        const outEl = el("div", "term-out", outText.slice(0, CAP / 2) + "\n…\n" + outText.slice(-CAP / 2));
        const more = el("button", "term-more-btn", "Show full output (" + Math.max(1, Math.round(outText.length / 1024)) + " KB)");
        more.type = "button";
        more.onclick = () => {
          k._fullOut = true;
          outEl.textContent = outText;
          more.remove();
        };
        card.append(outEl, more);
      } else {
        card.append(el("div", "term-out", outText));
      }
    } else if (running) {
      card.append(el("div", "term-out pulse", "Running…"));
    }
    f.replaceChildren(card);
  };

  e._sync = (cur) => {
    let bad = false;
    if (cur.kind === "think") {
      setText(verb, "Thought");
      verb.classList.toggle("pulse", !!cur.streaming);
      setText(rest, firstLine(cur.text) || "Reasoning");
    } else {
      const running = cur.out === null && cur.raw === undefined;
      setText(verb, running ? "Running" : "Ran");
      verb.classList.toggle("pulse", running);
      if (cur._cmdOneLine === undefined) cur._cmdOneLine = oneLine(cur.text);
      setText(rest, cur._cmdOneLine);
      bad = !running && cur.exit !== null && cur.exit !== 0;
    }
    if (bad) {
      if (!exitEl) head.insertBefore(exitEl = el("span", "step-exit-bad"), rest);
      setText(exitEl, "exit " + cur.exit);
    }
    if (exitEl) exitEl.hidden = !bad;
    e.classList.toggle("open", !!cur.open);
    if (cur.open) renderBody();
  };

  e._toggle = () => {
    k.open = !k.open;
    e.classList.toggle("open", k.open);
    if (k.open) renderBody();
  };

  e._sync(k);
  return e;
}

function updateWorkSummary(e, it, live) {
  const titleEl = e._workTitle, metaEl = e._workMeta;
  const open = it.open ?? state.expand;

  if (live) {
    const elapsed = it.start > 0 ? Math.max(0, (Date.now() - it.start) / 1000) : 0;
    setText(titleEl, "Working");
    titleEl.classList.add("pulse");
    let preview = elapsed >= 1 ? dur(elapsed) : "";
    if (!open && it.kids.length) {
      const active = it.kids[it.kids.length - 1];
      if (active.kind === "bash") {
        if (active._cmdOneLine === undefined) active._cmdOneLine = oneLine(active.text);
        if (active._cmdOneLine) preview = (preview ? preview + "  " : "") + active._cmdOneLine;
      }
    }
    setText(metaEl, preview);
  } else {
    setText(titleEl, "Worked for " + dur(it.secs));
    titleEl.classList.remove("pulse");
    setText(metaEl, "");
  }
}

function kidSig(k) {
  const out = k.outLen !== undefined ? k.outLen : (k.raw !== undefined ? k.raw.length : (k.out === null ? -1 : (k.out ? k.out.length : 0)));
  return k.kind + ":" + (k.text ? k.text.length : 0) + ":" + out + ":" + k.exit + ":" + !!k.streaming;
}

// fillWork shows the steps of a turn from it._from on. A turn can have
// hundreds; the earlier ones wait behind one row until buildEarlier or a
// click brings them.
function fillWork(e, it, live) {
  const open = it.open ?? state.expand;
  const shouldHide = !live && it.kids.length === 0;
  if (e.hidden !== shouldHide) e.hidden = shouldHide;
  if (shouldHide) return;
  updateWorkSummary(e, it, live);
  e.classList.toggle("open", open);
  // a turn opens on its last steps, every time
  if (open && !it._wasOpen) it._from = Math.max(0, it.kids.length - KIDS_FIRST);
  it._wasLive = live;
  it._wasOpen = open;
  if (!open) return;

  const kids = e._kids, cur = kids.children, from = it._from;
  let lead = 0;
  if (from > 0) {
    if (!e._more) {
      e._more = el("button", "kids-more");
      e._more.type = "button";
      e._more.onclick = () => {
        it._from = Math.max(0, it._from - KIDS_MORE);
        fillWork(e, it, state.running && state.items[state.work] === it);
      };
    }
    setText(e._more, from + (from === 1 ? " earlier step" : " earlier steps"));
    if (cur[0] !== e._more) kids.insertBefore(e._more, cur[0] || null);
    lead = 1;
  } else if (e._more && e._more.parentNode) {
    e._more.remove();
  }
  for (let i = from; i < it.kids.length; i++) {
    const k = it.kids[i], sig = kidSig(k);
    if (!k._el) {
      k._el = buildKid(k);
      k._sig = sig;
    } else if (k._sig !== sig) {
      k._sig = sig;
      k._el._sync(k);
    }
    const at = lead + i - from;
    if (cur[at] !== k._el) kids.insertBefore(k._el, cur[at] || null);
  }
  const want = lead + it.kids.length - from;
  while (cur.length > want) cur[cur.length - 1].remove();
}

// ---- A Streaming Answer --------------------------------------------------------
//
// An answer arrives a few words at a time. Rendering all of its Markdown for
// every piece costs more with every piece; here only the last block is
// rendered again. Blocks before it are finished: a paragraph, a list or a
// code block that something has followed does not change any more.

function lineStart(text, line) {
  let pos = 0;
  for (let n = 0; n < line; n++) {
    pos = text.indexOf("\n", pos) + 1;
    if (!pos) return -1;
  }
  return pos;
}

// A code block that is still open grows by lines: finished lines are
// highlighted once and stay, the unfinished one is plain text.
function streamFence(body, st, token, start) {
  let fc = st.fence;
  const code = token.content;
  if (!fc || fc.start !== start || fc.card !== body.lastChild || !code.startsWith(fc.text)) {
    while (body.childNodes.length > st.nodes) body.lastChild.remove();
    const info = (token.info || "").trim().split(/\s+/)[0] || "";
    const tpl = document.createElement("template");
    tpl.innerHTML = codeCard(md.utils.escapeHtml(info), "");
    const card = tpl.content.firstChild;
    body.append(card);
    // every batch of lines is a block of its own, so that a new one does not
    // lay the earlier ones out again
    fc = st.fence = { start, card, code: card.querySelector("code"), lang: info, text: "", tail: el("span", "code-lines") };
    fc.code.append(fc.tail);
  }
  const nl = code.lastIndexOf("\n");
  if (nl >= fc.text.length) {
    const lines = el("span", "code-lines");
    lines.innerHTML = highlightCode(code.slice(fc.text.length, nl), fc.lang) + "\n";
    fc.code.insertBefore(lines, fc.tail);
    fc.text = code.slice(0, nl + 1);
  }
  setText(fc.tail, code.slice(fc.text.length));
}

function renderStreaming(it, body) {
  const text = it.text;
  let st = body._st;
  if (!st || st.off > text.length || text.includes("\r")) {
    if (text.includes("\r")) {
      body._st = null;
      body.innerHTML = md.render(text);
      return hydrate(body);
    }
    st = body._st = { off: 0, nodes: 0, fence: null };
    body.textContent = "";
  }
  const tail = text.slice(st.off), env = {};
  const tokens = md.parse(tail, env);
  let last = -1;
  for (let i = tokens.length - 1; i >= 0; i--) {
    const t = tokens[i];
    if (t.level === 0 && t.nesting !== -1 && t.map) { last = i; break; }
  }
  const cut = last > 0 ? lineStart(tail, tokens[last].map[0]) : 0;
  const lt = last >= 0 ? tokens[last] : null;
  // the last block is a code block that has not been closed yet
  const open = lt && lt.type === "fence" && lt.content.includes("\n") && !/^\s*(`{3,}|~{3,})\s*$/.test(tail.slice(tail.trimEnd().lastIndexOf("\n") + 1));
  if (cut > 0) {
    while (body.childNodes.length > st.nodes) body.lastChild.remove();
    body.insertAdjacentHTML("beforeend", md.renderer.render(tokens.slice(0, last), md.options, env));
    st.nodes = body.childNodes.length;
    st.off += cut;
    st.fence = null;
    if (open) streamFence(body, st, lt, st.off);
    else body.insertAdjacentHTML("beforeend", md.renderer.render(tokens.slice(last), md.options, env));
  } else if (open) {
    streamFence(body, st, lt, st.off + (last > 0 ? 0 : lineStart(tail, lt.map[0])));
  } else {
    st.fence = null;
    while (body.childNodes.length > st.nodes) body.lastChild.remove();
    body.insertAdjacentHTML("beforeend", md.renderer.render(tokens, md.options, env));
  }
  if (text.includes("![")) hydrate(body);
}

const STREAM_EVERY = 32;
let streamTimer = 0;

function renderChat() {
  const total = state.items.length;
  if (state.first > total) state.first = 0;
  const start = state.first;
  const kids = chat.children;

  for (let idx = start; idx < total; idx++) {
    const it = state.items[idx];
    const slot = idx - start;
    let e = it.el;
    let created = false;
    if (!e) {
      e = it.el = buildItem(it);
      created = true;
      it.dirty = false;
      if (it.fresh) {
        e.classList.add("arrive");
        it.fresh = false;
      }
    } else if (it.dirty && it.kind === "assistant") {
      if (state.running && idx === total - 1) {
        // Text reads the same at thirty updates a second as at every frame,
        // and each update is a layout and a repaint: the frames in between
        // are left to scrolling.
        const now = performance.now(), wait = STREAM_EVERY - (now - (it._at || 0));
        if (wait > 1) {
          if (!streamTimer) streamTimer = setTimeout(() => { streamTimer = 0; draw(); }, wait);
        } else {
          it._at = now;
          renderStreaming(it, e._body);
          it.dirty = false;
        }
      } else {
        e._body._st = null;
        e._body.innerHTML = md.render(it.text);
        hydrate(e._body);
        it.dirty = false;
      }
    } else if (it.dirty && it.kind !== "work") {
      const old = e;
      e = it.el = buildItem(it);
      if (old.parentNode === chat) old.replaceWith(e);
      it.dirty = false;
    }
    if (kids[slot] !== e) chat.insertBefore(e, kids[slot] || null);
    if (it.kind === "work") {
      const live = state.running && idx === state.work;
      const open = it.open ?? state.expand;
      if (created || it.dirty || live || it._wasLive !== live || it._wasOpen !== open) {
        fillWork(e, it, live);
      }
      it.dirty = false;
    }
  }
  const want = total - start;
  while (kids.length > want) chat.lastElementChild.remove();
}

// ---- Context Window Ring & Card ---------------------------------------------

function tok(n) {
  if (!n) return "0";
  if (n >= 1e6) return (n / 1e6).toFixed(1) + "M";
  if (n >= 1000) return Math.floor(n / 1000) + "k";
  return String(n);
}

const pctOf = (m) => (m.window > 0 ? Math.floor((m.ctx * 100) / m.window) : 0);

function renderMeter() {
  const ring = $("ring"), m = state.meter;
  const shouldHide = !state.sid || !m;
  if (ring.hidden !== shouldHide) ring.hidden = shouldHide;
  if (shouldHide) return;
  const pct = pctOf(m), c = state.cfg.Context || {}, len = 2 * Math.PI * 6.3;
  const bad = pct >= (c.StopPct || 95), warn = !bad && pct >= (c.NudgePct || 80);
  const stroke = bad ? "var(--afk-danger)" : warn ? "var(--afk-warn)" : "currentColor";
  const sig = pct + ":" + stroke;
  if (ring._sig !== sig) {
    ring._sig = sig;
    ring.setAttribute("aria-label", "Context window " + pct + "% used");
    if (!ring._arc) {
      ring.innerHTML =
        '<svg viewBox="0 0 16 16" class="ring-svg"><circle cx="8" cy="8" r="6.3" fill="none" stroke-width="2.6" class="ring-track"/>' +
        '<circle cx="8" cy="8" r="6.3" fill="none" stroke-width="2.6" stroke-linecap="round" transform="rotate(-90 8 8)" stroke-dasharray="' + len + '"/></svg>';
      ring._arc = ring.querySelectorAll("circle")[1];
    }
    ring._arc.setAttribute("stroke", stroke);
    ring._arc.setAttribute("stroke-dashoffset", String(len * (1 - Math.min(pct, 100) / 100)));
  }
  if (pop.kind === "meter") fillMeter();
}

setInterval(() => {
  if (!state.running || document.hidden) return;
  renderMeter();
  const w = state.items[state.work];
  if (w && w.el) updateWorkSummary(w.el, w, true);
}, 1000);

function fillMeter() {
  const m = state.meter;
  if (!m) return;
  let secs = m.secs || 0;
  if (state.running) secs += (Date.now() - state.meterAt) / 1000;
  const pct = pctOf(m), left = Math.max(0, 100 - pct);
  const c = state.cfg.Context || {};
  const tone = pct >= (c.StopPct || 95) ? " bad" : pct >= (c.NudgePct || 80) ? " warn" : "";

  const box = el("div", "ctx-card");
  const top = el("div", "ctx-top");
  top.append(el("span", "ctx-title", "Context window"), el("span", "ctx-pct" + tone, pct + "% used"));

  const bar = el("div", "ctx-bar");
  const fill = el("div", "ctx-bar-fill" + tone);
  fill.style.width = Math.max(2, Math.min(100, pct)) + "%";
  bar.append(fill);

  const sub = el("div", "ctx-sub");
  sub.append(el("span", "", tok(m.ctx) + " / " + tok(m.window) + " tokens"), el("span", "", left + "% left"));

  const grid = el("div", "ctx-grid");
  for (const [k, v] of [
    ["Turn", String(m.turn || 0)],
    ["Cache", (m.cache_pct || 0) + "%"],
    ["In / Out", tok(m.in) + " / " + tok(m.out)],
    ["Cost", "$" + (m.cost || 0).toFixed(2)],
    ["Time", (secs / 60).toFixed(1) + "m"],
  ]) {
    grid.append(el("span", "ctx-k", k), el("span", "ctx-v", v));
  }
  box.append(top, bar, sub, grid);
  pop.box.replaceChildren(box);
}

// ---- Topbar & Composer Controls ---------------------------------------------

let frame = 0, lastDocTitle = "";
function draw() {
  if (frame) return;
  frame = requestAnimationFrame(() => {
    frame = 0;
    renderChat();
    renderMeter();
    renderControls();
    const isHome = !state.sid && !state.items.length;
    $("main").classList.toggle("home", isHome);
    if ($("actions").hidden !== !state.sid) $("actions").hidden = !state.sid;

    if (!titleRenaming) {
      const nextTitle = (state.info && (state.info.naming ? "naming" : state.info.name || "")) || "";
      setText($("title"), nextTitle);
      $("title").classList.toggle("pulse", !!(state.info && state.info.naming));
    }
    const nextDocTitle = (state.info && state.info.name) || "afk";
    if (nextDocTitle !== lastDocTitle) {
      lastDocTitle = nextDocTitle;
      document.title = nextDocTitle;
    }
    if (!scrollRaf) scrollRaf = requestAnimationFrame(syncScrollState);
  });
}

async function loadNames() {
  try {
    for (const p of (await rpc.call("catalog.models")) || []) {
      for (const m of p.models) state.names[p.id + "/" + m.id] = m.name || m.id;
    }
    draw();
  } catch {}
}

const levelFullName = (l) => ({ off: "Off", minimal: "Minimal", low: "Low", medium: "Medium", high: "High", xhigh: "Extra High", max: "Max" })[l] || l;

function renderControls() {
  const chip = $("model"), key = modelKey() || "", cut = key.indexOf("/");
  const dispName = cut > 0 ? (state.names[key] || key.slice(cut + 1)) : "";
  const effort = cut > 0 ? levelFullName(thinkingNow()) : "";
  const chipSig = key + "\0" + dispName + "\0" + effort;
  if (chip._sig !== chipSig) {
    chip._sig = chipSig;
    const parts = [];
    if (cut > 0) {
      parts.push(
        logo(key.slice(0, cut), "size-4"),
        el("span", "model-chip-name", dispName),
        el("span", "model-chip-effort", effort)
      );
    } else {
      parts.push(el("span", "model-chip-name", "No model"));
    }
    parts.push(icon("chevdown", "icon12"));
    chip.replaceChildren(...parts);
  }

  const send = $("send");
  const stop = state.running && !state.menu;
  const kind = stop ? "stop" : "send";
  if (send.dataset.kind !== kind) {
    send.dataset.kind = kind;
    send.replaceChildren(icon(kind));
    send.classList.toggle("is-stop", stop);
    send.setAttribute("aria-label", stop ? "Stop" : "Send");
  }
  const disabled = !stop && !state.menu && (uploading() || (!input.value.trim() && !attached.length));
  if (send.disabled !== disabled) send.disabled = disabled;
  const ph = state.menu ? "" : state.sid ? "Ask for a follow-up…" : "Ask anything.";
  if (input.placeholder !== ph) input.placeholder = ph;
}

// ---- Floating Popover Manager -----------------------------------------------

const pop = {
  box: $("pop"),
  kind: "",
  anchor: null,
  leave: null,
  open(kind, anchor, cls, place) {
    this.close();
    Object.assign(this, { kind, anchor, point: null });
    this.box.className = "pop-box " + cls;
    this.box.replaceChildren();
    this.box.hidden = false;
    if (anchor) anchor.dataset.state = "open";
    this.place = place;
  },
  position() {
    if (!this.kind) return;
    const b = this.box;
    if (this.point) {
      b.style.left = Math.max(6, Math.min(this.point.x, innerWidth - b.offsetWidth - 6)) + "px";
      b.style.top = Math.max(6, Math.min(this.point.y, innerHeight - b.offsetHeight - 6)) + "px";
      return;
    }
    const r = this.anchor.getBoundingClientRect();
    let x = r.left, y;
    if (this.place === "above") y = r.top - b.offsetHeight - 6;
    else if (this.place === "above-end") { x = r.right - b.offsetWidth; y = r.top - b.offsetHeight - 6; }
    else if (this.place === "below-end") { x = r.right - b.offsetWidth; y = r.bottom + 6; }
    else if (this.place === "right") { x = r.right + 6; y = r.bottom - b.offsetHeight; }
    else y = r.bottom + 6;
    const topSafe = 6 + (parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--afk-top")) || 0);
    b.style.left = Math.max(6, Math.min(x, innerWidth - b.offsetWidth - 6)) + "px";
    b.style.top = Math.max(topSafe, Math.min(y, innerHeight - b.offsetHeight - 6)) + "px";
  },
  close() {
    if (!this.kind) return;
    if (this.anchor) delete this.anchor.dataset.state;
    const leave = this.leave;
    Object.assign(this, { kind: "", anchor: null, leave: null, point: null });
    this.box.hidden = true;
    if (leave) leave();
  },
};

document.addEventListener("pointerdown", (ev) => {
  if (pop.kind && !pop.box.contains(ev.target) && (!pop.anchor || !pop.anchor.contains(ev.target))) pop.close();
});
addEventListener("resize", () => pop.position());

function menuRow(ic, label, fn) {
  const b = el("button", "menu-row");
  b.type = "button";
  if (ic) b.append(icon(ic, "icon14"));
  b.append(el("span", "menu-row-label", label));
  b.onclick = fn;
  return b;
}

// ---- Slim Compact Model Picker ----------------------------------------------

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
  pop.open("model", $("model"), "picker-pop", "above");

  const tabs = el("div", "picker-tabs");
  const search = el("div", "picker-search");
  const q = el("input", "picker-search-input");
  q.placeholder = "Search models";
  search.append(icon("magnify", "icon14"), q);

  const listbox = el("div", "picker-list");
  const think = el("div", "picker-think");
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
        const label = m.name || m.id;
        state.names[id] = label;
        if (words.every((w) => (id + " " + label + " " + p.name).toLowerCase().includes(w))) {
          shown.push({ id, label });
        }
      }
    }
    if (cur >= shown.length) cur = shown.length - 1;
    const rows = [];
    if (!shown.length) {
      rows.push(el("div", "session-empty", "No matching models"));
    } else {
      shown.forEach((it, i) => {
        const b = el("button", "menu-row" + (i === cur ? " sel" : ""));
        b.type = "button";
        b.setAttribute("role", "option");
        const ck = icon("check", "icon14");
        ck.style.opacity = it.id === modelKey() ? "0.75" : "0";
        b.append(el("span", "menu-row-label", it.label), ck);
        b.onclick = () => pick(it);
        rows.push(b);
      });
    }
    listbox.replaceChildren(...rows);
    if (cur >= 0 && rows[cur]) rows[cur].scrollIntoView({ block: "nearest" });
    pop.position();
  }

  function fillTabs() {
    tabs.replaceChildren(...ps.map((p) => {
      const b = el("button", "picker-tab" + (p === tab ? " on" : ""));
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
    const seg = el("div", "think-seg");
    for (const l of ls) {
      const b = el("button", "think-btn", levelFullName(l));
      b.type = "button";
      b.dataset.state = l === thinkingNow() ? "on" : "off";
      b.onclick = () => {
        setThinking(l);
        renderThink();
      };
      seg.append(b);
    }
    think.replaceChildren(el("div", "picker-think-head", "Reasoning"), seg);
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
  pop.leave = () => { if (!mobile.matches) input.focus(); };
  fillTabs();
  renderThink();
  fillList();
  if (!mobile.matches && !matchMedia("(pointer: coarse)").matches) q.focus();
}

// ---- Settings & Themes (No redundant /login button) -------------------------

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
  pop.open("settings", $("settings"), "menu-pad menu-w-md", "above");
  let choice = state.cfg.Theme;
  if (!themes[choice]) choice = "dark";
  const names = Object.keys(themes), rows = [];
  const mark = () => rows.forEach((b, i) => b.classList.toggle("sel", names[i] === choice));
  const preview = (t) => {
    choice = t;
    applyTheme(t);
    mark();
  };

  pop.box.append(el("div", "menu-head", "Theme"));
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

  pop.box.append(el("div", "menu-sep"));
  const sRow = el("div", "scale-row");
  const sCtrl = el("div", "scale-ctrl");
  const btnDec = el("button", "scale-btn", "−");
  const valBtn = el("button", "scale-val");
  const btnInc = el("button", "scale-btn", "+");
  btnDec.type = valBtn.type = btnInc.type = "button";
  btnDec.title = "Smaller (Ctrl+-)";
  btnInc.title = "Larger (Ctrl++)";
  valBtn.title = "Reset to 100% (Ctrl+0)";

  const syncScaleUI = () => {
    const px = currentRootPx();
    valBtn.textContent = scalePct(px) + "%";
    btnDec.disabled = px <= SCALE_STEPS[0];
    btnInc.disabled = px >= SCALE_STEPS[SCALE_STEPS.length - 1];
  };
  btnDec.onclick = () => { stepScale(-1, false); syncScaleUI(); };
  btnInc.onclick = () => { stepScale(1, false); syncScaleUI(); };
  valBtn.onclick = () => { applyScale(DEFAULT_ROOT_PX, false); syncScaleUI(); };
  syncScaleUI();

  sCtrl.append(btnDec, valBtn, btnInc);
  sRow.append(el("span", "scale-label", "Scale"), sCtrl);
  pop.box.append(sRow);

  pop.box.onkeydown = (ev) => {
    if (ev.key !== "ArrowDown" && ev.key !== "ArrowUp") return;
    ev.preventDefault();
    const i = (names.indexOf(choice) + (ev.key === "ArrowDown" ? 1 : -1) + names.length) % names.length;
    rows[i].focus();
  };
  pop.leave = () => {
    pop.box.onkeydown = null;
    if (choice !== state.cfg.Theme) setTheme(choice);
  };
  mark();
  pop.position();
  const at = rows[Math.max(0, names.indexOf(choice))];
  if (at && !matchMedia("(pointer: coarse)").matches) at.focus();
}

// ---- Sidebar Sessions & Toggled Search Button -------------------------------

function ago(unix) {
  const s = Math.max(0, Date.now() / 1000 - unix);
  if (s < 60) return "now";
  if (s < 3600) return Math.floor(s / 60) + "m";
  if (s < 172800) return Math.floor(s / 3600) + "h";
  return Math.floor(s / 86400) + "d";
}

function toggleSearch(force) {
  const next = typeof force === "boolean" ? force : !state.searchOpen;
  state.searchOpen = next;
  $("filter-wrap").hidden = !next;
  $("search-btn").setAttribute("aria-expanded", String(next));
  $("search-btn").classList.toggle("is-active", next);
  if (next) {
    if ($("shell").classList.contains("collapsed")) collapse(false);
    $("filter").focus();
    $("filter").select();
  } else {
    $("filter").value = "";
    state.filter = "";
    renderSessions();
  }
}

$("search-btn").onclick = () => toggleSearch();
$("filter").addEventListener("input", () => {
  state.filter = $("filter").value;
  renderSessions();
});
$("filter").addEventListener("keydown", (ev) => {
  if (ev.key === "Escape") {
    ev.preventDefault();
    ev.stopPropagation();
    toggleSearch(false);
    input.focus();
  }
});
$("filter-clear").onclick = () => {
  if ($("filter").value) {
    $("filter").value = "";
    state.filter = "";
    renderSessions();
    $("filter").focus();
  } else {
    toggleSearch(false);
  }
};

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

let renaming = "";
let titleRenaming = false;

// The list's order is afkd's: sessions at work first, then the pinned ones,
// then the rest, the latest first in each.
function sortSessions() {
  const rank = (s) => (s.running ? 0 : s.pinned ? 1 : 2);
  state.sessions.sort((a, b) => rank(a) - rank(b) || b.updated - a.updated);
}

function canSee(id) {
  return !!id && id === state.sid && !document.hidden && document.hasFocus();
}

function markSeen(id) {
  if (!id) return;
  const s = state.sessions.find((x) => x.id === id);
  const had = !!(s && s.unseen) || !!(state.info && state.info.id === id && state.info.unseen);
  if (s) s.unseen = false;
  if (state.info && state.info.id === id) state.info.unseen = false;
  if (had) {
    renderSessions();
    if (state.menu && state.menu.kind === "sessions") {
      state.menu.items = sessionItems();
      renderPanel();
    }
    rpc.call("session.seen", { id }).catch(() => {});
  }
}

// sessionActive marks the session on screen as working or done as soon as
// its events say so; afkd's notice follows with the same.
function sessionActive(id, running) {
  const s = state.sessions.find((x) => x.id === id);
  if (!s || s.running === running) return;
  s.running = running;
  if (running) s.unseen = false;
  else if (!canSee(id)) s.unseen = true;
  s.updated = Math.floor(Date.now() / 1000);
  sortSessions();
  renderSessions();
}

function setPinned(s, pinned) {
  s.pinned = pinned;
  sortSessions();
  renderSessions();
  rpc.call("session.pin", { id: s.id, pinned }).catch((e) => {
    s.pinned = !pinned;
    sortSessions();
    renderSessions();
    notify(e.message, true);
  });
}

// "5m ago" grows old on its own
setInterval(() => {
  if (!document.hidden && !renaming && state.sessions.length) renderSessions();
}, 30000);

function renderSessions() {
  if (renaming) return;
  const q = state.filter.trim().toLowerCase();
  const list = q
    ? state.sessions.filter((s) => ((s.name || "unnamed") + " " + (s.model || "")).toLowerCase().includes(q))
    : state.sessions;

  const nodes = [el("div", "session-group-label", q ? "Results" : "Sessions")];
  if (!list.length) {
    if (q) nodes.push(el("div", "session-empty", "No matches"));
    $("sessions").replaceChildren(...nodes);
    return;
  }

  for (let n = 0; n < list.length; n++) {
    const s = list[n], next = list[n + 1];
    const on = s.id === state.sid;
    const top = s.running || s.pinned;
    // a little air between the sessions held at the top and the rest
    const last = top && next && !next.running && !next.pinned;
    const unseen = !!(s.unseen && !s.running && !(on && state.running));
    const row = el("div", "session-row" + (on ? " on" : "") + (unseen ? " unseen" : "") + (last ? " group-end" : ""));
    const left = el("span", "session-left");
    left.append(
      icon(sessionIcons[s.icon] || "chat", "icon16 session-ic"),
      el("span", "session-name" + (s.naming ? " pulse" : ""), s.naming ? "naming" : s.name || "unnamed")
    );

    const right = el("span", "session-right");
    if (s.running || (on && state.running)) {
      right.append(icon("run", "icon15 spin"));
    } else {
      if (unseen) right.append(el("span", "session-dot"));
      if (s.pinned) right.append(icon("pin", "icon12 session-pin"));
      right.append(el("span", "session-age", ago(s.updated)));
      const more = el("button", "session-more");
      more.type = "button";
      more.setAttribute("aria-label", "Session options");
      more.append(icon("dots", "icon14"));
      more.onclick = (ev) => {
        ev.stopPropagation();
        sessionMenu(s, row, more);
      };
      right.append(more);
    }

    row.append(left, right);
    row.onclick = () => openSession(s.id);
    row.ondblclick = (ev) => {
      if (ev.target.closest(".session-more")) return;
      ev.stopPropagation();
      rename(s, row);
    };
    row.oncontextmenu = (ev) => {
      ev.preventDefault();
      sessionMenu(s, row, null, ev.clientX, ev.clientY);
    };
    nodes.push(row);
  }
  $("sessions").replaceChildren(...nodes);
}

function sessionMenu(s, row, anchorBtn, x, y) {
  if (anchorBtn) {
    if (pop.kind === "session" && pop.anchor === anchorBtn) return pop.close();
    pop.open("session", anchorBtn, "menu-pad menu-w-sm", "below-end");
  } else {
    pop.open("session", row, "menu-pad menu-w-sm", "");
    pop.point = { x, y };
  }
  pop.box.append(
    menuRow("pin", s.pinned ? "Unpin" : "Pin", () => { pop.close(); setPinned(s, !s.pinned); }),
    menuRow("edit", "Rename", () => { pop.close(); rename(s, row); }),
    menuRow("refresh", "Regenerate name", () => { pop.close(); regen(s.id); })
  );
  pop.position();
}

function saveSessionName(s, v) {
  if (!v || v === s.name) return;
  rpc.call("session.rename", { id: s.id, name: v, icon: s.icon }).catch((e) => notify(e.message, true));
  s.name = v;
  if (s.id === state.sid && state.info) state.info.name = v;
}

function rename(s, row) {
  renaming = s.id;
  const name = row.querySelector(".session-name");
  const box = el("input", "session-rename");
  box.value = s.name || "";
  box.onclick = (ev) => ev.stopPropagation();
  name.replaceWith(box);
  const end = (save) => {
    if (renaming !== s.id) return;
    renaming = "";
    if (save) saveSessionName(s, box.value.trim());
    renderSessions();
    draw();
  };
  box.onkeydown = (ev) => {
    if (ev.isComposing) return;
    ev.stopPropagation();
    if (ev.key === "Enter") end(true);
    else if (ev.key === "Escape") end(false);
  };
  box.onblur = () => end(true);
  setTimeout(() => { box.focus(); box.select(); });
}

function renameHeaderTitle() {
  if (!state.sid || !state.info || titleRenaming) return;
  const s = state.sessions.find((x) => x.id === state.sid) || state.info;
  titleRenaming = true;
  const titleEl = $("title");
  const box = el("input", "title-rename");
  box.value = s.name || "";
  titleEl.replaceWith(box);
  const end = (save) => {
    if (!titleRenaming) return;
    titleRenaming = false;
    if (save) saveSessionName(s, box.value.trim());
    box.replaceWith(titleEl);
    renderSessions();
    draw();
  };
  box.onkeydown = (ev) => {
    if (ev.isComposing) return;
    ev.stopPropagation();
    if (ev.key === "Enter") end(true);
    else if (ev.key === "Escape") end(false);
  };
  box.onblur = () => end(true);
  setTimeout(() => { box.focus(); box.select(); });
}
$("title").addEventListener("dblclick", renameHeaderTitle);

// ---- Slash Commands & Palette -----------------------------------------------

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
  dark: { dark: true, swatch: ["#a78bfa", "#86efac", "#fcd34d", "#f87171"], warn: "#fbbf24", danger: "#f87171", ok: "#4ade80" },
  light: { dark: false, swatch: ["#6d28d9", "#15803d", "#b45309", "#b91c1c"], warn: "#b45309", danger: "#c81e1e", ok: "#15803d" },
  gray: { dark: true, canvas: "#17181a", ink: "#d2d5da", swatch: ["#98a2b3", "#9bb5a3", "#c2b38c", "#c48d8d"], warn: "#c2b38c", danger: "#e07a7a", ok: "#84c79b" },
  mono: { dark: true, canvas: "#141415", ink: "#e4e4e7", swatch: ["#e4e4e7", "#a1a1aa", "#71717a", "#52525b"], warn: "#e4e4e7", danger: "#f87171", ok: "#a1a1aa" },
};
const levels = ["off", "minimal", "low", "medium", "high", "xhigh"];
const compactAsk = "Your context is being compacted: write what must survive into a summary file and run `afk compact --summary FILE --keep N`.";

async function systemTheme() {
  let t;
  try {
    if (native && typeof window.go?.main?.App?.Theme === "function") t = JSON.parse(await window.go.main.App.Theme());
    else if (appMode) t = await (await fetch("/__afk/theme?token=" + encodeURIComponent(token()), { cache: "no-store" })).json();
    else return;
  } catch { return; }
  if (!t || !t.bg || !t.fg) return;
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(t.bg.slice(i, i + 2), 16));
  themes.system = {
    dark: r * 299 + g * 587 + b * 114 < 128000,
    canvas: t.bg,
    ink: t.fg,
    swatch: [t.accent || t.fg, t.ok || t.fg, t.warn || t.fg, t.danger || t.fg],
    warn: t.warn || "#fbbf24",
    danger: t.danger || "#f87171",
    ok: t.ok || "#4ade80",
  };
}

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
  if (t.ok) root.style.setProperty("--afk-ok", t.ok);
  const bg = getComputedStyle(document.body).backgroundColor;
  document.querySelector('meta[name="theme-color"]').content = bg;
  if (window.afkAndroid) {
    const c = el("canvas").getContext("2d", { willReadFrequently: true });
    c.fillStyle = bg;
    c.fillRect(0, 0, 1, 1);
    window.afkAndroid.theme(t.dark, ...c.getImageData(0, 0, 1, 1).data.slice(0, 3));
  }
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
  if (native && window.runtime?.BrowserOpenURL) window.runtime.BrowserOpenURL(url);
  else if (appMode) fetch("/__afk/open?token=" + encodeURIComponent(token()) + "&url=" + encodeURIComponent(url), { method: "POST" }).catch(() => {});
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
  const say = () => el("div", "cmd-say");
  const row = (on) => {
    const b = el("button", "menu-row" + (on ? " sel" : ""));
    b.type = "button";
    return b;
  };
  if (!mn) {
    paletteMatches().forEach((c, i) => {
      const b = row(i === state.pal);
      b.append(el("span", "", c[0]), el("span", "menu-row-hint", c[1]));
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
    const ask = el("div", "", ["Type YES to continue", "Type SURE", "Type 100% to sign in"][mn.confirm]);
    ask.style.marginTop = "0.5rem";
    ask.style.color = "var(--foreground)";
    d.append(ask);
    rows.push(d);
  } else if (mn.stage === "oauth") {
    const d = say();
    if (!mn.url) d.append(el("span", "pulse", "starting"));
    else {
      const a = el("a", "", mn.url);
      a.href = mn.url;
      a.style.textDecoration = "underline";
      a.style.color = "var(--foreground)";
      d.append(a);
      if (mn.code) {
        const c = el("div", "", "and enter ");
        c.style.marginTop = "0.5rem";
        c.append(el("code", "inline-code", mn.code));
        d.append(c);
      }
    }
    rows.push(d);
  } else {
    let n = 0;
    for (const it of visible()) {
      if (it.header) {
        rows.push(el("div", "menu-head", it.label));
        continue;
      }
      const i = n++;
      const b = row(i === mn.cur);
      if (mn.kind === "login") {
        b.classList.add(it.active ? "on" : "off");
        b.append(logo(it.provider, "size-3.5"));
      }
      b.append(el("span", "menu-row-label", it.label));
      if (it.hint) b.append(el("span", "menu-row-hint", it.hint));
      if (mn.kind === "login" && it.active) b.append(icon("check", "icon14"));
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
        if (mn.kind === "theme") applyTheme(it.id);
      }
      rows.push(b);
    }
  }
  if (rows.length) list.replaceChildren(...rows);
  panel.classList.toggle("open", rows.length > 0);
  if (selected) requestAnimationFrame(() => selected.scrollIntoView({ block: opening ? "center" : "nearest" }));
  renderControls();
}

// ---- Subscription Quotas / Usage Panel --------------------------------------

function resetsIn(unix) {
  const m = Math.ceil((unix - Date.now() / 1000) / 60);
  if (m <= 0) return "now";
  if (m < 60) return m + "m";
  if (m < 1440) return Math.floor(m / 60) + "h " + (m % 60) + "m";
  return Math.floor(m / 1440) + "d " + Math.floor((m % 1440) / 60) + "h";
}

const limits = { open: false, data: null, tab: "", gen: 0 };

function showLimits(open) {
  limits.open = open;
  $("limits").hidden = !open;
  $("usage").setAttribute("aria-expanded", String(open));
  $("usage").classList.toggle("is-active", open);
  if (!open) return;
  if (mobile.matches) drawer(true);
  else if ($("shell").classList.contains("collapsed")) collapse(false);
  renderLimits();
  loadLimits();
}

async function loadLimits() {
  const gen = ++limits.gen;
  limits.loading = true;
  renderLimits();
  try {
    const u = (await rpc.call("usage")) || [];
    if (gen !== limits.gen) return;
    limits.data = u;
  } catch (e) {
    if (gen !== limits.gen) return;
    notify(e.message, true);
  }
  limits.loading = false;
  renderLimits();
}

function renderLimits() {
  const box = $("limits"), items = limits.data || [];
  if (!items.some((u) => u.provider === limits.tab)) limits.tab = "";
  const head = el("div", "limits-head");
  const tabs = el("div", "limits-tabs");
  const addTab = (id, title) => {
    const on = id === limits.tab;
    const b = el("button", "limits-tab" + (id ? " icon-only" : "") + (on ? " on" : ""));
    b.type = "button";
    b.title = title;
    b.append(id ? logo(id, "size-3.5") : el("span", "", "All"));
    b.onclick = () => { limits.tab = id; renderLimits(); };
    tabs.append(b);
  };
  addTab("", "All");
  for (const u of items) addTab(u.provider, u.name);

  const reload = el("button", "icon-btn");
  reload.type = "button";
  reload.style.width = reload.style.height = "1.5rem";
  reload.setAttribute("aria-label", "Reload usage");
  reload.append(icon("refresh", "icon14" + (limits.loading ? " spin-fast" : "")));
  reload.onclick = loadLimits;

  const close = el("button", "icon-btn");
  close.type = "button";
  close.style.width = close.style.height = "1.5rem";
  close.setAttribute("aria-label", "Close usage");
  close.append(icon("chevdown", "icon14"));
  close.onclick = () => showLimits(false);
  head.append(tabs, reload, close);

  const body = el("div", "limits-body");
  const note = (text, cls) => body.append(el("p", cls || "", text));
  if (!limits.data) note(limits.loading ? "fetching" : "unavailable", limits.loading ? "pulse" : "");
  else if (!items.length) note("no subscription signed in");
  else {
    const grid = el("div", "limits-grid");
    const num = (v) => (Number.isInteger(v) ? String(v) : v.toFixed(2));
    const amount = (v, unit) => (unit === "$" ? "$" + num(v) : num(v) + (unit ? " " + unit : ""));
    for (const u of items) {
      if (limits.tab && u.provider !== limits.tab) continue;
      const sec = el("section", "usage limits-section");
      const h = el("div", "limits-full limits-provider-head");
      h.append(logo(u.provider, "size-3.5"), el("span", "menu-row-label", u.name));
      if (u.plan) h.append(el("span", "limits-plan", u.plan));
      sec.append(h);
      if (u.error) sec.append(el("div", "err limits-full", u.error));
      for (const w of u.windows || []) {
        const p = w.used_pct;
        let detail = "";
        if (w.limit > 0) detail = amount(w.used || 0, w.unit === "$" ? "$" : "") + " / " + amount(w.limit, w.unit);
        else if (p < 0) detail = amount(w.used || 0, w.unit);
        const reset = w.resets > 0 ? resetsIn(w.resets) : "";
        const row = el("div", "limits-row");
        row.title = [w.label, detail, reset && "resets in " + reset].filter(Boolean).join(", ");
        row.append(el("span", "ctx-k", w.label));
        if (p >= 0) {
          const bar = el("span", "limits-bar");
          const fill = el("span", "limits-fill" + (p >= 90 ? " bad" : p >= 70 ? " warn" : ""));
          fill.style.width = Math.max(2, Math.min(100, p)) + "%";
          bar.append(fill);
          row.append(bar, el("span", "ctx-v", Math.round(p) + "%"));
        } else {
          row.append(el("span", "limits-wide ctx-v", detail));
        }
        row.append(el("span", "ctx-k tabular-nums", reset));
        sec.append(row);
      }
      grid.append(sec);
    }
    body.append(grid);
  }
  box.replaceChildren(head, body);
}

// ---- Command Execution & Keyboard Handling ----------------------------------

function sessionItems() {
  return [{ id: "new", label: "new" }].concat(state.sessions.map((s) => ({
    id: s.id,
    label: s.naming ? "naming" : s.name || "unnamed",
    hint: s.running ? "running" : (s.unseen ? "done  " : "") + ago(s.updated),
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
        openMenu("login", name, [{ header: true, label: "API" }, ...api, { header: true, label: "Account" }, ...acc]);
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
      case "/usage":
        closeMenu();
        return showLimits(true);
      case "/compact":
        closeMenu();
        if (state.sid && !state.running) submit(compactAsk);
        return;
      case "/clear":
        closeMenu();
        state.items = [];
        state.first = 0;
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
  if (state.sid && state.info) {
    Object.assign(state.info, { provider, model });
    rpc.call("session.model", { id: state.sid, provider, model }).catch((e) => notify(e.message, true));
  }
  draw();
}

function setThinking(level) {
  state.cfg.Thinking = level;
  remember("thinking", level);
  if (state.sid && state.info) {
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
    case "thinking": return setThinking(it.id);
    case "theme": return setTheme(it.id);
    case "sessions": return openSession(it.id);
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
      loadNames();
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
    if (mn.stage) return false;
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
  if (text || attached.length) submit(text);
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

// Desktop Shortcuts (Zoom, Sidebar Toggle, Session Search, New Session)
window.addEventListener("keydown", (ev) => {
  if (ev.key === "Escape" && pop.kind && ev.target !== input) {
    pop.close();
    return;
  }
  const mod = ev.ctrlKey || ev.metaKey;
  if (!mod || ev.altKey) return;
  if (ev.key === "=" || ev.key === "+" || ev.code === "NumpadAdd") {
    ev.preventDefault();
    stepScale(1, true);
  } else if (ev.key === "-" || ev.code === "NumpadSubtract") {
    ev.preventDefault();
    stepScale(-1, true);
  } else if (ev.key === "0" || ev.code === "Numpad0") {
    ev.preventDefault();
    applyScale(DEFAULT_ROOT_PX, true);
  } else if (!ev.shiftKey && ev.code === "KeyB") {
    ev.preventDefault();
    if (mobile.matches) drawer(!$("main").dataset.sidebarShelf);
    else collapse(!$("shell").classList.contains("collapsed"));
  } else if (!ev.shiftKey && ev.code === "KeyF") {
    ev.preventDefault();
    toggleSearch(!state.searchOpen);
  } else if (!ev.shiftKey && ev.code === "KeyN") {
    ev.preventDefault();
    drawer(false);
    newSession();
  }
});

window.addEventListener("keydown", (ev) => {
  if (ev.defaultPrevented || ev.ctrlKey || ev.metaKey || ev.altKey || pop.kind || state.menu) return;
  if (ev.key !== "PageUp" && ev.key !== "PageDown") return;
  const active = document.activeElement;
  if (active && active !== input && (active.tagName === "INPUT" || active.tagName === "TEXTAREA")) return;
  if (active === input && input.value.includes("\n")) return;
  if ($("main").classList.contains("home") || maxScrollOf(scroller) <= 1) return;
  ev.preventDefault();
  const up = ev.key === "PageUp";
  if (up) {
    stick = false;
    letGoAt = performance.now();
  }
  scroller.scrollBy({ top: (up ? -1 : 1) * scroller.clientHeight * 0.85, behavior: "smooth" });
});

// Ctrl+wheel changes the scale. The native window takes it before the page
// (see afk-gui) and calls afkZoom; a browser has to listen for it here.
window.afkZoom = (dir) => stepScale(dir, true);
if (!native) {
  window.addEventListener("wheel", (ev) => {
    if (!(ev.ctrlKey || ev.metaKey)) return;
    ev.preventDefault();
    if (ev.deltaY < 0) stepScale(1, true);
    else if (ev.deltaY > 0) stepScale(-1, true);
  }, { passive: false });
}

// ---- Chrome, Phone Pairing & Mobile Swipe Drawer ----------------------------

function notify(text, bad) {
  const t = el("div", "toast" + (bad ? " bad" : ""), text);
  const box = $("toasts");
  box.append(t);
  while (box.children.length > 3) box.firstElementChild.remove();
  setTimeout(() => {
    t.classList.add("gone");
    setTimeout(() => t.remove(), 220);
  }, 3200);
}

const mobile = matchMedia("(max-width: 767px)");

async function openPhone() {
  if (pop.kind === "phone") return pop.close();
  pop.open("phone", $("phone"), "menu-w-phone", "above");
  const show = (st) => {
    if (pop.kind !== "phone") return;
    const btn = (label, on) => {
      const b = el("button", "btn-outline", label);
      b.type = "button";
      b.style.width = "100%";
      b.style.marginTop = "0.75rem";
      b.onclick = () => {
        b.disabled = true;
        rpc.call("phone.set", { on }).then(show, (e) => {
          b.disabled = false;
          notify(e.message, true);
        });
      };
      return b;
    };
    const parts = [el("div", "ctx-title", "Phone")];
    if (st.on && st.qr) {
      const img = el("img", "qr");
      img.style.marginTop = "0.75rem";
      img.alt = "Pairing code";
      img.src = st.qr;
      const p = el("p", "ctx-k", "Scan it in the afk app, on the same network.");
      p.style.margin = "0.625rem 0 0";
      p.style.fontSize = "var(--text-xs)";
      parts.push(img, p, btn("Turn off", false));
    } else {
      if (st.error) {
        const er = el("p", "err-text", st.error);
        er.style.margin = "0.5rem 0 0";
        er.style.fontSize = "var(--text-xs)";
        parts.push(er);
      }
      const p = el("p", "ctx-k", "Opens port 7718 on your network. Whoever scans the code can run commands on this computer.");
      p.style.margin = "0.5rem 0 0";
      p.style.fontSize = "var(--text-xs)";
      p.style.lineHeight = "1.45";
      parts.push(p, btn("Turn on", true));
    }
    pop.box.replaceChildren(...parts);
    pop.position();
  };
  try {
    show(await rpc.call("phone.get"));
  } catch (e) {
    pop.close();
    notify(e.message, true);
  }
}

function drawer(open) {
  if (open) $("main").dataset.sidebarShelf = "open";
  else delete $("main").dataset.sidebarShelf;
  $("shell").classList.toggle("drawer", open);
}

function collapse(on) {
  $("side").dataset.collapsible = on ? "offcanvas" : "";
  $("shell").classList.toggle("collapsed", on);
}

$("toggle").onclick = () => (mobile.matches ? drawer(false) : collapse(true));
$("show").onclick = () => (mobile.matches ? drawer(true) : collapse(false));
$("main").addEventListener("pointerdown", (ev) => {
  if (!$("main").dataset.sidebarShelf || ev.pointerType === "touch") return;
  ev.preventDefault();
  ev.stopPropagation();
  drawer(false);
}, true);

let swipe = null;
$("shell").addEventListener("touchstart", (ev) => {
  swipe = null;
  if (!mobile.matches || ev.touches.length !== 1 || pop.kind) return;
  const open = !!$("main").dataset.sidebarShelf, t = ev.touches[0];
  if (!open) {
    if (ev.target === document.activeElement) return;
    for (let e = ev.target; e && e !== $("shell"); e = e.parentElement) {
      if (e.scrollWidth > e.clientWidth + 1 && /auto|scroll/.test(getComputedStyle(e).overflowX)) return;
    }
  }
  swipe = { open, x: t.clientX, y: t.clientY, px: t.clientX, pt: ev.timeStamp, v: 0, on: false, pos: 0, w: $("side").querySelector('[data-sidebar="panel"]').offsetWidth };
}, { passive: true });
$("shell").addEventListener("touchmove", (ev) => {
  if (!swipe) return;
  const t = ev.touches[0], dx = t.clientX - swipe.x, dy = t.clientY - swipe.y;
  if (!swipe.on) {
    if (Math.abs(dx) < 8 && Math.abs(dy) < 8) return;
    if (Math.abs(dx) < Math.abs(dy) * 1.2 || (dx > 0) === swipe.open || !ev.cancelable) {
      swipe = null;
      return;
    }
    swipe.on = true;
    $("shell").classList.add("drawer");
    $("main").style.transition = "none";
  }
  ev.preventDefault();
  if (ev.timeStamp > swipe.pt) swipe.v = (t.clientX - swipe.px) / (ev.timeStamp - swipe.pt);
  Object.assign(swipe, { px: t.clientX, pt: ev.timeStamp, pos: Math.max(0, Math.min(swipe.w, (swipe.open ? swipe.w : 0) + dx)) });
  $("main").style.translate = swipe.pos + "px 0";
}, { passive: false });
function settle(ev) {
  const s = swipe;
  swipe = null;
  if (!s) return;
  if (!s.on) {
    if (s.open && ev.type === "touchend" && $("main").contains(ev.target)) {
      ev.preventDefault();
      drawer(false);
    }
    return;
  }
  if (ev.cancelable) ev.preventDefault();
  $("main").style.transition = $("main").style.translate = "";
  drawer(Math.abs(s.v) > 0.3 ? s.v > 0 : s.pos > s.w / 2);
}
$("shell").addEventListener("touchend", settle);
$("shell").addEventListener("touchcancel", settle);

window.afkBack = () => {
  if (closeLightbox) closeLightbox(false);
  else if (pop.kind) pop.close();
  else if (state.menu || input.value.startsWith("/")) escape();
  else if (state.searchOpen) toggleSearch(false);
  else if ($("main").dataset.sidebarShelf) drawer(false);
  else return false;
  return true;
};

$("new").onclick = () => {
  drawer(false);
  newSession();
};
$("usage").onclick = () => showLimits(!limits.open);
$("phone").onclick = openPhone;
if (window.afkAndroid) {
  window.afkInsets = () => {
    const [top, bottom] = window.afkAndroid.insets().split(",");
    document.documentElement.style.setProperty("--afk-top", top + "px");
    document.documentElement.style.setProperty("--afk-bottom", bottom + "px");
  };
  window.afkInsets();
  $("phone").hidden = true;
  $("rescan").hidden = false;
  $("rescan").onclick = () => window.afkAndroid.scan();
}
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
  pop.open("actions", $("actions"), "menu-pad menu-w-sm", "below");
  const cur = state.sessions.find((x) => x.id === state.sid);
  if (cur) pop.box.append(menuRow("pin", cur.pinned ? "Unpin" : "Pin", () => { pop.close(); setPinned(cur, !cur.pinned); }));
  pop.box.append(
    menuRow("edit", "Rename", () => { pop.close(); renameHeaderTitle(); }),
    menuRow("refresh", "Regenerate name", () => { pop.close(); regen(state.sid); }),
    menuRow("compact", "Compact", () => { pop.close(); run("/compact"); })
  );
  pop.position();
};

$("composer").onsubmit = (ev) => {
  ev.preventDefault();
  if (state.running && !state.menu) return interrupt();
  if (state.menu || input.value.trim() || attached.length) enter();
};
$("composer").onclick = (ev) => {
  if ((ev.target === $("composer") || ev.target.classList.contains("composer-editor")) && !input.hidden) input.focus();
};
$("reconnect").onclick = () => connect(true);

if (appMode || native) {
  document.addEventListener("contextmenu", (ev) => {
    if (ev.defaultPrevented) return;
    ev.preventDefault();
    const target = ev.target instanceof Element ? ev.target : null;
    const ed = target ? target.closest("input, textarea") : null;
    const link = target ? target.closest("a[href]") : null;
    const rows = [];

    if (ed && !ed.disabled) {
      const a = ed.selectionStart ?? 0, b = ed.selectionEnd ?? 0;
      const sel = ed.value.slice(a, b);
      if (sel && !ed.readOnly) {
        rows.push(menuRow("", "Cut", () => {
          pop.close();
          copyText(sel);
          ed.focus();
          ed.setRangeText("", a, b, "start");
          ed.dispatchEvent(new Event("input", { bubbles: true }));
        }));
      }
      if (sel) {
        rows.push(menuRow("copy", "Copy", () => { pop.close(); copyText(sel); ed.focus(); }));
      }
      if (!ed.readOnly) {
        rows.push(menuRow("", "Paste", async () => {
          pop.close();
          ed.focus();
          try {
            const text = await navigator.clipboard.readText();
            if (!text) return;
            ed.setRangeText(text, a, b, "end");
            ed.dispatchEvent(new Event("input", { bubbles: true }));
          } catch {}
        }));
      }
      if (ed.value) {
        rows.push(menuRow("", "Select all", () => { pop.close(); ed.focus(); ed.select(); }));
      }
    } else {
      const sel = (window.getSelection()?.toString() || "");
      if (sel) {
        rows.push(menuRow("copy", "Copy", () => { pop.close(); copyText(sel); }));
      }
      if (link && /^https?:\/\//i.test(link.href)) {
        const href = link.href;
        rows.push(menuRow("globe", "Open link", () => { pop.close(); openLink(href); }));
        rows.push(menuRow("copy", "Copy link", () => { pop.close(); copyText(href); }));
      }
    }

    if (!rows.length) {
      if (pop.kind === "ctx") pop.close();
      return;
    }
    pop.open("ctx", null, "menu-pad menu-w-sm", "");
    pop.point = { x: ev.clientX, y: ev.clientY };
    pop.box.append(...rows);
    pop.position();
  });

  window.addEventListener("keydown", (ev) => {
    const mod = ev.ctrlKey || ev.metaKey;
    if (mod && !ev.altKey && !ev.shiftKey && (ev.code === "KeyS" || ev.code === "KeyP" || ev.code === "KeyU")) {
      ev.preventDefault();
    } else if (ev.altKey && !mod && (ev.key === "ArrowLeft" || ev.key === "ArrowRight")) {
      ev.preventDefault();
    }
  });
}


window.addEventListener("focus", () => {
  if (state.sid && !state.running) markSeen(state.sid);
});
document.addEventListener("visibilitychange", () => {
  if (!document.hidden && document.hasFocus() && state.sid && !state.running) markSeen(state.sid);
});

window.addEventListener("load", async () => {
  if (native) {
    if (typeof window.go?.main?.App?.Session === "function") {
      state.sid = await window.go.main.App.Session();
    }
    window.addEventListener("focus", () => systemTheme().then(() => applyTheme(state.cfg.Theme)));
    if (window.runtime?.EventsOn) {
      window.runtime.EventsOn("rpc", (line) => rpc.receive(line));
      window.runtime.EventsOn("closed", (gen) => { if (gen === nativeGen) lost(); });
    }
  } else {
    const m = location.hash.match(/session=([\w-]+)/);
    if (m) state.sid = m[1];
    if (appMode) window.addEventListener("focus", () => systemTheme().then(() => applyTheme(state.cfg.Theme)));
  }
  connect();
  draw();
});
