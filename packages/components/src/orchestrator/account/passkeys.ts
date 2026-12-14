import type { ListMyPasskeys200PasskeysItem } from "@zitadel/api/generated/model";
import {
  ReqInvalidError,
  UserLastSignInMethodError,
  UserPasskeyDisabledError,
  UserRootProtectedError,
  UserSignInRequiredError,
} from "@zitadel/api/generated/errors";
import type { ZitadelClient } from "@zitadel/api/runtime/client";
import { css, html, nothing } from "lit";

import type { ZlField } from "../../atoms/zl-field.js";
import { createPasskeyCredential, serializePasskeyCredential } from "../../internal/webauthn.js";
import { t } from "../../styles/index.js";
import {
  completePasskeyRegistration,
  createPasskeyRegistration,
  deletePasskey,
  listPasskeys,
  renamePasskey,
} from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { formatTimestamp, listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * This browser has no WebAuthn, so it cannot make a passkey.
 */
class PasskeysUnsupportedError extends Error {}

/**
 * Turns a refusal of a passkey name into what the visitor is told.
 *
 * @param context - The helpers that translate the text.
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function nameRefusal(context: AccountSectionContext, error: Error): string | undefined {
  if (error instanceof ReqInvalidError) {
    return context.text("account.passkeys.name_invalid");
  }
  if (error instanceof UserRootProtectedError) {
    return context.text("account.root_protected");
  }
  return undefined;
}

/**
 * Reads the name a passkey form holds, trimmed. It is read before the request starts, because the
 * form is gone by the time the request runs.
 *
 * @param form - The form that holds the name field.
 * @returns The name, or an empty string when the field is blank.
 */
function nameOf(form: HTMLFormElement): string {
  return form.querySelector<ZlField>("[data-name]")?.value.trim() ?? "";
}

/**
 * Turns a failure to add a passkey into what the visitor is told.
 *
 * @param context - The helpers that translate the text.
 * @param error - What the request or the browser's prompt rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function addRefusal(context: AccountSectionContext, error: Error): string | undefined {
  if (error instanceof PasskeysUnsupportedError) {
    return context.text("account.passkeys.unsupported");
  }
  if (error instanceof DOMException) {
    if (error.name === "InvalidStateError") {
      return context.text("account.passkeys.duplicate");
    }
    if (error.name === "NotAllowedError" || error.name === "AbortError") {
      return context.text("account.passkeys.cancelled");
    }
    return undefined;
  }
  if (error instanceof UserSignInRequiredError) {
    return context.text("account.passkeys.reauth_add");
  }
  if (error instanceof UserPasskeyDisabledError) {
    return context.text("account.passkeys.disabled");
  }
  return nameRefusal(context, error);
}

/**
 * Turns the server's refusal of a removal into what the visitor is told.
 *
 * @param context - The helpers that translate the text.
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function removeRefusal(context: AccountSectionContext, error: unknown): string | undefined {
  if (error instanceof UserSignInRequiredError) {
    return context.text("account.passkeys.reauth_remove");
  }
  if (error instanceof UserLastSignInMethodError) {
    return context.text("account.passkeys.last_method");
  }
  if (error instanceof UserRootProtectedError) {
    return context.text("account.root_protected");
  }
  return undefined;
}

/**
 * Registers a new passkey: asks the server for options, lets the browser prompt the visitor, and
 * sends the browser's answer back together with the name the visitor typed, if any.
 *
 * @param client - The element's API client.
 * @param projectId - The element's project, or an empty string when it names none.
 * @param name - The name of the passkey, or an empty string so the server derives one.
 * @param init - The options each request is sent with, including the CSRF header.
 * @throws PasskeysUnsupportedError when the browser has no WebAuthn.
 * @throws DOMException when the visitor dismisses the prompt.
 * @throws ApiError when the server refuses.
 */
async function register(
  client: ZitadelClient,
  projectId: string,
  name: string,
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
    {
      attestation: serializePasskeyCredential(credential),
      ...(name ? { name } : {}),
    },
    init,
  );
}

/**
 * Draws the inline form that renames one passkey in its row.
 *
 * @param passkey - The passkey.
 * @param context - The helpers for calling the API.
 * @returns The form.
 */
function renderRename(passkey: ListMyPasskeys200PasskeysItem, context: AccountSectionContext) {
  return html`
    <form
      part="form"
        class="passkey-form"
      @submit=${(event: SubmitEvent) => {
        event.preventDefault();
        const form = event.currentTarget as HTMLFormElement;
        const name = nameOf(form);
        const field = form.querySelector<ZlField>("[data-name]");
        if (!name) {
          if (field) {
            field.error = context.text("account.passkeys.name_required");
          }
          return;
        }
        void context.write(
          (client, init) => {
            return renamePasskey(client, context.projectId, passkey.id, name, init);
          },
          {
            errorMessage: (error) => nameRefusal(context, error),
            successMessage: context.text("account.passkeys.renamed"),
            action: "rename",
            keepOpenOnRefusal: true,
          },
        );
      }}
    >
      <zl-field
        part="control"
        name="name"
        data-name
        data-focus
        label=${context.text("account.passkeys.name")}
        .value=${passkey.name}
        .required=${true}
      ></zl-field>
      <zl-button
        part="action"
        type="submit"
        label=${context.text("account.passkeys.save")}
        .disabled=${context.busy}
      ></zl-button>
      <zl-button
        part="action"
        type="button"
        hierarchy="outline"
        data-rename-cancel
        label=${context.text("action.cancel")}
        @click=${() => {
          context.confirm("");
        }}
      ></zl-button>
    </form>
  `;
}

