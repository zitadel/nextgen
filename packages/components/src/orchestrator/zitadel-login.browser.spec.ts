import type { CreateFlow201 } from "@zitadel/api/generated/model";
import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import type { ZitadelProject } from "@zitadel/api/config";
import { PASSWORD_FIELD, type CapturedRequest, type MockHandle } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, vi } from "vitest";
import { cdp } from "vitest/browser";

import "./zitadel-login.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * Real-browser checks for the orchestrator-side a11y / form-participation
 * contract. Tests that need the FACE platform live here; the unit suite
 * keeps the rendering / Liquid / sanitiser specs that work in jsdom.
 *
 * The orchestrator calls the typed `@zitadel/api` client. Sign-in tests walk the flow of
 * `@zitadel/api-mock` (identifier, then password, then done) and read what the orchestrator sent
 * back through `mock.getCaptured()`. A test that needs a step shape the mock does not serve pins
 * its payloads with a fetch stub instead, which swaps `globalThis.fetch` for a queue of pre-baked
 * `CreateFlow201` payloads. `zitadel-login-submit.browser.spec.ts` drives the api-mock flow walker.
 */

const identifierStep: CreateFlow201 = {
  id: "flow_1",
  session_id: "sess_1",
  session_token: "tok_1",
  step: {
    name: "identifier",
    texts: { title_key: "identifier.title" },
    fields: [
      {
        name: "email",
        type: "email",
        text_key: "identifier.field.email",
        autocomplete: "username",
        required: true,
      },
      {
        name: "password",
        type: "password",
        text_key: "identifier.field.password",
        autocomplete: "current-password",
        required: true,
      },
    ],
    actions: [{ name: "submit", kind: "submit", text_key: "submit.signin", primary: true }],
    gates: {},
  },
};

const passkeyUpsellStep: CreateFlow201 = {
  id: "flow_1",
  session_id: "sess_1",
  session_token: "tok_2",
  step: {
    name: "passkey-upsell",
    texts: { title_key: "passkey-upsell.title" },
    fields: [],
    actions: [
      {
        name: "setup",
        kind: "passkey_register",
        text_key: "passkey-upsell.action.setup",
        primary: true,
      },
      { name: "skip", kind: "navigate", text_key: "passkey-upsell.action.skip" },
    ],
    gates: {},
  },
};

async function fillNativeField(root: ShadowRoot, name: string, value: string): Promise<void> {
  const field = root.querySelector(`zl-field[name="${name}"]`) as HTMLElement & {
    updateComplete: Promise<unknown>;
  };
  await field.updateComplete;
  const input = field.shadowRoot?.querySelector("input") as HTMLInputElement;
  input.value = value;
  input.dispatchEvent(new InputEvent("input", { bubbles: true, composed: true }));
  input.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
  await field.updateComplete;
}

async function setNativeFieldValue(root: ShadowRoot, name: string, value: string): Promise<void> {
  const field = root.querySelector(`zl-field[name="${name}"]`) as HTMLElement & {
    updateComplete: Promise<unknown>;
    value: string;
  };
  await field.updateComplete;
  const input = field.shadowRoot?.querySelector("input") as HTMLInputElement;
  input.value = value;
  expect(field.value).not.toBe(value);
}

/**
 * Fills the identifier step's email field and announces it to the orchestrator, as typing does.
 *
 * @param root - The orchestrator's shadow root.
 * @param email - The address to enter.
 */
async function fillIdentifier(root: ShadowRoot, email = "alice@acme.com"): Promise<void> {
  const field = root.querySelector('zl-field[name="email"]') as HTMLElement & {
    value: string;
    updateComplete: Promise<unknown>;
  };
  field.value = email;
  await field.updateComplete;
  root.dispatchEvent(
    new CustomEvent("zl-input", {
      bubbles: true,
      composed: true,
      detail: { name: "email", value: email },
    }),
  );
}

/**
 * Clicks the step's submit button once it has rendered.
 *
 * @param root - The orchestrator's shadow root.
 */
async function pressSubmit(root: ShadowRoot): Promise<void> {
  const submit = root.querySelector('zl-button[action="submit"]') as HTMLElement & {
    updateComplete: Promise<unknown>;
  };
  await submit.updateComplete;
  submit.shadowRoot?.querySelector("button")?.click();
}

/**
 * Waits until the step renders the field with the given name. The identifier and password steps
 * share the title "Sign in", so the field tells them apart.
 *
 * @param root - The orchestrator's shadow root.
 * @param name - The field's name.
 */
async function waitForField(root: ShadowRoot, name: string): Promise<void> {
  await vi.waitFor(
    () => {
      expect(root.querySelector(`zl-field[name="${name}"]`)).toBeTruthy();
    },
    { timeout: 5000 },
  );
}

/**
 * Waits until the card shows the given title.
 *
 * @param root - The orchestrator's shadow root.
 * @param title - The text the card title must contain.
 */
async function waitForTitle(root: ShadowRoot, title: string): Promise<void> {
  await vi.waitFor(
    () => {
      expect(root.querySelector(".zl-card-title")?.textContent).toContain(title);
    },
    { timeout: 5000 },
  );
}

/**
 * One captured submit request, as the mock recorded it.
 */
