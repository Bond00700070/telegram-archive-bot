# syntax=docker/dockerfile:1.7

# --- builder -----------------------------------------------------------------
FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags='-s -w' \
    -o /out/tgsave ./cmd/tgsave

# --- runtime -----------------------------------------------------------------
FROM alpine:3.20

RUN apk add --no-cache \
        ca-certificates \
        ffmpeg \
        aria2 \
        rclone \
        python3 \
        py3-pip \
    && pip3 install --no-cache-dir --break-system-packages yt-dlp \
    && adduser -D -H -u 10001 tgsave \
    && mkdir -p /data /work /etc/tgsave \
    && chown -R tgsave:tgsave /data /work /etc/tgsave

COPY --from=builder /out/tgsave /usr/local/bin/tgsave

USER tgsave
WORKDIR /etc/tgsave
ENV TGSAVE_WORK_DIR=/work
VOLUME ["/data", "/work", "/etc/tgsave"]

ENTRYPOINT ["/usr/local/bin/tgsave"]
CMD ["-config", "/etc/tgsave/config.toml"]
