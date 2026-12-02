import { html, nothing, type PropertyValues } from "lit";
import { customElement, property, state } from "lit/decorators.js";
import { live } from "lit/directives/live.js";

import consentStyles from "./zl-consent.css?inline";

import { emit } from "../internal/emit.js";
import { FormAtom } from "../internal/form-atom.js";
import { nextUid } from "../internal/unique-id.js";
import type { AtomManifest } from "../manifest.js";
import { baseHostStyles, sharedStyles, surfaceStyles } from "../styles/index.js";

/**
 * What a scope lets the client do, as the step's `scopes[].access` says.
 * `other` is an access this atom does not know: a line of its own, in no
 * section.
 */
export type ConsentAccess = "read" | "change" | "delete" | "offline" | "other";

/**
 * One scope the visitor may grant, already worded: `label` is the scope's
 * line and `group_label` its resource's name, in the visitor's language.
 */
export type ConsentChoice = {
  name: string;
  label: string;
  group: string;
  group_label: string;
  access: ConsentAccess;
  selected: boolean;
};

const ACCESS: readonly ConsentAccess[] = ["read", "change", "delete", "offline"];

/** Reads the `choices` attribute: a JSON array of {@link ConsentChoice}. */
function parseChoices(value: string | null): readonly ConsentChoice[] {
  if (!value) return [];
  try {
    const parsed: unknown = JSON.parse(value);
    if (!Array.isArray(parsed)) return [];
    return parsed.flatMap((entry: unknown): ConsentChoice[] => {
      const choice = (entry ?? {}) as Partial<ConsentChoice>;
      if (typeof choice.name !== "string" || choice.name === "") return [];
      const access = ACCESS.includes(choice.access as ConsentAccess)
        ? (choice.access as ConsentAccess)
        : "other";
      return [
        {
          name: choice.name,
          label: typeof choice.label === "string" && choice.label ? choice.label : choice.name,
          group: typeof choice.group === "string" ? choice.group : "",
          group_label:
            typeof choice.group_label === "string" && choice.group_label
              ? choice.group_label
              : typeof choice.group === "string"
                ? choice.group
                : "",
          access,
          selected: choice.selected === true,
        },
      ];
    });
  } catch {
    return [];
  }
}

/** The accesses a section of the choice is for: every one the atom knows but staying connected. */
type ApiAccess = Exclude<ConsentAccess, "offline" | "other">;

const API_ACCESS: readonly ApiAccess[] = ["read", "change", "delete"];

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
 * a summary above the step's two actions, and the scopes the visitor grants.
 *
 * Values:
 *
 *   layout      label beside value, so who asks, where the answer goes and
 *               the API read as one block. A value too long for its line
 *               wraps in full, so a host's end is never hidden. The
 *               permissions sit under their label
 *   gap         8px between rows (`--zl-spacing-2`)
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
 *   choices         a JSON array of the scopes the visitor chooses from
 *                   ({@link ConsentChoice}), already worded. Each is a native
 *                   checkbox, in a section per access: what the client may
 *                   view, what it may create and change, what it may delete;
 *                   `offline_access` is a choice of its own below the
 *                   sections ("stay connected"). A scope whose access
 *                   the atom does not know is a line of its own too, so
 *                   no section's checkbox grants it
 *   scopes          without `choices`: a JSON array of the lines to show,
 *                   already worded, for a template that offers no choice
 *
 * and each row's label, already localised (atoms do not translate). The
 * fallbacks are English, so a template that forgets one still renders a word
 * rather than nothing.
 *
 * With `choices` the atom holds the visitor's grant: its `formValue` is the
 * granted scope names separated by spaces, as OAuth's `scope` parameter
 * writes them. Reading and staying connected start ticked (`selected`);
 * every change and delete takes a deliberate tick. A section is one line:
 * a checkbox that grants or withdraws all of its scopes (mixed while only
 * some are granted), how many of them are granted, and a button that opens
 * its scopes, a checkbox each. So what a client may change or delete is
 * seen, and refused, without opening anything, and the step's answers stay
 * close however many scopes are asked for. Granting a whole section opens
 * it, so every scope that one tick granted is seen. `open` opens every
 * section.
 * `allowsGrant` says whether the choice can be allowed: when the step offers
 * any scope but `offline_access`, one of those must be ticked, since
 * granting none of them is a deny; a step that offers only
 * `offline_access`, or nothing, can always be allowed. While it cannot, the
 * choice says why (`required-label`), as a live line that describes each
 * section's checkbox. `showChoice()` opens the first section and puts focus
 * on its first scope, for a page whose Allow was pressed while it could not
 * be.
 *
 * The summary takes focus when asked (`focus()`), so the page can put a
 * visitor at what is asked rather than on a button, and it draws no ring.
 *
 * @fires {CustomEvent<{ name: string; value: string }>} zl-change - The grant changed; carries the new value.
 */
