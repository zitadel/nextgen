/**
 * The Solid widget components of `@zitadel/sdk-solid-start`, for routes and components.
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
 * `@zitadel/sdk-solid`, which this entry re-exports by name. The re-export exists so that an app
 * imports everything Zitadel adds to SolidStart from one package: the middleware from
 * the server entry, the browser configuration from the client entry and the widgets from this one.
 * If the widgets ever move to another package, only this file changes and an app's imports stay as
 * they are.
 *
 * The widget module registers custom elements when it is imported, so load it in the browser only,
 * with SolidStart's `clientOnly` as the scaffolded routes do, and never import it at module scope
 * on the server. Call {@link configureZitadel} before the widgets mount, or pass a project handle
 * to each one.
 *
 * This entry is separate from the server entry on purpose. The server entry has to load on edge
 * runtimes and must not pull the widget package, and its custom-element registration, into a
 * server bundle.
 *
 * @example
 * ```tsx
 * import { ZitadelLogin, configureZitadel } from "@zitadel/sdk-solid-start/components";
 *
 * const project = configureZitadel({ projectId: "…" });
 *
 * export default function Login() {
 *   return <ZitadelLogin project={project} />;
 * }
 * ```
 *
 * @module
 */

export {
  businessLocales,
  ZitadelMyPassword,
  ZitadelMyAccounts,
  ZitadelMyApps,
  ZitadelMyPasskeys,
  ZitadelMyDeletion,
  configureZitadel,
  ZitadelMyDetails,
  ZitadelMySessions,
  ZitadelMyProfile,
  ZitadelLogin,
  ZitadelLogout,
  ZitadelSession,
} from "@zitadel/sdk-solid";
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
  ZitadelSessionErrorDetail,
  ZitadelProfileUpdateDetail,
} from "@zitadel/sdk-solid";

/**
 * The session read of `@zitadel/sdk-solid`, re-exported by name: the hook that tells a component whether someone is
 * signed in, and who, plus the helpers and types that go with it. They read the session in the browser only.
 *
 * @example
 * ```tsx
 * import { useSession } from "@zitadel/sdk-solid-start/components";
 * ```
 */
export { sessionStore, useSession } from "@zitadel/sdk-solid";
export type {
  ZitadelClientSession,
  ZitadelSessionError,
  ZitadelSessionErrorCode,
  ZitadelSessionResult,
  ZitadelSessionSnapshot,
  ZitadelSessionStatus,
  ZitadelSessionStore,
} from "@zitadel/sdk-solid";

/**
 * The signed-in user read of `@zitadel/sdk-solid`, re-exported by name: the hook that returns the user for a component, and
 * the shared store it reads from. Browser only, like the session read.
 *
 * @example
 * ```ts
 * import { useUser } from "@zitadel/sdk-solid-start/components";
 * ```
 */
export { useUser, userStore } from "@zitadel/sdk-solid";
export type {
  ZitadelUserResult,
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-solid";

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
} from "@zitadel/sdk-solid";
