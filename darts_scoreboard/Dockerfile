# Builder runs on the build host's own architecture and cross-compiles; the
# binary is pure Go (no CGo). Base images are digest-pinned; Renovate keeps
# the digests current.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:373193bcdbf03ded14f4fce730caddd5fd877bebf719d7829c50a75589e45c8d AS builder
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
ARG BUILD_VERSION=dev

WORKDIR /src
COPY go/go.mod go/go.sum ./
RUN go mod download
COPY go/ .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -ldflags="-s -w -X main.version=${BUILD_VERSION}" -o /out/darts-scoreboard ./cmd/darts-scoreboard

FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

# android-tools: the adb client. ffmpeg: decoding the screen recording
# (capture mode "stream"). tesseract-ocr + English data: reading the
# scoreboard fields. su-exec: drop root after fixing /data ownership.
RUN apk upgrade --no-cache \
    && apk add --no-cache android-tools ffmpeg tesseract-ocr tesseract-ocr-data-eng su-exec \
    && adduser -D -H -h /data -u 1000 darts \
    && mkdir -p /data \
    && chown darts:darts /data

# adb keeps its key pair in $HOME/.android (the user's home is /data, which
# su-exec sets as HOME); /data survives updates, so the
# TV's "allow debugging" prompt is answered only once.
ENV HOME=/data
# Soft heap cap; frames are a few MB each and only one is held at a time.
ENV GOMEMLIMIT=96MiB

COPY --from=builder /out/darts-scoreboard /usr/local/bin/darts-scoreboard
COPY docker-entrypoint.sh /usr/local/bin/
RUN chmod +x /usr/local/bin/docker-entrypoint.sh

ENTRYPOINT [ "docker-entrypoint.sh" ]
CMD [ "darts-scoreboard" ]
