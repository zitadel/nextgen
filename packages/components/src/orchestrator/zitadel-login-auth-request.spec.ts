import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import type { CreateFlow201 } from "@zitadel/api/generated/model";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import type { ZlField } from "../atoms/zl-field.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * A sign-in that answers an OAuth authorization request: the page was opened
 * by the authorization endpoint with `?auth_request=<handle>`, the server may
 * put a `consent` step before its answer, and the flow ends in a redirect to
 * the client.
 */

const API = "https://flow.test.invalid";
const ANSWER = "https://reports.acme.example/callback?code=the-code&state=s&iss=i";
const REFUSAL = "https://reports.acme.example/callback?error=access_denied&state=s&iss=i";

const consentStep: CreateFlow201["step"] = {
  name: "consent",
  texts: { title_key: "consent.title", description_key: "consent.description" },
  purpose: "login",
  fields: [],
  actions: [
    { name: "accept", kind: "submit", text_key: "consent.action.accept", primary: true },
    { name: "deny", kind: "submit", text_key: "consent.action.deny" },
  ],
  gates: {},
  consent: {
    client: { client_id: "client_1", name: "Acme Reports", redirect_host: "reports.acme.example" },
    resource: "https://zitadel.example/api/v1",
    scopes: [
      { name: "user.read", text_key: "consent.scope.user.read" },
      { name: "project.read", text_key: "consent.scope.project.read" },
    ],
  },
};

const doneStep: CreateFlow201["step"] = {
  name: "done",
  texts: { title_key: "done.title" },
  purpose: "login",
  complete: "redirect",
  fields: [],
  actions: [],
  gates: {},
};

function flow(step: CreateFlow201["step"], rest: Partial<CreateFlow201> = {}): CreateFlow201 {
  return { id: "flow_1", session_id: "sess_1", step, ...rest };
}

const server = setupServer();
const passwordStep: CreateFlow201["step"] = {
  name: "password",
  texts: { title_key: "password.title", description_key: "password.description" },
  purpose: "login",
  fields: [
    {
      name: "x-auth-methods#password",
      type: "password",
      text_key: "password.field.password",
      autocomplete: "current-password",
      required: true,
    },
  ],
  actions: [{ name: "submit", kind: "submit", text_key: "password.action.signin", primary: true }],
  gates: {},
};

/** What reached the server and the browser, in order. */
let calls: string[];
let startBodies: Record<string, unknown>[];
/** The first step the server answers a new flow with. */
let firstResponse: CreateFlow201;
let exchangeStatus: number;
let element: ZitadelLogin;
let assign: ReturnType<typeof vi.fn>;
const realLocation = window.location;

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

beforeEach(() => {
  _resetConfigForTesting();
  calls = [];
  startBodies = [];
  firstResponse = flow(consentStep);
  exchangeStatus = 200;
  server.resetHandlers(
    http.post("*/flows", async ({ request }) => {
      startBodies.push((await request.json()) as Record<string, unknown>);
      calls.push("start");
      return HttpResponse.json(firstResponse, { status: 201 });
    }),
    http.post("*/flows/:flow_id/submit", async ({ request }) => {
      const { action } = (await request.json()) as { action: string };
      calls.push(`submit:${action}`);
      if (action === "deny") {
        return HttpResponse.json(flow(doneStep, { redirect_uri: REFUSAL }));
      }
      // The password step's submit: the server asks for consent next.
      if (action === "submit") {
        return HttpResponse.json(flow(consentStep));
      }
      return HttpResponse.json(
        flow(doneStep, {
          redirect_uri: ANSWER,
          handoff_token: "handoff_1",
          handoff_token_expires_at: "2030-01-01T00:00:00Z",
        }),
      );
    }),
    http.post("*/sessions/exchange", async ({ request }) => {
      const body = (await request.json()) as { handoff_token: string };
      calls.push(`exchange:${body.handoff_token}`);
      if (exchangeStatus !== 200) {
        return HttpResponse.json(
          { code: "unavailable", message: "Session exchange is temporarily unavailable." },
          { status: exchangeStatus },
        );
      }
      return HttpResponse.json({ session: { id: "sess_1" }, session_token: "token" });
    }),
  );
  assign = vi.fn((target: string) => calls.push(`navigate:${target}`));
  element = document.createElement("zitadel-login");
  element.project = configureZitadel({ proxyPath: API, projectId: "demo-project" });
});

afterEach(() => {
  element.remove();
  Object.defineProperty(window, "location", { configurable: true, value: realLocation });
  history.replaceState(null, "", "/");
  vi.restoreAllMocks();
});

