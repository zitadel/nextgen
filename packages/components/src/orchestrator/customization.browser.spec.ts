import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import type { ZitadelProject } from "@zitadel/api/config";
import { applyBranding, type MockBranding } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, vi } from "vitest";

import "./zitadel-login.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * The embedding developer's contract, exercised the way they would use it:
 * drop `<zitadel-login>` into an existing app and drive its look and
 * behaviour from the host page.
 *
 * The load-bearing claim is Tier 1 of the override ladder — a plain
 * `zitadel-login { --zl-*: … }` rule in the app's own stylesheet. It has to
 * survive two shadow boundaries (orchestrator → atom) and outrank the token
 * sheets the orchestrator adopts internally, including the tenant branding
 * layer. Per the CSS cascade's encapsulation-context step, normal
 * declarations from the outer tree beat `:host` rules in an inner tree; this
 * pins that we actually depend on that and never regress it by reaching for
 * `!important` or inline styles on the host element.
 *
 * Sizing/theme/parts are covered by `embedding`, `theme`, and `exportparts`
 * specs respectively; this file covers styling authority, placement, and the
 * experience knobs a host app drives.
 */

const brandedBranding: MockBranding = {
  theme: { mode: "dark", dark: { palette: { primary: "#00ff00" } } },
};

/** A tenant that publishes a font stylesheet alongside the family it loads. */
const TENANT_FONT_HREF = "https://fonts.example.com/css2?family=Inter";
const fontBranding: MockBranding = {
  typography: { font_family: "Inter, sans-serif", font_url: TENANT_FONT_HREF },
};

/**
 * The same lockup in each ink, served from the test origin so the browser
 * never requests a host the mock does not answer.
 */
const ON_LIGHT_LOGO = `${location.origin}/src/orchestrator/__fixtures__/on-light.svg`;
const ON_DARK_LOGO = `${location.origin}/src/orchestrator/__fixtures__/on-dark.svg`;

const HOST_RED = "rgb(255, 0, 0)";

