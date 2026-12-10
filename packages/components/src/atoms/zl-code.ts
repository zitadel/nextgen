import { html, type PropertyValues } from "lit";
import { customElement, property, query, state } from "lit/decorators.js";
import { classMap } from "lit/directives/class-map.js";
import { ifDefined } from "lit/directives/if-defined.js";
import { live } from "lit/directives/live.js";

import codeStyles from "./zl-code.css?inline";

import { emit } from "../internal/emit.js";
import { FormAtom } from "../internal/form-atom.js";
import { nextUid } from "../internal/unique-id.js";
import type { AtomManifest } from "../manifest.js";
import { baseHostStyles, sharedStyles, surfaceStyles } from "../styles/index.js";

import type { ZlSubmitDetail } from "./events.js";

/**
 * Detail of `zl-code-resend`: the code atom asks for a new code. `action` is
 * the flow action whose challenge issued the code, so the orchestrator submits
 * that action again without a proof.
 */
export type ZlCodeResendDetail = { name: string; action: string };

/**
 * Atom: `<zl-code>` — the field for a one-time code: one mailed to the user
 * (`email_code`) or shown by their authenticator app (`totp`).
 *
 * One plain `<input>` rather than a box per digit: paste, the mail app's
 * autofill (`autocomplete="one-time-code"`), password managers and screen
 * readers all handle a single control, and agents fill it like any field.
 * Non-digits are dropped as they are typed and the value stops at `digits`.
 *
 * The value is a secret, so the atom emits nothing that carries it beyond the
 * widget: Enter emits `zl-submit` for `action` without the value (with no
 * `action`, it submits the enclosing form), and the orchestrator reads the
 * code off the atom when it submits.
 *
 * With `resend-label` the atom offers a new code. `resend-after` (seconds)
 * holds the offer back, counting down in `resend-wait-label`, where `{seconds}`
 * stands for the seconds left; then the button emits `zl-code-resend`.
 */
@customElement("zl-code")
export class ZlCode extends FormAtom {
  static override styles = [baseHostStyles, ...surfaceStyles(sharedStyles, codeStyles)];

  @property() accessor label = "";
  @property() accessor value = "";
  @property({ type: Number }) accessor digits = 6;
  @property() accessor action = "";
  @property() accessor error = "";
  @property() accessor help = "";
  @property({ attribute: "resend-label" }) accessor resendLabel = "";
  @property({ attribute: "resend-wait-label" }) accessor resendWaitLabel = "";
  @property({ type: Number, attribute: "resend-after" }) accessor resendAfter = 0;
  @property({ type: Boolean }) accessor required = false;
  @property({ type: Boolean, reflect: true }) accessor invalid = false;

  /** Seconds until a new code may be asked for; 0 once it may. */
  @state() private accessor waitLeft = 0;

  @query(".zr-code__input") private accessor inputEl: HTMLInputElement | null = null;

  private readonly inputId = nextUid("zl-code");
  private timer: ReturnType<typeof setInterval> | undefined;

  override connectedCallback(): void {
    super.connectedCallback();
    this.syncFormState();
    this.startWait();
  }

  override disconnectedCallback(): void {
    super.disconnectedCallback();
    this.stopWait();
  }

  protected readDefaultFormValue(): string {
    return this.getAttribute("value") ?? "";
  }

  override willUpdate(changed: PropertyValues<this>): void {
    if (changed.has("value") || changed.has("required") || changed.has("digits")) {
      this.syncFormState();
    }
  }

  override updated(changed: PropertyValues<this>): void {
    if (changed.has("resendAfter") && changed.get("resendAfter") !== undefined) {
      this.startWait();
    }
  }

  override focus(options?: FocusOptions): void {
    this.inputEl?.focus(options);
  }

  override get formValue(): string {
    const native = this.inputEl ?? this.shadowRoot?.querySelector<HTMLInputElement>("input");
    return native ? native.value : this.value;
  }

  override set formValue(value: string) {
    this.value = this.clean(value);
    const native = this.inputEl ?? this.shadowRoot?.querySelector<HTMLInputElement>("input");
    if (native && native.value !== this.value) {
      native.value = this.value;
    }
    this.syncFormState();
  }

