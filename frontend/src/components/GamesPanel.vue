<template>
<div class="panel set-panel games-panel">
  <div class="panel-head">
    <div>
      <h1 class="panel-title"><i class="fa-solid fa-gamepad"></i> Oyunlar</h1>
      <p class="panel-sub">Steam ve Epic Games kurulumu kontrol edilir, kuruluysa oyun kütüphanen listelenir.</p>
    </div>
    <div class="row">
      <button class="tbtn" :disabled="store.gamesLoading" @click="refresh"><i class="fa-solid" :class="store.gamesLoading ? 'fa-spinner fa-spin' : 'fa-rotate-right'"></i> Yenile</button>
    </div>
  </div>
  <div class="games-stores">
    <div v-for="s in stores" :key="s.id" class="game-store" :class="{ 'is-active': s.id === store.gamesStore }" role="button" tabindex="0" @click="select(s.id)" @keydown.enter.prevent="select(s.id)" @keydown.space.prevent="select(s.id)">
      <span class="gs-icon" :class="'gs-' + s.id"><i :class="s.icon"></i></span>
      <span class="gs-text">
        <b>{{ s.label }}</b>
        <small>{{ statusText(s.id) }}</small>
      </span>
      <span class="gs-badge" :class="badgeClass(s.id)">
        <i :class="badgeIcon(s.id)"></i>
        {{ badgeText(s.id) }}
      </span>
    </div>
  </div>
  <div v-if="store.gamesStatus && storeStatusFor(store.gamesStore) && !storeStatusFor(store.gamesStore).installed" class="games-empty">
    <div class="ge-art"><i :class="metaFor(store.gamesStore).icon"></i></div>
    <b>{{ metaFor(store.gamesStore).label }} bu bilgisayarda kurulu değil</b>
    <p>{{ metaFor(store.gamesStore).label }} yükleyip oyunlarını indirdiğinde kütüphanen burada otomatik olarak görünür.</p>
    <a class="btn" :href="metaFor(store.gamesStore).site" target="_blank" rel="noreferrer noopener"><i class="fa-solid fa-arrow-up-right-from-square"></i> {{ metaFor(store.gamesStore).label }} indirme sayfası</a>
  </div>
  <template v-else>
    <div v-if="store.gamesLoading && !store.games.length" class="games-grid games-skeleton" aria-hidden="true">
      <div v-for="n in 8" :key="n" class="game-card is-skeleton">
        <div class="gc-cover"></div>
        <div class="gc-body"><div class="gc-line"></div></div>
      </div>
    </div>
    <div v-else-if="!store.games.length" class="games-empty">
      <div class="ge-art"><i class="fa-solid fa-box-open"></i></div>
      <b>Kütüphane boş</b>
      <p>{{ metaFor(store.gamesStore).label }} hesabında yüklü oyun görünmüyor. Yüklü oyunu burada görmek için mağazadan yükleyip Yenile'ye bas.</p>
    </div>
    <div v-else class="games-grid">
      <article v-for="g in store.games" :key="gameKey(g)" class="game-card">
        <div class="gc-cover">
          <img v-if="!failed[gameKey(g)] && coverSrc(g)" :src="coverSrc(g)" :alt="g.title" loading="lazy" @error="coverFailed($event, g)" />
          <span v-else class="gc-fallback" :class="'gf-' + g.store"><b>{{ initial(g.title) }}</b><small>Logo bulunamadı</small></span>
        </div>
        <div class="gc-body">
          <h3 class="gc-name" :title="g.title">{{ g.title }}</h3>
          <button class="gc-open" :class="{ 'is-busy': store.gamesLaunching === gameKey(g), 'is-off': !g.id }" :disabled="!g.id || store.gamesLaunching === gameKey(g)" @click="launch(g)">
            <i class="fa-solid" :class="store.gamesLaunching === gameKey(g) ? 'fa-spinner fa-spin' : 'fa-play'"></i>
            {{ store.gamesLaunching === gameKey(g) ? "Açılıyor..." : g.id ? "Uygulamayı Aç" : "Kütüphane dışı" }}
          </button>
        </div>
      </article>
    </div>
  </template>
</div>
</template>
<script setup>
import { onMounted, reactive } from "vue";
import { launchGame, loadGames, loadGamesStatus, store } from "../api.js";

const stores = [
  { id: "steam", label: "Steam", icon: "fa-brands fa-steam", site: "https://store.steampowered.com/about/" },
  { id: "epic", label: "Epic Games", icon: "fa-solid fa-gamepad", site: "https://store.epicgames.com/download" }
];
const failed = reactive({});
function gameKey(g) {
  return g.store + ":" + (g.id || g.title || Math.random());
}
function metaFor(id) {
  return stores.find((s) => s.id === id) || stores[0];
}
function storeStatusFor(id) {
  if (!store.gamesStatus) return null;
  return store.gamesStatus[id] || null;
}
function statusText(id) {
  const s = storeStatusFor(id);
  if (!store.gamesStatus) return "Kontrol ediliyor...";
  if (s && s.hint) return s.hint;
  return s && s.installed ? "Kurulum algılandı" : "Bilgisayarda bulunamadı";
}
function badgeClass(id) {
  if (!store.gamesStatus) return "is-wait";
  const s = storeStatusFor(id);
  return s && s.installed ? "is-on" : "is-off";
}
function badgeIcon(id) {
  if (!store.gamesStatus) return "fa-solid fa-circle-half-stroke";
  const s = storeStatusFor(id);
  return s && s.installed ? "fa-solid fa-circle-check" : "fa-regular fa-circle-xmark";
}
function badgeText(id) {
  if (!store.gamesStatus) return "Kontrol ediliyor";
  const s = storeStatusFor(id);
  return s && s.installed ? "Kurulu" : "Kurulu değil";
}
function initial(title) {
  const t = (title || "").trim();
  return t ? t[0].toLocaleUpperCase("tr-TR") : "?";
}
function coverSrc(g) {
  if (g.cover_url) return g.cover_url;
  if (g.store === "steam" && g.id) return "https://cdn.cloudflare.steamstatic.com/steam/apps/" + g.id + "/header.jpg";
  return "";
}
function coverFailed(e, g) {
  const key = gameKey(g);
  if (g.store === "steam" && g.id && !failed[key + ":alt"]) {
    failed[key + ":alt"] = true;
    e.target.src = "https://cdn.cloudflare.steamstatic.com/steam/apps/" + g.id + "/library_600x900.jpg";
    return;
  }
  failed[key] = true;
}
async function select(id) {
  if (store.gamesStore === id && store.games.length) return;
  store.gamesStore = id;
  store.games = [];
  await loadGames(id);
}
onMounted(async () => {
  if (!store.gamesStatus) await loadGamesStatus();
  if (!store.games.length && !store.gamesLoading) await loadGames(store.gamesStore);
});
async function refresh() {
  await loadGamesStatus();
  store.games = [];
  await loadGames(store.gamesStore);
}
async function launch(g) {
  if (!g.id || store.gamesLaunching) return;
  store.gamesLaunching = gameKey(g);
  const ok = await launchGame(g.store, g.id);
  store.gamesLaunching = "";
  if (!ok) loadGamesStatus();
}
</script>
