<template>
  <section class="page-head">
    <div class="container">
      <h1>{{ activeTab === 'privacy' ? 'Gizlilik ve Güvenlik' : 'Kullanım Koşulları' }}</h1>
      <p>
        {{ activeTab === 'privacy'
          ? 'Athena kendi bilgisayarında çalışır; verilerin ve izinlerin senin kontrolündedir.'
          : 'Project Athena yazılımını ve web sitesini kullanırken geçerli olan temel şartlar.' }}
      </p>
    </div>
  </section>

  <section class="page-body">
    <div class="container">
      <nav class="os-tabs" aria-label="Yasal sayfalar">
        <router-link class="os-tab" :class="{ 'is-active': activeTab === 'privacy' }" to="/privacy">
          <ShieldCheck :size="16" :stroke-width="1.9" />
          <span>Gizlilik ve Güvenlik</span>
        </router-link>
        <router-link class="os-tab" :class="{ 'is-active': activeTab === 'terms' }" to="/terms">
          <FileText :size="16" :stroke-width="1.9" />
          <span>Kullanım Koşulları</span>
        </router-link>
      </nav>

      <div class="legal-layout">
        <aside class="legal-toc" aria-label="İçindekiler">
          <span class="legal-toc-title">İçindekiler</span>
          <a v-for="item in currentSections" :key="item.id" :href="'#' + item.id">{{ item.title }}</a>
        </aside>

        <div class="legal-doc">
          <div class="legal-meta">
            <span>Yürürlük: 13 Aralık 2026</span>
            <span>·</span>
            <span>Sürüm 1.0</span>
            <span>·</span>
            <span>Türkçe</span>
          </div>

          <template v-if="activeTab === 'privacy'">
            <div id="veri-modeli" class="split-grid">
              <div class="shot-frame">
                <img :src="securityShot" alt="Project Athena erişim ve güvenlik ayarları" width="1024" height="981" />
              </div>

              <div class="spec-list">
                <div class="spec-item">
                  <div class="spec-icon">
                    <ShieldCheck :size="18" :stroke-width="1.9" />
                  </div>
                  <div>
                    <h3>Üç kademeli erişim modu</h3>
                    <p>Sınırlı modda her işlemde izin ister; onaylı modda riskli adımları sorar; tam erişimde yalnızca kod onayını bekler.</p>
                  </div>
                </div>

                <div class="spec-item">
                  <div class="spec-icon">
                    <KeyRound :size="18" :stroke-width="1.9" />
                  </div>
                  <div>
                    <h3>Anahtarların sende kalır</h3>
                    <p>Yapay zeka ve bildirim anahtarları yalnızca kendi bilgisayarındaki ayar dosyasında tutulur.</p>
                  </div>
                </div>

                <div class="spec-item">
                  <div class="spec-icon">
                    <Lock :size="18" :stroke-width="1.9" />
                  </div>
                  <div>
                    <h3>Oturum kilidi ve uzak erişim</h3>
                    <p>Erişim parolası belirleyerek arayüzü kilitleyebilir, telefona yalnızca şifreli ağ tüneli üzerinden bağlanabilirsin.</p>
                  </div>
                </div>
              </div>
            </div>

            <div class="legal-stack">
              <article id="saklanan-veriler" class="legal-card">
                <h2><HardDrive :size="17" :stroke-width="1.9" /> Saklanan veriler</h2>
                <p>
                  Athena sohbet geçmişini, sağlayıcı anahtarlarını, erişim tercihlerini ve oturum bilgilerini bilgisayarındaki uygulama verisi klasöründe saklar.
                  Bu klasör yalnızca senin kullanıcı hesabın tarafından okunur.
                </p>
                <p>Verilerinin tamamı bilgisayarında kalır; Athena hesabına bağlanmana veya buluta yükleme yapmana gerek yoktur.</p>
              </article>

              <article id="indirme-sayaci" class="legal-card">
                <h2><Server :size="17" :stroke-width="1.9" /> İndirme sayaçları</h2>
                <p>
                  İndirme sayfasında hangi paketin kaç kez indirildiğini görmek için anonim bir sayaç çalışır.
                  Tarayıcında yalnızca rastgele bir kimlik saklanır; adın, e-posta adresin veya cihaz bilgin kaydedilmez.
                </p>
                <p>Toplam indirme ve kişi sayıları kendi sunucumuzda tutulur, üçüncü taraflarla paylaşılmaz. Tarayıcı verilerini temizlediğinde bu kimlik de silinir.</p>
              </article>

              <article id="saglayicilar" class="legal-card">
                <h2><Server :size="17" :stroke-width="1.9" /> Üçüncü taraf sağlayıcılar</h2>
                <p>
                  Athena yapay zeka yanıtlarını seçtiğin model sağlayıcısından alır. Bu istekler doğrudan sağlayıcının servisine gider;
                  sağlayıcının gizlilik politikası ve veri işleme koşulları geçerlidir.
                </p>
                <p>Erişim anahtarın arayüzde geri gösterilmez ve üçüncü taraflarla paylaşılmaz. Hangi sağlayıcıyı kullanacağını ve hangi verileri göndereceğini sen belirlersin.</p>
              </article>

              <article id="kontroller" class="legal-card">
                <h2><CircleCheck :size="17" :stroke-width="1.9" /> Kontrol sende</h2>
                <ul>
                  <li>Mikrofon, ekran kaydı ve erişilebilirlik izinlerini sistem ayarlarından istediğin zaman kaldırabilirsin.</li>
                  <li>Kayıtlı verilerini uygulama üzerinden silebilirsin.</li>
                  <li>Erişim modunu değiştirerek hangi işlemlerin onay gerektirdiğini belirleyebilirsin.</li>
                  <li>Uzak erişimi kapatarak uygulamayı yalnızca yerel makinede kullanabilirsin.</li>
                </ul>
              </article>
            </div>
          </template>

          <template v-else>
            <div class="legal-stack">
              <article v-for="(item, index) in termsSections" :id="item.id" :key="item.id" class="legal-card">
                <h2>
                  <span class="legal-num">{{ String(index + 1).padStart(2, '0') }}</span>
                  <component :is="item.icon" :size="17" :stroke-width="1.9" />
                  {{ item.title }}
                </h2>
                <p v-for="paragraph in item.paragraphs" :key="paragraph">{{ paragraph }}</p>
                <ul v-if="item.list">
                  <li v-for="entry in item.list" :key="entry">{{ entry }}</li>
                </ul>
              </article>
            </div>
          </template>

          <div class="note-box">
            <div class="note-box-icon">
              <IconBrandGithub :size="20" :stroke-width="1.9" />
            </div>
            <div>
              <b>Kaynak kodu ve lisans</b>
              <p>
                Güvenlik mekanizmasını ve lisans detaylarını
                <a class="note-link" href="https://github.com/openbytelabs/athena" target="_blank" rel="noopener noreferrer">github.com/openbytelabs/athena</a>
                üzerinden inceleyebilirsin.
              </p>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { CircleCheck, FileText, HardDrive, KeyRound, Lock, Scale, Server, ShieldAlert, ShieldCheck } from 'lucide-vue-next'
