import { css, html, nothing } from "lit";
import { customElement, state } from "lit/decorators.js";
import { property } from "../internal/property.js";
import { initialOf, pageLanguage } from "../internal/text-case.js";

import { applyBaseTokens, applyBrandingTokens } from "./branding-to-tokens.js";
import { LocaleController } from "./locale-controller.js";
import type { Locale } from "./locales/index.js";
import { resolveApi } from "./resolve-api.js";
import { webAddress } from "./return-path.js";
import { SessionController } from "./session-controller.js";
import { ZitadelConfigured, stampTheme } from "./surface.js";
import { ThemeController, type ThemeMode } from "./theme-controller.js";
import { baseHostStyles, focusVisibleStyles, t } from "../styles/index.js";
import { syncStates } from "../internal/states.js";
import { stampExportparts } from "./exportparts.js";

import "../atoms/zl-icon.js";

/**
 * `<zitadel-logout>` — orchestrator-tier element that lets the signed-in user
 * sign out without touching the flow API.
 *
 * Reads the user's identity from the typed `getMySession` operation
 * (`GET /sessions/me`, credentialed) — the same source as `<zitadel-session>`,
 * so both signed-in surfaces stay consistent and work against the real backend.
 * The avatar/preview show `name`, then `email`, then the always-present
 * `user_id`. NOTE: the current server response includes only the `user_id`, so
 * the avatar falls back to the id until the backend returns a human-readable
 * `name`/`email`.
 *
 * It renders an avatar trigger with a dropdown that exposes a "Sign out"
 * action, and calls the typed `revokeMySession` operation in `@zitadel/api`
 * (`DELETE /sessions/me`). The server clears the session cookie via
 * `Set-Cookie: Max-Age=0`; on success the element fires `zitadel-signout`
 * and optionally navigates to `post-sign-out-url`.
 *
 * It renders only once `GET /sessions/me` names a user: while the request is
 * in flight, when there is no session or it cannot be read, and once signed
 * out without a `post-sign-out-url`, it renders nothing.
 *
 * ## Template-slot mode
 *
 * When the consumer projects a `<template>` child the element renders the
 * template's clone into its light DOM with `{{display}}`, `{{identifier}}`,
 * and `{{initial}}` substituted (`{{name}}` and `{{email}}` fill as legacy
 * aliases of the first two). Any element with `data-action="logout"` inside
 * the cloned template triggers the sign-out flow. This mirrors the
 * placeholder element's contract so existing markup keeps working.
 *
 * Default styles consume the `--zl-*` design tokens so tenant branding
 * applies automatically.
 * @csspart trigger - The avatar button that opens the menu.
 * @csspart menu - The menu.
 * @csspart preview - The block naming the signed-in user at the top of the menu.
 * @csspart preview-avatar - The avatar of that block.
 * @csspart identity-name - The user's name, else identifier, else id.
 * @csspart identity-identifier - The identifier, shown under a name.
 * @csspart actions - The list of actions of the menu.
 * @csspart profile-link - The link to the account page.
 * @csspart sign-out - The sign-out button.
 * @csspart state - The error message.
 * @slot heading - Replaces the block naming the signed-in user.
 * @slot actions - Extra menu entries, before the sign-out button.
 * @cssstate loading - The identity is being read, or the sign-out is in flight.
 * @cssstate error - Loading the session or signing out failed.
 * @cssstate signed-out - Nobody is signed in, so nothing is shown.
 * @cssstate open - The menu is open.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-logout")
export class ZitadelLogout extends ZitadelConfigured {
  static override styles = [
    baseHostStyles,
    css`
      :host {
        display: inline-block;
        position: relative;
      }

      .trigger {
        all: unset;
        cursor: pointer;
        width: 2.5rem;
        height: 2.5rem;
        border-radius: ${t.radius.full};
        background: ${t.theme.primary};
        color: ${t.theme.primaryForeground};
        font-size: ${t.text.sm.size};
        font-weight: ${t.font.weight.semibold};
        display: inline-flex;
        align-items: center;
        justify-content: center;
        letter-spacing: 0.02em;
        user-select: none;
        transition: box-shadow ${t.motion.duration.fast} ${t.motion.easing.standard};
      }
      .trigger:focus-visible {
        ${focusVisibleStyles};
      }
      .trigger[aria-expanded="true"] {
        box-shadow: 0 0 0 2px ${t.theme.ring};
      }

      .dropdown {
        position: absolute;
        top: calc(100% + ${t.spacing["2"]});
        right: 0;
        width: 14rem;
        background: ${t.theme.popover};
        border: 1px solid ${t.theme.border};
        border-radius: ${t.radius.lg};
        box-shadow: ${t.shadow.lg};
        z-index: 9999;
        overflow: hidden;
      }

      .preview {
        display: flex;
        align-items: center;
        gap: ${t.spacing["4"]};
        padding: ${t.spacing["4"]};
        border-bottom: 1px solid ${t.theme.border};
      }
      .preview-avatar {
        flex-shrink: 0;
        width: 2.5rem;
        height: 2.5rem;
        border-radius: ${t.radius.full};
        background: ${t.theme.primary};
        color: ${t.theme.primaryForeground};
        font-size: ${t.text.sm.size};
        font-weight: ${t.font.weight.semibold};
        display: inline-flex;
        align-items: center;
        justify-content: center;
      }
      .preview-info {
        min-width: 0;
        flex: 1;
      }
      .preview-name {
        font-size: ${t.text.sm.size};
        font-weight: ${t.font.weight.semibold};
        color: ${t.theme.foreground};
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
      }
      .preview-email {
        font-size: ${t.text.xs.size};
        color: ${t.theme.mutedForeground};
        white-space: nowrap;
        overflow: hidden;
        text-overflow: ellipsis;
        margin-top: ${t.spacing["0-5"]};
      }

      .actions {
        padding: ${t.spacing["2"]};
      }
      .signout-btn {
        all: unset;
        cursor: pointer;
        display: flex;
        align-items: center;
        gap: ${t.spacing["2"]};
        width: 100%;
        padding: ${t.spacing["2"]} ${t.spacing["4"]};
        border-radius: ${t.radius.md};
        color: ${t.theme.destructive};
        font-size: ${t.text.sm.size};
        font-weight: ${t.font.weight.medium};
        box-sizing: border-box;
      }
      .profile-link {
        display: flex;
        align-items: center;
        width: 100%;
        box-sizing: border-box;
        padding: ${t.spacing["2"]} ${t.spacing["4"]};
        border-radius: ${t.radius.md};
        color: ${t.theme.foreground};
        font-size: ${t.text.sm.size};
        font-weight: ${t.font.weight.medium};
        text-decoration: none;
      }
      .profile-link:hover {
        background: color-mix(in srgb, ${t.theme.foreground} 8%, transparent);
      }
      .profile-link:focus-visible {
        ${focusVisibleStyles};
      }
      .signout-btn:hover:not([disabled]) {
        background: color-mix(in srgb, ${t.theme.destructive} 12%, transparent);
      }
      .signout-btn:focus-visible {
        ${focusVisibleStyles};
      }
      .signout-btn[disabled] {
        cursor: not-allowed;
        opacity: 0.5;
      }
      .signout-btn svg {
        flex-shrink: 0;
      }

      .error-bar {
        padding: ${t.spacing["2"]} ${t.spacing["4"]};
        font-size: ${t.text.xs.size};
        color: ${t.theme.destructive};
        background: color-mix(in srgb, ${t.theme.destructive} 12%, transparent);
        border-top: 1px solid ${t.theme.border};
      }
    `,
  ];

  /** URL to navigate to after a successful sign-out. */
  @property({ type: String, attribute: "post-sign-out-url" }) accessor postSignOutUrl = "";

  /**
   * Address of the account page the "Manage account" link in the menu goes to. Leave it empty for no
   * link. Only an `http:` or `https:` address is used: a `javascript:` or other value shows no link.
   */
  @property({ type: String, attribute: "profile-url" }) accessor profileUrl = "";

  /**
   * BCP 47 language tag (for example `"de"` or `"en-US"`) the menu texts are shown in. It falls back
   * to `navigator.language`, then to `document.documentElement.lang`.
   */
  @property({ type: String }) override accessor lang = "";

  /**
   * Custom locale dictionaries keyed by language code. Each entry is merged over the built-in
   * dictionary of its language, and the `en` entries fill the gaps of any other language.
   */
  @property({ attribute: false }) accessor locales:
    | Readonly<Record<string, Partial<Locale>>>
    | undefined;

  /**
   * Colour mode: `light`, `dark`, or `auto` (follow `prefers-color-scheme`).
   * Empty means "not stated" and defaults to `auto` — the control lives
   * inside the app's own chrome, so it follows the visitor's preference
   * rather than forcing the dark login surface. Set it explicitly when the
   * surrounding app surface is fixed: `<zitadel-logout theme="dark">`.
   */
  @property({ type: String }) accessor theme: "" | ThemeMode = "";

  @state() private accessor open = false;

  @state() private accessor identitySettled = false;

  private readonly internals = this.attachInternals();

  // Set once in `connectedCallback` based on whether a `<template>` child is
  // present. Not reactive — switching modes mid-life would require re-running
  // light-DOM mutation, which we don't support.
  private templateMode = false;

  // The consumer-supplied `<template>` and its currently projected clone. The
  // template is re-projected whenever identity changes so a late config /
  // identity fetch updates the light-DOM markup rather than leaving it blank.
  private pendingTemplate: HTMLTemplateElement | null = null;

  private projectedContainer: HTMLElement | null = null;

  private readonly themeController = new ThemeController(this);

  // Re-projects once identity settles so template-mode markup shows it.
  private readonly session = new SessionController(
    this,
    () => resolveApi(this.project, this.projectAttrs, "<zitadel-logout>"),
    (key) => this.i18n.text(key),
    () => {
      this.identitySettled = true;
      this.projectTemplate();
    },
  );

  private readonly i18n = new LocaleController(this, () => ({
    lang: this.lang,
    locales: this.locales,
  }));

  override connectedCallback(): void {
    super.connectedCallback();

    const tmpl = this.querySelector("template");
    if (tmpl instanceof HTMLTemplateElement) {
      this.templateMode = true;
      this.pendingTemplate = tmpl;
      this.projectTemplate();
    }

    document.addEventListener("click", this.handleDocumentClick);
    document.addEventListener("keydown", this.handleDocumentKeydown);
  }

  override disconnectedCallback(): void {
    super.disconnectedCallback();
    document.removeEventListener("click", this.handleDocumentClick);
    document.removeEventListener("keydown", this.handleDocumentKeydown);
  }

  override willUpdate(): void {
    // No branding payload reaches this element (yet); the empty overrides
    // call keeps the token pipeline identical to the other orchestrator
    // surfaces so a future branding input only has to change the argument.
    this.themeController.setModePreference(this.theme === "" ? undefined : this.theme, "auto");
    const root = this.shadowRoot;
    if (root && !this.templateMode) {
      applyBaseTokens(root);
      applyBrandingTokens(root, undefined);
    }
    stampTheme(this, this.themeController);
  }

  /**
   * Forwards the parts of the atoms and sets the custom states after every render.
   */
  override updated(): void {
    stampExportparts(this.renderRoot);
    const failed = this.session.errorMessage !== "";
    syncStates(this.internals.states, {
      loading: !this.identitySettled || this.session.loading,
      error: failed,
      "signed-out": this.identitySettled && !this.session.userId && !failed,
      open: this.open,
    });
  }

  /**
   * The avatar's letter: the first character of the identity label, upper-cased.
   *
   * Read only once `session.userId` is set, so the label is never empty.
   *
   * @returns The initial shown on the avatar and in the `{{initial}}` token.
   */
  private get initial(): string {
    return initialOf(this.session.label, pageLanguage());
  }

  /**
   * Clones the consumer-supplied `<template>` into the light DOM, fills the
   * `{{display}}`, `{{identifier}}`, and `{{initial}}` tokens (plus the
   * legacy `{{name}}`/`{{email}}` aliases) via a TreeWalker, and
   * wires every element with `data-action="logout"` to trigger sign-out.
   * Light-DOM mounting is deliberate so the consumer's existing CSS applies.
   *
   * Re-runnable: each call replaces the previously projected clone, so a late
   * identity fetch (or a `project` assigned post-mount) updates the rendered
   * markup instead of leaving the placeholders stuck on their initial values.
   * With no signed-in user it removes any projected clone and projects nothing.
   */
  private projectTemplate(): void {
    if (!this.templateMode || !this.pendingTemplate) return;
    if (!this.session.userId) {
      this.projectedContainer?.remove();
      this.projectedContainer = null;
      return;
    }

    const clone = this.pendingTemplate.content.cloneNode(true) as DocumentFragment;
    fillTemplateTokens(clone, this.session.display, this.session.identifier, this.initial);

    const container = document.createElement("span");
    container.appendChild(clone);
    this.projectedContainer?.remove();
    this.projectedContainer = container;
    this.appendChild(container);

    const targets = container.querySelectorAll<HTMLElement>('[data-action="logout"]');
    targets.forEach((el) => {
      el.addEventListener("click", (event) => {
        event.preventDefault();
        void this.doLogout();
      });
    });
  }

  private readonly handleDocumentClick = (event: MouseEvent): void => {
    if (!this.open) return;
    if (event.composedPath().includes(this)) return;
    this.open = false;
  };

  private readonly handleDocumentKeydown = (event: KeyboardEvent): void => {
    if (!this.open) return;
    if (event.key !== "Escape") return;
    this.open = false;
    this.shadowRoot?.querySelector<HTMLButtonElement>(".trigger")?.focus();
  };

  private toggleOpen(): void {
    this.open = !this.open;
    this.session.clearError();
  }

  /**
   * Signs out and closes the menu, then navigates to `postSignOutUrl` when one
   * is set, or otherwise stops rendering, since nobody is signed in any more.
   * A refused `postSignOutUrl` keeps the avatar menu, which shows why; a
   * projected template has nowhere to show it, so it stops rendering too.
   *
   * @returns Once the sign-out has settled and any navigation has started.
   */
  private async doLogout(): Promise<void> {
    const closeMenu = () => {
      this.open = false;
    };
    if (!(await this.session.signOut(closeMenu))) return;
    if (this.postSignOutUrl && typeof window !== "undefined") {
      const navigated = this.navigateTo(this.postSignOutUrl, (url) => {
        window.location.href = url;
      });
      if (navigated && leavesDocument(this.postSignOutUrl)) {
        return;
      }
      if (!navigated && !this.templateMode) {
        return;
      }
    }
    this.session.clearIdentity();
    this.projectTemplate();
  }

  /**
   * Navigates the browser to `target` when it resolves to an `http:` or
   * `https:` URL against the document base; any other scheme (`javascript:`,
   * `data:`, …) is refused and shown as the error message in the open menu.
   *
   * @param target - The app-supplied URL to navigate to.
   * @param assign - Performs the navigation once the scheme is allowed.
   * @returns Whether the navigation went ahead.
   */
  private navigateTo(target: string, assign: (url: string) => void): boolean {
    let allowed = false;
    try {
      const { protocol } = new URL(target, document.baseURI);
      allowed = protocol === "http:" || protocol === "https:";
    } catch {
      allowed = false;
    }
    if (!allowed) {
      this.session.fail("signed-in.refused");
      this.open = true;
      this.requestUpdate();
      return false;
    }
    assign(target);
    return true;
  }

  private handleSignOutClick(event: Event): void {
    event.preventDefault();
    void this.doLogout();
  }

  override render() {
    if (!this.session.userId) {
      return nothing;
    }
    if (this.templateMode) {
      // Rendering happens into the light DOM via `projectTemplate`. The
      // shadow root stays empty so the projected markup is the only thing
      // the user sees.
      return nothing;
    }

    const profile = this.profileUrl
      ? webAddress(this.profileUrl, document.baseURI)?.href
      : undefined;
    return html`
      <button
        part="trigger"
        class="trigger"
        type="button"
        aria-label=${this.open ? this.i18n.text("logout.trigger.close") : this.i18n.text("logout.trigger.open")}
        aria-expanded=${this.open ? "true" : "false"}
        aria-haspopup="dialog"
        @click=${this.toggleOpen}
      >
        ${this.initial}
      </button>

      ${
        this.open
          ? html`
            <div part="menu" class="dropdown" role="dialog" aria-label=${this.i18n.text("logout.menu")}>
              <slot name="heading">
                <div part="preview" class="preview">
                  <div part="preview-avatar" class="preview-avatar" aria-hidden="true">
                    ${this.initial}
                  </div>
                  <div class="preview-info">
                    <div part="identity-name" class="preview-name">${this.session.label}</div>
                    ${
                      this.session.display && this.session.identifier
                        ? html`<div part="identity-identifier" class="preview-email">
                          ${this.session.identifier}
                        </div>`
                        : nothing
                    }
                  </div>
                </div>
              </slot>

              <div part="actions" class="actions">
                ${
                  profile
                    ? html`<a
                        part="profile-link"
                        class="profile-link"
                        href=${profile}
                        data-testid="zitadel-logout-profile"
                        >${this.i18n.text("logout.profile")}</a
                      >`
                    : nothing
                }
                <slot name="actions"></slot>
                <button
                  part="sign-out"
                  class="signout-btn"
                  type="button"
                  ?disabled=${this.session.loading}
                  @click=${this.handleSignOutClick}
                >
                  ${
                    this.session.loading
                      ? html`<zl-icon name="spinner" size="16" spin decorative></zl-icon>`
                      : html`
                        <svg
                          width="14"
                          height="14"
                          viewBox="0 0 24 24"
                          fill="none"
                          stroke="currentColor"
                          stroke-width="2"
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          aria-hidden="true"
                        >
                          <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" />
                          <polyline points="16 17 21 12 16 7" />
                          <line x1="21" y1="12" x2="9" y2="12" />
                        </svg>
                      `
                  }
                  <span
                    >${
                      this.session.loading
                        ? this.i18n.text("logout.signing_out")
                        : this.i18n.text("signed-in.logout")
                    }</span
                  >
                </button>
              </div>

              ${
                this.session.errorMessage
                  ? html`<div part="state" class="error-bar" role="alert">${this.session.errorMessage}</div>`
                  : nothing
              }
            </div>
          `
          : nothing
      }
    `;
  }
}

