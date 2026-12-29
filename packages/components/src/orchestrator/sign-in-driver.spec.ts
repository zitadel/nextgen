import {
  applySignInSettings,
  clearSignInSettings,
  setupMockHandlers,
  type CapturedRequest,
  type MockHandle,
} from "@zitadel/api-mock";
import type { CreateSignIn200FieldsItem } from "@zitadel/api/generated/model";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";

import { builtinLocales } from "../locales.js";
import { signInCalls } from "./api-client.js";
import { createLiquidEngine } from "./liquid.js";
import { resolveApi } from "./resolve-api.js";
import { PASSWORD_FIELD, SignInDriver, type SignInDriverOptions } from "./sign-in-driver.js";
import type { LoginView } from "./step.js";

/**
 * Which screen follows which answer. The driver runs against the fake sign-in
 * calls of `@zitadel/api-mock`, without an element: what `<zitadel-login>`
 * makes of a screen is in `zitadel-login.spec.ts`.
 */
const API_BASE = `${window.location.origin}/__nextgen`;
const ALICE = "alice@example.com";
/** Somebody who has an account from the start. */
const TAKEN = "exists@example.com";
const GOOGLE = { slug: "google", name: "Google", template: "google" } as const;
const EMAIL: CreateSignIn200FieldsItem = {
  name: "email",
  type: "email",
  required: true,
  autocomplete: "username",
};
const COMPANY: CreateSignIn200FieldsItem = { name: "companyName", type: "text", required: true };

let mock: MockHandle = setupMockHandlers();
const server = setupServer(...mock.handlers);

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));

beforeEach(() => {
  mock = setupMockHandlers();
  mock.reset();
  server.resetHandlers(...mock.handlers);
});

afterEach(() => {
  clearSignInSettings();
  _resetConfigForTesting();
  vi.restoreAllMocks();
});

afterAll(() => server.close());

function login(options: Partial<SignInDriverOptions> = {}): SignInDriver {
  const { client } = resolveApi(
    configureZitadel({ proxyPath: API_BASE, projectId: "demo-project" }),
    { projectId: "", proxyPath: "", url: "", publishableKey: "" },
    "test",
  );
  return new SignInDriver(signInCalls(client, { projectId: "demo-project" }), {
    purpose: "login",
    steps: "two",
    first: "password",
    offerPasskey: false,
    accountName: "",
    userSchema: "",
    authRequest: "",
    ...options,
  });
}

/** The settings of a project whose sign-up takes any token, so no test does the sums. */
function project(settings: Parameters<typeof applySignInSettings>[0] = {}): void {
  applySignInSettings({ captcha: "turnstile", ...settings });
}

const typed = (fields: Record<string, unknown>) => ({ fields: () => fields });
const PASSWORD = typed({ [PASSWORD_FIELD]: "a long passphrase" });

/** Signs in with a password. */
async function signIn(driver: SignInDriver, email = ALICE): Promise<LoginView> {
  await driver.open();
  await driver.submit("submit", typed({ email }));
  return driver.submit("submit", PASSWORD);
}

/** Signs up with a password. */
async function signUp(driver: SignInDriver, email = ALICE): Promise<LoginView> {
  await driver.open();
  await driver.submit("submit", typed({ email }));
  return driver.submit("submit", PASSWORD);
}

function signUpLogin(options: Partial<SignInDriverOptions> = {}): SignInDriver {
  return login({ purpose: "register", solveCaptcha: async () => "a token", ...options });
}

type Verify = Extract<CapturedRequest, { kind: "verifySignIn" }>;
type SignUp = Extract<CapturedRequest, { kind: "createSignUp" }>;

function proofs(): Verify["body"][] {
  return mock
    .getCaptured()
    .filter((call): call is Verify => call.kind === "verifySignIn")
    .map(({ body }) => body);
}

/** Somebody whose account came from Google and who has nothing else yet. */
async function comesFromGoogle(): Promise<void> {
  project({ providers: [GOOGLE], secondFactor: true });
  await login().resume(mock.returnFromProvider({ provider: "google", email: ALICE }), "login");
}

/** Google knew them from before and asked them for nothing. */
const rememberedByGoogle = () =>
  mock.returnFromProvider({ provider: "google", email: ALICE, remembered: true });

