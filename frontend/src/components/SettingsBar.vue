<template>
<div class="panel set-panel">
<div class="set-layout">
<aside class="set-side">
<button class="set-back" @click="goHome"><i class="fa-solid fa-chevron-left"></i> Geri</button>
<input v-model="setQuery" class="sp-search" placeholder="Ara" autocomplete="off" />
<div v-for="g in setGroups" :key="g.name">
<div class="set-group-title">{{ g.name }}</div>
<button v-for="s in g.items" :key="s.id" class="set-item" :class="{ 'is-active': tab === s.id }" @click="tab = s.id"><i :class="s.icon"></i> {{ s.label }}</button>
</div>
</aside>
<div class="set-content">
<div class="set-content-head"><h1>{{ activeSection }}</h1></div>
<div v-if="tab === 'genel'" class="card-grid">
<div class="card">
<h3><i class="fa-solid fa-tag"></i> Asistan adı</h3>
<p>Arayüzün her yerinde görünen isim. Varsayılanı Athena; boş bırakırsan Athena'ya döner.</p>
<div class="field">
<label>İsim</label>
<input v-model="nameDraft" maxlength="40" placeholder="Athena" autocomplete="off" @keyup.enter="saveName" />
<span class="hint">Önizleme: Project {{ previewName }}</span>
<div class="row" style="margin-top:10px">
<button class="btn btn-primary" :disabled="!nameDirty" @click="saveName"><i class="fa-solid fa-floppy-disk"></i> Kaydet</button>
<button class="tbtn" :disabled="store.assistantName === 'Athena'" @click="resetName"><i class="fa-solid fa-rotate-left"></i> Varsayılana dön</button>
</div>
</div>
</div>
<div class="card">
<h3><i class="fa-solid fa-server"></i> Sunucu bağlantısı</h3>
<p>Arka uç bu bilgisayarda çalışır. Aynı ağdaki diğer cihazlar alttaki adreslerden bağlanabilir.</p>
<div class="conn-row">
<span class="rail-dot" :class="store.connected ? 'is-on' : 'is-off'"></span>
<span>{{ store.connected ? "Sunucuya bağlı" : "Sunucuya ulaşılamıyor" }}</span>
</div>
<div v-if="accessUrls.length" class="net-list">
<div v-for="u in accessUrls" :key="u.url" class="net-row">
<i class="fa-solid" :class="netIcon(u.label)"></i>
<div class="net-text"><b>{{ u.label || "Bu bilgisayar" }}</b><code>{{ u.url }}</code></div>
</div>
</div>
<p v-else class="side-note">Ağ adresleri alınıyor...</p>
<div style="height:12px"></div>
<div class="field">
<label>Erişim anahtarı</label>
<input :value="store.apiToken" @input="onToken($event)" type="password" placeholder="Sunucuda ATHENA_API_TOKEN boşsa gerekmez" autocomplete="off" />
<span class="hint">Sunucuda anahtar tanımlıysa buraya gir, tarayıcıda saklanır.</span>
<div class="row" style="margin-top:10px">
<button class="btn" @click="lockNow"><i class="fa-solid fa-lock"></i> Kilitle</button>
<button class="btn" @click="wipeToken"><i class="fa-solid fa-eraser"></i> Anahtarı sil</button>
</div>
</div>
<div class="field">
<label>Oturum</label>
<input v-model="store.session" placeholder="web" autocomplete="off" />
</div>
</div>
<div class="card">
<h3><i class="fa-solid fa-hands-clapping"></i> Alkışla açma</h3>
<p>Açıkken iki kez alkışlayınca {{ store.assistantName }} konuşma moduna geçer; konuşman bitince mesajın otomatik gönderilir. Kayıt ve yanıt sırasında alkış dinlenmez.</p>
<button class="switch-row" :class="{ 'is-on': store.clap }" role="switch" :aria-checked="store.clap" @click="toggleClap">
<span class="switch-label">{{ store.clap ? "Açık" : "Kapalı" }}</span>
<span class="switch"><span class="switch-knob"></span></span>
</button>
<div v-if="store.clap" class="side-note">{{ clapStateText }}</div>
</div>
<div class="card">
<h3><i class="fa-solid fa-volume-high"></i> Sesli yanıt</h3>
<p>Yanıtlar önce sunucuda seslendirilir, olmazsa tarayıcının kendi sesiyle okunur.</p>
<div class="row">
<button class="btn" @click="testVoice"><i class="fa-solid fa-play"></i> Örnek sesi çal</button>
</div>
</div>
<div class="card">
<h3><i class="fa-solid fa-computer"></i> Çalışma ortamı</h3>
<p>{{ platformLine }}</p>
<div v-if="platformMissing.length" class="side-note">{{ platformMissing.join(" · ") }}</div>
<div v-else-if="store.platform && store.platform.os" class="side-note">Tüm araçlar destekleniyor.</div>
<div v-else class="side-note">Ortam bilgisi yükleniyor...</div>
</div>
<div class="card">
<h3><i class="fa-solid fa-circle-info"></i> Hakkında</h3>
<p>Sade bir sesli ve yazılı asistan arayüzü.</p>
<div class="about-foot">
<span>Proje <strong>{{ store.project }}</strong></span>
<span>Sürüm <strong>1.0.0</strong></span>
</div>
</div>
</div>
<div v-if="tab === 'erisim'" class="card-grid">
<div class="card">
<h3><i class="fa-solid fa-shield-halved"></i> Erişim modu</h3>
<p>Riskli işlemlerde asistanın nasıl davranacağını seç.</p>
<div class="mode-row">
<button class="mode-btn" :class="{ 'is-active': accessMode === 'limited' }" @click="setMode('limited')"><i class="fa-solid fa-lock"></i><b>Sınırlı</b><small>Her işlemde izin sorar</small></button>
<button class="mode-btn" :class="{ 'is-active': accessMode === 'approval' }" @click="setMode('approval')"><i class="fa-solid fa-check-double"></i><b>Onaylı</b><small>Mesajlar gider, önemlide sorar</small></button>
<button class="mode-btn" :class="{ 'is-active': accessMode === 'full' }" @click="setMode('full')"><i class="fa-solid fa-bolt"></i><b>Tam erişim</b><small>Kod onayı hariç sormaz</small></button>
</div>
</div>
<div class="card">
<h3><i class="fa-solid fa-bell"></i> Bildirim testleri</h3>
<p>Bağlı hesaplara test mesajı gönderir. Anahtarlar sunucunun .env dosyasında tanımlı olmalı.</p>
<div class="row">
<button class="tbtn" :disabled="store.tests.telegram === 'loading'" @click="run('telegram')"><i class="fa-brands fa-telegram"></i> Telegram {{ label(store.tests.telegram) }}</button>
<button class="tbtn" :disabled="store.tests.slack === 'loading'" @click="run('slack')"><i class="fa-brands fa-slack"></i> Slack {{ label(store.tests.slack) }}</button>
<button class="tbtn" :disabled="store.tests.discord === 'loading'" @click="run('discord')"><i class="fa-brands fa-discord"></i> Discord {{ label(store.tests.discord) }}</button>
</div>
</div>
<div class="card card-wide">
<h3><i class="fa-solid fa-key"></i> API anahtarları</h3>
<p>Arka ucun .env dosyasındaki anahtarlar. Yazdıkların kaydedilir, boş bırakılanlara dokunulmaz. Gizli değerler sunucuda tutulur, burada görünmez.</p>
<div v-if="!store.keys.length" class="appr-empty">Anahtar listesi yüklenemedi. Sunucunun çalıştığından emin ol.</div>
<div v-for="g in groups" :key="g.name" class="key-group">
<div class="key-group-title">{{ g.name }}</div>
<div v-for="k in g.items" :key="k.name" class="key-row">
<span class="rail-dot" :class="k.configured ? 'is-on' : ''"></span>
<div class="key-info">
<div class="key-label">{{ k.label }}</div>
<div class="key-sub">{{ k.name }}{{ k.preview ? " · " + k.preview : " · tanımsız" }}{{ k.restart ? " · değişince yeniden başlatma gerekir" : "" }}</div>
</div>
<input :type="k.secret ? 'password' : 'text'" :placeholder="k.configured ? 'Değiştirmek için yaz' : 'Yeni değer'" @input="onKeyInput(k.name, $event)" autocomplete="off" />
<button v-if="k.configured" class="tbtn" title="Değeri sil" @click="clearKey(k.name)"><i class="fa-solid fa-trash"></i></button>
</div>
</div>
<div class="row" style="margin-top:12px">
<button class="btn btn-primary" :disabled="!dirtyCount || saving" @click="saveAll"><i class="fa-solid fa-floppy-disk"></i> {{ saving ? "Kaydediliyor..." : "Anahtarları kaydet" + (dirtyCount ? " (" + dirtyCount + ")" : "") }}</button>
</div>
<div v-if="restartNote" class="restart-note"><i class="fa-solid fa-triangle-exclamation"></i> Port ya da adres değişti, arka ucu yeniden başlatman gerekiyor.</div>
</div>
</div>
<div v-if="tab === 'modeller'" class="card-grid">
<div class="card">
<h3><i class="fa-solid fa-plus"></i> Model ekle</h3>
<p>OpenAI uyumlu servisler (OpenAI, Groq, Ollama, llama.cpp) ve Anthropic eklenir. Ollama için adres http://localhost:11434/v1, llama.cpp için http://localhost:8080/v1 yazılır, anahtar boş bırakılabilir.</p>
<div class="field">
<label>Etiket</label>
<input v-model="pvLabel" placeholder="Örn. Yerel Ollama" autocomplete="off" />
</div>
<div class="field">
<label>Tür</label>
<select v-model="pvType" class="sel">
<option value="openai">OpenAI uyumlu (OpenAI, Ollama, llama.cpp)</option>
<option value="anthropic">Anthropic</option>
</select>
</div>
<div class="field">
<label>Adres</label>
<input v-model="pvBase" :placeholder="pvType === 'anthropic' ? 'https://api.anthropic.com' : 'https://api.openai.com/v1'" autocomplete="off" />
</div>
<div class="field">
<label>API anahtarı</label>
<input v-model="pvKey" type="password" placeholder="Yerel servislerde boş bırakılabilir" autocomplete="off" />
</div>
<div class="field">
<label>Model adı</label>
<input v-model="pvModel" placeholder="Örn. llama3.1 ya da claude-sonnet-4-5" autocomplete="off" />
</div>
<div class="row">
<button class="btn btn-primary" :disabled="pvSaving" @click="addPv"><i class="fa-solid fa-plus"></i> {{ pvSaving ? "Ekleniyor..." : "Havuza ekle" }}</button>
</div>
</div>
<div class="card card-wide">
<h3><i class="fa-solid fa-layer-group"></i> Model havuzu</h3>
<p>Sorular Otomatik kipte rootLLM tarafından bu havuzdan seçilen modele gider. Kök seçici model Anahtarlar bölümündeki yönlendirici model ayarıdır.</p>
<div v-if="!store.providers.length" class="appr-empty">Havuz boş. Varsayılan sohbet motoru kullanılır.</div>
<div v-for="p in store.providers" :key="p.id" class="pv-row">
<span class="rail-dot" :class="p.has_key || p.base_url.includes('localhost') || p.base_url.includes('127.0.0.1') ? 'is-on' : ''"></span>
<div class="key-info">
<div class="key-label">{{ p.label }}</div>
<div class="key-sub">{{ p.type }} · {{ p.model }} · {{ p.base_url }}</div>
</div>
<button class="tbtn" @click="testPv(p.id)"><i class="fa-solid fa-plug"></i> Test</button>
<button class="tbtn" @click="delPv(p.id)"><i class="fa-solid fa-trash"></i></button>
</div>
</div>
</div>
<div v-if="tab === 'kutucuk'" class="card-grid">
<div class="card">
<h3><i class="fa-solid fa-plus"></i> Kutucuk ekle</h3>
<p>Ana ekranın soluna veya sağına bilgi kutucuğu koyar. {{ store.assistantName }} adındaki asistana söyleyerek de ekletebilirsin.</p>
<div class="field">
<label>Tür</label>
<select v-model="wgType" class="sel">
<option value="system">Sistem bilgisi</option>
<option value="weather">Hava durumu</option>
<option value="dir">Dosya dizini</option>
<option value="clock">Saat</option>
<option value="notes">Notlar</option>
<option value="calendar">Takvim</option>
</select>
</div>
<div class="field">
<label>Yer</label>
<select v-model="wgSide" class="sel">
<option value="left">Sol taraf</option>
<option value="right">Sağ taraf</option>
</select>
</div>
<div class="field">
<label>Başlık</label>
<input v-model="wgTitle" placeholder="Boş bırakılırsa türe göre konur" autocomplete="off" />
</div>
<div v-if="wgType === 'weather'" class="field">
<label>Şehir</label>
<input v-model="wgCity" placeholder="Örn. Istanbul" autocomplete="off" />
</div>
<div v-if="wgType === 'dir'" class="field">
<label>Klasör</label>
<input v-model="wgPath" placeholder="Örn. Documents" autocomplete="off" />
</div>
<div class="row">
<button class="btn btn-primary" @click="addWg"><i class="fa-solid fa-plus"></i> Ekle</button>
</div>
</div>
<div class="card">
<h3><i class="fa-solid fa-table-cells-large"></i> Kutucuklar</h3>
<p>Varsayılan olarak boştur, istediklerin durur.</p>
<div v-if="!store.widgets.length" class="appr-empty">Kutucuk yok.</div>
<div v-for="w in store.widgets" :key="w.id" class="mem-row wg-row">
<span>{{ w.title }} · {{ w.type }}</span>
<select class="sel wg-side" :value="w.side || 'left'" @change="setWgSide(w.id, $event.target.value)" aria-label="Kutucuk tarafı">
<option value="left">Sol</option>
<option value="right">Sağ</option>
</select>
<button class="tbtn" @click="delWg(w.id)"><i class="fa-solid fa-trash"></i></button>
</div>
</div>
</div>
<div v-if="tab === 'hafiza'" class="card-grid">
<div class="card card-wide">
<h3><i class="fa-solid fa-brain"></i> Hafıza</h3>
<p>Asistanın unutmadığı bilgiler. Sohbette şunu hatırla demen de yeterli.</p>
<div class="row">
<input v-model="memText" class="mem-input" placeholder="Örn. sabahları sade kahve içerim" @keyup.enter="addMem" />
<button class="btn" @click="addMem"><i class="fa-solid fa-plus"></i> Ekle</button>
</div>
<div style="height:10px"></div>
<div v-if="!store.memory.length" class="appr-empty">Kayıtlı bilgi yok.</div>
<div v-for="m in store.memory" :key="m.id" class="mem-row">
<span>{{ m.text }}</span>
<button class="tbtn" @click="delMem(m.id)"><i class="fa-solid fa-trash"></i></button>
</div>
</div>
</div>
<div v-if="tab === 'takvim'" class="card-grid">
<div class="card card-wide">
<h3><i class="fa-solid fa-calendar-days"></i> Takvim</h3>
<p>Etkinlikler ve hatırlatıcılar. Sohbette söyleyerek de ekletebilirsin.</p>
<div class="cal-head">
<button class="tbtn" @click="calNav(-1)"><i class="fa-solid fa-chevron-left"></i></button>
<b>{{ monthName }} {{ calY }}</b>
<button class="tbtn" @click="calNav(1)"><i class="fa-solid fa-chevron-right"></i></button>
<select v-model="calY" class="sel cal-year" @change="calD = null">
<option v-for="y in yearOpts" :key="y" :value="y">{{ y }}</option>
</select>
</div>
<div class="cal-grid cal-week">
<span v-for="d in weekDays" :key="d">{{ d }}</span>
</div>
<div class="cal-grid">
<button v-for="c in monthCells" :key="c.key" class="cal-day" :class="{ dim: c.dim, today: c.today, sel: calD === c.d, has: dayEvents(c.y, c.m, c.d).length }" @click="calD = c.d; calM = c.m; calY = c.y">
<span>{{ c.d }}</span>
<span class="cal-dots"><i v-for="n in Math.min(3, dayEvents(c.y, c.m, c.d).length)" :key="n"></i></span>
</button>
</div>
<div v-if="calD" class="cal-day-list">
<div class="cal-day-title">{{ calD }} {{ monthName }} {{ calY }}</div>
<div v-if="!dayEvents(calY, calM, calD).length" class="side-note">Bu günde etkinlik yok.</div>
<div v-for="e in dayEvents(calY, calM, calD)" :key="e.id" class="mem-row">
<span><b>{{ evTime(e.at) }}</b> {{ e.title }}{{ e.note ? " — " + e.note : "" }}</span>
<button class="tbtn" @click="delEv(e.id)"><i class="fa-solid fa-trash"></i></button>
</div>
</div>
<div class="cal-add">
<div class="field">
<label>Başlık</label>
<input v-model="evTitle" placeholder="Örn. Toplantı notu" autocomplete="off" />
</div>
<div class="field">
<label>Tarih ve saat</label>
<input v-model="evWhen" type="datetime-local" />
</div>
<div class="field">
<label>Bildirim kanalı</label>
<select v-model="evChannel" class="sel">
<option value="">Telegram ve Slack</option>
<option value="telegram">Sadece Telegram</option>
<option value="slack">Sadece Slack</option>
<option value="discord">Sadece Discord</option>
<option value="none">Bildirim yok</option>
</select>
</div>
<div class="row">
<button class="btn btn-primary" @click="addEv"><i class="fa-solid fa-plus"></i> Ekle</button>
</div>
</div>
</div>
</div>
<div v-if="tab === 'uzaktan'" class="card-grid">
<div class="card card-wide">
<h3><i class="fa-solid fa-mobile-screen-button"></i> Telefon bağlantısı</h3>
<p>Mobil uygulamayı aç, Cihazlar bölümünden "Uzaktan kontrol" seçeneğine gir ve bu ekrandaki QR kodu okut. Eşleştirme kendiliğinden tamamlanır.</p>
<div class="conn-row">
<span class="rail-dot" :class="remoteOn ? 'is-on' : 'is-off'"></span>
<span>{{ remoteLabel }}</span>
</div>
<div v-if="remote && remote.qr" style="margin-top:16px;display:flex;flex-wrap:wrap;gap:20px;align-items:center">
<div style="background:#fff;padding:12px;border-radius:18px;line-height:0">
<img :src="qrSrc" alt="Eşleştirme QR kodu" style="width:230px;height:230px;display:block;image-rendering:pixelated" />
</div>
<div style="min-width:200px">
<div class="key-label">Eşleştirme kodu</div>
<div style="font-size:34px;font-weight:700;letter-spacing:6px;margin:6px 0 10px">{{ remote.code }}</div>
<div class="side-note">Kod {{ remote.expires_in > 0 ? Math.ceil(remote.expires_in / 60) + " dakika" : "kısa süre" }} geçerli. Telefon bağlanınca kendiliğinden yenilenir.</div>
</div>
</div>
<div v-else-if="remote && remote.paired" style="margin-top:14px">
<p class="side-note" style="margin:0 0 12px">Cihaz eşleşti. Bağlantı koptuğunda {{ store.assistantName }} kendiliğinden yeniden bağlanır.</p>
<button class="btn" @click="addPhone"><i class="fa-solid fa-plus"></i> Yeni telefon ekle</button>
</div>
<div v-else-if="remote && remote.enabled" style="margin-top:14px">
<p class="side-note">{{ remote.error || "Eşleştirme kodu hazırlanıyor..." }}</p>
<button class="btn" @click="refreshRemote"><i class="fa-solid fa-rotate"></i> Yeniden dene</button>
</div>
<div v-else style="margin-top:14px">
<p class="side-note">Uzaktan kontrol sunucusu bu sürümde kapalı.</p>
</div>
<div v-if="remote && remote.paired" style="margin-top:18px;border-top:1px solid rgba(148,163,184,.16);padding-top:14px">
<div class="key-label" style="margin-bottom:10px">Ses paylaşımı</div>
<button class="switch-row" :class="{ 'is-on': audioStatus.mic_allowed }" role="switch" :aria-checked="!!audioStatus.mic_allowed" @click="toggleRemoteAudio('mic')">
<span class="switch-label">Bilgisayar mikrofonu <span class="rail-dot" :class="audioStatus.mic_active ? 'is-on' : 'is-off'"></span></span>
<span class="switch"><span class="switch-knob"></span></span>
</button>
<button class="switch-row" :class="{ 'is-on': audioStatus.phone_allowed }" role="switch" :aria-checked="!!audioStatus.phone_allowed" @click="toggleRemoteAudio('phone')">
<span class="switch-label">Telefon mikrofonu <span class="rail-dot" :class="audioStatus.phone_active ? 'is-on' : 'is-off'"></span></span>
<span class="switch"><span class="switch-knob"></span></span>
</button>
<p class="side-note" style="margin-top:8px">{{ audioNote }}</p>
</div>
<div v-if="remote && remote.tailscale_ip" class="side-note" style="margin-top:12px">Bu bilgisayar {{ remote.tailscale_ip }} adresinde.</div>
</div>
</div>
<div class="set-note">Değişiklikler anında uygulanır.</div>
</div>
</div>
</div>
</template>
<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { addEvent, addMemory, addProvider, addWidget, checkHealth, clearToken, deleteEvent, deleteMemory, deleteProvider, deleteWidget, fetchRemoteQR, loadEvents, loadKeys, loadMemory, loadPlatform, loadProviders, loadRemoteAudio, loadRemoteStatus, loadWidgets, lockApp, probeAuth, refreshRemotePair, runIntegrationTest, saveAssistantName, saveClapSetting, saveKeys, saveToken, setRemoteAudio, setView, speakText, store, testProvider, updateWidget } from "../api.js";
const sections = [
  { id: "genel", label: "Genel", icon: "fa-solid fa-gear", group: "Genel" },
  { id: "erisim", label: "Erişim", icon: "fa-solid fa-shield-halved", group: "Genel" },
  { id: "modeller", label: "Modeller", icon: "fa-solid fa-layer-group", group: "Asistan" },
  { id: "hafiza", label: "Hafıza", icon: "fa-solid fa-brain", group: "Asistan" },
  { id: "kutucuk", label: "Kutucuklar", icon: "fa-solid fa-table-cells-large", group: "Asistan" },
  { id: "takvim", label: "Takvim", icon: "fa-solid fa-calendar-days", group: "Asistan" },
  { id: "uzaktan", label: "Uzaktan Kontrol", icon: "fa-solid fa-mobile-screen-button", group: "Cihazlar" }
];
const setQuery = ref("");
const remote = ref(null);
const audioStatus = ref({});
const audioError = ref("");
const qrSrc = ref("");
const qrCode = ref("");
let remoteTimer = 0;
const remoteOn = computed(() => !!remote.value && !!remote.value.paired && remote.value.state === "online");
const remoteLabel = computed(() => {
  const r = remote.value || {};
  if (!r.enabled) return "Uzaktan kontrol kapalı";
  if (r.qr) return "Eşleştirme bekleniyor";
  if (r.paired) return r.state === "online" ? "Telefon bağlı" : "Yeniden bağlanıyor...";
  if (r.error) return r.error;
  return "Bağlanıyor...";
});
async function loadRemote() {
  const data = await loadRemoteStatus();
  remote.value = data;
  if (data && data.paired) {
    const audio = await loadRemoteAudio();
    if (audio) audioStatus.value = audio;
  } else {
    audioStatus.value = {};
  }
  const code = data && data.qr ? data.code : "";
  if (code && (code !== qrCode.value || !qrSrc.value)) {
    const url = await fetchRemoteQR();
    if (url) {
      if (qrSrc.value) URL.revokeObjectURL(qrSrc.value);
      qrSrc.value = url;
      qrCode.value = code;
    }
  } else if (!code && qrSrc.value) {
    URL.revokeObjectURL(qrSrc.value);
    qrSrc.value = "";
    qrCode.value = "";
  }
}
async function refreshRemote() {
  await refreshRemotePair();
  await loadRemote();
}
async function toggleRemoteAudio(kind) {
  audioError.value = "";
  const current = !!audioStatus.value[kind === "mic" ? "mic_allowed" : "phone_allowed"];
  const result = await setRemoteAudio({ [kind]: !current });
  if (!result.ok) {
    audioError.value = result.error || "Ses ayarı kaydedilemedi.";
    return;
  }
  audioStatus.value = result;
}
const audioNote = computed(() => {
  if (audioError.value) return audioError.value;
  const a = audioStatus.value || {};
  if (a.mic_error) return a.mic_error;
  if (a.mic_active) return "Telefon şu anda bilgisayarın mikrofonunu canlı dinliyor.";
  if (a.phone_active) return "Telefon mikrofonu bilgisayarda oynatılıyor.";
  if (!a.mic_allowed && !a.phone_allowed) return "Kapalı. Telefondan gelen ses çalınmaz, bilgisayar mikrofonu paylaşılmaz.";
  return "Ses yalnızca telefon bağlıyken ve senin izninle akar. ffmpeg kurulu olmalı.";
});
async function addPhone() {
  await refreshRemotePair();
  await loadRemote();
}
function lockNow() { lockApp(); }
function toggleClap() { saveClapSetting(!store.clap); }
const nameDraft = ref(store.assistantName);
const previewName = computed(() => {
  const name = nameDraft.value.trim().replace(/\s+/g, " ").slice(0, 40);
  return name || "Athena";
});
const nameDirty = computed(() => previewName.value !== store.assistantName);
function saveName() {
  saveAssistantName(nameDraft.value);
  nameDraft.value = store.assistantName;
}
function resetName() {
  saveAssistantName("Athena");
  nameDraft.value = store.assistantName;
}
watch(() => store.assistantName, (v) => { nameDraft.value = v; });
const clapStateText = computed(() => {
  if (store.clapState === "listening") return "Mikrofon dinleniyor — iki kez alkışla.";
  if (store.clapState === "denied") return "Mikrofon izni verilmedi. Tarayıcıdan izin verip sayfayı yenile.";
  if (store.clapState === "unsupported") return "Bu tarayıcı mikrofon erişimini desteklemiyor.";
  return "Mikrofon başlatılıyor... sayfaya bir kez tıkla.";
});
async function wipeToken() {
  clearToken();
  await probeAuth();
}
const setGroups = computed(() => {
  const q = setQuery.value.trim().toLowerCase();
  const out = [];
  const seen = {};
  sections.forEach((s) => {
    if (q && !s.label.toLowerCase().includes(q)) return;
    if (!seen[s.group]) {
      seen[s.group] = { name: s.group, items: [] };
      out.push(seen[s.group]);
    }
    seen[s.group].items.push(s);
  });
  return out;
});
const activeSection = computed(() => {
  const s = sections.find((x) => x.id === tab.value);
  return s ? s.label : "Ayarlar";
});
const platformLine = computed(() => {
  const p = store.platform || {};
  if (!p.os) return "Arka ucun çalıştığı sistem algılanıyor...";
  let t = (p.label || p.os) + " · " + (p.arch || "") + " · kabuk " + (p.shell || "");
  if (p.desktop) t += " · " + p.desktop;
  return t;
});
const platformMissing = computed(() => {
  const p = store.platform || {};
  const out = [];
  if (p.notes && p.notes.length) p.notes.forEach((n) => out.push(n));
  else if (p.unsupported && p.unsupported.length) out.push("Desteklenmeyen: " + p.unsupported.join(", "));
  return out;
});
const accessUrls = computed(() => {
  const a = (store.system || {}).access;
  if (!a || !Array.isArray(a.urls)) return [];
  return a.urls.map((raw) => {
    const m = /^(.*?)\s*(?:\((.*)\))?$/.exec(String(raw).trim());
    if (!m) return { url: String(raw), label: "" };
    return { url: m[1], label: m[2] || "" };
  });
});
function netIcon(label) {
  const l = (label || "").toLowerCase();
  if (l.includes("tailscale")) return "fa-solid fa-circle-nodes";
  if (l.includes("ağ") || l.includes("ag")) return "fa-solid fa-wifi";
  return "fa-solid fa-desktop";
}
function goHome() { setView("home"); }
const weekDays = ["Pzt", "Sal", "Çar", "Per", "Cum", "Cmt", "Paz"];
const monthNames = ["Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"];
const nowD = new Date();
const calY = ref(nowD.getFullYear());
const calM = ref(nowD.getMonth());
const calD = ref(null);
const evTitle = ref("");
const evWhen = ref("");
const evChannel = ref("");
const yearOpts = computed(() => {
  const y = new Date().getFullYear();
  const out = [];
  for (let i = y; i <= y + 10; i++) out.push(i);
  return out;
});
const monthName = computed(() => monthNames[calM.value] || "");
const monthCells = computed(() => {
  const y = calY.value;
  const m = calM.value;
  const first = (new Date(y, m, 1).getDay() + 6) % 7;
  const days = new Date(y, m + 1, 0).getDate();
  const prevDays = new Date(y, m, 0).getDate();
  const cells = [];
  for (let i = first - 1; i >= 0; i--) {
    const pm = m === 0 ? 11 : m - 1;
    const py = m === 0 ? y - 1 : y;
    cells.push({ y: py, m: pm, d: prevDays - i, dim: true, key: "p" + (prevDays - i) });
  }
  const today = new Date();
  for (let d = 1; d <= days; d++) {
    cells.push({ y: y, m: m, d: d, dim: false, today: y === today.getFullYear() && m === today.getMonth() && d === today.getDate(), key: "c" + d });
  }
  let nd = 1;
  const nm = m === 11 ? 0 : m + 1;
  const ny = m === 11 ? y + 1 : y;
  while (cells.length % 7 !== 0) {
    cells.push({ y: ny, m: nm, d: nd, dim: true, key: "n" + nd });
    nd++;
  }
  return cells;
});
function dayKey(y, m, d) {
  return y + "-" + m + "-" + d;
}
function dayEvents(y, m, d) {
  const start = new Date(y, m, d, 0, 0, 0).getTime() / 1000;
  const end = start + 86400;
  return store.events.filter((e) => e.at >= start && e.at < end);
}
function evTime(ts) {
  const d = new Date(ts * 1000);
  const p = (n) => (n < 10 ? "0" + n : "" + n);
  return p(d.getHours()) + ":" + p(d.getMinutes());
}
function calNav(dir) {
  let m = calM.value + dir;
  let y = calY.value;
  if (m < 0) { m = 11; y--; }
  if (m > 11) { m = 0; y++; }
  calM.value = m;
  calY.value = y;
  calD.value = null;
}
async function addEv() {
  if (!evTitle.value.trim() || !evWhen.value) return;
  const at = Math.floor(new Date(evWhen.value).getTime() / 1000);
  if (!Number.isFinite(at)) return;
  const out = await addEvent({ title: evTitle.value, at: at, channel: evChannel.value });
  if (out) {
    evTitle.value = "";
    evWhen.value = "";
    evChannel.value = "";
  }
}
function delEv(id) { deleteEvent(id); }
const draft = ref({});
const saving = ref(false);
const restartNote = ref(false);
const memText = ref("");
const tab = computed({
  get: () => store.settingsTab || "genel",
  set: (v) => { store.settingsTab = v; }
});
const pvLabel = ref("");
const pvType = ref("openai");
const pvBase = ref("");
const pvKey = ref("");
const pvModel = ref("");
const pvSaving = ref(false);
const wgType = ref("system");
const wgSide = ref("left");
const wgTitle = ref("");
const wgCity = ref("");
const wgPath = ref("");
async function addPv() {
  if (!pvModel.value.trim()) return;
  pvSaving.value = true;
  const out = await addProvider({ label: pvLabel.value, type: pvType.value, base_url: pvBase.value, api_key: pvKey.value, model: pvModel.value });
  pvSaving.value = false;
  if (out) {
    pvLabel.value = "";
    pvBase.value = "";
    pvKey.value = "";
    pvModel.value = "";
  }
}
function delPv(id) { deleteProvider(id); }
function testPv(id) { testProvider(id); }
async function addWg() {
  const cfg = {};
  if (wgCity.value.trim()) cfg.city = wgCity.value.trim();
  if (wgPath.value.trim()) cfg.path = wgPath.value.trim();
  const out = await addWidget({ type: wgType.value, title: wgTitle.value, side: wgSide.value, config: cfg });
  if (out) {
    wgTitle.value = "";
    wgCity.value = "";
    wgPath.value = "";
  }
}
function delWg(id) { deleteWidget(id); }
function setWgSide(id, side) { updateWidget(id, { side: side }); }
const groups = computed(() => {
  const out = [];
  const seen = {};
  store.keys.forEach((k) => {
    if (k.name === "ATHENA_ACCESS_MODE" || k.name === "ATHENA_HTTPS" || k.name === "ATHENA_HTTPS_PORT" || k.name === "ATHENA_HTTPS_HOST") return;
    if (!seen[k.group]) {
      seen[k.group] = { name: k.group, items: [] };
      out.push(seen[k.group]);
    }
    seen[k.group].items.push(k);
  });
  return out;
});
const accessMode = computed(() => {
  const k = store.keys.find((x) => x.name === "ATHENA_ACCESS_MODE");
  const v = (k && k.preview ? k.preview : "approval").toLowerCase();
  if (v === "full" || v === "limited") return v;
  return "approval";
});
async function setMode(m) {
  await saveKeys({ ATHENA_ACCESS_MODE: m });
}
const dirtyCount = computed(() => Object.keys(draft.value).length);
function run(k) { runIntegrationTest(k); }
function label(s) {
  if (s === "loading") return "…";
  if (s === "ok") return "✓";
  if (s === "error") return "✕";
  return "";
}
function onToken(e) { saveToken(e.target.value); checkHealth(); }
function onKeyInput(name, e) {
  const v = e.target.value;
  if (v === "") delete draft.value[name];
  else draft.value[name] = v;
}
async function saveAll() {
  saving.value = true;
  const data = await saveKeys(Object.assign({}, draft.value));
  saving.value = false;
  if (data) {
    draft.value = {};
    document.querySelectorAll(".key-row input").forEach((el) => { el.value = ""; });
    restartNote.value = !!data.restart_required;
    if (data.updated && data.updated.length) {
      store.caption = data.updated.length + " anahtar güncellendi.";
    }
  }
}
async function clearKey(name) {
  saving.value = true;
  const data = await saveKeys({ [name]: "" });
  saving.value = false;
  if (data) {
    delete draft.value[name];
    restartNote.value = !!data.restart_required;
  }
}
function testVoice() { speakText(store.assistantName + " hazır. Nasıl yardımcı olabilirim?"); }
function addMem() {
  addMemory(memText.value);
  memText.value = "";
}
function delMem(id) { deleteMemory(id); }
onMounted(() => {
  loadKeys();
  loadPlatform();
  loadMemory();
  loadProviders();
  loadWidgets();
  loadEvents();
  loadRemote();
  remoteTimer = window.setInterval(loadRemote, 5000);
});
onUnmounted(() => {
  if (remoteTimer) window.clearInterval(remoteTimer);
  remoteTimer = 0;
  if (qrSrc.value) URL.revokeObjectURL(qrSrc.value);
  qrSrc.value = "";
});
</script>
