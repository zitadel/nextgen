# Hosted cloud

`@zitadel/cloud` prepares the database and builds the static schemas for the
[Vercel project](../../vercel.json). See the [architecture](../../docs/design/cloud/architecture.md)
for routing and the [runbook](../../docs/runbooks/cloud.md) for deployment and recovery.

| From the repository root | Command |
| --- | --- |
| Run all services with local SQLite | `pnpm run cloud` |
| Check the public production domain | `CLOUD_URL=https://preview.zitadel.com pnpm check:cloud` |
| Test the launcher | `go -C apps/api test -tags noconsole ./cmd/cloud-launcher` |

Sign in at [localhost:3000/console/](http://localhost:3000/console/) with
`.zitadel/local/cloud/admin.json`. See [local differences](../../docs/runbooks/cloud.md#running-the-cloud-locally)
and [checks for protected URLs](../../docs/runbooks/cloud.md#checking-a-deployment-by-hand).
The CLI suite creates a project on every origin except the public production domain.

## What builds here

- **Database.** Vercel's Go preset skips `installCommand`, so the build installs
  dependencies and calls Turbo by path. [Turbo](turbo.json) runs
  `build → migrate → seed` uncached. A cached executable could run
  with production secrets, and the build date orders platform releases.
  [build-launcher.sh](build-launcher.sh) stamps the branch and commit into
  the [launcher](../api/cmd/cloud-launcher/) and uses `-tags noconsole` because
  the console builds separately into the Go embed directory. The service
  deploys a [function that answers 404](../api/cmd/cloud-database/main.go),
  because Vercel requires one and the build is all we need.

The Go server doesn't build here. Vercel builds its
[image](../api/cmd/cloud-launcher/Dockerfile) for the server and again for the
`jobs` daemon, and a test keeps the image's compiler flags equal to
`build-launcher.sh`.
- **Schemas.** The [renderer](../../scripts/render-builtin-schemas.mjs) writes
  to `dist/cloud-schemas`. Keep this package free of framework dependencies
  so Vercel detects a static service.
- **Go imports.** [go-import/public](go-import/public/) ships as-is.
  [Domain setup](../../docs/runbooks/cloud.md#go-import-path) depends on the module release.
