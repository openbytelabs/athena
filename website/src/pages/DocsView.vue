<template>
  <section class="page-head">
    <div class="container">
      <h1>Kurulum ve Kullanım</h1>
      <p>Athena'yı indir, kur ve ilk ayarlarını tamamla. Geliştirici adımları sayfanın sonunda yer alır.</p>
    </div>
  </section>

  <section class="page-body">
    <div class="container docs-shell">
      <aside class="docs-sidebar" aria-label="Dokümantasyon menüsü">
        <div v-for="group in nav" :key="group.title" class="docs-group">
          <span class="docs-group-title">{{ group.title }}</span>
          <a
            v-for="item in group.items"
            :key="item.id"
            class="docs-nav-item"
            :class="{ 'is-active': active === item.id }"
            :href="'#' + item.id"
          >
            <span class="idx">{{ item.num }}</span>
            <span>{{ item.label }}</span>
          </a>
        </div>
      </aside>

      <div class="docs-content">
        <div class="docs-intro">
          <div class="docs-meta">
            <span>Son güncelleme: Aralık 2026</span>
            <span>·</span>
            <span>Sürüm 0.0.2</span>
            <span>·</span>
            <span>Türkçe</span>
          </div>
          <p>Bu rehber Athena'yı ilk kez kuranlar için hazırlandı. Komut gerektiren geliştirici adımları en altta yer alır.</p>
        </div>

        <article class="docs-section" id="genel-bakis">
          <h2>Genel Bakış</h2>
          <p>
            Athena, bilgisayarında çalışan kişisel bir asistandır. Seninle konuşur; uygulamaları açar, dosyalarını düzenler, ekran görüntüsü alır ve günlük işlerini tamamlar.
          </p>
          <p>
            Athena'yı kullanmak için bulut hesabı açman gerekmez. Konuşmaların, tercihlerin ve izinlerin kendi bilgisayarında saklanır; hangi bilgilerin paylaşılacağına sen karar verirsin.
          </p>
          <ul>
            <li><b>Konuş veya yaz:</b> Doğal cümlelerle isteklerini anlat.</li>
            <li><b>Onay ver:</b> Kritik adımlar çalışmadan önce ne yapılacağını görürsün.</li>
            <li><b>Telefonundan kullan:</b> Aynı ağdan ya da güvenli uzak bağlantıyla devam et.</li>
          </ul>
        </article>

        <article class="docs-section" id="hizli-baslangic">
          <h2>Hızlı Başlangıç</h2>
          <p>En kolay yol hazır paketi indirmek. Kurulum birkaç dakika sürer; geliştirici adımları sayfanın altında yer alır.</p>
          <ol>
            <li>İndirme sayfasından işletim sistemine uygun paketi al.</li>
            <li>Paketi kur ve Athena'yı aç.</li>
            <li>Mikrofon iznini ver, Ayarlar bölümünden yapay zeka sağlayıcını seç.</li>
          </ol>
          <div class="note-box">
            <div class="note-box-icon">
              <Info :size="18" :stroke-width="1.9" />
            </div>
            <div>
              <b>İlk açılış</b>
              <p>Athena ilk açılışta kısa bir tanıtım gösterir ve gerekli izinleri adım adım ister. İstemediğin izni daha sonra sistem ayarlarından kapatabilirsin.</p>
            </div>
          </div>
        </article>

        <article class="docs-section" id="macos">
          <h2>macOS Kurulumu</h2>
          <p>Apple Silicon ve Intel Mac için ayrı disk kalıpları yayınlanır. İndirme sayfasından işlemcine uygun <code>.dmg</code> dosyasını seç.</p>
          <ol>
            <li>Disk kalıbını aç ve Athena simgesini Uygulamalar klasörüne sürükle.</li>
            <li>Uygulamayı ilk kez açarken sistem uyarı verirse simgeye sağ tıklayıp <b>Aç</b> seçeneğini kullan.</li>
            <li>Sesli komutlar için mikrofon, masaüstü araçları için ekran kaydı ve erişilebilirlik izinlerini ver.</li>
          </ol>
          <div class="note-box">
            <div class="note-box-icon">
              <ShieldCheck :size="18" :stroke-width="1.9" />
            </div>
            <div>
              <b>Güvenlik</b>
              <p>Athena'yı yalnızca resmî indirme sayfasından veya GitHub sürümlerinden indir. Sistem güvenlik uyarısını aşmak için kaynağından emin olmadığın adımları uygulama.</p>
            </div>
          </div>
        </article>

        <article class="docs-section" id="windows">
          <h2>Windows Kurulumu</h2>
          <p>Windows dağıtımı taşınabilir <code>.zip</code> arşivi olarak gelir; kurulum sihirbazı gerektirmez.</p>
          <ol>
            <li>Arşivi kalıcı bir klasöre çıkar.</li>
            <li><code>Athena.exe</code> dosyasını çalıştır.</li>
            <li>SmartScreen uyarısı çıkarsa <b>Ek bilgi</b> ve ardından <b>Yine de çalıştır</b> adımlarını izle.</li>
          </ol>
          <p>
            Windows Defender dosyayı yanlışlıkla karantinaya aldıysa önce dosyanın kaynağını doğrula.
            Gerekirse Microsoft'a yanlış pozitif bildirimi yap; korumaları topluca kapatmak önerilmez.
          </p>
        </article>

        <article class="docs-section" id="linux">
          <h2>Linux Kurulumu</h2>
          <p>Debian ve Ubuntu tabanlı dağıtımlar için x86-64 ve ARM64 <code>.deb</code> paketleri yayınlanır. Paketi indirip çift tıklayarak kurabilir ya da terminalden kurabilirsin:</p>
          <CodeBlock :code="commands.linuxAmd64" />
          <p>ARM64 sistemlerde dosya adı farklıdır:</p>
          <CodeBlock :code="commands.linuxArm64" />
          <p>Bağımlılık hatası alırsan paket yöneticisiyle eksikleri tamamla:</p>
          <CodeBlock :code="commands.linuxFix" />
        </article>

        <article class="docs-section" id="ilk-ayarlar">
          <h2>İlk Ayarlar</h2>
          <p>Athena açıldığında sağ üstteki menüden <b>Ayarlar</b> bölümüne gir. Burada üç şeyi tamamlaman yeterli:</p>
          <ul>
            <li><b>Yapay zeka sağlayıcısı:</b> Kullanmak istediğin sağlayıcıyı seç ve erişim anahtarını ekle. Anahtarlar arayüzde tekrar gösterilmez, yalnızca bilgisayarında saklanır.</li>
            <li><b>Mikrofon:</b> Sesli komut için mikrofon iznini ver ve istediğin giriş cihazını seç.</li>
            <li><b>Erişim modu:</b> Athena'nın hangi işlemleri senden onay isteyerek yapacağını belirle.</li>
          </ul>
          <table class="docs-table">
            <thead>
              <tr>
                <th>Mod</th>
                <th>Davranış</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>Sınırlı</td>
                <td>Her işlemden önce izin ister.</td>
              </tr>
              <tr>
                <td>Onaylı</td>
                <td>Riskli adımlarda onay ister, rutin işlemleri sürdürür.</td>
              </tr>
              <tr>
                <td>Tam erişim</td>
                <td>Yalnızca kod onayını bekler; diğer adımları doğrudan uygular.</td>
              </tr>
            </tbody>
          </table>
          <p>
            Arayüzü erişim parolasıyla kilitleyebilir, telefondan bağlantıyı şifreli ağ tüneli üzerinden kurabilirsin.
            Uzak erişim açıkken güçlü bir parola kullan.
          </p>
        </article>

        <article class="docs-section" id="sorun-giderme">
          <h2>Sorun Giderme</h2>
          <h3>Uygulama açılmıyor</h3>
          <p>macOS'ta uygulamaya sağ tıklayıp <b>Aç</b> seçeneğini dene. Windows'ta SmartScreen uyarısında <b>Ek bilgi</b> bağlantısını kullan. Sorun sürerse paketi yeniden indir.</p>
          <h3>Mikrofon veya ekran izni yok</h3>
          <p>Sistem ayarlarından Athena için mikrofon, ekran kaydı ve erişilebilirlik izinlerini tek tek aç. İzin değişikliğinden sonra uygulamayı yeniden başlat.</p>
          <h3>Athena yanıt vermiyor</h3>
          <p>Uygulamayı kapatıp yeniden aç. Sağlayıcı anahtarını Ayarlar bölümünden kontrol et ve internet bağlantının açık olduğundan emin ol.</p>
        </article>

        <article class="docs-section" id="kaynaktan-derleme">
          <h2>Kaynaktan Derleme</h2>
          <p>
            Athena açık kaynaklıdır. Kodunu incelemek veya kendi sürümünü oluşturmak istersen depoyu klonlayabilirsin.
            Geliştirme için bilgisayarında Git, Go ve Node.js kurulu olmalıdır.
          </p>
          <CodeBlock :code="commands.clone" />
          <p>Ardından geliştirme ortamını başlat:</p>
          <CodeBlock :code="commands.run" />
          <p>
            Bu komut arka ucu ve arayüzü birlikte çalıştırır, sonra tarayıcıyı açar. Durdurmak için terminalde <code>Ctrl+C</code> kullan.
          </p>
          <p>Kendi masaüstü paketini üretmek istersen:</p>
          <CodeBlock :code="commands.build" />
          <p>Çıktılar proje kökündeki <code>builds/</code> klasörüne yazılır.</p>
          <div class="note-box">
            <div class="note-box-icon">
              <Terminal :size="18" :stroke-width="1.9" />
            </div>
            <div>
              <b>Ayrıntılı geliştirici belgeleri</b>
              <p>Derleme hedefleri, ortam değişkenleri ve katkı rehberi GitHub deposunda yer alır.</p>
            </div>
          </div>
        </article>

        <div class="docs-pager">
          <router-link to="/download">
            <span class="pager-label">Önceki</span>
            <span>Athena'yı İndir</span>
          </router-link>
          <a href="https://github.com/openbytelabs/athena" target="_blank" rel="noopener noreferrer">
            <span class="pager-label">Sonraki</span>
            <span>GitHub Deposu</span>
          </a>
        </div>
      </div>

      <aside class="docs-toc" aria-label="Bu sayfada">
        <span class="docs-toc-title">Bu sayfada</span>
        <a
          v-for="item in flatNav"
          :key="item.id"
          :class="{ 'is-active': active === item.id }"
          :href="'#' + item.id"
        >{{ item.label }}</a>
      </aside>
    </div>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { Info, ShieldCheck, Terminal } from 'lucide-vue-next'
