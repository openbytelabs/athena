FROM golang:1.27.1-alpine AS build

ENV GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/mainserver .

FROM python:3.12-slim

ENV PYTHONUNBUFFERED=1
ENV HF_HOME=/data/pocket-tts
ENV HF_HUB_CACHE=/data/pocket-tts/hub

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl tzdata \
    && rm -rf /var/lib/apt/lists/* \
    && pip install --no-cache-dir torch --index-url https://download.pytorch.org/whl/cpu \
    && pip install --no-cache-dir pocket-tts-turkish \
    && groupadd -r athena \
    && useradd -r -g athena -d /app -s /usr/sbin/nologin athena \
    && mkdir -p /app /data /certs \
    && chown -R athena:athena /app /data

WORKDIR /app
COPY --from=build /out/mainserver /app/mainserver
COPY entrypoint.sh /app/entrypoint.sh
RUN chmod 0755 /app/entrypoint.sh && chown athena:athena /app/mainserver /app/entrypoint.sh

USER athena
EXPOSE 7090
ENTRYPOINT ["/app/entrypoint.sh"]
