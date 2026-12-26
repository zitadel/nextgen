/*
 * Registers <zitadel-login>, <zitadel-logout> and <zitadel-session> in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";

export { default as ZitadelLogin } from "./components/ZitadelLogin.js";
export { default as ZitadelLogout } from "./components/ZitadelLogout.js";
export { default as ZitadelSession } from "./components/ZitadelSession.js";
export { default as ZitadelSignedIn } from "./components/ZitadelSignedIn.js";
export { default as ZitadelSignedOut } from "./components/ZitadelSignedOut.js";
export { zitadel } from "./plugin.js";
export { configureZitadel, getApi, getZitadelConfig } from "@zitadel/sdk-core/config";
export { sessionStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelClientSession,
  ZitadelSessionError,
  ZitadelSessionErrorCode,
  ZitadelSessionSnapshot,
  ZitadelSessionStatus,
  ZitadelSessionStore,
} from "@zitadel/sdk-core/session";

/*
 * The session actions. Reading the session is a hook; signing in and signing out are plain
 * functions that run in the browser only.
 */
export { onSignedIn, onSignedOut, signIn, signOut } from "@zitadel/sdk-core/session";
export type { ZitadelSignInOptions, ZitadelSignOutOptions } from "@zitadel/sdk-core/session";

/*
 * The route guards. They read the session in the browser and decide what the router shows.
 */
export { signedIn, signedOut } from "./router/guards.js";
export type { ZitadelSignedInOptions, ZitadelSignedOutOptions } from "@zitadel/sdk-core/session";

export { useSession } from "./hooks/session.js";
export type { ZitadelSessionResult } from "./hooks/types.js";
export { useUser } from "./hooks/user.js";
export {
  useMyProfile,
  useMyUserSchema,
  useMySessionDetails,
  useMySessions,
  useMyPasskeys,
  useMyIdentityLinks,
  useMyConsents,
  useMyPasswordState,
  useMyAccessTokens,
  useMyTeams,
} from "./hooks/me.js";
export type { ZitadelUserResult } from "./hooks/types.js";
export { userStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-core/session";
export type { ZitadelConfig, ZitadelProject } from "@zitadel/sdk-core/config";
export type {
  ZitadelFlowPurpose,
  ZitadelFlowStep,
  ZitadelFlowBehavior,
  ZitadelFlowCompleteDetail,
  ZitadelFlowErrorDetail,
  ZitadelFlowInputDetail,
  ZitadelFlowRedirectDetail,
  ZitadelFlowStepDetail,
  ZitadelLoginProps,
  ZitadelLogoutProps,
  ZitadelSessionProps,
  ZitadelSignoutDetail,
  ZitadelSessionErrorDetail,
} from "./types.js";

/*
 * Re-exported so scaffolded apps can wire the business copy overlay without a
 * direct @zitadel/components dependency (strict package managers reject those).
 */
export { businessLocales } from "@zitadel/components";
