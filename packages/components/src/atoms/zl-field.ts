import type { CreateFlow201StepFieldsItemType } from "@zitadel/api/generated/model";
import { html, nothing, type PropertyValues } from "lit";
import { customElement, property, query, state } from "lit/decorators.js";
import { classMap } from "lit/directives/class-map.js";
import { ifDefined } from "lit/directives/if-defined.js";
import { live } from "lit/directives/live.js";

import fieldStyles from "./zl-field.css?inline";

import { emit } from "../internal/emit.js";
import { FormAtom } from "../internal/form-atom.js";
import { hookName } from "../internal/hook-name.js";
import { nextUid } from "../internal/unique-id.js";
import type { AtomManifest } from "../manifest.js";
import { baseHostStyles, sharedStyles, surfaceStyles } from "../styles/index.js";

import type { ZlSubmitDetail } from "./events.js";
import "./zl-icon.js";
import type { IconName } from "./zl-icon.js";

/**
 * Alias of the orval-generated wire enum for field types so the atom's
 * accepted `type` values track the API contract exactly.
 */
export type ZlFieldType = CreateFlow201StepFieldsItemType;

/** The HTML input for a wire type: the same name, except for `date_time`. */
function nativeInputType(type: ZlFieldType): string {
  return type === "date_time" ? "datetime-local" : type;
}

/** Detail shape emitted by the `zl-input` event (input + clear). */
export type ZlFieldInputDetail = { name: string; value: string };

/**
 * Atom: `<zl-field>` — labelled input bound to a step `field`. The shadcn
 * `Field` + `Input` pair, re-skinned with our tokens.
 *
 *   root         flex column, 12px gap
 *   label row    label, plus an optional right-aligned "Forgot your password?"
 *                link — the design puts it here rather than under the control
 *   input        36px tall, 10px/4px padding, `--zl-radius-md`, a
 *                `--zl-input` edge over `--zl-input-fill`
 *   focus        the edge takes `--zl-ring` and a 3px ring sits outside it
 *   trailing     cross (clear) | alert-circle (error) | check (success), or
 *                eye / eye-off on a password field with `passwordToggle` — the
 *                toggle takes the slot in every state, so the field never
 *                shows two icons. The clear button is a pointer-only affordance
 *                (`tabindex="-1"`) — keyboard users clear via the input
 *                itself — drawn only while there is something to clear; an
 *                empty field keeps its space, so text does not shift when
 *                typing starts. The toggle has no keyboard equivalent, so it
 *                sits in the tab order right after the input.
 *   description  14/20 in `--zl-muted-foreground`
 *   read-only    `--zl-muted` fill at full contrast, no hover edge and no
 *                clear button; still focusable and still submitted
 *
 * Form participation: `<zl-field>` is a form-associated custom element.
 *
 * @fires {CustomEvent<ZlFieldInputDetail>} zl-input - The field value changed; carries the field name and value.
 * @fires {CustomEvent<ZlSubmitDetail>} zl-submit - A field affordance (e.g. forgot-password) requests a flow action.
 */
@customElement("zl-field")
export class ZlField extends FormAtom {
  static override styles = [baseHostStyles, ...surfaceStyles(sharedStyles, fieldStyles)];

