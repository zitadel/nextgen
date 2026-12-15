# Agent Instructions — `apps/cli/tests`

Package rules: [`../AGENTS.md`](../AGENTS.md).

## Two kinds of test

Every file here is a unit test or a spec. A test that is neither gets
reclassified until it is one.

- **Unit tests** (`tests/unit/**/*.test.ts`) import from `src/` (or read a
  checked-in file) and mirror its layout: `src/lib/idp/credentials.ts` →
  `tests/unit/lib/idp/credentials.test.ts`. One file may cover a cohesive
  directory if the mirror path stays obvious.
- A rule about the code rather than its behaviour is a unit test that reads
  `src/**` and names the rule, beside the module that owns it:
  `layering.test.ts` for what `lib/oclif` may import, `names-declared.test.ts`
  for a flag's two spellings, `refusal-wording.test.ts` for a placeholder
  nothing fills, `flags-declared.test.ts` for a `Refused` a command's class
  names anywhere but the `reads` its flag applies it with. Prefer a GritQL rule in `biome-plugins/` where the pattern is
  syntactic, and keep each rule in one of the two, never both.
- Unit tests own all detail: wording, key order, classification, renderer
  output, validation messages, id prefixes, envelope fields. A spec never
  asserts what a unit test can, so a failure names the module that broke.
- A command's flags and checks live in its own file, so its unit test covers
  them: drive the command's own declaration — `Start.flags.port`, not an
  exported validator — through `parseFlag`/`parseArg`
  (`tests/helpers/inputs.ts`), with one table over its refusal cases.
- Refusal wording is asserted there and nowhere else: a spec asserts that the
  command refused, never the words it refused with.
- **Specs** (`tests/integration/**/*.spec.ts`) drive the built CLI through
  `runCliForTest` against `@zitadel/api-mock`'s platform handlers and assert
  only what a developer could observe.
- A destructive command's spec runs it without `--force` and with it, then reads
  back with another command to show what changed.
- One spec file per command, named after it (`variables-set.spec.ts`), the
  only spec that drives that command. No cross-command, "contract" or
  "round-trip" files.
- A property every command must have lives in the fixture: `ScaffoldedApp`
  checks the envelope contract on every `--json` run, and holds every run to
  printing nothing that drives the reader's terminal, and no suggestion that drops the run's `--cwd` or
  environment.
- Every command's spec has one `inEveryRendering` test: the fixture runs that
  command as a script reads it, piped, and on a terminal in colour and without,
  holding each to the invariants. It asserts no outcome, so a command that
  refuses the second run is covered too — the error rendering is where this
  broke first. A command needing a fake on `PATH` or a port passes its own
  runner, which keeps that knowledge in its own spec.
- A spec's own `rendered for a terminal` group runs whatever the fixture gives
  it, which is a pipe unless the test wraps the run in `asTerminal` or
  `onTerminalReadingAFile` (`fixtures/terminal.ts`, whose `RENDERINGS` table is
  the colour/no-colour pair). Do not read the group's name as proof a terminal
  was involved.
- The binary's own behaviour (unknown command, server resolution) is
  `cli.spec.ts`. The generated resource commands share one factory
  (`src/cli/core/crud/`): unit-test the factory, and `resources.spec.ts`
  proves it is wired.

## The shape of a spec

```ts
const platform = usePlatformMock();

describe("auth-method sso enable", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("still writes the provider into the project", async () => {
        const app = await aSetUpApp();
        platform.isNotZitadel();

        const result = await app.enableSso("google", CREDENTIALS);

        expect(result).toSucceed();
      });
    });

    describe("that is down", () => { … });
  });

  describe("against a valid server", () => {
    describe("--json", () => {
      it("registers nothing with the platform until apply", async () => {
        const app = await aSetUpApp();

        await app.enableSso("google", CREDENTIALS);

        expect(await app.registeredIdps()).toEqual([]);
      });
    });

    describe("rendered for a terminal", () => { … });
  });
});
```

Three rules make that shape hold:

1. **Arrange with flags, act on your own command.** A spec may run other
   commands to reach its starting state, but only non-interactively and without
   asserting on them. `setup.spec.ts` is the only place the setup wizard is the
   subject.
2. **Observe by running a command.** A spec's subject is how the CLI behaves,
   not how it stores things, so what a command did is checked by running
   another one: `idp list`, `schema list`, `flow-definition list`,
   `variable list`, `deployment list`. Never `.zitadel/state.json` and
   never the mock's own store — a corrupt file matters only insofar as a later
   command surfaces it, and that surfacing is the assertion.

   A committed file may be read where its content *is* the behaviour, through
   `app.committed`: chiefly that a credential is a `${{ VARIABLE }}` reference
   and never a literal, because a secret in version control cannot be scrubbed
   later. Nothing else — not prose copy, key ordering, generated file contents
   or marker files, all of which a unit test reaches faster.
3. **One journey per test.** A test that runs setup, then doctor, then deploy, then
   rollback, then reruns is not a spec; it is five specs sharing a temp directory.
   Split it and let each command's spec own its own leg.

