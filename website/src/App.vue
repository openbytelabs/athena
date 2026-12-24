<template>
  <div class="site-shell">
    <a class="skip-link" href="#main">İçeriğe geç</a>

    <header class="nav-wrap">
      <div class="nav-bar">
        <router-link class="brand" to="/" @click="menuOpen = false">
          <img :src="logoUrl" alt="Project Athena" />
          <span>Project Athena</span>
        </router-link>

        <div class="nav-right">
          <nav class="nav-links" aria-label="Ana menü">
            <router-link class="nav-link" :class="{ 'is-active': route.path === '/' }" to="/">
              <span>Genel Bakış</span>
            </router-link>
            <router-link class="nav-link" :class="{ 'is-active': route.path === '/docs' }" to="/docs">
              <span>Kurulum</span>
            </router-link>
            <a class="nav-link" href="https://github.com/openbytelabs/athena" target="_blank" rel="noopener noreferrer">
              <IconBrandGithub :size="16" :stroke-width="1.9" />
              <span>GitHub</span>
            </a>
          </nav>

          <button
            class="theme-btn"
            @click="toggleTheme"
            :aria-label="theme === 'dark' ? 'Beyaz temaya geç' : 'Ultra siyah temaya geç'"
            :title="theme === 'dark' ? 'Beyaz temaya geç' : 'Ultra siyah temaya geç'"
          >
            <Sun v-if="theme === 'dark'" :size="16" :stroke-width="1.9" />
            <Moon v-else :size="16" :stroke-width="1.9" />
          </button>

          <router-link class="nav-cta" to="/download">
            <IconDownload :size="15" :stroke-width="2" />
            <span>İndir</span>
          </router-link>
        </div>

        <div class="mobile-actions">
          <button class="theme-btn" @click="toggleTheme" :aria-label="theme === 'dark' ? 'Beyaz temaya geç' : 'Ultra siyah temaya geç'">
            <Sun v-if="theme === 'dark'" :size="16" :stroke-width="1.9" />
            <Moon v-else :size="16" :stroke-width="1.9" />
          </button>
          <button class="mobile-btn" @click="menuOpen = !menuOpen" :aria-label="menuOpen ? 'Menüyü kapat' : 'Menüyü aç'" :aria-expanded="menuOpen" aria-controls="mobile-drawer">
            <IconX v-if="menuOpen" :size="18" :stroke-width="2" />
            <IconMenu2 v-else :size="18" :stroke-width="2" />
          </button>
        </div>
      </div>

      <transition name="drawer">
        <div v-if="menuOpen" id="mobile-drawer" class="mobile-drawer">
          <router-link class="nav-link" :class="{ 'is-active': route.path === '/' }" to="/" @click="menuOpen = false">
            <IconHome :size="16" :stroke-width="1.9" />
            <span>Genel Bakış</span>
          </router-link>
          <router-link class="nav-link" :class="{ 'is-active': route.path === '/docs' }" to="/docs" @click="menuOpen = false">
            <IconBook :size="16" :stroke-width="1.9" />
            <span>Kurulum</span>
          </router-link>
          <router-link class="nav-link" :class="{ 'is-active': route.path === '/download' }" to="/download" @click="menuOpen = false">
            <IconDownload :size="16" :stroke-width="1.9" />
            <span>İndir</span>
          </router-link>
          <a class="nav-link" href="https://github.com/openbytelabs/athena" target="_blank" rel="noopener noreferrer" @click="menuOpen = false">
            <IconBrandGithub :size="16" :stroke-width="1.9" />
            <span>GitHub</span>
          </a>
        </div>
      </transition>
    </header>

    <main class="site-main" id="main">
      <router-view />
    </main>

    <footer class="site-footer">
      <div class="container footer-top">
        <div class="footer-brand">
          <img :src="logoUrl" alt="" aria-hidden="true" />
          <div>
            <b>Project Athena</b>
            <p>Bilgisayarında çalışan, bilgilerini yanında tutan kişisel asistan.</p>
          </div>
        </div>

        <div class="footer-cols">
          <div class="footer-col">
            <span>Ürün</span>
            <router-link to="/">Genel Bakış</router-link>
            <router-link to="/download">İndir</router-link>
            <router-link to="/docs">Kurulum Rehberi</router-link>
          </div>
          <div class="footer-col">
            <span>Kaynak</span>
            <a href="https://github.com/openbytelabs/athena" target="_blank" rel="noopener noreferrer">GitHub</a>
            <a href="https://github.com/openbytelabs/athena/releases" target="_blank" rel="noopener noreferrer">Sürümler</a>
            <a href="https://github.com/openbytelabs/athena/issues" target="_blank" rel="noopener noreferrer">Sorun Bildir</a>
          </div>
          <div class="footer-col">
            <span>Yasal</span>
            <router-link to="/privacy">Gizlilik ve Güvenlik</router-link>
            <router-link to="/terms">Kullanım Koşulları</router-link>
            <a href="https://github.com/openbytelabs/athena/blob/main/LICENSE" target="_blank" rel="noopener noreferrer">Lisans</a>
          </div>
        </div>
      </div>

      <div class="container footer-inner">
        <span>© {{ year }} Project Athena</span>
      </div>
    </footer>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { Moon, Sun } from 'lucide-vue-next'
import { IconBook, IconBrandGithub, IconDownload, IconHome, IconMenu2, IconX } from '@tabler/icons-vue'
import logoUrl from './assets/athena-logo.png'

const route = useRoute()
const menuOpen = ref(false)
const theme = ref('dark')
const year = new Date().getFullYear()

function updateThemeColor(next) {
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) meta.setAttribute('content', next === 'dark' ? '#000000' : '#ffffff')
}

function applyTheme(next) {
  theme.value = next
  document.documentElement.setAttribute('data-theme', next)
  updateThemeColor(next)
  try {
    localStorage.setItem('athena-theme', next)
  } catch (e) {
    return
  }
}

function toggleTheme() {
  applyTheme(theme.value === 'dark' ? 'light' : 'dark')
}

onMounted(() => {
  let saved = document.documentElement.getAttribute('data-theme')
  if (saved !== 'light' && saved !== 'dark') {
    saved = 'dark'
    try {
      const stored = localStorage.getItem('athena-theme')
      if (stored === 'light' || stored === 'dark') saved = stored
    } catch (e) {
      saved = 'dark'
    }
  }
  applyTheme(saved)
})
</script>
