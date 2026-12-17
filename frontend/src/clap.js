import { store } from "./api.js";

const THRESHOLD = 0.12;
const MAX_CLAP_INTERVAL = 450;
const PEAK_COOLDOWN = 100;

let ctx = null;
let analyser = null;
let micSource = null;
let stream = null;
let raf = 0;
let buf = null;
let lastPeak = 0;
let clapCount = 0;
let resetTimer = null;
let active = false;
let resumeHandler = null;

export function clapActive() {
  return active;
}

async function ensureListener(onClap) {
  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
    store.clapState = "unsupported";
    return false;
  }
  try {
    stream = await navigator.mediaDevices.getUserMedia({
      audio: {
        echoCancellation: false,
        noiseSuppression: false,
        autoGainControl: false
      }
    });
  } catch {
    store.clapState = "denied";
    return false;
  }
  const AC = window.AudioContext || window.webkitAudioContext;
  if (!AC) {
    releaseStream();
    store.clapState = "unsupported";
    return false;
  }
  ctx = new AC();
  if (ctx.state === "suspended") {
    resumeHandler = () => {
      if (ctx && ctx.state === "suspended") ctx.resume().catch(() => {});
    };
    document.addEventListener("pointerdown", resumeHandler);
    ctx.resume().catch(() => {});
  }
  analyser = ctx.createAnalyser();
  analyser.fftSize = 1024;
  analyser.smoothingTimeConstant = 0;
  micSource = ctx.createMediaStreamSource(stream);
  micSource.connect(analyser);
  buf = new Uint8Array(analyser.fftSize);
  store.clapState = "listening";
  detect(onClap);
  return true;
}

function releaseStream() {
  if (stream) stream.getTracks().forEach((t) => t.stop());
  stream = null;
}

function detect(onClap) {
  if (!active) return;
  analyser.getByteTimeDomainData(buf);
  let sum = 0;
  for (let i = 0; i < buf.length; i++) {
    const v = (buf[i] - 128) / 128;
    sum += v * v;
  }
  const volume = Math.sqrt(sum / buf.length);
  const now = performance.now();
  const quiet = store.recording || store.busy || store.phase === "speaking" || store.phase === "thinking" || store.gate !== "open";
  if (!quiet && volume > THRESHOLD && now - lastPeak > PEAK_COOLDOWN) {
    lastPeak = now;
    if (clapCount === 0) {
      clapCount = 1;
      clearTimeout(resetTimer);
      resetTimer = setTimeout(() => {
        clapCount = 0;
      }, MAX_CLAP_INTERVAL);
    } else if (clapCount === 1) {
      clapCount = 0;
      clearTimeout(resetTimer);
      onClap();
    }
  }
  raf = requestAnimationFrame(() => detect(onClap));
}

export function startClapListener(onClap) {
  if (active) return;
  active = true;
  ensureListener(onClap);
}

export function stopClapListener() {
  active = false;
  cancelAnimationFrame(raf);
  raf = 0;
  clapCount = 0;
  clearTimeout(resetTimer);
  resetTimer = null;
  if (micSource) {
    try { micSource.disconnect(); } catch {}
  }
  micSource = null;
  analyser = null;
  if (resumeHandler) {
    document.removeEventListener("pointerdown", resumeHandler);
    resumeHandler = null;
  }
  if (ctx) {
    ctx.close().catch(() => {});
  }
  ctx = null;
  releaseStream();
  store.clapState = "off";
}
