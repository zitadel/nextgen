import { describe, expect, it as baseIt, vi } from "vitest";

import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { html } from "lit";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession, clearSession, setupMockHandlers } from "@zitadel/api-mock";

import type { AccountSection, AccountSectionContext } from "./section.js";
import { deleteAccount } from "../api-client.js";
import { ZitadelMyElement, type ZitadelProfileUpdateDetail } from "./element.js";
import { accountTest, found, shows } from "../__tests__/account-fixture.js";

/**
 * jsdom-friendly behaviour of the `<zitadel-my-*>` element base: who it says is signed in, and what
 * it does for the section its tag gives it. No tag ships on this branch, so these tests give the
 * base its own section through a subclass.
 */
const API_BASE = "https://account.test.invalid";
const CSRF_TOKEN = "csrf_test";

const server = setupServer(...setupMockHandlers().handlers);

let section: AccountSection = listSection("first", async () => []);

class TestAccountElement extends ZitadelMyElement {
  protected override get definition(): AccountSection {
    return section;
  }
}

customElements.define("test-my-element", TestAccountElement);

/** A section that lists strings, and counts how often it was read. */
function listSection(
  id: string,
  items: () => Promise<readonly string[]>,
  onRender: (context: AccountSectionContext) => void = () => undefined,
): AccountSection<readonly string[]> & { readonly reads: () => number } {
  let reads = 0;
  return {
    id,
    title: `Title of ${id}`,
    emptyMessage: `No ${id} yet.`,
    reads: () => reads,
    load: () => {
      reads += 1;
      return items();
    },
    isEmpty: (data) => data.length === 0,
    render: (data, context) => {
      onRender(context);
      return html`<ul data-list=${id}>${data.map((item) => html`<li>${item}</li>`)}</ul>`;
    },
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

function csrfAnswers() {
  return http.get("*/sessions/me/csrf", () => HttpResponse.json({ csrf_token: CSRF_TOKEN }));
}

function text(element: Element, selector: string): string | undefined {
  return element.shadowRoot?.querySelector(selector)?.textContent?.trim();
}

const it = baseIt.extend<{
  server: typeof server;
  mount: (markup?: string) => TestAccountElement;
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
    section = listSection("first", async () => ["a"]);
    signIn();
    const host = document.createElement("div");
    document.body.appendChild(host);
    await use((markup = "<test-my-element></test-my-element>") => {
      host.innerHTML = markup;
      return host.firstElementChild as TestAccountElement;
    });
    host.remove();
    clearSession();
    mocked.resetHandlers();
  },
});

