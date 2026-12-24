<template>
  <section class="hero">
    <div class="container hero-grid">
      <div class="hero-copy">
        <h1 class="hero-title">Konuş, gerisini Athena halletsin.</h1>
        <p class="hero-sub">
          Athena seni dinler; uygulamaları açar, dosyalarını düzenler, ekran görüntüsü alır ve günlük işlerini tamamlar. Bilgilerin kendi bilgisayarında kalır.
        </p>
        <div class="hero-actions">
          <router-link class="btn btn-primary" to="/download">
            <Download :size="17" :stroke-width="2" />
            <span>Athena'yı İndir</span>
          </router-link>
          <router-link class="btn btn-secondary" to="/docs">
            <BookOpen :size="17" :stroke-width="1.9" />
            <span>Kurulum Rehberi</span>
          </router-link>
        </div>
      </div>

      <div class="shot-frame">
        <img :src="homeShot" alt="Project Athena ana ekranı" width="2560" height="1720" />
      </div>
    </div>
  </section>

  <section class="section section-subtle">
    <div class="container">
      <div class="section-head">
        <span class="section-label">Başlangıç</span>
        <h2>Üç adımda kullanmaya başla.</h2>
        <p>İndir, aç ve mikrofon iznini ver. Athena gerisini seninle birlikte halleder.</p>
      </div>

      <div class="quickstart">
        <div class="qs-steps">
          <div class="qs-step">
            <span class="qs-num">01</span>
            <div>
              <h3>Athena'yı indir</h3>
              <p>Bilgisayarına uygun paketi seç. Hazır kurulum dosyaları Mac, Windows ve Linux için mevcut.</p>
            </div>
          </div>
          <div class="qs-step">
            <span class="qs-num">02</span>
            <div>
              <h3>Uygulamayı aç</h3>
              <p>İndirdiğin dosyayı aç ve Athena'yı Uygulamalar klasörüne taşı. İlk açılışta kısa bir tanıtım seni karşılar.</p>
            </div>
          </div>
          <div class="qs-step">
            <span class="qs-num">03</span>
            <div>
              <h3>İzinleri ver ve konuş</h3>
              <p>Mikrofon iznini onayla; istersen ekran ve erişilebilirlik izinlerini de ekle. Sonra mikrofona basıp konuşmaya başla.</p>
            </div>
          </div>
        </div>

        <div class="qs-panel">
          <h3 class="qs-panel-title">
            <Sparkles :size="16" :stroke-width="1.9" />
            Neler söyleyebilirsin?
          </h3>
          <div class="qs-list">
            <div class="qs-example">
              <Camera :size="16" :stroke-width="1.9" />
              <div><b>“Slack Üzerinden Günün Mesjaını gönder.”</b> Size otomatik olarak mesaj gönderir.</div>
            </div>
            <div class="qs-example">
              <Music2 :size="16" :stroke-width="1.9" />
              <div><b>“Müziği aç”</b> Müzik ve ses ayarlarını senin yerine yönetir.</div>
            </div>
            <div class="qs-example">
              <FolderOpen :size="16" :stroke-width="1.9" />
              <div><b>“İndirilenler klasörünü düzenle.”</b> Dosyaları türlerine göre toparlar.</div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>

  <section class="section">
    <div class="container">
      <div class="section-head">
        <span class="section-label">Neler yapabilir?</span>
        <h2>Bilgisayarın senin yerine çalışsın.</h2>
        <p>Athena yalnızca sohbet etmez; günlük işlerini senin adına yapar.</p>
      </div>

      <div class="matrix-grid">
        <div class="matrix-cell">
          <div class="card-icon">
            <Mic :size="18" :stroke-width="1.9" />
          </div>
          <h3>Konuş veya yaz</h3>
          <p>Mikrofona basıp konuş ya da yazarak komut ver. Alkışla açma ile eller serbest başlat.</p>
        </div>
        <div class="matrix-cell">
          <div class="card-icon">
            <Monitor :size="18" :stroke-width="1.9" />
          </div>
          <h3>Uygulamaları yönet</h3>
          <p>Uygulama açar, ekran görüntüsü alır, dosya taşır; sesi, medyayı ve fareyi kontrol eder.</p>
        </div>
        <div class="matrix-cell">
          <div class="card-icon">
            <Smartphone :size="18" :stroke-width="1.9" />
          </div>
          <h3>Telefonundan devam et</h3>
          <p>Aynı ağdan ya da güvenli uzak bağlantıyla telefonundan bilgisayarına eriş.</p>
        </div>
      </div>
    </div>
  </section>

  <section class="section section-subtle">
    <div class="container">
      <div class="section-head">
        <span class="section-label">Kontrol</span>
        <h2>Ayarlar sende, bilgilerin cihazında.</h2>
        <p>Mikrofon, izinler ve gizlilik tercihlerini tek ekrandan yönet. Konuşmaların ve ayarların bilgisayarından çıkmaz.</p>
      </div>

      <div class="split-grid">
        <div class="shot-frame">
          <img :src="settingsShot" alt="Project Athena ayarlar ekranı" width="1024" height="981" />
        </div>

        <div class="spec-list">
          <div class="spec-item">
            <div class="spec-icon">
              <ShieldCheck :size="18" :stroke-width="1.9" />
            </div>
            <div>
              <h3>Sen izin verince çalışır</h3>
              <p>Her kritik adımda onay ister; ne yapacağını önceden görürsün.</p>
            </div>
          </div>

          <div class="spec-item">
            <div class="spec-icon">
              <KeyRound :size="18" :stroke-width="1.9" />
            </div>
            <div>
              <h3>Bilgilerin sende kalır</h3>
              <p>Konuşmaların, tercihlerin ve bağlantı bilgilerin kendi bilgisayarında saklanır.</p>
            </div>
          </div>

          <div class="spec-item">
            <div class="spec-icon">
              <IconBrandGithub :size="18" :stroke-width="1.9" />
            </div>
            <div>
              <h3>Açık ve incelenebilir</h3>
              <p>Athena'nın kaynak kodu herkese açıktır; nasıl çalıştığını dilediğin zaman inceleyebilirsin.</p>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>

  <section class="section section-last">
    <div class="container">
      <div class="cta-band">
        <div>
          <span class="section-label">Kurulum</span>
          <h2>Athena'yı bugün kullanmaya başla.</h2>
          <p>Bilgisayarına uygun paketi indir ve birkaç adımda kur. Kurulum birkaç dakika sürer; teknik bilgi gerekmez.</p>
        </div>
        <div class="cta-band-actions">
          <router-link class="btn btn-primary" to="/download">
            <Download :size="17" :stroke-width="2" />
            <span>Athena'yı İndir</span>
          </router-link>
          <router-link class="btn btn-secondary" to="/docs">
            <span>Kurulum Rehberi</span>
            <ArrowRight :size="16" :stroke-width="1.9" />
          </router-link>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup>
import { ArrowRight, BookOpen, Camera, Download, FolderOpen, KeyRound, Mic, Monitor, Music2, ShieldCheck, Smartphone, Sparkles } from 'lucide-vue-next'
import { IconBrandGithub } from '@tabler/icons-vue'
import homeShot from '../assets/athena-home.png'
import settingsShot from '../assets/athena-settings.png'
</script>
