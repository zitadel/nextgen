import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { html } from "lit";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession, clearSession, setupMockHandlers } from "@zitadel/api-mock";

import type { AccountSection, AccountSectionContext } from "./account/section.js";
import { ZitadelMyElement } from "./account/element.js";
import type { MyTab } from "./account/registry.js";
import { ZitadelMyProfile } from "./zitadel-my-profile.js";

/**
 * jsdom-friendly behaviour of `<zitadel-my-profile>`: who it says is signed in, and how its tabs
 * are listed and selected. These tests give the page its own tabs through a subclass, so they never
 * depend on the registry of account sections.
 */
const API_BASE = "https://account.test.invalid";

const server = setupServer(
  http.get("*/users/me/password", () => {
    return HttpResponse.json({
      set_at: "2026-11-01T08:00:00Z",
      enabled: true,
    });
  }),
  ...setupMockHandlers().handlers,
);

let tabs: readonly MyTab[] | undefined = [];

class TestProfile extends ZitadelMyProfile {
  protected override get tabs(): readonly MyTab[] {
    return tabs ?? super.tabs;
  }

  endSession(): void {
    this.sessionEnded();
  }

  busySectionOf(): string {
    return this.busySection;
  }
}

customElements.define("test-my-profile", TestProfile);

let writerContext: AccountSectionContext | undefined;

/** A nested section that lists one item and keeps the context it was drawn with. */
function nestedSection(id: string, keep: (context: AccountSectionContext) => void): AccountSection {
  return {
    id,
    title: `Title of ${id}`,
    emptyMessage: `No ${id} yet.`,
    load: async () => ["a"],
    isEmpty: (data: readonly string[]) => data.length === 0,
    render: (_data: readonly string[], context: AccountSectionContext) => {
      keep(context);
      return html`<p data-body=${id}>Body of ${id}</p>`;
    },
  };
}

class TestWriter extends ZitadelMyElement {
  protected override get definition(): AccountSection {
    return nestedSection("writer", (context) => {
      writerContext = context;
    });
  }
}

class TestReader extends ZitadelMyElement {
  protected override get definition(): AccountSection {
    return nestedSection("reader", () => undefined);
  }
}

customElements.define("test-my-writer", TestWriter);
customElements.define("test-my-reader", TestReader);

/** A tab whose body is a paragraph naming the tab. */
function tab(id: string): MyTab {
  return {
    id,
    titleKey: `Title of ${id}`,
    render: () => html`<p data-body=${id}>Body of ${id}</p>`,
  };
}

function signIn(): void {
  applySession({
    project_id: "test",
    user_id: "user_test",
    user: {
      user_id: "user_test",
      identifier: "alice@acme.com",
      identifier_property: "email",
    },
  });
}

function text(element: Element, selector: string): string | undefined {
  return element.shadowRoot?.querySelector(selector)?.textContent?.trim();
}

