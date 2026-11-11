<template>
<div v-if="visible" class="mail-overlay" @click.self="closeMail">
<div class="mail-card glass">
<div class="mail-head">
<div>
<h2 class="mail-title"><i class="fa-solid fa-envelope"></i> Mail Taslağı</h2>
<p class="mail-sub">Bu sohbete özel hazırlandı</p>
</div>
<button class="sess-del" @click="closeMail" aria-label="Kapat"><i class="fa-solid fa-xmark"></i></button>
</div>
<div class="field">
<label>Alıcı</label>
<input v-model="store.mailModal.to" list="mail-addr-list" placeholder="ornek@eposta.com" autocomplete="off" />
<datalist id="mail-addr-list">
<option v-for="a in store.mailAddresses" :key="a" :value="a"></option>
</datalist>
<div v-if="store.mailAddresses.length" class="mail-chips">
<button v-for="a in store.mailAddresses.slice(0, 5)" :key="a" class="tbtn mail-chip" @click="pick(a)">{{ a }}</button>
</div>
</div>
<div class="field">
<label>Konu</label>
<input v-model="store.mailModal.subject" placeholder="Konu" autocomplete="off" />
</div>
<div class="field">
<label>İçerik</label>
<textarea v-model="store.mailModal.body" rows="6" placeholder="Mail içeriği"></textarea>
</div>
<div class="row mail-actions">
<button class="btn btn-primary" @click="send"><i class="fa-solid fa-paper-plane"></i> Mail uygulamasında aç</button>
<button class="btn" @click="closeMail">Kapat</button>
</div>
<div v-if="needAddr" class="w-err">Alıcı adresini yaz veya listeden seç.</div>
</div>
</div>
</template>
<script setup>
import { computed, ref } from "vue";
import { closeMail, sendMailto, store } from "../api.js";
const needAddr = ref(false);
const visible = computed(() => {
  const m = store.mailModal;
  return !!(m && m.open && m.session === store.session);
});
function pick(a) {
  if (store.mailModal) store.mailModal.to = a;
  needAddr.value = false;
}
function send() {
  const to = store.mailModal ? (store.mailModal.to || "").trim() : "";
  if (!to) {
    needAddr.value = true;
    return;
  }
  needAddr.value = false;
  sendMailto();
}
</script>
