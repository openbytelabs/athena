<template>
<div ref="host" class="orb-host" :data-phase="phase">
<canvas ref="canvas"></canvas>
</div>
</template>
<script setup>
import { onMounted, onUnmounted, ref, watch } from "vue";
import { getLevels } from "../audio.js";
import { createOrb } from "../orb.js";
const props = defineProps({ phase: { type: String, default: "idle" } });
const host = ref(null);
const canvas = ref(null);
let engine = null;
function onEnter() {
  if (engine) engine.setHover(true);
}
function onLeave() {
  if (engine) engine.setHover(false);
}
function onMove(e) {
  if (!engine || !host.value) return;
  const r = host.value.getBoundingClientRect();
  if (r.width <= 0 || r.height <= 0) return;
  const nx = ((e.clientX - r.left) / r.width) * 2 - 1;
  const ny = ((e.clientY - r.top) / r.height) * 2 - 1;
  engine.setTilt(nx, ny);
}
watch(() => props.phase, (p) => {
  if (engine) engine.setPhase(p);
});
onMounted(() => {
  engine = createOrb(canvas.value, { levels: getLevels });
  engine.setPhase(props.phase);
  if (host.value) {
    host.value.addEventListener("pointerenter", onEnter);
    host.value.addEventListener("pointerleave", onLeave);
    host.value.addEventListener("pointermove", onMove);
  }
});
onUnmounted(() => {
  if (host.value) {
    host.value.removeEventListener("pointerenter", onEnter);
    host.value.removeEventListener("pointerleave", onLeave);
    host.value.removeEventListener("pointermove", onMove);
  }
  if (engine) engine.dispose();
});
function pulse() {
  if (engine) engine.pulse(1);
}
defineExpose({ pulse });
</script>
