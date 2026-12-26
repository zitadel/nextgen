export type { SessionChange, SessionChangeDetail } from "./session/broadcast.js";

/**
 * Every widget event the `@zitadel/components` elements dispatch.
 *
 * `events.spec.ts` scans this package's source and fails when an element
 * dispatches a `zitadel-*` event missing here, or one listed here is no longer
 * dispatched. `@zitadel/sdk-core` checks its SPA event contract against this
 * list, so a new event fails there until every SDK wires it.
 *
 * `zitadel-session-changed` is not listed: it fires on `document`, not on an
 * element, so no SDK wires it as a widget event. Its detail is
 * {@link SessionChangeDetail}.
 */
export const DISPATCHED_EVENTS = [
  "zitadel-login-complete",
  "zitadel-login-error",
  "zitadel-login-input",
  "zitadel-login-redirect",
  "zitadel-login-step",
  "zitadel-session-error",
  "zitadel-signout",
] as const;

export type DispatchedEvent = (typeof DISPATCHED_EVENTS)[number];