  @property() accessor label = "";
  @property() accessor type: ZlFieldType = "text";
  @property() accessor value = "";
  @property() accessor placeholder = "";
  @property() accessor autocomplete: string | undefined = undefined;
  @property() accessor pattern: string | undefined = undefined;
  @property() accessor error = "";
  @property() accessor success = "";
  /** Accessible name for the native input when there is no visible `label`. */
  @property({ attribute: "aria-label" }) accessor ariaLabelText: string | undefined = undefined;
  @property({ attribute: "forgot-password-href" }) accessor forgotPasswordHref: string | undefined =
    undefined;
  @property({ attribute: "forgot-password-label" }) accessor forgotPasswordLabel =
    "Forgot password?";
  /**
   * Flow action the forgot-password link runs. Set it and the link stops being
   * a navigation and becomes a step transition, emitting `zl-submit` like a
   * button does — the orchestrator's click delegation can't reach it, because
   * an event crossing this shadow boundary retargets to the host and its
   * `[data-action]` lookup finds nothing.
   */
  @property({ attribute: "forgot-password-action" }) accessor forgotPasswordAction:
    | string
    | undefined = undefined;
  @property({ type: Boolean, attribute: "trailing-icon" }) accessor trailingIcon = true;
  /**
   * Offer a show/hide button on a `type="password"` field. Property-only and
   * left out of the manifest: `<zitadel-login>` sets it on its fields after
   * each render from its own `suppress-password-toggle`, so neither a
   * template nor markup decides it.
   */
  @property({ attribute: false }) accessor passwordToggle = false;
  /**
   * The toggle's accessible name. It stays the same in both states and
   * `aria-pressed` carries the state, as the APG toggle-button pattern asks:
   * a name that flips alongside `aria-pressed` would read "Hide, pressed".
   */
  @property({ attribute: false }) accessor passwordToggleLabel = "Show password";
  @property({ type: Boolean }) accessor required = false;
  @property({ type: Boolean, reflect: true, attribute: "readonly" }) accessor readOnly = false;
  @property({ type: Boolean, reflect: true }) accessor invalid = false;
  /**
   * What the field says when its native input holds text the browser cannot read as a value, such as
   * a partly typed date. The host passes the translated text. Empty uses the browser's own message.
   */
  @property({ attribute: "bad-input-message" }) accessor badInputMessage = "";

  /** Whether a toggle-enabled password field currently shows its value. */
  @state() private accessor revealed = false;
  /** Whether the bad-input message shows: once the field is left, or the form is submitted. */
  @state() private accessor badInputReported = false;
  @state() private accessor hasHelp = false;
  @state() private accessor hasSuffixSlot = false;

  @query(".zr-field__input") private accessor inputEl: HTMLInputElement | null = null;

  private readonly inputId = nextUid("zl-field");

  override connectedCallback(): void {
    super.connectedCallback();
    this.syncFormState();
    this.addEventListener("invalid", this.handleInvalid);
  }

  protected readDefaultFormValue(): string {
    return this.getAttribute("value") ?? "";
  }

  override willUpdate(changed: PropertyValues<this>): void {
    if (changed.has("value") || changed.has("required") || changed.has("error")) {
      this.syncFormState();
    }
    // Whenever the button is not drawn there is no way to hide the value
    // again, so it must not stay revealed.
    if (this.revealed && !this.toggleShown) {
      this.revealed = false;
    }
  }

  /**
   * Form-associated lifecycle: the browser calls this whenever the owning
   * form changes, including `null` on removal. The submit listener lives on
   * the form because every submit path — a submit button and Enter alike —
   * ends in `form.requestSubmit()`, which dispatches `submit` synchronously.
   */
  formAssociatedCallback(form: HTMLFormElement | null): void {
    this.associatedForm?.removeEventListener("submit", this.concealOnSubmit, true);
    this.associatedForm = form;
    form?.addEventListener("submit", this.concealOnSubmit, true);
  }

  private associatedForm: HTMLFormElement | null = null;

  /**
   * Hide the value before the submit event reaches anyone else on the form.
   * Setting `revealed` alone is not enough: Lit applies it on a later
   * microtask, after the submit has already been dispatched with the input
   * still `type="text"`.
   */
  private concealOnSubmit = (): void => {
    if (!this.revealed) return;
    this.revealed = false;
    if (this.inputEl) this.inputEl.type = nativeInputType(this.type);
  };

  override formResetCallback(): void {
    this.revealed = false;
    super.formResetCallback();
  }

  /**
   * Whether the show/hide button is drawn. It lives in the trailing slot, so
   * a filled `suffix` or a disabled field leaves it out.
   */
  private get toggleShown(): boolean {
    return (
      this.passwordToggle === true &&
      this.type === "password" &&
      !this.hasSuffixSlot &&
      !this.isDisabled
    );
  }

  override focus(options?: FocusOptions): void {
    this.inputEl?.focus(options);
  }

  override get formValue(): string {
    const native = this.inputEl ?? this.shadowRoot?.querySelector<HTMLInputElement>("input");
    return native ? native.value : this.value;
  }

  override set formValue(value: string) {
    this.value = value;
    const native = this.inputEl ?? this.shadowRoot?.querySelector<HTMLInputElement>("input");
    if (native && native.value !== value) {
      native.value = value;
    }
  }