Use `it.each` for anything that varies by framework, preset or resource. A spec
suite is a table plus a journey, not a sequence of hand-written near-duplicates.

A spec body contains a fixture call, a command, and matchers — nothing else:

- **No paths.** Edit through `app.editUserSchema`, `app.editLoginFlow`,
  `app.editPackageJson`, `app.addFlow`; arrange through `app.writeConfig` and
  `app.writeLocalSecret`. A `.zitadel/...` string in a spec is only ever a
  value the CLI reported back.
- **No HTTP.** The platform is arranged in its own terms —
  `platform.rejectsASchema()`, `platform.recovers()`,
  `platform.capturesBrandingPublishes()`. msw stays in `helpers/platform.ts`.
- **One assertion vocabulary**, from `tests/helpers/matchers.ts`: `toSucceed`,
  `toFail`, `toFailWith`, `toExitWith`, `toBeSkipped`, `toExplain`, `toHintAt`,
  `toSuggest`, `toPrint`, `toPrintNoJson`, `toSay`, `toReportNothingToDo`.
  Never a bare `exitCode` compare. Rendered output is asserted with `toPrint`,
  which reads stdout alone — `toSay` spans stdout and stderr, so it cannot tell
  a summary printed to the wrong channel from one printed to the right one.
- **No comments.** A step that needs explaining needs a named helper with a
  line of TSDoc instead.
- **One shape**: arrange, blank line, a single command under test, blank line,
  assertions. One claim per test — split rather than assert two things.
- **One skeleton.** Every suite is two top-level groups, in this order:

  ```ts
  describe("<command>", () => {
    describe("against an invalid server", () => {
      describe("that is not a zitadel api", () => { ... });
      describe("that is down", () => { ... });
    });

    describe("against a valid server", () => {
      describe("--json", () => { ... });
      describe("rendered for a terminal", () => { ... });
    });
  });
  ```

  The first group says what the command does when the server it is pointed at
  cannot serve the request: one that answers but is not a Zitadel API, and one
  that is down. Most fail. Some carry on deliberately, for one of two reasons:
  they never needed the server — `resources` describes the command surface,
  `stop`, `reset` and `eject` act on the machine — or they reach it and
  tolerate the failure, as `auth-method sso enable` does for publishing the
  credentials, and `doctor` and `status` for their probes. Either way it is
  worth stating rather than leaving to be discovered, and each spec's own first
  group is the record, not this sentence. The `--json` and rendered groups
  never interleave, and a command with no human-rendered output has no second
  one.

Formatting is Biome's, per the repo's `biome.json`, so nothing is
hand-wrapped.

One exception, in `cli.spec.ts`: it scans `src/**` for the commands the CLI
suggests, and checks each one against the command list the built CLI reports.
Reading source from a spec is otherwise forbidden, but the assertion is the
cross-check between the two sides — split it and each half proves nothing, so
it stays here deliberately rather than by oversight.

## Prohibited in specs

- No doubles of our own modules. Fake an external binary on `PATH` if needed.
- Never a real Zitadel. If the mock cannot express a behaviour, teach the mock
  first.
- Where the mock accepts what the real engine refuses, a comment names the
  server-side validator the spec stands in for.

## The shape of a unit test

- The top `describe` names the unit: a class (`Publisher`), a method
  (`Publisher.deploy`), a function (`runSteps`) or a command (`doctor`).
- A nested `describe` names the situation, starting "when …" or "with …".
- An `it` states one observable claim in plain words: "refuses a slug another
  connection uses", not "works" or "test slug". One claim per test; split
  rather than assert two things.
- Variants of one claim are one `it.each` table, never near-duplicate tests;
  `it.for` where the rows need a fixture.
- A body is arrange, a blank line, one act, a blank line, assertions; a test
  with nothing to arrange starts at the act.
- The act and the assertions stay in the body: a helper may arrange, never act
  or assert.
- Build configuration with `tests/helpers/config.ts` (`aConfig`, `aStore`,
  `aUserSchema`, `anOidcConnection`, `aLoginFlow`, `aBranding`,
  `aPasswordPolicy`), naming only what the test is about as overrides.
- Build a publish step's context with `aStepContext` (`helpers/step-context.ts`),
  a doctor check's with `aCheckContext` (`helpers/check-context.ts`), an API
  record or variables answer with `helpers/records.ts`.
- Give code that takes a client the `client` fixture; answer what it sends with
  `helpers/api-answers.ts` on `server`.
- Never hand-make a client double; build a real one with `createZitadelClient`
  only where a test needs its own signal, token or base URL.
- `records.ts` holds only the data answers carry.
- Extend the shared builders rather than adding one to a test file; a builder
  only one file needs stays in that file.
