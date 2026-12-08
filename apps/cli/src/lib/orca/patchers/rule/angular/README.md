# Angular patcher

Integrates Zitadel auth into an Angular app.

The detector requires `@angular/core` 19 or newer; older versions are refused.

## What it patches

- `src/app/app.ts`, `src/app/app.html` — root component that renders the Zitadel widgets;
  `app.ts` imports its project id from `src/app/zitadel-project.ts`
- `zitadel-ng.cjs` — the launcher the serve, build and test scripts run through
- `src/app/zitadel-project.ts` — written once by setup and kept current by the
  launcher; git-ignored (setup adds the rule), and removed whole by eject
- `src/app/app.routes.ts` — auth routes (`angular-routes.ts`; doctor verifies this wiring)
- `proxy.conf.cjs` — dev-server proxy
- `angular.json` — wires `proxyConfig` into the `serve` target
- `package.json` — adds `@zitadel/sdk-angular`; after the plan, `patch` runs
  each plain `ng serve|build|test …` script through `zitadel-ng.cjs` and adds a
  `dev` script (`node zitadel-ng.cjs serve`) when there is none

## How the client gets its project id

Angular's CLI reads no environment into client code, and `define` in
`angular.json` takes only literals. `zitadel-ng.cjs` takes `ZITADEL_PROJECT_ID`
from the environment, else from `.env.local` (parsed for that one variable, so
the secret stays out of the Angular CLI's environment), writes it into
`src/app/zitadel-project.ts` when the file does not already hold it, and runs
the Angular CLI in its own process with the arguments unchanged. So no managed
file names a project, and the client and the dev proxy read the same variable.

The module, its ignore rule and the script moves are setup's alone
(`setupOnlyOps`): a repair never makes them, since an app an earlier CLI set up
names its project in `app.ts`, runs `ng`, and builds without an id, which the
launcher would refuse. The repair writes neither `app.ts` nor the launcher into
such an app, and `verify` says what to do when its `app.ts` is missing.

The doctor verifies no script: a script's text does not say whether the
launcher runs (`npm run build:prod`, `cross-env … node zitadel-ng.cjs build`).
A bypass is caught by the compiler instead: on a clean checkout the import of
the missing module fails. The `dev` script used to be a verified wiring, while
setup wrote `ng serve`.

## How the proxy works

The SDK widgets call `/__nextgen/*` same-origin. In dev, `proxy.conf.cjs`
forwards those to the backend as a plain rewrite and adds no credential: the
browser sends the publishable key that `app.ts` passes to `configureZitadel`
(read from `ZITADEL_PUBLISHABLE_KEY` in `.env.local`). It also forwards the
OAuth metadata path, and `X-Forwarded-Prefix` names the proxy path, so the server
builds the issuer under it. It addresses the backend by its own host name
(`changeOrigin`), as a remote https server requires, and passes the app's origin
on in `X-Forwarded-Host` and `X-Forwarded-Proto` (`xfwd`). It passes cookies
through unchanged.
The production story is a platform rewrite plus the publishable key from ADR 036
(`docs/adrs/036-api-credential-planes.md`), tracked in issue #560.
