# Athena Calls — Sunucu Sözleşmesi (iOS)

Bu doküman, Athena'nın kullanıcıyı gerçek bir telefon aramasıyla aramasını ve kullanıcının Athena'yı aramasını sağlayan sunucu sözleşmesini tanımlar.

## Mimari

```text
Web / iOS ──HTTP──► Main Server ──long-poll──► iPhone
                         │                       │
                         └── çağrı durumu ───────┘
                                                 │
                                       CallKit + AVSpeechSynthesizer
                                       + SFSpeechRecognizer
```

- **Sinyalleşme:** Main Server, `http://athenaproxy.yigitkabak.tr:7090`
- **Ses:** Telefonun kendi ses oturumu. Sunucu medya taşımaz, WebRTC kullanılmaz.
- **Arayan:** Athena yalnızca kendi kullanıcısını arar. Kullanıcı da yalnızca Athena'yı arayabilir.
- **Çağrı türü:** `metadata.mode=athena`, `from_user_id == to_user_id == owner`.
- **Kaynak:** `metadata.source` değeri `web`, `ios`, `schedule` veya `athena` olur.
- **Bildirim:** APNs ve VoIP push kullanılmaz. Çağrılar uygulama açıkken long-poll ile alınır.

## 1. Kimlik bilgileri

| Katman | Başlık | Nereden |
|---|---|---|
| İstemci | `X-Client-ID`, `X-Client-Secret` | Master anahtarla bir kez oluşturulur, kullanıcı uygulamaya kendisi girer |
| Kullanıcı | `Authorization: Bearer <access_token>` | Kayıt/giriş sonrası |

İstemci anahtarı oluşturma:

```bash
cd mainserver
docker compose exec mainserver sh -c 'curl -s -X POST "http://127.0.0.1:${MAIN_PORT}/api/v1/auth/clients" \
  -H "X-Main-Master: $(cat /data/master.key)" \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"ios\",\"scopes\":[\"auth\",\"users\",\"search\",\"chat\",\"calls\",\"connections\",\"servers\"]}"'
```

Dönen `client.id` ve `client_secret` uygulamanın giriş ekranındaki "Sunucu ve istemci" bölümüne kullanıcı tarafından girilir. Master anahtarı uygulamaya, kaynak koduna, Git'e veya loglara girmez.

## 2. Kimlik doğrulama

### 2.1 Kayıt

```http
POST /api/v1/auth/register
X-Client-ID: cli_...
X-Client-Secret: csk_...
Content-Type: application/json

{"email":"a@example.com","password":"en-az-10-karakter","name":"Alice"}
```

```json
{"user":{"id":"usr_..."},"access_token":"...","token_type":"Bearer","expires_at":1794250000}
```

### 2.2 Giriş

```http
POST /api/v1/auth/login
X-Client-ID: cli_...
X-Client-Secret: csk_...

{"email":"a@example.com","password":"..."}
```

### 2.3 Token yenileme

```http
POST /api/v1/auth/refresh
Authorization: Bearer <token>
```

## 3. Athena çağrısı

Web, iOS veya zamanlanmış görev aynı uç noktayı kullanır:

```http
POST /api/v1/athena/call
X-Client-ID: cli_...
X-Client-Secret: csk_...
Authorization: Bearer <token>
Content-Type: application/json

{"message":"Merhaba, ben Athena.","source":"web","device_id":"cihaz-uuid"}
```

Yanıt:

```json
{
  "call":{
    "call_id":"call_...",
    "from_user_id":"usr_...",
    "to_user_id":"usr_...",
    "state":"ringing",
    "transport":"poll",
    "metadata":{"mode":"athena","from_name":"Athena","message":"Merhaba, ben Athena.","source":"web"},
    "created_at":1794249000,
    "expires_at":1794250200
  },
  "client_id":"cli_..."
}
```

- `source=ios` ise çağrıyı başlatan uygulama kendi CallKit aramasını yönetir.
- Diğer kaynaklarda çağrı sunucuda `ringing` durumuna geçer; açık olan iOS uygulaması bunu long-poll ile alır.
- Uygulama kapalıyken çağrı yalnızca açılışta `GET /api/v1/calls` ile görülür. Arka planda çalma desteği yoktur.

## 4. Çağrı olayları

Uygulama açıkken çağrı durumu long-poll ile izlenir:

```http
GET /api/v1/calls/events?since=<next>&wait=25
Authorization: Bearer <token>
```

