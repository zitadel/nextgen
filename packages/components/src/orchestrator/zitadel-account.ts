import { css, html, nothing } from "lit";
import { customElement, state } from "lit/decorators.js";
import { emit } from "../internal/emit.js";
import { property } from "../internal/property.js";

import { ACCOUNT_SECTIONS } from "./account/registry.js";
import type {
  AccountRequest,
  AccountSection,
  AccountSectionContext,
  AccountWriteOptions,
} from "./account/section.js";
import { apiRequestInit, csrfRequestInit } from "./api-client.js";
import { resolveApi } from "./resolve-api.js";
import { isNoSession, SessionController } from "./session-controller.js";
import { ZitadelSurface } from "./surface.js";
import { baseHostStyles, focusVisibleStyles, t } from "../styles/index.js";

import "../atoms/index.js";

const WRITE_FAILED_MESSAGE = "Could not save your changes. Please try again.";

/**
 * Where one section's data stands. The data stays while it is read again, so a form on screen is
 * not torn down by the read that follows a write.
 */
interface SectionState {
  readonly status: "loading" | "ready" | "error";
  readonly data?: unknown;
  readonly busy: boolean;
  readonly writeError: string;
  readonly writeNotice: string;
  readonly confirming: string;
}

const INITIAL_SECTION_STATE: SectionState = {
  status: "loading",
  busy: false,
  writeError: "",
  writeNotice: "",
  confirming: "",
};

