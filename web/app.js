"use strict";
/* The window: servers, signing in, the two panels, popping them out, and copies in progress. */
const App = (() => {
  const POP = new URLSearchParams(location.search).get("pop") || ""; // "term:<conn>" or "files:<conn>" in a popped-out window
  const root = $("#app"), panels = new Map(), drops = new Map(), told = new Set(), box = el("div", {id: "tray"});
  let state = null, at = POP.split(":")[1] || "", ws, tray = false, lastShape = "", retry = 0;
  const conn = () => state?.conns.find(c => c.id === at);
  const isPop = (role, id) => !!state.popped[role + ":" + id];

  /* ---- news from Mercury */
  function listen(){
    ws = new WebSocket(`ws://${location.host}/ws/window?role=${encodeURIComponent(POP || "main")}`);
    ws.onopen = () => { retry = 0; };
    ws.onmessage = e => {
      const m = JSON.parse(e.data);
      if (m.type === "state") got(m.data); else if (m.type === "settings") gotLook(m.data);
      else if (m.type === "job"){ const i = state.jobs.findIndex(j => j.id === m.data.id); if (i < 0) state.jobs.push(m.data); else state.jobs[i] = m.data; jobs(); }
      else if (m.type === "find") Files.found(m.data); else if (m.type === "toast") toast(m.data.text, m.data.bad); else if (m.type === "refresh") refreshDir(m.data.fs, m.data.dir);
      else if (m.type === "bye"){ retry = 99; root.replaceChildren(el("div", {class: "middle"}, el("div", {class: "card glass"}, el("h2", {}, "Updating to " + m.data), el("p", {class: "say"}, "Mercury opens again in a moment. You can close this window.")))); window.close(); }
      else if (m.type === "close" && m.data === POP) window.close();
    };
    ws.onclose = () => { if (retry++ < 5) setTimeout(listen, 700 * retry); else if (retry < 90) root.replaceChildren(el("div", {class: "middle"}, el("div", {class: "card glass"}, el("h2", {}, "Mercury has stopped"), el("p", {class: "say"}, "Close this window and open Mercury from its icon again.")))); };
  }
  async function refresh(){ const r = await fetch("/api/state"); if (r.status === 401){ root.replaceChildren(el("div", {class: "middle"}, el("div", {class: "card glass"}, el("h2", {}, "Open Mercury from its icon"), el("p", {class: "say"}, "This page only works in Mercury's own window.")))); throw new Error("Not signed in."); } got(await r.json()); }
  function got(s){
    if (state && s.n < state.n) return; // older news that took the long way round
    for (const [i, j] of s.jobs.entries()){ const o = state?.jobs.find(o => o.id === j.id); if (o && !busyJob(o)) s.jobs[i] = o; } // finished stays finished
    state = s; App.state = s; gotLook(s.settings);
    if (!POP && at !== "home" && !conn()) at = s.conns[s.conns.length - 1]?.id || "home";
    if (POP && !conn()) return window.close();
    for (const [k, p] of panels) if (!s.conns.some(c => c.id === k.split(":")[1])){ p.leave(); panels.delete(k); }
    Terms.prune(new Set(s.terms.map(t => t.id)));
    draw();
  }
  function panel(role, c){ const k = role + ":" + c.id; if (!panels.has(k)) panels.set(k, role === "term" ? new Terms.Panel(c) : new FilesPanel(c)); const p = panels.get(k); p.conn = c; return p; }
  function put(role, c){ const p = panels.get(role + ":" + c.id); if (p){ p.leave(); panels.delete(role + ":" + c.id); } } // it's in another window now

  /* ---- drawing */
  const wide = () => !PHONE && (set.flow === "side" || (set.flow === "auto" && root.clientWidth > 1500));
  function draw(){
    if (!state) return;
    const c = conn();
    if (!root.firstChild || !root.querySelector(".stage")) root.replaceChildren(el("header", {class: "bar glass"}), el("main", {class: "stage"}));
    bar(c); jobs();
    const stage = $(".stage", root);
    if (!c){ lastShape = "home"; stage.className = "stage"; stage.replaceChildren(home()); document.title = "Mercury"; return; }
    const show = POP ? [POP.split(":")[0]] : (c.pc ? ["term"] : ["term", "files"]).filter(r => { if (isPop(r, c.id)){ put(r, c); return false; } return true; }).filter((r, _, a) => set.view === "both" || a.length < 2 || r === set.view);
    document.title = (POP ? (show[0] === "term" ? "Terminal" : "Files") + " · " : "") + c.name + " · Mercury";
    const shape = [c.id, show, wide()].join(), side = wide();
    const ps = show.map(r => panel(r, c));
    if (shape !== lastShape){
      lastShape = shape; stage.className = "stage " + (side ? "side" : "stack"); stage.style.setProperty("--cut", set.cut);
      const dv = ps.length > 1 && divider(() => wide(), v => { set.cut = v; stage.style.setProperty("--cut", v); }, saveLook);
      // stacked: files above, terminal below; side by side: terminal left
      const l = side ? ps : [...ps].reverse();
      stage.replaceChildren(...(ps.length > 1 ? [l[0].el, dv, l[1].el] : ps.length ? [ps[0].el] : [el("div", {class: "middle"}, el("div", {class: "card glass"}, el("h2", {}, c.pc ? "PowerShell is in its own window" : "Both halves are in their own windows"), el("p", {class: "say"}, c.pc ? "Close it, or bring it back here." : "Close one of them, or bring them back here."), el("div", {class: "acts"}, (c.pc ? ["term"] : ["term", "files"]).map(r => el("button", {class: "btn main", onclick: () => api("pop/home", {role: r + ":" + c.id})}, "Bring back " + (r === "term" ? "the terminal" : "the files"))))))]));
    }
    stage.querySelector(".lost")?.remove();
    if (c.dead) stage.append(el("div", {class: "lost glass"}, el("b", {}, c.dead), el("button", {class: "btn main", onclick: () => again(c)}, "Connect again"), POP ? "" : el("button", {class: "btn", onclick: () => api("disconnect", {id: c.id})}, "Close")));
    ps.forEach(p => p.draw());
  }
  const dot = c => el("i", {class: "cdot", style: c.color ? "--c:" + c.color : ""});
  function bar(c){
    const b = $(".bar", root), seg = (v, ico, name) => el("button", {"aria-pressed": String(set.view === v), title: name, onclick: () => { change("view", v); draw(); }}, icon(ico), el("span", {}, name));
    const out = c ? ["term", "files"].filter(r => isPop(r, c.id)) : [];
    b.replaceChildren(el("button", {class: "brand", title: POP ? "" : "Your servers", onclick: () => { if (!POP){ at = "home"; draw(); } }}, el("img", {src: "/icon-64.png", alt: ""}), el("span", {}, "Mercury")),
      ...(POP ? [el("div", {class: "ctab on"}, el("span", {class: "cn"}, dot(c || {}), c?.name || ""))] : [el("nav", {class: "ctabs"}, state.conns.map(x => el("div", {class: "ctab" + (x.id === at ? " on" : "") + (x.dead ? " dead" : "")}, el("button", {class: "cn", title: x.pc ? "PowerShell on this PC" : x.user + "@" + x.addr, onclick: () => { at = x.id; draw(); }}, dot(x), x.name), btn("x", x.pc ? "Close" : "Disconnect from " + x.name, () => leave(x), "tiny"))), btn("plus", "Another server", () => { at = "home"; draw(); }, "small"))]),
      el("div", {class: "right"}, box, POP ? "" : updateButton(), ...out.map(r => POP ? "" : el("button", {class: "btn back", title: "Bring it back into this window", onclick: () => api("pop/home", {role: r + ":" + c.id})}, icon("dock"), r === "term" ? "Terminal" : "Files")),
        c && !c.pc && !POP && !out.length ? el("div", {class: "seg", role: "group", "aria-label": "What to show"}, seg("term", "term", "Terminal"), seg("both", wide() ? "both" : "rows", "Both"), seg("files", "files", "Files")) : "",
        c && !c.pc && !POP && !out.length && set.view === "both" ? btn(wide() ? "rows" : "both", wide() ? "One above the other" : "Side by side", () => { change("flow", wide() ? "stack" : "side"); draw(); }) : "",
        btn("star", set.stars ? "Turn the stars off" : "Turn the stars on", () => { change("stars", !set.stars); draw(); Look.draw(); }, set.stars ? "lit" : ""), btn("bug", "Report a bug", bug), btn("gear", "Make it yours", Look.toggle)));
  }
  function updateButton(){
    const u = state.update; if (!u) return el("button", {class: "btn upd", title: "Look for a new version", onclick: Look.checkNow}, icon("again"), "Check for updates");
    if (u.stage === "getting") return el("span", {class: "btn upd"}, el("i", {class: "spin"}), "Updating… " + u.percent + "%");
    if (u.stage === "error" && told.size < 1e9 && !told.has(u.error)){ told.add(u.error); toast(u.error, true); }
    if (!u.stage && !told.has("v" + u.version) && set.told !== u.version && !document.querySelector("dialog[open]")){ told.add("v" + u.version); setTimeout(offer, 600); } // once for each new version
    return el("button", {class: "btn upd main", onclick: offer}, icon("down"), "Update to " + u.version);
  }
  async function offer(){
      const u = state.update; if (!u || u.stage === "getting") return; change("told", u.version);
      const see = () => api("link", {path: u.page}).catch(oops), n = state.terms.filter(t => !t.ended).length;
      const r = await choose("Mercury " + u.version + " is out", u.easy ? "It downloads, checks that it's genuine, and opens again by itself." + (n ? " " + plural(n, "terminal") + " will close, and anything running in " + (n > 1 ? "them" : "it") + " stops." : "") : "Get it from its page on GitHub.", [["see", "What's new"], ...(u.easy ? [["go", "Update now", true]] : [])]);
      if (r === "see") see(); else if (r === "go") api("update").catch(oops);
  }
  /* a bug: it opens on GitHub, filled in, and is only sent when they press the button there */
  function bug(){
    dialog("Report a bug", (b, close) => { const t = el("input", {class: "field", autofocus: true, maxlength: "100", placeholder: "Moving a file jumps to the top"}), w = el("textarea", {class: "field", rows: "6", placeholder: "What did you do, what happened, and what should have happened?"});
      b.append(el("form", {onsubmit: e => { e.preventDefault(); if (!t.value.trim()) return t.focus(); api("bug", {text: t.value, path: w.value}).then(() => close(), oops); }}, el("label", {class: "lab"}, "In a few words", t), el("label", {class: "lab"}, "What happened", w),
        el("p", {class: "say dimmed"}, "This opens GitHub in your browser with it filled in. Nothing is sent until you press Create there, and you need a free GitHub account. Reports are public, so leave out names and passwords."), el("div", {class: "acts"}, el("button", {type: "button", class: "btn", onclick: () => close()}, "Cancel"), el("button", {class: "btn main"}, "Open on GitHub")))); });
  }
  function popButton(role, c){
    if (POP) return btn("dock", "Put it back in the main window", () => window.close());
    return btn("pop", "Pop out into its own window", () => { const w = window.open("/?pop=" + role + ":" + c.id, "mercury-" + role + "-" + c.id, "popup,width=" + Math.min(1100, screen.availWidth - 80) + ",height=" + Math.min(760, screen.availHeight - 80)); if (!w) toast("The window couldn't open.", true); });
  }
  async function leave(c){ const n = state.terms.filter(t => t.conn === c.id && !t.ended).length, busy = state.jobs.some(j => (j.from === c.id || j.to === c.id) && (j.state === "copying" || j.state === "counting")); if (!c.dead && (n || busy) && !await ask(c.pc ? "Close PowerShell?" : "Disconnect from " + c.name + "?", busy ? "Files are still being copied. That stops too." : plural(n, "terminal") + " will close, and anything running in " + (n > 1 ? "them" : "it") + " stops.", c.pc ? "Close it" : "Disconnect")) return; api("disconnect", {id: c.id}).catch(oops); }

  /* ---- home: the saved servers */
  function home(){
    const cards = state.servers.map(({s}) => { const on = state.conns.find(c => c.server === s.id && !c.dead);
      const b = el("div", {class: "scard glass", style: s.color ? "--c:" + s.color : ""}, el("button", {class: "go", onclick: () => on ? (at = on.id, draw()) : connect(s)}, el("i", {class: "orb"}), el("b", {}, s.name), el("small", {}, s.user + "@" + s.host + (s.port !== 22 ? ":" + s.port : "")), el("em", {}, on ? "Connected" : s.auth === "key" ? "Key file" : s.auth === "agent" ? "Windows SSH agent" : "Password")), btn("more", "More for " + s.name, e => under(e, [["term", "Connect", () => connect(s)], ["pen", "Edit…", () => edit(s)], ["key", "Forget its identity…", () => forget(s)], null, ["trash", "Remove from this list", () => del(s)]]), "small"));
      return b; });
    return el("div", {class: "middle home"}, el("img", {class: "hero", src: "/icon-256.png", alt: ""}), el("h1", {}, "Mercury"), el("p", {class: "tag"}, state.servers.length ? "Where to?" : "Messenger to your servers"),
      el("div", {class: "srvs"}, cards, el("button", {class: "scard glass add", onclick: () => edit()}, icon("plus"), "Add a server"),
      PHONE ? "" : el("button", {class: "scard glass add", onclick: here}, icon("pc"), "PowerShell on this PC")), PHONE ? "" : el("button", {class: "btn ghost", onclick: bringIn}, "Bring in servers from WinSCP or PuTTY"));
  }
  async function here(){ try { const r = await api("here"); at = r.id; await refresh(); panels.get("term:" + r.id)?.focus(); } catch (e){ oops(e); } }
  async function del(s){ if (await ask("Remove " + s.name + "?", "Mercury forgets how to connect to it, and its saved password if there is one. Nothing changes on the server.", "Remove", {danger: true})) api("server/delete", {id: s.id}).catch(oops); }
  async function forget(s){ if (await ask("Forget who " + s.name + " is?", "Only do this if you know the server was reinstalled or replaced. Next time, Mercury shows you its new fingerprint and asks again.", "Forget it", {danger: true})) api("server/forgetkey", {id: s.id}).then(() => toast("Forgotten."), oops); }
  const SWATCH = ["", "#d9a441", "#ec8160", "#f0a6bf", "#bb9cf0", "#8aa4ff", "#6fc7df", "#8fe3a8"];
  function edit(s = {}, then = true){
    const v = {name: "", host: "", port: 22, user: "", auth: "password", key: "", dir: "", pcDir: "", color: "", ...s}, had = state.servers.find(x => x.s.id === v.id)?.saved;
    return dialog(v.id ? "Edit " + s.name : "Add a server", (b, close) => {
      const f = (k, n, o = {}) => el("label", {class: "lab " + (o.cls || "")}, n, el("input", {class: "field", value: v[k], spellcheck: "false", autocomplete: "off", ...o, cls: null, oninput: e => v[k] = k === "port" ? +e.target.value || 0 : e.target.value})), err = el("p", {class: "err", role: "alert"});
      let wipe = false; const keyIn = el("input", {class: "field", value: v.key, spellcheck: "false", placeholder: PHONE ? "Press Choose" : "C:\\Users\\you\\.ssh\\id_ed25519", "aria-label": "Key file", oninput: e => v.key = e.target.value});
      const kr = el("div", {class: "lab"}, "Key file (OpenSSH or PuTTY .ppk)", el("div", {class: "two"}, keyIn, el("button", {type: "button", class: "btn", onclick: async () => { const r = await api("pickkey").catch(oops); if (r?.path) keyIn.value = v.key = r.path; }}, "Choose…")));
      const sel = el("select", {class: "field", onchange: e => { v.auth = e.target.value; kr.hidden = v.auth !== "key"; }}, [["password", "Password"], ["key", "Key file"], ...(PHONE ? [] : [["agent", "Windows SSH agent"]])].map(([k, n]) => el("option", {value: k, selected: v.auth === k}, n))); kr.hidden = v.auth !== "key";
      const sw = el("div", {class: "dots"}, SWATCH.map(c => el("button", {type: "button", class: "dotb" + (c ? "" : " none"), "aria-label": c ? "Color " + c : "No color of its own", "aria-pressed": String(v.color === c), style: c ? "background:" + c : "", onclick: e => { v.color = c; sw.querySelectorAll("button").forEach(x => x.setAttribute("aria-pressed", String(x === e.currentTarget))); }})));
      const save = async go => { err.textContent = ""; try { const r = await api("server/save", {server: {id: v.id || "", name: v.name, host: v.host, port: v.port, user: v.user, auth: v.auth, key: v.auth === "key" ? v.key : "", dir: v.dir.trim(), pcDir: v.pcDir.trim(), color: v.color}, forget: wipe}); await refresh(); close(r.id); if (go) connect(state.servers.find(x => x.s.id === r.id).s); } catch (e){ err.textContent = e.message; } };
      b.append(el("form", {onsubmit: e => { e.preventDefault(); save(!v.id && then); }}, el("div", {class: "two wide1"}, f("host", "Machine name or address", {placeholder: "myserver or 192.168.1.20", autofocus: true}), f("port", "Port", {inputmode: "numeric"})), el("div", {class: "two"}, f("user", "Your user name there"), f("name", "Call it (optional)", {placeholder: "same as the machine"})), el("label", {class: "lab"}, "Sign in with", sel), kr,
        el("details", {open: !!(v.dir || v.pcDir)}, el("summary", {}, "Folders to open first"), el("div", {class: "two"}, f("dir", "On the server", {placeholder: "where you left off"}), f("pcDir", "On " + here_, {placeholder: "where you left off"}))), el("div", {class: "lab"}, "Its color", sw),
        had ? el("label", {class: "chk"}, el("input", {type: "checkbox", onchange: e => wipe = e.target.checked}), "Forget the saved password") : "", err, el("div", {class: "acts"}, el("button", {type: "button", class: "btn", onclick: () => close()}, "Cancel"), v.id || !then ? "" : el("button", {type: "button", class: "btn", onclick: () => save(false)}, "Just save"), el("button", {class: "btn main"}, v.id || !then ? "Save" : "Save and connect"))));
    });
  }
  async function bringIn(){
    let l; try { l = await api("import"); } catch (e){ return oops(e); }
    if (!l.length) return toast("Nothing new to bring in. Mercury looks in WinSCP, PuTTY and Windows' SSH settings.");
    const take = new Set(l.map((_, i) => i));
    const ok = await dialog("Bring in servers", (b, close) => b.append(el("p", {class: "say"}, "Found on this PC. Passwords don't come along; Mercury asks for them once."), el("div", {class: "found"}, l.map((x, i) => el("label", {class: "chk"}, el("input", {type: "checkbox", checked: true, onchange: e => e.target.checked ? take.add(i) : take.delete(i)}), el("span", {}, el("b", {}, x.s.name), el("small", {}, (x.s.user ? x.s.user + "@" : "") + x.s.host + " · " + x.from))))), el("div", {class: "acts"}, el("button", {class: "btn", onclick: () => close()}, "Cancel"), el("button", {class: "btn main", onclick: () => close(true)}, "Bring them in"))));
    if (!ok) return;
    for (const i of take){ const s = l[i].s; delete s.id; if (!s.user) await edit(s, false); else await api("server/save", {server: s}).catch(oops); } refresh();
  }

  /* ---- signing in: Mercury says what it still needs, one thing at a time */
  async function connect(s){
    const q = {server: s.id}; let wait = null; const busy = on => { if (on && !wait){ wait = el("div", {class: "wait glass"}, el("i", {class: "spin"}), "Connecting to " + s.name + "…"); document.body.append(wait); } else if (!on){ wait?.remove(); wait = null; } };
    for (;;){
      busy(true); let r; try { r = await api("connect", {signIn: q}); } catch (e){ busy(false); return toast(e.message, true); } busy(false);
      if (r.id){ at = r.id; await refresh(); panels.get("term:" + r.id)?.focus(); return r.id; }
      if (r.need === "trust"){ if (!await dialog("First time meeting " + s.name, (b, close) => b.append(el("p", {class: "say"}, "This is how the server identifies itself. If it's yours and you're on your own network, it's normally fine to trust it. To be sure, compare this with what the server says."), el("div", {class: "print"}, el("small", {}, r.kind), r.print), el("p", {class: "say dimmed"}, "Mercury remembers it, and warns you if it ever changes."), el("div", {class: "acts"}, el("button", {class: "btn", onclick: () => close()}, "Cancel"), el("button", {class: "btn main", autofocus: true, onclick: () => close(true)}, "Trust and connect"))))) return; q.trust = r.print; }
      else if (r.need === "changed") return dialog("Stop: this may not be " + s.name, (b, close) => b.append(el("p", {class: "say"}, "It identified itself differently from last time. That happens when a server is reinstalled, but also when something else is pretending to be it. Mercury didn't send your password."), r.print ? el("div", {class: "print"}, el("small", {}, "Now says · " + r.kind), r.print) : "", el("p", {class: "say dimmed"}, "If you know it was reinstalled: open the ••• menu on its card, choose “Forget its identity”, then connect again."), el("div", {class: "acts"}, el("button", {class: "btn main", onclick: () => close()}, "OK"))));
      else if (r.need === "answers"){ q.answers = q.answers || {}; const a = await dialog(s.name + " asks", (b, close) => { const v = {}; b.append(el("form", {onsubmit: e => { e.preventDefault(); close(v); }}, r.why ? el("p", {class: "say"}, r.why) : "", r.prompts.map((p, i) => { v[p.text] = ""; return el("label", {class: "lab"}, p.text, el("input", {class: "field", type: p.echo ? "text" : "password", autocomplete: "off", autofocus: !i, oninput: e => v[p.text] = e.target.value})); }), el("div", {class: "acts"}, el("button", {class: "btn main"}, "Continue")))); }); if (!a) return; Object.assign(q.answers, a); }
      else { const key = r.need === "passphrase"; const a = await dialog(key ? "Unlock your key" : "Sign in to " + s.name, (b, close) => { let show; const i = el("input", {class: "field", type: "password", autofocus: true, autocomplete: "off"}), k = el("input", {type: "checkbox"}); b.append(el("form", {onsubmit: e => { e.preventDefault(); if (i.value) close([i.value, k.checked]); }}, el("p", {class: "say dimmed"}, s.user + "@" + s.host), el("label", {class: "lab"}, key ? "Passphrase" : "Password", i), r.why ? el("p", {class: "err", role: "alert"}, r.why) : "", state.canSave ? el("label", {class: "chk"}, k, el("span", {}, "Remember it on " + here_, el("small", {}, PHONE ? "Locked by this phone's own key store." : "Locked to your Windows account."))) : "", el("div", {class: "acts"}, el("button", {type: "button", class: "btn", onclick: () => close()}, "Cancel"), el("button", {class: "btn main"}, "Connect")))); }); if (!a) return; q[key ? "passphrase" : "password"] = a[0]; q.remember = a[1]; q.answers = {}; }
    }
  }
  async function again(c){ const s = state.servers.find(x => x.s.id === c.server)?.s; if (!s) return toast("That server isn't on your list any more.", true); if (await connect(s)) api("disconnect", {id: c.id}); }

  /* ---- copies in progress */
  const busyJob = j => j.state === "copying" || j.state === "counting";
  function jobs(){
    const l = [...(state?.jobs || []), ...drops.values()];
    for (const j of state?.jobs || []) if (!busyJob(j) && !told.has(j.id)){ told.add(j.id); if (jobs.up) finished(j); } jobs.up = true;
    if (POP.startsWith("term") || !l.length) return box.replaceChildren();
    if (!l.some(busyJob) && !l.some(j => j.errors.length || j.state === "stopped") && !tray){ clearTimeout(jobs.bye); jobs.bye = setTimeout(() => { if (!tray && ![...state.jobs, ...drops.values()].some(j => busyJob(j) || j.errors.length)){ drops.clear(); api("job/clear").catch(() => {}); } }, 5000); }
    const run = l.filter(busyJob), p = run.reduce((a, j) => [a[0] + j.done, a[1] + j.total], [0, 0]), bad = l.filter(j => j.errors.length).length;
    const line = j => { const n = j.total ? Math.min(1, j.done / j.total) : j.files ? (j.filesOK + j.skipped) / j.files : 0, left = j.speed > 0 ? (j.total - j.done) / j.speed : 0;
      return el("div", {class: "job " + j.state}, el("div", {class: "jt"}, icon(j.up ? "up" : "down"), el("b", {}, j.title), busyJob(j) ? btn("x", "Stop", () => j.local ? j.cancel() : api("job/cancel", {id: j.id}).catch(oops), "tiny") : ""), busyJob(j) ? el("div", {class: "meter"}, el("i", {style: `width:${n * 100}%`})) : "",
        el("small", {}, j.state === "counting" ? "Counting files… " + j.files : j.state === "copying" ? `${size(j.done)} of ${size(j.total)}, ${size(Math.round(j.speed))}/s` + (left > 3 && isFinite(left) ? ", " + (left > 90 ? Math.round(left / 60) + " min" : Math.round(left) + " s") + " left" : "") : (j.state === "stopped" ? "Stopped. " : "") + plural(j.filesOK, "file") + (j.move ? " moved" : " copied") + (j.skipped ? ", " + j.skipped + " already there" : "")), j.errors.length ? el("details", {}, el("summary", {}, plural(j.errors.length, "problem")), j.errors.slice(0, 50).map(e => el("div", {}, e))) : ""); };
    const open = [...box.querySelectorAll("details")].some(d => d.open); if (open && !run.length && jobs.n === l.length) return; jobs.n = l.length;
    box.replaceChildren(el("button", {class: "th", "aria-expanded": String(tray), onclick: () => { tray = !tray; jobs(); }}, run.length ? el("i", {class: "spin"}) : icon("files"), el("span", {}, run.length ? "Copying " + (p[1] ? Math.round(p[0] / p[1] * 100) + "%" : "…") : bad ? plural(bad, "copy", "copies") + " had problems" : "Copies done"), icon(tray ? "up" : "down")), tray ? el("div", {class: "tray glass"}, el("div", {class: "tl"}, l.slice().reverse().map(line)), !run.length ? el("button", {class: "btn ghost", onclick: () => { drops.clear(); tray = false; api("job/clear").catch(oops); }}, "Clear the list") : "") : "");
  }
  function finished(j){ const mv = Files.moved.get(j.id); Files.moved.delete(j.id); if (mv && j.state === "done") mv.pane.gone(mv.paths.map(p => mv.pane.rel(p)));
    refreshDir(j.to, j.dir); if (j.move) for (const p of Files.panels) for (const x of [p.pc, p.srv]) if (x.fs === j.from) x.load(); if (POP.startsWith("term")) return;
    if (j.errors.length){ tray = true; jobs(); toast((j.filesOK ? "Some files weren't copied. " : "") + j.errors[0], true); } else if (j.state === "done") toast(j.filesOK || !j.skipped ? j.title + (j.move ? " moved." : " copied.") : "Nothing copied; it was all there already."); }
  function refreshDir(fs, dir){ for (const p of Files.panels) p.changed(fs, dir); }

  async function termAt(id, dir, pc = false){
    const c = state.conns.find(c => c.id === id); if (!c) return;
    try {
      const r = await api("term/open", {conn: id, pc, cols: 100, rows: 30, path: dir});
      if (POP || isPop("term", id)) return toast("Opened in the terminal panel.");
      if (set.view === "files") change("view", "both");
      const p = panel("term", c); p.at = r.id; await refresh(); p.focus();
    } catch (e){ oops(e); }
  }

  // asks only when this is the last window
  addEventListener("beforeunload", e => { if (closing || !state || !set.askClose) return; if (POP ? state.mains || Object.keys(state.popped).length > 1 : Object.keys(state.popped).length) return; if (state.terms.some(t => !t.ended) || [...state.jobs, ...drops.values()].some(busyJob)) e.preventDefault(); });
  let closing = false; const realClose = window.close.bind(window); window.close = () => { closing = true; realClose(); setTimeout(() => closing = false, 1000); };
  addEventListener("resize", () => { if (conn()) draw(); });
  addEventListener("dragover", e => e.preventDefault()); addEventListener("drop", e => e.preventDefault()); // a file dropped in the wrong place mustn't replace the window
  addEventListener("contextmenu", e => { if (!e.target.closest("input,textarea")) e.preventDefault(); });
  addEventListener("keydown", e => { if (e.key === "F5" || (e.ctrlKey && ["r", "w", "t", "n", "p"].includes(e.key.toLowerCase()) && !e.target.closest(".xterm"))) e.preventDefault(); });
  if (PHONE) document.addEventListener("visibilitychange", () => { if (!document.hidden && ws && ws.readyState > 1){ retry = 0; listen(); refresh().catch(() => {}); } }); // Android let the line drop while the app was away
  if (POP) document.body.classList.add("pop");
  const start = () => document.fonts.load("15px 'JetBrains Mono'").catch(() => {}).then(refresh).then(listen).catch(() => {});
  /* Android's back button: true when there was something to close or go back from */
  function back(){
    const d = [...document.querySelectorAll("dialog[open]")].pop(); if (d){ d.dispatchEvent(new Event("cancel", {cancelable: true})); return true; }
    if ($("#menus").firstChild){ $("#menus").replaceChildren(); return true; } const x = document.querySelector(".drawer .dlg-h .ib"); if (x){ x.click(); return true; } if (tray){ tray = false; jobs(); return true; }
    const c = conn(), p = c && panels.get("files:" + c.id), a = p && p.el.isConnected && ([p.pc, p.srv].includes(Files.active) ? Files.active : p.srv);
    if (a?.sel.size){ a.sel.clear(); a.paint(); return true; } if (a?.found){ a.noSearch(); a.draw(); return true; } if (a?.up && a.path !== "This PC"){ a.goUp(); return true; }
    if (at !== "home" && state?.conns.some(x => !x.pc)){ at = "home"; draw(); return true; }
    return state && (state.terms.some(t => !t.ended) || [...state.jobs, ...drops.values()].some(busyJob)) ? "busy" : false;
  }
  function filesAllowed(){ for (const p of Files.panels) p.pc.go("", {quiet: true}), p.srv.side === "pc" && p.srv.go("", {quiet: true}); }
  return {back, filesAllowed, start, refresh, draw, jobs, finished, drops, popButton, termAt, connect, state: null};
})();
App.start();
