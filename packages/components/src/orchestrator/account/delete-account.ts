import { apiErrorCode } from "@zitadel/api/runtime/fetch";
import { html } from "lit";

import { deleteAccount } from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * Turns the server's refusal to delete the account into what the visitor is told.
 *
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function deleteRefusal(error: unknown): string | undefined {
  switch (apiErrorCode(error)) {
    case "user.sign_in_required":
      return "For your security, sign out and sign in again, then delete your account within 15 minutes.";
    case "proj.last_owner":
      return "You are the only owner of a project. Make someone else an owner, then delete your account.";
    default:
      return undefined;
  }
}

/**
 * Deletes the account, and signs the element out once the server did.
 *
 * @param context - The helpers for calling the API.
 */
async function remove(context: AccountSectionContext): Promise<void> {
  const deleted = await context.write(
    (client, init) => {
      return deleteAccount(client, context.projectId, init);
    },
    { errorMessage: deleteRefusal, reload: false },
  );
  if (deleted) {
    await context.signedOut();
  }
}

/**
 * The way for the signed-in user to delete their account. It has nothing to read.
 */
export const deleteAccountSection: AccountSection<null> = {
  id: "delete-account",
  title: "Delete account",
  styles: listStyles,
  load() {
    return Promise.resolve(null);
  },
  render(_data, context) {
    return html`
      <p class="account-note">
        Deleting your account removes your profile and every way to sign in to it.
      </p>
      <div class="account-actions">
        ${renderConfirmed(context, {
          key: "delete-account",
          label: "Delete account",
          question: "Delete your account? This signs you out everywhere and cannot be undone.",
          run: () => {
            void remove(context);
          },
        })}
      </div>
    `;
  },
};
