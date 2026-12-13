"use client";

/**
 * The React widget components of `@zitadel/sdk-next`, for Client Components.
 *
 * {@link ZitadelLogin}, {@link ZitadelLogout}, {@link ZitadelSession}, {@link ZitadelMyProfile} and {@link ZitadelMyDetails} wrap the
 * `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`, `<zitadel-my-profile>` and `<zitadel-my-details>`
 * {@link ZitadelLogin}, {@link ZitadelLogout}, {@link ZitadelSession}, {@link ZitadelMyProfile} and {@link ZitadelMyPassword} wrap the
 * `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`, `<zitadel-my-profile>` and `<zitadel-my-password>`
 * {@link ZitadelLogin}, {@link ZitadelLogout}, {@link ZitadelSession}, {@link ZitadelMyProfile} and {@link ZitadelMyAccounts}, {@link ZitadelMyPasskeys}, {@link ZitadelMyDeletion} and {@link ZitadelMyApps} wrap the
 * `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`, `<zitadel-my-profile>` and `<zitadel-my-accounts>`, `<zitadel-my-passkeys>`, `<zitadel-my-deletion>` and `<zitadel-my-apps>`
 * {@link ZitadelLogin}, {@link ZitadelLogout}, {@link ZitadelSession}, {@link ZitadelMyProfile} and {@link ZitadelMySessions} wrap the
 * `<zitadel-login>`, `<zitadel-logout>`, `<zitadel-session>`, `<zitadel-my-profile>` and `<zitadel-my-sessions>`
 * custom elements. Use them instead
 * of the raw elements in Next.js apps. The wrappers set the object-valued `project` and `locales`
 * as DOM properties on React 18 and React 19, including after a server-rendered hydration. The raw
 * elements lose those values during hydration on React 19, and React 18 writes them as
 * `[object Object]` attributes, so the widget would start without its project.
 *
 * The wrappers are created once when the module loads, not at render time, and they come from
 * `@zitadel/sdk-react`. What the server renders is the element tag and its plain attributes. The
 * sign-in form itself is drawn only in the browser. A project handle that carries a publishable
 * key cannot be written as attributes, so the wrapper renders nothing on the server and creates
 * the element after mount. To skip server markup for the widget altogether, import it behind
 * `next/dynamic` with `ssr: false`. Call {@link configureZitadel} in the same client boundary
 * before the widgets mount.
 *
 * The file starts with `"use client"` so the entry is a client module. Keep that directive on the
 * first line of the file: a directive anywhere else is ignored and the entry stops being a client
 * boundary.
 *
 * @example
 * ```tsx
 * "use client";
 * import { ZitadelLogin } from "@zitadel/sdk-next/components";
 *
 * export function LoginWidget() {
 *   return <ZitadelLogin />;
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
} from "@zitadel/sdk-react";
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
} from "@zitadel/sdk-react";

/**
 * The session read of `@zitadel/sdk-react`, re-exported by name: the hook that tells a component whether someone is
 * signed in, and who, plus the helpers and types that go with it. They read the session in the browser only.
 *
 * They read the project of `configureZitadel()` only, never `NEXT_PUBLIC_ZITADEL_PROJECT_ID` by
 * themselves: pass that variable to `configureZitadel()` in a client module, or the hook answers
 * `error` with the code `session.no_project`.
 *
 * @example
 * ```tsx
 * import { configureZitadel, useSession } from "@zitadel/sdk-next/components";
 *
 * configureZitadel({ projectId: process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID ?? "" });
 * ```
 */
export { sessionStore, useSession } from "@zitadel/sdk-react";
export type {
  ZitadelClientSession,
  ZitadelSessionError,
  ZitadelSessionErrorCode,
  ZitadelSessionResult,
  ZitadelSessionSnapshot,
  ZitadelSessionStatus,
  ZitadelSessionStore,
} from "@zitadel/sdk-react";

/**
 * The signed-in user read of `@zitadel/sdk-react`, re-exported by name: the hook that returns the user for a component, and
 * the shared store it reads from. Browser only, like the session read.
 *
 * @example
 * ```ts
 * import { useUser } from "@zitadel/sdk-next/components";
 * ```
 */
export { useUser, userStore } from "@zitadel/sdk-react";
export type {
  ZitadelUserResult,
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-react";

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
} from "@zitadel/sdk-react";
