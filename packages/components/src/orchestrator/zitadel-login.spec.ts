import { webcrypto } from "node:crypto";
import {
  applyBranding,
  applySignInSettings,
  clearBranding,
  clearSignInSettings,
  setupMockHandlers,
  type CapturedRequest,
  type MockHandle,
} from "@zitadel/api-mock";
/**
 * jsdom-friendly integration tests for `<zitadel-login>`. Network calls go
 * through the typed `@zitadel/api` fetch client; `msw/node` answers them with
 * the fake sign-in calls of `@zitadel/api-mock`. Which screen follows which
 * answer is covered in `sign-in-driver.spec.ts`; here is what the element
 * makes of a screen.
 *
 * Behaviour that needs the FACE platform (form participation, focus
 * delegation, real Enter-to-submit) lives in
 * `zitadel-login.browser.spec.ts` because jsdom 29 only ships a partial
 * `ElementInternals` implementation.
 */
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { ApiError } from "@zitadel/api/runtime/fetch";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import {
  afterAll,
  afterEach,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it as base,
  onTestFinished,
  vi,
  type MockInstance,
} from "vitest";

import { otherTab, type OtherTabFixtures } from "../../tests/other-tab.js";
import { Session } from "../state/domains/session/index.js";
import "./zitadel-login.js";
import type { ZlAlert } from "../atoms/zl-alert.js";
import type { ZlField } from "../atoms/zl-field.js";
import { PASSWORD_FIELD } from "./sign-in-driver.js";
import type { LoginField, LoginStep, LoginView } from "./step.js";
import { loginPreviewStatesFor, type ZitadelLogin } from "./zitadel-login.js";
import { de } from "./locales/de.js";
import { en } from "./locales/en.js";

const API_BASE = "https://sign-in.test.invalid";

/**
 * The Vitest `it`, extended with the other tab that hears what this one
 * announces.
 */
const it = base.extend<OtherTabFixtures>({
  otherTab,
});

let mock: MockHandle = setupMockHandlers();
const server = setupServer(...mock.handlers);

let testProject = configureZitadel({
  proxyPath: API_BASE,
  projectId: "demo-project",
});

const originalSubtle = Object.getOwnPropertyDescriptor(globalThis.crypto, "subtle");
beforeAll(() => {
  // jsdom has no SubtleCrypto; use Node's native implementation.
  Object.defineProperty(globalThis.crypto, "subtle", {
    configurable: true,
    value: webcrypto.subtle,
  });
  server.listen({ onUnhandledRequest: "error" });
});

beforeEach(() => {
  _resetConfigForTesting();
  testProject = configureZitadel({
    proxyPath: API_BASE,
    projectId: "demo-project",
  });
  mock = setupMockHandlers();
  mock.reset();
  server.resetHandlers(...mock.handlers);
  clearBranding();
  clearSignInSettings();
});

afterEach(() => {
  server.resetHandlers();
});

