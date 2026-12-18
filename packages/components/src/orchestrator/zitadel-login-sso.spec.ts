import {
  applySsoProviders,
  clearBranding,
  clearSsoProviders,
  setupMockHandlers,
  type MockHandle,
} from "@zitadel/api-mock";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import type { ZlSsoProviders } from "../atoms/zl-sso-providers.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * The provider journey end to end through the orchestrator: the step offers
 * providers, choosing one submits the reserved `sso` action with the
 * connection id, and the browser is handed to the provider's authorize URL.
 *
 * Driven by the shared mock rather than bespoke handlers, so the request the
 * orchestrator actually sends is validated against the generated client.
 */
// The SDK proxy on the page's own origin, the only setup external sign-in
// supports: the provider returns to `/__nextgen/idp/callback` there, and the
// engine binds the `return_target` to the request origin. Node's fetch sends no
// `Origin` header, so the request host stands in for it, as on the engine.
const API_BASE = `${window.location.origin}/__nextgen`;

/** A request as `METHOD /path`, the path relative to the proxy. */
function apiCall(request: Request): string {
  return `${request.method} ${request.url.slice(API_BASE.length).split("?")[0]}`;
}

const GOOGLE = { id: "google", name: "Google", template: "google" };
const ACME = { id: "acme-sso", name: "Acme SSO", template: "oidc-generic" };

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
  applySsoProviders([GOOGLE, ACME]);
});

