import type {
  ZitadelLoginConfig,
  ZitadelLoginHandlers,
  ZitadelLogoutConfig,
  ZitadelLogoutHandlers,
  ZitadelMyConfig,
  ZitadelMyHandlers,
  ZitadelSessionConfig,
  ZitadelSessionHandlers,
} from "@zitadel/sdk-core/types";

/**
 * The inputs of the {@link ZitadelLogin} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-login>` widget that every SDK of the package family
 * shares, plus the same `onFlowStep`, `onFlowInput`, `onFlowComplete`, `onFlowRedirect` and
 * `onFlowError` callback props the other SDKs take. Every one of them is a signal input of the
 * component, callbacks included, so the type describes exactly what you bind on the component tag.
 * The callbacks are inputs rather than outputs because the component forwards what a callback
 * returns to the event detail's `waitUntil`, which an output cannot capture. A unit test fails
 * when the signal inputs of the component and the keys of this type differ.
 *
 * Use it to type a value that you spread onto several tags or pass between components, handlers
 * included: bind one with `[onFlowComplete]="options.onFlowComplete"` in the template.
 *
 * @example
 * ```ts
 * import { Component } from "@angular/core";
 * import { ZitadelLogin, type ZitadelLoginProps } from "@zitadel/sdk-angular";
 *
 * @Component({
 *   standalone: true,
 *   imports: [ZitadelLogin],
 *   template: `<zitadel-auth-login
 *     [project]="options.project"
 *     [variant]="options.variant"
 *     [onFlowComplete]="onComplete"
 *   />`,
 * })
 * export class LoginPage {
 *   readonly options: ZitadelLoginProps = { variant: "page", theme: "light" };
 *   readonly onComplete = async (): Promise<void> => {
 *     await this.session.refresh();
 *   };
 * }
 * ```
 */
export type ZitadelLoginProps = ZitadelLoginConfig & ZitadelLoginHandlers;

/**
 * The inputs of the {@link ZitadelLogout} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-logout>` widget that every SDK of the package family
 * shares, plus the same `onSignout` callback prop the other SDKs take. Both are signal inputs of
 * the component, so the type describes exactly what you bind on the component tag. The callback is
 * an input rather than an output because the component forwards what it returns to the
 * `zitadel-signout` detail's `waitUntil`, which an output cannot capture. A unit test fails when
 * the signal inputs of the component and the keys of this type differ.
 *
 * Use it to type a value that you pass between components, the handler included: bind it with
 * `[onSignout]="options.onSignout"` in the template.
 *
 * @example
 * ```ts
 * import { Component } from "@angular/core";
 * import { ZitadelLogout, type ZitadelLogoutProps } from "@zitadel/sdk-angular";
 *
 * @Component({
 *   standalone: true,
 *   imports: [ZitadelLogout],
 *   template: `<zitadel-auth-logout
 *     [postSignOutUrl]="options.postSignOutUrl"
 *     [onSignout]="options.onSignout"
 *   />`,
 * })
 * export class Header {
 *   readonly options: ZitadelLogoutProps = {
 *     postSignOutUrl: "/login",
 *     onSignout: () => this.store.clear(),
 *   };
 * }
 * ```
 */
export type ZitadelLogoutProps = ZitadelLogoutConfig & ZitadelLogoutHandlers;

/**
 * The inputs of the {@link ZitadelSession} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-session>` widget that every SDK of the package family
 * shares, plus the same `onSignout` callback prop the other SDKs take. Both are signal inputs of
 * the component, so the type describes exactly what you bind on the component tag. The callback is
 * an input rather than an output because the component forwards what it returns to the
 * `zitadel-signout` detail's `waitUntil`, which an output cannot capture. A unit test fails when
 * the signal inputs of the component and the keys of this type differ.
 *
 * Use it to type a value that you pass between components, the handler included: bind it with
 * `[onSignout]="options.onSignout"` in the template.
 *
 * @example
 * ```ts
 * import { Component } from "@angular/core";
 * import { ZitadelSession, type ZitadelSessionProps } from "@zitadel/sdk-angular";
 *
 * @Component({
 *   standalone: true,
 *   imports: [ZitadelSession],
 *   template: `<zitadel-auth-session
 *     [heading]="options.heading"
 *     [onSignout]="options.onSignout"
 *   />`,
 * })
 * export class Account {
 *   readonly options: ZitadelSessionProps = {
 *     heading: "Current account",
 *     onSignout: () => this.store.clear(),
 *   };
 * }
 * ```
 */
