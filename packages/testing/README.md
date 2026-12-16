# @zitadel/testing

Test-kit for **seeded ephemeral local Zitadel instances**: boot the real server
(binary runtime + SQLite by default, no Docker) from test code, create a
project with the default login flow, and mint password users that can complete
the real login journey immediately.

> **Status: preview.** Published to npm on the shared release train — the kit
> carries the same version as `@zitadel/cli` and the SDKs, the train publishes
> to npm's `latest` tag, and until 1.0.0 a minor version can change its API
> (its release note marks it **Breaking:**). macOS/Linux (see [Known limitations](#known-limitations)).

## Why

The repo previously had two extremes: the demo e2e suites run against
`@zitadel/api-mock` (fast, but fake — no user store, no real crypto), and
the CLI journey (`e2e/journey`) runs the real packaged product but creates users by clicking
through the registration UI, serialized per suite. This kit fills the middle:
**real server, programmatic seeding, parallel-safe per-test users.**

## Quick start (Playwright)

```sh
npm i -D @zitadel/testing@latest @playwright/test
```

The kit drives the `zitadel` CLI, which resolves the published
`@zitadel/server` platform binary on its own — no binary paths, no env vars.

One instance per suite, seeded per test. `withZitadel()` generates the
`webServer` entries that boot the instance and run your app against it — no
wrapper scripts. Name the config `.mts`: it uses `import.meta.dirname`, which
a `.ts` config does not load in a package without `"type": "module"` (as a
new Next.js app is):

```ts
// playwright.config.mts
import { defineConfig } from "@playwright/test";
import { nextAppEnv, withZitadel } from "@zitadel/testing/playwright";

export default defineConfig({
  testDir: "./e2e",
  ...withZitadel({
    configDir: import.meta.dirname,
    port: 8092, // fixed, so the readiness URL is known up front
    appOrigin: "http://localhost:3002", // your app's origin (proxy origin check)
    app: {
      command: ["pnpm", "dev"], // your app's dev server
      cwd: import.meta.dirname,
      readyPath: "/login",
      env: nextAppEnv, // or your own AppEnvTemplate
    },
  }),
});
```

```ts
// my-login.spec.ts
import { expect, loginWithPassword, test } from "@zitadel/testing/playwright";

test("user signs in with password", async ({ page, seed }) => {
  const user = await seed.user(); // unique email + password, loginable now
  await page.goto("/login");
  await loginWithPassword(page, user); // drives the identifier → password steps
  await expect(page).toHaveURL(/\/admin/);
});
```

`app.env` is an `AppEnvTemplate`: a serializable mapping from your app's env
var names to `InstanceHandle` fields. `nextAppEnv` covers `@zitadel/sdk-next`
apps, and `viteAppEnv` the React, Vue, Solid, Svelte and Qwik apps wired through
the Vite dev proxy their SDK docs show; the console maps the same fields to
`VITE_*`/`CONSOLE_*` names instead.
The fixtures find the instance through `ZITADEL_TESTING_HANDSHAKE`, which
`withZitadel()` points at its handshake file.

`app` is optional. Omit it when the instance itself serves the app — the
Zitadel binary embeds the console at `/ui/console/`, so a suite testing it
has no second server to boot.
Only the instance entry is generated, and `appOrigin` must then be the
instance's own local origin:

```ts
export default defineConfig({
  testDir: "./e2e",
  use: { baseURL: "http://localhost:8092" },
  ...withZitadel({
    configDir: import.meta.dirname,
    port: 8092,
    appOrigin: "http://localhost:8092", // the instance is the app server
  }),
});
```

### Start tests authenticated

Most app tests don't want to re-test login. `authenticatedPage` seeds a user,
drives the real login flow headlessly (the same Flow API the login UI renders),
and injects the resulting session cookie into a dedicated browser context. It
injects it under both names a session cookie can have on an app's origin, so it
works for any app. Behind a server SDK (Next.js, Nuxt, SvelteKit, SolidStart,
TanStack Start, Qwik Router), and behind the dev proxy an SPA's SDK docs show, the session is in `sessionCookieName(projectId, url)`,
`__Host-zitadel_session_<projectId>`, so that the apps and the Console on one
host each keep their own. Behind a proxy that passes the server's cookie
through, it is the server's, `browserSessionCookieName(url)`:
`__Host-zitadel_session`. Over plain http to a loopback host, such as
`http://localhost:3000`, both drop the `__Host-` prefix and `Secure`, as the
server does there for Safari: `zitadel_session_<projectId>` and
`zitadel_session`. The fixture names them for its `baseURL`:

```ts
test("member sees the dashboard", async ({ authenticatedPage }) => {
  const { page, user } = authenticatedPage;
  await page.goto("/dashboard"); // already signed in as `user`
});
```

Underneath sits `seed.session()`, whose `sessionToken` also drives session
APIs without any browser — backend tests call the instance directly with the
cookie header (`cookie: __Host-zitadel_session=<sessionToken>`, the SDK
middleware's own headless pattern; `SESSION_COOKIE_NAME` holds the name, the
server's canonical one, which it reads over any transport).
Scope: password flows (the shipped `password-first` presets); the
`password-passkey` preset is unsupported, because its `passkey` step has no
`submit` action for `seed.session()`. A flow step
demanding anything beyond the user's email and password — a challenge,
another factor — fails with the step name; log in through the UI for those.
`seed.identity()` complements registration specs: an unused email+password
that creates nothing, so the flow under test must create the user. It needs
no instance, so a spec without `withZitadel()` — against an app you started
yourself — imports it as `identity()`. For backend suites that need no browser
at all, the [Vitest entry](#quick-start-vitest-backend-tests) wires up the
instance lifecycle instead.

### Drive the login flow

Four ceremony helpers complete whole auth journeys against the
`<zitadel-login>` widget. They are built on the widget's documented
automation hooks (`zitadel-action-*`, `zitadel-field-*` / `zitadel-input-*`),
not on translated button texts, so they survive locale and copy changes:

```ts
import {
  loginWithPassword, // identifier → password (handles combined steps too)
  loginWithPasskey, // identifier-first; or one-tap without an email
  registerWithPassword, // unknown identifier → registration → password path
  registerWithPasskey, // unknown identifier → registration → passkey ceremony
} from "@zitadel/testing/playwright";

await page.goto("/login");
await registerWithPassword(page, { email, password });
// assert your app's signed-in surface — the helpers never assert app state
```

They assume the default flow vocabulary (`submit` / `passkey` /
`passkey_register` actions, `email` and password fields) and branch only on
what the flow renders: flows that require extra registration fields get them
via `profile: [{ field, value }]`, filled when present — a boolean value
drives a checkbox, a string matches a select option or fills a text-like
input. For custom flows or single steps, `flowAction(page, name)` /
`flowField(page, name)` return plain locators for the same hooks, with
`clickFlowAction` / `fillFlowField` as one-line wrappers. Broad fallbacks
(accessible names via `{ name }` / `{ label }`, the generic `data-action`
attribute) are scoped to the `<zitadel-login>` host element — so they never
match same-named controls in your app's own chrome, and they keep working
for custom templates that render no automation hooks.

### Test passkey flows

`enableVirtualPasskey(page)` — also available as the on-demand `passkey`
fixture — attaches a CDP virtual authenticator to the page (a platform
authenticator with discoverable credentials and automatic user presence), so
the real registration and login ceremonies complete without an OS dialog:

```ts
test("registers and signs in with a passkey", async ({ page, seed, passkey }) => {
  const who = seed.identity();
  await page.goto("/login");
  await registerWithPasskey(page, { email: who.email });
  await expect.poll(() => passkey.credentialCount()).toBe(1);
});
```

Constraints, all inherent to WebAuthn/CDP: Chromium projects only (the CDP
WebAuthn domain exists nowhere else); the authenticator is bound to the page,
so register and sign back in on the same page (sign out by clearing cookies
instead of opening a fresh context); and serve the app on an origin WebAuthn
accepts as a relying-party ID — HTTPS on a real domain, or `http://localhost`
for local tests; raw IP origins like `127.0.0.1` are invalid. The default
`password-first` flow offers passkey registration at the registration-choice
step; boot `preset: "passkey-first"` for one-tap discoverable-credential
login flows.

The two in-repo consumers are `e2e/demo-next/playwright.real.config.mts`
and `e2e/console/playwright.real.config.mts` — run them with
`turbo run demo-next-real --filter=@zitadel/e2e` /
`turbo run console-real --filter=@zitadel/e2e`.

### Composable pieces

`withZitadel()` is sugar over exported building blocks: a supervisor entry
that calls `startLocalZitadel()` + `writeHandshake()`, and an app-runner entry
that `waitForHandshake()`s and spawns the dev server with
`applyAppEnvTemplate(...)` applied. Suites with unusual topologies (or
runners other than Playwright and Vitest) compose those functions directly —
`apps/console/scripts/dev-real.mts` does, seeding a dev environment rather
than a test suite.

## Quick start (Vitest, backend tests)

For tests that call your own API with a real session and no browser:

```sh
npm i -D @zitadel/testing@latest vitest
```

A global setup boots an instance before the tests and stops it when the run
ends, or when it is interrupted with SIGINT or SIGTERM. It takes the same
options as `startLocalZitadel()`:

```ts
// zitadel.global-setup.ts
import { zitadelGlobalSetup } from "@zitadel/testing/vitest";

export default zitadelGlobalSetup({
  appOrigins: ["http://localhost:3000"], // the origin your API sees on flow calls
});
```

```ts
// vitest.config.ts
import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    globalSetup: ["./zitadel.global-setup.ts"],
  },
});
```

Vitest runs a global setup once per project that lists it: with `projects`
and `extends: true`, a root `globalSetup` boots one instance for the root and
one for every project. List it on the one project whose tests need it.

`injectZitadel()` connects a test to that instance, with the same surface
`connectZitadel()` returns:

```ts
// me.test.ts
import { expect, it } from "vitest";
import { injectZitadel, sessionCookieName } from "@zitadel/testing/vitest";

const appUrl = "http://localhost:3000"; // your API, configured for this instance

it("returns the signed-in user", async () => {
  const zitadel = injectZitadel();
  const { user, sessionToken } = await zitadel.seedSession(); // fresh user, real login flow
  // The cookie a server SDK reads on the app's own origin (see "Start tests
  // authenticated" for the names).
  const cookie = `${sessionCookieName(zitadel.handle.projectId, appUrl)}=${sessionToken}`;
  const response = await fetch(`${appUrl}/api/me`, { headers: { cookie } });
  expect(await response.json()).toMatchObject({ id: user.id });
});
```

The global setup hands the serializable `handle` to the test workers through
Vitest's own `provide`/`inject`. Your API has to talk to the same instance:
start it inside the test files (in a `beforeAll`, say), configured from
`zitadel.handle` or `zitadel.appEnv`. The entry is ESM only, as Vitest is.

## Check a login change by its outcomes (preview)

`zitadel-check` answers "does the login still work?" after a change to
`.zitadel/`: a schema field, a provider's claim mapping, MFA, the sign-up
check. It derives the checks from the configuration, so nobody writes them,
and runs them on a throwaway local instance in a few seconds, without a
browser:

```sh
npm i -D @zitadel/testing
npx zitadel-check --baseline git:HEAD   # this folder's .zitadel/ against the last commit
```

- **New people** sign up through every way in (password, each provider) and
  sign in again. The session must hold the way in they came for: someone who
  came for Google and could only get in with a password is a failure. Every
  required property must end up on the user, and every claim a connection
  maps must land in its property.
- **People who signed up before the change** (under `--baseline`) must still
  get in. A property the change made required, which no step asks them for,
  is a warning. A way in that did not work before the change either leaves
  nobody to try with, so that check is not verified.
- **Returning users, by what they hold**: the people an older
  configuration, an import or an administrator left with less than today's
  sign-up gives. The checks make a user for every credential state the
  configuration can leave someone in (only a password, a password and a
  passkey, only a passkey) and each must still get in. See
  [Returning users](#returning-users-by-what-they-hold).
- **The MFA floor**: with `mfa_enabled`, a sign-in that takes the skip link
  must be refused by the server for not meeting the policy
  (`error.unmet_authentication_requirements`), and every session must hold
  two factor types, counted as the server counts them. A sign-in that stops
  for any other reason shows nothing about MFA and is not verified.
- **What the change takes away**: turning MFA off, or removing a
  connection, also removes the check that tested it, so it fails the run
  unless it is accepted by name (`--accept mfa-off`,
  `--accept connection-off:google`).
- **What the project promises** (`.zitadel/checks.json`): who, doing what,
  and how it must end, such as "nobody registers themselves" or "Google
  fills the first name". See [Promises](#promises-what-must-stay-true).
- **The way back** (`--revert`): the baseline is applied again on the same
  project, and everyone with an account by then, from before the change and
  under it, must still get in. People who signed up through a connection the
  change adds are locked out on the way back. That fails, because a change
  that adds a connection cannot be undone cleanly once people use it; accept
  it by name (`--accept revert:new:entra`) when you mean it.

### What a result means

Every check comes back in one of four states, and the run in one of three:

| Check | Mark | Meaning |
| --- | --- | --- |
| `passed` | `✓`, or `!` with a warning | It ran, and what its title says holds. |
| `failed` | `✗` | It ran, and it does not hold. |
| `unverified` | `?` | It could not reach a verdict: no baseline to compare with, nobody who could sign up to try with, or a sign-in that stopped before the point the check is about. It says nothing either way. |
| `accepted` | `~` | It failed or was unverified, and the change names it with `--accept`. |

| Run (`verdict`) | Exit code | When |
| --- | --- | --- |
| `passed` | 0 | Every check passed or was accepted by name. |
| `failed` | 1 | At least one check failed. |
| `unverified` | 3 | None failed, and at least one could not be verified. |

So a pass never rests on a check that did not run. Exit code 2 means the
command itself could not run.

Every check has an id, printed beside it (`signup:password`,
`signin:google`, `existing:password`, `profile:password`, `mfa`). A change that means one not to
pass, such as dropping password sign-up, accepts it by that id with
`--accept`; the report marks it `~`, says what failed or could not be
verified, and lists every accepted id in the JSON report's `accepted`. An
accept that covers no such check fails the run, so one left behind in a CI
command cannot hide a later failure of that check.

Derived checks prove the configuration is consistent, not that it does what
you meant. What a project means goes in `.zitadel/checks.json`, as
[promises](#promises-what-must-stay-true).

Each check walks the real Flow API the way `<zitadel-login>` does: it fills
every field from the rules the server sends, solves the built-in sign-up
challenge, and registers and uses a passkey with a software authenticator.
Every OIDC connection is pointed at an IdP double that answers at once; for
a known provider (`google`, `entra`, `github`) it sends only that provider's
claims, so a mapping to a claim the provider never sends fails as it would in
production. Each connection keeps an issuer of its own on the double, so a
change the server refuses on a live connection, such as another issuer, is
refused here too. The double proves Zitadel's mapping, not the real
provider's configuration. Use `--server <url>` to check on an instance you
run, and `--json` for a machine-readable report. The same is available as
`runOutcomeChecks()` from `@zitadel/testing/outcomes`.

`pnpm run demo:outcomes` in this package runs example changes against
[`examples/login-outcomes/base`](examples/login-outcomes/base): a good and a
broken version of three everyday edits, changes that look harmless and are
not, changes that take something away on purpose, and changes that lock out
returning users. The integration lane runs the same list and expects each
verdict.

### Returning users, by what they hold

Comparing a change with the configuration just before it meets only the
people that configuration's sign-up produces. A project also has people who
hold less: they signed up three changes ago, came in through an import, or
were created by an administrator. Take three changes in a row. Passwords
only; then MFA, with a passkey everyone creates at their next sign-in; then
that step tidied away, because by now sign-up creates the passkey. Each
change passes against the one before it, and whoever has not signed in since
the first is locked out by the third.

So the checks also make one user per credential state, through the API and
not through sign-up, and sign each of them in:

| Check | Who | Assumed when |
| --- | --- | --- |
| `profile:password` | holds only a password | the user schema allows passwords |
| `profile:password+passkey` | holds a password and a passkey | some step also lets people create a passkey |
| `profile:passkey` | holds only a passkey | sign-up can finish without a password |

A configuration does not say which of these states a project has users in,
so they are assumed from what it allows: under `--baseline` from the
configuration before the change, otherwise from the change itself. With a
baseline, the same kind of person also signs in before the change, and the
check is about the change:

- They got in before and are locked out now: the check fails, and says so
  ("could sign in before the change, and now: ...").
- They were locked out before as well: the change did not cause it. The
  check passes with a warning, under a title that says they are locked out.
- They were locked out before and get in now: it passes, and says so.

Without a baseline there is nothing to compare with, and a profile that
cannot sign in fails.

A step may ask a returning user for something new on the way in, such as
creating a passkey; the walk does it and the check notes it. A profile is
locked out when a step asks for something that person does not hold and
offers no way to get it, and the reason names the step and what it asks for.

A change that means to leave a state behind accepts it by name
(`--accept profile:password`). With `--revert`, each profile must also get
in after the way back (`revert:profile:<key>`).

What this does not cover yet: a state that neither configuration compared
can produce any more (passkey-only sign-up two changes ago) is not assumed;
a [promise](#promises-what-must-stay-true) about it keeps it checked. People
who hold a provider link and a password are not made, since the API cannot
link an identity; people who come back through a provider are the ones who
signed up under the baseline (`existing:<connection>`). And how many real
users are in each state is something only a running project knows.

### Promises: what must stay true

A promise says who, doing what, and how it must end. It names no step and no
field, so it survives a redesign of the flows. `.zitadel/checks.json` holds
them:

```json
{
  "promises": [
    {
      "name": "password-holders-can-enroll",
      "who": "password",
      "ends": "signed_in",
      "enrolls": "passkey"
    },
    {
      "name": "google-fills-first-name",
      "who": "new",
      "with": "google",
      "from_provider": ["first_name"]
    },
    { "name": "two-factors", "who": "everyone", "factors": 2 },
    { "name": "no-self-registration", "who": "new", "does": "sign_up", "ends": "refused" }
  ]
}
```

| Key | Says | Values |
| --- | --- | --- |
| `name` | what the check is called: `promise:<name>` | lowercase letters, digits, `-` and `_` |
| `who` | whom it is about | `new` (no account yet), `everyone`, a returning user who holds exactly `password`, `password+passkey` or `passkey`, or a connection's slug (someone with an account through it) |
| `does` | what a new person does | `sign_up` (the default) or `sign_in` (again, after signing up) |
| `with` | the way a new person takes | `password` or a connection's slug; every way when left out |
| `ends` | how it must end | `signed_in` or `refused` |
| `enrolls` | what they must create on the way in | `passkey` or `password` |
| `from_provider` | properties the provider must fill, without a step asking for them | property names |
| `factors` | the fewest factor types a session may hold | `1` or `2` |
| `after` | read it after the way back instead | `revert`, which needs `--revert` |

A promise has to say at least one of `ends`, `enrolls`, `from_provider` and
`factors`; a key it does not know is an error, so a typo cannot leave a
promise that says less than you meant.

Each promise is a check of its own, read against what happened to the people
it is about and not against the status of another check:

- Accepting a check does not keep a promise about the same people. The
  promise takes an accept of its own (`--accept promise:<name>`).
- A returning user who was locked out before the change as well passes
  their derived check with a warning. A promise that they get in is broken
  all the same: a promise holds or it does not, whoever broke it.
- A promise nobody could be tried for is not verified.
- `"who": "everyone", "factors": 2` holds every session of the run to two
  factor types and needs the skip-link check (`mfa`) to pass, so turning MFA
  off breaks it even when the change accepts `mfa-off`.

Promises are read from the baseline as well as from the change. One the
change drops is still checked, and one it rewrites is checked in both
wordings (`promise-before:<name>` is the old one). Getting out of a promise
takes an accept by name, which a reviewer sees.

A promise that someone is refused turns the derived check around. Where
sign-up is promised closed, `signup:password` passes because the server
refuses it ("A new person cannot sign up with a password, as promised"), and
the promise fails when anyone gets through, by any way in. This holds for
promises that were there before the change: the change that closes sign-up
and adds the promise still accepts `signup:password` once.

A promise about `password`, `password+passkey` or `passkey` also tells the
checks that the project has users in that state. That profile is then tried
even where today's configuration no longer produces it.

### In CI and for agents

Check every pull request that touches `.zitadel/` against its base branch:

```yaml
on:
  pull_request:
    types: [opened, synchronize, reopened, edited]
    paths: [".zitadel/**"]
jobs:
  login:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with: { fetch-depth: 0 }
      - uses: actions/setup-node@v4
        with: { node-version: 22 }
      - run: npm ci
      - name: Check the login
        env:
          BASE: ${{ github.base_ref }}
          DESCRIPTION: ${{ github.event.pull_request.body }}
        run: |
          accepts=$(printf '%s\n' "$DESCRIPTION" | tr -d '\r' |
            sed -n 's/^zitadel-accept: *\([a-z0-9:_+-][a-z0-9:_+-]*\) *$/--accept \1/p')
          npx zitadel-check --baseline "git:origin/$BASE" --revert $accepts
```

Keep accepts out of the workflow file: an accept belongs to one change, so
it lives where the change does. Here that is the pull request description,
one line per check the change means not to pass:

```
zitadel-accept: revert:new:entra
```

The reviewer reads it beside the diff, the description reaches the script
only as data, and the stale-accept check fails the run once the line is no
longer needed.

An agent that edits `.zitadel/` gets the same verdict to work against: run
`npx zitadel-check --baseline git:HEAD --json` after each edit and keep
going until `verdict` is `passed`. `failed` means the edit broke something;
`unverified` means the run could not show that it did not, and each such
check says what it lacks. The agent names any `--accept` it needs in the
pull request, so a person sees what the change takes away.

### How good are the checks?

`pnpm run eval:outcomes` evaluates the checker rather than a login: it makes
breaking and harmless edits to the example project, runs the checks on each,
and scores them against verdicts fixed in advance. It counts only the
breaking edits the server's own apply lets through, and the checks that must
fail for each, so a failure elsewhere, or a check that could not be
verified, is not a catch. The edits were written
by the authors of the checks, so the score is a regression suite; a held-out
set written by someone who has not read the checks is what measures them.
Add an edit there whenever a real change slipped through.

## API

```ts
import {
  startLocalZitadel, // boot + bootstrap an ephemeral instance
  connectZitadel,    // attach to an existing instance via its handle
  writeHandshake, readHandshakeSync, waitForHandshake,
  identity,          // unused { email, password }, no instance needed
  SESSION_COOKIE_NAME,      // "__Host-zitadel_session", the server's canonical name
  browserSessionCookieName, // (url?) => the server's name as a browser at url holds it
  sessionCookieName,        // (projectId, url?) => an app's, "__Host-zitadel_session_<projectId>"
} from "@zitadel/testing";

const z = await startLocalZitadel({
  port,          // default: free port
  dir,           // default: temp dir, removed on stop (caller dirs are kept)
  appOrigins,    // exact URLs, registered as the project's primary origins; default http://localhost:3000
  useCase,       // "minimal" (default) | "consumer" | "business"
  preset,        // "password-first" (default)
  serverBinary,  // ZITADEL_SERVER_BINARY override (path to a built server binary)
  keep,          // keep the temp dir for debugging
});

z.handle;   // serializable: { baseUrl, projectId, projectSecret, schemaId, previewSecret?, platform? }
z.api;      // authenticated @zitadel/api client (bearer = projectSecret)
z.appEnv;   // { ZITADEL_URL, NEXT_PUBLIC_ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET }
await z.seedUser({ email?, password?, attributes? }); // → { id, email, password }
await z.seedUsers(8, { email?, password?, attributes? }); // per-index templates
z.identity(); // unused { email, password } — creates nothing
await z.seedSession({ user? }); // → { user, sessionToken, expiresAt, cookie }
await z.stop(); // stop server and remove owned temp dir
```

`connectZitadel(handle)` returns the same surface minus lifecycle — this is
what the Playwright fixtures use, and what a future remote-instance mode would
build on.

From `@zitadel/testing/playwright`: the `test`/`expect` fixtures (`seed.user()`
per test, `zitadel` per worker, `passkey` on demand), the flow ceremonies
(`loginWithPassword`, `loginWithPasskey`, `registerWithPassword`,
`registerWithPasskey`) with their locator-level escape hatches
(`flowAction`/`flowField`, `clickFlowAction`/`fillFlowField`), plus
`withZitadel(options)` returning `{ webServer }` for the config,
`enableVirtualPasskey(page)` for non-fixture pages, and
`nextAppEnv`/`viteAppEnv`/`applyAppEnvTemplate` for the env-template mechanism described
above. `identity()`, `SESSION_COOKIE_NAME`, `browserSessionCookieName` and
`sessionCookieName` are on every entry point, so a Playwright or Vitest spec
imports everything from its own one. Without a URL, the two functions name the cookies of
a loopback http dev server.

## How it works

- **Lifecycle** shells out to `zitadel start/stop --json` (the CLI owns port
  preflight, the health wait, and process-group stop). Swapping this for direct
  library calls later will not change the public API.
- **Bootstrap** is the server-side half of `zitadel project create`, no files:
  `POST /projects` (unauthenticated; returns the `project_secret` used as
  bearer for everything else) → `POST /schemas` (server assigns the schema id)
  → `POST /flow_definitions` (default login flow pinned to that schema id).
  Templates come from `@zitadel/config/defaults`.
- **Seeding** is `POST /users` (the body names the schema in `schema` and puts
  the schema-defined content under `attributes`) +
  `PUT /users/{id}/password` with the user's `password`.

## Credentials: the boot contract

The kit's boot contract is the sanctioned way tests and dev loops obtain
credentials: they come from the boot contract, never from a seed default —
the rule root ADR 053 §9 sets. The kit owns the server process and its
database, captures each credential from provisioning
output at the moment the server mints it, and exposes it predictably on
`handle`:

- `handle.projectSecret` — the seeded customer project's operator credential,
  captured from `POST /projects` (the server returns it exactly once, at
  creation). Bearer behind `z.api` and every seed op.
- `handle.previewSecret` — the same project's browser-plane credential (the
  publishable-key predecessor from root ADR 036).
- `handle.platform` — the platform-plane slot (`PlatformCredentials`): the
  reserved platform project's id and publishable key. **Stub today**: the
  server's platform-project provisioner (Console ADR 0004 §2) has not
  landed, so `startLocalZitadel` never populates it yet. Only the fields the
  contract already guarantees are declared; credentials whose design is
  still open — the platform automation principal (deferred to a future PAT /
  service-user decision) and a boot-minted operator session — join as
  optional fields once they exist, which is additive and churn-free.

What this rules out, deliberately: there is no server `--test-mode`, no
seed-document credential flag, and no other server-side door that mints
deterministic credentials — and none may be added. The production seed
contract stays credential-free; predictable test access is this kit's job,
done entirely with what provisioning already returns. If a credential the
kit needs is not capturable at provisioning time, the fix is to extend the
provisioning contract the boot path drives — never a server flag, and never
direct database writes, which would bypass the provisioner and break seed
ops for `connectZitadel` targets.

The in-repo dev loop follows the same contract: `turbo run dev:real --filter=@zitadel/console`
boots, seeds, and uses `handle.projectSecret` itself to grant the dev user
access, then signs the console in with that user's session cookie — the
secret never reaches the dev proxy or the browser (#1300). `--seed-only`
prints the variables for a separately-started dev server. Nothing to remember
or export.

## Parallelism model

**One instance per suite, one fresh user per test.** Emails are unique per
project, so per-test `seed.user()` calls are isolation enough for login-flow
tests, and tests run fully parallel against the shared instance
(demonstrated by the `demo-next-real` lane, 2 workers). The Vitest entry
follows the same model: one instance per project that lists its global setup,
shared by that project's test files.

Typical timings with the SQLite local default (dated estimates from a July 2026 dev build — orders of magnitude, not a benchmark; remeasure locally before relying on them):

| Operation | Time |
| --- | --- |
| Cold boot (fresh data dir: SQLite migrate + health) | typically under a few seconds |
| Warm restart (existing data dir) | typically under a second |
| Stop | typically under a second |
| Bootstrap (project + schema + flow) | ~100ms |
| Seed one user (create + password) | ~50ms |
| Full `demo-next-real` suite (boot + Next dev + 2 browser tests) | ~25s |

**Instance-per-worker is not worth it for browser e2e**: the app dev server
boots once with one project's env, and every extra worker would pay the full
cold boot. It becomes interesting for API-level (no-browser) suites that
mutate project-wide state; revisit with warm-dir reuse if that need appears.

## Debugging

- `startLocalZitadel({ keep: true })` keeps the temp dir; the server log is at
  `<dir>/.zitadel/local/server.log`. Boot failures always keep the dir and
  print its path.
- A crashed run can orphan a server: `zitadel stop --all` sweeps every
  CLI-managed runtime on the machine.

## Developing in this repo

Customer installs get the published server binary through `@zitadel/server`'s
platform packages; the in-repo workspace carries no such binary, so the repo's
own suites run `turbo run build --filter=@zitadel/server` and point the kit at the result via
`ZITADEL_SERVER_BINARY` (the `withZitadel` option `zitadel.serverBinary` /
`serverBinaryHint` exists for this). Most in-repo e2e lanes set
`NEXTGEN_SERVER_CONSOLE_ENABLED=false` because they drive the app-embedded
login, not the server-hosted console; the exception is `console-embedded`,
which keeps the console on and omits `app` — the binary-served console is its
subject. Customer installs need none of this.

## Known limitations

- `@zitadel/api`'s client stores auth in module-global state; avoid
  interleaving calls to *different* instances within one process. Separate
  processes (Playwright workers) are unaffected.
- macOS/Linux only for now. Not because of the port preflight (it degrades
  gracefully where `lsof` is missing) — the untested surface on Windows is the
  process-group stop for the local binary runtime. Revisit when Windows local
  runtime support is a goal.

## Roadmap

This package is deliberately the **local runtime core** — "Testcontainers for
Zitadel" when the app under test and Playwright share one machine. The layers
on top, in intended order:

1. **Registration fixtures.** Landed: `zitadel.identity()` plus the
   demo-next real-lane registration spec driving the real registration UI and
   verifying the created user through the API. The CLI journey keeps the
   packaged-product registration coverage.
2. **Email/OTP capture.** `zitadel.email.waitForCode(address)` for
   verification flows. Blocked on a server-side story (dev SMTP sink or
   API-exposed codes); password-only flows don't hit this.
3. **Vitest surface.** Landed: `withZitadel(config)` orchestration,
   `AppEnvTemplate`/`nextAppEnv`, the session-mint seed-op (`seed.session()`
   driving the real flow headlessly, `authenticatedPage` on top), and the
   `@zitadel/testing/vitest` entry (`zitadelGlobalSetup()` + `injectZitadel()`)
   for backend tests.
4. **Remote mode: ephemeral project on a persistent instance.** For app
   deployments that cannot reach a local process (preview environments).
   `bootstrapProject({ baseUrl })` + `connectZitadel(handle)` already compose
   into this today; formalizing it means cleanup semantics and docs.
5. **Vercel Sandbox runtime.** A publicly reachable ephemeral instance per
  preview deployment (e.g. `@zitadel/testing/vercel`), returning the same
  `InstanceHandle` so fixtures don't change. Gated on a spike: SQLite (or
  another Sandbox-friendly store) on the Sandbox image, forwarded proto/host
  handling, secure cookies + issuer + handoff verification through
  `sandbox.domain()`, registering the preview URL as an allowed origin
  post-deploy (`PATCH /projects`), and cleanup that survives failed runs.
6. **Publishing.** Landed: the consumer journey installs the kit the way a
  customer would in CI, and the kit ships on the release train (release
  manifest + changeset `fixed` group), versioned in lockstep with
  `@zitadel/cli`. Remaining: the Windows decision for the local binary
  runtime and the stability commitment when the train reaches 1.0.0.

Parked until server support exists: passkey *seeding* (pre-registered WebAuthn
credentials) — UI-driven passkey ceremonies are covered today by
`enableVirtualPasskey`. Independent refactor: extract
`apps/cli/src/lib/server/local` into a shared package and swap the lifecycle
shell-out for imports.
