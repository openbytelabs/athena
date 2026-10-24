<template>
<div class="appr-list">
<div v-if="store.approvals.length === 0" class="appr-empty"><i class="fa-solid fa-check-double"></i> Bekleyen onay yok.</div>
<div v-for="a in store.approvals" :key="a.id" class="appr">
<span>{{ a.summary }} ({{ a.id }})</span>
<button class="btn btn-ok" @click="decide(a.id, 'approve')"><i class="fa-solid fa-check"></i> Onayla</button>
<button class="btn btn-no" @click="decide(a.id, 'deny')"><i class="fa-solid fa-xmark"></i> Reddet</button>
</div>
</div>
</template>
<script setup>
import { onMounted, onUnmounted } from "vue";
import { decideApproval, loadApprovals, pollRecent, store } from "../api.js";
let t1 = null;
let t2 = null;
function decide(id, d) { decideApproval(id, d); }
onMounted(() => {
  loadApprovals();
  pollRecent();
  t1 = setInterval(loadApprovals, 4000);
  t2 = setInterval(pollRecent, 4000);
});
onUnmounted(() => {
  clearInterval(t1);
  clearInterval(t2);
});
</script>
