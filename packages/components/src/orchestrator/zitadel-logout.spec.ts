import { applySession, clearSession } from "@zitadel/api-mock";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-logout.js";
import type { ZitadelLogout } from "./zitadel-logout.js";

/**
 * jsdom-friendly behaviour for `<zitadel-logout>`. Identity is fetched from
 * `GET /sessions/me` (the same source as `<zitadel-session>`, so both signed-in
 * surfaces work against the real backend); light-DOM `<template>` projection,
 * aria semantics, and the revoke call all live here. Outside-click and keyboard
 * handling that depend on real focus traversal go in
 * `zitadel-logout.browser.spec.ts`.
 *
 * The api-mock serves the session endpoints: a test signs a visitor in with
 * `signIn(...)`, and holds or fails a request through the mock's switches.
 */
const API_BASE = "https://logout.test.invalid";
const PROJECT_ID = "proj_demo";

const mock = serveMockFlowApi();

beforeEach(() => {
  _resetConfigForTesting();
  configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID });
});

/**
 * Seeds the mock with a signed-in session of the configured project.
 *
 * @param user - The identity the session names; `userId` defaults to `user_test`.
 */
function signIn(user: { display?: string; identifier?: string; userId?: string } = {}): void {
  const userId = user.userId ?? "user_test";
  applySession({
    project_id: PROJECT_ID,
    user_id: userId,
    user: {
      user_id: userId,
      display: user.display,
      identifier: user.identifier,
      identifier_property: user.identifier === undefined ? undefined : "email",
    },
  });
}

/**
 * Replaces `window.location` with a plain object so a navigation can be read back.
 */
function captureNavigation(): void {
  Object.defineProperty(window, "location", {
    configurable: true,
    value: { ...window.location, href: "" },
    writable: true,
  });
}

/**
 * Resolves a shadow-DOM element by selector, throwing if either the shadow
 * root or the queried element is missing. Replaces the
 * `(host.shadowRoot?.querySelector("X") as Y).click()` pattern that
 * `no-unsafe-optional-chaining` flags as a `TypeError` waiting to happen.
 */
function shadowQuery<T extends Element>(host: Element, selector: string): T {
  const root = host.shadowRoot;
  if (!root) {
    throw new Error(`shadowQuery: ${host.tagName} has no shadow root`);
  }
  const found = root.querySelector<T>(selector);
  if (!found) {
    throw new Error(`shadowQuery: no element matched ${selector}`);
  }
  return found;
}

/** Waits for the async identity fetch + re-render to settle. */
async function flush(element: ZitadelLogout): Promise<void> {
  await element.updateComplete;
  await new Promise((resolve) => setTimeout(resolve, 16));
  await element.updateComplete;
}

/** The sign-outs the mock received. */
function signOuts() {
  return mock.current.getCaptured().filter((request) => request.kind === "revokeMySession");
}

