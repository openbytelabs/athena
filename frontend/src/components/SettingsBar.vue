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
<h3><i class="fa-solid fa-server"></i> Sunucu bağlantısı</h3>
<p>Arka uç bu bilgisayarda çalışır. Telefon gibi diğer cihazlar Tailscale veya aynı Wi-Fi ağı üzerinden alttaki adreslerden bağlanabilir.</p>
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
</div>
<div class="field">
<label>Oturum</label>
<input v-model="store.session" placeholder="web" autocomplete="off" />
</div>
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
<span>Proje <strong>Project Athena</strong></span>
<span>Sürüm <strong>1.0.0</strong></span>
</div>
</div>
</div>
<div v-if="tab === 'hesap'" class="card-grid">
<div class="card">
<h3><i class="fa-solid fa-server"></i> Ana sunucu</h3>
<p>Hesap, sohbet ve çağrılar bu sunucu üzerinden çalışır. Buraya yalnızca istemci kimliği ve istemci anahtarı girilir; master anahtarı asla girilmez.</p>
<div class="field">
<label>Sunucu adresi</label>
<input v-model="mainUrl" placeholder="https://athenaproxy.yigitkabak.tr" autocomplete="off" />
</div>
<div class="field">
<label>İstemci kimliği</label>
<input v-model="mainClientId" placeholder="cli_..." autocomplete="off" />
</div>
<div class="field">
<label>İstemci anahtarı</label>
<input v-model="mainClientSecret" type="password" placeholder="csk_..." autocomplete="off" />
</div>
<div class="row">
<button class="btn btn-primary" @click="saveMain"><i class="fa-solid fa-floppy-disk"></i> Kaydet</button>
</div>
</div>
<div class="card">
<h3><i class="fa-solid fa-user"></i> Hesap</h3>
<div v-if="main.user" class="account-box">
<div class="account-row"><span>Ad</span><b>{{ main.user.name || "—" }}</b></div>
<div class="account-row"><span>E-posta</span><b>{{ main.user.email }}</b></div>
<div class="row">
<button class="btn" @click="refreshAccount"><i class="fa-solid fa-rotate-right"></i> Yenile</button>
<button class="btn" @click="logout"><i class="fa-solid fa-right-from-bracket"></i> Çıkış yap</button>
</div>
</div>
<template v-else>
<div class="auth-switch">
<button :class="{ 'is-active': authMode === 'login' }" @click="authMode = 'login'">Giriş yap</button>
<button :class="{ 'is-active': authMode === 'register' }" @click="authMode = 'register'">Hesap oluştur</button>
</div>
<div class="field">
<label>E-posta</label>
<input v-model="authEmail" type="email" placeholder="ornek@eposta.com" autocomplete="username" />
</div>
<div v-if="authMode === 'register'" class="field">
<label>Ad</label>
<input v-model="authName" placeholder="Adın" autocomplete="name" />
</div>
<div class="field">
<label>Şifre</label>
<input v-model="authPassword" type="password" :placeholder="authMode === 'register' ? 'En az 10 karakter' : 'Şifren'" autocomplete="current-password" />
</div>
<div class="row">
<button class="btn btn-primary" :disabled="main.busy" @click="submitAuth"><i class="fa-solid fa-user-check"></i> {{ main.busy ? "Bekle..." : (authMode === "login" ? "Giriş yap" : "Hesap oluştur") }}</button>
</div>
</template>
<div v-if="main.notice" class="account-ok">{{ main.notice }}</div>
<div v-if="main.error" class="account-err">{{ main.error }}</div>
<p class="side-note">Sesli arama için giriş zorunludur. Şifre en az 10 karakter olmalı.</p>
</div>
<div class="card">
<h3><i class="fa-solid fa-desktop"></i> Bu bilgisayar</h3>
<p>Aynı hesaba giriş yapan iPhone, bu bilgisayarı hesap üzerinden bulur. Ayrıca IP, Tailscale veya anahtar girmen gerekmez.</p>
<div class="account-box">
<div class="account-row">
<span>Durum</span>
<b>{{ computerLinked ? (computerSameUser ? "Hesaba bağlı" : "Başka hesaba bağlı") : "Bağlı değil" }}</b>
</div>
<div v-if="computerLinked" class="account-row"><span>Cihaz</span><b>{{ computer.server_id }}</b></div>
<div v-if="computerLinked && computer.last_error" class="account-row"><span>Son hata</span><b>{{ computer.last_error }}</b></div>
<div class="row">
<button v-if="!computerLinked || !computerSameUser" class="btn btn-primary" :disabled="computerBusy || !main.token" @click="linkComputer">
<i class="fa-solid fa-link"></i> {{ computerBusy ? "Bağlanıyor..." : "Bu bilgisayarı hesaba bağla" }}
</button>
<button v-else class="btn" :disabled="computerBusy" @click="unlinkComputer">
<i class="fa-solid fa-link-slash"></i> {{ computerBusy ? "Bekle..." : "Bağlantıyı kaldır" }}
</button>
<button class="btn" :disabled="computerBusy" @click="loadComputer"><i class="fa-solid fa-rotate-right"></i> Durumu yenile</button>
</div>
</div>
<div v-if="computerNotice" class="account-ok">{{ computerNotice }}</div>
<div v-if="computerError" class="account-err">{{ computerError }}</div>
<p class="side-note">Bağlantı bu bilgisayarda kalıcıdır. Uygulama yeniden açıldığında otomatik olarak hesaba döner.</p>
</div>
</div>
<div v-if="tab === 'phone'" class="card-grid">
<div class="card card-wide phone-card">
<div class="phone-hero">
<div>
<div class="phone-kicker">Tailscale köprüsü</div>
<h3><i class="fa-solid fa-mobile-screen-button"></i> Telefon erişimi</h3>
</div>
<span class="phone-state" :class="{ 'is-on': phone.active, 'is-error': phone.error }"><span class="rail-dot" :class="phone.active ? 'is-on' : (phone.error ? 'is-off' : '')"></span>{{ phoneStateLabel }}</span>
</div>
<p>Telefonda mikrofon izni için tarayıcı güvenli adres ister. Tailscale sertifikasıyla HTTPS açar; adresi telefondan açtığında ses izni çalışır. Kopyala bağlantısı erişim anahtarını da taşır, telefonda bir kez açıldığında anahtar saklanır.</p>
<div class="proto-grid" role="group" aria-label="Telefon protokolü">
<button class="proto-btn" :class="{ 'is-active': phone.mode === 'auto' }" :disabled="store.phoneSaving" @click="setPhoneMode('auto')"><b>OTOMATİK</b><small>Tailscale varsa HTTPS dener.</small></button>
<button class="proto-btn" :class="{ 'is-active': phone.mode === 'on' }" :disabled="store.phoneSaving" @click="setPhoneMode('on')"><b>HTTPS</b><small>Sertifikayı zorunlu tut, mikrofon açılır.</small></button>
<button class="proto-btn" :class="{ 'is-active': phone.mode === 'off' }" :disabled="store.phoneSaving" @click="setPhoneMode('off')"><b>HTTP</b><small>Yalnızca ağ içi, ses izni yok.</small></button>
</div>
<div class="phone-readout">
<div class="phone-readout-label">Telefonda aç</div>
<div class="phone-url">
<code>{{ phoneUrl || "HTTPS henüz hazır değil" }}</code>
<button v-if="phoneUrl" class="tbtn phone-copy" @click="copyPhone"><i class="fa-solid fa-copy"></i> Kopyala</button>
</div>
<div class="phone-facts">
<div class="phone-fact"><span>Tailscale</span><b>{{ phone.tailscale ? (phone.ip || "bağlı") : "kapalı" }}</b></div>
<div class="phone-fact"><span>Makine</span><b>{{ phone.magic_dns || "bulunamadı" }}</b></div>
<div class="phone-fact"><span>Sertifika</span><b>{{ phone.cert_until ? fmtPhoneCert(phone.cert_until) : "yok" }}</b></div>
<div class="phone-fact"><span>Port</span><b>{{ phone.port || "8443" }}</b></div>
</div>
</div>
<div class="row">
<div class="field" style="flex:1; min-width:180px">
<label>Makine adı</label>
<input v-model="phoneHost" placeholder="cihaz.tailnet.ts.net" autocomplete="off" />
</div>
<div class="field" style="width:120px">
<label>HTTPS portu</label>
<input v-model="phonePort" inputmode="numeric" placeholder="8443" autocomplete="off" />
</div>
<button class="btn btn-primary" :disabled="store.phoneSaving" @click="savePhoneSettings"><i class="fa-solid fa-floppy-disk"></i> {{ store.phoneSaving ? "Deneniyor..." : "Kaydet ve dene" }}</button>
</div>
<div v-if="phone.error" class="phone-alert">
<b>{{ phone.error }}</b>
<span>{{ phone.hint }}</span>
<button class="tbtn" style="margin-top:8px" :disabled="store.phoneSaving" @click="retryPhone"><i class="fa-solid fa-rotate-right"></i> Yeniden dene</button>
</div>
<div class="phone-steps"><b>Tek seferlik:</b> Tailscale yönetim panelinde DNS bölümünden HTTPS Certificates açık olmalı. Telefonda {{ phoneUrl || "HTTPS adresini" }} aç, mikrofon iznini ver. Aynı tailnet üzerinden ağ dışından da çalışır.</div>
</div>
<div class="card">
<h3><i class="fa-solid fa-arrow-up-right-from-square"></i> Telefon uygulaması</h3>
<p>Athena iOS uygulamasının adresini ya da bağlantı şemasını buraya gir. Kaydettiğinde tarayıcıda saklanır, Aç düğmesi bu adrese yönlendirir.</p>
<div class="field">
<label>Uygulama adresi</label>
<input v-model="phoneAppUrl" placeholder="athena:// veya https://telefon.example" autocomplete="off" />
<span class="hint">Adres şeması yoksa https:// eklenir. Derin bağlantılar olduğu gibi açılır.</span>
</div>
<div class="row">
<button class="btn btn-primary" :disabled="!phoneAppUrl.trim()" @click="openPhoneApp"><i class="fa-solid fa-arrow-up-right-from-square"></i> Aç</button>
<button class="btn" :disabled="!phoneAppUrl.trim()" @click="copyPhoneApp"><i class="fa-solid fa-copy"></i> Kopyala</button>
</div>
<div v-if="phoneAppError" class="phone-alert"><b>{{ phoneAppError }}</b></div>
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
<h3><i class="fa-solid fa-user-gear"></i> Hesap modeli ekle</h3>
<p>Kendi API anahtarınla kendi modelini hesabına bağla. Anahtar yalnızca ana sunucuda şifreli saklanır, tarayıcıya geri dönmez. Model seçiliyken sohbetler bu sağlayıcı üzerinden yürür.</p>
<template v-if="main.user">
<div class="field">
<label>Etiket</label>
<input v-model="apLabel" placeholder="Örn. Kendi OpenAI hesabım" autocomplete="off" />
</div>
<div class="field">
<label>Tür</label>
<select v-model="apType" class="sel">
<option value="openai">OpenAI uyumlu (OpenAI, Groq, Ollama, llama.cpp)</option>
<option value="anthropic">Anthropic</option>
</select>
</div>
<div class="field">
<label>Adres</label>
<input v-model="apBase" :placeholder="apType === 'anthropic' ? 'https://api.anthropic.com' : 'https://api.openai.com/v1'" autocomplete="off" />
</div>
<div class="field">
<label>API anahtarı</label>
<input v-model="apKey" type="password" placeholder="Yerel servislerde boş bırakılabilir" autocomplete="off" />
</div>
<div class="field">
<label>Model adı</label>
<input v-model="apModel" placeholder="Örn. gpt-4.1-mini ya da claude-sonnet-4-5" autocomplete="off" />
</div>
<div class="row">
<button class="btn btn-primary" :disabled="main.providersBusy" @click="addAccountProvider"><i class="fa-solid fa-plus"></i> {{ main.providersBusy ? "Ekleniyor..." : "Hesaba ekle" }}</button>
</div>
</template>
<p v-else class="appr-empty">Hesap modeli eklemek için Hesap bölümünden giriş yap.</p>
</div>
<div class="card card-wide">
<h3><i class="fa-solid fa-user-shield"></i> Hesap modelleri</h3>
<p>Seçili model tüm sohbetlerde kullanılır. Test bağlantıyı doğrular; Kullan seçili modeli etkinleştirir.</p>
<div v-if="!main.user" class="appr-empty">Giriş yapılmadı.</div>
<div v-else-if="!main.providers.length" class="appr-empty">Henüz hesap modeli yok. Soldan ekleyebilirsin.</div>
<div v-for="p in main.providers" :key="p.id" class="pv-row">
<span class="rail-dot" :class="p.selected ? 'is-on' : (p.status === 'active' ? '' : 'is-off')"></span>
<div class="key-info">
<div class="key-label">{{ p.label }}{{ p.selected ? " · seçili" : "" }}</div>
<div class="key-sub">{{ p.type }} · {{ p.model }} · {{ p.base_url }}{{ p.has_key ? "" : " · anahtarsız" }}{{ p.last_test_at ? (p.last_test_ok ? " · test tamam" : " · test başarısız") : "" }}</div>
</div>
<button class="tbtn" :disabled="main.providersBusy" @click="testAccountProvider(p.id)"><i class="fa-solid fa-plug"></i> Test</button>
<button v-if="!p.selected" class="tbtn" :disabled="main.providersBusy || p.status !== 'active'" @click="useAccountProvider(p.id)"><i class="fa-solid fa-check"></i> Kullan</button>
<button v-else class="tbtn" :disabled="main.providersBusy" @click="releaseAccountProvider(p.id)"><i class="fa-solid fa-xmark"></i> Bırak</button>
<button class="tbtn" :disabled="main.providersBusy" @click="removeAccountProvider(p.id)"><i class="fa-solid fa-trash"></i></button>
</div>
<div v-if="main.providerError" class="account-err">{{ main.providerError }}</div>
<div v-if="main.providerNotice" class="account-ok">{{ main.providerNotice }}</div>
</div>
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
<p>Ana ekranın soluna veya sağına bilgi kutucuğu koyar. Athena'ya söyleyerek de ekletebilirsin.</p>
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
<div class="set-note">Değişiklikler anında uygulanır.</div>
</div>
</div>
</div>
</template>
<script setup>
import { computed, onMounted, ref, watch } from "vue";
import { addEvent, addMemory, addProvider, addWidget, checkHealth, deleteEvent, deleteMemory, deleteProvider, deleteWidget, loadEvents, loadKeys, loadMemory, loadPhone, loadPlatform, loadProviders, loadWidgets, runIntegrationTest, saveChatModel, saveKeys, savePhone, saveToken, setView, speakText, store, testProvider, updateWidget } from "../api.js";
import { main, mainActivateProvider, mainAddProvider, mainComputerStatus, mainDeactivateProvider, mainDeleteProvider, mainLinkComputer, mainLoadProviders, mainLogin, mainLogout, mainRefreshMe, mainRegister, mainTestProvider, mainUnlinkComputer, saveMainConfig } from "../mainapi.js";
const sections = [
  { id: "genel", label: "Genel", icon: "fa-solid fa-gear", group: "Genel" },
  { id: "hesap", label: "Hesap", icon: "fa-solid fa-user", group: "Genel" },
  { id: "phone", label: "Telefon", icon: "fa-solid fa-mobile-screen-button", group: "Genel" },
  { id: "erisim", label: "Erişim", icon: "fa-solid fa-shield-halved", group: "Genel" },
  { id: "modeller", label: "Modeller", icon: "fa-solid fa-layer-group", group: "Asistan" },
  { id: "hafiza", label: "Hafıza", icon: "fa-solid fa-brain", group: "Asistan" },
  { id: "kutucuk", label: "Kutucuklar", icon: "fa-solid fa-table-cells-large", group: "Asistan" },
  { id: "takvim", label: "Takvim", icon: "fa-solid fa-calendar-days", group: "Asistan" }
];
const setQuery = ref("");
const mainUrl = ref(main.url || "");
const mainClientId = ref(main.clientId || "");
const mainClientSecret = ref(main.clientSecret || "");
const authMode = ref("login");
const authEmail = ref("");
const authName = ref("");
const authPassword = ref("");
const computer = ref(null);
const computerBusy = ref(false);
const computerNotice = ref("");
const computerError = ref("");
const computerLinked = computed(() => !!(computer.value && computer.value.node && computer.value.server_id));
const computerSameUser = computed(() => {
  const linked = String((computer.value || {}).user_id || "");
  const current = String((main.user || {}).id || "");
  if (!linked || !current) return true;
  return linked === current;
});
async function loadComputer() {
  try {
    computer.value = await mainComputerStatus();
    computerError.value = "";
  } catch {
    computer.value = null;
  }
}
async function linkComputer() {
  computerBusy.value = true;
  computerNotice.value = "";
  computerError.value = "";
  saveMainConfig({ url: mainUrl.value, clientId: mainClientId.value, clientSecret: mainClientSecret.value });
  try {
    const out = await mainLinkComputer();
    computer.value = out || null;
    computerNotice.value = "Bu bilgisayar hesaba bağlandı.";
    await loadComputer();
  } catch (err) {
    computerError.value = err.message || "Bu bilgisayar hesaba bağlanamadı.";
  } finally {
    computerBusy.value = false;
  }
}
async function unlinkComputer() {
  computerBusy.value = true;
  computerNotice.value = "";
  computerError.value = "";
  try {
    await mainUnlinkComputer();
    computerNotice.value = "Bilgisayar bağlantısı kaldırıldı.";
    await loadComputer();
  } catch (err) {
    computerError.value = err.message || "Bilgisayar bağlantısı kaldırılamadı.";
  } finally {
    computerBusy.value = false;
  }
}

