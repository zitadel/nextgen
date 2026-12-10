# Agent Instructions — `conformance/`

What the lane is and its commands: [README.md](README.md).

- A fixture is wired the way its SDK's skill says; change the two together.
- `suite/src/warm-up.ts` takes the dev server's first-visit reload before any test;
  never let a test absorb it. `retries: 1` hides other flakes: read the HTML report.
- A fixture's contract is its `conformance` field (framework and ports), nothing more.
- Never commit a secret, an `.env` file with values or `.zitadel/`: the kit
  supplies the project through the environment.
- Keep a fixture's lane files to `playwright.config.mts`, `conformance.spec.ts`
  and a `turbo.json` that only extends `@zitadel/conformance`. The e2e
  journeys (`e2e/journey`) copy a fixture without them as a customer's app,
  install it with npm and link it with `project create`: keep every other file
  one a customer's app would hold, and its `@zitadel/*` deps `workspace:*`.
- Define the fixtures' tasks once, in `suite/turbo.json`; `^build` there is
  what gives a fixture its SDKs' builds.
- Put framework knowledge the spec needs in the fixture's `conformance.spec.ts`
  options, never as a branch on the framework in `suite/src/suite.ts`.
