"use strict";
/* The night sky. What doesn't move (Milky Way, faint stars) is painted once; only the brighter
   stars twinkle, a few times a second, and falling stars run smoothly. Nothing is drawn while the
   window is hidden or with stars switched off. */
const Sky = (() => {
  const c = $("#sky"), g = c.getContext("2d"), calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
  let back = null, stars = [], fall = [], W = 0, H = 0, D = 1, raf = 0, wait = 0, last = 0, nextFall = 0, col = "255,255,255", key = "";
  let seed = 7; const rnd = () => { seed = (seed * 16807) % 2147483647; return seed / 2147483647; }; // the same sky every time
  const bell = () => (rnd() + rnd() + rnd() + rnd() - 2) / 2;

  function paint(){
    const co = colors();
    D = Math.min(devicePixelRatio || 1, 2); W = innerWidth; H = innerHeight; col = rgb(co.star).join();
    c.width = W * D; c.height = H * D; seed = 7;
    back = document.createElement("canvas"); back.width = c.width; back.height = c.height;
    const b = back.getContext("2d"), long = Math.hypot(W, H); b.scale(D, D);
    if (set.cloud){
      // the Milky Way: soft clouds along a slanted band, drawn small and blurred
      const s = document.createElement("canvas"), q = 6; s.width = W / q; s.height = H / q;
      const m = s.getContext("2d"); m.filter = "blur(7px)"; m.scale(1 / q, 1 / q); m.translate(W / 2, H / 2); m.rotate(-.5); m.globalCompositeOperation = "lighter";
      const tints = [rgb(mix(co.glow, "#8a93c8", .35)), rgb(mix(co.glow, co.accent, .3)), rgb(mix(co.glow, "#a0705c", .4)), rgb(co.glow)];
      for (let i = 0; i < 95; i++){ const x = (rnd() - .5) * long * 1.15, y = bell() * long * .17, r = long * (.025 + rnd() * .07); const t = tints[i % 4], gr = m.createRadialGradient(x, y, 0, x, y, r); gr.addColorStop(0, `rgba(${t},${.09 + rnd() * .15})`); gr.addColorStop(1, `rgba(${t},0)`); m.fillStyle = gr; m.fillRect(x - r, y - r, r * 2, r * 2); }
      m.globalCompositeOperation = "destination-out"; // dark dust lanes through the middle
      for (let i = 0; i < 34; i++){ const x = (rnd() - .5) * long, y = bell() * long * .055, r = long * (.012 + rnd() * .035); const gr = m.createRadialGradient(x, y, 0, x, y, r); gr.addColorStop(0, `rgba(0,0,0,${.3 + rnd() * .35})`); gr.addColorStop(1, "rgba(0,0,0,0)"); m.fillStyle = gr; m.fillRect(x - r, y - r, r * 2, r * 2); }
      b.imageSmoothingQuality = "high"; b.drawImage(s, 0, 0, W, H);
      const n = W * H / 420 * set.amount; b.save(); b.translate(W / 2, H / 2); b.rotate(-.5);
      for (let i = 0; i < n; i++){ b.fillStyle = `rgba(${col},${.08 + rnd() * .34})`; const z = .4 + rnd() * .6; b.fillRect((rnd() - .5) * long * 1.1, bell() * long * .2, z, z); }
      b.restore();
    }
    for (let i = 0, n = W * H / 1500 * set.amount; i < n; i++){ b.fillStyle = `rgba(${col},${.15 + rnd() * .5})`; const z = .5 + rnd() * .8; b.fillRect(rnd() * W, rnd() * H, z, z); }
    const warm = rgb(mix(co.star, "#ffb070", .5)).join(), cool = rgb(mix(co.star, "#86a8ff", .5)).join();
    stars = Array.from({length: Math.round(W * H / 6200 * set.amount)}, () => { const k = rnd(); return {x: rnd() * W, y: rnd() * H, r: .7 + rnd() ** 4 * 1.8, p: rnd() * 6.28, s: .35 + rnd() * 1.3, c: k < .16 ? warm : k < .36 ? cool : col}; });
    fall = []; nextFall = performance.now() + 2500 + Math.random() * 5000;
  }
  function draw(t){
    const dt = last ? Math.min(100, t - last) / 1000 : 0; last = t;
    g.setTransform(1, 0, 0, 1, 0, 0); g.clearRect(0, 0, c.width, c.height); g.drawImage(back, 0, 0); g.scale(D, D);
    const tw = set.twinkle && !calm;
    for (const s of stars){
      const a = tw ? .45 + .55 * (.5 + .5 * Math.sin(s.p + t / 1000 * s.s)) : .85;
      if (s.r > 1.15){ const R = s.r * 6, gr = g.createRadialGradient(s.x, s.y, 0, s.x, s.y, R); gr.addColorStop(0, `rgba(${s.c},${a * .4})`); gr.addColorStop(.35, `rgba(${s.c},${a * .1})`); gr.addColorStop(1, `rgba(${s.c},0)`); g.fillStyle = gr; g.fillRect(s.x - R, s.y - R, R * 2, R * 2); }
      if (s.r > 1.7){ const L = s.r * 8 * a; for (const [x, y] of [[1, 0], [0, 1]]){ const gr = g.createLinearGradient(s.x - x * L, s.y - y * L, s.x + x * L, s.y + y * L); gr.addColorStop(0, `rgba(${s.c},0)`); gr.addColorStop(.5, `rgba(${s.c},${a * .55})`); gr.addColorStop(1, `rgba(${s.c},0)`); g.strokeStyle = gr; g.lineWidth = .7; g.beginPath(); g.moveTo(s.x - x * L, s.y - y * L); g.lineTo(s.x + x * L, s.y + y * L); g.stroke(); } }
      g.fillStyle = `rgba(${s.c},${a})`; g.beginPath(); g.arc(s.x, s.y, s.r, 0, 6.283); g.fill();
    }
    if (set.falling && !calm && t > nextFall){ nextFall = t + 7000 + Math.random() * 16000; const an = .3 + Math.random() * .35, v = 520 + Math.random() * 420, dir = Math.random() < .5 ? 1 : -1; fall.push({x: W * (dir > 0 ? Math.random() * .7 : .3 + Math.random() * .7), y: Math.random() * H * .4, vx: Math.cos(an) * v * dir, vy: Math.sin(an) * v, age: 0, life: .9 + Math.random() * .7}); }
    for (const f of fall){
      f.age += dt; f.x += f.vx * dt; f.y += f.vy * dt; const k = f.age / f.life, a = Math.sin(Math.min(1, k) * Math.PI), tx = f.x - f.vx * .22, ty = f.y - f.vy * .22;
      const gr = g.createLinearGradient(f.x, f.y, tx, ty); gr.addColorStop(0, `rgba(${col},${a})`); gr.addColorStop(1, `rgba(${col},0)`); g.strokeStyle = gr; g.lineWidth = 1.8; g.lineCap = "round"; g.beginPath(); g.moveTo(f.x, f.y); g.lineTo(tx, ty); g.stroke();
      const h = g.createRadialGradient(f.x, f.y, 0, f.x, f.y, 9); h.addColorStop(0, `rgba(${col},${a * .8})`); h.addColorStop(1, `rgba(${col},0)`); g.fillStyle = h; g.fillRect(f.x - 9, f.y - 9, 18, 18);
    }
    fall = fall.filter(f => f.age < f.life);
    if (fall.length) raf = requestAnimationFrame(draw); else if (tw || (set.falling && !calm)) wait = setTimeout(() => { raf = requestAnimationFrame(draw); }, tw ? 90 : 500);
  }
  function stop(){ cancelAnimationFrame(raf); clearTimeout(wait); last = 0; }
  function reset(){
    stop(); document.documentElement.classList.toggle("nostars", !set.stars);
    if (!set.stars){ g.setTransform(1, 0, 0, 1, 0, 0); g.clearRect(0, 0, c.width, c.height); key = ""; return; }
    const co = colors(), k = [innerWidth, innerHeight, devicePixelRatio, co.star, co.glow, co.accent, set.cloud, set.amount].join();
    if (k !== key){ key = k; paint(); }
    if (!document.hidden) raf = requestAnimationFrame(draw);
  }
  let rs; addEventListener("resize", () => { clearTimeout(rs); rs = setTimeout(reset, 120); });
  document.addEventListener("visibilitychange", () => document.hidden ? stop() : reset());
  return {reset, comet: () => { nextFall = 0; }};
})();
