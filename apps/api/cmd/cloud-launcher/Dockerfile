# The hosted cloud's always-on daemon on Vercel (vercel.json, daemons.jobs):
# the cloud launcher in daemon mode, which runs the server's background jobs.
# Vercel builds it with the repository as the context, because the server's Go
# module requires modules under packages/ by path; the root .dockerignore lets
# those directories in and nothing else. Vercel passes the deployment's
# variables as build arguments. Declare none that holds a secret:
# a declared argument stays in the image's history.
FROM mirror.gcr.io/library/golang:1.27-bookworm AS build
WORKDIR /src/apps/api
# The server's module and what it requires, not the whole workspace.
ENV CGO_ENABLED=0 GOWORK=off
COPY packages/config/defaults /src/packages/config/defaults
COPY packages/design-tokens /src/packages/design-tokens
COPY packages/go /src/packages/go
COPY apps/api/go.mod apps/api/go.sum ./
# No preview starts a daemon, so a preview's image gets a stand-in instead of
# minutes of downloading and compiling.
ARG VERCEL_ENV
RUN [ "$VERCEL_ENV" = preview ] || go mod download
COPY apps/api ./
ARG VERCEL_GIT_COMMIT_SHA=unknown
RUN if [ "$VERCEL_ENV" = preview ]; then \
    printf 'package main\nfunc main() { panic("built for a preview, which runs no daemon") }\n' > /tmp/main.go \
    && go build -o /launcher /tmp/main.go; \
  else \
    go build -trimpath -buildvcs=false -tags noconsole \
      -ldflags "-s -w \
        -X github.com/zitadel/nextgen/internal/build.version=cloud \
        -X github.com/zitadel/nextgen/internal/build.commit=$VERCEL_GIT_COMMIT_SHA \
        -X github.com/zitadel/nextgen/internal/build.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
      -o /launcher ./cmd/cloud-launcher; \
  fi

FROM gcr.io/distroless/static-debian12:nonroot
# 90% of the 1 GiB vercel.json gives the instance.
ENV GOMEMLIMIT=920MiB
COPY --from=build /launcher /launcher
ENTRYPOINT ["/launcher", "daemon"]
