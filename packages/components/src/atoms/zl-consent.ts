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
 *   document-host   for a client nobody registered, the host that serves the
 *                   document it is known by: who vouches for the name. Left
 *                   out, the row is too
 *   redirect-host   the host the answer goes to, shown beside the name: a
 *                   client can take any name, and cannot take another's host
 *   loopback-warning  what to say under that host when the answer goes to a
 *                   program on the visitor's own device, which any program
 *                   there could be. Left out, nothing is said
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

  @property({ attribute: "document-host" }) accessor documentHost: string | undefined = undefined;

  @property({ attribute: "redirect-host" }) accessor redirectHost = "";

  @property({ attribute: "loopback-warning" })
  accessor loopbackWarning: string | undefined = undefined;

  @property() accessor resource: string | undefined = undefined;

  @property({ converter: { fromAttribute: parseScopes } })
  accessor scopes: readonly string[] = [];

  @property({ attribute: "client-label" }) accessor clientLabel = "App";

  @property({ attribute: "document-label" }) accessor documentLabel = "Name published by";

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
      ${this.documentHost ? this.row(this.documentLabel, this.documentHost, "document") : nothing}
      ${this.row(this.redirectLabel, this.redirectHost, "redirect", this.loopbackWarning)}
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

  private row(label: string, value: string, name: string, warning?: string) {
    return html`<div class="zr-consent__row">
      <dt part="label">${label}</dt>
      <dd part="value" data-testid=${`zitadel-consent-${name}`}>${value}</dd>
      ${
        warning
          ? html`<dd class="zr-consent__warning" part="warning" data-testid="zitadel-consent-loopback">
            ${warning}
          </dd>`
          : nothing
      }
    </div>`;
  }
}

export const zlConsentManifest: AtomManifest = {
  tag: "zl-consent",
  attrs: [
    "client",
    "document-host",
    "redirect-host",
    "loopback-warning",
    "resource",
    "scopes",
    "client-label",
    "document-label",
    "redirect-label",
    "resource-label",
    "scopes-label",
    "no-scopes-label",
  ],
  parts: ["summary", "label", "value", "warning"],
  slots: [],
  events: [],
} as const;

declare global {
  interface HTMLElementTagNameMap {
    "zl-consent": ZlConsent;
  }
}
