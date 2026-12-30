# The hosted cloud's image on Cloud Run: the cloud launcher
# (apps/api/cmd/cloud-launcher) with the console embedded. Internal: it goes
# to the private registry europe-west3-docker.pkg.dev/zitadel-cloud-infra/cloud
# only. Self-hosters use the release image ghcr.io/zitadel/nextgen.
#
# The image runs two containers of a preview: the server (start.sh) and, as
# the one that takes the requests, the router (nextgen-router), which routes
# by the repo-root vercel.json between the server and the Next.js sidecars
# (deploy/cloud/web).
#
# .github/workflows/cloud-preview.yml builds both binaries first and puts
# them, with vercel.json, in the build context.
# Google's mirror of the official Docker Hub image, pulled without signing in.
FROM mirror.gcr.io/library/debian:12-slim

RUN apt-get update \
  && apt-get install -y --no-install-recommends ca-certificates libicu72 libssl3 \
  && rm -rf /var/lib/apt/lists/* \
  && groupadd --system --gid 65532 nonroot \
  && useradd --system --uid 65532 --gid 65532 --home-dir /nonexistent --shell /usr/sbin/nologin nonroot

COPY nextgen-launcher nextgen-router /usr/local/bin/
COPY vercel.json /etc/nextgen/vercel.json
COPY start.sh /usr/local/bin/start
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/start"]