type SubmitCapture = Extract<CapturedRequest, { kind: "submitFlowStep" }>;

/**
 * The submissions the orchestrator sent the mock, oldest first.
 *
 * @param mock - The mock the test's `mock` fixture provides.
 * @returns The captured submit requests.
 */
function submissionsOf(mock: MockHandle): readonly SubmitCapture[] {
  return mock
    .getCaptured()
    .filter((request): request is SubmitCapture => request.kind === "submitFlowStep");
}

/**
 * Stubs `globalThis.fetch` to return a queue of pre-built `CreateFlow201`
 * JSON bodies. Each network call (regardless of URL) drains one entry from
 * the queue; the last entry is replayed if the queue is exhausted.
 */
function installFlowFetchStub(responses: readonly CreateFlow201[]): {
  calls: { url: string; init: RequestInit | undefined }[];
  restore: () => void;
} {
  const calls: { url: string; init: RequestInit | undefined }[] = [];
  let cursor = 0;
  const fetchStub = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
      const url = typeof input === "string" ? input : input.toString();
      calls.push({ url, init });
      const next = responses[Math.min(cursor, responses.length - 1)];
      cursor += 1;
      return new Response(JSON.stringify(next), {
        status: 201,
        headers: { "content-type": "application/json" },
      });
    },
  );
  const original = globalThis.fetch;
  globalThis.fetch = fetchStub as unknown as typeof fetch;
  return {
    calls,
    restore: () => {
      globalThis.fetch = original;
    },
  };
}

describe("<zitadel-login> form + focus (chromium)", () => {
  let host: HTMLDivElement;
  let testProject: ZitadelProject;

  beforeEach(() => {
    _resetConfigForTesting();
    testProject = configureZitadel({
      proxyPath: "/__nextgen",
      projectId: "test-project",
      url: "http://localhost:4000",
    });
    host = document.createElement("div");
    document.body.appendChild(host);
  });

  afterEach(() => {
    host.remove();
  });

  async function mount(): Promise<ZitadelLogin> {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    host.appendChild(element);
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.querySelectorAll("zl-field").length).toBe(1);
      },
      { timeout: 5000 },
    );
    await vi.waitFor(
      () => {
        expect(element.getAttribute("aria-busy")).toBe("false");
      },
      { timeout: 5000 },
    );
    return element;
  }

  it("renders the step inside a real <form>", async () => {
    const element = await mount();
    const form = element.shadowRoot?.querySelector("form");
    expect(form).toBeTruthy();
    expect(form?.querySelectorAll("zl-field").length).toBe(1);
  });

  it("walks to the next step on orchestrated submit", async () => {
    const element = await mount();
    const root = element.shadowRoot!;
    await fillIdentifier(root);
    root.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );
    await waitForField(root, PASSWORD_FIELD);
  });

  it("submits values filled through native input events", async ({ mock }) => {
    const element = await mount();
    const root = element.shadowRoot!;
    const emailField = root.querySelector('[data-testid="zitadel-field-email"]') as
      | (HTMLElement & { updateComplete: Promise<unknown> })
      | null;
    if (!emailField) {
      throw new Error("Expected email field host hook to render");
    }
    await emailField.updateComplete;
    expect(emailField.shadowRoot?.querySelector("input")?.getAttribute("data-testid")).toBe(
      "zitadel-input-email",
    );
    await fillNativeField(root, "email", "alice@acme.com");
    const submit = root.querySelector('zl-button[action="submit"]') as HTMLElement & {
      updateComplete: Promise<unknown>;
    };
    await submit.updateComplete;
    expect(submit.shadowRoot?.querySelector("button")?.getAttribute("data-testid")).toBe(
      "zitadel-action-submit-button",
    );
    submit.shadowRoot?.querySelector("button")?.click();

    await waitForField(root, PASSWORD_FIELD);
    await fillNativeField(root, PASSWORD_FIELD, "hunter2");
    await pressSubmit(root);

    await waitForTitle(root, "You're signed in");
    expect(submissionsOf(mock)[0]?.body).toEqual(
      expect.objectContaining({ fields: { email: "alice@acme.com" } }),
    );
    expect(submissionsOf(mock)[1]?.body).toEqual(
      expect.objectContaining({
        fields: expect.objectContaining({ [PASSWORD_FIELD]: "hunter2" }),
      }),
    );
  });

  it("captures native input values before submit even when automation did not emit input events", async ({
    mock,
  }) => {
    const element = await mount();
    const root = element.shadowRoot;
    expect(root).toBeTruthy();
    if (!root) return;
    await setNativeFieldValue(root, "email", "alice@acme.com");
    await pressSubmit(root);

    await waitForField(root, PASSWORD_FIELD);
    await setNativeFieldValue(root, PASSWORD_FIELD, "hunter2");
    await pressSubmit(root);

    await waitForTitle(root, "You're signed in");
    expect(submissionsOf(mock)[0]?.body).toEqual(
      expect.objectContaining({ fields: { email: "alice@acme.com" } }),
    );
    expect(submissionsOf(mock)[1]?.body).toEqual(
      expect.objectContaining({
        fields: expect.objectContaining({ [PASSWORD_FIELD]: "hunter2" }),
      }),
    );
  });

  it("submits the step's primary action on Enter inside a field", async ({ mock }) => {
    // Covers the orchestrator half of Enter-to-submit: `<zl-field>`
    // forwards Enter to `form.requestSubmit()` (zl-field.browser.spec),
    // and `handleFormSubmit` falls back to the first primary action
    // because Enter provides no submitter.
    const element = await mount();
    const root = element.shadowRoot!;
    await fillNativeField(root, "email", "alice@acme.com");

    const emailField = root.querySelector('[data-testid="zitadel-field-email"]') as
      | (HTMLElement & { updateComplete: Promise<unknown> })
      | null;
    if (!emailField) {
      throw new Error("Expected email field host hook to render");
    }
    await emailField.updateComplete;
    const input = emailField.shadowRoot?.querySelector("input");
    if (!input) {
      throw new Error("Expected native input inside the email field");
    }
    input.focus();
    input.dispatchEvent(
      new KeyboardEvent("keydown", {
        key: "Enter",
        bubbles: true,
        composed: true,
        cancelable: true,
      }),
    );

    await waitForField(root, PASSWORD_FIELD);
    expect(submissionsOf(mock)).toHaveLength(1);
    expect(submissionsOf(mock)[0]?.body).toEqual(
      expect.objectContaining({
        action: "submit",
        fields: { email: "alice@acme.com" },
      }),
    );
  });

  it("submits the current field value, not a stale cached one", async ({ mock }) => {
    const element = await mount();
    const root = element.shadowRoot!;
    await fillNativeField(root, "email", "alice@acme.com");
    await pressSubmit(root);

    await waitForField(root, PASSWORD_FIELD);
    await fillNativeField(root, PASSWORD_FIELD, "hunter2");
    // Re-type the password: the submit must carry the live value read from the
    // atom at submit time, not the first value cached in `formValues`.
    await fillNativeField(root, PASSWORD_FIELD, "hunter3");
    await pressSubmit(root);

    await waitForTitle(root, "You're signed in");
    expect(submissionsOf(mock)[1]?.body).toEqual(
      expect.objectContaining({
        fields: expect.objectContaining({ [PASSWORD_FIELD]: "hunter3" }),
      }),
    );
  });

  it("moves focus to the first focusable control after a step swap", async () => {
    const element = await mount();
    const root = element.shadowRoot!;
    await fillIdentifier(root);
    root.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );
    await waitForField(root, PASSWORD_FIELD);
    // Focus moves once the new step's markup has committed (rAF today;
    // `await this.updateComplete` after the Phase 5 refactor). Poll until it
    // lands so this pins the behaviour regardless of the scheduling mechanism.
    const field = root.querySelector(`zl-field[name="${PASSWORD_FIELD}"]`);
    expect(field).toBeTruthy();
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.activeElement).toBe(field);
      },
      { timeout: 5000 },
    );
    expect(element.shadowRoot?.activeElement).toBe(field);
  });

  it("starts the flow when project is set after attach (React-style)", async () => {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    host.appendChild(element);
    // Property assigned after the element is in the DOM, simulating @lit/react.
    element.project = testProject;
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.querySelectorAll("zl-field").length).toBe(1);
      },
      { timeout: 5000 },
    );
    const fields = element.shadowRoot?.querySelectorAll("zl-field");
    expect(fields?.[0]?.getAttribute("name")).toBe("email");
  });
});

