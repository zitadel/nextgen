import {
  UserConflictError,
  UserPasswordDisabledError,
  UserPasswordHashingBusyError,
  UserPasswordInvalidError,
  UserPasswordPolicyViolationError,
  UserPasswordTooLongError,
  UserRootProtectedError,
  UserSignInRequiredError,
} from "@zitadel/api/generated/errors";
import { css, html, nothing } from "lit";

import type { ZlField } from "../../atoms/zl-field.js";
import { t } from "../../styles/index.js";
import { changeMyPassword, readMyPasswordState } from "../api-client.js";

import { renderConfirmed } from "./confirm.js";
import { errorDetails } from "./errors.js";
import { listStyles } from "./list.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * What the password section reads.
 */
export interface PasswordData {
  /**
   * Whether the user has a password to change. Without one, the section sets a first password
   * instead, which needs no current password.
   */
  readonly hasPassword: boolean;
  /**
   * Whether password sign-in is on for the user. When it is off, the section says so and offers no
   * form, and the page hides the password tab.
   */
  readonly enabled: boolean;
}

/**
 * The rules of the password policy the new password broke, as one sentence each.
 *
 * @param context - The helpers that translate the sentences.
 * @param rules - The failed rules by name, each with the setting it reads.
 * @returns The sentences, empty when the server named no rule known here.
 */
function brokenRules(context: AccountSectionContext, rules: object): string[] {
  return [
    "min_length" in rules
      ? context.text("account.password.min_length", { count: String(rules.min_length) })
      : "",
    "max_length" in rules
      ? context.text("account.password.max_length", { count: String(rules.max_length) })
      : "",
    "history_depth" in rules ? context.text("account.password.history") : "",
  ].filter(Boolean);
}

/**
 * Turns the server's refusal of a password change into what the visitor is told.
 *
 * @param context - The helpers that translate the text.
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function passwordRefusal(context: AccountSectionContext, error: unknown): string | undefined {
  if (error instanceof UserPasswordInvalidError) {
    return context.text("account.password.invalid");
  }
  if (error instanceof UserPasswordPolicyViolationError) {
    const { violations } = errorDetails(error);
    const rules = brokenRules(
      context,
      typeof violations === "object" && violations !== null ? violations : {},
    );
    return [context.text("account.password.policy"), ...rules].join(" ");
  }
  if (error instanceof UserPasswordTooLongError) {
    return context.text("account.password.too_long");
  }
  if (error instanceof UserPasswordHashingBusyError) {
    return context.text("account.password.busy");
  }
  if (error instanceof UserPasswordDisabledError) {
    return context.text("account.password.disabled");
  }
  if (error instanceof UserSignInRequiredError) {
    return context.text("account.password.reauth");
  }
  if (error instanceof UserRootProtectedError) {
    return context.text("account.root_protected");
  }
  if (error instanceof UserConflictError) {
    return context.text("account.password.conflict");
  }
  return undefined;
}

/**
 * Marks each field of the form that is not filled in, and a repeat that does not match the new
 * password, and says whether the form may be sent.
 *
 * The current password is checked only when the form has that field, which it does for a user
 * who has a password. Nothing is sent from here, so a mismatch stops before the confirmation.
 *
 * @param context - The helpers that translate the messages.
 * @param form - The form whose fields are checked.
 * @returns Whether every field is filled in and the two new passwords agree.
 */
function fieldsValid(context: AccountSectionContext, form: HTMLFormElement): boolean {
  const current = form.querySelector<ZlField>('[name="current_password"]');
  const next = form.querySelector<ZlField>('[name="new_password"]');
  const repeat = form.querySelector<ZlField>('[name="repeat_password"]');
  if (!next || !repeat) {
    return false;
  }
  if (current) {
    current.error = current.value ? "" : context.text("account.password.enter_current");
  }
  next.error = next.value ? "" : context.text("account.password.enter_new");
  if (!repeat.value) {
    repeat.error = context.text("account.password.enter_repeat");
  } else {
    repeat.error = repeat.value === next.value ? "" : context.text("account.password.mismatch");
  }
  return ![current, next, repeat].some((field) => {
    return Boolean(field?.error);
  });
}