afterEach(() => {
  clearSsoProviders();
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

  it("submits the reserved sso action with the chosen connection id", async () => {
    const element = await mountLogin();
    const atom = providerAtom(element);
    await atom.updateComplete;

    await withStubbedNavigation(async () => {
      atom.shadowRoot
        ?.querySelectorAll("zl-button")[0]
        ?.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }));
      await waitFor(() =>
        mock.getCaptured().some((entry) => entry.kind === "submitFlowStep") ? true : null,
      );
    });

    const submits = mock
      .getCaptured()
      .filter(
        (entry): entry is Extract<typeof entry, { kind: "submitFlowStep" }> =>
          entry.kind === "submitFlowStep",
      );
    expect(submits).toHaveLength(1);
    expect(submits[0]?.body.action).toBe("sso");
    expect(submits[0]?.body.sso_provider_id).toBe(GOOGLE.id);
  });

  it("sends the page URL with this flow's id as the return target", async () => {
    const { href } = window.location;
    window.history.replaceState(null, "", "/login?tab=sso#top");
    try {
      const element = await mountLogin();
      const atom = providerAtom(element);
      await atom.updateComplete;

      await withStubbedNavigation(async () => {
        atom.shadowRoot
          ?.querySelectorAll("zl-button")[0]
          ?.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }));
        await waitFor(() =>
          mock.getCaptured().some((entry) => entry.kind === "submitFlowStep") ? true : null,
        );
      });

      const submit = mock
        .getCaptured()
        .find(
          (entry): entry is Extract<typeof entry, { kind: "submitFlowStep" }> =>
            entry.kind === "submitFlowStep",
        );
      const target = new URL(submit?.body.return_target ?? "");
      expect(target.searchParams.get("flow")).toBe(submit?.flowId);
      expect(target.origin + target.pathname).toBe(`${window.location.origin}/login`);
      expect(target.searchParams.get("tab")).toBe("sso");
      expect(target.hash).toBe("#top");
    } finally {
      window.history.replaceState(null, "", href);
    }
  });

  it("hands the browser to the provider's authorize URL", async () => {
    const element = await mountLogin();
    const atom = providerAtom(element);
    await atom.updateComplete;

    const navigations = await withStubbedNavigation(async () => {
      atom.shadowRoot
        ?.querySelectorAll("zl-button")[0]
        ?.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }));
      await new Promise((resolve) => setTimeout(resolve, 200));
    });

    expect(navigations).toEqual(["https://idp.mock.invalid/authorize"]);
  });

  it("does not leave for the provider when removed before the provider answers", async () => {
    const element = await mountLogin();
    const atom = providerAtom(element);
    await atom.updateComplete;
    const redirects: CustomEvent[] = [];
    element.addEventListener("zitadel-flow-redirect", (e) => redirects.push(e as CustomEvent));
    const stepped = new Promise((resolve) => {
      element.addEventListener("zitadel-flow-step", resolve, { once: true });
    });

    const navigations = await withStubbedNavigation(async () => {
      atom.shadowRoot
        ?.querySelectorAll("zl-button")[0]
        ?.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }));
      element.remove();
      await stepped;
      await new Promise((resolve) => setTimeout(resolve, 200));
    });

    expect(navigations).toEqual([]);
    expect(redirects).toHaveLength(0);
  });

  it("emits zitadel-flow-redirect rather than flow-complete on the way out", async () => {
    // A host listening for completion must not treat leaving for the provider
    // as a finished sign-in: the flow resumes at the callback.
    const element = await mountLogin();
    const atom = providerAtom(element);
    await atom.updateComplete;
    const redirects: CustomEvent[] = [];
    const completes: CustomEvent[] = [];
    element.addEventListener("zitadel-flow-redirect", (e) => redirects.push(e as CustomEvent));
    element.addEventListener("zitadel-flow-complete", (e) => completes.push(e as CustomEvent));

    await withStubbedNavigation(async () => {
      atom.shadowRoot
        ?.querySelectorAll("zl-button")[0]
        ?.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }));
      await waitFor(() => (redirects.length > 0 ? redirects : null));
    });

    expect(redirects[0]?.detail.redirect_url).toBe("https://idp.mock.invalid/authorize");
    expect(completes).toHaveLength(0);
  });

  it("waits for work a zitadel-flow-redirect listener registers before navigating", async () => {
    const element = await mountLogin();
    const atom = providerAtom(element);
    await atom.updateComplete;
    const finish = new AbortController();
    const redirected = vi.fn();
    element.addEventListener("zitadel-flow-redirect", (event) => {
      redirected();
      if (event instanceof CustomEvent) {
        event.detail.waitUntil(
          new Promise((resolve) => finish.signal.addEventListener("abort", resolve)),
        );
      }
    });

    const calls = await withStubbedNavigation(async (assign) => {
      atom.shadowRoot
        ?.querySelectorAll("zl-button")[0]
        ?.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }));
      await vi.waitFor(() => expect(redirected).toHaveBeenCalledOnce());
      await element.updateComplete;
      expect(assign).not.toHaveBeenCalled();

      finish.abort();
      await vi.waitFor(() => expect(assign).toHaveBeenCalledOnce());
    });

    expect(calls).toEqual(["https://idp.mock.invalid/authorize"]);
  });

  it("does not paint the redirect step it is navigating away from", async () => {
    const element = await mountLogin();
    const atom = providerAtom(element);
    await atom.updateComplete;

    await withStubbedNavigation(async () => {
      atom.shadowRoot
        ?.querySelectorAll("zl-button")[0]
        ?.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }));
      await new Promise((resolve) => setTimeout(resolve, 200));
    });

    expect(element.shadowRoot?.querySelector('slot[name="loader"]')).not.toBeNull();
  });

  it("still completes a terminal redirect rather than treating it as a provider hop", async () => {
    // The engine copies the relying party's redirect_uri onto `redirect_url`
    // when a sign-in completes, so a terminal step carries the same field a
    // provider hop does. Reading only that field made every OIDC/SAML
    // sign-in emit flow-redirect and stop calling the host back.
    clearSsoProviders();
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    const completes: CustomEvent[] = [];
    const redirects: CustomEvent[] = [];
    element.addEventListener("zitadel-flow-complete", (e) => completes.push(e as CustomEvent));
    element.addEventListener("zitadel-flow-redirect", (e) => redirects.push(e as CustomEvent));

    await withStubbedNavigation(async () => {
      // Drive applyResponse directly: the shared mock has no fixture pairing
      // a terminal step with a redirect_url, which is why this escaped.
      (element as unknown as { applyResponse(wire: unknown): void }).applyResponse({
        id: "flow_terminal",
        session_id: "sess",
        session_token: "tok",
        step: {
          name: "done",
          complete: "redirect",
          redirect_url: "https://rp.example.invalid/cb?code=abc",
          fields: [],
          actions: [],
          gates: {},
        },
        redirect_uri: "https://rp.example.invalid/cb?code=abc",
      });
      await waitFor(() => (completes.length > 0 ? completes : null));
    });

    expect(completes).toHaveLength(1);
    expect(completes[0]?.detail.behavior).toBe("redirect");
    expect(redirects).toHaveLength(0);
  });

  describe("the navigation scheme check", () => {
    /** Apply a wire response whose step carries `url` and report what the page did. */
    async function navigateWith(
      kind: "provider" | "terminal",
      url: string,
    ): Promise<{ navigations: string[]; errors: string[] }> {
      clearSsoProviders();
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
      const errors: string[] = [];
      element.addEventListener("zitadel-flow-error", (e) =>
        errors.push((e as CustomEvent).detail.message),
      );
      const navigations = await withStubbedNavigation(async () => {
        await (element as unknown as { applyResponse(wire: unknown): Promise<void> }).applyResponse(
          {
            id: "flow_nav",
            session_id: "sess",
            session_token: "tok",
            step:
              kind === "provider"
                ? { name: "idp", redirect_url: url, fields: [], actions: [], gates: {} }
                : {
                    name: "done",
                    complete: "redirect",
                    redirect_url: url,
                    fields: [],
                    actions: [],
                    gates: {},
                  },
            ...(kind === "terminal" ? { redirect_uri: url } : {}),
          },
        );
        await new Promise((resolve) => setTimeout(resolve, 50));
      });
      return { navigations, errors };
    }

    it.each([
      ["provider", "javascript:alert(1)"],
      ["provider", "data:text/html,x"],
      ["terminal", "javascript:alert(1)"],
      ["terminal", "data:text/html,x"],
    ] as const)("refuses a %s target of %s and reports it", async (kind, url) => {
      const { navigations, errors } = await navigateWith(kind, url);

      expect(navigations).toEqual([]);
      expect(errors).toEqual(["Refused to navigate: the target URL must use http or https."]);
    });

    it.each([
      ["provider", "//evil.example/cb"],
      ["provider", "/home"],
      ["provider", "https://rp.example.invalid/cb"],
      ["terminal", "//evil.example/cb"],
      ["terminal", "/home"],
      ["terminal", "https://rp.example.invalid/cb"],
    ] as const)("allows a %s target of %s", async (kind, url) => {
      const { navigations, errors } = await navigateWith(kind, url);

      expect(navigations).toEqual([url]);
      expect(errors).toEqual([]);
    });
  });

  /**
   * The whole round trip against the mock, the way the engine runs it: the
   * provider button assigns `redirect_url`, the provider sends the browser to
   * the callback route, the callback answers `303` to the `return_target` the
   * submission carried, and the fresh page load resumes with `GET /flows/{flow_id}`.
   * Only the provider itself is missing, so the test makes its redirect.
   */
  describe("the provider round trip", () => {
    /** Choose the first provider and return where the page was sent and asked to come back to. */
    async function leaveForProvider(): Promise<{ redirectUrl: string; returnTarget: string }> {
      const element = await mountLogin();
      const atom = providerAtom(element);
      await atom.updateComplete;
      const navigations = await withStubbedNavigation(async () => {
        atom.shadowRoot
          ?.querySelectorAll("zl-button")[0]
          ?.dispatchEvent(new MouseEvent("click", { bubbles: true, composed: true }));
        // The loader paints after the navigation, so the redirect has happened.
        await waitFor(() =>
          element.shadowRoot?.querySelector('slot[name="loader"]') ? true : null,
        );
      });
      element.remove();
      const submit = mock
        .getCaptured()
        .find(
          (entry): entry is Extract<typeof entry, { kind: "submitFlowStep" }> =>
            entry.kind === "submitFlowStep",
        );
      return { redirectUrl: navigations[0] ?? "", returnTarget: submit?.body.return_target ?? "" };
    }

    /** The provider redirecting to the callback; answers where the callback sends the browser. */
    async function provider(query: Record<string, string>): Promise<string> {
      const res = await fetch(`${API_BASE}/idp/callback?${new URLSearchParams(query)}`, {
        redirect: "manual",
      });
      expect(res.status).toBe(303);
      return res.headers.get("location") ?? "";
    }

    it("comes back through the callback and resumes onto the next step", async () => {
      const { redirectUrl, returnTarget } = await leaveForProvider();
      expect(redirectUrl).toBe("https://idp.mock.invalid/authorize");

      const location = await provider({ state: "s", code: "c", email: "ada@example.test" });
      expect(location).toBe(returnTarget);

      // A fresh page load: a widget that ignored `?flow=` would start a new
      // flow and leave the user on a blank sign-in screen.
      const { element, seen } = await landOn(location, 'zl-field[name="given_name"]');
      expect(seen).toContain("GET /api/v1/projects/demo-project/flows/flow_mock");
      expect(seen).not.toContain("POST /api/v1/projects/demo-project/flows");
      expect(element.shadowRoot?.querySelector('zl-field[name="given_name"]')).not.toBeNull();
    });

    it.each([
      ["access_denied", "Sign-in cancelled"],
      ["server_error", "Sign-in failed"],
    ])("shows the localised error on the step it started from after %s", async (error, title) => {
      const { returnTarget } = await leaveForProvider();

      const location = await provider({ state: "s", error });
      expect(location).toBe(returnTarget);

      const { element } = await landOn(location, "zl-alert");
      const alert = element.shadowRoot?.querySelector("zl-alert");
      expect(alert?.getAttribute("heading")).toBe(title);
      // Back on the identifier, not stranded on the redirect step.
      expect(element.shadowRoot?.querySelector('zl-field[name="email"]')).not.toBeNull();
    });
  });

  describe("a flow that names the provider to start (Continue with Claude)", () => {
    /** The mock's own start response, with the server's `sso_hint` added. */
    async function hintedStart(hint: string): Promise<void> {
      const res = await fetch(`${API_BASE}/api/v1/projects/demo-project/flows`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ purpose: "login" }),
      });
      const base = (await res.json()) as { step: Record<string, unknown> };
      server.use(
        http.post(
          "*/flows",
          () =>
            HttpResponse.json({ ...base, step: { ...base.step, sso_hint: hint } }, { status: 201 }),
          { once: true },
        ),
      );
    }

    /** Mount on `location`, with navigation stubbed, and wait a little for a submit. */
    async function mountOn(
      location: string,
    ): Promise<{ submits: unknown[]; navigations: string[] }> {
      const original = window.location.href;
      window.history.replaceState({}, "", location);
      try {
        const navigations = await withStubbedNavigation(async () => {
          const element = document.createElement("zitadel-login") as ZitadelLogin;
          element.purpose = "login";
          element.project = testProject;
          host.appendChild(element);
          // A started sign-in shows the loader, not the buttons.
          await waitFor(
            () =>
              element.shadowRoot?.querySelector("zl-sso-providers") ??
              mock.getCaptured().find((entry) => entry.kind === "submitFlowStep"),
          );
          await new Promise((resolve) => setTimeout(resolve, 200));
        });
        const submits = mock.getCaptured().filter((entry) => entry.kind === "submitFlowStep");
        return { submits, navigations };
      } finally {
        window.history.replaceState({}, "", original);
      }
    }

    afterEach(() => {
      window.sessionStorage.clear();
    });

    it("starts that provider's sign-in without a click", async () => {
      await hintedStart(ACME.id);

      const { submits, navigations } = await mountOn("/login?auth_request=authreq_hint");

      expect(submits).toHaveLength(1);
      expect(submits[0]).toMatchObject({ body: { action: "sso", sso_provider_id: ACME.id } });
      expect(navigations).toEqual(["https://idp.mock.invalid/authorize"]);
    });

    it("starts it once per authorization request, so a person who comes back can choose", async () => {
      await hintedStart(ACME.id);
      await mountOn("/login?auth_request=authreq_once");
      host.replaceChildren();
      mock.reset();
      await hintedStart(ACME.id);

      const { submits } = await mountOn("/login?auth_request=authreq_once");

      expect(submits).toHaveLength(0);
    });

    it("ignores a hint without an authorization request", async () => {
      await hintedStart(ACME.id);

      const { submits } = await mountOn("/login");

      expect(submits).toHaveLength(0);
    });

    it("ignores a hint naming a provider the step does not offer", async () => {
      await hintedStart("claude");

      const { submits } = await mountOn("/login?auth_request=authreq_other");

      expect(submits).toHaveLength(0);
    });
  });

  describe("when the server answers flow.sso_user_schema_mismatch", () => {
    it("starts a fresh flow whose notice does not ask the visitor to start again", async () => {
      server.use(
        http.get(
          "*/flows/:id",
          () =>
            HttpResponse.json(
              {
                code: "flow.sso_user_schema_mismatch",
                message: "the linked account cannot sign in through this flow",
              },
              { status: 409 },
            ),
          { once: true },
        ),
      );

      const { element } = await landOn("/login?keep=1&flow=flow_stale#top", "zl-field, zl-alert");
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      const text = element.shadowRoot?.textContent ?? "";
      expect(text).toContain("This account can't sign in with this provider.");
      expect(text).not.toContain("Please start again");
    });
  });

  describe("when the server answers flow.restart_required", () => {
    const restartRequired = () =>
      HttpResponse.json(
        { code: "flow.restart_required", message: "the flow must be restarted" },
        { status: 409 },
      );

    const resumeStale = () => landOn("/login?keep=1&flow=flow_stale#top", "zl-field, zl-alert");

    it("starts a fresh flow and tells the user why", async () => {
      server.use(http.get("*/flows/:id", restartRequired, { once: true }));

      const { element, seen, url } = await resumeStale();
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      expect(seen.filter((r) => r === "POST /api/v1/projects/demo-project/flows")).toHaveLength(1);
      // A reload must not resume the refused flow again.
      expect(url).toBe("?keep=1#top");
      expect(element.shadowRoot?.textContent).toContain(
        "Your sign-in could not be continued. Please start again.",
      );
    });

    it("restarts only once when the fresh flow is refused too", async () => {
      server.use(http.get("*/flows/:id", restartRequired), http.post("*/flows", restartRequired));

      const { element, seen } = await resumeStale();
      await new Promise((resolve) => setTimeout(resolve, 100));

      expect(seen.filter((r) => r === "POST /api/v1/projects/demo-project/flows")).toHaveLength(1);
      expect(element.shadowRoot?.querySelector("zl-alert")).not.toBeNull();
    });

    it("does not carry typed values into the replacement flow", async () => {
      const element = await mountLogin();
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
      const submitted: Array<Record<string, unknown>> = [];
      const record = async ({ request }: { request: Request }) => {
        if (request.method === "POST" && new URL(request.url).pathname.endsWith("/submit")) {
          const body = (await request.clone().json()) as { fields?: Record<string, unknown> };
          submitted.push(body.fields ?? {});
        }
      };
      server.events.on("request:start", record);
      try {
        // The typed value is refused together with its flow.
        server.use(http.post("*/flows/:id/submit", restartRequired, { once: true }));
        element.shadowRoot?.dispatchEvent(
          new CustomEvent("zl-input", {
            bubbles: true,
            composed: true,
            detail: { name: "email", value: "typed@example.test" },
          }),
        );
        element.shadowRoot?.dispatchEvent(
          new CustomEvent("zl-submit", {
            bubbles: true,
            composed: true,
            detail: { action: "submit" },
          }),
        );
        await waitFor(() =>
          element.shadowRoot?.textContent?.includes("Your sign-in could not be continued")
            ? true
            : null,
        );
        await element.updateComplete;

        element.shadowRoot?.dispatchEvent(
          new CustomEvent("zl-submit", {
            bubbles: true,
            composed: true,
            detail: { action: "submit" },
          }),
        );
        await waitFor(() => (submitted.length >= 2 ? true : null));
      } finally {
        server.events.removeListener("request:start", record);
      }

      expect(submitted[0]?.email).toBe("typed@example.test");
      expect(submitted[1]?.email).not.toBe("typed@example.test");
    });
  });

  it("starts a fresh flow and tells the user why when a submit answers flow.cookie_expired", async () => {
    const element = await mountLogin();
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
    server.use(
      http.post(
        "*/flows/:id/submit",
        () =>
          HttpResponse.json(
            { code: "flow.cookie_expired", message: "the flow cookie expired" },
            { status: 401 },
          ),
        { once: true },
      ),
    );

    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );

    await waitFor(() =>
      element.shadowRoot?.textContent?.includes("Your sign-in could not be continued")
        ? true
        : null,
    );

    expect(element.shadowRoot?.textContent).toContain(
      "Your sign-in could not be continued. Please start again.",
    );
  });

  it("asks the user to reload instead of starting a fresh flow when a submit answers flow.cookie_invalid", async () => {
    const element = await mountLogin();
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
    server.use(
      http.post("*/flows/:id/submit", () =>
        HttpResponse.json(
          { code: "flow.cookie_invalid", message: "the flow cookie is missing" },
          { status: 401 },
        ),
      ),
    );

    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );

    await waitFor(() =>
      element.shadowRoot?.textContent?.includes("did not send its sign-in cookie") ? true : null,
    );

    expect(element.shadowRoot?.querySelector("zl-field")).toBeNull();
  });

  // What the server answers when the browser holds no cookie for the flow.
  const notFound = { code: "flow.not_found", message: "flow not found" };

  it.each([
    { source: "the URL", status: 404, body: notFound, mount: (el: ZitadelLogin) => el },
    { source: "the URL", status: 410, body: notFound, mount: (el: ZitadelLogin) => el },
    {
      source: "resume-flow-id",
      status: 404,
      body: notFound,
      mount: (el: ZitadelLogin) => {
        el.resumeFlowId = "flow_stale";
        return el;
      },
    },
  ])(
    "starts over when the flow from $source answers $status",
    async ({ source, status, body, mount }) => {
      // The cookie window can close during the external sign-in, and a flow
      // can finish in another tab. The handle then names nothing, and a page
      // stuck on a startup error has no way forward.
      const seen: string[] = [];
      const record = ({ request }: { request: Request }) => {
        seen.push(apiCall(request));
      };
      server.events.on("request:start", record);
      server.use(http.get("*/flows/:id", () => HttpResponse.json(body, { status })));
      const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
      const original = window.location.href;
      if (source === "the URL") window.history.replaceState({}, "", "/login?flow=flow_stale");

      let warned: string[];
      try {
        const element = mount(document.createElement("zitadel-login") as ZitadelLogin);
        element.purpose = "login";
        element.project = testProject;
        host.appendChild(element);
        await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
      } finally {
        window.history.replaceState({}, "", original);
        server.events.removeListener("request:start", record);
        warned = warn.mock.calls.map((call) => String(call[0]));
        warn.mockRestore();
      }

      expect(seen).toContain("GET /api/v1/projects/demo-project/flows/flow_stale");
      expect(seen).toContain("POST /api/v1/projects/demo-project/flows");
      expect(warned).toEqual([expect.stringContaining("flow_stale")]);
    },
  );

  it("offers no providers when the project has enabled none", async () => {
    clearSsoProviders();
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    expect(element.shadowRoot?.querySelector("zl-sso-providers")).toBeNull();
  });

  it("auto-starts SSO from step.auto_action", async () => {
    // Engine narrowed enrollment to one linked provider and declared auto_action.
    // The orchestrator submits that provider once so return_target is attached.
    let ssoBody: { action?: string; sso_provider_id?: string; return_target?: string } | undefined;
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow_idp_only",
            session_token: "st_idp_only",
            step: {
              name: "password",
              texts: { title_key: "password.title" },
              fields: [],
              actions: [],
              sso_providers: [GOOGLE],
              auto_action: { kind: "sso", provider_id: GOOGLE.id },
              gates: {},
            },
            branding: {},
          },
          { status: 201 },
        ),
      ),
      http.post("*/flows/*/submit", async ({ request }) => {
        ssoBody = (await request.json()) as typeof ssoBody;
        return HttpResponse.json({
          id: "flow_idp_only",
          session_token: "st_idp_only",
          step: {
            name: "sso-redirect",
            texts: { title_key: "sso.redirect.title" },
            fields: [],
            actions: [],
            gates: {},
            redirect_url: "https://idp.mock.invalid/authorize",
          },
          branding: {},
        });
      }),
    );

    const navigations = await withStubbedNavigation(async () => {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      host.appendChild(element);
      await waitFor(() => (ssoBody ? true : null));
      await new Promise((resolve) => setTimeout(resolve, 50));
    });

    expect(ssoBody?.action).toBe("sso");
    expect(ssoBody?.sso_provider_id).toBe(GOOGLE.id);
    expect(ssoBody?.return_target).toContain("flow=flow_idp_only");
    expect(navigations).toEqual(["https://idp.mock.invalid/authorize"]);
  });

  it("does not re-submit auto_action when a 400 echoes the IdP-only step", async () => {
    let submitCount = 0;
    const idpOnlyStep = {
      name: "password",
      texts: { title_key: "password.title" },
      fields: [] as [],
      actions: [] as [],
      sso_providers: [GOOGLE],
      auto_action: { kind: "sso" as const, provider_id: GOOGLE.id },
      gates: {},
      error: "error.sso_unavailable",
    };
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow_idp_loop",
            session_token: "st_idp_loop",
            step: { ...idpOnlyStep, error: undefined },
            branding: {},
          },
          { status: 201 },
        ),
      ),
      http.post("*/flows/*/submit", async () => {
        submitCount += 1;
        return HttpResponse.json(
          {
            id: "flow_idp_loop",
            session_token: "st_idp_loop",
            step: idpOnlyStep,
            branding: {},
          },
          { status: 400 },
        );
      }),
    );

    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    host.appendChild(element);
    await waitFor(() => (submitCount >= 1 ? true : null));
    await new Promise((resolve) => setTimeout(resolve, 100));
    await element.updateComplete;

    expect(submitCount).toBe(1);
  });

  it("does not sniff IdP-only shape without auto_action", async () => {
    let submitCount = 0;
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow_idp_no_auto",
            session_token: "st_idp_no_auto",
            step: {
              name: "password",
              texts: { title_key: "password.title" },
              fields: [],
              actions: [],
              sso_providers: [GOOGLE],
              gates: {},
            },
            branding: {},
          },
          { status: 201 },
        ),
      ),
      http.post("*/flows/*/submit", async () => {
        submitCount += 1;
        return HttpResponse.json({
          id: "flow_idp_no_auto",
          session_token: "st_idp_no_auto",
          step: {
            name: "sso-redirect",
            texts: { title_key: "sso.redirect.title" },
            fields: [],
            actions: [],
            gates: {},
            redirect_url: "https://idp.mock.invalid/authorize",
          },
          branding: {},
        });
      }),
    );

    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-sso-providers"));
    await new Promise((resolve) => setTimeout(resolve, 80));

    expect(submitCount).toBe(0);
  });
});
