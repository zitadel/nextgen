import type { ListMyIdentityLinks200IdentityLinksItem } from "@zitadel/api/generated/model";
import {
  UserLastSignInMethodError,
  UserRootProtectedError,
  UserSignInRequiredError,
} from "@zitadel/api/generated/errors";
import { html } from "lit";

import { listIdentityLinks, unlinkIdentity } from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { formatTimestamp, listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * Turns the server's refusal of an unlink into what the visitor is told.
 *
 * @param context - The helpers that translate the text.
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function unlinkRefusal(context: AccountSectionContext, error: unknown): string | undefined {
  if (error instanceof UserSignInRequiredError) {
    return context.text("account.accounts.reauth");
  }
  if (error instanceof UserLastSignInMethodError) {
    return context.text("account.accounts.last_method");
  }
  if (error instanceof UserRootProtectedError) {
    return context.text("account.root_protected");
  }
  return undefined;
}

/**
 * Draws one linked account with its Unlink button.
 *
 * The title is the display name of the identity provider connection, or its ID when the name is
 * empty. The detail line says when the account was linked.
 *
 * @param link - The link.
 * @param context - The helpers for calling the API.
 * @returns The list entry.
 */
function renderLink(link: ListMyIdentityLinks200IdentityLinksItem, context: AccountSectionContext) {
  const provider = link.connection_name || link.connection_id;
  const time = formatTimestamp(link.created_at, context.language);
  return html`
    <li part="item" class="account-item" data-link=${link.id}>
      <div part="item-body" class="account-item-body">
        <span part="item-title">${provider}</span>
        <span part="item-detail" class="account-item-detail">
          ${context.text("account.accounts.linked", { time })}
        </span>
      </div>
      ${renderConfirmed(context, {
        key: link.id,
        label: context.text("account.accounts.unlink"),
        item: provider,
        question: context.text("account.accounts.unlink_question", { provider }),
        run: () => {
          void context.write(
            (client, init) => {
              return unlinkIdentity(client, context.projectId, link.id, init);
            },
            {
              errorMessage: (error) => unlinkRefusal(context, error),
              action: "unlink",
              successMessage: context.text("account.accounts.unlinked"),
            },
          );
        },
      })}
    </li>
  `;
}

/**
 * The identity provider accounts the signed-in user can sign in with.
 */
export const accountsSection: AccountSection<readonly ListMyIdentityLinks200IdentityLinksItem[]> = {
  id: "accounts",
  title: "account.accounts.title",
  emptyMessage: "account.accounts.empty",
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
        <ul part="list" class="account-list">
          ${links.map((link) => {
            return renderLink(link, context);
          })}
        </ul>
      `;
  },
};
