import { describe, expect, it as baseIt, vi } from "vitest";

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

function selectedTab(element: Element): string | undefined {
  return (
    element.shadowRoot
      ?.querySelector('[role="tab"][aria-selected="true"]')
      ?.getAttribute("data-tab") ?? undefined
  );
}

const it = baseIt.extend<{
  server: typeof server;
  mount: (markup?: string) => TestProfile;
}>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest reads a fixture's dependencies from this.
  server: async ({}, use) => {
    server.listen({ onUnhandledRequest: "error" });
    await use(server);
    server.resetHandlers();
    server.close();
  },
  mount: async ({ server: mocked }, use) => {
    _resetConfigForTesting();
    configureZitadel({ proxyPath: API_BASE, projectId: "test" });
    tabs = [];
    writerContext = undefined;
    window.history.replaceState(window.history.state, "", window.location.pathname);
    signIn();
    const host = document.createElement("div");
    document.body.appendChild(host);
    await use((markup = "<test-my-profile></test-my-profile>") => {
      host.innerHTML = markup;
      return host.firstElementChild as TestProfile;
    });
    host.remove();
    clearSession();
    mocked.resetHandlers();
  },
});

describe("<zitadel-my-profile>", () => {
  /** Waits until the element shows `expected` in the node `selector` finds. */
  async function shows(element: Element, selector: string, expected: string): Promise<void> {
    await vi.waitFor(() => {
      expect(text(element, selector)).toBe(expected);
    });
  }

  it("shows who is signed in and nothing else when there are no tabs", async ({ mount }) => {
    const element = mount();

    await shows(element, ".identity-name", "alice@acme.com");

    expect(element.shadowRoot?.querySelector("nav")).toBeNull();
    expect(element.shadowRoot?.querySelector(".panel")).toBeNull();
  });

  it("says that nobody is signed in", async ({ mount }) => {
    clearSession();
    const element = mount();

    await shows(element, ".state", "You are not signed in.");

    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
  });

  it("links to the sign-in page when nobody is signed in", async ({ mount }) => {
    clearSession();
    const element = mount(
      '<test-my-profile sign-in-url="https://auth.example.com/ui/login"></test-my-profile>',
    );

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector<HTMLAnchorElement>("a.sign-in")?.href).toBe(
        "https://auth.example.com/ui/login?next=" +
          encodeURIComponent(
            `${window.location.pathname}${window.location.search}${window.location.hash}`,
          ),
      );
    });
  });

  it("says the account was deleted when a child reports the deletion", async ({ mount }) => {
    tabs = [tab("first")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    const panel = element.shadowRoot?.querySelector<HTMLElement>(".panel");

    panel?.dispatchEvent(new CustomEvent("zitadel-signout", { detail: { deleted: true } }));

    await shows(element, ".state", "Your account was deleted.");
  });

  it("shows the error when the session cannot be read", async ({ server, mount }) => {
    server.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 500 })));
    const element = mount();

    await shows(element, '[role="alert"]', "Could not load the session. Please try again.");
  });

  it("lists the tabs as a tab list and draws the first tab's element", async ({ mount }) => {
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

  it("draws the tab picked in the navigation, and only that one", async ({ mount }) => {
    tabs = [tab("first"), tab("second")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");

    element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]')?.click();

    await shows(element, "[data-body]", "Body of second");
    expect(element.shadowRoot?.querySelectorAll("[data-body]")).toHaveLength(1);
  });

  it("disables the other tabs while a section writes, and enables them when it finishes", async ({
    mount,
  }) => {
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

  it("moves the selection and the focus with the arrow keys", async ({ mount }) => {
    tabs = [tab("first"), tab("second"), tab("third")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    const list = element.shadowRoot?.querySelector<HTMLElement>('[role="tablist"]');

    list?.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));

    await shows(element, "[data-body]", "Body of second");
    expect(element.shadowRoot?.activeElement?.getAttribute("data-tab")).toBe("second");
  });

  it("keeps the arrow, Home and End keys on the busy tab while a section writes", async ({
    mount,
  }) => {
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

  it("wraps from the last tab to the first with the arrow keys", async ({ mount }) => {
    tabs = [tab("first"), tab("second")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    const list = element.shadowRoot?.querySelector<HTMLElement>('[role="tablist"]');

    list?.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true }));

    await shows(element, "[data-body]", "Body of second");
  });

  it("frees the other tabs when the section that writes leaves the page", async ({ mount }) => {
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

  it("frees the other tabs when the session ends during a write", async ({ mount }) => {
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

  it("answers a child's signed-out event by switching to the signed-out state", async ({
    mount,
  }) => {
    tabs = [tab("first")];
    const element = mount();
    await shows(element, "[data-body]", "Body of first");
    const panel = element.shadowRoot?.querySelector<HTMLElement>(".panel");
    const status = element.shadowRoot?.querySelector('[role="status"]');

    panel?.dispatchEvent(new CustomEvent("zl-session-ended", { bubbles: false }));

    await shows(element, ".state", "You are not signed in.");
    expect(element.shadowRoot?.querySelector('[role="status"]')).toBe(status);
  });

  it("keeps the password tab while password sign-in is on", async ({ mount }) => {
    const element = mount("<zitadel-my-profile></zitadel-my-profile>");

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector('[data-tab="details"]')).toBeTruthy();
    });
    expect(element.shadowRoot?.querySelector('[data-tab="password"]')).toBeTruthy();
  });

  it("hides the password tab while password sign-in is off", async ({ server, mount }) => {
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

  it("hands the sign-in address to every tab", async ({ mount }) => {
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

  it("applies the theme the page was given to its own surface", async ({ mount }) => {
    const element = mount('<test-my-profile theme="light"></test-my-profile>');

    await vi.waitFor(() => {
      expect(element.dataset.theme).toBe("light");
    });
    expect(element.hasAttribute("data-theme-dark")).toBe(false);
  });

  it("hands every tab the theme the page resolved", async ({ mount }) => {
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
  it("disables the other tabs while a nested section's real write runs", async ({
    server,
    mount,
  }) => {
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

  it("keeps a nested section's busy signal away from the document", async ({ server, mount }) => {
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

  it("marks the tab on screen as selected when the tabs are nested sections", async ({ mount }) => {
    tabs = undefined;
    const element = mount(
      "<test-my-profile><test-my-writer></test-my-writer><test-my-reader></test-my-reader></test-my-profile>",
    );

    await vi.waitFor(() => {
      expect(selectedTab(element)).toBe("writer");
    });
  });

  it("moves the selection with the arrow keys when the tabs are nested sections", async ({
    mount,
  }) => {
    tabs = undefined;
    const element = mount(
      "<test-my-profile><test-my-writer></test-my-writer><test-my-reader></test-my-reader></test-my-profile>",
    );
    await vi.waitFor(() => {
      expect(selectedTab(element)).toBe("writer");
    });
    const list = element.shadowRoot?.querySelector<HTMLElement>('[role="tablist"]');

    list?.dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }));

    await vi.waitFor(() => {
      expect(selectedTab(element)).toBe("reader");
    });
  });

  describe("the URL of the selected tab", () => {
    const urlIt = it.extend({
      urlCleanup: [
        // biome-ignore lint/correctness/noEmptyPattern: Vitest reads a fixture's dependencies from this.
        async ({}, use) => {
          await use(undefined);
          document.querySelector("base")?.remove();
          window.history.replaceState(null, "", "/");
        },
        { auto: true },
      ],
    });

    urlIt(
      "writes the picked tab into an empty hash and keeps the path and query",
      async ({ mount }) => {
        tabs = [tab("first"), tab("second")];
        window.history.replaceState(null, "", "/account/settings?view=full");
        const element = mount();
        await shows(element, "[data-body]", "Body of first");

        element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]')?.click();

        await shows(element, "[data-body]", "Body of second");
        expect(window.location.pathname + window.location.search + window.location.hash).toBe(
          "/account/settings?view=full#second",
        );
      },
    );

    urlIt("keeps the path when the page has a base address", async ({ mount }) => {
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

    urlIt("replaces the hash of another tab with the picked one", async ({ mount }) => {
      tabs = [tab("first"), tab("second")];
      window.history.replaceState(null, "", "/account#first");
      const element = mount();
      await shows(element, "[data-body]", "Body of first");

      element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]')?.click();

      await shows(element, "[data-body]", "Body of second");
      expect(window.location.hash).toBe("#second");
    });

    urlIt(
      "leaves a hash that names no tab alone, such as a hash router's route",
      async ({ mount }) => {
        tabs = [tab("first"), tab("second")];
        window.history.replaceState(null, "", "/account#/account");
        const element = mount();
        await shows(element, "[data-body]", "Body of first");

        element.shadowRoot?.querySelector<HTMLButtonElement>('[data-tab="second"]')?.click();

        await shows(element, "[data-body]", "Body of second");
        expect(window.location.hash).toBe("#/account");
      },
    );

    urlIt(
      "keeps the tab on screen when the hash names another tab during a write",
      async ({ mount }) => {
        tabs = [tab("first"), tab("second")];
        window.history.replaceState(null, "", "/account#first");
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

        window.history.replaceState(null, "", "/account#second");
        window.dispatchEvent(new HashChangeEvent("hashchange"));
        await element.updateComplete;

        expect(text(element, "[data-body]")).toBe("Body of first");
      },
    );
  });
});
