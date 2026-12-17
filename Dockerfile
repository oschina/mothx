# syntax=docker/dockerfile:1.7

ARG GO_VERSION=1.27.5
ARG NODE_VERSION=24
ARG VERSION=unknown

FROM node:${NODE_VERSION}-bookworm-slim AS ui-builder
WORKDIR /src/ui
COPY ui/package*.json ./
RUN npm ci
COPY ui/ ./
RUN npm run build

FROM golang:${GO_VERSION}-bookworm AS go-builder
WORKDIR /src
ARG VERSION
ARG TARGETARCH
ENV CGO_ENABLED=0
# Keep CI aligned with go.mod's toolchain requirement: allow Go to fetch the
# exact patch release instead of failing when the base image is older.
ENV GOTOOLCHAIN=auto
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=ui-builder /src/ui/dist ./ui/dist
RUN GOOS=linux GOARCH="${TARGETARCH}" \
	go build -buildvcs=false -trimpath \
	-ldflags "-s -w -X main.version=${VERSION} -X github.com/oschina/mothx/internal/version.Version=${VERSION} -X github.com/oschina/mothx/internal/ua.Version=${VERSION}" \
	-o /out/mothx ./cmd/mothx

FROM ubuntu:24.04 AS runtime-ubuntu
ARG VERSION=unknown
LABEL org.opencontainers.image.source="https://github.com/oschina/mothx" \
	org.opencontainers.image.title="MothX" \
	org.opencontainers.image.description="MothX terminal AI coding assistant" \
	org.opencontainers.image.licenses="MIT" \
	org.opencontainers.image.version="${VERSION}" \
	org.opencontainers.image.base.name="ubuntu:24.04"
RUN apt-get update \
	&& apt-get install -y --no-install-recommends bash ca-certificates curl git openssh-client \
	&& rm -rf /var/lib/apt/lists/* \
	&& if id ubuntu >/dev/null 2>&1; then \
		groupmod --new-name mothx ubuntu \
		&& usermod --login mothx --home /home/mothx --move-home --shell /bin/bash ubuntu; \
	else \
		groupadd --gid 1000 mothx \
		&& useradd --uid 1000 --gid 1000 --create-home --shell /bin/bash mothx; \
	fi \
	&& mkdir -p /workspace \
	&& chown mothx:mothx /workspace
WORKDIR /workspace
COPY --from=go-builder /out/mothx /usr/local/bin/mothx
USER mothx
ENTRYPOINT ["mothx"]

FROM debian:bookworm-slim AS runtime-debian
ARG VERSION=unknown
LABEL org.opencontainers.image.source="https://github.com/oschina/mothx" \
	org.opencontainers.image.title="MothX" \
	org.opencontainers.image.description="MothX terminal AI coding assistant" \
	org.opencontainers.image.licenses="MIT" \
	org.opencontainers.image.version="${VERSION}" \
	org.opencontainers.image.base.name="debian:bookworm-slim"
RUN apt-get update \
	&& apt-get install -y --no-install-recommends bash ca-certificates curl git openssh-client \
	&& rm -rf /var/lib/apt/lists/* \
	&& groupadd --gid 1000 mothx \
	&& useradd --uid 1000 --gid 1000 --create-home --shell /bin/bash mothx \
	&& mkdir -p /workspace \
	&& chown mothx:mothx /workspace
WORKDIR /workspace
COPY --from=go-builder /out/mothx /usr/local/bin/mothx
USER mothx
ENTRYPOINT ["mothx"]

FROM fedora:42 AS runtime-fedora
ARG VERSION=unknown
LABEL org.opencontainers.image.source="https://github.com/oschina/mothx" \
	org.opencontainers.image.title="MothX" \
	org.opencontainers.image.description="MothX terminal AI coding assistant" \
	org.opencontainers.image.licenses="MIT" \
	org.opencontainers.image.version="${VERSION}" \
	org.opencontainers.image.base.name="fedora:42"
RUN dnf -y install bash ca-certificates curl git openssh-clients \
	&& dnf clean all \
	&& rm -rf /var/cache/dnf \
	&& groupadd --gid 1000 mothx \
	&& useradd --uid 1000 --gid 1000 --create-home --shell /bin/bash mothx \
	&& mkdir -p /workspace \
	&& chown mothx:mothx /workspace
WORKDIR /workspace
COPY --from=go-builder /out/mothx /usr/local/bin/mothx
USER mothx
ENTRYPOINT ["mothx"]

FROM alpine:3.22 AS runtime-alpine
ARG VERSION=unknown
LABEL org.opencontainers.image.source="https://github.com/oschina/mothx" \
	org.opencontainers.image.title="MothX" \
	org.opencontainers.image.description="MothX terminal AI coding assistant" \
	org.opencontainers.image.licenses="MIT" \
	org.opencontainers.image.version="${VERSION}" \
	org.opencontainers.image.base.name="alpine:3.22"
RUN apk add --no-cache bash ca-certificates curl git openssh-client \
	&& addgroup -g 1000 mothx \
	&& adduser -u 1000 -G mothx -D -h /home/mothx -s /bin/bash mothx \
	&& mkdir -p /workspace \
	&& chown mothx:mothx /workspace
WORKDIR /workspace
COPY --from=go-builder /out/mothx /usr/local/bin/mothx
USER mothx
ENTRYPOINT ["mothx"]