@customElement("zl-consent")
export class ZlConsent extends FormAtom {
  static override styles = [baseHostStyles, ...surfaceStyles(sharedStyles, consentStyles)];

  @property() accessor client = "";

  @property({ attribute: "document-host" }) accessor documentHost: string | undefined = undefined;

  @property({ attribute: "redirect-host" }) accessor redirectHost = "";

  @property({ attribute: "loopback-warning" })
  accessor loopbackWarning: string | undefined = undefined;

  @property() accessor resource: string | undefined = undefined;

  @property({ converter: { fromAttribute: parseScopes } })
  accessor scopes: readonly string[] = [];

  @property({ converter: { fromAttribute: parseChoices } })
  accessor choices: readonly ConsentChoice[] = [];

  /** The heading of the section of scopes that read. */
  @property({ attribute: "view-label" }) accessor viewLabel = "View";

  /** The heading of the section of scopes that create or change. */
  @property({ attribute: "edit-label" }) accessor editLabel = "Create and change";

  /** The heading of the section of scopes that delete. */
  @property({ attribute: "delete-label" }) accessor deleteLabel = "Delete";

  /** How much of a section is granted: `{granted}` of `{requested}`. */
  @property({ attribute: "count-label" }) accessor countLabel = "{granted} of {requested}";

  /** The name of the button that opens a section, read before the section's heading. */
  @property({ attribute: "details-label" }) accessor detailsLabel = "Show details";

  @property({ attribute: "offline-hint" })
  accessor offlineHint = "Untick to sign in again when access runs out.";

  /**
   * Whether every section is open. Closed, a section is one line, so the
   * step's answers stay close however many scopes are asked for.
   */
  @property({ type: Boolean, reflect: true }) accessor open = false;

  /** Why the choice cannot be allowed yet, shown while no API scope is ticked. */
  @property({ attribute: "required-label" })
  accessor requiredLabel = "Tick at least one permission to allow, or deny.";

  private readonly panelId = nextUid("zl-consent");

  /** The granted scope names. Reset to the preselected ones when `choices` changes. */
  @state() private accessor granted: ReadonlySet<string> = new Set();

  /** The sections the visitor opened. */
  @state() private accessor opened: ReadonlySet<ApiAccess> = new Set();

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

  /** The granted scopes, space-separated in the request's order. */
  override get formValue(): string {
    return this.choices
      .filter((choice) => this.granted.has(choice.name))
      .map((choice) => choice.name)
      .join(" ");
  }

  override set formValue(value: string) {
    const names = new Set(value.split(/\s+/).filter(Boolean));
    this.granted = new Set(
      this.choices.filter((choice) => names.has(choice.name)).map((choice) => choice.name),
    );
  }

  /** Whether any scope but `offline_access` is granted. */
  get grantsApiScope(): boolean {
    return this.choices.some(
      (choice) => choice.access !== "offline" && this.granted.has(choice.name),
    );
  }

  /**
   * Whether the choice can be allowed: an API scope is ticked, or the step
   * offers none. Allowing no API scope of a step that offers some is a deny,
   * which the server refuses as an allow.
   */
  get allowsGrant(): boolean {
    return this.grantsApiScope || !this.choices.some((choice) => choice.access !== "offline");
  }

  protected readDefaultFormValue(): string {
    return this.preselected().join(" ");
  }

  private preselected(): string[] {
    return this.choices.filter((choice) => choice.selected).map((choice) => choice.name);
  }

