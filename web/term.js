"use strict";
/* Terminals. The shell itself lives in Mercury, not in the window, so it carries on when its panel
   is popped out or put back: the new window is shown everything so far, then keeps up. */
const Terms = (() => {
  const live = new Map(); // id -> what this window is showing
  const enc = new TextEncoder();
  const font = () => (FONTS[set.font] || FONTS.jetbrains)[1] + ",'JetBrains Mono',Consolas,monospace";
  const options = () => ({theme: {...termTheme(), background: "#00000000"}, fontFamily: font(), fontSize: set.size, cursorStyle: set.cursor, cursorBlink: set.blink, cursorWidth: 2});

  function get(id){
    if (live.has(id)) return live.get(id);
    const pc = App.state.terms.find(t => t.id === id)?.pc, build = App.state.winBuild; // PowerShell's lines wrap Windows' way
    const t = {id, box: el("div", {class: "tbox"}), ended: ""};
    const x = t.x = new Terminal({...options(), allowTransparency: true, allowProposedApi: true, scrollback: 10000, ...(pc && build ? {windowsPty: {backend: "conpty", buildNumber: build}} : {}), minimumContrastRatio: 1});
    x.loadAddon(t.fit = new FitAddon.FitAddon()); x.loadAddon(t.find = new SearchAddon.SearchAddon()); x.loadAddon(new Unicode11Addon.Unicode11Addon()); x.unicode.activeVersion = "11";
    x.loadAddon(new WebLinksAddon.WebLinksAddon((e, u) => { if (e.ctrlKey || PHONE) api("link", {path: u}).catch(oops); else toast("Hold Ctrl and click to open the link."); }));
    x.open(t.box);
    const ws = t.ws = new WebSocket(`ws://${location.host}/ws/term?id=${id}`); ws.binaryType = "arraybuffer";
    let replay = 0, quiet = true, seen = 0;
    const say = o => ws.readyState === 1 && ws.send(JSON.stringify(o));
    ws.onmessage = e => {
      if (typeof e.data === "string"){
        const m = JSON.parse(e.data);
        if ("replay" in m){ replay = m.replay; if (!replay) quiet = false; fit(t); say({cols: x.cols, rows: x.rows}); }
        if (m.ended) end(t, m.ended);
        return;
      }
      const n = e.data.byteLength; seen += n;
      const last = seen >= replay;
      x.write(new Uint8Array(e.data), () => { if (last) quiet = false; say({ack: seen}); }); // old questions in the replay mustn't be answered again
    };
    ws.onclose = () => { if (!t.ended && live.has(id)) end(t, "Disconnected."); };
    const send = d => { if (t.ctrl && typeof d === "string" && d.length === 1){ d = String.fromCharCode(d.toUpperCase().charCodeAt(0) & 31); t.ctrl = false; t.lit?.(); } if (!quiet && ws.readyState === 1) ws.send(typeof d === "string" ? enc.encode(d) : d); };
    x.onData(send); x.onBinary(d => send(Uint8Array.from(d, c => c.charCodeAt(0))));
    t.type = s => send(s);
    x.onResize(s => say(s)); x.onBell(() => { t.box.classList.remove("bell"); void t.box.offsetWidth; t.box.classList.add("bell"); });
    x.onTitleChange(s => { t.title = s; });
    x.onSelectionChange(() => { if (set.copySelect && x.hasSelection()) Clipboard.write(x.getSelection()).catch(() => {}); });
    x.attachCustomKeyEventHandler(e => {
      if (e.type !== "keydown") return true;
      const k = e.key.toLowerCase(), c = e.ctrlKey && !e.altKey;
      const mine = fn => { e.preventDefault(); fn(); return false; };
      if ((c && k === "v") || (e.shiftKey && k === "insert")) return mine(() => paste(t));
      if (c && k === "c" && (e.shiftKey || x.hasSelection())) return mine(() => copy(t));
      if (c && e.shiftKey && k === "f") return mine(() => findBar(t));
      if (c && (k === "=" || k === "+")) return mine(() => change("size", Math.min(28, set.size + 1)));
      if (c && k === "-") return mine(() => change("size", Math.max(9, set.size - 1)));
      if (c && k === "0") return mine(() => change("size", 15));
      if ((c && k === "tab") || (c && e.shiftKey && (k === "t" || k === "w"))) return false; // the panel's own keys
      return true;
    });
    t.box.addEventListener("contextmenu", e => { e.preventDefault(); if (e.ctrlKey || e.shiftKey || PHONE) return more(t, e.clientX, e.clientY); if (x.hasSelection()) copy(t); else paste(t); });
    new ResizeObserver(() => fit(t)).observe(t.box);
    live.set(id, t);
    return t;
  }
  function more(t, a, b){
    menu(a, b, [["pen", "Copy", t.x.hasSelection() && (() => copy(t)), "Ctrl+C"], ["down", "Paste", () => paste(t), "Ctrl+V"], ["both", "Select everything", () => t.x.selectAll()], null, ["find", "Find…", () => findBar(t), "Ctrl+Shift+F"], ["trash", "Clear the screen", () => { t.x.clear(); t.x.focus(); }]]);
  }
  function fit(t){ if (t.box.isConnected && t.box.clientWidth > 40 && t.box.clientHeight > 30) try { t.fit.fit(); } catch {} }
  async function copy(t){ try { await Clipboard.write(t.x.getSelection()); toast("Copied."); } catch { toast("Couldn't copy.", true); } t.x.clearSelection(); }
  async function paste(t){
    let s; try { s = await Clipboard.read(); } catch { return toast("Windows didn't let Mercury read the clipboard. Shift+Insert or Ctrl+V may ask for permission.", true); }
    if (!s) return;
    const lines = s.trimEnd().split(/\r?\n/).length;
    // several lines at a bare prompt would each run at once
    if (lines > 1 && !t.x.modes.bracketedPasteMode && !await ask("Paste " + lines + " lines?", "Each line will run as soon as it's pasted.", "Paste")) return;
    t.x.paste(s); t.x.focus();
  }
  function end(t, why){ if (t.ended) return; t.ended = why; t.x.write(`\r\n\x1b[2m── ${why} ──\x1b[0m\r\n`); t.x.options.cursorBlink = false; }
  function drop(id){ const t = live.get(id); if (!t) return; live.delete(id); t.ws.close(); t.x.dispose(); t.box.remove(); }
  function findBar(t){
    t.box.parentElement.querySelector(".findbar")?.remove();
    const i = el("input", {class: "field", placeholder: "Find in the terminal", spellcheck: "false"}), a = () => { const h = colors().accent; return {decorations: {matchBackground: mix(h, "#000000", .55), activeMatchBackground: h, matchOverviewRuler: h, activeMatchColorOverviewRuler: h}}; };
    const shut = () => { t.find.clearDecorations(); b.remove(); t.x.focus(); };
    const b = el("div", {class: "findbar glass"}, i, btn("up", "Earlier", () => t.find.findPrevious(i.value, a())), btn("down", "Later", () => t.find.findNext(i.value, a())), btn("x", "Close", shut));
    i.oninput = () => t.find.findPrevious(i.value, {...a(), incremental: true}); b.onkeydown = e => { e.stopPropagation(); if (e.key === "Escape") shut(); if (e.key === "Enter") e.shiftKey ? t.find.findNext(i.value, a()) : t.find.findPrevious(i.value, a()); };
    t.box.parentElement.append(b); i.focus();
  }
  function restyle(){ for (const t of live.values()){ Object.assign(t.x.options, options()); fit(t); } }

  /* the keys a phone's keyboard doesn't have. Ctrl waits for the next letter. */
  function keys(t){
    const arrow = c => () => t.type((t.x.modes.applicationCursorKeysMode ? "\x1bO" : "\x1b[") + c), ctrl = el("button", {onclick: () => { t.ctrl = !t.ctrl; t.lit(); }}, "Ctrl"); t.lit = () => ctrl.classList.toggle("on", !!t.ctrl); t.lit();
    const b = (n, d) => el("button", {onclick: typeof d === "function" ? d : () => t.type(d)}, n);
    const row = el("div", {class: "keys"}, b("Esc", "\x1b"), b("Tab", "\t"), ctrl, b("↑", arrow("A")), b("↓", arrow("B")), b("←", arrow("D")), b("→", arrow("C")), b("/", "/"), b("-", "-"), b("|", "|"), b("~", "~"), b("Paste", () => paste(t)));
    row.addEventListener("pointerdown", e => e.preventDefault()); return row; // the keyboard stays open
  }

  /* the panel: tabs along the top, one terminal showing */
  class Panel {
    constructor(conn){ this.conn = conn; this.tabs = el("div", {class: "ttabs", role: "tablist"}); this.stage = el("div", {class: "tstage"}); this.head = el("div", {class: "ph"}); this.el = el("section", {class: "panel term", "aria-label": "Terminal"}, this.head, this.stage); this.at = ""; this.opening = false;
      this.el.addEventListener("keydown", e => { if (!e.ctrlKey) return; const k = e.key.toLowerCase(); if (k === "tab"){ e.preventDefault(); this.step(e.shiftKey ? -1 : 1); } else if (e.shiftKey && k === "t"){ e.preventDefault(); this.open(); } else if (e.shiftKey && k === "w"){ e.preventDefault(); this.close(this.at); } }); }
    list(){ return App.state.terms.filter(t => t.conn === this.conn.id); }
    draw(){
      const l = this.list(); if (!l.some(t => t.id === this.at)) this.at = l[l.length - 1]?.id || "";
      if (!l.length && !this.first && !this.conn.dead){ this.first = true; this.open(); }
      this.tabs.replaceChildren(...l.map(t => el("div", {class: "ttab" + (t.id === this.at ? " on" : "") + (t.ended ? " ended" : "")}, el("button", {role: "tab", "aria-selected": String(t.id === this.at), onclick: () => { this.at = t.id; this.draw(); this.focus(); }}, el("i"), t.title), btn("x", "Close " + t.title, () => this.close(t.id), "tiny"))), btn("plus", "Another terminal (Ctrl+Shift+T)", () => this.open(), "small"), this.conn.pc || PHONE ? "" : btn("pc", "PowerShell on this PC", () => this.open(true), "small"));
      const t = this.at && get(this.at);
      this.head.replaceChildren(this.tabs, el("div", {class: "tools"}, t ? btn("find", "Find (Ctrl+Shift+F)", () => findBar(t)) : "", t ? btn("more", "More", e => { const r = e.currentTarget.getBoundingClientRect(); more(t, r.left, r.bottom + 4); }) : "", App.popButton("term", this.conn)));
      if (t){ if (this.stage.firstChild !== t.box){ this.stage.replaceChildren(t.box, PHONE ? keys(t) : ""); requestAnimationFrame(() => fit(t)); } }
      else this.stage.replaceChildren(el("div", {class: "empty"}, this.conn.dead ? "" : el("button", {class: "btn main", onclick: () => this.open()}, icon("term"), "Open a terminal")));
    }
    async open(pc = !!this.conn.pc){ if (this.opening) return; this.opening = true; try { const r = await api("term/open", {conn: this.conn.id, pc, cols: 100, rows: 30}); this.at = r.id; await App.refresh(); this.focus(); } catch (e){ oops(e); } this.opening = false; }
    async close(id){ const t = this.list().find(t => t.id === id); if (!t) return; if (!t.ended && !await ask("Close " + t.title + "?", "Anything still running in it stops.", "Close it")) return; drop(id); await api("term/close", {id}).catch(oops); App.refresh(); }
    step(n){ const l = this.list(); if (!l.length) return; this.at = l[(l.findIndex(t => t.id === this.at) + n + l.length) % l.length].id; this.draw(); this.focus(); }
    focus(){ setTimeout(() => this.at && live.get(this.at)?.x.focus(), 30); }
    leave(){ for (const t of this.list()) drop(t.id); this.stage.replaceChildren(); }
  }
  return {Panel, restyle, drop, live, prune(ids){ for (const id of [...live.keys()]) if (!ids.has(id)) drop(id); }};
})();
