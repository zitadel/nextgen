import { html, nothing, type PropertyValues } from "lit";
import { customElement, property, state } from "lit/decorators.js";
import { live } from "lit/directives/live.js";

import consentStyles from "./zl-consent.css?inline";

import { emit } from "../internal/emit.js";
import { FormAtom } from "../internal/form-atom.js";
import { nextUid } from "../internal/unique-id.js";
import type { AtomManifest } from "../manifest.js";
import { baseHostStyles, sharedStyles, surfaceStyles } from "../styles/index.js";

/** What a scope lets the client do, as the step's `scopes[].access` says. */
export type ConsentAccess = "read" | "change" | "delete" | "offline";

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
        : "change";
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

/** The choices of one resource, in the order the request names them. */
type ChoiceGroup = { group: string; label: string; choices: ConsentChoice[] };

function groupChoices(choices: readonly ConsentChoice[]): ChoiceGroup[] {
  const groups: ChoiceGroup[] = [];
  for (const choice of choices) {
    if (choice.access === "offline") continue;
    let group = groups.find((candidate) => candidate.group === choice.group);
    if (!group) {
      group = { group: choice.group, label: choice.group_label, choices: [] };
      groups.push(group);
    }
    group.choices.push(choice);
  }
  return groups;
}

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
 *   choices         a JSON array of the scopes the visitor chooses from
 *                   ({@link ConsentChoice}), already worded. Each is a native
 *                   checkbox, grouped by resource; `offline_access` is a
 *                   choice of its own below the groups ("stay connected")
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
 * every change and delete takes a deliberate tick. Closed (the default), the
 * choice is one line of what is granted, the groups it grants by access
 * ("View: Users, Audit log", "Edit: Teams", "Delete: Users"; every group,
 * however many, so the lines always say what allow sends), and a "Change"
 * button that opens it (`open`). Open, two presets set the API scopes at once, only the ones that
 * read or everything requested, above a checkbox per scope.
 * `allowsGrant` says whether the choice can be allowed: when the step offers
 * any scope but `offline_access`, one of those must be ticked, since
 * granting none of them is a deny; a step that offers only
 * `offline_access`, or nothing, can always be allowed. While it cannot, the
 * choice says why under what is granted (`required-label`). Both lines are a
 * live region, so a tick that changes them is announced, and they describe
 * the "Change" button. `showChoice()` opens the choice and puts focus on its
 * first scope, for a page whose Allow was pressed while it could not be.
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

  @property({ attribute: "presets-label" }) accessor presetsLabel = "Choose";

  @property({ attribute: "read-only-label" }) accessor readOnlyLabel = "Read only";

  @property({ attribute: "everything-label" }) accessor everythingLabel = "Everything requested";

  @property({ attribute: "offline-hint" })
  accessor offlineHint = "Untick to sign in again when access runs out.";

  /**
   * Whether the choice is open. Closed, it is one line of what is granted
   * ("Read only · Stay connected") and a button that opens it, so the step's
   * answers stay two Tab stops from the summary however many scopes are
   * asked for.
   */
  @property({ type: Boolean, reflect: true }) accessor open = false;

  @property({ attribute: "change-label" }) accessor changeLabel = "Change";

  /** What is granted when it is no preset: `{granted}` of `{requested}`. */
  @property({ attribute: "granted-label" })
  accessor grantedLabel = "{granted} of {requested} permissions";

  @property({ attribute: "granted-none-label" }) accessor grantedNoneLabel = "No permissions";

  @property({ attribute: "stay-connected-label" }) accessor stayConnectedLabel = "Stay connected";

  /** The groups whose scopes that read are granted: `{groups}` joined with ", ". */
  @property({ attribute: "granted-view-label" }) accessor grantedViewLabel = "View: {groups}";

  /** The groups whose scopes that change are granted. */
  @property({ attribute: "granted-edit-label" }) accessor grantedEditLabel = "Edit: {groups}";

  /** The groups whose scopes that delete are granted. */
  @property({ attribute: "granted-delete-label" }) accessor grantedDeleteLabel = "Delete: {groups}";

  /** Why the choice cannot be allowed yet, shown while no API scope is ticked. */
  @property({ attribute: "required-label" })
  accessor requiredLabel = "Tick at least one permission to allow, or deny.";

  private readonly panelId = nextUid("zl-consent");

  /** The granted scope names. Reset to the preselected ones when `choices` changes. */
  @state() private accessor granted: ReadonlySet<string> = new Set();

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

  /** Sets every API scope to `keep(choice)`; staying connected is left as it is. */
  private applyPreset(keep: (choice: ConsentChoice) => boolean): void {
    const next = new Set<string>();
    for (const choice of this.choices) {
      const on = choice.access === "offline" ? this.granted.has(choice.name) : keep(choice);
      if (on) next.add(choice.name);
    }
    this.commit(next);
  }

  private presetMatches(keep: (choice: ConsentChoice) => boolean): boolean {
    return this.choices
      .filter((choice) => choice.access !== "offline")
      .every((choice) => this.granted.has(choice.name) === keep(choice));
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

  /** One line of what is granted: the preset it matches, or a count. */
  private grantedSummary(): string {
    const api = this.choices.filter((choice) => choice.access !== "offline");
    const offline = this.choices.filter((choice) => choice.access === "offline");
    const parts: string[] = [];
    if (api.length > 0) {
      const granted = api.filter((choice) => this.granted.has(choice.name));
      const reads = api.filter((choice) => choice.access === "read");
      const isReads =
        reads.length > 0 &&
        granted.length === reads.length &&
        granted.every((choice) => choice.access === "read");
      if (granted.length === 0) parts.push(this.grantedNoneLabel);
      else if (isReads) parts.push(this.readOnlyLabel);
      else if (granted.length === api.length) parts.push(this.everythingLabel);
      else {
        parts.push(
          this.grantedLabel
            .replaceAll("{granted}", String(granted.length))
            .replaceAll("{requested}", String(api.length)),
        );
      }
    }
    if (offline.some((choice) => this.granted.has(choice.name))) {
      parts.push(this.stayConnectedLabel);
    }
    return parts.length > 0 ? parts.join(" · ") : this.noScopesLabel;
  }

  /**
   * The groups the grant reaches, one line per access: what a visitor allows
   * without opening the choice. A scope outside any group is named by its
   * own line.
   */
  private grantedGroups(): string[] {
    const labels = {
      read: this.grantedViewLabel,
      change: this.grantedEditLabel,
      delete: this.grantedDeleteLabel,
    } as const;
    const lines: string[] = [];
    for (const access of ["read", "change", "delete"] as const) {
      const names: string[] = [];
      for (const choice of this.choices) {
        if (choice.access !== access || !this.granted.has(choice.name)) continue;
        const name = choice.group ? choice.group_label || choice.group : choice.label;
        if (!names.includes(name)) names.push(name);
      }
      if (names.length > 0) lines.push(labels[access].replaceAll("{groups}", names.join(", ")));
    }
    return lines;
  }

  private toggleOpen(): void {
    this.open = !this.open;
  }

  /**
   * Opens the choice and puts focus on its first scope: where a visitor who
   * pressed Allow before it could grant anything chooses one.
   */
  async showChoice(): Promise<void> {
    this.open = true;
    await this.updateComplete;
    this.shadowRoot?.querySelector<HTMLInputElement>(".zr-consent__choices input")?.focus();
  }

  private renderChoices() {
    const panel = `${this.panelId}-choices`;
    const granted = `${this.panelId}-granted`;
    const groups = `${this.panelId}-groups`;
    const required = `${this.panelId}-required`;
    const blocked = !this.allowsGrant;
    const described = blocked ? `${granted} ${groups} ${required}` : `${granted} ${groups}`;
    return html`<div class="zr-consent__choice-box" data-testid="zitadel-consent-scopes">
      <div class="zr-consent__granted-row">
        <span
          id=${granted}
          class="zr-consent__granted"
          part="granted"
          role="status"
          data-testid="zitadel-consent-granted"
        >
          ${this.grantedSummary()}
        </span>
        <button
          type="button"
          class="zr-consent__change"
          part="change"
          data-testid="zitadel-consent-change"
          aria-expanded=${this.open ? "true" : "false"}
          aria-controls=${panel}
          aria-describedby=${described}
          ?disabled=${this.isDisabled}
          @click=${this.toggleOpen}
        >
          ${this.changeLabel}
        </button>
      </div>
      <div
        id=${groups}
        class="zr-consent__granted-groups"
        part="granted-groups"
        role="status"
        data-testid="zitadel-consent-granted-groups"
      >${this.grantedGroups().map((line) => html`<div>${line}</div>`)}</div>
      <p
        id=${required}
        class="zr-consent__required"
        part="required"
        role="status"
        data-testid="zitadel-consent-required"
      >${blocked ? this.requiredLabel : nothing}</p>
      <div id=${panel} class="zr-consent__choices" ?hidden=${!this.open}>
        ${this.renderChoiceControls()}
      </div>
    </div>`;
  }

  private renderChoiceControls() {
    const groups = groupChoices(this.choices);
    const offline = this.choices.filter((choice) => choice.access === "offline");
    const readOnly = (choice: ConsentChoice) => choice.access === "read";
    const everything = () => true;
    const hasRead = this.choices.some(readOnly);
    return html`
      ${
        groups.length > 0
          ? html`<div class="zr-consent__presets" part="presets" role="group" aria-label=${this.presetsLabel}>
              ${
                hasRead
                  ? this.renderPreset(
                      "read",
                      this.readOnlyLabel,
                      this.presetMatches(readOnly),
                      () => this.applyPreset(readOnly),
                    )
                  : nothing
              }
              ${this.renderPreset("all", this.everythingLabel, this.presetMatches(everything), () =>
                this.applyPreset(everything),
              )}
            </div>`
          : nothing
      }
      ${groups.map(
        (
          group,
        ) => html`<fieldset class="zr-consent__group" part="group" ?disabled=${this.isDisabled}>
          <legend part="group-label">${group.label}</legend>
          ${group.choices.map((choice) => this.renderChoice(choice))}
        </fieldset>`,
      )}
      ${
        offline.length > 0
          ? html`<div class="zr-consent__offline" part="offline">
              ${offline.map((choice) => this.renderChoice(choice, this.offlineHint))}
            </div>`
          : nothing
      }`;
  }

  private renderPreset(name: string, label: string, pressed: boolean, apply: () => void) {
    return html`<button
      type="button"
      class="zr-consent__preset"
      part="preset"
      data-testid=${`zitadel-consent-preset-${name}`}
      aria-pressed=${pressed ? "true" : "false"}
      ?disabled=${this.isDisabled}
      @click=${apply}
    >
      ${label}
    </button>`;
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
    "presets-label",
    "read-only-label",
    "everything-label",
    "offline-hint",
    "open",
    "change-label",
    "granted-label",
    "granted-none-label",
    "stay-connected-label",
    "granted-view-label",
    "granted-edit-label",
    "granted-delete-label",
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
    "granted",
    "granted-groups",
    "change",
    "required",
    "presets",
    "preset",
    "group",
    "group-label",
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