afterAll(() => {
  server.close();
  if (originalSubtle) Object.defineProperty(globalThis.crypto, "subtle", originalSubtle);
  else Reflect.deleteProperty(globalThis.crypto, "subtle");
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

function type(element: ZitadelLogin, name: string, value: string): void {
  element.shadowRoot?.dispatchEvent(
    new CustomEvent("zl-input", { bubbles: true, composed: true, detail: { name, value } }),
  );
}

function submit(element: ZitadelLogin, action = "submit"): void {
  element.shadowRoot?.dispatchEvent(
    new CustomEvent("zl-submit", { bubbles: true, composed: true, detail: { action } }),
  );
}

/** The requests of one kind that the fake server took, in order. */
function requestsOf<K extends CapturedRequest["kind"]>(
  kind: K,
): Extract<CapturedRequest, { kind: K }>[] {
  return mock
    .getCaptured()
    .filter((request): request is Extract<CapturedRequest, { kind: K }> => request.kind === kind);
}

/** What the login says it has a screen for, in its first call. */
const CAN = ["password", "passkey", "passkey_register", "redirect", "collect", "consent"];

/** Signs in with a login name and a password, which are on one screen each. */
async function signInWithPassword(element: ZitadelLogin, email = "alice@acme.com"): Promise<void> {
  type(element, "email", email);
  submit(element);
  // Typing before the password step is there would leave the value on the
  // previous one.
  await waitFor(() => element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`));
  type(element, PASSWORD_FIELD, "hunter2");
  submit(element);
}

/** Fills the first screen and the next one of a sign-in, without sending the password. */
async function goToPassword(element: ZitadelLogin, email = "alice@acme.com"): Promise<void> {
  type(element, "email", email);
  submit(element);
  await waitFor(() => element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`));
}

/** Opens the sign-up from the sign-in and goes to the page that asks for the new password. */
async function goToRegisterPassword(
  element: ZitadelLogin,
  attributes: Record<string, string> = { email: "alice@acme.com" },
): Promise<void> {
  submit(element, "register");
  await waitFor(() => {
    const title = element.shadowRoot?.querySelector(".zl-card-title");
    return title?.textContent?.includes("Create") ? title : null;
  });
  for (const [name, value] of Object.entries(attributes)) type(element, name, value);
  submit(element);
  await waitFor(() => element.shadowRoot?.querySelector('zl-field[type="password"]'));
}

/** The view the element shows, for what the markup does not say. */
const viewOf = (element: ZitadelLogin) => (element as unknown as { view: LoginView }).view;

/**
 * WebAuthn that never settles by itself: `<zl-passkey>` opens its prompt and
 * the test answers it, as a person would. It goes away with the test.
 */
function holdWebAuthn() {
  const credentials = Object.getOwnPropertyDescriptor(navigator, "credentials");
  const publicKeyCredential = Object.getOwnPropertyDescriptor(window, "PublicKeyCredential");
  const prompt = ({ signal }: { signal?: AbortSignal } = {}) =>
    new Promise<PublicKeyCredential>((_resolve, reject) => {
      signal?.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError")));
    });
  const create = vi.fn(prompt);
  const get = vi.fn(prompt);
  Object.defineProperty(window, "PublicKeyCredential", {
    configurable: true,
    value: class PublicKeyCredentialStub {},
  });
  Object.defineProperty(navigator, "credentials", { configurable: true, value: { create, get } });
  onTestFinished(() => {
    if (credentials) Object.defineProperty(navigator, "credentials", credentials);
    else Reflect.deleteProperty(navigator, "credentials");
    if (publicKeyCredential) {
      Object.defineProperty(window, "PublicKeyCredential", publicKeyCredential);
    } else Reflect.deleteProperty(window, "PublicKeyCredential");
  });
  return { create, get };
}

/** Answers the passkey prompt that is open, as the browser does. */
function answerPrompt(element: ZitadelLogin, id: string): Record<string, unknown> {
  const { challenge } = viewOf(element).step;
  const isNew = challenge?.method === "passkey_register";
  const proof = {
    id,
    rawId: "Y3JlZF9tb2NrXzEyMw",
    type: "public-key",
    response: isNew
      ? { attestationObject: "AAAA", clientDataJSON: "BBBB" }
      : { authenticatorData: "AAAA", clientDataJSON: "BBBB", signature: "CCCC" },
  };
  element.shadowRoot?.dispatchEvent(
    new CustomEvent("zl-passkey-result", {
      bubbles: true,
      composed: true,
      detail: { challenge_id: challenge?.challenge_id, method: challenge?.method, proof },
    }),
  );
  return proof;
}

/** A promise and the function that settles it, to hold an answer back. */
function gate(): { released: Promise<void>; release: () => void } {
  let release!: () => void;
  const released = new Promise<void>((resolve) => (release = resolve));
  return { released, release };
}

/** Create and attach a login element without waiting for a render. */
function attachLogin(host: HTMLElement): ZitadelLogin {
  const element = document.createElement("zitadel-login") as ZitadelLogin;
  element.purpose = "login";
  element.project = testProject;
  host.appendChild(element);
  return element;
}

async function mount(host: HTMLElement): Promise<ZitadelLogin> {
  const element = attachLogin(host);
  await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
  return element;
}

/** A field as the server names it, before the login adds the key of its label. */
type LoginStepField = Omit<LoginField, "text_key">;

describe("<zitadel-login>", () => {
  let host: HTMLDivElement;

  beforeAll(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.innerHTML = "";
  });

  describe("zitadel-login-input", () => {
    type FieldKind = LoginField["type"];

    const TYPED_VALUE = "s3cret";

    /** Opens a sign-up whose form also asks for a field `f` of the given kind and autocomplete. */
    async function mountSignUpWithField(
      kind: FieldKind,
      autocomplete?: string,
    ): Promise<ZitadelLogin> {
      applySignInSettings({
        fields: [
          { name: "email", type: "email", required: true, autocomplete: "username" },
          { name: "f", type: kind, required: false, ...(autocomplete ? { autocomplete } : {}) },
        ],
      });
      const element = attachLogin(host);
      element.purpose = "register";
      await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="f"]'));
      return element;
    }

    const SECRET_FIELD_CASES: ReadonlyArray<{
      kind: FieldKind;
      autocomplete?: string;
      description: string;
    }> = [
      {
        kind: "password",
        autocomplete: "current-password",
        description: "a password field for the current password",
      },
      { kind: "password", description: "a password field without an autocomplete token" },
      {
        kind: "password",
        autocomplete: "new-password",
        description: "a password field for a new password",
      },
      { kind: "text", autocomplete: "one-time-code", description: "a one-time-code field" },
      {
        kind: "text",
        autocomplete: "ONE-TIME-CODE",
        description: "a one-time-code token in uppercase",
      },
      {
        kind: "text",
        autocomplete: "section-x one-time-code",
        description: "a one-time-code token among several tokens",
      },
    ];

    const PLAIN_FIELD_CASES: ReadonlyArray<{
      kind: FieldKind;
      autocomplete?: string;
      description: string;
    }> = [
      { kind: "email", autocomplete: "username", description: "an email field for a username" },
      { kind: "text", description: "a plain text field without an autocomplete token" },
      { kind: "tel", autocomplete: "tel", description: "a telephone field" },
      { kind: "number", description: "a number field" },
    ];

    it.each(SECRET_FIELD_CASES)(
      "does not dispatch zitadel-login-input for $description",
      async ({ kind, autocomplete }) => {
        // Arrange
        const heardOnPage = vi.fn();
        document.addEventListener("zitadel-login-input", heardOnPage);
        onTestFinished(() => {
          document.removeEventListener("zitadel-login-input", heardOnPage);
        });
        const element = await mountSignUpWithField(kind, autocomplete);

        // Act
        type(element, "f", TYPED_VALUE);

        // Assert
        expect(heardOnPage).not.toHaveBeenCalled();
      },
    );

    it.each(PLAIN_FIELD_CASES)(
      "dispatches zitadel-login-input with name and value for $description",
      async ({ kind, autocomplete }) => {
        // Arrange
        const heardOnPage = vi.fn();
        document.addEventListener("zitadel-login-input", heardOnPage);
        onTestFinished(() => {
          document.removeEventListener("zitadel-login-input", heardOnPage);
        });
        const element = await mountSignUpWithField(kind, autocomplete);

        // Act
        type(element, "f", TYPED_VALUE);

        // Assert
        expect(heardOnPage).toHaveBeenCalledOnce();
        expect(heardOnPage.mock.calls[0]?.[0]).toMatchObject({
          detail: { name: "f", value: TYPED_VALUE },
        });
      },
    );
  });

  it("starts a sign-in on mount and renders the first step", async () => {
    const element = await mount(host);
    const root = element.shadowRoot;
    expect(root).toBeTruthy();
    // The first screen asks for the login name only; the password has its own.
    const fields = root?.querySelectorAll("zl-field") ?? [];
    expect(fields.length).toBe(1);
    expect(fields[0]?.getAttribute("name")).toBe("email");
  });

  it("advances from the identifier step to the password step without a call", async () => {
    const element = await mount(host);
    type(element, "email", "alice@acme.com");
    submit(element);

    const field = await waitFor(() =>
      element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`),
    );
    expect(field.getAttribute("type")).toBe("password");
    // Nobody hears whether a login name exists: it goes out with its password.
    expect(mock.getCaptured().map(({ kind }) => kind)).toEqual(["createSignIn"]);
  });

  it("offers the password show/hide toggle by default", async () => {
    const element = await mount(host);
    type(element, "email", "alice@acme.com");
    submit(element);
    const field = await waitFor(() =>
      element.shadowRoot?.querySelector<ZlField>(`zl-field[name="${PASSWORD_FIELD}"]`),
    );
    expect(field.passwordToggle).toBe(true);
    expect(field.passwordToggleLabel).toBe("Show password");
    // The choice is applied to the field, never written into the markup.
    expect(field.hasAttribute("password-toggle")).toBe(false);
  });

  it.each([
    ["suppress-password-toggle", true, false],
    // An unset framework prop reaches the element as `undefined`.
    ["unset suppressPasswordToggle", undefined, true],
  ])("%s decides the password toggle", async (_label, suppress, shown) => {
    const element = attachLogin(host);
    element.suppressPasswordToggle = suppress as unknown as boolean;
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
    type(element, "email", "alice@acme.com");
    submit(element);
    const field = await waitFor(() =>
      element.shadowRoot?.querySelector<ZlField>(`zl-field[name="${PASSWORD_FIELD}"]`),
    );
    expect(field.passwordToggle).toBe(shown);
  });

  it("starts a sign-in from project-id / proxy-path attributes with no global config", async () => {
    // Clear the global so the attributes are the only thing that can configure
    // the element — proves declarative HTML config works on its own.
    _resetConfigForTesting();
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.setAttribute("project-id", "demo-project");
    element.setAttribute("proxy-path", API_BASE);
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    expect(mock.getCaptured()[0]).toEqual({
      kind: "createSignIn",
      projectId: "demo-project",
      body: { can: CAN },
    });
  });

  it("sends the publishable-key attribute as the bearer on the first request", async () => {
    _resetConfigForTesting();
    const bearers: (string | null)[] = [];
    server.events.on("request:start", ({ request }) => {
      bearers.push(request.headers.get("authorization"));
    });
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.setAttribute("project-id", "demo-project");
    element.setAttribute("proxy-path", API_BASE);
    element.setAttribute("publishable-key", "pk_test_123");
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
    server.events.removeAllListeners();

    expect(bearers[0]).toBe("Bearer pk_test_123");
  });

  it("prefers the project property over the project-id attribute", async () => {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject; // projectId "demo-project"
    element.setAttribute("project-id", "ignored-attr-project");
    element.setAttribute("proxy-path", API_BASE);
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    // The property wins: the attribute's project id never reaches the wire.
    expect(mock.getCaptured()[0]).toEqual({
      kind: "createSignIn",
      projectId: "demo-project",
      body: { can: CAN },
    });
  });

  it("prefers the configureZitadel() global over the project-id attribute", async () => {
    // beforeEach already configured the global to "demo-project"; a stray/stale
    // attribute must not override a deliberate app-wide configureZitadel().
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.setAttribute("project-id", "ignored-attr-project");
    element.setAttribute("proxy-path", API_BASE);
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    expect(mock.getCaptured()[0]).toEqual({
      kind: "createSignIn",
      projectId: "demo-project",
      body: { can: CAN },
    });
  });

  it("names the user schema of a new account when user-schema is set", async () => {
    const element = attachLogin(host);
    element.purpose = "register";
    element.setAttribute("user-schema", "customer");
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    expect(mock.getCaptured()[0]).toEqual({
      kind: "createSignUp",
      projectId: "demo-project",
      body: { can: CAN, schema: "customer" },
    });
  });

  it("says that it can offer a passkey only where offer-passkey asks for it", async () => {
    const element = attachLogin(host);
    element.setAttribute("offer-passkey", "");
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    expect(mock.getCaptured()[0]).toMatchObject({ body: { can: [...CAN, "skip"] } });
  });

  describe("explains a misconfigured element from the server's envelope", () => {
    let logged: MockInstance<typeof console.error>;

    beforeEach(() => {
      logged = vi.spyOn(console, "error").mockImplementation(() => {});
    });

    afterEach(() => {
      logged.mockRestore();
    });

    /** Mounts an element whose first call the server answers with `body` and `status`. */
    const startRefused = async (
      body: Record<string, unknown>,
      status: number,
      attributes: Record<string, string> = {},
    ) => {
      mock.refuseNextSignInCall(status, body);
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.project = testProject;
      for (const [name, value] of Object.entries(attributes)) element.setAttribute(name, value);
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-alert"));
      expect(logged).toHaveBeenCalledWith("[zitadel-login]", expect.any(Error));
      return element.shadowRoot?.querySelector("zl-alert")?.textContent ?? "";
    };
    const invalid = (...fields: string[]) => ({
      code: "req.invalid",
      message: "The request is invalid and fails base validation.",
      details: { details: { fields } },
    });

    it("names a user-schema nobody signs in with", async () => {
      const text = await startRefused(
        { code: "user.invalid", message: "user schema not found" },
        400,
        { purpose: "register", "user-schema": "invoice" },
      );
      expect(text).toContain('user-schema="invoice" is not a user schema');
      expect(text).toContain(".zitadel/schemas");
    });

    it("asks for user-schema where the project has several", async () => {
      const text = await startRefused(
        { code: "user.invalid", message: "the project has several user schemas" },
        400,
        { purpose: "register" },
      );
      expect(text).toContain("Set the `user-schema` attribute");
    });

    it("names a project id the server refuses", async () => {
      const text = await startRefused(invalid("project_id"), 400);
      expect(text).toContain(`"${testProject.projectId}" is not a project id`);
    });

    it("names a project the server does not have", async () => {
      const text = await startRefused(
        { code: "proj.not_found", message: "project not found" },
        404,
      );
      expect(text).toContain(`no project "${testProject.projectId}" exists`);
    });

    it("says to deploy a project with nothing deployed to its primary origins", async () => {
      const text = await startRefused(
        { code: "rel.no_default", message: "the project has no primary deployment" },
        409,
      );
      expect(text).toContain(`project "${testProject.projectId}" has nothing deployed`);
      expect(text).toContain("zitadel deploy");
    });

    it("says how to deploy to the page's origin when nothing is deployed there", async () => {
      const text = await startRefused(
        { code: "rel.not_deployed", message: "nothing is deployed to http://localhost:3000" },
        409,
      );
      expect(text).toContain("nothing deployed to this page's origin");
      expect(text).toContain("zitadel origin add <origin> --kind primary");
    });

    it("keeps the server's error as the cause it logs", async () => {
      await startRefused({ code: "proj.not_found", message: "project not found" }, 404);
      const [, error] = logged.mock.calls.find(([tag]) => tag === "[zitadel-login]") ?? [];
      expect((error as Error).cause).toBeInstanceOf(ApiError);
    });

    it("passes a req.invalid about any other field through", async () => {
      const text = await startRefused(invalid("can"), 400);
      expect(text).toContain("fails base validation");
    });
  });

  it("sends the login name with the password and shows that the person is signed in", async () => {
    const element = await mount(host);

    // `signInWithPassword` feeds the `zl-input`/`zl-submit` events the
    // orchestrator listens for — the same ones form-associated `<zl-field>`
    // instances dispatch in a real browser. We sidestep the form-association
    // code path because jsdom only partially implements `ElementInternals`.
    await signInWithPassword(element);

    await waitFor(() => {
      const title = element.shadowRoot?.querySelector(".zl-card-title");
      return title?.textContent?.includes("You're signed in") ? title : null;
    });
    expect(requestsOf("verifySignIn")).toEqual([
      {
        kind: "verifySignIn",
        projectId: "demo-project",
        attemptId: "att_mock_1",
        body: { identifier: "alice@acme.com", password: "hunter2" },
      },
    ]);
  });

  it("emits zitadel-login-complete when the sign-in is done", async () => {
    const element = await mount(host);
    const completeEvents: CustomEvent[] = [];
    element.addEventListener("zitadel-login-complete", (event: Event) =>
      completeEvents.push(event as CustomEvent),
    );

    await signInWithPassword(element);
    await waitFor(() => (completeEvents.length > 0 ? completeEvents : null));
    expect(completeEvents[0]?.detail).toEqual(expect.objectContaining({ behavior: "show" }));
    expect(completeEvents[0]?.detail.handoff_token).toBeTruthy();
  });

  it("waits for work a zitadel-login-complete listener registers before navigating", async () => {
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = "/admin";
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
      const finish = new AbortController();
      const completed = vi.fn();
      element.addEventListener("zitadel-login-complete", (event) => {
        completed();
        if (event instanceof CustomEvent) {
          event.detail.waitUntil(
            new Promise((resolve) => finish.signal.addEventListener("abort", resolve)),
          );
        }
      });

      await signInWithPassword(element);
      await vi.waitFor(() => expect(completed).toHaveBeenCalledOnce());
      await element.updateComplete;
      expect(assign).not.toHaveBeenCalled();

      finish.abort();
      await vi.waitFor(() => expect(assign).toHaveBeenCalledWith("/admin"));
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
    }
  });

  it("does not paint the terminal step when it is about to navigate away", async () => {
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = "/admin";
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      await signInWithPassword(element);
      await waitFor(() => (assign.mock.calls.length > 0 ? assign : null));

      // The host's own signed-in screen is next; a "you are signed in" card
      // here would be the second confirmation of one sign-in.
      expect(element.shadowRoot?.querySelector("zl-card")).toBeNull();
      expect(element.shadowRoot?.querySelector('slot[name="loader"]')).not.toBeNull();
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
    }
  });

  it("does not navigate or complete a sign-in that answers after the widget was removed", async () => {
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = "/admin";
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
      const completed = vi.fn();
      element.addEventListener("zitadel-login-complete", completed);
      const finished = new Promise((resolve) => {
        element.addEventListener("zitadel-login-step", (event) => {
          if (event instanceof CustomEvent && event.detail.step.complete) {
            resolve(event);
          }
        });
      });

      await signInWithPassword(element);
      element.remove();
      await finished;
      await new Promise((resolve) => setTimeout(resolve, 100));

      expect(assign).not.toHaveBeenCalled();
      expect(completed).not.toHaveBeenCalled();
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
    }
  });

  it("still navigates after a sign-in that answers while the widget is moved", async () => {
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = "/admin";
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      await signInWithPassword(element);
      host.append(element);

      await vi.waitFor(() => expect(assign).toHaveBeenCalledWith("/admin"));
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
    }
  });

  it("still navigates when a zitadel-login-complete listener removes the widget", async () => {
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = "/admin";
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
      element.addEventListener("zitadel-login-complete", () => {
        element.remove();
      });

      await signInWithPassword(element);

      await vi.waitFor(() => expect(assign).toHaveBeenCalledWith("/admin"));
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
    }
  });

  it.each([
    ["javascript:alert(1)", false],
    ["data:text/html,x", false],
    ["//evil.example/home", true],
    ["/home", true],
    ["https://app.example.invalid/home", true],
  ])("checks the scheme of post-sign-in-url %s before navigating", async (url, allowed) => {
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = url;
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
      const errors: string[] = [];
      element.addEventListener("zitadel-login-error", (e) =>
        errors.push((e as CustomEvent).detail.message),
      );

      await signInWithPassword(element);
      await new Promise((resolve) => setTimeout(resolve, 300));

      expect(assign.mock.calls.map((call) => call[0])).toEqual(allowed ? [url] : []);
      expect(errors).toEqual(
        allowed ? [] : ["Refused to navigate: the target URL must use http or https."],
      );
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
    }
  });

  it("still shows the terminal step when the host handles the handoff itself", async () => {
    // No post-sign-in-url: nothing navigates, so the terminal screen is the
    // last word and must render.
    const element = await mount(host);
    await signInWithPassword(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-card"));
    expect(element.shadowRoot?.querySelector("zl-card")).not.toBeNull();
  });

  it("exchanges the handoff token and navigates when post-sign-in-url is set", async ({
    otherTab,
  }) => {
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = "/admin";
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      await signInWithPassword(element);

      await waitFor(() => (assign.mock.calls.length > 0 ? assign : null));
      expect(assign).toHaveBeenCalledWith("/admin");
      const exchanges = requestsOf("exchangeHandoff");
      expect(exchanges).toHaveLength(1);
      expect(exchanges[0]?.body.handoff_token).toBeTruthy();
      expect(exchanges[0]?.projectId).toBe("demo-project");
      await waitFor(() => (otherTab.heard.length > 0 ? otherTab.heard : null));
      expect(otherTab.heard).toEqual([{ change: "signed-in" }]);
    } finally {
      Object.defineProperty(window, "location", {
        configurable: true,
        value: location,
      });
    }
  });

  it("shows signed in on the page after a sign-in that stays on the same document", async () => {
    const session = Session.of(testProject);
    server.use(
      http.get(`${API_BASE}/api/v1/projects/:project_id/sessions/me`, () =>
        HttpResponse.json({ code: "auth.unauthorized", message: "none" }, { status: 401 }),
      ),
    );
    await session.refresh();
    server.use(
      http.get(`${API_BASE}/api/v1/projects/:project_id/sessions/me`, () =>
        HttpResponse.json({ project_id: "demo-project", user_id: "user-1" }),
      ),
    );
    const before = window.location.href;

    try {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = "#dashboard";
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      await signInWithPassword(element);

      await waitFor(() => session.get().data?.user?.user_id === "user-1");
      expect(session.get().data?.user?.user_id).toBe("user-1");
    } finally {
      history.replaceState(null, "", before);
    }
  });

  it("reports a failed handoff exchange without navigating or showing the signed-in screen", async ({
    otherTab,
  }) => {
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      mock.failNextExchange();
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = "/admin";
      const failed = vi.fn();
      element.addEventListener("zitadel-login-error", failed);
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      await signInWithPassword(element);

      await waitFor(() => (failed.mock.calls.length > 0 ? failed : null));
      await element.updateComplete;
      expect(failed).toHaveBeenCalledOnce();
      expect(assign).not.toHaveBeenCalled();
      expect(element.shadowRoot?.querySelector("zl-alert")?.textContent).toContain(
        "Session exchange is temporarily unavailable.",
      );
      expect(element.shadowRoot?.textContent).not.toContain("You're signed in");
      expect(element.getAttribute("aria-busy")).toBe("false");
      await otherTab.caughtUp();
      expect(otherTab.heard).toEqual([]);
    } finally {
      Object.defineProperty(window, "location", {
        configurable: true,
        value: location,
      });
    }
  });

  it.each([
    [
      "the protected route the page's next names",
      "?next=%2Fdashboard%3Ftab%3Droles",
      false,
      "/dashboard?tab=roles",
    ],
    ["post-sign-in-url when next names another host", "?next=%2F%2Fevil.example", false, "/admin"],
    ["post-sign-in-url when next is a URL", "?next=https%3A%2F%2Fevil.example%2F", false, "/admin"],
    ["post-sign-in-url when next carries a backslash", "?next=%2F%5Cevil.example", false, "/admin"],
    ["post-sign-in-url with force-post-sign-in-url", "?next=%2Fdashboard", true, "/admin"],
  ])("navigates to %s after sign-in", async (_, query, force, target) => {
    const page = window.location.href;
    history.replaceState(null, "", `/login${query}`);
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.purpose = "login";
      element.project = testProject;
      element.postSignInUrl = "/admin";
      element.forcePostSignInUrl = force;
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      await signInWithPassword(element);

      await waitFor(() => (assign.mock.calls.length > 0 ? assign : null));
      expect(assign).toHaveBeenCalledWith(target);
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
      history.replaceState(null, "", page);
    }
  });

  it("does not navigate to the page's next when the host handles the handoff itself", async () => {
    const page = window.location.href;
    history.replaceState(null, "", "/login?next=%2Fdashboard");
    const assign = vi.fn();
    const { location } = window;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...location, assign },
    });

    try {
      const element = await mount(host);
      await signInWithPassword(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-card"));

      expect(assign).not.toHaveBeenCalled();
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
      history.replaceState(null, "", page);
    }
  });

  it("surfaces network errors via zitadel-login-error", async () => {
    server.resetHandlers(http.post("*/sign_ins", () => HttpResponse.error(), { once: true }));

    const errorEvents: CustomEvent[] = [];
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    element.addEventListener("zitadel-login-error", (event: Event) =>
      errorEvents.push(event as CustomEvent),
    );
    host.appendChild(element);

    await waitFor(() => (errorEvents.length > 0 ? errorEvents : null), 3000);
    expect(errorEvents[0]?.detail.message).toBeTypeOf("string");
  });

  it("surfaces the server's error-envelope message for a refusal no screen can explain", async () => {
    const element = await mount(host);
    await goToPassword(element);
    const serverMessage =
      'origin "http://127.0.0.1:3000" is not allowed for this project (allowed: http://localhost:3000)';
    mock.refuseNextSignInCall(403, { code: "proj.origin_not_allowed", message: serverMessage });
    const errorEvents: CustomEvent[] = [];
    element.addEventListener("zitadel-login-error", (event: Event) =>
      errorEvents.push(event as CustomEvent),
    );

    type(element, PASSWORD_FIELD, "hunter2");
    submit(element);

    await waitFor(() => (errorEvents.length > 0 ? errorEvents : null), 3000);
    expect(errorEvents[0]?.detail.message).toBe(serverMessage);
    // The failure keeps the login surface: the alert renders inside the same
    // page-shell/card chrome a step would, not bare on an otherwise empty
    // page — a misconfigured origin is the common trigger.
    const alert = await waitFor(() => element.shadowRoot?.querySelector("zl-alert"));
    expect(alert.textContent).toContain(serverMessage);
    expect(alert.closest("zl-card")).not.toBeNull();
    expect(alert.closest("zl-page-shell")).not.toBeNull();
  });

  it("renders branding overlay applied via api-mock applyBranding", async () => {
    applyBranding({
      layout: "split",
      logo_url: "https://logo.example/img.svg",
    });
    await mount(host);
    const captured = mock.getCaptured();
    expect(captured[0]).toEqual({
      kind: "createSignIn",
      projectId: "demo-project",
      body: { can: CAN },
    });
  });

  it("settles updateComplete but does not render while detached", async () => {
    const element = await mount(host);
    element.remove();
    element.lang = "de";
    await element.updateComplete;

    expect(element.shadowRoot!.querySelector(".zl-card-title")?.textContent).toBe(
      en["identifier.title"],
    );
  });

  it("moves focus into a step that arrived while detached", async () => {
    const element = await mount(host);
    const stepped = new Promise((resolve) => {
      element.addEventListener("zitadel-login-step", resolve, { once: true });
    });
    type(element, "email", "alice@acme.com");
    submit(element);
    element.remove();
    await stepped;
    host.appendChild(element);
    await element.updateComplete;

    await waitFor(() =>
      element.shadowRoot?.activeElement?.matches(`zl-field[name="${PASSWORD_FIELD}"]`),
    );
  });

  it("applies what changed while detached when attached again", async () => {
    const element = await mount(host);
    element.remove();
    element.lang = "de";
    host.appendChild(element);
    await element.updateComplete;

    expect(element.shadowRoot!.querySelector(".zl-card-title")?.textContent).toBe(
      de["identifier.title"],
    );
  });

  it("shows a language that finished loading while detached when attached again", async () => {
    const element = await mount(host);
    element.lang = "de";
    await Promise.resolve();
    await Promise.resolve();
    element.remove();
    await new Promise((resolve) => setTimeout(resolve, 100));
    host.appendChild(element);
    await element.updateComplete;

    expect(element.shadowRoot!.querySelector(".zl-card-title")?.textContent).toBe(
      de["identifier.title"],
    );
  });

  it("shows the startup error when what it loads on demand fails", async () => {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    let reads = 0;
    element.locales = new Proxy(
      {},
      {
        get() {
          reads += 1;
          if (reads === 1) {
            throw new Error("Translations unavailable");
          }
          return undefined;
        },
      },
    );
    const errors: string[] = [];
    element.addEventListener("zitadel-login-error", (event) => {
      errors.push((event as CustomEvent<{ message: string }>).detail.message);
    });
    host.appendChild(element);
    await element.updateComplete;

    expect(element.shadowRoot!.querySelector("zl-alert")?.textContent).toBe(
      "Translations unavailable",
    );
    expect(errors).toEqual(["Translations unavailable"]);
  });

  it("clears a failed load's error once a later load succeeds", async () => {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    let reads = 0;
    element.locales = new Proxy(
      {},
      {
        get() {
          reads += 1;
          if (reads === 1) {
            throw new Error("Translations unavailable");
          }
          return undefined;
        },
      },
    );
    host.appendChild(element);
    await element.updateComplete;
    expect(element.shadowRoot!.querySelector("zl-alert")).not.toBeNull();
    element.locales = {};
    await element.updateComplete;

    const title = await waitFor(() => element.shadowRoot!.querySelector(".zl-card-title"));

    expect(title.textContent).toBe(en["identifier.title"]);
  });

  it("renders a tenant template in the new language after lang changes", async () => {
    applyBranding({
      liquid_template: '<p data-testid="tenant-title">{{ "identifier.title" | t }}</p>',
    });
    const element = attachLogin(host);
    await waitFor(() => element.shadowRoot?.querySelector('[data-testid="tenant-title"]'));
    element.lang = "de";
    await element.updateComplete;

    expect(element.shadowRoot!.querySelector('[data-testid="tenant-title"]')?.textContent).toBe(
      de["identifier.title"],
    );
  });

  it("renders the bundled default template when the server sends no liquid_template", async () => {
    // `clearBranding()` in beforeEach means the mock — like the real server —
    // ships no `branding.liquid_template`. The `data-testid` markers exist
    // only in the components-bundled template, so their presence proves the
    // client-side default rendered.
    const element = await mount(host);
    expect(
      element.shadowRoot!.querySelector('zl-field[data-testid="zitadel-field-email"]'),
    ).toBeTruthy();
  });

  it("renders a server-sent branding.liquid_template instead of the bundled default", async () => {
    applyBranding({
      liquid_template: '<p data-testid="tenant-template">tenant-owned</p>',
    });
    const element = attachLogin(host);

    // Can't use mount(): the marker is what signals the render completed.
    const marker = await waitFor(() =>
      element.shadowRoot?.querySelector('[data-testid="tenant-template"]'),
    );
    expect(marker.textContent).toBe("tenant-owned");
    // patchMandatoryGates re-injects the step's mandatory fields into tenant
    // templates that omit them, so a bare zl-field is expected — but the
    // bundled default (recognisable by its data-testid markers) must not be
    // the template that rendered.
    expect(
      element.shadowRoot!.querySelector('zl-field[data-testid="zitadel-field-email"]'),
    ).toBeNull();
  });

  it("renders a primary passkey action as exactly one button", async () => {
    // The template renders primary actions generically AND has a dedicated
    // passkey block, which must skip a passkey that is already primary.
    const element = attachLogin(host);
    element.first = "passkey";

    await waitFor(() => element.shadowRoot?.querySelector('zl-button[action="passkey"]'));
    const passkeyButtons = element.shadowRoot!.querySelectorAll('zl-button[action="passkey"]');
    expect(passkeyButtons).toHaveLength(1);
    expect(passkeyButtons[0]?.getAttribute("hierarchy")).toBe("primary");
  });

  it("sends what the browser returned for a passkey without another click", async () => {
    mock.registerCredential("mock-user@example.com", "cred_mock_123");
    const { get } = holdWebAuthn();
    const element = await mount(host);
    const completed = vi.fn();
    element.addEventListener("zitadel-login-complete", completed);

    submit(element, "passkey");
    await waitFor(() => (get.mock.calls.length === 1 ? true : null));
    const proof = answerPrompt(element, "cred_mock_123");

    await waitFor(() => (completed.mock.calls.length > 0 ? true : null));
    expect(requestsOf("verifySignIn").map(({ body }) => body)).toEqual([{ passkey: proof }]);
  });

  it("ignores the answer to a passkey prompt that is gone", async () => {
    const { get } = holdWebAuthn();
    const element = await mount(host);
    submit(element, "passkey");
    await waitFor(() => (get.mock.calls.length === 1 ? true : null));

    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-passkey-result", {
        bubbles: true,
        composed: true,
        detail: { challenge_id: "an-earlier-one", method: "passkey", proof: { id: "cred" } },
      }),
    );
    await element.updateComplete;

    expect(element.getAttribute("aria-busy")).toBe("false");
    expect(requestsOf("verifySignIn")).toEqual([]);
  });

  it("does not restart a passkey registration challenge while submitting the proof", async () => {
    applySignInSettings({ secondFactor: true });
    const { create } = holdWebAuthn();
    const element = await mount(host);
    await signInWithPassword(element);
    await waitFor(() => element.shadowRoot?.querySelector('zl-button[action="passkey_register"]'));
    submit(element, "passkey_register");
    await waitFor(() => (create.mock.calls.length === 1 ? true : null));
    expect(element.shadowRoot?.querySelector("zl-passkey")).toBeTruthy();
    const { released, release } = gate();
    mock.delayNextSignInCallUntil(released);

    answerPrompt(element, "cred_mock_123");
    await waitFor(() => (element.getAttribute("aria-busy") === "true" ? true : null));
    await element.updateComplete;

    expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
    expect(create).toHaveBeenCalledTimes(1);
    release();
    await waitFor(() =>
      element.shadowRoot?.textContent?.includes("You're signed in") ? true : null,
    );
  });

  it("re-renders with error and strips challenge on zl-passkey-error", async () => {
    const { get } = holdWebAuthn();
    const element = await mount(host);
    submit(element, "passkey");
    await waitFor(() => (get.mock.calls.length === 1 ? true : null));

    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-passkey-error", {
        bubbles: true,
        composed: true,
        detail: {
          challenge_id: viewOf(element).step.challenge?.challenge_id,
          error: "The operation was cancelled.",
          aborted: true,
        },
      }),
    );

    await waitFor(() => element.shadowRoot?.querySelector("zl-alert"));
    expect(viewOf(element).step.challenge).toBeUndefined();
    expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
    expect(get).toHaveBeenCalledTimes(1);
    expect(requestsOf("verifySignIn")).toEqual([]);
  });

  it("shows the pending UI during a hung ceremony; cancel lands in the cancelled banner", async () => {
    applySignInSettings({ secondFactor: true });
    // A ceremony that never resolves on its own — only the abort signal
    // (wired to the atom's Cancel button) can end it.
    const { create } = holdWebAuthn();
    const element = await mount(host);
    await signInWithPassword(element);
    await waitFor(() => element.shadowRoot?.querySelector('zl-button[action="passkey_register"]'));
    submit(element, "passkey_register");
    await waitFor(() => (create.mock.calls.length === 1 ? true : null));
    const callsBefore = mock.getCaptured().length;

    // The atom renders its pending UI into its light DOM inside the
    // orchestrator's shadow root, without a step re-render.
    const cancel = await waitFor(() =>
      element.shadowRoot?.querySelector<HTMLElement>('[data-testid="zitadel-passkey-cancel"]'),
    );
    expect(
      element.shadowRoot?.querySelector('[data-testid="zitadel-passkey-pending"]'),
    ).toBeTruthy();

    cancel.click();

    // Cancel → abort → cancelled banner; challenge stripped so the atom
    // (and its pending UI) unmounts and the ceremony is not restarted.
    await waitFor(() => {
      const alert = element.shadowRoot?.querySelector("zl-alert");
      return alert?.textContent?.includes("Passkey authentication failed.") ? alert : null;
    });
    expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
    expect(create).toHaveBeenCalledTimes(1);
    expect(mock.getCaptured()).toHaveLength(callsBefore);
  });

  it("renders the timeout copy when the ceremony reports timed_out", async () => {
    const element = await mount(host);

    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-passkey-error", {
        bubbles: true,
        composed: true,
        detail: {
          challenge_id: "ch_mock_passkey_login",
          error: "The operation timed out.",
          aborted: true,
          timed_out: true,
        },
      }),
    );

    const alert = await waitFor(() => {
      const candidate = element.shadowRoot?.querySelector("zl-alert");
      return candidate?.textContent?.includes("timed out") ? candidate : null;
    });
    expect(alert.textContent).toContain("The passkey request timed out. Please try again.");
  });

  /** Sends a sign-up that the server refuses with `body`, and waits for the page it goes back to. */
  async function mountRefusedSignUp(body: Record<string, unknown>): Promise<ZitadelLogin> {
    applySignInSettings({
      fields: [
        { name: "email", type: "email", required: true, autocomplete: "username" },
        { name: "given_name", type: "text", required: true },
      ],
    });
    const element = await mount(host);
    await goToRegisterPassword(element, { email: "bad-email", given_name: "Alice" });
    type(element, PASSWORD_FIELD, "hunter2secure");
    mock.refuseNextSignInCall(400, body);
    submit(element);
    await waitFor(() => (viewOf(element).step.error ? true : null));
    await waitFor(() => (element.getAttribute("aria-busy") === "false" ? true : null));
    await element.updateComplete;
    // One more frame so the post-render applyValuesToFields callback fires.
    await new Promise((resolve) => requestAnimationFrame(() => resolve(null)));
    return element;
  }

  /** How the server names the typed values it does not take. */
  const invalidAttributes = (...names: string[]) => ({
    code: "req.invalid",
    message: "The request is invalid and fails base validation.",
    details: { details: { fields: names.map((name) => `attributes.${name}`) } },
  });

  const fieldNamed = (element: ZitadelLogin, name: string) =>
    element.shadowRoot?.querySelector<ZlField>(`zl-field[name="${name}"]`);

  it("shows a refused value inline on its field, keeping what was typed", async () => {
    const element = await mountRefusedSignUp(invalidAttributes("email"));

    const field = fieldNamed(element, "email");
    expect(field?.invalid).toBe(true);
    expect(field?.getAttribute("error")).toBe("Please enter a valid email");
    expect(field?.value).toBe("bad-email");
    expect(fieldNamed(element, "given_name")?.value).toBe("Alice");
    // The raw key must not leak anywhere, and no banner renders.
    expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
    expect(element.shadowRoot?.textContent).not.toContain("error.email_invalid");
  });

  it("shows one inline error per refused value", async () => {
    const element = await mountRefusedSignUp(invalidAttributes("email", "given_name"));

    expect(fieldNamed(element, "email")?.getAttribute("error")).toBe("Please enter a valid email");
    expect(fieldNamed(element, "given_name")?.getAttribute("error")).toBeTruthy();
    expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
  });

  it("shows what the password policy refuses on the password field", async () => {
    const element = await mountRefusedSignUp({
      code: "user.password_policy_violation",
      message: "The password does not meet the policy.",
      details: { details: { policy: "password", violations: { min_length: 12 } } },
    });

    expect(fieldNamed(element, PASSWORD_FIELD)?.getAttribute("error")).toContain(
      "Password must be at least",
    );
    expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
  });

  it("surfaces a refused value as a banner when the step lacks its field", async () => {
    // `country` has no inline outlet on this page, so only a banner can say it.
    const element = await mountRefusedSignUp(invalidAttributes("country"));

    const alert = element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]");
    expect(alert?.textContent?.trim()).toBeTruthy();
    expect(alert?.textContent).not.toContain("error.country_invalid");
    expect(element.shadowRoot?.querySelector("zl-field[invalid]")).toBeNull();
  });

  /** A sign-in that the server fails on, which a banner says. */
  async function mountFailedSignIn(): Promise<ZitadelLogin> {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    onTestFinished(() => {
      vi.mocked(console.warn).mockRestore();
    });
    const element = await mount(host);
    await goToPassword(element, "server@example.com");
    type(element, PASSWORD_FIELD, "hunter2");
    submit(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]"));
    return element;
  }

  it("clears the step error banner when the user edits a field, keeping typed input", async () => {
    const element = await mountFailedSignIn();

    type(element, PASSWORD_FIELD, "another-one");

    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();
    // No step rebuild happened: the typed value survives further keystrokes.
    type(element, PASSWORD_FIELD, "another-one-2");
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();
    expect(fieldNamed(element, PASSWORD_FIELD)?.value).toBe("another-one-2");
  });

  it("clears only the edited field's inline error", async () => {
    const element = await mountRefusedSignUp(invalidAttributes("email", "given_name"));
    expect(fieldNamed(element, "given_name")?.invalid).toBe(true);

    type(element, "email", "fixed@acme.com");

    expect(fieldNamed(element, "email")?.invalid).toBe(false);
    // The untouched field keeps its inline error until it is edited too.
    expect(fieldNamed(element, "given_name")?.invalid).toBe(true);
  });

  it("does not resurrect a dismissed banner during the loading re-render", async () => {
    const element = await mountFailedSignIn();
    type(element, PASSWORD_FIELD, "another-one");
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();

    // Hold the next answer back so the loading re-render is observable.
    const { released, release } = gate();
    mock.delayNextSignInCallUntil(released);
    submit(element);
    await waitFor(() => (element.getAttribute("aria-busy") === "true" ? true : null));
    await element.updateComplete;
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();
    release();
    await waitFor(() => (element.getAttribute("aria-busy") === "false" ? true : null));
  });

  it("shows the banner again when the next try fails as well", async () => {
    const element = await mountFailedSignIn();
    type(element, PASSWORD_FIELD, "hunter2 again");
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();

    submit(element);

    await waitFor(() => element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]"));
  });

  it("keeps an explicitly dismissed banner away through the next loading render", async () => {
    const element = await mountFailedSignIn();

    // The shipped templates render the design's non-dismissible alert, so the
    // close control has to be opted into here — as a tenant template opting
    // into `dismissible` would. What is under test is the orchestrator holding
    // the dismissal across the next render, not who renders the control.
    const banner = element.shadowRoot?.querySelector<ZlAlert>("zl-alert[data-zl-step-error]");
    expect(banner).toBeTruthy();
    banner?.setAttribute("dismissible", "");
    await banner?.updateComplete;
    const closeButton = banner?.shadowRoot?.querySelector<HTMLButtonElement>('[part="close"]');
    expect(closeButton).toBeTruthy();
    closeButton?.click();
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();

    const { released, release } = gate();
    mock.delayNextSignInCallUntil(released);
    submit(element);
    await waitFor(() => (element.getAttribute("aria-busy") === "true" ? true : null));
    await element.updateComplete;
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();
    release();
    await waitFor(() => (element.getAttribute("aria-busy") === "false" ? true : null));
  });

  describe("back-navigation (ADR 022)", () => {
    /** The sign-ups that were sent, without the call that asks what the page has to show. */
    const sentSignUps = () =>
      requestsOf("createSignUp")
        .map(({ body }) => body)
        .filter(({ attributes }) => attributes !== undefined);

    const passwordValue = (element: ZitadelLogin) =>
      element.shadowRoot?.querySelector<ZlField>(`zl-field[name="${PASSWORD_FIELD}"]`)?.formValue;

    const showsText = (element: ZitadelLogin, text: string | undefined) =>
      waitFor(() => (text && element.shadowRoot?.textContent?.includes(text) ? true : null));

    /** Silences what the element logs about an error the test asks for. */
    function silenceConsole(): void {
      const log = vi.spyOn(console, "error").mockImplementation(() => {});
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      onTestFinished(() => {
        log.mockRestore();
        warn.mockRestore();
      });
    }

    /** Spies on the sums of the sign-up's captcha. */
    function spyOnCaptcha() {
      const derive = vi.spyOn(globalThis.crypto.subtle, "deriveBits");
      onTestFinished(() => {
        derive.mockRestore();
      });
      return derive;
    }

    it.each([
      ["att.not_found", 404, false, "error.restart_required"],
      ["internal", 500, true, "error.sign_in_server.body"],
      ["sign_up.rate_limited", 429, true, "error.signup_rate_limited"],
    ])("words the refused sign-up %s", async (code, status, keepsForm, key) => {
      silenceConsole();
      const element = await mount(host);
      await goToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      mock.refuseNextSignInCall(status, { code, message: "test signup failure" });

      submit(element);

      await showsText(element, en[key]);
      expect(element.shadowRoot?.textContent).not.toContain("test signup failure");
      await vi.waitFor(() =>
        expect(passwordValue(element)).toBe(keepsForm ? "hunter2secure" : undefined),
      );
    });

    it("keeps the signup form when the connection is lost", async () => {
      silenceConsole();
      const element = await mount(host);
      await goToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      server.use(http.post("*/sign_ups", () => HttpResponse.error(), { once: true }));

      submit(element);

      await showsText(element, en["error.sign_in_server.body"]);
      expect(passwordValue(element)).toBe("hunter2secure");
    });

    it("words a signup refusal in the widget's language", async () => {
      silenceConsole();
      const element = await mount(host);
      await goToRegisterPassword(element);
      element.lang = "de";
      type(element, PASSWORD_FIELD, "hunter2secure");
      mock.refuseNextSignInCall(429, {
        code: "sign_up.rate_limited",
        message: "signup request limit reached",
      });

      submit(element);

      await showsText(element, de["error.signup_rate_limited"]);
      expect(element.shadowRoot?.textContent).not.toContain("signup request limit reached");
    });

    it("keeps signup input after a solver failure and submits a fresh proof on retry", async () => {
      silenceConsole();
      const derive = spyOnCaptcha().mockRejectedValue(new Error("Temporary signup check failure"));
      const element = await mount(host);
      await goToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      submit(element);
      await showsText(element, en["error.signup_check_failed"]);
      expect(passwordValue(element)).toBe("hunter2secure");
      expect(sentSignUps()).toEqual([]);
      derive.mockRestore();

      submit(element);

      const [sent] = await waitFor(() => (sentSignUps().length > 0 ? sentSignUps() : null));
      expect(sent).toEqual({
        attempt_id: "att_mock_2",
        attributes: { email: "alice@acme.com" },
        password: "hunter2secure",
        captcha: expect.any(String),
      });
    });

    it("says a sign-up needs a secure connection where the browser does no sums", async () => {
      silenceConsole();
      const secure = Object.getOwnPropertyDescriptor(globalThis, "isSecureContext");
      Object.defineProperty(globalThis, "isSecureContext", { configurable: true, value: false });
      onTestFinished(() => {
        if (secure) Object.defineProperty(globalThis, "isSecureContext", secure);
        else Reflect.deleteProperty(globalThis, "isSecureContext");
      });
      // An insecure page has no `crypto.subtle`.
      spyOnCaptcha().mockRejectedValue(new TypeError("deriveBits is not a function"));
      const element = await mount(host);
      await goToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");

      submit(element);

      await showsText(element, en["error.signup_secure_connection"]);
      expect(passwordValue(element)).toBe("hunter2secure");
    });

    it("shows the typed password during the signup check and sends an edit made meanwhile", async () => {
      const { released, release } = gate();
      const { subtle } = globalThis.crypto;
      const deriveBits = subtle.deriveBits.bind(subtle);
      spyOnCaptcha().mockImplementation(async (...args) => {
        await released;
        return deriveBits(...args);
      });
      const element = await mount(host);
      await goToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "first-password-1");
      submit(element);
      // The loading re-render rebuilds the field; it shows the typed value again.
      await waitFor(() =>
        element.getAttribute("aria-busy") === "true" &&
        passwordValue(element) === "first-password-1"
          ? true
          : null,
      );
      type(element, PASSWORD_FIELD, "second-password-2");
      release();

      const [sent] = await waitFor(() => (sentSignUps().length > 0 ? sentSignUps() : null));
      expect(sent?.password).toBe("second-password-2");
    });

    it("stops the signup check on a back gesture instead of creating the account", async () => {
      await settleHistory();
      const { released, release } = gate();
      const { subtle } = globalThis.crypto;
      const deriveBits = subtle.deriveBits.bind(subtle);
      spyOnCaptcha().mockImplementation(async (...args) => {
        await released;
        return deriveBits(...args);
      });
      const element = await mount(host);
      await goToRegisterPassword(element);
      await settleHistory();
      type(element, PASSWORD_FIELD, "hunter2secure");
      submit(element);
      await waitFor(() => (element.getAttribute("aria-busy") === "true" ? true : null));

      window.dispatchEvent(new PopStateEvent("popstate", { state: null }));

      await waitFor(() =>
        element.shadowRoot?.querySelector('zl-field[type="password"]') === null ? true : null,
      );
      release();
      await settleHistory();
      expect(viewOf(element).step.name).toBe("register");
      expect(sentSignUps()).toEqual([]);
    });

    /** Asks for an account with a passkey instead of a password. */
    async function choosePasskeySignUp(element: ZitadelLogin): Promise<void> {
      submit(element, "register");
      await waitFor(() =>
        element.shadowRoot?.querySelector('zl-button[action="passkey_register"]'),
      );
      type(element, "email", "passkey@acme.com");
      submit(element, "passkey_register");
    }

    it("solves a passkey sign-up's check before it opens the prompt", async () => {
      const { create } = holdWebAuthn();
      const element = await mount(host);
      const completed = vi.fn();
      element.addEventListener("zitadel-login-complete", completed);

      await choosePasskeySignUp(element);
      await waitFor(() => (create.mock.calls.length === 1 ? true : null));
      expect(sentSignUps()).toEqual([
        {
          attempt_id: "att_mock_2",
          attributes: { email: "passkey@acme.com" },
          captcha: expect.any(String),
        },
      ]);
      const proof = answerPrompt(element, "cred_passkey_signup");

      await waitFor(() => (completed.mock.calls.length > 0 ? true : null));
      // Nothing stands between the prompt and its answer that can fail.
      expect(requestsOf("verifySignIn").map(({ body }) => body)).toEqual([{ passkey: proof }]);
      expect(create).toHaveBeenCalledTimes(1);
    });

    it("opens no passkey prompt when the sign-up's check fails", async () => {
      silenceConsole();
      const { create } = holdWebAuthn();
      const derive = spyOnCaptcha().mockRejectedValue(new Error("Temporary signup check failure"));
      const element = await mount(host);
      await choosePasskeySignUp(element);
      await showsText(element, en["error.signup_check_failed"]);
      expect(create).not.toHaveBeenCalled();
      expect(sentSignUps()).toEqual([]);
      derive.mockRestore();

      submit(element, "passkey_register");

      await waitFor(() => (create.mock.calls.length === 1 ? true : null));
    });

    it("opens no passkey prompt when the server refuses the sign-up", async () => {
      silenceConsole();
      const { create } = holdWebAuthn();
      const element = await mount(host);
      submit(element, "register");
      await waitFor(() =>
        element.shadowRoot?.querySelector('zl-button[action="passkey_register"]'),
      );
      type(element, "email", "passkey@acme.com");
      mock.refuseNextSignInCall(429, {
        code: "sign_up.rate_limited",
        message: "signup request limit reached",
      });

      submit(element, "passkey_register");

      await showsText(element, en["error.signup_rate_limited"]);
      expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
      expect(create).not.toHaveBeenCalled();
    });

    it("keeps the passkey sign-up step without a new prompt when the server fails on the answer", async () => {
      silenceConsole();
      const { create } = holdWebAuthn();
      const element = await mount(host);
      await choosePasskeySignUp(element);
      await waitFor(() => (create.mock.calls.length === 1 ? true : null));
      mock.refuseNextSignInCall(500, { code: "internal", message: "An unexpected error." });

      answerPrompt(element, "cred_passkey_signup");

      await showsText(element, en["error.sign_in_server.body"]);
      expect(viewOf(element).step.challenge).toBeUndefined();
      expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
      expect(create).toHaveBeenCalledTimes(1);

      // Picking the passkey again goes on with the same sign-up.
      submit(element, "passkey_register");
      await waitFor(() => (create.mock.calls.length === 2 ? true : null));
      expect(sentSignUps()).toHaveLength(1);
    });

    it("renders no generic control for the kind: back action, only the account's change link", async () => {
      const element = await mount(host);
      await goToRegisterPassword(element);

      // The step carries a kind: "back" action, but the template
      // renders no Back button for it — the browser's back gesture is the
      // affordance for step traversal (ADR 022). The kind-based exclusion also
      // keeps it out of the generic secondary-button loop. The one control
      // wired to it is the contextual correction beside the account the step
      // names.
      expect(element.shadowRoot?.querySelector('[data-testid="zitadel-action-back"]')).toBeNull();
      const wired =
        element.shadowRoot?.querySelectorAll('[data-action="back"], [action="back"]') ?? [];
      expect(Array.from(wired, (el) => el.getAttribute("data-testid"))).toEqual([
        "zitadel-account",
      ]);
    });

    it("pushes a single sentinel entry without touching the URL", async () => {
      await settleHistory();
      const pushState = vi.spyOn(history, "pushState");
      try {
        const element = await mount(host);
        await goToRegisterPassword(element);

        // Exactly one sentinel for the back-capable step, and no URL
        // argument — the host page's location (including any hash-router
        // fragment) stays untouched.
        const zlCalls = pushState.mock.calls.filter(
          ([state]) => (state as { zl?: boolean } | null)?.zl === true,
        );
        expect(zlCalls).toHaveLength(1);
        expect(zlCalls[0]?.[2]).toBeUndefined();
      } finally {
        pushState.mockRestore();
      }
    });

    /**
     * jsdom performs `history.back()` traversals asynchronously — a retire
     * from a previous test can deliver its `popstate` into the current
     * one. Drain the queue (including any bounce responses) before
     * installing spies so assertions only see this test's activity.
     */
    async function settleHistory(): Promise<void> {
      for (let i = 0; i < 5; i++) {
        await new Promise((resolve) => setTimeout(resolve, 0));
      }
    }

    it("browser back gesture submits the back action, re-arms, then retires the sentinel", async () => {
      const pushState = vi.spyOn(history, "pushState");
      const back = vi.spyOn(history, "back");
      try {
        const element = await mount(host);
        await goToRegisterPassword(element);
        await settleHistory();
        const zlPushesBefore = pushState.mock.calls.filter(
          ([state]) => (state as { zl?: boolean } | null)?.zl === true,
        ).length;
        const backCallsBefore = back.mock.calls.length;

        // Simulate the browser consuming the sentinel (back gesture).
        window.dispatchEvent(new PopStateEvent("popstate", { state: null }));

        // The gesture maps to the step's back action…
        await waitFor(() => {
          const pw = element.shadowRoot?.querySelector('zl-field[type="password"]');
          return pw === null ? true : null;
        });
        expect(viewOf(element).step.name).toBe("register");

        // …the sentinel was re-armed before submitting…
        const zlPushesAfter = pushState.mock.calls.filter(
          ([state]) => (state as { zl?: boolean } | null)?.zl === true,
        ).length;
        expect(zlPushesAfter).toBe(zlPushesBefore + 1);

        // …and retired once the resulting step (register, no back action)
        // rendered, so the next back press leaves the widget.
        expect(back.mock.calls.length).toBe(backCallsBefore + 1);
      } finally {
        back.mockRestore();
        pushState.mockRestore();
      }
    });

    it("ignores a popstate that lands on the sentinel itself", async () => {
      const element = await mount(host);
      await goToRegisterPassword(element);
      await settleHistory();

      // The host page pushed an entry above the sentinel (e.g. an in-page
      // #anchor click) and the user backed out of it: the traversal lands
      // ON the sentinel. That is not a request to go back in the login.
      window.dispatchEvent(new PopStateEvent("popstate", { state: { zl: true } }));
      await element.updateComplete;
      expect(viewOf(element).step.name).toBe("register-password");

      // The widget stays armed: a real back press still maps to the back
      // action afterwards.
      window.dispatchEvent(new PopStateEvent("popstate", { state: null }));
      await waitFor(() => (viewOf(element).step.name === "register" ? true : null));
    });

    it("does not pop a host-pushed entry when retiring the sentinel", async () => {
      const element = await mount(host);
      await goToRegisterPassword(element);
      await settleHistory();

      // The host app pushes its own entry after the widget armed — the
      // sentinel is no longer the top entry.
      history.pushState({ host: true }, "");
      const back = vi.spyOn(history, "back");
      try {
        // Completing the step renders a step without a back action, which
        // disarms the widget. It must NOT traverse: history.back() here
        // would pop the host's entry and trigger a host navigation. The
        // sentinel leaks instead (skipped later by the popstate handler).
        type(element, PASSWORD_FIELD, "hunter2secure");
        submit(element);
        await waitFor(() => {
          const pw = element.shadowRoot?.querySelector('zl-field[type="password"]');
          return pw === null ? true : null;
        });

        expect(back).not.toHaveBeenCalled();
      } finally {
        back.mockRestore();
      }
    });

    it("retires the sentinel in place when the terminal step navigates away", async () => {
      // The claim-page double spend: retiring with `history.back()` fires
      // `popstate` in the host, whose router reloads the route, finds the
      // session the handoff exchange has just created, and completes the
      // claim in a document that `location.assign` is already replacing.
      const assign = vi.fn();
      const { location } = window;
      Object.defineProperty(window, "location", {
        configurable: true,
        value: { ...location, assign },
      });
      let hostPopstates = 0;
      const onPopstate = () => {
        hostPopstates += 1;
      };
      const back = vi.spyOn(history, "back");
      const replaceState = vi.spyOn(history, "replaceState");
      try {
        const element = attachLogin(host);
        element.postSignInUrl = "/admin";
        await waitFor(() => element.shadowRoot?.querySelector("zl-field"));
        await goToRegisterPassword(element);
        await settleHistory();
        expect((history.state as { zl?: boolean } | null)?.zl).toBe(true);
        window.addEventListener("popstate", onPopstate);
        const backCallsBefore = back.mock.calls.length;

        // register-password → done, which navigates via post-sign-in-url.
        type(element, PASSWORD_FIELD, "hunter2secure");
        submit(element);
        await waitFor(() => (assign.mock.calls.length > 0 ? assign : null));
        await settleHistory();

        expect(assign).toHaveBeenCalledWith("/admin");
        // No traversal, so nothing for the host to react to…
        expect(back.mock.calls.length).toBe(backCallsBefore);
        expect(hostPopstates).toBe(0);
        // …but the sentinel is still retired: the entry no longer claims to
        // be the widget's, so a later back press is plain host navigation.
        expect(replaceState).toHaveBeenCalledWith(expect.objectContaining({ zl: false }), "");
        expect((history.state as { zl?: boolean } | null)?.zl).toBe(false);
      } finally {
        window.removeEventListener("popstate", onPopstate);
        replaceState.mockRestore();
        back.mockRestore();
        Object.defineProperty(window, "location", { configurable: true, value: location });
      }
    });

    it("back gesture on a step without a back action leaves history alone", async () => {
      const element = await mount(host);
      await settleHistory();
      const pushState = vi.spyOn(history, "pushState");
      const back = vi.spyOn(history, "back");
      const forward = vi.spyOn(history, "forward");
      try {
        const { step } = viewOf(element);

        // Initial step is never armed — a popstate here is host-page
        // traversal and must not be intercepted or bounced.
        window.dispatchEvent(new PopStateEvent("popstate", { state: null }));

        expect(viewOf(element).step).toBe(step);
        expect(back).not.toHaveBeenCalled();
        expect(forward).not.toHaveBeenCalled();
        const zlCalls = pushState.mock.calls.filter(
          ([state]) => (state as { zl?: boolean } | null)?.zl === true,
        );
        expect(zlCalls).toHaveLength(0);
      } finally {
        forward.mockRestore();
        back.mockRestore();
        pushState.mockRestore();
      }
    });

    it("forward press onto a retired sentinel bounces back", async () => {
      await mount(host);
      await settleHistory();
      const back = vi.spyOn(history, "back");
      try {
        // A retired sentinel survives as a forward entry; traversing onto
        // it must bounce — the login cannot move forward through browser
        // navigation (ADR 022 §Edge cases).
        window.dispatchEvent(new PopStateEvent("popstate", { state: { zl: true } }));

        expect(back).toHaveBeenCalledTimes(1);
      } finally {
        back.mockRestore();
      }
    });

    it("does not call history.pushState when step has no back action", async () => {
      const pushState = vi.spyOn(history, "pushState");
      try {
        await mount(host);

        // Identifier step has no back action — no zl-tagged pushState calls
        const zlCalls = pushState.mock.calls.filter(
          ([state]) => (state as { zl?: boolean } | null)?.zl === true,
        );
        expect(zlCalls).toHaveLength(0);
      } finally {
        pushState.mockRestore();
      }
    });

    it("removes the popstate listener on disconnect", async () => {
      const removeSpy = vi.spyOn(window, "removeEventListener");
      try {
        const element = await mount(host);
        element.remove();

        const popstateCalls = removeSpy.mock.calls.filter(([event]) => event === "popstate");
        expect(popstateCalls.length).toBeGreaterThanOrEqual(1);
      } finally {
        removeSpy.mockRestore();
      }
    });
  });

  describe("sign-up fields that are not text", () => {
    const EMAIL: LoginStepField = {
      name: "email",
      type: "email",
      required: true,
      autocomplete: "username",
    };

    /** Opens a sign-up that asks for `fields` too, and types what every one needs. */
    async function mountSignUp(...fields: LoginStepField[]): Promise<ZitadelLogin> {
      applySignInSettings({ fields: [EMAIL, ...fields] });
      const element = attachLogin(host);
      element.purpose = "register";
      element.steps = "one";
      await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="email"]'));
      type(element, "email", "alice@acme.com");
      type(element, PASSWORD_FIELD, "hunter2secure");
      return element;
    }

    /** The attributes of the sign-up the page sends. */
    async function sendSignUp(element: ZitadelLogin): Promise<unknown> {
      submit(element);
      const sent = await waitFor(() =>
        requestsOf("createSignUp").find(({ body }) => body.attributes !== undefined),
      );
      return sent.body.attributes;
    }

    it("captures <zl-select> and <zl-checkbox> values on submit", async () => {
      const element = await mountSignUp(
        {
          name: "maritalStatus",
          type: "select",
          required: false,
          validation: { enum: ["Single", "Married", "Divorced", "Widowed"] },
        },
        { name: "newsletterOptIn", type: "checkbox", required: false },
      );
      const select = element.shadowRoot?.querySelector<HTMLElement & { value?: string }>(
        'zl-select[name="maritalStatus"]',
      );
      const checkbox = element.shadowRoot?.querySelector<HTMLElement & { checked?: boolean }>(
        'zl-checkbox[name="newsletterOptIn"]',
      );
      select!.value = "Married";
      checkbox!.checked = true;

      // A checkbox maps to a JSON boolean property, so a ticked box submits the
      // real boolean `true` (not the "true"/"on" value token) to satisfy the
      // server's validation against the user schema.
      expect(await sendSignUp(element)).toEqual({
        email: "alice@acme.com",
        maritalStatus: "Married",
        newsletterOptIn: true,
      });
    });

    it("renders a date_time field as a local input and submits an RFC 3339 timestamp", async () => {
      vi.stubEnv("TZ", "Asia/Kolkata");
      onTestFinished(() => {
        vi.unstubAllEnvs();
      });
      const element = await mountSignUp({ name: "startsAt", type: "date_time", required: true });
      const field = await waitFor(() =>
        element.shadowRoot?.querySelector<ZlField>('zl-field[name="startsAt"]'),
      );
      await field.updateComplete;
      expect(field.shadowRoot?.querySelector("input")?.type).toBe("datetime-local");
      field.value = "2026-11-03T12:00";
      await field.updateComplete;

      expect(await sendSignUp(element)).toEqual({
        email: "alice@acme.com",
        startsAt: "2026-11-03T06:30:00.000Z",
      });
    });

    it.each([
      ["on the minute", "2026-11-03T06:30:00.000Z", "2026-11-03T12:00"],
      ["with seconds", "2026-11-03T06:30:15.000Z", "2026-11-03T12:00:15"],
      ["with an offset", "2026-11-03T12:00:00+05:30", "2026-11-03T12:00"],
    ])(
      "shows a date_time a provider sent %s in local time and keeps its instant",
      async (_, prefilled, shown) => {
        vi.stubEnv("TZ", "Asia/Kolkata");
        onTestFinished(() => {
          vi.unstubAllEnvs();
        });
        applySignInSettings({
          providers: [{ slug: "google", name: "Google" }],
          fields: [
            EMAIL,
            { name: "startsAt", type: "date_time", required: false },
            { name: "nickname", type: "text", required: true },
          ],
        });
        const element = document.createElement("zitadel-login") as ZitadelLogin;
        element.project = testProject;
        element.resumeAttemptId = mock.returnFromProvider({
          provider: "google",
          email: "alice@acme.com",
          attributes: { startsAt: prefilled },
        });
        host.appendChild(element);
        const field = await waitFor(() =>
          element.shadowRoot?.querySelector<ZlField>('zl-field[name="startsAt"]'),
        );
        await field.updateComplete;
        expect(field.shadowRoot?.querySelector("input")?.value).toContain(shown);

        type(element, "nickname", "Al");
        submit(element);

        const sent = await waitFor(() =>
          requestsOf("verifySignIn").find(({ body }) => body.attributes !== undefined),
        );
        expect(sent.body.attributes).toEqual({
          email: "alice@acme.com",
          nickname: "Al",
          startsAt: new Date(prefilled).toISOString(),
        });
      },
    );

    it("submits an unticked checkbox as boolean false", async () => {
      // An untouched optional checkbox must submit real `false`, not "" — the
      // schema validates the property as a boolean and rejects an empty string.
      const element = await mountSignUp({
        name: "newsletterOptIn",
        type: "checkbox",
        required: false,
      });

      expect(await sendSignUp(element)).toEqual({
        email: "alice@acme.com",
        newsletterOptIn: false,
      });
    });

    it("omits what the person left empty instead of submitting an empty string", async () => {
      // An optional select renders a leading empty placeholder option, so an
      // untouched field holds "". "" is not a member of the enum, so sending it
      // would fail the server's validation. An empty text would be stored as one.
      const element = await mountSignUp(
        {
          name: "maritalStatus",
          type: "select",
          required: false,
          validation: { enum: ["Single", "Married"] },
        },
        { name: "nickname", type: "text", required: false },
      );

      expect(await sendSignUp(element)).toEqual({ email: "alice@acme.com" });
    });
  });
});

/**
 * The heading of the server-failure banner. The default template looks the already localized
 * heading and body up again, so the fixture maps each to itself and the lookup finds it.
 */
const SERVER_FAILURE_HEADING = "We couldn't complete your sign in.";

/** The body of the server-failure banner, which the template looks up the same way. */
const SERVER_FAILURE_BODY = String(en["error.sign_in_server.body"]);

/** The locale that lets the server-failure banner's heading and body resolve to themselves. */
const SERVER_FAILURE_LOCALES = {
  en: {
    [SERVER_FAILURE_HEADING]: SERVER_FAILURE_HEADING,
    [SERVER_FAILURE_BODY]: SERVER_FAILURE_BODY,
  },
};

describe("<zitadel-login preview-state>", () => {
  let host: HTMLDivElement;

  beforeAll(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.innerHTML = "";
  });

  async function mountPreview(
    state: ZitadelLogin["previewState"],
    resumeAttemptId = "",
  ): Promise<ZitadelLogin> {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    element.resumeAttemptId = resumeAttemptId;
    element.previewState = state;
    element.locales = SERVER_FAILURE_LOCALES;
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-card"));
    return element;
  }

  /** The operations the mock saw. */
  function requests(): string[] {
    return mock.getCaptured().map((entry) => entry.kind);
  }

  it("starts a real sign-in and shows its first step in the default state", async () => {
    const element = await mountPreview("default");

    expect(element.shadowRoot?.querySelector('zl-field[name="email"]')).not.toBeNull();
    expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
    expect(requests()).toEqual(["createSignIn"]);
  });

  it("flags every required field in the validation_error state", async () => {
    const element = await mountPreview("validation_error");

    const field = await waitFor(() => {
      const candidate = element.shadowRoot?.querySelector('zl-field[name="email"][invalid]');
      return candidate?.getAttribute("error") ? candidate : null;
    });
    // The server's own key, localised the way a real rejection is.
    expect(field.getAttribute("error")).toBe("Please enter an email address");
    expect(element.shadowRoot?.textContent).not.toContain("error.email_required");
  });

  it("shows the server-failure banner in the submission_error state", async () => {
    const element = await mountPreview("submission_error");

    const alert = await waitFor(() =>
      element.shadowRoot?.querySelector<ZlAlert>("zl-alert[data-zl-step-error]"),
    );
    expect(alert.getAttribute("heading")).toBe(SERVER_FAILURE_HEADING);
    expect(alert.textContent).toContain("Please try again in a few minutes");
    expect(element.shadowRoot?.querySelector("zl-field[invalid]")).toBeNull();
  });

  it("holds the busy treatment in the loading state", async () => {
    const element = await mountPreview("loading");

    await waitFor(() => (element.getAttribute("aria-busy") === "true" ? element : null));
    expect(element.shadowRoot?.querySelector("form")?.getAttribute("aria-busy")).toBe("true");
    // Still the served step underneath, not a loader slot.
    expect(element.shadowRoot?.querySelector('zl-field[name="email"]')).not.toBeNull();
  });

  it("paints the terminal screen in the success state without completing anything", async () => {
    const completeEvents: Event[] = [];
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.addEventListener("zitadel-login-complete", (event) => completeEvents.push(event));
    element.purpose = "login";
    element.project = testProject;
    element.previewState = "success";
    element.postSignInUrl = "/admin";
    host.appendChild(element);

    await waitFor(() =>
      element.shadowRoot?.textContent?.includes("You're signed in") ? element : null,
    );
    expect(element.shadowRoot?.querySelector("zl-field")).toBeNull();
    expect(element.shadowRoot?.querySelector("zl-card.zl-card--terminal")).not.toBeNull();
    expect(completeEvents).toHaveLength(0);
    // No handoff exchange: the only request is the start.
    expect(requests()).toEqual(["createSignIn"]);
  });

  it("submits nothing: Enter, actions and back are dropped", async () => {
    const element = await mountPreview("default");
    type(element, "email", "alice@acme.com");

    submit(element);
    submit(element, "register");
    element.shadowRoot
      ?.querySelector("form")
      ?.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
    // Give any submit that slipped through time to reach the network.
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(requests()).toEqual(["createSignIn"]);
    expect(element.shadowRoot?.querySelector('zl-field[name="email"]')).not.toBeNull();
    // Enter did not run the client-side required gate either: the state the
    // preview was asked for is what stays on screen.
    expect(element.shadowRoot?.querySelector("zl-field[invalid]")).toBeNull();
  });

  it("follows a submit that lands after preview is switched on", async () => {
    const element = await mountPreview("");
    const { released, release } = gate();
    mock.delayNextSignInCallUntil(released);
    submit(element, "register");
    await waitFor(() => (requests().includes("createSignUp") ? true : null));

    element.previewState = "default";
    await element.updateComplete;
    release();
    await waitFor(() => (viewOf(element).step.name === "register" ? true : null));

    // The step the login moved to is what the states derive from now.
    element.previewState = "validation_error";
    await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="email"][invalid]'));
    expect(viewOf(element).step.name).toBe("register");
  });

  it("closes an open passkey prompt when preview is switched on, and opens none", async () => {
    const { get } = holdWebAuthn();
    const element = await mountPreview("");
    submit(element, "passkey");
    await waitFor(() => (get.mock.calls.length === 1 ? true : null));

    element.previewState = "default";
    await element.updateComplete;
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
    expect(get.mock.calls[0]?.[0]?.signal?.aborted).toBe(true);
    expect(get).toHaveBeenCalledTimes(1);
  });

  it("follows no link, not even one that an atom renders", async () => {
    applyBranding({
      liquid_template:
        '<zl-card><a href="#help"><b>Help</b></a><zl-pill href="#help">Help</zl-pill></zl-card>',
    });
    const element = await mountPreview("default");
    /** Clicks both links and tells which of them the element keeps the browser from following. */
    const stopped = (click: "click" | "auxclick"): (boolean | undefined)[] => {
      const root = element.shadowRoot;
      return [
        root?.querySelector("a b"),
        root?.querySelector("zl-pill")?.shadowRoot?.querySelector("a"),
      ].map((link) => {
        let prevented: boolean | undefined;
        const read = (event: Event) => {
          prevented = event.defaultPrevented;
          event.preventDefault();
        };
        document.addEventListener(click, read, { once: true });
        link?.dispatchEvent(
          new MouseEvent(click, { bubbles: true, cancelable: true, composed: true }),
        );
        return prevented;
      });
    };

    expect(stopped("click")).toEqual([true, true]);
    expect(stopped("auxclick")).toEqual([true, true]);

    element.previewState = "";
    await element.updateComplete;
    expect(stopped("click")).toEqual([false, false]);
    expect(stopped("auxclick")).toEqual([false, false]);
  });

  it("takes no history entry for a step that can go back", async () => {
    const pushState = vi.spyOn(history, "pushState");
    try {
      await mountPreview("default", conflictedAttempt());

      // No sentinel: the browser's back gesture stays the host page's own.
      const sentinels = pushState.mock.calls.filter(
        ([state]) => (state as { zl?: boolean } | null)?.zl === true,
      );
      expect(sentinels).toHaveLength(0);
    } finally {
      pushState.mockRestore();
    }
  });

  /**
   * A sign-in that opens on a step the browser's back gesture can leave: the
   * account a provider named belongs to somebody, who has to prove it.
   */
  function conflictedAttempt(): string {
    applySignInSettings({ providers: [{ slug: "google", name: "Google" }] });
    return mock.returnFromProvider({ provider: "google", email: "exists@example.com" });
  }

  function sentinelPushes(pushState: { mock: { calls: unknown[][] } }): number {
    return pushState.mock.calls.filter(([state]) => (state as { zl?: boolean } | null)?.zl === true)
      .length;
  }

  it("gives the history entry back when preview is switched on in a running sign-in", async () => {
    const pushState = vi.spyOn(history, "pushState");
    const back = vi.spyOn(history, "back");
    try {
      const element = await mountPreview("", conflictedAttempt());
      expect(sentinelPushes(pushState)).toBe(1);

      element.previewState = "default";
      await element.updateComplete;

      // The entry is retired, so a back press leaves the page as it would
      // without the element rather than being caught and dropped.
      expect(back).toHaveBeenCalledTimes(1);
      await new Promise((resolve) => setTimeout(resolve, 20));
      expect(sentinelPushes(pushState)).toBe(1);
    } finally {
      pushState.mockRestore();
      back.mockRestore();
    }
  });

  it("takes the history entry when preview is switched off on a step that can go back", async () => {
    const pushState = vi.spyOn(history, "pushState");
    try {
      const element = await mountPreview("default", conflictedAttempt());
      expect(sentinelPushes(pushState)).toBe(0);

      element.previewState = "";
      await element.updateComplete;

      expect(sentinelPushes(pushState)).toBe(1);
    } finally {
      pushState.mockRestore();
      history.back();
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
  });

  it("offers validation_error only for a step with a required field to flag", () => {
    const step = (fields: LoginField[]): LoginStep => ({
      name: "identifier",
      purpose: "login",
      texts: { title_key: "identifier.title", description_key: "identifier.description" },
      fields,
      actions: [],
    });

    expect(
      loginPreviewStatesFor(
        step([
          { name: "email", type: "email", text_key: "identifier.field.email", required: true },
        ]),
      ),
    ).toContain("validation_error");
    // A checkbox the user must tick is flagged when left unticked.
    expect(
      loginPreviewStatesFor(
        step([
          {
            name: "terms",
            type: "checkbox",
            text_key: "profile.field.terms",
            required: true,
            validation: { const: true },
          },
        ]),
      ),
    ).toContain("validation_error");
    // An optional field, a required checkbox without `const: true`, or no
    // fields at all: an empty submit flags nothing, so the state would look
    // like `default`.
    expect(
      loginPreviewStatesFor(
        step([
          { name: "nickname", type: "text", required: false, text_key: "profile.field.nickname" },
          { name: "terms", type: "checkbox", text_key: "profile.field.terms", required: true },
        ]),
      ),
    ).toEqual(["default", "submission_error", "loading", "success"]);
    expect(loginPreviewStatesFor(step([]))).not.toContain("validation_error");
  });

  it("signs in for real when the value is not a known state", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      const element = await mountPreview("validation-error" as ZitadelLogin["previewState"]);

      expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
      expect(warn).toHaveBeenCalledWith(
        expect.stringContaining('preview-state="validation-error"'),
      );

      type(element, "email", "alice@acme.com");
      submit(element);
      await waitFor(() => element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`));
    } finally {
      warn.mockRestore();
    }
  });

  it("switches state in place, without starting another sign-in", async () => {
    const element = await mountPreview("default");

    element.previewState = "validation_error";
    await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="email"][invalid]'));

    element.previewState = "default";
    await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="email"]:not([invalid])'));
    expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
    expect(requests()).toEqual(["createSignIn"]);
  });
});