/** What the sign-ups sent, without the calls that only asked what to show. */
function accounts(): SignUp["body"][] {
  return mock
    .getCaptured()
    .filter((call): call is SignUp => call.kind === "createSignUp" && !!call.body.attributes)
    .map(({ body }) => body);
}

/** A screen as a person sees it: its inputs, its buttons with the main one starred, its providers. */
function outline({ step }: LoginView): Record<string, unknown> {
  return {
    name: step.name,
    fields: step.fields.map(({ name }) => name).join(" "),
    actions: step.actions.map(({ name, primary }) => (primary ? `*${name}` : name)).join(" "),
    ...(step.sso_providers ? { providers: step.sso_providers.map(({ id }) => id).join(" ") } : {}),
  };
}

/** Every screen of the login, with the way there. */
const SCREENS: {
  readonly when: string;
  readonly show: () => Promise<LoginView>;
  readonly screen: { name: string; fields: string; actions: string; providers?: string };
}[] = [
  {
    when: "a new project's sign-in",
    show: () => login().open(),
    screen: { name: "identifier", fields: "email", actions: "*submit passkey register" },
  },
  {
    when: "a sign-in on one screen",
    show: () => login({ steps: "one" }).open(),
    screen: { name: "identifier", fields: "email password", actions: "*submit passkey register" },
  },
  {
    when: "a sign-in nobody can sign up for",
    show: () => {
      project({ signUpOpen: false, passkey: false });
      return login().open();
    },
    screen: { name: "identifier", fields: "email", actions: "*submit" },
  },
  {
    when: "a sign-in with providers",
    show: () => {
      project({ providers: [GOOGLE], passkey: false });
      return login().open();
    },
    screen: {
      name: "identifier",
      fields: "email",
      actions: "*submit register",
      providers: "google",
    },
  },
  {
    when: "a sign-in with providers only",
    show: () => {
      project({ providers: [GOOGLE], password: false, passkey: false });
      return login().open();
    },
    screen: { name: "identifier", fields: "", actions: "register", providers: "google" },
  },
  {
    when: "a sign-in that puts the passkey first",
    show: () => login({ first: "passkey" }).open(),
    screen: {
      name: "passkey-first",
      fields: "",
      actions: "*passkey email_fallback register",
    },
  },
  {
    when: "a sign-in with passkeys only",
    show: () => {
      project({ password: false });
      return login().open();
    },
    screen: { name: "passkey-first", fields: "", actions: "*passkey register" },
  },
  {
    when: "another way in than the passkey",
    show: async () => {
      const driver = login({ first: "passkey" });
      await driver.open();
      return driver.submit("email_fallback");
    },
    screen: { name: "identifier", fields: "email", actions: "*submit passkey register back" },
  },
  {
    when: "the password of a login name",
    show: async () => {
      const driver = login();
      await driver.open();
      return driver.submit("submit", typed({ email: ALICE }));
    },
    screen: { name: "password", fields: "password", actions: "*submit back" },
  },
  {
    when: "the passkey as a second factor",
    show: () => {
      project({ secondFactor: true });
      mock.registerCredential(ALICE, "cred_1");
      return signIn(login());
    },
    screen: { name: "passkey", fields: "", actions: "*passkey sign_in" },
  },
  {
    when: "the password as a second factor",
    show: async () => {
      project({ secondFactor: true });
      mock.registerCredential(ALICE, "cred_1");
      const driver = login({ first: "passkey" });
      await driver.open();
      return driver.submit("passkey", { passkey: { id: "cred_1" } });
    },
    screen: { name: "password", fields: "password", actions: "*submit sign_in" },
  },
  {
    when: "a second factor somebody still has to set up",
    show: () => {
      project({ secondFactor: true });
      return signIn(login());
    },
    screen: { name: "passkey-enroll", fields: "", actions: "*passkey_register sign_in" },
  },
  {
    when: "the offer of a passkey",
    show: () => signIn(login({ offerPasskey: true })),
    screen: { name: "register-passkey", fields: "", actions: "*passkey_register skip" },
  },
  {
    when: "a new project's sign-up",
    show: () => signUpLogin().open(),
    screen: { name: "register", fields: "email", actions: "*submit passkey_register sign_in" },
  },
  {
    when: "a sign-up on one screen",
    show: () => signUpLogin({ steps: "one" }).open(),
    screen: {
      name: "register",
      fields: "email password",
      actions: "*submit passkey_register sign_in",
    },
  },
  {
    when: "a sign-up that puts the passkey first",
    show: () => signUpLogin({ first: "passkey", steps: "one" }).open(),
    screen: { name: "register", fields: "email", actions: "submit *passkey_register sign_in" },
  },
  {
    when: "a sign-up with providers only",
    show: () => {
      project({ providers: [GOOGLE], password: false, passkey: false });
      return signUpLogin().open();
    },
    screen: { name: "register", fields: "", actions: "sign_in", providers: "google" },
  },
  {
    when: "the password of a new account",
    show: async () => {
      const driver = signUpLogin();
      await driver.open();
      return driver.submit("submit", typed({ email: ALICE }));
    },
    screen: { name: "register-password", fields: "password", actions: "*submit back" },
  },
  {
    when: "what a provider did not say about somebody new",
    show: () => {
      project({ providers: [GOOGLE], fields: [EMAIL, COMPANY] });
      const attempt = mock.returnFromProvider({ provider: "google", email: ALICE });
      return login().resume(attempt, "login");
    },
    screen: { name: "register-sso", fields: "email companyName", actions: "*submit" },
  },
  {
    when: "a provider account with an address somebody has",
    show: () => {
      project({ providers: [GOOGLE] });
      mock.registerCredential(TAKEN, "cred_1");
      const attempt = mock.returnFromProvider({ provider: "google", email: TAKEN });
      return login().resume(attempt, "login");
    },
    screen: { name: "sso-conflict", fields: "password", actions: "*submit passkey sign_in" },
  },
  {
    when: "a provider that remembered the person where they need a passkey",
    show: async () => {
      await comesFromGoogle();
      return login().resume(rememberedByGoogle(), "login");
    },
    screen: { name: "sso-again", fields: "", actions: "sign_in", providers: "google" },
  },
  {
    when: "an application that asks for consent",
    show: () => {
      mock.openAuthRequest({
        id: "authreq_1",
        client: { client_id: "client_1", name: "Acme Reports" },
        redirect_uri: "https://acme.example/callback",
      });
      return signIn(login({ authRequest: "authreq_1" }));
    },
    screen: { name: "consent", fields: "", actions: "*accept deny" },
  },
  {
    when: "the end",
    show: () => signIn(login()),
    screen: { name: "done", fields: "", actions: "" },
  },
];

