import { applySession, clearSession, setupMockHandlers } from "@zitadel/api-mock";
import {
  configureZitadel,
  _resetConfigForTesting,
  ZITADEL_SESSION_CHANGED_EVENT,
} from "@zitadel/api/config";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-logout.js";
import type { ZitadelLogout } from "./zitadel-logout.js";

/**
 * jsdom-friendly behaviour for `<zitadel-logout>`. Identity is read from
 * `GET /sessions/me` (the same source as `<zitadel-session>`), and sign-out
 * calls `DELETE /sessions/me`. The shared api-mock answers both: a test seeds a
 * signed-in visitor with `applySession` and fails a request with the mock's
 * switches. Light-DOM `<template>` projection, aria semantics and the sign-out
 * outcome live here. Outside-click and keyboard handling that depend on real
 * focus traversal go in `zitadel-logout.browser.spec.ts`.
 */
const API_BASE = "https://logout.test.invalid";
const PROJECT_ID = "test";

const mock = setupMockHandlers();
const server = setupServer(...mock.handlers);
const originalLocation = Object.getOwnPropertyDescriptor(window, "location");

/**
 * Seeds the mock with a signed-in visitor of the configured project.
 *
 * @param user - The identity the session names; every field is optional.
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

beforeAll(() => {
  configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID });
  server.listen({ onUnhandledRequest: "error" });
});

beforeEach(() => {
  mock.reset();
  signIn();
});

afterAll(() => {
  server.close();
});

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

/**
 * Resolves with the next event of the given name that the element dispatches.
 *
 * @param element - The element that dispatches the event.
 * @param name - The event name to wait for.
 * @returns The first event of that name.
 */
function nextEvent(element: ZitadelLogout, name: string): Promise<CustomEvent> {
  return new Promise((resolve) => {
    element.addEventListener(name, (event) => resolve(event as CustomEvent), { once: true });
  });
}

/** Waits for the async identity fetch + re-render to settle. */
async function flush(element: ZitadelLogout): Promise<void> {
  await element.updateComplete;
  await new Promise((resolve) => setTimeout(resolve, 16));
  await element.updateComplete;
}

