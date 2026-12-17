<template>
<div class="panel set-panel control-panel">
  <div class="panel-head">
    <div>
      <h1 class="panel-title"><i class="fa-solid fa-sliders"></i> Kontrol</h1>
      <p class="panel-sub">Bilgisayarın ekranını canlı izle, fare ve klavyeyi yönet, dosya aktar.</p>
    </div>
    <div class="ctl-chips">
      <button class="ctl-chip is-click" :class="status ? (screenReady ? 'is-on' : 'is-off') : ''" :title="screenPermissionTitle" @click="openSettings('screen')">
        <i class="fa-solid fa-display"></i> Ekran
      </button>
      <button class="ctl-chip is-click" :class="status ? (accessReady ? 'is-on' : 'is-off') : ''" :title="accessibilityTitle" @click="openSettings('accessibility')">
        <i class="fa-solid fa-keyboard"></i> Erişim
      </button>
      <button class="ctl-chip is-click" title="Otomasyon izinleri" @click="openSettings('automation')">
        <i class="fa-solid fa-robot"></i> Otomasyon
      </button>
      <button class="ctl-chip is-click" :class="electronPermissions ? (micReady ? 'is-on' : 'is-off') : ''" :title="micReady ? 'Mikrofon izni verilmiş.' : 'Mikrofon izni gerekli.'" @click="openSettings('microphone')">
        <i class="fa-solid fa-microphone"></i> Mikrofon
      </button>
      <button class="tbtn" :disabled="statusLoading" @click="refreshStatus(true)">
        <i class="fa-solid" :class="statusLoading ? 'fa-spinner fa-spin' : 'fa-rotate-right'"></i> Yenile
      </button>
    </div>
  </div>

  <div v-if="statusError" class="ctl-alert">{{ statusError }}</div>
  <div v-if="actionError" class="ctl-flash is-error"><i class="fa-solid fa-triangle-exclamation"></i> {{ actionError }}</div>
  <div v-else-if="actionNote" class="ctl-flash is-ok"><i class="fa-solid fa-circle-check"></i> {{ actionNote }}<button v-if="showShotLink" class="ctl-link" @click="revealPath(lastShot.dir)">Klasörü aç</button></div>

  <section class="card card-wide ctl-screen-card">
    <div class="ctl-screen-head">
      <div>
        <h3><i class="fa-solid fa-display"></i> Canlı ekran</h3>
        <p>Ekran kareleri yerel ağda kalır. Görüntüye tıklayarak bilgisayarı kullanabilirsin.</p>
      </div>
      <div class="row">
        <button v-if="!screenOn" class="btn btn-primary" :disabled="screenLoading" @click="startScreen">
          <i class="fa-solid" :class="screenLoading ? 'fa-spinner fa-spin' : 'fa-play'"></i> Canlıyı başlat
        </button>
        <button v-else class="btn" @click="stopScreen"><i class="fa-solid fa-stop"></i> Durdur</button>
        <button class="tbtn" :disabled="!screenOn && !screenURL" @click="enterFullscreen">
          <i class="fa-solid fa-expand"></i> Tam ekran
        </button>
        <button class="tbtn" :disabled="shotBusy" @click="takeShot">
          <i class="fa-solid" :class="shotBusy ? 'fa-spinner fa-spin' : 'fa-camera'"></i> Görüntü kaydet
        </button>
      </div>
    </div>

    <div class="ctl-screen-stage" :class="{ 'is-live': screenOn && screenURL, 'is-clickable': screenControl && screenURL }">
      <img v-if="screenURL" :src="screenURL" alt="Bilgisayar ekranı" draggable="false" @click="screenClick" @contextmenu.prevent="screenRightClick" @wheel="screenWheel" />
      <div v-else class="ctl-screen-empty">
        <span class="ctl-screen-icon"><i class="fa-solid" :class="screenLoading ? 'fa-spinner fa-spin' : 'fa-display'"></i></span>
        <b>{{ screenError ? "Ekran alınamadı" : screenLoading ? "Ekran bağlanıyor..." : "Canlı ekran kapalı" }}</b>
        <p>{{ screenError || "Canlı görüntüyü başlattığında burada görünür." }}</p>
        <button v-if="!screenOn && !screenLoading" class="btn" @click="startScreen"><i class="fa-solid fa-play"></i> Başlat</button>
      </div>
      <span v-if="screenOn && screenURL" class="ctl-live"><i></i> CANLI</span>
      <span v-if="screenURL" class="ctl-click-hint">{{ screenControl ? clickHint : "İzleme modu" }}</span>
      <button v-if="screenURL" class="ctl-fs-btn" title="Tam ekran" @click.stop="enterFullscreen"><i class="fa-solid fa-expand"></i></button>
    </div>

    <div class="ctl-screen-meta">
      <span><i class="fa-solid fa-arrows-up-down-left-right"></i> {{ screenSizeText }}</span>
      <span><i class="fa-regular fa-clock"></i> {{ frameTimeText }}</span>
      <span v-if="status && status.frontmost"><i class="fa-solid fa-window-restore"></i> {{ status.frontmost }}</span>
    </div>

    <div class="ctl-screen-tools">
      <button class="ctl-chip is-click" :class="{ 'is-active': screenControl }" @click="toggleControl">
        <i class="fa-solid fa-computer-mouse"></i> {{ screenControl ? "Tıklama açık" : "Tıklama kapalı" }}
      </button>
      <template v-if="screenControl">
        <button v-for="m in clickModes" :key="m.id" class="ctl-chip is-click" :class="{ 'is-active': clickMode === m.id }" @click="clickMode = m.id">{{ m.label }}</button>
      </template>
      <span class="ctl-hint">Tekerlek ile kaydırabilir, çift tıklayabilirsin.</span>
    </div>

    <div v-if="screenError || (status && !screenReady)" class="ctl-alert ctl-alert-tight">
      <b>Ekran kaydı izni</b>
      <span>Sistem Ayarları > Gizlilik ve Güvenlik > Ekran Kaydı bölümünde bu uygulamaya izin ver, uygulamayı yeniden aç.</span>
      <button class="btn" @click="openSettings('screen')"><i class="fa-solid fa-arrow-up-right-from-square"></i> Ekran Kaydı</button>
    </div>
    <div v-if="status && !accessReady" class="ctl-alert ctl-alert-tight">
      <b>Erişilebilirlik izni</b>
      <span>Fare, touchpad, klavye ve metin yazma için Sistem Ayarları > Gizlilik ve Güvenlik > Erişilebilirlik bölümünde bu uygulamaya izin ver.</span>
      <button class="btn" @click="openSettings('accessibility')"><i class="fa-solid fa-arrow-up-right-from-square"></i> Erişilebilirlik</button>
    </div>
  </section>

  <div class="card-grid ctl-grid">
    <section class="card ctl-touch-card">
      <div class="ctl-card-head">
        <h3><i class="fa-solid fa-hand-pointer"></i> Touchpad</h3>
        <span class="ctl-chip" :class="accessReady ? 'is-on' : 'is-off'">{{ accessReady ? "Hazır" : "İzin gerekli" }}</span>
      </div>
      <div class="ctl-touchpad" :class="{ 'is-active': padActive }" @pointerdown="padDown" @pointermove="padMove" @pointerup="padUp" @pointercancel="padUp" @wheel.prevent="padWheel" @contextmenu.prevent>
        <span class="ctl-pad-grid"></span>
        <span class="ctl-pad-tip">{{ padTip }}</span>
      </div>
      <div class="ctl-pad-actions">
        <button class="tbtn" @click="padClick"><i class="fa-solid fa-arrow-pointer"></i> Sol tık</button>
        <button class="tbtn" @click="padRightClick"><i class="fa-solid fa-arrow-pointer"></i> Sağ tık</button>
        <button class="tbtn" @click="padDoubleClick"><i class="fa-regular fa-clone"></i> Çift tık</button>
      </div>
      <div class="ctl-pad-actions">
        <button class="tbtn" @click="padScroll(4)"><i class="fa-solid fa-chevron-up"></i> Yukarı kaydır</button>
        <button class="tbtn" @click="padScroll(-4)"><i class="fa-solid fa-chevron-down"></i> Aşağı kaydır</button>
      </div>
      <div class="ctl-hint">Parmağını sürükleyince imleç hareket eder. Tek dokunuş sol tık, iki ardışık dokunuş sağ tık yapar. İki parmağını yukarı ya da aşağı kaydırınca sayfa kaydırılır.</div>
    </section>

    <section class="card ctl-clipboard-card">
      <div class="ctl-card-head">
        <h3><i class="fa-solid fa-clipboard"></i> Pano ve klavye</h3>
        <button class="tbtn" @click="readClipboard"><i class="fa-solid fa-paste"></i> Panodan al</button>
      </div>
      <textarea class="ctl-textarea" v-model="typeText" placeholder="Panoya yazılacak ya da etkin uygulamaya yazılacak metin..."></textarea>
      <div class="ctl-clip-meta">
        <span><i class="fa-solid fa-text-length"></i> {{ typeText.length }} karakter</span>
        <span v-if="clipboardInfo">{{ clipboardInfo }}</span>
      </div>
      <div class="ctl-pad-actions">
        <button class="btn btn-primary" @click="writeClipboard"><i class="fa-solid fa-copy"></i> Panoya yaz</button>
        <button class="tbtn" @click="runType"><i class="fa-solid fa-keyboard"></i> Etkin uygulamaya yaz</button>
      </div>
      <div class="ctl-divider"></div>
      <div class="ctl-key-grid">
        <button v-for="k in keyButtons" :key="k.label" class="tbtn" :title="k.title" @click="pressKey(k.key, k.mods)">{{ k.label }}</button>
      </div>
      <div class="ctl-hint">Panoya yazdıktan sonra içerik geri okunur ve doğrulanır. Metin yazma da panoyu kullanır.</div>
    </section>

    <section class="card">
      <h3><i class="fa-solid fa-volume-high"></i> Ses ve medya</h3>
      <div class="ctl-volume-row">
        <button class="ctl-round" :title="volumeMuted ? 'Sesi aç' : 'Sessize al'" @click="toggleMute">
          <i class="fa-solid" :class="volumeIcon"></i>
        </button>
        <input class="ctl-range" type="range" min="0" max="100" step="1" v-model.number="volumeDraft" :style="{ '--fill': volumeDraft + '%' }" @change="applyVolume" />
        <span class="ctl-value">{{ volumeDraft }}</span>
      </div>
      <div class="ctl-media">
        <div class="ctl-media-head">
          <span class="ctl-media-art"><i :class="mediaIcon"></i></span>
          <span class="ctl-media-text">
            <b>{{ mediaTitle }}</b>
            <small>{{ mediaSubtitle }}</small>
          </span>
          <span class="ctl-chip" :class="mediaPlaying ? 'is-on' : ''">{{ mediaStateText }}</span>
        </div>
        <div class="row">
          <button class="ctl-round" title="Önceki parça" :disabled="!mediaAvailable" @click="media('previous')"><i class="fa-solid fa-backward-step"></i></button>
          <button class="ctl-round is-main" :title="mediaPlaying ? 'Duraklat' : 'Çal'" :disabled="!mediaAvailable" @click="media('play_pause')"><i class="fa-solid" :class="mediaPlaying ? 'fa-pause' : 'fa-play'"></i></button>
          <button class="ctl-round" title="Sonraki parça" :disabled="!mediaAvailable" @click="media('next')"><i class="fa-solid fa-forward-step"></i></button>
          <button v-if="!mediaAvailable" class="tbtn" @click="openApp('Music')"><i class="fa-solid fa-music"></i> Music aç</button>
        </div>
      </div>
    </section>

    <section class="card">
      <h3><i class="fa-solid fa-magnifying-glass"></i> Platform arama</h3>
      <div class="ctl-field-row">
        <select class="ctl-input ctl-select" v-model="platform">
          <option v-for="p in platforms" :key="p.id" :value="p.id">{{ p.label }}</option>
        </select>
        <button class="btn" @click="runPlatformSearch"><i class="fa-solid fa-arrow-up-right-from-square"></i> Ara</button>
      </div>
      <div class="ctl-field-row">
        <input class="ctl-input" v-model="platformQuery" :placeholder="platformPlaceholder" @keyup.enter="runPlatformSearch" />
      </div>
      <div class="ctl-hint">Arama doğrudan bilgisayarın tarayıcısında açılır.</div>
      <div class="ctl-divider"></div>
      <div class="ctl-field-row">
        <input class="ctl-input" v-model="appName" list="ctl-app-list" placeholder="Spotify, Safari, Terminal..." @keyup.enter="runOpenApp" />
        <datalist id="ctl-app-list"><option v-for="a in apps" :key="a" :value="a"></option></datalist>
        <button class="btn" @click="runOpenApp"><i class="fa-solid fa-arrow-up-right-from-square"></i> Aç</button>
      </div>
      <div class="ctl-quick">
        <button v-for="a in quickApps" :key="a" class="ctl-chip is-click" @click="openApp(a)">{{ a }}</button>
      </div>
    </section>

    <section class="card">
      <h3><i class="fa-solid fa-power-off"></i> Güç</h3>
      <div class="ctl-power-grid">
        <button class="ctl-power" @click="runPower('lock', false)"><i class="fa-solid fa-lock"></i><b>Kilitle</b><small>Ekranı kapat</small></button>
        <button class="ctl-power" @click="runPower('sleep', false)"><i class="fa-solid fa-moon"></i><b>Uyku</b><small>Bekleme modu</small></button>
        <button class="ctl-power is-warn" @click="askPower('restart')"><i class="fa-solid fa-rotate-right"></i><b>Yeniden başlat</b><small>Onay gerekir</small></button>
        <button class="ctl-power is-danger" @click="askPower('shutdown')"><i class="fa-solid fa-power-off"></i><b>Kapat</b><small>Onay gerekir</small></button>
      </div>
      <div v-if="powerPending" class="ctl-confirm">
        <span><i class="fa-solid fa-triangle-exclamation"></i> {{ powerPending === "restart" ? "Bilgisayar yeniden başlatılacak." : "Bilgisayar kapatılacak." }} Emin misin?</span>
        <div class="row">
          <button class="btn btn-no" @click="powerPending = ''">Vazgeç</button>
          <button class="btn btn-primary" @click="confirmPower">Onayla</button>
        </div>
      </div>
      <div class="ctl-hint">Kapatma ve yeniden başlatma isteği macOS tarafından onaylanabilir.</div>
    </section>
  </div>

  <section class="card card-wide ctl-files-card">
    <div class="ctl-files-head">
      <div>
        <h3><i class="fa-solid fa-folder-open"></i> Dosya gönder</h3>
        <p>Dosyayı seç, kart yukarı kaydırınca bilgisayara gitsin ve tam olarak açılsın.</p>
      </div>
      <div class="row">
        <button class="tbtn" :disabled="!filesData || !filesData.parent" @click="openDir(filesData ? filesData.parent : '')"><i class="fa-solid fa-arrow-up"></i> Üst</button>
        <button class="tbtn" @click="openDir('')"><i class="fa-solid fa-house"></i> Ev</button>
        <button class="tbtn" @click="openDir('Downloads')"><i class="fa-solid fa-download"></i> İndirilenler</button>
        <button class="tbtn" @click="openDir(filesData ? filesData.inbox : 'AthenaAktarim')"><i class="fa-solid fa-inbox"></i> Aktarım</button>
      </div>
    </div>

    <div class="ctl-drop" :class="{ 'is-over': dragOver }" @dragover.prevent="dragOver = true" @dragleave.prevent="dragOver = false" @drop.prevent="onDrop">
      <input ref="fileInput" class="ctl-hidden" type="file" multiple @change="onFilePick" />
      <i class="fa-solid" :class="uploading ? 'fa-spinner fa-spin' : 'fa-cloud-arrow-up'"></i>
      <div>
        <b>{{ uploading ? "Dosyalar hazırlanıyor..." : "Dosya seç ya da buraya bırak" }}</b>
        <small>Seçilen dosyalar aşağıda kart olarak görünür, göndermek için yukarı kaydır.</small>
      </div>
      <button class="btn" :disabled="uploading" @click="fileInput && fileInput.click()"><i class="fa-solid fa-plus"></i> Dosya seç</button>
    </div>

    <div v-if="queue.length" class="ctl-queue">
      <div class="ctl-queue-head">
        <span><i class="fa-solid fa-arrow-up"></i> Göndermek için yukarı kaydır</span>
        <button class="ctl-link" @click="sendAllQueue"><i class="fa-solid fa-paper-plane"></i> Tümünü gönder</button>
      </div>
      <div class="ctl-send-grid">
        <div v-for="item in queue" :key="item.id" class="ctl-send-item" :class="{ 'is-sending': item.state === 'sending', 'is-done': item.state === 'sent', 'is-error': item.state === 'error', 'is-uploading': item.state === 'uploading' }" :style="sendStyle(item)" @pointerdown="swipeStart($event, item)" @pointermove="swipeMove($event, item)" @pointerup="swipeEnd($event, item)" @pointercancel="swipeCancel($event, item)">
          <div class="ctl-send-track">
            <i class="fa-solid fa-arrow-up"></i>
            <span>Gönder</span>
          </div>
          <div class="ctl-send-card">
            <span class="ctl-send-icon"><i class="fa-solid" :class="queueIcon(item)"></i></span>
            <span class="ctl-send-text">
              <b>{{ item.name }}</b>
              <small v-if="item.state === 'uploading'">Hazırlanıyor...</small>
              <small v-else-if="item.state === 'sending'">Bilgisayara gönderiliyor...</small>
              <small v-else-if="item.state === 'sent'">Bilgisayarda açıldı</small>
              <small v-else-if="item.state === 'error'">{{ item.error || "Gönderilemedi" }}</small>
              <small v-else>{{ fmtBytes(item.size) }} · yukarı kaydır</small>
            </span>
            <span class="ctl-send-actions" @pointerdown.stop @click.stop>
              <button v-if="item.state === 'ready'" title="Gönder" @click="sendQueueItem(item)"><i class="fa-solid fa-paper-plane"></i></button>
              <button title="Kartı kaldır" @click="removeQueueItem(item)"><i class="fa-solid fa-xmark"></i></button>
            </span>
          </div>
          <span class="ctl-send-state"><i class="fa-solid" :class="item.state === 'uploading' || item.state === 'sending' ? 'fa-spinner fa-spin' : item.state === 'sent' ? 'fa-circle-check' : item.state === 'error' ? 'fa-triangle-exclamation' : 'fa-arrow-up'"></i></span>
        </div>
      </div>
    </div>

    <div class="ctl-divider ctl-divider-space"></div>
    <div class="ctl-path"><i class="fa-solid fa-folder"></i> <code>{{ filesData ? filesData.path : "Yükleniyor..." }}</code></div>
    <div v-if="filesError" class="ctl-alert ctl-alert-tight">{{ filesError }}</div>
    <div v-else-if="filesLoading" class="ctl-files-loading"><i class="fa-solid fa-spinner fa-spin"></i> Klasör okunuyor...</div>
    <div v-else-if="!filesData || !filesData.entries.length" class="ctl-files-empty"><i class="fa-regular fa-folder-open"></i> Bu klasör boş.</div>
    <div v-else class="ctl-file-list">
      <div v-for="f in filesData.entries" :key="f.path" class="ctl-file-row">
        <button class="ctl-file-icon" :class="{ 'is-dir': f.dir }" :title="f.dir ? 'Klasörü aç' : 'Dosyayı aç'" @click="f.dir ? openDir(f.path) : fileOpen(f)">
          <i class="fa-solid" :class="f.dir ? 'fa-folder' : fileIcon(f)"></i>
        </button>
        <button class="ctl-file-main" @click="f.dir ? openDir(f.path) : fileOpen(f)">
          <b>{{ f.name }}</b>
          <small>{{ f.dir ? "Klasör" : fmtBytes(f.size) }}<span v-if="f.modified"> · {{ fmtDate(f.modified) }}</span></small>
        </button>
        <div class="ctl-file-actions">
          <button title="Finder'da göster" @click="revealPath(f.path)"><i class="fa-solid fa-magnifying-glass"></i></button>
          <template v-if="!f.dir">
            <button title="İndir" @click="fileDownload(f)"><i class="fa-solid fa-download"></i></button>
            <button title="Bilgisayarda aç" @click="fileSend(f)"><i class="fa-solid fa-up-right-from-square"></i></button>
          </template>
        </div>
      </div>
    </div>
  </section>

  <div v-if="fullscreen" ref="fullscreenEl" class="ctl-fs">
    <div class="ctl-fs-bar">
      <span v-if="screenOn && screenURL" class="ctl-live"><i></i> CANLI</span>
      <span class="ctl-fs-title">{{ status && status.frontmost ? status.frontmost : "Bilgisayar ekranı" }}</span>
      <div class="row">
        <button class="ctl-chip is-click" :class="{ 'is-active': screenControl }" @click="toggleControl">
          <i class="fa-solid fa-computer-mouse"></i> {{ screenControl ? "Tıklama açık" : "Tıklama kapalı" }}
        </button>
        <button class="ctl-chip is-click" :class="{ 'is-active': fsPad }" @click="fsPad = !fsPad"><i class="fa-solid fa-hand-pointer"></i> Touchpad</button>
        <button class="tbtn" @click="closeFullscreen"><i class="fa-solid fa-compress"></i> Çık</button>
      </div>
    </div>
    <div class="ctl-fs-stage" :class="{ 'is-clickable': screenControl }">
      <img v-if="screenURL" :src="screenURL" alt="Bilgisayar ekranı" draggable="false" @click="screenClick" @contextmenu.prevent="screenRightClick" @wheel="screenWheel" />
      <div v-else class="ctl-fs-empty"><i class="fa-solid fa-spinner fa-spin"></i> Kare bekleniyor...</div>
    </div>
    <div class="ctl-fs-foot">
      <template v-if="screenControl">
        <button v-for="m in clickModes" :key="m.id" class="ctl-chip is-click" :class="{ 'is-active': clickMode === m.id }" @click="clickMode = m.id">{{ m.label }}</button>
      </template>
      <span class="ctl-hint">{{ frameTimeText }} · {{ screenSizeText }}</span>
    </div>
    <div v-if="fsPad" class="ctl-fs-pad">
      <div class="ctl-fs-pad-head">
        <span><i class="fa-solid fa-hand-pointer"></i> Touchpad</span>
        <button class="ctl-link" @click="fsPad = false">Kapat</button>
      </div>
      <div class="ctl-touchpad is-compact" :class="{ 'is-active': padActive }" @pointerdown="padDown" @pointermove="padMove" @pointerup="padUp" @pointercancel="padUp" @wheel.prevent="padWheel" @contextmenu.prevent>
        <span class="ctl-pad-grid"></span>
        <span class="ctl-pad-tip">{{ padTip }}</span>
      </div>
      <div class="ctl-pad-actions">
        <button class="tbtn" @click="padClick">Sol</button>
        <button class="tbtn" @click="padRightClick">Sağ</button>
        <button class="tbtn" @click="padDoubleClick">Çift</button>
      </div>
    </div>
  </div>
