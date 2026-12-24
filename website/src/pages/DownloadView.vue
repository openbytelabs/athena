<template>
  <section class="page-head">
    <div class="container">
      <h1>Athena'yı İndir</h1>
      <p>Sistemine uygun paketi indir ve birkaç adımda kur. Athena bilgisayarında çalışır, verilerin sende kalır.</p>
    </div>
  </section>

  <section class="container">
    <div class="os-tabs" role="group" aria-label="Platform filtresi">
      <button
        v-for="tab in tabs"
        :key="tab.id"
        class="os-tab"
        :class="{ 'is-active': selectedOs === tab.id }"
        :aria-pressed="selectedOs === tab.id"
        @click="selectedOs = tab.id"
      >
        <component :is="tab.icon" :size="16" :stroke-width="1.9" />
        <span>{{ tab.label }}</span>
      </button>
    </div>

    <div class="dl-grid">
      <article
        v-for="item in visiblePlatforms"
        :key="item.id"
        class="dl-card"
        :class="{ 'is-featured': item.id === detectedOs }"
      >
        <div class="dl-card-head">
          <div class="dl-card-title">
            <div class="card-icon card-icon-flush">
              <component :is="item.icon" :size="18" :stroke-width="1.9" />
            </div>
            <h2>{{ item.name }}</h2>
          </div>
          <span v-if="item.id === detectedOs" class="dl-badge">Önerilen</span>
        </div>

        <p class="dl-desc">{{ item.desc }}</p>

        <div class="dl-meta">
          <span v-for="file in item.files" :key="file.label">{{ file.filename }}</span>
        </div>

        <div class="dl-actions">
          <a
            v-for="(file, idx) in item.files"
            :key="file.filename"
            class="dl-btn"
            :class="{ 'is-primary': idx === 0 }"
            :href="file.href"
            target="_blank"
            rel="noopener noreferrer"
            @click="track(file.slug)"
          >
            <component :is="file.icon || IconDownload" :size="16" :stroke-width="2" />
            <span>{{ file.label }}</span>
          </a>
        </div>
      </article>
    </div>

    <div class="note-box">
      <div class="note-box-icon">
        <IconBrandGithub :size="20" :stroke-width="1.9" />
      </div>
      <div>
        <b>Kurulum Adımları</b>
        <p>
          Adım adım kurulum talimatları için <router-link class="note-link" to="/docs">Kurulum Rehberi</router-link> sayfasına bakabilir, kaynak kodunu <a class="note-link" href="https://github.com/openbytelabs/athena" target="_blank" rel="noopener noreferrer">github.com/openbytelabs/athena</a> üzerinden inceleyebilirsin.
        </p>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { IconBrandApple, IconBrandGithub, IconBrandLinux, IconBrandWindows, IconDownload, IconLayersSubtract } from '@tabler/icons-vue'

const selectedOs = ref('all')
const detectedOs = ref('macos')

const tabs = [
  { id: 'all', label: 'Tümü', icon: IconLayersSubtract },
  { id: 'macos', label: 'macOS', icon: IconBrandApple },
  { id: 'windows', label: 'Windows', icon: IconBrandWindows },
  { id: 'linux', label: 'Linux', icon: IconBrandLinux }
]

const platforms = [
  {
    id: 'macos',
    name: 'macOS',
    icon: IconBrandApple,
    desc: 'Apple Silicon ve Intel Mac bilgisayarlar için masaüstü uygulaması.',
    files: [
      { slug: 'macos-arm64', label: 'Apple Silicon', filename: 'Athena-macos-arm64.dmg', href: 'https://mega.nz/file/GH5TTCYL#jrH6I9WY34V0JYM4LOcJ6PdBL9GkLpFOp-gXcSXkQTs' },
      { slug: 'macos-amd64', label: 'Intel', filename: 'Athena-macos-amd64.dmg', href: 'https://mega.nz/file/WOBgVCTI#lXoNB4RjYjRsGQnhWR7n8vsQh9vARguAoGVEyop2DqA' }
    ]
  },
  {
    id: 'windows',
    name: 'Windows',
    icon: IconBrandWindows,
    desc: 'Windows 10 ve Windows 11 için taşınabilir arşiv. Arşivi çıkarıp Athena.exe dosyasını çalıştır.',
    files: [
      { slug: 'windows-amd64', label: 'Windows x64', filename: 'Athena-windows-amd64.zip', href: 'https://mega.nz/file/uKAxDB4L#VPLP4AekUXVrvkPs6tdMkh6AwaPMDUUImJ6qurNQ_Mg' }
    ]
  },
  {
    id: 'linux',
    name: 'Linux',
    icon: IconBrandLinux,
    desc: 'Debian ve Ubuntu tabanlı sistemler için x86-64 ve ARM64 kurulum paketleri.',
    files: [
      { slug: 'linux-amd64', label: 'Linux x64', filename: 'athena-linux-amd64.deb', href: 'https://mega.nz/file/KeJ2BRpR#QxoMdheGctVNSg9KeCzRJ3JELFMBR56YY-Aqq1J9gVs' },
      { slug: 'linux-arm64', label: 'Linux ARM64', filename: 'athena-linux-arm64.deb', href: 'https://mega.nz/file/mTJlFYaY#fTzW3wQNCyx3M7GIZKm54TfPVCmzV2p-3HfkgMKVDWo' }
    ]
  }
]

const visiblePlatforms = computed(() => {
  if (selectedOs.value === 'all') return platforms
  return platforms.filter(p => p.id === selectedOs.value)
})

let visitorId = null

function getVisitorId() {
  if (visitorId !== null) return visitorId
  try {
    visitorId = localStorage.getItem('athena-visitor') || ''
    if (!visitorId) {
      visitorId = crypto.randomUUID ? crypto.randomUUID() : Date.now().toString(36) + Math.random().toString(36).slice(2)
      localStorage.setItem('athena-visitor', visitorId)
    }
  } catch (error) {
    visitorId = ''
  }
  return visitorId
}

function sendTrack(payload) {
  const body = JSON.stringify(payload)
  if (navigator.sendBeacon) {
    const sent = navigator.sendBeacon('/api/downloads', new Blob([body], { type: 'application/json' }))
    if (sent) return
  }
  fetch('/api/downloads', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body,
    keepalive: true
  }).catch(() => {})
}

function track(slug) {
  if (!slug) return
  sendTrack({ slug, visitorId: getVisitorId() })
}

onMounted(() => {
  const ua = navigator.userAgent.toLowerCase()
  if (ua.includes('win')) detectedOs.value = 'windows'
  else if (ua.includes('linux')) detectedOs.value = 'linux'
  else detectedOs.value = 'macos'
})
</script>