describe("<zitadel-login> form + focus with fetch-served steps (chromium)", () => {
  let host: HTMLDivElement;
  let stub: ReturnType<typeof installFlowFetchStub>;
  let testProject: ZitadelProject;

  beforeEach(() => {
    _resetConfigForTesting();
    testProject = configureZitadel({
      proxyPath: "/__nextgen",
      projectId: "test-project",
      url: "http://localhost:4000",
    });
    host = document.createElement("div");
    document.body.appendChild(host);
    stub = installFlowFetchStub([identifierStep, passkeyUpsellStep]);
  });

  afterEach(() => {
    host.remove();
    stub.restore();
  });

  // A required <zl-select> must gate submission client-side just
  // like a required <zl-field>. The submit-type <zl-button> delegates to
  // form.requestSubmit() (no parallel `zl-submit`), and the orchestrator
  // blocks the empty required field, surfacing a styled, localised error
  // inline on the control through the server's own `error.<field>_required`
  // dialect — not a native browser bubble and not a form-level banner.
  const registerSelectStep: CreateFlow201 = {
    id: "flow_1",
    session_id: "sess_1",
    session_token: "tok_1",
    step: {
      name: "register",
      texts: { title_key: "register.title" },
      fields: [
        {
          name: "favoriteColor",
          type: "select",
          text_key: "register.field.favoriteColor",
          required: true,
          validation: { enum: ["Red", "Green", "Blue"] },
        },
      ],
      actions: [
        { name: "submit", kind: "submit", text_key: "register.action.submit", primary: true },
      ],
      gates: {},
    },
  };

  async function mountRegisterSelect(): Promise<ZitadelLogin> {
    stub.restore();
    stub = installFlowFetchStub([registerSelectStep, passkeyUpsellStep]);
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "register";
    element.project = testProject;
    host.appendChild(element);
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.querySelector("zl-select")).toBeTruthy();
      },
      { timeout: 5000 },
    );
    await vi.waitFor(
      () => {
        expect(element.getAttribute("aria-busy")).toBe("false");
      },
      { timeout: 5000 },
    );
    return element;
  }

  it("blocks submit and shows a styled required error inline on the select", async () => {
    const element = await mountRegisterSelect();
    const root = element.shadowRoot!;
    const submit = root.querySelector('zl-button[action="submit"]') as HTMLElement & {
      updateComplete: Promise<unknown>;
    };
    await submit.updateComplete;
    submit.shadowRoot?.querySelector("button")?.click();
    // Give any (unwanted) async submit a chance to fire.
    await new Promise((resolve) => setTimeout(resolve, 150));
    // Only the initial flow-create call happened; the submit was blocked by
    // the client-side required check on the empty select.
    expect(stub.calls).toHaveLength(1);
    // The error routes inline onto the select (localised via the
    // `error.field_required` fallback), not a form-level <zl-alert> banner and
    // not a native browser validation bubble.
    const select = await vi.waitFor(
      () => {
        const el = root.querySelector('zl-select[name="favoriteColor"]');
        expect(el?.getAttribute("error")).toBeTruthy();
        return el!;
      },
      { timeout: 5000 },
    );
    expect(select?.getAttribute("error") ?? "").toContain("required");
    expect(root.querySelector("zl-alert[severity='error']")).toBeNull();
  });

  it("submits once a required select has a chosen value", async () => {
    const element = await mountRegisterSelect();
    const root = element.shadowRoot!;
    const select = root.querySelector('zl-select[name="favoriteColor"]') as HTMLElement & {
      updateComplete: Promise<unknown>;
    };
    await select.updateComplete;
    const native = select.shadowRoot?.querySelector("select") as HTMLSelectElement;
    native.value = "Green";
    native.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
    await select.updateComplete;

    const submit = root.querySelector('zl-button[action="submit"]') as HTMLElement & {
      updateComplete: Promise<unknown>;
    };
    await submit.updateComplete;
    submit.shadowRoot?.querySelector("button")?.click();

    await vi.waitFor(
      () => {
        expect(stub.calls.length).toBeGreaterThan(1);
      },
      { timeout: 5000 },
    );
    const body = JSON.parse(String(stub.calls[1]?.init?.body ?? "{}")) as {
      fields?: Record<string, string>;
    };
    expect(body.fields).toEqual({ favoriteColor: "Green" });
  });

  // A required checkbox must NOT gate submission: it always has a value
  // (`false` when unticked), so it submits real `false` rather than blocking.
  // Only `validation.const: true` makes it one the user must tick.
  const registerCheckboxStep: CreateFlow201 = {
    id: "flow_1",
    session_id: "sess_1",
    session_token: "tok_1",
    step: {
      name: "register",
      texts: { title_key: "register.title" },
      fields: [
        {
          name: "terms",
          type: "checkbox",
          text_key: "register.field.terms",
          required: true,
        },
      ],
      actions: [
        { name: "submit", kind: "submit", text_key: "register.action.submit", primary: true },
      ],
      gates: {},
    },
  };

  async function mountRegisterCheckbox(step = registerCheckboxStep): Promise<ZitadelLogin> {
    stub.restore();
    stub = installFlowFetchStub([step, passkeyUpsellStep]);
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "register";
    element.project = testProject;
    host.appendChild(element);
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.querySelector("zl-checkbox")).toBeTruthy();
      },
      { timeout: 5000 },
    );
    await vi.waitFor(
      () => {
        expect(element.getAttribute("aria-busy")).toBe("false");
      },
      { timeout: 5000 },
    );
    return element;
  }

  it("submits a required, unticked checkbox as false instead of blocking", async () => {
    const element = await mountRegisterCheckbox();
    const root = element.shadowRoot!;
    expect(root.querySelector('zl-checkbox[name="terms"]')?.hasAttribute("required")).toBe(false);

    const submit = root.querySelector('zl-button[action="submit"]') as HTMLElement & {
      updateComplete: Promise<unknown>;
    };
    await submit.updateComplete;
    submit.shadowRoot?.querySelector("button")?.click();

    await vi.waitFor(
      () => {
        expect(stub.calls.length).toBeGreaterThan(1);
      },
      { timeout: 5000 },
    );
    const body = JSON.parse(String(stub.calls[1]?.init?.body ?? "{}")) as {
      fields?: Record<string, unknown>;
    };
    expect(body.fields).toEqual({ terms: false });
    expect(root.querySelector('zl-checkbox[name="terms"]')?.getAttribute("error")).toBeFalsy();
  });

  // `const: true` is what makes a checkbox one to tick, as for accepting terms.
  it("marks a must-accept checkbox required and blocks submit while it is unticked", async () => {
    const [field] = registerCheckboxStep.step.fields ?? [];
    const step: CreateFlow201 = {
      ...registerCheckboxStep,
      step: {
        ...registerCheckboxStep.step,
        fields: [{ ...field!, validation: { const: true } }],
      },
    };
    const element = await mountRegisterCheckbox(step);
    const root = element.shadowRoot!;
    expect(root.querySelector('zl-checkbox[name="terms"]')?.hasAttribute("required")).toBe(true);

    const submit = root.querySelector('zl-button[action="submit"]') as HTMLElement & {
      updateComplete: Promise<unknown>;
    };
    await submit.updateComplete;
    submit.shadowRoot?.querySelector("button")?.click();
    await new Promise((resolve) => setTimeout(resolve, 150));
    expect(stub.calls).toHaveLength(1);
    const checkbox = await vi.waitFor(
      () => {
        const el = root.querySelector('zl-checkbox[name="terms"]');
        expect(el?.getAttribute("error")).toBeTruthy();
        return el!;
      },
      { timeout: 5000 },
    );
    expect(checkbox?.getAttribute("error") ?? "").toContain("required");

    // Ticking the box clears the error, and the retry goes through.
    const ticked = checkbox as HTMLElement & { error: string; invalid: boolean };
    ticked.shadowRoot?.querySelector("input")?.click();
    await vi.waitFor(
      () => {
        expect(ticked.error).toBe("");
        expect(ticked.invalid).toBe(false);
      },
      { timeout: 5000 },
    );
    root.querySelector('zl-button[action="submit"]')?.shadowRoot?.querySelector("button")?.click();
    await vi.waitFor(
      () => {
        expect(stub.calls.length).toBeGreaterThan(1);
      },
      { timeout: 5000 },
    );
    const body = JSON.parse(String(stub.calls[1]?.init?.body ?? "{}")) as {
      fields?: Record<string, unknown>;
    };
    expect(body.fields).toEqual({ terms: true });
  });

  it("applies no length rule to a checkbox, as the server applies none", async () => {
    // `buildValidation` copies a property's `minLength` whatever its type; the
    // checkbox's "false" is five characters, under this minimum of six.
    const [field] = registerCheckboxStep.step.fields ?? [];
    const step: CreateFlow201 = {
      ...registerCheckboxStep,
      step: {
        ...registerCheckboxStep.step,
        fields: [{ ...field!, validation: { min_length: 6 } }],
      },
    };
    const element = await mountRegisterCheckbox(step);
    const root = element.shadowRoot!;
    const submit = root.querySelector('zl-button[action="submit"]') as HTMLElement & {
      updateComplete: Promise<unknown>;
    };
    await submit.updateComplete;
    submit.shadowRoot?.querySelector("button")?.click();
    expect(
      await vi.waitFor(
        () => {
          expect(stub.calls.length).toBeGreaterThan(1);
          return stub.calls;
        },
        { timeout: 5000 },
      ),
    ).toHaveLength(2);
  });

  // The password a user chooses carries its policy's bounds as
  // `validation.min_length` / `max_length`. The orchestrator checks them
  // before submitting, in the server's own `error.<field>_min_length`
  // dialect, so the message is the one the server would send.
  const registerPasswordStep: CreateFlow201 = {
    id: "flow_1",
    session_id: "sess_1",
    session_token: "tok_1",
    step: {
      name: "register-password",
      texts: { title_key: "register-password.title" },
      fields: [
        {
          name: "x-auth-methods#password",
          type: "password",
          text_key: "register-password.field.password",
          autocomplete: "new-password",
          required: true,
          validation: { min_length: 15, max_length: 64 },
        },
      ],
      actions: [
        {
          name: "submit",
          kind: "submit",
          text_key: "register-password.action.submit",
          primary: true,
        },
      ],
      gates: {},
    },
  };

  /** Mounts the password step and waits until it takes input. */
  async function mountRegisterPassword(): Promise<ShadowRoot> {
    stub.restore();
    stub = installFlowFetchStub([registerPasswordStep, passkeyUpsellStep]);
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "register";
    element.project = testProject;
    host.appendChild(element);
    const root = await vi.waitFor(
      () => {
        const shadow = element.shadowRoot;
        expect(shadow?.querySelector('zl-field[name="x-auth-methods#password"]')).toBeTruthy();
        return shadow!;
      },
      { timeout: 5000 },
    );
    await vi.waitFor(
      () => {
        expect(element.getAttribute("aria-busy")).toBe("false");
      },
      { timeout: 5000 },
    );
    return root;
  }

  async function clickSubmit(root: ShadowRoot): Promise<void> {
    const submit = root.querySelector('zl-button[action="submit"]') as HTMLElement & {
      updateComplete: Promise<unknown>;
    };
    await submit.updateComplete;
    submit.shadowRoot?.querySelector("button")?.click();
  }

  async function submitPassword(value: string): Promise<{ root: ShadowRoot; calls: number }> {
    const root = await mountRegisterPassword();
    await fillNativeField(root, "x-auth-methods#password", value);
    await clickSubmit(root);
    await new Promise((resolve) => setTimeout(resolve, 150));
    return { root, calls: stub.calls.length };
  }

  it("blocks a password shorter than its minimum, naming the minimum on the field", async () => {
    const { root, calls } = await submitPassword("short123");
    expect(calls).toBe(1);
    const field = await vi.waitFor(
      () => {
        const el = root.querySelector('zl-field[name="x-auth-methods#password"]');
        expect(el?.getAttribute("error")).toBeTruthy();
        return el!;
      },
      { timeout: 5000 },
    );
    expect(field?.getAttribute("error")).toContain("15");
  });

  /** The password field's inline error, as the visitor sees it. */
  const passwordError = (root: ShadowRoot): string => {
    const field = root.querySelector('zl-field[name="x-auth-methods#password"]') as
      | (HTMLElement & { error?: string })
      | null;
    return field?.error ?? "";
  };

  it("shows the error again when an edited password is still too short", async () => {
    const { root } = await submitPassword("short123");
    await vi.waitFor(
      () => {
        expect(passwordError(root)).toBeTruthy();
      },
      { timeout: 5000 },
    );
    // Editing retires the error; a still-short value must bring it back on
    // the next submit rather than block it without a word.
    await fillNativeField(root, "x-auth-methods#password", "short1234");
    expect(passwordError(root)).toBe("");
    await clickSubmit(root);
    expect(
      await vi.waitFor(
        () => {
          const error = passwordError(root);
          expect(error).toBeTruthy();
          return error;
        },
        { timeout: 5000 },
      ),
    ).toContain("15");
    expect(stub.calls.length).toBe(1);
  });

  it("keeps an autofilled password when its length error rebuilds the step", async () => {
    const root = await mountRegisterPassword();
    // Autofill writes the native input without an `input` event.
    await setNativeFieldValue(root, "x-auth-methods#password", "autofill1");
    await clickSubmit(root);
    await vi.waitFor(
      () => {
        expect(passwordError(root)).toBeTruthy();
      },
      { timeout: 5000 },
    );
    // The rebuilt step gets its values back after the error paints.
    const field = root.querySelector('zl-field[name="x-auth-methods#password"]') as HTMLElement & {
      formValue: string;
    };
    expect(
      await vi.waitFor(
        () => {
          expect(field.formValue).toBeTruthy();
          return field.formValue;
        },
        { timeout: 5000 },
      ),
    ).toBe("autofill1");
  });

  it("blocks a password longer than its maximum", async () => {
    const { root, calls } = await submitPassword("x".repeat(65));
    expect(calls).toBe(1);
    const field = await vi.waitFor(
      () => {
        const el = root.querySelector('zl-field[name="x-auth-methods#password"]');
        expect(el?.getAttribute("error")).toBeTruthy();
        return el!;
      },
      { timeout: 5000 },
    );
    expect(field?.getAttribute("error")).toContain("64");
  });

  it("counts characters, not UTF-16 units, as the server does", async () => {
    // Thirteen letters and one emoji: fourteen characters, but fifteen code
    // units, which `String#length` would let through.
    const { calls } = await submitPassword(`${"a".repeat(13)}\u{1F511}`);
    expect(calls).toBe(1);
  });

  it("measures a password after NFC normalization, as the server does", async () => {
    // 63 letters and "e" + a combining acute: 65 code points as typed, 64
    // once NFC composes the accent, so the 64-character maximum lets it by.
    const { calls } = await submitPassword(`${"a".repeat(63)}e\u0301`);
    expect(calls).toBe(2);
  });

  it("submits a password within its bounds", async () => {
    const { calls } = await submitPassword("a".repeat(15));
    expect(calls).toBe(2);
  });
});

