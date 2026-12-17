import { Task } from "@lit/task";
import { css, html, nothing } from "lit";
import { customElement, state } from "lit/decorators.js";

import { syncStates } from "../internal/states.js";
import { t } from "../styles/index.js";

import { accountBaseStyles, ZitadelMyBase } from "./account/base.js";
import { ZitadelMyElement, type ZitadelSectionBusyDetail } from "./account/element.js";
import { MY_TABS, type MyTab, type MyTabProps } from "./account/registry.js";
import { apiRequestInit, readMyPasswordState } from "./api-client.js";
import { stampExportparts } from "./exportparts.js";
import { signInAgainHref } from "./return-path.js";

import "../atoms/index.js";

const SECTION_BUSY = "account-section-busy";

/**
 * Whether a section's own project setting is unset, so the page may hand it its own. A value the
 * page handed over earlier counts as unset too, so a change of the page's value reaches the section.
 *
 * @param value - The section's current value of the setting.
 * @param passed - The value the page handed over last time, `undefined` when none.
 * @returns `true` when the page may hand over its value.
 */
function unset<Value>(value: Value, passed: Value | undefined): boolean {
  return value === undefined || value === "" || value === passed;
}

/**
 * The project settings the page handed a nested section.
 */
type HandedSettings = Partial<MyTabProps>;

/**
 * The section a child of the page stands for: the child itself, or the one section a wrapper holds.
 * A framework wrapper, such as an Angular host element, sits between the page and its section.
 *
 * @param child - A child of the page.
 * @returns The section, or `undefined` when the child holds none, or more than one.
 */
function sectionOf(child: Element): ZitadelMyElement | undefined {
  if (child instanceof ZitadelMyElement) {
    return child;
  }
  const inner = Array.from(child.children).filter((grandchild): grandchild is ZitadelMyElement => {
    return grandchild instanceof ZitadelMyElement;
  });
  return inner.length === 1 ? inner[0] : undefined;
}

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
 * The tabs are the `<zitadel-my-*>` sections nested inside the page, in written order, each titled
 * with its own section title. With none nested they are the entries of `MY_TABS`
 * (`account/registry.ts`). Each tab draws a `<zitadel-my-*>` element, which reads its own data and
 * sends its own writes. A nested section that sets no project settings of its own takes the page's
 * project, locales, language and theme, and is embedded. Other children are ignored, unless they
 * name one of the page's slots.
 *
 * The page does not re-dispatch what its elements fire: `zitadel-signout`, `zitadel-profile-update`
 * and `zitadel-session-error` already bubble out of the page. It listens for a signed-out event
 * from its elements, to switch its own identity to the signed-out state. While a section writes,
 * the other tabs are disabled. A change of tab or a Back step during a write is not handled: the
 * write runs to its end on its own, and the page does not wait for it.
 *
 * `lang`, `locales`, `variant`, `theme`, `suppress-header`, `sign-in-url` and the project attributes
 * behave as on the other orchestrator elements.
 *
 * @csspart heading - The "Account" heading.
 * @csspart identity - The block naming the signed-in user.
 * @csspart identity-name - The user's name, else identifier, else id.
 * @csspart identity-identifier - The identifier, shown under a name.
 * @csspart nav - The tab navigation.
 * @csspart nav-item - A tab of the navigation.
 * @csspart panel - The panel of the selected tab.
 * @csspart state - A loading, signed-out or error message.
 * @csspart nav-list - The row of tabs inside the navigation.
 * @csspart nav-item-current - The tab of the selected section, also a `nav-item`.
 * @csspart tab-content - The `<zitadel-my-*>` element of a registry tab. The parts of the sections
 *   are re-exported under their own names, such as `zitadel-my-profile::part(item)`.
 * @slot heading - Replaces the text of the "Account" heading.
 * @slot signed-out - Replaces the message shown when nobody is signed in.
 * @slot actions - Extra controls after the selected tab.
 * @cssstate loading - The identity is being read.
 * @cssstate error - Loading the session failed.
 * @cssstate signed-out - Nobody is signed in.
 * @slot - The `<zitadel-my-*>` sections, each a tab of the page. Other children are not
 *   shown, unless they name one of the slots below.
 * @fires {CustomEvent<ZitadelSessionErrorDetail>} zitadel-session-error - Loading the session or signing out failed with something other than the backend's no-session answer.
 */