describe("SignInDriver screens", () => {
  it.each(SCREENS)("shows $screen.name for $when", async ({ show, screen }) => {
    expect(outline(await show())).toEqual(screen);
  });

  it.each(SCREENS)("has words in every language for $when", async ({ show }) => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const { step } = await show();
    const keys = [
      step.texts.title_key,
      step.texts.description_key,
      ...[...step.fields, ...step.actions].map(({ text_key }) => text_key),
    ];

    for (const locale of Object.values(builtinLocales)) {
      const engine = await createLiquidEngine({ locale });
      for (const key of keys) engine.parseAndRenderSync("{{ key | t }}", { key });
    }
    // The filter warns of a key that has no words and shows the key itself.
    expect(warn).not.toHaveBeenCalled();
  });
});

describe("SignInDriver sign-in", () => {
  it("sends the login name and the password together, whichever screen asked", async () => {
    const two = await signIn(login());
    const driver = login({ steps: "one" });
    await driver.open();
    const one = await driver.submit(
      "submit",
      typed({ email: ` ${ALICE} `, [PASSWORD_FIELD]: "a long passphrase" }),
    );

    expect([two.step.complete, one.step.complete]).toEqual(["show", "show"]);
    const proof = { identifier: ALICE, password: "a long passphrase" };
    expect(proofs()).toEqual([proof, proof]);
  });

  it("does not say whether a login name exists", async () => {
    const { step } = await signIn(login(), "wrong@example.com");

    expect(step).toMatchObject({ name: "password", error: "error.sign_in_refused" });
  });

  it("says that the password is wrong once the server has named the person", async () => {
    project({ providers: [GOOGLE] });
    const driver = login();
    await driver.resume(mock.returnFromProvider({ provider: "google", email: TAKEN }), "login");
    mock.refuseNextSignInCall(403, { code: "sign_in.refused", message: "wrong" });

    const { step } = await driver.submit("submit", PASSWORD);

    expect(step).toMatchObject({ name: "sso-conflict", error: "error.password_incorrect" });
    expect(step.identifier?.value).toBe(TAKEN);
  });

  it("opens the passkey prompt with options for this one try", async () => {
    mock.registerCredential(ALICE, "cred_1");
    const driver = login();
    await driver.open();
    const first = (await driver.submit("passkey")).step.challenge;
    expect(first).toMatchObject({ method: "passkey", options: { challenge: expect.any(String) } });

    const refused = await driver.submit("passkey", { passkey: { id: "cred_unknown" } });

    expect(refused.step).toMatchObject({ name: "identifier", error: "error.passkey_invalid" });
    expect(refused.step.challenge).toBeUndefined();
    const second = (await driver.submit("passkey")).step.challenge;
    expect(second?.challenge_id).not.toBe(first?.challenge_id);
    // The options of the first prompt were good for one answer.
    expect(proofs()).toEqual([{ passkey: { id: "cred_unknown" } }, {}]);
  });

  it("asks for new options when the ones for a new passkey are old", async () => {
    const driver = login({ offerPasskey: true });
    await signIn(driver);
    const calls = proofs().length;
    await driver.submit("passkey_register");
    expect(proofs()).toHaveLength(calls);

    const later = performance.now() + 5 * 60_000;
    vi.spyOn(performance, "now").mockReturnValue(later);
    const { step } = await driver.submit("passkey_register");

    expect(proofs().slice(calls)).toEqual([{}]);
    expect(step.challenge?.method).toBe("passkey_register");
  });

  it("goes on without a passkey when the person skips the offer", async () => {
    const driver = login({ offerPasskey: true });
    await signIn(driver);

    expect((await driver.submit("skip")).step.name).toBe("done");
    expect(proofs().at(-1)).toEqual({ skip: true });
  });

  it("starts anew when the server lost the sign-in, and blames the cookie the second time", async () => {
    const gone = { code: "att.not_found", message: "not found" };
    const driver = login();
    await driver.open();
    await driver.submit("submit", typed({ email: ALICE }));

    mock.refuseNextSignInCall(404, gone);
    const first = await driver.submit("submit", PASSWORD);
    expect(first.step).toMatchObject({ name: "identifier", error: "error.restart_required" });
    // What was typed is still there.
    expect(first.step.fields[0]?.value).toBe(ALICE);

    mock.refuseNextSignInCall(404, gone);
    const second = await driver.submit("submit", typed({ email: ALICE, password: "again" }));
    expect(second.step.error).toBe("error.sign_in_cookie_missing");

    // One that works again takes the blame back.
    await driver.submit("submit", typed({ email: ALICE }));
    mock.refuseNextSignInCall(404, gone);
    expect((await driver.submit("submit", PASSWORD)).step.error).toBe("error.restart_required");
  });

  it("keeps the screen when the server is down, and throws what no screen can say", async () => {
    const driver = login();
    await driver.open();
    await driver.submit("submit", typed({ email: ALICE }));

    mock.refuseNextSignInCall(503, { code: "internal", message: "down" });
    const view = await driver.submit("submit", PASSWORD);
    expect(view.step).toMatchObject({ name: "password", error: "error.sign_in_server" });
    expect(view.cause).toBeDefined();

    mock.refuseNextSignInCall(403, { code: "proj.origin_not_allowed", message: "origin" });
    await expect(driver.submit("submit", PASSWORD)).rejects.toMatchObject({ status: 403 });
  });
});

