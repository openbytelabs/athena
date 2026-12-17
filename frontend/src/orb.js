const TAU = Math.PI * 2;
function toRgb(hex) {
  const n = parseInt(hex.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}
function rgba(c, a) {
  return "rgba(" + Math.round(c[0]) + "," + Math.round(c[1]) + "," + Math.round(c[2]) + "," + a + ")";
}
function lerp3(cur, target, k) {
  cur[0] += (target[0] - cur[0]) * k;
  cur[1] += (target[1] - cur[1]) * k;
  cur[2] += (target[2] - cur[2]) * k;
}
const PALETTES = {
  idle: { core: "#93a7bd", mid: "#46586e", glow: "#232e3d", hi: "#e8eef4" },
  listening: { core: "#7cf5c8", mid: "#1fa27a", glow: "#0a3527", hi: "#eafff5" },
  thinking: { core: "#6fe7f2", mid: "#2b7fa3", glow: "#10293d", hi: "#eafcff" },
  speaking: { core: "#c8f56a", mid: "#5da32b", glow: "#223a10", hi: "#f6ffe0" },
  error: { core: "#ff8a80", mid: "#b33a32", glow: "#381210", hi: "#ffe9e7" }
};
const SHELLS = [
  { size: 1.0, lobes: 5, depth: 0.075, speed: 0.5, alpha: 0.5 },
  { size: 0.8, lobes: 7, depth: 0.11, speed: -0.8, alpha: 0.65 },
  { size: 0.58, lobes: 4, depth: 0.09, speed: 1.1, alpha: 0.85 }
];
export function createOrb(canvas, opts) {
  const levelsFn = (opts && opts.levels) || (() => ({ mic: 0, out: 0 }));
  const ctx = canvas.getContext("2d");
  const reduced = typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const st = {
    phase: "idle",
    hover: false,
    tiltX: 0, tiltY: 0, tiltTX: 0, tiltTY: 0,
    pulse: 0,
    level: 0,
    w: 0, h: 0, dpr: 1,
    cur: { core: toRgb(PALETTES.idle.core), mid: toRgb(PALETTES.idle.mid), glow: toRgb(PALETTES.idle.glow), hi: toRgb(PALETTES.idle.hi) },
    rings: [],
    parts: []
  };
  for (let i = 0; i < 70; i++) {
    st.parts.push({
      a: Math.random() * TAU,
      r: 1.15 + Math.random() * 0.85,
      sp: (0.12 + Math.random() * 0.4) * (Math.random() < 0.5 ? 1 : -1),
      sz: 0.8 + Math.random() * 1.8,
      tw: Math.random() * TAU
    });
  }
  function resize() {
    const w = Math.max(1, Math.round(canvas.clientWidth || 1));
    const h = Math.max(1, Math.round(canvas.clientHeight || 1));
    const dpr = Math.min(2, window.devicePixelRatio || 1);
    if (w === st.w && h === st.h && dpr === st.dpr) return;
    st.w = w; st.h = h; st.dpr = dpr;
    canvas.width = Math.round(w * dpr);
    canvas.height = Math.round(h * dpr);
  }
  const ro = typeof ResizeObserver === "function" ? new ResizeObserver(resize) : null;
  if (ro) ro.observe(canvas);
  resize();
  let raf = 0;
  let last = 0;
  let t = Math.random() * 100;
  function targetLevel() {
    const lv = levelsFn() || {};
    if (st.phase === "listening") return Math.min(1, (lv.mic || 0) * 1.15);
    if (st.phase === "speaking") return Math.min(1, (lv.out || 0) * 1.25);
    if (st.phase === "thinking") return 0.3;
    return 0.12;
  }
  function drawShell(cx, cy, R, shell, glowOn) {
    const pts = 90;
    const breathe = 1 + st.level * 0.22;
    ctx.beginPath();
    for (let i = 0; i <= pts; i++) {
      const a = (i / pts) * TAU;
      const wob = Math.sin(shell.lobes * a + t * shell.speed + shell.size * 7.0) * shell.depth * (0.45 + st.level * 1.3);
      const r = R * shell.size * breathe * (1 + wob);
      const x = cx + Math.cos(a) * r;
      const y = cy + Math.sin(a) * r;
      if (i === 0) ctx.moveTo(x, y);
      else ctx.lineTo(x, y);
    }
    ctx.closePath();
    const g = ctx.createRadialGradient(cx - R * 0.15, cy - R * 0.18, R * 0.05, cx, cy, R * shell.size * breathe * 1.12);
    g.addColorStop(0, rgba(st.cur.hi, 0.85 * shell.alpha));
    g.addColorStop(0.35, rgba(st.cur.core, 0.75 * shell.alpha));
    g.addColorStop(0.7, rgba(st.cur.mid, 0.55 * shell.alpha));
    g.addColorStop(1, rgba(st.cur.mid, 0));
    ctx.fillStyle = g;
    if (glowOn) ctx.shadowColor = rgba(st.cur.core, 0.55);
    ctx.fill();
    ctx.shadowBlur = 0;
  }
  function frame(now) {
    raf = requestAnimationFrame(frame);
    if (!last) last = now;
    let dt = Math.min(0.05, Math.max(0, (now - last) / 1000));
    last = now;
    if (reduced) dt = 0.004;
    t += dt * (1 + st.level * 1.6);
    const pal = PALETTES[st.phase] || PALETTES.idle;
    const ck = Math.min(1, dt * 3.2);
    lerp3(st.cur.core, toRgb(pal.core), ck);
    lerp3(st.cur.mid, toRgb(pal.mid), ck);
    lerp3(st.cur.glow, toRgb(pal.glow), ck);
    lerp3(st.cur.hi, toRgb(pal.hi), ck);
    const tl = targetLevel();
    st.level += (tl - st.level) * Math.min(1, dt * (tl > st.level ? 10 : 4));
    st.tiltX += (st.tiltTX - st.tiltX) * Math.min(1, dt * 5);
    st.tiltY += (st.tiltTY - st.tiltY) * Math.min(1, dt * 5);
    if (st.pulse > 0.001) st.pulse *= Math.exp(-dt / 0.5);
    else st.pulse = 0;
    const w = st.w, h = st.h;
    ctx.setTransform(st.dpr, 0, 0, st.dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    const cx = w / 2 + st.tiltX * 14;
    const cy = h / 2 + st.tiltY * 14;
    const base = Math.min(w, h) * 0.3;
    const hoverBoost = st.hover ? 0.05 : 0;
    const R = base * (1 + st.level * 0.42 + st.pulse * 0.22 + hoverBoost);
    const aura = ctx.createRadialGradient(cx, cy, 0, cx, cy, R * 2.4);
    aura.addColorStop(0, rgba(st.cur.glow, st.hover ? 0.95 : 0.75));
    aura.addColorStop(0.55, rgba(st.cur.mid, st.hover ? 0.32 : 0.2));
    aura.addColorStop(1, rgba(st.cur.mid, 0));
    ctx.fillStyle = aura;
    ctx.fillRect(0, 0, w, h);
    ctx.globalCompositeOperation = "lighter";
    for (let i = 0; i < SHELLS.length; i++) drawShell(cx, cy, R, SHELLS[i], st.hover || st.level > 0.15);
    const coreR = R * 0.3 * (1 + st.level * 0.3);
    const core = ctx.createRadialGradient(cx, cy - R * 0.05, 0, cx, cy - R * 0.05, coreR * 1.6);
    core.addColorStop(0, rgba([255, 255, 255], 0.9));
    core.addColorStop(0.45, rgba(st.cur.hi, 0.55));
    core.addColorStop(1, rgba(st.cur.hi, 0));
    ctx.fillStyle = core;
    ctx.beginPath();
    ctx.arc(cx, cy - R * 0.05, coreR * 1.6, 0, TAU);
    ctx.fill();
    ctx.globalCompositeOperation = "source-over";
    if (!reduced) {
      for (let i = 0; i < st.parts.length; i++) {
        const p = st.parts[i];
        p.a += p.sp * dt * (1 + st.level * 2.4);
        const pr = R * p.r * (1 + st.level * 0.25);
        const x = cx + Math.cos(p.a) * pr;
        const y = cy + Math.sin(p.a) * pr * 0.9;
        const tw = 0.25 + 0.55 * (0.5 + 0.5 * Math.sin(t * 2 + p.tw)) + st.level * 0.25;
        ctx.fillStyle = rgba(st.cur.core, Math.min(1, tw));
        ctx.beginPath();
        ctx.arc(x, y, p.sz, 0, TAU);
        ctx.fill();
      }
    }
    for (let i = st.rings.length - 1; i >= 0; i--) {
      const rg = st.rings[i];
      rg.r += dt * R * 2.2;
      rg.a -= dt * 1.8;
      if (rg.a <= 0) {
        st.rings.splice(i, 1);
        continue;
      }
      ctx.strokeStyle = rgba(st.cur.core, rg.a * 0.7);
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.arc(cx, cy, rg.r, 0, TAU);
      ctx.stroke();
    }
  }
  raf = requestAnimationFrame(frame);
  return {
    setPhase(p) {
      if (PALETTES[p]) st.phase = p;
      else st.phase = "idle";
    },
    setHover(h) {
      st.hover = !!h;
      if (!h) {
        st.tiltTX = 0;
        st.tiltTY = 0;
      }
    },
    setTilt(x, y) {
      st.tiltTX = Math.max(-1, Math.min(1, x));
      st.tiltTY = Math.max(-1, Math.min(1, y));
    },
    pulse(s) {
      const v = Number.isFinite(s) ? Math.max(0, Math.min(1.5, s)) : 1;
      st.pulse = Math.min(1.5, Math.max(st.pulse, v));
      const base = Math.min(st.w, st.h) * 0.3;
      st.rings.push({ r: base * 0.9, a: 0.8 });
      if (st.rings.length > 4) st.rings.shift();
    },
    dispose() {
      cancelAnimationFrame(raf);
      if (ro) ro.disconnect();
    }
  };
}