</div>
</template>
<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from "vue";
import {
  controlMedia,
  controlPower,
  downloadControlFile,
  fetchControlScreen,
  loadControlApps,
  loadControlFiles,
  loadControlStatus,
  openControlApp,
  openControlPath,
  openControlSettings,
  pressControlKey,
  readControlClipboard,
  revealControlPath,
  searchControlPlatform,
  sendControlFile,
  sendControlMouse,
  setControlVolume,
  takeControlScreenshot,
  typeControlText,
  uploadControlFile,
  writeControlClipboard
} from "../api.js";

const status = ref(null);
const statusLoading = ref(false);
const statusError = ref("");
const actionNote = ref("");
const actionError = ref("");
const apps = ref([]);
const electronPermissions = ref(null);

const volumeDraft = ref(0);
const volumeMuted = ref(false);
const appName = ref("");
const platform = ref("youtube");
const platformQuery = ref("");
const typeText = ref("");
const clipboardInfo = ref("");
const powerPending = ref("");
const lastShot = ref(null);
const shotBusy = ref(false);

const screenOn = ref(false);
const screenLoading = ref(false);
const screenURL = ref("");
const screenError = ref("");
const screenControl = ref(true);
const clickMode = ref("click");
const frameAt = ref(0);
const fullscreen = ref(false);
const fullscreenEl = ref(null);
const fsPad = ref(false);
let screenTimer = null;
let screenToken = 0;
let fullscreenOff = null;