  override willUpdate(changed: PropertyValues<this>): void {
    if (changed.has("choices")) {
      this.granted = new Set(this.preselected());
    }
  }

  override updated(): void {
    this.internals.setFormValue?.(this.formValue);
  }

  private commit(next: ReadonlySet<string>): void {
    this.granted = next;
    void emit(this, "zl-change", { name: this.name, value: this.formValue }, { composed: false });
    this.dispatchNativeChange();
  }

  private toggle(choice: ConsentChoice, checked: boolean): void {
    const next = new Set(this.granted);
    if (checked) next.add(choice.name);
    else next.delete(choice.name);
    this.commit(next);
  }

  private sectionChoices(access: ApiAccess): ConsentChoice[] {
    return this.choices.filter((choice) => choice.access === access);
  }

  /**
   * Grants or withdraws every scope of one section; the others stay as they
   * are. Granting opens the section, so the visitor sees each scope the one
   * tick granted and can take any of them back.
   */
  private setSection(access: ApiAccess, on: boolean): void {
    const next = new Set(this.granted);
    for (const choice of this.sectionChoices(access)) {
      if (on) next.add(choice.name);
      else next.delete(choice.name);
    }
    if (on && !this.isOpen(access)) this.opened = new Set([...this.opened, access]);
    this.commit(next);
  }

  private isOpen(access: ApiAccess): boolean {
    return this.open || this.opened.has(access);
  }

  private toggleSection(access: ApiAccess): void {
    // `open` opens them all; closing one of them leaves the others open.
    const next = new Set<ApiAccess>(this.open ? API_ACCESS : this.opened);
    if (next.has(access)) next.delete(access);
    else next.add(access);
    this.open = false;
    this.opened = next;
  }

  override render() {
    return html`<dl class="zr-consent" part="summary" tabindex="-1">
      ${this.row(this.clientLabel, this.client, "client")}
      ${this.documentHost ? this.row(this.documentLabel, this.documentHost, "document") : nothing}
      ${this.row(this.redirectLabel, this.redirectHost, "redirect", this.loopbackWarning)}
      ${this.resource ? this.row(this.resourceLabel, this.resource, "resource") : nothing}
      <div class="zr-consent__row zr-consent__row--stacked">
        <dt part="label">${this.scopesLabel}</dt>
        <dd part="value">
          ${
            this.choices.length > 0
              ? this.renderChoices()
              : this.scopes.length > 0
                ? html`<ul class="zr-consent__scopes" data-testid="zitadel-consent-scopes">
                ${this.scopes.map((line) => html`<li>${line}</li>`)}
              </ul>`
                : html`<span data-testid="zitadel-consent-scopes">${this.noScopesLabel}</span>`
          }
        </dd>
      </div>
    </dl>`;
  }

  /**
   * Opens the first section and puts focus on its first scope: where a
   * visitor who pressed Allow before it could grant anything chooses one.
   */
  async showChoice(): Promise<void> {
    const first = API_ACCESS.find((access) => this.sectionChoices(access).length > 0);
    if (first && !this.isOpen(first)) this.opened = new Set([...this.opened, first]);
    await this.updateComplete;
    this.shadowRoot
      ?.querySelector<HTMLInputElement>(".zr-consent__choices input, .zr-consent__apart input")
      ?.focus();
  }

  private renderChoices() {
    const required = `${this.panelId}-required`;
    const blocked = !this.allowsGrant;
    const offline = this.choices.filter((choice) => choice.access === "offline");
    const apart = this.choices.filter((choice) => choice.access === "other");
    const labels: Record<ApiAccess, string> = {
      read: this.viewLabel,
      change: this.editLabel,
      delete: this.deleteLabel,
    };
    return html`<div class="zr-consent__choice-box" data-testid="zitadel-consent-scopes">
      ${API_ACCESS.map((access) =>
        this.renderSection(access, labels[access], blocked ? required : undefined),
      )}
      ${
        apart.length > 0
          ? html`<div class="zr-consent__apart">
              ${apart.map((choice) => this.renderChoice(choice))}
            </div>`
          : nothing
      }
      ${
        offline.length > 0
          ? html`<div class="zr-consent__offline" part="offline">
              ${offline.map((choice) => this.renderChoice(choice, this.offlineHint))}
            </div>`
          : nothing
      }
      <p
        id=${required}
        class="zr-consent__required"
        part="required"
        role="status"
        data-testid="zitadel-consent-required"
      >${blocked ? this.requiredLabel : nothing}</p>
    </div>`;
  }

