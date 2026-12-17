<template>
<div class="shell" :data-phase="store.phase">
<main class="shell-main">
<div v-if="store.view === 'home'" class="home">
<div class="home-deck" :class="{ 'has-left': leftWidgets.length, 'has-right': rightWidgets.length }">
<template v-for="side in widgetSides" :key="side">
<aside v-if="widgetsFor(side).length" class="home-widgets" :class="'home-widgets-' + side">
<section class="hcard widget-rack">
<div class="rack-head">
<div>
<span class="rack-kicker">{{ side === "left" ? "Sol panel" : "Sağ panel" }}</span>
<h2>Kutucuklar</h2>
</div>
<span class="rack-count">{{ ("0" + widgetsFor(side).length).slice(-2) }}</span>
</div>
<div v-for="(w, i) in widgetsFor(side)" :key="w.id" class="rack-item">
<div class="rack-item-head">
<span class="rack-num">{{ ("0" + (i + 1)).slice(-2) }}</span>
<h3><i :class="widgetIcon(w.type)"></i> {{ w.title }}</h3>
<span class="head-right"><span v-if="w.type === 'system'" class="live-dot" title="Canlı"></span><button class="sess-del" @click="moveWidget(w, side === 'left' ? 'right' : 'left')" :title="side === 'left' ? 'Sağ tarafa taşı' : 'Sol tarafa taşı'"><i :class="side === 'left' ? 'fa-solid fa-arrow-right' : 'fa-solid fa-arrow-left'"></i></button><button class="sess-del" @click="delWidget(w.id)" title="Kaldır"><i class="fa-solid fa-xmark"></i></button></span>
</div>
<div v-if="w.type === 'system'" class="widget-body">
<div class="sys-row"><i class="fa-solid fa-computer"></i><span class="sys-label">{{ cpuText }}</span><span class="sys-pct">%{{ pct(store.system.cpu_usage) }}</span></div>
<div class="bar live"><span :style="{ width: pct(store.system.cpu_usage) + '%' }"></span></div>
<div class="sys-row"><i class="fa-solid fa-memory"></i><span class="sys-label">{{ ramText }}</span><span class="sys-pct">%{{ pct(store.system.ram_percent) }}</span></div>
<div class="bar live"><span :style="{ width: pct(store.system.ram_percent) + '%' }"></span></div>
<div class="sys-row"><i class="fa-solid fa-hard-drive"></i><span class="sys-label">{{ diskText }}</span><span class="sys-pct">%{{ pct(store.system.disk_percent) }}</span></div>
<div class="bar live"><span :style="{ width: pct(store.system.disk_percent) + '%' }"></span></div>
</div>
<div v-if="w.type === 'weather'" class="widget-body">
<div v-if="widgetData[w.id] && widgetData[w.id].locating" class="side-note"><i class="fa-solid fa-location-crosshairs"></i> Konum alınıyor...</div>
<div v-else-if="widgetData[w.id] && widgetData[w.id].text" class="weather-text">{{ widgetData[w.id].text }}</div>
<div v-else-if="widgetData[w.id] && widgetData[w.id].error" class="w-err">{{ widgetData[w.id].error }}</div>
<div v-else class="side-note">Yükleniyor...</div>
<div class="row">
<button class="tbtn" @click="useLocation(w)"><i class="fa-solid fa-location-crosshairs"></i> Konumumu kullan</button>
<button class="tbtn" @click="refreshWidget(w)"><i class="fa-solid fa-rotate-right"></i> Yenile</button>
</div>
</div>
<div v-if="w.type === 'dir'" class="widget-body">
<div v-if="!widgetData[w.id]" class="side-note">Yükleniyor...</div>
<div v-else class="dir-text">{{ widgetData[w.id].listing }}</div>
<button class="tbtn" @click="refreshWidget(w)"><i class="fa-solid fa-rotate-right"></i> Yenile</button>
</div>
<div v-if="w.type === 'clock'" class="widget-body">
<div class="clock-text">{{ clock }}</div>
<div class="clock-date">{{ clockDate }}</div>
</div>
<div v-if="w.type === 'notes'" class="widget-body">
<div v-if="!store.memory.length" class="side-note">Kayıtlı bilgi yok.</div>
<div v-for="m in store.memory.slice(0, 6)" :key="m.id" class="mem-row"><span>{{ m.text }}</span></div>
</div>
<div v-if="w.type === 'calendar'" class="widget-body">
<div v-if="!upcomingEvents.length" class="side-note">Yaklaşan etkinlik yok.</div>
<div v-for="e in upcomingEvents.slice(0, 5)" :key="e.id" class="cal-row"><span class="cal-date">{{ fmtEv(e.at) }}</span><span class="cal-title">{{ e.title }}</span></div>
</div>
</div>
</section>
</aside>
</template>
<div class="home-stage">
<div class="orb-center">
<button class="home-orb-btn" @click="orbClick" :aria-label="store.recording ? 'Durdur' : 'Konuş'">
<AthenaOrb ref="orbRef" :phase="store.phase" />
</button>
<div class="status-line" :class="statusClass">
<span class="status-dot"></span>
<span>{{ statusLabel }}</span>
</div>
<VoiceBar ref="voiceRef" />
</div>
<div class="stage-chat">
<ChatPanel />
</div>
</div>
</div>
</div>
<div v-if="store.view === 'chat'" class="panel">
<div class="panel-head">
<div>
<h1 class="panel-title">Sohbet</h1>
<p class="panel-sub">Yaz ya da mikrofona basıp konuş.</p>
</div>
<VoiceBar ref="voiceRef" />
</div>
<ChatPanel />
</div>
<div v-if="store.view === 'approvals'" class="panel">
<div class="panel-head">
<div>
<h1 class="panel-title">Onaylar</h1>
<p class="panel-sub">Asistanın senin adına işlem yapmadan önce sorduğu adımlar.</p>
</div>
</div>
<ApprovalPanel />
<div style="height:16px"></div>
<ChatPanel />
</div>
<div v-if="store.view === 'games'" class="shell-view">
<GamesPanel />
</div>
<div v-if="store.view === 'control'" class="shell-view">
<ControlPanel />
</div>
<div v-if="store.view === 'settings'" class="shell-view">
<SettingsBar />
</div>
</main>
<div class="top-right">
<button class="pill-btn approve-btn" @click="go('approvals')"><i class="fa-solid fa-check-double"></i> Onaylar{{ pendingCount ? " (" + pendingCount + ")" : "" }}</button>
<span v-if="platformLabel" class="pill-btn os-btn" :title="platformTitle"><i :class="platformIcon"></i> {{ platformLabel }}</span>
<button class="icon-btn" @click="menuOpen = !menuOpen" aria-label="Menü"><i :class="menuOpen ? 'fa-solid fa-xmark' : 'fa-solid fa-bars'"></i></button>
</div>
<aside class="side-panel" :class="{ 'is-open': menuOpen }">
<div class="sp-brand">
<span class="sp-logo"><img :src="logoUrl" alt="" /><span class="sp-name">{{ store.project }}</span></span>
<button class="sp-close" @click="menuOpen = false" aria-label="Kapat"><i class="fa-solid fa-xmark"></i></button>
</div>
<div class="side-panel-body">
<button class="sp-item" @click="lockNow"><i class="fa-solid fa-lock"></i> Kilitle</button>
<button class="sp-item" @click="startNew"><i class="fa-solid fa-pen"></i> Yeni Sohbet</button>
<button class="sp-item" @click="searchOpen = !searchOpen"><i class="fa-solid fa-magnifying-glass"></i> Ara</button>
<input v-if="searchOpen" v-model="query" class="sp-search" placeholder="Sohbet ve klasör ara..." autocomplete="off" />
<div class="sp-sec-head"><span>Klasörler</span><button class="sess-del" @click="addingFolder = !addingFolder" title="Klasör ekle"><i class="fa-solid fa-plus"></i></button></div>
<div v-if="addingFolder" class="fold-add">
<input v-model="folderName" placeholder="Klasör adı" @keyup.enter="saveFolder" autocomplete="off" />
<button class="tbtn" @click="saveFolder"><i class="fa-solid fa-check"></i></button>
</div>
<div v-for="f in filteredFolders" :key="f.id" class="fold-block">
<div class="fold-row">
<button class="fold-head" @click="openFold = openFold === f.id ? null : f.id">
<i :class="openFold === f.id ? 'fa-solid fa-chevron-down' : 'fa-solid fa-chevron-right'"></i>
<i class="fa-solid fa-folder"></i>
<span>{{ f.name }}</span>
<small>{{ folderSessions(f.id).length }}</small>
</button>
<button class="sess-del" @click="delFolder(f.id)" title="Klasörü sil"><i class="fa-solid fa-trash"></i></button>
</div>
<div v-if="openFold === f.id" class="fold-items">
<div v-if="!folderSessions(f.id).length" class="side-note">Boş klasör.</div>
<button v-for="s in folderSessions(f.id)" :key="s.id" class="sess-row" :class="{ 'is-active': store.session === s.id }" @click="openSess(s.id)">
<span class="sess-text"><b>{{ s.title }}</b><small>{{ fmtTime(s.updated_at) }}</small></span>
<span class="sess-del" @click.stop="delSess(s.id)"><i class="fa-solid fa-xmark"></i></span>
</button>
</div>
</div>
<div class="sp-sec-head"><span>Sohbetler</span><button class="sess-del" @click="collapseSessions = !collapseSessions" title="Daralt/Genişlet"><i class="fa-solid fa-ellipsis"></i></button></div>
<div v-if="!collapseSessions">
<div v-if="!filteredUngrouped.length" class="side-note">Kayıtlı sohbet yok.</div>
<div v-for="s in filteredUngrouped" :key="s.id" class="sess-row" :class="{ 'is-active': store.session === s.id }" @click="openSess(s.id)">
<span class="sess-text"><b>{{ s.title }}</b><small>{{ fmtTime(s.updated_at) }}</small></span>
<span class="sess-del" @click.stop="picker = picker === s.id ? null : s.id" title="Klasöre taşı"><i class="fa-solid fa-folder"></i></span>
<span class="sess-del" @click.stop="delSess(s.id)" title="Sil"><i class="fa-solid fa-xmark"></i></span>
</div>
<div v-if="picker" class="picker">
<div class="picker-title">Hangi klasöre?</div>
<button class="picker-item" @click="moveSess(picker, '')"><i class="fa-solid fa-folder-open"></i> Klasörsüz</button>
<button v-for="f in store.folders" :key="f.id" class="picker-item" @click="moveSess(picker, f.id)"><i class="fa-solid fa-folder"></i> {{ f.name }}</button>
</div>
</div>
</div>
<div class="sp-views">
<button v-for="v in views" :key="v.id" :class="{ 'is-active': navActive(v) }" @click="navGo(v)" :title="v.name"><i :class="v.icon"></i><small>{{ v.short }}</small></button>
</div>
</aside>
<div class="edge-line" :class="{ 'is-live': live }"></div>
<Gate v-if="store.gate !== 'open'" />
<MailBox />
<DescriptionBox />
<div class="boot-splash" :class="{ 'is-done': store.booted }">
<div class="boot-content">
<div class="boot-logo"><img :src="logoUrl" :alt="store.project" /></div>
<div class="boot-mark">{{ store.project }}</div>
<div class="boot-bar"><span></span></div>
<div class="boot-text">{{ store.connected ? "Bağlantı hazır" : "Sunucuya bağlanılıyor..." }}</div>
</div>
</div>
</div>
</template>
<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { checkHealth, deleteFolder, deleteSession, deleteWidget, fetchDir, fetchWeather, fetchWeatherCoords, loadApprovals, loadEvents, loadFolders, loadKeys, loadMemory, loadPlatform, loadProviders, loadSessions, loadSystem, loadWidgets, newSession, openSession, probeAuth, lockApp, setView, store, updateWidget, addFolder, setSessionFolder } from "./api.js";
import { startClapListener, stopClapListener } from "./clap.js";
import ApprovalPanel from "./components/ApprovalPanel.vue";
import AthenaOrb from "./components/AthenaOrb.vue";
import ChatPanel from "./components/ChatPanel.vue";
import ControlPanel from "./components/ControlPanel.vue";
import DescriptionBox from "./components/DescriptionBox.vue";
import Gate from "./components/Gate.vue";
import GamesPanel from "./components/GamesPanel.vue";
import MailBox from "./components/MailBox.vue";
import SettingsBar from "./components/SettingsBar.vue";
import VoiceBar from "./components/VoiceBar.vue";
import logoUrl from "../athena-logo.png";
const orbRef = ref(null);
const voiceRef = ref(null);
const menuOpen = ref(false);
const views = [
  { id: "home", view: "home", name: "Ev", short: "Ev", icon: "fa-solid fa-house" },
  { id: "chat", view: "chat", name: "Sohbet", short: "Sohbet", icon: "fa-solid fa-message" },
  { id: "approvals", view: "approvals", name: "Onaylar", short: "Onay", icon: "fa-solid fa-check" },
  { id: "settings", view: "settings", name: "Ayarlar", short: "Ayar", icon: "fa-solid fa-gear" },
  { id: "takvim", view: "settings", tab: "takvim", name: "Takvim", short: "Takvim", icon: "fa-solid fa-calendar-days" },
  { id: "notlar", view: "settings", tab: "hafiza", name: "Notlar", short: "Not", icon: "fa-solid fa-note-sticky" },
  { id: "calisma", view: "settings", tab: "kutucuk", name: "Çalışma Alanı", short: "Alan", icon: "fa-solid fa-table-cells-large" },
  { id: "oyunlar", view: "games", name: "Oyunlar", short: "Oyun", icon: "fa-solid fa-gamepad" },
  { id: "kontrol", view: "control", name: "Kontrol", short: "Kontrol", icon: "fa-solid fa-sliders" }
];
const widgetSides = ["left", "right"];
const leftWidgets = computed(() => store.widgets.filter((w) => (w.side || "left") !== "right"));
const rightWidgets = computed(() => store.widgets.filter((w) => (w.side || "left") === "right"));
function widgetsFor(side) {
  return side === "right" ? rightWidgets.value : leftWidgets.value;
}
function navActive(v) {
  if (v.tab) return store.view === "settings" && store.settingsTab === v.tab;
  if (v.id === "settings") return store.view === "settings" && store.settingsTab !== "takvim" && store.settingsTab !== "hafiza" && store.settingsTab !== "kutucuk";
  return store.view === v.view;
}
function applyTitle() {
  if (store.view === "settings" && store.settingsTab && store.settingsTab !== "genel") {
    const v = views.find((x) => x.tab === store.settingsTab);
    document.title = (v ? v.name : "Ayarlar") + " · " + store.project;
    return;
  }
  const labels = { home: store.project, chat: "Sohbet · " + store.project, approvals: "Onaylar · " + store.project, settings: "Ayarlar · " + store.project, games: "Oyunlar · " + store.project, control: "Kontrol · " + store.project };
  document.title = labels[store.view] || store.project;
}
function navGo(v) {
  if (!v.tab) {
    if (v.id === "settings") store.settingsTab = "genel";
    go(v.view);
    return;
  }
  store.settingsTab = v.tab;
  setView("settings");
  menuOpen.value = false;
  applyTitle();
}
const widgetData = ref({});
const clock = ref("");
const clockDate = ref("");
const searchOpen = ref(false);
const query = ref("");
const addingFolder = ref(false);
const folderName = ref("");
const openFold = ref(null);
const picker = ref(null);
const collapseSessions = ref(false);
function matches(s) {
  const q = query.value.trim().toLowerCase();
  if (!q) return true;
  return (s.title || "").toLowerCase().includes(q);
}
const filteredFolders = computed(() => {
  const q = query.value.trim().toLowerCase();
  if (!q) return store.folders;
  return store.folders.filter((f) => f.name.toLowerCase().includes(q) || folderSessions(f.id).some((s) => matches(s)));
});
const filteredUngrouped = computed(() => {
  return store.sessions.filter((s) => !s.folder && matches(s));
});
function folderSessions(fid) {
  return store.sessions.filter((s) => s.folder === fid && matches(s));
}
async function saveFolder() {
  const out = await addFolder(folderName.value);
  if (out) {
    folderName.value = "";
    addingFolder.value = false;
  }
}
function delFolder(id) { deleteFolder(id); }
function moveSess(sid, fid) {
  picker.value = null;
  setSessionFolder(sid, fid);
}
function widgetIcon(t) {
  if (t === "weather") return "fa-solid fa-cloud-sun";
  if (t === "dir") return "fa-solid fa-folder-open";
  if (t === "clock") return "fa-regular fa-clock";
  if (t === "notes") return "fa-solid fa-brain";
  if (t === "calendar") return "fa-solid fa-calendar-days";
  return "fa-solid fa-microchip";
}
function tickClock() {
  const d = new Date();
  const p = (n) => (n < 10 ? "0" + n : "" + n);
  clock.value = p(d.getHours()) + ":" + p(d.getMinutes()) + ":" + p(d.getSeconds());
  clockDate.value = p(d.getDate()) + "." + p(d.getMonth() + 1) + "." + d.getFullYear();
}
async function refreshWidget(w) {
  if (w.type === "weather") {
    if (w.config && w.config.lat && w.config.lon) {
      const d = await fetchWeatherCoords(w.config.lat, w.config.lon);
      if (d) widgetData.value[w.id] = d;
    } else if (w.config && w.config.city) {
      const d = await fetchWeather(w.config.city);
      if (d) widgetData.value[w.id] = d;
    }
  } else if (w.type === "dir") {
    const d = await fetchDir(w.config && w.config.path ? w.config.path : "");
    if (d) widgetData.value[w.id] = d;
  }
}
function useLocation(w) {
  if (!navigator.geolocation) {
    widgetData.value[w.id] = { error: "Tarayıcı konum vermiyor." };
    return;
  }
  widgetData.value[w.id] = { locating: true };
  navigator.geolocation.getCurrentPosition(async (pos) => {
    const lat = String(pos.coords.latitude.toFixed(4));
    const lon = String(pos.coords.longitude.toFixed(4));
    const d = await fetchWeatherCoords(lat, lon);
    if (d && d.text) {
      widgetData.value[w.id] = d;
      updateWidget(w.id, { config: { lat: lat, lon: lon } });
    } else {
      widgetData.value[w.id] = { error: "Konum havası alınamadı." };
    }
  }, () => {
    widgetData.value[w.id] = { error: "Konum izni verilmedi." };
  }, { timeout: 10000 });
}
function loadWidgetData() {
  store.widgets.forEach((w) => {
    if ((w.type === "weather" || w.type === "dir") && !widgetData.value[w.id]) refreshWidget(w);
  });
}
function delWidget(id) {
  delete widgetData.value[id];
  deleteWidget(id);
}
function moveWidget(w, side) {
  updateWidget(w.id, { side: side });
}
function pct(v) {
  const n = Number(v);
  if (!Number.isFinite(n)) return 0;
  return Math.max(0, Math.min(100, Math.round(n)));
}
function gb(v) {
  const n = Number(v);
  if (!Number.isFinite(n)) return "—";
  return n.toFixed(1) + " GB";
}
const cpuText = computed(() => {
  const s = store.system || {};
  const model = (s.cpu_model || "İşlemci").toString().split("@")[0].trim();
  return model + (s.cpu_cores ? " · " + s.cpu_cores + " çekirdek" : "");
});
const ramText = computed(() => {
  const s = store.system || {};
  if (!Number.isFinite(Number(s.ram_used_gb))) return "Bellek bilgisi yok";
  return "Bellek " + gb(s.ram_used_gb) + " / " + gb(s.ram_total_gb);
});
const diskText = computed(() => {
  const s = store.system || {};
  if (!Number.isFinite(Number(s.disk_free_gb))) return "Disk bilgisi yok";
  return "Boş alan " + gb(s.disk_free_gb) + " / " + gb(s.disk_total_gb);
});
const pendingCount = computed(() => store.approvals.length);
const platformLabel = computed(() => {
  const p = store.platform || {};
  return p.label || p.os || "";
});
const platformIcon = computed(() => {
  const os = ((store.platform || {}).os || "").toLowerCase();
  if (os === "windows") return "fa-brands fa-windows";
  if (os === "linux") return "fa-brands fa-linux";
  if (os === "darwin") return "fa-brands fa-apple";
  return "fa-solid fa-computer";
});
const platformTitle = computed(() => {
  const p = store.platform || {};
  let t = (p.label || p.os || "Bilinmiyor") + " · " + (p.arch || "");
  if (p.shell) t += " · " + p.shell;
  if (p.desktop) t += " · " + p.desktop;
  if (p.unsupported && p.unsupported.length) t += " · desteklenmeyen: " + p.unsupported.join(", ");
  return t;
});
const upcomingEvents = computed(() => store.events.slice(0, 20));
function fmtEv(ts) {
  const d = new Date(ts * 1000);
  const p = (n) => (n < 10 ? "0" + n : "" + n);
  const months = ["Oca", "Şub", "Mar", "Nis", "May", "Haz", "Tem", "Ağu", "Eyl", "Eki", "Kas", "Ara"];
  return d.getDate() + " " + months[d.getMonth()] + " " + p(d.getHours()) + ":" + p(d.getMinutes());
}
const live = computed(() => store.phase === "listening" || store.phase === "speaking" || store.phase === "thinking");
const statusLabel = computed(() => {
  if (store.recording) return "Dinliyorum — " + store.seconds + " sn";
  if (store.phase === "thinking") return "Yanıt hazırlanıyor...";
  if (store.phase === "speaking") return "Yanıt seslendiriliyor...";
  if (store.status) return store.status;
  if (!store.connected) return "Sunucuya bağlanılamadı";
  return "Hazırım";
});
const statusClass = computed(() => {
  if (store.recording) return "is-listening";
  if (store.phase === "thinking") return "is-thinking";
  if (store.phase === "speaking") return "is-speaking";
  if (store.phase === "error" || !store.connected) return "is-error";
  return "";
});
function fmtTime(ts) {
  if (!ts) return "";
  const d = new Date(ts * 1000);
  const now = new Date();
  const p = (n) => (n < 10 ? "0" + n : "" + n);
  if (d.toDateString() === now.toDateString()) return p(d.getHours()) + ":" + p(d.getMinutes());
  return p(d.getDate()) + "." + p(d.getMonth() + 1) + " " + p(d.getHours()) + ":" + p(d.getMinutes());
}
function go(v) {
  setView(v);
  menuOpen.value = false;
  applyTitle();
}
function lockNow() { lockApp(); menuOpen.value = false; }
function startNew() { newSession(); setView("home"); menuOpen.value = false; }
function openSess(id) { openSession(id); setView("home"); menuOpen.value = false; }
function delSess(id) { deleteSession(id); }
function orbClick() {
  if (orbRef.value) orbRef.value.pulse();
  const btn = document.querySelector(".mic-btn");
  if (btn) btn.click();
}
function syncClapListener() {
  if (store.clap && store.gate === "open") startClapListener(onClap);
  else stopClapListener();
}
async function onClap() {
  if (store.gate !== "open" || store.recording || store.busy) return;
  go("home");
  await nextTick();
  if (voiceRef.value) voiceRef.value.startRec();
}
function bootAll() {
  loadPlatform();
  loadApprovals();
  loadKeys();
  loadSessions();
  loadSystem();
  loadMemory();
  loadProviders();
  loadWidgets();
  loadFolders();
  loadEvents();
  loadWidgetData();
}
let healthTimer = null;
let sysTimer = null;
let clockTimer = null;
let widgetTimer = null;
let eventsTimer = null;
onMounted(() => {
  applyTitle();
  document.documentElement.lang = "tr";
  tickClock();
  probeAuth();
  checkHealth();
  healthTimer = setInterval(checkHealth, 10000);
  sysTimer = setInterval(loadSystem, 5000);
  clockTimer = setInterval(tickClock, 1000);
  widgetTimer = setInterval(loadWidgets, 5000);
  eventsTimer = setInterval(loadEvents, 30000);
  setTimeout(() => { store.booted = true; }, 700);
});
watch(() => store.gate, (g) => {
  if (g === "open") bootAll();
  syncClapListener();
});
watch(() => store.widgets.length, () => { loadWidgetData(); });
watch(() => store.clap, syncClapListener);
watch(() => store.project, applyTitle);
onUnmounted(() => {
  clearInterval(healthTimer);
  clearInterval(sysTimer);
  clearInterval(clockTimer);
  clearInterval(widgetTimer);
  clearInterval(eventsTimer);
  stopClapListener();
});
</script>