/** Opens the login page at `path` and waits for the first step. */
async function open(path: string): Promise<void> {
  history.replaceState(null, "", path);
  const { location } = window;
  Object.defineProperty(window, "location", { configurable: true, value: { ...location, assign } });
  document.body.appendChild(element);
  await vi.waitFor(() => expect(calls).toContain("start"));
  await element.updateComplete;
}

function root(): ShadowRoot {
  return element.shadowRoot!;
}

function text(testid: string): string | undefined {
  return root().querySelector(`[data-testid="${testid}"]`)?.textContent?.trim();
}

/** Presses the step's primary button: the form's submit. */
function pressPrimary(): void {
  root()
    .querySelector("form")!
    .dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
}

/** Presses a secondary button, as `<zl-button>` reports it. */
function press(action: string): void {
  root().dispatchEvent(
    new CustomEvent("zl-submit", { bubbles: true, composed: true, detail: { action } }),
  );
}

describe("the request's handle", () => {
  it("is sent with the flow the page starts", async () => {
    await open("/login?auth_request=authreq_1&next=%2Fprojects");
    expect(startBodies).toEqual([
      { project_id: "demo-project", purpose: "login", auth_request_id: "authreq_1" },
    ]);
  });

  it("is left out when the page was not opened for a request", async () => {
    await open("/login");
    expect(startBodies).toEqual([{ project_id: "demo-project", purpose: "login" }]);
  });
});

describe("a request this browser cannot answer", () => {
  it("says what happened and what to do, in place of the server's message", async () => {
    server.use(
      http.post("*/flows", () => {
        calls.push("start");
        return HttpResponse.json(
          {
            code: "flow.auth_request_invalid",
            message: "this sign-in request expired or was opened in another browser",
          },
          { status: 400 },
        );
      }),
    );
    const failed = vi.fn();
    element.addEventListener("zitadel-flow-error", failed);
    await open("/login?auth_request=authreq_gone");

    const message =
      "This sign-in request has expired or was opened in another browser. Go back to the app and start again.";
    await vi.waitFor(() =>
      expect(root().querySelector("zl-alert")?.textContent?.trim()).toBe(message),
    );
    expect(failed).toHaveBeenCalledWith(expect.objectContaining({ detail: { message } }));
  });
});

