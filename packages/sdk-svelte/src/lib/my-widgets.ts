import type { ZitadelMyEventMap } from "@zitadel/sdk-core/types";
import { widgetTags, ZITADEL_MY_EVENTS, type ZitadelWidgetTag } from "@zitadel/sdk-core/types";

/**
 * What one `<zitadel-my-*>` wrapper is made of.
 *
 * @example
 * ```ts
 * const entry: MyWidgetEntry = MY_PROFILE;
 * ```
 */
export interface MyWidgetEntry {
  /**
   * The custom element the wrapper renders.
   */
  readonly tag: ZitadelWidgetTag;
  /**
   * The string props the element has defaults for: assigned only when given in the browser, and
   * written as attributes on the server.
   */
  readonly attributes: readonly ("variant" | "theme" | "lang")[];
  /**
   * The element events the wrapper forwards to its callback props.
   */
  readonly events: readonly (keyof ZitadelMyEventMap)[];
}

/**
 * The entry of the account page.
 *
 * @example
 * ```ts
 * MY_PROFILE.tag;
 * ```
 */
export const MY_PROFILE: MyWidgetEntry = {
  tag: widgetTags.myProfile,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the details element, the signed-in user's own attributes.
 *
 * @example
 * ```ts
 * MY_DETAILS.tag;
 * ```
 */
export const MY_DETAILS: MyWidgetEntry = {
  tag: widgetTags.myDetails,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the sessions element, the places the signed-in user is signed in.
 *
 * @example
 * ```ts
 * MY_SESSIONS.tag;
 * ```
 */
export const MY_SESSIONS: MyWidgetEntry = {
  tag: widgetTags.mySessions,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the password element, which changes the password of the signed-in user.
 *
 * @example
 * ```ts
 * MY_PASSWORD.tag;
 * ```
 */
export const MY_PASSWORD: MyWidgetEntry = {
  tag: widgetTags.myPassword,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the accounts element, which lists and unlinks the linked accounts of the signed-in user.
 *
 * @example
 * ```ts
 * MY_ACCOUNTS.tag;
 * ```
 */
export const MY_ACCOUNTS: MyWidgetEntry = {
  tag: widgetTags.myAccounts,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the apps element, which lists the connected apps of the signed-in user and revokes them.
 *
 * @example
 * ```ts
 * MY_APPS.tag;
 * ```
 */
export const MY_APPS: MyWidgetEntry = {
  tag: widgetTags.myApps,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the passkeys element, which lists the passkeys of the signed-in user and adds or removes them.
 *
 * @example
 * ```ts
 * MY_PASSKEYS.tag;
 * ```
 */
export const MY_PASSKEYS: MyWidgetEntry = {
  tag: widgetTags.myPasskeys,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};

/**
 * The entry of the deletion element, which deletes the account of the signed-in user.
 *
 * @example
 * ```ts
 * MY_DELETION.tag;
 * ```
 */
export const MY_DELETION: MyWidgetEntry = {
  tag: widgetTags.myDeletion,
  attributes: ["variant", "theme", "lang"],
  events: ZITADEL_MY_EVENTS,
};
