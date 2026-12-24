FROM caddy:2-alpine

ARG TARGETARCH

RUN apk add --no-cache curl \
    && arch="${TARGETARCH:-$(uname -m)}" \
    && case "$arch" in \
         x86_64|amd64) arch=amd64 ;; \
         aarch64|arm64) arch=arm64 ;; \
         armv7l|arm) arch=arm ;; \
       esac \
    && curl -fsSL --retry 4 --retry-delay 2 \
       "https://caddyserver.com/api/download?os=linux&arch=${arch}&p=github.com/caddy-dns/cloudflare" \
       -o /usr/bin/caddy \
    && chmod +x /usr/bin/caddy \
    && caddy version
