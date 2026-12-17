# Project Athena

Sesli ve yazılı çalışan, araç kullanabilen bir masaüstü asistan. Vue 3 önyüz, Go arka uç.

## Çalıştırma

Arka uç 127.0.0.1:7777 adresinde çalışmalıdır.

npm install
npm run dev

Tarayıcıda http://localhost:5173 adresini aç.

Arka uç için backend/src klasöründe go build yapılır. Anahtarlar .env dosyasındadır ve Ayarlar bölümünden değiştirilebilir.

## Üretim

npm run build
npm run preview

## Uç Noktalar

GET /health
POST /api/chat
POST /api/voice
POST /api/speech
GET /api/approvals
POST /api/approvals
GET /api/approvals/recent
POST /api/test/telegram
POST /api/test/slack
POST /api/test/discord
GET /api/config/keys
PUT /api/config/keys
GET /api/memory
POST /api/memory
DELETE /api/memory/{id}
GET /api/sessions
GET /api/sessions/{id}
PUT /api/sessions/{id}
DELETE /api/sessions/{id}
GET /api/folders
POST /api/folders
DELETE /api/folders/{id}
GET /api/system
GET /api/scheduler
POST /api/scheduler
GET /api/calendar
POST /api/calendar
DELETE /api/calendar/{id}
GET /api/weather
GET /api/dir

Sunucuda ATHENA_API_TOKEN tanımlıysa açılışta çıkan kilit ekranına erişim anahtarını gir. Anahtar tarayıcıda saklanır ve isteklere X-Api-Key başlığı olarak eklenir; Ayarlar Genel bölümünden değiştirilebilir veya kilitlenebilir.

## Yetenekler

Sohbet, sesli konuşma, seslendirme, onaylı işlemler, zamanlanmış görevler, takvim ve hatırlatıcılar, kalıcı hafıza, kaydedilen sohbet geçmişi, web arama, sayfa okuma, dosya işlemleri, sistem araçları, ekran görüntüsü, Telegram Slack Discord bildirimleri.

Takvim 10 yıllık ızgarayla Ayarlar Takvim sekmesinde yönetilir, ana ekrana kutucuk olarak eklenir. "Saat 6'ya not ekle" gibi istekler takvime işlenir, zamanı gelince Telegram ve Slackten gider; tek kanal adı verilirse yalnız oraya gider. "1 dakika sonra hatırlat" gibi göreli istekler de çalışır. Zamanlanmış görevlere kanal eklenirse sonucu oraya iletir.

Her soruda ayrı bir yönlendirici model önce model havuzundan uygun modeli seçer (rootLLM), sonra araçları seçer; ana model seçilenlerle çalışır. Havuz Ayarlar Modeller sekmesinden yönetilir: OpenAI uyumlu servisler (OpenAI, Groq, Ollama, llama.cpp) ve Anthropic eklenir. Sohbet kutusundaki Otomatik seçimi rootLLM'e bırakır, listeden seçim sabit model kullanır. Yönlendirici ATHENA_ROUTER_MODEL ile ayarlanır.

Ana ekranın solu varsayılan boş kutucuk alanıdır; Ayarlar Kutucuklar sekmesinden ya da Athena'ya söyleyerek sistem, hava durumu, dosya dizini, saat ve not kutucukları eklenir. Athena ekleyince kutucuk anında belirir. Hava durumu kutucuğunda Konumumu kullan düğmesi tarayıcı konumuyla çalışır.

Erişim modu Ayarlardan veya sohbet kutusunun yanındaki düğmelerden seçilir: Sınırlı modda her riskli işlem izin ister, Onaylı modda mesajlar doğrudan gider önemli işlemlerde sorulur, Tam erişimde çalıştırılacak kodun onayı hariç her şey sormadan yapılır. Kip ATHENA_ACCESS_MODE ile .env dosyasında saklanır.

Seslendirme çevrimdışıyken açık kaynak Piper fahrettin erkek sesiyle yapılır, çevrimiçiyken Edge Ahmet sesine düşer. Ses her zaman aynı tonda kalır.

Ayarlar Genel bölümünden açılan "Alkışla açma" ile mikrofon iki kez alkış dinler; ikinci alkışta Athena ana ekranda konuşma moduna geçer. Kayıt sırasında konuşman sustuğunda (yaklaşık 1,3 saniye sessizlik) mesaj otomatik gönderilir, tekrar basmaya gerek kalmaz; 12 saniye ses algılanmazsa kayıt atılır. Yanıt hazırlanırken ve seslendirilirken alkış dinleyici sessize alınır.

## Yapı

src/App.vue kabuk ve gezinme
src/components/AthenaOrb.vue ses tepkili animasyon
src/components/Gate.vue erişim anahtarı kilit ekranı
src/components/VoiceBar.vue mikrofon kaydı
src/components/ChatPanel.vue sohbet
src/components/ApprovalPanel.vue onaylar
src/components/SettingsBar.vue bağlantı anahtarlar hafıza testler
src/orb.js orb çizim motoru
src/audio.js mikrofon ve çıkış seviye ölçümü
src/api.js sunucu istekleri ve durum
