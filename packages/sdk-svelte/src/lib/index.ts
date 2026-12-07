/*
 * Registers <zitadel-login>, <zitadel-logout> and <zitadel-session> in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";

export { default as ZitadelLogin } from "./ZitadelLogin.svelte";
export { default as ZitadelLogout } from "./ZitadelLogout.svelte";
export { default as ZitadelSession } from "./ZitadelSession.svelte";
export { configureZitadel, getApi, getZitadelConfig } from "@zitadel/sdk-core/config";
export type { ZitadelConfig, ZitadelProject } from "@zitadel/sdk-core/config";
export * from "./types";
export { sessionStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelClientSession,
  ZitadelSessionError,
  ZitadelSessionErrorCode,
  ZitadelSessionSnapshot,
  ZitadelSessionStatus,
  ZitadelSessionStore,
} from "@zitadel/sdk-core/session";
export { useSession } from "./hooks/session.js";
export type { ZitadelSessionResult } from "./hooks/types.js";
export { useUser } from "./hooks/user.js";
export type { ZitadelUserResult } from "./hooks/types.js";
export {
  zitadelProfile,
  zitadelUserSchema,
  zitadelSessionDetails,
  zitadelSessions,
  zitadelPasskeys,
  zitadelIdentityLinks,
  zitadelConsents,
  zitadelPasswordState,
  zitadelAccessTokens,
  zitadelTeams,
  zitadelProjects,
} from "./hooks/me.js";
export { userStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-core/session";

/*
 * Re-exported so scaffolded apps can wire the business copy overlay without a
 * direct @zitadel/components dependency (strict package managers reject those).
 */
export { businessLocales } from "@zitadel/components";
