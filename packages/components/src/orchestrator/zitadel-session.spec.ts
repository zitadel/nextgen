import { applySession, clearSession } from "@zitadel/api-mock";
import { serveMockFlowApi } from "@zitadel/api-mock/vitest";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-session.js";
import type { ZitadelSession } from "./zitadel-session.js";

/**
 * jsdom-friendly behaviour for `<zitadel-session>`. Identity is fetched from
 * `GET /sessions/me`; the Logout wiring, the revoke call, and emitted events
 * are covered here.
 *
 * The api-mock serves the session endpoints: a test signs a visitor in with
 * `signIn(...)`, and holds or fails a request through the mock's switches.
 */
const API_BASE = "https://session.test.invalid";
const PROJECT_ID = "proj_demo";
const OTHER_PROJECT_ID = "proj_console";

const mock = serveMockFlowApi();

beforeEach(() => {
  _resetConfigForTesting();
  configureZitadel({ proxyPath: API_BASE, projectId: PROJECT_ID });
});

/**
 * Seeds the mock with a signed-in session.
 *
 * @param user - The identity the session names, and the project it belongs to (the configured
 *   one unless given).
 */
function signIn(
  user: { identifier?: string; userId?: string; projectId?: string } = {
    identifier: "alice@acme.com",
  },
): void {
  const userId = user.userId ?? "user_test";
  applySession({
    project_id: user.projectId ?? PROJECT_ID,
    user_id: userId,
    user: {
      user_id: userId,
      identifier: user.identifier,
      identifier_property: user.identifier === undefined ? undefined : "email",
    },
  });
}

/** The requests of `kind` the mock received. */
function captured<K extends "getMySession" | "revokeMySession">(kind: K) {
  return mock.current.getCaptured().filter((request) => request.kind === kind);
}

/** Resolves a shadow-DOM element by selector, throwing when it is missing. */
function shadowQuery<T extends Element>(host: Element, selector: string): T {
  const root = host.shadowRoot;
  if (!root) throw new Error(`shadowQuery: ${host.tagName} has no shadow root`);
  const found = root.querySelector<T>(selector);
  if (!found) throw new Error(`shadowQuery: no element matched ${selector}`);
  return found;
}

/** Fires the atom-level `zl-submit` event a real `<zl-button>` click emits. */
function activate(button: Element): void {
  button.dispatchEvent(new CustomEvent("zl-submit", { bubbles: true, composed: true }));
}

/** Replaces `window.location` with a stub recording `assign()` calls. */
function stubLocation(): { current: string } {
  const record = { current: "" };
  Object.defineProperty(window, "location", {
    configurable: true,
    value: { ...window.location, assign: (url: string) => (record.current = url) },
    writable: true,
  });
  return record;
}

async function flush(element: ZitadelSession): Promise<void> {
  await element.updateComplete;
  await new Promise((resolve) => setTimeout(resolve, 16));
  await element.updateComplete;
}