İlk açılışta `since` göndermeden bir kez çağır; sunucu yalnızca güncel imleci döner:

```json
{"calls":[],"count":0,"next":42,"time":1794249000}
```

Sonraki isteklerde `next` değerini `since` olarak kullan:

```json
{
  "calls":[
    {"call_id":"call_...","from_user_id":"usr_...","to_user_id":"usr_...",
     "state":"ringing","transport":"poll","created_at":1794249000}
  ],
  "count":1,
  "next":43,
  "time":1794249001
}
```

- `state`: `ringing`, `accepted`, `rejected`, `ended`.
- `end_reason`: `rejected`, `ended`, `timeout`.
- Uygulama açılırken `GET /api/v1/calls` ile mevcut çağrıları da okuyabilir; böylece uygulama kapalıyken başlatılan çağrı kaçırılmaz.

Kabul:

```http
POST /api/v1/calls/{call_id}/accept
```

Reddet:

```http
POST /api/v1/calls/{call_id}/reject
```

Bitir:

```http
POST /api/v1/calls/{call_id}/end
```

Yalnızca çağrının hedefi kabul veya reddedebilir. Çağrının taraflarından biri bitirebilir.

## 5. iOS CallKit

- Uygulama açıkken long-poll ile gelen `ringing` çağrısı için `CXProvider.reportNewIncomingCall` çağrılır.
- Kullanıcı yanıtladığında `CXAnswerCallAction` sunucuya `accept` gönderir.
- Kullanıcı reddettiğinde `CXEndCallAction` sunucuya `reject` gönderir.
- Görüşme boyunca Athena `AVSpeechSynthesizer` ile konuşur, `SFSpeechRecognizer` ile kullanıcıyı dinler.
- Çağrı kapatıldığında ses oturumu ve konuşma tanıma hemen durdurulur.
- Simülatörde CallKit kullanılamadığında uygulama kendi çağrı ekranını gösterir.

`Info.plist`:

```xml
<key>UIBackgroundModes</key>
<array>
  <string>audio</string>
  <string>fetch</string>
</array>
<key>NSMicrophoneUsageDescription</key>
<string>Athena ile sesli konuşmak için mikrofon gerekli.</string>
<key>NSSpeechRecognitionUsageDescription</key>
<string>Athena konuşmanı yazıya çevirmek için konuşma tanıma kullanır.</string>
```

Push Notifications yeteneği ve `aps-environment` entitlement'ı kullanılmaz. Ücretsiz Apple kişisel takımıyla Debug yapılandırması doğrudan cihaza kurulabilir.

## 6. Zamanlanmış aramalar

Kullanıcı "Her gün saat 08:40'ta beni ara ve şunu söyle: ..." dediğinde ajan `schedule_call` aracını kullanır:

```json
{"cron":"40 8 * * *","message":"Günaydın, bugünkü planını hatırlatmak için aradım.","name":"Sabah araması"}
```

Görev `kind=call` olarak saklanır. Zamanlayıcı tetiklendiğinde LLM çalıştırmadan doğrudan `POST /api/v1/athena/call` çağrısı yapılır ve `source=schedule` gönderilir.

Zamanlanmış görevler:

```http
GET /api/scheduler
POST /api/scheduler
DELETE /api/scheduler/{id}
```

## 7. Sınırlar

| Konu | Değer |
|---|---|
| Cevapsız çağrı zaman aşımı | 120 saniye |
| Long-poll bekleme | en fazla 25 saniye |
| Kullanıcı başına Athena çağrısı | dakikada 30 |
| Mesaj uzunluğu | 500 karakter |

## 8. Hata kodları

| Kod | Anlam |
|---|---|
| 400 | Geçersiz JSON, e-posta veya çağrı durumu |
| 401 | İstemci/kullanıcı doğrulanamadı |
| 403 | Bu kullanıcı bu çağrının tarafı değil |
| 404 | Çağrı yok |
| 409 | Çağrı zaten bitmiş |
| 429 | Hız limiti |
| 500 | Sunucu hatası |
| 502 | Arka uç düğümü hatası |

## 9. Dağıtım kontrol listesi

```bash
cd mainserver
docker compose up -d --build
docker compose ps
docker compose logs -f mainserver
```

Doğrulama:

```bash
curl -s http://127.0.0.1:7090/health
curl -s -X POST http://127.0.0.1:7090/api/v1/athena/call \
  -H "X-Client-ID: cli_..." \
  -H "X-Client-Secret: csk_..." \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{"source":"web"}'
```
