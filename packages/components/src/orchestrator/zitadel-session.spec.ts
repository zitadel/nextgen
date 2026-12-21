import { afterAll, afterEach, beforeAll, describe, expect, it as base, vi } from "vitest";

import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import {
  configureZitadel,
  _resetConfigForTesting,
  ZITADEL_SESSION_CHANGED_EVENT,
} from "@zitadel/api/config";

import "./zitadel-session.js";
import { Session } from "../state/domains/session/index.js";
import type { ZitadelSession } from "./zitadel-session.js";
import { otherTab, type OtherTabFixtures } from "../../tests/other-tab.js";

/**
 * jsdom-friendly behaviour for `<zitadel-session>`. Identity is fetched from
 * `GET /projects/{project_id}/sessions/me`; the Logout wiring, the revoke call, and emitted events
 * are covered here.
 */
const API_BASE = "https://session.test.invalid";

/** The project a request's path names, `/api/v1/projects/{project_id}/...`. */
function projectOf(url: string): string | null {
  return /\/projects\/([^/?]+)/.exec(new URL(url).pathname)?.[1] ?? null;
}
const deleteLog: { url: string; method: string; credentials: string; csrf: string | null }[] = [];
const CSRF_TOKEN = "csrf_test";

function sessionBody(identifier: string, userId: string, projectId: string) {
  const body: Record<string, unknown> = {
    session_id: "sess_test",
    project_id: projectId,
    state: "active",
    user_id: userId,
    factors: [],
    assurance_levels: [],
    created_at: new Date().toISOString(),
    expires_at: new Date(Date.now() + 3_600_000).toISOString(),
  };
  const user: Record<string, string> = { user_id: userId };
  if (identifier) {
    user.identifier = identifier;
    user.identifier_property = "email";
  }
  body.user = user;
  return body;
}

let currentEmail = "alice@acme.com";
let currentUserId = "user_test";
let currentProjectId = "test";
let sessionStatus = 200;
let revokeStatus = 204;
let csrfStatus = 200;
const getLog: string[] = [];
/**
 * The session endpoint the held read answers on.
 */
const SESSION_URL = `${API_BASE}/api/v1/projects/:project_id/sessions/me`;

/**
 * Answers a session read from the state the test has set.
 *
 * @returns The response the server gives for that state.
 */
function sessionAnswer(): Response {
  if (sessionStatus === 403) {
    return HttpResponse.json(
      { code: "sess.project_mismatch", message: "The session belongs to a different project." },
      { status: 403 },
    );
  }
  if (sessionStatus === 401) {
    return HttpResponse.json(
      { code: "auth.unauthorized", message: "Missing or invalid session token." },
      { status: 401 },
    );
  }
  if (sessionStatus !== 200) {
    return new HttpResponse(null, { status: sessionStatus });
  }
  return HttpResponse.json(sessionBody(currentEmail, currentUserId, currentProjectId));
}

const getHandler = http.get(SESSION_URL, ({ request }) => {
  getLog.push(request.url);
  return sessionAnswer();
});

const csrfHandler = http.get(`${API_BASE}/api/v1/projects/:project_id/sessions/me/csrf`, () => {
  if (csrfStatus === 403) {
    return HttpResponse.json(
      { code: "sess.project_mismatch", message: "The session belongs to a different project." },
      { status: 403 },
    );
  }
  return HttpResponse.json({ csrf_token: CSRF_TOKEN });
});

const deleteHandler = http.delete(SESSION_URL, ({ request }) => {
  deleteLog.push({
    url: request.url,
    method: request.method,
    credentials: request.credentials,
    csrf: request.headers.get("x-zitadel-csrf"),
  });
  if (revokeStatus === 401) {
    return HttpResponse.json(
      { code: "auth.unauthorized", message: "Missing or invalid session token." },
      { status: 401 },
    );
  }
  if (revokeStatus === 403) {
    return HttpResponse.json(
      { code: "sess.project_mismatch", message: "The session belongs to a different project." },
      { status: 403 },
    );
  }
  if (revokeStatus === 500) {
    return new HttpResponse(null, { status: 500 });
  }
  return new HttpResponse(null, { status: 204 });
});

const server = setupServer(getHandler, csrfHandler, deleteHandler);