describe("<zitadel-session>", () => {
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

  function mount(markup = "<zitadel-session></zitadel-session>"): ZitadelSession {
    host.innerHTML = markup;
    return host.querySelector("zitadel-session") as ZitadelSession;
  }

  /** Clicks Sign out and waits for the sign-out to settle. */
  async function clickSignOut(element: ZitadelSession): Promise<void> {
    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;
  }

  it("renders the heading and the resolved identifier fetched from GET /sessions/me", async () => {
    signIn();
    const element = mount();
    await flush(element);
    expect(shadowQuery<HTMLElement>(element, ".title").textContent?.trim()).toBe("Signed in as");
    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe(
      "alice@acme.com",
    );
  });

  it("falls back to user_id when the session ref carries no identifier", async () => {
    signIn({ userId: "user_01ABC" });
    const element = mount();
    await flush(element);
    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe("user_01ABC");
  });

  it("omits the identity line when the session request is unauthenticated", async () => {
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
  });

  it("asks for the session in its own project", async () => {
    signIn();
    const element = mount();
    await flush(element);
    expect(captured("getMySession")).toEqual([
      { kind: "getMySession", projectId: PROJECT_ID, credentials: "include" },
    ]);
  });

  // One host's cookie reaches every app on it, so the session it holds may be
  // another project's: the server refuses it, or an older one answers for it.
  it.each([
    ["the server refuses it", () => undefined],
    ["an older server answers for it", () => mock.current.ignoreProjectOnSessionRead()],
  ])("omits the identity of another project's session when %s", async (_label, arrange) => {
    signIn({ identifier: "admin@console.test", projectId: OTHER_PROJECT_ID });
    arrange();
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
  });

  it("suppress-header visually hides the heading but keeps it accessible", async () => {
    signIn();
    const element = mount("<zitadel-session suppress-header></zitadel-session>");
    await flush(element);
    // Boolean attribute reflects into the property (and back — reflect
    // keeps DOM assertions honest under React 19's property-first binding).
    expect(element.suppressHeader).toBe(true);
    expect(element.hasAttribute("suppress-header")).toBe(true);
    const title = shadowQuery<HTMLElement>(element, ".title");
    // sr-only, not removed: the card keeps its accessible name.
    expect(title.classList.contains("sr-only")).toBe(true);
    expect(title.textContent?.trim()).toBe("Signed in as");
    // The identity line is content, not header — it stays visible.
    const identity = shadowQuery<HTMLElement>(element, ".identity");
    expect(identity.classList.contains("sr-only")).toBe(false);
    expect(identity.hasAttribute("slot")).toBe(false);
  });

  it("renders the heading normally without suppress-header", async () => {
    signIn();
    const element = mount();
    await flush(element);
    expect(element.suppressHeader).toBe(false);
    expect(shadowQuery<HTMLElement>(element, ".title").classList.contains("sr-only")).toBe(false);
    expect(shadowQuery<HTMLElement>(element, ".identity").getAttribute("slot")).toBe("header");
  });

  it("renders a single primary Sign out action", async () => {
    signIn();
    const element = mount();
    await flush(element);
    const out = shadowQuery<HTMLElement>(
      element,
      'zl-button[data-testid="zitadel-session-logout"]',
    );
    expect(out.getAttribute("hierarchy")).toBe("primary");
    expect(
      element.shadowRoot?.querySelector('zl-button[data-testid="zitadel-session-continue"]'),
    ).toBeNull();
  });

  it("calls DELETE /sessions/me in its own project with credentials and the CSRF token, and fires zitadel-signout on Sign out", async () => {
    signIn();
    const element = mount();
    await flush(element);
    const events: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (e) => events.push(e as CustomEvent));

    await clickSignOut(element);

    expect(captured("revokeMySession")).toEqual([
      {
        kind: "revokeMySession",
        projectId: PROJECT_ID,
        credentials: "include",
        csrfToken: expect.any(String),
      },
    ]);
    expect(element.shadowRoot?.querySelector(".error")).toBeNull();
    expect(events).toHaveLength(1);
    expect(events[0]?.detail).toMatchObject({ display: "", identifier: "alice@acme.com" });
  });

  it.each([
    ["javascript:alert(1)", false],
    ["data:text/html,x", false],
    ["//evil.example/login", true],
    ["/home", true],
    ["https://app.test/login", true],
  ])("checks the scheme of post-sign-out-url %s before navigating", async (url, allowed) => {
    signIn();
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = url;
    await flush(element);

    await clickSignOut(element);

    expect(loc.current).toBe(allowed ? url : "");
    expect(element.shadowRoot?.querySelector(".error")?.textContent ?? null).toBe(
      allowed ? null : "Refused to navigate: the target URL must use http or https.",
    );
  });

  // On a shared host the cookie may hold another project's session (the
  // Console's, on localhost), whether the identity read found it or the cookie
  // changed since (the Console signed in, in another tab). The token read names
  // this app's project, so the server refuses it before any revoke is sent:
  // that session stays, and sign-out completes.
  it.each([
    ["the identity read found it", "load"],
    ["the cookie changed after the identity read", "click"],
  ])("leaves another project's session alone on Sign out when %s", async (_label, when) => {
    if (when === "load") {
      signIn({ projectId: OTHER_PROJECT_ID });
    } else {
      signIn();
    }
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);
    if (when === "click") {
      signIn({ projectId: OTHER_PROJECT_ID });
    }
    const events: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (e) => events.push(e as CustomEvent));

    await clickSignOut(element);

    expect(captured("revokeMySession")).toHaveLength(0);
    expect(events).toHaveLength(1);
    expect(element.shadowRoot?.querySelector(".error")).toBeNull();
    expect(loc.current).toBe("https://app.test/login");
  });

  // The reverse: the page loaded while the cookie held another project's
  // session, and the app was signed in since (in another tab). Sign out ends
  // the app's session.
  it("signs out of this app's session when the cookie held another project's at load", async () => {
    signIn({ projectId: OTHER_PROJECT_ID });
    const element = mount();
    await flush(element);
    signIn();
    const events: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (e) => events.push(e as CustomEvent));

    await clickSignOut(element);

    expect(captured("revokeMySession")).toEqual([
      expect.objectContaining({ kind: "revokeMySession", projectId: PROJECT_ID }),
    ]);
    expect(element.shadowRoot?.querySelector(".error")).toBeNull();
    expect(events).toHaveLength(1);
  });

  // A session that ended elsewhere (signed out in another tab, or expired) is
  // refused as no session at all: there is nothing left to sign out of.
  it("completes Sign out when the session is already gone", async () => {
    signIn();
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);
    clearSession();
    const events: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (e) => events.push(e as CustomEvent));

    await clickSignOut(element);

    expect(captured("revokeMySession")).toHaveLength(0);
    expect(events).toHaveLength(1);
    expect(element.shadowRoot?.querySelector(".error")).toBeNull();
    expect(loc.current).toBe("https://app.test/login");
  });

  it("navigates to post-sign-out-url after a successful revoke", async () => {
    signIn();
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);

    await clickSignOut(element);

    expect(captured("revokeMySession")).toHaveLength(1);
    expect(loc.current).toBe("https://app.test/login");
  });

  it("waits for work a zitadel-signout listener registers before navigating to post-sign-out-url", async () => {
    signIn();
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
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

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await vi.waitFor(() => expect(signedOut).toHaveBeenCalledOnce());
    await element.updateComplete;
    expect(loc.current).toBe("");

    finish.abort();
    await vi.waitFor(() => expect(loc.current).toBe("https://app.test/login"));
  });

  it("signs out using project-id / proxy-path attributes with no global config", async () => {
    _resetConfigForTesting();
    signIn();
    const element = mount(
      `<zitadel-session project-id="${PROJECT_ID}" proxy-path="${API_BASE}"></zitadel-session>`,
    );
    await flush(element);

    await clickSignOut(element);

    expect(captured("revokeMySession")).toEqual([
      {
        kind: "revokeMySession",
        projectId: PROJECT_ID,
        credentials: "include",
        csrfToken: expect.any(String),
      },
    ]);
  });

  it("surfaces a failed sign-out inline without redirecting", async () => {
    signIn();
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);
    mock.current.failNextSignOut();

    await clickSignOut(element);

    expect(shadowQuery<HTMLElement>(element, ".error").textContent?.trim().length).toBeGreaterThan(
      0,
    );
    expect(loc.current).toBe("");
  });
});

describe("<zitadel-session> unset public properties", () => {
  type Declaration = { attribute?: string | boolean; state?: boolean };
  type Props = Record<string, unknown>;
  const create = () => document.createElement("zitadel-session");
  const declared = (
    customElements.get("zitadel-session") as unknown as {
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