/**
 * `<zitadel-account>` — the signed-in user's "my account" area.
 *
 * Shows who is signed in, a navigation over the account sections, and the selected section. Set
 * `section` to show one section without the navigation, for an app that has its own. With nobody
 * signed in it says so and offers nothing else.
 *
 * Identity comes from `GET /sessions/me`, the same read as `<zitadel-session>`. `variant`, `theme`
 * and `suppress-header` behave as on the other surfaces.
 *
 * The sections are the entries of `ACCOUNT_SECTIONS` (`account/registry.ts`).
 *
 * @csspart heading - The "Account" heading.
 * @csspart identity - The block naming the signed-in user.
 * @csspart identity-name - The user's name, else identifier, else id.
 * @csspart identity-identifier - The identifier, shown under a name.
 * @csspart nav - The section navigation.
 * @csspart nav-item - A button of the navigation.
 * @csspart section - The selected section.
 * @csspart section-title - The heading of the selected section.
 * @csspart state - A loading, signed-out, empty or error message.
 * @csspart retry - The button that reads a failed section again.
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The visitor signed this browser out in the sessions section, or deleted their account; carries the display and identifier.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-account")
export class ZitadelAccount extends ZitadelSurface {
  static override styles = [
    baseHostStyles,
    css`
      :host {
        display: block;
        width: 100%;
      }
      .title {
        margin: 0;
        font-family: ${t.font.family.heading};
        font-size: var(--zl-text-xl-size);
        font-weight: var(--zl-font-weight-medium);
        line-height: 1;
        color: ${t.theme.foreground};
        text-align: left;
      }
      /* suppress-header: visually hidden, kept in the accessibility tree. */
      .title.sr-only {
        position: absolute;
        width: 1px;
        height: 1px;
        margin: -1px;
        padding: 0;
        border: 0;
        overflow: hidden;
        clip-path: inset(50%);
        white-space: nowrap;
      }
      .identity {
        display: flex;
        flex-direction: column;
        gap: ${t.spacing["0-5"]};
        overflow-wrap: anywhere;
        text-align: left;
      }
      .identity-name {
        font-family: ${t.font.family.sans};
        font-size: ${t.text.sm.size};
        line-height: ${t.text.sm.leading};
        font-weight: ${t.font.weight.medium};
        color: ${t.theme.foreground};
      }
      .identity-identifier,
      .state {
        margin: 0;
        font-family: ${t.font.family.sans};
        font-size: ${t.text.sm.size};
        line-height: ${t.text.sm.leading};
        color: ${t.theme.mutedForeground};
        text-align: left;
      }
      .state[role="alert"] {
        color: ${t.theme.destructive};
      }
      .nav {
        display: flex;
        flex-wrap: wrap;
        gap: ${t.spacing["2"]};
        border-bottom: 1px solid ${t.theme.border};
        padding-bottom: ${t.spacing["2"]};
      }
      .nav-item,
      .retry {
        all: unset;
        cursor: pointer;
        padding: ${t.spacing["2"]} ${t.spacing["4"]};
        border-radius: ${t.radius.md};
        font-family: ${t.font.family.sans};
        font-size: ${t.text.sm.size};
        font-weight: ${t.font.weight.medium};
        color: ${t.theme.mutedForeground};
      }
      .nav-item[aria-current="true"] {
        background: color-mix(in srgb, ${t.theme.foreground} 10%, transparent);
        color: ${t.theme.foreground};
      }
      .nav-item:focus-visible,
      .retry:focus-visible {
        ${focusVisibleStyles};
      }
      .retry {
        align-self: flex-start;
        border: 1px solid ${t.theme.border};
        color: ${t.theme.foreground};
      }
      .section {
        display: flex;
        flex-direction: column;
        gap: ${t.spacing["4"]};
        text-align: left;
      }
      .section-title {
        margin: 0;
        font-family: ${t.font.family.heading};
        font-size: ${t.text.sm.size};
        font-weight: ${t.font.weight.semibold};
        color: ${t.theme.foreground};
      }
    `,
    ...ACCOUNT_SECTIONS.flatMap((section) => (section.styles ? [section.styles] : [])),
  ];

  /**
   * The id of the only section to show, without the navigation. Empty shows the navigation over
   * every section.
   */
  @property({ type: String }) accessor section = "";

  @state() private accessor selected = "";

  @state() private accessor identitySettled = false;

  private readonly sectionStates = new Map<string, SectionState>();

  // The newest read of each section, so an older answer that arrives late is dropped.
  private readonly latestReads = new Map<string, symbol>();

  private readonly session = new SessionController(
    this,
    () => this.resolve(),
    () => {
      this.identitySettled = true;
    },
  );

  /**
   * The sections this element offers. Overridden only by a subclass, which is how the element's
   * own tests give it sections.
   *
   * @returns The registry, in navigation order.
   */
  protected get availableSections(): readonly AccountSection[] {
    return ACCOUNT_SECTIONS;
  }

  override willUpdate(): void {
    // No tenant branding payload on this surface (yet) — the theme resolves
    // from the element preference and the variant fallback.
    this.applySurfaceTheme(undefined);
  }

  override updated(): void {
    const current = this.currentSection;
    if (this.session.userId && current && !this.sectionStates.has(current.id)) {
      void this.load(current);
    }
  }

  override render() {
    return html`
      <zl-page-shell ?data-widget=${this.variant !== "page"}>
        <zl-card ?data-suppress-header=${this.suppressHeader}>
          <h1 slot="header" part="heading" class="title ${this.suppressHeader ? "sr-only" : ""}">
            Account
          </h1>
          ${this.renderBody()}
        </zl-card>
      </zl-page-shell>
    `;
  }

  /**
   * The project and API client of this element.
   *
   * @returns What `resolveApi` finds.
   * @throws Error while no project is configured.
   */
  private resolve(): ReturnType<typeof resolveApi> {
    return resolveApi(this.project, this.projectAttrs, "<zitadel-account>");
  }

  /**
   * The section on screen: the one `section` names, else the one picked in the navigation, else
   * the first.
   *
   * @returns The section, or `undefined` when there is none to show.
   */
  private get currentSection(): AccountSection | undefined {
    const sections = this.availableSections;
    if (this.section) {
      return sections.find((candidate) => candidate.id === this.section);
    }
    return sections.find((candidate) => candidate.id === this.selected) ?? sections[0];
  }

  private renderBody() {
    if (!this.session.userId) {
      if (!this.identitySettled) {
        return html`<p part="state" class="state" role="status">Loading your account…</p>`;
      }
      if (this.session.errorMessage) {
        return html`<p part="state" class="state" role="alert">${this.session.errorMessage}</p>`;
      }
      return html`<p part="state" class="state" role="status">You are not signed in.</p>`;
    }

    return html`
      <div part="identity" class="identity">
        <span part="identity-name" class="identity-name">${this.session.label}</span>
        ${
          this.session.display && this.session.identifier
            ? html`<span part="identity-identifier" class="identity-identifier">
              ${this.session.identifier}
            </span>`
            : nothing
        }
      </div>
      ${this.renderNavigation()} ${this.renderSection()}
    `;
  }

  private renderNavigation() {
    const sections = this.availableSections;
    if (this.section || sections.length < 2) {
      return nothing;
    }
    const current = this.currentSection;
    return html`
      <nav part="nav" class="nav" aria-label="Account sections">
        ${sections.map(
          (section) => html`
            <button
              type="button"
              part="nav-item"
              class="nav-item"
              data-section=${section.id}
              aria-current=${section === current ? "true" : "false"}
              @click=${() => {
                this.selected = section.id;
              }}
            >
              ${section.title}
            </button>
          `,
        )}
      </nav>
    `;
  }

  private renderSection() {
    const section = this.currentSection;
    if (!section) {
      return this.section && this.availableSections.length > 0
        ? html`<p part="state" class="state" role="status">This section is not available.</p>`
        : nothing;
    }
    const current = this.stateOf(section);
    return html`
      <section
        part="section"
        class="section"
        data-section=${section.id}
        aria-labelledby="section-title"
        aria-busy=${current.status === "loading" || current.busy ? "true" : "false"}
      >
        <h2 id="section-title" part="section-title" class="section-title">${section.title}</h2>
        ${
          current.writeError
            ? html`<p part="state" class="state" role="alert">${current.writeError}</p>`
            : nothing
        }
        ${
          current.writeNotice
            ? html`<p part="state" class="state" role="status">${current.writeNotice}</p>`
            : nothing
        }
        ${this.renderSectionContent(section, current)}
      </section>
    `;
  }

  private renderSectionContent(section: AccountSection, current: SectionState) {
    if (current.status === "loading") {
      return html`<p part="state" class="state" role="status">Loading…</p>`;
    }
    if (current.status === "error") {
      return html`
        <p part="state" class="state" role="alert">Could not load this section.</p>
        <button
          type="button"
          part="retry"
          class="retry"
          @click=${() => {
            this.patchState(section, { status: "loading" });
            void this.load(section);
          }}
        >
          Try again
        </button>
      `;
    }
    if (section.isEmpty?.(current.data)) {
      return html`<p part="state" class="state">${section.emptyMessage ?? "Nothing here yet."}</p>`;
    }
    return section.render(current.data, this.contextFor(section));
  }

  private stateOf(section: AccountSection): SectionState {
    return this.sectionStates.get(section.id) ?? INITIAL_SECTION_STATE;
  }

  private patchState(section: AccountSection, patch: Partial<SectionState>): void {
    this.sectionStates.set(section.id, {
      ...this.stateOf(section),
      ...patch,
    });
    this.requestUpdate();
  }

  private contextFor(section: AccountSection): AccountSectionContext {
    return {
      projectId: this.resolve().project.projectId,
      user: {
        userId: this.session.userId,
        display: this.session.display,
        identifier: this.session.identifier,
      },
      busy: this.stateOf(section).busy,
      confirming: this.stateOf(section).confirming,
      confirm: (key) => this.patchState(section, { confirming: key }),
      read: (request) => this.read(request),
      write: (request, options) => this.write(section, request, options),
      reload: () => this.load(section),
      signOut: () => this.signOut(section),
      sessionEnded: () => this.sessionEnded(),
      signedOut: () => this.signedOut(),
    };
  }

  private async load(section: AccountSection): Promise<void> {
    const read = Symbol(section.id);
    this.latestReads.set(section.id, read);
    // Recorded without asking for a render: a section with no state already draws as loading.
    this.sectionStates.set(section.id, this.stateOf(section));
    const isOutdated = () => {
      return !this.session.userId || this.latestReads.get(section.id) !== read;
    };
    try {
      const data = await section.load(this.contextFor(section));
      if (!isOutdated()) {
        this.patchState(section, { status: "ready", data });
      }
    } catch (error) {
      if (isNoSession(error)) {
        this.sessionEnded();
        return;
      }
      if (!isOutdated()) {
        this.patchState(section, { status: "error" });
      }
    }
  }

  private async read<Result>(request: AccountRequest<Result>): Promise<Result> {
    try {
      return await request(this.resolve().client, apiRequestInit);
    } catch (error) {
      if (isNoSession(error)) {
        this.sessionEnded();
      }
      throw error;
    }
  }

  private async write(
    section: AccountSection,
    request: AccountRequest<unknown>,
    options: AccountWriteOptions = {},
  ): Promise<boolean> {
    if (this.stateOf(section).busy) {
      return false;
    }
    this.patchState(section, { busy: true, writeError: "", writeNotice: "", confirming: "" });
    try {
      const { client, project } = this.resolve();
      await request(client, await csrfRequestInit(client, project.projectId));
    } catch (error) {
      if (isNoSession(error)) {
        this.sessionEnded();
        return false;
      }
      this.patchState(section, {
        busy: false,
        writeError: options.errorMessage?.(error) ?? WRITE_FAILED_MESSAGE,
      });
      return false;
    }
    this.patchState(section, { busy: false, writeNotice: options.successMessage ?? "" });
    if (options.reload !== false) {
      await this.load(section);
    }
    return true;
  }

  private async signOut(section: AccountSection): Promise<void> {
    if (this.stateOf(section).busy) {
      return;
    }
    this.patchState(section, { busy: true, writeError: "", writeNotice: "" });
    await this.session.signOut();
    // The controller keeps the reason it failed; it is empty after a sign-out that went through.
    if (this.session.errorMessage) {
      this.patchState(section, { busy: false, writeError: this.session.errorMessage });
      this.session.clearError();
      return;
    }
    this.sessionEnded();
  }

  /**
   * Switches to the signed-out state and tells the app, after the server ended the session.
   *
   * @returns Once every `waitUntil` of a `zitadel-signout` listener settled.
   */
  private async signedOut(): Promise<void> {
    const detail = { display: this.session.display, identifier: this.session.identifier };
    this.sessionEnded();
    await emit(this, "zitadel-signout", detail, { waitForListeners: true });
  }

  private sessionEnded(): void {
    this.sectionStates.clear();
    this.session.clearIdentity();
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-account": ZitadelAccount;
  }
}
