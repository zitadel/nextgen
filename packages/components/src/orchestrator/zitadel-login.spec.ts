import { webcrypto } from "node:crypto";
import {
  applyBranding,
  applyPasskey,
  applyTerminalResume,
  clearBranding,
  clearPasskey,
  clearTerminalResume,
  PASSWORD_FIELD,
  setupMockHandlers,
  type CapturedRequest,
  type MockHandle,
} from "@zitadel/api-mock";
/**
 * jsdom-friendly integration tests for `<zitadel-login>`. Network calls go
 * through the typed `@zitadel/api` fetch client; we intercept them
 * with `msw/node` driven by the shared xstate flow walker in
 * `@zitadel/api-mock`.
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
  it,
  onTestFinished,
  vi,
  type MockInstance,
} from "vitest";

import "./zitadel-login.js";
import type { ZlAlert } from "../atoms/zl-alert.js";
import type { ZlField } from "../atoms/zl-field.js";
import type { CreateFlow201, CreateFlow201StepFieldsItem } from "@zitadel/api/generated/model";
import { loginPreviewStatesFor, type ZitadelLogin } from "./zitadel-login.js";
import { de } from "./locales/de.js";
import { en } from "./locales/en.js";

const API_BASE = "https://flow.test.invalid";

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

/**
 * Walks the login path the real default flow defines, which the api-mock now
 * mirrors: `identifier` (email) → `password` → `done`. Two round trips, so
 * callers must await the password step rendering between them.
 *
 * The credential is keyed by the schema pointer {@link PASSWORD_FIELD}, exactly
 * as the server emits and requires it — submitting a plain `password` key makes
 * the real backend answer `req.invalid`.
 */
