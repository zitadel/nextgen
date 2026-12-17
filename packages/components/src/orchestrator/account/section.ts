import type { ZitadelClient } from "@zitadel/api/runtime/client";
import type { CSSResult, TemplateResult } from "lit";

/**
 * The content of one account element, such as the profile or the signed-in devices.
 *
 * A section is a plain object: it says how to read its data and how to draw it. The element that
 * owns it (`<zitadel-my-*>`, see `element.ts`) owns everything around that: the heading, the
 * loading, error and empty states, and the CSRF token of every write. To add one, write the
 * section in its own file beside this one, and let the element's tag file return it.
 *
 * A section renders into the element's own shadow root, so a `part` it stamps is reachable as
 * `zitadel-my-<name>::part(name)`, and the atoms of this package work in it as they are.
 *
 * @typeParam Data - What {@link AccountSection.load} resolves to.
 */
export interface AccountSection<Data extends object | null = object | null> {
  /**
   * A short kebab-case word that names the section in the DOM, such as `details` or `sessions`.
   */
  readonly id: string;
  /**
   * The heading of the section: a locale key, such as `account.details.title`, which the element
   * translates. A text with no entry in the dictionaries is shown as it is.
   */
  readonly title: string;
  /**
   * The locale key of the text shown when {@link AccountSection.isEmpty} answers `true`, such as
   * `account.details.empty`. Leave it out to show the generic empty text.
   */
  readonly emptyMessage?: string;
  /**
   * Styles of the section, added to the element's shadow root. Scope the selectors with a class of
   * the section, because every section shares that root.
   */
  readonly styles?: CSSResult;
  /**
   * Reads what the section shows. It runs when the section is first shown, after a write, and when
   * the visitor retries. A rejection shows the error state.
   *
   * @param context - The signed-in user and the helpers for calling the API.
   * @returns The data handed to {@link AccountSection.render}.
   */
  load(context: AccountSectionContext): Promise<Data>;
  /**
   * Whether there is nothing to show, which draws the empty state instead of
   * {@link AccountSection.render}. Leave it out when the section has something to offer even then,
   * such as a button that adds the first item.
   *
   * @param data - What {@link AccountSection.load} resolved to.
   * @returns Whether the empty state replaces the section's own content.
   */
  isEmpty?(data: Data): boolean;
  /**
   * Draws the section. It must not keep state of its own in the section object, which every
   * element on the page shares: read a form's values from its submit event instead.
   *
   * @param data - What {@link AccountSection.load} resolved to.
   * @param context - The signed-in user and the helpers for calling the API.
   * @returns A Lit template.
   */
  render(data: Data, context: AccountSectionContext): TemplateResult;
}

/**
 * One API call of a section: it receives the element's client and the options that the call must be
 * sent with, and passes both to a wrapper in `api-client.ts`.
 *
 * @typeParam Result - What the call resolves to.
 */
export type AccountRequest<Result> = (client: ZitadelClient, init: RequestInit) => Promise<Result>;

/**
 * How a write behaves besides sending the request.
 */
export interface AccountWriteOptions {
  /**
   * Turns a refusal into the text shown to the visitor, such as "The current password is wrong."
   * Returning `undefined` shows the general text.
   */
  readonly errorMessage?: (error: Error) => string | undefined;
  /**
   * The text shown above the section once the write succeeded, such as "Your profile was saved."
   * It stays until the next write of the section. Leave it out when the change is visible by
   * itself.
   */
  readonly successMessage?: string;
  /**
   * The change the write made, reported in `zitadel-profile-update`, such as `update` or
   * `change`. Leave it out to report `update`.
   */
  readonly action?: string;
  /**
   * Whether the section reads its data again after the write succeeds. Pass `false` when there is
   * nothing left to read, as after deleting the account. Pass `"always"` to read again after a
   * refusal too, for a write that may have changed part of what it asked for.
   *
   * @defaultValue true
   */
  readonly reload?: boolean | "always";
  /**
   * Whether the question or form the visitor has open stays open, with what they typed, when the
   * server refuses the write. Pass `true` for a form whose text the visitor would lose. It closes
   * once the write succeeds.
   *
   * @defaultValue false
   */
  readonly keepOpenOnRefusal?: boolean;
}

