import { Task } from "@lit/task";
import { css, type CSSResult } from "lit";
import { state } from "lit/decorators.js";

import { emit } from "../../internal/emit.js";
import { property } from "../../internal/property.js";
import { baseHostStyles, focusVisibleStyles, t } from "../../styles/index.js";
import { type Locale, Translations } from "../locales/index.js";
import { resolveApi } from "../resolve-api.js";
import { SessionController } from "../session-controller.js";
import { ZitadelSurface } from "../surface.js";

/**
 * The styles every account element and page shares: the heading, the state messages, the buttons
 * and the phone rules of the card.
 */
export const accountBaseStyles: CSSResult[] = [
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
    .retry {
      all: unset;
      box-sizing: border-box;
      cursor: pointer;
      align-self: flex-start;
      min-height: 2.75rem;
      padding: 0 ${t.spacing["3"]};
      border: 1px solid ${t.theme.border};
      border-radius: ${t.radius.md};
      font-family: ${t.font.family.sans};
      font-size: ${t.text.sm.size};
      font-weight: ${t.font.weight.medium};
      color: ${t.theme.foreground};
    }
    .retry:focus-visible {
      ${focusVisibleStyles};
    }
    zl-card {
      max-width: var(--zl-container-settings);
    }
    /* On a phone the card takes the width: the page shell's 24px gutter leaves the content too narrow. */
    @media (max-width: 480px) {
      zl-page-shell {
        --zl-spacing-6: 0.75rem;
      }
      zl-card {
        max-width: none;
      }
      /* Touch targets: the buttons of the sections reach 44px on a phone. */
      zl-button {
        --zl-spacing-8: 2.75rem;
        --zl-spacing-9: 2.75rem;
      }
    }
  `,
];

/**
 * The state every account element and account page shares: the language and the texts it renders
 * with, the signed-in identity, and the sign-out and signed-out hand-offs.
 *
 * The texts are the locale dictionary of `lang` (or the page's language), with `locales` merged
 * over it; English is shown until the dictionary has loaded. A key without text shows the key.
 *
 * @fires {CustomEvent<ZitadelSignoutDetail>} zitadel-signout - The visitor signed out, or the account was deleted; carries the display and identifier.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
export abstract class ZitadelMyBase extends ZitadelSurface {
  /**
   * BCP 47 language tag (for example `"de"` or `"en-US"`) the texts and the dates are shown in. It
   * falls back to `navigator.language`, then to `document.documentElement.lang`.
   */
  @property({ type: String }) override accessor lang = "";

  /**
   * Custom locale dictionaries keyed by language code. Each entry is merged over the built-in
   * dictionary of its language, and the `en` entries fill the gaps of any other language. The
   * same precedence applies as on `<zitadel-login>`.
   */
  @property({ attribute: false }) accessor locales:
    | Readonly<Record<string, Partial<Locale>>>
    | undefined;

  /**
   * The sign-in page the "Sign in again" link goes to when a change needs a recent sign-in, such as
   * adding or removing a passkey. The link carries the page the visitor is on in its `next`
   * parameter, so the sign-in brings them back, and keeps the parameters the page already has.
   *
   * Leave it empty to show only the message. Only an `http:` or `https:` address is used: a
   * `javascript:` or other value shows the message without a link.
   */
  @property({ attribute: "sign-in-url" }) accessor signInUrl = "";

  @state() protected accessor identitySettled = false;

  protected readonly session = new SessionController(
    this,
    () => this.resolve(),
    (key) => this.text(key),
    () => {
      this.identitySettled = true;
    },
  );

  private readonly dictionary = new Task(this, {
    args: () => [this.resolveLanguage(), this.locales] as const,
    task: ([language, locales]) => Translations.load(language, locales),
  });

  /**
   * The project and API client of this element.
   *
   * @returns What `resolveApi` finds.
   * @throws Error while no project is configured.
   */
  protected resolve(): ReturnType<typeof resolveApi> {
    return resolveApi(this.project, this.projectAttrs, `<${this.localName}>`);
  }

  /**
   * The text of a locale key in the language of the element.
   *
   * @param key - The key, such as `account.title`.
   * @param values - The values of the `{name}` placeholders of the text.
   * @returns The text, or the key itself when no dictionary has it.
   */
  protected text(key: string, values?: Readonly<Record<string, string>>): string {
    const texts =
      this.dictionary.value?.texts ??
      Translations.english(this.resolveLanguage(), this.locales).texts;
    const template = texts[key] ?? key;
    if (values === undefined) {
      return template;
    }
    return template.replace(/\{(\w+)\}/g, (placeholder, name: string) => {
      return values[name] ?? placeholder;
    });
  }

  /**
   * Commits the theme of the element. Account elements have no tenant branding payload, so the
   * theme resolves from the element preference and the variant fallback.
   */
  override willUpdate(): void {
    this.applySurfaceTheme(undefined);
  }

  /**
   * Forgets the identity, after a read found that nobody is signed in any more. It tells the page
   * with a `zl-session-ended` event that stays inside the widget's shadow tree, so the page can
   * switch to its own signed-out state.
   */
  protected sessionEnded(): void {
    this.session.clearIdentity();
    void emit(this, "zl-session-ended", undefined, { composed: false });
  }

  /**
   * Switches to the signed-out state and tells the app, after the server ended the session.
   *
   * @returns Once every `waitUntil` of a `zitadel-signout` listener settled.
   */
  protected async signedOut(): Promise<void> {
    const detail = { display: this.session.display, identifier: this.session.identifier };
    this.sessionEnded();
    await emit(this, "zitadel-signout", detail, { waitForListeners: true });
  }

  /**
   * The language tag the element renders in: `lang`, else the browser's language, else the page's.
   *
   * @returns The BCP 47 tag, or an empty string when none is known.
   */
  protected resolveLanguage(): string {
    return (
      this.lang ||
      (typeof navigator !== "undefined" ? navigator.language : "") ||
      (typeof document !== "undefined" ? document.documentElement.lang : "")
    );
  }
}
