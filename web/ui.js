"use strict";
/* Small helpers every part uses: making elements, talking to Mercury, dialogs, menus, icons. */
const PHONE = / SollessPhone\b/.test(navigator.userAgent), HERE = PHONE ? "This phone" : "This PC", here_ = PHONE ? "this phone" : "this PC"; // in the Android app
if (PHONE) document.documentElement.classList.add("phone");
const Clipboard = {read: () => window.PhoneClip ? Promise.resolve(PhoneClip.read()) : navigator.clipboard.readText(), write: s => window.PhoneClip ? Promise.resolve(PhoneClip.write(s)) : navigator.clipboard.writeText(s)};
const $ = (s, r = document) => r.querySelector(s);
function el(tag, attrs = {}, ...kids){
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)){
    if (v == null || v === false) continue;
    if (k === "class") e.className = v;
    else if (k === "value") e.value = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v === true ? "" : v);
  }
  e.append(...kids.flat(3).filter(k => k != null && k !== false));
  return e;
}
const ICONS = {
  term: "M4 6l5 5-5 5M12 17h8", files: "M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2.5h8.5A1.5 1.5 0 0 1 21 9v8.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5z",
  both: "M4 5h16v14H4zM12 5v14", rows: "M4 5h16v14H4zM4 12h16", pop: "M14 4h6v6M20 4l-8 8M10 5H5v14h14v-5", home: "M4 11l8-7 8 7M6 10v9h12v-9",
  gear: "M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.2 2.2M16.2 16.2l2.2 2.2M18.4 5.6l-2.2 2.2M7.8 16.2l-2.2 2.2",
  x: "M6 6l12 12M18 6L6 18", plus: "M12 5v14M5 12h14", up: "M12 19V6M6 11l6-6 6 6", left: "M15 6l-6 6 6 6", right: "M9 6l6 6-6 6", again: "M19 12a7 7 0 1 1-2-5l2 2M19 4v5h-5",
  star: "M12 4l2.4 5.2 5.6.6-4.2 3.8 1.2 5.6L12 16.3 7 19.2l1.2-5.6L4 9.8l5.6-.6z", eye: "M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12zM12 9.5a2.5 2.5 0 1 0 0 5 2.5 2.5 0 0 0 0-5z",
  folder: "M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2.5h8.5A1.5 1.5 0 0 1 21 9v8.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5zM12 11v5M9.5 13.5h5", trash: "M5 7h14M10 7V4.5h4V7M7 7l1 12.5h8L17 7M10.5 10.5v6M13.5 10.5v6",
  pen: "M5 19l1-4L16 5l3 3L9 18zM14 7l3 3", more: "M5.5 11.5h1v1h-1zM11.5 11.5h1v1h-1zM17.5 11.5h1v1h-1z", find: "M10.5 5a5.5 5.5 0 1 0 0 11 5.5 5.5 0 0 0 0-11zM15 15l5 5", key: "M8 11a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM11 12l8-8M16 7l3 3",
  check: "M4 5h16v14H4zM8 12l3 3 5-6", bug: "M8.5 9a3.5 3.5 0 0 1 7 0M7 10h10v4a5 5 0 0 1-10 0zM12 10v9M4 8l3 2M20 8l-3 2M3.5 13.5H7M17 13.5h3.5M4.5 19l3-2M19.5 19l-3-2M9.5 4l1 2M14.5 4l-1 2",
  off: "M12 4v8M7 7a7 7 0 1 0 10 0", pc: "M4 5h16v11H4zM9 20h6M12 16v4", server: "M5 4h14v7H5zM5 13h14v7H5zM8 7.5h.01M8 16.5h.01", down: "M12 5v13M6 13l6 6 6-6", dock: "M20 4l-7 7M13 5v6h6M10 5H5v14h14v-5",
  conv: "M4 9a8 8 0 0 1 14-3l2 2M20 4v4h-4M20 15a8 8 0 0 1-14 3l-2-2M4 20v-4h4", names: "M4 7h9M4 12h6M4 17h9M16 5v14M14 5h4M14 19h4", fix: "M9.5 5.5l9 9a3 3 0 0 1-4 4l-9-9a3 3 0 0 1 4-4zM11 11.5l1.5 1.5M8 7.5l8.5 8.5",
  sort: "M3 6.5h5l1.5 2H15v4H3zM10 15.5h4l1.5 2H21v3.5H10zM6 12.5V18h4", zip: "M5 4h14v16H5zM12 4v2M12 8v2M12 12v2M10.5 16h3", unzip: "M5 9h14v11H5zM8 5l2-2M12 6V2M16 5l-2-2M12 12v2M10.5 16.5h3", twins: "M8 8h11v12H8zM5 16V4h11M11 13h5M11 16h5", undo: "M9 6L5 10l4 4M5 10h9a5 5 0 0 1 0 10h-3",
};
function icon(n){
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg"), p = document.createElementNS(s.namespaceURI, "path");
  s.setAttribute("viewBox", "0 0 24 24"); s.setAttribute("class", "i"); s.setAttribute("aria-hidden", "true"); p.setAttribute("d", ICONS[n]); s.append(p); return s;
}
const btn = (ico, title, onclick, cls = "") => el("button", {class: "ib " + cls, title, "aria-label": title, onclick}, icon(ico));

