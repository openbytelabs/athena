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
import { attachMic, detachMic } from "../audio.js";
let recorder = null;
let chunks = [];
let stream = null;
let timer = null;
const emit = defineEmits(["done"]);
const secureOrigin = window.isSecureContext || ["localhost", "127.0.0.1", "::1"].includes(window.location.hostname);
const statusText = computed(() => {
  if (store.recording) return "Kaydediyorum: " + store.seconds + " sn — bitirince tekrar bas";
  if (!secureOrigin) return "Mikrofon için HTTPS adresi gerekli · Ayarlar > Telefon";
  if (store.status) return store.status;
  return "Mikrofona bir kez bas, konuş, bitirince tekrar bas";
});
async function toggle() {
  if (store.busy) return;
  if (store.recording) { stopRec(); return; }
  if (!secureOrigin || !navigator.mediaDevices) {
    setStatus("Safari mikrofonu yalnızca HTTPS adresinde açar · Ayarlar > Telefon");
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
  recorder.ondataavailable = (e) => { if (e.data.size > 0) chunks.push(e.data); };
  recorder.onstop = sendAudio;
  recorder.start();
  attachMic(stream);
  store.recording = true;
  store.seconds = 0;
  setPhase("listening");
  timer = setInterval(() => { store.seconds += 1; }, 1000);
}
function stopRec() {
  if (!store.recording) return;
  store.recording = false;
  detachMic();
  clearInterval(timer);
  try { recorder.stop(); } catch {}
  if (stream) stream.getTracks().forEach((t) => t.stop());
}
async function sendAudio() {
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
  detachMic();
  if (stream) stream.getTracks().forEach((t) => t.stop());
});
defineExpose({ stopRec });
</script>
