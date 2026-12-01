# modernc.org/sqlite is pure Go, so CGO stays off and the binary is static.
FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /musubi-server ./cmd/musubi-server

FROM alpine:3.23

# Root CAs for connecting to HTTPS upstream sources.
RUN apk add --no-cache ca-certificates && mkdir -p /data

COPY --from=builder /musubi-server /usr/local/bin/musubi-server

WORKDIR /data

# Persist /data for config.yaml, musubi.db, and downloads/.
ENTRYPOINT ["/usr/local/bin/musubi-server"]
CMD ["serve", "-config", "/data/config.yaml"]

EXPOSE 8080