  private renderSection(access: ApiAccess, label: string, required: string | undefined) {
    const choices = this.sectionChoices(access);
    if (choices.length === 0) return nothing;
    const granted = choices.filter((choice) => this.granted.has(choice.name)).length;
    const open = this.isOpen(access);
    const id = `${this.panelId}-${access}`;
    const count = this.countLabel
      .replaceAll("{granted}", String(granted))
      .replaceAll("{requested}", String(choices.length));
    return html`<div
      class="zr-consent__section"
      part="section"
      role="group"
      aria-labelledby=${`${id}-label`}
      data-access=${access}
    >
      <div class="zr-consent__section-head">
        <label class="zr-consent__choice zr-consent__section-choice">
          <input
            type="checkbox"
            part="checkbox"
            data-testid=${`zitadel-consent-access-${access}`}
            aria-describedby=${required ? `${id}-count ${required}` : `${id}-count`}
            .checked=${live(granted === choices.length)}
            .indeterminate=${live(granted > 0 && granted < choices.length)}
            ?disabled=${this.isDisabled}
            @change=${(event: Event) =>
              this.setSection(access, (event.target as HTMLInputElement).checked)}
          />
          <span id=${`${id}-label`} part="section-label">${label}</span>
        </label>
        <span
          id=${`${id}-count`}
          class="zr-consent__count"
          part="count"
          data-granted=${granted > 0 ? "some" : "none"}
          data-testid=${`zitadel-consent-count-${access}`}
          >${count}</span
        >
        <button
          type="button"
          class="zr-consent__toggle"
          part="toggle"
          data-testid=${`zitadel-consent-toggle-${access}`}
          aria-expanded=${open ? "true" : "false"}
          aria-controls=${`${id}-choices`}
          aria-labelledby=${`${id}-toggle ${id}-label`}
          ?disabled=${this.isDisabled}
          @click=${() => this.toggleSection(access)}
        >
          <span id=${`${id}-toggle`} class="zr-consent__sr">${this.detailsLabel}</span>
          <span class="zr-consent__chevron" aria-hidden="true"></span>
        </button>
      </div>
      <div id=${`${id}-choices`} class="zr-consent__choices" ?hidden=${!open}>
        ${choices.map((choice) => this.renderChoice(choice))}
      </div>
    </div>`;
  }

  private renderChoice(choice: ConsentChoice, hint?: string) {
    return html`<label class="zr-consent__choice" part="choice" data-access=${choice.access}>
      <input
        type="checkbox"
        part="checkbox"
        name=${this.name || nothing}
        value=${choice.name}
        data-testid=${`zitadel-consent-scope-${choice.name}`}
        .checked=${live(this.granted.has(choice.name))}
        ?disabled=${this.isDisabled}
        @change=${(event: Event) => this.toggle(choice, (event.target as HTMLInputElement).checked)}
      />
      <span class="zr-consent__choice-text">
        <span part="choice-label">${choice.label}</span>
        ${hint ? html`<span class="zr-consent__hint" part="hint">${hint}</span>` : nothing}
      </span>
    </label>`;
  }

  /** One labelled value, shown in full however long it is. */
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
    "choices",
    "name",
    "view-label",
    "edit-label",
    "delete-label",
    "count-label",
    "details-label",
    "offline-hint",
    "open",
    "required-label",
    "client-label",
    "document-label",
    "redirect-label",
    "resource-label",
    "scopes-label",
    "no-scopes-label",
  ],
  parts: [
    "summary",
    "label",
    "value",
    "warning",
    "required",
    "section",
    "section-label",
    "count",
    "toggle",
    "choice",
    "checkbox",
    "choice-label",
    "offline",
    "hint",
  ],
  slots: [],
  events: ["zl-change"],
} as const;

declare global {
  interface HTMLElementTagNameMap {
    "zl-consent": ZlConsent;
  }
}