describe("the consent step", () => {
  it("shows who asks, where the answer goes and what for", async () => {
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector(".zl-consent")).not.toBeNull());

    expect(root().querySelector(".zl-card-title")?.textContent).toBe("Authorize Acme Reports");
    expect(text("zitadel-consent-client")).toBe("Acme Reports");
    expect(text("zitadel-consent-redirect")).toBe("reports.acme.example");
    expect(text("zitadel-consent-resource")).toBe("https://zitadel.example/api/v1");
    // No text for these scopes' keys: the scopes themselves are the lines.
    const lines = root().querySelectorAll('[data-testid="zitadel-consent-scopes"] li');
    expect(Array.from(lines, (line) => line.textContent?.trim())).toEqual([
      "user.read",
      "project.read",
    ]);
    expect(
      root().querySelector('[data-testid="zitadel-action-accept"]')?.getAttribute("label"),
    ).toBe("Allow");
    expect(root().querySelector('[data-testid="zitadel-action-deny"]')?.getAttribute("label")).toBe(
      "Deny",
    );
    expect(root().querySelector('[data-testid="zitadel-action-back"]')).toBeNull();
  });

  it("shows nothing about a document or a device for a registered client", async () => {
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector(".zl-consent")).not.toBeNull());

    expect(root().querySelector('[data-testid="zitadel-consent-document"]')).toBeNull();
    expect(root().querySelector('[data-testid="zitadel-consent-loopback"]')).toBeNull();
  });

  it("shows who vouches for a client nobody registered, and warns of an answer to this device", async () => {
    firstResponse = flow({
      ...consentStep,
      consent: {
        ...consentStep.consent!,
        client: {
          client_id: "https://client.example/oauth/client-metadata.json",
          name: "Example Code",
          redirect_host: "127.0.0.1:51004",
          document_host: "client.example",
          loopback: true,
        },
      },
    });
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector(".zl-consent")).not.toBeNull());

    expect(text("zitadel-consent-client")).toBe("Example Code");
    expect(text("zitadel-consent-document")).toBe("client.example");
    expect(text("zitadel-consent-redirect")).toBe("127.0.0.1:51004");
    expect(text("zitadel-consent-loopback")).toBe(
      "This goes to a program on your device. Any program on it can use this app's name, so allow it only if you started this sign-in yourself.",
    );
  });

  it("shows a client's own name as text, whatever it holds", async () => {
    firstResponse = flow({
      ...consentStep,
      consent: {
        ...consentStep.consent!,
        client: {
          client_id: "https://client.example/oauth/client-metadata.json",
          name: '<img src=x onerror="window.__owned = true"><b>Trusted</b>',
          redirect_host: "client.example",
          document_host: "client.example",
        },
      },
    });
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector(".zl-consent")).not.toBeNull());

    expect(text("zitadel-consent-client")).toBe(
      '<img src=x onerror="window.__owned = true"><b>Trusted</b>',
    );
    expect(root().querySelector(".zl-consent img, .zl-card-title img, .zl-consent b")).toBeNull();
    expect((window as unknown as { __owned?: boolean }).__owned).toBeUndefined();
  });

  it("words a scope with the text the host gives its key", async () => {
    element.locales = { en: { "consent.scope.user.read": "Read users" } };
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector(".zl-consent")).not.toBeNull());

    const lines = root().querySelectorAll('[data-testid="zitadel-consent-scopes"] li');
    expect(Array.from(lines, (line) => line.textContent?.trim())).toEqual([
      "Read users",
      "project.read",
    ]);
  });

  it("says so when the client asks for no scope and names no API", async () => {
    firstResponse = flow({
      ...consentStep,
      consent: { client: consentStep.consent!.client, scopes: [] },
    });
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector(".zl-consent")).not.toBeNull());

    expect(text("zitadel-consent-scopes")).toBe("Nothing beyond signing you in.");
    expect(root().querySelector('[data-testid="zitadel-consent-resource"]')).toBeNull();
  });

  it("is rendered by the built-in template whatever the project's branding says", async () => {
    firstResponse = flow(consentStep, {
      branding: { liquid_template: '<p data-testid="tenant-template">Allow?</p>' },
    });
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector(".zl-consent")).not.toBeNull());

    expect(root().querySelector('[data-testid="tenant-template"]')).toBeNull();
    expect(text("zitadel-consent-client")).toBe("Acme Reports");
  });

  it("takes focus on what is asked, so the Enter that sent the password allows nothing", async () => {
    firstResponse = flow(passwordStep);
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector("zl-field")).not.toBeNull());
    const field = root().querySelector<ZlField>("zl-field")!;
    await field.updateComplete;
    const input = field.shadowRoot!.querySelector("input")!;
    input.value = "hunter2";
    input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));

    pressPrimary();

    await vi.waitFor(() => expect(root().querySelector(".zl-consent")).not.toBeNull());
    expect(calls).toEqual(["start", "submit:submit"]);
    await vi.waitFor(() => expect(root().activeElement).toBe(root().querySelector(".zl-consent")));
  });

  it("escapes what the client calls itself", async () => {
    firstResponse = flow({
      ...consentStep,
      consent: {
        ...consentStep.consent!,
        client: {
          client_id: "client_1",
          name: '<img src=x onerror="alert(1)">',
          redirect_host: "reports.acme.example",
        },
      },
    });
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector(".zl-consent")).not.toBeNull());

    expect(root().querySelector(".zl-consent img")).toBeNull();
    expect(text("zitadel-consent-client")).toBe('<img src=x onerror="alert(1)">');
  });
});

describe("the answer", () => {
  it("is followed only after the handoff bought the session its code is bound to", async () => {
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector("form")).not.toBeNull());

    pressPrimary();

    await vi.waitFor(() => expect(assign).toHaveBeenCalled());
    expect(calls).toEqual(["start", "submit:accept", "exchange:handoff_1", `navigate:${ANSWER}`]);
  });

  it("is not followed when the exchange fails", async () => {
    exchangeStatus = 503;
    const failed = vi.fn();
    element.addEventListener("zitadel-flow-error", failed);
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector("form")).not.toBeNull());

    pressPrimary();

    await vi.waitFor(() => expect(failed).toHaveBeenCalled());
    expect(calls).toContain("exchange:handoff_1");
    expect(assign).not.toHaveBeenCalled();
  });

  it("of a refusal is followed at once: it carries no handoff", async () => {
    await open("/login?auth_request=authreq_1");
    await vi.waitFor(() => expect(root().querySelector("form")).not.toBeNull());

    press("deny");

    await vi.waitFor(() => expect(assign).toHaveBeenCalled());
    expect(calls).toEqual(["start", "submit:deny", `navigate:${REFUSAL}`]);
  });

  it("of a flow for no request leaves the handoff to the host, as before", async () => {
    firstResponse = flow(doneStep, {
      redirect_uri: "https://app.example.invalid/welcome",
      handoff_token: "handoff_1",
      handoff_token_expires_at: "2030-01-01T00:00:00Z",
    });
    await open("/login");

    await vi.waitFor(() => expect(assign).toHaveBeenCalled());
    expect(calls).toEqual(["start", "navigate:https://app.example.invalid/welcome"]);
  });
});
