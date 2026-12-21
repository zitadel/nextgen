/**
 * The server entry of the Qwik Router SDK.
 *
 * This entry exposes {@link createZitadelOnRequest}, which builds the `onRequest` handler that
 * proxies `/__nextgen/*`, verifies the session and guards routes, {@link getAuth}, which reads the
 * result from a loader, action or endpoint, and {@link getMe}, which reads the signed-in user's own
 * data there. It reads the project secret and verifies tokens, so import it only in server code.
 *
 * @example
 * ```ts
 * import { createZitadelOnRequest, getAuth, getMe } from "@zitadel/sdk-qwik-router/server";
 * ```
 *
 * @module
 */

export {
  createZitadelOnRequest,
  ensureAuthenticated,
  ensureUnauthenticated,
  getAuth,
} from "./request-handler.js";
export { getMe } from "./me.js";
export type { ZitadelMe } from "@zitadel/sdk-core/me";
export type {
  ZitadelQwikRequestEvent,
  ZitadelQwikCookieValue,
  ZitadelQwikCookieOptions,
} from "./request-handler.js";
export type {
  ZitadelMiddlewareOptions,
  ZitadelEnsureAuthenticatedOptions,
  ZitadelEnsureUnauthenticatedOptions,
  ZitadelAuthResult,
  ZitadelAuthSession,
  ZitadelAuthState,
  ZitadelUnauthState,
  ZitadelClientAuthResult,
} from "./types.js";
