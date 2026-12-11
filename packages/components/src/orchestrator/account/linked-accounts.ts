import type { ListMyIdentityLinks200IdentityLinksItem } from "@zitadel/api/generated/model";
import { apiErrorCode } from "@zitadel/api/runtime/fetch";
import { html } from "lit";

import { listIdentityLinks, unlinkIdentity } from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { formatTimestamp, listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * Turns the server's refusal of an unlink into what the visitor is told.
 *
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function unlinkRefusal(error: unknown): string | undefined {
  if (apiErrorCode(error) === "user.last_sign_in_method") {
    return "This account is your only way to sign in, so it cannot be unlinked.";
  }
  return undefined;
}

/**
 * Draws one linked account with its Unlink button.
 *
 * The API names the account only by the ID of its identity provider connection.
 *
 * @param link - The link.
 * @param context - The helpers for calling the API.
 * @returns The list entry.
 */
function renderLink(link: ListMyIdentityLinks200IdentityLinksItem, context: AccountSectionContext) {
  return html`
    <li class="account-item" data-link=${link.id}>
      <div class="account-item-body">
        <span>${link.connection_id}</span>
        <span class="account-item-detail">Linked ${formatTimestamp(link.created_at)}</span>
      </div>
      ${renderConfirmed(context, {
        key: link.id,
        label: "Unlink",
        question:
          "Unlink this account? You can no longer sign in with it, and your personal access tokens stop working.",
        run: () => {
          void context.write(
            (client, init) => {
              return unlinkIdentity(client, context.projectId, link.id, init);
            },
            { errorMessage: unlinkRefusal },
          );
        },
      })}
    </li>
  `;
}

/**
 * The identity provider accounts the signed-in user can sign in with.
 */
export const linkedAccountsSection: AccountSection<
  readonly ListMyIdentityLinks200IdentityLinksItem[]
> = {
  id: "linked-accounts",
  title: "Linked accounts",
  emptyMessage: "No accounts are linked.",
  styles: listStyles,
  load(context) {
    return context.read((client, init) => {
      return listIdentityLinks(client, context.projectId, init);
    });
  },
  isEmpty(links) {
    return links.length === 0;
  },
  render(links, context) {
    return html`
      <ul class="account-list">
        ${links.map((link) => {
          return renderLink(link, context);
        })}
      </ul>
    `;
  },
};
