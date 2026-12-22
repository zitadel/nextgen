# One of the hosted cloud's Next.js apps (cloud-functions, docs, website) as
# a sidecar of a Cloud Run preview (.github/workflows/cloud-preview.yml):
# the app's standalone server (`next build` with NEXT_OUTPUT=standalone),
# which stage.sh lays out as the build context. Internal, like
# deploy/cloud/image: it goes to the private registry only.
#
# The app listens on $PORT, which the deploy sets per container, where the
# router (apps/api/cmd/cloud-router) sends it its share of vercel.json's
# routes. On all interfaces: Cloud Run's startup probe connects to the
# container's address, not to localhost. Only the router's port takes
# requests from outside the instance. HOSTNAME, where Next.js listens, is set
# in the command: ECS puts the host's name over the image's own value.
# Google's mirror of the official Docker Hub image, pulled without signing in.
FROM mirror.gcr.io/library/node:24-slim

ARG APP
ENV APP=${APP} \
  NODE_ENV=production \
  NEXT_TELEMETRY_DISABLED=1

WORKDIR /app
COPY --chown=65532:65532 . .
USER 65532:65532
CMD ["sh", "-c", "HOSTNAME=0.0.0.0 && export HOSTNAME && exec node \"apps/$APP/server.js\""]