import { IconBrandGithub } from '@tabler/icons-vue'
import securityShot from '../assets/athena-security.png'

const route = useRoute()
const activeTab = computed(() => (route.path === '/terms' ? 'terms' : 'privacy'))

const privacySections = [
  { id: 'veri-modeli', title: 'Veri modeli' },
  { id: 'saklanan-veriler', title: 'Saklanan veriler' },
  { id: 'indirme-sayaci', title: 'İndirme sayaçları' },
  { id: 'saglayicilar', title: 'Üçüncü taraf sağlayıcılar' },
  { id: 'kontroller', title: 'Kontrol sende' }
]

const termsSections = [
  {
    id: 'kabul',
    title: 'Koşulların Kabulü',
    icon: CircleCheck,
    paragraphs: [
      'Project Athena yazılımını, web sitesini veya kaynak kodunu kullanmaya başladığında bu koşulları kabul etmiş sayılırsın. Koşulların tamamını onaylamıyorsan yazılımı ve siteyi kullanma.',
      'Bu koşullar yazılımın kullanımına ilişkin genel çerçeveyi belirler; açık kaynak lisansından doğan hakların saklıdır.'
    ]
  },
  {
    id: 'lisans',
    title: 'Açık Kaynak Lisansı',
    icon: Scale,
    paragraphs: [
      'Project Athena, GNU Affero General Public License 3.0 lisansı altında açık kaynak olarak sunulur. Kaynak kodu inceleyebilir, kendi bilgisayarında derleyebilir ve lisans koşulları çerçevesinde kullanabilirsin.',
      'Yazılımı dağıtırken telif hakkı bildirimini, lisans metnini ve sorumluluk reddi koşullarını korumalısın. Lisansın verdiği izinler bu koşullardan bağımsız olarak geçerlidir.'
    ]
  },
  {
    id: 'kullanim',
    title: 'İzin Verilen Kullanım',
    icon: FileText,
    paragraphs: ['Athena kişisel veya profesyonel amaçlarla kullanılabilir. Kullanım sırasında şu kurallara uymalısın:'],
    list: [
      'Yürürlükteki hukuka ve bulunduğun ülkenin düzenlemelerine uygun davranmak.',
      'Başkalarına ait hesaplara, cihazlara veya verilere yetkisiz erişim sağlamamak.',
      'Yazılımı zararlı faaliyet, kötü amaçlı otomasyon veya hizmet engelleme amacıyla kullanmamak.',
      'Üçüncü taraf sağlayıcıların kullanım koşullarına ve kota sınırlarına uymak.'
    ]
  },
  {
    id: 'sorumluluk',
    title: 'Kullanıcı Sorumluluğu',
    icon: ShieldAlert,
    paragraphs: [
      'Athena bilgisayarında doğrudan sistem işlemleri çalıştırabilir. Seçtiğin erişim modu, verdiğin onaylar ve çalıştırılan komutların sonuçları kendi sorumluluğundadır.',
      'Kritik işlemleri onaylamadan önce komutun ne yapacağını incele, düzenli yedek al ve yalnızca güvendiğin sağlayıcı anahtarlarını kullan. Uzak erişim açıkken güçlü parola ve şifreli bağlantı tercih et.'
    ]
  },
  {
    id: 'ucuncu-taraflar',
    title: 'Üçüncü Taraf Hizmetler',
    icon: Server,
    paragraphs: [
      'Yapay zeka, bildirim ve ağ tünelleme gibi yetenekler üçüncü taraf servislerle çalışabilir. Bu servislerin fiyatlandırması, kullanılabilirliği, veri işleme pratiği ve koşulları ilgili sağlayıcı tarafından belirlenir.',
      'Athena geliştiricileri üçüncü taraf servislerin kesintisinden, fiyat değişikliğinden veya bu servislerde oluşan veri kaybından sorumlu tutulamaz.'
    ]
  },
  {
    id: 'veriler',
    title: 'Veriler ve Gizlilik',
    icon: Lock,
    paragraphs: [
      'Athena verilerini varsayılan olarak cihazında tutar. Model yanıtları için yapılan istekler seçtiğin sağlayıcıya gönderilir; bu isteklerin kapsamı sağlayıcının politikalarına tabidir.',
      'Veri saklama ve silme kontrolleri Gizlilik ve Güvenlik sayfasında açıklanmıştır. Anahtarlarını ve veri klasörünü düzenli olarak gözden geçirmek senin sorumluluğundadır.'
    ]
  },
  {
    id: 'garanti',
    title: 'Garanti Reddi',
    icon: ShieldAlert,
    paragraphs: [
      'Yazılım olduğu gibi sunulur; belirli bir amaca uygunluk, kesintisiz çalışma veya hatasızlık garantisi verilmez.',
      'Üçüncü taraf model sağlayıcılarından, işletim sistemi güncellemelerinden veya yerel sistem yapılandırmasından kaynaklanan kesinti ve veri kayıplarından geliştiriciler sorumlu tutulamaz.'
    ]
  },
  {
    id: 'sinirlama',
    title: 'Sorumluluğun Sınırlandırılması',
    icon: Scale,
    paragraphs: [
      'Yürürlükteki hukukun izin verdiği azami ölçüde, yazılımın kullanımından doğan dolaylı, arızi veya sonuçsal zararlar için sorumluluk kabul edilmez.',
      'Bu sınırlama; veri kaybı, kâr kaybı, iş kesintisi ve üçüncü taraf hizmet maliyetlerini kapsar.'
    ]
  },
  {
    id: 'degisiklikler',
    title: 'Değişiklikler ve İletişim',
    icon: FileText,
    paragraphs: [
      'Bu koşullar yazılım geliştikçe güncellenebilir. Güncel sürüm bu sayfada yayımlanır ve yürürlük tarihi ile birlikte gösterilir.',
      'Sorularını ve geri bildirimlerini GitHub deposundaki issue bölümü üzerinden iletebilirsin.'
    ]
  }
]

const currentSections = computed(() => (activeTab.value === 'privacy' ? privacySections : termsSections))
</script>
