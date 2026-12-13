import type { ListMyPasskeys200PasskeysItem } from "@zitadel/api/generated/model";
import { apiErrorCode } from "@zitadel/api/runtime/fetch";
import type { ZitadelClient } from "@zitadel/api/runtime/client";
import { html } from "lit";

import { createPasskeyCredential, serializePasskeyCredential } from "../../internal/webauthn.js";
import {
  completePasskeyRegistration,
  createPasskeyRegistration,
  deletePasskey,
  listPasskeys,
} from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { formatTimestamp, listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * This browser has no WebAuthn, so it cannot make a passkey.
 */
class PasskeysUnsupportedError extends Error {}

/**
 * Turns a failure to add a passkey into what the visitor is told.
 *
 * @param context - The helpers that translate the text.
 * @param error - What the request or the browser's prompt rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function addRefusal(context: AccountSectionContext, error: unknown): string | undefined {
  if (error instanceof PasskeysUnsupportedError) {
    return context.text("account.passkeys.unsupported");
  }
  if (error instanceof DOMException) {
    if (error.name === "InvalidStateError") {
      return context.text("account.passkeys.duplicate");
    }
    return context.text("account.passkeys.cancelled");
  }
  if (apiErrorCode(error) === "user.sign_in_required") {
    return context.text("account.passkeys.reauth_add");
  }
  return undefined;
}

/**
 * Turns the server's refusal of a removal into what the visitor is told.
 *
 * @param context - The helpers that translate the text.
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function removeRefusal(context: AccountSectionContext, error: unknown): string | undefined {
  switch (apiErrorCode(error)) {
    case "user.sign_in_required":
      return context.text("account.passkeys.reauth_remove");
    case "user.last_sign_in_method":
      return context.text("account.passkeys.last_method");
    default:
      return undefined;
  }
}

/**
 * Registers a new passkey: asks the server for options, lets the browser prompt the visitor, and
 * sends the browser's answer back.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param init - The options each request is sent with, including the CSRF header.
 * @throws PasskeysUnsupportedError when the browser has no WebAuthn.
 * @throws DOMException when the visitor dismisses the prompt.
 * @throws ApiError when the server refuses.
 */
async function register(
  client: ZitadelClient,
  projectId: string,
  init: RequestInit,
): Promise<void> {
  if (!window.PublicKeyCredential) {
    throw new PasskeysUnsupportedError();
  }
  const registration = await createPasskeyRegistration(client, projectId, init);
  const credential = await createPasskeyCredential(registration.options);
  if (!credential) {
    throw new DOMException("No credential returned by the browser.", "NotAllowedError");
  }
  await completePasskeyRegistration(
    client,
    projectId,
    registration.registration_id,
    { attestation: serializePasskeyCredential(credential) },
    init,
  );
}

/**
 * Draws one passkey with its Remove button.
 *
 * @param passkey - The passkey.
 * @param context - The helpers for calling the API.
 * @returns The list entry.
 */
function renderPasskey(passkey: ListMyPasskeys200PasskeysItem, context: AccountSectionContext) {
  return html`
    <li class="account-item" data-passkey=${passkey.id}>
      <div class="account-item-body">
        <span>${passkey.name || context.text("account.passkeys.default_name")}</span>
        <span class="account-item-detail">
          ${context.text("account.passkeys.created", { time: formatTimestamp(passkey.created_at) })}
        </span>
      </div>
      ${renderConfirmed(context, {
        key: passkey.id,
        label: context.text("account.passkeys.remove"),
        question: context.text("account.passkeys.remove_question"),
        run: () => {
          void context.write(
            (client, init) => {
              return deletePasskey(client, context.projectId, passkey.id, init);
            },
            {
              errorMessage: (error) => removeRefusal(context, error),
              action: "remove",
            },
          );
        },
      })}
    </li>
  `;
}

/**
 * The passkeys the signed-in user can sign in with, with a way to add and remove them.
 */
export const passkeysSection: AccountSection<readonly ListMyPasskeys200PasskeysItem[]> = {
  id: "passkeys",
  title: "account.passkeys.title",
  styles: listStyles,
  load(context) {
    return context.read((client, init) => {
      return listPasskeys(client, context.projectId, init);
    });
  },
  render(passkeys, context) {
    return html`
      ${
        passkeys.length === 0
          ? html`<p class="account-note">${context.text("account.passkeys.empty")}</p>`
          : html`<ul class="account-list">
            ${passkeys.map((passkey) => {
              return renderPasskey(passkey, context);
            })}
          </ul>`
      }
      <div class="account-actions">
        <zl-button
          data-add
          size="small"
          label=${context.text("account.passkeys.add")}
          .disabled=${context.busy}
          @click=${() => {
            void context.write(
              (client, init) => {
                return register(client, context.projectId, init);
              },
              {
                errorMessage: (error) => addRefusal(context, error),
                successMessage: context.text("account.passkeys.saved"),
                action: "add",
              },
            );
          }}
        ></zl-button>
      </div>
    `;
  },
};