/**
 * Whether a sign-out target unloads the page: another origin, path or query, or no fragment at
 * all, since assigning the current URL without one reloads it. A target that differs only by its
 * fragment, such as `#/login`, stays on the same document.
 *
 * @param target - The app-supplied URL the sign-out navigates to.
 * @returns Whether navigating to the target leaves the current page.
 */
function leavesDocument(target: string): boolean {
  const next = new URL(target, document.baseURI);
  const current = new URL(document.URL);
  return (
    next.origin !== current.origin ||
    next.pathname !== current.pathname ||
    next.search !== current.search ||
    next.hash === ""
  );
}

/**
 * Substitutes `{{display}}`, `{{identifier}}`, and `{{initial}}` placeholders
 * inside a fragment's text nodes; `{{name}}` and `{{email}}` fill as legacy
 * aliases of display and identifier so pre-ref templates keep rendering.
 * Walking text nodes (rather than running a regex over `outerHTML`) keeps
 * attributes and structural markup untouched.
 */
function fillTemplateTokens(
  fragment: DocumentFragment,
  display: string,
  identifier: string,
  initial: string,
): void {
  // Single pass with a callback: substituted values are never rescanned, so
  // an identity value containing a token-like substring (or a `$&`-style
  // replacement pattern) renders literally instead of being re-substituted.
  const values: Record<string, string> = {
    display,
    identifier,
    name: display,
    email: identifier,
    initial,
  };
  const walker = document.createTreeWalker(fragment, NodeFilter.SHOW_TEXT);
  let node = walker.nextNode() as Text | null;
  while (node) {
    if (node.textContent) {
      node.textContent = node.textContent.replace(
        /\{\{(display|identifier|name|email|initial)\}\}/g,
        (_, token: string) => values[token] ?? "",
      );
    }
    node = walker.nextNode() as Text | null;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-logout": ZitadelLogout;
  }
}
