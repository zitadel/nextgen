import { LitElement, html, nothing } from "lit";
import { customElement, property } from "lit/decorators.js";
import { classMap } from "lit/directives/class-map.js";

import buttonStyles from "./zl-button.css?inline";

import { emit } from "../internal/emit.js";
import type { AtomManifest } from "../manifest.js";
import { baseHostStyles, surfaceStyles } from "../styles/index.js";

import type { ZlSubmitDetail } from "./events.js";
import "./zl-icon.js";

/**
 * Atom: `<zl-button>` — every button variant in a single atom.
 *
 * Variant axes, matching the design system's own:
 *   - hierarchy: primary | secondary | outline | text
 *   - size:      medium (36 × auto) | small (32 × auto)
 *   - state:     enabled / hovered / focused / pressed / disabled
 *                (derived from interaction, not props)
 *   - slots:     `leading` icon, `trailing` icon, default for the label.
 *                When `loading` is set the trailing slot is replaced with a
 *                spinning ring.
 *
 * Form-associated so it can participate in the orchestrator's `<form>`
 * exactly like a native `<button>`. Setting `type="submit"` triggers
 * `form.requestSubmit()` on click; setting `type="reset"` calls
 * `form.reset()`. Otherwise the click event bubbles for SPA listeners.
 *
 * The atom always renders a real `<button>` inside the shadow root —
 * `delegatesFocus` ensures Tab lands on it and `<zl-field>`'s
 * Enter-to-submit pipe still fires the host form.
 *
 * @fires {CustomEvent<ZlSubmitDetail>} zl-submit - A non-submit or form-less button was activated; carries the flow `action`.
 */
@customElement("zl-button")
export class ZlButton extends LitElement {
  static formAssociated = true;

  static override shadowRootOptions: ShadowRootInit = {
    ...LitElement.shadowRootOptions,
    delegatesFocus: true,
  };

  static override styles = [baseHostStyles, ...surfaceStyles(buttonStyles)];

  @property({ reflect: true }) accessor hierarchy: "primary" | "secondary" | "outline" | "text" =
    "primary";

  @property({ reflect: true }) accessor size: "medium" | "small" = "medium";

  @property() accessor type: "button" | "submit" | "reset" = "button";

  @property() accessor action: string | undefined = undefined;

  @property({ type: Boolean }) accessor loading = false;

  @property({ type: Boolean, reflect: true }) accessor disabled = false;

  @property({ type: Boolean, reflect: true }) accessor block = false;

  @property() accessor label: string | undefined = undefined;

  /**
   * The accessible name of the button, for a button whose visible label does not say what it acts
   * on, such as a "Remove" in a list of items. Left unset, the name is the label.
   */
  @property({ attribute: "accessible-name" }) accessor accessibleName: string | undefined =
    undefined;

  @property({ attribute: "data-testid" }) accessor testId: string | undefined = undefined;

  /**
   * Forces a visual interaction state on the inner button, projected to its
   * `data-state` attribute. Stories only; reactive so toggling the host
   * attribute re-renders.
   */
  @property({ attribute: "data-state" }) accessor forcedState: string | null = null;

  private readonly internals: ElementInternals;

  constructor() {
    super();
    this.internals = this.attachInternals();
  }

  override connectedCallback(): void {
    super.connectedCallback();
    this.addEventListener("click", this.handleHostClick);
  }

  override disconnectedCallback(): void {
    this.removeEventListener("click", this.handleHostClick);
    super.disconnectedCallback();
  }

  override focus(options?: FocusOptions): void {
    this.shadowRoot?.querySelector<HTMLButtonElement>("button")?.focus(options);
  }

