/**
 * The server entry for TanStack Start apps.
 *
 * It exports the request middleware factory {@link createZitadelRequestMiddleware}, the plain decision
 * function {@link handleZitadelRequest} for a custom server entry, {@link getAuth} to read the
 * signed-in user in a server function, and {@link getMe} to read that user's own data there. It
 * runs on Node.js and on edge runtimes such as Cloudflare Workers and Vercel Edge, because it
 * needs no Node built-ins.
 *
 * @module
 */
export {
  handleZitadelRequest,
  createZitadelRequestMiddleware,
  ensureAuthenticated,
  ensureUnauthenticated,
  getAuth,
} from "./middleware.js";
export { getMe } from "./me.js";
export type { ZitadelMe } from "@zitadel/sdk-core/me";
export type {
  ZitadelRequestResult,
  ZitadelRequestOptions,
  ZitadelRequestMiddlewareContext,
} from "./middleware.js";
export type {
  ZitadelMiddlewareOptions,
  ZitadelAuthResult,
  ZitadelAuthSession,
  ZitadelAuthState,
  ZitadelUnauthState,
  ZitadelClientAuthResult,
  ZitadelEnsureAuthenticatedOptions,
  ZitadelEnsureUnauthenticatedOptions,
} from "./types.js";