@customElement("zitadel-my-profile")
export class ZitadelMyProfile extends ZitadelMyBase {
  static override styles = [
    accountBaseStyles,
    css`
      /* Anchored at the top, so the navigation does not move when a tab changes the height. */
      :host([variant="page"]) zl-page-shell::part(shell) {
        justify-content: flex-start;
      }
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
      /* A wide screen shows every tab, so none is hidden behind the scroll. */
      @media (min-width: 40rem) {
        .tabs {
          flex-wrap: wrap;
        }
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

  private readonly internals = this.attachInternals();

  @state() private accessor selected = "";

  @state() private accessor nested: readonly ZitadelMyElement[] = [];
  /** The section whose write or sign-out is running, or empty. Its tab stays open; the others wait. */
  @state() protected accessor busySection = "";

  private readonly passedSettings = new WeakMap<ZitadelMyElement, HandedSettings>();

  /**
   * Whether password sign-in is on for the signed-in user, read once they are known. It stays
   * `undefined` while it is read, and when the read fails, which keeps the password tab.
   */
  private readonly passwordEnabled = new Task(this, {
    args: () => {
      return [this.session.userId] as const;
    },
    task: async ([userId]) => {
      if (!userId) {
        return undefined;
      }
      try {
        const { project, client } = this.resolve();
        const passwordState = await readMyPasswordState(client, project.projectId, apiRequestInit);
        return passwordState.enabled;
      } catch {
        return undefined;
      }
    },
  });

  /**
   * Follows the URL hash when it changes, so a link to a tab, or a back or forward step, selects it.
   */
  private readonly onHashChange = (): void => {
    this.selectFromHash();
  };

  /**
   * The tabs this page offers: the nested sections in written order, else the registry. The
   * password tab is left out while password sign-in is off for the user. Overridden only by a
   * subclass, which is how the page's own tests give it tabs.
   *
   * @returns The nested sections as tabs, or the registry, in navigation order.
   */
  protected get tabs(): readonly MyTab[] {
    const tabs =
      this.nested.length === 0 ? MY_TABS : this.nested.map((child) => this.nestedTab(child));
    return tabs.filter((tab) => {
      return tab.id !== "password" || this.passwordEnabled.value !== false;
    });
  }

  override connectedCallback(): void {
    super.connectedCallback();
    if (typeof window !== "undefined") {
      this.selectFromHash();
      window.addEventListener("hashchange", this.onHashChange);
    }
    this.addEventListener(SECTION_BUSY, this.onSectionBusy, { capture: true });
    this.renderRoot.addEventListener(SECTION_BUSY, this.onSectionBusy, { capture: true });
  }

  override disconnectedCallback(): void {
    super.disconnectedCallback();
    if (typeof window !== "undefined") {
      window.removeEventListener("hashchange", this.onHashChange);
    }
    this.removeEventListener(SECTION_BUSY, this.onSectionBusy, { capture: true });
    this.renderRoot.removeEventListener(SECTION_BUSY, this.onSectionBusy, { capture: true });
  }

  /**
   * Whether a tab is disabled: while a section writes, every tab but its own.
   *
   * @param tab - The tab.
   * @returns Whether the tab cannot be picked.
   */
  private isTabDisabled(tab: MyTab): boolean {
    return this.busySection !== "" && this.busySection !== tab.id;
  }

  /**
   * Follows the busy state of the sections, so the tabs of the others are disabled while one writes.
   *
   * @param event - The `account-section-busy` event of a section.
   */
  private readonly onSectionBusy = (event: Event): void => {
    const detail = (event as CustomEvent<ZitadelSectionBusyDetail>).detail;
    if (detail.busy) {
      this.busySection = detail.section;
    } else if (this.busySection === detail.section) {
      this.busySection = "";
    }
  };

  /**
   * Frees the other tabs once the busy section cannot end its write on this page: nobody is signed
   * in, or the section's tab is no longer offered. Its `account-section-busy` event will not come.
   */
  override willUpdate(): void {
    super.willUpdate();
    const gone = !this.tabs.some((tab) => tab.id === this.busySection);
    if (this.busySection !== "" && (!this.session.userId || gone)) {
      this.busySection = "";
    }
  }

  override updated(): void {
    this.revealSelectedTab();
    for (const child of this.nested) {
      this.passSettings(child);
    }
    stampExportparts(this.renderRoot);
    const signedOut = !this.session.userId;
    syncStates(this.internals.states, {
      loading: signedOut && !this.identitySettled,
      error: signedOut && this.session.errorMessage !== "",
      "signed-out": signedOut && this.identitySettled && this.session.errorMessage === "",
    });
  }

  override render() {
    return html`
      <zl-page-shell
        ?data-widget=${this.variant !== "page"}
      >
        ${this.renderSlots()}
        <zl-card ?data-suppress-header=${this.suppressHeader}>
          <h1 slot="header" part="heading" class="title ${this.suppressHeader ? "sr-only" : ""}">
            <slot name="heading">${this.text("account.title")}</slot>
          </h1>
          ${this.renderBody()}
        </zl-card>
      </zl-page-shell>
    `;
  }

  /**
   * The slots that take the children. The unnamed slot takes every child until the page names
   * the nested sections, so a change to the children fires `slotchange`. Each nested section not
   * on screen keeps its named slot in a hidden container, so its removal fires `slotchange` too.
   * The section on screen has its slot in the panel, which its tab draws.
   *
   * @returns The hidden container of the slots.
   */
  private renderSlots() {
    const shown = this.session.userId ? this.currentTab?.id : undefined;
    const hidden = this.nested.filter((child) => child.section.id !== shown);
    return html`<div hidden>
      <slot @slotchange=${this.onSlotChange}></slot>
      ${hidden.map(
        (child) => html`<slot name=${child.section.id} @slotchange=${this.onSlotChange}></slot>`,
      )}
    </div>`;
  }

  /**
   * The tab a nested section takes: its own section id, its own title, and a slot that shows the
   * section in the panel when the tab is selected.
   *
   * @param child - The nested section.
   * @returns The tab.
   */
  private nestedTab(child: ZitadelMyElement): MyTab {
    const { id, title } = child.section;
    return {
      id,
      titleKey: title,
      render: () => html`<slot name=${id} @slotchange=${this.onSlotChange}></slot>`,
    };
  }

  /**
   * Reads the nested sections from the children, in written order, and names each one's slot after
   * its id, so the section takes its tab's slot. Children that are not sections are left alone, and
   * a second section with an id already taken is not shown.
   */
  private readonly onSlotChange = (): void => {
    const seen = new Set<string>();
    const nested: ZitadelMyElement[] = [];
    for (const child of Array.from(this.children)) {
      const section = sectionOf(child);
      if (!section) {
        continue;
      }
      const { id } = section.section;
      if (seen.has(id)) {
        continue;
      }
      seen.add(id);
      nested.push(section);
      if (child.getAttribute("slot") !== id) {
        child.setAttribute("slot", id);
      }
    }
    if (
      nested.length !== this.nested.length ||
      nested.some((child, index) => child !== this.nested[index])
    ) {
      this.nested = nested;
    }
    this.selectFromHash();
  };

  /**
   * Embeds a nested section and hands it the page's project settings, for each one the section
   * does not set itself. A value the page handed over earlier is replaced when the page's value
   * changes, so a section keeps following the page.
   *
   * @param child - The nested section.
   */
  private passSettings(child: ZitadelMyElement): void {
    const passed = this.passedSettings.get(child) ?? {};
    const patch = Object.fromEntries(
      Object.entries(this.tabProps()).filter(([name]) => {
        const key = name as keyof MyTabProps;
        return unset(child[key], passed[key]);
      }),
    ) as HandedSettings;
    this.passedSettings.set(child, { ...passed, ...patch });
    Object.assign(child, { ...patch, embedded: true });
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
        signedOut
          ? nothing
          : html`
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
      <slot name="actions"></slot>
    `
      }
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
        <div part="nav-list" class="tabs" role="tablist" @keydown=${this.onTabKeydown}>
          ${tabs.map((tab) => {
            const isCurrent = tab.id === current?.id;
            return html`
              <button
                type="button"
                role="tab"
                id=${tabId(tab)}
                aria-controls=${panelId(tab)}
                aria-selected=${isCurrent ? "true" : "false"}
                aria-current=${isCurrent ? "true" : "false"}
                tabindex=${isCurrent ? "0" : "-1"}
                ?disabled=${this.isTabDisabled(tab)}
                part=${isCurrent ? "nav-item nav-item-current" : "nav-item"}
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
        @zitadel-signout=${(event: CustomEvent<{ deleted?: boolean }>) => this.sessionEnded(event.detail.deleted)}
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
      theme: this.themeController.theme,
      lang: this.lang,
      locales: this.locales,
      signInUrl: this.signInUrl,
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
    const tabs = this.tabs.filter((tab) => {
      return !this.isTabDisabled(tab);
    });
    const current = this.currentTab;
    const index = current ? tabs.findIndex((tab) => tab.id === current.id) : -1;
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
    if (tab && !this.isTabDisabled(tab)) {
      this.selected = tab.id;
    }
  }

  /**
   * Selects a tab the user picked and writes its id into the URL hash, so a reload or a link opens
   * it. The entry is replaced rather than pushed, so the back button does not step through tabs.
   * The path and query stay as they are, and the hash is written only when it is empty or names a
   * tab, so a host page that routes on its hash, such as `#/account`, keeps its route.
   *
   * @param tab - The tab the user picked.
   */
  private selectTab(tab: MyTab): void {
    this.selected = tab.id;
    if (typeof window === "undefined") {
      return;
    }
    const url = new URL(window.location.href);
    const current = url.hash.slice(1);
    if (current !== "" && !this.tabs.some((candidate) => candidate.id === current)) {
      return;
    }
    url.hash = tab.id;
    window.history.replaceState(window.history.state, "", url);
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
