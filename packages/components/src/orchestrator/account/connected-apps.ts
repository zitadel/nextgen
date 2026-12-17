import type { ListMyConsents200ConsentsItem } from "@zitadel/api/generated/model";
import { css, html, nothing } from "lit";

import { t } from "../../styles/index.js";
import { listConsents, revokeAllConsents, revokeConsent } from "../api-client.js";
import { webAddress } from "../return-path.js";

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
 * The app is named by its client name when the API has one. Otherwise it is named by the host of
 * its client ID when that is an `http:` or `https:` address, and by the client ID itself. The full
 * client ID is the title.
 * Each granted scope is one line of its wording: the app's `consent.scope.<scope>` when its locales
 * supply one, otherwise the default `account.apps.scope.<scope>`, and a scope without either keeps
 * its code.
 *
 * @param consent - What the user consented to.
 * @param context - The helpers for calling the API.
 * @returns The list entry.
 * @throws Never; a client ID that is not a web address is shown as it is.
 */
function renderConsent(consent: ListMyConsents200ConsentsItem, context: AccountSectionContext) {
  const app =
    consent.client_name ||
    webAddress(consent.client_id, consent.client_id)?.host ||
    consent.client_id;
  const lines = consent.scopes.map((scope) => {
    const consentKey = `consent.scope.${scope}`;
    const consentWording = context.text(consentKey);
    if (consentWording !== consentKey) {
      return consentWording;
    }
    const appsKey = `account.apps.scope.${scope}`;
    const appsWording = context.text(appsKey);
    return appsWording === appsKey ? scope : appsWording;
  });
  return html`
    <li part="item" class="account-item" data-consent=${consent.id}>
      <div part="item-body" class="account-item-body">
        <span part="item-title" title=${consent.client_id}>${breakableText(app)}</span>
        ${
          consent.resource
            ? html`<span part="item-detail" class="account-item-detail">
                ${context.text("account.apps.resource", { resource: consent.resource })}
              </span>`
            : nothing
        }
        ${
          lines.length > 0
            ? html`<ul part="item-detail scopes" class="account-item-detail account-scopes">
                ${lines.map((line) => {
                  return html`<li part="scope">${line}</li>`;
                })}
              </ul>`
            : html`<span part="item-detail" class="account-item-detail">${context.text("account.apps.nothing_granted")}</span>`
        }
        <span part="item-detail" class="account-item-detail">
          ${context.text("account.apps.expires", { time: formatTimestamp(consent.expires_at, context.language) })}
        </span>
      </div>
      ${renderConfirmed(context, {
        key: consent.id,
        label: context.text("account.apps.revoke"),
        item: app,
        question: context.text("account.apps.revoke_question", { app }),
        run: () => {
          void context.write(
            (client, init) => {
              return revokeConsent(client, context.projectId, consent.id, init);
            },
            { action: "revoke", successMessage: context.text("account.apps.revoked") },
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
    .account-scopes {
      margin: 0;
      padding: 0;
      list-style: none;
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
      <div part="group" class="connected-apps">
        <ul part="list" class="account-list">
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
              { action: "revoke", successMessage: context.text("account.apps.revoked_all") },
            );
          },
        })}
      </div>
    `;
  },
};
