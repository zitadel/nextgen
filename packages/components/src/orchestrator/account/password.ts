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
 * @param violations - The failed rules by name, each with the setting it reads.
 * @returns The sentences, empty when the server named no rule known here.
 */
function brokenRules(violations: unknown): string[] {
  const rules = (violations ?? {}) as Record<string, unknown>;
  const sentences = [];
  if (rules.min_length !== undefined) {
    sentences.push(`Use at least ${rules.min_length} characters.`);
  }
  if (rules.max_length !== undefined) {
    sentences.push(`Use at most ${rules.max_length} characters.`);
  }
  if (rules.history_depth !== undefined) {
    sentences.push("Choose a password you have not used recently.");
  }
  return sentences;
}

/**
 * Turns the server's refusal of a password change into what the visitor is told.
 *
 * @param error - What the request rejected with.
 * @returns The text, or `undefined` for the general one.
 */
function passwordRefusal(error: unknown): string | undefined {
  switch (apiErrorCode(error)) {
    case "user.password_invalid":
      return "The current password is wrong.";
    case "user.password_policy_violation": {
      const rules = brokenRules(errorDetails(error).violations);
      return ["The new password does not meet the password policy.", ...rules].join(" ");
    }
    case "user.password_too_long":
      return "The new password is too long.";
    case "user.password_hashing_busy":
      return "The server is busy. Please try again in a moment.";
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
  current.error = current.value ? "" : "Enter your current password.";
  next.error = next.value ? "" : "Enter a new password.";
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
      errorMessage: passwordRefusal,
      successMessage: "Your password was changed.",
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
  title: "Password",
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
        You do not have a password. A first password cannot be set here.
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
          label="Current password"
          autocomplete="current-password"
          required
          .passwordToggle=${true}
        ></zl-field>
        <zl-field
          name="new_password"
          type="password"
          label="New password"
          autocomplete="new-password"
          required
          .passwordToggle=${true}
        ></zl-field>
        <zl-button type="submit" label="Change password" .loading=${context.busy}></zl-button>
      </form>
    `;
  },
};
