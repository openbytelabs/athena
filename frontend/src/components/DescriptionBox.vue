<template>
<div v-if="visible" class="mail-overlay" @click.self="closeDesc">
<div class="mail-card glass">
<div class="mail-head">
<div>
<h2 class="mail-title"><i class="fa-solid fa-file-lines"></i> {{ store.descModal.title || "Açıklama" }}</h2>
<p class="mail-sub">Bu sohbete özel hazırlandı</p>
</div>
<button class="sess-del" @click="closeDesc" aria-label="Kapat"><i class="fa-solid fa-xmark"></i></button>
</div>
<div v-if="store.descModal.topic" class="desc-topic">{{ store.descModal.topic }}</div>
<div class="desc-text">{{ store.descModal.text }}</div>
<div class="row mail-actions">
<button class="btn btn-primary" @click="copyDescTextLocal"><i class="fa-solid fa-copy"></i> Kopyala</button>
<button class="btn" @click="closeDesc">Kapat</button>
</div>
<div v-if="copied" class="side-note">Panoya kopyalandı.</div>
</div>
</div>
</template>
<script setup>
import { computed, ref } from "vue";
import { closeDesc, copyDescText, store } from "../api.js";
const copied = ref(false);
const visible = computed(() => {
  const d = store.descModal;
  return !!(d && d.open && d.session === store.session);
});
function copyDescTextLocal() {
  copyDescText();
  copied.value = true;
  setTimeout(() => { copied.value = false; }, 2000);
}
</script>
