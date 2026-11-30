# Agent Instructions — `conformance/`

What the lane is and its commands: [README.md](README.md).

- Never hand-edit a fixture's generated files; change the CLI and run
  `turbo run generate --filter=<fixture> && pnpm install`.
- `retries: 1` in `suite/src/config.ts` is there for one known cause: a fixture is
  served by a dev server that pre-bundles the widget's dependencies on the first
  request and then reloads the page once. Readiness is only an HTTP poll of
  `readyPath` (`packages/testing/src/playwright-config.ts`), so that reload can land
  mid-test on a slow machine. The deeper fix is to settle the page in a browser
  before the suite starts; until then the retry absorbs it, and it absorbs every
  other intermittent failure too, so read the HTML report for tests marked flaky.
- Change how every fixture is normalized only in `suite/bin/conformance-fixture.mjs`;
  a fixture's contract is its `conformance` field (framework and ports), nothing more.
- Never commit a secret, an `.env` file with values or `.zitadel/`: the kit
  supplies the project through the environment.
- Keep a fixture's own files to `playwright.config.mts`, `conformance.spec.ts`
  and a `turbo.json` that only extends `@zitadel/conformance`; the drift check
  treats anything else as generated.
- Define the fixtures' tasks once, in `suite/turbo.json`; `^build` there is
  what gives a fixture its SDKs' builds.
- Put framework knowledge the spec needs in the fixture's `conformance.spec.ts`
  options, never as a branch on the framework in `suite/src/suite.ts`.
