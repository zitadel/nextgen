# syntax=docker/dockerfile:1.7
#
# The hosted cloud's image on Cloud Run: the cloud launcher
# (apps/api/cmd/cloud-launcher) with the console embedded. Internal: it goes
# to the private registry europe-west3-docker.pkg.dev/zitadel-cloud-infra/cloud
# only. Self-hosters use the release image ghcr.io/zitadel/nextgen.
#
# .github/workflows/cloud-preview.yml builds the binary first and puts it in
# the build context as nextgen-launcher.
FROM debian:12-slim

RUN apt-get update \
  && apt-get install -y --no-install-recommends ca-certificates libicu72 libssl3 \
  && rm -rf /var/lib/apt/lists/* \
  && groupadd --system --gid 65532 nonroot \
  && useradd --system --uid 65532 --gid 65532 --home-dir /nonexistent --shell /usr/sbin/nologin nonroot

COPY nextgen-launcher /usr/local/bin/nextgen-launcher
COPY start.sh /usr/local/bin/start
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/start"]
