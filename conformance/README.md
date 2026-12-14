# SDK conformance lane

Proves each framework SDK against a real server, the way a customer's app
uses it, without scaffolding an app on every run.

- `fixtures/<id>/` is one app per SDK, wired the way that SDK's skill
  (`packages/sdk-<id>/skills`) tells an agent to wire one. The apps were first
  written by the CLI's former `setup`; they are maintained by hand now. Each is
  a private workspace package, `@zitadel/conformance-<id>`.
- `suite/` (`@zitadel/conformance`) holds the one Playwright spec every
  fixture runs (`src/suite.ts`), the config they share (`src/config.ts`) and
  the tasks they share (`turbo.json`).

## Commands

| I want to… | Run |
| --- | --- |
| Run the lane for every fixture | `turbo run conformance` |
| Run it for one fixture | `turbo run conformance --filter=@zitadel/conformance-react` |
| Type-check a fixture's pages | `turbo run typecheck --filter=@zitadel/conformance-react` |
| Sweep servers an aborted run left | `pnpm run cli -- stop --all` |

Run one turbo invocation of the lane at a time: each fixture boots its server
and app on fixed ports.

## What a fixture holds

Nothing in a fixture names a project or a secret. The kit boots a fresh
server and project for every run and hands the app its id, address and
secret through the environment (`env` in the fixture's `playwright.config.mts`).
The app's dev port is fixed in the fixture; a Vite proxy's fallback server
address is overridden by the kit's `ZITADEL_URL`.

Its contract is the `conformance` field in its `package.json`:

| Field | |
| --- | --- |
| `framework` | the framework id (`frameworkIds` in `e2e/journey/scripts/frameworks.mjs`) |
| `appPort` | the app's dev port, used by the lane |
| `zitadelPort` | the lane's server |

Fixtures take `32xx` and `82xx` with the same `xx`.

A fixture holds what a commit of the app would hold, less the secret, the env
files that carry it and the CLI's own state (`zitadel.json`, `.zitadel/`),
which the app never reads. Beside the app, a fixture has three files of its
own: `playwright.config.mts`, `conformance.spec.ts` and `turbo.json`, which
only extends the suite's.

This lane runs the workspace's versions: the catalog's, and the lockfile's
for a dependency the catalog does not hold. For the frameworks CI runs a
journey for (`ciFrameworkIds` in `e2e/journey/scripts/frameworks.mjs`), the
journeys run the generator's, installed as a customer installs them. Bump the
catalog when a lane fails on the workspace's version, not to follow a
generator.

The lane runs the app with the SDKs linked from the workspace, so it proves
the SDKs' code, not the packed package (exports, `files`, peer ranges); the
journeys prove those.

## Adding a fixture

1. Create `fixtures/<id>/package.json`:

   ```json
   {
     "name": "@zitadel/conformance-<id>",
     "private": true,
     "scripts": { "dev": "<the framework's dev server on appPort>", "conformance": "playwright test" },
     "devDependencies": { "@zitadel/conformance": "workspace:*" },
     "conformance": { "framework": "<id>", "appPort": 32xx, "zitadelPort": 82xx }
   }
   ```

2. Copy `turbo.json`, `playwright.config.mts` and `conformance.spec.ts` from
   a fixture of the same family; set the env template and the spec's options
   for the framework.
3. Write the app with the framework's own generator, wire it the way the
   SDK's skill says, and run `pnpm install`.
