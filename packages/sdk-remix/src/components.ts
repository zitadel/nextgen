/**
 * The browser entry of `@zitadel/sdk-remix`, for the client side of a Remix app.
 *
 * Importing this entry registers the `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>`
 * custom elements, so a component renders them as plain tags. Outside a component, the session is read
 * from {@link sessionStore} and {@link userStore}. Those are shared stores: every component on the page
 * that reads one reads the same state, and a sign-in or sign-out in one place shows in all of them.
 * Inside a component, the hooks from the package root take the component handle as their first
 * argument. On the server, a route reads the session with `getAuth` and `getMe` from
 * `@zitadel/sdk-remix/server`.
 *
 * Call {@link configureZitadel} before the elements connect, or give each element a `project`.
 * This entry is separate from the server entry on purpose. The server entry has to load on edge
 * runtimes and must not pull the widget package, and its custom-element registration, into a
 * server bundle.
 *
 * @example
 * ```tsx
 * import "@zitadel/sdk-remix/components";
 *
 * export function SignIn({ projectId }: { projectId: string }) {
 *   return (
 *     <zitadel-login
 *       project-id={projectId}
 *       proxy-path="/__nextgen"
 *       purpose="login"
 *       post-sign-in-url="/profile"
 *     ></zitadel-login>
 *   );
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
export { signIn, signOut } from "@zitadel/sdk-core/session";
export type { ZitadelSignInOptions, ZitadelSignOutOptions } from "@zitadel/sdk-core/session";

/**
 * The shared signed-in user read, re-exported by name.
 *
 * It reads the signed-in user in the browser only, like the session read. Use it in a component
 * that shows the user's name or avatar; the server reads the same user with `getMe`.
 */
export { userStore } from "@zitadel/sdk-core/session";
export type { ZitadelUserSnapshot, ZitadelUserStore } from "@zitadel/sdk-core/session";
