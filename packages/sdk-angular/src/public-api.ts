/*
 * Registers <zitadel-login>, <zitadel-logout>, <zitadel-session> and the <zitadel-my-*> account
 * widgets in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";

export { ZitadelLogin } from "./lib/zitadel-login.component.js";
export { ZitadelLogout } from "./lib/zitadel-logout.component.js";
export { ZitadelMyDetails } from "./lib/zitadel-my-details.component.js";
export { ZitadelMyPassword } from "./lib/zitadel-my-password.component.js";
export { ZitadelMyAccounts } from "./lib/zitadel-my-accounts.component.js";
export { ZitadelMyApps } from "./lib/zitadel-my-apps.component.js";
export { ZitadelMyPasskeys } from "./lib/zitadel-my-passkeys.component.js";
export { ZitadelMyDeletion } from "./lib/zitadel-my-deletion.component.js";
export { ZitadelMySessions } from "./lib/zitadel-my-sessions.component.js";
export { ZitadelMyProfile } from "./lib/zitadel-my-profile.component.js";
export { ZitadelSession } from "./lib/zitadel-session.component.js";
export { ZitadelSignedIn } from "./lib/zitadel-signed-in.directive.js";
export { ZitadelSignedOut } from "./lib/zitadel-signed-out.directive.js";
export { sessionStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelClientSession,
  ZitadelSessionError,
  ZitadelSessionErrorCode,
  ZitadelSessionSnapshot,
  ZitadelSessionStatus,
  ZitadelSessionStore,
} from "@zitadel/sdk-core/session";
export { ZITADEL_SESSION_STORE } from "./lib/session-store.token.js";
export { ZitadelSessionService } from "./lib/zitadel-session.service.js";
export { ZitadelUserService } from "./lib/zitadel-user.service.js";

/*
 * The session actions. Reading the session is a hook; signing in and signing out are plain
 * functions that run in the browser only.
 */
export { signIn, signOut } from "@zitadel/sdk-core/session";
export type { ZitadelSignInOptions, ZitadelSignOutOptions } from "@zitadel/sdk-core/session";
export { injectSession } from "./lib/hooks/inject-session.js";
export type { ZitadelSessionResult } from "./lib/hooks/types.js";
export { injectUser } from "./lib/hooks/inject-user.js";
export {
  injectMyProfile,
  injectMyUserSchema,
  injectMySessionDetails,
  injectMySessions,
  injectMyPasskeys,
  injectMyIdentityLinks,
  injectMyConsents,
  injectMyPasswordState,
  injectMyAccessTokens,
  injectMyTeams,
} from "./lib/hooks/me.js";
export type { ZitadelUserResult } from "./lib/hooks/types.js";
export { userStore } from "@zitadel/sdk-core/session";
export type {
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-core/session";
export type {
  ZitadelLoginProps,
  ZitadelLogoutProps,
  ZitadelMyPasswordProps,
  ZitadelMyAccountsProps,
  ZitadelMyAppsProps,
  ZitadelMyPasskeysProps,
  ZitadelMyDeletionProps,
  ZitadelMyDetailsProps,
  ZitadelMySessionsProps,
  ZitadelMyProfileProps,
  ZitadelSessionProps,
} from "./lib/types.js";
export { provideZitadel } from "./lib/provide-zitadel.js";
export { configureZitadel, getApi, getZitadelConfig } from "@zitadel/sdk-core/config";
export type { ZitadelConfig, ZitadelProject } from "@zitadel/sdk-core/config";
// The shared SPA widget types, named one by one so the public surface is a
// deliberate list and core's internals (widget tags, standard-attribute
// helpers, event-name constants) never leak through.
export type {
  ZitadelFlowPurpose,
  ZitadelFlowStep,
  ZitadelFlowBehavior,
  ZitadelFlowCompleteDetail,
  ZitadelFlowErrorDetail,
  ZitadelFlowInputDetail,
  ZitadelFlowRedirectDetail,
  ZitadelFlowStepDetail,
  ZitadelSignoutDetail,
  ZitadelSessionErrorDetail,
  ZitadelProfileUpdateDetail,
} from "@zitadel/sdk-core/types";

/*
 * Re-exported so scaffolded apps can wire the business copy overlay without a
 * direct @zitadel/components dependency (strict package managers reject those).
 */
export { businessLocales } from "@zitadel/components";