describe("<zitadel-logout>", () => {
  let host: HTMLDivElement;

  beforeAll(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.innerHTML = "";
    if (originalLocation) {
      Object.defineProperty(window, "location", originalLocation);
    }
  });

  function mount(markup = "<zitadel-logout></zitadel-logout>"): ZitadelLogout {
    host.innerHTML = markup;
    return host.querySelector("zitadel-logout") as ZitadelLogout;
  }

  it("renders the avatar trigger collapsed by default", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount();
    await flush(element);
    const trigger = shadowQuery<HTMLButtonElement>(element, ".trigger");
    expect(trigger).toBeTruthy();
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

  it("links the open menu to the profile-url", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount(
      '<zitadel-logout profile-url="https://app.example.com/account"></zitadel-logout>',
    );
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    const link = shadowQuery<HTMLAnchorElement>(element, ".profile-link");
    expect(link.getAttribute("href")).toBe("https://app.example.com/account");
  });

  it("shows no profile link for a profile-url that is not a web address", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount('<zitadel-logout profile-url="javascript:alert(1)"></zitadel-logout>');
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    expect(element.shadowRoot?.querySelector(".profile-link")).toBeNull();
  });

  it("shows no profile link without a profile-url", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount();
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    expect(element.shadowRoot?.querySelector(".profile-link")).toBeNull();
  });

  it("shows the sign-out failure in the language of lang, and follows a change", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    mock.refuseNextSignOut(500, { code: "unavailable", message: "The store is down." });
    const element = mount('<zitadel-logout lang="de"></zitadel-logout>');
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;

    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();

    await vi.waitFor(() => {
      expect(shadowQuery<HTMLElement>(element, ".error-bar").textContent?.trim()).toBe(
        "Abmelden fehlgeschlagen. Bitte versuche es erneut.",
      );
    });
    element.lang = "en";
    await vi.waitFor(() => {
      expect(shadowQuery<HTMLElement>(element, ".error-bar").textContent?.trim()).toBe(
        "Sign-out failed. Please try again.",
      );
    });
  });

  it("shows the menu texts in the language of lang", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount('<zitadel-logout lang="de"></zitadel-logout>');
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await vi.waitFor(() => {
      const label = shadowQuery<HTMLElement>(element, ".signout-btn span");
      expect(label.textContent?.trim()).toBe("Abmelden");
    });
  });

  it("takes a menu text from locales over the built-in one", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount(
      '<zitadel-logout profile-url="https://app.example.com/account"></zitadel-logout>',
    );
    element.locales = { en: { "logout.profile": "Account settings" } };
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await vi.waitFor(() => {
      const link = shadowQuery<HTMLAnchorElement>(element, ".profile-link");
      expect(link.textContent?.trim()).toBe("Account settings");
    });
  });

  it("falls back to the user_id initial when the session has no name/email", async () => {
    signIn({ userId: "user_01ABC" });
    const element = mount();
    await flush(element);
    const trigger = shadowQuery<HTMLButtonElement>(element, ".trigger");
    expect(trigger.textContent?.trim()).toBe("U");
  });

  it("shows an initial made of a whole emoji, not half of one", async () => {
    signIn({ userId: "user_01ABC", display: "🦊 Fox" });
    const element = mount();
    await flush(element);
    const trigger = shadowQuery<HTMLButtonElement>(element, ".trigger");
    expect(trigger.textContent?.trim()).toBe("🦊");
  });

  it("renders nothing when there is no active session", async () => {
    clearSession();
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("renders nothing when the session cannot be read", async () => {
    mock.refuseNextSessionRead(500, {
      code: "unavailable",
      message: "The session store is temporarily unavailable.",
    });
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("renders nothing until the session read answers", async () => {
    signIn({ display: "Alice Liddell" });
    const release = new AbortController();
    mock.delayNextSessionReadUntil(
      new Promise<void>((resolve) =>
        release.signal.addEventListener("abort", () => {
          resolve();
        }),
      ),
    );
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();

    release.abort();
    await vi.waitFor(() => {
      expect(shadowQuery<HTMLButtonElement>(element, ".trigger").textContent?.trim()).toBe("A");
    });
  });

  it("renders nothing for a session of another project", async () => {
    applySession({ project_id: "proj_other", user_id: "user_test" });
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("shows the menu closed once another tab signs out and back in", async () => {
    const element = mount();
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;

    clearSession();
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);
    signIn();
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);

    expect(shadowQuery<HTMLButtonElement>(element, ".trigger").getAttribute("aria-expanded")).toBe(
      "false",
    );
  });

  it("shows the menu closed once another tab signs in another user", async () => {
    const element = mount();
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;

    signIn({ userId: "user_bob", display: "Bob Builder" });
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);

    expect(shadowQuery<HTMLButtonElement>(element, ".trigger").getAttribute("aria-expanded")).toBe(
      "false",
    );
  });

  it("keeps the projected template once another tab signs the same user in again", async () => {
    signIn({ display: "Bob Builder" });
    const element = mount(`
      <zitadel-logout>
        <template>
          <button data-action="logout">Sign out {{display}}</button>
        </template>
      </zitadel-logout>
    `);
    await flush(element);
    const button = element.querySelector("button[data-action='logout']");

    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);

    expect(button?.isConnected).toBe(true);
  });

  it("renders nothing once signed out without a post-sign-out-url", async () => {
    signIn({ display: "Alice Liddell" });
    const element = mount();
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;

    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
    await flush(element);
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

  it("hides the avatar after sign-out to an empty-fragment post-sign-out-url", async () => {
    signIn({ display: "Alice Liddell" });
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    const element = mount();
    element.postSignOutUrl = "#";
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
    await vi.waitFor(() => expect(window.location.href).toBe("#"));
    await flush(element);

    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("hides the avatar after sign-out to a hash-only post-sign-out-url", async () => {
    signIn({ display: "Alice Liddell" });
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    const element = mount();
    element.postSignOutUrl = "#/login";
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
    await vi.waitFor(() => expect(window.location.href).toBe("#/login"));
    await flush(element);

    expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
  });

  it("hides the avatar after sign-out to a same-page url under a base href", async () => {
    signIn({ display: "Alice Liddell" });
    const base = document.createElement("base");
    base.setAttribute("href", "/app/");
    document.head.appendChild(base);
    window.history.replaceState(null, "", "/app/settings");
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    try {
      const element = mount();
      element.postSignOutUrl = "/app/settings#signed-out";
      await flush(element);
      shadowQuery<HTMLButtonElement>(element, ".trigger").click();
      await element.updateComplete;
      shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
      await vi.waitFor(() => expect(window.location.href).toBe("/app/settings#signed-out"));
      await flush(element);

      expect(element.shadowRoot?.querySelector(".trigger")).toBeNull();
    } finally {
      base.remove();
      window.history.replaceState(null, "", "/");
    }
  });

  it("leaves the page when sign-out targets the current url without a fragment", async () => {
    signIn({ display: "Alice Liddell" });
    window.history.replaceState(null, "", "/app/settings");
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    try {
      const element = mount();
      element.postSignOutUrl = "/app/settings";
      await flush(element);
      shadowQuery<HTMLButtonElement>(element, ".trigger").click();
      await element.updateComplete;
      shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
      await vi.waitFor(() => expect(window.location.href).toBe("/app/settings"));
      await flush(element);

      expect(element.shadowRoot?.querySelector(".trigger")).not.toBeNull();
    } finally {
      window.history.replaceState(null, "", "/");
    }
  });

  it("shows a fixed message, not the request's text, when sign-out fails on the server", async () => {
    mock.refuseNextSignOut(500, { code: "unavailable", message: "The store is down." });
    const element = mount();
    await flush(element);
    const reported = nextEvent(element, "zitadel-session-error");
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;

    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();

    expect((await reported).detail).toStrictEqual({
      status: 500,
      code: "unavailable",
      message: "Sign-out failed. Please try again.",
      phase: "signout",
    });
    await vi.waitFor(() => {
      expect(shadowQuery<HTMLElement>(element, ".error-bar").textContent?.trim()).toBe(
        "Sign-out failed. Please try again.",
      );
    });
  });

  it("removes the projected template when post-sign-out-url is refused", async () => {
    signIn({ display: "Bob Builder" });
    const element = mount(`
      <zitadel-logout post-sign-out-url="javascript:alert(1)">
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
    clearSession();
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
    _resetConfigForTesting();
    try {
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
    } finally {
      configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID });
    }
  });

  it("signs out and fires zitadel-signout with the identity it signed out", async () => {
    signIn({ display: "Alice Liddell", identifier: "alice@acme.com" });
    const element = mount();
    await flush(element);
    const signedOut = nextEvent(element, "zitadel-signout");
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;

    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();

    expect((await signedOut).detail).toMatchObject({
      display: "Alice Liddell",
      identifier: "alice@acme.com",
    });
    expect(element.shadowRoot?.querySelector(".error-bar")).toBeNull();
  });

  it("navigates to post-sign-out-url after successful revoke", async () => {
    signIn({ display: "Alice", identifier: "alice@acme.com" });
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    const element = mount();
    element.postSignOutUrl = "https://app.test/done";
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
    await new Promise((resolve) => setTimeout(resolve, 32));

    expect(window.location.href).toBe("https://app.test/done");
    expect(element.shadowRoot?.querySelector(".trigger")).not.toBeNull();
  });

  it.each([
    ["javascript:alert(1)", false],
    ["data:text/html,x", false],
    ["//evil.example/done", true],
    ["/home", true],
    ["https://app.test/done", true],
  ])("checks the scheme of post-sign-out-url %s before navigating", async (url, allowed) => {
    signIn({ display: "Alice", identifier: "alice@acme.com" });
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    const element = mount();
    element.postSignOutUrl = url;
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;

    expect(window.location.href).toBe(allowed ? url : "");
    expect(element.shadowRoot?.querySelector(".error-bar")?.textContent?.trim() ?? null).toBe(
      allowed ? null : "Refused to navigate: the target URL must use http or https.",
    );
  });

  it("does not navigate to post-sign-out-url when removed before the sign-out answers", async () => {
    signIn({ display: "Alice", identifier: "alice@acme.com" });
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    const element = mount();
    element.postSignOutUrl = "https://app.test/done";
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    const signedOut = nextEvent(element, "zitadel-signout");

    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
    element.remove();
    await signedOut;
    await flush(element);

    expect(window.location.href).toBe("");
  });

  it("still navigates to post-sign-out-url when a zitadel-signout listener removes the widget", async () => {
    signIn({ display: "Alice", identifier: "alice@acme.com" });
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    const element = mount();
    element.postSignOutUrl = "https://app.test/done";
    await flush(element);
    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    element.addEventListener("zitadel-signout", () => {
      element.remove();
    });

    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();

    await vi.waitFor(() => expect(window.location.href).toBe("https://app.test/done"));
  });

  it("waits for work a zitadel-signout listener registers before navigating to post-sign-out-url", async () => {
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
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
    // element; restore it afterwards so later tests keep their global config.
    _resetConfigForTesting();
    try {
      const signedOut = nextEvent(
        mount(
          `<zitadel-logout project-id="${PROJECT_ID}" proxy-path="${API_BASE}"></zitadel-logout>`,
        ),
        "zitadel-signout",
      );
      const element = host.querySelector("zitadel-logout") as ZitadelLogout;
      await flush(element);
      shadowQuery<HTMLButtonElement>(element, ".trigger").click();
      await element.updateComplete;
      shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();

      expect(await signedOut).toBeInstanceOf(CustomEvent);
    } finally {
      configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID });
    }
  });

  // A session that ended elsewhere (signed out in another tab, or expired) is
  // refused as no session at all: there is nothing left to sign out of.
  it("completes sign-out when the session is already gone", async () => {
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    const element = mount();
    element.postSignOutUrl = "https://app.test/done";
    await flush(element);
    clearSession();
    const signedOut = nextEvent(element, "zitadel-signout");

    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();

    await signedOut;
    expect(element.shadowRoot?.querySelector(".error-bar")).toBeNull();
    await vi.waitFor(() => expect(window.location.href).toBe("https://app.test/done"));
  });

  it("surfaces a network error in the dropdown without redirecting", async () => {
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...window.location, href: "" },
      writable: true,
    });
    const element = mount();
    await flush(element);
    mock.failNextSignOutWithNetworkError();

    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;

    const errorBar = shadowQuery<HTMLElement>(element, ".error-bar");
    expect(errorBar.textContent?.trim().length).toBeGreaterThan(0);
    expect(window.location.href).toBe("");
  });

  it("reports a failed session load through zitadel-session-error with phase load", async () => {
    mock.refuseNextSessionRead(500, {
      code: "unavailable",
      message: "The session store is temporarily unavailable.",
    });
    const element = mount();
    const reported = nextEvent(element, "zitadel-session-error");
    await flush(element);

    expect((await reported).detail).toMatchObject({ phase: "load", status: 500 });
  });

  it("reports a failed sign-out through zitadel-session-error with phase signout", async () => {
    const element = mount();
    await flush(element);
    mock.failNextSignOutWithNetworkError();
    const reported = nextEvent(element, "zitadel-session-error");

    shadowQuery<HTMLButtonElement>(element, ".trigger").click();
    await element.updateComplete;
    shadowQuery<HTMLButtonElement>(element, ".signout-btn").click();

    expect((await reported).detail).toMatchObject({ phase: "signout" });
  });

  it("does not report the backend's no-session answer as an error", async () => {
    clearSession();
    let release = () => {};
    mock.delayNextSessionReadUntil(
      new Promise<void>((resolve) => {
        release = resolve;
      }),
    );
    const element = mount();
    const heard: Event[] = [];
    element.addEventListener("zitadel-session-error", (event) => heard.push(event));
    await flush(element);
    release();
    await flush(element);

    expect(heard).toStrictEqual([]);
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