const filesData = ref(null);
const filesLoading = ref(false);
const filesError = ref("");
const dragOver = ref(false);
const uploading = ref(false);
const fileInput = ref(null);
const queue = ref([]);
let queueSeq = 0;

const padActive = ref(false);
const padMode = ref("idle");
const padPointers = new Map();
let padLastX = 0;
let padLastY = 0;
let padMoved = 0;
let padAccumX = 0;
let padAccumY = 0;
let padFlush = null;
let padBusy = false;
let padTapTimer = null;
let padSecondTap = false;
let padScrollAccum = 0;
let padScrollLastX = 0;
let padScrollLastY = 0;
let padScrollTimer = null;
let padScrollBusy = false;
let padWheelAccum = 0;
let padWheelTimer = null;

const clickModes = [
  { id: "click", label: "Sol tık" },
  { id: "right", label: "Sağ tık" },
  { id: "double", label: "Çift tık" }
];
const quickApps = ["Safari", "Terminal", "Finder", "Music"];
const platforms = [
  { id: "youtube", label: "YouTube" },
  { id: "youtube_music", label: "YouTube Music" },
  { id: "spotify", label: "Spotify" },
  { id: "google", label: "Google" },
  { id: "github", label: "GitHub" },
  { id: "reddit", label: "Reddit" },
  { id: "x", label: "X" },
  { id: "instagram", label: "Instagram" },
  { id: "tiktok", label: "TikTok" },
  { id: "netflix", label: "Netflix" },
  { id: "twitch", label: "Twitch" },
  { id: "amazon", label: "Amazon" },
  { id: "trendyol", label: "Trendyol" },
  { id: "hepsiburada", label: "Hepsiburada" },
  { id: "linkedin", label: "LinkedIn" }
];
const keyButtons = [
  { label: "Enter", key: "enter", mods: [], title: "Enter" },
  { label: "Esc", key: "escape", mods: [], title: "Escape" },
  { label: "Tab", key: "tab", mods: [], title: "Tab" },
  { label: "⌘ Space", key: "space", mods: ["cmd"], title: "Spotlight" },
  { label: "⌘ Tab", key: "tab", mods: ["cmd"], title: "Uygulama değiştir" },
  { label: "⌘ W", key: "w", mods: ["cmd"], title: "Pencereyi kapat" },
  { label: "←", key: "left", mods: [], title: "Sol ok" },
  { label: "→", key: "right", mods: [], title: "Sağ ok" }
];

