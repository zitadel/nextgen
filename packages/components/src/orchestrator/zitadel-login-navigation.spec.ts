import { configureZitadel, _resetConfigForTesting } from "@zitadel/api/config";
import { applySignInSettings, clearSignInSettings, setupMockHandlers } from "@zitadel/api-mock";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import "./zitadel-login.js";
import type { ZlAlert } from "../atoms/zl-alert.js";
import type { ZlField } from "../atoms/zl-field.js";
import { PASSWORD_FIELD } from "./sign-in-driver.js";
import type { LoginPurpose, LoginStep } from "./step.js";
import type { ZitadelLogin } from "./zitadel-login.js";

const server = setupServer();
let mock = setupMockHandlers();
let element: ZitadelLogin;
let steps: LoginStep[];

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterAll(() => server.close());

beforeEach(() => {
  _resetConfigForTesting();
  clearSignInSettings();
  mock = setupMockHandlers({ accounts: ["known@example.com"] });
  server.resetHandlers(...mock.handlers);
  steps = [];
  element = document.createElement("zitadel-login");
  element.project = configureZitadel({
    proxyPath: "https://sign-in.test.invalid",
    projectId: "demo-project",
  });
  element.addEventListener("zitadel-login-step", (event) => {
    steps.push((event as CustomEvent<{ step: LoginStep }>).detail.step);
  });
});

afterEach(() => {
  element.remove();
  server.resetHandlers();
});

function root(): ShadowRoot {
  return element.shadowRoot!;
}

async function transition(action: () => void): Promise<void> {
  const nextCount = steps.length + 1;
  action();
  await vi.waitFor(() => expect(steps).toHaveLength(nextCount));
  await element.updateComplete;
  await Promise.all(
    Array.from(
      root().querySelectorAll<ZlField | ZlAlert>("zl-field, zl-alert"),
      (atom) => atom.updateComplete,
    ),
  );
  expect(element.getAttribute("aria-busy")).toBe("false");
}

async function mount(purpose: LoginPurpose = "login"): Promise<void> {
  element.purpose = purpose;
  await transition(() => document.body.appendChild(element));
}

function clickLink(action: "register" | "sign_in"): void {
  const link = root().querySelector<HTMLAnchorElement>(`a[data-action="${action}"]`);
  expect(link).not.toBeNull();
  let click: Event | undefined;
  root().addEventListener(
    "click",
    (event) => {
      click = event;
    },
    { once: true },
  );
  link!.click();
  // Even a click ignored while busy must not follow href="#" and add a
  // browser-history entry outside the login's own back-navigation sentinel.
  expect(click?.defaultPrevented).toBe(true);
}

function enter(name: string, value: string): void {
  const field = root().querySelector<ZlField>(`zl-field[name="${name}"]`);
  expect(field).not.toBeNull();
  const input = field!.shadowRoot!.querySelector("input")!;
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
}

function submitForm(): void {
  // jsdom cannot submit form-associated custom elements. Form participation
  // is covered in the browser suite; here we exercise the form's listener.
  root()
    .querySelector("form")!
    .dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
}

/** Fills both pages of a sign-up with an email that has an account. */
async function signUpWithTakenEmail(): Promise<void> {
  enter("email", "known@example.com");
  await transition(submitForm);
  enter(PASSWORD_FIELD, "correct-horse-battery-staple");
  await transition(submitForm);
}

function expectEntry(purpose: "login" | "register"): void {
  const login = purpose === "login";
  expect(steps.at(-1)).toMatchObject({ name: login ? "identifier" : "register", purpose });
  expect(root().querySelector(".zl-card-title")?.textContent).toBe(
    login ? "Sign in" : "Create your account",
  );
  expect(root().querySelector(".zl-card-subtitle")?.textContent).toBe(
    login ? "Enter your email to continue" : "Enter your details to get started",
  );
  const links = root().querySelectorAll(".zl-card-nav__link");
  expect(links).toHaveLength(1);
  expect(links[0]?.textContent).toBe(login ? "Sign up" : "Sign in");
  expect(links[0]?.getAttribute("data-action")).toBe(login ? "register" : "sign_in");
}

function expectNoBanner(): void {
  expect(
    root().querySelector("zl-alert[data-zl-step-message], zl-alert[data-zl-step-error]"),
  ).toBeNull();
  expect(steps.at(-1)?.notice).toBeUndefined();
}

