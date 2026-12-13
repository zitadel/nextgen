import { css, html, nothing } from "lit";
import { customElement, state } from "lit/decorators.js";

import { t } from "../styles/index.js";

import { accountBaseStyles, ZitadelMyBase } from "./account/base.js";
import { MY_TABS, type MyTab, type MyTabProps } from "./account/registry.js";

import "../atoms/index.js";

/**
 * The DOM id of a tab's button, which its panel names as its label.
 *
 * @param tab - The tab.
 * @returns The id, unique within the page's shadow root.
 */
function tabId(tab: MyTab): string {
  return `tab-${tab.id}`;
}

/**
 * The DOM id of a tab's panel, which its button controls.
 *
 * @param tab - The tab.
 * @returns The id, unique within the page's shadow root.
 */
function panelId(tab: MyTab): string {
  return `panel-${tab.id}`;
}

/**
 * `<zitadel-my-profile>`: the signed-in user's account page.
 *
 * It shows who is signed in, a navigation over the account tabs, and the element of the selected
 * tab, drawn embedded. With no tab it shows the identity alone; with nobody signed in it says so.
 * The tabs are the entries of `MY_TABS` (`account/registry.ts`). Each tab draws a
 * `<zitadel-my-*>` element, which reads its own data and sends its own writes.
 *
 * The page does not re-dispatch what its elements fire: `zitadel-signout`, `zitadel-profile-update`
 * and `zitadel-session-error` already bubble out of the page. It listens for a signed-out event
 * from its elements, to switch its own identity to the signed-out state.
 *
 * `lang`, `locales`, `variant`, `theme`, `suppress-header` and the project attributes behave as on
 * the other orchestrator elements.
 *
 * @csspart heading - The "Account" heading.
 * @csspart identity - The block naming the signed-in user.
 * @csspart identity-name - The user's name, else identifier, else id.
 * @csspart identity-identifier - The identifier, shown under a name.
 * @csspart nav - The tab navigation.
 * @csspart nav-item - A tab of the navigation.
 * @csspart panel - The panel of the selected tab.
 * @csspart state - A loading, signed-out or error message.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-my-profile")
export class ZitadelMyProfile extends ZitadelMyBase {
  static override styles = [
    accountBaseStyles,
    css`
      .nav {
        border-bottom: 1px solid ${t.theme.border};
        padding-bottom: ${t.spacing["2"]};
      }
      /* One row that scrolls sideways: a wrapped tab bar leaves uneven rows on a phone. */
      .tabs {
        position: relative;
        display: flex;
        flex-wrap: nowrap;
        gap: ${t.spacing["1"]};
        overflow-x: auto;
        overscroll-behavior-x: contain;
        scroll-snap-type: x proximity;
        scrollbar-width: none;
      }
      .tabs::-webkit-scrollbar {
        display: none;
      }
      /* A fade on the right edge of a strip that has tabs out of view. The mask reads alpha only. */
      .tabs[data-overflow] {
        mask-image: linear-gradient(to right, currentColor calc(100% - 2.5rem), transparent);
      }
      .nav-item {
        all: unset;
        box-sizing: border-box;
        cursor: pointer;
        flex: 0 0 auto;
        display: inline-flex;
        align-items: center;
        min-height: 2.75rem;
        padding: 0 ${t.spacing["3"]};
        border-radius: ${t.radius.md};
        font-family: ${t.font.family.sans};
        font-size: ${t.text.sm.size};
        font-weight: ${t.font.weight.medium};
        line-height: 1;
        white-space: nowrap;
        scroll-snap-align: start;
        color: ${t.theme.mutedForeground};
      }
      .nav-item[aria-current="true"] {
        --tint: ${t.theme.foreground};
        background: color-mix(in srgb, var(--tint) 10%, transparent);
        color: ${t.theme.foreground};
      }
      /* The foreground colour, not the ring role: the ring is too faint on the light card to read. */
      .nav-item:focus-visible {
        outline: ${t.focus.width} solid ${t.theme.foreground};
        --focus-inset: ${t.focus.width};
        outline-offset: calc(-1 * var(--focus-inset));
      }
      .panel {
        display: flex;
        flex-direction: column;
        gap: ${t.spacing["4"]};
      }
      .identity {
        display: flex;
        flex-direction: column;
        gap: ${t.spacing["0-5"]};
        overflow-wrap: anywhere;
        text-align: left;
      }
    `,
  ];

  @state() private accessor selected = "";

  /**
   * Follows the URL hash when it changes, so a link to a tab, or a back or forward step, selects it.
   */
  private readonly onHashChange = (): void => {
    this.selectFromHash();
  };

  /**
   * The tabs this page offers. Overridden only by a subclass, which is how the page's own tests
   * give it tabs.
   *
   * @returns The registry, in navigation order.
   */
  protected get tabs(): readonly MyTab[] {
    return MY_TABS;
  }

  override connectedCallback(): void {
    super.connectedCallback();
    if (typeof window !== "undefined") {
      this.selectFromHash();
      window.addEventListener("hashchange", this.onHashChange);
    }
  }

  override disconnectedCallback(): void {
    super.disconnectedCallback();
    if (typeof window !== "undefined") {
      window.removeEventListener("hashchange", this.onHashChange);
    }
  }

  override updated(): void {
    this.revealSelectedTab();
  }

  override render() {
    return html`
      <zl-page-shell ?data-widget=${this.variant !== "page"}>
        <zl-card ?data-suppress-header=${this.suppressHeader}>
          <h1 slot="header" part="heading" class="title ${this.suppressHeader ? "sr-only" : ""}">
            ${this.text("account.title")}
          </h1>
          ${this.renderBody()}
        </zl-card>
      </zl-page-shell>
    `;
  }

  private renderBody() {
    if (!this.session.userId) {
      if (!this.identitySettled) {
        return html`<p part="state" class="state" role="status">
          ${this.text("account.identity.loading")}
        </p>`;
      }
      if (this.session.errorMessage) {
        return html`<p part="state" class="state" role="alert">
          ${this.text("account.session.error")}
        </p>`;
      }
      return html`<p part="state" class="state" role="status">
        ${this.text("account.signed_out")}
      </p>`;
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
      ${this.renderNavigation()} ${this.renderPanel()}
    `;
  }

  private renderNavigation() {
    const tabs = this.tabs;
    if (tabs.length < 2) {
      return nothing;
    }
    const current = this.currentTab;
    return html`
      <nav part="nav" class="nav" aria-label=${this.text("account.nav.label")}>
        <div class="tabs" role="tablist" @keydown=${this.onTabKeydown}>
          ${tabs.map((tab) => {
            const isCurrent = tab === current;
            return html`
              <button
                type="button"
                role="tab"
                id=${tabId(tab)}
                aria-controls=${panelId(tab)}
                aria-selected=${isCurrent ? "true" : "false"}
                aria-current=${isCurrent ? "true" : "false"}
                tabindex=${isCurrent ? "0" : "-1"}
                part="nav-item"
                class="nav-item"
                data-tab=${tab.id}
                @click=${() => {
                  this.selectTab(tab);
                }}
              >
                ${this.text(tab.titleKey)}
              </button>
            `;
          })}
        </div>
      </nav>
    `;
  }

  private renderPanel() {
    const current = this.currentTab;
    if (!current) {
      return nothing;
    }
    const props = this.tabProps();
    const labelled = this.tabs.length >= 2;
    return html`
      <div
        part="panel"
        class="panel"
        id=${labelled ? panelId(current) : nothing}
        role=${labelled ? "tabpanel" : nothing}
        aria-labelledby=${labelled ? tabId(current) : nothing}
        @zitadel-signout=${() => this.sessionEnded()}
        @zl-session-ended=${() => this.sessionEnded()}
      >
        ${current.render(props)}
      </div>
    `;
  }

  /**
   * The configuration the page hands the element of its active tab.
   *
   * @returns The project, the connection and the presentation of the page.
   */
  private tabProps(): MyTabProps {
    return {
      project: this.project,
      projectId: this.projectId,
      proxyPath: this.proxyPath,
      url: this.url,
      publishableKey: this.publishableKey,
      theme: this.theme,
      lang: this.lang,
      locales: this.locales,
    };
  }

  /**
   * The tab on screen: the one picked in the navigation, else the first.
   *
   * @returns The tab, or `undefined` when the page has none.
   */
  private get currentTab(): MyTab | undefined {
    const tabs = this.tabs;
    return tabs.find((candidate) => candidate.id === this.selected) ?? tabs[0];
  }

  /**
   * Moves the selection with the arrow, Home and End keys, as a WAI-ARIA tab list does, and moves
   * the focus with it.
   *
   * @param event - The key press on a tab.
   */
  private readonly onTabKeydown = (event: KeyboardEvent): void => {
    const tabs = this.tabs;
    const current = this.currentTab;
    const index = current ? tabs.indexOf(current) : -1;
    const last = tabs.length - 1;
    const next: Record<string, number> = {
      ArrowRight: index >= last ? 0 : index + 1,
      ArrowLeft: index <= 0 ? last : index - 1,
      Home: 0,
      End: last,
    };
    const target = next[event.key];
    if (target === undefined) {
      return;
    }
    event.preventDefault();
    const tab = tabs[target];
    if (!tab) {
      return;
    }
    this.selectTab(tab);
    void this.updateComplete.then(() => {
      this.renderRoot.querySelector<HTMLElement>(`#${tabId(tab)}`)?.focus();
    });
  };

  /**
   * Selects the tab that the URL hash names. A hash that names no tab is left alone, since the
   * host page may use the hash for its own purposes.
   */
  private selectFromHash(): void {
    if (typeof window === "undefined") {
      return;
    }
    const id = window.location.hash.slice(1);
    const tab = this.tabs.find((candidate) => candidate.id === id);
    if (tab) {
      this.selected = tab.id;
    }
  }

  /**
   * Selects a tab the user picked and writes its id into the URL hash, so a reload or a link opens
   * it. The entry is replaced rather than pushed, so the back button does not step through tabs.
   *
   * @param tab - The tab the user picked.
   */
  private selectTab(tab: MyTab): void {
    this.selected = tab.id;
    if (typeof window !== "undefined") {
      window.history.replaceState(window.history.state, "", `#${tab.id}`);
    }
  }

  /**
   * Keeps the selected tab inside the horizontal strip, so a tab cut off at the edge comes into
   * view, and marks the strip when tabs lie out of view.
   */
  private revealSelectedTab(): void {
    const tab = this.renderRoot.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]');
    const strip = tab?.parentElement;
    if (!tab || !strip) {
      return;
    }
    strip.toggleAttribute("data-overflow", strip.scrollWidth > strip.clientWidth + 1);
    const left = tab.offsetLeft;
    const right = left + tab.offsetWidth;
    if (left < strip.scrollLeft) {
      strip.scrollLeft = left;
    } else if (right > strip.scrollLeft + strip.clientWidth) {
      strip.scrollLeft = right - strip.clientWidth;
    }
  }
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-my-profile": ZitadelMyProfile;
  }
}
