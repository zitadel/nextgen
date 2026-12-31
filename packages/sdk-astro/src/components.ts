/**
 * The browser entry of `@zitadel/sdk-astro`, for a page `<script>` or a client island.
 *
 * Importing this entry registers the `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>`
 * custom elements, so an `.astro` page uses them as plain tags. Astro has no component lifecycle
 * that a hook could attach to, so this SDK has no `useSession` or `useMyProfile`. The session is
 * read from {@link sessionStore} and {@link userStore} instead, which are shared stores: every
 * `<script>` and island on the page that reads one reads the same state, and a sign-in or sign-out
 * in one place shows in all of them. On the server, a page reads the session with `getAuth` and
 * `getMe` from `@zitadel/sdk-astro/server`.
 *
 * Call {@link configureZitadel} before the elements connect, or give each element a `project`.
 * This entry is separate from the server entry on purpose. The server entry has to load on edge
 * runtimes and must not pull the widget package, and its custom-element registration, into a
 * server bundle.
 *
 * @example
 * ```html
 * <zitadel-login id="login"></zitadel-login>
 *
 * <script>
 *   import { configureZitadel } from "@zitadel/sdk-astro/components";
 *
 *   const project = configureZitadel({ projectId: "…" });
 *   document.querySelector("zitadel-login").project = project;
 * </script>
 * ```
 *
 * @module
 */

/*
 * Registers <zitadel-login>, <zitadel-logout> and <zitadel-session> in the browser.
 * The edge build of the components package has no elements, so this does nothing there.
 */
import "@zitadel/components";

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
  ZitadelLoginProps,
  ZitadelLogoutProps,
  ZitadelSessionProps,
  ZitadelSignoutDetail,
  ZitadelSessionErrorDetail,
} from "@zitadel/sdk-core/types";

/**
 * The shared session read, re-exported by name. It reads the session in the browser only.
 *
 * @example
 * ```ts
 * import { sessionStore } from "@zitadel/sdk-astro/components";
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
