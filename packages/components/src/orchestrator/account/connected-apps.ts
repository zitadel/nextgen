import type { ListMyConsents200ConsentsItem } from "@zitadel/api/generated/model";
import { css, html } from "lit";

import { t } from "../../styles/index.js";
import { listConsents, revokeAllConsents, revokeConsent } from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { breakableText, formatTimestamp, listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * The confirmation key of revoking every consent, which no consent ID can equal.
 */
const ALL = "*";

/**
 * Draws one connected app with the scopes it was granted and its Revoke button.
 *
 * The API names the app only by its client ID, which for some clients is a URL.
 *
 * @param consent - What the user consented to.
 * @param context - The helpers for calling the API.
 * @returns The list entry.
 */
function renderConsent(consent: ListMyConsents200ConsentsItem, context: AccountSectionContext) {
  const granted =
    consent.scopes.length > 0
      ? context.text("account.apps.granted", { scopes: consent.scopes.join(", ") })
      : context.text("account.apps.nothing_granted");
  return html`
    <li class="account-item" data-consent=${consent.id}>
      <div class="account-item-body">
        <span>${breakableText(consent.client_id)}</span>
        ${
          consent.resource
            ? html`<span class="account-item-detail">
                ${context.text("account.apps.resource", { resource: consent.resource })}
              </span>`
            : ""
        }
        <span class="account-item-detail">${granted}</span>
        <span class="account-item-detail">
          ${context.text("account.apps.expires", { time: formatTimestamp(consent.expires_at) })}
        </span>
      </div>
      ${renderConfirmed(context, {
        key: consent.id,
        label: context.text("account.apps.revoke"),
        question: context.text("account.apps.revoke_question"),
        run: () => {
          void context.write(
            (client, init) => {
              return revokeConsent(client, context.projectId, consent.id, init);
            },
            { action: "revoke" },
          );
        },
      })}
    </li>
  `;
}

/**
 * The apps the signed-in user let act for them.
 */
export const connectedAppsSection: AccountSection<readonly ListMyConsents200ConsentsItem[]> = {
  id: "apps",
  title: "account.apps.title",
  emptyMessage: "account.apps.empty",
  styles: css`
    ${listStyles}
    .connected-apps {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: ${t.spacing["4"]};
    }
    .connected-apps > .account-list {
      align-self: stretch;
    }
  `,
  load(context) {
    return context.read((client, init) => {
      return listConsents(client, context.projectId, init);
    });
  },
  isEmpty(consents) {
    return consents.length === 0;
  },
  render(consents, context) {
    return html`
      <div class="connected-apps">
        <ul class="account-list">
          ${consents.map((consent) => {
            return renderConsent(consent, context);
          })}
        </ul>
        ${renderConfirmed(context, {
          key: ALL,
          label: context.text("account.apps.revoke_all"),
          question: context.text("account.apps.revoke_all_question"),
          run: () => {
            void context.write(
              (client, init) => {
                return revokeAllConsents(client, context.projectId, init);
              },
              { action: "revoke" },
            );
          },
        })}
      </div>
    `;
  },
};