describe("<zitadel-login> purpose navigation", () => {
  it.each(["login", "register"] as const)(
    "switches repeatedly through the actual links, starting at %s",
    async (initial) => {
      await mount(initial);
      expectEntry(initial);
      expectNoBanner();
      const calls = [initial === "login" ? "createSignIn" : "createSignUp"];
      let purpose = initial;

      for (let i = 0; i < 6; i++) {
        const action = purpose === "login" ? "register" : "sign_in";
        calls.push(action === "register" ? "createSignUp" : "createSignIn");
        // Empty required fields must not prevent explicit navigation.
        await transition(() => clickLink(action));
        purpose = purpose === "login" ? "register" : "login";
        expectEntry(purpose);
        expectNoBanner();
        expect(root().querySelector("zl-field[invalid]")).toBeNull();
      }

      expect(mock.getCaptured().map(({ kind }) => kind)).toEqual(calls);
    },
  );

  it("ignores repeated link clicks while a switch is pending without following the anchor", async () => {
    await mount();
    let release!: () => void;
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    mock.delayNextSignInCallUntil(pending);

    try {
      clickLink("register");
      await element.updateComplete;
      expect(element.getAttribute("aria-busy")).toBe("true");
      clickLink("register");
      clickLink("register");
      expect(steps).toHaveLength(1);
    } finally {
      release();
      await vi.waitFor(() => expect(steps).toHaveLength(2));
      await element.updateComplete;
    }

    expectEntry("register");
    expectNoBanner();
    expect(mock.getCaptured().map(({ kind }) => kind)).toEqual(["createSignIn", "createSignUp"]);
  });

  it("clears validation errors when the visitor chooses another purpose", async () => {
    await mount();
    submitForm();
    await element.updateComplete;
    expect(root().querySelector("zl-field[invalid]")).not.toBeNull();

    await transition(() => clickLink("register"));
    expectEntry("register");
    expectNoBanner();
    expect(root().querySelector("zl-field[invalid]")).toBeNull();
    await transition(() => clickLink("sign_in"));
    expectEntry("login");
    expectNoBanner();
    expect(root().querySelector("zl-field[invalid]")).toBeNull();
  });

  it("does not carry a failed sign-in banner across explicit purpose switches", async () => {
    applySignInSettings({ providers: [{ slug: "google", name: "Google" }] });
    element.resumeAttemptId = mock.returnFromProvider({
      provider: "google",
      email: "known@example.com",
      error: "access_denied",
    });
    await mount();
    expectEntry("login");
    expect(root().querySelector("zl-alert[data-zl-step-error]")).not.toBeNull();

    await transition(() => clickLink("register"));
    expectEntry("register");
    expectNoBanner();
    await transition(() => clickLink("sign_in"));
    expectEntry("login");
    expectNoBanner();
  });

  it("keeps the typed login name when the visitor goes to the sign-up and back", async () => {
    await mount();
    enter("email", "new@example.com");
    await transition(() => clickLink("register"));
    expectEntry("register");
    expect(root().querySelector<ZlField>('zl-field[name="email"]')?.value).toBe("new@example.com");

    enter("email", "corrected@example.com");
    await transition(() => clickLink("sign_in"));
    expectEntry("login");
    expect(root().querySelector<ZlField>('zl-field[name="email"]')?.value).toBe(
      "corrected@example.com",
    );
  });

  it("goes back to the sign-in and says so when nobody can sign up", async () => {
    await mount();
    applySignInSettings({ signUpOpen: false });

    await transition(() => clickLink("register"));

    expect(steps.at(-1)).toMatchObject({ name: "identifier", error: "error.sign_up_closed" });
    expect(root().querySelector("zl-alert[data-zl-step-error]")?.textContent?.trim()).toBeTruthy();
    // The link that led here is gone.
    expect(root().querySelector('a[data-action="register"]')).toBeNull();
  });

  it("shows no notice in any language when the host sets its English text to an empty string", async () => {
    element.locales = { en: { "notice.user_already_exists": "" } };
    element.lang = "de";
    await mount("register");
    await signUpWithTakenEmail();

    expect(steps.at(-1)?.notice).toBe("notice.user_already_exists");
    expect(root().querySelector("zl-alert[data-zl-step-message]")).toBeNull();
  });

  it("explains an existing email switching to sign-in, then clears the notice on the next step", async () => {
    await mount("register");
    await signUpWithTakenEmail();

    expect(steps.at(-1)).toMatchObject({
      name: "password",
      purpose: "login",
      notice: "notice.user_already_exists",
    });
    expect(root().querySelector(".zl-card-title")?.textContent).toBe("Sign in");
    expect(root().querySelector(".zl-card-subtitle")?.textContent).toBe("Enter your password");
    const notice = root().querySelector<ZlAlert>("zl-alert[data-zl-step-message]");
    expect(notice?.severity).toBe("info");
    expect(notice?.textContent).toContain(
      "An account with these details already exists. Sign in to continue.",
    );
    expect(root().querySelector("zl-alert[data-zl-step-error]")).toBeNull();
    expect(root().querySelector("zl-field")?.getAttribute("autocomplete")).toBe("current-password");

    enter(PASSWORD_FIELD, "correct-horse-battery-staple");
    await element.updateComplete;
    expect(root().querySelector("zl-alert[data-zl-step-message]")).toBe(notice);
    await transition(submitForm);
    expect(steps.at(-1)).toMatchObject({ name: "done", purpose: "login" });
    expectNoBanner();
  });
});
