import { css, html, nothing } from "lit";
import { customElement, state } from "lit/decorators.js";
import { leavesDocument } from "../internal/leaves-document.js";
import { property } from "../internal/property.js";
import { syncStates } from "../internal/states.js";

import { stampExportparts } from "./exportparts.js";
import { LocaleController } from "./locale-controller.js";
import type { Locale } from "./locales/index.js";
import { resolveApi } from "./resolve-api.js";
import { SessionController } from "./session-controller.js";
import { ZitadelSurface } from "./surface.js";
import { baseHostStyles, t } from "../styles/index.js";

import "../atoms/index.js";

/**
 * `<zitadel-session>` — the "signed in" card.
 *
 * Renders the post-sign-in confirmation surface: a
 * centred auth card reading "Signed in as {identity}" with a **Sign out**
 * action. Composed from the same `<zl-page-shell>` / `<zl-card>` /
 * `<zl-button>` atoms as the `<zitadel-login>` orchestrator, so it inherits
 * tenant branding tokens with no hardcoded colour, radius, or shadow.
 *
 * Like `<zitadel-login>` it is widget-first: the default `variant="widget"`
 * is content-sized and transparent so the card drops into an app's own
 * page; dedicated signed-in routes opt into `variant="page"`, which claims
 * the viewport and paints the surface background (the page paint lives on
 * the internal `<zl-page-shell>`). `theme` resolves through the shared
 * surface base — explicit value, else `dark` for `page` / `auto` for
 * `widget`.
 *
 * This is the companion surface to `<zitadel-login>` for the "go straight to
 * /login" flow: the orchestrator signs the user in and redirects here (or to
 * the consumer's own page); this element proves the session and offers a way
 * back out. The in-app avatar menu lives in the separate `<zitadel-logout>`.
 *
 * - Identity is fetched from the typed `getMySession` operation
 *   (`GET /projects/{project_id}/sessions/me`), sent with credentials so the session cookie
 *   authenticates it. The card shows `name`, then `email`, then the
 *   always-present `user_id`. NOTE: the current server response includes only
 *   the `user_id`, so the card displays the raw id until the backend returns a
 *   human-readable `name`/`email` on `.../sessions/me`. With nobody to show (no
 *   session, or a first read that fails) the card renders without the heading and identity line
 *   rather than throwing.
 * - **Sign out** calls the typed `revokeMySession` operation
 *   (`DELETE /projects/{project_id}/sessions/me`); the server clears the session cookie. On success
 *   the element fires `zitadel-signout` (detail `{ display, identifier }`, matching the
 *   shared SPA contract) and optionally navigates to `post-sign-out-url`.
 *
 * A "Continue" action is intentionally omitted for now: the post-sign-in
 * destination contract is still being decided. Consumers redirect after
 * sign-in via the `<zitadel-login>` `post-sign-in-url`.
 * @csspart heading - The heading.
 * @csspart identity - The line naming the signed-in user.
 * @csspart action - The sign-out button.
 * @csspart state - The signed-out or error message.
 * @slot heading - Replaces the text of the heading.
 * @slot actions - Extra controls after the sign-out button.
 * @slot signed-out - Replaces the message shown when nobody is signed in.
 * @cssstate loading - The identity is being read, or the sign-out is in flight.
 * @cssstate error - Loading the session or signing out failed.
 * @cssstate signed-out - Nobody is signed in.
 *
 * When another tab of the site signs in or out with the components, the card
 * reads the session again and updates in place. The page stays where it is; an
 * app that wants to leave it listens for `zitadel-session-changed` on
 * `document`. A read that fails keeps the user and shows the load error.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */

@customElement("zitadel-session")
export class ZitadelSession extends ZitadelSurface {
  static override styles = [
    baseHostStyles,
    css`
      :host {
        display: block;
        width: 100%;
      }
      /* The same title as the sign-in card's: xl, medium, on a single line
         whose gap to the identity line does the separating. */
      .title {
        margin: 0;
        font-family: ${t.font.family.heading};
        font-size: var(--zl-text-xl-size);
        font-weight: var(--zl-font-weight-medium);
        line-height: 1;
        color: ${t.theme.foreground};
        text-align: left;
      }
      .identity {
        margin: 0;
        font-family: ${t.font.family.sans};
        font-size: ${t.text.sm.size};
        line-height: ${t.text.sm.leading};
        font-weight: ${t.font.weight.normal};
        color: ${t.theme.mutedForeground};
        text-align: left;
        overflow-wrap: anywhere;
      }
      .state {
        margin: 0;
        font-family: ${t.font.family.sans};
        font-size: ${t.text.sm.size};
        line-height: ${t.text.sm.leading};
        color: ${t.theme.mutedForeground};
        text-align: left;
      }
      .live {
        position: absolute;
        margin: 0;
      }
      .error {
        margin: 0;
        font-size: ${t.text.sm.size};
        line-height: ${t.text.sm.leading};
        color: ${t.theme.destructive};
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
    `,
  ];

