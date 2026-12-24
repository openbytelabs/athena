# Project Athena Web Sitesi

Project Athena'nın resmî web sitesi ve dokümantasyonu. Vue 3 ve Vue Router ile geliştirilir; üretim çıktısı statik dosyalardan oluşur.

## Gereksinimler

- Node.js 18 veya üzeri
- npm

## Klonlama ve Çalıştırma

Depoyu klonla ve site klasörüne geç:

```bash
git clone https://github.com/openbytelabs/athena.git
cd athena/website
```

Bağımlılıkları kur ve geliştirme sunucusunu başlat:

```bash
npm install
npm run serve
```

Geliştirme sunucusu varsayılan olarak `http://localhost:8080` adresinde açılır.

## Üretim Derlemesi

Statik çıktıyı `dist/` klasörüne üretmek için:

```bash
npm run build
```

`dist/` içeriği herhangi bir statik barındırma hizmetine yüklenebilir. Uygulama `history` modunda yönlendirme kullandığı için sunucunun bilinmeyen yolları `index.html` dosyasına yönlendirmesi gerekir.

## Docker ile Çalıştırma

Site, Nginx üzerinde sunulan statik çıktı olarak Docker ile çalıştırılabilir. İmaj çok aşamalı derlenir: önce Node.js ile `npm run build` çalışır, ardından çıktı Nginx imajına kopyalanır.

```bash
cd athena/website
docker compose up -d --build
```

Site `http://localhost:1122` adresinde açılır. Servis `restart: always` ile tanımlandığı için Docker başladığında kendiliğinden ayağa kalkar.

Durum ve günlükleri kontrol etmek için:

```bash
docker compose ps
docker compose logs -f website
```

Durdurmak için:

```bash
docker compose down
```

Geliştirme sunucusu `8080`, Docker sitesi `1122` portunu kullandığı için ikisi aynı anda çalışabilir.

## İndirme İstatistikleri

İndirme sayfasındaki her paket için tıklama sayısı ve benzersiz kişi sayısı tutulur. Sayaç, `stats` servisi tarafından toplanır ve `stats-data` Docker volume içinde `stats.json` olarak saklanır. Sayılar indirme sayfasında gösterilmez; aşağıdaki API üzerinden okunur.

- `GET http://localhost:1122/api/stats` — toplam indirme, kişi sayısı ve paket bazlı sayaçlar.
- `POST http://localhost:1122/api/downloads` — `{ "slug": "macos-arm64", "visitorId": "..." }` gövdesiyle indirme kaydı.

`stats` servisi doğrudan `http://localhost:2211` portunda da dinler. Site, bu adrese Nginx üzerinden `/api/` yoluyla bağlanır.

Ziyaretçi kimliği tarayıcıda `athena-visitor` anahtarıyla saklanan rastgele bir değerdir; ad, e-posta veya cihaz bilgisi toplanmaz. İstatistikleri sıfırlamak için:

```bash
docker compose down
docker volume rm website_stats-data
docker compose up -d
```

## Sayfalar

| Yol | İçerik |
|---|---|
| `/` | Genel bakış |
| `/docs` | Kurulum, yapılandırma ve kaynaktan derleme rehberi |
| `/download` | Platform bazlı indirme paketleri |
| `/privacy` | Gizlilik ve güvenlik |
| `/terms` | Kullanım koşulları |

## Tema

Site ultra siyah ve beyaz olmak üzere iki tema sunar. Seçim `localStorage` içinde `athena-theme` anahtarıyla saklanır ve `data-theme` özniteliği üzerinden uygulanır.

## Lisans

Bu proje [BSD 3-Clause](LICENSE) lisansı altında yayımlanır.
