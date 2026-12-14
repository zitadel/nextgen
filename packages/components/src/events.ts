/**
 * Every widget event the `@zitadel/components` elements dispatch.
 *
 * `events.spec.ts` scans this package's source and fails when an element
 * dispatches a `zitadel-*` event missing here, or one listed here is no longer
 * dispatched. `@zitadel/sdk-core` checks its SPA event contract against this
 * list, so a new event fails there until every SDK wires it.
 */
export const DISPATCHED_EVENTS = [
  "zitadel-flow-complete",
  "zitadel-flow-error",
  "zitadel-flow-input",
  "zitadel-flow-redirect",
  "zitadel-flow-step",
  "zitadel-profile-update",
  "zitadel-session-error",
  "zitadel-signout",
] as const;

/**
 * One name in DISPATCHED_EVENTS.
 */
export type DispatchedEvent = (typeof DISPATCHED_EVENTS)[number];