  override render() {
    const labelId = `${this.inputId}-label`;
    const errorId = `${this.inputId}-error`;
    const successId = `${this.inputId}-success`;
    const helpId = `${this.inputId}-help`;
    const errorText = this.displayedError;
    const showError = Boolean(errorText);
    const showSuccess = Boolean(this.success) && !showError && !this.invalid;
    // The error takes the help text's place while it shows, so the field
    // carries one message under it at a time.
    const showHelp = this.hasHelp && !showError;
    const describedBy = [
      showError ? errorId : null,
      showSuccess ? successId : null,
      showHelp ? helpId : null,
    ]
      .filter(Boolean)
      .join(" ");
    const rootClass = classMap({
      "zr-field": true,
      "zr-field--invalid": this.invalid || showError,
      "zr-field--success": showSuccess,
      "zr-field--disabled": this.isDisabled,
      "zr-field--readonly": this.readOnly,
    });
    // A revealed password is a `type="text"` input, which browsers hand to
    // spellcheck and autocorrect — and "enhanced" spellcheck sends the text to
    // a cloud service. Opting out whenever the toggle is drawn covers that.
    const toggleShown = this.toggleShown;
    // A read-only field keeps the error and success icons but not the clear
    // button, which would change the value. The password toggle stays: it
    // only changes what is shown, not what is submitted.
    const showDefaultTrailing =
      toggleShown ||
      (this.trailingIcon &&
        !this.hasSuffixSlot &&
        !this.isDisabled &&
        (!this.readOnly || this.invalid || showError || showSuccess));
    const trailing = toggleShown
      ? this.renderPasswordToggle()
      : showDefaultTrailing
        ? this.renderTrailingIcon()
        : null;
    const wrapClass = classMap({
      "zr-field__wrap": true,
      "zr-field__wrap--trailing": showDefaultTrailing,
      "zr-field__wrap--toggle": toggleShown,
    });

    return html`
      <div class=${rootClass} part="root">
        ${this.renderLabelRow(labelId)}
        <div class=${wrapClass} part="input-wrap">
          <slot name="prefix"></slot>
          <input
            class="zr-field__input"
            part="input"
            id=${this.inputId}
            data-testid=${ifDefined(this.nativeInputTestId())}
            name=${this.name}
            type=${this.revealed ? "text" : nativeInputType(this.type)}
            spellcheck=${ifDefined(toggleShown ? "false" : undefined)}
            autocapitalize=${ifDefined(toggleShown ? "off" : undefined)}
            autocorrect=${ifDefined(toggleShown ? "off" : undefined)}
            .value=${live(this.value)}
            placeholder=${this.placeholder}
            autocomplete=${ifDefined(this.autocomplete)}
            pattern=${ifDefined(this.pattern)}
            ?required=${this.required}
            ?disabled=${this.isDisabled}
            ?readonly=${this.readOnly}
            aria-label=${ifDefined(this.label ? undefined : this.ariaLabelText)}
            aria-invalid=${this.invalid || showError ? "true" : "false"}
            aria-describedby=${describedBy || nothing}
            @input=${this.handleInput}
            @change=${this.handleChange}
            @keyup=${this.revalidate}
            @focusout=${this.revalidate}
            @keydown=${this.handleKeyDown}
          />
          <slot name="suffix" @slotchange=${this.handleSuffixSlotChange}></slot>
          ${trailing}
        </div>
        <div class="zr-field__help" part="help" id=${helpId} ?hidden=${!showHelp}>
          <slot name="help" @slotchange=${this.handleHelpSlotChange}></slot>
        </div>
        <div
          class="zr-field__success"
          part="success"
          id=${successId}
          role="status"
          ?hidden=${!showSuccess}
        >
          ${this.success}
        </div>
        <div class="zr-field__error zr-inline-error" part="error" id=${errorId} role="alert" ?hidden=${!showError}>
          ${errorText}
        </div>
      </div>
    `;
  }

  private renderLabelRow(labelId: string) {
    if (!this.label) {
      return null;
    }
    const label = html`
      <label class="zr-field__label" part="label" id=${labelId} for=${this.inputId}>
        <span>${this.label}</span>
        ${this.required ? html`<span class="zr-field__required" aria-hidden="true">*</span>` : null}
      </label>
    `;
    if (!this.forgotPasswordHref) {
      return label;
    }
    return html`
      <div class="zr-field__label-row" part="label-row">
        ${label}
        <a
          class="zr-field__link zr-focus-ring"
          part="forgot-link"
          href=${this.forgotPasswordHref}
          @click=${this.onForgotPasswordClick}
          >${this.forgotPasswordLabel}</a
        >
      </div>
    `;
  }