describe("SignInDriver sign-up", () => {
  beforeEach(() => project());

  it("creates the account in the schema the page names", async () => {
    const view = await signUp(signUpLogin({ userSchema: "customers" }));

    expect(view.step).toMatchObject({ name: "done", purpose: "register" });
    expect(mock.getCaptured()[0]).toMatchObject({
      kind: "createSignUp",
      body: { schema: "customers" },
    });
    expect(accounts()).toEqual([
      {
        attempt_id: "att_mock_1",
        attributes: { email: ALICE },
        password: "a long passphrase",
        captcha: "a token",
      },
    ]);
  });

  it("sends a number as a number and a dotted name as a level", async () => {
    project({
      fields: [
        EMAIL,
        { name: "address.city", type: "text", required: false },
        { name: "address.zip", type: "number", required: false },
        { name: "nickname", type: "text", required: false },
      ],
    });
    const driver = signUpLogin();
    await driver.open();
    await driver.submit(
      "submit",
      typed({ email: ALICE, "address.city": "Bern", "address.zip": "3000", nickname: "" }),
    );
    await driver.submit("submit", PASSWORD);

    expect(accounts()[0]?.attributes).toEqual({
      email: ALICE,
      address: { city: "Bern", zip: 3000 },
    });
  });

  it("solves a refused captcha once more by itself, then says so", async () => {
    const solveCaptcha = vi.fn(async () => "a token");
    const refused = { code: "sign_up.captcha_refused", message: "refused" };
    const driver = signUpLogin({ solveCaptcha });
    await driver.open();
    await driver.submit("submit", typed({ email: ALICE }));

    mock.refuseNextSignInCall(403, refused);
    expect((await driver.submit("submit", PASSWORD)).step.name).toBe("done");
    expect(solveCaptcha).toHaveBeenCalledTimes(2);

    const unlucky = signUpLogin({ solveCaptcha: async () => "" });
    const view = await signUp(unlucky, "bob@example.com");
    expect(view.step).toMatchObject({
      name: "register-password",
      error: "error.signup_check_failed",
    });
  });

  it("asks for a new captcha after a try that used it up, and keeps it after a typing error", async () => {
    const solveCaptcha = vi.fn(async () => "a token");
    project({ passwordLength: { min: 8, max: 64 } });
    const driver = signUpLogin({ solveCaptcha });
    await driver.open();
    await driver.submit("submit", typed({ email: ALICE }));

    const short = await driver.submit("submit", typed({ [PASSWORD_FIELD]: "short" }));
    expect(short.step).toMatchObject({
      name: "register-password",
      error: "error.password_min_length",
    });
    expect(solveCaptcha).toHaveBeenCalledTimes(1);

    mock.refuseNextSignInCall(500, { code: "internal", message: "down" });
    await driver.submit("submit", PASSWORD);
    expect(solveCaptcha).toHaveBeenCalledTimes(1);

    expect((await driver.submit("submit", PASSWORD)).step.name).toBe("done");
    expect(solveCaptcha).toHaveBeenCalledTimes(2);
  });

  it("says how to show a captcha it has no widget for", async () => {
    const view = await signUp(signUpLogin({ solveCaptcha: undefined }));

    expect(view.step.error).toBe("error.signup_check_failed");
    expect((view.cause as Error).cause).toMatchObject({
      message: expect.stringContaining("solveCaptcha"),
    });
    expect(accounts()).toEqual([]);
  });

  it("goes back to the screen that asked for what the server refuses", async () => {
    const driver = signUpLogin();
    await driver.open();
    await driver.submit("submit", typed({ email: ALICE }));
    mock.refuseNextSignInCall(400, {
      code: "req.invalid",
      message: "invalid",
      details: { details: { fields: ["attributes.email"] } },
    });

    const { step } = await driver.submit("submit", PASSWORD);

    expect(step).toMatchObject({ name: "register", error: "error.email_invalid" });
  });

  it("goes on to sign in somebody who has an account", async () => {
    const { step } = await signUp(signUpLogin(), TAKEN);

    expect(step).toMatchObject({
      name: "password",
      purpose: "login",
      notice: "notice.user_already_exists",
      identifier: { value: TAKEN },
    });
  });

  it("stays when what is taken is not the login name", async () => {
    const driver = signUpLogin();
    await driver.open();
    await driver.submit("submit", typed({ email: ALICE }));
    mock.refuseNextSignInCall(409, {
      code: "user.already_exists",
      message: "taken",
      details: { details: { keys: ["employee_number"] } },
    });

    const { step } = await driver.submit("submit", PASSWORD);

    expect(step).toMatchObject({ name: "register", error: "error.user_already_exists" });
  });

  it("creates an account with a passkey, and prompts again without a second one", async () => {
    const driver = signUpLogin();
    await driver.open();
    const first = await driver.submit("passkey_register", typed({ email: ALICE }));
    expect(first.step.challenge?.method).toBe("passkey_register");

    // The person closed the prompt and tries again.
    await driver.submit("passkey_register", typed({ email: ALICE }));
    expect(accounts()).toHaveLength(1);

    const done = await driver.submit("passkey_register", { passkey: { id: "cred_new" } });
    expect(done.step).toMatchObject({ name: "done", purpose: "register" });
  });

  it("creates another account when the person changed what they typed before the passkey", async () => {
    const driver = signUpLogin();
    await driver.open();
    await driver.submit("passkey_register", typed({ email: ALICE }));
    await driver.submit("passkey_register", typed({ email: "bob@example.com" }));

    expect(accounts().map(({ attributes }) => attributes)).toEqual([
      { email: ALICE },
      { email: "bob@example.com" },
    ]);
  });

  it("creates nothing when the person goes back while the captcha runs", async () => {
    const stop = new AbortController();
    const driver = signUpLogin({ solveCaptcha: () => new Promise<string>(() => {}) });
    await driver.open();
    await driver.submit("submit", typed({ email: ALICE }));

    const sending = driver.submit("submit", { ...PASSWORD, signal: stop.signal });
    stop.abort();

    await expect(sending).rejects.toMatchObject({ name: "AbortError" });
    expect(accounts()).toEqual([]);
    expect((await driver.submit("back")).step.name).toBe("register");
  });

  it("opens the sign-in where nobody can sign up", async () => {
    project({ signUpOpen: false });
    const { step } = await signUpLogin().open();

    expect(step).toMatchObject({
      name: "identifier",
      purpose: "login",
      error: "error.sign_up_closed",
    });
  });
});

