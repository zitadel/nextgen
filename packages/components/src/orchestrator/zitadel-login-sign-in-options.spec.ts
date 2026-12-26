import {
  applySignInSettings,
  clearSignInSettings,
  setupMockHandlers,
  type MockHandle,
} from "@zitadel/api-mock";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * The sign-in options a login page is opened with: `signIn()` and the server guards put
 * `account_name` and `purpose` on its URL, and the `account-name` and `purpose` attributes set the
 * same things. They say where the login opens and what it fills in, and nothing of them goes to the
 * server before the person sends it.
 */

const API = "https://sign-in.test.invalid";

let mock: MockHandle = setupMockHandlers();
const server = setupServer(...mock.handlers);

let element: ZitadelLogin;

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

beforeEach(() => {
  _resetConfigForTesting();
  mock = setupMockHandlers();
  server.resetHandlers(...mock.handlers);
  clearSignInSettings();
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

/** The title of the sign-in screen. */
const SIGN_IN = "Sign in";

/** The title of the sign-up screen. */
const SIGN_UP = "Create your account";

describe("the sign-in options in the page's query", () => {
  it("open the screen of the purpose with the account name filled in", async () => {
    const page = await open("/login?account_name=ada%40example.com&purpose=register");

    expect(title(page)).toBe(SIGN_UP);
    expect(email(page)).toBe("ada@example.com");
  });

  it("change nothing when the query has none", async () => {
    const page = await open("/login?next=%2Fprojects");

    expect(title(page)).toBe(SIGN_IN);
    expect(email(page)).toBe("");
  });

  it("send no account name to the server", async () => {
    await open("/login?account_name=ada%40example.com");

    expect(JSON.stringify(mock.getCaptured())).not.toContain("ada@example.com");
  });

  it("ignore a purpose that is not a known one", async () => {
    expect(title(await open("/login?purpose=enroll"))).toBe(SIGN_IN);
  });

  it("ignore an account name with a control character", async () => {
    expect(email(await open("/login?account_name=ada%0A"))).toBe("");
  });

  it("ignore an account name of more than 254 characters", async () => {
    expect(email(await open(`/login?account_name=${"a".repeat(255)}`))).toBe("");
  });

  it("open the sign-in and say why when nobody can sign up", async () => {
    applySignInSettings({ signUpOpen: false });

    const page = await open("/login?purpose=register&account_name=ada%40example.com");

    expect(title(page)).toBe(SIGN_IN);
    expect(email(page)).toBe("ada@example.com");
    expect(errorText(page)).toBeTruthy();
  });

  it.each([
    ["proj.not_found", 404],
    ["sign_in.auth_request_invalid", 400],
    ["proj.origin_not_allowed", 403],
    ["sign_up.rate_limited", 429],
    ["internal", 500],
  ])("show the error without a second try on %s", async (code, status) => {
    const log = vi.spyOn(console, "error").mockImplementation(() => {});
    mock.refuseNextSignInCall(status, { code, message: "refused" });

    const page = await open("/login?purpose=register");

    expect(errorText(page)).toBeTruthy();
    expect(title(page)).toBeUndefined();
    expect(mock.getCaptured()).toHaveLength(1);
    log.mockRestore();
  });
});

describe("the sign-in option attributes", () => {
  it("open the screen of the purpose with the account name filled in", async () => {
    element.setAttribute("purpose", "register");
    element.setAttribute("account-name", "ada@example.com");

    const page = await open("/login");

    expect(title(page)).toBe(SIGN_UP);
    expect(email(page)).toBe("ada@example.com");
  });

  it("give way to the page's query, with a warning, when they are not acceptable", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    element.setAttribute("account-name", "ada\n");
    element.setAttribute("purpose", "enroll");

    const page = await open("/login?account_name=bob%40example.com&purpose=register");

    expect(title(page)).toBe(SIGN_UP);
    expect(email(page)).toBe("bob@example.com");
    const warnings = warn.mock.calls.flat().join("\n");
    expect(warnings).toContain("purpose (login or register)");
    expect(warnings).toContain("account-name");
    expect(warnings).not.toContain("enroll");
    warn.mockRestore();
  });

  it("win over the page's query", async () => {
    element.setAttribute("purpose", "login");
    element.setAttribute("account-name", "ada@example.com");

    const page = await open("/login?purpose=register&account_name=bob%40example.com");

    expect(title(page)).toBe(SIGN_IN);
    expect(email(page)).toBe("ada@example.com");
  });
});
