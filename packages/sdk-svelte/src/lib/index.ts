/*
 * Registers <zitadel-login>, <zitadel-logout>, <zitadel-session> and the <zitadel-my-*> account
 * widgets in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";

export { default as ZitadelMyDetails } from "./ZitadelMyDetails.svelte";
export { default as ZitadelMyPassword } from "./ZitadelMyPassword.svelte";
export { default as ZitadelMyAccounts } from "./ZitadelMyAccounts.svelte";
export { default as ZitadelMyApps } from "./ZitadelMyApps.svelte";
export { default as ZitadelMyPasskeys } from "./ZitadelMyPasskeys.svelte";
export { default as ZitadelMyDeletion } from "./ZitadelMyDeletion.svelte";
export { default as ZitadelMySessions } from "./ZitadelMySessions.svelte";
export { default as ZitadelMyProfile } from "./ZitadelMyProfile.svelte";
export { default as ZitadelLogin } from "./ZitadelLogin.svelte";
export { default as ZitadelLogout } from "./ZitadelLogout.svelte";
export { default as ZitadelSession } from "./ZitadelSession.svelte";
export { default as ZitadelSignedIn } from "./ZitadelSignedIn.svelte";
export { default as ZitadelSignedOut } from "./ZitadelSignedOut.svelte";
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

/*
 * The session actions. Reading the session is a hook; signing in and signing out are plain
 * functions that run in the browser only.
 */
export { signIn, signOut } from "@zitadel/sdk-core/session";
export type { ZitadelSignInOptions, ZitadelSignOutOptions } from "@zitadel/sdk-core/session";
export { useSession } from "./hooks/session.js";
export type { ZitadelSessionResult } from "./hooks/types.js";
export { useUser } from "./hooks/user.js";
export type { ZitadelUserResult } from "./hooks/types.js";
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