export type ZitadelSessionProps = ZitadelSessionConfig & ZitadelSessionHandlers;

/**
 * The inputs of the {@link ZitadelMyProfile} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-my-profile>` widget that every SDK of the package family
 * shares, plus the same `onSignout`, `onSessionError` and `onProfileUpdate` callback props the other
 * SDKs take. A unit test fails when the signal inputs of the component and the keys of this type
 * differ.
 *
 * @example
 * ```ts
 * import type { ZitadelMyProfileProps } from "@zitadel/sdk-angular";
 *
 * const options: ZitadelMyProfileProps = { variant: "page" };
 * ```
 */
export type ZitadelMyProfileProps = ZitadelMyConfig & ZitadelMyHandlers;

/**
 * The inputs of the {@link ZitadelMyDetails} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-my-details>` element, which is the same as that of the
 * page, and the callbacks the element fires.
 *
 * @example
 * ```ts
 * import type { ZitadelMyDetailsProps } from "@zitadel/sdk-angular";
 *
 * const options: ZitadelMyDetailsProps = { variant: "page" };
 * ```
 */
export type ZitadelMyDetailsProps = ZitadelMyConfig & ZitadelMyHandlers;

/**
 * The inputs of the {@link ZitadelMyPassword} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-my-password>` element, which is the same as that of the
 * page, and the callbacks the element fires.
 *
 * @example
 * ```ts
 * import type { ZitadelMyPasswordProps } from "@zitadel/sdk-angular";
 *
 * const options: ZitadelMyPasswordProps = { variant: "page" };
 * ```
 */
export type ZitadelMyPasswordProps = ZitadelMyConfig & ZitadelMyHandlers;

/**
 * The inputs of the {@link ZitadelMyAccounts} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-my-accounts>` element, which is the same as that of the
 * page, and the callbacks the element fires.
 *
 * @example
 * ```ts
 * import type { ZitadelMyAccountsProps } from "@zitadel/sdk-angular";
 *
 * const options: ZitadelMyAccountsProps = { variant: "page" };
 * ```
 */
export type ZitadelMyAccountsProps = ZitadelMyConfig & ZitadelMyHandlers;

/**
 * The inputs of the {@link ZitadelMyApps} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-my-apps>` element, which is the same as that of the
 * page, and the callbacks the element fires.
 *
 * @example
 * ```ts
 * import type { ZitadelMyAppsProps } from "@zitadel/sdk-angular";
 *
 * const options: ZitadelMyAppsProps = { variant: "page" };
 * ```
 */
export type ZitadelMyAppsProps = ZitadelMyConfig & ZitadelMyHandlers;

/**
 * The inputs of the {@link ZitadelMyPasskeys} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-my-passkeys>` element, which is the same as that of the
 * page, and the callbacks the element fires.
 *
 * @example
 * ```ts
 * import type { ZitadelMyPasskeysProps } from "@zitadel/sdk-angular";
 *
 * const options: ZitadelMyPasskeysProps = { variant: "page" };
 * ```
 */
export type ZitadelMyPasskeysProps = ZitadelMyConfig & ZitadelMyHandlers;

/**
 * The inputs of the {@link ZitadelMyDeletion} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-my-deletion>` element, which is the same as that of the
 * page, and the callbacks the element fires.
 *
 * @example
 * ```ts
 * import type { ZitadelMyDeletionProps } from "@zitadel/sdk-angular";
 *
 * const options: ZitadelMyDeletionProps = { variant: "page" };
 * ```
 */
export type ZitadelMyDeletionProps = ZitadelMyConfig & ZitadelMyHandlers;

/**
 * The inputs of the {@link ZitadelMySessions} component, spelled as the shared widget configuration.
 *
 * It is the configuration of the `<zitadel-my-sessions>` element, which is the same as that of the
 * page, and the callbacks the element fires.
 *
 * @example
 * ```ts
 * import type { ZitadelMySessionsProps } from "@zitadel/sdk-angular";
 *
 * const options: ZitadelMySessionsProps = { variant: "page" };
 * ```
 */
export type ZitadelMySessionsProps = ZitadelMyConfig & ZitadelMyHandlers;