/**
 * Draws one passkey with its Remove button, and its Rename form while it is being renamed.
 *
 * @param passkey - The passkey.
 * @param context - The helpers for calling the API.
 * @returns The list entry.
 */
function renderPasskey(passkey: ListMyPasskeys200PasskeysItem, context: AccountSectionContext) {
  if (context.confirming === `rename:${passkey.id}`) {
    const name = passkey.name || context.text("account.passkeys.default_name");
  return html`
      <li part="item" class="account-item" data-passkey=${passkey.id}>${renderRename(passkey, context)}</li>
    `;
  }
  return html`
    <li part="item" class="account-item" data-passkey=${passkey.id}>
      <div part="item-body" class="account-item-body">
        <span part="item-title">${name}</span>
        <span part="item-detail" class="account-item-detail">
          ${context.text("account.passkeys.created", { time: formatTimestamp(passkey.created_at, context.language) })}
        </span>
        <span part="item-detail" class="account-item-detail">
          ${
            passkey.last_used_at
              ? context.text("account.passkeys.last_used", {
                  time: formatTimestamp(passkey.last_used_at, context.language),
                })
              : context.text("account.passkeys.never_used")
          }
        </span>
      </div>
      <div part="actions" class="account-actions">
        ${
          context.confirming === passkey.id
            ? nothing
            : html`<zl-button
          part="action"
          data-rename=${passkey.id}
          data-ask=${`rename:${passkey.id}`}
          size="small"
          hierarchy="outline"
          label=${context.text("account.passkeys.rename")}
          .accessibleName=${context.text("account.row_action", { action: context.text("account.passkeys.rename"), item: name })}
          .disabled=${context.busy}
          @click=${() => {
            context.confirm(`rename:${passkey.id}`);
          }}
        ></zl-button>`
        }
        ${renderConfirmed(context, {
          key: passkey.id,
          label: context.text("account.passkeys.remove"),
          item: name,
          question: context.text("account.passkeys.remove_question"),
          run: () => {
            void context.write(
              (client, init) => {
                return deletePasskey(client, context.projectId, passkey.id, init);
              },
              {
                errorMessage: (error) => removeRefusal(context, error),
                action: "remove",
                successMessage: context.text("account.passkeys.removed"),
              },
            );
          },
        })}
      </div>
    </li>
  `;
}

/**
 * The passkeys the signed-in user can sign in with, with a way to add, rename and remove them.
 */
export const passkeysSection: AccountSection<readonly ListMyPasskeys200PasskeysItem[]> = {
  id: "passkeys",
  title: "account.passkeys.title",
  styles: css`
    ${listStyles}
    .passkey-form {
      display: flex;
      flex-wrap: wrap;
      align-items: flex-end;
      gap: ${t.spacing["2"]};
    }
    .passkey-form zl-field {
      flex: 1 1 12rem;
    }
  `,
  load(context) {
    return context.read((client, init) => {
      return listPasskeys(client, context.projectId, init);
    });
  },
  render(passkeys, context) {
    return html`
      ${
        passkeys.length === 0
          ? html`<slot name="empty" data-empty><p part="note" class="account-note">${context.text("account.passkeys.empty")}</p></slot>`
          : html`<ul part="list" class="account-list">
            ${passkeys.map((passkey) => {
              return renderPasskey(passkey, context);
            })}
          </ul>`
      }
      ${
        context.signInRequired
          ? nothing
          : html`<form
        part="form"
        class="passkey-form"
        data-add-form
        @submit=${(event: SubmitEvent) => {
          event.preventDefault();
          const form = event.currentTarget as HTMLFormElement;
          const name = nameOf(form);
          void context
            .write(
              (client, init) => {
                return register(client, context.projectId, name, init);
              },
              {
                errorMessage: (error) => addRefusal(context, error),
                successMessage: context.text("account.passkeys.saved"),
                action: "add",
              },
            )
            .then((added) => {
              if (added) {
                form.reset();
              }
            });
        }}
      >
        <zl-field
          part="control"
          name="name"
          data-name
          label=${context.text("account.passkeys.name_optional")}
        ></zl-field>
        <zl-button
          part="action"
          type="submit"
          data-add
          label=${context.text("account.passkeys.add")}
          .disabled=${context.busy}
        ></zl-button>
      </form>`
      }
    `;
  },
};
