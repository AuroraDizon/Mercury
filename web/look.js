"use strict";
/* The look: ready-made skies, your own colours, the terminal's colours, glass and lettering. */
const SKIES = {
  mercury: {name: "Mercury", night: "#040509", panel: "#10131c", text: "#d5dae6", accent: "#c9d3e6", glow: "#39425c", star: "#e8eeff"},
  sol:     {name: "Sol gold", night: "#080603", panel: "#17110a", text: "#e6e3dc", accent: "#d9a441", glow: "#6b4215", star: "#ffe6b8"},
  venus:   {name: "Venus", night: "#120a10", panel: "#24141f", text: "#f0dbe3", accent: "#f0a6bf", glow: "#7a3757", star: "#ffdbe8"},
  earth:   {name: "Earth", night: "#040b12", panel: "#0c1d29", text: "#d3e7ee", accent: "#6fc7df", glow: "#175a72", star: "#d9f3ff"},
  mars:    {name: "Mars", night: "#0f0504", panel: "#22100d", text: "#f0dcd6", accent: "#ec8160", glow: "#7a2a1b", star: "#ffd9cc"},
  jupiter: {name: "Jupiter", night: "#0d0906", panel: "#211811", text: "#eee2d3", accent: "#dfb088", glow: "#754a2c", star: "#ffeeda"},
  saturn:  {name: "Saturn", night: "#0c0a05", panel: "#1e1a10", text: "#ede5cd", accent: "#e6cf8b", glow: "#6a592a", star: "#fff3d0"},
  uranus:  {name: "Uranus", night: "#030d0e", panel: "#0b2022", text: "#d2ecea", accent: "#84dfd4", glow: "#1d6664", star: "#dcfffb"},
  neptune: {name: "Neptune", night: "#04061a", panel: "#0e1433", text: "#d6dcf7", accent: "#8aa4ff", glow: "#2a3a9c", star: "#dfe6ff"},
  pluto:   {name: "Pluto", night: "#0d0815", panel: "#1b1228", text: "#e0d8ee", accent: "#bb9cf0", glow: "#4b2f7d", star: "#ece2ff"},
};
const ANSI = ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white", "brightBlack", "brightRed", "brightGreen", "brightYellow", "brightBlue", "brightMagenta", "brightCyan", "brightWhite"];
const scheme = (name, bg, fg, cur, list) => ({name, background: bg, foreground: fg, cursor: cur, ...Object.fromEntries(list.split(" ").map((c, i) => [ANSI[i], "#" + c]))});
const SCHEMES = {
  sky: scheme("Match the sky", "", "", "", "23262f ff7b7b 8fe3a8 ecc877 8fb4ff d7a3ff 82dfe0 d5d9e4 6b7080 ff9d9d adf3c2 f7dc9a b1cbff e6c4ff a9f1f0 ffffff"),
  dracula: scheme("Dracula", "#282a36", "#f8f8f2", "#f8f8f2", "21222c ff5555 50fa7b f1fa8c bd93f9 ff79c6 8be9fd f8f8f2 6272a4 ff6e6e 69ff94 ffffa5 d6acff ff92df a4ffff ffffff"),
  tokyo: scheme("Tokyo Night", "#1a1b26", "#c0caf5", "#c0caf5", "15161e f7768e 9ece6a e0af68 7aa2f7 bb9af7 7dcfff a9b1d6 565f89 f7768e 9ece6a e0af68 7aa2f7 bb9af7 7dcfff c0caf5"),
  nord: scheme("Nord", "#2e3440", "#d8dee9", "#d8dee9", "3b4252 bf616a a3be8c ebcb8b 81a1c1 b48ead 88c0d0 e5e9f0 616e88 bf616a a3be8c ebcb8b 81a1c1 b48ead 8fbcbb eceff4"),
  gruvbox: scheme("Gruvbox", "#282828", "#ebdbb2", "#ebdbb2", "282828 cc241d 98971a d79921 458588 b16286 689d6a a89984 928374 fb4934 b8bb26 fabd2f 83a598 d3869b 8ec07c ebdbb2"),
  solarized: scheme("Solarized", "#002b36", "#93a1a1", "#93a1a1", "073642 dc322f 859900 b58900 268bd2 d33682 2aa198 eee8d5 586e75 cb4b16 859900 b58900 839496 6c71c4 2aa198 fdf6e3"),
  matrix: scheme("Matrix", "#020a04", "#39ff6a", "#39ff6a", "0a1a0d 3cbf5a 39ff6a a8ff60 2fae55 5dff8c 7dffa8 b8ffc8 2f7a40 5dff8c 7dffa8 c8ffa0 4fd27a 8dffb0 aaffc8 e8ffee"),
};
const FONTS = {jetbrains: ["JetBrains Mono", "'JetBrains Mono'"], fira: ["Fira Code", "'Fira Code'"], cascadia: ["Cascadia (Windows)", "'Cascadia Mono','Cascadia Code',Consolas"], consolas: ["Consolas (Windows)", "Consolas"]};
const DEFAULT = {sky: "mercury", colors: {}, stars: true, twinkle: true, falling: true, cloud: true, amount: 1, glass: .55, frost: 12, termGlass: .5, termStars: true, glow: .6,
  scheme: "sky", ansi: {}, font: "jetbrains", size: 15, uiFont: "inter", uiSize: 14, cursor: "bar", blink: true, copySelect: false, view: "both", flow: "auto", cut: .5, cutPane: .5, cutStack: .5, pcPane: true, hidden: false, askClose: true, updates: true};
