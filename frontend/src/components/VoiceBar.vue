<template>
<div class="mic-wrap">
<button class="mic-btn" :class="{ rec: store.recording }" :disabled="store.busy" @click="toggle" :aria-label="store.recording ? 'Durdur ve gönder' : 'Konuş'">
<i v-if="!store.recording" class="fa-solid fa-microphone"></i>
<i v-else class="fa-solid fa-stop"></i>
</button>
<div class="mic-status">{{ statusText }}</div>
</div>
</template>
<script setup>
import { computed, onUnmounted } from "vue";
import { sendVoice, setPhase, setStatus, store } from "../api.js";
import { attachMic, detachMic, getLevels } from "../audio.js";
let recorder = null;
let chunks = [];
let stream = null;
let timer = null;
let watchTimer = null;
let discard = false;
const emit = defineEmits(["done"]);
const secureOrigin = window.isSecureContext || ["localhost", "127.0.0.1", "::1"].includes(window.location.hostname);
const SPEECH_LEVEL = 0.14;
const SILENCE_MS = 1300;
const MIN_REC_MS = 700;
const NO_SPEECH_MS = 12000;
const statusText = computed(() => {
  if (store.recording) return "Dinliyorum: " + store.seconds + " sn — konuşma bitince otomatik gönderilir";
  if (!secureOrigin) return "Mikrofon için HTTPS adresi gerekli";
  if (store.status) return store.status;
  return "Mikrofona bas, konuş, sustuğunda otomatik gönderilir";
});
async function toggle() {
  if (store.busy) return;
  if (store.recording) { discard = false; stopRec(); return; }
  await startRec();
}
async function startRec() {
  if (store.recording || store.busy) return;
  if (!secureOrigin || !navigator.mediaDevices) {
    setStatus("Safari mikrofonu yalnızca HTTPS adresinde açar");
    return;
  }
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: true });
  } catch {
    setStatus("Mikrofon izni verilmedi · tarayıcı ayarlarını kontrol et");
    return;
  }
  const mime = MediaRecorder.isTypeSupported("audio/webm") ? "audio/webm" : "audio/mp4";
  recorder = new MediaRecorder(stream, { mimeType: mime });
  chunks = [];
  discard = false;
  recorder.ondataavailable = (e) => { if (e.data.size > 0) chunks.push(e.data); };
  recorder.onstop = sendAudio;
  recorder.start();
  attachMic(stream);
  store.recording = true;
  store.seconds = 0;
  setPhase("listening");
  timer = setInterval(() => { store.seconds += 1; }, 1000);
  watchSilence();
}
function watchSilence() {
  const startedAt = Date.now();
  let hasSpeech = false;
  let lastSpeech = 0;
  clearInterval(watchTimer);
  watchTimer = setInterval(() => {
    if (!store.recording) {
      clearInterval(watchTimer);
      watchTimer = null;
      return;
    }
    const level = getLevels().mic;
    if (level > SPEECH_LEVEL) {
      hasSpeech = true;
      lastSpeech = Date.now();
    }
    const age = Date.now() - startedAt;
    if (!hasSpeech && age > NO_SPEECH_MS) {
      discard = true;
      stopRec();
      return;
    }
    if (hasSpeech && age > MIN_REC_MS && lastSpeech && Date.now() - lastSpeech > SILENCE_MS) {
      stopRec();
    }
  }, 150);
}
function stopRec() {
  if (!store.recording) return;
  store.recording = false;
  detachMic();
  clearInterval(timer);
  clearInterval(watchTimer);
  watchTimer = null;
  try { recorder.stop(); } catch {}
  if (stream) stream.getTracks().forEach((t) => t.stop());
}
async function sendAudio() {
  if (discard) {
    discard = false;
    setStatus("Ses algılanmadı, tekrar dene");
    setPhase("idle");
    return;
  }
  const type = recorder ? recorder.mimeType : "audio/webm";
  const blob = new Blob(chunks, { type });
  if (blob.size < 2000) {
    setStatus("Kayıt çok kısa, tekrar dene");
    setPhase("idle");
    return;
  }
  setPhase("thinking");
  await sendVoice(blob, type);
  emit("done");
}
onUnmounted(() => {
  clearInterval(timer);
  clearInterval(watchTimer);
  detachMic();
  if (stream) stream.getTracks().forEach((t) => t.stop());
});
defineExpose({ startRec, stopRec });
</script>
