import { LitElement, html, nothing } from "lit";
import { customElement, property } from "lit/decorators.js";

import consentStyles from "./zl-consent.css?inline";

import type { AtomManifest } from "../manifest.js";
import { baseHostStyles, sharedStyles, surfaceStyles } from "../styles/index.js";

/** Reads the `scopes` attribute: a JSON array of the lines to show. */
function parseScopes(value: string | null): readonly string[] {
  if (!value) return [];
  try {
    const parsed: unknown = JSON.parse(value);
    return Array.isArray(parsed)
      ? parsed.filter((line): line is string => typeof line === "string" && line !== "")
      : [];
  } catch {
    return [];
  }
}

/**
 * Atom: `<zl-consent>` — what an OAuth client asks the visitor to allow, as
 * a summary above the step's two actions.
 *
 * Values:
 *
 *   layout      label over value, so a long API identifier or scope line
 *               wraps on its own row rather than squeezing a column
 *   gap         12px between rows (`--zl-spacing-3`)
 *   font        `--zl-text-sm-*`; the label muted, the value at
 *               `--zl-font-weight-medium`
 *
 * The template passes what the step carries (`step.consent`):
 *
 *   client          the client's name
 *   redirect-host   the host the answer goes to, shown beside the name: a
 *                   client can take any name, and cannot take another's host
 *   resource        the API the token is for; left out, the row is too
 *   scopes          a JSON array of the lines to show, already worded
 *
 * and each row's label, already localised (atoms do not translate). The
 * fallbacks are English, so a template that forgets one still renders a word
 * rather than nothing.
 *
 * The summary is no control. It takes focus when asked (`focus()`), so the
 * page can put a visitor at what is asked rather than on a button, and it
 * draws no ring.
 */
@customElement("zl-consent")
export class ZlConsent extends LitElement {
  static override styles = [baseHostStyles, ...surfaceStyles(sharedStyles, consentStyles)];

  @property() accessor client = "";

  @property({ attribute: "redirect-host" }) accessor redirectHost = "";

  @property() accessor resource: string | undefined = undefined;

  @property({ converter: { fromAttribute: parseScopes } })
  accessor scopes: readonly string[] = [];

  @property({ attribute: "client-label" }) accessor clientLabel = "App";

  @property({ attribute: "redirect-label" }) accessor redirectLabel = "Returns you to";

  @property({ attribute: "resource-label" }) accessor resourceLabel = "Asks for access to";

  @property({ attribute: "scopes-label" }) accessor scopesLabel = "Permissions";

  @property({ attribute: "no-scopes-label" })
  accessor noScopesLabel = "Nothing beyond signing you in.";

  /** Moves focus to the summary, which is where a visitor starts reading. */
  override focus(options?: FocusOptions): void {
    this.renderRoot.querySelector<HTMLElement>(".zr-consent")?.focus(options);
  }

  override render() {
    return html`<dl class="zr-consent" part="summary" tabindex="-1">
      ${this.row(this.clientLabel, this.client, "client")}
      ${this.row(this.redirectLabel, this.redirectHost, "redirect")}
      ${this.resource ? this.row(this.resourceLabel, this.resource, "resource") : nothing}
      <div class="zr-consent__row">
        <dt part="label">${this.scopesLabel}</dt>
        <dd part="value">
          ${
            this.scopes.length > 0
              ? html`<ul class="zr-consent__scopes" data-testid="zitadel-consent-scopes">
                ${this.scopes.map((line) => html`<li>${line}</li>`)}
              </ul>`
              : html`<span data-testid="zitadel-consent-scopes">${this.noScopesLabel}</span>`
          }
        </dd>
      </div>
    </dl>`;
  }

  private row(label: string, value: string, name: string) {
    return html`<div class="zr-consent__row">
      <dt part="label">${label}</dt>
      <dd part="value" data-testid=${`zitadel-consent-${name}`}>${value}</dd>
    </div>`;
  }
}

export const zlConsentManifest: AtomManifest = {
  tag: "zl-consent",
  attrs: [
    "client",
    "redirect-host",
    "resource",
    "scopes",
    "client-label",
    "redirect-label",
    "resource-label",
    "scopes-label",
    "no-scopes-label",
  ],
  parts: ["summary", "label", "value"],
  slots: [],
  events: [],
} as const;

declare global {
  interface HTMLElementTagNameMap {
    "zl-consent": ZlConsent;
  }
}
