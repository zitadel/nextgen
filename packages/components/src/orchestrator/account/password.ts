import { apiErrorCode } from "@zitadel/api/runtime/fetch";
import { css, html } from "lit";

import type { ZlField } from "../../atoms/zl-field.js";
import { t } from "../../styles/index.js";
import { changeMyPassword, readMyPasswordState } from "../api-client.js";

import { errorDetails } from "./errors.js";
import type { AccountSection, AccountSectionContext } from "./section.js";

/**
 * What the password section reads.
 */
export interface PasswordData {
  /**
   * Whether the user has a password to change.
   */
  readonly hasPassword: boolean;
}

/**
 * The rules of the password policy the new password broke, as one sentence each.
 *
 * @param context - The helpers that translate the sentences.
 * @param violations - The failed rules by name, each with the setting it reads.
 * @returns The sentences, empty when the server named no rule known here.
 */
function brokenRules(context: AccountSectionContext, violations: unknown): string[] {
  const rules = (violations ?? {}) as Record<string, unknown>;
  const sentences = [];
  if (rules.min_length !== undefined) {
    sentences.push(
      context.text("account.password.min_length", { count: String(rules.min_length) }),
    );
  }
  if (rules.max_length !== undefined) {
    sentences.push(
      context.text("account.password.max_length", { count: String(rules.max_length) }),
    );
  }
  if (rules.history_depth !== undefined) {
    sentences.push(context.text("account.password.history"));
  }
  return sentences;
}

/**
 * Turns the server's refusal of a password change into what the visitor is told.
 *
 * @param context - The helpers that translate the text.
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function passwordRefusal(context: AccountSectionContext, error: unknown): string | undefined {
  switch (apiErrorCode(error)) {
    case "user.password_invalid":
      return context.text("account.password.invalid");
    case "user.password_policy_violation": {
      const rules = brokenRules(context, errorDetails(error).violations);
      return [context.text("account.password.policy"), ...rules].join(" ");
    }
    case "user.password_too_long":
      return context.text("account.password.too_long");
    case "user.password_hashing_busy":
      return context.text("account.password.busy");
    default:
      return undefined;
  }
}

/**
 * Sends the change, and empties the form once the server accepted it.
 *
 * Both inputs must be filled; an empty one is marked and nothing is sent. The values go from the
 * inputs into the request and nowhere else: no event carries them.
 *
 * @param context - The helpers for calling the API.
 * @param form - The submitted form.
 */
async function change(context: AccountSectionContext, form: HTMLFormElement): Promise<void> {
  const current = form.querySelector<ZlField>('[name="current_password"]');
  const next = form.querySelector<ZlField>('[name="new_password"]');
  if (!current || !next) {
    return;
  }
  current.error = current.value ? "" : context.text("account.password.enter_current");
  next.error = next.value ? "" : context.text("account.password.enter_new");
  if (current.error || next.error) {
    return;
  }
  const passwords = {
    current_password: current.value,
    new_password: next.value,
  };
  const changed = await context.write(
    (client, init) => {
      return changeMyPassword(client, context.projectId, passwords, init);
    },
    {
      errorMessage: (error) => passwordRefusal(context, error),
      successMessage: context.text("account.password.changed"),
      action: "change",
    },
  );
  if (changed) {
    current.value = "";
    next.value = "";
  }
}

/**
 * Changing the password of the signed-in user.
 */
export const passwordSection: AccountSection<PasswordData> = {
  id: "password",
  title: "account.password.title",
  styles: css`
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
    return { hasPassword: Boolean(state.set_at) };
  },
  render(data, context) {
    if (!data.hasPassword) {
      return html`<p part="state" class="state">
        ${context.text("account.password.none")}
      </p>`;
    }
    return html`
      <form
        class="password"
        novalidate
        @submit=${(event: SubmitEvent) => {
          event.preventDefault();
          void change(context, event.currentTarget as HTMLFormElement);
        }}
      >
        <zl-field
          name="current_password"
          type="password"
          label=${context.text("account.password.current")}
          autocomplete="current-password"
          required
          .passwordToggle=${true}
        ></zl-field>
        <zl-field
          name="new_password"
          type="password"
          label=${context.text("account.password.new")}
          autocomplete="new-password"
          required
          .passwordToggle=${true}
        ></zl-field>
        <zl-button
          type="submit"
          label=${context.text("account.password.change")}
          .loading=${context.busy}
        ></zl-button>
      </form>
    `;
  },
};