/**
 * A password step reached from an identifier step: it collects only the
 * password, so the engine hands back the identifier it already has for the
 * form to carry beside it.
 */
const pairedPasswordStep: CreateFlow201 = {
  id: "flow_1",
  session_id: "sess_1",
  session_token: "tok_1",
  step: {
    name: "password",
    texts: { title_key: "password.title" },
    fields: [
      {
        name: "x-auth-methods#password",
        type: "password",
        text_key: "identifier.field.password",
        autocomplete: "current-password",
        required: true,
      },
    ],
    identifier: { value: "alice@example.com", autocomplete: "username" },
    actions: [
      { name: "submit", kind: "submit", text_key: "submit.signin", primary: true },
      { name: "back", kind: "back", text_key: "action.back" },
    ],
    gates: {},
  },
};

/** The same step with nothing collected upstream — no pairing to do. */
const unpairedPasswordStep: CreateFlow201 = {
  ...pairedPasswordStep,
  step: { ...pairedPasswordStep.step, identifier: undefined },
};

describe("<zitadel-login> paired identifier (chromium)", () => {
  let host: HTMLDivElement;
  let stub: ReturnType<typeof installFlowFetchStub>;
  let testProject: ZitadelProject;

  function setup(responses: readonly CreateFlow201[]): void {
    _resetConfigForTesting();
    testProject = configureZitadel({
      proxyPath: "/__nextgen",
      projectId: "test-project",
      url: "http://localhost:4000",
    });
    host = document.createElement("div");
    document.body.appendChild(host);
    stub = installFlowFetchStub(responses);
  }

  afterEach(() => {
    host.remove();
    stub.restore();
  });

  async function mount(): Promise<ZitadelLogin> {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    host.appendChild(element);
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.querySelector("zl-field")).toBeTruthy();
      },
      { timeout: 5000 },
    );
    await vi.waitFor(
      () => {
        expect(element.getAttribute("aria-busy")).toBe("false");
      },
      { timeout: 5000 },
    );
    return element;
  }

  it("renders it as a nameless read-only control inside the form", async () => {
    setup([pairedPasswordStep]);
    const element = await mount();
    const form = element.shadowRoot?.querySelector("form");
    const paired = form?.querySelector<HTMLInputElement>('input[autocomplete="username"]');

    expect(paired).toBeTruthy();
    expect(paired?.value).toBe("alice@example.com");
    // As an attribute, not just a property: a manager reading the markup has
    // to find the address there. A `.value` binding leaves it absent.
    expect(paired?.getAttribute("value")).toBe("alice@example.com");
    expect(paired?.readOnly).toBe(true);
    // No name: a nameless control is left out of every submission, which is
    // what keeps it from reaching the engine as a field the step never declared.
    expect(paired?.hasAttribute("name")).toBe(false);
    // A manager has to see a credential-shaped control, so it is clipped rather
    // than `display:none` or `type="hidden"`.
    expect(paired?.type).toBe("text");
    expect(paired?.getAttribute("aria-hidden")).toBe("true");
    expect(paired?.tabIndex).toBe(-1);
  });

  it("carries an id", async () => {
    setup([pairedPasswordStep]);
    const element = await mount();
    const form = element.shadowRoot?.querySelector("form");
    const paired = form?.querySelector<HTMLInputElement>('input[autocomplete="username"]');

    expect(paired?.id).toBe("zl-paired-identifier");
  });

  it("renders nothing when the step carries no identifier", async () => {
    setup([unpairedPasswordStep]);
    const element = await mount();
    const form = element.shadowRoot?.querySelector("form");
    expect(form?.querySelector('input[autocomplete="username"]')).toBeNull();
  });

  it("comes back on a reload, which re-renders the step from flow state", async () => {
    // A reload loses `formValues` — the widget keeps collected values in memory
    // only — so the pairing has to survive on what GET /flows/{flow_id} returns.
    setup([pairedPasswordStep]);
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    element.resumeFlowId = "flow_1";
    host.appendChild(element);
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.querySelector("zl-field")).toBeTruthy();
      },
      { timeout: 5000 },
    );

    const resumed = stub.calls.find((call) => (call.init?.method ?? "GET") === "GET");
    expect(resumed?.url).toContain("/flows/flow_1");
    const paired = element.shadowRoot
      ?.querySelector("form")
      ?.querySelector<HTMLInputElement>('input[autocomplete="username"]');
    expect(paired?.getAttribute("value")).toBe("alice@example.com");
  });

  it("disappears when back lands on a step that collects the identifier itself", async () => {
    setup([pairedPasswordStep, identifierStep]);
    const element = await mount();
    const root = element.shadowRoot!;
    expect(root.querySelector('input[part="paired-identifier"]')).toBeTruthy();

    root.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "back" },
      }),
    );
    await vi.waitFor(
      () => {
        expect(element.shadowRoot?.querySelectorAll("zl-field").length).toBe(2);
      },
      { timeout: 5000 },
    );
    // That step renders the identifier as a real field, so a second copy would
    // be a duplicate the manager has to choose between.
    expect(element.shadowRoot?.querySelector('input[part="paired-identifier"]')).toBeNull();
  });

  it("hands focus to the step's first control when the host is focused", async () => {
    // It is the shadow root's first focusable element, so `delegatesFocus`
    // sends host focus to it.
    setup([pairedPasswordStep]);
    const element = await mount();
    (document.activeElement as HTMLElement | null)?.blur();

    element.focus();
    expect(element.shadowRoot?.activeElement?.tagName).toBe("ZL-FIELD");
  });

  it("follows the server when a second identifier replaces the first", async () => {
    // Back, then a different address: the control must not keep the old one.
    // It reads `step.identifier` rather than the cross-step `formValues` cache,
    // where earlier entries win on conflict.
    const second: CreateFlow201 = {
      ...pairedPasswordStep,
      step: {
        ...pairedPasswordStep.step,
        identifier: { value: "bob@example.com", autocomplete: "username" },
      },
    };
    setup([pairedPasswordStep, second]);
    const element = await mount();
    const root = element.shadowRoot!;
    await fillNativeField(root, "x-auth-methods#password", "hunter2");
    root.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );
    await vi.waitFor(
      () => {
        const paired = element.shadowRoot?.querySelector<HTMLInputElement>(
          'input[autocomplete="username"]',
        );
        expect(paired?.getAttribute("value")).toBe("bob@example.com");
      },
      { timeout: 5000 },
    );
  });

  it("keeps it out of the submitted fields", async () => {
    setup([pairedPasswordStep]);
    const element = await mount();
    const root = element.shadowRoot!;
    await fillNativeField(root, "x-auth-methods#password", "hunter2");
    root.dispatchEvent(
      new CustomEvent("zl-submit", {
        bubbles: true,
        composed: true,
        detail: { action: "submit" },
      }),
    );
    const submit = await vi.waitFor(
      () => {
        const call = stub.calls.find(
          (candidate) => candidate.init?.method === "POST" && candidate.url.includes("/submit"),
        );
        expect(call).toBeTruthy();
        return call!;
      },
      { timeout: 5000 },
    );
    const body = JSON.parse(String(submit.init?.body)) as { fields: Record<string, unknown> };
    expect(body.fields).toHaveProperty("x-auth-methods#password", "hunter2");
    expect(Object.keys(body.fields)).toEqual(["x-auth-methods#password"]);
  });
});