  override render() {
    const hierarchy = this.stringOption("hierarchy", this.hierarchy, "primary");
    const size = this.stringOption("size", this.size, "medium");
    const type = this.buttonType();
    const loading = this.loading;
    const disabled = this.disabled;
    const block = this.block;
    const label = this.stringOption("label", this.label);
    const blocked = disabled || loading;
    // If `label` is provided, render the text directly and treat the default
    // slot as a fallback (avoids the whitespace-only slot bug where indentation
    // between `<zl-icon slot="leading">` tags marks the default slot as
    // "assigned" with text nodes, suppressing slot fallback content).
    const body = label !== undefined ? html`<span>${label}</span>` : html`<slot></slot>`;
    return html`
      <button
        class=${classMap({
          "zr-btn": true,
          [`zr-btn--${hierarchy}`]: true,
          [`zr-btn--${size}`]: true,
          "zr-btn--block": block,
        })}
        part="root"
        type=${type}
        ?disabled=${blocked}
        aria-busy=${loading ? "true" : "false"}
        aria-label=${this.accessibleName ?? nothing}
        data-testid=${this.nativeButtonTestId() ?? nothing}
        data-state=${this.forcedState ?? nothing}
        @click=${this.handleClick}
      >
        <slot name="leading"></slot>
        ${body}
        ${
          loading
            ? html`<span class="zr-btn__spinner" part="spinner"><zl-icon name="spinner" size="16" spin decorative></zl-icon></span>`
            : html`<slot name="trailing"></slot>`
        }
      </button>
    `;
  }

  private handleClick = (event: MouseEvent): void => {
    this.activate(event);
  };

  private handleHostClick = (event: MouseEvent): void => {
    if (event.composedPath()[0] !== this) return;
    this.activate(event);
  };

  private nativeButtonTestId(): string | undefined {
    const testId = this.stringOption("data-testid", this.testId);
    if (testId) {
      return `${testId}-button`;
    }
    const action = this.buttonAction();
    return action ? `zitadel-action-${action}` : undefined;
  }

  private buttonType(): "button" | "submit" | "reset" {
    const type = this.stringOption("type", this.type, "button");
    return type === "submit" || type === "reset" ? type : "button";
  }

  private buttonAction(): string | undefined {
    return this.stringOption("action", this.action);
  }

  private activate(event: MouseEvent): void {
    const type = this.buttonType();
    const action = this.buttonAction();
    if (this.disabled || this.loading) {
      event.preventDefault();
      event.stopImmediatePropagation();
      return;
    }
    const form = this.internals.form;
    if (type === "submit" && form) {
      // Mirror native <button type="submit"> through the shadow boundary:
      // delegate to the host <form> so its `submit` event is the single
      // submission signal. On a generic form this runs native constraint
      // validation; inside <zitadel-login> the form is `novalidate`, so the
      // orchestrator's `fieldRuleErrors` gate enforces instead. Emitting
      // `zl-submit` too would bypass the form handler, so we don't (the
      // Enter-to-submit path in <zl-field> likewise relies on the form `submit`
      // event alone). Non-submit and form-less buttons still emit `zl-submit`
      // below for SPA/orchestrator listeners.
      event.preventDefault();
      HTMLFormElement.prototype.requestSubmit.call(form);
      return;
    }
    if (type === "reset" && form) {
      event.preventDefault();
      HTMLFormElement.prototype.reset.call(form);
    }
    emit<ZlSubmitDetail>(this, "zl-submit", { action: action ?? null });
  }

  private stringOption(
    attribute: string,
    value: string | null | undefined,
    fallback?: string,
  ): string | undefined {
    if (typeof value === "string" && value.length > 0) {
      return value;
    }
    const attr = this.getAttribute(attribute);
    if (attr !== null && attr.length > 0) {
      return attr;
    }
    return fallback;
  }
}

/**
 * The manifest of `<zl--button>`: its attributes, parts, slots and events.
 */
export const zlButtonManifest: AtomManifest = {
  tag: "zl-button",
  consumes: { action: { kind: "submit", required: false } },
  attrs: [
    "hierarchy",
    "size",
    "type",
    "action",
    "loading",
    "disabled",
    "block",
    "label",
    "accessible-name",
    "data-testid",
  ],
  parts: ["root", "spinner"],
  slots: ["", "leading", "trailing"],
  events: ["zl-submit"],
} as const;

declare global {
  interface HTMLElementTagNameMap {
    "zl-button": ZlButton;
  }
}
