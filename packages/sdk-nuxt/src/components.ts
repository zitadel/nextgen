/**
 * The Vue widget components of `@zitadel/sdk-nuxt`, for pages, layouts and components.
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
 * `@zitadel/sdk-vue`, which this entry re-exports by name. The re-export exists so that an app
 * imports everything Zitadel adds to Nuxt from one package: the server middleware from
 * the server entry, the browser configuration from the client entry and the typed widgets from this
 * one. An app that prefers the raw custom elements can keep using them, because the Nuxt module
 * still registers them. If the widgets ever move to another package, only this file changes and an
 * app's imports stay as they are.
 *
 * The sign-in form is drawn in the browser. Call {@link configureZitadel} before the widgets mount,
 * or pass a project handle to each one.
 *
 * @example
 * ```html
 * <script setup lang="ts">
 * import { ZitadelLogin, configureZitadel } from "@zitadel/sdk-nuxt/components";
 *
 * const project = configureZitadel({ projectId: "…" });
 * </script>
 *
 * <template>
 *   <ZitadelLogin :project="project" />
 * </template>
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
} from "@zitadel/sdk-vue";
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
} from "@zitadel/sdk-vue";

/**
 * The session read of `@zitadel/sdk-vue`, re-exported by name: the hook that tells a component whether someone is
 * signed in, and who, plus the helpers and types that go with it. They read the session in the browser only.
 *
 * @example
 * ```tsx
 * import { useSession } from "@zitadel/sdk-nuxt/components";
 * ```
 */
export { sessionStore, useSession } from "@zitadel/sdk-vue";
export type {
  ZitadelClientSession,
  ZitadelSessionError,
  ZitadelSessionErrorCode,
  ZitadelSessionResult,
  ZitadelSessionSnapshot,
  ZitadelSessionStatus,
  ZitadelSessionStore,
} from "@zitadel/sdk-vue";

/**
 * The signed-in user read of `@zitadel/sdk-vue`, re-exported by name: the hook that returns the user for a component, and
 * the shared store it reads from. Browser only, like the session read.
 *
 * @example
 * ```ts
 * import { useUser } from "@zitadel/sdk-nuxt/components";
 * ```
 */
export { useUser, userStore } from "@zitadel/sdk-vue";
export type {
  ZitadelUserResult,
  ZitadelUserSnapshot,
  ZitadelUserStore,
} from "@zitadel/sdk-vue";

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
} from "@zitadel/sdk-vue";