async function advanceMockLoginFlow(
  element: ZitadelLogin,
  email = "alice@acme.com",
): Promise<void> {
  type(element, "email", email);
  submit(element);
  // The identifier submit swaps in the password step; wait for its field to
  // exist before typing into it, or the value lands on the previous step.
  await waitFor(() => element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`));
  type(element, PASSWORD_FIELD, "hunter2");
  submit(element);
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

/**
 * A request the mock holds until the test releases it.
 */
type Held = { readonly release: () => void };

/**
 * Holds the mock's next flow submit until released.
 *
 * @returns The handle that releases it.
 */
function holdNextSubmit(): Held {
  let release = () => {};
  mock.delayNextSubmitUntil(
    new Promise<void>((resolve) => {
      release = resolve;
    }),
  );
  return { release: () => release() };
}

/**
 * Holds the mock's next flow start until released.
 *
 * @returns The handle that releases it.
 */
function holdNextFlowStart(): Held {
  let release = () => {};
  mock.delayNextFlowStartUntil(
    new Promise<void>((resolve) => {
      release = resolve;
    }),
  );
  return { release: () => release() };
}

/**
 * Holds the next step read (`GET /flows/{id}`) until released, then lets the mock answer it.
 *
 * @returns Releases the held read.
 */
function holdNextStepGet(): () => void {
  let release!: () => void;
  const held = new Promise<void>((resolve) => (release = resolve));
  server.use(
    http.get(
      "*/flows/:id",
      async () => {
        await held;
      },
      { once: true },
    ),
  );
  return release;
}

/**
 * Holds the mock's next handoff exchange until released.
 *
 * @returns The handle that releases it.
 */
function holdNextExchange(): Held {
  let release = () => {};
  mock.delayNextExchangeUntil(
    new Promise<void>((resolve) => {
      release = resolve;
    }),
  );
  return { release: () => release() };
}

/**
 * Counts the submits the mock received.
 *
 * @returns How many flow submits reached the mock.
 */
function submitsCaptured(): number {
  return mock.getCaptured().filter((request) => request.kind === "submitFlowStep").length;
}

/**
 * Replaces `window.location` with one that records where `assign()` was asked to go, for the
 * rest of the test.
 *
 * @returns The targets navigated to, in order.
 */
function recordNavigations(): string[] {
  const visited: string[] = [];
  const { location } = window;
  Object.defineProperty(window, "location", {
    configurable: true,
    value: {
      ...location,
      assign: (url: string) => {
        visited.push(url);
      },
    },
  });
  onTestFinished(() => {
    Object.defineProperty(window, "location", { configurable: true, value: location });
  });
  return visited;
}

describe("<zitadel-login> against the typed Flow API", () => {
  let host: HTMLDivElement;

  beforeAll(() => {
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.innerHTML = "";
  });

  describe("zitadel-flow-input", () => {
    type FieldKind = CreateFlow201StepFieldsItem["type"];

    const TYPED_VALUE = "s3cret";

    /** Serves a first step that holds a single field `f` of the given kind and autocomplete. */
    function serveStepWithField(kind: FieldKind, autocomplete?: string): void {
      const step: CreateFlow201["step"] = {
        name: "challenge",
        texts: { title_key: "identifier.title" },
        fields: [{ name: "f", type: kind, text_key: "identifier.field.email", autocomplete }],
        actions: [{ name: "submit", kind: "submit", text_key: "submit.signin", primary: true }],
        gates: {},
      };
      const body: CreateFlow201 = {
        id: "flow_test",
        session_id: "sess_test",
        session_token: "st_test",
        step,
        branding: {},
      };
      server.use(
        http.post("*/flows", () => HttpResponse.json(body, { status: 201 }), { once: true }),
      );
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
      "does not dispatch zitadel-flow-input for $description",
      async ({ kind, autocomplete }) => {
        // Arrange
        const heardOnPage = vi.fn();
        const host = document.body.appendChild(document.createElement("div"));
        serveStepWithField(kind, autocomplete);
        document.addEventListener("zitadel-flow-input", heardOnPage);
        onTestFinished(() => {
          document.removeEventListener("zitadel-flow-input", heardOnPage);
          host.remove();
        });
        const element = await mount(host);
        await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="f"]'));

        // Act
        type(element, "f", TYPED_VALUE);

        // Assert
        expect(heardOnPage).not.toHaveBeenCalled();
      },
    );

    it.each(PLAIN_FIELD_CASES)(
      "dispatches zitadel-flow-input with name and value for $description",
      async ({ kind, autocomplete }) => {
        // Arrange
        const heardOnPage = vi.fn();
        const host = document.body.appendChild(document.createElement("div"));
        serveStepWithField(kind, autocomplete);
        document.addEventListener("zitadel-flow-input", heardOnPage);
        onTestFinished(() => {
          document.removeEventListener("zitadel-flow-input", heardOnPage);
          host.remove();
        });
        const element = await mount(host);
        await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="f"]'));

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

  it("starts a flow on mount and renders the first step", async () => {
    const element = await mount(host);
    const root = element.shadowRoot;
    expect(root).toBeTruthy();
    // The default flow's identifier step collects the email only; the
    // credential lives on its own step (see `advanceMockLoginFlow`).
    const fields = root?.querySelectorAll("zl-field") ?? [];
    expect(fields.length).toBe(1);
    expect(fields[0]?.getAttribute("name")).toBe("email");
  });

  it("advances from the identifier step to the credential step", async () => {
    const element = await mount(host);
    type(element, "email", "alice@acme.com");
    submit(element);

    const field = await waitFor(() =>
      element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`),
    );
    expect(field.getAttribute("type")).toBe("password");
    // The identifier submit carries only what that step declared.
    const submitted = mock
      .getCaptured()
      .find(
        (request): request is CapturedRequest & { kind: "submitFlowStep" } =>
          request.kind === "submitFlowStep",
      );
    expect(submitted?.body.fields).toEqual({ email: "alice@acme.com" });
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

  it("starts a flow from project-id / proxy-path attributes with no global config", async () => {
    // Clear the global so the attributes are the only thing that can configure
    // the element — proves declarative HTML config works on its own.
    _resetConfigForTesting();
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.setAttribute("project-id", "demo-project");
    element.setAttribute("proxy-path", API_BASE);
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    expect(mock.getCaptured()[0]).toEqual({
      kind: "createFlow",
      body: { purpose: "login", project_id: "demo-project" },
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
      kind: "createFlow",
      body: { purpose: "login", project_id: "demo-project" },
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
      kind: "createFlow",
      body: { purpose: "login", project_id: "demo-project" },
    });
  });

  it("sends flow_definition_name when flow-name is set", async () => {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject;
    element.setAttribute("flow-name", "kiosk-login");
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

    // Exact match: nothing but the three keys — the default (no flow-name)
    // body shape is pinned by the startup tests above.
    expect(mock.getCaptured()[0]).toEqual({
      kind: "createFlow",
      body: {
        purpose: "login",
        project_id: "demo-project",
        flow_definition_name: "kiosk-login",
      },
    });
  });

  it("explains a flow-name that matches no active flow definition", async () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    // The server envelope only says "not found" — the orchestrator owns
    // knowing the name came from its `flow-name` attribute.
    server.use(
      http.post(
        "*/flows",
        () =>
          HttpResponse.json(
            {
              code: "flowdef.not_found",
              message: "flow definition: not found",
            },
            { status: 404 },
          ),
        { once: true },
      ),
    );
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject;
    element.setAttribute("flow-name", "no-such-flow");
    host.appendChild(element);

    await waitFor(() => element.shadowRoot?.querySelector("zl-alert"));
    const text = element.shadowRoot?.querySelector("zl-alert")?.textContent ?? "";
    expect(text).toContain('flow-name="no-such-flow"');
    expect(text).toContain("zitadel deploy");
    expect(logged).toHaveBeenCalledWith("[zitadel-login]", expect.any(Error));
    logged.mockRestore();
  });

  it("explains a flow-name that does not serve the requested purpose", async () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    server.use(
      http.post(
        "*/flows",
        () =>
          HttpResponse.json(
            {
              code: "flowdef.purpose_mismatch",
              message: "flow definition: does not serve requested purpose",
            },
            { status: 400 },
          ),
        { once: true },
      ),
    );
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject;
    element.setAttribute("flow-name", "register-only");
    host.appendChild(element);

    await waitFor(() => element.shadowRoot?.querySelector("zl-alert"));
    const text = element.shadowRoot?.querySelector("zl-alert")?.textContent ?? "";
    expect(text).toContain('flow-name="register-only"');
    expect(text).toContain('purpose "login"');
    expect(logged).toHaveBeenCalledWith("[zitadel-login]", expect.any(Error));
    logged.mockRestore();
  });

  describe("explains a misconfigured element from the server's envelope", () => {
    let logged: MockInstance<typeof console.error>;

    beforeEach(() => {
      logged = vi.spyOn(console, "error").mockImplementation(() => {});
    });

    afterEach(() => {
      logged.mockRestore();
    });

    /** Mounts an element whose flow start the server answers with `body` and `status`. */
    const startRefused = async (
      body: Record<string, unknown>,
      status: number,
      attributes: Record<string, string> = {},
    ) => {
      server.use(http.post("*/flows", () => HttpResponse.json(body, { status }), { once: true }));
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

    it("names the purpose and lists the valid ones", async () => {
      const text = await startRefused(invalid("purpose"), 400, { purpose: "signin" });
      expect(text).toContain('purpose="signin" is not a flow purpose');
      expect(text).toContain("login, register, recovery, profiling, reauth, link_account");
    });

    it("names a flow-name the server's pattern refuses", async () => {
      const text = await startRefused(invalid("flow_definition_name"), 400, {
        "flow-name": "New_Login",
      });
      expect(text).toContain('flow-name="New_Login" is not a flow name');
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

    it("names the purpose no active flow serves when no flow-name is set", async () => {
      const text = await startRefused(
        { code: "flowdef.not_found", message: "flow definition: not found" },
        404,
        { purpose: "recovery" },
      );
      expect(text).toContain('no active flow definition serves purpose "recovery"');
      expect(text).not.toContain("flow-name");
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
      const text = await startRefused(invalid("schema_version"), 400);
      expect(text).toContain("fails base validation");
    });
  });

  it("submits with {session_token, action, fields} and applies the next step", async () => {
    const element = await mount(host);

    // `advanceMockLoginFlow` feeds the `zl-input`/`zl-submit` events the
    // orchestrator listens for — the same ones form-associated `<zl-field>`
    // instances dispatch in a real browser. We sidestep the form-association
    // code path because jsdom only partially implements `ElementInternals`.
    await advanceMockLoginFlow(element);

    await waitFor(() => {
      const title = element.shadowRoot?.querySelector(".zl-card-title");
      return title?.textContent?.includes("You're signed in") ? title : null;
    });

    const submits = mock
      .getCaptured()
      .filter(
        (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
          req.kind === "submitFlowStep",
      );
    // One submit per step of the split flow, each carrying only that step's
    // own declared fields — the credential never rides along with the email.
    expect(submits).toHaveLength(2);
    expect(submits[0]?.body).toMatchObject({
      action: "submit",
      fields: { email: "alice@acme.com" },
    });
    expect(submits[1]?.body).toMatchObject({
      action: "submit",
      fields: { [PASSWORD_FIELD]: "hunter2" },
    });
    expect(submits.every((req) => typeof req.body.session_token === "string")).toBe(true);
  });

  it("emits zitadel-flow-complete when the step ends with `complete: show`", async () => {
    const element = await mount(host);
    const completeEvents: CustomEvent[] = [];
    element.addEventListener("zitadel-flow-complete", (event: Event) =>
      completeEvents.push(event as CustomEvent),
    );

    await advanceMockLoginFlow(element);
    await waitFor(() => (completeEvents.length > 0 ? completeEvents : null));
    expect(completeEvents[0]?.detail).toEqual(expect.objectContaining({ behavior: "show" }));
    expect(completeEvents[0]?.detail.handoff_token).toBeTruthy();
  });

  it("waits for work a zitadel-flow-complete listener registers before navigating", async () => {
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
      element.addEventListener("zitadel-flow-complete", (event) => {
        completed();
        if (event instanceof CustomEvent) {
          event.detail.waitUntil(
            new Promise((resolve) => finish.signal.addEventListener("abort", resolve)),
          );
        }
      });

      await advanceMockLoginFlow(element);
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

      await advanceMockLoginFlow(element);
      await waitFor(() => (assign.mock.calls.length > 0 ? assign : null));

      // The host's own signed-in screen is next; a "you are signed in" card
      // here would be the second confirmation of one sign-in.
      expect(element.shadowRoot?.querySelector("zl-card")).toBeNull();
      expect(element.shadowRoot?.querySelector('slot[name="loader"]')).not.toBeNull();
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
      element.addEventListener("zitadel-flow-error", (e) =>
        errors.push((e as CustomEvent).detail.message),
      );

      await advanceMockLoginFlow(element);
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
    // flow's last word and must render.
    const element = await mount(host);
    await advanceMockLoginFlow(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-card"));
    expect(element.shadowRoot?.querySelector("zl-card")).not.toBeNull();
  });

  it("exchanges the handoff token and navigates when post-sign-in-url is set", async () => {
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

      await advanceMockLoginFlow(element);

      await waitFor(() => (assign.mock.calls.length > 0 ? assign : null));
      expect(assign).toHaveBeenCalledWith("/admin");
      const exchanges = mock
        .getCaptured()
        .filter(
          (req): req is Extract<CapturedRequest, { kind: "exchangeHandoff" }> =>
            req.kind === "exchangeHandoff",
        );
      expect(exchanges).toHaveLength(1);
      expect(exchanges[0]?.body.handoff_token).toBeTruthy();
      expect(exchanges[0]?.projectId).toBe("demo-project");
    } finally {
      Object.defineProperty(window, "location", {
        configurable: true,
        value: location,
      });
    }
  });

  it("reports a failed handoff exchange without navigating or showing the signed-in screen", async () => {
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
      element.addEventListener("zitadel-flow-error", failed);
      host.appendChild(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-field"));

      await advanceMockLoginFlow(element);

      await waitFor(() => (failed.mock.calls.length > 0 ? failed : null));
      await element.updateComplete;
      expect(failed).toHaveBeenCalledOnce();
      expect(assign).not.toHaveBeenCalled();
      expect(element.shadowRoot?.querySelector("zl-alert")?.textContent).toContain(
        "Session exchange is temporarily unavailable.",
      );
      expect(element.shadowRoot?.textContent).not.toContain("You're signed in");
      expect(element.getAttribute("aria-busy")).toBe("false");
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

      await advanceMockLoginFlow(element);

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
      await advanceMockLoginFlow(element);
      await waitFor(() => element.shadowRoot?.querySelector("zl-card"));

      expect(assign).not.toHaveBeenCalled();
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: location });
      history.replaceState(null, "", page);
    }
  });

  it("surfaces network errors via zitadel-flow-error", async () => {
    server.resetHandlers(http.post("*/flows", () => HttpResponse.error(), { once: true }));

    const errorEvents: CustomEvent[] = [];
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    element.addEventListener("zitadel-flow-error", (event: Event) =>
      errorEvents.push(event as CustomEvent),
    );
    host.appendChild(element);

    await waitFor(() => (errorEvents.length > 0 ? errorEvents : null), 3000);
    expect(errorEvents[0]?.detail.message).toBeTypeOf("string");
  });

  it("surfaces the server's error-envelope message on a req.invalid submit rejection", async () => {
    const element = await mount(host);
    const serverMessage =
      'origin "http://127.0.0.1:3000" is not allowed for this project (allowed: http://localhost:3000)';
    // Envelope-shaped 400 (no `step`), like the flow handler's passkey
    // origin-allowlist rejection — must bubble past submitStep's
    // flow-response unwrap and reach the user verbatim.
    server.use(
      http.post(
        "*/flows/*/submit",
        () => HttpResponse.json({ code: "req.invalid", message: serverMessage }, { status: 400 }),
        { once: true },
      ),
    );

    const errorEvents: CustomEvent[] = [];
    element.addEventListener("zitadel-flow-error", (event: Event) =>
      errorEvents.push(event as CustomEvent),
    );
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );

    await waitFor(() => (errorEvents.length > 0 ? errorEvents : null), 3000);
    expect(errorEvents[0]?.detail.message).toBe(serverMessage);
    await waitFor(() => element.shadowRoot?.querySelector("zl-alert"));
    expect(element.shadowRoot?.querySelector("zl-alert")?.textContent).toContain(serverMessage);
    // The failure keeps the login surface: the alert renders inside the same
    // page-shell/card chrome a step would, not bare on an otherwise empty
    // page — a misconfigured origin is the common trigger.
    const alert = element.shadowRoot?.querySelector("zl-alert");
    expect(alert?.closest("zl-card")).not.toBeNull();
    expect(alert?.closest("zl-page-shell")).not.toBeNull();
  });

  it("renders branding overlay applied via api-mock applyBranding", async () => {
    applyBranding({
      layout: "split",
      logo_url: "https://logo.example/img.svg",
    });
    await mount(host);
    const captured = mock.getCaptured();
    expect(captured[0]).toEqual({
      kind: "createFlow",
      body: { purpose: "login", project_id: "demo-project" },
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

  it("applies the answer of a submit a move in the DOM interrupted and moves focus into its step", async () => {
    const element = await mount(host);
    const released = holdNextSubmit();
    type(element, "email", "alice@acme.com");
    submit(element);
    await waitFor(() => submitsCaptured() === 1 || null);
    element.remove();
    released.release();
    await new Promise((resolve) => setTimeout(resolve, 50));
    host.appendChild(element);

    await waitFor(() =>
      element.shadowRoot?.activeElement?.matches(`zl-field[name="${PASSWORD_FIELD}"]`),
    );
  });

  it("finishes a resumed sign-in when moved in the DOM while the read that opens it was in flight", async () => {
    const visited = recordNavigations();
    applyTerminalResume();
    onTestFinished(() => clearTerminalResume());
    const release = holdNextStepGet();
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    element.resumeFlowId = "flow_finished";
    element.postSignInUrl = "/admin";
    host.appendChild(element);
    await waitFor(() => element.getAttribute("aria-busy") === "true" || null);

    element.remove();
    release();
    await waitFor(() => mock.getCaptured().some((r) => r.kind === "getFlowStep") || null);
    host.appendChild(element);

    await waitFor(() => visited.length > 0 || null);
    expect(visited).toStrictEqual(["/admin"]);
  });

  it("shows the flow whose start was in flight when moved in the DOM", async () => {
    const released = holdNextFlowStart();
    const element = attachLogin(host);
    await waitFor(() => mock.getCaptured().some((r) => r.kind === "createFlow") || null);
    element.remove();
    host.appendChild(element);
    released.release();
    await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="email"]'));

    expect(mock.getCaptured().filter((r) => r.kind === "createFlow")).toHaveLength(1);
  });

  it("reports no error for a flow start that answers after its removal", async () => {
    const released = holdNextFlowStart();
    const element = attachLogin(host);
    const errors: string[] = [];
    element.addEventListener("zitadel-flow-error", (event) => {
      errors.push((event as CustomEvent<{ message: string }>).detail.message);
    });
    await waitFor(() => mock.getCaptured().some((r) => r.kind === "createFlow") || null);
    element.remove();
    released.release();
    await new Promise((resolve) => setTimeout(resolve, 100));

    expect(errors).toStrictEqual([]);
  });

  it("does not navigate when the answer that finishes the sign-in arrives after removal", async () => {
    const visited = recordNavigations();
    const element = await mount(host);
    element.postSignInUrl = "/admin";
    type(element, "email", "alice@acme.com");
    submit(element);
    await waitFor(() => element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`));
    type(element, PASSWORD_FIELD, "hunter2");
    const released = holdNextSubmit();
    submit(element);
    await waitFor(() => submitsCaptured() === 2 || null);
    element.remove();
    released.release();
    await new Promise((resolve) => setTimeout(resolve, 300));

    expect(visited).toStrictEqual([]);
  });

  it("finishes the sign-in when moved in the DOM while the submit that completes it was in flight", async () => {
    const visited = recordNavigations();
    const element = await mount(host);
    element.postSignInUrl = "/admin";
    type(element, "email", "alice@acme.com");
    submit(element);
    await waitFor(() => element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`));
    type(element, PASSWORD_FIELD, "hunter2");
    const released = holdNextSubmit();
    submit(element);
    await waitFor(() => submitsCaptured() === 2 || null);

    element.remove();
    released.release();
    await new Promise((resolve) => setTimeout(resolve, 50));
    host.appendChild(element);

    await waitFor(() => visited.length > 0 || null);
    expect(visited).toStrictEqual(["/admin"]);
  });

  it("finishes the sign-in when moved in the DOM while the handoff exchange was in flight", async () => {
    const visited = recordNavigations();
    const element = await mount(host);
    element.postSignInUrl = "/admin";
    type(element, "email", "alice@acme.com");
    submit(element);
    await waitFor(() => element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`));
    type(element, PASSWORD_FIELD, "hunter2");
    const exchange = holdNextExchange();
    submit(element);
    await waitFor(() => mock.getCaptured().some((r) => r.kind === "exchangeHandoff") || null);

    element.remove();
    host.appendChild(element);
    exchange.release();

    await waitFor(() => visited.length > 0 || null);
    expect({
      visited,
      exchanges: mock.getCaptured().filter((r) => r.kind === "exchangeHandoff").length,
    }).toStrictEqual({ visited: ["/admin"], exchanges: 1 });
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
    element.addEventListener("zitadel-flow-error", (event) => {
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
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_id: "sess_test",
            session_token: "st_test",
            step: {
              name: "passkey-first",
              texts: { title_key: "identifier.title" },
              fields: [],
              actions: [
                {
                  name: "passkey",
                  text_key: "identifier.action.passkey",
                  primary: true,
                },
              ],
              gates: {},
            },
          },
          { status: 201 },
        ),
      ),
    );

    const element = attachLogin(host);

    await waitFor(() => element.shadowRoot?.querySelector('zl-button[action="passkey"]'));
    const passkeyButtons = element.shadowRoot!.querySelectorAll('zl-button[action="passkey"]');
    expect(passkeyButtons).toHaveLength(1);
    expect(passkeyButtons[0]?.getAttribute("hierarchy")).toBe("primary");
  });

  it("auto-submits challenge_response when zl-passkey-result is dispatched", async () => {
    const element = await mount(host);

    // Navigate to the passkey-login step by submitting action: "passkey"
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "passkey" },
      }),
    );

    // Wait for the passkey-login step (which contains a challenge)
    await waitFor(() => {
      const submits = mock
        .getCaptured()
        .filter(
          (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
            req.kind === "submitFlowStep",
        );
      return submits.some((s) => s.body.action === "passkey") ? submits : null;
    });

    // Pre-register the credential so the mock's passkey-login check passes.
    mock.registerCredential("mock-user@example.com", "cred_mock_123");

    // Simulate a successful WebAuthn ceremony by dispatching zl-passkey-result
    const mockProof = {
      id: "cred_mock_123",
      rawId: "Y3JlZF9tb2NrXzEyMw",
      type: "public-key",
      response: {
        authenticatorData: "AAAA",
        clientDataJSON: "BBBB",
        signature: "CCCC",
      },
    };
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-passkey-result", {
        bubbles: true,
        composed: true,
        detail: {
          challenge_id: "ch_mock_passkey_login",
          method: "passkey",
          proof: mockProof,
        },
      }),
    );

    // Wait for the flow to complete (done step)
    const completeEvents: CustomEvent[] = [];
    element.addEventListener("zitadel-flow-complete", (event: Event) =>
      completeEvents.push(event as CustomEvent),
    );
    await waitFor(() => (completeEvents.length > 0 ? completeEvents : null));

    // Assert the submit body includes challenge_response
    const submits = mock
      .getCaptured()
      .filter(
        (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
          req.kind === "submitFlowStep",
      );
    // Two submits: passkey action + challenge_response submit
    expect(submits.length).toBeGreaterThanOrEqual(2);
    const proofSubmit = submits.find((s) => s.body.challenge_response);
    expect(proofSubmit).toBeDefined();
    expect(proofSubmit?.body.action).toBe("passkey");
    expect(proofSubmit?.body.challenge_response).toEqual({
      challenge_id: "ch_mock_passkey_login",
      method: "passkey",
      proof: mockProof,
    });
  });

  it("does not restart a passkey registration challenge while submitting the proof", async () => {
    const originalCredentials = Object.getOwnPropertyDescriptor(navigator, "credentials");
    const originalPublicKeyCredential = Object.getOwnPropertyDescriptor(
      window,
      "PublicKeyCredential",
    );
    const create = vi.fn(() => Promise.race<PublicKeyCredential>([]));
    let releaseSubmit: (() => void) | undefined;

    Object.defineProperty(window, "PublicKeyCredential", {
      configurable: true,
      value: class PublicKeyCredentialStub {},
    });
    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: {
        create: create as unknown as CredentialsContainer["create"],
        get: vi.fn(),
      },
    });

    try {
      server.use(
        http.post(
          "*/flows/*/submit",
          () =>
            new Promise((resolve) => {
              releaseSubmit = () =>
                resolve(
                  HttpResponse.json({
                    id: "flow-1",
                    session_token: "token-1",
                    step: {
                      name: "done",
                      texts: {},
                      fields: [],
                      actions: [],
                      gates: {},
                      complete: { behavior: "show" },
                    },
                    branding: {},
                  }),
                );
            }),
        ),
      );

      const element = await mount(host);
      Reflect.set(element, "response", {
        id: "flow-1",
        session_id: "sess-1",
        session_token: "token-1",
        step: {
          name: "passkey-enroll",
          texts: { title_key: "passkey-enroll.title" },
          fields: [],
          actions: [],
          gates: {},
          challenge: {
            method: "passkey_register",
            challenge_id: "reg-1",
            options: {
              challenge: "AAAA",
              rp: { id: "localhost", name: "localhost" },
              user: {
                id: "dXNlcl8x",
                name: "alice@example.com",
                displayName: "alice@example.com",
              },
              pubKeyCredParams: [{ type: "public-key", alg: -7 }],
            },
          },
        },
        branding: {},
      });
      Reflect.set(element, "loading", false);
      await element.updateComplete;

      await waitFor(() => (create.mock.calls.length === 1 ? true : null));
      expect(element.shadowRoot?.querySelector("zl-passkey")).toBeTruthy();

      element.shadowRoot?.dispatchEvent(
        new CustomEvent("zl-passkey-result", {
          bubbles: true,
          composed: true,
          detail: {
            challenge_id: "reg-1",
            method: "passkey_register",
            proof: {
              id: "cred_mock_123",
              rawId: "Y3JlZF9tb2NrXzEyMw",
              type: "public-key",
              response: {
                attestationObject: "AAAA",
                clientDataJSON: "BBBB",
              },
            },
          },
        }),
      );

      await waitFor(() => (Reflect.get(element, "loading") === true ? true : null));
      await element.updateComplete;

      expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
      expect(create).toHaveBeenCalledTimes(1);
    } finally {
      releaseSubmit?.();
      if (originalCredentials) {
        Object.defineProperty(navigator, "credentials", originalCredentials);
      } else {
        delete (navigator as unknown as Record<string, unknown>).credentials;
      }
      if (originalPublicKeyCredential) {
        Object.defineProperty(window, "PublicKeyCredential", originalPublicKeyCredential);
      } else {
        delete (window as unknown as Record<string, unknown>).PublicKeyCredential;
      }
    }
  });

  it("re-renders with error and strips challenge on zl-passkey-error", async () => {
    const element = await mount(host);

    // Navigate to the passkey-login step
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "passkey" },
      }),
    );

    // Wait for the passkey-login step
    await waitFor(() => {
      const submits = mock
        .getCaptured()
        .filter(
          (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
            req.kind === "submitFlowStep",
        );
      return submits.some((s) => s.body.action === "passkey") ? submits : null;
    });

    // Allow the Lit render cycle to complete before dispatching the error
    await new Promise((resolve) => setTimeout(resolve, 50));

    // Simulate a cancelled WebAuthn ceremony
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-passkey-error", {
        bubbles: true,
        composed: true,
        detail: {
          challenge_id: "ch_mock_passkey_login",
          error: "The operation was cancelled.",
          aborted: true,
        },
      }),
    );

    // Wait for the error to be applied to the step
    await waitFor(() => {
      // Access the internal response — the step should have the error key
      // and the challenge should be stripped
      const root = element.shadowRoot;
      const alert = root?.querySelector("zl-alert");
      return alert ? alert : null;
    });

    // The step should still be passkey-login (no additional submits from the error)
    const postErrorSubmits = mock
      .getCaptured()
      .filter(
        (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
          req.kind === "submitFlowStep",
      );
    // Only the initial "passkey" action submit — no extra submit from the error handler
    expect(postErrorSubmits).toHaveLength(1);
    expect(postErrorSubmits[0]?.body.action).toBe("passkey");
  });

  it("shows the pending UI during a hung ceremony; cancel lands in the cancelled banner", async () => {
    const originalCredentials = Object.getOwnPropertyDescriptor(navigator, "credentials");
    const originalPublicKeyCredential = Object.getOwnPropertyDescriptor(
      window,
      "PublicKeyCredential",
    );
    // A ceremony that never resolves on its own — only the abort signal
    // (wired to the atom's Cancel button) can end it.
    const create = vi.fn(
      (arg: { signal?: AbortSignal }) =>
        new Promise<PublicKeyCredential>((_resolve, reject) => {
          arg.signal?.addEventListener("abort", () =>
            reject(new DOMException("aborted", "AbortError")),
          );
        }),
    );

    Object.defineProperty(window, "PublicKeyCredential", {
      configurable: true,
      value: class PublicKeyCredentialStub {},
    });
    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: {
        create: create as unknown as CredentialsContainer["create"],
        get: vi.fn(),
      },
    });

    try {
      const element = await mount(host);
      const submitsBefore = mock
        .getCaptured()
        .filter((req) => req.kind === "submitFlowStep").length;
      Reflect.set(element, "response", {
        id: "flow-1",
        session_id: "sess-1",
        session_token: "token-1",
        step: {
          name: "passkey-enroll",
          texts: { title_key: "passkey-enroll.title" },
          fields: [],
          actions: [],
          gates: {},
          challenge: {
            method: "passkey_register",
            challenge_id: "reg-1",
            options: {
              challenge: "AAAA",
              rp: { id: "localhost", name: "localhost" },
              user: {
                id: "dXNlcl8x",
                name: "alice@example.com",
                displayName: "alice@example.com",
              },
              pubKeyCredParams: [{ type: "public-key", alg: -7 }],
            },
          },
        },
        branding: {},
      });
      Reflect.set(element, "loading", false);
      await element.updateComplete;
      await waitFor(() => (create.mock.calls.length === 1 ? true : null));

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
      // The cancel click must not have produced a step submission.
      const submitsAfter = mock.getCaptured().filter((req) => req.kind === "submitFlowStep").length;
      expect(submitsAfter).toBe(submitsBefore);
    } finally {
      if (originalCredentials) {
        Object.defineProperty(navigator, "credentials", originalCredentials);
      } else {
        delete (navigator as unknown as Record<string, unknown>).credentials;
      }
      if (originalPublicKeyCredential) {
        Object.defineProperty(window, "PublicKeyCredential", originalPublicKeyCredential);
      } else {
        delete (window as unknown as Record<string, unknown>).PublicKeyCredential;
      }
    }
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

  it("preserves typed input when the server rejects a submit with a step-level error", async () => {
    const element = await mount(host);

    // Real backend behaviour on a validation error: 400 carrying the same
    // step shape with `fields.value` unset and `step.error` populated. We
    // override the mock's submit handler to mirror that wire shape.
    server.use(
      http.post("*/flows/*/submit", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "identifier",
              texts: { title_key: "identifier.title" },
              fields: [
                {
                  name: "email",
                  type: "email",
                  text_key: "identifier.field.email",
                  required: true,
                },
                {
                  name: "password",
                  type: "password",
                  text_key: "identifier.field.password",
                  required: true,
                },
              ],
              actions: [{ name: "submit", text_key: "submit.signin", primary: true }],
              gates: {},
              error: "error.email_invalid",
            },
            branding: {},
          },
          { status: 400 },
        ),
      ),
    );

    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-input", {
        bubbles: true,
        composed: true,
        detail: { name: "email", value: "bad-email" },
      }),
    );
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );

    // Wait until the inline error renders — confirms applyResponse ran.
    // `error.email_invalid` attaches to the email field via the
    // fieldErrorKeys routing.
    await waitFor(() => {
      const field = element.shadowRoot?.querySelector('zl-field[name="email"]');
      return field?.getAttribute("error") ? field : null;
    });
    // One more frame so the post-render applyValuesToFields callback fires.
    await new Promise((resolve) => requestAnimationFrame(() => resolve(null)));

    // Empty defaults from the re-rendered step must not wipe formValues.
    const emailField = element.shadowRoot?.querySelector<HTMLElement & { value?: string }>(
      'zl-field[name="email"]',
    );
    expect(emailField?.value).toBe("bad-email");
  });

  it("routes a field-validation error key inline on the field, not as a banner", async () => {
    const element = await mount(host);

    server.use(
      http.post("*/flows/*/submit", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "identifier",
              texts: { title_key: "identifier.title" },
              fields: [
                {
                  name: "email",
                  type: "email",
                  text_key: "identifier.field.email",
                  required: true,
                },
              ],
              actions: [{ name: "submit", text_key: "submit.signin", primary: true }],
              gates: {},
              error: "error.email_invalid",
            },
            branding: {},
          },
          { status: 400 },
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

    const field = await waitFor(() => {
      const candidate = element.shadowRoot?.querySelector('zl-field[name="email"][invalid]');
      return candidate?.getAttribute("error") ? candidate : null;
    });
    expect(field.getAttribute("error")).toBe("Please enter a valid email");
    // The raw key must not leak anywhere, and no banner renders.
    expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
    expect(element.shadowRoot?.textContent).not.toContain("error.email_invalid");
  });

  it("splits '; '-joined violation keys into one inline error per rendered field", async () => {
    const element = await mount(host);

    server.use(
      http.post("*/flows/*/submit", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "identifier",
              texts: { title_key: "identifier.title" },
              fields: [
                {
                  name: "email",
                  type: "email",
                  text_key: "identifier.field.email",
                  required: true,
                },
                {
                  name: "password",
                  type: "password",
                  text_key: "identifier.field.password",
                  required: true,
                },
              ],
              actions: [{ name: "submit", text_key: "submit.signin", primary: true }],
              gates: {},
              error: "error.email_invalid; error.password_min_length",
            },
            branding: {},
          },
          { status: 400 },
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

    // Both fields are rendered, so both violations route inline to their
    // control: email via the catalog-known `error.email_invalid` key, password
    // via the localised generic fallback for `error.password_min_length`. No
    // form-level banner renders.
    const password = await waitFor(() => {
      const candidate = element.shadowRoot?.querySelector('zl-field[name="password"][invalid]');
      return candidate?.getAttribute("error") ? candidate : null;
    });
    expect(password.getAttribute("error")).toBe("Password is too short.");
    const email = element.shadowRoot?.querySelector('zl-field[name="email"][invalid]');
    expect(email?.getAttribute("error")).toBe("Please enter a valid email");
    expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
  });

  it("surfaces an inline-routed key as a banner when the step lacks its field", async () => {
    const element = await mount(host);

    server.use(
      http.post("*/flows/*/submit", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "password",
              texts: { title_key: "password.title" },
              // No email field on this step — error.email_invalid has no
              // inline outlet, and formLevelError would suppress its
              // banner; the downgrade must keep it visible.
              fields: [
                {
                  name: "password",
                  type: "password",
                  text_key: "password.field.password",
                  required: true,
                },
              ],
              actions: [{ name: "submit", text_key: "submit.signin", primary: true }],
              gates: {},
              error: "error.email_invalid",
            },
            branding: {},
          },
          { status: 400 },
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

    const alert = await waitFor(() => {
      const candidate = element.shadowRoot?.querySelector("zl-alert");
      return candidate?.textContent?.includes("Please enter a valid email") ? candidate : null;
    });
    expect(alert).toBeTruthy();
    expect(element.shadowRoot?.querySelector("zl-field[invalid]")).toBeNull();
  });

  it("leaves unrecognised raw step errors verbatim in the banner", async () => {
    const element = await mount(host);

    server.use(
      http.post("*/flows/*/submit", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "identifier",
              texts: { title_key: "identifier.title" },
              fields: [
                {
                  name: "email",
                  type: "email",
                  text_key: "identifier.field.email",
                  required: true,
                },
              ],
              actions: [{ name: "submit", text_key: "submit.signin", primary: true }],
              gates: {},
              error: "not_a_key",
            },
            branding: {},
          },
          { status: 400 },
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

    const alert = await waitFor(() => {
      const candidate = element.shadowRoot?.querySelector("zl-alert");
      return candidate?.textContent?.includes("not_a_key") ? candidate : null;
    });
    expect(alert).toBeTruthy();
  });

  /** Drives the flow into a 400 step error; resolves once `ready` probes truthy. */
  async function mountWithStepError(
    hostEl: HTMLElement,
    error: string,
    ready: (element: ZitadelLogin) => Element | null | undefined,
  ): Promise<ZitadelLogin> {
    const element = await mount(hostEl);
    server.use(
      http.post("*/flows/*/submit", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "identifier",
              texts: { title_key: "identifier.title" },
              fields: [
                {
                  name: "email",
                  type: "email",
                  text_key: "identifier.field.email",
                  required: true,
                },
                {
                  name: "password",
                  type: "password",
                  text_key: "identifier.field.password",
                  required: true,
                },
              ],
              actions: [{ name: "submit", text_key: "submit.signin", primary: true }],
              gates: {},
              error,
            },
            branding: {},
          },
          { status: 400 },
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
    await waitFor(() => ready(element));
    return element;
  }

  function mountWithStepErrorBanner(hostEl: HTMLElement, error: string): Promise<ZitadelLogin> {
    return mountWithStepError(hostEl, error, (element) =>
      element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]"),
    );
  }

  function typeInto(element: ZitadelLogin, name: string, value: string): void {
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-input", {
        bubbles: true,
        composed: true,
        detail: { name, value },
      }),
    );
  }

  it("clears the step error banner when the user edits a field, keeping typed input", async () => {
    const element = await mountWithStepErrorBanner(host, "error.user_not_found");

    typeInto(element, "email", "fixed@acme.com");

    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();
    // No step rebuild happened: the typed value survives further keystrokes.
    typeInto(element, "email", "fixed2@acme.com");
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();
    const emailField = element.shadowRoot?.querySelector<HTMLElement & { value?: string }>(
      'zl-field[name="email"]',
    );
    expect(emailField?.value).toBe("fixed2@acme.com");
  });

  it("clears only the edited field's inline error", async () => {
    const element = await mountWithStepError(
      host,
      // Both keys are catalog-known and field-specific → both inline,
      // no banner.
      "error.email_invalid; error.password_required",
      (el) => el.shadowRoot?.querySelector('zl-field[name="email"][invalid]'),
    );

    const password = element.shadowRoot?.querySelector<HTMLElement & { invalid?: boolean }>(
      'zl-field[name="password"]',
    );
    expect(password?.invalid).toBe(true);

    typeInto(element, "email", "fixed@acme.com");

    const email = element.shadowRoot?.querySelector<HTMLElement & { invalid?: boolean }>(
      'zl-field[name="email"]',
    );
    expect(email?.invalid).toBe(false);
    // The untouched field keeps its inline error until it is edited too.
    expect(password?.invalid).toBe(true);
  });

  it("does not resurrect a dismissed banner during the loading re-render", async () => {
    const element = await mountWithStepErrorBanner(host, "error.user_not_found");
    typeInto(element, "email", "fixed@acme.com");
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();

    // Park the next submit so the loading re-render is observable.
    let releaseSubmit: (() => void) | undefined;
    server.use(
      http.post(
        "*/flows/*/submit",
        () =>
          new Promise((resolve) => {
            releaseSubmit = () =>
              resolve(
                HttpResponse.json({
                  id: "flow_test",
                  session_token: "st_test",
                  step: {
                    name: "done",
                    texts: {},
                    fields: [],
                    actions: [],
                    gates: {},
                    complete: "show",
                  },
                  branding: {},
                }),
              );
          }),
      ),
    );
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );
    await waitFor(() => (Reflect.get(element, "loading") === true ? true : null));
    await element.updateComplete;
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();
    releaseSubmit?.();
  });

  it("shows the banner again when the next response re-reports the error", async () => {
    const element = await mountWithStepErrorBanner(host, "error.user_not_found");
    typeInto(element, "email", "still-wrong@acme.com");
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();

    // The 400 handler from mountWithStepErrorBanner is still active: the
    // server re-reports the same error on the next submit.
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );
    await waitFor(() => element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]"));
  });

  it("keeps an explicitly dismissed banner away through the next loading render", async () => {
    const element = await mountWithStepErrorBanner(host, "error.user_not_found");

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

    let releaseSubmit: (() => void) | undefined;
    server.use(
      http.post(
        "*/flows/*/submit",
        () =>
          new Promise((resolve) => {
            releaseSubmit = () =>
              resolve(
                HttpResponse.json({
                  id: "flow_test",
                  session_token: "st_test",
                  step: {
                    name: "done",
                    texts: {},
                    fields: [],
                    actions: [],
                    gates: {},
                    complete: "show",
                  },
                  branding: {},
                }),
              );
          }),
      ),
    );
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );
    await waitFor(() => (Reflect.get(element, "loading") === true ? true : null));
    await element.updateComplete;
    expect(element.shadowRoot?.querySelector("zl-alert[data-zl-step-error]")).toBeNull();
    releaseSubmit?.();
  });

  it("sends declared step fields on submit even when the user typed nothing", async () => {
    const element = await mount(host);

    // Submit immediately without dispatching any zl-input. The wire body
    // must still include every field the current step declares — empty
    // strings if necessary — otherwise the backend skips required-checks
    // and challenge dispatch and silently advances on an empty payload.
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );

    await waitFor(() => {
      const submits = mock
        .getCaptured()
        .filter(
          (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
            req.kind === "submitFlowStep",
        );
      return submits.length > 0 ? submits : null;
    });

    const submits = mock
      .getCaptured()
      .filter(
        (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
          req.kind === "submitFlowStep",
      );
    // The identifier step declares only `email`.
    expect(submits[0]?.body.fields).toEqual({ email: "" });
  });

  describe("back-navigation (ADR 022)", () => {
    /** Navigate from identifier → register → register-password (has back action). */
    async function navigateToRegisterPassword(element: ZitadelLogin): Promise<void> {
      // identifier → register
      element.shadowRoot?.dispatchEvent(
        new CustomEvent("zl-submit", {
          bubbles: true,
          composed: true,
          detail: { action: "register" },
        }),
      );
      await waitFor(() => {
        const title = element.shadowRoot?.querySelector(".zl-card-title");
        return title?.textContent?.includes("Create") ? title : null;
      });

      // Fill required register fields
      for (const [name, value] of Object.entries({
        email: "alice@acme.com",
        given_name: "Alice",
        family_name: "Acme",
      })) {
        element.shadowRoot?.dispatchEvent(
          new CustomEvent("zl-input", {
            bubbles: true,
            composed: true,
            detail: { name, value },
          }),
        );
      }

      // register → register-password
      element.shadowRoot?.dispatchEvent(
        new CustomEvent("zl-submit", {
          bubbles: true,
          composed: true,
          detail: { action: "submit" },
        }),
      );
      await waitFor(() => element.shadowRoot?.querySelector('zl-field[type="password"]'));
    }

    const signupSubmits = () =>
      mock
        .getCaptured()
        .filter(
          (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
            req.kind === "submitFlowStep",
        );

    /** The element's current wire response and its applier, for steps the mock cannot produce. */
    const internals = (element: ZitadelLogin) =>
      element as unknown as {
        response: CreateFlow201;
        applyResponse(wire: CreateFlow201): Promise<void>;
      };

    const passwordValue = (element: ZitadelLogin) =>
      element.shadowRoot?.querySelector<ZlField>(`zl-field[name="${PASSWORD_FIELD}"]`)?.formValue;

    it.each([
      ["flow.cookie_expired", 401, false, "test signup failure"],
      ["flow.not_found", 404, false, "test signup failure"],
      ["internal", 500, true, en["error.signup_check_failed"]!],
      ["flow.rate_limited", 429, true, en["error.signup_rate_limited"]!],
      ["flow.proof_invalid", 403, true, en["error.signup_check_failed"]!],
    ])("routes signup refresh error %s correctly", async (code, status, retryable, text) => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      server.use(
        http.get("*/flows/:id", () =>
          HttpResponse.json({ code, message: "test signup failure" }, { status: status as number }),
        ),
      );
      const log = vi.spyOn(console, "error").mockImplementation(() => {});
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        submit(element);
        await waitFor(() => (element.shadowRoot?.textContent?.includes(text) ? true : null));
        expect(!!element.shadowRoot?.querySelector('zl-field[type="password"]')).toBe(retryable);
      } finally {
        log.mockRestore();
        warn.mockRestore();
      }
    });

    it("keeps the signup form when the step refresh loses its connection", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      server.use(http.get("*/flows/:id", () => HttpResponse.error(), { once: true }));
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        submit(element);
        await waitFor(() =>
          element.shadowRoot?.textContent?.includes(en["error.signup_check_failed"]!) ? true : null,
        );
        expect(passwordValue(element)).toBe("hunter2secure");
      } finally {
        warn.mockRestore();
      }
    });

    it("words a signup refusal in the widget's language", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      element.lang = "de";
      type(element, PASSWORD_FIELD, "hunter2secure");
      server.use(
        http.get("*/flows/:id", () =>
          HttpResponse.json(
            { code: "flow.rate_limited", message: "signup request limit reached" },
            { status: 429 },
          ),
        ),
      );
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        submit(element);
        await waitFor(() =>
          element.shadowRoot?.textContent?.includes(de["error.signup_rate_limited"]!) ? true : null,
        );
        expect(element.shadowRoot?.textContent).not.toContain("signup request limit reached");
      } finally {
        warn.mockRestore();
      }
    });

    it("keeps signup input after a solver failure and submits a fresh proof on retry", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      const derive = vi.spyOn(globalThis.crypto.subtle, "deriveBits");
      derive.mockRejectedValueOnce(new Error("Temporary signup check failure"));
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        submit(element);
        await waitFor(() =>
          element.shadowRoot?.textContent?.includes(en["error.signup_check_failed"]!) ? true : null,
        );
        expect(
          element.shadowRoot?.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`),
        ).not.toBeNull();
        submit(element);
        const request = await waitFor(() =>
          signupSubmits().find((r) => r.body.gate_proofs?.signup_pow),
        );
        expect(request).toMatchObject({
          kind: "submitFlowStep",
          body: {
            fields: { [PASSWORD_FIELD]: "hunter2secure" },
            gate_proofs: { signup_pow: expect.any(String) },
          },
        });
      } finally {
        derive.mockRestore();
        warn.mockRestore();
      }
    });

    it("says a sign-up needs a secure connection where the page has no crypto.subtle", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      // Kept before the override: in this environment `globalThis.crypto` is
      // Node's `webcrypto`, so reading `webcrypto.subtle` afterwards gives undefined.
      const { subtle } = globalThis.crypto;
      Object.defineProperty(globalThis.crypto, "subtle", { configurable: true, value: undefined });
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        submit(element);
        await waitFor(() =>
          element.shadowRoot?.textContent?.includes(en["error.signup_secure_connection"]!)
            ? true
            : null,
        );
        expect(passwordValue(element)).toBe("hunter2secure");
      } finally {
        Object.defineProperty(globalThis.crypto, "subtle", { configurable: true, value: subtle });
        warn.mockRestore();
      }
    });

    it("solves on a retry when the step was rendered before the server asked for a proof", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      // A server from before the signup gate rendered this step.
      const login = internals(element);
      await login.applyResponse({
        ...login.response,
        step: { ...login.response.step, gates: {} },
      });
      type(element, PASSWORD_FIELD, "hunter2secure");
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        submit(element);
        await waitFor(() =>
          element.shadowRoot?.textContent?.includes(en["error.signup_check_failed"]!) ? true : null,
        );
        expect(internals(element).response.step.gates.signup_pow).toBeDefined();
        submit(element);
        const request = await waitFor(() =>
          signupSubmits().find((r) => r.body.gate_proofs?.signup_pow),
        );
        expect(request.body.fields).toMatchObject({ [PASSWORD_FIELD]: "hunter2secure" });
      } finally {
        warn.mockRestore();
      }
    });

    it("submits without a proof when the refreshed step no longer asks for one", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      const { response } = internals(element);
      server.use(
        http.get(
          "*/flows/:id",
          () => HttpResponse.json({ ...response, step: { ...response.step, gates: {} } }),
          { once: true },
        ),
      );
      const before = signupSubmits().length;
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        submit(element);
        const request = await waitFor(() => signupSubmits()[before]);
        expect(request.body.gate_proofs).toBeUndefined();
        expect(request.body.fields).toMatchObject({ [PASSWORD_FIELD]: "hunter2secure" });
        // The mock still asks for a proof; wait out the refresh its refusal
        // starts, so no request of this flow reaches the next test.
        await waitFor(() =>
          element.shadowRoot?.textContent?.includes(en["error.signup_check_failed"]!) ? true : null,
        );
      } finally {
        warn.mockRestore();
      }
    });

    it("announces the step the flow moved to when the signup refresh finds another one", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      const { response } = internals(element);
      server.use(
        http.get(
          "*/flows/:id",
          () =>
            HttpResponse.json({
              ...response,
              step: { ...response.step, name: "elsewhere", gates: {} },
            }),
          { once: true },
        ),
      );
      const announced: string[] = [];
      element.addEventListener("zitadel-flow-step", (event) =>
        announced.push((event as CustomEvent<{ step: { name: string } }>).detail.step.name),
      );
      const before = signupSubmits().length;
      submit(element);
      await waitFor(() => (announced.includes("elsewhere") ? true : null));
      expect(internals(element).response.step.name).toBe("elsewhere");
      expect(signupSubmits()).toHaveLength(before);
    });

    it("shows the typed password during the signup check and sends an edit made meanwhile", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "first-password-1");
      const release = holdNextStepGet();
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
      const request = await waitFor(() =>
        signupSubmits().find((r) => r.body.gate_proofs?.signup_pow),
      );
      expect(request.body.fields).toMatchObject({ [PASSWORD_FIELD]: "second-password-2" });
    });

    /** Whether the submit in flight has solved its sign-up check. */
    const proofSolved = (element: ZitadelLogin) =>
      (element as unknown as { signupProof?: unknown }).signupProof !== undefined;

    it("sends no sign-up submit from a widget removed while its check ran", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      const release = holdNextStepGet();
      submit(element);
      await waitFor(() => (element.getAttribute("aria-busy") === "true" ? true : null));
      const before = signupSubmits().length;

      element.remove();
      release();
      await waitFor(() => (proofSolved(element) ? true : null));
      await new Promise((resolve) => setTimeout(resolve, 100));

      expect(signupSubmits()).toHaveLength(before);
    });

    it("sends the sign-up submit only once a widget moved while its check ran is back", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      type(element, PASSWORD_FIELD, "hunter2secure");
      const release = holdNextStepGet();
      submit(element);
      await waitFor(() => (element.getAttribute("aria-busy") === "true" ? true : null));
      const before = signupSubmits().length;

      element.remove();
      release();
      await waitFor(() => (proofSolved(element) ? true : null));
      await new Promise((resolve) => setTimeout(resolve, 100));
      const whileDetached = signupSubmits().length;
      host.appendChild(element);
      await waitFor(() => signupSubmits().find((r) => r.body.gate_proofs?.signup_pow));

      expect({
        whileDetached,
        sent: signupSubmits().filter((r) => r.body.gate_proofs?.signup_pow).length,
      }).toStrictEqual({ whileDetached: before, sent: 1 });
    });

    it("stops the signup check on a back gesture instead of creating the account", async () => {
      await settleHistory();
      const element = await mount(host);
      await navigateToRegisterPassword(element);
      await settleHistory();
      type(element, PASSWORD_FIELD, "hunter2secure");
      const release = holdNextStepGet();
      submit(element);
      await waitFor(() => (element.getAttribute("aria-busy") === "true" ? true : null));
      window.dispatchEvent(new PopStateEvent("popstate", { state: null }));
      release();
      await waitFor(() => signupSubmits().find((r) => r.body.action === "back"));
      await waitFor(() =>
        element.shadowRoot?.querySelector('zl-field[type="password"]') === null ? true : null,
      );
      expect(signupSubmits().some((r) => r.body.gate_proofs?.signup_pow)).toBe(false);
    });

    /**
     * WebAuthn that never settles: `<zl-passkey>` starts its ceremony and the
     * test answers it with `zl-passkey-result`, as a successful one would.
     */
    function holdWebAuthn() {
      const credentials = Object.getOwnPropertyDescriptor(navigator, "credentials");
      const publicKeyCredential = Object.getOwnPropertyDescriptor(window, "PublicKeyCredential");
      const create = vi.fn(() => Promise.race<PublicKeyCredential>([]));
      Object.defineProperty(window, "PublicKeyCredential", {
        configurable: true,
        value: class PublicKeyCredentialStub {},
      });
      Object.defineProperty(navigator, "credentials", {
        configurable: true,
        value: { create: create as unknown as CredentialsContainer["create"], get: vi.fn() },
      });
      return {
        create,
        restore() {
          if (credentials) Object.defineProperty(navigator, "credentials", credentials);
          else Reflect.deleteProperty(navigator, "credentials");
          if (publicKeyCredential)
            Object.defineProperty(window, "PublicKeyCredential", publicKeyCredential);
          else Reflect.deleteProperty(window, "PublicKeyCredential");
        },
      };
    }

    /**
     * identifier → register, then ask for the passkey sign-up's ceremony and
     * wait until it has started. A check that fails takes `<zl-passkey>` off
     * the step again, so the ceremony's start is read from WebAuthn itself.
     */
    async function startPasskeySignup(
      element: ZitadelLogin,
      webauthn: { create: { mock: { calls: unknown[] } } },
    ): Promise<void> {
      submit(element, "register");
      await waitFor(() =>
        element.shadowRoot?.querySelector('zl-button[action="passkey_register"]'),
      );
      type(element, "email", "passkey@acme.com");
      const started = webauthn.create.mock.calls.length;
      submit(element, "passkey_register");
      await waitFor(() => (webauthn.create.mock.calls.length > started ? true : null));
    }

    function answerCeremony(element: ZitadelLogin): void {
      element.shadowRoot?.dispatchEvent(
        new CustomEvent("zl-passkey-result", {
          bubbles: true,
          composed: true,
          detail: {
            challenge_id: "ch_mock_passkey_register",
            method: "passkey_register",
            proof: {
              id: "cred_passkey_signup",
              rawId: "Y3JlZF9wYXNza2V5X3NpZ251cA",
              type: "public-key",
              response: { attestationObject: "AAAA", clientDataJSON: "BBBB" },
            },
          },
        }),
      );
    }

    /** Step GETs the mock answered so far. */
    const stepGets = () => mock.getCaptured().filter((req) => req.kind === "getFlowStep").length;

    /** Whether the check a passkey sign-up solves during its ceremony is done. */
    const proofReady = (element: ZitadelLogin) =>
      (element as unknown as { signupCeremony?: string }).signupCeremony !== undefined;

    it("solves a passkey sign-up's check while its ceremony runs and sends it with the attestation", async () => {
      applyPasskey(true);
      const webauthn = holdWebAuthn();
      try {
        const element = await mount(host);
        await startPasskeySignup(element, webauthn);
        // Asking for the ceremony creates nobody, so it carries no proof.
        const asked = signupSubmits().find((r) => r.body.action === "passkey_register");
        expect(asked?.body.gate_proofs).toBeUndefined();
        // The check is done while the ceremony runs, before any passkey exists.
        await waitFor(() => (proofReady(element) ? true : null));
        const gets = stepGets();
        const completed = new Promise((resolve) =>
          element.addEventListener("zitadel-flow-complete", resolve, { once: true }),
        );

        answerCeremony(element);

        const attestation = await waitFor(() =>
          signupSubmits().find((r) => r.body.challenge_response),
        );
        expect(attestation.body).toMatchObject({
          action: "passkey_register",
          challenge_response: { method: "passkey_register" },
          gate_proofs: { signup_pow: expect.any(String) },
        });
        await completed;
        // Nothing stands between the ceremony and the attestation that can fail.
        expect(stepGets()).toBe(gets);
        expect(webauthn.create).toHaveBeenCalledTimes(1);
      } finally {
        webauthn.restore();
        clearPasskey();
      }
    });

    it("finishes a passkey sign-up whose attestation was on its way when a move interrupted its check", async () => {
      applyPasskey(true);
      const webauthn = holdWebAuthn();
      const visited = recordNavigations();
      try {
        const element = await mount(host);
        element.postSignInUrl = "/admin";
        const release = holdNextStepGet();
        await startPasskeySignup(element, webauthn);
        answerCeremony(element);
        await waitFor(() => (element.getAttribute("aria-busy") === "true" ? true : null));

        element.remove();
        host.appendChild(element);
        release();
        await waitFor(() => visited.length > 0 || null);

        expect({
          visited,
          attestations: signupSubmits().filter((r) => r.body.challenge_response).length,
        }).toStrictEqual({ visited: ["/admin"], attestations: 1 });
      } finally {
        webauthn.restore();
        clearPasskey();
      }
    });

    it("prepares a passkey sign-up's check again when moved in the DOM while it ran", async () => {
      applyPasskey(true);
      const webauthn = holdWebAuthn();
      try {
        const element = await mount(host);
        const release = holdNextStepGet();
        await startPasskeySignup(element, webauthn);

        element.remove();
        host.appendChild(element);
        release();

        await waitFor(() => (proofReady(element) ? true : null));
      } finally {
        webauthn.restore();
        clearPasskey();
      }
    });

    it("stops a passkey sign-up's ceremony when its check fails, before a passkey is stored", async () => {
      applyPasskey(true);
      const webauthn = holdWebAuthn();
      const derive = vi.spyOn(globalThis.crypto.subtle, "deriveBits");
      derive.mockRejectedValueOnce(new Error("Temporary signup check failure"));
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        const element = await mount(host);
        await startPasskeySignup(element, webauthn);

        await waitFor(() =>
          element.shadowRoot?.textContent?.includes(en["error.signup_check_failed"]!) ? true : null,
        );
        // The ceremony left the step, which aborts the browser's prompt.
        expect(internals(element).response.step.challenge).toBeUndefined();
        expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
        const [options] = webauthn.create.mock.calls[0] as unknown as [CredentialCreationOptions];
        expect(options.signal?.aborted).toBe(true);
        expect(signupSubmits().some((r) => r.body.challenge_response)).toBe(false);

        // Picking the passkey again resumes the server's ceremony and solves afresh.
        submit(element, "passkey_register");
        await waitFor(() => (webauthn.create.mock.calls.length === 2 ? true : null));
        await waitFor(() => (proofReady(element) ? true : null));
      } finally {
        warn.mockRestore();
        derive.mockRestore();
        webauthn.restore();
        clearPasskey();
      }
    });

    it("stops a passkey sign-up's ceremony when the server will issue no check", async () => {
      applyPasskey(true);
      const webauthn = holdWebAuthn();
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        const element = await mount(host);
        server.use(
          http.get(
            "*/flows/:id",
            () =>
              HttpResponse.json(
                { code: "flow.rate_limited", message: "signup request limit reached" },
                { status: 429 },
              ),
            { once: true },
          ),
        );
        await startPasskeySignup(element, webauthn);

        await waitFor(() =>
          element.shadowRoot?.textContent?.includes(en["error.signup_rate_limited"] ?? "")
            ? true
            : null,
        );
        expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
        const [options] = webauthn.create.mock.calls[0] as unknown as [CredentialCreationOptions];
        expect(options.signal?.aborted).toBe(true);
        expect(signupSubmits().some((r) => r.body.challenge_response)).toBe(false);
      } finally {
        warn.mockRestore();
        webauthn.restore();
        clearPasskey();
      }
    });

    it("takes a response whose step carries no gates, as a host's own render may resume one", async () => {
      const element = await mount(host);
      const { response } = internals(element);
      const { gates: _none, ...step } = response.step;

      await expect(
        internals(element).applyResponse({ ...response, step } as CreateFlow201),
      ).resolves.toBeUndefined();
    });

    it("waits for a check still running when the passkey ceremony ends", async () => {
      applyPasskey(true);
      const webauthn = holdWebAuthn();
      let release!: () => void;
      const held = new Promise<void>((resolve) => (release = resolve));
      const subtle = globalThis.crypto.subtle;
      const deriveBits = subtle.deriveBits.bind(subtle);
      const derive = vi
        .spyOn(subtle, "deriveBits")
        .mockImplementationOnce(async (...args: Parameters<SubtleCrypto["deriveBits"]>) => {
          await held;
          return deriveBits(...args);
        });
      try {
        const element = await mount(host);
        await startPasskeySignup(element, webauthn);
        const gets = stepGets();

        answerCeremony(element);
        await waitFor(() => (element.getAttribute("aria-busy") === "true" ? true : null));
        expect(signupSubmits().some((r) => r.body.challenge_response)).toBe(false);

        release();
        const attestation = await waitFor(() =>
          signupSubmits().find((r) => r.body.challenge_response),
        );
        expect(attestation.body.gate_proofs).toEqual({ signup_pow: expect.any(String) });
        expect(stepGets()).toBe(gets);
      } finally {
        release();
        derive.mockRestore();
        webauthn.restore();
        clearPasskey();
      }
    });

    it("keeps the passkey sign-up step without restarting its ceremony when the server refuses the proof", async () => {
      applyPasskey(true);
      const webauthn = holdWebAuthn();
      const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
      try {
        const element = await mount(host);
        await startPasskeySignup(element, webauthn);
        await waitFor(() => (proofReady(element) ? true : null));
        server.use(
          http.post(
            "*/flows/:id/submit",
            () =>
              HttpResponse.json(
                { code: "flow.rate_limited", message: "signup request limit reached" },
                { status: 429 },
              ),
            { once: true },
          ),
        );

        answerCeremony(element);

        await waitFor(() =>
          element.shadowRoot?.textContent?.includes(en["error.signup_rate_limited"] ?? "")
            ? true
            : null,
        );
        expect(internals(element).response.step.challenge).toBeUndefined();
        expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
        expect(webauthn.create).toHaveBeenCalledTimes(1);

        // Picking the passkey again resumes the server's pending ceremony.
        submit(element, "passkey_register");
        await waitFor(() => (webauthn.create.mock.calls.length === 2 ? true : null));
      } finally {
        warn.mockRestore();
        webauthn.restore();
        clearPasskey();
      }
    });

    it("renders no generic control for the kind: back action, only the account's change link", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);

      // The step carries a kind: "back" action on the wire, but the template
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
        await navigateToRegisterPassword(element);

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
        await navigateToRegisterPassword(element);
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
        const submits = mock
          .getCaptured()
          .filter(
            (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
              req.kind === "submitFlowStep",
          );
        expect(submits.find((s) => s.body.action === "back")).toBeDefined();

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
      await navigateToRegisterPassword(element);
      await settleHistory();
      const submitsBefore = mock
        .getCaptured()
        .filter((req) => req.kind === "submitFlowStep").length;

      // The host page pushed an entry above the sentinel (e.g. an in-page
      // #anchor click) and the user backed out of it: the traversal lands
      // ON the sentinel. That is not a request to go back in the flow.
      window.dispatchEvent(new PopStateEvent("popstate", { state: { zl: true } }));

      const submitsAfter = mock.getCaptured().filter((req) => req.kind === "submitFlowStep").length;
      expect(submitsAfter).toBe(submitsBefore);

      // The widget stays armed: a real back press still maps to the back
      // action afterwards.
      window.dispatchEvent(new PopStateEvent("popstate", { state: null }));
      await waitFor(() => {
        const pw = element.shadowRoot?.querySelector('zl-field[type="password"]');
        return pw === null ? true : null;
      });
      const backSubmit = mock
        .getCaptured()
        .filter(
          (req): req is Extract<CapturedRequest, { kind: "submitFlowStep" }> =>
            req.kind === "submitFlowStep",
        )
        .find((s) => s.body.action === "back");
      expect(backSubmit).toBeDefined();
    });

    it("does not pop a host-pushed entry when retiring the sentinel", async () => {
      const element = await mount(host);
      await navigateToRegisterPassword(element);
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
        await navigateToRegisterPassword(element);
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
      await mount(host);
      await settleHistory();
      const pushState = vi.spyOn(history, "pushState");
      const back = vi.spyOn(history, "back");
      const forward = vi.spyOn(history, "forward");
      try {
        const submitsBefore = mock
          .getCaptured()
          .filter((req) => req.kind === "submitFlowStep").length;

        // Initial step is never armed — a popstate here is host-page
        // traversal and must not be intercepted or bounced.
        window.dispatchEvent(new PopStateEvent("popstate", { state: null }));

        const submitsAfter = mock
          .getCaptured()
          .filter((req) => req.kind === "submitFlowStep").length;
        expect(submitsAfter).toBe(submitsBefore);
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
        // it must bounce — the flow cannot move forward through browser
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

  it("captures <zl-select> and <zl-checkbox> values on submit", async () => {
    // A step whose only inputs are the non-text atoms: values are read from
    // `<zl-select>` and `<zl-checkbox>` too.
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "register",
              texts: { title_key: "register.title" },
              fields: [
                {
                  name: "maritalStatus",
                  type: "select",
                  text_key: "register.field.maritalStatus",
                  required: false,
                  validation: {
                    enum: ["Single", "Married", "Divorced", "Widowed"],
                  },
                },
                {
                  name: "newsletterOptIn",
                  type: "checkbox",
                  text_key: "register.field.newsletterOptIn",
                  required: false,
                },
              ],
              actions: [{ name: "submit", text_key: "register.action.submit", primary: true }],
              gates: {},
            },
            branding: {},
          },
          { status: 201 },
        ),
      ),
    );

    let submittedFields: Record<string, unknown> | undefined;
    server.use(
      http.post("*/flows/*/submit", async ({ request }) => {
        const body = (await request.json()) as {
          fields: Record<string, unknown>;
        };
        submittedFields = body.fields;
        return HttpResponse.json({
          id: "flow_test",
          session_token: "st_test",
          step: {
            name: "done",
            texts: { title_key: "done.title" },
            fields: [],
            actions: [],
            gates: {},
          },
          branding: {},
        });
      }),
    );

    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject;
    host.appendChild(element);

    const select = await waitFor(() =>
      element.shadowRoot?.querySelector<HTMLElement & { value?: string }>(
        'zl-select[name="maritalStatus"]',
      ),
    );
    const checkbox = await waitFor(() =>
      element.shadowRoot?.querySelector<HTMLElement & { checked?: boolean }>(
        'zl-checkbox[name="newsletterOptIn"]',
      ),
    );

    select.value = "Married";
    checkbox.checked = true;

    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );

    // A checkbox maps to a JSON boolean property, so a ticked box submits the
    // real boolean `true` (not the "true"/"on" value token) to satisfy the
    // server's schema-type validation on create_user.
    await waitFor(() => submittedFields ?? null);
    expect(submittedFields).toEqual({
      maritalStatus: "Married",
      newsletterOptIn: true,
    });
  });

  it("renders a date_time field as a local input and submits an RFC 3339 timestamp", async () => {
    vi.stubEnv("TZ", "Asia/Kolkata");
    onTestFinished(() => {
      vi.unstubAllEnvs();
    });
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "register",
              texts: { title_key: "register.title" },
              fields: [
                {
                  name: "startsAt",
                  type: "date_time",
                  text_key: "register.field.startsAt",
                  required: true,
                },
              ],
              actions: [{ name: "submit", text_key: "register.action.submit", primary: true }],
              gates: {},
            },
            branding: {},
          },
          { status: 201 },
        ),
      ),
    );

    let submittedFields: Record<string, unknown> | undefined;
    server.use(
      http.post("*/flows/*/submit", async ({ request }) => {
        const body = (await request.json()) as { fields: Record<string, unknown> };
        submittedFields = body.fields;
        return HttpResponse.json({
          id: "flow_test",
          session_token: "st_test",
          step: {
            name: "done",
            texts: { title_key: "done.title" },
            fields: [],
            actions: [],
            gates: {},
          },
          branding: {},
        });
      }),
    );

    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject;
    host.appendChild(element);

    const field = await waitFor(() =>
      element.shadowRoot?.querySelector<ZlField>('zl-field[name="startsAt"]'),
    );
    await field.updateComplete;
    expect(field.shadowRoot?.querySelector("input")?.type).toBe("datetime-local");

    field.value = "2026-11-03T12:00";
    await field.updateComplete;
    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );

    await waitFor(() => submittedFields ?? null);
    expect(submittedFields).toEqual({ startsAt: "2026-11-03T06:30:00.000Z" });
  });

  it.each([
    ["on the minute", "2026-11-03T06:30:00.000Z", "2026-11-03T12:00"],
    ["with seconds", "2026-11-03T06:30:15.000Z", "2026-11-03T12:00:15"],
    ["with an offset", "2026-11-03T12:00:00+05:30", "2026-11-03T12:00"],
  ])(
    "shows a date_time prefilled %s in local time and keeps its instant",
    async (_, prefilled, shown) => {
      vi.stubEnv("TZ", "Asia/Kolkata");
      onTestFinished(() => {
        vi.unstubAllEnvs();
      });
      server.use(
        http.post("*/flows", () =>
          HttpResponse.json(
            {
              id: "flow_test",
              session_token: "st_test",
              step: {
                name: "register",
                texts: { title_key: "register.title" },
                fields: [
                  {
                    name: "startsAt",
                    type: "date_time",
                    text_key: "register.field.startsAt",
                    required: false,
                    value: prefilled,
                  },
                ],
                actions: [{ name: "submit", text_key: "register.action.submit", primary: true }],
                gates: {},
              },
              branding: {},
            },
            { status: 201 },
          ),
        ),
      );

      let submittedFields: Record<string, unknown> | undefined;
      server.use(
        http.post("*/flows/*/submit", async ({ request }) => {
          const body = (await request.json()) as { fields: Record<string, unknown> };
          submittedFields = body.fields;
          return HttpResponse.json({
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "done",
              texts: { title_key: "done.title" },
              fields: [],
              actions: [],
              gates: {},
            },
            branding: {},
          });
        }),
      );

      const element = document.createElement("zitadel-login") as ZitadelLogin;
      element.project = testProject;
      host.appendChild(element);

      const field = await waitFor(() =>
        element.shadowRoot?.querySelector<ZlField>('zl-field[name="startsAt"]'),
      );
      await field.updateComplete;
      expect(field.shadowRoot?.querySelector("input")?.value).toContain(shown);

      element.shadowRoot?.dispatchEvent(
        new CustomEvent("zl-submit", {
          bubbles: true,
          composed: true,
          detail: { action: "submit" },
        }),
      );

      await waitFor(() => submittedFields ?? null);
      expect(submittedFields).toEqual({ startsAt: new Date(prefilled).toISOString() });
    },
  );

  it("submits an unticked checkbox as boolean false", async () => {
    // An untouched optional checkbox must submit real `false`, not "" — the
    // schema validates the property as a boolean and rejects an empty string.
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "register",
              texts: { title_key: "register.title" },
              fields: [
                {
                  name: "newsletterOptIn",
                  type: "checkbox",
                  text_key: "register.field.newsletterOptIn",
                  required: false,
                },
              ],
              actions: [{ name: "submit", text_key: "register.action.submit", primary: true }],
              gates: {},
            },
            branding: {},
          },
          { status: 201 },
        ),
      ),
    );

    let submittedFields: Record<string, unknown> | undefined;
    server.use(
      http.post("*/flows/*/submit", async ({ request }) => {
        const body = (await request.json()) as {
          fields: Record<string, unknown>;
        };
        submittedFields = body.fields;
        return HttpResponse.json({
          id: "flow_test",
          session_token: "st_test",
          step: {
            name: "done",
            texts: { title_key: "done.title" },
            fields: [],
            actions: [],
            gates: {},
          },
          branding: {},
        });
      }),
    );

    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject;
    host.appendChild(element);

    await waitFor(() =>
      element.shadowRoot?.querySelector<HTMLElement>('zl-checkbox[name="newsletterOptIn"]'),
    );

    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );

    await waitFor(() => submittedFields ?? null);
    expect(submittedFields).toEqual({ newsletterOptIn: false });
  });

  it("omits an untouched enum select instead of submitting an empty string", async () => {
    // An optional select renders a leading empty placeholder option, so an
    // untouched field holds "". "" is not a member of the enum, so sending it
    // would fail the server's enum validation (create_user: "no enum value
    // matched"). The orchestrator must omit the field entirely. A text field
    // in the same step still submits its "" default so required-checks run.
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow_test",
            session_token: "st_test",
            step: {
              name: "register",
              texts: { title_key: "register.title" },
              fields: [
                {
                  name: "email",
                  type: "email",
                  text_key: "register.field.email",
                  required: true,
                },
                {
                  name: "maritalStatus",
                  type: "select",
                  text_key: "register.field.maritalStatus",
                  required: false,
                  validation: {
                    enum: ["Single", "Married", "Divorced", "Widowed"],
                  },
                },
              ],
              actions: [{ name: "submit", text_key: "register.action.submit", primary: true }],
              gates: {},
            },
            branding: {},
          },
          { status: 201 },
        ),
      ),
    );

    let submittedFields: Record<string, string> | undefined;
    server.use(
      http.post("*/flows/*/submit", async ({ request }) => {
        const body = (await request.json()) as {
          fields: Record<string, string>;
        };
        submittedFields = body.fields;
        return HttpResponse.json({
          id: "flow_test",
          session_token: "st_test",
          step: {
            name: "done",
            texts: { title_key: "done.title" },
            fields: [],
            actions: [],
            gates: {},
          },
          branding: {},
        });
      }),
    );

    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.project = testProject;
    host.appendChild(element);

    // Wait for the select to render, then submit without choosing an option.
    await waitFor(() =>
      element.shadowRoot?.querySelector<HTMLElement>('zl-select[name="maritalStatus"]'),
    );

    element.shadowRoot?.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );

    await waitFor(() => submittedFields ?? null);
    expect(submittedFields).toEqual({ email: "" });
    expect(submittedFields).not.toHaveProperty("maritalStatus");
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

  async function mountPreview(state: ZitadelLogin["previewState"]): Promise<ZitadelLogin> {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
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

  it("starts the real flow and shows its first step in the default state", async () => {
    const element = await mountPreview("default");

    expect(element.shadowRoot?.querySelector('zl-field[name="email"]')).not.toBeNull();
    expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
    expect(requests()).toEqual(["createFlow"]);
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
    element.addEventListener("zitadel-flow-complete", (event) => completeEvents.push(event));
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
    expect(requests()).toEqual(["createFlow"]);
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

    expect(requests()).toEqual(["createFlow"]);
    expect(element.shadowRoot?.querySelector('zl-field[name="email"]')).not.toBeNull();
    // Enter did not run the client-side required gate either: the state the
    // preview was asked for is what stays on screen.
    expect(element.shadowRoot?.querySelector("zl-field[invalid]")).toBeNull();
  });

  it("follows a submit that lands after preview is switched on", async () => {
    let release: (() => void) | undefined;
    server.use(
      http.post(
        "*/flows/*/submit",
        () =>
          new Promise((resolve) => {
            release = () =>
              resolve(
                HttpResponse.json({
                  id: "flow-1",
                  session_id: "sess-1",
                  session_token: "token-1",
                  step: {
                    name: "password",
                    texts: { title_key: "password.title" },
                    fields: [
                      {
                        name: "password",
                        type: "password",
                        text_key: "password.field.password",
                        required: true,
                      },
                    ],
                    actions: [
                      {
                        name: "submit",
                        kind: "submit",
                        text_key: "submit.continue",
                        primary: true,
                      },
                    ],
                    gates: {},
                  },
                  branding: {},
                }),
              );
          }),
      ),
    );
    const element = await mountPreview("");
    type(element, "email", "alice@acme.com");
    submit(element);
    await waitFor(() => release);

    element.previewState = "default";
    await element.updateComplete;
    release?.();
    await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="password"]'));

    // The step the server moved to is what the states derive from now.
    element.previewState = "validation_error";
    await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="password"][invalid]'));
    expect(element.shadowRoot?.querySelector('zl-field[name="email"]')).toBeNull();
  });

  it("paints the named terminal step in the success state", async () => {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    element.previewState = "success";
    element.previewSuccessStep = "welcome";
    element.locales = {
      en: { "welcome.title": "Welcome aboard", "welcome.description": "You are all set" },
    };
    host.appendChild(element);

    await waitFor(() =>
      element.shadowRoot?.textContent?.includes("Welcome aboard") ? element : null,
    );
    expect(element.shadowRoot?.textContent).not.toContain("You're signed in");
  });

  it("starts no passkey ceremony for a served step that carries a challenge", async () => {
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow-1",
            session_id: "sess-1",
            session_token: "token-1",
            step: {
              name: "passkey-login",
              texts: { title_key: "passkey-login.title" },
              fields: [],
              actions: [],
              gates: {},
              challenge: {
                method: "passkey",
                challenge_id: "ch-1",
                options: { challenge: "AAAA", rpId: "localhost" },
              },
            },
            branding: {},
          },
          { status: 201 },
        ),
      ),
    );

    // `<zl-passkey>` starts its ceremony as soon as it connects; here that
    // fails at once (no WebAuthn), which is what reports an attempt.
    const attempts: Event[] = [];
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.addEventListener("zl-passkey-error", (event) => attempts.push(event));
    element.purpose = "login";
    element.project = testProject;
    element.previewState = "default";
    host.appendChild(element);
    await waitFor(() => element.shadowRoot?.querySelector("zl-card"));
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(element.shadowRoot?.querySelector("zl-passkey")).toBeNull();
    expect(attempts).toHaveLength(0);
  });

  it("takes no history entry for a served step that can go back", async () => {
    serveBackCapableStep();
    const pushState = vi.spyOn(history, "pushState");
    try {
      await mountPreview("default");

      // No sentinel: the browser's back gesture stays the host page's own.
      const sentinels = pushState.mock.calls.filter(
        ([state]) => (state as { zl?: boolean } | null)?.zl === true,
      );
      expect(sentinels).toHaveLength(0);
    } finally {
      pushState.mockRestore();
    }
  });

  /** A served step the browser's back gesture can leave. */
  function serveBackCapableStep(): void {
    server.use(
      http.post("*/flows", () =>
        HttpResponse.json(
          {
            id: "flow-1",
            session_id: "sess-1",
            session_token: "token-1",
            step: {
              name: "password",
              texts: { title_key: "password.title" },
              fields: [],
              actions: [{ name: "back", kind: "back", text_key: "action.back" }],
              gates: {},
            },
            branding: {},
          },
          { status: 201 },
        ),
      ),
    );
  }

  function sentinelPushes(pushState: { mock: { calls: unknown[][] } }): number {
    return pushState.mock.calls.filter(([state]) => (state as { zl?: boolean } | null)?.zl === true)
      .length;
  }

  it("gives the history entry back when preview is switched on mid-flow", async () => {
    serveBackCapableStep();
    const pushState = vi.spyOn(history, "pushState");
    const back = vi.spyOn(history, "back");
    try {
      const element = await mountPreview("");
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
    serveBackCapableStep();
    const pushState = vi.spyOn(history, "pushState");
    try {
      const element = await mountPreview("default");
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
    type Step = Parameters<typeof loginPreviewStatesFor>[0];
    const step = (fields: Step["fields"]): Step => ({
      name: "identifier",
      texts: {},
      fields,
      actions: [],
      gates: {},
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
          { name: "nickname", type: "text", text_key: "profile.field.nickname" },
          { name: "terms", type: "checkbox", text_key: "profile.field.terms", required: true },
        ]),
      ),
    ).toEqual(["default", "submission_error", "loading", "success"]);
    expect(loginPreviewStatesFor(step([]))).not.toContain("validation_error");
  });

  it("runs the flow for real when the value is not a known state", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      const element = await mountPreview("validation-error" as ZitadelLogin["previewState"]);

      expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
      expect(warn).toHaveBeenCalledWith(
        expect.stringContaining('preview-state="validation-error"'),
      );

      type(element, "email", "alice@acme.com");
      submit(element);
      await waitFor(() => (requests().includes("submitFlowStep") ? true : null));
    } finally {
      warn.mockRestore();
    }
  });

  it("switches state in place, without starting another flow", async () => {
    const element = await mountPreview("default");

    element.previewState = "validation_error";
    await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="email"][invalid]'));

    element.previewState = "default";
    await waitFor(() => element.shadowRoot?.querySelector('zl-field[name="email"]:not([invalid])'));
    expect(element.shadowRoot?.querySelector("zl-alert")).toBeNull();
    expect(requests()).toEqual(["createFlow"]);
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

describe("<zitadel-login> resume-flow-id", () => {
  it.each([undefined, null, ""])("reads %j as no handle", async (value) => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    const element = await mount(host);
    element.resumeFlowId = "flow_123";
    expect(element.resumeFlowId).toBe("flow_123");

    element.resumeFlowId = value;

    expect(element.resumeFlowId).toBe("");
  });

  it("reads a removed attribute as no handle", async () => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    const element = await mount(host);
    element.setAttribute("resume-flow-id", "flow_123");
    expect(element.resumeFlowId).toBe("flow_123");

    element.removeAttribute("resume-flow-id");

    expect(element.resumeFlowId).toBe("");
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
