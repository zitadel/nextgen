/*
 * Registers <zitadel-login>, <zitadel-logout>, <zitadel-session> and the <zitadel-my-*> account
 * widgets in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";

/*
 * Re-exported so scaffolded apps can wire the business copy overlay without a
 * direct @zitadel/components dependency (strict package managers reject those).
 */
export { businessLocales } from "@zitadel/components";

export {
  createZitadelMiddleware,
  ensureAuthenticated,
  ensureUnauthenticated,
  getAuth,
} from "./server.ts";
export { useZitadelProject } from "./runtime/composables/useZitadelProject.ts";
export type { ZitadelProject } from "@zitadel/sdk-core/config";
export type {
  ZitadelMiddlewareOptions,
  ZitadelEnsureAuthenticatedOptions,
  ZitadelEnsureUnauthenticatedOptions,
  ZitadelAuthResult,
  ZitadelAuthSession,
  ZitadelAuthState,
  ZitadelUnauthState,
  ZitadelClientAuthResult,
} from "./runtime/types.js";