beforeAll(() => {
  configureZitadel({ proxyPath: API_BASE, projectId: "test" });
  server.listen({ onUnhandledRequest: "error" });
});

afterEach(() => {
  delete (globalThis as Record<symbol, unknown>)[Symbol.for("@zitadel/components/sessions")];
  deleteLog.length = 0;
  getLog.length = 0;
  currentEmail = "alice@acme.com";
  currentUserId = "user_test";
  currentProjectId = "test";
  sessionStatus = 200;
  revokeStatus = 204;
  csrfStatus = 200;
  server.resetHandlers(getHandler, csrfHandler, deleteHandler);
});

afterAll(() => {
  server.close();
});

/**
 * A request the server holds until the test lets it go.
 */
interface HeldRequest {
  /**
   * Lets the held request answer.
   */
  release(): void;
}

/**
 * The fixtures of this spec.
 */
interface SessionFixtures extends OtherTabFixtures {
  /**
   * Holds the next session read until the test releases it, and releases it once the test is
   * done if the test has not.
   */
  heldRead: HeldRequest;
  /**
   * Holds the next revoke until the test releases it, and releases it once the test is done if
   * the test has not.
   */
  heldRevoke: HeldRequest;
}

/**
 * The Vitest `it`, extended with the other tab and a session read the test
 * holds until it releases it.
 */
