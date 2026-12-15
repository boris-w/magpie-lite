FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
COPY third_party ./third_party
RUN go mod download

COPY . .

ARG VERSION=dev
# grpcnotrace: as LEAN in the Makefile.
RUN go run -tags gatewayonly ./build/assetpack internal/gui/assets internal/gui/assets.zip \
    && go run ./build/datapack \
    && go run ./build/chatpack internal/gateway/chatpage/chat-demo-v0.1.1.zip internal/gateway/chatpage/chat-demo.packed.zip \
    && CGO_ENABLED=0 go build -tags nogui,grpcnotrace,gatewayonly,packedassets -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" -o /out/magpie . \
    && mkdir -p /config/home /config/cache /config/data /config/state

# The gateway and original web UI need no MCP tool runtimes.
FROM debian:13-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd -g 65532 nonroot \
    && useradd -u 65532 -g nonroot -d /config/home -s /bin/bash nonroot

COPY --link --from=build /out/magpie /magpie
RUN ln -s /magpie /usr/local/bin/magpie
USER nonroot
COPY --link --from=build --chown=65532:65532 /config /config

# Keep settings, provider definitions and usage in the mounted volume.
ENV HOME=/config/home \
    XDG_CONFIG_HOME=/config \
    XDG_CACHE_HOME=/config/cache \
    XDG_DATA_HOME=/config/data \
    XDG_STATE_HOME=/config/state \
    MAGPIE_ADDR=0.0.0.0:3425

VOLUME /config

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/magpie", "healthcheck"]

EXPOSE 3425 3430

ENTRYPOINT ["/magpie"]
CMD ["serve"]