const screenReady = computed(() => !!(status.value && status.value.permissions && status.value.permissions.screen_recording));
const accessReady = computed(() => !!(status.value && status.value.permissions && status.value.permissions.accessibility));
const micReady = computed(() => !electronPermissions.value || !!electronPermissions.value.microphone);
const padTip = computed(() => {
  if (padMode.value === "scroll") return "İki parmak kaydırıyor";
  if (padActive.value) return "Hareket ediyor";
  return "Dokun · çift dokun · iki parmak kaydır";
});
const screenPermissionTitle = computed(() => screenReady.value ? "Ekran kaydı izni verilmiş." : "Ekran kaydı izni gerekli: Sistem Ayarları > Gizlilik ve Güvenlik > Ekran Kaydı");
const accessibilityTitle = computed(() => accessReady.value ? "Erişilebilirlik izni verilmiş." : "Fare ve klavye için Erişilebilirlik izni gerekli.");
const platformPlaceholder = computed(() => {
  const item = platforms.find((p) => p.id === platform.value);
  return (item ? item.label : "Platform") + " üzerinde ara...";
});
const volumeIcon = computed(() => {
  if (volumeMuted.value || volumeDraft.value === 0) return "fa-volume-xmark";
  if (volumeDraft.value < 45) return "fa-volume-low";
  return "fa-volume-high";
});
const mediaAvailable = computed(() => !!(status.value && status.value.media && status.value.media.available));
const mediaPlaying = computed(() => !!(status.value && status.value.media && status.value.media.playing));
const mediaTitle = computed(() => {
  const m = status.value && status.value.media;
  if (!m) return "Medya okunuyor...";
  if (m.title) return m.title;
  return m.available ? "Çalan parça yok" : "Medya uygulaması kapalı";
});
const mediaSubtitle = computed(() => {
  const m = status.value && status.value.media;
  if (!m) return "";
  if (m.title) return (m.artist || "Bilinmeyen sanatçı") + (m.source ? " · " + m.source : "");
  return m.hint || "Spotify ya da Music aç.";
});
const mediaStateText = computed(() => {
  const m = status.value && status.value.media;
  if (!m || !m.available) return "Kapalı";
  if (m.playing) return "Çalıyor";
  if (m.state === "paused") return "Duraklatıldı";
  return "Durdu";
});
const mediaIcon = computed(() => {
  const m = status.value && status.value.media;
  return m && m.source === "Spotify" ? "fa-brands fa-spotify" : "fa-solid fa-music";
});
const screenSizeText = computed(() => {
  const s = status.value && status.value.screen;
  if (!s || !s.width) return "Ekran bilgisi yok";
  return s.width + " × " + s.height + (s.scale ? " · " + s.scale + "x" : "");
});
const frameTimeText = computed(() => {
  if (!frameAt.value) return screenOn.value ? "Kare bekleniyor" : "Hazır";
  const d = new Date(frameAt.value);
  const p = (n) => (n < 10 ? "0" + n : "" + n);
  return "Son kare " + p(d.getHours()) + ":" + p(d.getMinutes()) + ":" + p(d.getSeconds());
});
const clickHint = computed(() => {
  if (clickMode.value === "right") return "Sağ tık";
  if (clickMode.value === "double") return "Çift tık";
  return "Sol tık";
});
const showShotLink = computed(() => !!lastShot.value && actionNote.value.startsWith("Görüntü kaydedildi"));

function flashNote(text) {
  actionError.value = "";
  actionNote.value = text || "";
}

function flashError(text) {
  actionNote.value = "";
  actionError.value = text || "İşlem tamamlanamadı.";
}

async function readElectronPermissions() {
  if (!window.athena || typeof window.athena.permissions !== "function") return null;
  try {
    return await window.athena.permissions();
  } catch {
    return null;
  }
}

function applyElectronPermissions(snap) {
  if (!snap) return;
  electronPermissions.value = snap;
  if (!status.value) return;
  status.value.permissions = Object.assign({}, status.value.permissions, {
    accessibility: !!snap.accessibility,
    screen_recording: !!snap.screen_recording,
    screen_status: snap.screen_status || ""
  });
}

async function refreshStatus(refresh) {
  statusLoading.value = true;
  const data = await loadControlStatus(!!refresh);
  statusLoading.value = false;
  if (!data) {
    statusError.value = "Kontrol servisine ulaşılamadı. Arka ucun çalıştığından emin ol.";
    return;
  }
  const snap = await readElectronPermissions();
  if (snap && data.permissions) {
    data.permissions.accessibility = !!snap.accessibility;
    data.permissions.screen_recording = !!snap.screen_recording;
    data.permissions.screen_status = snap.screen_status || "";
    electronPermissions.value = snap;
  }
  statusError.value = "";
  status.value = data;
  if (data.volume) {
    volumeDraft.value = data.volume.level;
    volumeMuted.value = !!data.volume.muted;
  }
}

async function loadApps() {
  const data = await loadControlApps();
  if (data && Array.isArray(data.apps)) apps.value = data.apps;
}

async function applyVolume() {
  const res = await setControlVolume(volumeDraft.value);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  if (res.volume) {
    volumeDraft.value = res.volume.level;
    volumeMuted.value = !!res.volume.muted;
    if (status.value) status.value.volume = res.volume;
  }
}

async function toggleMute() {
  const next = !volumeMuted.value;
  const res = await setControlVolume(volumeDraft.value, next);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  volumeMuted.value = next;
  if (res.volume && status.value) status.value.volume = res.volume;
}

async function media(action) {
  const res = await controlMedia(action);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  if (res.media && status.value) status.value.media = res.media;
}

async function runOpenApp() {
  const name = appName.value.trim();
  if (!name) {
    flashError("Uygulama adı gerekli.");
    return;
  }
  const res = await openControlApp(name);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  flashNote(res.message || name + " açıldı.");
  appName.value = "";
}

async function openApp(name) {
  const res = await openControlApp(name);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  flashNote(res.message || name + " açıldı.");
}

async function runPlatformSearch() {
  const res = await searchControlPlatform(platform.value, platformQuery.value.trim());
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  flashNote("Arama bilgisayarda açıldı.");
}

async function runType() {
  const text = typeText.value;
  if (!text.trim()) {
    flashError("Yazılacak metin gerekli.");
    return;
  }
  const res = await typeControlText(text);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  flashNote(res.message || "Metin yazıldı.");
}

async function readClipboard() {
  const res = await readControlClipboard();
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  typeText.value = res.text || "";
  clipboardInfo.value = res.text ? res.text.length + " karakter panodan alındı" : "Pano boş";
  flashNote(res.text ? "Pano içeriği alındı ve doğrulandı." : "Pano boş.");
}

async function writeClipboard() {
  const text = typeText.value;
  if (!text.trim()) {
    flashError("Panoya yazılacak metin gerekli.");
    return;
  }
  const res = await writeControlClipboard(text);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  const readBack = res.text || "";
  if (readBack === text) {
    clipboardInfo.value = readBack.length + " karakter doğrulandı";
    flashNote("Metin panoya yazıldı ve geri okunarak doğrulandı.");
    return;
  }
  clipboardInfo.value = readBack.length + " karakter geri okundu";
  if (readBack.trim() === text.trim()) {
    flashNote("Metin panoya yazıldı ve doğrulandı.");
    return;
  }
  flashError("Pano içeriği beklenen metinle eşleşmedi. Erişilebilirlik ve Otomasyon izinlerini kontrol et.");
}

async function pressKey(key, mods) {
  const res = await pressControlKey(key, mods);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  flashNote(res.message || "Tuş gönderildi.");
}

function askPower(action) {
  powerPending.value = action;
}

async function confirmPower() {
  const action = powerPending.value;
  if (!action) return;
  powerPending.value = "";
  await runPower(action, true);
}

async function runPower(action, confirm) {
  const res = await controlPower(action, confirm);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  flashNote(res.message || "Güç isteği gönderildi.");
}

function setFrame(blob) {
  const next = URL.createObjectURL(blob);
  const prev = screenURL.value;
  screenURL.value = next;
  frameAt.value = Date.now();
  if (prev) setTimeout(() => URL.revokeObjectURL(prev), 1500);
}

async function tickScreen() {
  if (!screenOn.value) return;
  const token = ++screenToken;
  screenLoading.value = !screenURL.value;
  const res = await fetchControlScreen(fullscreen.value ? 1600 : 960, fullscreen.value ? 70 : 62);
  if (!screenOn.value || token !== screenToken) return;
  screenLoading.value = false;
  if (!res.ok) {
    screenError.value = res.error || "Ekran görüntüsü alınamadı.";
    screenOn.value = false;
    if (screenTimer) clearTimeout(screenTimer);
    screenTimer = null;
    refreshStatus(false);
    return;
  }
  screenError.value = "";
  setFrame(res.blob);
  screenTimer = setTimeout(tickScreen, fullscreen.value ? 900 : 1200);
}

async function startScreen() {
  if (screenOn.value) return;
  screenOn.value = true;
  screenError.value = "";
  if (screenURL.value) {
    URL.revokeObjectURL(screenURL.value);
    screenURL.value = "";
  }
  await tickScreen();
}

function stopScreen() {
  screenOn.value = false;
  screenLoading.value = false;
  screenToken++;
  if (screenTimer) clearTimeout(screenTimer);
  screenTimer = null;
  if (screenURL.value) {
    URL.revokeObjectURL(screenURL.value);
    screenURL.value = "";
  }
}

function toggleControl() {
  screenControl.value = !screenControl.value;
  if (screenControl.value && !screenReady.value) flashNote("Canlı görüntü için Ekran Kaydı, tıklama ve tuşlar için Erişilebilirlik izni gerekir.");
}

function screenPoint(e) {
  const rect = e.currentTarget.getBoundingClientRect();
  const x = (e.clientX - rect.left) / rect.width;
  const y = (e.clientY - rect.top) / rect.height;
  if (x < 0 || x > 1 || y < 0 || y > 1) return null;
  return { x: x, y: y };
}

async function screenClick(e) {
  if (!screenOn.value || !screenURL.value || !screenControl.value) return;
  const p = screenPoint(e);
  if (!p) return;
  const action = clickMode.value;
  const res = await sendControlMouse({ action: action, x: p.x, y: p.y });
  if (!res.ok) flashError(res.error);
}

async function screenRightClick(e) {
  if (!screenOn.value || !screenURL.value || !screenControl.value) return;
  const p = screenPoint(e);
  if (!p) return;
  const res = await sendControlMouse({ action: "right", x: p.x, y: p.y });
  if (!res.ok) flashError(res.error);
}

