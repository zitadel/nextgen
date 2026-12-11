import type { ZitadelClient } from "@zitadel/api/runtime/client";
import type { CSSResult } from "lit";

/**
 * One part of `<zitadel-account>`, such as the profile or the signed-in devices.
 *
 * A section is a plain object: it says how to read its data and how to draw it. The element owns
 * everything around that: the navigation entry, the heading, the loading, error and empty states,
 * and the CSRF token of every write. To add one, write it in its own file beside this one and add
 * it to {@link ACCOUNT_SECTIONS} in `registry.ts`.
 *
 * A section renders into the element's own shadow root, so a `part` it stamps is reachable as
 * `zitadel-account::part(name)`, and the atoms of this package work in it as they are.
 *
 * @typeParam Data - What {@link AccountSection.load} resolves to.
 */
export interface AccountSection<Data = unknown> {
  /**
   * The value of the element's `section` attribute that shows only this section. Public once
   * shipped, so use a short kebab-case word such as `profile` or `linked-accounts`.
   */
  readonly id: string;
  /**
   * The label of the navigation entry and the heading above the section.
   */
  readonly title: string;
  /**
   * The text shown when {@link AccountSection.isEmpty} answers `true`.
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
  render(data: Data, context: AccountSectionContext): unknown;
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
  readonly errorMessage?: (error: unknown) => string | undefined;
  /**
   * The text shown above the section once the write succeeded, such as "Your profile was saved."
   * It stays until the next write of the section. Leave it out when the change is visible by
   * itself.
   */
  readonly successMessage?: string;
  /**
   * Whether the section reads its data again after the write succeeds. Pass `false` when there is
   * nothing left to read, as after deleting the account.
   *
   * @defaultValue true
   */
  readonly reload?: boolean;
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
   * The key of the action the visitor is being asked to confirm, or an empty string. A write of
   * the section withdraws the question.
   */
  readonly confirming: string;
  /**
   * Asks the visitor to confirm an action of the section before it runs.
   *
   * @param key - Names the action within the section; an empty string withdraws the question.
   */
  confirm(key: string): void;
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
   * @param options - The text of a refusal, and whether to read again.
   * @returns Whether the call succeeded.
   */
  write(request: AccountRequest<unknown>, options?: AccountWriteOptions): Promise<boolean>;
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
   */
  signedOut(): Promise<void>;
}
