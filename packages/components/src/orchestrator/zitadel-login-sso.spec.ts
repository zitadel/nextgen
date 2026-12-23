import {
  applySignInSettings,
  clearBranding,
  clearSignInSettings,
  setupMockHandlers,
  type CapturedRequest,
  type MockHandle,
} from "@zitadel/api-mock";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import type { CreateSignIn200 } from "@zitadel/api/generated/model";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import type { ZlSsoProviders } from "../atoms/zl-sso-providers.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * Signing in with an identity provider, from the button to the page the
 * provider sends the person back to: the choice names the provider's `slug`
 * and the page to return to, and the browser goes to the provider's own page.
 *
 * Driven by the shared mock rather than bespoke handlers, so the request the
 * login actually sends is typed by the generated client.
 */
// The SDK proxy on the page's own origin, the only setup sign-in with a
// provider supports: the provider returns to `/__nextgen/idp/callback` there,
// and the server takes a `return_to` on the request's origin only. Node's
// fetch sends no `Origin` header, so the request's host stands in for it.
const API_BASE = `${window.location.origin}/__nextgen`;
const CALLS = "/api/v1/projects/demo-project";

/** A request as `METHOD /path`, the path relative to the proxy. */
function apiCall(request: Request): string {
  return `${request.method} ${request.url.slice(API_BASE.length).split("?")[0]}`;
}

const GOOGLE = { slug: "google", name: "Google", template: "google" } as const;
const ACME = { slug: "acme-sso", name: "Acme SSO" } as const;
/** What the mock answers when the person chose Google. */
const GOOGLE_PAGE = /^https:\/\/idp\.mock\.invalid\/authorize\?connection=google&state=/;

let mock: MockHandle = setupMockHandlers();
const server = setupServer(...mock.handlers);

let testProject = configureZitadel({ proxyPath: API_BASE, projectId: "demo-project" });

beforeAll(() => {
  server.listen({ onUnhandledRequest: "error" });
});

beforeEach(() => {
  _resetConfigForTesting();
  testProject = configureZitadel({ proxyPath: API_BASE, projectId: "demo-project" });
  mock = setupMockHandlers();
  mock.reset();
  server.resetHandlers(...mock.handlers);
  clearBranding();
  applySignInSettings({ providers: [GOOGLE, ACME] });
});

afterEach(() => {
  clearSignInSettings();
  server.resetHandlers();
});

afterAll(() => {
  server.close();
});

async function waitFor<T>(probe: () => T | null | undefined, timeout = 10_000): Promise<T> {
  const start = Date.now();
  while (Date.now() - start < timeout) {
    const value = probe();
    if (value) return value;
    await new Promise((resolve) => setTimeout(resolve, 16));
  }
  throw new Error("waitFor timed out");
}

type Choice = Extract<CapturedRequest, { kind: "verifySignIn" }>;

/** The calls that chose a provider. */
function choices(): Choice[] {
  return mock
    .getCaptured()
    .filter((call): call is Choice => call.kind === "verifySignIn" && !!call.body.redirect);
}

