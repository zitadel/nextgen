/**
 * The entry of `@zitadel/sdk-remix`: the server middleware, the session read of a route, the
 * configuration helpers and their types, as the other meta-framework SDKs export them.
 *
 * The widgets and the hooks are in `@zitadel/sdk-remix/components`.
 *
 * @module
 */
export {
  createZitadelMiddleware,
  ensureAuthenticated,
  ensureUnauthenticated,
  getAuth,
} from "./server.js";
export { configureZitadel, getApi, getZitadelConfig } from "@zitadel/sdk-core/config";
export type { ZitadelConfig, ZitadelProject } from "@zitadel/sdk-core/config";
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
