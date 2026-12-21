import type { ListMyPersonalAccessTokens200PersonalAccessTokensItem } from "@zitadel/api/generated/model";
import { css, html, nothing } from "lit";

import { t } from "../../styles/index.js";
import { createApiKey, listApiKeys, revokeApiKey } from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { breakableText, formatTimestamp, listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * The longest life a personal access token may have, in days. The server refuses a later expiry.
 */
const MAX_EXPIRY_DAYS = 90;

/**
 * The expiries the create form offers, in days from now.
 */
const EXPIRY_DAYS = [7, 30, MAX_EXPIRY_DAYS] as const;

/**
 * The scope a new token is created with, because the server requires at least one.
 */
const DEFAULT_SCOPE = "openid";

/**
 * How long before the limit an expiry stops, in milliseconds. It absorbs the difference between
 * the browser's clock and the server's, so a 90-day token is never refused for being too late.
 */
const EXPIRY_MARGIN_MS = 60 * 1000;

/**
 * One token the user just created, shown once with its secret until the user is done with it.
 */
interface CreatedKey {
  readonly name: string;
  readonly token: string;
}

/**
 * What the API keys section shows: the user's tokens and the one just created, if any.
 */
interface ApiKeysView {
  readonly keys: readonly ListMyPersonalAccessTokens200PersonalAccessTokensItem[];
  readonly created: CreatedKey | null;
}

/**
 * The one-time token of each user, kept until the user presses Done. The section object is shared,
 * so this map keeps the token per signed-in user.
 */
const createdKeys = new Map<string, CreatedKey>();

/**
 * The expiry of a token created now, in the format the API takes, `days` days from now.
 *
 * @param days - The days until the token expires, at most {@link MAX_EXPIRY_DAYS}.
 * @returns The expiry as an RFC 3339 timestamp.
 */
function expiryIn(days: number): string {
  return new Date(Date.now() + days * 24 * 60 * 60 * 1000 - EXPIRY_MARGIN_MS).toISOString();
}

/**
 * Draws one token with its scopes, its expiry and its Revoke button.
 *
 * @param key - The token.
 * @param context - The helpers that call the API and translate the text.
 * @returns The list entry.
 */
function renderKey(
  key: ListMyPersonalAccessTokens200PersonalAccessTokensItem,
  context: AccountSectionContext,
) {
  return html`
    <li part="item" class="account-item" data-api-key=${key.id}>
      <div part="item-body" class="account-item-body">
        <span part="item-title">${breakableText(key.name)}</span>
        <span part="item-detail" class="account-item-detail">
          ${context.text("account.api_keys.expires", {
            time: formatTimestamp(key.expires_at, context.language),
          })}
        </span>
        ${
          key.scopes.length > 0
            ? html`<span part="item-detail" class="account-item-detail">${key.scopes.join(", ")}</span>`
            : nothing
        }
      </div>
      ${renderConfirmed(context, {
        key: key.id,
        label: context.text("account.api_keys.revoke"),
        item: key.name,
        question: context.text("account.api_keys.revoke_question", { name: key.name }),
        run: () => {
          void context.write(
            (client, init) => {
              return revokeApiKey(client, key.id, init);
            },
            { action: "revoke", successMessage: context.text("account.api_keys.revoked") },
          );
        },
      })}
    </li>
  `;
}

/**
 * Copies the token to the clipboard and says so on the button, or says that copying failed, so
 * the user never loses the secret without knowing it.
 *
 * @param button - The Copy button, which shows the outcome.
 * @param token - The secret to copy.
 * @param context - The helpers that translate the text.
 */
async function copyToken(
  button: HTMLButtonElement,
  token: string,
  context: AccountSectionContext,
): Promise<void> {
  try {
    await navigator.clipboard.writeText(token);
    button.textContent = context.text("account.api_keys.copied");
  } catch {
    button.textContent = context.text("account.api_keys.copy_failed");
  }
}

/**
 * Draws the one-time panel that shows a token just created, with Copy and Done.
 *
 * @param created - The token to show.
 * @param context - The helpers that translate the text and reload the section.
 * @returns The panel.
 */
function renderCreated(created: CreatedKey, context: AccountSectionContext) {
  return html`
    <div part="created" class="api-key-created" role="status" data-api-key-created>
      <p part="created-title">${context.text("account.api_keys.created_title", { name: created.name })}</p>
      <p part="created-hint">${context.text("account.api_keys.created_hint")}</p>
      <code part="created-token" data-token>${created.token}</code>
      <div part="actions" class="api-key-actions">
        <button
          part="button"
          type="button"
          data-copy
          @click=${(event: Event) => {
            void copyToken(event.currentTarget as HTMLButtonElement, created.token, context);
          }}
        >${context.text("account.api_keys.copy")}</button>
        <button
          part="button"
          type="button"
          data-done
          @click=${() => {
            createdKeys.delete(context.user.userId);
            void context.reload();
          }}
        >${context.text("account.api_keys.done")}</button>
      </div>
    </div>
  `;
}

/**
 * Draws the create form: a name and an expiry no later than {@link MAX_EXPIRY_DAYS} days.
 *
 * @param context - The helpers that call the API and translate the text.
 * @returns The form.
 */
function renderCreateForm(context: AccountSectionContext) {
  return html`
    <form part="form" class="api-key-form" data-api-key-form
      @submit=${(event: SubmitEvent) => {
        event.preventDefault();
        const form = event.currentTarget as HTMLFormElement;
        const name =
          (form.elements.namedItem("name") as HTMLInputElement | null)?.value.trim() ?? "";
        const days = Number(
          (form.elements.namedItem("expires") as HTMLSelectElement | null)?.value,
        );
        void context.write(
          async (client, init) => {
            const created = await createApiKey(
              client,
              { name, scopes: [DEFAULT_SCOPE], expires_at: expiryIn(days) },
              init,
            );
            createdKeys.set(context.user.userId, { name: created.name, token: created.token });
          },
          { action: "create", successMessage: context.text("account.api_keys.created") },
        );
      }}
    >
      <label part="label">
        ${context.text("account.api_keys.name")}
        <input part="input" name="name" type="text" required maxlength="200" />
      </label>
      <label part="label">
        ${context.text("account.api_keys.expires_label")}
        <select part="input" name="expires">
          ${EXPIRY_DAYS.map((days) => {
            return html`<option value=${days}>${context.text(`account.api_keys.expires_${days}`)}</option>`;
          })}
        </select>
      </label>
      <button part="button" type="submit">${context.text("account.api_keys.create")}</button>
    </form>
  `;
}

/**
 * The personal access tokens the signed-in user holds. The user creates one with a name and an
 * expiry, sees its secret once, and revokes any of them.
 */
export const apiKeysSection: AccountSection<ApiKeysView> = {
  id: "api-keys",
  title: "account.api_keys.title",
  styles: css`
    ${listStyles}
    .api-keys {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: ${t.spacing["4"]};
    }
    .api-keys > .account-list {
      align-self: stretch;
    }
    .api-key-form,
    .api-key-created,
    .api-key-actions {
      display: flex;
      flex-wrap: wrap;
      gap: ${t.spacing["2"]};
      align-items: flex-end;
    }
    .api-key-created code {
      word-break: break-all;
    }
  `,
  async load(context) {
    const keys = await context.read((client, init) => {
      return listApiKeys(client, init);
    });
    const created = createdKeys.get(context.user.userId) ?? null;
    createdKeys.delete(context.user.userId);
    return { keys, created };
  },
  render(view, context) {
    return html`
      <div part="group" class="api-keys">
        ${view.created ? renderCreated(view.created, context) : nothing}
        ${
          view.keys.length === 0
            ? html`<p part="state" class="state">${context.text("account.api_keys.empty")}</p>`
            : html`<ul part="list" class="account-list">
                ${view.keys.map((key) => {
                  return renderKey(key, context);
                })}
              </ul>`
        }
        ${renderCreateForm(context)}
      </div>
    `;
  },
};
