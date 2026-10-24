let ctx = null;
let micSource = null;
let micAnalyser = null;
let micBuf = null;
let outAnalyser = null;
let outBuf = null;
let outCount = 0;
let raf = 0;
export const levels = { mic: 0, out: 0 };
export function getLevels() {
  return levels;
}
function ensureCtx() {
  if (!ctx) {
    const AC = window.AudioContext || window.webkitAudioContext;
    if (!AC) return null;
    ctx = new AC();
  }
  if (ctx.state === "suspended") ctx.resume().catch(() => {});
  return ctx;
}
function sample(analyser, buf) {
  analyser.getByteTimeDomainData(buf);
  let sum = 0;
  for (let i = 0; i < buf.length; i++) {
    const v = (buf[i] - 128) / 128;
    sum += v * v;
  }
  return Math.min(1, Math.sqrt(sum / buf.length) * 3.2);
}
function loop() {
  let alive = false;
  if (micAnalyser) {
    alive = true;
    const t = sample(micAnalyser, micBuf);
    levels.mic += (t - levels.mic) * (t > levels.mic ? 0.55 : 0.14);
  } else if (levels.mic !== 0) {
    levels.mic = 0;
  }
  if (outAnalyser) {
    alive = true;
    const t = sample(outAnalyser, outBuf);
    levels.out += (t - levels.out) * (t > levels.out ? 0.55 : 0.1);
  } else if (levels.out !== 0) {
    levels.out = 0;
  }
  if (alive) {
    raf = requestAnimationFrame(loop);
  } else {
    raf = 0;
  }
}
function kick() {
  if (!raf) raf = requestAnimationFrame(loop);
}
export function attachMic(stream) {
  const c = ensureCtx();
  if (!c) return;
  detachMic();
  try {
    micSource = c.createMediaStreamSource(stream);
    micAnalyser = c.createAnalyser();
    micAnalyser.fftSize = 512;
    micAnalyser.smoothingTimeConstant = 0.4;
    micBuf = new Uint8Array(micAnalyser.fftSize);
    micSource.connect(micAnalyser);
    kick();
  } catch {
    detachMic();
  }
}
export function detachMic() {
  try {
    if (micSource) micSource.disconnect();
  } catch {}
  micSource = null;
  micAnalyser = null;
  micBuf = null;
  levels.mic = 0;
}
export function trackOutput(el) {
  const c = ensureCtx();
  if (!c) return () => {};
  try {
    const src = c.createMediaElementSource(el);
    outAnalyser = c.createAnalyser();
    outAnalyser.fftSize = 512;
    outAnalyser.smoothingTimeConstant = 0.4;
    outBuf = new Uint8Array(outAnalyser.fftSize);
    src.connect(outAnalyser);
    outAnalyser.connect(c.destination);
    outCount += 1;
    kick();
    let done = false;
    return () => {
      if (done) return;
      done = true;
      try { src.disconnect(); } catch {}
      try { outAnalyser.disconnect(); } catch {}
      outCount = Math.max(0, outCount - 1);
      if (outCount === 0) {
        outAnalyser = null;
        outBuf = null;
        levels.out = 0;
      }
    };
  } catch {
    return () => {};
  }
}