describe("<zitadel-login> host-app customisation (chromium)", () => {
  let host: HTMLDivElement;
  let appStyle: HTMLStyleElement | undefined;
  let project: ZitadelProject;

  beforeEach(() => {
    _resetConfigForTesting();
    project = configureZitadel({
      proxyPath: "/__nextgen",
      projectId: "custom-test",
      url: "http://localhost:4000",
    });
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.remove();
    appStyle?.remove();
    appStyle = undefined;
    document.getElementById("zl-font-link")?.remove();
  });

  /** Stand in for the embedding app's own stylesheet. */
  function appStylesheet(css: string): void {
    appStyle = document.createElement("style");
    appStyle.textContent = css;
    document.head.appendChild(appStyle);
  }

  async function mount(
    branding?: MockBranding,
    configure?: (el: ZitadelLogin) => void,
  ): Promise<ZitadelLogin> {
    applyBranding(branding);
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = project;
    configure?.(element);
    host.appendChild(element);
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.querySelector("zl-field")).toBeTruthy();
      },
      { timeout: 5000 },
    );
    await vi.waitFor(
      () => {
        expect(element.getAttribute("aria-busy")).toBe("false");
      },
      { timeout: 5000 },
    );
    await new Promise((resolve) => setTimeout(resolve, 150));
    return element;
  }

  it("host-page --zl-* tokens repaint through both shadow boundaries", async () => {
    // Both roles, because the two boundaries read different ones: card chrome
    // takes `card-foreground`, a control on that card takes `foreground`.
    appStylesheet(
      `zitadel-login { --zl-foreground: ${HOST_RED}; --zl-card-foreground: ${HOST_RED}; }`,
    );
    const element = await mount();

    // On the host element itself.
    expect(getComputedStyle(element).getPropertyValue("--zl-foreground")).toBe(HOST_RED);
    // Boundary 1: chrome the orchestrator renders in its own shadow root.
    const title = element.shadowRoot?.querySelector(".zl-card-title") as HTMLElement;
    expect(title).toBeTruthy();
    expect(getComputedStyle(title).color).toBe(HOST_RED);
    // Boundary 2: inside the atom's shadow root, where the token is consumed
    // by a stylesheet the host page cannot see or address.
    const field = element.shadowRoot?.querySelector("zl-field") as HTMLElement;
    const input = field.shadowRoot?.querySelector("input") as HTMLElement;
    expect(input).toBeTruthy();
    expect(getComputedStyle(input).color).toBe(HOST_RED);
  });

  it("the embedding app's CSS outranks the tenant's server-side branding", async () => {
    // The app owns its page: a first-party embed must be able to match its
    // own design system even when the tenant has brand colours configured.
    appStylesheet(`zitadel-login { --zl-card-foreground: ${HOST_RED}; }`);
    const element = await mount(brandedBranding);
    const title = element.shadowRoot?.querySelector(".zl-card-title") as HTMLElement;
    expect(getComputedStyle(title).color).toBe(HOST_RED);
  });

  it("the primary button consumes the --zl-primary pair from the host", async () => {
    // The semantic brand knob: setting the `primary` pair on the host
    // element restyles the primary CTA through both shadow boundaries.
    const HOST_BLUE = "rgb(0, 0, 255)";
    appStylesheet(
      `zitadel-login { --zl-primary: ${HOST_RED}; --zl-primary-foreground: ${HOST_BLUE}; }`,
    );
    const element = await mount();
    const atom = element.shadowRoot?.querySelector("zl-button") as HTMLElement;
    expect(atom).toBeTruthy();
    const button = atom.shadowRoot?.querySelector(".zr-btn--primary") as HTMLElement;
    expect(button).toBeTruthy();
    expect(getComputedStyle(button).backgroundColor).toBe(HOST_RED);
    expect(getComputedStyle(button).color).toBe(HOST_BLUE);
  });

  it("suppress-header collapses the card's header region, not just the text", async () => {
    // The headings going sr-only is not enough: the card's flex layout kept
    // a blank 32px header band while the header slot stayed assigned. The
    // stamped attribute pulls the header region out of the flow.
    const plain = await mount();
    const plainCard = plain.shadowRoot?.querySelector("zl-card") as HTMLElement;
    const plainHeight = plainCard.getBoundingClientRect().height;
    plain.remove();

    const suppressed = await mount(undefined, (el) => {
      el.suppressHeader = true;
    });
    const suppressedCard = suppressed.shadowRoot?.querySelector("zl-card") as HTMLElement;
    const suppressedHeight = suppressedCard.getBoundingClientRect().height;
    // Title (2rem line) + the 32px header/body gap must be gone — well over
    // 40px shorter, not merely equal.
    expect(suppressedHeight).toBeLessThan(plainHeight - 40);
  });

  it("tenant palette.link recolors card links and nothing else", async () => {
    // `palette.link` sets `--zl-link`; only links take it.
    const element = await mount({ theme: { dark: { palette: { link: "#ff0000" } } } });
    const link = element.shadowRoot?.querySelector(".zl-card-nav__link") as HTMLElement;
    expect(link).toBeTruthy();
    expect(getComputedStyle(link).color).toBe(HOST_RED);
  });

  it("takes the mark from the side the widget resolved", async () => {
    // The two files are the same lockup in different ink. Painting the light
    // one on a dark card is invisible, so the side owns its own mark.
    const element = await mount({
      theme: {
        mode: "dark",
        light: { logo_url: ON_LIGHT_LOGO },
        dark: { logo_url: ON_DARK_LOGO },
      },
    });
    const logo = element.shadowRoot?.querySelector(".zl-card-logo") as HTMLImageElement;
    expect(logo?.getAttribute("src")).toBe(ON_DARK_LOGO);
  });

  it("keeps what was typed when the theme flips mid-step", async () => {
    // The rendered string carries the resolved side's mark, so a flip rebuilds
    // the form. Whatever the visitor had typed has to survive that.
    const element = await mount({
      theme: {
        mode: "dark",
        light: { logo_url: ON_LIGHT_LOGO },
        dark: { logo_url: ON_DARK_LOGO },
      },
    });
    const field = element.shadowRoot?.querySelector("zl-field") as HTMLElement & {
      formValue: string;
    };
    const input = field.shadowRoot?.querySelector("input") as HTMLInputElement;
    input.value = "someone@example.com";
    input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
    await new Promise((resolve) => setTimeout(resolve, 50));

    element.theme = "light";
    await element.updateComplete;
    await new Promise((resolve) => setTimeout(resolve, 100));

    const after = element.shadowRoot?.querySelector("zl-field") as HTMLElement & {
      formValue: string;
    };
    expect(element.dataset.theme).toBe("light");
    expect(after.formValue).toBe("someone@example.com");
  });

  it("does not carry a key from the unresolved side across a theme flip", async () => {
    // `link` is set on dark only. After flipping to light it must fall back to
    // the maintained default rather than keeping the dark brand colour.
    const element = await mount({
      theme: {
        mode: "dark",
        light: { palette: { background: "#FFFFFF" } },
        dark: { palette: { background: "#0A0A0A", link: "#00ff00" } },
      },
    });
    const linkColor = (): string => {
      const link = element.shadowRoot?.querySelector(".zl-card-nav__link") as HTMLElement;
      return getComputedStyle(link).color;
    };
    expect(linkColor()).toBe("rgb(0, 255, 0)");

    element.theme = "light";
    await element.updateComplete;
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(linkColor()).not.toBe("rgb(0, 255, 0)");
  });

  it("does not paint a light key onto the dark surface", async () => {
    const element = await mount({
      theme: {
        mode: "dark",
        light: { palette: { primary: HOST_RED } },
        dark: { palette: { link: "#00ff00" } },
      },
    });
    const atom = element.shadowRoot?.querySelector("zl-button") as HTMLElement;
    const button = atom.shadowRoot?.querySelector(".zr-btn--primary") as HTMLElement;
    expect(getComputedStyle(button).backgroundColor).not.toBe(HOST_RED);
  });

  it("suppress-header hides the card heading visually but keeps it accessible", async () => {
    const element = await mount(undefined, (el) => {
      el.suppressHeader = true;
    });
    // Reflected on the host and stamped onto the template shell, so the
    // CSS covers user-ejected templates too.
    expect(element.hasAttribute("suppress-header")).toBe(true);
    const shell = element.shadowRoot?.querySelector("zl-page-shell") as HTMLElement;
    expect(shell.hasAttribute("data-suppress-header")).toBe(true);
    const title = element.shadowRoot?.querySelector(".zl-card-title") as HTMLElement;
    expect(title).toBeTruthy();
    expect(title.textContent?.trim()).not.toBe("");
    // Screen-reader-only, not display:none.
    const style = getComputedStyle(title);
    expect(style.position).toBe("absolute");
    expect(style.width).toBe("1px");
    expect(style.display).not.toBe("none");
  });

  it("the host page owns placement, width, and flow position", async () => {
    // A widget must lay out as a normal block in its parent — no viewport
    // claim, no breaking out of the container, no forced width.
    host.style.cssText = "display: flex; justify-content: flex-end; width: 900px;";
    appStylesheet(`zitadel-login { width: 380px; margin-top: 24px; }`);
    const element = await mount();

    const rect = element.getBoundingClientRect();
    const hostRect = host.getBoundingClientRect();
    expect(rect.width).toBe(380);
    // Right-aligned by the host's flexbox, not stretched across it.
    expect(Math.round(rect.right)).toBe(Math.round(hostRect.right));
    expect(rect.height).toBeLessThan(window.innerHeight);
  });

  it("locales override copy without forking the template", async () => {
    const element = await mount(undefined, (el) => {
      el.lang = "en";
      el.locales = { en: { "identifier.title": "Welcome back to Acme" } };
    });
    const title = element.shadowRoot?.querySelector(".zl-card-title") as HTMLElement;
    expect(title.textContent?.trim()).toBe("Welcome back to Acme");
  });

  // A font stylesheet has to be linked at document level — `@font-face` inside
  // a shadow tree never registers — so injecting one is a page-wide grant over
  // a document we do not own. `branding.write` must not carry that into an
  // embedding app, which is why the widget applies the family and leaves the
  // loading to the page around it.
  it("widget mode does not inject the tenant font into the embedding document", async () => {
    const element = await mount(fontBranding);
    expect(element.variant).not.toBe("page");
    expect(document.getElementById("zl-font-link")).toBeNull();
  });

  it("page mode does inject it, because the document is ours", async () => {
    await mount(fontBranding, (el) => {
      el.variant = "page";
    });
    const link = document.getElementById("zl-font-link") as HTMLLinkElement | null;
    expect(link?.href).toBe(TENANT_FONT_HREF);
  });

  it("emits step events the host app can drive its own UI from", async () => {
    const steps: string[] = [];
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.addEventListener("zitadel-login-step", (event) => {
      steps.push((event as CustomEvent<{ step: { name: string } }>).detail.step.name);
    });
    element.purpose = "login";
    element.project = project;
    host.appendChild(element);
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.querySelector("zl-field")).toBeTruthy();
      },
      { timeout: 5000 },
    );
    expect(steps).toContain("identifier");
  });
});
