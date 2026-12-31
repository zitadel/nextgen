# Agent Instructions — `deploy/cloud`

The hosted cloud's container images for Google Cloud: `image/` holds the
server, with the console embedded, and the router; `web/` holds the Next.js
apps. The cloud runs on Vercel ([runbook](../../docs/runbooks/cloud.md)). In
this repository only pull request previews run the images
(`.github/workflows/cloud-preview.yml`). The infrastructure, and the releases
to staging and production, are in a private repository. These rules also cover
`.github/workflows/cloud-preview*.yml` and `.github/actions/cloud-images/`.

## What the private repository uses

No check here sees that repository, so change it too when one of these
changes:

- `.github/actions/cloud-images/`: its inputs, the build contexts it leaves
  for the two Dockerfiles, and where the console, the website and the docs
  leave their hashed assets.
- `cloud-router urlmap`, which turns `vercel.json` into the load balancer's
  routes. A `vercel.json` change needs those routes generated again there.
- The contract marker in a migration, whose format
  `scripts/check-migrations.mjs` checks here.
- `node apps/cloud/admin-document.mjs`.

## Previews

- Turn them on with the repository variable `GOOGLE_CLOUD` set to `on`, after
  the private repository has applied the infrastructure they run on; before
  that every deploy fails. No merge waits for a preview.
- Treat the preview project as untrusted: every branch of this repository
  deploys to it, so it holds test keys only.
- While `GOOGLE_CLOUD` is off, nothing in CI builds the images: read a change
  to them twice.

## Workflows

- Keep `permissions: {}` at the top and grant `id-token: write` only to a
  job that signs in to Google.
- Pass `${{ }}` values into `run:` through `env:`, never inline.
- Pin third-party actions to a commit SHA.
- Put a build step that previews and releases share in
  `.github/actions/cloud-images/`.
- Keep IP addresses, customer names and secret values out: this repository is
  public.
