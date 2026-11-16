FROM golang:1.27.1-alpine AS build

ENV GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/mainserver .

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl tzdata \
    && rm -rf /var/lib/apt/lists/* \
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