const it = base.extend<SessionFixtures>({
  otherTab,
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  heldRead: async ({}, use) => {
    let release = (): void => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get(
        SESSION_URL,
        async ({ request }) => {
          getLog.push(request.url);
          await gate;
          return sessionAnswer();
        },
        { once: true },
      ),
    );
    await use({ release });
    release();
  },
  // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
  heldRevoke: async ({}, use) => {
    let release = (): void => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.delete(
        SESSION_URL,
        async () => {
          await gate;
          return new HttpResponse(null, { status: 204 });
        },
        { once: true },
      ),
    );
    await use({ release });
    release();
  },
});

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
    value: {
      ...window.location,
      set href(url: string) {
        record.current = url;
      },
    },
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

  function mount(markup = "<zitadel-session></zitadel-session>"): ZitadelSession {
    host.innerHTML = markup;
    return host.querySelector("zitadel-session") as ZitadelSession;
  }

  it("renders the heading and the resolved identifier fetched from GET /sessions/me", async () => {
    currentEmail = "alice@acme.com";
    const element = mount();
    await flush(element);
    expect(shadowQuery<HTMLElement>(element, ".title").textContent?.trim()).toBe("Signed in as");
    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe(
      "alice@acme.com",
    );
  });

  it("falls back to user_id when the session ref carries no identifier", async () => {
    currentEmail = "";
    currentUserId = "user_01ABC";
    const element = mount();
    await flush(element);
    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe("user_01ABC");
  });

  it("omits the identity line when the session request is unauthenticated", async () => {
    sessionStatus = 401;
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
  });

  it("renders no card when the session request is unauthenticated", async () => {
    sessionStatus = 401;
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector("zl-page-shell")).toBeNull();
  });

  it("shows the error and still offers Sign out when the session cannot be read", async () => {
    sessionStatus = 500;
    const element = mount();
    await flush(element);
    expect(shadowQuery<HTMLElement>(element, ".error").textContent?.trim()).toBe(
      "Could not load the session. Please try again.",
    );
    expect(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]')).not.toBeNull();
  });

  it("clears the load error once a later read succeeds", async () => {
    sessionStatus = 500;
    const element = mount();
    await flush(element);

    sessionStatus = 200;
    element.remove();
    host.appendChild(element);
    await flush(element);

    expect(element.shadowRoot?.querySelector(".error")).toBeNull();
    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe(
      "alice@acme.com",
    );
  });

  it("ignores an older read that answers after a newer one", async ({ heldRead }) => {
    const element = mount();
    await expect.poll(() => getLog.length).toBe(1);
    sessionStatus = 401;
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);

    sessionStatus = 200;
    heldRead.release();
    await flush(element);

    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
  });

  it("names the user in zitadel-signout when another tab signs out during the sign-out", async ({
    heldRevoke,
  }) => {
    const element = mount();
    await flush(element);
    const signouts: unknown[] = [];
    element.addEventListener("zitadel-signout", (event) => {
      signouts.push((event as CustomEvent).detail);
    });
    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));

    sessionStatus = 401;
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);
    heldRevoke.release();

    await expect
      .poll(() => signouts)
      .toEqual([expect.objectContaining({ identifier: "alice@acme.com" })]);
  });

  it("keeps the user and shows the load error when a later read fails", async () => {
    const element = mount();
    await flush(element);

    sessionStatus = 500;
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);

    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe(
      "alice@acme.com",
    );
    expect(shadowQuery<HTMLElement>(element, ".error").textContent?.trim()).toBe(
      "Could not load the session. Please try again.",
    );
  });

  it("reads the session again when it is attached again", async () => {
    const element = mount();
    await flush(element);
    element.remove();

    currentEmail = "bob@acme.com";
    host.appendChild(element);
    await flush(element);

    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe("bob@acme.com");
  });

  it("reads the session again when another tab changes it", async () => {
    const element = mount();
    await flush(element);

    currentEmail = "carol@acme.com";
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);

    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe(
      "carol@acme.com",
    );
  });

  it("drops a sign-out error once another tab changes the session", async () => {
    revokeStatus = 500;
    const element = mount();
    await flush(element);
    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await flush(element);

    sessionStatus = 401;
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);

    expect(element.shadowRoot?.querySelector(".error")).toBeNull();
  });

  it("drops the identity in place once another tab signs out", async () => {
    const element = mount();
    await flush(element);

    sessionStatus = 401;
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);

    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
  });

  it("shows the session of the project it is given later", async () => {
    server.use(
      http.get(SESSION_URL, ({ request }) => {
        const projectId = projectOf(request.url) ?? "";
        return HttpResponse.json(sessionBody(`${projectId}@acme.com`, "user_test", projectId));
      }),
    );
    const element = document.createElement("zitadel-session") as ZitadelSession;
    element.project = { projectId: "first", proxyPath: API_BASE };
    document.body.appendChild(element);
    await expect
      .poll(() => {
        return element.shadowRoot?.textContent;
      })
      .toContain("first@acme.com");

    element.project = { projectId: "second", proxyPath: API_BASE };

    await expect
      .poll(() => {
        return element.shadowRoot?.textContent;
      })
      .toContain("second@acme.com");
    element.remove();
  });

  it("signs out without a refusal on a page that is not served over http", async () => {
    const base = document.createElement("base");
    base.href = "capacitor://localhost/";
    document.head.appendChild(base);
    try {
      const element = mount();
      await flush(element);

      activate(shadowQuery(element, "zl-button"));

      await expect
        .poll(() => {
          return element.shadowRoot?.querySelector("zl-button") ?? null;
        })
        .toBeNull();
    } finally {
      base.remove();
    }
  });

  it("renders no card once its own Sign out succeeds", async () => {
    const element = mount();
    await flush(element);

    activate(shadowQuery(element, "zl-button"));

    await expect
      .poll(() => {
        return element.shadowRoot?.querySelector("zl-button") ?? null;
      })
      .toBeNull();
  });

  it.each([
    { found: "a session to end", status: 204 },
    { found: "no session left to end", status: 401 },
  ])(
    "drops the identity in place once a sign-out elsewhere on the page finds $found",
    async ({ status }) => {
      const element = mount();
      await flush(element);

      revokeStatus = status;
      await Session.of({ projectId: "test", proxyPath: API_BASE }).signOut();
      await flush(element);

      expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
    },
  );

  it("keeps the user once a sign-out of another project succeeds", async () => {
    const element = mount();
    await flush(element);

    await Session.of({ projectId: "other", proxyPath: API_BASE }).signOut();
    await flush(element);

    expect(element.shadowRoot?.querySelector(".identity")).not.toBeNull();
  });

  it("drops the heading once another tab signs out", async () => {
    const element = mount();
    await flush(element);

    sessionStatus = 401;
    document.dispatchEvent(new CustomEvent(ZITADEL_SESSION_CHANGED_EVENT));
    await flush(element);

    expect(element.shadowRoot?.querySelector(".title")).toBeNull();
  });

  it("shows the identity once another tab signs the visitor in", async ({ otherTab }) => {
    sessionStatus = 401;
    const element = mount();
    await flush(element);

    sessionStatus = 200;
    otherTab.post({ change: "signed-in" });

    await expect
      .poll(() => element.shadowRoot?.querySelector(".identity")?.textContent?.trim())
      .toBe("alice@acme.com");
  });

  it("reads the session again when attached after a read finished while it was detached", async ({
    heldRead,
  }) => {
    const element = mount();
    await element.updateComplete;
    element.remove();
    heldRead.release();
    await flush(element);

    currentEmail = "dave@acme.com";
    host.appendChild(element);
    await flush(element);

    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe(
      "dave@acme.com",
    );
  });

  it("asks for the session in its own project", async () => {
    const element = mount();
    await flush(element);
    expect(projectOf(getLog[0] ?? "")).toBe("test");
  });

  it("shows the signed-out message in place of the heading and the button", async () => {
    server.use(
      http.get(`${API_BASE}/api/v1/sessions/me`, () => {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "Missing or invalid session token." },
          { status: 401 },
        );
      }),
    );
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector('[role="status"]')?.textContent?.trim()).toBe(
      "You are not signed in.",
    );
    expect(element.shadowRoot?.querySelector(".title")).toBeNull();
    expect(element.shadowRoot?.querySelector("zl-button")).toBeNull();
  });

  it("forgets the identity after Sign out, in the status region that was already there", async () => {
    const element = mount();
    await flush(element);
    const status = shadowQuery<HTMLElement>(element, '[role="status"]');
    expect(status.textContent?.trim()).toBe("");

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;

    expect(status.isConnected).toBe(true);
    expect(status.textContent?.trim()).toBe("You are not signed in.");
    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
    expect(element.shadowRoot?.querySelector("zl-button")).toBeNull();
  });

  // One host's cookie reaches every app on it, so the session it holds may be
  // another project's: the server refuses it, or an older one answers for it.
  it.each([
    ["the server refuses it", () => (sessionStatus = 403)],
    ["an older server answers for it", () => (currentProjectId = "other")],
  ])("omits the identity of another project's session when %s", async (_label, arrange) => {
    arrange();
    const element = mount();
    await flush(element);
    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
    expect(element.shadowRoot?.querySelector("zl-button")).toBeNull();
  });

  it("suppress-header visually hides the heading but keeps it accessible", async () => {
    currentEmail = "alice@acme.com";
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
    currentEmail = "alice@acme.com";
    const element = mount();
    await flush(element);
    expect(element.suppressHeader).toBe(false);
    expect(shadowQuery<HTMLElement>(element, ".title").classList.contains("sr-only")).toBe(false);
    expect(shadowQuery<HTMLElement>(element, ".identity").getAttribute("slot")).toBe("header");
  });

  it("shows the heading and the sign-out label in the language of lang", async () => {
    const element = mount('<zitadel-session lang="de"></zitadel-session>');
    await flush(element);
    await vi.waitFor(() => {
      expect(shadowQuery<HTMLElement>(element, ".title").textContent?.trim()).toBe(
        "Angemeldet als",
      );
    });
    const out = shadowQuery<HTMLElement>(
      element,
      'zl-button[data-testid="zitadel-session-logout"]',
    );
    expect(out.getAttribute("label")).toBe("Abmelden");
  });

  it("shows the sign-out failure in the language of lang", async () => {
    server.use(http.delete(`${API_BASE}/api/v1/sessions/me`, () => HttpResponse.error()));
    const element = mount('<zitadel-session lang="de"></zitadel-session>');
    await flush(element);

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));

    await vi.waitFor(() => {
      expect(shadowQuery<HTMLElement>(element, ".error").textContent?.trim()).toBe(
        "Abmelden fehlgeschlagen. Bitte versuche es erneut.",
      );
    });
  });

  it("keeps an explicit heading over the translation", async () => {
    const element = mount('<zitadel-session lang="de" heading="Willkommen"></zitadel-session>');
    await flush(element);
    expect(shadowQuery<HTMLElement>(element, ".title").textContent?.trim()).toBe("Willkommen");
  });

  it("takes the sign-out label from locales", async () => {
    const element = mount();
    element.locales = { en: { "signed-in.logout": "Leave" } };
    await flush(element);
    await vi.waitFor(() => {
      const out = shadowQuery<HTMLElement>(
        element,
        'zl-button[data-testid="zitadel-session-logout"]',
      );
      expect(out.getAttribute("label")).toBe("Leave");
    });
  });

  it("renders a single primary Sign out action", async () => {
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
    const element = mount();
    await flush(element);

    const events: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (e) => events.push(e as CustomEvent));

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 16));
    await element.updateComplete;

    expect(deleteLog).toHaveLength(1);
    expect(deleteLog[0]?.method).toBe("DELETE");
    expect(deleteLog[0]?.url).toBe(`${API_BASE}/api/v1/projects/test/sessions/me`);
    expect(deleteLog[0]?.credentials).toBe("include");
    expect(deleteLog[0]?.csrf).toBe(CSRF_TOKEN);
    expect(events).toHaveLength(1);
    expect(events[0]?.detail).toMatchObject({ display: "", identifier: "alice@acme.com" });
  });

  it("tells the other tabs once the session is revoked", async ({ otherTab }) => {
    const element = mount();
    await flush(element);

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));

    await expect.poll(() => otherTab.heard).toEqual([{ change: "signed-out" }]);
  });

  it("drops the identity once Sign out succeeds without a post-sign-out-url", async () => {
    const element = mount();
    await flush(element);
    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe(
      "alice@acme.com",
    );

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));

    await expect.poll(() => element.shadowRoot?.querySelector(".identity")).toBeNull();
  });

  it.each(["#signed-out", "#", "javascript:void 0"])(
    "drops the identity once Sign out succeeds and the page stays for %s",
    async (target) => {
      const element = mount(`<zitadel-session post-sign-out-url="${target}"></zitadel-session>`);
      await flush(element);
      expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe(
        "alice@acme.com",
      );

      activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));

      await expect.poll(() => element.shadowRoot?.querySelector(".identity")).toBeNull();
    },
  );

  it("tells the other tabs nothing when the session belongs to another project", async ({
    otherTab,
  }) => {
    sessionStatus = 403;
    revokeStatus = 403;
    const element = mount();
    await flush(element);
    const signedOut = new Promise((resolve) => {
      element.addEventListener("zitadel-signout", resolve, { once: true });
    });

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await signedOut;
    await otherTab.caughtUp();

    expect(otherTab.heard).toEqual([]);
  });

  it("tells the other tabs nothing when the sign-out fails", async ({ otherTab }) => {
    revokeStatus = 500;
    const element = mount();
    await flush(element);

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await flush(element);
    await otherTab.caughtUp();

    expect(otherTab.heard).toEqual([]);
    expect(shadowQuery<HTMLElement>(element, ".error").textContent?.trim()).toBe(
      "Sign-out failed. Please try again.",
    );
  });

  it("keeps showing the user once a sign-out fails", async ({ heldRead }) => {
    revokeStatus = 500;
    const element = mount();
    await element.updateComplete;

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await flush(element);
    heldRead.release();
    await flush(element);

    expect(shadowQuery<HTMLElement>(element, ".identity").textContent?.trim()).toBe(
      "alice@acme.com",
    );
  });

  it("keeps the sign-out error once a read that began before it answers", async ({ heldRead }) => {
    revokeStatus = 500;
    const element = mount();
    await element.updateComplete;

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await flush(element);
    heldRead.release();
    await flush(element);

    expect(shadowQuery<HTMLElement>(element, ".error").textContent).toContain("Sign-out failed");
  });

  it("drops the answer of a read that began before the sign-out", async ({ heldRead }) => {
    const element = mount();
    await element.updateComplete;

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await flush(element);
    heldRead.release();
    await flush(element);

    expect(element.shadowRoot?.querySelector(".identity")).toBeNull();
  });

  it.each([
    ["javascript:alert(1)", false],
    ["data:text/html,x", false],
    ["//evil.example/login", true],
    ["/home", true],
    ["https://app.test/login", true],
  ])("checks the scheme of post-sign-out-url %s before navigating", async (url, allowed) => {
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = url;
    await flush(element);

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;

    expect(loc.current).toBe(allowed ? url : "");
    expect(element.shadowRoot?.querySelector(".error")?.textContent ?? null).toBe(
      allowed ? null : "Refused to navigate: the target URL must use http or https.",
    );
  });

  // The token read names the project too, so a session of another project is
  // refused before any revoke is sent: that session stays, and sign-out
  // completes.
  it("sends no revoke when the token read finds another project's session", async () => {
    csrfStatus = 403;
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);

    const events: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (e) => events.push(e as CustomEvent));

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;

    expect(deleteLog).toHaveLength(0);
    expect(events).toHaveLength(1);
    expect(element.shadowRoot?.querySelector(".error")).toBeNull();
    expect(loc.current).toBe("https://app.test/login");
  });

  // On a shared host the cookie may hold another project's session (the
  // Console's, on localhost) since the identity read (the Console signed in, in
  // another tab). Signing out of this
  // app sends the revoke in its own project, which the server refuses: that
  // session stays, and sign-out completes.
  it("leaves another project's session alone on Sign out when the cookie changed", async () => {
    revokeStatus = 403;
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);

    const events: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (e) => events.push(e as CustomEvent));

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;

    expect(deleteLog).toHaveLength(1);
    expect(projectOf(deleteLog[0]?.url ?? "")).toBe("test");
    expect(events).toHaveLength(1);
    expect(element.shadowRoot?.querySelector(".error")).toBeNull();
    expect(loc.current).toBe("https://app.test/login");
  });

  // The reverse: the page loaded while the cookie held another project's
  // session, and the app was signed in since (in another tab). Sign out ends
  // the app's session.
  it("signs out of this app's session when the cookie held another project's at load", async () => {
    sessionStatus = 403;
    const element = mount();
    await flush(element);

    const events: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (e) => events.push(e as CustomEvent));

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 16));
    await element.updateComplete;

    expect(deleteLog).toHaveLength(1);
    expect(projectOf(deleteLog[0]?.url ?? "")).toBe("test");
    expect(events).toHaveLength(1);
  });

  // A session that ended elsewhere (signed out in another tab, or expired) is
  // refused as no session at all: there is nothing left to sign out of.
  it("completes Sign out when the session is already gone", async () => {
    revokeStatus = 401;
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);

    const events: CustomEvent[] = [];
    element.addEventListener("zitadel-signout", (e) => events.push(e as CustomEvent));

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;

    expect(deleteLog).toHaveLength(1);
    expect(events).toHaveLength(1);
    expect(element.shadowRoot?.querySelector(".error")).toBeNull();
    expect(loc.current).toBe("https://app.test/login");
  });

  it("navigates to post-sign-out-url after a successful revoke", async () => {
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 32));

    expect(deleteLog).toHaveLength(1);
    expect(loc.current).toBe("https://app.test/login");
  });

  it("does not navigate to post-sign-out-url when removed before the sign-out answers", async () => {
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);
    const signedOut = new Promise((resolve) => {
      document.addEventListener("zitadel-signout", resolve, { once: true });
    });

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    element.remove();
    await signedOut;
    await flush(element);

    expect(deleteLog).toHaveLength(1);
    expect(loc.current).toBe("");
  });

  it("still navigates to post-sign-out-url when a zitadel-signout listener removes the widget", async () => {
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);
    element.addEventListener("zitadel-signout", () => {
      element.remove();
    });

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));

    await vi.waitFor(() => expect(loc.current).toBe("https://app.test/login"));
  });

  it("signs out using project-id / proxy-path attributes with no global config", async () => {
    _resetConfigForTesting();
    try {
      const element = mount(
        `<zitadel-session project-id="test" proxy-path="${API_BASE}"></zitadel-session>`,
      );
      await flush(element);
      activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
      await new Promise((resolve) => setTimeout(resolve, 32));

      expect(deleteLog).toHaveLength(1);
      expect(deleteLog[0]?.url).toBe(`${API_BASE}/api/v1/projects/test/sessions/me`);
      expect(deleteLog[0]?.credentials).toBe("include");
    } finally {
      configureZitadel({ proxyPath: API_BASE, projectId: "test" });
    }
  });

  it("surfaces a network error inline without redirecting", async () => {
    const loc = stubLocation();
    const element = mount();
    element.postSignOutUrl = "https://app.test/login";
    await flush(element);
    server.use(
      http.delete(`${API_BASE}/api/v1/projects/:project_id/sessions/me`, () =>
        HttpResponse.error(),
      ),
    );

    activate(shadowQuery(element, 'zl-button[data-testid="zitadel-session-logout"]'));
    await new Promise((resolve) => setTimeout(resolve, 32));
    await element.updateComplete;

    expect(shadowQuery<HTMLElement>(element, ".error").textContent?.trim()).toBe(
      "Sign-out failed. Please try again.",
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