/**
 * Sends the change, and empties the form once the server accepted it.
 *
 * The fields must pass {@link fieldsValid} first, so nothing is sent with an empty input or a
 * mismatched repeat. The values go from the inputs into the request and nowhere else: no event
 * carries them.
 *
 * @param context - The helpers for calling the API.
 * @param form - The confirmed form.
 */
async function change(context: AccountSectionContext, form: HTMLFormElement): Promise<void> {
  if (!fieldsValid(context, form)) {
    return;
  }
  const current = form.querySelector<ZlField>('[name="current_password"]');
  const next = form.querySelector<ZlField>('[name="new_password"]');
  const repeat = form.querySelector<ZlField>('[name="repeat_password"]');
  if (!next || !repeat) {
    return;
  }
  const passwords = current
    ? {
        current_password: current.value,
        new_password: next.value,
      }
    : {
        new_password: next.value,
      };
  const changed = await context.write(
    (client, init) => {
      return changeMyPassword(client, context.projectId, passwords, init);
    },
    {
      errorMessage: (error) => passwordRefusal(context, error),
      successMessage: current
        ? context.text("account.password.changed")
        : context.text("account.password.set_done"),
      action: "change",
      reload: "always",
    },
  );
  if (changed) {
    if (current) {
      current.value = "";
    }
    next.value = "";
    repeat.value = "";
  }
}

/**
 * Changing the password of the signed-in user, or setting the first one.
 */
export const passwordSection: AccountSection<PasswordData> = {
  id: "password",
  title: "account.password.title",
  styles: css`
    ${listStyles}
    .password {
      display: flex;
      flex-direction: column;
      gap: ${t.spacing["4"]};
    }
  `,
  async load(context) {
    const state = await context.read((client, init) => {
      return readMyPasswordState(client, context.projectId, init);
    });
    return {
      hasPassword: Boolean(state.set_at),
      enabled: state.enabled,
    };
  },
  render(data, context) {
    if (!data.enabled) {
      return html`<p part="state" class="state">
        ${context.text("account.password.disabled")}
      </p>`;
    }
    if (context.signInRequired) {
      return html``;
    }
    const label = data.hasPassword
      ? context.text("account.password.change")
      : context.text("account.password.set");
    return html`
      <form
        part="form"
        class="password"
        novalidate
        @submit=${(event: SubmitEvent) => {
          event.preventDefault();
          const form = event.currentTarget as HTMLFormElement;
          if (fieldsValid(context, form)) {
            context.confirm("change");
          }
        }}
      >
        <input
          class="visually-hidden"
          type="text"
          name="username"
          autocomplete="username"
          readonly
          tabindex="-1"
          aria-hidden="true"
          .value=${context.identifier}
        />
        ${
          data.hasPassword
            ? html`<zl-field
              part="control"
              name="current_password"
              type="password"
              label=${context.text("account.password.current")}
              autocomplete="current-password"
              required
              .passwordToggle=${true}
              .passwordToggleLabel=${context.text("action.show_password")}
            ></zl-field>`
            : nothing
        }
        <zl-field
          part="control"
          name="new_password"
          type="password"
          label=${context.text("account.password.new")}
          autocomplete="new-password"
          required
          .passwordToggle=${true}
          .passwordToggleLabel=${context.text("action.show_password")}
        ></zl-field>
        <zl-field
          part="control"
          name="repeat_password"
          type="password"
          label=${context.text("account.password.repeat")}
          autocomplete="new-password"
          required
          .passwordToggle=${true}
          .passwordToggleLabel=${context.text("action.show_password")}
        ></zl-field>
        ${
          context.confirming === "change"
            ? renderConfirmed(context, {
                key: "change",
                label,
                question: context.text("account.password.change_question"),
                run: (event: Event) => {
                  const form = (event.currentTarget as HTMLElement).closest("form");
                  if (form) {
                    void change(context, form);
                  }
                },
              })
            : html`<zl-button
                part="action"
                type="submit"
                data-ask="change"
                label=${label}
                .loading=${context.busy}
              ></zl-button>`
        }
      </form>
    `;
  },
};
