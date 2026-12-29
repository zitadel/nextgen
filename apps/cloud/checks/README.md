# The cloud's login checks

The hosted cloud signs people in to the console through the platform
project, whose configuration the server deploys when the cloud launcher
seeds it: the platform user schema, the default login flow, the password and
sign-up policies, and the platform issuer's OAuth settings
([`bootstrap/platform`](../../api/internal/bootstrap/platform/deploy.go)).
[`.zitadel/`](.zitadel/) holds that configuration as a project's folder, so
[`zitadel check`](../../docs/content/docs/guides/check-login-changes.mdx)
can check a change to it by its outcomes: who can still sign up and sign in,
and whether the people who signed up before the change still get in.

- `.zitadel/checks.json` holds the cloud's promises: a new developer signs up
  with a password, and an operator who holds a password signs in. Edit it by
  hand.
- Every other file is generated. `TestCloudChecksReadWhatThePlatformProjectDeploys`
  (`apps/api/internal/bootstrap/platform`) fails when the platform project
  ships something else; rewrite the folder with
  `go test ./internal/bootstrap/platform -run TestCloudChecksReadWhatThePlatformProjectDeploys -update`
  in `apps/api`. The launcher's `TestTheCloudsChecksAdmitTheClientDocumentHostsTheLauncherNames`
  keeps `policies/client_admission.json` on the hosts the launcher names.
- The people the checks send are throwaway ones they sign up themselves, who can
  add a passkey when the sign-in asks for one. The root account cannot: only
  configuration sets its credentials. `TestRootAccountSignsInToThePlatformProject`
  (`apps/api/internal/api/integration_test`) signs in as a root account that holds
  a password and nothing else, and fails when a change locks it out.
- CI runs the checks as `@zitadel/cloud#test:checks` against the pull
  request's base: people sign up under the base's sign-in first, then the
  change applies, then the base again (`--revert`).
- A change that means to break a check names it in `accepted` in
  [`run.mjs`](run.mjs) and promises what the cloud does instead in
  `checks.json`.

Run them from the repository root; leave `TURBO_SCM_BASE` out to check the
folder on its own:

```sh
TURBO_SCM_BASE=$(git rev-parse origin/main) turbo run test:checks --filter=@zitadel/cloud
```

The baseline is a commit, not a branch: turbo caches the result under the
value as written, so under `origin/main` it would replay an old result once
the branch has moved. The checks refuse a branch there.
