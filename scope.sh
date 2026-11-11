#!/bin/bash

SERVER="https://athenaproxy.yigitkabak.tr"

# 1. Master Key'i al (Parametre olarak verilmişse onu al, yoksa kullanıcıdan iste)
if [ -n "$1" ]; then
    MASTER_KEY="$1"
else
    read -p "🔑 Master Key'i girin: " MASTER_KEY
fi

if [ -z "$MASTER_KEY" ]; then
    echo "❌ Hata: Master key boş olamaz."
    exit 1
fi

echo "⏳ Tüm yetkilere sahip istemci oluşturuluyor..."

# 2. API İsteğini Gönder
RESPONSE=$(curl -s -X POST "$SERVER/api/v1/auth/clients" \
  -H "Content-Type: application/json" \
  -H "X-Main-Master: $MASTER_KEY" \
  -d '{
    "name": "full-access-admin",
    "scopes": ["auth", "users", "search", "chat", "calls", "connections", "servers"],
    "expires_in_seconds": 0
  }')

# 3. Sonucu Parse Et ve Göster
if command -v jq &> /dev/null; then
    ERROR=$(echo "$RESPONSE" | jq -r '.error // empty')
    if [ -n "$ERROR" ]; then
        echo "❌ Sunucu Hatası: $ERROR"
        exit 1
    fi
    
    CLIENT_ID=$(echo "$RESPONSE" | jq -r '.client.id')
    CLIENT_SECRET=$(echo "$RESPONSE" | jq -r '.client_secret')
    
    if [ "$CLIENT_ID" != "null" ] && [ -n "$CLIENT_ID" ]; then
        echo ""
        echo "✅ İstemci başarıyla oluşturuldu!"
        echo "=================================================="
        echo "👤 Client ID:     $CLIENT_ID"
        echo "🔐 Client Secret: $CLIENT_SECRET"
        echo "=================================================="
        echo ""
        echo "⚠️  NOT: Client Secret sadece bu ekranda gösterilir, güvenli bir yere kopyalayın."
    else
        echo "⚠️ Beklenmeyen bir yanıt alındı:"
        echo "$RESPONSE" | jq .
    fi
else
    echo "⚠️  Sisteminde 'jq' yüklü değil. JSON yanıtını manuel olarak okuyabilirsin:"
    echo "$RESPONSE"
fi