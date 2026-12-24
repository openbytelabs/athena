FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/caracas .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
    && addgroup -g 10001 caracas \
    && adduser -D -H -u 10001 -G caracas caracas \
    && mkdir -p /data \
    && chown caracas:caracas /data
COPY --from=build /out/caracas /usr/local/bin/caracas
USER caracas
EXPOSE 6060
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/caracas"]
