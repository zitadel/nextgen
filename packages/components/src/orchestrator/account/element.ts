import { ZITADEL_SESSION_CHANGED_EVENT } from "@zitadel/api/config";
import { AuthCsrfInvalidError, UserSignInRequiredError } from "@zitadel/api/generated/errors";
import { adoptStyles, css, html, nothing, type LitElement, type TemplateResult } from "lit";
import { state } from "lit/decorators.js";

import { emit } from "../../internal/emit.js";
import { syncStates } from "../../internal/states.js";
import { property } from "../../internal/property.js";
import { apiRequestInit, csrfRequestInit } from "../api-client.js";
import { signInAgainHref } from "../return-path.js";
import { isNoSession } from "../session-controller.js";
import { stampExportparts } from "../exportparts.js";
import { focusVisibleStyles, t } from "../../styles/index.js";

import { accountBaseStyles, ZitadelMyBase } from "./base.js";
import type {
  AccountRequest,
  AccountSection,
  AccountSectionContext,
  AccountWriteOptions,
} from "./section.js";

import "../../atoms/index.js";

/**
 * The locale key of the message a failed write shows when the server gives no reason of its own.
 */
const WRITE_FAILED_KEY = "account.write.error";

/**
 * Where one section's data stands. The data stays while it is read again, so a form on screen is
 * not torn down by the read that follows a write.
 */
interface SectionState {
  readonly status: "loading" | "ready" | "error";
  readonly data: object | null;
  readonly busy: boolean;
  readonly writeError: string;
  readonly writeNotice: string;
  readonly confirming: string;
  readonly typed: string;
  readonly signIn: boolean;
  /**
   * The request options with the CSRF token read along with the data, so a write of this data is
   * refused once somebody else's session has replaced the one that read it.
   */
  readonly csrf: RequestInit | null;
}

/**
 * The state of a section before its first read.
 */
const INITIAL_SECTION_STATE: SectionState = {
  status: "loading",
  data: null,
  busy: false,
  writeError: "",
  writeNotice: "",
  confirming: "",
  typed: "",
  signIn: false,
  csrf: null,
};

/**
 * The detail of `account-section-busy`, an internal event between an account section and its page:
 * which section started or stopped a write, or a sign-out.
 *
 * @internal
 */
export interface ZitadelSectionBusyDetail {
  /**
   * The id of the section, such as `details`.
   */
  readonly section: string;
  /**
   * Whether the section is busy now.
   */
  readonly busy: boolean;
}

/**
 * Tells the page that holds a section that the section started or stopped a write. The event does
 * not bubble, so it reaches the page's own listeners only and never the document.
 *
 * @param target - The section element.
 * @param detail - Which section, and whether it is busy now.
 */
function announceSectionBusy(target: EventTarget, detail: ZitadelSectionBusyDetail): void {
  target.dispatchEvent(
    new CustomEvent<ZitadelSectionBusyDetail>("account-section-busy", {
      bubbles: false,
      composed: false,
      detail,
    }),
  );
}

/**
 * The detail of `zitadel-profile-update`: which section of the account area changed, and what the
 * visitor did to it.
 */
export interface ZitadelProfileUpdateDetail {
  /**
   * The id of the section that changed, such as `details`.
   */
  readonly section: string;
  /**
   * What changed, such as `update` for the profile or `change` for the password. A write that
   * names no action reports `update`.
   */
  readonly action: string;
}