let wheelTimer = null;
let wheelAccum = 0;
function screenWheel(e) {
  if (!screenOn.value || !screenControl.value) return;
  e.preventDefault();
  wheelAccum += e.deltaY;
  if (wheelTimer) return;
  wheelTimer = setTimeout(async () => {
    const delta = Math.max(-10, Math.min(10, Math.round(-wheelAccum / 80)));
    wheelAccum = 0;
    wheelTimer = null;
    if (!delta) return;
    const res = await sendControlMouse({ action: "scroll", delta: delta });
    if (!res.ok) flashError(res.error);
  }, 140);
}

function padScale(e) {
  const rect = e.currentTarget.getBoundingClientRect();
  const width = status.value && status.value.screen && status.value.screen.width ? status.value.screen.width : 1440;
  return Math.max(1, Math.min(6, width / Math.max(80, rect.width)));
}

function padCentroid() {
  let x = 0;
  let y = 0;
  let count = 0;
  padPointers.forEach((point) => {
    x += point.x;
    y += point.y;
    count++;
  });
  if (!count) return { x: 0, y: 0 };
  return { x: x / count, y: y / count };
}

function cancelPadTap() {
  if (padTapTimer) {
    clearTimeout(padTapTimer);
    padTapTimer = null;
  }
}

function padDown(e) {
  if (e.pointerType === "mouse" && e.button !== 0) return;
  if (padPointers.has(e.pointerId)) return;
  padPointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
  try {
    e.currentTarget.setPointerCapture(e.pointerId);
  } catch {
    void 0;
  }
  if (padPointers.size === 1) {
    if (padTapTimer) {
      clearTimeout(padTapTimer);
      padTapTimer = null;
      padSecondTap = true;
    } else {
      padSecondTap = false;
    }
    padActive.value = true;
    padMode.value = "single";
    padMoved = 0;
    padLastX = e.clientX;
    padLastY = e.clientY;
    padAccumX = 0;
    padAccumY = 0;
    return;
  }
  if (padPointers.size >= 2) {
    cancelPadTap();
    padSecondTap = false;
    padMode.value = "scroll";
    padMoved = 999;
    const start = padCentroid();
    padScrollLastX = start.x;
    padScrollLastY = start.y;
    padScrollAccum = 0;
  }
}

function padMove(e) {
  if (!padPointers.has(e.pointerId)) return;
  padPointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
  if (padMode.value === "scroll") {
    const point = padCentroid();
    const moveX = point.x - padScrollLastX;
    const moveY = point.y - padScrollLastY;
    padScrollLastX = point.x;
    padScrollLastY = point.y;
    if (Math.abs(moveY) >= Math.abs(moveX) * 0.8) {
      padScrollAccum += moveY;
      if (!padScrollTimer) padScrollTimer = setTimeout(flushPadScroll, 60);
    }
    return;
  }
  if (!padActive.value) return;
  const moveX = e.clientX - padLastX;
  const moveY = e.clientY - padLastY;
  const dx = moveX * padScale(e);
  const dy = moveY * padScale(e);
  padMoved += Math.abs(moveX) + Math.abs(moveY);
  padLastX = e.clientX;
  padLastY = e.clientY;
  if (padMoved > 4) cancelPadTap();
  padAccumX += dx;
  padAccumY += dy;
  if (!padFlush) padFlush = setTimeout(flushPad, 40);
}

async function flushPad() {
  padFlush = null;
  if (padBusy) {
    if (padActive.value) padFlush = setTimeout(flushPad, 30);
    return;
  }
  const dx = Math.round(padAccumX);
  const dy = Math.round(padAccumY);
  padAccumX = 0;
  padAccumY = 0;
  if (!dx && !dy) return;
  padBusy = true;
  const res = await sendControlMouse({ action: "move_rel", dx: dx, dy: dy });
  padBusy = false;
  if (!res.ok) {
    padActive.value = false;
    padMode.value = "idle";
    flashError(res.error);
  }
}

async function flushPadScroll() {
  padScrollTimer = null;
  if (padScrollBusy) {
    if (padMode.value === "scroll") padScrollTimer = setTimeout(flushPadScroll, 50);
    return;
  }
  const delta = Math.max(-10, Math.min(10, Math.round(padScrollAccum / 12)));
  padScrollAccum = 0;
  if (!delta) return;
  padScrollBusy = true;
  const res = await sendControlMouse({ action: "scroll", delta: delta });
  padScrollBusy = false;
  if (!res.ok) {
    padActive.value = false;
    padMode.value = "idle";
    flashError(res.error);
    return;
  }
  if (padScrollAccum && !padScrollTimer) padScrollTimer = setTimeout(flushPadScroll, 50);
}

function handlePadTap() {
  padTapTimer = setTimeout(() => {
    padTapTimer = null;
    padClick();
  }, 300);
}

async function padUp(e) {
  const wasTracked = padPointers.delete(e.pointerId);
  try {
    if (e.currentTarget.hasPointerCapture(e.pointerId)) e.currentTarget.releasePointerCapture(e.pointerId);
  } catch {
    void 0;
  }
  if (!wasTracked) return;
  if (padMode.value === "scroll") {
    if (padPointers.size > 0) return;
    padActive.value = false;
    padMode.value = "idle";
    if (padScrollTimer) {
      clearTimeout(padScrollTimer);
      padScrollTimer = null;
    }
    if (padScrollAccum) await flushPadScroll();
    return;
  }
  if (padPointers.size > 0) return;
  padActive.value = false;
  padMode.value = "idle";
  if (padFlush) {
    clearTimeout(padFlush);
    padFlush = null;
  }
  let guard = 0;
  while ((padBusy || padAccumX || padAccumY) && guard < 20) {
    if (padBusy) {
      await new Promise((resolve) => setTimeout(resolve, 15));
    } else {
      await flushPad();
    }
    guard++;
  }
  if (padMoved < 6) {
    if (padSecondTap) {
      padSecondTap = false;
      padRightClick();
    } else {
      handlePadTap();
    }
  }
  padSecondTap = false;
}

async function padClick() {
  const res = await sendControlMouse({ action: "click_current" });
  if (!res.ok) flashError(res.error);
}

async function padRightClick() {
  const res = await sendControlMouse({ action: "right_current" });
  if (!res.ok) flashError(res.error);
}

async function padDoubleClick() {
  const first = await sendControlMouse({ action: "click_current" });
  if (!first.ok) {
    flashError(first.error);
    return;
  }
  await new Promise((resolve) => setTimeout(resolve, 80));
  const second = await sendControlMouse({ action: "click_current" });
  if (!second.ok) flashError(second.error);
}

async function padScroll(delta) {
  const res = await sendControlMouse({ action: "scroll", delta: delta });
  if (!res.ok) flashError(res.error);
}

function padWheel(e) {
  padWheelAccum += e.deltaY;
  if (padWheelTimer) return;
  padWheelTimer = setTimeout(async () => {
    const delta = Math.max(-10, Math.min(10, Math.round(-padWheelAccum / 80)));
    padWheelAccum = 0;
    padWheelTimer = null;
    if (!delta) return;
    const res = await sendControlMouse({ action: "scroll", delta: delta });
    if (!res.ok) flashError(res.error);
  }, 80);
}

async function enterFullscreen() {
  fullscreen.value = true;
  fsPad.value = false;
  await nextTick();
  if (window.athena && typeof window.athena.setFullscreen === "function") {
    window.athena.setFullscreen(true);
  } else {
    const el = fullscreenEl.value;
    if (el && el.requestFullscreen && !document.fullscreenElement) {
      try {
        await el.requestFullscreen();
      } catch {
        flashNote("Tam ekran görünümü açıldı.");
      }
    }
  }
  if (screenOn.value) {
    if (screenTimer) clearTimeout(screenTimer);
    screenTimer = null;
    await tickScreen();
  }
}

function closeFullscreen() {
  if (window.athena && typeof window.athena.setFullscreen === "function") {
    window.athena.setFullscreen(false);
  }
  if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
  fullscreen.value = false;
  fsPad.value = false;
}

function onFullscreenChange() {
  if (!document.fullscreenElement && fullscreen.value) fullscreen.value = false;
}

function onKeydown(e) {
  if (e.key === "Escape" && fullscreen.value) closeFullscreen();
}

async function takeShot() {
  shotBusy.value = true;
  const res = await takeControlScreenshot();
  shotBusy.value = false;
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  lastShot.value = res;
  flashNote("Görüntü kaydedildi: " + res.path);
}

async function openSettings(section) {
  const key = String(section || "").toLowerCase();
  const snap = await readElectronPermissions();
  if (snap) applyElectronPermissions(snap);
  if (key === "screen" && screenReady.value) {
    flashNote("Ekran kaydı izni zaten verilmiş.");
    if (!screenOn.value) await startScreen();
    return;
  }
  if (key === "accessibility" && accessReady.value) {
    flashNote("Erişilebilirlik izni zaten verilmiş.");
    return;
  }
  if (key === "microphone" && snap && snap.microphone) {
    flashNote("Mikrofon izni zaten verilmiş.");
    return;
  }
  if (window.athena && typeof window.athena.requestPermission === "function" && (key === "screen" || key === "accessibility")) {
    const requested = await window.athena.requestPermission(key);
    if (requested) applyElectronPermissions(requested);
    if (key === "screen" && requested && requested.screen_recording) {
      flashNote("Ekran kaydı izni verilmiş. Canlı ekran başlatılıyor.");
      if (!screenOn.value) await startScreen();
      return;
    }
    if (key === "accessibility" && requested && requested.accessibility) {
      flashNote("Erişilebilirlik izni verilmiş.");
      return;
    }
  }
  if (window.athena && typeof window.athena.openPermission === "function") {
    await window.athena.openPermission(key);
    flashNote("İzin ayarları açıldı.");
    return;
  }
  const res = await openControlSettings(section);
  if (!res.ok) flashError(res.error);
}

