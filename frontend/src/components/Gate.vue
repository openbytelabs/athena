<template>
<div class="gate">
<div class="gate-card">
<img class="gate-logo" :src="logoUrl" :alt="store.project" />
<h1 class="gate-title">{{ store.project }}</h1>
<p class="gate-sub">Bu sunucu erişim anahtarıyla korunuyor. Devam etmek için anahtarı gir.</p>
<form class="gate-form" @submit.prevent="submit">
<input
v-model="key"
:type="reveal ? 'text' : 'password'"
class="gate-input"
placeholder="Erişim anahtarı"
autocomplete="current-password"
autofocus
spellcheck="false"
/>
<button type="button" class="gate-reveal" :aria-label="reveal ? 'Anahtarı gizle' : 'Anahtarı göster'" @click="reveal = !reveal">
<i :class="reveal ? 'fa-regular fa-eye-slash' : 'fa-regular fa-eye'"></i>
</button>
<button class="gate-submit" :class="{ 'is-busy': store.gateBusy }" :disabled="store.gateBusy || !key.trim()">
<i v-if="store.gateBusy" class="fa-solid fa-spinner fa-spin"></i>
<i v-else class="fa-solid fa-unlock"></i>
<span>{{ store.gateBusy ? "Doğrulanıyor" : "Kilidi Aç" }}</span>
</button>
</form>
<div v-if="store.gateError" class="gate-error"><i class="fa-solid fa-triangle-exclamation"></i> {{ store.gateError }}</div>
<p class="gate-hint">Anahtar, sunucunun .env dosyasındaki ATHENA_API_TOKEN değeridir. Anahtar yalnızca bu tarayıcıda saklanır.</p>
</div>
</div>
</template>
<script setup>
import { ref } from "vue";
import { store, unlockApp } from "../api.js";
import logoUrl from "../../athena-logo.png";
const key = ref("");
const reveal = ref(false);
function submit() {
  const v = key.value.trim();
  if (!v || store.gateBusy) return;
  unlockApp(v).then((ok) => {
    if (ok) key.value = "";
  });
}
</script>
