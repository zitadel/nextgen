import { apiErrorCode } from "@zitadel/api/runtime/fetch";
import { html } from "lit";

import { deleteAccount } from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * Turns the server's refusal to delete the account into what the visitor is told.
 *
 * @param context - The section's context, which translates the text.
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function deleteRefusal(context: AccountSectionContext, error: unknown): string | undefined {
  switch (apiErrorCode(error)) {
    case "user.sign_in_required":
      return context.text("account.deletion.reauth");
    case "user.root_protected":
      return context.text("account.root_protected");
    case "proj.last_owner":
      return context.text("account.deletion.last_owner");
    default:
      return undefined;
  }
}

/**
 * Deletes the account, reports the change, and signs the element out once the server did.
 *
 * @param context - The helpers for calling the API.
 * @returns Once the account is deleted and the element signed out, or the refusal was shown.
 */
async function remove(context: AccountSectionContext): Promise<void> {
  const deleted = await context.write(
    (client, init) => {
      return deleteAccount(client, context.projectId, init);
    },
    {
      errorMessage: (error) => deleteRefusal(context, error),
      action: "delete",
      reload: false,
    },
  );
  if (deleted) {
    await context.signedOut(true);
  }
}

/**
 * The way for the signed-in user to delete their account. It has nothing to read.
 */
export const deletionSection: AccountSection<null> = {
  id: "deletion",
  title: "account.deletion.title",
  styles: listStyles,
  load() {
    return Promise.resolve(null);
  },
  render(_data, context) {
    const phrase = context.text("account.deletion.delete");
    return html`
      <p part="note" class="account-note">${context.text("account.deletion.note")}</p>
      <div part="actions" class="account-actions">
        ${renderConfirmed(context, {
          key: "deletion",
          label: phrase,
          question: context.text("account.deletion.question"),
          typed: {
            phrase,
            label: context.text("account.deletion.confirm_phrase", { phrase }),
          },
          run: () => {
            void remove(context);
          },
        })}
      </div>
    `;
  },
};
