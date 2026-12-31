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

# The server agent, in Blood: one static binary per architecture for any
# Linux, linked against musl. Its toolchain is pre-1.0, so the version and
# its checksums are pinned here and in agent/package.blood.
FROM --platform=$BUILDPLATFORM debian:trixie-slim AS blood
ARG BUILDARCH
RUN dpkg --add-architecture amd64 && dpkg --add-architecture arm64 && apt-get update -qq && \
    apt-get install -yqq --no-install-recommends ca-certificates curl clang lld \
        musl-dev:amd64 musl-dev:arm64 libgcc-14-dev:amd64 libgcc-14-dev:arm64
RUN set -eu; \
    case $BUILDARCH in \
        amd64) host=x86_64 sum=22bc7b4896607dfc0d69dab91db54416b94367b81646e77d12054f682866ec9a ;; \
        arm64) host=arm64 sum=d91624e00ac7560d213b17b6e0e44bd147710971a15a4fbd6985bf6efb506d7e ;; \
    esac; \
    curl -fsSL -o /tmp/blood.tar.gz "https://github.com/anomalyco/blood/releases/download/v0.0.23/blood-0.0.23-linux-$host.tar.gz"; \
    echo "$sum  /tmp/blood.tar.gz" | sha256sum -c -; \
    mkdir /opt/blood; tar -xzf /tmp/blood.tar.gz -C /opt/blood; rm /tmp/blood.tar.gz
# Without generic, x86-64 binaries need AVX2, which small VPSes may lack.
ENV PATH=/opt/blood:$PATH BLOOD_CPU=generic
WORKDIR /src
COPY agent ./
RUN blood test

FROM blood AS agent-binary
ARG TARGETARCH
RUN case $TARGETARCH in amd64) arch=x86_64 ;; arm64) arch=aarch64 ;; esac && \
    blood build --target $arch-unknown-linux-musl -o /out/spur-agent

# What a server needs to run the agent; releases attach it as an archive.
FROM scratch AS agent
COPY --from=agent-binary /out/spur-agent /spur-agent/
COPY deploy/agent /spur-agent/

FROM alpine:3.22
ARG VERSION=dev
RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -H -u 10001 -s /sbin/nologin spur && \
    mkdir -p /app/storage && chown spur:spur /app/storage

WORKDIR /app
COPY --from=binaries /out/spur /out/spur-ingest /usr/local/bin/
COPY --from=assets /src/public ./public
COPY deploy/compose.yaml deploy/Caddyfile deploy/spur deploy/install.sh /deploy/
COPY --from=agent /spur-agent /deploy/agent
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