async function loadFiles(path) {
  filesLoading.value = true;
  const data = await loadControlFiles(path);
  filesLoading.value = false;
  if (!data.ok) {
    filesError.value = data.error;
    return;
  }
  filesError.value = "";
  filesData.value = data;
}

async function openDir(path) {
  await loadFiles(path);
}

async function fileOpen(f) {
  const res = await openControlPath(f.path);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  flashNote(f.name + " açıldı.");
}

async function revealPath(path) {
  const res = await revealControlPath(path);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  flashNote("Finder'da gösteriliyor.");
}

async function fileDownload(f) {
  const res = await downloadControlFile(f.path);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  flashNote(f.name + " indiriliyor.");
}

async function fileSend(f) {
  const res = await sendControlFile(f.path, true);
  if (!res.ok) {
    flashError(res.error);
    return;
  }
  if (res.opened) {
    flashNote(f.name + " bilgisayarda açıldı.");
  } else {
    flashNote(f.name + " gönderildi." + (res.open_error ? " Açılamadı: " + res.open_error : ""));
  }
}

function queueIcon(item) {
  return fileIcon({ name: item.name });
}

function sendStyle(item) {
  const drag = item.drag || 0;
  const opacity = drag < 0 ? Math.max(0.25, 1 + drag / 260) : 1;
  return {
    transform: "translateY(" + drag + "px)",
    opacity: opacity,
    transition: item.dragging ? "none" : "transform 0.28s cubic-bezier(0.22, 0.9, 0.28, 1), opacity 0.28s ease"
  };
}

function swipeStart(e, item) {
  if (item.state !== "ready" || e.button === 2) return;
  item.dragging = true;
  item.startY = e.clientY;
  item.startX = e.clientX;
  item.drag = 0;
  e.currentTarget.setPointerCapture(e.pointerId);
}

function swipeMove(e, item) {
  if (!item.dragging) return;
  const dy = e.clientY - item.startY;
  const dx = e.clientX - item.startX;
  if (Math.abs(dx) > Math.abs(dy) + 24) {
    item.dragging = false;
    item.drag = 0;
    return;
  }
  item.drag = Math.max(-190, Math.min(16, dy));
}

async function swipeEnd(e, item) {
  if (!item.dragging) return;
  item.dragging = false;
  const shouldSend = item.drag <= -82;
  item.drag = 0;
  if (shouldSend) await sendQueueItem(item);
}

function swipeCancel(e, item) {
  item.dragging = false;
  item.drag = 0;
}

async function addFiles(list) {
  const files = Array.from(list || []);
  if (!files.length) return;
  dragOver.value = false;
  uploading.value = true;
  for (const file of files) {
    const item = { id: ++queueSeq, name: file.name, size: file.size, path: "", state: "uploading", error: "", drag: 0, dragging: false };
    queue.value.unshift(item);
    const entry = queue.value[0];
    const res = await uploadControlFile(file, false);
    if (!res.ok) {
      entry.state = "error";
      entry.error = res.error;
      continue;
    }
    entry.path = res.path;
    entry.name = res.name || file.name;
    entry.size = res.size;
    entry.state = "ready";
  }
  uploading.value = false;
  if (queue.value.some((item) => item.state === "ready")) {
    flashNote("Dosyalar hazır. Göndermek için kartı yukarı kaydır.");
  }
  if (queue.value.some((item) => item.state === "error")) {
    const bad = queue.value.find((item) => item.state === "error");
    flashError(bad.error || "Bazı dosyalar hazırlanamadı.");
  }
}

function onFilePick(e) {
  addFiles(e.target.files);
  e.target.value = "";
}

function onDrop(e) {
  dragOver.value = false;
  if (e.dataTransfer && e.dataTransfer.files) addFiles(e.dataTransfer.files);
}

async function sendQueueItem(item) {
  if (!item || item.state !== "ready" || !item.path) return;
  item.state = "sending";
  item.drag = -190;
  const res = await sendControlFile(item.path, true);
  if (!res.ok) {
    item.state = "error";
    item.error = res.error;
    item.drag = 0;
    flashError(res.error);
    return;
  }
  item.state = "sent";
  item.drag = 0;
  setTimeout(() => removeQueueItem(item), 1600);
  if (res.opened) {
    flashNote(item.name + " bilgisayarda açıldı.");
  } else {
    flashNote(item.name + " gönderildi." + (res.open_error ? " Açılamadı: " + res.open_error : ""));
  }
  if (filesData.value && (filesData.value.path === filesData.value.inbox || filesData.value.path === (status.value && status.value.inbox))) {
    await loadFiles(filesData.value.path);
  }
}

async function sendAllQueue() {
  const ready = queue.value.filter((item) => item.state === "ready");
  if (!ready.length) {
    flashError("Gönderilmeye hazır dosya yok.");
    return;
  }
  for (const item of ready) await sendQueueItem(item);
}

function removeQueueItem(item) {
  const index = queue.value.findIndex((entry) => entry.id === item.id);
  if (index >= 0) queue.value.splice(index, 1);
}

function fmtBytes(n) {
  const v = Number(n);
  if (!Number.isFinite(v) || v < 0) return "0 B";
  if (v < 1024) return v + " B";
  if (v < 1024 * 1024) return (v / 1024).toFixed(1) + " KB";
  if (v < 1024 * 1024 * 1024) return (v / (1024 * 1024)).toFixed(1) + " MB";
  return (v / (1024 * 1024 * 1024)).toFixed(1) + " GB";
}

function fmtDate(ts) {
  if (!ts) return "";
  const d = new Date(ts * 1000);
  const p = (n) => (n < 10 ? "0" + n : "" + n);
  return p(d.getDate()) + "." + p(d.getMonth() + 1) + " " + p(d.getHours()) + ":" + p(d.getMinutes());
}

function fileIcon(f) {
  const name = (f.name || "").toLowerCase();
  if (/\.(png|jpe?g|gif|webp|heic|svg)$/.test(name)) return "fa-file-image";
  if (/\.(mp4|mov|mkv|avi|webm)$/.test(name)) return "fa-file-video";
  if (/\.(mp3|wav|m4a|flac|aac)$/.test(name)) return "fa-file-audio";
  if (/\.(pdf)$/.test(name)) return "fa-file-pdf";
  if (/\.(zip|rar|7z|tar|gz)$/.test(name)) return "fa-file-zipper";
  if (/\.(txt|md|docx?|pages|rtf)$/.test(name)) return "fa-file-lines";
  if (/\.(xlsx?|csv|numbers)$/.test(name)) return "fa-file-excel";
  return "fa-file";
}

onMounted(async () => {
  document.addEventListener("fullscreenchange", onFullscreenChange);
  window.addEventListener("keydown", onKeydown);
  if (window.athena && typeof window.athena.onFullscreen === "function") {
    fullscreenOff = window.athena.onFullscreen((on) => {
      if (!on) {
        fullscreen.value = false;
        fsPad.value = false;
      }
    });
  }
  await refreshStatus(false);
  await Promise.all([loadApps(), loadFiles("")]);
  await startScreen();
});

