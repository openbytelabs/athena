<template>
<div v-if="main.panelOpen" class="call-overlay" @click.self="close">
<div class="call-card">
<div class="call-head">
<div>
<span class="call-kicker">Athena çağrı</span>
<h2>{{ heading }}</h2>
</div>
<button class="sp-close" @click="close" aria-label="Kapat"><i class="fa-solid fa-xmark"></i></button>
</div>
<div v-if="!loggedIn" class="call-guest">
<div class="call-avatar is-waiting"><i class="fa-solid fa-lock"></i></div>
<p>Telefonla arama başlatmak için önce Athena hesabına giriş yapmalısın.</p>
<div class="row">
<button class="btn btn-primary" @click="goAccount"><i class="fa-solid fa-user-check"></i> Giriş / Kayıt</button>
</div>
</div>
<template v-else>
<div v-if="main.mode === 'outgoing' && main.activeCall" class="call-stage">
<div class="call-avatar is-ringing"><i class="fa-solid fa-phone-volume"></i></div>
<h3>Telefonun çalıyor</h3>
<p class="call-sub">Athena seni arıyor · yanıtlamak için telefonunu kullan</p>
<p v-if="callMessage" class="call-message">{{ callMessage }}</p>
<div class="row">
<button class="btn" :disabled="main.busy" @click="hangup"><i class="fa-solid fa-phone-slash"></i> İptal</button>
</div>
</div>
<div v-else-if="main.mode === 'active' && main.activeCall" class="call-stage">
<div class="call-avatar is-live"><i class="fa-solid fa-phone"></i></div>
<h3>Görüşme sürüyor</h3>
<p class="call-sub">{{ elapsedText }}</p>
<p v-if="callMessage" class="call-message">{{ callMessage }}</p>
<div class="row">
<button class="btn btn-no" @click="hangup"><i class="fa-solid fa-phone-slash"></i> Görüşmeyi bitir</button>
</div>
</div>
<div v-else-if="main.mode === 'ended'" class="call-stage">
<div class="call-avatar is-waiting"><i class="fa-solid fa-phone-slash"></i></div>
<h3>Görüşme sona erdi</h3>
<p class="call-sub">{{ main.callError || "Athena çağrısı kapandı." }}</p>
<div class="row">
<button class="btn btn-primary" @click="call"><i class="fa-solid fa-phone"></i> Beni ara</button>
<button class="btn" @click="close">Kapat</button>
</div>
</div>
<div v-else class="call-stage">
<div class="call-avatar is-waiting"><i class="fa-solid fa-phone"></i></div>
<h3>Athena seni arasın</h3>
<p class="call-sub">Arama telefonunda başlar. Telefonunun sistem çağrı ekranından yanıtla veya reddet.</p>
<div class="row">
<button class="btn btn-primary" :disabled="main.busy" @click="call"><i class="fa-solid fa-phone"></i> {{ main.busy ? "Aranıyor..." : "Beni ara" }}</button>
</div>
<p class="side-note">{{ main.user.email }}</p>
</div>
</template>
<div v-if="main.callNotice" class="phone-notice">{{ main.callNotice }}</div>
<div v-if="(main.error || main.callError) && main.mode !== 'ended'" class="phone-alert"><b>{{ main.error || main.callError }}</b></div>
</div>
</div>
</template>
<script setup>
import { computed, onUnmounted, ref } from "vue";
import { closeCallPanel, main, mainEndCall, mainStartAthenaCall } from "../mainapi.js";
import { setView, store } from "../api.js";
const now = ref(Date.now());
const timer = setInterval(() => { now.value = Date.now(); }, 1000);
const loggedIn = computed(() => !!(main.token && main.user));
const heading = computed(() => {
  if (!loggedIn.value) return "Giriş gerekli";
  if (main.mode === "outgoing") return "Aranıyor";
  if (main.mode === "active") return "Görüşme";
  if (main.mode === "ended") return "Çağrı bitti";
  return "Telefon araması";
});
const callMessage = computed(() => {
  const call = main.activeCall;
  if (!call || !call.metadata) return "";
  return call.metadata.message || "";
});
const elapsedText = computed(() => {
  if (!main.startedAt) return "00:00";
  const total = Math.max(0, Math.floor((now.value - main.startedAt) / 1000));
  const minutes = Math.floor(total / 60);
  const seconds = total % 60;
  const pad = (value) => (value < 10 ? "0" + value : "" + value);
  return pad(minutes) + ":" + pad(seconds);
});
function call() {
  mainStartAthenaCall();
}
function hangup() {
  mainEndCall();
}
function close() {
  closeCallPanel();
}
function goAccount() {
  closeCallPanel();
  store.settingsTab = "hesap";
  setView("settings");
}
onUnmounted(() => { clearInterval(timer); });
</script>
