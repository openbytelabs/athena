# Project Athena

**Athena**, yerel bilgisayarda çalışan sesli ve yazılı bir asistandır. Vue 3 arayüzü ve Go arka ucu tek bir pakette birleştirir.

Varsayılan dağıtım, kendi penceresinde çalışan **Electron tabanlı masaüstü uygulamasıdır**. İsteğe bağlı **hafif sürüm**, tarayıcı üzerinden çalışan tek bir Go binary'si olarak dağıtılabilir.

## İçindekiler

- [Özellikler](#özellikler)
- [Proje yapısı](#proje-yapısı)
- [Gereksinimler](#gereksinimler)
- [Geliştirme ortamını başlatma](#geliştirme-ortamını-başlatma)
- [Masaüstü uygulaması oluşturma](#masaüstü-uygulaması-oluşturma)
- [Hafif sürümü oluşturma](#hafif-sürümü-oluşturma)
- [İlk çalıştırma](#ilk-çalıştırma)
- [Arka uç komutları ve yapılandırma](#arka-uç-komutları-ve-yapılandırma)
- [Telefondan erişim](#telefondan-erişim)
- [Bilgisayarı uzaktan kontrol etme](#bilgisayarı-uzaktan-kontrol-etme)
- [macOS izinleri](#macos-izinleri)
- [Güvenlik notları](#güvenlik-notları)

## Özellikler

- Sesli ve yazılı asistan arayüzü
- Go tabanlı arka uç ve Vue 3 arayüz
- Electron ile yerel masaüstü uygulaması
- İsteğe bağlı, tarayıcıda çalışan hafif sürüm
- macOS, Windows ve Linux için derleme hedefleri
- Yapılandırılabilir API anahtarları ve kullanıcı veri klasörü
- Tailscale üzerinden HTTPS ile telefondan erişim
- Canlı ekran görüntüsü, fare, klavye, pano, ses ve medya kontrolü
- Dosya aktarımı ve uygulama açma
- Riskli işlemler için erişim moduna bağlı onay mekanizması

## Proje yapısı

```text
athena/
├── app/                  # Derleme ve geliştirme aracı (go run ./app ...)
├── builds/               # Derleme çıktıları
│   ├── macos/            # macOS Electron DMG dosyaları
│   ├── linux/            # Linux Electron paketleri
│   ├── windows/          # Windows Electron çıktıları
│   ├── light/            # Hafif sürüm çıktıları
│   └── assets/           # Oluşturulan ikonlar
├── backend/
│   ├── src/              # Go arka uç, API ve gömülü arayüz
│   ├── linux/            # Linux uyumluluk katmanı
│   └── windows/          # Windows uyumluluk katmanı
├── mainserver/           # Bağımsız Go Main Server (ağ geçidi ve düğüm)
├── frontend/             # Vue 3 arayüzü
├── electron/             # Electron masaüstü kabuğu
└── frontend/athena-logo.png  # Uygulama logosu; ikonlar buradan üretilir
```

## Gereksinimler

| Araç | Sürüm / gereksinim | Kullanım |
|---|---|---|
| Go | 1.27+ | Arka uç ve derleme aracı |
| Node.js ve npm | 18+ | Arayüz ve Electron |
| macOS araçları | `hdiutil`, `codesign` | macOS DMG oluşturma; macOS ile birlikte gelir |
| Windows NSIS hedefi | Rosetta yüklü Apple Silicon Mac veya Windows makine | Kurulum sihirbazlı `.exe` oluşturmak için |

> **Not:** Windows için taşınabilir ZIP çıktısı varsayılan hedeftir. NSIS kurulum sihirbazlı `.exe` üretimi ayrı bir hedeftir.

## Geliştirme ortamını başlatma

Proje kök dizininde çalıştır:

```bash
go run ./app run
```

Bu komut Go arka ucunu (`backend/src`, varsayılan olarak `:7777`) ve Vue geliştirme sunucusunu (`:5173`) birlikte başlatır. Tarayıcı otomatik açılır. Durdurmak için `Ctrl+C` kullan.

## Masaüstü uygulaması oluşturma

Varsayılan derleme, Electron tabanlı masaüstü uygulamasını üretir. Uygulama kendi penceresinde açılır; normal kullanımda tarayıcı açılmaz. Arka uç uygulamayla birlikte başlar ve uygulama kapatıldığında durur. Kullanıcı verileri işletim sisteminin kullanıcı veri klasöründe saklanır.

```bash
go run ./app build                        # Bu bilgisayar için
go run ./app build --target macos-arm64   # Apple Silicon Mac
go run ./app build --target macos-amd64   # Intel Mac
go run ./app build --target windows-amd64 # Windows taşınabilir ZIP
go run ./app build --target linux-amd64   # Linux x86-64
go run ./app build --target linux-arm64   # Linux ARM64
go run ./app build --target all           # Tüm hedefler
```

### Masaüstü derleme çıktıları

| Hedef | Çıktı | Kurulum / çalıştırma |
|---|---|---|
| `macos-arm64` | `builds/macos/Athena-macos-arm64.dmg` | Uygulamayı Uygulamalar klasörüne sürükle ve aç |
| `macos-amd64` | `builds/macos/Athena-macos-amd64.dmg` | Uygulamayı Uygulamalar klasörüne sürükle ve aç |
| `windows-amd64` | `builds/windows/Athena-windows-amd64.zip` | ZIP'i çıkar ve `Athena.exe` dosyasını çalıştır |
| `linux-amd64` | `builds/linux/athena-linux-amd64.deb` | `sudo dpkg -i builds/linux/athena-linux-amd64.deb` |
| `linux-arm64` | `builds/linux/athena-linux-arm64.deb` | `sudo dpkg -i builds/linux/athena-linux-arm64.deb` |

Aynı masaüstü derlemesini başlatmak için şu komut da kullanılabilir:

```bash
go run ./app electron
```

Windows için NSIS kurulum sihirbazlı `.exe` yalnızca Rosetta yüklü Apple Silicon Mac'te veya Windows makinede üretilebilir. Taşınabilir ZIP çıktısı varsayılan seçenektir.

## Hafif sürümü oluşturma

Hafif sürümde arayüz Go binary'sinin içine gömülür. Uygulama başlatıldığında yerel sunucu açılır ve tarayıcı otomatik başlatılabilir.

```bash
go run ./app light                        # Bu bilgisayar için
go run ./app light --target windows-amd64 # Windows
go run ./app light --target linux-amd64   # Linux x86-64
go run ./app light --target linux-arm64   # Linux ARM64
go run ./app light --target macos-arm64   # Apple Silicon Mac
go run ./app light --target macos-amd64   # Intel Mac
go run ./app light --target all           # Tüm hedefler
```

### Hafif sürüm çıktıları

| Hedef | Çıktı | Kurulum / çalıştırma |
|---|---|---|
| `windows-amd64` | `builds/light/windows/athena-windows-amd64.exe` ve taşınabilir ZIP | `athena.exe --app` veya paketteki `.bat` dosyası |
| `linux-amd64` | `builds/light/linux/athena-linux-amd64.deb` | `sudo dpkg -i builds/light/linux/athena-linux-amd64.deb`; ardından menüden Athena'yı aç veya `athena --app` çalıştır |
| `linux-arm64` | `builds/light/linux/athena-linux-arm64.deb` | Paketi kur ve `athena --app` komutuyla başlat |
| `macos-arm64` | `builds/light/macos/Athena-macos-arm64.dmg` | Uygulamayı Uygulamalar klasörüne sürükle ve aç |
| `macos-amd64` | `builds/light/macos/Athena-macos-amd64.dmg` | Uygulamayı Uygulamalar klasörüne sürükle ve aç |

## İlk çalıştırma

- Athena API anahtarı olmadan başlatılabilir. Kullanacağın anahtarları uygulamadaki **Ayarlar** bölümünden ekleyebilirsin. Anahtarlar kullanıcı veri klasöründe saklanır.
- Varsayılan veri klasörleri:
  - **macOS:** `~/Library/Application Support/Athena`
  - **Linux:** `~/.local/share/athena`
  - **Windows:** `%APPDATA%/Athena`
- Veri klasörünü `ATHENA_DATA_DIR` ortam değişkeniyle değiştirebilirsin.
- **macOS:** İlk açılışta uygulamaya sağ tıklayıp **Aç** seçeneğini kullanman gerekebilir. İndirilen dosya karantinaya alındıysa aşağıdaki komut kullanılabilir:
  ```bash
  xattr -d com.apple.quarantine <dosya>
  ```
- **Windows:** SmartScreen uyarısı çıkarsa yalnızca dosyanın kaynağına güveniyorsan **Ek bilgi > Yine de çalıştır** adımlarını izle.
- **Windows Defender:** Dosyanın yanlışlıkla karantinaya alındığını düşünüyorsan önce dosyanın kaynağını ve güvenilirliğini doğrula. Gerekirse dosyayı Microsoft'a yanlış pozitif olarak bildir: [Microsoft Dosya Gönderimi](https://www.microsoft.com/en-us/wdsi/filesubmission). Güvenlik korumalarını gelişigüzel kapatmak veya klasörü doğrulamadan dışlama listesine eklemek önerilmez.
- `7777` portu doluysa Athena `7777–7796` aralığındaki boş bir portu otomatik seçer.

## Arka uç komutları ve yapılandırma

Hafif sürüm veya doğrudan arka uç binary'si şu seçeneklerle çalıştırılabilir:

```bash
athena --app                 # Sunucuyu başlat ve tarayıcıyı aç
athena --app --open=false    # Yalnızca sunucuyu başlat; tarayıcı açma
athena --port 7781           # Portu elle belirle
athena --app --port 7781
```

Desteklenen yapılandırma ortam değişkenleri arasında şunlar bulunur:

```text
ATHENA_DATA_DIR
ATHENA_PORT
ATHENA_BIND
ATHENA_API_TOKEN
ATHENA_HTTPS
ATHENA_HTTPS_PORT
ATHENA_HTTPS_HOST
ATHENA_HTTPS_CERT
ATHENA_HTTPS_KEY
GROQ_API_KEY
```

Diğer ayarlar uygulamanın **Ayarlar** ekranından da yönetilebilir.

## Main Server

`mainserver/`, Athena için bağımsız bir Go ağ geçidi ve aktif düğümdür. Kullanıcı hesapları, sınırlı istemci anahtarları, düğüm kaydı, kalp atışı, keşif, puanlama, yönlendirme, arama, çağrı sinyalleşmesi ve bağlantı yönetimi sağlar. Yalnızca stdlib kullanır ve ayrı bir modüldür.

```bash
cd mainserver
MAIN_MASTER_KEY='uzun-rastgele-anahtar' MAIN_ENROLLMENT_KEY='düğüm-kayıt-anahtarı' go run .
```

Ana ortam değişkenleri:

```text
MAIN_ADDR, MAIN_PORT, MAIN_DATA_DIR
MAIN_MASTER_KEY, MAIN_MASTER_KEY_FILE, MAIN_MASTER_KEY_SHA256
MAIN_ENROLLMENT_KEY, MAIN_ENROLLMENT_KEY_FILE
MAIN_PUBLIC_ADDRESS, MAIN_TLS_CERT, MAIN_TLS_KEY
MAIN_SEARCH_PROVIDER, MAIN_SEARCH_API_KEY
MAIN_HEARTBEAT_INTERVAL, MAIN_UNHEALTHY_AFTER, MAIN_HEARTBEAT_TIMEOUT
MAIN_RATE_LIMIT, MAIN_AUTH_RATE_LIMIT, MAIN_NODE_RATE_LIMIT
MAIN_ALLOWED_ORIGINS
```

Athena için sınırlı bir istemci anahtarı oluştur:

```bash
curl -X POST http://127.0.0.1:7090/api/v1/auth/clients \
  -H "X-Main-Master: $MAIN_MASTER_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"name":"athena","scopes":["auth","users","search","chat","calls","connections","servers"]}'
```

Dönen `client.id` ve `client_secret` değerlerini aşağıdaki ortam değişkenlerine yaz. İstemci anahtarı master anahtarından ayrıdır ve yalnızca verilen kapsamlarla çalışır.

Athena arka ucunu Main Server'a bağlamak için:

```text
ATHENA_MAIN_URL
ATHENA_MAIN_CLIENT_ID, ATHENA_MAIN_CLIENT_SECRET
ATHENA_MAIN_EMAIL, ATHENA_MAIN_PASSWORD
ATHENA_MAIN_NODE, ATHENA_MAIN_ENROLLMENT_KEY
ATHENA_MAIN_PUBLIC_URL
ATHENA_MAIN_SERVICES=search,chat,calls,connections
```

`ATHENA_MAIN_SERVICES` içinde `chat` olmalı; aksi halde giriş yapan kullanıcının sohbeti Main Server üzerinden düğüme yönlenmez.

`ATHENA_MAIN_NODE=true` olduğunda arka uç kendini düğüm olarak kaydeder, kalp atışı gönderir ve Main Server'dan gelen imzalı işleri `/api/v1/node/execute` üzerinden yürütür. Main Server erişilemezse arama ve diğer yerel yetenekler yerel olarak çalışmaya devam eder. Düğüm kimliği `data/main-node.json` içinde `0600` izinleriyle saklanır; master anahtarı hiçbir zaman istemcide, arayüzde veya günlükte tutulmaz.

Main Server yalnızca yönlendirme ve sinyalleşme üst verisini görür. Arama sonuçları düğümden gelir; çağrı ve bağlantı içeriği uçtan uca şifreli kalır. Bu Docker kurulumu doğrudan `http://athenaproxy.yigitkabak.tr:7090` üzerinden çalışır; TLS yoktur. Genel internete açık üretim kullanımında HTTPS için bir ters vekil eklemen önerilir.

### Docker ile sürekli çalıştırma

Main Server'ı arka planda ve sunucu her açıldığında otomatik başlayacak şekilde çalıştır. Tüm dağıtım dosyaları `mainserver/` içindedir; komutları bu dizinde çalıştır:

```bash
cd mainserver
test -f .env || cp .env.example .env
docker compose up -d --build
docker compose ps
docker compose logs -f mainserver
```

7090 portu sunucu güvenlik duvarında açık olmalı. Sağlık kontrolü:

```bash
curl http://127.0.0.1:7090/health
```

`restart: always` sayesinde konteyner çöktüğünde veya makine yeniden başladığında kendiliğinden ayağa kalkar. Docker servisinin de açılışta etkin olması gerekir:

```bash
sudo systemctl enable --now docker
```

İlk açılışta anahtarlar kalıcı `athena-mainserver-data` hacmine yazılır; imaja, Git'e veya loglara girmez:

```bash
docker compose exec mainserver cat /data/master.key
docker compose exec mainserver cat /data/enrollment.key
```

Master anahtarını yalnızca yönetici işlemlerinde kullan. Athena için sınırlı bir istemci anahtarı oluştur:

```bash
docker compose exec mainserver sh -c 'curl -s -X POST "http://127.0.0.1:${MAIN_PORT}/api/v1/auth/clients" -H "X-Main-Master: $(cat /data/master.key)" -H "Content-Type: application/json" -d "{\"name\":\"athena\",\"scopes\":[\"auth\",\"users\",\"search\",\"chat\",\"calls\",\"connections\",\"servers\"]}"'
```

Uzak makinelerden erişim için `.env` içindeki `MAIN_PUBLIC_ADDRESS` değeri `athenaproxy.yigitkabak.tr` olarak ayarlıdır. Bu kurulumda TLS yoktur; adres `http://athenaproxy.yigitkabak.tr:7090` şeklindedir. HTTPS istersen ters vekil ekleyip `MAIN_TRUST_PROXY=true` yap.

Veriler `athena-mainserver-data` Docker hacminde tutulur. `.dockerignore` yalnızca `mainserver/` derleme bağlamını kullanır; `.env` imaja gönderilmez. Güncellemek için `mainserver/` dizininde:

```bash
docker compose up -d --build
```

### Çağrılar (karşılıklı ses)

İki cihaz arasında ses için Main Server sinyalleşmeyi, coturn ise NAT geçişini sağlar. Medya uçtan uca şifreli WebRTC ile doğrudan cihazlar arasında akar; sunucu medyayı görmez.

`mainserver/.env` içinde gerekli ayarlar:

```env
MAIN_WEBRTC_ENABLED=true
MAIN_STUN_URLS=stun:athenaproxy.yigitkabak.tr:3478
MAIN_TURN_URLS=turn:athenaproxy.yigitkabak.tr:3478?transport=udp,turn:athenaproxy.yigitkabak.tr:3478?transport=tcp
MAIN_TURN_SECRET=<openssl rand -hex 32>
MAIN_TURN_REALM=athenaproxy.yigitkabak.tr
MAIN_TURN_TTL=1h
```

`MAIN_TURN_SECRET` hem coturn hem Main Server için aynı olmalı. Güvenlik duvarında şu portları aç:

```text
7090/tcp
3478/tcp
3478/udp
49160-49200/udp
```

iOS istemcisi için uç noktalar, akış ve Swift örnekleri: [`mainserver/CALLS.md`](mainserver/CALLS.md).

| Uç nokta | İş |
|---|---|
| `POST /api/v1/chat` | Giriş yapan kullanıcının sohbetini düğüme yönlendir |
| `GET /api/v1/ice` | Geçici TURN kimlik bilgisi ve STUN listesi |
| `GET /api/v1/users/lookup?email=` | Aranacak kullanıcıyı bul |
| `POST /api/v1/calls` | Çağrı başlat |
| `GET /api/v1/calls/events?since=&wait=` | Gelen çağrıları long-poll et |
| `POST /api/v1/calls/{id}/signal` | Offer, answer veya ICE gönder |
| `GET /api/v1/calls/{id}/signals?since=&wait=` | Sinyalleri long-poll et |

### Athena arayüzünde hesap, sohbet ve sesli arama

Frontend'de **Ayarlar > Hesap** bölümünü aç ve sırasıyla:

1. Ana sunucu adresi: `http://athenaproxy.yigitkabak.tr:7090`
2. İstemci kimliği ve istemci anahtarı: yukarıdaki istemci oluşturma komutunun döndürdüğü `client.id` ve `client_secret`
3. **Kaydet**
4. **Hesap oluştur** veya **Giriş yap**

Giriş yapılmadan **Çağrı** düğmesi hesap ekranını açar; sesli arama başlatılamaz. Giriş yapıldıktan sonra:

- Sohbet istekleri `POST /api/v1/chat` ile Main Server'a, oradan kayıtlı düğüme gider.
- Sesli arama `POST /api/v1/calls` ile başlar; medya WebRTC ile uçtan uca şifreli akar.
- Gelen çağrılar `GET /api/v1/calls/events` ile dinlenir.

İstemci anahtarı master anahtarı değildir ve yalnızca verilen kapsamlarla çalışır. Master anahtarı arayüze, tarayıcıya, Git'e veya loglara girmez.

### Debian sunucu kurulumu

```bash
sudo apt update
sudo apt install -y ca-certificates curl gnupg git ufw
sudo install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/debian/gpg | sudo gpg --dearmor -o /etc/apt/keyrings/docker.gpg
sudo chmod a+r /etc/apt/keyrings/docker.gpg
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/debian $(. /etc/os-release && echo $VERSION_CODENAME) stable" | sudo tee /etc/apt/sources.list.d/docker.list >/dev/null
sudo apt update
sudo apt install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
sudo systemctl enable --now docker
sudo usermod -aG docker $USER
newgrp docker
```

Projeyi sunucuya al ve Main Server'ı başlat:

```bash
git clone <depo-adresi> athena
cd athena/mainserver
cp .env.example .env
TURN_SECRET=$(openssl rand -hex 32)
sed -i "s|^MAIN_PORT=.*|MAIN_PORT=7090|" .env
sed -i "s|^MAIN_PUBLIC_ADDRESS=.*|MAIN_PUBLIC_ADDRESS=athenaproxy.yigitkabak.tr|" .env
sed -i "s|^MAIN_TURN_SECRET=.*|MAIN_TURN_SECRET=$TURN_SECRET|" .env
docker compose up -d --build
docker compose ps
docker compose logs -f mainserver turn
```

Güvenlik duvarı:

```bash
sudo ufw allow 7090/tcp
sudo ufw allow 3478/tcp
sudo ufw allow 3478/udp
sudo ufw allow 49160:49200/udp
sudo ufw reload
```

Frontend için istemci anahtarı oluştur:

```bash
cd athena/mainserver
docker compose exec mainserver sh -c 'curl -s -X POST "http://127.0.0.1:${MAIN_PORT}/api/v1/auth/clients" -H "X-Main-Master: $(cat /data/master.key)" -H "Content-Type: application/json" -d "{\"name\":\"athena-web\",\"scopes\":[\"auth\",\"users\",\"search\",\"chat\",\"calls\",\"connections\",\"servers\"]}"'
```

Dönen `client.id` ve `client_secret` değerlerini Athena arayüzünde **Ayarlar > Hesap** bölümüne gir. Master anahtarını buraya girme.

Athena arka ucunun aynı Main Server'a bağlanması için:

```env
ATHENA_MAIN_URL=http://athenaproxy.yigitkabak.tr:7090
ATHENA_MAIN_CLIENT_ID=cli_...
ATHENA_MAIN_CLIENT_SECRET=csk_...
ATHENA_MAIN_EMAIL=dugum@eposta.com
ATHENA_MAIN_PASSWORD=dugum-sifresi
ATHENA_MAIN_NODE=true
ATHENA_MAIN_ENROLLMENT_KEY=...
ATHENA_MAIN_SERVICES=search,chat,calls,connections
```

Sağlık kontrolü:

```bash
curl -s http://127.0.0.1:7090/health
```

## Telefondan erişim

Athena'ya aynı Tailscale ağına bağlı telefonundan HTTPS üzerinden erişebilirsin. Safari, mikrofon iznini yalnızca güvenli bağlamlarda verdiğinden sesli komutlar için HTTPS kullanılması gerekir.

1. Bilgisayarına ve telefonuna Tailscale kur ve aynı tailnet'e bağlan.
2. Tailscale yönetim panelinde **DNS > HTTPS Certificates** ayarını etkinleştir.
3. Athena'da **Ayarlar > Telefon** bölümünü aç.
4. Modu `Otomatik` veya `HTTPS`, portu `8443` olarak ayarla; ardından **Kaydet ve dene** seçeneğine bas.
5. **Kopyala** ile oluşturulan bağlantıyı telefonda aç ve istendiğinde mikrofon iznini ver.

Bağlantı, sunucunun erişim anahtarını telefona bir kez aktarır ve telefon bu bilgiyi saklar.

HTTPS sunucusu yalnızca Tailscale IP adresine bağlanır. Sertifika, veri klasöründeki `certs/` dizininde tutulur; uygulama açılışta sertifikanın süresini denetler ve gerektiğinde yeniler. `HTTP` modu yalnızca aynı yerel ağdaki kullanım içindir ve Safari'de mikrofon izni sağlamaz.

Telefon aynı arka uca bağlandığından sunucudaki anahtarlar, erişim modu ve asistan araçları kullanılır. Verilen komutlar telefonda değil, Athena'nın çalıştığı bilgisayarda yürütülür.

## Bilgisayarı uzaktan kontrol etme

Athena'daki **Kontrol** görünümü, bilgisayarı yerel ağ veya yapılandırılmış uzaktan bağlantı üzerinden izlemek ve kullanmak içindir. Telefon ya da aynı ağa bağlı başka bir cihazdan verilen işlemler bilgisayarda çalışır.

### Kontrol özellikleri

- **Canlı ekran:** Ekran yaklaşık 1,2 saniyede bir JPEG kare olarak yayınlanır. Görüntüye tıklayarak sol tık, sağ tık veya çift tık gönderebilir; tekerlekle kaydırabilirsin. **Tam ekran** modu da tıklama ve touchpad kullanımını destekler.
- **Touchpad:** Görünen alanı sürükleyerek bilgisayarın imlecini hareket ettirebilirsin. Tek dokunuş sol tık, art arda iki dokunuş sağ tık işlevi görür. İki parmakla kaydırma ve ayrı sağ tık, çift tık ve kaydırma düğmeleri de bulunur.
- **Klavye ve pano:** Etkin uygulamaya metin yazdırabilir, pano içeriğini okuyup değiştirebilir ve Enter, Esc, Tab gibi tuşları veya kısayolları gönderebilirsin. Panoya yazılan metin geri okunarak doğrulanır; sonuç karakter sayısıyla gösterilir.
- **Ses ve medya:** Ses seviyesini ayarlayabilir veya sesi kapatabilir; Spotify ya da Music'te çalan parçayı görüntüleyip kontrol edebilirsin.
- **Platform arama:** YouTube, YouTube Music, Spotify, Google, GitHub, Reddit, X, Instagram, TikTok, Netflix, Twitch, Amazon, Trendyol, Hepsiburada ve LinkedIn üzerinde arama başlatabilirsin. Bu alandan uygulama açma işlevine de ulaşabilirsin.
- **Dosya gönderme:** Seçtiğin dosya ekranda bir kart olarak görünür. Kartı yukarı kaydırarak dosyayı `~/AthenaAktarim` klasörüne aktarabilir ve bilgisayarda varsayılan uygulamasıyla açabilirsin. Karttaki gönderme düğmesi ve **Tümünü gönder** aynı işlevi görür. Dosya tarayıcısından dosyayı açabilir, indirebilir veya Finder'da gösterebilirsin.
- **Güç işlemleri:** Ekranı kilitleyebilir veya bilgisayarı uykuya alabilirsin. Yeniden başlatma ve kapatma işlemleri arayüzde onay gerektirir.
- **Ekran görüntüsü:** Görüntüler `~/Pictures/Athena` klasörüne PNG olarak kaydedilir.

### Sesli komut örnekleri

- “Fareyi sağ üst köşeye götür ve tıkla.”
- “Aşağı kaydır.” / “Çift tıkla.”
- “Ekrana şunu yaz: yarın toplantı var.”
- “Enter bas.” / “Command Space bas.”
- “Müziği duraklat.” / “Sonraki şarkıya geç.”
- “YouTube'da lo-fi müzik ara.”
- “Spotify'da Daft Punk ara.”
- “Google'da hava durumu ara.”
- “Masadaki rapor.pdf dosyasını gönder ve aç.”

Bu araçlar, yapılandırılmış erişim moduna bağlı olarak onay isteyebilir. Onay numarası sohbet yanıtında görünür; işlemi **Onaylar** panelinden onaylayabilirsin.

## macOS izinleri

Kontrol özelliklerinin tamamı macOS'ta gerekli izinler verilmeden çalışmayabilir.

1. **Ekran Kaydı:** **Sistem Ayarları > Gizlilik ve Güvenlik > Ekran Kaydı** bölümünden Athena'ya izin ver. İzni verdikten sonra uygulamayı kapatıp yeniden aç. Kontrol görünümündeki **Ekran Kaydı** düğmesi, izin eksikse ilgili ayar panelini açar.
2. **Erişilebilirlik:** Fare tıklamaları, touchpad tıklamaları, klavye ve metin yazma için **Sistem Ayarları > Gizlilik ve Güvenlik > Erişilebilirlik** bölümünden Athena'ya izin ver.
3. **Otomasyon:** İlk medya veya güç işleminde macOS, Spotify, Music ya da System Events için izin isteyebilir. İşlemi kullanmak istiyorsan izin ver.
4. **Mikrofon:** Sesli komutlar için **Sistem Ayarları > Gizlilik ve Güvenlik > Mikrofon** bölümünden Athena'ya izin ver.

İzin durumu `osascript` veya `screencapture` alt süreçlerinden değil, doğrudan Athena'nın Electron kimliğinden okunur. Canlı ekran kareleri de aynı Electron kimliğiyle alınır. Uygulama, yeniden derlemelerde izinlerin korunmasına yardımcı olmak için sabit `com.projectathena.app` kimliğiyle ad-hoc imzalanır.

Dosya görünümü ilk açılışta `~/AthenaAktarim` klasörünü gösterir. İndirilenler, Belgeler veya Masaüstü gibi klasörleri ilk kez açtığında macOS dosya erişimi için ayrıca izin isteyebilir.

İmleci hareket ettirmek Erişilebilirlik izni olmadan çalışabilir; tıklama, kaydırma, klavye ve metin yazma işlemleri izin gerektirir. Dosya aktarımı ve uygulama açma da bu izinlerden bağımsız olarak çalışabilir.

## Güvenlik notları

- Athena API anahtarı olmadan başlayabilse de uzaktan ekran ve kontrol erişimini açmadan önce **Ayarlar** bölümünden güçlü bir API anahtarı belirle.
- Kontrol uçları diğer Athena API'leriyle aynı erişim anahtarını kullanır.
- Uzaktan erişimi mümkün olduğunca Tailscale ağıyla sınırla; kontrol portlarını doğrudan internete açma.
- Bilgisayarda komut çalıştırma, dosya işlemleri ve güç kontrolleri gibi yetenekler bulunduğundan erişim anahtarını gizli tut ve yalnızca güvendiğin cihazlarla paylaş.