onUnmounted(() => {
  document.removeEventListener("fullscreenchange", onFullscreenChange);
  window.removeEventListener("keydown", onKeydown);
  if (fullscreenOff) fullscreenOff();
  stopScreen();
  if (wheelTimer) clearTimeout(wheelTimer);
  if (padFlush) clearTimeout(padFlush);
  if (padScrollTimer) clearTimeout(padScrollTimer);
  if (padTapTimer) clearTimeout(padTapTimer);
  if (padWheelTimer) clearTimeout(padWheelTimer);
  padPointers.clear();
});
</script>
<style scoped>
.control-panel { max-width: 1160px; }
.ctl-chips { display: flex; gap: 6px; flex-wrap: wrap; align-items: center; }
.ctl-chip { display: inline-flex; align-items: center; gap: 6px; padding: 5px 10px; border-radius: 999px; border: 1px solid var(--border); background: var(--bg); color: var(--muted); font-family: var(--mono); font-size: 10.5px; letter-spacing: 0.04em; text-transform: uppercase; }
.ctl-chip i { font-size: 10px; }
.ctl-chip.is-on { color: #9fe0ac; border-color: rgba(61,154,80,0.4); background: rgba(61,154,80,0.1); }
.ctl-chip.is-off { color: #e8a09b; border-color: rgba(214,84,77,0.4); background: rgba(214,84,77,0.09); }
.ctl-chip.is-click { cursor: pointer; text-transform: none; font-family: var(--font); font-size: 11.5px; letter-spacing: 0; }
.ctl-chip.is-click:hover { border-color: var(--faint); color: var(--text); }
.ctl-chip.is-active { color: #04121c; background: var(--hud); border-color: var(--hud); }
.ctl-flash { display: flex; align-items: center; gap: 8px; margin-bottom: 12px; padding: 10px 13px; border-radius: 9px; font-size: 13px; line-height: 1.45; }
.ctl-flash.is-ok { border: 1px solid rgba(61,154,80,0.35); background: rgba(61,154,80,0.09); color: #b8e6c1; }
.ctl-flash.is-error { border: 1px solid rgba(214,84,77,0.42); background: rgba(214,84,77,0.09); color: #f0b4af; }
.ctl-flash i { flex: none; }
.ctl-link { margin-left: auto; font-size: 12px; font-weight: 650; color: var(--hud); text-decoration: underline; text-underline-offset: 3px; background: none; border: 0; cursor: pointer; }
.ctl-screen-card { padding: 16px; margin-bottom: 12px; }
.ctl-screen-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; flex-wrap: wrap; margin-bottom: 12px; }
.ctl-screen-head h3 { margin: 0; }
.ctl-screen-head p { margin: 4px 0 0; font-size: 12.5px; line-height: 1.5; color: var(--muted); max-width: 560px; }
.ctl-screen-stage { position: relative; display: grid; place-items: center; min-height: 260px; border-radius: 12px; border: 1px solid var(--border); background: #0a0c0e; overflow: hidden; transition: border-color 0.2s ease, box-shadow 0.2s ease; }
.ctl-screen-stage.is-live { border-color: rgba(53,196,255,0.42); box-shadow: inset 0 0 0 1px rgba(53,196,255,0.12); }
.ctl-screen-stage.is-clickable { cursor: crosshair; }
.ctl-screen-stage img { display: block; width: auto; max-width: 100%; height: auto; max-height: 62vh; object-fit: contain; background: #000; user-select: none; -webkit-user-drag: none; touch-action: manipulation; }
.ctl-screen-empty { display: flex; flex-direction: column; align-items: center; gap: 6px; text-align: center; padding: 34px 20px; }
.ctl-screen-empty b { font-size: 15px; font-weight: 650; }
.ctl-screen-empty p { margin: 0; max-width: 440px; font-size: 12.5px; line-height: 1.55; color: var(--muted); }
.ctl-screen-icon { display: grid; place-items: center; width: 54px; height: 54px; border-radius: 16px; margin-bottom: 4px; background: rgba(53,196,255,0.1); color: var(--hud); font-size: 22px; }
.ctl-live { display: inline-flex; align-items: center; gap: 6px; padding: 4px 9px; border-radius: 6px; background: rgba(6,12,16,0.72); border: 1px solid rgba(61,154,80,0.45); font-family: var(--mono); font-size: 9.5px; letter-spacing: 0.1em; color: #9fe0ac; }
.ctl-screen-stage .ctl-live { position: absolute; top: 10px; left: 10px; }
.ctl-live i { width: 6px; height: 6px; border-radius: 50%; background: var(--ok); animation: ctl-live 1.6s ease-in-out infinite; }
@keyframes ctl-live { 50% { opacity: 0.3; } }
.ctl-click-hint { position: absolute; right: 10px; bottom: 10px; padding: 3px 8px; border-radius: 6px; background: rgba(6,12,16,0.72); border: 1px solid var(--border); font-family: var(--mono); font-size: 10px; color: var(--muted); }
.ctl-fs-btn { position: absolute; top: 8px; right: 8px; width: 32px; height: 32px; display: grid; place-items: center; border-radius: 8px; background: rgba(6,12,16,0.72); border: 1px solid var(--border); color: var(--muted); font-size: 12px; }
.ctl-fs-btn:hover { color: var(--hud); border-color: var(--hud); }
.ctl-screen-meta { display: flex; gap: 14px; flex-wrap: wrap; margin-top: 8px; font-family: var(--mono); font-size: 10.5px; color: var(--faint); }
.ctl-screen-meta i { margin-right: 4px; }
.ctl-screen-tools { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin-top: 10px; }
.ctl-alert { margin-top: 12px; padding: 11px 13px; border: 1px solid rgba(201,138,46,0.45); border-radius: 9px; background: rgba(201,138,46,0.08); font-size: 12.5px; line-height: 1.55; color: var(--muted); }
.ctl-alert b { display: block; margin-bottom: 3px; color: #e8c98e; font-weight: 650; }
.ctl-alert-tight { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.ctl-alert-tight b { margin: 0; }
.ctl-alert-tight span { flex: 1; min-width: 220px; }
.ctl-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: start; margin-bottom: 12px; }
.ctl-grid .card { display: flex; flex-direction: column; gap: 9px; }
.ctl-grid .card h3 { margin-bottom: 2px; }
.ctl-card-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.ctl-card-head h3 { margin: 0; }
.ctl-volume-row { display: flex; align-items: center; gap: 10px; }
.ctl-range { flex: 1; min-width: 0; appearance: none; -webkit-appearance: none; height: 6px; border-radius: 999px; background: linear-gradient(90deg, var(--hud) var(--fill, 0%), var(--control) var(--fill, 0%)); outline: none; cursor: pointer; }
.ctl-range::-webkit-slider-thumb { appearance: none; -webkit-appearance: none; width: 16px; height: 16px; border-radius: 50%; border: 2px solid var(--hud); background: var(--text); cursor: pointer; }
.ctl-value { flex: none; width: 32px; text-align: right; font-family: var(--mono); font-size: 12.5px; color: var(--hud); font-weight: 700; }
.ctl-round { display: grid; place-items: center; width: 38px; height: 38px; border-radius: 50%; border: 1px solid var(--border); background: var(--bg); color: var(--text); font-size: 13px; flex: none; transition: background-color 0.15s ease, border-color 0.15s ease; }
.ctl-round:hover:not(:disabled) { background: var(--control-hover); border-color: var(--faint); }
.ctl-round.is-main { width: 46px; height: 46px; background: var(--hud); border-color: var(--hud); color: #04121c; font-size: 15px; }
.ctl-round.is-main:hover:not(:disabled) { background: #5dd1ff; border-color: #5dd1ff; }
.ctl-media { display: flex; flex-direction: column; gap: 9px; margin-top: 2px; padding-top: 10px; border-top: 1px solid var(--border-soft); }
.ctl-media-head { display: flex; align-items: center; gap: 9px; min-width: 0; }
.ctl-media-art { display: grid; place-items: center; width: 36px; height: 36px; border-radius: 10px; flex: none; background: rgba(53,196,255,0.09); border: 1px solid var(--border); color: var(--hud); font-size: 15px; }
.ctl-media-text { flex: 1; min-width: 0; }
.ctl-media-text b { display: block; font-size: 13.5px; font-weight: 650; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ctl-media-text small { display: block; font-size: 11.5px; color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ctl-field-row { display: flex; gap: 8px; align-items: center; }
.ctl-input { flex: 1; min-width: 0; padding: 9px 12px; border-radius: 8px; border: 1px solid var(--border); background: var(--bg); color: var(--text); outline: none; font-size: 13.5px; }
.ctl-input:focus { border-color: var(--primary); }
.ctl-input::placeholder { color: var(--faint); }
.ctl-select { flex: 0 0 160px; cursor: pointer; }
.ctl-quick { display: flex; gap: 5px; flex-wrap: wrap; }
.ctl-divider { height: 1px; background: var(--border-soft); margin: 2px 0; }
.ctl-divider-space { margin: 14px 0 10px; }
.ctl-hint { font-size: 11.5px; line-height: 1.5; color: var(--faint); }
.ctl-textarea { width: 100%; min-height: 104px; resize: vertical; padding: 9px 12px; border-radius: 9px; border: 1px solid var(--border); background: var(--bg); color: var(--text); outline: none; font-family: inherit; font-size: 13.5px; line-height: 1.5; }
.ctl-textarea:focus { border-color: var(--primary); }
.ctl-textarea::placeholder { color: var(--faint); }
.ctl-clip-meta { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; font-family: var(--mono); font-size: 10.5px; color: var(--faint); }
.ctl-clip-meta i { margin-right: 4px; }
.ctl-key-grid { display: flex; flex-wrap: wrap; gap: 5px; }
.ctl-key-grid .tbtn { padding: 6px 10px; font-size: 12px; }
.ctl-power-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 7px; }
.ctl-power { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; padding: 10px 11px; border-radius: 9px; border: 1px solid var(--border); background: var(--bg); text-align: left; transition: border-color 0.15s ease, background-color 0.15s ease; }
.ctl-power:hover { border-color: var(--faint); background: var(--control); }
.ctl-power i { font-size: 14px; color: var(--muted); margin-bottom: 2px; }
.ctl-power b { font-size: 12.5px; font-weight: 650; }
.ctl-power small { font-size: 10.5px; color: var(--faint); }
.ctl-power.is-warn i { color: var(--warn); }
.ctl-power.is-danger i { color: var(--danger); }
.ctl-confirm { display: flex; flex-direction: column; gap: 7px; padding: 10px 11px; border: 1px solid rgba(214,84,77,0.42); border-radius: 9px; background: rgba(214,84,77,0.08); font-size: 12px; line-height: 1.45; color: var(--muted); }
.ctl-confirm i { color: var(--danger); margin-right: 5px; }
.ctl-touchpad { position: relative; display: grid; place-items: center; height: 190px; border-radius: 13px; border: 1px solid rgba(53,196,255,0.28); background: radial-gradient(circle at 50% 40%, rgba(53,196,255,0.12), rgba(10,14,18,0.9) 68%), #0b0f13; overflow: hidden; cursor: grab; touch-action: none; user-select: none; -webkit-user-select: none; }
.ctl-touchpad.is-active { cursor: grabbing; border-color: var(--hud); box-shadow: 0 0 0 1px rgba(53,196,255,0.25), inset 0 0 40px rgba(53,196,255,0.08); }
.ctl-touchpad.is-compact { height: 150px; }
.ctl-pad-grid { position: absolute; inset: 0; background-image: linear-gradient(rgba(53,196,255,0.08) 1px, transparent 1px), linear-gradient(90deg, rgba(53,196,255,0.08) 1px, transparent 1px); background-size: 26px 26px; mask-image: radial-gradient(circle at center, black, transparent 78%); }
.ctl-pad-tip { position: absolute; bottom: 10px; left: 50%; transform: translateX(-50%); font-family: var(--mono); font-size: 10px; letter-spacing: 0.06em; color: var(--faint); text-transform: uppercase; white-space: nowrap; }
.ctl-pad-actions { display: flex; gap: 6px; flex-wrap: wrap; }
.ctl-pad-actions .tbtn { flex: 1; justify-content: center; min-width: 84px; }
.ctl-files-card { padding: 16px; }
.ctl-files-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; flex-wrap: wrap; margin-bottom: 10px; }
.ctl-files-head h3 { margin: 0; }
.ctl-files-head p { margin: 4px 0 0; font-size: 12.5px; color: var(--muted); }
.ctl-path { display: flex; align-items: center; gap: 8px; padding: 8px 11px; border-radius: 8px; background: var(--bg); border: 1px solid var(--border-soft); color: var(--muted); font-size: 12px; }
.ctl-path code { font-family: var(--mono); font-size: 11.5px; color: var(--text); overflow-wrap: anywhere; user-select: text; -webkit-user-select: text; }
.ctl-drop { display: flex; align-items: center; gap: 12px; margin-top: 9px; padding: 13px 14px; border-radius: 10px; border: 1px dashed var(--border); background: var(--bg); transition: border-color 0.15s ease, background-color 0.15s ease; }
.ctl-drop.is-over { border-color: var(--hud); background: rgba(53,196,255,0.06); }
.ctl-drop > i { font-size: 22px; color: var(--hud); flex: none; }
.ctl-drop > div { flex: 1; min-width: 0; }
.ctl-drop b { display: block; font-size: 13px; font-weight: 650; }
.ctl-drop small { display: block; font-size: 11px; color: var(--faint); overflow-wrap: anywhere; }
.ctl-drop .btn { flex: none; }
.ctl-hidden { display: none; }
.ctl-queue { margin-top: 12px; }
.ctl-queue-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 7px; font-family: var(--mono); font-size: 10px; letter-spacing: 0.05em; text-transform: uppercase; color: var(--faint); }
.ctl-queue-head .ctl-link { margin-left: 0; text-transform: none; letter-spacing: 0; font-family: var(--font); font-size: 12px; }
.ctl-send-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(250px, 1fr)); gap: 9px; }
.ctl-send-item { position: relative; min-height: 74px; border-radius: 11px; overflow: hidden; touch-action: none; cursor: grab; background: rgba(53,196,255,0.06); border: 1px solid rgba(53,196,255,0.18); }
.ctl-send-item.is-sending, .ctl-send-item.is-done { cursor: default; }
.ctl-send-item.is-error { border-color: rgba(214,84,77,0.4); background: rgba(214,84,77,0.06); }
.ctl-send-track { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 2px; color: var(--hud); font-family: var(--mono); font-size: 9px; letter-spacing: 0.1em; text-transform: uppercase; }
.ctl-send-track i { font-size: 17px; }
.ctl-send-card { position: relative; z-index: 1; display: flex; align-items: center; gap: 10px; min-height: 74px; padding: 10px 11px; background: var(--panel); border-radius: 10px; }
.ctl-send-item.is-done .ctl-send-card { background: rgba(61,154,80,0.1); }
.ctl-send-item.is-error .ctl-send-card { background: rgba(214,84,77,0.07); }
.ctl-send-icon { display: grid; place-items: center; width: 38px; height: 38px; flex: none; border-radius: 10px; border: 1px solid var(--border); background: var(--bg); color: var(--hud); font-size: 15px; }
.ctl-send-text { flex: 1; min-width: 0; }
.ctl-send-text b { display: block; font-size: 12.5px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ctl-send-text small { display: block; font-family: var(--mono); font-size: 10px; color: var(--faint); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ctl-send-item.is-error .ctl-send-text small { color: #e8a09b; }
.ctl-send-actions { display: flex; gap: 1px; flex: none; }
.ctl-send-actions button { width: 27px; height: 27px; display: grid; place-items: center; border-radius: 6px; color: var(--faint); font-size: 11px; }
.ctl-send-actions button:hover { color: var(--hud); background: var(--control); }
.ctl-send-state { position: absolute; top: 7px; right: 8px; font-size: 10px; color: var(--faint); }
.ctl-send-item.is-sending .ctl-send-state { color: var(--hud); }
.ctl-send-item.is-done .ctl-send-state { color: #9fe0ac; }
.ctl-send-item.is-error .ctl-send-state { color: var(--danger); }
.ctl-files-loading, .ctl-files-empty { display: flex; align-items: center; justify-content: center; gap: 8px; padding: 26px 12px; margin-top: 9px; border: 1px dashed var(--border); border-radius: 9px; color: var(--faint); font-size: 12.5px; }
.ctl-file-list { max-height: 340px; overflow-y: auto; margin-top: 9px; border-top: 1px solid var(--border-soft); }
.ctl-file-row { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; align-items: center; gap: 9px; padding: 6px 4px; border-bottom: 1px solid var(--border-soft); }
.ctl-file-row:hover { background: rgba(255,255,255,0.025); }
.ctl-file-icon { display: grid; place-items: center; width: 30px; height: 30px; border-radius: 8px; background: var(--bg); border: 1px solid var(--border-soft); color: var(--muted); font-size: 13px; flex: none; }
.ctl-file-icon.is-dir { color: var(--hud); }
.ctl-file-main { min-width: 0; text-align: left; padding: 2px 0; }
.ctl-file-main b { display: block; font-size: 12.5px; font-weight: 550; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ctl-file-main small { display: block; font-family: var(--mono); font-size: 10px; color: var(--faint); }
.ctl-file-actions { display: flex; gap: 1px; align-items: center; }
.ctl-file-actions button { width: 27px; height: 27px; border-radius: 6px; display: grid; place-items: center; color: var(--faint); font-size: 11px; }
.ctl-file-actions button:hover { color: var(--hud); background: var(--control); }
.ctl-fs { position: fixed; inset: 0; z-index: 9999; display: flex; flex-direction: column; background: #05080b; }
.ctl-fs-bar { display: flex; align-items: center; gap: 12px; padding: 10px 14px; border-bottom: 1px solid var(--border); background: rgba(12,18,23,0.96); }
.ctl-fs-title { flex: 1; min-width: 0; font-size: 13px; font-weight: 600; color: var(--text); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ctl-fs-stage { flex: 1; display: grid; place-items: center; overflow: hidden; padding: 8px; }
.ctl-fs-stage.is-clickable { cursor: crosshair; }
.ctl-fs-stage img { display: block; max-width: 100%; max-height: 100%; width: auto; height: auto; object-fit: contain; background: #000; user-select: none; -webkit-user-drag: none; touch-action: manipulation; }
.ctl-fs-empty { display: flex; align-items: center; gap: 8px; color: var(--faint); font-size: 13px; }
.ctl-fs-foot { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; padding: 8px 14px; border-top: 1px solid var(--border); background: rgba(12,18,23,0.96); }
.ctl-fs-foot .ctl-hint { margin-left: auto; font-family: var(--mono); font-size: 10px; }
.ctl-fs-pad { position: absolute; right: 16px; bottom: 62px; width: 300px; padding: 10px; border-radius: 14px; border: 1px solid rgba(53,196,255,0.3); background: rgba(10,15,20,0.96); box-shadow: 0 18px 50px rgba(0,0,0,0.55); display: flex; flex-direction: column; gap: 8px; }
.ctl-fs-pad-head { display: flex; align-items: center; justify-content: space-between; font-size: 11.5px; font-weight: 600; color: var(--muted); }
.ctl-fs-pad-head .ctl-link { font-size: 11.5px; }
@media (max-width: 700px) {
  .ctl-grid { grid-template-columns: 1fr; }
  .ctl-screen-head { flex-direction: column; }
  .ctl-screen-stage { min-height: 190px; }
  .ctl-screen-stage img { max-height: 45vh; }
  .ctl-power-grid { grid-template-columns: 1fr; }
  .ctl-file-row { grid-template-columns: auto minmax(0, 1fr); }
  .ctl-file-actions { grid-column: 2; justify-content: flex-end; }
  .ctl-drop { align-items: flex-start; flex-wrap: wrap; }
  .ctl-drop .btn { width: 100%; }
  .ctl-field-row { flex-wrap: wrap; }
  .ctl-field-row .btn { width: 100%; }
  .ctl-select { flex: 1 0 100%; }
  .ctl-alert-tight { align-items: flex-start; }
  .ctl-alert-tight .btn { width: 100%; }
  .ctl-touchpad { height: 160px; }
  .ctl-fs-pad { right: 8px; left: 8px; bottom: 58px; width: auto; }
  .ctl-fs-bar { flex-wrap: wrap; }
  .ctl-fs-title { flex: 1 0 100%; order: 3; }
  .ctl-fs-foot .ctl-hint { margin-left: 0; }
  .ctl-send-grid { grid-template-columns: 1fr; }
}
@media (prefers-reduced-motion: reduce) {
  .ctl-live i { animation: none; }
  .ctl-screen-stage, .ctl-drop, .ctl-power { transition: none; }
}
</style>
