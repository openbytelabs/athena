<p align="center">
  <img src="athena-logo.png" alt="Athena" width="180">
</p>

<h1 align="center">Athena</h1>

<p align="center">Bilgisayarında çalışan, sesli ve yazılı komutlarla görev yapan yerel asistan.</p>

Athena, Go ile yazılmış bir arka uç ve Vue 3 ile yazılmış bir arayüzden oluşur. İkisi de aynı makinede çalışır; kullanıcı verileri ve sağlayıcı anahtarları bilgisayarında kalır.

## Özellikler

- Sesli ve yazılı sohbet, konuşmalar yerel arka uçta işlenir
- Canlı ekran, fare, klavye, pano, ses ve medya üzerinden bilgisayar kontrolü
- Telefondan Tailscale üzerinden HTTPS erişimi
- Dosya aktarımı ve uygulama başlatma
- Riskli işlemler için erişim moduna bağlı onay paneli
- Sağlayıcı anahtarlarını uygulama içinden yönetme
- Tarayıcıda açılan tek binary hafif sürüm

## Depo yapısı

```text
athena/
├── app/            Geliştirme, derleme ve ikon araçları
├── backend/        Go arka uç, API ve gömülü arayüz
├── frontend/       Vue 3 arayüzü
├── go.mod          Kök Go modülü
├── go.sum
└── athena-logo.png
```

`backend/src` API uçlarını, uzaktan kontrolü, oturumları, model istemcilerini ve telefon köprüsünü barındırır. `backend/linux` ve `backend/windows` platforma özel uyumluluk kodunu taşır. `frontend/src` Vue bileşenlerini ve istemci API katmanını içerir.

## Gereksinimler

| Araç | Sürüm |
|---|---|
| Go | 1.27 veya üzeri |
| Node.js | 18 veya üzeri |
| npm | Node.js ile birlikte gelir |

## Geliştirme ortamı

Proje kökünde:

```bash
go run ./app run
```

Bu komut Go arka ucunu (`:7777`) ve Vite geliştirme sunucusunu (`:5173`) birlikte başlatır, ardından tarayıcıyı açar. Durdurmak için `Ctrl+C` kullan.

`frontend` bağımlılıkları yoksa bir kez kur:

```bash
cd frontend
npm install
```

## Hafif sürüm

Hafif sürüm arayüzü Go binary'sinin içine gömer ve tarayıcıda açılan tek bir çalıştırılabilir dosya üretir.

```bash
go run ./app light                        # Bu bilgisayar için
go run ./app light --target macos-arm64   # Apple Silicon Mac
go run ./app light --target macos-amd64   # Intel Mac
go run ./app light --target windows-amd64 # Windows
go run ./app light --target linux-amd64   # Linux x86-64
go run ./app light --target linux-arm64   # Linux ARM64
go run ./app light --target all           # Tüm hedefler
```

Çıktılar `builds/light/` altına yazılır. macOS için `.dmg`, Linux için `.deb`, Windows için taşınabilir `.exe` ve ZIP üretilir.

`app` aracı ayrıca masaüstü (Electron) paketleme komutunu içerir. Bu depo çekirdek klasörleri barındırdığı için Electron kabuğu (`electron/`) ayrıca eklenmeden masaüstü derlemesi çalışmaz. Günlük geliştirme ve hafif sürüm bu depodaki dosyalarla yapılabilir.

## Yapılandırma

Athena API anahtarı olmadan açılır. Kullanacağın sağlayıcı anahtarlarını uygulamadaki **Ayarlar** ekranından girebilirsin. Anahtarlar kullanıcı veri klasöründe saklanır ve depoya yazılmaz.

Varsayılan veri klasörleri:

| Platform | Yol |
|---|---|
| macOS | `~/Library/Application Support/Athena` |
| Linux | `~/.local/share/athena` |
| Windows | `%APPDATA%/Athena` |

Veri klasörünü `ATHENA_DATA_DIR` ile değiştirebilirsin. Öne çıkan ortam değişkenleri:

```text
ATHENA_DATA_DIR
ATHENA_PORT
ATHENA_BIND
ATHENA_API_TOKEN
ATHENA_ACCESS_MODE
ATHENA_HTTPS
ATHENA_HTTPS_PORT
ATHENA_HTTPS_HOST
ATHENA_HTTPS_CERT
ATHENA_HTTPS_KEY
```

## Telefondan erişim

Telefondan sesli komut kullanmak için HTTPS gerekir; Safari mikrofon iznini yalnızca güvenli bağlamda verir.

1. Bilgisayarına ve telefonuna Tailscale kur, ikisini aynı tailnet'e bağla.
2. Tailscale panelinde **DNS > HTTPS Certificates** ayarını aç.
3. Athena'da **Ayarlar > Telefon** bölümünde modu `Otomatik` veya `HTTPS`, portu `8443` yap.
4. **Kaydet ve dene** ile bağlantıyı oluştur, **Kopyala** ile telefonda aç.

HTTPS sunucusu yalnızca Tailscale IP adresine bağlanır. Sertifikalar veri klasöründeki `certs/` altında tutulur ve gerektiğinde yenilenir. `HTTP` modu yalnızca aynı yerel ağda çalışır.

## Uzaktan kontrol

**Kontrol** görünümü bilgisayarını izlemek ve kullanmak içindir. Telefondan ya da aynı ağdaki başka bir cihazdan verilen komutlar, Athena'nın çalıştığı bilgisayarda yürütülür.

- Ekran yaklaşık 1,2 saniyede bir JPEG kare olarak yayınlanır; tıklama, sağ tık, çift tık ve tekerlek desteklenir.
- Touchpad ile imleç hareket ettirilir; tek dokunuş sol tık, iki dokunuş sağ tık.
- Etkin uygulamaya metin yazdırılabilir, pano okunup değiştirilebilir, kısayol tuşları gönderilebilir.
- Ses seviyesi ile Spotify ve Music kontrolü yapılabilir.
- Dosya kartı yukarı kaydırılarak `~/AthenaAktarim` klasörüne aktarılır.
- Ekran görüntüleri `~/Pictures/Athena` altına PNG olarak kaydedilir.
- Kilitleme, uyku, yeniden başlatma ve kapatma işlemleri onay isteyebilir. Onay numarası sohbet yanıtında görünür ve **Onaylar** panelinden verilir.

## macOS izinleri

Kontrol özelliklerinin tamamı için izin gerekir.

1. **Ekran Kaydı:** Sistem Ayarları > Gizlilik ve Güvenlik > Ekran Kaydı. İzinden sonra uygulamayı yeniden aç.
2. **Erişilebilirlik:** Fare, touchpad, klavye ve metin yazma için gerekir.
3. **Otomasyon:** Medya veya güç işlemlerinde macOS Spotify, Music ya da System Events için izin isteyebilir.
4. **Mikrofon:** Sesli komutlar için gerekir.

İmleç hareketi Erişilebilirlik izni olmadan çalışabilir; tıklama, kaydırma, klavye ve metin yazma izin ister.

## Güvenlik

- Uzaktan ekran ve kontrolü açmadan önce **Ayarlar** bölümünden güçlü bir API anahtarı belirle.
- Uzaktan erişimi Tailscale ile sınırla; kontrol portlarını doğrudan internete açma.
- `.env` dosyalarını, sağlayıcı anahtarlarını ve kullanıcı verilerini depoya ekleme.
- Erişim anahtarını yalnızca güvendiğin cihazlarla paylaş.

## Lisans

AGPL-3.0. Ayrıntılar için [LICENSE](LICENSE).
