export {
  createZitadelMiddleware,
  ensureAuthenticated,
  ensureUnauthenticated,
  getAuth,
} from "./middleware.js";
export type { ZitadelSolidFetchEvent, ZitadelSolidMiddlewareConfig } from "./middleware.js";
export { getMe } from "./me.js";
export type { ZitadelMe } from "@zitadel/sdk-core/me";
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