describe("<zitadel-login> with identity providers", () => {
  let host: HTMLDivElement;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.remove();
  });

  async function mountLogin(): Promise<ZitadelLogin> {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-sso-providers"));
    return element;
  }

  function providerAtom(element: ZitadelLogin): ZlSsoProviders {
    return element.shadowRoot?.querySelector("zl-sso-providers") as ZlSsoProviders;
  }

  /**
   * Mount on `location` as a fresh page load, recording the requests the
   * widget makes until `ready` renders. `url` is the address it leaves behind.
   */
  async function landOn(
    location: string,
    ready: string,
  ): Promise<{ element: ZitadelLogin; seen: string[]; url: string }> {
    const seen: string[] = [];
    const record = ({ request }: { request: Request }) => {
      seen.push(apiCall(request));
    };
    server.events.on("request:start", record);
    const original = window.location.href;
    const target = new URL(location, original);
    window.history.replaceState({}, "", target.pathname + target.search + target.hash);
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    let url = "";
    try {
      element.purpose = "login";
      element.project = testProject;
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector(ready));
      await element.updateComplete;
      url = window.location.search + window.location.hash;
    } finally {
      window.history.replaceState({}, "", original);
      server.events.removeListener("request:start", record);
    }
    return { element, seen, url };
  }

  function press(target: Element | null | undefined): void {
    target?.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }));
  }

  /** Chooses the first provider, Google. */
  async function chooseGoogle(element: ZitadelLogin): Promise<void> {
    const atom = providerAtom(element);
    await atom.updateComplete;
    press(atom.shadowRoot?.querySelectorAll("zl-button")[0]);
  }

  /** Stub navigation for the duration of `run`, returning the calls made. */
  async function withStubbedNavigation(
    run: (assign: ReturnType<typeof vi.fn>) => Promise<void>,
  ): Promise<string[]> {
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });
    try {
      await run(assign);
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
    }
    return assign.mock.calls.map((call) => String(call[0]));
  }

  it("renders a button for every provider the step offers", async () => {
    const element = await mountLogin();
    const atom = providerAtom(element);
    await atom.updateComplete;

    // Slotted, not the button's `label` attribute — see the atom.
    const labels = Array.from(atom.shadowRoot?.querySelectorAll("zl-button") ?? []).map((b) =>
      b.textContent?.trim(),
    );
    expect(labels).toEqual(["Continue with Google", "Continue with Acme SSO"]);
  });

  it("asks for the page of the provider the person chose, once", async () => {
    const element = await mountLogin();

    await withStubbedNavigation(async () => {
      await chooseGoogle(element);
      await waitFor(() => (choices().length > 0 ? true : null));
    });

    expect(choices()).toHaveLength(1);
    expect(choices()[0]?.body).toEqual({
      redirect: { connection: GOOGLE.slug, return_to: expect.any(String) },
    });
  });

  it("sends the page's own address with this sign-in's id as the one to return to", async () => {
    const { href } = window.location;
    window.history.replaceState(null, "", "/login?tab=sso#top");
    try {
      const element = await mountLogin();

      await withStubbedNavigation(async () => {
        await chooseGoogle(element);
        await waitFor(() => (choices().length > 0 ? true : null));
      });

      const [choice] = choices();
      const target = new URL(choice?.body.redirect?.return_to ?? "");
      expect(target.searchParams.get("sign_in")).toBe(choice?.attemptId);
      expect(target.origin + target.pathname).toBe(`${window.location.origin}/login`);
      expect(target.searchParams.get("tab")).toBe("sso");
      expect(target.searchParams.get("purpose")).toBe("login");
      expect(target.hash).toBe("#top");
    } finally {
      window.history.replaceState(null, "", href);
    }
  });

  it("hands the browser to the provider's page", async () => {
    const element = await mountLogin();

    const navigations = await withStubbedNavigation(async (assign) => {
      await chooseGoogle(element);
      await vi.waitFor(() => expect(assign).toHaveBeenCalled());
    });

    expect(navigations).toEqual([expect.stringMatching(GOOGLE_PAGE)]);
  });

  it("does not leave for the provider when removed before the server answers", async () => {
    const element = await mountLogin();
    const redirects: CustomEvent[] = [];
    element.addEventListener("zitadel-login-redirect", (e) => redirects.push(e as CustomEvent));
    const stepped = new Promise((resolve) => {
      element.addEventListener("zitadel-login-step", resolve, { once: true });
    });

    const navigations = await withStubbedNavigation(async () => {
      await chooseGoogle(element);
      element.remove();
      await stepped;
      await new Promise((resolve) => setTimeout(resolve, 200));
    });

    expect(navigations).toEqual([]);
    expect(redirects).toHaveLength(0);
  });

  it("emits zitadel-login-redirect rather than login-complete on the way out", async () => {
    // A host listening for completion must not treat leaving for the provider
    // as a finished sign-in: it goes on when the person comes back.
    const element = await mountLogin();
    const redirects: CustomEvent[] = [];
    const completes: CustomEvent[] = [];
    element.addEventListener("zitadel-login-redirect", (e) => redirects.push(e as CustomEvent));
    element.addEventListener("zitadel-login-complete", (e) => completes.push(e as CustomEvent));

    await withStubbedNavigation(async () => {
      await chooseGoogle(element);
      await waitFor(() => (redirects.length > 0 ? redirects : null));
    });

    expect(redirects[0]?.detail.redirect_url).toMatch(GOOGLE_PAGE);
    expect(completes).toHaveLength(0);
  });

  it("waits for work a zitadel-login-redirect listener registers before navigating", async () => {
    const element = await mountLogin();
    const finish = new AbortController();
    const redirected = vi.fn();
    element.addEventListener("zitadel-login-redirect", (event) => {
      redirected();
      if (event instanceof CustomEvent) {
        event.detail.waitUntil(
          new Promise((resolve) => finish.signal.addEventListener("abort", resolve)),
        );
      }
    });

    const calls = await withStubbedNavigation(async (assign) => {
      await chooseGoogle(element);
      await vi.waitFor(() => expect(redirected).toHaveBeenCalledOnce());
      await element.updateComplete;
      expect(assign).not.toHaveBeenCalled();

      finish.abort();
      await vi.waitFor(() => expect(assign).toHaveBeenCalledOnce());
    });

    expect(calls).toEqual([expect.stringMatching(GOOGLE_PAGE)]);
  });

  it("keeps the loader up while the browser leaves for the provider", async () => {
    const element = await mountLogin();

    await withStubbedNavigation(async (assign) => {
      await chooseGoogle(element);
      await vi.waitFor(() => expect(assign).toHaveBeenCalled());
      await element.updateComplete;
    });

    expect(element.shadowRoot?.querySelector('slot[name="loader"]')).not.toBeNull();
  });

  /** Answers the first call with a sign-in that is over and belongs to an application. */
  function endWith(redirect_to: string): void {
    const done: CreateSignIn200 = { state: "done", actions: [], redirect_to };
    server.use(http.post("*/sign_ins", () => HttpResponse.json(done), { once: true }));
  }

  /** Answers the choice of a provider with its page at `url`. */
  function sendToProviderAt(url: string): void {
    server.use(
      http.post<{ id: string }>(
        "*/sign_ins/:id/verify",
        ({ params }) =>
          HttpResponse.json<CreateSignIn200>({
            attempt_id: params.id,
            state: "in_progress",
            actions: [{ type: "redirect", connection: GOOGLE, url }],
          }),
        { once: true },
      ),
    );
  }

  it("completes a sign-in that goes back to an application, which is no trip to a provider", async () => {
    // Both send the browser to an address the server named. Only one of them
    // is a finished sign-in a host may act on.
    endWith("https://rp.example.invalid/cb?code=abc");
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject;
    const completes: CustomEvent[] = [];
    const redirects: CustomEvent[] = [];
    element.addEventListener("zitadel-login-complete", (e) => completes.push(e as CustomEvent));
    element.addEventListener("zitadel-login-redirect", (e) => redirects.push(e as CustomEvent));

    const navigations = await withStubbedNavigation(async (assign) => {
      host.appendChild(element);
      await vi.waitFor(() => expect(assign).toHaveBeenCalled());
    });

    expect(navigations).toEqual(["https://rp.example.invalid/cb?code=abc"]);
    expect(completes).toHaveLength(1);
    expect(completes[0]?.detail.behavior).toBe("redirect");
    expect(redirects).toHaveLength(0);
  });

  describe("the navigation scheme check", () => {
    /** Has the server send the browser to `url` and reports what the page did. */
    async function navigateWith(
      kind: "provider" | "application",
      url: string,
    ): Promise<{ navigations: string[]; errors: string[] }> {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.project = testProject;
      const errors: string[] = [];
      element.addEventListener("zitadel-login-error", (e) =>
        errors.push((e as CustomEvent).detail.message),
      );
      if (kind === "application") endWith(url);
      const navigations = await withStubbedNavigation(async (assign) => {
        host.appendChild(element);
        if (kind === "provider") {
          await waitFor(() => element.shadowRoot?.querySelector("zl-sso-providers"));
          sendToProviderAt(url);
          await chooseGoogle(element);
        }
        await waitFor(() => assign.mock.calls.length > 0 || errors.length > 0);
      });
      return { navigations, errors };
    }

    it.each([
      ["provider", "javascript:alert(1)"],
      ["provider", "data:text/html,x"],
      ["application", "javascript:alert(1)"],
      ["application", "data:text/html,x"],
    ] as const)("refuses to send the browser to the %s at %s and says so", async (kind, url) => {
      const { navigations, errors } = await navigateWith(kind, url);

      expect(navigations).toEqual([]);
      expect(errors).toEqual(["Refused to navigate: the target URL must use http or https."]);
    });

    it.each([
      ["provider", "//idp.example/authorize"],
      ["provider", "/home"],
      ["provider", "https://idp.example.invalid/authorize"],
      ["application", "//rp.example/cb"],
      ["application", "/home"],
      ["application", "https://rp.example.invalid/cb"],
    ] as const)("sends the browser to the %s at %s", async (kind, url) => {
      const { navigations, errors } = await navigateWith(kind, url);

      expect(navigations).toEqual([url]);
      expect(errors).toEqual([]);
    });
  });

  /**
   * The whole round trip against the mock, the way the server runs it: the
   * browser goes to the provider's page, the provider sends it to the callback
   * route, the callback answers `303` to the `return_to` the choice carried,
   * and the fresh page load asks where that sign-in stands. Only the provider
   * itself is missing, so the test makes its redirect.
   */
  describe("the provider round trip", () => {
    /** Leave for Google and return the page it is asked to send the browser back to. */
    async function leaveForProvider(before?: (element: ZitadelLogin) => Promise<unknown>) {
      const element = await mountLogin();
      await before?.(element);
      const [page = ""] = await withStubbedNavigation(async (assign) => {
        await chooseGoogle(element);
        await vi.waitFor(() => expect(assign).toHaveBeenCalled());
      });
      element.remove();
      const choice = choices().at(-1);
      return {
        state: new URL(page).searchParams.get("state") ?? "",
        attemptId: choice?.attemptId,
        returnTo: choice?.body.redirect?.return_to ?? "",
      };
    }

    /** The provider redirecting to the callback; answers where the callback sends the browser. */
    async function provider(query: Record<string, string>): Promise<string> {
      const res = await fetch(`${API_BASE}/idp/callback?${new URLSearchParams(query)}`, {
        redirect: "manual",
      });
      expect(res.status).toBe(303);
      return res.headers.get("location") ?? "";
    }

    /** What a sign-up asks for that the provider does not say. */
    const NICKNAME = {
      fields: [
        { name: "email", type: "email", required: true, autocomplete: "username" },
        { name: "nickname", type: "text", required: true },
      ],
    } as const;

    it("comes back through the callback and asks for what is still missing", async () => {
      applySignInSettings({ providers: [GOOGLE, ACME], ...NICKNAME });
      const { state, attemptId, returnTo } = await leaveForProvider();

      const location = await provider({ state, code: "c", email: "ada@example.test" });
      expect(location).toBe(returnTo);

      // A fresh page load: a login that ignored `?sign_in=` would start a new
      // sign-in and leave the person on an empty first screen.
      const { element, seen } = await landOn(location, 'zl-field[name="nickname"]');
      expect(seen).toEqual([`POST ${CALLS}/sign_ins/${attemptId}/verify`]);
      const email = element.shadowRoot?.querySelector('zl-field[name="email"]');
      expect(email?.getAttribute("value")).toBe("ada@example.test");
      expect(email?.hasAttribute("readonly")).toBe(true);
    });

    it.each([
      ["access_denied", "Sign-in cancelled"],
      ["server_error", "Sign-in failed"],
    ])("shows the localised error on the step it started from after %s", async (error, title) => {
      const { state, returnTo } = await leaveForProvider();

      const location = await provider({ state, error });
      expect(location).toBe(returnTo);

      const { element } = await landOn(location, "zl-alert");
      const alert = element.shadowRoot?.querySelector("zl-alert");
      expect(alert?.getAttribute("heading")).toBe(title);
      expect(element.shadowRoot?.querySelector('zl-field[name="email"]')).not.toBeNull();
    });

    it("comes back to the sign-up when the person had switched to it", async () => {
      const { state } = await leaveForProvider(async (element) => {
        press(element.shadowRoot?.querySelector('[data-action="register"]'));
        await waitFor(() => element.shadowRoot?.querySelector('[data-action="sign_in"]'));
      });

      // The page itself still opens on the sign-in (`purpose="login"`).
      const { element } = await landOn(
        await provider({ state, error: "access_denied" }),
        "zl-alert",
      );

      expect(element.shadowRoot?.querySelector(".zl-card-title")?.textContent).toBe(
        "Create your account",
      );
    });
  });

  describe("an application that names the provider to start (Continue with Claude)", () => {
    const request = {
      client: { client_id: "client_1", name: "Acme Reports" },
      redirect_uri: "https://reports.acme.example/callback",
    };

    /** Mount on `location`, with navigation stubbed, and wait a little for a choice. */
    async function mountOn(location: string): Promise<string[]> {
      const original = window.location.href;
      window.history.replaceState({}, "", location);
      try {
        return await withStubbedNavigation(async () => {
          const element = document.createElement("zitadel-login") as ZitadelLogin;
          element.project = testProject;
          host.appendChild(element);
          // A started sign-in shows the loader, not the buttons.
          await waitFor(
            () => element.shadowRoot?.querySelector("zl-sso-providers") ?? choices()[0],
          );
          await new Promise((resolve) => setTimeout(resolve, 200));
        });
      } finally {
        window.history.replaceState({}, "", original);
      }
    }

    afterEach(() => {
      window.sessionStorage.clear();
    });

    it("starts that provider's sign-in without a click", async () => {
      mock.openAuthRequest({ ...request, id: "authreq_hint", connection: ACME.slug });

      const navigations = await mountOn("/login?auth_request=authreq_hint");

      expect(choices().map(({ body }) => body.redirect?.connection)).toEqual([ACME.slug]);
      expect(navigations).toEqual([expect.stringContaining("connection=acme-sso")]);
    });

    it("starts it once per authorization request, so a person who comes back can choose", async () => {
      mock.openAuthRequest({ ...request, id: "authreq_once", connection: ACME.slug });
      await mountOn("/login?auth_request=authreq_once");
      host.replaceChildren();

      await mountOn("/login?auth_request=authreq_once");

      expect(choices()).toHaveLength(1);
    });

    it("ignores a wish without an authorization request", async () => {
      const answer: CreateSignIn200 = {
        attempt_id: "att_1",
        state: "in_progress",
        actions: [{ type: "redirect", connection: ACME }],
        start_with: { connection: ACME.slug },
      };
      server.use(http.post("*/sign_ins", () => HttpResponse.json(answer), { once: true }));

      await mountOn("/login");

      expect(choices()).toHaveLength(0);
    });

    it("ignores a wish for a provider the project does not have", async () => {
      mock.openAuthRequest({ ...request, id: "authreq_other", connection: "claude" });

      await mountOn("/login?auth_request=authreq_other");

      expect(choices()).toHaveLength(0);
    });
  });

  describe("a page that names a sign-in to go on with", () => {
    const RESTART = "Your sign-in could not be continued. Please start again.";
    const opened = `POST ${CALLS}/sign_ins`;
    const resumeStale = () => landOn("/login?keep=1&sign_in=att_stale#top", "zl-field, zl-alert");

    it.each([
      ["att.invalid_state", 409],
      ["flow.restart_required", 409],
    ])("starts anew and says why when it ran out (%s)", async (code, status) => {
      mock.refuseNextSignInCall(status, { code, message: "The sign-in ended." });

      const { element, seen, url } = await resumeStale();
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      expect(seen).toEqual([`POST ${CALLS}/sign_ins/att_stale/verify`, opened]);
      // Loading the page again must not resume the one that ended.
      expect(url).toBe("?keep=1#top");
      expect(element.shadowRoot?.textContent).toContain(RESTART);
    });

    it("says that an account may not use the provider, without asking to start again", async () => {
      mock.refuseNextSignInCall(403, { code: "sign_in.refused", message: "refused" });

      const { element } = await resumeStale();
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      const text = element.shadowRoot?.textContent ?? "";
      expect(text).toContain("This account can't sign in with this provider.");
      expect(text).not.toContain("Please start again");
    });

    it("starts anew only once when the new sign-in is refused too", async () => {
      const refuse = () =>
        HttpResponse.json({ code: "flow.restart_required", message: "ended" }, { status: 409 });
      server.use(http.post("*/sign_ins/:id/verify", refuse), http.post("*/sign_ins", refuse));

      const { element, seen } = await resumeStale();
      await new Promise((resolve) => setTimeout(resolve, 100));

      expect(seen.filter((call) => call === opened)).toHaveLength(1);
      expect(element.shadowRoot?.querySelector("zl-alert")).not.toBeNull();
    });

    // What the server answers for a sign-in this browser holds no cookie for,
    // and for one that somebody finished in another tab.
    it.each([
      { source: "the URL", code: "att.not_found", status: 404 },
      { source: "the URL", code: "att.already_handed_off", status: 409 },
      { source: "resume-attempt-id", code: "att.not_found", status: 404 },
    ])("starts anew quietly when the one from $source is over ($code)", async (stale) => {
      // A page loaded again after the sign-in names one that is done. Stuck
      // on a startup error, it would have no way forward.
      mock.refuseNextSignInCall(stale.status, { code: stale.code, message: "over" });
      const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
      const original = window.location.href;
      if (stale.source === "the URL") {
        window.history.replaceState({}, "", "/login?sign_in=att_stale");
      }
      let warned: string[];
      let text: string;
      try {
        const element = document.createElement("zitadel-login") as ZitadelLogin;
        if (stale.source !== "the URL") element.resumeAttemptId = "att_stale";
        element.project = testProject;
        host.appendChild(element);
        await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
        text = element.shadowRoot?.textContent ?? "";
      } finally {
        window.history.replaceState({}, "", original);
        warned = warn.mock.calls.map((call) => String(call[0]));
        warn.mockRestore();
      }

      expect(mock.getCaptured()).toMatchObject([
        { kind: "verifySignIn", attemptId: "att_stale", body: {} },
        { kind: "createSignIn" },
      ]);
      expect(warned).toEqual([expect.stringContaining("att_stale")]);
      expect(text).not.toContain(RESTART);
    });
  });

  it("offers no providers when the project has none", async () => {
    clearSignInSettings();
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject;
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    expect(element.shadowRoot?.querySelector("zl-sso-providers")).toBeNull();
  });
});
