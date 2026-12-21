import { html, nothing } from "lit";

import type { ZlFieldInputDetail } from "../../atoms/zl-field.js";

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
   * The item the action acts on, such as the name of the session it signs out. The button's
   * accessible name then says which item it is, not only its label. Leave it out for an action
   * that is not on one item.
   */
  readonly item?: string;
  /**
   * What the visitor is asked, saying what the action ends.
   */
  readonly question: string;
  /**
   * The text the visitor must type before the button runs the action, such as the name of the
   * action. Leave it out for an action that needs only the button.
   */
  readonly typed?: TypedConfirmation;
  /**
   * Runs the action once the visitor confirmed it. It receives the click of the confirming button,
   * so an action can find the form it sits in.
   */
  readonly run: (event: Event) => void;
}

/**
 * The text an action asks the visitor to type, and the label of the field that asks for it.
 */
export interface TypedConfirmation {
  /**
   * The text to type, compared trimmed and case-insensitively.
   */
  readonly phrase: string;
  /**
   * The label of the field the text is typed into.
   */
  readonly label: string;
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
  if (context.signInRequired) {
    return nothing;
  }
  if (context.confirming !== action.key) {
    return html`<zl-button
      part="action"
      data-ask=${action.key}
      hierarchy="outline"
      size="small"
      label=${action.label}
      .accessibleName=${action.item === undefined ? undefined : context.text("account.row_action", { action: action.label, item: action.item })}
      .disabled=${context.busy}
      @click=${() => {
        context.confirm(action.key);
      }}
    ></zl-button>`;
  }
  const typed = action.typed;
  const ready =
    typed === undefined || context.typed.trim().toLowerCase() === typed.phrase.toLowerCase();
  return html`
    <div
      part="confirm"
      class="account-confirm"
      role="group"
      aria-describedby="confirm-${action.key}-question"
    >
      <span part="confirm-question" id="confirm-${action.key}-question">${action.question}</span>
      ${
        typed
          ? html`<zl-field
              part="control"
              name="phrase"
              data-phrase
              data-focus
              label=${typed.label}
              @zl-input=${(event: CustomEvent<ZlFieldInputDetail>) => {
                context.type(event.detail.value);
              }}
              @keydown=${(event: KeyboardEvent) => {
                if (event.key === "Enter" && !event.isComposing && ready) {
                  action.run(event);
                }
              }}
            ></zl-field>`
          : nothing
      }
      <div part="actions" class="account-actions">
        <zl-button
          part="action"
          data-confirm
          size="small"
          label=${action.label}
          .disabled=${!ready}
          @click=${(event: Event) => {
            if (ready) {
              action.run(event);
            }
          }}
        ></zl-button>
        <zl-button
          part="action"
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