  /** URL to navigate to after a successful sign-out. */
  @property({ type: String, attribute: "post-sign-out-url" }) accessor postSignOutUrl = "";

  /**
   * Heading text. Unset, the card shows the heading of its language, which is "Signed in as" in
   * English. An explicit value always wins over the translation.
   */
  @property({ type: String }) accessor heading = "";

  /**
   * Sign-out action label. Unset, the card shows the sign-out label of its language, which is
   * "Sign out" in English. An explicit value always wins over the translation.
   */
  @property({ type: String, attribute: "logout-label" }) accessor logoutLabel = "";

  /**
   * BCP 47 language tag (for example `"de"` or `"en-US"`) the card texts are shown in. It falls back
   * to `navigator.language`, then to `document.documentElement.lang`.
   */
  @property({ type: String }) override accessor lang = "";

  /**
   * Custom texts keyed by language code, merged over the built-in dictionary of each language. The
   * same precedence applies as on `<zitadel-login>`.
   */
  @property({ attribute: false }) accessor locales:
    | Readonly<Record<string, Partial<Locale>>>
    | undefined;

  private readonly internals = this.attachInternals();

  @state() private accessor identitySettled = false;

  private readonly session = new SessionController(
    this,
    () => resolveApi(this.project, this.projectAttrs, "<zitadel-session>"),
    (key) => this.i18n.text(key),
    undefined,
    () => {
      this.identitySettled = true;
    },
  );

  private readonly i18n = new LocaleController(this, () => ({
    lang: this.lang,
    locales: this.locales,
  }));

  override willUpdate(): void {
    // No tenant branding payload on this surface (yet) — the theme resolves
    // from the element preference and the variant fallback.
    this.applySurfaceTheme(undefined);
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
    });
  }

  /**
   * Signs out, then optionally navigates to `postSignOutUrl`. A failed sign-out keeps the card. A
   * page that is not left stops showing the identity, and a refused address shows why.
   *
   * @returns Once the sign-out has settled and any navigation has started.
   */
  private async doLogout(): Promise<void> {
    if (!(await this.session.signOut())) {
      return;
    }
    if (this.postSignOutUrl && typeof window !== "undefined") {
      const navigated = this.navigateTo(this.postSignOutUrl, (url) => window.location.assign(url));
      if (navigated && leavesDocument(this.postSignOutUrl)) {
        return;
      }
    }
    this.session.clearIdentity();
  }

  /**
   * Navigates the browser to `target` when it resolves to an `http:` or
   * `https:` URL against the document base; any other scheme (`javascript:`,
   * `data:`, …) is refused and shown as the error message.
   *
   * @param target - The app-supplied URL to navigate to.
   * @param assign - Performs the navigation once the scheme is allowed.
   * @returns Whether the navigation was started.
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
      return false;
    }
    assign(target);
    return true;
  }

  private handleLogout(event: Event): void {
    event.preventDefault();
    void this.doLogout();
  }

  override render() {
    if (this.session.signedOut) {
      return nothing;
    }
    // Static template, so widget polarity is a plain binding — unlike
    // `<zitadel-login>`, whose `zl-page-shell` lives in unsafeHTML-parsed
    // markup and needs the imperative re-stamp loop.
    const signedIn = Boolean(this.session.userId);
    const ended = this.identitySettled && !signedIn && this.session.errorMessage === "";
    const loading = this.identitySettled ? "" : this.i18n.text("account.identity.loading");
    return html`
      <zl-page-shell ?data-widget=${this.variant !== "page"}>
        <zl-card ?data-suppress-header=${this.suppressHeader}>
          ${
            signedIn
              ? html`<h1
                slot="header"
                part="heading"
                class="title ${this.suppressHeader ? "sr-only" : ""}"
              >
                <slot name="heading">${this.heading || this.i18n.text("signed-in.heading")}</slot>
              </h1>`
              : nothing
          }
          ${
            this.session.label
              ? html`<p slot=${this.suppressHeader ? nothing : "header"} part="identity" class="identity">
                ${this.session.label}
              </p>`
              : nothing
          }

          ${
            !ended
              ? html`<zl-button
                  part="action"
                  hierarchy="primary"
                  size="medium"
                  block
                  ?loading=${this.session.loading}
                  data-testid="zitadel-session-logout"
                  label=${this.logoutLabel || this.i18n.text("signed-in.logout")}
                  @zl-submit=${this.handleLogout}
                ></zl-button>
                <slot name="actions"></slot>`
              : nothing
          }

          <div role="status" part=${loading || ended ? "state" : nothing} class=${loading || ended ? "state" : "live"}>${ended ? html`<slot name="signed-out">${this.i18n.text("account.signed_out")}</slot>` : loading}</div>

          ${
            this.session.errorMessage
              ? html`<p part="state" class="error" role="alert">${this.session.errorMessage}</p>`
              : nothing
          }
        </zl-card>
      </zl-page-shell>
    `;
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-session": ZitadelSession;
  }
}
