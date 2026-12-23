# The Go server as a Vercel container (vercel.json's `server` service). It
# compiles what ../build-launcher.sh compiles, with the same flags and stamps:
# Vercel builds the services at the same time, so the image can't take the
# binary the `server-go` service builds. That service's build migrates and
# seeds the database both serve from.
#
# The context is the repository, because the server's module requires modules
# under packages/ by path; the root .dockerignore lets in only those. Vercel
# passes the deployment's variables as build arguments. Declare none that holds
# a secret: a declared argument stays in the image's history.
FROM mirror.gcr.io/library/golang:1.27-bookworm AS build
WORKDIR /src/apps/api
ENV CGO_ENABLED=0 GOWORK=off
COPY packages/config/defaults /src/packages/config/defaults
COPY packages/design-tokens /src/packages/design-tokens
COPY packages/go /src/packages/go
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/server/package.json /src/apps/server/package.json
COPY apps/api ./
ARG VERCEL_GIT_COMMIT_SHA=unknown
# The branch picks a preview's database.
ARG VERCEL_GIT_COMMIT_REF
RUN version="$(sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' /src/apps/server/package.json)" \
  && [ -n "$version" ] \
  && go build -trimpath -buildvcs=false -tags noconsole \
    -ldflags "-s -w \
      -X github.com/zitadel/nextgen/internal/build.version=$version+cloud \
      -X github.com/zitadel/nextgen/internal/build.commit=$VERCEL_GIT_COMMIT_SHA \
      -X github.com/zitadel/nextgen/internal/build.date=$(date -u +%Y-%m-%dT%H:%M:%SZ) \
      -X main.buildRef=$VERCEL_GIT_COMMIT_REF" \
    -o /launcher ./cmd/cloud-launcher

FROM gcr.io/distroless/static-debian12
# Vercel sends requests to port 80 unless the project sets PORT.
ENV PORT=80 TRIAL_RUNTIME=container
COPY --from=build /launcher /launcher
ENTRYPOINT ["/launcher"]
