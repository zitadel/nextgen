# syntax=docker/dockerfile:1.7
#
# The hosted cloud's server as a container image: the launcher
# (apps/api/cmd/cloud-launcher) with the console and the cloud's add-on built
# in, for the AWS test environment (docs/runbooks/aws-test.md). Vercel does not
# use this file; its `server` service builds with build-launcher.sh.
#
# Build from the repository root:
#   docker build -f apps/cloud/Dockerfile -t nextgen-cloud .
#
# The image serves with CLOUD_RUNTIME=container. The deploy's pre-deploy task
# runs `migrate`, then `seed`, from the same image (launcher subcommands).

ARG NODE_VERSION=24
ARG GO_VERSION=1.27.4

# The console, built for /console/ with the cloud add-on, into the tree the
# server embeds (apps/api/internal/staticui/console/dist).
FROM node:${NODE_VERSION}-bookworm-slim AS console
ENV CI=1 COREPACK_ENABLE_DOWNLOAD_PROMPT=0
RUN corepack enable
WORKDIR /repo
COPY . .
RUN --mount=type=cache,id=pnpm-store,target=/root/.local/share/pnpm/store \
  pnpm install --frozen-lockfile --filter=@zitadel/source --filter='@zitadel/cloud-console...' --filter='@zitadel/console...'
ARG COMMIT=unknown
RUN CONSOLE_BASE_PATH=/console/ CONSOLE_ADDON=../cloud-console VERCEL_GIT_COMMIT_SHA=${COMMIT} \
  node_modules/.bin/turbo run build --filter=@zitadel/console \
  && node -p 'require("./apps/server/package.json").version' > /repo/server-version

# The launcher, with the console embedded (no `noconsole` tag).
FROM golang:${GO_VERSION}-bookworm AS launcher
WORKDIR /repo
COPY . .
COPY --from=console /repo/apps/api/internal/staticui/console/dist apps/api/internal/staticui/console/dist
COPY --from=console /repo/server-version /repo/server-version
ARG COMMIT=unknown
ARG TARGETOS=linux
ARG TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
  --mount=type=cache,target=/go/pkg/mod \
  cd apps/api && CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -buildvcs=false \
  -ldflags "-s -w \
    -X github.com/zitadel/nextgen/internal/build.version=$(cat /repo/server-version)+cloud \
    -X github.com/zitadel/nextgen/internal/build.commit=${COMMIT} \
    -X github.com/zitadel/nextgen/internal/build.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -o /out/nextgen-launcher ./cmd/cloud-launcher

FROM debian:12-slim
RUN apt-get update \
  && apt-get install -y --no-install-recommends ca-certificates libicu72 libssl3 \
  && rm -rf /var/lib/apt/lists/* \
  && groupadd --system --gid 65532 nonroot \
  && useradd --system --uid 65532 --gid 65532 --home-dir /nonexistent --shell /usr/sbin/nologin nonroot \
  && mkdir -p /var/lib/zitadel/nextgen-data \
  && chown -R 65532:65532 /var/lib/zitadel
COPY --from=launcher /out/nextgen-launcher /usr/local/bin/nextgen-launcher
ENV CLOUD_RUNTIME=container \
  NEXTGEN_SERVER_DATA_DIR=/var/lib/zitadel/nextgen-data \
  PORT=8080
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/nextgen-launcher"]
