import { clearBranding, setupMockHandlers, type MockHandle } from "@zitadel/api-mock";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * The sign-in options a login page is opened with: `signIn()` and the server guards put
 * `account_name`, `flow_purpose` and `team_id` on its URL, and the `account-name`, `flow-purpose`
 * and `team-id` attributes set the same things. The mock API plays the server: it opens the sign-up
 * screen for the purpose `register` and the sign-in screen for every other one, and pre-fills the
 * email with the account name.
 */

const API = "https://flow.test.invalid";

let mock: MockHandle = setupMockHandlers();
const server = setupServer(...mock.handlers);

let element: ZitadelLogin;

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

beforeEach(() => {
  _resetConfigForTesting();
  mock = setupMockHandlers();
  server.resetHandlers(...mock.handlers);
  clearBranding();
  element = document.createElement("zitadel-login");
  element.project = configureZitadel({ proxyPath: API, projectId: "demo-project" });
});

afterEach(() => {
  element.remove();
  history.replaceState(null, "", "/");
});

/**
 * Opens the login page and waits until it shows a step or an error.
 *
 * @param path - The path and query to open the page at.
 * @returns The shadow root of the element, with the step or the error rendered.
 */
async function open(path: string): Promise<ShadowRoot> {
  history.replaceState(null, "", path);
  document.body.appendChild(element);
  return vi.waitFor(
    () => {
      const root = element.shadowRoot;
      if (!root?.querySelector("zl-field, zl-alert")) {
        throw new Error("The login page shows neither a step nor an error yet.");
      }
      return root;
    },
    { timeout: 10_000 },
  );
}

/**
 * Refuses the next flow start only. A page that starts a second flow gets one from the mock API and
 * shows its step, so an error on the page proves that there was no second start.
 *
 * @param status - The HTTP status code of the refusal.
 * @param body - The error envelope of the refusal.
 */
function refuseNextStart(status: number, body: Record<string, unknown>): void {
  server.use(http.post("*/flows", () => HttpResponse.json(body, { status }), { once: true }));
}

/**
 * The error envelope for a request with invalid fields.
 *
 * @param fields - The names of the invalid fields.
 * @returns The envelope, as the server sends it.
 */
function invalidRequest(...fields: string[]): Record<string, unknown> {
  return { code: "req.invalid", message: "invalid", details: { details: { fields } } };
}

/**
 * The title of the step on the page, which tells the sign-in and the sign-up screen apart.
 *
 * @param root - The shadow root of the element.
 * @returns The title, or `undefined` when the page shows no step.
 */
function title(root: ShadowRoot): string | undefined {
  return root.querySelector(".zl-card-title")?.textContent?.trim();
}

/**
 * The value the email field of the step is pre-filled with.
 *
 * @param root - The shadow root of the element.
 * @returns The value, empty when the field is not pre-filled, or `undefined` without the field.
 */
function email(root: ShadowRoot): string | undefined {
  return root.querySelector('zl-field[name="email"]')?.getAttribute("value") ?? undefined;
}

/**
 * The text of the error on the page.
 *
 * @param root - The shadow root of the element.
 * @returns The text, or `undefined` when the page shows no error.
 */
function errorText(root: ShadowRoot): string | undefined {
  return root.querySelector("zl-alert")?.textContent?.trim();
}

/**
 * The team of the flow the page started. No step shows the team, so it is read from the request.
 *
 * @returns The team id, or `undefined` when the flow has none.
 */
function team(): string | undefined {
  const first = mock.getCaptured()[0];
  return first?.kind === "createFlow" ? first.body.hint?.team_id : undefined;
}

/**
 * The title of the sign-in screen, which the mock API opens for every purpose but `register`.
 */
const SIGN_IN = "Sign in";

/**
 * The title of the sign-up screen, which the mock API opens for the purpose `register` only.
 */
const SIGN_UP = "Create your account";

describe("the sign-in options in the page's query", () => {
  it("start the flow with the purpose, the account name and the team", async () => {
    const page = await open(
      "/login?account_name=ada%40example.com&flow_purpose=register&team_id=team-1",
    );

    expect(title(page)).toBe(SIGN_UP);
    expect(email(page)).toBe("ada@example.com");
    expect(team()).toBe("team-1");
  });

  it("add nothing to the flow when the query has none", async () => {
    const page = await open("/login?next=%2Fprojects");

    expect(title(page)).toBe(SIGN_IN);
    expect(email(page)).toBe("");
    expect(team()).toBeUndefined();
  });

  it("send only the hint that is present", async () => {
    const page = await open("/login?team_id=team-1");

    expect(email(page)).toBe("");
    expect(team()).toBe("team-1");
  });

  it("ignore a purpose that is not a known one", async () => {
    refuseNextStart(404, { code: "flowdef.not_found", message: "not found" });

    expect(errorText(await open("/login?flow_purpose=enroll"))).toContain('serves purpose "login"');
  });

  it("ignore an account name with a control character", async () => {
    expect(email(await open("/login?account_name=ada%0A"))).toBe("");
  });

  it("ignore an account name of more than 254 characters", async () => {
    expect(email(await open(`/login?account_name=${"a".repeat(255)}`))).toBe("");
  });
});