import CodeBlock from '../components/CodeBlock.vue'

const nav = [
  {
    title: 'Başlarken',
    items: [
      { id: 'genel-bakis', num: '01', label: 'Genel Bakış' },
      { id: 'hizli-baslangic', num: '02', label: 'Hızlı Başlangıç' }
    ]
  },
  {
    title: 'Kurulum',
    items: [
      { id: 'macos', num: '03', label: 'macOS' },
      { id: 'windows', num: '04', label: 'Windows' },
      { id: 'linux', num: '05', label: 'Linux' }
    ]
  },
  {
    title: 'Kullanım',
    items: [
      { id: 'ilk-ayarlar', num: '06', label: 'İlk Ayarlar' },
      { id: 'sorun-giderme', num: '07', label: 'Sorun Giderme' }
    ]
  },
  {
    title: 'Geliştirici',
    items: [
      { id: 'kaynaktan-derleme', num: '08', label: 'Kaynaktan Derleme' }
    ]
  }
]

const flatNav = computed(() => nav.flatMap(group => group.items))

const commands = {
  clone: 'git clone https://github.com/openbytelabs/athena.git\ncd athena',
  run: 'go run ./app run',
  build: 'go run ./app build',
  linuxAmd64: 'sudo dpkg -i athena-linux-amd64.deb',
  linuxArm64: 'sudo dpkg -i athena-linux-arm64.deb',
  linuxFix: 'sudo apt install -f'
}

const active = ref('genel-bakis')
let ticking = false

function updateActive() {
  const offset = 120
  let current = flatNav.value[0].id
  for (const item of flatNav.value) {
    const el = document.getElementById(item.id)
    if (el && el.getBoundingClientRect().top <= offset) current = item.id
  }
  active.value = current
}

function onScroll() {
  if (ticking) return
  ticking = true
  requestAnimationFrame(() => {
    updateActive()
    ticking = false
  })
}

onMounted(() => {
  updateActive()
  window.addEventListener('scroll', onScroll, { passive: true })
  window.addEventListener('resize', onScroll)
})

onBeforeUnmount(() => {
  window.removeEventListener('scroll', onScroll)
  window.removeEventListener('resize', onScroll)
})
</script>
