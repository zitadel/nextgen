# Agent Instructions — `packages/sdk-angular`

- **Signal `input()` only.** The components declare every input with `input()`, never `@Input()`,
  so templates read `project()`. Do not add `ngOnChanges`; read the signals in the template.
- **The widget events are callback inputs, never `output()`.** An output drops what a subscriber
  returns, so it cannot forward an `async` handler's promise to the detail's `waitUntil`. Each is
  named as every other SDK names it (`onFlowComplete`, `onSignout`) and goes through
  `withDetail` in `src/lib/events.ts`.
- **The Props types equal the inputs.** `ZitadelLoginProps`, `ZitadelLogoutProps`,
  `ZitadelSessionProps`, `ZitadelMyProfileProps`, `ZitadelMyDetailsProps`, `ZitadelMySessionsProps`
  `ZitadelMyPasswordProps`, `ZitadelMyPasskeysProps`, `ZitadelMyAccountsProps` and `ZitadelMyAppsProps` in `src/lib/types.ts` are the shared config plus handler types of
  `sdk-core`, and `src/__tests__/lib/types.test.ts` fails when a component's inputs and those keys
  differ; change both.
- **Minimum Angular is 19**, the first release where signal inputs are stable. Keep the peer
  ranges, the README, the cover page, the skill and the CLI's Angular floor in step.