async function api(path, body = {}){
  let r;
  try { r = await fetch("/api/" + path, {method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify(body)}); }
  catch { throw new Error("Mercury has stopped. Open it again from its icon."); }
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || "Something went wrong (" + r.status + ").");
  return j;
}
function toast(text, bad, act){ // act: [words, what it does]
  const t = el("div", {class: "toast glass" + (bad ? " bad" : "")}, text, act ? el("button", {class: "btn small", onclick: act[1]}, act[0]) : "");
  if (!bad) document.querySelectorAll(".toast:not(.bad)").forEach(t => t.remove()); // one at a time, so they never pile up over the buttons
  if (act) document.querySelectorAll(".toast button").forEach(b => b.remove()); // only the last thing can be undone
  $("#toasts").append(t); while ($("#toasts").children.length > 4) $("#toasts").firstChild.remove();
  setTimeout(() => t.classList.add("bye"), bad || act ? 9000 : 3500); setTimeout(() => t.remove(), bad || act ? 9400 : 3900);
  t.onclick = () => t.remove();
}
const oops = e => toast(e.message || String(e), true);

/* a dialog. build(box, close) fills it; the promise gives whatever close() is given */
function dialog(title, build, cls = ""){
  return new Promise(res => {
    const d = el("dialog", {class: "dlg glass " + cls, "aria-label": title}), was = document.activeElement;
    let over = false;
    const close = v => { if (over) return; over = true; d.close(); d.remove(); was?.focus?.(); res(v); };
    d.append(el("div", {class: "dlg-h"}, el("h2", {}, title), btn("x", "Close", () => close())));
    const box = el("div", {class: "dlg-b"}); d.append(box); build(box, close);
    d.addEventListener("cancel", e => { e.preventDefault(); close(); });
    let down = null; d.addEventListener("pointerdown", e => down = e.target); d.addEventListener("click", e => { if (e.target === d && down === d) close(); });
    document.body.append(d); d.showModal(); (box.querySelector("[autofocus]") || box.querySelector("input,textarea,.btn.main"))?.focus();
  });
}
const ask = (title, text, yes = "Yes", {no = "Cancel", danger = false} = {}) => dialog(title, (b, close) => b.append(el("p", {class: "say"}, text),
  el("div", {class: "acts"}, el("button", {class: "btn", onclick: () => close(false)}, no), el("button", {class: "btn main" + (danger ? " danger" : ""), autofocus: true, onclick: () => close(true)}, yes))));
