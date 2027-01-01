import {
  applySignInSettings,
  clearSignInSettings,
  setupMockHandlers,
  type MockHandle,
} from "@zitadel/api-mock";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from "vitest";

import "./zitadel-login.js";
import { PASSWORD_FIELD } from "./sign-in-driver.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * The copy around the login name when the user schema's `x-identifier` is not
 * an email address: here a project that signs in by `employee_number`.
 */
const API_BASE = "https://identifier.test.invalid";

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
  server.resetHandlers(...mock.handlers);
  applySignInSettings({ fields: [EMPLOYEE_NUMBER] });
});

afterEach(() => {
  server.resetHandlers();
});

afterAll(() => {
  clearSignInSettings();
  server.close();
});

/** The login name's field as the server sends it: `username` marks it, whatever its type. */
const EMPLOYEE_NUMBER = {
  name: "employee_number",
  type: "text",
  autocomplete: "username",
  required: true,
} as const;

async function waitFor<T>(probe: () => T | null | undefined, timeout = 10_000): Promise<T> {
  const start = Date.now();
  while (Date.now() - start < timeout) {
    const value = probe();
    if (value) return value;
    await new Promise((resolve) => setTimeout(resolve, 16));
  }
  throw new Error("waitFor timed out");
}

describe("<zitadel-login> with an identifier that is not an email", () => {
  let host: HTMLDivElement;

  beforeEach(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.remove();
  });

  /** Mounts the element and waits for `ready` in its shadow root. */
  async function mount(
    ready: string,
    configure?: (element: ZitadelLogin) => void,
  ): Promise<ShadowRoot> {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    configure?.(element);
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector(ready));
    return element.shadowRoot!;
  }

  function subtitle(root: ShadowRoot): string | null | undefined {
    return root.querySelector(".zl-card-subtitle")?.textContent;
  }

  /** Types into the page and sends it. */
  function send(root: ShadowRoot, values: Record<string, string>, action = "submit"): void {
    const event = (name: string, detail: object) =>
      root.dispatchEvent(new CustomEvent(name, { bubbles: true, composed: true, detail }));
    for (const [name, value] of Object.entries(values)) event("zl-input", { name, value });
    event("zl-submit", { action });
  }

  it("describes the identifier step without naming the email", async () => {
    const root = await mount('zl-field[name="employee_number"]');

    expect(subtitle(root)).toBe("Enter your details to continue");
    expect(root.querySelector('zl-field[name="employee_number"]')?.getAttribute("label")).toBe(
      "Employee number",
    );
  });

  it("does so on a step that offers sign-in providers too", async () => {
    applySignInSettings({
      fields: [EMPLOYEE_NUMBER],
      providers: [{ slug: "google", name: "Google", template: "google" }],
    });

    const root = await mount("zl-sso-providers");

    expect(subtitle(root)).toBe("Enter your details to continue");
  });

  it("shows the host's own description instead", async () => {
    const root = await mount('zl-field[name="employee_number"]', (element) => {
      element.locales = { en: { "identifier.description": "Enter your employee number" } };
    });

    expect(subtitle(root)).toBe("Enter your employee number");
  });

  it("offers the passkey-first fallback without naming the email", async () => {
    const root = await mount('zl-button[action="email_fallback"]', (element) => {
      element.first = "passkey";
    });

    expect(root.querySelector('zl-button[action="email_fallback"]')?.getAttribute("label")).toBe(
      "Sign in another way",
    );
  });

  it("says a sign-up moved to sign-in without naming the email", async () => {
    // The mock's one login name that somebody has.
    const taken = "exists@example.com";
    const root = await mount('zl-field[name="employee_number"]', (element) => {
      element.purpose = "register";
    });
    send(root, { employee_number: taken });
    await waitFor(() => root.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`));
    send(root, { [PASSWORD_FIELD]: "hunter2secure" });

    const notice = await waitFor(() => root.querySelector("zl-alert[data-zl-step-message]"));

    expect(notice.textContent?.trim()).toBe(
      "An account with these details already exists. Sign in to continue.",
    );
  });

  it("rejects a wrong password without naming the email", async () => {
    const root = await mount('zl-field[name="employee_number"]');
    send(root, { employee_number: "wrong@example.com" });
    await waitFor(() => root.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`));
    send(root, { [PASSWORD_FIELD]: "not-this-one" });

    const field = await waitFor(() =>
      root.querySelector(`zl-field[name="${PASSWORD_FIELD}"][error]`),
    );

    expect(field.getAttribute("error")).toBe(
      "These details don't match an account. Please try again.",
    );
  });
});