  private renderTrailingIcon() {
    let iconName: IconName = "cross";
    let tone: "default" | "error" | "success" = "default";
    let clearable = true;

    if (this.invalid || this.displayedError) {
      iconName = "alert-circle";
      tone = "error";
      clearable = false;
    } else if (this.success) {
      iconName = "check";
      tone = "success";
      clearable = false;
    }

    // A Clear button on an empty field does nothing, yet a pointer user still
    // reads it as a control and a screen reader still lists it.
    if (clearable && this.value === "") {
      return null;
    }

    const icon = html`<zl-icon name=${iconName} size="16" tone=${tone} decorative></zl-icon>`;

    if (!clearable) {
      return html`<span class="zr-field__trailing" part="trailing-icon">${icon}</span>`;
    }

    return html`
      <span class="zr-field__trailing" part="trailing-icon">
        <button
          type="button"
          class="zr-field__trailing-action zr-focus-ring"
          part="trailing-action"
          aria-label="Clear"
          tabindex="-1"
          ?disabled=${this.isDisabled}
          @click=${this.handleClear}
        >
          ${icon}
        </button>
      </span>
    `;
  }

  private renderPasswordToggle() {
    return html`
      <span class="zr-field__trailing zr-field__trailing--toggle" part="trailing-icon">
        <button
          type="button"
          class="zr-field__trailing-action zr-focus-ring"
          part="trailing-action password-toggle"
          aria-label=${this.passwordToggleLabel}
          aria-pressed=${this.revealed ? "true" : "false"}
          aria-controls=${this.inputId}
          title=${this.passwordToggleLabel}
          @mousedown=${this.keepInputFocus}
          @click=${this.handlePasswordToggle}
        >
          <zl-icon name=${this.revealed ? "eye-off" : "eye"} size="16" decorative></zl-icon>
        </button>
      </span>
    `;
  }

  /**
   * A pointer press would move focus to the button and blur the field
   * mid-typing, so focus stays in the input. Keyboard users reach the button
   * with Tab, and focus stays on it so they hear the new state.
   */
  private keepInputFocus = (event: MouseEvent): void => {
    event.preventDefault();
  };

  private handlePasswordToggle = async (): Promise<void> => {
    const input = this.inputEl;
    // Chrome drops the caret to 0 when a focused input's type changes while
    // the click that caused it is still being handled — which is always the
    // case here, since Lit renders in a microtask of this click. So carry the
    // selection across the change.
    const start = input?.selectionStart ?? null;
    const end = input?.selectionEnd ?? null;
    const direction = input?.selectionDirection ?? undefined;
    this.revealed = !this.revealed;
    await this.updateComplete;
    if (input && start !== null && end !== null) {
      // The reset is lazy: Chrome applies it when it next lays the input out.
      // Forcing that layout first makes the restore stick, without a frame
      // where the caret sits at 0.
      void input.offsetWidth;
      input.setSelectionRange(start, end, direction);
    }
  };

  /** Whether the native input holds text the browser cannot read, such as a partly typed date. */
  private get hasBadInput(): boolean {
    return this.inputEl?.validity.badInput === true;
  }

  /** The error the field shows: the one the host set, else the bad-input message once reported. */
  private get displayedError(): string {
    if (this.error) {
      return this.error;
    }
    return this.hasBadInput && this.badInputReported ? this.badInputText : "";
  }

  private get badInputText(): string {
    return this.badInputMessage || (this.inputEl?.validationMessage ?? "");
  }

  private syncFormState(): void {
    this.internals.setFormValue?.(this.hasBadInput ? null : this.value);
    if (this.required && !this.value) {
      this.internals.setValidity?.({ valueMissing: true }, "Please fill out this field.");
    } else if (this.error) {
      this.internals.setValidity?.({ customError: true }, this.error);
    } else if (this.hasBadInput) {
      this.internals.setValidity?.({ badInput: true }, this.badInputText);
    } else {
      this.internals.setValidity?.({});
    }
  }

  private handleHelpSlotChange = (event: Event): void => {
    const slot = event.target as HTMLSlotElement;
    this.hasHelp = slot.assignedNodes({ flatten: true }).length > 0;
  };

