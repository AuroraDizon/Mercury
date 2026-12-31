"use strict";
/* The file manager: this PC on one side, the server on the other. */
class Pane {
  constructor(fs, conn, mate, slot = ""){
    this.slot = slot;
    this.fs = fs; this.conn = conn; this.side = fs === "pc" ? "pc" : "srv"; this.path = ""; this.up = ""; this.all = []; this.shown = []; this.sel = new Set(); this.cur = ""; this.anchor = ""; this.sort = "name"; this.desc = false; this.back = []; this.fwd = []; this.filter = ""; this.mate = mate; this.n = 0;
    this.rows = el("div", {class: "rows", tabindex: "0", role: "listbox", "aria-multiselectable": "true", "aria-label": this.side === "pc" ? "Files on " + here_ : "Files on " + conn.name});
    this.crumbs = el("div", {class: "crumbs"}); this.foot = el("div", {class: "pfoot"}); this.cols = el("div", {class: "frow heads"});
    this.found = null; this.scope = el("div", {class: "scope", hidden: true});
    this.search = el("input", {class: "field filter", type: "search", placeholder: "Search", title: "Looks in this folder and every folder inside it. *.mkv finds an ending.", "aria-label": "Search this folder and the folders in it", spellcheck: "false", oninput: () => this.look(), onkeydown: e => { if (e.key === "Escape"){ e.preventDefault(); this.noSearch(); this.draw(); this.rows.focus(); } if (e.key === "ArrowDown" || e.key === "Enter"){ e.preventDefault(); this.rows.focus(); if (this.shown[0]) this.pick(this.shown[0].name); } }});
    const nav = this.nav = el("div", {class: "pnav"},
      el("span", {class: "who", title: this.side === "pc" ? HERE : conn.user + "@" + conn.host}, icon(this.side === "pc" ? "pc" : "server"), el("b", {}, this.side === "pc" ? HERE : conn.name)),
      this.bBack = btn("left", "Back (Alt+Left)", () => this.hist(-1), "small"), this.bUp = btn("up", "Folder above (Backspace)", () => this.goUp(), "small"), btn("home", "Home folder", () => this.go(""), "small"), btn("again", "Refresh (Ctrl+R)", () => this.again(), "small"),
      this.bStar = btn("star", "Favorite folders", e => this.marks(e), "small"), this.search);
    this.el = el("section", {class: "pane " + this.side}, nav, this.crumbs, this.scope, this.cols, this.rows, this.foot);
    this.el.addEventListener("keydown", e => this.key(e));
    this.el.addEventListener("focusin", () => { Files.active = this; this.el.parentElement?.querySelectorAll(".pane").forEach(p => p.classList.toggle("act", p === this.el)); });
    this.rows.addEventListener("contextmenu", e => { e.preventDefault(); const r = e.target.closest(".frow"); if (r && !this.sel.has(r.dataset.n)) PHONE ? this.sel.add(this.cur = r.dataset.n) && this.paint() : this.pick(r.dataset.n); if (PHONE) return; if (!r){ this.sel.clear(); this.paint(); } this.menu(e.clientX, e.clientY); });
    this.rows.addEventListener("click", e => { const r = e.target.closest(".frow"); if (!r){ if (!e.ctrlKey && !e.shiftKey){ this.sel.clear(); this.paint(); } return; } if (PHONE) return this.sel.size ? this.pick(r.dataset.n, {ctrlKey: true}) : this.open(r.dataset.n); this.pick(r.dataset.n, e); });
    this.rows.addEventListener("dblclick", e => { if (PHONE) return; const r = e.target.closest(".frow"); if (r) this.open(r.dataset.n); });
    this.dnd();
  }
  join(n, dir = this.path){ if (this.side === "srv") return (dir === "/" ? "" : dir) + "/" + n; if (dir === "This PC") return n; const s = dir.includes("\\") ? "\\" : "/"; return dir.endsWith(s) ? dir + n : dir + s + n; }
  async go(p, {keep = false, focus = "", quiet = false} = {}){
    const n = ++this.n; this.el.classList.add("busy");
    try {
      const l = await api("fs/list", {fs: this.fs, path: p});
      if (n !== this.n) return;
      if (l.path !== this.path){ if (!keep && this.path){ this.back.push(this.path); this.fwd = []; } if (this.filter) this.noSearch(); this.sel.clear(); this.cur = focus; this.rows.scrollTop = 0; }
      this.path = l.path; this.up = l.up; this.all = l.entries; if (!this.found){ const names = new Set(l.entries.map(e => e.name)); for (const s of this.sel) if (!names.has(s)) this.sel.delete(s); }
      localStorage.setItem("at:" + (this.side === "pc" ? "pc" + this.slot : this.conn.server), this.path);
      this.draw(); if (focus) this.pick(focus, null, true);
      return true;
    } catch (e){ if (n === this.n && !quiet) oops(e); return false; } finally { if (n === this.n) this.el.classList.remove("busy"); }
  }
  async start(dir){ if (dir && await this.go(dir, {quiet: true})) return; await this.go(""); }
  load(){ return this.go(this.path, {keep: true}); }
  again(){ this.load(); if (this.found) this.look(true); }
  get top(){ return this.path === "This PC" && !this.found; } // the list of drives, where nothing can be copied or renamed