describe("<zitadel-my-profile>", () => {
  let host: HTMLDivElement;

  beforeAll(() => {
    server.listen({ onUnhandledRequest: "error" });
  });

  beforeEach(() => {
    _resetConfigForTesting();
    configureZitadel({ proxyPath: API_BASE, projectId: "test" });
    tabs = [];
    writerContext = undefined;
    window.history.replaceState(window.history.state, "", window.location.pathname);
    signIn();
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.remove();
    clearSession();
    server.resetHandlers();
  });

  afterAll(() => {
    server.close();
  });

  function mount(markup = "<test-my-profile></test-my-profile>"): TestProfile {
    host.innerHTML = markup;
    return host.firstElementChild as TestProfile;
  }

  /** Waits until the element shows `expected` in the node `selector` finds. */
  async function shows(element: Element, selector: string, expected: string): Promise<void> {
    await vi.waitFor(() => {
      expect(text(element, selector)).toBe(expected);
    });
  }

  it("shows who is signed in and nothing else when there are no tabs", async () => {
    const element = mount();

    await shows(element, ".identity-name", "alice@acme.com");

    expect(element.shadowRoot?.querySelector("nav")).toBeNull();
    expect(element.shadowRoot?.querySelector(".panel")).toBeNull();
  });

  it("says that nobody is signed in", async () => {
    clearSession();
    const element = mount();

    await shows(element, ".state", "You are not signed in.");

    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
  });

  it("shows the error when the session cannot be read", async () => {
    server.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 500 })));
    const element = mount();

    await shows(element, '[role="alert"]', "Could not load the session. Please try again.");
  });

  it("lists the tabs as a tab list and draws the first tab's element", async () => {
    tabs = [tab("first"), tab("second")];
    const element = mount();

    await shows(element, "[data-body]", "Body of first");

    const buttons = [...(element.shadowRoot?.querySelectorAll('[role="tab"]') ?? [])];
    expect(buttons.map((button) => button.textContent?.trim())).toEqual([
      "Title of first",
      "Title of second",
    ]);
    expect(buttons.map((button) => button.getAttribute("aria-selected"))).toEqual([
      "true",
      "false",
    ]);
  });

  it("draws the tab picked in the navigation, and only that one", async () => {
    tabs = [tab("first"), tab("second")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");

    element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]')?.click();

    await shows(element, "[data-body]", "Body of second");
    expect(element.shadowRoot?.querySelectorAll("[data-body]")).toHaveLength(1);
  });

  it("disables the other tabs while a section writes, and enables them when it finishes", async () => {
    tabs = [tab("first"), tab("second")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    const second = () =>
      element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]');
    const first = () => element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="first"]');

    element.shadowRoot?.querySelector<HTMLElement>(".panel")?.dispatchEvent(
      new CustomEvent("account-section-busy", {
        bubbles: true,
        composed: false,
        detail: { section: "first", busy: true },
      }),
    );
    await element.updateComplete;
    expect(second()?.disabled).toBe(true);
    expect(first()?.disabled).toBe(false);

    element.shadowRoot?.querySelector<HTMLElement>(".panel")?.dispatchEvent(
      new CustomEvent("account-section-busy", {
        bubbles: true,
        composed: false,
        detail: { section: "first", busy: false },
      }),
    );
    await element.updateComplete;
    expect(second()?.disabled).toBe(false);
  });

  it("moves the selection and the focus with the arrow keys", async () => {
    tabs = [tab("first"), tab("second"), tab("third")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    const list = element.shadowRoot?.querySelector<HTMLElement>('[role="tablist"]');

    list?.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));

    await shows(element, "[data-body]", "Body of second");
    expect(element.shadowRoot?.activeElement?.getAttribute("data-tab")).toBe("second");
  });

  it("keeps the arrow, Home and End keys on the busy tab while a section writes", async () => {
    tabs = [tab("first"), tab("second"), tab("third")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    const list = element.shadowRoot?.querySelector<HTMLElement>('[role="tablist"]');
    element.shadowRoot?.querySelector<HTMLElement>(".panel")?.dispatchEvent(
      new CustomEvent("account-section-busy", {
        bubbles: true,
        composed: false,
        detail: { section: "first", busy: true },
      }),
    );
    await element.updateComplete;

    for (const key of ["ArrowRight", "End", "ArrowLeft", "Home"]) {
      list?.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));
      await element.updateComplete;
      expect(element.shadowRoot?.querySelector("[data-body]")?.textContent).toBe("Body of first");
    }
  });

  it("wraps from the last tab to the first with the arrow keys", async () => {
    tabs = [tab("first"), tab("second")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    const list = element.shadowRoot?.querySelector<HTMLElement>('[role="tablist"]');

    list?.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true }));

    await shows(element, "[data-body]", "Body of second");
  });

  it("frees the other tabs when the section that writes leaves the page", async () => {
    tabs = [tab("first"), tab("second"), tab("third")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    element.shadowRoot?.querySelector<HTMLElement>(".panel")?.dispatchEvent(
      new CustomEvent("account-section-busy", {
        bubbles: true,
        composed: false,
        detail: { section: "first", busy: true },
      }),
    );
    await element.updateComplete;

    tabs = [tab("second"), tab("third")];
    element.requestUpdate();
    await element.updateComplete;

    expect(
      element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="third"]')?.disabled,
    ).toBe(false);
  });

  it("frees the other tabs when the session ends during a write", async () => {
    tabs = [tab("first"), tab("second")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    element.shadowRoot?.querySelector<HTMLElement>(".panel")?.dispatchEvent(
      new CustomEvent("account-section-busy", {
        bubbles: true,
        composed: false,
        detail: { section: "first", busy: true },
      }),
    );
    await element.updateComplete;

    element.endSession();
    await element.updateComplete;

    expect(element.busySectionOf()).toBe("");
  });

  it("answers a child's signed-out event by switching to the signed-out state", async () => {
    tabs = [tab("first")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    const panel = element.shadowRoot?.querySelector<HTMLElement>(".panel");
    const status = element.shadowRoot?.querySelector('[role="status"]');

    panel?.dispatchEvent(new CustomEvent("zl-session-ended", { bubbles: false }));

    await shows(element, ".state", "You are not signed in.");
    expect(element.shadowRoot?.querySelector('[role="status"]')).toBe(status);
  });

  it("keeps the password tab while password sign-in is on", async () => {
    const element = mount("<zitadel-my-profile></zitadel-my-profile>");

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector('[data-tab="details"]')).toBeTruthy();
    });
    expect(element.shadowRoot?.querySelector('[data-tab="password"]')).toBeTruthy();
  });

  it("hides the password tab while password sign-in is off", async () => {
    server.use(
      http.get("*/users/me/password", () => {
        return HttpResponse.json({
          set_at: "2026-11-01T08:00:00Z",
          enabled: false,
        });
      }),
    );
    const element = mount("<zitadel-my-profile></zitadel-my-profile>");

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector('[data-tab="details"]')).toBeTruthy();
    });
    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector('[data-tab="password"]')).toBeNull();
    });
  });

  it("hands the sign-in address to every tab", async () => {
    tabs = [
      {
        id: "first",
        titleKey: "Title of first",
        render: (props) => html`<p data-sign-in=${props.signInUrl}>Body</p>`,
      },
    ];
    const element = mount(
      '<test-my-profile sign-in-url="https://auth.example.com/ui/login"></test-my-profile>',
    );

    await vi.waitFor(() => {
      expect(
        element.shadowRoot?.querySelector("[data-sign-in]")?.getAttribute("data-sign-in"),
      ).toBe("https://auth.example.com/ui/login");
    });
  });

  it("applies the theme the page was given to its own surface", async () => {
    const element = mount('<test-my-profile theme="light"></test-my-profile>');

    await vi.waitFor(() => {
      expect(element.dataset.theme).toBe("light");
    });
    expect(element.hasAttribute("data-theme-dark")).toBe(false);
  });

  it("hands every tab the theme the page resolved", async () => {
    tabs = [
      {
        id: "first",
        titleKey: "Title of first",
        render: (props) => html`<p data-handed=${props.theme}>Body</p>`,
      },
    ];
    const element = mount('<test-my-profile variant="page"></test-my-profile>');

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector("[data-handed]")?.getAttribute("data-handed")).toBe(
        "dark",
      );
    });
  });
  it("disables the other tabs while a nested section's real write runs", async () => {
    server.use(
      http.get("*/sessions/me/csrf", () => HttpResponse.json({ csrf_token: "csrf_test" })),
    );
    tabs = undefined;
    const element = mount(
      "<test-my-profile><test-my-writer></test-my-writer><test-my-reader></test-my-reader></test-my-profile>",
    );
    await vi.waitFor(() => {
      expect(writerContext).toBeDefined();
    });
    const reader = () =>
      element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="reader"]');
    const writer = () =>
      element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="writer"]');
    let release: () => void = () => undefined;
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });

    const writing = writerContext?.write(() => pending);
    await element.updateComplete;

    expect(reader()?.disabled).toBe(true);
    expect(writer()?.disabled).toBe(false);
    release();
    await writing;
    await element.updateComplete;
    expect(reader()?.disabled).toBe(false);
  });

  it("keeps a nested section's busy signal away from the document", async () => {
    server.use(
      http.get("*/sessions/me/csrf", () => HttpResponse.json({ csrf_token: "csrf_test" })),
    );
    tabs = undefined;
    mount(
      "<test-my-profile><test-my-writer></test-my-writer><test-my-reader></test-my-reader></test-my-profile>",
    );
    await vi.waitFor(() => {
      expect(writerContext).toBeDefined();
    });
    let documentHeard = 0;
    const onDocument = () => {
      documentHeard += 1;
    };
    let release: () => void = () => undefined;
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    document.addEventListener("account-section-busy", onDocument);
    try {
      const writing = writerContext?.write(() => pending);
      expect(documentHeard).toBe(0);
      release();
      await writing;
    } finally {
      document.removeEventListener("account-section-busy", onDocument);
    }
  });

  describe("the URL of the selected tab", () => {
    afterEach(() => {
      document.querySelector("base")?.remove();
      window.history.replaceState(null, "", "/");
    });

    it("writes the picked tab into an empty hash and keeps the path and query", async () => {
      tabs = [tab("first"), tab("second")];
      window.history.replaceState(null, "", "/account/settings?view=full");
      const element = mount();
      await shows(element, "[data-body]", "Body of first");

      element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]')?.click();

      await shows(element, "[data-body]", "Body of second");
      expect(window.location.pathname + window.location.search + window.location.hash).toBe(
        "/account/settings?view=full#second",
      );
    });

    it("keeps the path when the page has a base address", async () => {
      tabs = [tab("first"), tab("second")];
      const base = document.createElement("base");
      base.href = "/app/";
      document.head.appendChild(base);
      window.history.replaceState(null, "", "/account/settings");
      const element = mount();
      await shows(element, "[data-body]", "Body of first");

      element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]')?.click();

      await shows(element, "[data-body]", "Body of second");
      expect(window.location.pathname).toBe("/account/settings");
      expect(window.location.hash).toBe("#second");
    });

    it("replaces the hash of another tab with the picked one", async () => {
      tabs = [tab("first"), tab("second")];
      window.history.replaceState(null, "", "/account#first");
      const element = mount();
      await shows(element, "[data-body]", "Body of first");

      element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]')?.click();

      await shows(element, "[data-body]", "Body of second");
      expect(window.location.hash).toBe("#second");
    });

    it("leaves a hash that names no tab alone, such as a hash router's route", async () => {
      tabs = [tab("first"), tab("second")];
      window.history.replaceState(null, "", "/account#/account");
      const element = mount();
      await shows(element, "[data-body]", "Body of first");

      element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]')?.click();

      await shows(element, "[data-body]", "Body of second");
      expect(window.location.hash).toBe("#/account");
    });
  });
});