  private handleSuffixSlotChange = (event: Event): void => {
    const slot = event.target as HTMLSlotElement;
    this.hasSuffixSlot = slot.assignedNodes({ flatten: true }).length > 0;
  };

  private handleClear = (): void => {
    this.value = "";
    emit<ZlFieldInputDetail>(
      this,
      "zl-input",
      { name: this.name, value: this.value },
      { composed: false },
    );
    this.syncFormState();
    this.dispatchNativeInput();
    this.inputEl?.focus();
  };

  /**
   * With no `forgot-password-action` the link is a plain navigation and this
   * does nothing — a tenant pointing it at their own recovery page still gets
   * an ordinary anchor, middle-click and all.
   */
  private onForgotPasswordClick = (event: MouseEvent): void => {
    if (!this.forgotPasswordAction) return;
    event.preventDefault();
    emit<ZlSubmitDetail>(this, "zl-submit", { action: this.forgotPasswordAction });
  };

  private handleInput = (event: Event): void => {
    event.stopPropagation();
    const input = event.target as HTMLInputElement;
    this.value = input.value;
    this.syncFormState();
    this.requestUpdate();
    emit<ZlFieldInputDetail>(
      this,
      "zl-input",
      { name: this.name, value: this.value },
      { composed: false },
    );
    this.dispatchNativeInput(event);
  };

  private handleChange = (event: Event): void => {
    event.stopPropagation();
    const input = event.target as HTMLInputElement;
    this.value = input.value;
    this.syncFormState();
    this.requestUpdate();
    this.dispatchNativeChange();
  };

  /**
   * A partly typed date fires no input event, since its value stays empty, so the
   * validity of the native input is read again after each key and when focus leaves it.
   */
  private revalidate = (event: Event): void => {
    this.syncFormState();
    if (!this.hasBadInput) {
      this.badInputReported = false;
    } else if (event.type === "focusout") {
      this.badInputReported = true;
    }
    this.requestUpdate();
  };

  private handleInvalid = (): void => {
    if (this.hasBadInput) {
      this.badInputReported = true;
    }
  };

  private handleKeyDown = (event: KeyboardEvent): void => {
    if (
      event.key === "Enter" &&
      !event.isComposing &&
      !event.shiftKey &&
      !event.altKey &&
      !event.metaKey &&
      !event.ctrlKey
    ) {
      const form = this.internals.form;
      if (form) {
        event.preventDefault();
        // A listed element named requestSubmit or reset shadows the form's
        // method through named access, so the prototype is called.
        HTMLFormElement.prototype.requestSubmit.call(form);
      }
    }
  };

  private nativeInputTestId(): string | undefined {
    // Field host hooks use zitadel-field-*; native hooks can be name-first
    // without colliding with the host, unlike action buttons. The hook
    // token is normalised (x-auth-methods#password → password) while
    // `name` stays the raw form key.
    return this.nativeTestId("input", "input", hookName(this.name));
  }

  private dispatchNativeInput(source?: Event): void {
    if (typeof InputEvent === "function") {
      const input = source instanceof InputEvent ? source : undefined;
      this.dispatchEvent(
        new InputEvent("input", {
          bubbles: true,
          composed: true,
          data: input?.data ?? null,
          inputType: input?.inputType ?? "",
          isComposing: input?.isComposing ?? false,
        }),
      );
      return;
    }
    this.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
  }
}

/**
 * The manifest of `<zl--field>`: its attributes, parts, slots and events.
 */
export const zlFieldManifest: AtomManifest = {
  tag: "zl-field",
  consumes: { field: { required: true } },
  attrs: [
    "name",
    "label",
    "type",
    "value",
    "placeholder",
    "autocomplete",
    "pattern",
    "aria-label",
    "data-testid",
    "required",
    "disabled",
    "readonly",
    "invalid",
    "error",
    "bad-input-message",
    "success",
    "forgot-password-href",
    "forgot-password-label",
    "forgot-password-action",
    "trailing-icon",
  ],
  parts: [
    "root",
    "label",
    "label-row",
    "forgot-link",
    "input-wrap",
    "input",
    "trailing-icon",
    "trailing-action",
    "password-toggle",
    "help",
    "success",
    "error",
  ],
  slots: ["prefix", "suffix", "help"],
  events: ["zl-input", "zl-submit"],
} as const;

declare global {
  interface HTMLElementTagNameMap {
    "zl-field": ZlField;
  }
}