describe("<zitadel-my-*> element", () => {
  /** Waits until the element shows `expected` in the node `selector` finds. */
  async function shows(element: Element, selector: string, expected: string): Promise<void> {
    await vi.waitFor(() => {
      expect(text(element, selector)).toBe(expected);
    });
  }

  it("draws the section in a card, under its title as the heading", async ({ mount }) => {
    const element = mount();

    await shows(element, '[data-list="first"]', "a");

    expect(element.shadowRoot?.querySelector("zl-card")).not.toBeNull();
    expect(text(element, '[part="heading"]')).toBe("Title of first");
  });

  it("draws only the section when embedded, under an h2 of its own", async ({ mount }) => {
    const element = mount('<test-my-element embedded=""></test-my-element>');

    await shows(element, '[data-list="first"]', "a");

    expect(element.shadowRoot?.querySelector("zl-card")).toBeNull();
    expect(text(element, "h2")).toBe("Title of first");
  });

  it("names an embedded section after its heading", async ({ mount }) => {
    const element = mount('<test-my-element embedded=""></test-my-element>');

    await shows(element, '[data-list="first"]', "a");

    const region = element.shadowRoot?.querySelector("section");
    expect(region?.getAttribute("aria-labelledby")).toBe(
      element.shadowRoot?.querySelector("h2")?.id,
    );
  });

  it("names a standalone section after the heading it shows", async ({ mount }) => {
    const element = mount("<test-my-element></test-my-element>");

    await shows(element, '[data-list="first"]', "a");

    const region = element.shadowRoot?.querySelector("section");
    expect(region?.getAttribute("aria-labelledby")).toBe(
      element.shadowRoot?.querySelector("h1")?.id,
    );
    expect(element.shadowRoot?.querySelector("h1")?.id).toBeTruthy();
  });

  it.for([
    ["alert", "Could not save your changes. Please try again.", true],
    ["status", "Saved.", false],
  ])(
    "fills the %s region that was already on screen",
    async ([role, expected, refuse], { server, mount }) => {
      server.use(csrfAnswers());
      let context: AccountSectionContext | undefined;
      section = listSection(
        "first",
        async () => ["a"],
        (current) => {
          context = current;
        },
      );
      const element = mount();
      await shows(element, '[data-list="first"]', "a");
      const region = element.shadowRoot?.querySelector(`section [role="${role}"]`);
      expect(region?.textContent).toBe("");

      await context?.write(
        async () => {
          if (refuse) {
            throw new Error("refused");
          }
        },
        { successMessage: "Saved." },
      );

      await vi.waitFor(() => {
        expect(region?.textContent?.trim()).toBe(expected);
      });
    },
  );

  it("says that nobody is signed in", async ({ mount }) => {
    clearSession();
    const element = mount();

    await shows(element, ".state", "You are not signed in.");

    expect(element.shadowRoot?.querySelector('[data-section="first"]')).toBeNull();
  });

  it("puts the signed-out message in a status region that is already on screen", async ({
    mount,
  }) => {
    clearSession();
    const element = mount();
    await element.updateComplete;
    const status = element.shadowRoot?.querySelector('[role="status"]');

    await shows(element, ".state", "You are not signed in.");

    expect(element.shadowRoot?.querySelector('[role="status"]')).toBe(status);
  });

  it("links to the sign-in page when nobody is signed in", async ({ mount }) => {
    clearSession();
    const element = mount();
    element.setAttribute("sign-in-url", "https://auth.example.com/ui/login");

    await vi.waitFor(() => {
      const link = element.shadowRoot?.querySelector<HTMLAnchorElement>("a.sign-in");
      expect(link?.textContent?.trim()).toBe("Sign in");
      expect(new URL(link?.href ?? "").pathname).toBe("/ui/login");
    });
  });

  it("offers no sign-in link when nobody is signed in and no sign-in address is set", async ({
    mount,
  }) => {
    clearSession();
    const element = mount();

    await vi.waitFor(() => {
      expect(element.shadowRoot?.querySelector(".state")?.textContent?.trim()).toBe(
        "You are not signed in.",
      );
    });
    expect(element.shadowRoot?.querySelector("a.sign-in")).toBeNull();
  });

  it("shows the error when the session cannot be read", async ({ server, mount }) => {
    server.use(http.get("*/sessions/me", () => new HttpResponse(null, { status: 500 })));
    const element = mount();

    await shows(element, '[role="alert"]', "Could not load the session. Please try again.");
  });

  it("shows the section's empty message", async ({ mount }) => {
    section = listSection("first", async () => []);
    const element = mount();

    await shows(element, "section .state", "No first yet.");
  });

  it("offers to read a failed section again", async ({ mount }) => {
    let failures = 1;
    section = listSection("first", async () => {
      if (failures > 0) {
        failures -= 1;
        throw new Error("unavailable");
      }
      return ["a"];
    });
    const element = mount();
    await shows(element, 'section [role="alert"]', "Could not load this section.");

    element.shadowRoot?.querySelector<HTMLElement>('[part="retry"]')?.click();

    await shows(element, '[data-list="first"]', "a");
  });

  it("draws the retry as a small outline zl-button", async ({ mount }) => {
    section = listSection("first", async () => {
      throw new Error("unavailable");
    });
    const element = mount();
    await shows(element, 'section [role="alert"]', "Could not load this section.");

    const retry = element.shadowRoot?.querySelector('zl-button[part="retry"]');
    expect(retry?.getAttribute("hierarchy")).toBe("outline");
    expect(retry?.getAttribute("size")).toBe("small");
  });

  it("sends a write with the session cookie and the CSRF token, then reads again", async ({
    server,
    mount,
  }) => {
    server.use(csrfAnswers());
    let context: AccountSectionContext | undefined;
    const given = listSection(
      "first",
      async () => ["a"],
      (current) => {
        context = current;
      },
    );
    section = given;
    const element = mount();
    await shows(element, '[data-list="first"]', "a");

    let sent: RequestInit | undefined;
    const succeeded = await context?.write(async (_client, init) => {
      sent = init;
    });

    expect(succeeded).toBe(true);
    expect(sent?.credentials).toBe("include");
    expect(new Headers(sent?.headers).get("x-zitadel-csrf")).toBe(CSRF_TOKEN);
    expect(given.reads()).toBe(2);
  });

  it("reports a successful write to the app with its section and action", async ({
    server,
    mount,
  }) => {
    server.use(csrfAnswers());
    let context: AccountSectionContext | undefined;
    section = listSection(
      "first",
      async () => ["a"],
      (current) => {
        context = current;
      },
    );
    const element = mount();
    await shows(element, '[data-list="first"]', "a");
    const reported: ZitadelProfileUpdateDetail[] = [];
    element.addEventListener("zitadel-profile-update", (event) => {
      reported.push((event as CustomEvent<ZitadelProfileUpdateDetail>).detail);
    });

    await context?.write(async () => undefined, { action: "change" });

    expect(reported).toEqual([{ section: "first", action: "change" }]);
  });

  it.for<[string, ((error: Error) => string | undefined) | undefined, string]>([
    ["the general text", undefined, "Could not save your changes. Please try again."],
    ["the section's own text", () => "That name is taken.", "That name is taken."],
  ])(
    "shows %s when a write is refused",
    async ([_label, errorMessage, expected], { server, mount }) => {
      server.use(csrfAnswers());
      let context: AccountSectionContext | undefined;
      section = listSection(
        "first",
        async () => ["a"],
        (current) => {
          context = current;
        },
      );
      const element = mount();
      await shows(element, '[data-list="first"]', "a");

      const succeeded = await context?.write(
        async () => {
          throw new Error("refused");
        },
        { errorMessage },
      );

      expect(succeeded).toBe(false);
      await shows(element, 'section [role="alert"]', expected);
      expect(text(element, '[data-list="first"]')).toBe("a");
    },
  );

  it("switches to signed out when a write finds the session gone", async ({ server, mount }) => {
    server.use(
      http.delete("*/users/me", () => {
        return HttpResponse.json({ code: "auth.unauthorized", message: "no" }, { status: 401 });
      }),
    );
    let context: AccountSectionContext | undefined;
    section = listSection(
      "first",
      async () => ["a"],
      (current) => {
        context = current;
      },
    );
    const element = mount();
    await shows(element, '[data-list="first"]', "a");

    clearSession();
    const succeeded = await context?.write((client, init) => {
      return deleteAccount(client, "test", init);
    });

    expect(succeeded).toBe(false);
    await shows(element, ".state", "You are not signed in.");
  });
  it("keeps the busy signal of a write away from the document", async ({ server, mount }) => {
    server.use(csrfAnswers());
    let context: AccountSectionContext | undefined;
    section = listSection(
      "first",
      async () => ["a"],
      (current) => {
        context = current;
      },
    );
    const element = mount();
    await shows(element, '[data-list="first"]', "a");
    const own: boolean[] = [];
    const onElement = (event: Event) => {
      own.push((event as CustomEvent<{ busy: boolean }>).detail.busy);
    };
    let documentHeard = 0;
    const onDocument = () => {
      documentHeard += 1;
    };
    element.addEventListener("account-section-busy", onElement);
    document.addEventListener("account-section-busy", onDocument);
    let release: () => void = () => undefined;
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    try {
      const writing = context?.write(() => pending);

      expect(own).toEqual([true]);
      expect(documentHeard).toBe(0);
      release();
      await writing;
    } finally {
      element.removeEventListener("account-section-busy", onElement);
      document.removeEventListener("account-section-busy", onDocument);
    }
  });
});

