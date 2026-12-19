# ============================================================
# Reel — single container (React app + Go/PocketBase server + ffmpeg)
# ============================================================
# Stage 1: build the React app with Node
# Stage 2: build the Go binary (CGO off, static)
# Stage 3: alpine runtime with ffmpeg/ffprobe (probing, remuxing to HLS, subtitle extraction; never re-encoding)
#
# Two volumes: /config is Reel's own data (database, picture cache, stream sessions); /data is the shared media tree
# (Yard's media-stack layout: /data/usenet/complete/..., /data/media/{tv,movies}) that SABnzbd writes to. Keeping them
# apart lets SABnzbd and Reel see the same paths and lets imports be hardlinks.
#
# Build: docker build -t reel .   (check out the Frameer submodule first)
# Run:   docker run -p 3014:3014 -v reel-config:/config -v /srv/media-stack:/data \
#          -e SECRET_KEY=$(openssl rand -hex 32) -e PUID=1000 -e PGID=1000 \
#          -e REEL_ADMIN_EMAIL=you@example.com -e REEL_ADMIN_PASSWORD=... reel
# ============================================================

FROM node:22.23.4-alpine AS frontend-builder
WORKDIR /app
COPY frontend/package*.json ./
RUN for i in 1 2 3; do npm ci && exit 0; echo "npm ci failed (attempt $i/3)"; [ "$i" = 3 ] && exit 1; sleep 5; done
COPY frontend/ .
ARG VERSION=dev
ENV VITE_APP_VERSION=$VERSION NODE_OPTIONS="--max-old-space-size=4096"
RUN npm run build

FROM golang:1.27.5-alpine AS backend-builder
ARG TARGETARCH
WORKDIR /build
# The Go kit from the Frameer submodule, where backend/go.mod's replace points (../frontend/src/frameer/go); it must be
# there before go mod download.
COPY frontend/src/frameer/go /frontend/src/frameer/go
COPY backend/go.mod backend/go.sum ./
RUN for i in 1 2 3; do go mod download && exit 0; echo "go mod download failed (attempt $i/3)"; [ "$i" = 3 ] && exit 1; sleep 5; done
COPY backend/ .
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -ldflags="-s -w -X main.Version=${VERSION}" -o reel ./cmd/reel

FROM alpine:3.24.3
RUN apk add --no-cache ca-certificates tzdata su-exec ffmpeg
WORKDIR /app
COPY --from=backend-builder /build/reel /app/reel
COPY scripts/container-entrypoint.sh /app/entrypoint.sh
COPY --from=frontend-builder /app/dist /app/public
RUN chmod +x /app/entrypoint.sh && mkdir -p /config /data

ENV PORT=3014 \
    HOST=0.0.0.0 \
    DATA_DIR=/config \
    FRONTEND_DIR=/app/public \
    PUID=10001 \
    PGID=10001 \
    UMASK=002

VOLUME ["/config", "/data"]
EXPOSE 3014

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -q --spider http://localhost:3014/health || exit 1

ENTRYPOINT ["/app/entrypoint.sh"]
CMD ["serve"]
