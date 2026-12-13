# syntax=docker/dockerfile:1.7
#
# One of the hosted cloud's Next.js apps (website, docs, cloud-functions) as a
# container image, for the AWS test environment (docs/runbooks/aws-test.md).
# Vercel does not use this file. Build from the repository root:
#
#   docker build -f apps/cloud/next.Dockerfile --build-arg APP=website -t nextgen-website .
#
# NEXT_OUTPUT=standalone makes the app's next.config emit a self-contained
# server (.next/standalone), traced from the repository root.

ARG NODE_VERSION=24

FROM node:${NODE_VERSION}-bookworm-slim AS build
ENV CI=1 COREPACK_ENABLE_DOWNLOAD_PROMPT=0 NEXT_TELEMETRY_DISABLED=1
RUN corepack enable
WORKDIR /repo
COPY . .
ARG APP
RUN test -n "$APP" || { echo "--build-arg APP=website|docs|cloud-functions" >&2; exit 1; }
RUN --mount=type=cache,id=pnpm-store,target=/root/.local/share/pnpm/store \
  pnpm install --frozen-lockfile --filter=@zitadel/source --filter="@zitadel/${APP}..."
ARG COMMIT=""
RUN NEXT_OUTPUT=standalone VERCEL_GIT_COMMIT_SHA=${COMMIT} \
  node_modules/.bin/turbo run build --filter="@zitadel/${APP}" \
  && mkdir -p /out \
  && cp -r apps/${APP}/.next/standalone/. /out/ \
  && mkdir -p /out/apps/${APP}/.next \
  && cp -r apps/${APP}/.next/static /out/apps/${APP}/.next/static \
  && if [ -d apps/${APP}/public ]; then cp -r apps/${APP}/public /out/apps/${APP}/public; fi

FROM node:${NODE_VERSION}-bookworm-slim
ARG APP
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 PORT=3000 HOSTNAME=0.0.0.0 APP=${APP}
WORKDIR /app
COPY --from=build --chown=node:node /out /app
USER node
EXPOSE 3000
CMD ["sh", "-c", "exec node apps/${APP}/server.js"]