describe("<zitadel-logout>", () => {
  let host: HTMLDivElement;

  beforeAll(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.innerHTML = "";
  });

  afterAll(() => {
    host.remove();
  });

  function mount(markup = "<zitadel-logout></zitadel-logout>"): ZitadelLogout {
    host.innerHTML = markup;
    return host.querySelector("zitadel-logout") as ZitadelLogout;
  }

  /** Opens the menu and clicks its Sign out button. */
  async function clickSignOut(element: ZitadelLogout): Promise<void> {
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;
  }

  it("renders the avatar trigger collapsed by default", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount();
    await flush(element);
    const trigger = shadowQuery<HTMLButtonElement>(element, ".trigger");
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    expect(trigger.textContent?.trim()).toBe("A");
    expect(element.shadowRoot?.querySelector(".dropdown")).toBeNull();
  });

  it("opens the dropdown and shows the signed-in identity on click", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount();
    await flush(element);
    const trigger = shadowQuery<HTMLButtonElement>(element, ".trigger");
    trigger.click();
    await element.updateComplete;
    const name = shadowQuery<HTMLElement>(element, ".preview-name");
    const email = shadowQuery<HTMLElement>(element, ".preview-email");
    expect(name.textContent?.trim()).toBe("Alice Liddell");
    expect(email.textContent?.trim()).toBe("alice@acme.com");
    expect(trigger.getAttribute("aria-expanded")).toBe("true");
  });

  it("falls back to the user_id initial when the session has no name/email", async () => {
    signIn({ userId: "user_01ABC" });
    const element = mount();
    await flush(element);
    const trigger = shadowQuery<HTMLButtonElement>(element, ".trigger");
    expect(trigger.textContent?.trim()).toBe("U");
  });

  it("renders nothing when there is no active session", async () => {
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("renders nothing when the session cannot be read", async () => {
    signIn();
    mock.current.failNextSessionRead();
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("renders nothing until the session read answers", async () => {
    signIn({ display: "Alice Liddell" });
    let release!: () => void;
    mock.current.delayNextSessionReadUntil(
      new Promise<void>((resolve) => {
        release = resolve;
      }),
    );
    const element = mount();
    try {
      await flush(element);
      expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
    } finally {
      release();
    }
    await flush(element);
    expect(shadowQuery<HTMLButtonElement>(element, ".trigger").textContent?.trim()).toBe("A");
  });

  it("renders nothing for a session of another project", async () => {
    applySession({ project_id: "proj_other", user_id: "user_test" });
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("renders nothing once signed out without a post-sign-out-url", async () => {
    signIn({ display: "Alice Liddell" });
    const element = mount();
    await flush(element);
    await clickSignOut(element);
    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("removes the projected template once signed out without a post-sign-out-url", async () => {
    signIn({ display: "Bob Builder" });
    const element = mount(`
      <zitadel-logout>
        <template>
          <button data-action="logout">Sign out {{display}}</button>
        </template>
      </zitadel-logout>
    `);
    await flush(element);
    (element.querySelector("button[data-action='logout']") as HTMLButtonElement).click();
    await flush(element);
    expect(element.querySelector("button[data-action='logout']")).toBeNull();
  });

  it("projects no template when there is no active session", async () => {
    const element = mount(`
      <zitadel-logout>
        <template>
          <button data-action="logout">Sign out {{display}}</button>
        </template>
      </zitadel-logout>
    `);
    await flush(element);
    expect(element.querySelector("button[data-action='logout']")).toBeNull();
  });

  it("substitutes template tokens and wires data-action='logout' triggers", async () => {
    signIn({ display: "Bob Builder", identifier: "bob@example.com" });
    const element = mount(`
      <zitadel-logout>
        <template>
          <button data-action="logout">Sign out {{display}} ({{identifier}}) [{{initial}}]</button>
        </template>
      </zitadel-logout>
    `);
    await flush(element);
    const button = element.querySelector("button[data-action='logout']") as HTMLButtonElement;
    expect(button.textContent).toBe("Sign out Bob Builder (bob@example.com) [B]");
    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("renders identity values containing token-like substrings literally", async () => {
    // A display name that embeds "{{email}}" must not get re-substituted by
    // a later replacement pass — substitution is single-pass by contract.
    signIn({ display: "Evil {{email}} Person", identifier: "evil@example.com" });
    const element = mount(`
      <zitadel-logout>
        <template>
          <button data-action="logout">Sign out {{display}}</button>
        </template>
      </zitadel-logout>
    `);
    await flush(element);
    const button = element.querySelector("button[data-action='logout']") as HTMLButtonElement;
    expect(button.textContent).toBe("Sign out Evil {{email}} Person");
  });

  it("re-projects the template with identity when project is assigned after mount", async () => {
    // No config resolvable at connect: nothing is projected. When a framework
    // assigns `project` post-mount and the fetch succeeds, the template is
    // projected with the identity.
    _resetConfigForTesting();
    signIn({ display: "Carol Danvers", identifier: "carol@acme.com" });
    const element = mount(`
      <zitadel-logout>
        <template>
          <button data-action="logout">Bye {{name}} [{{initial}}]</button>
        </template>
      </zitadel-logout>
    `);
    await element.updateComplete;
    expect(element.querySelector("button[data-action='logout']")).toBeNull();

    element.project = configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID });
    await flush(element);

    const after = element.querySelector("button[data-action='logout']") as HTMLButtonElement;
    expect(after.textContent).toBe("Bye Carol Danvers [C]");
  });

  it("calls DELETE /sessions/me with credentials and the CSRF token, fires zitadel-signout", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount();
    await flush(element);
    const signoutEvents: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (event: Event) => {
      signoutEvents.push(event as CustomEvent);
    });

    await clickSignOut(element);

    expect(signOuts()).toEqual([
      {
        kind: "revokeMySession",
        projectId: PROJECT_ID,
        credentials: "include",
        csrfToken: expect.any(String),
      },
    ]);
    expect(element.shadowRoot?.querySelector(".error-bar")).toBeNull();
    expect(signoutEvents).toHaveLength(1);
    expect(signoutEvents[0]?.detail).toMatchObject({
      display: "Alice Liddell",
      identifier: "alice@acme.com",
    });
  });

  it("navigates to post-sign-out-url after successful revoke", async () => {
    signIn({ display: "Alice", identifier: "alice@acme.com" });
    captureNavigation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/done";
    await flush(element);

    await clickSignOut(element);

    expect(signOuts()).toHaveLength(1);
    expect(window.location.href).toBe("https://app.test/done");
  });

  it.each([
    ["javascript:alert(1)", false],
    ["data:text/html,x", false],
    ["//evil.example/done", true],
    ["/home", true],
    ["https://app.test/done", true],
  ])("checks the scheme of post-sign-out-url %s before navigating", async (url, allowed) => {
    signIn({ display: "Alice", identifier: "alice@acme.com" });
    captureNavigation();
    const element = mount();
    element.postSignOutUrl = url;
    await flush(element);

    await clickSignOut(element);

    expect(window.location.href).toBe(allowed ? url : "");
    expect(element.shadowRoot?.querySelector(".error-bar")?.textContent?.trim() ?? null).toBe(
      allowed ? null : "Refused to navigate: the target URL must use http or https.",
    );
  });

  it("waits for work a zitadel-signout listener registers before navigating to post-sign-out-url", async () => {
    signIn();
    captureNavigation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/done";
    await flush(element);
    const finish = new AbortController();
    const signedOut = vi.fn();
    element.addEventListener("zitadel-signout", (event) => {
      signedOut();
      if (event instanceof CustomEvent) {
        event.detail.waitUntil(
          new Promise((resolve) => finish.signal.addEventListener("abort", resolve)),
        );
      }
    });

    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
    await vi.waitFor(() => expect(signedOut).toHaveBeenCalledOnce());
    await element.updateComplete;
    expect(window.location.href).toBe("");

    finish.abort();
    await vi.waitFor(() => expect(window.location.href).toBe("https://app.test/done"));
  });

  it("signs out using project-id / proxy-path attributes with no global config", async () => {
    // Drop the global so only the declarative attributes can configure the
    // element.
    _resetConfigForTesting();
    signIn();
    const element = mount(
      `<zitadel-logout project-id="${PROJECT_ID}" proxy-path="${API_BASE}"></zitadel-logout>`,
    );
    await flush(element);

    await clickSignOut(element);

    expect(signOuts()).toEqual([
      {
        kind: "revokeMySession",
        projectId: PROJECT_ID,
        credentials: "include",
        csrfToken: expect.any(String),
      },
    ]);
  });

  // A session that ended elsewhere (signed out in another tab, or expired) is
  // refused as no session at all: there is nothing left to sign out of.
  it("completes sign-out when the session is already gone", async () => {
    signIn();
    captureNavigation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/done";
    await flush(element);
    clearSession();
    const signoutEvents: Event[] = [];
    element.addEventListener("zitadel-signout", (event: Event) => signoutEvents.push(event));

    await clickSignOut(element);

    expect(signOuts()).toHaveLength(0);
    expect(signoutEvents).toHaveLength(1);
    expect(element.shadowRoot?.querySelector(".error-bar")).toBeNull();
    expect(window.location.href).toBe("https://app.test/done");
  });

  it("surfaces a failed sign-out in the dropdown without redirecting", async () => {
    signIn();
    captureNavigation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/done";
    await flush(element);
    mock.current.failNextSignOut();

    await clickSignOut(element);

    const errorBar = shadowQuery<HTMLElement>(element, ".error-bar");
    expect(errorBar.textContent?.trim().length).toBeGreaterThan(0);
    expect(window.location.href).toBe("");
  });
});

describe("<zitadel-logout> unset public properties", () => {
  type Declaration = { attribute?: string | boolean; state?: boolean };
  type Props = Record<string, unknown>;
  const create = () => document.createElement("zitadel-logout");
  const declared = (
    customElements.get("zitadel-logout") as unknown as {
      elementProperties: Map<string, Declaration>;
    }
  ).elementProperties;
  // Every public property that has a declared default, read off a fresh element so a
  // property added later is covered without touching this list.
  const defaulted = [...declared]
    .filter(([name, options]) => !options.state && (create() as unknown as Props)[name] != null)
    .map(([name, options]) => ({
      name,
      attribute:
        typeof options.attribute === "string"
          ? options.attribute
          : options.attribute === false
            ? undefined
            : name.toLowerCase(),
      fallback: (create() as unknown as Props)[name],
    }));
  const other = (fallback: unknown) => (typeof fallback === "boolean" ? !fallback : "other");

  it("covers the element's defaulted properties", () => {
    expect(defaulted.length).toBeGreaterThan(0);
  });

  it.each(defaulted)(
    "keeps the default of $name when it is assigned undefined",
    ({ name, fallback }) => {
      const element = create() as unknown as Props;
      element[name] = undefined;
      expect(element[name]).toEqual(fallback);
    },
  );

  it.each(defaulted)(
    "keeps the default of $name when it is assigned null",
    ({ name, fallback }) => {
      const element = create() as unknown as Props;
      element[name] = null;
      expect(element[name]).toEqual(fallback);
    },
  );

  it.each(defaulted)(
    "restores the default of $name when a set value is cleared",
    ({ name, fallback }) => {
      const element = create() as unknown as Props;
      element[name] = other(fallback);
      expect(element[name]).toEqual(other(fallback));
      element[name] = undefined;
      expect(element[name]).toEqual(fallback);
    },
  );

  it.each(defaulted)("keeps a supplied value of $name", ({ name, fallback }) => {
    const element = create() as unknown as Props;
    element[name] = other(fallback);
    expect(element[name]).toEqual(other(fallback));
  });

  it.each(defaulted.filter(({ attribute }) => attribute !== undefined))(
    "restores the default of $name when its attribute is removed",
    ({ name, attribute, fallback }) => {
      const element = create();
      element.setAttribute(attribute as string, typeof fallback === "boolean" ? "" : "other");
      expect((element as unknown as Props)[name]).toEqual(other(fallback));
      element.removeAttribute(attribute as string);
      expect((element as unknown as Props)[name]).toEqual(fallback);
    },
  );
});