describe("SignInDriver after a provider", () => {
  beforeEach(() => project({ providers: [GOOGLE], fields: [EMAIL, COMPANY] }));

  it("keeps the screen the person left from, for one who comes back without the provider", async () => {
    const driver = login();
    await driver.open();

    const { step } = await driver.submit("sso", {
      provider: { id: "google", returnTo: `${window.location.origin}/login` },
    });

    expect(step.redirect_url).toMatch(/^https:\/\/idp\.mock\.invalid\/authorize/);
    expect(step.name).toBe("identifier");
  });

  it("asks somebody new for what is missing and then signs them in", async () => {
    const driver = login();
    await driver.resume(mock.returnFromProvider({ provider: "google", email: ALICE }), "login");

    const { step } = await driver.submit("submit", typed({ email: ALICE, companyName: "Acme" }));

    expect(step.name).toBe("done");
    expect(proofs().at(-1)).toEqual({ attributes: { email: ALICE, companyName: "Acme" } });
  });

  it("says that a value the provider vouched for cannot be changed", async () => {
    const driver = login();
    await driver.resume(mock.returnFromProvider({ provider: "google", email: ALICE }), "login");

    const { step } = await driver.submit(
      "submit",
      typed({ email: "other@example.com", companyName: "Acme" }),
    );

    expect(step).toMatchObject({
      name: "register-sso",
      error: "error.sso_verified_unique_value_changed",
    });
  });

  it.each([
    ["login", "identifier"],
    ["register", "register"],
  ] as const)("says on the %s screen that the provider was cancelled", async (purpose, name) => {
    const attempt = mock.returnFromProvider({
      provider: "google",
      email: ALICE,
      error: "access_denied",
    });

    const { step } = await signUpLogin({ purpose: "login" }).resume(attempt, purpose);

    expect(step).toMatchObject({ name, error: "error.sso_cancelled" });
  });

  it.each([
    [403, "sign_in.provider_account_mismatch", "error.sso_account_mismatch"],
    [409, "att.unmet_authentication_requirements", "error.unmet_authentication_requirements"],
  ])("keeps a person who has to sign in there again: %i %s", async (status, code, error) => {
    await comesFromGoogle();
    const attempt = rememberedByGoogle();
    await login().resume(attempt, "login");

    for (const purpose of ["login", "register"] as const) {
      mock.refuseNextSignInCall(status, { code, message: "refused" });
      const { step } = await login().resume(attempt, purpose);
      expect(step).toMatchObject({ name: "sso-again", error });
    }
  });

  it("lets the owner of the address go on after they proved that it is them", async () => {
    mock.registerCredential(TAKEN, "cred_1");
    const driver = login();
    await driver.resume(mock.returnFromProvider({ provider: "google", email: TAKEN }), "login");

    expect((await driver.submit("submit", PASSWORD)).step.name).toBe("done");
    expect(proofs().at(-1)).toEqual({ identifier: TAKEN, password: "a long passphrase" });
  });
});