  /* searching: what's here shows at once, what's in the folders inside follows as it's found */
  look(now){
    this.filter = this.search.value.trim().toLowerCase(); this.sel.clear(); clearTimeout(this.soon); this.rows.scrollTop = 0;
    if (!this.filter){ this.noSearch(); return this.draw(); }
    this.found = {id: "f" + Date.now() + Math.random().toString(36).slice(2), hits: new Map(), state: "looking", dirs: 0}; this.draw();
    this.soon = setTimeout(() => api("find/start", {id: this.found.id, fs: this.fs, path: this.path, text: this.filter, hidden: set.hidden}).catch(oops), now ? 0 : 280);
  }
  noSearch(){ clearTimeout(this.soon); if (this.found?.state === "looking") api("find/stop", {id: this.found.id}).catch(() => {}); this.found = null; this.search.value = this.filter = ""; this.sel.clear(); }
  got(d){ const f = this.found; if (!f || f.id !== d.id) return; Object.assign(f, {state: d.state, dirs: d.dirs, full: d.full, unread: d.unread}); for (const h of d.hits){ const n = this.rel(h.path); f.hits.set(n, {...h, name: n, base: h.name, at: this.rel(h.in)}); } if (d.hits.length || d.state !== "looking") this.draw(); else this.scopeLine(); }
  rel(p){ if (this.path === "This PC" || p === this.path) return p === this.path ? "" : p; const s = this.path.includes("\\") ? "\\" : "/", d = this.path.endsWith(s) ? this.path : this.path + s; return p.startsWith(d) ? p.slice(d.length) : p; }
  gone(names){ if (this.found) for (const n of names) this.found.hits.delete(n); }
  dirOf(n){ const p = this.join(n), i = Math.max(p.lastIndexOf("/"), this.side === "pc" ? p.lastIndexOf("\\") : -1), d = p.slice(0, i); return /^\w:$/.test(d) ? d + "\\" : d || "/"; }
  scopeLine(){
    const f = this.found; this.scope.hidden = !f; if (!f) return; const whole = this.side === "pc" ? "This PC" : "/", all = this.path === whole;
    this.scope.replaceChildren(f.state === "looking" ? el("i", {class: "spin"}) : "", el("span", {}, plural(this.shown.length, "result") + (all ? this.side === "pc" ? " on " + here_ : " on the server" : " in this folder and the folders in it") + (f.state === "looking" ? ", looking… " + plural(f.dirs, "folder") : "") + (f.full ? ". That's a lot; type more to narrow it down." : "")),
      f.state === "looking" ? el("button", {class: "btn small", onclick: () => api("find/stop", {id: f.id}).catch(oops)}, "Stop") : "",
      all ? "" : el("button", {class: "btn small", onclick: async () => { const t = this.search.value; if (await this.go(whole)){ this.search.value = t; this.look(true); this.search.focus(); } }}, this.side === "pc" ? PHONE ? "Search the whole phone" : "Search the whole PC" : "Search the whole server"));
  }
  goUp(){ if (this.up) this.go(this.up, {focus: this.side === "srv" ? this.path.split("/").pop() : this.path.replace(/[\\/]+$/, "").split(/[\\/]/).pop() || this.path}); }
  hist(d){ const from = d < 0 ? this.back : this.fwd, to = d < 0 ? this.fwd : this.back; const p = from.pop(); if (p == null) return; to.push(this.path); this.go(p, {keep: true}); }
  entry(n){ return this.all.find(e => e.name === n) || this.found?.hits.get(n); }
  chosen(){ return this.shown.filter(e => this.sel.has(e.name)); }
  selectAll(){ const all = this.shown.length && this.sel.size >= this.shown.length; this.sel = new Set(all ? [] : this.shown.map(e => e.name)); this.paint(); }

