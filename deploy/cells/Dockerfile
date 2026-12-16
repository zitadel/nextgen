# syntax=docker/dockerfile:1.7
#
# The cells prototype's image (README.md, "Run the prototype locally"): the
# server with the console embedded at /console, and the router, built from
# this checkout. docker-compose.yaml runs it as the platform, as the cell
# us1 and as the router. The build context is the repository root;
# Dockerfile.dockerignore beside this file says what it holds.
#
# Not the release image (the repo-root Dockerfile), which packs binaries
# built outside Docker; this one needs nothing but Docker. NODE_IMAGE and
# GO_IMAGE name the build images, such as a mirror's.
ARG NODE_IMAGE=node:24-bookworm-slim
ARG GO_IMAGE=golang:1.27-bookworm

# The console, built for the path the platform serves it at.
FROM ${NODE_IMAGE} AS console
WORKDIR /src
ENV CI=1 COREPACK_ENABLE_DOWNLOAD_PROMPT=0 TURBO_TELEMETRY_DISABLED=1 DO_NOT_TRACK=1
RUN corepack enable
COPY . .
# Only the console, what it builds from and the root's tools (turbo).
RUN --mount=type=cache,id=nextgen-cells-pnpm,target=/pnpm-store \
  pnpm install --frozen-lockfile --store-dir /pnpm-store \
    --filter=@zitadel/source --filter=@zitadel/console...
RUN CONSOLE_BASE_PATH=/console/ pnpm exec turbo run build --filter=@zitadel/console --output-logs=errors-only

# The server, with that console embedded, and the router.
FROM ${GO_IMAGE} AS server
WORKDIR /src
ENV CGO_ENABLED=0 GOWORK=off
# The server module and the modules its go.mod replaces.
COPY apps/api/go.mod apps/api/go.sum apps/api/
COPY packages/go packages/go
COPY packages/config/defaults packages/config/defaults
COPY packages/design-tokens/go.mod packages/design-tokens/tokens.go packages/design-tokens/
COPY packages/design-tokens/src/generated/tokens.css packages/design-tokens/src/generated/
RUN --mount=type=cache,id=nextgen-cells-gomod,target=/go/pkg/mod \
  cd apps/api && go mod download
COPY apps/api apps/api
COPY --from=console /src/apps/api/internal/staticui/console/dist apps/api/internal/staticui/console/dist
RUN --mount=type=cache,id=nextgen-cells-gomod,target=/go/pkg/mod \
  --mount=type=cache,id=nextgen-cells-gobuild,target=/root/.cache/go-build \
  cd apps/api \
  && go build -trimpath -o /out/nextgen . \
  && go build -trimpath -o /out/nextgen-router ./cmd/cloud-router

FROM debian:12-slim
RUN groupadd --system --gid 65532 nonroot \
  && useradd --system --uid 65532 --gid 65532 --home-dir /nonexistent --shell /usr/sbin/nologin nonroot \
  && mkdir -p /var/lib/zitadel/nextgen-data \
  && chown -R 65532:65532 /var/lib/zitadel
COPY --from=server /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=server /out/nextgen /out/nextgen-router /usr/local/bin/
COPY deploy/cells/router.json /etc/nextgen/router.json
COPY deploy/cells/healthcheck.sh /usr/local/bin/healthcheck
ENV NEXTGEN_SERVER_DATA_DIR=/var/lib/zitadel/nextgen-data
USER 65532:65532
VOLUME ["/var/lib/zitadel/nextgen-data"]
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/nextgen"]
CMD ["--migrate"]