/**
 * Signs another user in the way another tab does: the cookie changes hands.
 *
 * @param userId - The id of the user who signs in.
 */
function signInAs(userId: string): void {
  applySession({
    project_id: "test",
    user_id: userId,
    user: {
      user_id: userId,
      identifier: "bob@acme.com",
      identifier_property: "email",
    },
  });
}

/**
 * The part of a section that holds what it read, once the read has settled.
 *
 * @param element - The mounted element.
 * @returns The first node of the section that is neither a heading nor a message.
 */
async function content(element: Element): Promise<Element> {
  await found(element, 'section[aria-busy="false"]');
  return found(element, "section > :not(h2, p, slot[name=actions])");
}

describe("when another user signs in", () => {
  accountTest.for([
    "zitadel-my-details",
    "zitadel-my-sessions",
    "zitadel-my-password",
    "zitadel-my-accounts",
    "zitadel-my-apps",
    "zitadel-my-passkeys",
    "zitadel-my-deletion",
  ] as const)("throws away what %s drew for the one before", async (tag, { api, mount }) => {
    api.use(http.get("*/users/*", () => new HttpResponse(null, { status: 500 })));
    const element = mount(tag);
    const drawn = await content(element);

    signInAs("user_other");
    document.dispatchEvent(new CustomEvent("zitadel-session-changed", { detail: null }));

    await vi.waitFor(() => {
      expect(drawn.isConnected).toBe(false);
    });
  });

  accountTest("drops the data when a sign-out comes first", async ({ api, mount }) => {
    api.use(http.get("*/users/*", () => new HttpResponse(null, { status: 500 })));
    const element = mount("zitadel-my-accounts");
    const drawn = await content(element);

    clearSession();
    document.dispatchEvent(new CustomEvent("zitadel-session-changed", { detail: null }));
    await shows(element, ".state", "You are not signed in.");
    signInAs("user_other");
    document.dispatchEvent(new CustomEvent("zitadel-session-changed", { detail: null }));

    await content(element);
    expect(drawn.isConnected).toBe(false);
  });

  accountTest("hears a sign-out made elsewhere on the page", async ({ api, mount }) => {
    api.use(http.get("*/users/*", () => new HttpResponse(null, { status: 500 })));
    const element = mount("zitadel-my-accounts");
    await content(element);

    clearSession();
    document.body.dispatchEvent(new CustomEvent("zitadel-signout", { bubbles: true }));

    await shows(element, ".state", "You are not signed in.");
  });

  accountTest("refuses a save made with the data of the one before", async ({ api, mount }) => {
    api.use(
      http.get("*/sessions/me/csrf", () => HttpResponse.json({ csrf_token: "of_the_first" }), {
        once: true,
      }),
      http.delete("*/users/me", ({ request }) => {
        if (request.headers.get("x-zitadel-csrf") === "csrf_test") {
          return new HttpResponse(null, { status: 204 });
        }
        return HttpResponse.json({ code: "auth.csrf_invalid", message: "no" }, { status: 403 });
      }),
    );
    const element = mount("zitadel-my-deletion");
    (await found(element, '[data-ask="deletion"]')).click();
    const field = await found(element, "[data-phrase]");
    const input = await found<HTMLInputElement>(field, "input");
    input.value = "Delete account";
    input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
    const confirm = await found<HTMLElement & { disabled: boolean }>(element, "[data-confirm]");
    await vi.waitFor(() => {
      expect(confirm.disabled).toBe(false);
    });

    confirm.click();

    await shows(
      element,
      '.state[role="alert"]',
      "Your sign-in changed, so nothing was saved. Check the page and try again.",
    );
  });
});