const passkeyRegisterStep: CreateFlow201 = {
  id: "flow_1",
  session_id: "sess_1",
  session_token: "tok_1",
  step: {
    name: "passkey-register",
    texts: { title_key: "passkey-enroll.title" },
    fields: [],
    actions: [],
    gates: {},
    challenge: {
      method: "passkey_register",
      challenge_id: "chal-1",
      options: {
        challenge: "AAAA",
        rp: { name: "example.com" },
        user: { id: "dXNlci0x", name: "alice@example.com", displayName: "Alice" },
        pubKeyCredParams: [{ type: "public-key", alg: -7 }],
        authenticatorSelection: { residentKey: "required", userVerification: "required" },
      },
    },
  },
};

const passkeyLoginStep: CreateFlow201 = {
  id: "flow_1",
  session_id: "sess_1",
  session_token: "tok_2",
  step: {
    name: "passkey-login",
    texts: { title_key: "passkey-login.title" },
    fields: [],
    actions: [],
    gates: {},
    challenge: {
      method: "passkey",
      challenge_id: "chal-2",
      options: { challenge: "AAAA" },
    },
  },
};

describe("<zitadel-login> passkey ceremony (chromium)", () => {
  let host: HTMLDivElement;
  let stub: ReturnType<typeof installFlowFetchStub>;
  let testProject: ZitadelProject;
  let authenticatorId: string;

  beforeEach(async () => {
    await cdp().send("WebAuthn.enable");
    ({ authenticatorId } = await cdp().send("WebAuthn.addVirtualAuthenticator", {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
      },
    }));
  });

  function setup(responses: readonly CreateFlow201[]): void {
    _resetConfigForTesting();
    testProject = configureZitadel({
      proxyPath: "/__nextgen",
      projectId: "test-project",
      url: "http://localhost:4000",
    });
    host = document.createElement("div");
    document.body.appendChild(host);
    stub = installFlowFetchStub(responses);
  }

  afterEach(async () => {
    host.remove();
    stub.restore();
    await cdp().send("WebAuthn.removeVirtualAuthenticator", { authenticatorId });
    await cdp().send("WebAuthn.disable");
  });

  function mount(): ZitadelLogin {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    element.purpose = "login";
    element.project = testProject;
    host.appendChild(element);
    return element;
  }

  it("registers a passkey, then signs in with it, submitting each real proof", async () => {
    setup([passkeyRegisterStep, passkeyLoginStep, identifierStep]);
    mount();

    const submits = await vi.waitFor(
      () => {
        const calls = stub.calls.filter(
          (call) => call.init?.method === "POST" && call.url.includes("/submit"),
        );
        expect(calls).toHaveLength(2);
        return calls;
      },
      { timeout: 5000 },
    );
    const [register, login] = submits.map(
      (call) =>
        JSON.parse(String(call.init?.body)) as {
          action: string;
          challenge_response: {
            challenge_id: string;
            method: string;
            proof: { id: string; response: { attestationObject?: string; signature?: string } };
          };
        },
    );
    expect(register?.action).toBe("passkey_register");
    expect(register?.challenge_response.challenge_id).toBe("chal-1");
    expect(register?.challenge_response.proof.response.attestationObject).toBeTypeOf("string");
    expect(login?.action).toBe("passkey");
    expect(login?.challenge_response.challenge_id).toBe("chal-2");
    expect(login?.challenge_response.proof.id).toBe(register?.challenge_response.proof.id);
    expect(login?.challenge_response.proof.response.signature).toBeTypeOf("string");
  });

  it("shows the step error and submits nothing when user verification fails", async () => {
    setup([passkeyRegisterStep]);
    await cdp().send("WebAuthn.setUserVerified", { authenticatorId, isUserVerified: false });
    const element = mount();
    const root = element.shadowRoot!;

    const alert = await vi.waitFor(
      () => {
        const el = root.querySelector("zl-alert[data-zl-step-error]");
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5000 },
    );
    expect(alert.textContent).toContain("Passkey authentication failed.");
    expect(root.querySelector("zl-passkey")).toBeNull();
    expect(
      stub.calls.filter((call) => call.init?.method === "POST" && call.url.includes("/submit")),
    ).toHaveLength(0);
  });

  it("shows the step error and submits nothing when the user cancels the prompt", async () => {
    setup([passkeyRegisterStep]);
    await cdp().send("WebAuthn.setAutomaticPresenceSimulation", {
      authenticatorId,
      enabled: false,
    });
    const element = mount();
    const root = element.shadowRoot!;

    const cancel = await vi.waitFor(
      () => {
        const el = root.querySelector('zl-button[data-testid="zitadel-passkey-cancel"]');
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5000 },
    );
    const inner = await vi.waitFor(
      () => {
        const el = (cancel as HTMLElement).shadowRoot?.querySelector("button");
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5000 },
    );
    (inner as HTMLButtonElement).click();

    const alert = await vi.waitFor(
      () => {
        const el = root.querySelector("zl-alert[data-zl-step-error]");
        expect(el).toBeTruthy();
        return el!;
      },
      { timeout: 5000 },
    );
    expect(alert.textContent).toContain("Passkey authentication failed.");
    expect(root.querySelector("zl-passkey")).toBeNull();
    expect(
      stub.calls.filter((call) => call.init?.method === "POST" && call.url.includes("/submit")),
    ).toHaveLength(0);
  });
});