if (PHONE) Object.assign(DEFAULT, {size: 13, uiSize: 15, blink: false, view: "term"});
let set = {...DEFAULT};

const rgb = h => { const n = parseInt(h.slice(1), 16); return [n >> 16 & 255, n >> 8 & 255, n & 255]; };
const mix = (a, b, k) => { const x = rgb(a), y = rgb(b); return "#" + x.map((v, i) => Math.round(v + (y[i] - v) * k).toString(16).padStart(2, "0")).join(""); };
const light = h => { const [r, g, b] = rgb(h); return (.299 * r + .587 * g + .114 * b) / 255; };
const colors = () => ({...(SKIES[set.sky] || SKIES.mercury), ...set.colors});

function termTheme(){
  const c = colors(), s = SCHEMES[set.scheme] || SCHEMES.sky, bg = set.ansi.background || s.background || mix(c.night, c.panel, .35);
  const t = {...s, background: bg, foreground: s.foreground || c.text, cursor: s.cursor || c.accent, ...set.ansi};
  delete t.name;
  return {...t, cursorAccent: bg, selectionBackground: mix(bg, c.accent, .4), ...Object.fromEntries([["", "30"], ["Hover", "55"], ["Active", "70"]].map(([k, a]) => ["scrollbarSlider" + k + "Background", c.accent + a]))};
}
function applyLook(){
  const c = colors(), st = document.documentElement.style, t = termTheme(), ink = light(c.night) > .5 ? "#000000" : "#ffffff";
  for (const [k, v] of Object.entries({night: c.night, text: c.text, accent: c.accent, "glow-c": c.glow, dim: mix(c.text, c.panel, .42), bright: mix(c.text, ink, .6),
    "accent-ink": light(c.accent) > .5 ? "#0a0a0e" : "#ffffff", "panel-rgb": rgb(c.panel).join(), "accent-rgb": rgb(c.accent).join(), "edge-rgb": rgb(mix(c.accent, ink, .5)).join(), "term-rgb": rgb(t.background).join(),
    glass: set.glass, frost: set.frost + "px", "term-glass": set.stars && set.termStars ? set.termGlass : 1, glow: set.glow, fs: set.uiSize + "px",
    ui: {inter: "Inter,'Segoe UI',sans-serif", garamond: "'EB Garamond',Georgia,serif", atkinson: "'Atkinson Hyperlegible',sans-serif", system: "'Segoe UI',system-ui,sans-serif"}[set.uiFont]})) st.setProperty("--" + k, v);
  st.colorScheme = light(c.panel) > .5 ? "light" : "dark";
  $('meta[name="theme-color"]').content = c.night;
  Sky.reset(); Terms.restyle();
}
let saveSoon;
function change(k, v){ set[k] = v; applyLook(); clearTimeout(saveSoon); saveSoon = setTimeout(saveLook, 350); }
const saveLook = () => { clearTimeout(saveSoon); saveSoon = 0; return api("settings", {settings: set}).catch(oops); };
function gotLook(s){ s ||= {}; if (saveSoon) return; const now = JSON.stringify(set); set = {...DEFAULT, ...s, colors: s.colors || {}, ansi: s.ansi || {}}; if (PHONE) set.pcPane = true, set.view === "both" && (set.view = "term"); if (JSON.stringify(set) !== now || !gotLook.once){ gotLook.once = true; applyLook(); } }