/**
 * The base of every `<zitadel-my-*>` element: one section of the signed-in user's account area.
 *
 * A subclass is a tag whose file returns the section through {@link ZitadelMyElement.definition}.
 * Standalone, it draws the page shell and the card around the section, with the section's title as
 * the heading. With the `embedded` attribute it draws only the section, transparent, under a
 * heading of its own. The page `<zitadel-my-profile>` embeds the element of the active tab that
 * way.
 *
 * The element owns the loading, error and empty states, the retry, the CSRF token of every write
 * and the signed-out state of the section. It sends the read of a section with the session cookie.
 *
 * @csspart heading - The section's title, standalone only.
 * @csspart element - The wrapper of an embedded section.
 * @csspart section - The section.
 * @csspart section-title - The heading of an embedded section.
 * @csspart state - A loading, signed-out, empty or error message.
 * @csspart retry - The button that reads a failed section again.
 * @csspart sign-in - The "Sign in again" link.
 * @slot heading - Replaces the text of the section's heading.
 * @slot empty - Replaces the message of an empty section.
 * @slot signed-out - Replaces the message shown when nobody is signed in.
 * @slot actions - Extra controls after the section, once its data is shown.
 * @cssstate loading - The identity or the section's data is being read.
 * @cssstate error - Loading or a write failed.
 * @cssstate empty - The section has nothing to show.
 * @cssstate signed-out - Nobody is signed in.
 * @cssstate confirming - A question or an inline edit is open.
 * @fires {CustomEvent<ZitadelProfileUpdateDetail>} zitadel-profile-update - A write of the section succeeded.
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The visitor signed out in this section, or deleted the account.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
export abstract class ZitadelMyElement extends ZitadelMyBase {
  static override styles = [
    accountBaseStyles,
    css`
      .element {
        display: flex;
        flex-direction: column;
        gap: ${t.spacing["4"]};
        background: transparent;
      }
      .identity {
        display: flex;
        flex-direction: column;
        gap: ${t.spacing["0-5"]};
        overflow-wrap: anywhere;
        text-align: left;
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
      .section:focus-visible {
        ${focusVisibleStyles};
        outline-offset: ${t.spacing["2"]};
      }
      .sign-in {
        font: inherit;
        color: ${t.theme.link};
        text-decoration: underline;
        text-underline-offset: ${t.spacing["1"]};
      }
      .sign-in:hover {
        color: ${t.theme.foreground};
      }
      .sign-in:focus-visible {
        ${focusVisibleStyles};
      }
    `,
  ];

  /**
   * Draws only the section, without the page shell and the card, and transparent so that it sits
   * inside the page that embeds it. The heading becomes the section's own `h2`.
   */
  @property({ type: Boolean, reflect: true }) accessor embedded = false;

  private readonly internals = this.attachInternals();

  private readonly sectionStates = new Map<string, SectionState>();

  // The newest read of the section, so an older answer that arrives late is dropped.
  private latestRead: symbol | undefined;

  // The user the section last drew for, so another user never sees or saves what it held.
  private drawnFor = "";

  /**
   * Whether a write was refused because the sign-in behind the data had changed.
   */
  @state() private accessor staleWriteRefused = false;

  /**
   * The section this element draws. A subclass returns it from its tag file, where the section
   * itself is defined beside this file.
   */
  protected abstract get definition(): AccountSection;

  /**
   * The section this element draws, read by the page that nests it. The page names the tab after
   * the section's id and titles it with the section's title, so it needs the section without the
   * `protected` access of {@link ZitadelMyElement.definition}.
   *
   * @internal
   * @returns The section this element draws.
   */
  get section(): AccountSection {
    return this.definition;
  }

  /**
   * Adds the styles of the element's section to its shadow root, which `static styles` cannot
   * name because each tag has its own section.
   *
   * @returns The render root.
   */
  protected override createRenderRoot(): HTMLElement | DocumentFragment {
    const root = super.createRenderRoot();
    const { styles } = this.definition;
    if (styles && root instanceof ShadowRoot) {
      const { elementStyles } = this.constructor as typeof ZitadelMyElement;
      adoptStyles(root, [...elementStyles, styles]);
    }
    return root;
  }

  /**
   * Throws away everything the section holds once another user is signed in, before it draws.
   */
  override willUpdate(): void {
    super.willUpdate();
    if (this.drawnFor && this.drawnFor !== this.session.userId) {
      this.resetSections();
    }
    this.drawnFor = this.session.userId;
  }

  override updated(): void {
    if (this.session.userId && !this.sectionStates.has(this.definition.id)) {
      void this.load(this.definition);
    }
    stampExportparts(this.renderRoot);
    const signedIn = Boolean(this.session.userId);
    const current = this.stateOf(this.definition);
    syncStates(this.internals.states, {
      loading: signedIn ? current.status === "loading" : !this.identitySettled,
      error: signedIn
        ? current.status === "error" || current.writeError !== ""
        : this.session.errorMessage !== "",
      empty:
        signedIn &&
        current.status === "ready" &&
        this.renderRoot.querySelector("[data-empty]") !== null,
      "signed-out": !signedIn && this.identitySettled && this.session.errorMessage === "",
      confirming: current.confirming !== "",
    });
  }

  override render() {
    const body = this.renderBody();
    if (this.embedded) {
      return html`<div part="element" class="element">${body}</div>`;
    }
    return html`
      <zl-page-shell ?data-widget=${this.variant !== "page"}>
        <zl-card ?data-suppress-header=${this.suppressHeader}>
          <h1
            id="heading"
            slot="header"
            part="heading"
            class="title ${this.suppressHeader ? "sr-only" : ""}"
          >
            <slot name="heading">${this.text(this.definition.title)}</slot>
          </h1>
          ${body}
        </zl-card>
      </zl-page-shell>
    `;
  }

  private renderBody() {
    const signedOut = !this.session.userId;
    const failed = signedOut && this.identitySettled && this.session.errorMessage !== "";
    const ended = signedOut && this.identitySettled && !failed;
    const loading = signedOut && !this.identitySettled ? this.text("account.identity.loading") : "";
    const signInHref = ended ? signInAgainHref(this.signInUrl, window.location.href) : undefined;
    return html`
      <div role="status" part=${loading || ended ? "state" : nothing} class=${loading || ended ? "state" : "live"}>${ended ? html`<slot name="signed-out">${this.text(this.session.deleted ? "account.deleted" : "account.signed_out")}</slot>` : loading}</div>
      ${
        signInHref
          ? html`<p part="state" class="state"><a part="sign-in" class="sign-in" href=${signInHref}>${this.text("account.sign_in")}</a></p>`
          : nothing
      }
      ${
        failed
          ? html`<p part="state" class="state" role="alert">
            ${this.text("account.session.error")}
          </p>`
          : nothing
      }
      ${
        !signedOut && this.staleWriteRefused
          ? html`<p part="state" class="state" role="alert">${this.text("account.session.changed")}</p>`
          : nothing
      }
      ${signedOut ? nothing : this.renderSection(this.definition)}
    `;
  }

  private renderSection(section: AccountSection) {
    const current = this.stateOf(section);
    const signInHref = current.signIn
      ? signInAgainHref(this.signInUrl, window.location.href)
      : undefined;
    const alert = [
      current.writeError,
      current.status === "error" ? this.text("account.section.error") : "",
    ]
      .filter(Boolean)
      .join(" ");
    const notice = [
      current.writeNotice,
      current.status === "loading" ? this.text("account.section.loading") : "",
    ]
      .filter(Boolean)
      .join(" ");
    return html`
      <section
        part="section"
        class="section"
        data-section=${section.id}
        aria-labelledby=${this.embedded ? "section-title" : "heading"}
        tabindex="-1"
        aria-busy=${current.status === "loading" || current.busy ? "true" : "false"}
      >
        ${
          this.embedded
            ? html`<h2 id="section-title" part="section-title" class="section-title">
                <slot name="heading">${this.text(section.title)}</slot>
              </h2>`
            : nothing
        }
        <p role="alert" part=${alert ? "state" : nothing} class=${alert ? "state" : "live"}>${alert}</p>
        <p role="status" part=${notice || signInHref ? "state" : nothing} class=${notice || signInHref ? "state" : "live"}>${notice}${signInHref ? html`<a part="sign-in" class="sign-in" href=${signInHref}>${this.text("account.sign_in_again")}</a>` : nothing}</p>
        ${this.renderSectionContent(section, current)}
        ${current.status === "ready" ? html`<slot name="actions"></slot>` : nothing}
      </section>
    `;
  }

  private renderSectionContent(
    section: AccountSection,
    current: SectionState,
  ): TemplateResult | typeof nothing {
    if (current.status === "loading") {
      return nothing;
    }
    if (current.status === "error") {
      return html`
        <zl-button
          part="retry"
          hierarchy="outline"
          size="small"
          label=${this.text("account.section.retry")}
          @click=${() => {
            this.patchState(section, { status: "loading" });
            void this.load(section);
          }}
        ></zl-button>
      `;
    }
    if (section.isEmpty?.(current.data)) {
      return html`<slot name="empty" data-empty>
        <p part="state" class="state">
          ${this.text(section.emptyMessage ?? "account.section.empty")}
        </p>
      </slot>`;
    }
    return section.render(current.data, this.contextFor(section));
  }

  private stateOf(section: AccountSection): SectionState {
    return this.sectionStates.get(section.id) ?? INITIAL_SECTION_STATE;
  }

  private patchState(section: AccountSection, patch: Partial<SectionState>): void {
    const wasBusy = this.stateOf(section).busy;
    this.sectionStates.set(section.id, {
      ...this.stateOf(section),
      ...patch,
    });
    if (patch.busy !== undefined && patch.busy !== wasBusy) {
      announceSectionBusy(this, { section: section.id, busy: patch.busy });
    }
    this.requestUpdate();
  }

  private contextFor(section: AccountSection): AccountSectionContext {
    return {
      projectId: this.resolve().project.projectId,
      language: this.translations.language,
      identifier: this.session.identifier,
      user: {
        userId: this.session.userId,
        display: this.session.display,
        identifier: this.session.identifier,
      },
      busy: this.stateOf(section).busy,
      signInRequired: this.stateOf(section).signIn,
      confirming: this.stateOf(section).confirming,
      confirm: (key) => {
        const asked = this.stateOf(section).confirming;
        this.patchState(section, { confirming: key, typed: "" });
        void this.moveFocus(key, asked);
      },
      typed: this.stateOf(section).typed,
      type: (value) => this.patchState(section, { typed: value }),
      dismissNotice: () => this.patchState(section, { writeNotice: "" }),
      text: (key, values) => this.text(key, values),
      read: (request) => this.read(request),
      write: (request, options) => this.write(section, request, options),
      reload: () => this.load(section),
      signOut: () => this.signOut(section),
      sessionEnded: () => this.sessionEnded(),
      signedOut: (deleted) => this.signedOut(deleted),
    };
  }

  private async load(section: AccountSection): Promise<void> {
    const read = Symbol(section.id);
    this.latestRead = read;
    // Recorded without asking for a render: a section with no state already draws as loading.
    this.sectionStates.set(section.id, this.stateOf(section));
    const isOutdated = () => !this.session.userId || this.latestRead !== read;
    try {
      // The token is read first: a sign-in that changes in between then refuses the write.
      const { client, project } = this.resolve();
      const csrf = await csrfRequestInit(client, project.projectId);
      const data = await section.load(this.contextFor(section));
      if (!isOutdated()) {
        this.patchState(section, { status: "ready", data, csrf });
      }
    } catch (error) {
      if (isOutdated()) {
        return;
      }
      if (isNoSession(error)) {
        this.sessionEnded();
        return;
      }
      this.patchState(section, { status: "error" });
    }
  }

  private async read<Result>(request: AccountRequest<Result>): Promise<Result> {
    const user = this.session.userId;
    try {
      return await request(this.resolve().client, apiRequestInit);
    } catch (error) {
      if (this.session.userId === user && isNoSession(error)) {
        this.sessionEnded();
      }
      throw error;
    }
  }

  private async write<Result>(
    section: AccountSection,
    request: AccountRequest<Result>,
    options: AccountWriteOptions = {},
  ): Promise<boolean> {
    if (this.stateOf(section).busy) {
      return false;
    }
    const asked = this.stateOf(section).confirming;
    const { csrf } = this.stateOf(section);
    const user = this.session.userId;
    this.staleWriteRefused = false;
    const control = this.shadowRoot?.activeElement ?? null;
    this.patchState(section, {
      busy: true,
      writeError: "",
      writeNotice: "",
      confirming: options.keepOpenOnRefusal ? this.stateOf(section).confirming : "",
      typed: "",
      signIn: false,
    });
    try {
      await request(this.resolve().client, csrf ?? apiRequestInit);
    } catch (error) {
      if (this.session.userId !== user) {
        return false;
      }
      if (error instanceof AuthCsrfInvalidError) {
        await this.refuseStaleWrite();
        return false;
      }
      if (isNoSession(error)) {
        this.sessionEnded();
        return false;
      }
      this.patchState(section, {
        busy: false,
        writeError:
          (error instanceof Error ? options.errorMessage?.(error) : undefined) ??
          this.text(WRITE_FAILED_KEY),
        signIn: error instanceof UserSignInRequiredError,
      });
      await this.restoreFocus(control);
      if (options.reload === "always") {
        await this.load(section);
      }
      if (asked) {
        await this.moveFocus(this.stateOf(section).confirming, asked);
      }
      return false;
    }
    // The server made the change. With nobody signed in now, the section still reports it, as a
    // deletion must; with another user signed in, nothing of it is theirs.
    if (this.session.userId !== user) {
      return !this.session.userId;
    }
    this.patchState(section, {
      busy: false,
      writeNotice: options.successMessage ?? "",
      confirming: "",
    });
    await this.restoreFocus(control);
    void emit(this, "zitadel-profile-update", {
      section: section.id,
      action: options.action ?? "update",
    });
    if (options.reload !== false) {
      await this.load(section);
    }
    if (asked) {
      await this.moveFocus(this.stateOf(section).confirming, asked);
    }
    return true;
  }

  /**
   * Drops the state of the section, and with it the data, the typed text and any open question.
   */
  private resetSections(): void {
    for (const [id, current] of this.sectionStates) {
      if (current.busy) {
        announceSectionBusy(this, { section: id, busy: false });
      }
    }
    this.sectionStates.clear();
    this.latestRead = undefined;
  }

  /**
   * Starts over after the server refused a write whose data another sign-in had read, and has
   * every element of the page read who is signed in again.
   */
  private async refuseStaleWrite(): Promise<void> {
    this.resetSections();
    this.staleWriteRefused = true;
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT, { detail: null }));
    this.requestUpdate();
    await this.updateComplete;
    this.renderRoot.querySelector<HTMLElement>("section")?.focus();
  }

  /**
   * Gives the focus back to the control that started a write. A control is disabled while the
   * write runs, and a disabled control loses the focus, so the visitor would land on the page. The
   * focus stays where the visitor put it meanwhile, and nothing moves when the control is gone.
   *
   * @param control - The focused element when the write started, if any.
   * @returns Once the focus has moved.
   */
  private async restoreFocus(control: Element | null): Promise<void> {
    await this.updateComplete;
    if (!(control instanceof HTMLElement) || !control.isConnected) {
      return;
    }
    const outside = document.activeElement;
    if (
      this.shadowRoot?.activeElement ||
      (outside && outside !== document.body && outside !== this)
    ) {
      return;
    }
    if ("updateComplete" in control) {
      await control.updateComplete;
    }
    control.focus();
  }

  /**
   * Keeps the focus with the visitor when a question is asked or withdrawn, because the control
   * they were on is replaced. An open question takes it on its `data-focus` control. A withdrawn
   * one gives it back to the `data-ask` button that asked it, or to the section when that button
   * is gone, as after removing its row. A visitor whose focus has left the element meanwhile
   * keeps it where they put it.
   *
   * @param asking - The key of the question now open, or an empty string.
   * @param asked - The key of the question that was open before.
   * @returns Once the focus has moved.
   */
  private async moveFocus(asking: string, asked: string): Promise<void> {
    await this.updateComplete;
    const inside = this.shadowRoot?.activeElement || this.querySelector(":focus");
    if (!inside && document.activeElement !== document.body) {
      return;
    }
    const target = asking
      ? this.renderRoot.querySelector<LitElement>("[data-focus]")
      : [...this.renderRoot.querySelectorAll<LitElement>("[data-ask]")].find((control) => {
          return control.dataset.ask === asked;
        });
    if (!target) {
      const fallback =
        this.renderRoot.querySelector<HTMLElement>("a.sign-in") ??
        this.renderRoot.querySelector<HTMLElement>("section");
      fallback?.focus();
      return;
    }
    await target.updateComplete;
    target.focus();
  }

  private async signOut(section: AccountSection): Promise<void> {
    if (this.stateOf(section).busy) {
      return;
    }
    this.patchState(section, { busy: true, writeError: "", writeNotice: "" });
    await this.session.signOut(undefined);
    // The controller keeps the reason it failed; it is empty after a sign-out that went through.
    if (this.session.errorMessage) {
      this.patchState(section, {
        busy: false,
        writeError: this.text("account.session.signout_error"),
      });
      this.session.clearError();
      return;
    }
    this.sessionEnded();
  }

  protected override sessionEnded(deleted = false): void {
    this.sectionStates.clear();
    this.staleWriteRefused = false;
    super.sessionEnded(deleted);
  }
}
