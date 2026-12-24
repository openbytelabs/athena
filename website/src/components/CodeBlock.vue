<template>
  <div class="code-block">
    <div class="code-head">
      <span class="code-lang"><Terminal :size="14" :stroke-width="2" /> {{ lang }}</span>
      <button class="code-copy" :class="{ 'is-copied': copied }" @click="copy" aria-label="Kodu kopyala">
        <Check v-if="copied" :size="13" :stroke-width="2.2" />
        <Copy v-else :size="13" :stroke-width="2" />
        <span aria-live="polite">{{ copied ? 'Kopyalandı' : 'Kopyala' }}</span>
      </button>
    </div>
    <pre class="code-body"><code v-text="code"></code></pre>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { Check, Copy, Terminal } from 'lucide-vue-next'

const props = defineProps({
  code: { type: String, required: true },
  lang: { type: String, default: 'terminal' }
})

const copied = ref(false)
let timer = null

function copy() {
  const done = () => {
    copied.value = true
    clearTimeout(timer)
    timer = setTimeout(() => {
      copied.value = false
    }, 2000)
  }
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(props.code).then(done).catch(done)
    return
  }
  done()
}
</script>
