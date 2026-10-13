# Athena — Kurulum ve Başlatma

Athena'yı yerel ortamınızda çalıştırmak için aşağıdaki adımları sırasıyla uygulayın.

## Gereksinimler

- Golang
- Git
- Athena proje dosyaları

## 1. Environment Dosyasını Yapılandırma

Sistemi başlatmadan önce gerekli ortam değişkenlerini içeren `.env` dosyasını doldurmanız gerekmektedir. Kullanacağınız API anahtarları ve diğer yapılandırma değerlerini ilgili alanlara girin.

## 2. Data Dosyalarını İndirme

Athena'nın ihtiyaç duyduğu veri dosyalarını aşağıdaki bağlantıdan indirin:

**https://www.mediafire.com/file/owkhw6u7qbo0ljx/data.zip/file**

İndirdiğiniz `data.zip` dosyasını çıkartın ve içindeki `data` klasörünü projenin aşağıdaki dizinine yerleştirin:

```text
backend/src/data/
```

Klasör yapısının doğru olduğundan emin olun.

## 3. Go Modüllerini Yükleme

Terminali açın ve backend dizinine gidin:

```bash
cd backend/src
```

Gerekli Go modüllerini indirmek ve bağımlılıkları düzenlemek için şu komutu çalıştırın:

```bash
go mod tidy
```

## 4. Athena'yı Başlatma

Bağımlılıklar yüklendikten sonra backend dizininde aşağıdaki komutu çalıştırın:

```bash
go run .
```

Uygulama başarıyla başlatıldığında beta arayüzüne tarayıcınız üzerinden erişebilirsiniz:

**http://localhost:7777**

Bu arayüz üzerinden Athena'nın özelliklerini ve araçlarını kullanabilirsiniz.

## ⚠️ Önemli Uyarı

Athena şu anda **macOS üzerinde stabil çalışacak şekilde geliştirilmiştir.** Sistemde bulunan araçların büyük çoğunluğu macOS ortamına göre tasarlanmıştır. Bu nedenle Windows ve Linux sistemlerinde bazı özellikler düzgün çalışmayabilir veya hiç çalışmayabilir.

Farklı işletim sistemlerinde kullanım için ek uyarlamalar gerekebilir.

---

*Athena geliştirme aşamasında olan bir projedir. Beta sürümünde hatalarla karşılaşabilirsiniz.*