  draw(){
    const k = this.sort, cmp = new Intl.Collator(undefined, {numeric: true, sensitivity: "base"});
    const was = this.shown.findIndex(e => e.name === this.cur), words = this.filter.split(/\s+/).filter(Boolean), pat = /[*?]/.test(this.filter) && new RegExp("^" + this.filter.replace(/[.+^${}()|[\]\\]/g, "\\$&").replace(/\*/g, ".*").replace(/\?/g, ".") + "$");
    const fits = n => { n = n.toLowerCase(); return pat ? pat.test(n) : words.every(w => n.includes(w)); };
    this.shown = this.all.filter(e => (set.hidden || !e.hidden) && (!this.filter || fits(e.name)));
    if (this.found){ const have = new Set(this.shown.map(e => e.name)); for (const [n, h] of this.found.hits) if (!have.has(n)) this.shown.push(h); }
    this.shown.sort((a, b) => (b.dir - a.dir) || ((k === "size" ? a.size - b.size : k === "time" ? a.time - b.time : k === "mode" ? cmp.compare(a.owner + a.mode, b.owner + b.mode) : 0) || cmp.compare(a.base || a.name, b.base || b.name)) * (this.desc ? -1 : 1));
    if (this.cur && was >= 0 && this.shown.length && !this.entry(this.cur)) this.cur = this.shown[Math.min(was, this.shown.length - 1)].name; // it was moved away: carry on from its neighbor
    this.scopeLine();
    this.bBack.disabled = !this.back.length; this.bUp.disabled = !this.up; this.bStar.classList.toggle("lit", this.markList().includes(this.path));
    const crumb = (n, p) => { const b = el("button", {onclick: () => this.go(p), title: p}, n); this.dropTo(b, () => p); return b; };
    const parts = []; let acc = "";
    if (this.side === "srv"){ parts.push(crumb("/", "/")); for (const s of this.path.split("/").filter(Boolean)){ acc += "/" + s; parts.push(el("i", {}, "›"), crumb(s, acc)); } }
    else if (this.path === "This PC") parts.push(crumb(PHONE ? "Places" : "Drives", "This PC"));
    else if (PHONE && this.side === "pc"){ const m = /^\/storage\/(emulated\/0|[0-9A-F-]{9})(?=\/|$)/.exec(this.path), root = m ? m[0] : ""; parts.push(crumb("Places", "This PC"), el("i", {}, "›"), crumb(m?.[1] === "emulated/0" ? "Phone" : m ? "Memory card" : "/", root || "/")); acc = root; for (const x of this.path.slice(root.length).split("/").filter(Boolean)){ acc += "/" + x; parts.push(el("i", {}, "›"), crumb(x, acc)); } }
    else { const s = this.path.includes("\\") ? "\\" : "/"; if (s === "\\") parts.push(crumb("Drives", "This PC")); else parts.push(crumb("/", "/")); for (const x of this.path.split(s).filter(Boolean)){ acc += (acc || s === "/" ? s : "") + x; if (/^\w:$/.test(acc)) parts.push(el("i", {}, "›"), crumb(x, x + "\\")); else parts.push(el("i", {}, "›"), crumb(x, acc)); } }
    this.crumbs.replaceChildren(el("div", {class: "cr"}, parts), btn("pen", "Type a path (Ctrl+L)", () => this.typePath(), "tiny")); this.crumbs.firstChild.scrollLeft = 1e6;
    const h = (k, n) => el("button", {class: "c-" + k + (this.sort === k ? " by" + (this.desc ? " desc" : "") : ""), onclick: () => { if (this.sort === k) this.desc = !this.desc; else { this.sort = k; this.desc = k === "time" || k === "size"; } this.draw(); }}, n);
    this.cols.replaceChildren(h("name", "Name"), h("size", "Size"), h("time", "Changed"), this.side === "srv" ? h("mode", "Access") : "");
    // rows that didn't change stay where they are, and so does the place in the list
    const at = this.rows.scrollTop, old = this.drawn || new Map(), rows = []; this.drawn = new Map();
    for (const e of this.shown){
      const key = JSON.stringify(e) + when(e.time), had = old.get(e.name); if (had?.key === key){ this.drawn.set(e.name, had); rows.push(had.r); continue; }
      const r = el("div", {class: "frow" + (e.dir ? " isdir" : "") + (e.hidden ? " hid" : "") + (e.broken ? " broken" : ""), role: "option", draggable: PHONE ? null : "true", title: e.name + (e.link ? e.broken ? " (a link to something that's gone)" : " (a link)" : "")}, el("span", {class: "c-name"}, fileIcon(e), el("span", {}, e.base || e.name, e.at ? el("small", {class: "in"}, e.at) : ""), e.link ? el("em", {}, "link") : ""), el("span", {class: "c-size"}, e.dir ? "" : size(e.size)), el("span", {class: "c-time"}, when(e.time)), this.side === "srv" ? el("span", {class: "c-mode", title: e.mode + "  " + e.owner}, e.mode, " ", el("small", {}, (e.owner || "").split(":")[0])) : "");
      r.dataset.n = e.name; rows.push(r); this.drawn.set(e.name, {key, r});
    }
    if (!this.shown.length) rows.push(el("div", {class: "empty small"}, this.found?.state === "looking" ? "Looking…" : this.filter ? "Nothing matches." : this.all.length ? "Only hidden files here." : "This folder is empty."));
    const now = this.rows.children; if (now.length !== rows.length || rows.some((r, i) => now[i] !== r)) this.rows.replaceChildren(...rows);
    if (this.rows.scrollTop !== at) this.rows.scrollTop = at;
    this.paint();
  }
  paint(){
    for (const r of this.rows.children){ const n = r.dataset?.n; if (n == null) continue; const on = this.sel.has(n); r.classList.toggle("sel", on); r.setAttribute("aria-selected", on); r.classList.toggle("cur", n === this.cur); }
    const s = this.chosen(), bytes = s.reduce((a, e) => a + (e.dir ? 0 : e.size), 0);
    this.foot.replaceChildren(el("span", {}, s.length ? plural(s.length, "item") + " picked" + (bytes ? ", " + size(bytes) : "") : plural(this.shown.length, "item")));
    if (Files.of(this)?.bar) Files.of(this).buttons();
  }
  pick(n, e, scroll){
    const names = this.shown.map(e => e.name);
    if (e?.shiftKey && this.anchor){ const a = names.indexOf(this.anchor), b = names.indexOf(n); if (a >= 0){ if (!e.ctrlKey) this.sel.clear(); for (const x of names.slice(Math.min(a, b), Math.max(a, b) + 1)) this.sel.add(x); } }
    else if (e?.ctrlKey){ this.sel.has(n) ? this.sel.delete(n) : this.sel.add(n); this.anchor = n; }
    else { this.sel.clear(); this.sel.add(n); this.anchor = n; }
    this.cur = n; this.paint(); if (scroll || !e) [...this.rows.children].find(r => r.dataset?.n === n)?.scrollIntoView({block: "nearest"});
  }
  move(d, e){ const l = this.shown; if (!l.length) return; let i = l.findIndex(x => x.name === this.cur); i = i < 0 ? (d > 0 ? 0 : l.length - 1) : Math.max(0, Math.min(l.length - 1, i + d)); this.pick(l[i].name, e.shiftKey ? {shiftKey: true} : null, true); }
  key(e){
    if (e.target.matches("input,textarea")) return;
    const k = e.key, c = e.ctrlKey && !e.altKey, page = Math.max(1, Math.floor(this.rows.clientHeight / 30) - 1);
    const go = {ArrowDown: () => this.move(1, e), ArrowUp: () => this.move(-1, e), PageDown: () => this.move(page, e), PageUp: () => this.move(-page, e), Home: () => this.move(-1e9, e), End: () => this.move(1e9, e), Backspace: () => this.goUp(), Delete: () => this.del(), F2: () => this.ren(), F5: () => Files.send(this, false), F6: () => Files.send(this, true), F7: () => this.mkdir(), F8: () => this.del(), F4: () => this.edit(),
      Tab: () => { const m = this.mate(); if (m && m.el.isConnected){ m.rows.focus(); if (!m.cur && m.shown[0]) m.pick(m.shown[0].name); } }, Escape: () => { this.sel.clear(); this.paint(); }};
    if (e.altKey && k === "ArrowLeft") this.hist(-1); else if (e.altKey && k === "ArrowRight") this.hist(1); else if (e.altKey && k === "ArrowUp") this.goUp();
    else if (k === "Enter" && e.target === this.rows){ if (this.cur) this.open(this.cur); }
    else if (c && k.toLowerCase() === "a")this.sel = new Set(this.shown.map(x => x.name)), this.paint();
    else if (c && k.toLowerCase() === "r") this.again(); else if (c && k.toLowerCase() === "l") this.typePath(); else if (c && k.toLowerCase() === "f") this.search.focus();
    else if (k === "Tab" && (e.shiftKey || e.target !== this.rows || !this.mate()?.el.isConnected)) return;
    else if (go[k] && !c && !e.altKey) go[k]();
    else if (k.length === 1 && !c && !e.altKey && e.target === this.rows){ this.search.focus(); return; } // typing filters
    else return;
    e.preventDefault(); e.stopPropagation();
  }
  async open(n){ const e = this.entry(n); if (!e) return; if (e.dir) return this.go(this.join(n)); if (e.broken) return toast("That link points to something that's gone.", true); await Editor.open(this, e); }
  edit(){ const e = this.entry(this.cur); if (e && !e.dir) Editor.open(this, e); }
  async openPC(n){ try { const r = await api("fs/open", {fs: this.fs, path: this.join(n)}); if (r.watching) toast("Opened a copy. When you save it, Mercury sends it back to the server."); } catch (e){ oops(e); } }
  async typePath(){ const p = await askText("Go to a folder", "Path", this.path, "Go"); if (p) this.go(p.trim()); }
  async mkdir(){ const n = await askText("New folder", "Name", "", "Make it"); if (n) this.act(api("fs/mkdir", {fs: this.fs, path: this.join(this.ok(n))}), n.trim()); }
  async mkfile(){ const n = await askText("New file", "Name", "", "Make it"); if (n) this.act(api("fs/newfile", {fs: this.fs, path: this.join(this.ok(n))}), n.trim()); }
  ok(n){ n = n.trim(); if (/[/\0]/.test(n) || n === "." || n === ".." || (this.side === "pc" && /[<>:"\\|?*]/.test(n))) throw toast("That name has a character that can't be used.", true) || new Error("name"); return n; }
  async act(p, focus){ try { await p; await this.load(); if (focus && this.entry(focus)) this.pick(focus, null, true); } catch (e){ oops(e); this.load(); } }
  async ren(){ const e = this.entry(this.cur); if (!e || this.top) return; const old = e.base || e.name, n = await askText("Rename", "New name", old, "Rename", !e.dir); if (!n || n.trim() === old) return; const to = this.join(this.ok(n), this.dirOf(e.name)), name = this.rel(to), hit = this.found?.hits.get(e.name); await this.act(api("fs/rename", {fs: this.fs, from: this.join(e.name), to}).then(() => { if (hit){ this.gone([e.name]); this.found.hits.set(name, {...hit, name, base: n.trim()}); } }), name); }
  async del(){
    const s = this.chosen(); if (!s.length || this.top) return; const what = s.length === 1 ? "“" + s[0].name + "”" : plural(s.length, "item"), pc = this.side === "pc" && !PHONE;
    if (!await ask(pc ? "Move to the Recycle Bin?" : "Delete for good?", pc ? what + " goes to the Recycle Bin." : what + (s.some(e => e.dir && !e.link) ? " and everything inside" : "") + " will be deleted from " + (this.side === "pc" ? here_ : this.conn.name) + ". There's no Recycle Bin there, so this can't be undone.", pc ? "Recycle" : "Delete", {danger: !pc})) return;
    try { const r = await api("fs/delete", {fs: this.fs, paths: s.map(e => this.join(e.name))}); if (r.errors.length) toast(r.errors.slice(0, 3).join("\n") + (r.errors.length > 3 ? "\nand " + (r.errors.length - 3) + " more" : ""), true); else { this.gone(s.map(e => e.name)); toast(pc ? "In the Recycle Bin." : "Deleted."); } } catch (e){ oops(e); }
    this.load();
  }
  async chmod(){
    const s = this.chosen(); if (!s.length) return; let oct = parseInt(s[0].oct, 8), deep = false;
    const r = await dialog("Who can use " + (s.length === 1 ? s[0].name : plural(s.length, "item")), (b, close) => {
      const o = el("input", {class: "field oct", value: oct.toString(8).padStart(3, "0"), "aria-label": "As a number", oninput: () => { if (/^[0-7]{3,4}$/.test(o.value)){ oct = parseInt(o.value, 8); marks(); } }}), boxes = [];
      const marks = () => boxes.forEach(([c, bit]) => c.checked = !!(oct & bit)), g = el("div", {class: "perm"}, el("span"), ["Read", "Change", "Run / open"].map(x => el("small", {}, x)));
      [["Owner", 6], ["Group", 3], ["Everyone", 0]].forEach(([n, sh]) => { g.append(el("b", {}, n)); for (const v of [4, 2, 1]){ const c = el("input", {type: "checkbox", "aria-label": n + " " + v, onchange: () => { oct ^= v << sh; o.value = oct.toString(8).padStart(3, "0"); }}); boxes.push([c, v << sh]); g.append(c); } }); marks();
      b.append(el("p", {class: "say dimmed"}, "Belongs to " + s[0].owner), g, el("label", {class: "lab"}, "As a number", o), s.some(e => e.dir) ? el("label", {class: "chk"}, el("input", {type: "checkbox", onchange: e => deep = e.target.checked}), "Everything inside too") : "", el("div", {class: "acts"}, el("button", {class: "btn", onclick: () => close()}, "Cancel"), el("button", {class: "btn main", onclick: () => close(true)}, "Save")));
    });
    if (r) this.act(api("fs/chmod", {fs: this.fs, paths: s.map(e => this.join(e.name)), mode: oct.toString(8), recursive: deep}));
  }
  markList(){ return this.side === "pc" ? App.state.pcMarks : App.state.servers.find(s => s.s.id === this.conn.server)?.s.marks || []; }
  marks(e){ const l = this.markList(), here = l.includes(this.path), save = marks => api("marks", {id: this.side === "pc" ? "pc" : this.conn.server, marks}).then(() => App.refresh()).then(() => this.draw()).catch(oops);
    under(e, [...l.map(p => ["folder", p, () => this.go(p)]), l.length ? null : false, here ? ["x", "Take this folder off the list", () => save(l.filter(p => p !== this.path))] : ["star", "Add this folder", () => save([...l, this.path])]]); }
  menu(x, y){
    const s = this.chosen(), one = s.length === 1 ? s[0] : null, m = this.mate(), srv = this.side === "srv", top = this.top, deep = !!this.found, to = srv ? here_ : m?.side === "srv" ? m.conn.name : "the other side", files = s.filter(e => !e.dir);
    menu(x, y, [one && ["right", one.dir ? "Open" : "Open here", () => this.open(one.name), "Enter"], one && !one.dir && ["pop", PHONE ? "Open in another app" : "Open in its PC program", () => this.openPC(one.name)], one && deep && ["folder", "Show it in its folder", () => this.go(this.dirOf(one.name), {focus: one.base || one.name})], one && null,
      s.length && !top && m ? [srv ? "down" : "up", "Copy to " + to, () => Files.send(this, false), "F5"] : false, s.length && !top && m ? ["right", "Move to " + to, () => Files.send(this, true), "F6"] : false, s.length && !top && ["both", "Make a copy here", () => Files.dup(this)], s.length && !top && null,
      one && !top && ["pen", "Rename", () => this.ren(), "F2"], s.length && !top && ["trash", srv || PHONE ? "Delete" : "Recycle", () => this.del(), "Del"], s.length && srv && ["key", "Permissions…", () => this.chmod()], s.length && !top && null, one && ["both", "Copy its path", () => Clipboard.write(this.join(one.name)).then(() => toast("Copied."), oops)], s.length && null,
      ["check", "Select all", this.shown.length && (() => this.selectAll()), "Ctrl+A"], ["folder", "New folder", this.path !== "This PC" && (() => this.mkdir()), "F7"], ["plus", "New file", this.path !== "This PC" && (() => this.mkfile())], !top && !(PHONE && !srv) && ["term", srv ? "Open a terminal here" : "Open PowerShell here", () => App.termAt(this.conn.id, one?.dir ? this.join(one.name) : one && deep ? this.dirOf(one.name) : this.path, !srv)], ["again", "Refresh", () => this.again()]]);
  }
  /* dragging: between the panes, onto folders, and in from Windows itself */
  dnd(){
    this.rows.addEventListener("dragstart", e => { const r = e.target.closest(".frow"); if (!r || this.top) return e.preventDefault(); if (!this.sel.has(r.dataset.n)) this.pick(r.dataset.n); Files.drag = {pane: this, at: this.rows.scrollTop, names: this.chosen().map(x => x.name)}; e.dataTransfer.effectAllowed = "copyMove"; e.dataTransfer.setData("text/plain", Files.drag.names.join("\n")); const g = el("div", {class: "ghost glass"}, plural(Files.drag.names.length, "item")); document.body.append(g); e.dataTransfer.setDragImage(g, 12, 12); setTimeout(() => g.remove()); });
    this.rows.addEventListener("dragend", () => { Files.drag = null; document.querySelectorAll(".drop").forEach(x => x.classList.remove("drop")); });
    this.dropTo(this.rows, t => { const r = t.closest?.(".frow.isdir"); return r ? this.join(r.dataset.n) : this.path; });
  }
  dropTo(node, where){
    const clear = () => document.querySelectorAll(".drop").forEach(x => x.classList.remove("drop"));
    node.addEventListener("dragover", e => { const d = Files.drag, ext = !d && [...e.dataTransfer.types].includes("Files"), to = where(e.target); if ((!d && !ext) || to === "This PC" || (d && d.pane === this && (to === this.path || d.names.some(n => this.join(n) === to)))){ clear(); return; } e.preventDefault(); e.stopPropagation(); e.dataTransfer.dropEffect = d && (d.pane === this || e.shiftKey) ? "move" : "copy"; clear(); (e.target.closest?.(".frow.isdir") || node).classList.add("drop"); });
    node.addEventListener("dragleave", e => { if (!node.contains(e.relatedTarget)) clear(); });
    node.addEventListener("drop", e => { e.preventDefault(); e.stopPropagation(); const to = where(e.target), d = Files.drag; clear(); Files.drag = null; if (d) d.pane.rows.scrollTop = d.at; /* dragging to a folder at the top scrolled up: go back to where it was picked up */ if (to === "This PC") return; if (d) Files.copy(d.pane, d.names, this, to, d.pane === this || e.shiftKey); else Files.dropIn(this, to, e.dataTransfer); });
  }
}
const KINDS = {img: "jpg jpeg png gif webp svg bmp ico tif tiff heic avif psd", vid: "mp4 mkv avi mov webm m4v ts wmv", aud: "mp3 flac wav ogg m4a opus aac", arc: "zip tar gz tgz bz2 xz 7z rar zst deb rpm iso", code: "js ts py go rs c h cpp java php rb sh bash html css json yaml yml toml xml sql conf cfg ini service env lua ps1 bat", doc: "txt md pdf doc docx odt rtf epub xls xlsx csv log"};
const KIND = Object.fromEntries(Object.entries(KINDS).flatMap(([k, v]) => v.split(" ").map(x => [x, k])));
const SHAPES = {dir: ICONS.files, file: "M7 3.5h7l4 4v13H7zM14 3.5v4h4", img: "M4 5h16v14H4zM4 16l5-5 4 4 2-2 5 5M15.5 9h.01", vid: "M4 5h16v14H4zM10 9l5 3-5 3z", aud: "M9 18a2.5 2.5 0 1 1-2.5-2.5A2.5 2.5 0 0 1 9 18zM9 18V6l10-2v11M19 15.5a2.5 2.5 0 1 1-2.5-2.5", arc: "M5 4h14v16H5zM12 4v2M12 8v2M12 12v2M10.5 16h3", code: "M8 7l-5 5 5 5M16 7l5 5-5 5", doc: "M7 3.5h7l4 4v13H7zM14 3.5v4h4M9.5 12h6M9.5 15.5h6"};
function fileIcon(e){ const k = e.dir ? "dir" : KIND[e.name.split(".").pop().toLowerCase()] || "file"; const i = icon("files"); i.firstChild.setAttribute("d", SHAPES[k]); i.classList.add("k-" + k); return i; }

const Files = {
  active: null, drag: null, panels: new Set(), moved: new Map(),
  found(d){ for (const p of this.panels) for (const x of [p.pc, p.srv]) x.got(d); },
  of(pane){ return [...this.panels].find(p => p.pc === pane || p.srv === pane); },
  async send(pane, move){ const m = pane.mate(), names = pane.chosen().map(e => e.name); if (!m) return; if (!names.length) return toast("Pick a file or folder first."); if (m.fs === pane.fs && m.path === pane.path) return toast("Both sides show the same folder. Open the folder it should go to on the other side."); if (PHONE && m.path !== "This PC" && !await ask((move ? "Move " : "Copy ") + plural(names.length, "item") + "?", "To " + (m.side === "pc" ? "" : m.conn.name + ", ") + m.path.replace("/storage/emulated/0", "Phone"), move ? "Move" : "Copy")) return; this.copy(pane, names, m, m.path, move); },
  dup(pane){ if (pane.path === "This PC") return toast("Open its folder first."); this.start(pane, pane.chosen().map(e => pane.join(e.name)), pane, pane.path, false, "replace"); },
  async copy(from, names, to, dir, move){
    if (dir === "This PC") return toast("Open a drive or folder on " + here_ + " first.", true);
    const paths = names.map(n => from.join(n)); let clash = "none"; // "none": nothing there has the same name
    try { const c = await api("job/check", {job: {from: from.fs, paths, to: to.fs, dir}}); if (c.names.length){ clash = await this.clash(c.names, dir); if (!clash) return; } } catch (e){ return oops(e); }
    this.start(from, paths, to, dir, move, clash);
  },
  clash(names, dir){ return choose(names.length === 1 ? "“" + names[0] + "” is already there" : plural(names.length, "item") + " already there", "In " + dir + (names.length > 1 ? ": " + names.slice(0, 5).join(", ") + (names.length > 5 ? "…" : "") : "") + ". Folders are merged; this is about the files.", [["", "Cancel"], ["skip", "Keep what's there"], ["newer", "Replace older ones"], ["replace", "Replace", true]]); },
  async start(from, paths, to, dir, move, clash){ const was = from.path;
    const id = "j" + Date.now() + Math.random().toString(36).slice(2); if (move) this.moved.set(id, {pane: from, paths, was, fs: from.fs, dir, back: from.fs === to.fs && clash === "none"});
    try { await api("job/start", {job: {id, from: from.fs, paths, to: to.fs, dir, move, clash}}); from.sel.clear(); from.paint(); App.refresh(); } catch (e){ this.moved.delete(id); oops(e); } },
  /* files dropped in from Windows' own folders */
  async dropIn(pane, dir, dt){
    const items = [...dt.items].map(i => i.webkitGetAsEntry?.()).filter(Boolean), list = [];
    const walk = async (e, at) => { if (e.isFile) list.push([at + e.name, await new Promise((a, b) => e.file(a, b))]); else { const r = e.createReader(), kids = []; for (;;){ const k = await new Promise((a, b) => r.readEntries(a, b)); if (!k.length) break; kids.push(...k); } if (!kids.length) list.push([at + e.name + "/", null]); for (const k of kids) await walk(k, at + e.name + "/"); } };
    try { for (const i of items) await walk(i, ""); } catch { return toast("Windows didn't let Mercury read those files.", true); }
    if (!list.length) return;
    let clash = "skip";
    try { const have = new Set((await api("fs/list", {fs: pane.fs, path: dir})).entries.map(e => e.name)), both = [...new Set(list.map(l => l[0].split("/")[0]))].filter(n => have.has(n)); if (both.length){ clash = await this.clash(both, dir); if (!clash) return; } } catch (e){ return oops(e); }
    const j = {id: "drop" + Date.now(), title: list.length === 1 ? list[0][0] : items.length === 1 ? items[0].name : plural(list.length, "file"), up: pane.side === "srv", state: "copying", file: "", total: list.reduce((a, l) => a + (l[1]?.size || 0), 0), done: 0, files: list.length, filesOK: 0, skipped: 0, errors: [], speed: 0, to: pane.fs, dir, local: true};
    App.drops.set(j.id, j); let base = 0, t0 = Date.now(), stop = false, xhr; j.cancel = () => { stop = true; xhr?.abort(); }; const tick = () => App.jobs();
    for (const [rel, f] of list){
      if (stop) break; j.file = rel;
      await new Promise(done => { xhr = new XMLHttpRequest(); const q = new URLSearchParams({fs: pane.fs, dir, rel: encodeURIComponent(rel), clash, time: f?.lastModified || 0, folder: f ? "" : "1"}); xhr.open("POST", "/api/upload?" + q);
        xhr.upload.onprogress = e => { j.done = base + e.loaded; j.speed = j.done / Math.max(.5, (Date.now() - t0) / 1000); tick(); };
        xhr.onload = () => { let r = {}; try { r = JSON.parse(xhr.responseText); } catch {} if (xhr.status !== 200) j.errors.push(rel + ": " + (r.error || xhr.status)); else if (r.skipped) j.skipped++; else j.filesOK++; done(); }; xhr.onerror = () => { j.errors.push(rel + ": couldn't be sent."); done(); }; xhr.onabort = done; xhr.send(f || ""); });
      base += f?.size || 0; j.done = base; tick();
    }
    j.state = stop ? "stopped" : j.errors.length ? "failed" : "done"; tick(); App.finished(j);
  },
};

/* the panel holding both panes */
class FilesPanel {
  constructor(conn){
    this.conn = conn; Files.panels.add(this);
    this.srv = new Pane(conn.id, conn, () => set.pcPane ? this.pc : null); this.pc = new Pane("pc", conn, () => this.srv);
    this.head = el("div", {class: "ph"}); this.body = el("div", {class: "panes"}); this.bar = el("div", {class: "fbar"}); this.el = el("section", {class: "panel files", "aria-label": "Files"}, this.head, this.body, this.bar);
    const s = App.state.servers.find(s => s.s.id === conn.server)?.s || {};
    if (!conn.noFiles) this.srv.start(s.dir || localStorage.getItem("at:" + conn.server)); this.pc.start(s.pcDir || localStorage.getItem("at:pc"));
    new ResizeObserver(() => this.shape()).observe(this.body);
  }
  tall(){ return this.body.clientWidth < 720 && this.body.clientHeight > this.body.clientWidth * .8; }
  shape(){ const t = this.tall(); this.body.classList.toggle("tall", t); this.body.style.setProperty("--cutp", t ? set.cutStack : set.cutPane); this.dv?.classList.toggle("v", !t); this.dv?.classList.toggle("h", t); for (const p of [this.pc, this.srv]) p.el.classList.toggle("narrow", p.el.clientWidth < 470); }
  draw(){
    this.head.replaceChildren(el("div", {class: "ttl"}, icon("files"), "Files"), el("div", {class: "tools"}, btn("pc", set.pcPane ? "Hide this PC's side" : "Show this PC beside it", () => { change("pcPane", !set.pcPane); this.draw(); }, set.pcPane ? "lit" : ""), btn("eye", set.hidden ? "Hide hidden files" : "Show hidden files", () => { change("hidden", !set.hidden); this.draw(); }, set.hidden ? "lit" : ""), PHONE ? "" : App.popButton("files", this.conn)), PHONE && set.pcPane && !this.conn.noFiles ? this.which() : "");
    if (this.conn.noFiles) return this.body.replaceChildren(el("div", {class: "empty"}, this.conn.noFiles));
    const want = set.pcPane;
    if (this.want !== want){ this.want = want; this.dv = divider(() => !this.tall(), v => { set[this.tall() ? "cutStack" : "cutPane"] = v; this.shape(); }, saveLook); this.body.replaceChildren(...(want ? [this.pc.el, this.dv, this.srv.el] : [this.srv.el])); }
    this.body.classList.toggle("one", !want); this.shape();
    if (this.hid !== set.hidden){ this.hid = set.hidden; this.pc.draw(); this.srv.draw(); }
    this.buttons();
  }
  /* a phone shows one side at a time */
  which(){
    const now = [this.pc, this.srv].includes(Files.active) ? Files.active : this.srv, name = p => p === this.pc ? HERE : this.conn.name;
    const show = p => { Files.active = p; for (const x of [this.pc, this.srv]) x.el.classList.toggle("act", x === p); seg.querySelectorAll("button").forEach((b, i) => b.setAttribute("aria-pressed", String([this.pc, this.srv][i] === p))); this.buttons(); };
    const seg = el("div", {class: "seg which"}, [this.pc, this.srv].map(p => el("button", {onclick: () => show(p)}, name(p)))); show(now); return seg;
  }
  buttons(){
    const p = [this.pc, this.srv].includes(Files.active) ? Files.active : this.srv, n = p.chosen().length, up = p === this.pc, pcs = p.side === "pc", whole = n > 0 && n >= p.shown.length, b = (ico, name, key, fn, on) => el("button", {class: "btn fb", disabled: !on, onclick: () => { fn(); }, title: key}, icon(ico), el("span", {}, name), el("kbd", {}, key));
    this.bar.replaceChildren(b("check", whole ? "Select none" : "Select all", whole ? "Esc" : "Ctrl+A", () => p.selectAll(), p.shown.length), ...(set.pcPane ? [b(up ? "right" : "left", "Copy to " + (up ? this.conn.name : PHONE ? "phone" : "PC"), "F5", () => Files.send(p, false), n), b(up ? "right" : "left", "Move", "F6", () => Files.send(p, true), n)] : []), b("folder", "New folder", "F7", () => p.mkdir(), p.path !== "This PC"), b("pen", "Rename", "F2", () => p.ren(), n === 1), b("trash", pcs && !PHONE ? "Recycle" : "Delete", "Del", () => p.del(), n), PHONE ? b("more", "More", "", () => { const r = this.bar.getBoundingClientRect(); p.cur = p.chosen()[0]?.name || p.cur; p.menu(r.left + 20, r.top - 260); }, true) : "");
  }
  changed(fs, dir){ for (const p of [this.pc, this.srv]) if (p.fs === fs && (p.path === dir || p.path.startsWith(dir))) p.load(); }
  leave(){ Files.panels.delete(this); }
}

/* a small editor for text files */
const Editor = {
  async open(pane, e){
    let f; const path = pane.join(e.name);
    try { f = await api("fs/read", {fs: pane.fs, path}); } catch (x){ return oops(x); }
    if (f.not){ if (await ask(e.name, f.not === "big" ? "That's a big file, so it's better opened in " + (PHONE ? "another app" : "a PC program") + "." : "This isn't a text file.", PHONE ? "Open in another app" : "Open in its PC program")) pane.openPC(e.name); return; }
    let was = f.text.replace(/\r\n/g, "\n"), mtime = f.mtime;
    const mixed = !f.crlf && f.text.includes("\r");
    const ta = el("textarea", {class: "code", spellcheck: "false", wrap: "off", autofocus: true, "aria-label": e.name}); ta.value = was; was = ta.value;
    const st = el("span", {class: "dimmed"}, path), sv = el("button", {class: "btn main"}, "Save"), dirty = () => ta.value !== was;
    const save = async force => { sv.disabled = true; const text = ta.value; try { const r = await api("fs/write", {fs: pane.fs, path, text: f.crlf ? text.replace(/\n/g, "\r\n") : text, mtime, force: !!force}); if (r.changed){ sv.disabled = false; if (await ask("It changed meanwhile", "Something else changed this file since you opened it. Saving now replaces that version with yours.", "Save mine", {danger: true})) return save(true); return; } was = text; mtime = r.mtime; toast("Saved."); pane.load(); } catch (x){ oops(x); } mark(); };
    const mark = () => { sv.disabled = !dirty(); st.textContent = path + (dirty() ? "  •  not saved yet" : ""); };
    const d = el("dialog", {class: "dlg glass editor", "aria-label": "Editing " + e.name});
    const shut = async () => { if (dirty() && !await ask("Close without saving?", "Your changes to " + e.name + " would be lost.", "Close anyway", {no: "Keep editing", danger: true})) return; d.close(); d.remove(); pane.rows.focus(); };
    d.append(el("div", {class: "dlg-h"}, el("h2", {}, e.name), btn("x", "Close", shut)), mixed ? el("p", {class: "say dimmed"}, "This file mixes Windows and Linux line endings. Saving makes them all Linux ones.") : "", ta, el("div", {class: "acts"}, st, el("button", {class: "btn", onclick: () => pane.openPC(e.name)}, PHONE ? "Another app" : "Open in its PC program"), sv));
    sv.onclick = () => save(); ta.oninput = mark; mark();
    ta.onkeydown = k => { if (k.key === "Tab" && !k.ctrlKey && !k.shiftKey){ k.preventDefault(); document.execCommand("insertText", false, "\t"); } };
    d.onkeydown = k => { k.stopPropagation(); if (k.ctrlKey && k.key.toLowerCase() === "s"){ k.preventDefault(); if (dirty()) save(); } }; d.oncancel = k => { k.preventDefault(); shut(); };
    document.body.append(d); d.showModal(); ta.setSelectionRange(0, 0); ta.focus();
  },
};
