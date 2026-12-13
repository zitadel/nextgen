import { html } from "lit";

import type { AccountSectionContext } from "./section.js";

/**
 * An action that cannot be undone, so the visitor is asked before it runs.
 */
export interface ConfirmedAction {
  /**
   * Names the action within its section, such as the ID of the item it removes.
   */
  readonly key: string;
  /**
   * The text of the button that starts it.
   */
  readonly label: string;
  /**
   * What the visitor is asked, saying what the action ends.
   */
  readonly question: string;
  /**
   * Runs the action once the visitor confirmed it. It receives the click of the confirming button,
   * so an action can find the form it sits in.
   */
  readonly run: (event: Event) => void;
}

/**
 * Draws the button of an action, or, once pressed, the question with a button to go ahead and one
 * to cancel. Needs the styles of `list.ts`.
 *
 * @param context - The section's context, which remembers what is being asked.
 * @param action - The action.
 * @returns The button or the question.
 */
export function renderConfirmed(context: AccountSectionContext, action: ConfirmedAction) {
  if (context.confirming !== action.key) {
    return html`<zl-button
      data-ask=${action.key}
      hierarchy="outline"
      size="small"
      label=${action.label}
      .disabled=${context.busy}
      @click=${() => {
        context.confirm(action.key);
      }}
    ></zl-button>`;
  }
  return html`
    <div class="account-confirm" role="group" aria-label=${action.question}>
      <span>${action.question}</span>
      <div class="account-actions">
        <zl-button data-confirm size="small" label=${action.label} @click=${action.run}></zl-button>
        <zl-button
          data-cancel
          data-focus
          hierarchy="outline"
          size="small"
          label=${context.text("action.cancel")}
          @click=${() => {
            context.confirm("");
          }}
        ></zl-button>
      </div>
    </div>
  `;
}
