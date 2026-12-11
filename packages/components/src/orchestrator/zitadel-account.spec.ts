import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { html } from "lit";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession, clearSession, setupMockHandlers } from "@zitadel/api-mock";

import type { AccountSection, AccountSectionContext } from "./account/section.js";
import { ZitadelAccount } from "./zitadel-account.js";

/**
 * jsdom-friendly behaviour for `<zitadel-account>`: who it says is signed in, and what it does for
 * the sections it is given. No section ships with the shell, so these tests give it their own
 * through a subclass.
 */
const API_BASE = "https://account.test.invalid";
const CSRF_TOKEN = "csrf_test";

const server = setupServer(...setupMockHandlers().handlers);

let sections: readonly AccountSection[] = [];

class SectionedAccount extends ZitadelAccount {
  protected override get availableSections(): readonly AccountSection[] {
    return sections;
  }
}

customElements.define("test-zitadel-account", SectionedAccount);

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

describe("<zitadel-account>", () => {
  let host: HTMLDivElement;

  beforeAll(() => {
    server.listen({ onUnhandledRequest: "error" });
  });

  beforeEach(() => {
    _resetConfigForTesting();
    configureZitadel({ proxyPath: API_BASE, projectId: "test" });
    sections = [];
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

  function mount(markup = "<test-zitadel-account></test-zitadel-account>"): ZitadelAccount {
    host.innerHTML = markup;
    return host.firstElementChild as ZitadelAccount;
  }

  /** Waits until the element shows `expected` in the node `selector` finds. */
  async function shows(element: Element, selector: string, expected: string): Promise<void> {
    await vi.waitFor(() => {
      expect(text(element, selector)).toBe(expected);
    });
  }

  it("shows who is signed in and nothing else when there are no sections", async () => {
    const element = mount("<zitadel-account></zitadel-account>");

    await shows(element, ".identity-name", "alice@acme.com");

    expect(element.shadowRoot?.querySelector("nav")).toBeNull();
    expect(element.shadowRoot?.querySelector("section")).toBeNull();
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

  it("lists the sections and shows the first one", async () => {
    sections = [listSection("first", async () => ["a"]), listSection("second", async () => ["b"])];
    const element = mount();

    await shows(element, '[data-list="first"]', "a");

    const buttons = [...(element.shadowRoot?.querySelectorAll("nav button") ?? [])];
    expect(buttons.map((button) => button.textContent?.trim())).toEqual([
      "Title of first",
      "Title of second",
    ]);
    expect(buttons.map((button) => button.getAttribute("aria-current"))).toEqual(["true", "false"]);
  });

  it("shows the section picked in the navigation", async () => {
    sections = [listSection("first", async () => ["a"]), listSection("second", async () => ["b"])];
    const element = mount();
    await shows(element, '[data-list="first"]', "a");

    element.shadowRoot?.querySelector<HTMLButtonElement>('nav [data-section="second"]')?.click();

    await shows(element, '[data-list="second"]', "b");
    expect(element.shadowRoot?.querySelector('[data-list="first"]')).toBeNull();
  });

  it("shows only the section the attribute names, without the navigation", async () => {
    const first = listSection("first", async () => ["a"]);
    sections = [first, listSection("second", async () => ["b"])];
    const element = mount('<test-zitadel-account section="second"></test-zitadel-account>');

    await shows(element, '[data-list="second"]', "b");

    expect(element.shadowRoot?.querySelector("nav")).toBeNull();
    expect(first.reads()).toBe(0);
  });

  it("says when the section the attribute names does not exist", async () => {
    sections = [listSection("first", async () => ["a"])];
    const element = mount('<test-zitadel-account section="nope"></test-zitadel-account>');

    await shows(element, ".state", "This section is not available.");
  });

  it("shows the section's empty message", async () => {
    sections = [listSection("first", async () => [])];
    const element = mount();

    await shows(element, "section .state", "No first yet.");
  });

  it("offers to read a failed section again", async () => {
    let failures = 1;
    sections = [
      listSection("first", async () => {
        if (failures > 0) {
          failures -= 1;
          throw new Error("unavailable");
        }
        return ["a"];
      }),
    ];
    const element = mount();
    await shows(element, 'section [role="alert"]', "Could not load this section.");

    element.shadowRoot?.querySelector<HTMLButtonElement>(".retry")?.click();

    await shows(element, '[data-list="first"]', "a");
  });

  it("sends a write with the session cookie and the CSRF token, then reads again", async () => {
    server.use(csrfAnswers());
    let context: AccountSectionContext | undefined;
    const section = listSection(
      "first",
      async () => ["a"],
      (given) => {
        context = given;
      },
    );
    sections = [section];
    const element = mount();
    await shows(element, '[data-list="first"]', "a");

    let sent: RequestInit | undefined;
    const succeeded = await context?.write(async (_client, init) => {
      sent = init;
    });

    expect(succeeded).toBe(true);
    expect(sent?.credentials).toBe("include");
    expect(new Headers(sent?.headers).get("x-zitadel-csrf")).toBe(CSRF_TOKEN);
    expect(section.reads()).toBe(2);
  });

  it.each([
    ["the general text", undefined, "Could not save your changes. Please try again."],
    ["the section's own text", () => "That name is taken.", "That name is taken."],
  ])("shows %s when a write is refused", async (_label, errorMessage, expected) => {
    server.use(csrfAnswers());
    let context: AccountSectionContext | undefined;
    sections = [
      listSection(
        "first",
        async () => ["a"],
        (given) => {
          context = given;
        },
      ),
    ];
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
  });

  it("switches to signed out when a write finds the session gone", async () => {
    let context: AccountSectionContext | undefined;
    sections = [
      listSection(
        "first",
        async () => ["a"],
        (given) => {
          context = given;
        },
      ),
    ];
    const element = mount();
    await shows(element, '[data-list="first"]', "a");

    // The mock answers the CSRF read with the contract's 401.
    const succeeded = await context?.write(async () => undefined);

    expect(succeeded).toBe(false);
    await shows(element, ".state", "You are not signed in.");
  });
});
