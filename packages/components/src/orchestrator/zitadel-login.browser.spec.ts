import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import type { ZitadelProject } from "@zitadel/api/config";
import type { CreateSignIn200FieldsItem } from "@zitadel/api/generated/model";
import { applySignInSettings, type CapturedRequest, type MockHandle } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, beforeEach, describe, expect, vi } from "vitest";
import { cdp } from "vitest/browser";

import "./zitadel-login.js";
import { PASSWORD_FIELD } from "./sign-in-driver.js";
import type { ZitadelLogin } from "./zitadel-login.js";

/**
 * Real-browser checks for the orchestrator-side a11y / form-participation
 * contract. Tests that need the FACE platform live here; the unit suite
 * keeps the rendering / Liquid / sanitiser specs that work in jsdom.
 *
 * Every test walks the sign-in of `@zitadel/api-mock`, set up with
 * `applySignInSettings`, and reads what the login sent back through
 * `mock.getCaptured()`. `zitadel-login-submit.browser.spec.ts` covers failures
 * and latency.
 */

const EMAIL: CreateSignIn200FieldsItem = {
  name: "email",
  type: "email",
  required: true,
  autocomplete: "username",
};
const ALICE = "alice@acme.com";
const WAIT = { timeout: 5000 };

type Lit = HTMLElement & { updateComplete: Promise<unknown> };

function find<T extends HTMLElement = Lit>(root: ShadowRoot, selector: string): T {
  const element = root.querySelector<T>(selector);
  if (!element) throw new Error(`Expected ${selector} to render`);
  return element;
}

/** The native input behind a `<zl-field>`. */
async function nativeInput(root: ShadowRoot, name: string): Promise<HTMLInputElement> {
  const field = find(root, `zl-field[name="${name}"]`);
  await field.updateComplete;
  const input = field.shadowRoot?.querySelector("input");
  if (!input) throw new Error(`Expected a native input inside the ${name} field`);
  return input;
}

/** Types a value, as a person does. */
async function type(root: ShadowRoot, name: string, value: string): Promise<void> {
  const input = await nativeInput(root, name);
  input.value = value;
  input.dispatchEvent(new InputEvent("input", { bubbles: true, composed: true }));
  input.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
  await find(root, `zl-field[name="${name}"]`).updateComplete;
}

/** Writes the native input without any event, as autofill and some automation do. */
async function autofill(root: ShadowRoot, name: string, value: string): Promise<void> {
  const input = await nativeInput(root, name);
  input.value = value;
  expect(find<Lit & { value: string }>(root, `zl-field[name="${name}"]`).value).not.toBe(value);
}

/** Clicks the button of an action, on the native button inside it. */
async function press(root: ShadowRoot, action = "submit"): Promise<void> {
  const button = find(root, `zl-button[action="${action}"]`);
  await button.updateComplete;
  button.shadowRoot?.querySelector("button")?.click();
}

/** Goes back to change the login name, from the account a step shows. */
async function changeAccount(root: ShadowRoot): Promise<void> {
  const account = find(root, 'zl-account[action="back"]');
  await account.updateComplete;
  account.shadowRoot?.querySelector("a")?.click();
}

/** Waits until the step has rendered something and takes input. */
async function waitForStep(element: ZitadelLogin, selector: string): Promise<ShadowRoot> {
  return vi.waitFor(() => {
    const root = element.shadowRoot;
    expect(root?.querySelector(selector)).toBeTruthy();
    expect(element.getAttribute("aria-busy")).toBe("false");
    return root!;
  }, WAIT);
}

const field = (name: string) => `zl-field[name="${name}"]`;

/** The error a control shows, once it does. */
async function errorOf(root: ShadowRoot, selector: string): Promise<string> {
  return vi.waitFor(() => {
    const error = root.querySelector<Lit & { error?: string }>(selector)?.error;
    expect(error).toBeTruthy();
    return error!;
  }, WAIT);
}