/**
 * What the element hands a section.
 */
export interface AccountSectionContext {
  /**
   * The project of the element, which the `/users/me` and `/sessions/me` operations take as
   * `project_id`. An empty string when the configuration names none.
   */
  readonly projectId: string;
  /**
   * The BCP 47 tag the element renders in, for formatting dates, or an empty string when none is
   * known.
   */
  readonly language: string;
  /**
   * The identifier of the signed-in visitor, such as their login name or email, which a password
   * manager stores with the password. An empty string when nobody is signed in.
   */
  readonly identifier: string;
  /**
   * Who is signed in. A section is only ever drawn for a signed-in user.
   */
  readonly user: {
    readonly userId: string;
    readonly display: string;
    readonly identifier: string;
  };
  /**
   * Whether a write of this section is in flight. Disable the controls that start one while it is.
   */
  readonly busy: boolean;
  /**
   * Whether the server refused the last action because the sign-in is too old. The section then
   * offers no such action: the link to sign in again is the one thing to do.
   */
  readonly signInRequired: boolean;
  /**
   * The key of the action the visitor is being asked to confirm, or an empty string. A write of
   * the section withdraws the question, unless it keeps it open on a refusal.
   */
  readonly confirming: string;
  /**
   * Asks the visitor to confirm an action of the section before it runs.
   *
   * @param key - Names the action within the section; an empty string withdraws the question.
   */
  confirm(key: string): void;
  /**
   * The text the visitor has typed into the confirmation field of the action being asked, or an
   * empty string. A question that is asked, or withdrawn, starts with an empty text.
   */
  readonly typed: string;
  /**
   * Keeps the text the visitor typed into the confirmation field.
   *
   * @param value - The text in the field.
   */
  type(value: string): void;
  /**
   * Withdraws the success message of the section, such as the one a save left behind.
   */
  dismissNotice(): void;
  /**
   * The text of a locale key in the language of the element, with its `{name}` placeholders
   * filled from `values`. A key with no text shows the key.
   *
   * @param key - The key, such as `account.details.saved`.
   * @param values - The values of the placeholders.
   * @returns The text.
   */
  text(key: string, values?: Readonly<Record<string, string>>): string;
  /**
   * Sends a read with the session cookie. An answer that nobody is signed in any more switches the
   * element to its signed-out state.
   *
   * @param request - The call to make.
   * @returns What the call resolves to.
   * @throws Whatever the call rejects with.
   */
  read<Result>(request: AccountRequest<Result>): Promise<Result>;
  /**
   * Sends a state-changing call with the session cookie and the session's CSRF token, then reads
   * the section again. A refusal is shown above the section, so the caller has nothing to catch. A
   * second write while one is in flight is dropped.
   *
   * @param request - The call to make.
   * @param options - The text of a refusal or a success, and whether to read again.
   * @returns Whether the call succeeded.
   */
  write<Result>(request: AccountRequest<Result>, options?: AccountWriteOptions): Promise<boolean>;
  /**
   * Reads the section's data again, keeping what is on screen until the answer arrives.
   */
  reload(): Promise<void>;
  /**
   * Signs this browser out as `<zitadel-logout>` does: revokes the current session, fires
   * `zitadel-signout` and switches the element to its signed-out state. A failure is shown above
   * the section.
   */
  signOut(): Promise<void>;
  /**
   * Switches the element to its signed-out state, for a write that ended the session itself.
   */
  sessionEnded(): void;
  /**
   * Fires `zitadel-signout` and switches the element to its signed-out state, for a write that
   * signed the visitor out for good, as deleting the account does. Unlike
   * {@link AccountSectionContext.signOut} it sends nothing.
   *
   * @param deleted - Whether the account was deleted, so the signed-out state says so.
   */
  signedOut(deleted?: boolean): Promise<void>;
}
