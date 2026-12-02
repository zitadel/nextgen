/**
 * The browser's view of the current session.
 *
 * It holds {@link getSession}, one read of `GET /sessions/me`, and {@link sessionStore}, the
 * shared and subscribable read that the single-page-application SDKs bind their hooks and
 * composables to.
 *
 * @packageDocumentation
 */
export * from "./session-read.js";
export * from "./hooks/session-store.js";
export { requireHookContext } from "./hooks/guard.js";
export type {
  BindableStore,
  ZitadelResourceOptions,
} from "./hooks/resource-store.js";
export { createResourceBinding, type ResourceBinding } from "./hooks/resource-binding.js";
