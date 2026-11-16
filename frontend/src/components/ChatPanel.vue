<template>
<div class="home-dock-inner">
<div class="log" ref="logEl" v-if="store.messages.length || liveCaption">
<div v-for="m in store.messages" :key="m.id" class="msg" :class="m.role === 'user' ? 'user' : 'athena'">{{ m.text }}</div>
<div v-if="liveCaption" class="msg athena live">{{ liveCaption }}</div>
</div>
<div v-if="showMailReopen || showDescReopen" class="row">
<button v-if="showMailReopen" class="tbtn" @click="reopenMail"><i class="fa-solid fa-envelope"></i> Mail kutusunu aç</button>
<button v-if="showDescReopen" class="tbtn" @click="reopenDesc"><i class="fa-solid fa-file-lines"></i> Açıklamayı aç</button>
</div>
<form class="composer composer-v2 glass" ref="composerEl" @submit.prevent="submit">
<textarea ref="areaEl" v-model="text" placeholder="Bugün size nasıl yardımcı olabilirim?" rows="1" autocomplete="off" :disabled="store.busy" @input="autosize" @keydown.enter="onEnter"></textarea>
<div class="composer-bar">
<button type="button" class="tool-btn" title="Dosya ekle" @click="pickFile"><i class="fa-solid fa-plus"></i></button>
<button type="button" class="tool-btn" :title="modeTitle" @click="cycleMode"><i :class="modeIcon"></i></button>
<select class="model-sel" v-model="store.chatModel" @change="onModel" title="Model havuzu: Otomatik rootLLM seçer">
<option value="auto">Otomatik</option>
<option v-if="main.providerActiveId" value="account">Hesap modeli</option>
<option v-for="p in store.providers" :key="p.id" :value="p.id">{{ p.label }}</option>
</select>
<span class="bar-spacer"></span>
<button type="button" class="send-round" :title="text.trim() ? 'Gönder' : 'Sesli konuş'" @click="bigClick" :disabled="store.busy && !text.trim()">
<i :class="text.trim() ? 'fa-solid fa-paper-plane' : 'fa-solid fa-microphone-lines'"></i>
</button>
</div>
<input ref="fileEl" type="file" accept=".txt,.md,.json,.csv,.log,.js,.ts,.py,.go,.html,.css" style="display:none" @change="onFile" />
</form>
</div>
</template>
<script setup>
import { computed, nextTick, ref, watch } from "vue";
import { reopenDesc, reopenMail, saveChatModel, saveKeys, sendChat, store } from "../api.js";
import { main } from "../mainapi.js";
const text = ref("");
const logEl = ref(null);
const composerEl = ref(null);
const areaEl = ref(null);
const fileEl = ref(null);
const modes = [
  { id: "limited", icon: "fa-solid fa-lock", title: "Sınırlı: her işlemde izin sorar" },
  { id: "approval", icon: "fa-solid fa-check-double", title: "Onaylı: mesajlar gider, önemlide sorar" },
  { id: "full", icon: "fa-solid fa-bolt", title: "Tam erişim: kod onayı hariç sormaz" }
];
const accessMode = computed(() => {
  const k = store.keys.find((x) => x.name === "ATHENA_ACCESS_MODE");
  const v = (k && k.preview ? k.preview : "approval").toLowerCase();
  if (v === "full" || v === "limited") return v;
  return "approval";
});
const modeIcon = computed(() => (modes.find((m) => m.id === accessMode.value) || modes[1]).icon);
const modeTitle = computed(() => (modes.find((m) => m.id === accessMode.value) || modes[1]).title);
const showMailReopen = computed(() => {
  const m = store.mailModal;
  return !!(m && m.session === store.session && !m.open);
});
const showDescReopen = computed(() => {
  const d = store.descModal;
  return !!(d && d.session === store.session && !d.open);
});
const liveCaption = computed(() => {
  const cap = (store.caption || "").trim();
  if (!cap) return "";
  const last = store.messages[store.messages.length - 1];
  if (last && last.text && cap.slice(0, 40) === last.text.slice(0, 40)) return "";
  return cap;
});
function setMode(m) { saveKeys({ ATHENA_ACCESS_MODE: m }); }
function cycleMode() {
  const order = ["limited", "approval", "full"];
  const next = order[(order.indexOf(accessMode.value) + 1) % order.length];
  setMode(next);
}
function onModel(e) { saveChatModel(e.target.value); }
function autosize() {
  const el = areaEl.value;
  if (!el) return;
  el.style.height = "auto";
  el.style.height = Math.min(140, el.scrollHeight) + "px";
}
function onEnter(e) {
  if (e.shiftKey) return;
  e.preventDefault();
  submit();
}
async function submit() {
  const v = text.value;
  if (!v.trim() || store.busy) return;
  text.value = "";
  await nextTick();
  autosize();
  await sendChat(v);
}
function micToggle() {
  const btn = document.querySelector(".mic-btn");
  if (btn) btn.click();
}
function bigClick() {
  if (text.value.trim()) submit();
  else micToggle();
}
function pickFile() {
  if (fileEl.value) fileEl.value.click();
}
function onFile(e) {
  const f = e.target.files && e.target.files[0];
  e.target.value = "";
  if (!f) return;
  if (f.size > 200000) return;
  const r = new FileReader();
  r.onload = () => {
    const content = String(r.result || "").slice(0, 20000);
    text.value = (text.value ? text.value + "\n\n" : "") + "Dosya " + f.name + ":\n" + content;
    nextTick(autosize);
  };
  r.readAsText(f);
}
async function scrollLogToEnd() {
  await nextTick();
  if (logEl.value) logEl.value.scrollTop = logEl.value.scrollHeight;
  try {
    if (composerEl.value) composerEl.value.scrollIntoView({ block: "nearest" });
  } catch {}
}
watch(() => store.messages.length, scrollLogToEnd);
watch(() => store.messages.map((m) => m.text).join(""), scrollLogToEnd);
watch(() => store.caption, scrollLogToEnd);
</script>