describe("a purpose of the URL that the project cannot start", () => {
  it.each([
    ["flowdef.not_found", 404, { code: "flowdef.not_found", message: "not found" }],
    ["flowdef.purpose_mismatch", 400, { code: "flowdef.purpose_mismatch", message: "mismatch" }],
    ["flow.invalid_purpose", 400, { code: "flow.invalid_purpose", message: "invalid" }],
    ["req.invalid for the purpose", 400, invalidRequest("purpose")],
  ])("starts the page's own purpose on %s", async (_name, status, body) => {
    refuseNextStart(status, body);

    const page = await open(
      "/login?flow_purpose=register&account_name=ada%40example.com&team_id=team-1",
    );

    expect(title(page)).toBe(SIGN_IN);
    expect(email(page)).toBe("ada@example.com");
    expect(team()).toBe("team-1");
  });

  it.each([
    ["proj.not_found", 404, { code: "proj.not_found", message: "not found" }],
    ["flow.auth_request_invalid", 400, { code: "flow.auth_request_invalid", message: "ended" }],
    ["req.invalid for another field", 400, invalidRequest("project_id")],
    ["a 401", 401, { code: "refused", message: "refused" }],
    ["a 403", 403, { code: "refused", message: "refused" }],
    ["a 429", 429, { code: "refused", message: "refused" }],
    ["a server error", 500, { code: "internal", message: "failed" }],
  ])("shows the error without a second flow on %s", async (_name, status, body) => {
    refuseNextStart(status, body);

    const page = await open("/login?flow_purpose=reauth");

    expect(errorText(page)).toBeTruthy();
    expect(title(page)).toBeUndefined();
  });

  it("shows the error without a second flow when the URL names the page's own purpose", async () => {
    refuseNextStart(404, { code: "flowdef.not_found", message: "not found" });

    expect(errorText(await open("/login?flow_purpose=login"))).toContain('serves purpose "login"');
  });

  it("shows the error without a second flow when the flow-name is what was not found", async () => {
    refuseNextStart(404, { code: "flowdef.not_found", message: "not found" });
    element.setAttribute("flow-name", "staff");

    expect(errorText(await open("/login?flow_purpose=reauth"))).toContain('flow-name="staff"');
  });

  it("still fails the page when the attribute asked for it", async () => {
    refuseNextStart(404, { code: "flowdef.not_found", message: "not found" });
    element.setAttribute("flow-purpose", "reauth");

    expect(errorText(await open("/login"))).toContain('serves purpose "reauth"');
  });
});

describe("the sign-in option attributes", () => {
  it("start the flow with the purpose, the account name and the team", async () => {
    element.setAttribute("flow-purpose", "register");
    element.setAttribute("account-name", "ada@example.com");
    element.setAttribute("team-id", "team-1");

    const page = await open("/login");

    expect(title(page)).toBe(SIGN_UP);
    expect(email(page)).toBe("ada@example.com");
    expect(team()).toBe("team-1");
  });

  it("send flow-purpose without a check, unlike the account name and the team id", async () => {
    refuseNextStart(400, invalidRequest("purpose"));
    element.setAttribute("flow-purpose", "enroll");

    expect(errorText(await open("/login"))).toContain('purpose="enroll" is not a flow purpose');
  });

  it("drop an account name or team id that is not acceptable, and use the page's query", async () => {
    element.setAttribute("account-name", "ada\n");
    element.setAttribute("team-id", "t".repeat(200));

    const page = await open("/login?account_name=bob%40example.com&team_id=team-2");

    expect(email(page)).toBe("bob@example.com");
    expect(team()).toBe("team-2");
  });

  it("win over the page's query", async () => {
    element.setAttribute("flow-purpose", "register");
    element.setAttribute("account-name", "ada@example.com");
    element.setAttribute("team-id", "team-1");

    const page = await open(
      "/login?flow_purpose=recovery&account_name=bob%40example.com&team_id=team-2",
    );

    expect(title(page)).toBe(SIGN_UP);
    expect(email(page)).toBe("ada@example.com");
    expect(team()).toBe("team-1");
  });
});

describe("the purpose attribute", () => {
  it("still sets the purpose of the flow", async () => {
    element.setAttribute("purpose", "register");

    expect(title(await open("/login"))).toBe(SIGN_UP);
  });

  it("wins over the page's query like flow-purpose does", async () => {
    element.setAttribute("purpose", "register");

    expect(title(await open("/login?flow_purpose=recovery"))).toBe(SIGN_UP);
  });

  it("set to login wins over the page's flow_purpose", async () => {
    element.setAttribute("purpose", "login");

    expect(title(await open("/login?flow_purpose=register"))).toBe(SIGN_IN);
  });

  it("lets the page's flow_purpose decide when it is unset", async () => {
    expect(title(await open("/login?flow_purpose=register"))).toBe(SIGN_UP);
  });

  it("yields to flow-purpose when both are set", async () => {
    element.setAttribute("purpose", "recovery");
    element.setAttribute("flow-purpose", "register");

    expect(title(await open("/login"))).toBe(SIGN_UP);
  });
});