describe("<zitadel-login preview-state> repaint", () => {
  let host: HTMLDivElement;

  beforeAll(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.innerHTML = "";
  });

  it("keeps typed input and leaves focus alone when the state changes", async () => {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    element.previewState = "default";
    element.locales = SERVER_FAILURE_LOCALES;
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="email"]'));
    type(element, "email", "alice@acme.com");
    // Focus sits with the operator's control outside the element.
    const control = document.createElement("button");
    document.body.appendChild(control);
    control.focus();

    element.previewState = "submission_error";
    await waitFor(() => element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]"));
    await element.updateComplete;

    const field = element.shadowRoot?.querySelector<HTMLElement & { formValue: string }>(
      'zl-field[name="email"]',
    );
    expect(field?.formValue).toBe("alice@acme.com");
    expect(document.activeElement).toBe(control);
    control.remove();
  });
});

describe("<zitadel-login> resume-attempt-id", () => {
  it.each([undefined, null, ""])("reads %j as no sign-in", async (value) => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    const element = await mount(host);
    element.resumeAttemptId = "att_123";
    expect(element.resumeAttemptId).toBe("att_123");

    element.resumeAttemptId = value;

    expect(element.resumeAttemptId).toBe("");
  });

  it("reads a removed attribute as no sign-in", async () => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    const element = await mount(host);
    element.setAttribute("resume-attempt-id", "att_123");
    expect(element.resumeAttemptId).toBe("att_123");

    element.removeAttribute("resume-attempt-id");

    expect(element.resumeAttemptId).toBe("");
  });
});

describe("<zitadel-login> unset public properties", () => {
  type Declaration = { attribute?: string | boolean; state?: boolean };
  type Props = Record<string, unknown>;
  const create = () => document.createElement("zitadel-login");
  const declared = (
    customElements.get("zitadel-login") as unknown as {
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