function saveMain() {
  if (!mainUrl.value.trim()) {
    main.error = "Sunucu adresi gerekli.";
    return;
  }
  saveMainConfig({ url: mainUrl.value, clientId: mainClientId.value, clientSecret: mainClientSecret.value });
  main.notice = "Ana sunucu ayarları kaydedildi.";
  main.error = "";
}
async function submitAuth() {
  const email = authEmail.value.trim();
  const password = authPassword.value;
  if (!email || !password) {
    main.error = "E-posta ve şifre gerekli.";
    return;
  }
  const out = authMode.value === "login"
    ? await mainLogin(email, password)
    : await mainRegister(email, password, authName.value.trim());
  if (out) {
    authEmail.value = "";
    authName.value = "";
    authPassword.value = "";
    await loadComputer();
  }
}
async function logout() {
  if (computerLinked.value) {
    try { await mainUnlinkComputer(); } catch {}
  }
  await mainLogout();
  await loadComputer();
}
async function refreshAccount() {
  await mainRefreshMe();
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
const phone = computed(() => store.phone || {});
const phoneHost = ref("");
const phonePort = ref("8443");
const phoneUrl = computed(() => phone.value.url || "");
const phoneConnectUrl = computed(() => phone.value.connect_url || phoneUrl.value);
const phoneAppUrl = ref(localStorage.getItem("athena.phone-app-url") || "");
const phoneAppError = ref("");
watch(phoneAppUrl, (v) => {
  localStorage.setItem("athena.phone-app-url", v);
  phoneAppError.value = "";
});
function normalizePhoneAppUrl(raw) {
  const v = raw.trim();
  if (!v) return "";
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(v)) return v;
  return "https://" + v;
}
function openPhoneApp() {
  const url = normalizePhoneAppUrl(phoneAppUrl.value);
  if (!url || url === "https://") {
    phoneAppError.value = "Geçerli bir adres gir.";
    return;
  }
  phoneAppError.value = "";
  try {
    if (/^https?:\/\//i.test(url)) {
      const opened = window.open(url, "_blank");
      if (opened) opened.opener = null;
      else window.location.href = url;
    } else {
      window.location.href = url;
    }
  } catch {
    phoneAppError.value = "Adres açılamadı. Bağlantı şemasını kontrol et.";
  }
}
async function copyPhoneApp() {
  const url = normalizePhoneAppUrl(phoneAppUrl.value);
  if (!url || url === "https://") return;
  try {
    await navigator.clipboard.writeText(url);
    store.caption = "Telefon uygulaması adresi kopyalandı.";
    return;
  } catch {}
  try {
    const el = document.createElement("textarea");
    el.value = url;
    document.body.appendChild(el);
    el.select();
    document.execCommand("copy");
    document.body.removeChild(el);
    store.caption = "Telefon uygulaması adresi kopyalandı.";
  } catch {}
}
const phoneStateLabel = computed(() => {
  if (phone.value.active) return "HTTPS açık";
  if (phone.value.error) return "Kurulum gerekli";
  if (phone.value.mode === "off") return "HTTP";
  return "Hazır değil";
});
watch(phone, (p) => {
  if (!p) return;
  phoneHost.value = p.host || p.magic_dns || "";
  phonePort.value = p.port || "8443";
}, { immediate: true });
function fmtPhoneCert(ts) {
  if (!ts) return "yok";
  return new Date(ts * 1000).toLocaleDateString("tr-TR");
}
async function setPhoneMode(mode) {
  await savePhone({ mode: mode, host: phoneHost.value.trim(), port: phonePort.value.trim() });
}
async function savePhoneSettings() {
  await savePhone({ mode: phone.value.mode || "auto", host: phoneHost.value.trim(), port: phonePort.value.trim() });
}
async function retryPhone() {
  await setPhoneMode(phone.value.mode || "auto");
}
async function copyPhone() {
  if (!phoneConnectUrl.value) return;
  try {
    await navigator.clipboard.writeText(phoneConnectUrl.value);
    store.caption = "Telefon bağlantısı kopyalandı.";
    return;
  } catch {}
  try {
    const el = document.createElement("textarea");
    el.value = phoneConnectUrl.value;
    document.body.appendChild(el);
    el.select();
    document.execCommand("copy");
    document.body.removeChild(el);
    store.caption = "Telefon bağlantısı kopyalandı.";
  } catch {}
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
const apLabel = ref("");
const apType = ref("openai");
const apBase = ref("");
const apKey = ref("");
const apModel = ref("");
async function addAccountProvider() {
  if (!apModel.value.trim()) {
    main.providerError = "Model adı gerekli.";
    return;
  }
  const out = await mainAddProvider({ label: apLabel.value, type: apType.value, base_url: apBase.value, api_key: apKey.value, model: apModel.value });
  if (out) {
    apLabel.value = "";
    apBase.value = "";
    apKey.value = "";
    apModel.value = "";
  }
}
async function testAccountProvider(id) { await mainTestProvider(id); }
async function useAccountProvider(id) {
  const ok = await mainActivateProvider(id);
  if (ok) saveChatModel("account");
}
async function releaseAccountProvider(id) {
  const ok = await mainDeactivateProvider(id);
  if (ok && store.chatModel === "account") saveChatModel("auto");
}
async function removeAccountProvider(id) {
  const ok = await mainDeleteProvider(id);
  if (ok && store.chatModel === "account" && !main.providerActiveId) saveChatModel("auto");
}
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
function testVoice() { speakText("Athena hazır. Nasıl yardımcı olabilirim?"); }
function addMem() {
  addMemory(memText.value);
  memText.value = "";
}
function delMem(id) { deleteMemory(id); }
watch(tab, (v) => {
  if (v === "phone") loadPhone();
  if (v === "hesap") loadComputer();
});
onMounted(() => {
  loadKeys();
  loadPhone();
  loadPlatform();
  loadMemory();
  loadProviders();
  loadWidgets();
  loadEvents();
  loadComputer();
  if (main.token) mainLoadProviders();
});
</script>
