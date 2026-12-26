/**
 * The browser's view of the current session.
 *
 * It holds {@link sessionStore}, the shared and subscribable read of
 * `GET /projects/{project_id}/sessions/me` that the SDKs bind their hooks and composables to,
 * and {@link userStore}, the same read viewed as the signed-in user. Beside the reads it holds the
 * two actions, {@link signIn} and {@link signOut}, and the two subscriptions {@link onSignedIn} and
 * {@link onSignedOut}.
 *
 * @packageDocumentation
 */
export type {
  ZitadelClientAuthResult,
  ZitadelClientAuthState,
  ZitadelClientSession,
} from "./middleware.js";
export {
  awaitsProject,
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
export {
  onSignedIn,
  onSignedOut,
  watchSessionTransition,
  type ZitadelSessionTransition,
} from "./hooks/session-callbacks.js";
export { signIn, type ZitadelSignInOptions } from "./sign-in.js";
export type { ZitadelLoginPageOptions } from "./sign-in-options.js";
export { signOut, type ZitadelSignOutOptions } from "./sign-out.js";
export { requireHookContext } from "./hooks/guard.js";
export {
  guardPath,
  guardRoute,
  type ZitadelGuardChain,
  type ZitadelGuardNavigation,
  type ZitadelGuardSession,
  hasPendingSignIn,
  PENDING_SIGN_IN_PARAMS,
  rereadsHeldAnswer,
  signedInVerdict,
  signedOutVerdict,
  type ZitadelGuardOpen,
  type ZitadelGuardRedirect,
  type ZitadelGuardResult,
  type ZitadelSignedInOptions,
  type ZitadelSignedInVerdict,
  type ZitadelSignedOutOptions,
  type ZitadelSignedOutVerdict,
} from "./hooks/route-guard.js";
export { ZitadelRuntimeError } from "./runtime-error.js";
export {
  createResourceBinding,
  resourceStore,
  type ZitadelActionsOf,
  type ZitadelResourceActions,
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
export type {
  ZitadelPasskeyActions,
  ZitadelProfileActions,
  ZitadelRemoveAction,
  ZitadelRemovePasskeyOptions,
  ZitadelSessionActions,
} from "./resources/actions.js";
