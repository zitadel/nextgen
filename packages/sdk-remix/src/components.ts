/**
 * The browser entry of `@zitadel/sdk-remix`: the widget components and the reads of the session.
 *
 * {@link ZitadelLogin}, {@link ZitadelLogout} and {@link ZitadelSession} wrap the
 * `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>` custom elements, and
 * {@link ZitadelSignedIn} and {@link ZitadelSignedOut} show content by session. Importing this entry
 * registers the elements. Inside a component, the hooks take the component handle as their first
 * argument. On the server, a route reads the session with `getAuth` and `getMe` from
 * `@zitadel/sdk-remix/server`.
 *
 * Call {@link configureZitadel} before the widgets connect, or pass a project handle to each one.
 * This entry is separate from the server entry on purpose. The server entry has to load on edge
 * runtimes and must not pull the widget package, and its custom-element registration, into a
 * server bundle.
 *
 * @example
 * ```tsx
 * import { ZitadelLogin } from "@zitadel/sdk-remix/components";
 *
 * export function SignIn() {
 *   return () => <ZitadelLogin purpose="login" postSignInUrl="/profile" />;
 * }
 * ```
 *
 * @module
 */

/*
 * Registers <zitadel-login>, <zitadel-logout> and <zitadel-session> in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";

export {
  ZitadelLogin,
  ZitadelLogout,
  ZitadelSession,
  ZitadelSignedIn,
  ZitadelSignedOut,
} from "./widgets.js";
export type {
  ZitadelLoginProps,
  ZitadelLogoutProps,
  ZitadelSessionProps,
} from "./widgets.js";

/*
 * The hooks, re-exported so a component imports everything from one place, as in the other SDKs.
 */
export { useSession } from "./hooks/session.js";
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
export type { ZitadelRemixHandle, ZitadelSessionResult, ZitadelUserResult } from "./hooks/types.js";

/*
 * Re-exported so scaffolded apps can wire the business copy overlay without a
 * direct @zitadel/components dependency (strict package managers reject those).
 */
export { businessLocales } from "@zitadel/components";
export { configureZitadel } from "@zitadel/sdk-core/config";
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
} from "@zitadel/sdk-core/types";

/**
 * The shared session read, re-exported by name. It reads the session in the browser only.
 *
 * @example
 * ```ts
 * import { sessionStore } from "@zitadel/sdk-remix/components";
 *
 * sessionStore().subscribe((snapshot) => {
 *   document.querySelector("#who")!.textContent = snapshot.session?.display ?? "";
 * });
 * ```
 */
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
 * The session actions. Signing in and signing out are plain functions that run in the browser only.
 */
export { onSignedIn, onSignedOut, signIn, signOut } from "@zitadel/sdk-core/session";
export type { ZitadelSignInOptions, ZitadelSignOutOptions } from "@zitadel/sdk-core/session";

/**
 * The shared signed-in user read, re-exported by name. Browser only, like the session read.
 */
export { userStore } from "@zitadel/sdk-core/session";
export type { ZitadelUserSnapshot, ZitadelUserStore } from "@zitadel/sdk-core/session";
