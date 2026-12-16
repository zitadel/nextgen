/**
 * The browser's view of the current session.
 *
 * It holds {@link getSession}, one read of `GET /projects/{project_id}/sessions/me`, {@link sessionStore}, the shared
 * and subscribable read that the single-page-application SDKs bind their hooks and composables to,
 * and {@link userStore}, the same read viewed as the signed-in user. Beside the reads it holds the
 * two actions, {@link signIn} and {@link signOut}.
 *
 * @packageDocumentation
 */
export * from "./session-read.js";
export {
  createSessionStore,
  sessionGate,
  sessionStore,
  type ZitadelSessionError,
  type ZitadelSessionErrorCode,
  type ZitadelSessionSnapshot,
  type ZitadelSessionStatus,
  type ZitadelSessionStore,
  type ZitadelSessionStoreSource,
  type ZitadelUserSnapshot,
} from "./hooks/session-store.js";
export * from "./hooks/user-store.js";
export { signIn, type ZitadelSignInOptions } from "./sign-in.js";
export { signOut, type ZitadelSignOutOptions } from "./sign-out.js";
export { requireHookContext } from "./hooks/guard.js";
export {
  createResourceBinding,
  resourceStore,
  type ZitadelBindableStore,
  type ZitadelHookLifecycle,
  type ZitadelResourceBinding,
  type ZitadelResourceKind,
  type ZitadelResourceOptions,
  type ZitadelResourceRefresh,
  type ZitadelResourceResult,
  type ZitadelResourceSnapshots,
} from "./hooks/resource-binding.js";
export type { ZitadelResourceSnapshot, ZitadelResourceStatus } from "./resources/me.js";
