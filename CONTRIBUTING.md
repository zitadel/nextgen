# Contributing

This repository contains a pre-release Zitadel preview. It is public for
visibility, feedback, and security reporting, but we are not yet accepting
external code contributions here unless a maintainer explicitly asks for one.
The workflows below are primarily for the Zitadel team and invited
contributors while the preview stabilizes.

If you want to add Zitadel to your own app rather than contribute here, see the
[quick-start guide in README.md](README.md).

## Prerequisites

- Go version from [`apps/api/go.mod`](apps/api/go.mod)
- Node.js from [`.nvmrc`](.nvmrc)
- pnpm 12 from [`package.json`](package.json) (`corepack enable`)
- `turbo` on `PATH` (`npm install --global turbo`, which hands over to the
  workspace's pinned [Turborepo](https://turborepo.com); or call
  `node_modules/.bin/turbo`)

### Using the devcontainer

The devcontainer at [.devcontainer/](.devcontainer/) pins Go 1.27 and, on
create, puts `pnpm` (`corepack enable`) and `turbo` on `PATH`. With no
database configured, the server uses SQLite under the server data directory
(same zero-config default as outside the container). After changing
devcontainer configuration, use **Dev Containers: Rebuild Container** so
features and volume mounts apply.

The devcontainer reuses the host Docker daemon (Docker-outside-of-Docker), so
container-backed workflows such as the
[database integration tests](#go-database-integration-tests) work inside it —
verify with `docker info`. If `docker info` fails and the host uses
**rootless Docker**, override the socket mount in
[`.devcontainer/devcontainer.json`](.devcontainer/devcontainer.json) per the
[docker-outside-of-docker feature docs](https://github.com/devcontainers/features/tree/main/src/docker-outside-of-docker#rootless-docker-support),
for example bind `/run/user/<uid>/docker.sock` to `/var/run/docker-host.sock`
(use `id -u` on the host for `<uid>`).

## I want to contribute to the backend

For changes to the Go server, APIs, or database layer.

| I want to...                                          | Run                                        |
| ----------------------------------------------------- | ------------------------------------------ |
| Put pnpm and turbo on PATH, once per machine          | `corepack enable && npm install --global turbo` |
| Install dependencies                                  | `pnpm install --frozen-lockfile`          |
| Verify my toolchain                                   | `pnpm run doctor`                          |
| Start the server (builds the console, then Go)        | `pnpm run server`                          |
| Debug and attach VSCode                               | `pnpm run server-debug`                    |
| Regenerate Go/OpenAPI artifacts                       | `turbo run generate --filter=@zitadel/server` |
| Verify committed generated output                     | `turbo run check-generate`                 |
| Run lint, type checks, and tests                      | `turbo run lint typecheck build test`      |
| Delete build output (alone; one package: `--filter`)  | `turbo run clean`                          |
| Preview planned Changesets bumps                      | `pnpm exec changeset status --since origin/main` |

Run `pnpm install --frozen-lockfile` first: turbo does not install
dependencies.

### Starting the server from source

The Go binary embeds a production build of the console: `apps/console` →
`apps/api/internal/staticui/console/dist/`.

`pnpm run server` builds it through turbo before starting Go; when no console
code changed, that build is a cache hit. The wrapper (`scripts/run-server.mjs`)
compiles the Go module in `apps/api` and starts the binary from the repository
root, so the server's config search and a relative `-c` path resolve against
the checkout. Arguments after `--` go to the server:

```sh
pnpm run server -- server --migrate -c docs/operations/nextgen.example.yaml
```

The dev server keeps its data (the SQLite database and the master key) under
`dist/server/dev/<branch>/nextgen-data`, one directory per Git branch: it
survives rebuilds on the same branch, and a branch with other migrations never
migrates another branch's database. `server-debug` keeps its own data
beside its binary in `dist/server/`.

With no database configured, the server uses SQLite at
`<server.data_dir>/zitadel.db`. Override with `-c docs/operations/nextgen.example.yaml`,
`NEXTGEN_DATABASE_SQLITE`, or `NEXTGEN_DATABASE_POSTGRES` when you want a
path or DSN you manage. Schema migrations run when you pass `--migrate`;
`pnpm run server` adds that flag. To apply schema and exit without
serving, run `pnpm run server -- migrate`. The server seeds its database
when it starts; `pnpm run server -- seed` seeds and exits, for a server
started with `--seed=false`.

Open http://localhost:8080/ui/console/

### Debugging with VSCode

Use `server-debug` to build the binary with debug symbols and disabled inlining,
then attach VSCode's Go debugger by PID:

```sh
pnpm run server-debug -- server --migrate --user-file examples/bootstrap-users/demo-admin.json
```

The task prints the `go build` invocation and the PID of the running process. The
three `-X` values are stamped from the current HEAD, and `<pkg>` below stands for
`github.com/zitadel/nextgen/internal/build`:

```
[server-debug] build: go build -gcflags 'all=-N -l' -ldflags '-X <pkg>.version=debug+<short-sha> -X <pkg>.commit=<sha> -X <pkg>.date=<commit-date>' -o dist/server/nextgen-debug .
[server-debug] run:   ./dist/server/nextgen-debug server --migrate --user-file examples/bootstrap-users/demo-admin.json

[server-debug] PID 98765 — VSCode: Run ▸ Start Debugging ▸ "Attach to Process"
```

In VSCode, open the **Run and Debug** panel (`⇧⌘D`), select **"Attach to Process"**, and type
`nextgen-debug` in the picker to filter.

Add the following configuration to your `.vscode/launch.json` to enable it:

```json
{
    "name": "Attach to Process",
    "type": "go",
    "request": "attach",
    "mode": "local",
    "processId": "${command:pickProcess}"
}
```

The debug binary stamps `version=debug` so it is distinguishable from a production
build (semver) and a plain `go run` build (`dev`).

### Testing the CLI from source

Contributors testing the published CLI flow against local workspace packages use
`pnpm run cli -- start` and `pnpm run cli -- setup --server local`
instead of `npx`; from an app directory outside the checkout,
`node <checkout>/scripts/run-cli.mjs …` does the same. This requires the source
repository to be checked out, and corepack: without a `pnpm` on `PATH`, the
wrapper puts [`scripts/shims/pnpm`](scripts/shims/pnpm) there for every build
and for the generated app's install.

For `setup`, the wrapper builds (cached) and packs only the packages a generated
app installs (`APP_RELEASE_PACKAGES` in
[`scripts/release-manifest.mjs`](scripts/release-manifest.mjs)), publishes them
to a local Verdaccio registry under `tmp/cli-local-registry`, and points the
generated app install at that registry. Test the release tarballs with
`turbo run pack --filter=@zitadel/release` or the [journey](e2e/journey/AGENTS.md) instead.
Set `ZITADEL_CLI_USE_PUBLIC_PACKAGES=1` to install public npm packages in the
generated app instead of local ones. The scaffolded app's lockfile points at the
wrapper's local registry, so reinstalling it after the wrapper exits fails until
that version is published on npm.

The wrapper sets `ZITADEL_TELEMETRY_ENV=development` unless you set it, so local
builds, which report their unreleased version, stay out of the production
telemetry project and send no copy to Vercel Web Analytics.

Pass `--runtime docker`, `--image <tag>`, or set `ZITADEL_LOCAL_IMAGE=<tag>` when
intentionally testing the Docker backend.

The published `zitadel` commands must not need Docker, Go, Turborepo or this
checkout; only the root wrappers (`pnpm run cli`, `pnpm run server`) may.

To capture the CLI's JSON through the root wrapper, run
`corepack pnpm --silent run cli -- … --json`: plain `pnpm run` prints its own
script prelude to stdout first. Running `apps/cli/bin/run.js` directly uses the
last-built `dist/`, so after a fresh checkout or a source change run
`pnpm install` and `turbo run build --filter=@zitadel/cli` first.

---

## I want to contribute to the console

For changes to the admin console (`apps/console`), the SPA bundled directly into
the server binary.

| I want to...                                 | Run                                        |
| -------------------------------------------- | ------------------------------------------ |
| Put pnpm and turbo on PATH, once per machine | `corepack enable && npm install --global turbo` |
| Install dependencies                         | `pnpm install --frozen-lockfile`          |
| Verify my toolchain                          | `pnpm run doctor`                          |
| Open the component workbench (Storybook)     | `turbo run dev --filter=@zitadel/storybook` → http://localhost:6006 |
| Start the console on a seeded real instance  | `turbo run dev:real --filter=@zitadel/console` |
| Test the built console with the Go server    | `pnpm run server`                          |
| Run lint, type checks, and tests             | `turbo run lint typecheck build test`      |

Run `pnpm install --frozen-lockfile` first.

The console's `dev:real` boots an ephemeral real instance, seeds it, and starts the
console dev server against it; the console's other loops are in its
[README](apps/console/README.md#local-development).

The dev server serves at `/`; the embedded production build is served at
`/ui/console/`.

---

## Verifying your changes before pushing

Run the doctor once to verify your toolchain, then run the standard check suite
before opening a PR:

```sh
pnpm run doctor
turbo run lint typecheck build test
```

Docker is needed for container builds, Docker-fallback journeys, and
container-backed integration tests; it is not required for the default
npm-binary local runtime. Playwright browsers remain advisory for opt-in e2e and
journey workflows.

If you are new to Turborepo, list the packages and see what a run would do:

```sh
turbo ls
turbo ls @zitadel/cli
turbo run test --filter=@zitadel/cli --dry
```

Run one package's task with `turbo run test --filter=@zitadel/cli`; turbo
names it `@zitadel/cli#test` in its output. The graph's rules are in
[turborepo.md](docs/design/build/turborepo.md).

Use `corepack pnpm exec changeset status --since origin/main` when you want to
preview the package bumps Changesets will plan from your PR. Pull requests also
get an informational Changesets comment; maintainers use that and the
[changeset decision table](.changeset/README.md#decision-table) to review release
intent. CI runs `node scripts/check-changesets-status.mjs --pending`
(`@zitadel/release#check-changesets`, under `test`), which refuses a `major`
bump before 1.0.0
([preview versions](.changeset/README.md#preview-versions)).

CI's task runs are accelerated by turbo's remote cache, Vercel's: every run
reads and writes it over OIDC (the `TURBO_TEAM` repository variable), and a
fork's pull request, which gets no token, runs with the local cache only.
Logged in with the Vercel CLI (`vercel login`), local runs read and write the
same cache (`remoteCache` in [`turbo.json`](turbo.json)), in every checkout
and without `turbo link`; `TURBO_CACHE=local:rw,remote:r` only reads. Skip
`turbo login`: turbo prefers its token to the Vercel CLI's, and it expires
("Authentication failed"). Then `turbo logout` (it signs the Vercel CLI out
too) and `vercel login`.
Without a login they use turbo's local cache
([turborepo.md](docs/design/build/turborepo.md#commands)).

`pnpm run ci` runs what `full-pr` runs, on what your branch changed since
`main`; rerun one task with `turbo run <task> --filter=<package>`. The
Postgres lane needs Docker, and the Spanner suite
(`turbo run test:spanner --filter=@zitadel/server`) runs only weekly in CI.

### What CI runs

Branch protection requires the GitHub Actions context `full-pr`, shown in the
pull request UI as `ci / full-pr` and defined in
[`.github/workflows/ci.yml`](.github/workflows/ci.yml). It runs on GitHub's
32-core arm64 larger runner (the `32-arm-linux` runner group), installs
dependencies and runs the root `ci` script (`pnpm run ci`, in
[`package.json`](package.json)):

- `turbo boundaries` — each package imports only its own files and the
  packages it declares.
- then one `turbo run`, as many tasks at once as the runner has cores, each
  starting once its own dependencies are done:
  - `lint typecheck build test` — builds, every package's static checks (the
    root's `check-adrs`, `check-go-work` and `check-typecheck`, and the
    generated-file drift checks, among them), the tests that need no
    service, the server's SQLite lane included, and the release's npm and
    changesets checks.
  - the e2e lanes, the kit's real-instance suite
    (`@zitadel/testing#test:integration`), the 13 CI journeys
    (`@zitadel/e2e#journey:<id>`), the Postgres lane
    (`@zitadel/server#test:postgres`), the proof-of-work race run
    (`@zitadel/server#test:pow`) and the upgrade from the last release
    (`//#smoke-upgrade`). Each journey packs the npm tarballs
    it installs from the builds it depends on, so an SDK change runs only
    the journeys that install that SDK; `@zitadel/release#pack` packs and
    checks the full release set. The console and demo lanes, the kit's
    suite and the journeys are cached, so a push that leaves their inputs
    alone restores them; the Postgres lane runs whenever it is affected.
    The deployment lanes run [per deployment](#cloud-deployment-checks).

The run selects with `--affected`, measured from the pull request's
base or, in the merge queue, from the commit the group is built on: turbo runs
the tasks whose inputs the diff touches and every task that depends on them,
so a docs-only PR runs almost nothing and a frontend-only PR skips the Go
suites. A change to the `ci` script or to ci.yml reruns everything (both are
global inputs), and so do a dispatch and the nightly run on `main`; the
nightly also skips the cache, so a scaffolder release that breaks a journey
shows there first. How inputs
and edges decide it:
[turborepo.md](docs/design/build/turborepo.md#commands). The CI journeys skip
the frameworks in `ciExcludedFrameworkIds`
([`frameworks.mjs`](e2e/journey/scripts/frameworks.mjs)).

Each run's summary page shows the turbo run's totals, critical path and
slowest tasks ([`turbo-run-summary.mjs`](scripts/turbo-run-summary.mjs));
the raw `--summarize` JSON is the run's `turbo-run-summary` artifact.

A run that is not a fork's then uploads each tested package's coverage to
Codecov, which never fails the check ([`codecov.yml`](codecov.yml) says how
the flags combine). Only the `test` scripts collect coverage (`vitest run
--coverage`, the server's `-coverprofile`): the dev lanes that share a
package's directory with `test` do not. A local `turbo run test` collects it
too, so each package prints a coverage summary and writes its report under
`test-output/`. The sunburst shows the coverage of
`main` by directory; the innermost ring is the repository, and each ring out
is one level deeper:

[![Codecov sunburst of the coverage of main by directory](https://codecov.io/gh/zitadel/nextgen/graphs/sunburst.svg?token=PzTbkDryfs)](https://codecov.io/gh/zitadel/nextgen)

The Spanner suite (`turbo run test:spanner --filter=@zitadel/server`) is not
part of `full-pr`. It runs in the separate `spanner` workflow against Spanner
Omni, weekly on `main` and on demand, and is not a required check. To run it
against a branch, use `gh workflow run spanner.yml --ref <branch>`, or run
the task locally, where it still starts the Spanner emulator.

The released artifacts (the server on macOS and Linux, the container, an
upgrade from an older release) run in the separate `artifacts` workflow,
which is not a required check; its header says when and what
([`artifacts.yml`](.github/workflows/artifacts.yml)). To run it on a branch,
use `gh workflow run artifacts.yml --ref <branch>`; to test a published
release, `gh workflow run artifacts.yml -f version=<version>`.

The PR title check is not part of `full-pr` either. It runs in the separate
`pr-title` workflow, which a title edit starts on its own; see
[Title format](#title-format).

A Changesets version PR runs like any other. Its version bumps reach every
task, so it packs the release with all five server platforms, the journeys
verify and install those tarballs, and `@zitadel/release#check-npm` (the
publish preflight's npm check: npm must already know every public package
the version publishes) runs because public manifests changed.

CI consumes the workflow's packed npm tarballs, not public Zitadel packages.
Changesets PR comments are informational release-intent feedback, not a
blocking gate. The npm tarballs the journeys install from stay on the
runner; a failed run uploads the journey's diagnostics and every e2e lane's
results, which expire after 7 days. The Docker-fallback journey does not run in
CI; it stays an opt-in local check (see below).

## Running integration and end-to-end tests

### Go database integration tests

SQLite integration tests use a local file database and need no Docker:

```sh
turbo run test:sqlite --filter=@zitadel/server
# or, with every untagged test too: go -C apps/api test -v -tags sqlite_integration -timeout=5m ./...
```

Postgres and Spanner integration tests use
[testcontainers](https://golang.testcontainers.org/) to start their databases
(a Postgres container and the Cloud Spanner **emulator** image), so a running
Docker daemon is required — see
[Using the devcontainer](#using-the-devcontainer) for the
Docker-outside-of-Docker setup. Local zero-config runs use SQLite and need no
Docker.

```sh
# Postgres (testcontainer, or ZITADEL_TEST_POSTGRES_URL)
turbo run test:postgres --filter=@zitadel/server
# or, with every untagged test too: go -C apps/api test -v -tags postgres_integration -timeout=10m ./...

# Spanner (prefer the turbo task — see emulator-testcontainer note below)
turbo run test:spanner --filter=@zitadel/server
```

To run the Postgres or Spanner suites against a database you manage instead of
testcontainers, set `ZITADEL_TEST_POSTGRES_URL` (Postgres DSN) or
`ZITADEL_TEST_SPANNER_URL` (Spanner DSN); those suites honor the env vars and
connect instead of starting a container, so `go -C apps/api test -tags … ./...` needs no
Docker. Point them at a throwaway database — the suites run migrations that
create the `zitadel_nextgen` schema.

Spanner aborts read-write transactions under contention in production, and a
test suite produces too little contention to catch a missing retry on its own.
So under the `spanner_integration` tag the Spanner dialect aborts a seeded share
of read-write transactions on purpose, whatever engine the suite runs against:
about one attempt in five, and never one transaction twice, however many
statements it runs. The suite also runs at full parallelism, and
`TestTransactionContention` asserts that concurrent writers to one row all
commit. Each test package logs its seed (`spanner abort injection on … seed=…`).
Set `ZITADEL_TEST_SPANNER_ABORT_SEED` to replay a failure, most reliably with
`-run` on the one test, or `ZITADEL_TEST_SPANNER_ABORTS=false` to turn the
injection off.

If you see a raw `ABORTED` (an injected one reads
`spannerabort: injected ABORTED …`), do not serialize the tests and do not turn
the injection off: both hide the bug. Something on that code path stripped the
gRPC status off the error, so Spanner's `ReadWriteTransaction` stopped
recognising it as retryable, or a callback could not run twice. See the
error-wrapping rules in [apps/api/internal/storage/AGENTS.md](apps/api/internal/storage/AGENTS.md)
and #788.

A stalled transaction is a different failure and has a different fix. Read-write
transactions run under a 30-second retry budget, in tests as in production. Tell
the two apart by timing:

- **Fails immediately** with a raw `ABORTED`: the status was stripped, see
  above. Fix the wrapping.
- **Stalls, then fails** with `unavailable` / HTTP 503 and a
  `spanner transaction hit its deadline while retrying` warning naming the
  elapsed time: it was starved. Do not raise the budget; shorten the
  transaction, or reduce how many statements it holds open.

Before that budget existed the second case surfaced as an opaque 500 with no log
line, and had to be diagnosed from a test's wall-clock duration (#794).

Locally, `turbo run test:spanner --filter=@zitadel/server` still starts the emulator. It serves one
read-write transaction at a time process-wide and hands priority to the newest,
so a local run can starve a transaction past the budget where CI passes. To run
against Spanner Omni as CI does, start it with host networking (on macOS,
Docker Desktop has that as an opt-in setting) and point the suite at it:

```sh
docker run -d --name omni --network host \
  us-docker.pkg.dev/spanner-omni/images/spanner-omni:2026.r4-lts start-single-server
ZITADEL_TEST_SPANNER_INSTANCE=projects/default/instances/default \
  SPANNER_EMULATOR_HOST=localhost:15000 turbo run test:spanner --filter=@zitadel/server
```

The emulator container is pinned to `linux/amd64`. The arm64 build returns
commit timestamps at a different resolution, which fails seven `created_at`
assertions on Apple Silicon while passing in CI. Pinning costs a few seconds
under Rosetta and is a no-op on amd64, so the suite behaves the same
everywhere. Do not unpin it to make local runs faster.

To run against a Spanner you manage instead of the emulator testcontainer, set
`ZITADEL_TEST_SPANNER_URL` to its DSN.

`ZITADEL_TEST_SPANNER_INSTANCE` (an instance path,
`projects/<project>/instances/<instance>`) provisions a uniquely named database
per test package and drops it afterwards. CI sets it to the Spanner Omni
instance the `spanner` workflow starts; against a real Cloud Spanner instance it
authenticates through Application Default Credentials.

### Demo end-to-end suites

These tests start real servers and require a browser install, so they are opt-in
locally. The demo suites exercise the checked-in framework demos:

```sh
corepack pnpm --filter @zitadel/e2e exec playwright install
turbo run demo-next-mock demo-nuxt-mock --filter=@zitadel/e2e
```

### Docs site suite

The docs site's contract suite runs against a URL: the local build by default
(Playwright serves it on port 3003), or a deployment of the hosted cloud, below:

```sh
corepack pnpm --filter @zitadel/docs exec playwright install chromium
turbo run e2e --filter=@zitadel/docs
```

### Cloud deployment checks

`pnpm check:cloud` runs every deployment suite (the `check:cloud` script in the
root `package.json` names them) against the deployment of the hosted cloud
that `CLOUD_URL` names:
the checks CI runs for every deployment, and it reports every suite even when
one fails. The production domain needs nothing else; any other deployment URL
needs `VERCEL_AUTOMATION_BYPASS_SECRET`
(see [the cloud runbook](docs/runbooks/cloud.md#checking-a-deployment-by-hand)):

```sh
corepack pnpm --filter @zitadel/e2e exec playwright install chromium
CLOUD_URL=https://preview.zitadel.com pnpm check:cloud
```

### Fresh-app journey

The journey test creates one fresh app directory per selected framework outside
the repo, runs the full CLI setup flow against local workspace packages, starts
each generated app, and runs Playwright to verify the result. By default it runs
the full framework matrix; use
`turbo run journey --filter=@zitadel/e2e -- --framework next` for a single
Next.js run:

```sh
turbo run journey --filter=@zitadel/e2e
```

To exercise the Docker fallback path, provide a local backend image tag:

```sh
turbo run journey --filter=@zitadel/e2e -- --runtime docker --image nextgen:local
```

One of CI's journeys runs alone as its task, on the release's npm tarballs:
`turbo run journey:vue --filter=@zitadel/e2e`.

Use `--keep` to preserve the temporary work directory after success. On failure
the runner keeps diagnostics automatically and prints the path.

## Building a release artifact

To build the versioned release binary (the same artifact published to GitHub
Releases):

```sh
pnpm run release:snapshot
```

The release task builds the embedded console automatically.

To cut or recover a release, follow the
[release runbook](docs/runbooks/manual-release.md). Turborepo tasks build the
artifacts and the draft GitHub Release; Changesets owns versions, npm
publishing, and release notes — see
[ADR 002](docs/adrs/002-multi-package-release-strategy.md),
[ADR 089](docs/adrs/089-turborepo-task-runner.md) and
[`.changeset/README.md`](.changeset/README.md).

### Building a Docker image from source

By default, `pnpm run cli -- start` uses the npm binary runtime and
does not build a Docker image. To build and start a local Docker image instead,
pass `--runtime docker`:

```sh
pnpm run cli -- start --runtime docker
```

Use an existing image explicitly when you do not want to rebuild:

```sh
pnpm run cli -- start --runtime docker --image custom:tag
ZITADEL_LOCAL_IMAGE=custom:tag pnpm run cli -- start --runtime docker
```

## Project documentation and conventions

Before making a significant change, read the workspace conventions and any
relevant architecture decision records:

- [`AGENTS.md`](AGENTS.md) — workspace conventions
- [`docs/adrs/`](docs/adrs/) — architecture decisions

### Personal agent setup

`AGENTS.md` is checked in and shared. Keep per-developer rules — which GitHub
account to use, whether an agent may push, editor preferences — in your
agent's user-level file, such as `~/.claude/CLAUDE.md`. Do not add a
`CLAUDE.md`, `.claude/CLAUDE.md` or `CLAUDE.local.md` to the checkout or a
folder above it: while one exists, Claude Code reads it instead of every
`AGENTS.md`, unless your Claude Code **Project instructions** setting is
`claude-md-and-agents-md`.

Some contributors keep local skills in `.claude/skills/` (gitignored), such as
a `console-design-system-ui` classify-before-build guardrail or a
`zitadel-pr-template` helper. They layer on these docs; nothing in the repo
depends on them, so do not assume they are present.

## Node.js and dependency versions

`.nvmrc` names only the Node.js major, and every runtime in the repo uses that
major. Minor and patch versions do not matter, so never pin one. When the major
changes, bump it everywhere at once:

- `.nvmrc` and `devbox.json` (`nodejs@<major>`)
- `.devcontainer/devcontainer.json` (the `node` feature's `version`)
- `apps/cli-skill-e2e/scripts/run.mjs` (the `node:<major>` image)
- every `engines.node` of `<major>.x` (the Vercel-deployed apps)
- `@types/node` in the pnpm catalog, so code cannot type-check against APIs the
  runtime lacks

CI workflows read `.nvmrc` through `node-version-file`; never hard-code a
`node-version`.

The same rules hold for dependencies:

- Use caret ranges (`^1.2.3`). An exact pin needs a comment saying why (see
  `@redocly/openapi-core` in `pnpm-workspace.yaml`).
- A dependency used by more than one package lives in the pnpm catalog and is
  referenced as `catalog:`, so the workspace resolves one version of it.
- Peer ranges of the published SDKs describe what consumers may install, not
  what the repo uses. Keep each as wide as the SDK works with: an open `>=`
  floor, or a caret range that stops before a framework major the SDK does not
  support.

## Opening a pull request

### Title format

Use the conventional format `<type>(optional-scope): <summary>`. Allowed types
and scopes live in [`.github/semantic.yml`](.github/semantic.yml) — that file is
the source of truth for the lists, and CI rejects a title that does not match it.
Scopes are optional; omit the scope instead of inventing one.

#### Pick the type by audience, not by effort

The type is the first thing that decides whether a change reaches our release
notes, and those notes are read by people who want to use our SDKs and products
— not by people who work on this repo. A large, hard PR that only moves the
build graph is still `build`. Work through the ladder in order:

1. Can someone **using** Zitadel — the SDKs, the CLI, the API, the console — do
   something new because of this PR? → `feat`
2. Could that person have hit the broken behavior this PR corrects? → `fix`
3. Neither, but the change reaches shipped code (server, SDKs, CLI, console,
   login UI)? → `refactor` / `perf`
4. The change only touches this repo — CI, build wiring, tests, docs, scripts,
   tooling? → `ci` / `build` / `test` / `docs` / `chore`

Two invariants follow, and CI enforces the first:

- **Needs no changeset ⇒ not `feat`, not `fix`.** If nothing ships, it is not a
  customer feature or a customer bug fix. The
  [changeset decision table](.changeset/README.md#decision-table) answers this
  question already — the type follows from the same answer.
- **Changes what a user receives ⇒ not `docs`, not `chore`.** `docs` means
  documentation *in this repo*. Content generated into a customer's project, or
  shipped inside a package, is product.

The reverse of the first invariant does **not** hold: a changeset does not force
`feat` or `fix`. The Go server ships as one bundle, so an internal restructure
under `internal/` correctly carries a `@zitadel/server` changeset while staying
`refactor`.

What these got wrong, from this repo's own history:

| Shipped title | What it actually did | Should have been |
| --- | --- | --- |
| `feat: add withZitadel() Playwright orchestration to @zitadel/testing` (#680) | `@zitadel/testing` was journey-only and unpublished at the time (since #692 it ships on the release train, so kit API changes are `feat` today) | `test:` (then) |
| `feat: add Figma export sync pipeline for design tokens` (#494) | A sync script and a workflow; nothing in a release | `build:` |
| `chore: set argon2id as default password hashing algorithm` (#526) | Changed a shipped security default, with a `@zitadel/server` changeset | `feat:` |
| `docs(config): improve schema README guidance` (#482) | Rewrote a README that `@zitadel/config` generates into the user's project | `feat(config):` |

#### Write the summary for the reader

- Imperative present tense — `add`, not `added` or `implemented`.
- Name the surface the reader touches (`zitadel setup`, `<zitadel-login>`,
  `@zitadel/sdk-react`, the console), not the layer that changed. `feat: project
  storage` and `feat: add name to project domain model` name our internals;
  neither tells a reader what they can now do.
- Keep internal references — ADR numbers, PR numbers, file paths, "foundation",
  "POC" — in the description, not the title.

The same rules apply to the changeset summary, which matters more: that text is
rendered verbatim into `CHANGELOG.md` and the GitHub Release, while the title
never appears there. See [`.changeset/README.md`](.changeset/README.md#how-to-add-a-changeset).

Check a title before opening the PR:

```bash
node scripts/check-pr-title.mjs --title "fix(login): keep the passkey prompt after a failed attempt"
```

CI runs the same check in the `pr-title` workflow
([`.github/workflows/pr-title.yml`](.github/workflows/pr-title.yml)) on every
push to the PR and every edit of it, against the title the PR has at that
moment. To fix a rejected title, rename the PR: that reruns the check, with no
push and no `full-pr` run.

### Description

Include a concise PR description before handing work off for review. Use these
sections:

- `Summary` — what changed and why.
- `Validation` — exact commands run. If validation was not run, say so
  explicitly.
- `Release notes / changeset` — changeset status for user-visible package
  changes.
- `Notes` — reviewer context, follow-ups, risks, or `None`.

### Merging

`main` takes pull requests through GitHub's merge queue, squashed. Click
**Merge when ready** (or run `gh pr merge --auto`): once `full-pr` is green
on the pull request, the queue picks it up, runs `full-pr` again on it
combined with the latest `main` and the pull requests queued ahead of it, and
merges it when that run passes too. A failing run takes it out of the queue;
fix the branch and queue it again.

A branch does not have to be up to date with `main` to merge. Merge `main`
into it only to resolve a conflict or to pick up a change you need: every
push runs `full-pr` and rebuilds the branch's cloud preview.

## Troubleshooting

Fresh cloud-agent VMs and containers commonly hit these.

### Node.js is older than `.nvmrc`

Sandbox images often ship an older Node.js. Put the `.nvmrc` major first on
`$PATH` (for example with nvm) before running any `corepack` or `pnpm` command.

### Playwright's browser install hangs

`playwright install --with-deps chromium` can hang while extracting in a
minimal VM. Download and extract the browser by hand instead:

```sh
curl -fsSL -o /tmp/chrome-linux64.zip \
  "https://cdn.playwright.dev/builds/cft/<version>/linux64/chrome-linux64.zip"
mkdir -p ~/.cache/ms-playwright/chromium-<rev>
unzip -q /tmp/chrome-linux64.zip -d ~/.cache/ms-playwright/chromium-<rev>
```

Repeat for `chrome-headless-shell-linux64.zip` into
`chromium_headless_shell-<rev>`. Take `<version>` (`browserVersion`) and `<rev>`
(`revision`) from the installed package's `browsers.json` at
`node_modules/.pnpm/playwright-core@<pkg>/node_modules/playwright-core/browsers.json`.

### "Another Nuxt dev server is already running"

A Nuxt e2e run or dev server that was killed ungracefully leaves a stale lock
at `apps/demo-nuxt/.nuxt/dev/.lock`. Remove it and the `.nuxt` directory.