type Verify = Extract<CapturedRequest, { kind: "verifySignIn" }>;
type SignUp = Extract<CapturedRequest, { kind: "createSignUp" }>;

/** What the login sent about a running sign-in, oldest first. */
function proofsOf(mock: MockHandle): Verify["body"][] {
  return mock
    .getCaptured()
    .filter((call): call is Verify => call.kind === "verifySignIn")
    .map(({ body }) => body);
}

/** The accounts the login asked for. A call without attributes only asks what to show. */
function accountsOf(mock: MockHandle): SignUp["body"][] {
  return mock
    .getCaptured()
    .filter((call): call is SignUp => call.kind === "createSignUp" && !!call.body.attributes)
    .map(({ body }) => body);
}

async function waitForAccount(mock: MockHandle): Promise<SignUp["body"]> {
  await vi.waitFor(() => expect(accountsOf(mock)).toHaveLength(1), WAIT);
  return accountsOf(mock)[0]!;
}

let host: HTMLDivElement;
let project: ZitadelProject;

beforeEach(() => {
  _resetConfigForTesting();
  project = configureZitadel({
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

function mount(configure: (element: ZitadelLogin) => void = () => {}): ZitadelLogin {
  const element = document.createElement("zitadel-login") as ZitadelLogin;
  element.purpose = "login";
  element.project = project;
  configure(element);
  host.appendChild(element);
  return element;
}

/** Mounts the sign-in and waits for its first field. */
async function mountSignIn(): Promise<{ element: ZitadelLogin; root: ShadowRoot }> {
  const element = mount();
  return { element, root: await waitForStep(element, field("email")) };
}

/** Mounts the sign-in and goes on to the password. */
async function mountPassword(email = ALICE): Promise<{ element: ZitadelLogin; root: ShadowRoot }> {
  const { element, root } = await mountSignIn();
  await type(root, "email", email);
  await press(root);
  await waitForStep(element, field(PASSWORD_FIELD));
  return { element, root };
}

/** Mounts a sign-up that asks for `fields` besides the email, which is typed already. */
async function mountSignUp(
  ...fields: CreateSignIn200FieldsItem[]
): Promise<{ element: ZitadelLogin; root: ShadowRoot }> {
  applySignInSettings({ fields: [EMAIL, ...fields], passwordLength: { min: 15, max: 64 } });
  const element = mount((login) => {
    login.purpose = "register";
  });
  const root = await waitForStep(element, field("email"));
  await type(root, "email", ALICE);
  return { element, root };
}

/** Sends the first page of a sign-up and answers the second with a password. */
async function finishSignUp(element: ZitadelLogin, root: ShadowRoot): Promise<void> {
  await press(root);
  await waitForStep(element, field(PASSWORD_FIELD));
  await type(root, PASSWORD_FIELD, "a".repeat(15));
  await press(root);
}

/** Lets anything that should not happen happen. */
const settle = () => new Promise((resolve) => setTimeout(resolve, 150));

async function waitUntilSignedIn(root: ShadowRoot): Promise<void> {
  await vi.waitFor(
    () => expect(root.querySelector(".zl-card-title")?.textContent).toContain("You're signed in"),
    WAIT,
  );
}

describe("<zitadel-login> form + focus (chromium)", () => {
  it("renders the step inside a real <form>", async () => {
    const { root } = await mountSignIn();
    const form = root.querySelector("form");
    expect(form).toBeTruthy();
    expect(form?.querySelectorAll("zl-field").length).toBe(1);
  });

  it("submits values filled through native input events", async ({ mock }) => {
    const { element, root } = await mountSignIn();
    expect((await nativeInput(root, "email")).getAttribute("data-testid")).toBe(
      "zitadel-input-email",
    );
    await type(root, "email", ALICE);
    const submit = find(root, 'zl-button[action="submit"]');
    await submit.updateComplete;
    expect(submit.shadowRoot?.querySelector("button")?.getAttribute("data-testid")).toBe(
      "zitadel-action-submit-button",
    );
    await press(root);
    await waitForStep(element, field(PASSWORD_FIELD));
    await type(root, PASSWORD_FIELD, "hunter2");
    await press(root);

    await waitUntilSignedIn(root);
    expect(proofsOf(mock)).toEqual([{ identifier: ALICE, password: "hunter2" }]);
  });

  it("captures native input values before submit even when automation did not emit input events", async ({
    mock,
  }) => {
    const { element, root } = await mountSignIn();
    await autofill(root, "email", ALICE);
    await press(root);
    await waitForStep(element, field(PASSWORD_FIELD));
    await autofill(root, PASSWORD_FIELD, "hunter2");
    await press(root);

    await waitUntilSignedIn(root);
    expect(proofsOf(mock)).toEqual([{ identifier: ALICE, password: "hunter2" }]);
  });

  it("submits the step's primary action on Enter inside a field", async () => {
    // Covers the orchestrator half of Enter-to-submit: `<zl-field>`
    // forwards Enter to `form.requestSubmit()` (zl-field.browser.spec),
    // and `handleFormSubmit` falls back to the first primary action
    // because Enter provides no submitter.
    const { element, root } = await mountSignIn();
    await type(root, "email", ALICE);
    const input = await nativeInput(root, "email");
    input.focus();
    input.dispatchEvent(
      new KeyboardEvent("keydown", {
        key: "Enter",
        bubbles: true,
        composed: true,
        cancelable: true,
      }),
    );

    await waitForStep(element, field(PASSWORD_FIELD));
  });

  it("submits the current field value, not a stale cached one", async ({ mock }) => {
    const { root } = await mountPassword();
    await type(root, PASSWORD_FIELD, "hunter2");
    // Re-type the password: the submit must carry the live value read from the
    // atom at submit time, not the first value cached in `formValues`.
    await type(root, PASSWORD_FIELD, "hunter3");
    await press(root);

    await waitUntilSignedIn(root);
    expect(proofsOf(mock)).toEqual([{ identifier: ALICE, password: "hunter3" }]);
  });

  it("moves focus to the first focusable control after a step swap", async () => {
    const { root } = await mountPassword();
    await vi.waitFor(
      () => expect(root.activeElement).toBe(find(root, field(PASSWORD_FIELD))),
      WAIT,
    );
  });

  it("starts the sign-in when project is set after attach (React-style)", async () => {
    const element = document.createElement("zitadel-login") as ZitadelLogin;
    host.appendChild(element);
    // Property assigned after the element is in the DOM, simulating @lit/react.
    element.project = project;
    await waitForStep(element, field("email"));
  });
});

describe("<zitadel-login> what a sign-up asks for (chromium)", () => {
  // A required <zl-select> must gate submission client-side just
  // like a required <zl-field>. The submit-type <zl-button> delegates to
  // form.requestSubmit() (no parallel `zl-submit`), and the orchestrator
  // blocks the empty required field, surfacing a styled, localised error
  // inline on the control — not a native browser bubble and not a
  // form-level banner.
  const COLOR: CreateSignIn200FieldsItem = {
    name: "favoriteColor",
    type: "select",
    required: true,
    validation: { enum: ["Red", "Green", "Blue"] },
  };

  it("blocks submit and shows a styled required error inline on the select", async () => {
    const { root } = await mountSignUp(COLOR);
    await press(root);

    expect(await errorOf(root, "zl-select")).toContain("required");
    expect(root.querySelector("zl-alert[severity='error']")).toBeNull();
    expect(root.querySelector(field(PASSWORD_FIELD))).toBeNull();
  });

  it("submits once a required select has a chosen value", async ({ mock }) => {
    const { element, root } = await mountSignUp(COLOR);
    const select = find(root, "zl-select");
    await select.updateComplete;
    const native = select.shadowRoot!.querySelector("select")!;
    native.value = "Green";
    native.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
    await select.updateComplete;
    await finishSignUp(element, root);

    expect((await waitForAccount(mock)).attributes).toEqual({
      email: ALICE,
      favoriteColor: "Green",
    });
  });

  // A required checkbox must NOT gate submission: it always has a value
  // (`false` when unticked), so it submits real `false` rather than blocking.
  // Only `validation.const: true` makes it one the user must tick.
  const TERMS: CreateSignIn200FieldsItem = { name: "terms", type: "checkbox", required: true };

  it("submits a required, unticked checkbox as false instead of blocking", async ({ mock }) => {
    const { element, root } = await mountSignUp(TERMS);
    expect(find(root, "zl-checkbox").hasAttribute("required")).toBe(false);
    await finishSignUp(element, root);

    expect((await waitForAccount(mock)).attributes).toEqual({ email: ALICE, terms: false });
  });

  // `const: true` is what makes a checkbox one to tick, as for accepting terms.
  it("marks a must-accept checkbox required and blocks submit while it is unticked", async ({
    mock,
  }) => {
    const { element, root } = await mountSignUp({ ...TERMS, validation: { const: true } });
    const checkbox = () => find<Lit & { error: string; invalid: boolean }>(root, "zl-checkbox");
    expect(checkbox().hasAttribute("required")).toBe(true);
    await press(root);
    expect(await errorOf(root, "zl-checkbox")).toContain("required");

    // Ticking the box clears the error, and the retry goes through.
    checkbox().shadowRoot?.querySelector("input")?.click();
    await vi.waitFor(() => {
      expect(checkbox().error).toBe("");
      expect(checkbox().invalid).toBe(false);
    }, WAIT);
    await finishSignUp(element, root);

    expect((await waitForAccount(mock)).attributes).toEqual({ email: ALICE, terms: true });
  });

  it("applies no length rule to a checkbox, as the server applies none", async () => {
    // The server copies a property's `minLength` whatever its type; the
    // checkbox's "false" is five characters, under this minimum of six.
    const { element, root } = await mountSignUp({ ...TERMS, validation: { min_length: 6 } });
    await press(root);
    await waitForStep(element, field(PASSWORD_FIELD));
  });
});

// The password somebody chooses carries its policy's bounds. The orchestrator
// checks them before submitting and words them as the server's refusal would be.
describe("<zitadel-login> the password of a new account (chromium)", () => {
  /** Walks to the password of a sign-up. */
  async function mountNewPassword(): Promise<ShadowRoot> {
    const { element, root } = await mountSignUp();
    await press(root);
    await waitForStep(element, field(PASSWORD_FIELD));
    return root;
  }

  async function submitPassword(value: string): Promise<ShadowRoot> {
    const root = await mountNewPassword();
    await type(root, PASSWORD_FIELD, value);
    await press(root);
    return root;
  }

  const shownError = (root: ShadowRoot) =>
    find<Lit & { error?: string }>(root, field(PASSWORD_FIELD)).error ?? "";

  it("blocks a password shorter than its minimum, naming the minimum on the field", async ({
    mock,
  }) => {
    const root = await submitPassword("short123");
    expect(await errorOf(root, field(PASSWORD_FIELD))).toContain("15");
    await settle();
    expect(accountsOf(mock)).toHaveLength(0);
  });

  it("shows the error again when an edited password is still too short", async ({ mock }) => {
    const root = await submitPassword("short123");
    await errorOf(root, field(PASSWORD_FIELD));
    // Editing retires the error; a still-short value must bring it back on
    // the next submit rather than block it without a word.
    await type(root, PASSWORD_FIELD, "short1234");
    expect(shownError(root)).toBe("");
    await press(root);
    expect(await errorOf(root, field(PASSWORD_FIELD))).toContain("15");
    expect(accountsOf(mock)).toHaveLength(0);
  });

  it("keeps an autofilled password when its length error rebuilds the step", async () => {
    const root = await mountNewPassword();
    await autofill(root, PASSWORD_FIELD, "autofill1");
    await press(root);
    await errorOf(root, field(PASSWORD_FIELD));
    // The rebuilt step gets its values back after the error paints.
    await vi.waitFor(
      () =>
        expect(find<Lit & { formValue: string }>(root, field(PASSWORD_FIELD)).formValue).toBe(
          "autofill1",
        ),
      WAIT,
    );
  });

  it("blocks a password longer than its maximum", async ({ mock }) => {
    const root = await submitPassword("x".repeat(65));
    expect(await errorOf(root, field(PASSWORD_FIELD))).toContain("64");
    expect(accountsOf(mock)).toHaveLength(0);
  });

  it("counts characters, not UTF-16 units, as the server does", async ({ mock }) => {
    // Thirteen letters and one emoji: fourteen characters, but fifteen code
    // units, which `String#length` would let through.
    const root = await submitPassword(`${"a".repeat(13)}\u{1F511}`);
    expect(await errorOf(root, field(PASSWORD_FIELD))).toContain("15");
    expect(accountsOf(mock)).toHaveLength(0);
  });

  it("measures a password after NFC normalization, as the server does", async ({ mock }) => {
    // 63 letters and "e" + a combining acute: 65 code points as typed, 64
    // once NFC composes the accent, so the 64-character maximum lets it by.
    const root = await submitPassword(`${"a".repeat(63)}e\u0301`);
    await waitForAccount(mock);
    await waitUntilSignedIn(root);
  });

  it("submits a password within its bounds", async ({ mock }) => {
    const root = await submitPassword("a".repeat(15));
    expect((await waitForAccount(mock)).password).toBe("a".repeat(15));
    await waitUntilSignedIn(root);
  });
});

/**
 * A password step asks for the password only, so the form carries the login
 * name from the step before next to it, where a password manager looks for it.
 */
describe("<zitadel-login> paired identifier (chromium)", () => {
  const PAIRED = 'input[part="paired-identifier"]';

  it("renders it as a nameless read-only control inside the form", async () => {
    const { root } = await mountPassword();
    const paired = root
      .querySelector("form")
      ?.querySelector<HTMLInputElement>('input[autocomplete="username"]');

    expect(paired).toBeTruthy();
    expect(paired?.id).toBe("zl-paired-identifier");
    expect(paired?.value).toBe(ALICE);
    // As an attribute, not just a property: a manager reading the markup has
    // to find the address there. A `.value` binding leaves it absent.
    expect(paired?.getAttribute("value")).toBe(ALICE);
    expect(paired?.readOnly).toBe(true);
    // No name: a nameless control is left out of every submission.
    expect(paired?.hasAttribute("name")).toBe(false);
    // A manager has to see a credential-shaped control, so it is clipped rather
    // than `display:none` or `type="hidden"`.
    expect(paired?.type).toBe("text");
    expect(paired?.getAttribute("aria-hidden")).toBe("true");
    expect(paired?.tabIndex).toBe(-1);
  });

  it("names the account the server knows, for somebody who comes back from a provider", async ({
    mock,
  }) => {
    // A fresh page load, so nothing the person typed before is still here.
    const attemptId = mock.returnFromProvider({ provider: "google", email: "exists@example.com" });
    const element = mount((login) => {
      login.resumeAttemptId = attemptId;
    });
    const root = await waitForStep(element, field(PASSWORD_FIELD));

    expect(root.querySelector(PAIRED)?.getAttribute("value")).toBe("exists@example.com");
  });

  it("is only there where the step does not ask for the login name itself", async () => {
    const { element, root } = await mountPassword();
    expect(root.querySelector(PAIRED)).toBeTruthy();

    await changeAccount(root);

    await waitForStep(element, field("email"));
    // That step renders the login name as a real field, so a second copy would
    // be a duplicate the manager has to choose between.
    expect(root.querySelector(PAIRED)).toBeNull();
  });

  it("hands focus to the step's first control when the host is focused", async () => {
    // It is the shadow root's first focusable element, so `delegatesFocus`
    // sends host focus to it.
    const { element, root } = await mountPassword();
    await vi.waitFor(() => expect(root.activeElement?.tagName).toBe("ZL-FIELD"), WAIT);
    (document.activeElement as HTMLElement | null)?.blur();

    element.focus();
    expect(root.activeElement?.tagName).toBe("ZL-FIELD");
  });

  it("follows a second login name that replaces the first", async ({ mock }) => {
    const { element, root } = await mountPassword();
    await changeAccount(root);
    await waitForStep(element, field("email"));
    await type(root, "email", "bob@example.com");
    await press(root);
    await waitForStep(element, field(PASSWORD_FIELD));

    expect(root.querySelector(PAIRED)?.getAttribute("value")).toBe("bob@example.com");
    await type(root, PASSWORD_FIELD, "hunter2");
    await press(root);
    await waitUntilSignedIn(root);
    expect(proofsOf(mock)).toEqual([{ identifier: "bob@example.com", password: "hunter2" }]);
  });
});

describe("<zitadel-login> passkey ceremony (chromium)", () => {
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

  afterEach(async () => {
    host.remove();
    await cdp().send("WebAuthn.removeVirtualAuthenticator", { authenticatorId });
    await cdp().send("WebAuthn.disable");
  });

  /** The passkeys the login sent, as the browser made them. */
  function passkeysOf(mock: MockHandle) {
    return proofsOf(mock).flatMap(({ passkey }) =>
      passkey
        ? [
            passkey as unknown as {
              id: string;
              response: { attestationObject?: string; signature?: string };
            },
          ]
        : [],
    );
  }

  it("signs somebody up with a passkey, then signs them in with it", async ({ mock }) => {
    const { root } = await mountSignUp();
    await press(root, "passkey_register");
    await waitUntilSignedIn(root);
    host.replaceChildren();

    const second = await mountSignIn();
    await press(second.root, "passkey");
    await waitUntilSignedIn(second.root);

    const [made, used] = passkeysOf(mock);
    expect(made?.response.attestationObject).toBeTypeOf("string");
    expect(used?.id).toBe(made?.id);
    expect(used?.response.signature).toBeTypeOf("string");
    expect(accountsOf(mock)[0]).not.toHaveProperty("password");
  });

  it("shows the step error and sends nothing when user verification fails", async ({ mock }) => {
    // Without passwords, the second factor is the device checking who holds it.
    applySignInSettings({ password: false, secondFactor: true });
    await cdp().send("WebAuthn.setUserVerified", { authenticatorId, isUserVerified: false });
    const root = await waitForStep(
      mount((login) => {
        login.purpose = "register";
      }),
      field("email"),
    );
    await type(root, "email", ALICE);
    await press(root, "passkey_register");

    const alert = await vi.waitFor(() => {
      const shown = root.querySelector("zl-alert[data-zl-step-error]");
      expect(shown).toBeTruthy();
      return shown!;
    }, WAIT);
    expect(alert.textContent).toContain("Passkey authentication failed.");
    expect(root.querySelector("zl-passkey")).toBeNull();
    expect(passkeysOf(mock)).toHaveLength(0);
  });

  it("shows the step error and sends nothing when the user cancels the prompt", async ({
    mock,
  }) => {
    const { root } = await mountSignUp();
    await cdp().send("WebAuthn.setAutomaticPresenceSimulation", {
      authenticatorId,
      enabled: false,
    });
    await press(root, "passkey_register");

    const cancel = await vi.waitFor(() => {
      const button = root
        .querySelector('zl-button[data-testid="zitadel-passkey-cancel"]')
        ?.shadowRoot?.querySelector("button");
      expect(button).toBeTruthy();
      return button!;
    }, WAIT);
    cancel.click();

    const alert = await vi.waitFor(() => {
      const shown = root.querySelector("zl-alert[data-zl-step-error]");
      expect(shown).toBeTruthy();
      return shown!;
    }, WAIT);
    expect(alert.textContent).toContain("Passkey authentication failed.");
    expect(root.querySelector("zl-passkey")).toBeNull();
    expect(passkeysOf(mock)).toHaveLength(0);
  });
});
