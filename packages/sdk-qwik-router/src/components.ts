/**
 * The Qwik widget components of `@zitadel/sdk-qwik-router`, for routes and layouts.
 *
 * {@link ZitadelLogin}, {@link ZitadelLogout}, {@link ZitadelSession}, {@link ZitadelMyProfile} and {@link ZitadelMyDetails} wrap the
 * `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`, `<zitadel-my-profile>` and `<zitadel-my-details>`
 * {@link ZitadelLogin}, {@link ZitadelLogout}, {@link ZitadelSession}, {@link ZitadelMyProfile} and {@link ZitadelMyPassword} wrap the
 * `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`, `<zitadel-my-profile>` and `<zitadel-my-password>`
 * {@link ZitadelLogin}, {@link ZitadelLogout}, {@link ZitadelSession}, {@link ZitadelMyProfile} and {@link ZitadelMyAccounts}, {@link ZitadelMyPasskeys}, {@link ZitadelMyDeletion} and {@link ZitadelMyApps} wrap the
 * `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`, `<zitadel-my-profile>` and `<zitadel-my-accounts>`, `<zitadel-my-passkeys>`, `<zitadel-my-deletion>` and `<zitadel-my-apps>`
 * {@link ZitadelLogin}, {@link ZitadelLogout}, {@link ZitadelSession}, {@link ZitadelMyProfile} and {@link ZitadelMySessions} wrap the
 * `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`, `<zitadel-my-profile>` and `<zitadel-my-sessions>`
 * custom elements. They come from
 * `@zitadel/sdk-qwik`, which this entry re-exports by name. The re-export exists so that an app
 * imports everything Zitadel adds to Qwik Router from one package: the `onRequest`
 * hook from the server entry, the browser configuration from the client entry and the widgets from
 * this one. If the widgets ever move to another package, only this file changes and an app's
 * imports stay as they are.
 *
 * {@link useSession} reads whether a user is signed in for your own UI, and {@link sessionStore}
 * reads the same session outside components.
 *
 * The sign-in form is drawn in the browser. Call {@link configureZitadel} before the widgets mount,
 * or pass a project handle to each one.
 *
 * This entry is separate from the server entry on purpose. The server entry has to load on edge
 * runtimes and must not pull the widget package, and its custom-element registration, into a
 * server bundle.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { ZitadelLogin, configureZitadel } from "@zitadel/sdk-qwik-router/components";
 *
 * const project = configureZitadel({ projectId: "…" });
 *
 * export default component$(() => <ZitadelLogin project={project} />);
 * ```
 *
 * @module
 */

export {
  businessLocales,
  configureZitadel,
  sessionStore,
  ZitadelMyPassword,
  ZitadelMyAccounts,
  ZitadelMyApps,
  ZitadelMyPasskeys,
  ZitadelMyDeletion,
  useSession,
  ZitadelMyDetails,
  ZitadelMySessions,
  ZitadelMyProfile,
  ZitadelLogin,
  ZitadelLogout,
  ZitadelSession,
} from "@zitadel/sdk-qwik";
export type {
  ZitadelFlowPurpose,
  ZitadelFlowStep,
  ZitadelFlowBehavior,
  ZitadelFlowCompleteDetail,
  ZitadelFlowErrorDetail,
  ZitadelFlowInputDetail,
  ZitadelMyPasswordProps,
  ZitadelMyAccountsProps,
  ZitadelMyAppsProps,
  ZitadelMyPasskeysProps,
  ZitadelMyDeletionProps,
  ZitadelFlowRedirectDetail,
  ZitadelFlowStepDetail,
  ZitadelMyDetailsProps,
  ZitadelMySessionsProps,
  ZitadelMyProfileProps,
  ZitadelLoginProps,
  ZitadelLogoutProps,
  ZitadelSessionProps,
  ZitadelSignoutDetail,
  ZitadelClientSession,
  ZitadelSessionError,
  ZitadelSessionErrorCode,
  ZitadelSessionResult,
  ZitadelSessionSnapshot,
  ZitadelSessionStatus,
  ZitadelSessionStore,
  ZitadelSessionErrorDetail,
  ZitadelProfileUpdateDetail,
} from "@zitadel/sdk-qwik";

/**
 * The signed-in user read of `@zitadel/sdk-qwik`, re-exported by name: the hook that returns the user for a component, and
 * the shared store it reads from. Browser only, like the session read.
 *
 * @example
 * ```ts
 * import { useUser } from "@zitadel/sdk-qwik-router/components";
 * ```
 */
export { useUser, userStore } from "@zitadel/sdk-qwik";
export type {
  ZitadelUserResult,
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-qwik";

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
  useMyProjects,
} from "@zitadel/sdk-qwik";