- A test that must create something and clean it up asks for a fixture in its
  callback (`it("…", async ({ dir, server }) => { … })`) and never creates or
  removes the thing itself: no `mkdtemp`, no `rm` in an `afterEach`, no
  `try`/`finally` cleanup, no module-level array a hook empties, no `let` a hook
  assigns. Import `it` from `@tests/fixtures`, never from `vitest`, in
  a test that uses one.
  - `dir` is a fresh temp directory, `other` a second one; both are removed when
    the test ends, permissions a test took away included. A git repository is
    built with `helpers/git-repo.ts`.
  - `server` is an empty msw server that fails a request nothing handled; add
    handlers with `server.use(...)`. `serve(handler, host?)` starts an HTTP
    server on a free port and returns its URL.
  - `port` is a port from this worker's block, for a test that hands one to the
    CLI.
  - `terminal` puts the run at a terminal: `shown()`, `plain()`, `errors()`,
    `keyboard` and `rawModes()` read and drive it, `stdin(value)` pipes a value
    into stdin as a non-terminal, `tty(on)` sets whether stdout is a terminal,
    `columns(n)` its width and `platform(name)` the platform the process
    reports. Everything is given back when the test ends. A test that does not
    name it keeps the runner's own streams.
  - `clock` fakes the timers before the test and restores them after:
    `advance(ms)`, `advanceAsync(ms)`, `next()`, `runAll()`, `runAllAsync()`,
    `runPending()`, `pending()` and `only(...timers)` for a test that fakes just
    some. `ManualClock` is a different thing: an injected clock for code that
    takes one.
  - `daemon` owns processes. `spawn(command, args, { cwd, env, ready })` starts
    one in its own process group and returns `{ pid, output(), stop() }` once
    `ready` (a pattern in its output, or a `{ port }` that accepts a
    connection) is met; `adopt(pid)` takes over a process the code under test
    started, and `pidLog()` is a path for a program to append the ids it
    starts to. Every group gets `SIGTERM`, then `SIGKILL`,
    when the test ends. It knows nothing of Zitadel.
  - `occupiedPort(host?)` (`tests/unit/lib/server/local/occupied-port.ts`) holds
    a TCP listener on a port the OS picks and returns the port, for a test of
    what the CLI does on a port that is taken.
- A fixture lives in `tests/fixtures/`, in the file named for what it provides (`http.ts`,
  `log.ts`, `terminal.ts`, `clock.ts`, `daemon.ts`), defined with
  `test.extend`. Vitest cannot merge extended tests, so each extends the one
  before it and `fixtures/index.ts` adds `dir` and `other` and exports the CLI's one
  `it`. A fixture only one test file uses stays in that file; when a second file
  in the folder needs it, it goes in a file in that folder. A helper that makes a
  directory, server or process for a test registers its removal with
  `onTestFinished` itself (`scratchDir` in `fixtures/scratch.ts`), so its caller
  has nothing to clean up.
- Catch a refusal with `thrownBy` or `rejectionOf` (`helpers/thrown-value.ts`),
  then assert its class with `toBeInstanceOf`, then the fields that matter with
  `toMatchObject`. No `toThrow`, no `rejects`, no `try`/`catch`.
- Assert any other value whole with `toEqual` against a typed expected value,
  never `toMatchObject` or `expect.objectContaining` on a few of its fields.
- No casts, no non-null `!`, no `any`: a double that needs one is the wrong
  double; use a real class. `as const` is not a cast.
- No sleeps or time-bounded waits: a test that orders work holds promises it
  settles itself, and one that waits on time uses `ManualClock`.
- Stub the environment with `vi.stubEnv`, never by writing `process.env`.
- No comments in a body and no commented-out code. A rare why goes on the
  helper or constant it explains, as TSDoc.
- A value used more than once, or whose meaning is not obvious, is a named
  constant.

## Module isolation

- Every spec, and every unit test file that names none of the markers in
  [`helpers/isolation.ts`](helpers/isolation.ts), shares its worker's module graph
  with other files: leave no state behind. A unit test that names a marker
  (`vi.mock` usually) gets a fresh graph.

## Ports and network

- A port handed to the CLI comes from the `port` fixture, or `nextPort()` where a helper picks one
  ([`helpers/ports.ts`](helpers/ports.ts)), never a bind-and-close probe:
  another worker's outbound connection can take it first (`E_PORT_IN_USE`).
  Never retry on that. A listener held for the whole test is `occupiedPort`
  (port 0, closed when the test ends) or `serve` for HTTP.
- A process a test starts is `daemon.spawn`; one the code under test starts is
  `daemon.adopt`. A test never kills a pid itself.
- `runCliForTest` runs the built CLI, out of reach of any spy on `src/`: pin
  the machine state it reads, like a free port, with a flag or a held listener.
- No test leaves the machine: [`helpers/offline.ts`](helpers/offline.ts) fails
  any connection off loopback.
- A unit test answers the platform with `usePlatformServer()`
  ([helpers/platform-project.ts](helpers/platform-project.ts)); a spec with
  `usePlatformMock()`. A command without `--server` talks to `Server.DEFAULT`,
  the real platform, so it needs the same.