  override render() {
    const errorId = `${this.inputId}-error`;
    const helpId = `${this.inputId}-help`;
    const showError = Boolean(this.error);
    const showHelp = Boolean(this.help) && !showError;
    const describedBy = [showError ? errorId : null, showHelp ? helpId : null]
      .filter(Boolean)
      .join(" ");
    const rootClass = classMap({
      "zr-code": true,
      "zr-code--invalid": this.invalid || showError,
    });
    const offersResend = this.resendLabel !== "";
    const waiting = this.waitLeft > 0;
    return html`
      <div class=${rootClass} part="root">
        ${
          this.label
            ? html`<label class="zr-code__label" part="label" for=${this.inputId}>${this.label}</label>`
            : null
        }
        <input
          class="zr-code__input"
          part="input"
          id=${this.inputId}
          data-testid=${ifDefined(this.nativeTestId("code", "input"))}
          name=${this.name}
          type="text"
          inputmode="numeric"
          autocomplete="one-time-code"
          spellcheck="false"
          maxlength=${this.digits}
          pattern=${`[0-9]{${this.digits}}`}
          .value=${live(this.value)}
          ?required=${this.required}
          ?disabled=${this.isDisabled}
          aria-invalid=${this.invalid || showError ? "true" : "false"}
          aria-describedby=${ifDefined(describedBy || undefined)}
          @input=${this.handleInput}
          @keydown=${this.handleKeyDown}
        />
        <div class="zr-code__help" part="help" id=${helpId} ?hidden=${!showHelp}>${this.help}</div>
        <div class="zr-code__error" part="error" id=${errorId} role="alert" ?hidden=${!showError}>
          ${this.error}
        </div>
        <button
          class="zr-code__resend zr-focus-ring"
          part="resend"
          type="button"
          ?hidden=${!offersResend}
          ?disabled=${waiting || this.isDisabled}
          aria-live="polite"
          @click=${this.handleResend}
        >
          ${waiting ? this.waitText() : this.resendLabel}
        </button>
      </div>
    `;
  }

  private waitText(): string {
    const template = this.resendWaitLabel || this.resendLabel;
    return template.replace("{seconds}", String(this.waitLeft));
  }

  private clean(value: string): string {
    return value.replace(/\D/g, "").slice(0, Math.max(1, this.digits));
  }

  private syncFormState(): void {
    const value = this.inputEl?.value ?? this.value;
    this.internals.setFormValue?.(value);
    const complete = new RegExp(`^[0-9]{${this.digits}}$`).test(value);
    if (this.required && value === "") {
      this.internals.setValidity?.({ valueMissing: true }, "Please fill out this field.");
    } else if (value !== "" && !complete) {
      this.internals.setValidity?.({ patternMismatch: true }, "Please enter the whole code.");
    } else {
      this.internals.setValidity?.({});
    }
  }

  private handleInput = (event: Event): void => {
    const input = event.target as HTMLInputElement;
    const cleaned = this.clean(input.value);
    if (cleaned !== input.value) {
      input.value = cleaned;
    }
    this.value = cleaned;
    this.syncFormState();
    this.dispatchNativeChange();
  };

  private handleKeyDown = (event: KeyboardEvent): void => {
    if (event.key !== "Enter" || event.isComposing) return;
    if (event.shiftKey || event.altKey || event.metaKey || event.ctrlKey) return;
    event.preventDefault();
    // The code belongs to the action that issued it, which need not be the
    // step's primary one: Enter asks for that action. Without one, Enter
    // submits the enclosing form as a field's does.
    const form = this.internals.form;
    if (!this.action && form) {
      HTMLFormElement.prototype.requestSubmit.call(form);
      return;
    }
    emit<ZlSubmitDetail>(this, "zl-submit", { action: this.action || null });
  };

  private handleResend = (): void => {
    if (this.waitLeft > 0 || this.isDisabled) return;
    emit<ZlCodeResendDetail>(
      this,
      "zl-code-resend",
      { name: this.name, action: this.action },
      { composed: false },
    );
  };

  private startWait(): void {
    this.stopWait();
    this.waitLeft = Math.max(0, Math.floor(this.resendAfter));
    if (this.waitLeft === 0) return;
    this.timer = setInterval(() => {
      this.waitLeft = Math.max(0, this.waitLeft - 1);
      if (this.waitLeft === 0) this.stopWait();
    }, 1000);
  }

  private stopWait(): void {
    if (this.timer !== undefined) {
      clearInterval(this.timer);
      this.timer = undefined;
    }
  }
}

export const zlCodeManifest: AtomManifest = {
  tag: "zl-code",
  attrs: [
    "name",
    "label",
    "value",
    "digits",
    "action",
    "error",
    "help",
    "resend-label",
    "resend-wait-label",
    "resend-after",
    "data-testid",
    "required",
    "disabled",
    "invalid",
  ],
  parts: ["root", "label", "input", "help", "error", "resend"],
  slots: [],
  events: ["zl-submit", "zl-code-resend"],
} as const;

declare global {
  interface HTMLElementTagNameMap {
    "zl-code": ZlCode;
  }
}
