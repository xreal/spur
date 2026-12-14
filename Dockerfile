# syntax=docker/dockerfile:1

# One release image: the app, the ingest and the dashboard's assets, plus
# the files that run them on a server under /deploy. The same image starts
# every service; only the command differs.

# The assets and the binaries are built on the build machine's own platform
# (assets are platform-neutral, Go cross-compiles), so a multi-arch release
# never emulates Node or the Go toolchain.
FROM --platform=$BUILDPLATFORM node:24-slim AS assets
WORKDIR /src
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY vite.config.ts tsconfig.json ./
COPY resources ./resources
COPY public ./public
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS binaries
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ENV CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    flags="-s -w -X app/pkg/release.Version=$VERSION" && \
    go build -trimpath -ldflags "$flags" -o /out/spur . && \
    go build -trimpath -ldflags "$flags" -o /out/spur-ingest ./cmd/spur-ingest

FROM alpine:3.22
ARG VERSION=dev
RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -H -u 10001 -s /sbin/nologin spur && \
    mkdir -p /app/storage && chown spur:spur /app/storage

WORKDIR /app
COPY --from=binaries /out/spur /out/spur-ingest /usr/local/bin/
COPY --from=assets /src/public ./public
COPY deploy/compose.yaml deploy/Caddyfile deploy/spur deploy/install.sh /deploy/
COPY clickhouse/config.d /deploy/clickhouse/config.d
COPY clickhouse/users.d /deploy/clickhouse/users.d

ENV APP_BASE_PATH=/app \
    APP_ENV=production \
    APP_DEBUG=false \
    SERVER_HOST=0.0.0.0 \
    SERVER_PORT=8000 \
    INGEST_ADDR=0.0.0.0:8088 \
    LOG_CHANNEL=stderr

LABEL org.opencontainers.image.title="Spur" \
      org.opencontainers.image.description="E-commerce analytics you host yourself" \
      org.opencontainers.image.version="$VERSION"

USER spur
VOLUME /app/storage
EXPOSE 8000 8088
CMD ["spur"]