const Look = (() => {
  let box = null, tab = "sky";
  const row = (name, note, ...c) => el("div", {class: "set"}, el("div", {}, el("b", {}, name), note ? el("small", {}, note) : ""), ...c);
  const onoff = (k, name, note) => row(name, note, el("button", {class: "sw", role: "switch", "aria-checked": String(!!set[k]), "aria-label": name, onclick: e => { change(k, !set[k]); e.currentTarget.setAttribute("aria-checked", String(set[k])); }}));
  const slide = (k, name, lo, hi, step, ends) => row(name, "", el("div", {class: "sl"}, el("small", {}, ends[0]), el("input", {type: "range", min: lo, max: hi, step, value: set[k], "aria-label": name, oninput: e => change(k, +e.target.value)}), el("small", {}, ends[1])));
  const pick = (k, name, opts, note) => row(name, note, el("select", {class: "field", "aria-label": name, onchange: e => change(k, e.target.value)}, Object.entries(opts).map(([v, n]) => el("option", {value: v, selected: set[k] === v}, n))));
  const color = (name, now, on, own, reset) => el("div", {class: "col"}, el("label", {}, el("input", {type: "color", value: now, "aria-label": name, oninput: e => on(e.target.value), onchange: () => draw()}), el("span", {}, name)), own ? btn("again", "Back to the ready-made colour", reset, "tiny") : "");
  const mine = (k, name) => color(name, colors()[k], v => change("colors", {...set.colors, [k]: v}), k in set.colors, () => { const c = {...set.colors}; delete c[k]; change("colors", c); draw(); });
  const ansi = (k, name) => color(name, termTheme()[k], v => change("ansi", {...set.ansi, [k]: v}), k in set.ansi, () => { const c = {...set.ansi}; delete c[k]; change("ansi", c); draw(); });
  const ACCENTS = ["#c9d3e6", "#d9a441", "#f0a6bf", "#ec8160", "#ef6a6a", "#8fe3a8", "#84dfd4", "#6fc7df", "#8aa4ff", "#bb9cf0"];
  const PAGES = {
    sky: ["Colors", () => [
      el("div", {class: "skies"}, Object.entries(SKIES).map(([k, s]) => el("button", {class: "skyb", "aria-pressed": String(set.sky === k && !Object.keys(set.colors).length), style: `background:radial-gradient(circle at 30% 20%,${s.glow},${s.night} 70%);color:${s.text}`, onclick: () => { set.colors = {}; change("sky", k); draw(); }}, el("i", {style: `background:radial-gradient(circle at 32% 30%,${mix(s.accent, "#ffffff", .35)},${s.accent} 45%,${mix(s.accent, "#000000", .7)})`}), s.name))),
      el("h3", {}, "Accent color"), el("div", {class: "dots"}, ACCENTS.map(a => el("button", {class: "dotb", "aria-label": "Accent " + a, "aria-pressed": String(colors().accent === a), style: "background:" + a, onclick: () => { change("colors", {...set.colors, accent: a}); draw(); }})), el("label", {class: "dotb any", title: "Any color you like"}, el("input", {type: "color", value: colors().accent, "aria-label": "Any accent color", oninput: e => change("colors", {...set.colors, accent: e.target.value}), onchange: () => draw()}))),
      el("h3", {}, "Your own colors"), el("div", {class: "cols"}, mine("night", "Sky"), mine("glow", "Nebula"), mine("star", "Stars"), mine("panel", "Glass"), mine("text", "Lettering"), mine("accent", "Accent"))]],
    stars: ["Stars and glass", () => [
      onoff("stars", "Stars", "The whole night sky behind the glass."), onoff("twinkle", "Twinkling"), onoff("falling", "Falling stars", "One every so often."), onoff("cloud", "Milky Way"),
      slide("amount", "How many stars", .3, 2.5, .1, ["Few", "Many"]), slide("glow", "Nebula glow", 0, 1, .05, ["Off", "Bright"]),
      el("h3", {}, "Glass"), slide("glass", "File panels", .15, .97, .01, ["Clear", "Solid"]), slide("frost", "Frost", 0, 30, 1, ["None", "Heavy"]),
      onoff("termStars", "Stars behind the terminal", "Turn off for a plain background there."), slide("termGlass", "Terminal glass", .1, .97, .01, ["Clear", "Solid"])]],
    term: ["Terminal", () => [
      pick("scheme", "Colors", Object.fromEntries(Object.entries(SCHEMES).map(([k, s]) => [k, s.name]))), pick("font", "Lettering", Object.fromEntries(Object.entries(FONTS).map(([k, f]) => [k, f[0]]))),
      slide("size", "Size", 9, 28, 1, ["Small", "Big"]), pick("cursor", "Cursor", {bar: "Thin bar", block: "Block", underline: "Underline"}), onoff("blink", "Blinking cursor"), onoff("copySelect", "Copy as soon as I select"),
      el("h3", {}, "Your own terminal colors"), el("div", {class: "cols"}, ansi("background", "Background"), ansi("foreground", "Text"), ansi("cursor", "Cursor"), ANSI.map(a => ansi(a, a.replace("bright", "bright ").replace(/^./, c => c.toUpperCase()).toLowerCase().replace(/^./, c => c.toUpperCase()))))]],
    app: ["Layout", () => [
      PHONE ? "" : pick("flow", "Terminal and files", {auto: "Whatever fits the window", side: "Side by side", stack: "One above the other"}), PHONE ? "" : onoff("pcPane", "Show this PC beside the server", "Off shows only the server's files."), onoff("hidden", "Show hidden files"),
      pick("uiFont", "Lettering", {inter: "Inter", garamond: "EB Garamond, as in Sol Light", atkinson: "Atkinson Hyperlegible (easy to read)", system: PHONE ? "The phone's own" : "Windows"}), slide("uiSize", "Size", 12, 19, 1, ["Small", "Big"]), PHONE ? "" : onoff("askClose", "Ask before closing with a terminal open"), onoff("updates", "Look for new versions", "Asks GitHub now and then. Nothing about you is sent."),
      el("button", {class: "btn", onclick: async () => { if (await ask("Start over?", "This puts every color and setting back to how Mercury came. Your servers stay.", "Put it back")) { set = {...DEFAULT, colors: {}, ansi: {}}; change("sky", "mercury"); App.draw(); draw(); } }}, "Put all settings back")]],
  };
  function draw(){
    if (!box) return;
    const at = box.querySelector(".setb")?.scrollTop || 0;
    box.replaceChildren(el("div", {class: "dlg-h"}, el("h2", {}, "Make it yours"), btn("x", "Close settings", toggle)), el("div", {class: "tabs"}, Object.entries(PAGES).map(([k, p]) => el("button", {"aria-pressed": String(k === tab), onclick: () => { tab = k; draw(); box.querySelector(".setb").scrollTop = 0; }}, p[0]))),
      el("div", {class: "setb"}, PAGES[tab][1]()), el("small", {class: "ver"}, "Mercury " + (App.state?.version || "") + " by Solless · ", el("button", {class: "lnk", onclick: licenses}, "Licenses")));
    box.querySelector(".setb").scrollTop = at;
  }
  async function checkNow(e){
    const b = e.currentTarget; b.disabled = true; b.classList.add("busy");
    try { const {version} = await api("update/check"); toast(version ? "Mercury " + version + " is out." : "You have the newest version, " + App.state.version + "."); } catch (x){ oops(x); } finally { b.disabled = false; b.classList.remove("busy"); }
  }
  async function licenses(){ const t = await (await fetch("/licenses.txt")).text(); dialog("Licenses", b => b.append(el("pre", {class: "lic"}, t)), "wide"); }
  function toggle(){ if (box){ box.remove(); box = null; return; } box = el("aside", {class: "drawer glass", "aria-label": "Settings"}); document.body.append(box); draw(); box.onkeydown = e => { if (e.key === "Escape") toggle(); }; }
  document.addEventListener("change", e => { if (box?.contains(e.target) && e.target.tagName === "SELECT") App.draw(); });
  document.addEventListener("click", e => { if (box?.contains(e.target) && e.target.closest(".sw")) App.draw(); });
  return {toggle, draw, checkNow};
})();
