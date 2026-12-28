# The hosted cloud's Go server as one image (vercel.json): the `server` service
# runs it as it is, the always-on `jobs` daemon with `/launcher daemon` as its
# command. Vercel builds each on its own from this file.
#
# It compiles what apps/cloud/build-launcher.sh compiles, with the same flags
# and stamps. Vercel builds the services at the same time, so the image cannot
# take the binary the `database` service builds to migrate and seed.
#
# The context is the repository, because the server's module requires modules
# under packages/ by path; the root .dockerignore lets in only those. Vercel
# passes the project's own variables as build arguments. Declare none that holds
# a secret: a declared argument stays in the image's history.
FROM mirror.gcr.io/library/golang:1.27-bookworm AS build
WORKDIR /src/apps/api
# The server's module and what it requires, not the whole workspace.
ENV CGO_ENABLED=0 GOWORK=off
COPY packages/config/defaults /src/packages/config/defaults
COPY packages/design-tokens /src/packages/design-tokens
COPY packages/go /src/packages/go
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/server/package.json /src/apps/server/package.json
COPY apps/api ./
# The commit, and the branch, which picks a preview's database. Only `vercel
# deploy --build-env` passes them: a Git deployment's build gets neither, so
# there the launcher reads both from the container's environment.
ARG VERCEL_GIT_COMMIT_SHA=unknown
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

# Runs as root, because Vercel sends requests to port 80 unless the project
# sets PORT, which every service would then get.
FROM gcr.io/distroless/static-debian12
ENV PORT=80
COPY --from=build /launcher /launcher
ENTRYPOINT ["/launcher"]