const choose = (title, text, opts) => dialog(title, (b, close) => b.append(el("p", {class: "say"}, text), el("div", {class: "acts wrap"}, opts.map(([v, n, main]) => el("button", {class: "btn" + (main ? " main" : ""), autofocus: main, onclick: () => close(v)}, n)))));
const askText = (title, label, value = "", yes = "OK", stem = false) => dialog(title, (b, close) => {
  const i = el("input", {class: "field", value, spellcheck: "false", autofocus: true});
  b.append(el("form", {onsubmit: e => { e.preventDefault(); if (i.value.trim()) close(i.value); }}, el("label", {class: "lab"}, label, i), el("div", {class: "acts"}, el("button", {type: "button", class: "btn", onclick: () => close()}, "Cancel"), el("button", {class: "btn main"}, yes))));
  setTimeout(() => { const n = value.lastIndexOf("."); i.setSelectionRange(0, stem && n > 0 ? n : value.length); });
});

/* a right-click menu: [icon, words, action, keys] rows, null for a line */
function menu(x, y, rows){
  $("#menus").replaceChildren();
  const m = el("div", {class: "menu glass", role: "menu"}), was = document.activeElement;
  const shut = back => { m.remove(); removeEventListener("pointerdown", out, true); removeEventListener("blur", shut); if (back === true) was?.focus?.(); };
  const out = e => { if (!m.contains(e.target)) shut(); };
  for (const r of rows.filter(r => r || r === null).filter((r, i, l) => r || i && l[i - 1] && i < l.length - 1)) m.append(r === null ? el("hr") : el("button", {role: "menuitem", disabled: !r[2], onclick: () => { shut(true); r[2](); }}, icon(r[0]), el("span", {}, r[1]), r[3] ? el("kbd", {}, r[3]) : ""));
  m.onkeydown = e => { const b = [...m.querySelectorAll("button:not(:disabled)")], i = b.indexOf(document.activeElement); e.stopPropagation();
    if (e.key === "ArrowDown") b[(i + 1) % b.length].focus(); else if (e.key === "ArrowUp") b[(i - 1 + b.length) % b.length].focus(); else if (e.key === "Escape") shut(true); else return; e.preventDefault(); };
  m.oncontextmenu = e => e.preventDefault();
  $("#menus").append(m);
  const r = m.getBoundingClientRect(); m.style.left = Math.max(6, Math.min(x, innerWidth - r.width - 6)) + "px"; m.style.top = Math.max(6, Math.min(y, innerHeight - r.height - 6)) + "px";
  m.querySelector("button:not(:disabled)")?.focus(); addEventListener("pointerdown", out, true); addEventListener("blur", shut);
}
const under = (e, rows) => { const r = e.currentTarget.getBoundingClientRect(); menu(r.left, r.bottom + 4, rows); };

const size = n => { if (n < 1024) return n + " B"; const u = ["KB", "MB", "GB", "TB"]; let i = -1; do { n /= 1024; i++; } while (n >= 1000 && i < 3); return (n < 10 ? n.toFixed(1) : Math.round(n)) + " " + u[i]; };
const when = t => { if (!t) return ""; const d = new Date(t * 1000), now = new Date(); const time = d.toLocaleTimeString([], {hour: "numeric", minute: "2-digit"}); return d.toDateString() === now.toDateString() ? "Today " + time : d.toLocaleDateString([], {month: "short", day: "numeric", year: d.getFullYear() === now.getFullYear() ? undefined : "numeric"}) + (d.getFullYear() === now.getFullYear() ? " " + time : ""); };
const plural = (n, one, many = one + "s") => n + " " + (n === 1 ? one : many);
/* drag a divider: moved(0..1) along the parent */
function divider(vertical, moved, done){
  const d = el("div", {class: "div " + (vertical() ? "v" : "h"), role: "separator", title: "Drag to resize. Double-click for even halves."});
  d.onpointerdown = e => { d.setPointerCapture(e.pointerId); d.classList.add("on");
    d.onpointermove = m => { const r = d.parentElement.getBoundingClientRect(); moved(Math.min(.85, Math.max(.15, vertical() ? (m.clientX - r.left) / r.width : (m.clientY - r.top) / r.height))); };
    d.onpointerup = d.onpointercancel = () => { d.onpointermove = null; d.classList.remove("on"); done(); }; };
  d.ondblclick = () => { moved(.5); done(); };
  return d;
}
