import { signupProof } from "./fixtures/signup-pow.js";
import { ZitadelClient } from "@zitadel/api/runtime/client";
import {
  createFlow,
  exchangeHandoff,
  getFlowStep,
  submitFlowStep,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, test, vi } from "vitest";

import type { MockHandle } from "./handlers.js";
import {
  applyBranding,
  applyPasskey,
  applySession,
  applySsoProviders,
  applyTerminalResume,
  clearBranding,
  clearPasskey,
  clearSession,
  clearSsoProviders,
  clearTerminalResume,
  MOCK_AUTHORIZATION_CODE,
  PASSWORD_FIELD,
  setupMockHandlers,
} from "./index.js";

const PROJECT_ID = "proj_demo";

/**
 * Decode the payload of a JWT without verifying its signature. Used by the
 * handoff-token assertions below to inspect the `sub` claim — the standalone
 * `/sessions/exchange` endpoint already verifies the signature elsewhere.
 */
function decodeJwtPayload(token: string): { sub: string } {
  const parts = token.split(".");
  if (parts.length !== 3) {
    throw new Error(`expected three JWT parts, got ${parts.length}`);
  }
  const [, payload] = parts as [string, string, string];
  return JSON.parse(Buffer.from(payload, "base64url").toString("utf8")) as {
    sub: string;
  };
}

/**
 * A hold the mock awaits before it answers, which records when the mock starts waiting on it.
 * Once `entered()` is true and the hold is not released, the request cannot have been answered.
 */
type Hold = {
  readonly released: Promise<void>;
  readonly entered: () => boolean;
  readonly release: () => void;
};

/**
 * Creates a {@link Hold}.
 *
 * @returns The hold to pass to one of the mock's delay switches.
 */
function hold(): Hold {
  let release = () => {};
  let entered = false;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const released = {
    // biome-ignore lint/suspicious/noThenProperty: the mock awaits this thenable, so the call marks entry.
    then: (...args: Parameters<Promise<void>["then"]>) => {
      entered = true;
      return gate.then(...args);
    },
  } as unknown as Promise<void>;
  return { released, entered: () => entered, release: () => release() };
}

const server = setupServer();
let mock: MockHandle = setupMockHandlers();

/**
 * The client the flows are driven with. Any absolute URL works: the
 * orval-generated handlers match any origin before their `/flows` paths.
 */
const client = new ZitadelClient({ baseUrl: "http://localhost" });

beforeAll(() => {
  server.listen({ onUnhandledRequest: "error" });
});

afterAll(() => {
  server.close();
});

beforeEach(() => {
  mock = setupMockHandlers();
  server.use(...mock.handlers);
  mock.reset();
  clearBranding();
  // The passkey offer is a module-level overlay like branding; clear it so a
  // test that enables it cannot leak the action into the next test's flow.
  clearPasskey();
  clearSession();
  clearSsoProviders();
  clearTerminalResume();
});

afterEach(() => {
  server.resetHandlers();
});

describe("setupMockHandlers", () => {
  test("a one-shot submit refusal preserves the current step for retry", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const password = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@example.com" },
    });
    mock.rejectNextSubmit("error.invalid_credentials");
    await expect(
      submitFlowStep(client, start.id, {
        session_token: password.session_token,
        action: "submit",
        fields: { [PASSWORD_FIELD]: "incorrect" },
      }),
    ).rejects.toMatchObject({
      status: 400,
      body: { step: { name: "password", error: "error.invalid_credentials" } },
    });
    expect((await getFlowStep(client, start.id)).step.name).toBe(password.step.name);
    const done = await submitFlowStep(client, start.id, {
      session_token: password.session_token,
      action: "submit",
      fields: { [PASSWORD_FIELD]: "corrected" },
    });
    expect(done.step.complete).toBe("show");
    expect(done.handoff_token).toBeTruthy();
  });

  test("a delayed flow start is captured and answers once released", async () => {
    const gate = hold();
    mock.delayNextFlowStartUntil(gate.released);

    let answered = false;
    const held = createFlow(client, { purpose: "login", project_id: PROJECT_ID }).then((flow) => {
      answered = true;
      return flow;
    });
    await vi.waitFor(() => expect(gate.entered()).toBe(true));
    const settled = answered;
    gate.release();

    expect(mock.getCaptured().some((r) => r.kind === "createFlow")).toBe(true);
    expect(settled).toBe(false);
    expect((await held).step.name).toBe("identifier");
  });

  test("a delayed submit is captured before it advances, and reset clears pending faults", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    let release!: () => void;
    mock.delayNextSubmitUntil(
      new Promise<void>((resolve) => {
        release = resolve;
      }),
    );
    const pending = submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@example.com" },
    });
    try {
      await vi.waitFor(() =>
        expect(mock.getCaptured().some((r) => r.kind === "submitFlowStep")).toBe(true),
      );
      expect((await getFlowStep(client, start.id)).step.name).toBe("identifier");
    } finally {
      release();
    }
    expect((await pending).step.name).toBe("password");

    mock.rejectNextSubmit("error.invalid_credentials");
    mock.failNextExchange();
    mock.reset();
    const fresh = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    expect(
      (
        await submitFlowStep(client, fresh.id, {
          session_token: fresh.session_token,
          action: "submit",
          fields: { email: "alice@example.com" },
        })
      ).step.name,
    ).toBe("password");
    await expect(
      exchangeHandoff(client, { handoff_token: "mock-handoff" }, { project_id: PROJECT_ID }),
    ).resolves.toBeDefined();
  });

  test("a one-shot exchange failure returns the server's unavailable envelope", async () => {
    mock.failNextExchange();
    await expect(
      exchangeHandoff(client, { handoff_token: "mock-handoff" }, { project_id: PROJECT_ID }),
    ).rejects.toMatchObject({
      status: 503,
      body: { code: "unavailable" },
    });
    await expect(
      exchangeHandoff(client, { handoff_token: "mock-handoff" }, { project_id: PROJECT_ID }),
    ).resolves.toBeDefined();
  });

  test("walks the split sign-in: identifier -> password -> done", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    expect(start.step.name).toBe("identifier");
    expect(start.step.fields?.map((f) => f.name)).toEqual(["email"]);
    expect(start.id).toBeTruthy();

    const password = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@acme.com" },
    });
    // The real default flow collects the credential on its own step, keyed by
    // the schema pointer — not plain `password` (the server 400s on that).
    expect(password.step.name).toBe("password");
    expect(password.step.fields?.map((f) => f.name)).toEqual([PASSWORD_FIELD]);
    // ADR 022: the engine injects `back` on any step with a predecessor.
    expect(password.step.actions?.some((a) => a.kind === "back")).toBe(true);

    const done = await submitFlowStep(client, start.id, {
      session_token: password.session_token,
      action: "submit",
      fields: { [PASSWORD_FIELD]: "hunter2" },
    });
    expect(done.step.name).toBe("done");
    // complete: "show" — the web component fires zitadel-flow-complete and
    // waits for the app to navigate; the server does not redirect.
    expect(done.step.complete).toBe("show");
    expect(done.redirect_uri).toBeUndefined();
    expect(done.handoff_token).toBeTruthy();
  });

  test("refuses a read of a flow whose terminal step it already answered", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const password = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@acme.com" },
    });
    await submitFlowStep(client, start.id, {
      session_token: password.session_token,
      action: "submit",
      fields: { [PASSWORD_FIELD]: "hunter2" },
    });

    await expect(getFlowStep(client, start.id)).rejects.toMatchObject({
      status: 410,
      body: { code: "flow.completed" },
    });
  });

  test("a delayed exchange is captured and answers once released", async () => {
    const gate = hold();
    mock.delayNextExchangeUntil(gate.released);

    let answered = false;
    const held = exchangeHandoff(
      client,
      { handoff_token: "mock-handoff" },
      { project_id: PROJECT_ID },
    ).then((session) => {
      answered = true;
      return session;
    });
    await vi.waitFor(() => expect(gate.entered()).toBe(true));
    const settled = answered;
    gate.release();

    expect(mock.getCaptured().some((r) => r.kind === "exchangeHandoff")).toBe(true);
    expect(settled).toBe(false);
    await expect(held).resolves.toBeDefined();
  });

  test("reset clears a pending exchange delay", async () => {
    mock.delayNextExchangeUntil(new Promise<void>(() => {}));
    mock.reset();

    await expect(
      exchangeHandoff(client, { handoff_token: "mock-handoff" }, { project_id: PROJECT_ID }),
    ).resolves.toBeDefined();
  });

  test("reports each step's purpose, and switches it only when asked", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    expect(start.step.purpose).toBe("login");

    const register = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "register",
      fields: {},
    });
    expect(register.step.name).toBe("register");
    expect(register.step.purpose).toBe("register");
    // The visitor chose to sign up: nothing to explain.
    expect(register.step.notice).toBeUndefined();

    const password = await submitFlowStep(client, start.id, {
      session_token: register.session_token,
      action: "submit",
      fields: { email: "new@acme.com" },
    });
    expect(password.step.name).toBe("register-password");
    expect(password.step.purpose).toBe("register");
  });

  test.each([
    {
      purpose: "login",
      action: "submit",
      email: "new@example.com",
      name: "register",
      nextPurpose: "register",
      notice: "notice.user_not_found",
    },
    {
      purpose: "register",
      action: "submit",
      email: "known@example.com",
      name: "password",
      nextPurpose: "login",
      notice: "notice.user_already_exists",
    },
    {
      purpose: "register",
      action: "passkey_register",
      email: "known@example.com",
      name: "password",
      nextPurpose: "login",
      notice: "notice.user_already_exists",
    },
  ] as const)(
    "routes $purpose $action for $email and explains the automatic switch once",
    async ({ purpose, action, email, name, nextPurpose, notice }) => {
      mock = setupMockHandlers({ accounts: ["known@example.com"] });
      server.resetHandlers(...mock.handlers);
      const start = await createFlow(client, { purpose, project_id: PROJECT_ID });
      const switched = await submitFlowStep(client, start.id, {
        session_token: start.session_token,
        action,
        fields: { email },
      });

      expect(switched.step).toMatchObject({ name, purpose: nextPurpose, notice });
      expect(switched.step.challenge).toBeUndefined();
      expect(switched.session_token).not.toBe(start.session_token);
      expect(switched.step.error).toBeUndefined();
      const resumed = await getFlowStep(client, start.id);
      expect(resumed.step).toMatchObject({ name, purpose: nextPurpose });
      expect(resumed.step.notice).toBeUndefined();
    },
  );

  test.each([
    { purpose: "login", email: "KNOWN@example.com", name: "password" },
    { purpose: "register", email: "new@example.com", name: "register-password" },
  ] as const)("keeps $purpose for $email without a notice", async ({ purpose, email, name }) => {
    mock = setupMockHandlers({ accounts: ["known@example.com"] });
    server.resetHandlers(...mock.handlers);
    const start = await createFlow(client, { purpose, project_id: PROJECT_ID });
    const next = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email },
    });

    expect(next.step).toMatchObject({ name, purpose });
    expect(next.step.notice).toBeUndefined();
  });

  /** A mock whose typed emails route by account, as `accounts` opts in. */
  function routeByAccount(accounts: readonly string[]): void {
    mock = setupMockHandlers({ accounts });
    server.resetHandlers(...mock.handlers);
  }

  async function submitEmail(purpose: "login" | "register", email: string) {
    const start = await createFlow(client, { purpose, project_id: PROJECT_ID });
    const next = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email },
    });
    return { id: start.id, next };
  }

  test("a provider's return asks the same accounts as a typed email", async () => {
    routeByAccount(["known@example.com"]);
    const id = mock.returnFromProvider({ provider: "google", email: "known@example.com" });

    expect((await getFlowStep(client, id)).step.name).toBe("sso-conflict");
  });

  test("the password-account fixture signs in instead of failing sign-up", async () => {
    // The default flow wires user_already_exists on register, so the
    // collision is the switch, not the unwired `error.email_exists`.
    routeByAccount([]);
    const { next } = await submitEmail("register", "exists@example.com");

    expect(next.step).toMatchObject({
      name: "password",
      purpose: "login",
      notice: "notice.user_already_exists",
    });
    expect(next.step.error).toBeUndefined();
  });

  test("back from the password step a sign-up switched to signs up again", async () => {
    routeByAccount(["known@example.com"]);
    const { id, next: password } = await submitEmail("register", "known@example.com");

    const back = await submitFlowStep(client, id, {
      session_token: password.session_token,
      action: "back",
      fields: {},
    });
    expect(back.step).toMatchObject({ name: "register", purpose: "register" });
    expect(back.step.notice).toBeUndefined();

    // A hand-off from sign-in afterwards goes back to sign-in.
    const identifier = await submitFlowStep(client, id, {
      session_token: back.session_token,
      action: "sign_in",
      fields: {},
    });
    const again = await submitFlowStep(client, id, {
      session_token: identifier.session_token,
      action: "submit",
      fields: { email: "known@example.com" },
    });
    const backAgain = await submitFlowStep(client, id, {
      session_token: again.session_token,
      action: "back",
      fields: {},
    });
    expect(backAgain.step).toMatchObject({ name: "identifier", purpose: "login" });
  });

  test("an account the mock signs up is found by the next flow until reset", async () => {
    routeByAccount(["known@example.com"]);
    const { id, next: password } = await submitEmail("register", "new@example.com");
    const done = await submitFlowStep(client, id, {
      session_token: password.session_token,
      action: "submit",
      gate_proofs: { signup_pow: signupProof(password.session_token) },
      fields: { [PASSWORD_FIELD]: "correct-horse-battery-staple" },
    });
    expect(done.step.name).toBe("done");

    const signIn = await submitEmail("login", "NEW@example.com");
    expect(signIn.next.step).toMatchObject({ name: "password", purpose: "login" });
    expect(signIn.next.step.notice).toBeUndefined();

    mock.reset();
    expect((await submitEmail("login", "new@example.com")).next.step.name).toBe("register");
    expect((await submitEmail("login", "known@example.com")).next.step.name).toBe("password");
  });

  test.each([
    {
      origin: "a sign-up that collides with an account",
      email: "exists@example.com",
      via: "sso-conflict",
    },
    {
      origin: "a new identity that chooses sign-in",
      email: "ada@example.test",
      via: "register-sso",
    },
  ] as const)("$origin finishes as a sign-in", async ({ email, via }) => {
    const id = mock.returnFromProvider({ provider: "google", email, purpose: "register" });
    let step = await getFlowStep(client, id);
    expect(step.step.name).toBe(via);

    if (via === "register-sso") {
      step = await submitFlowStep(client, id, {
        session_token: step.session_token,
        action: "sign_in",
        fields: {},
      });
      step = await submitFlowStep(client, id, {
        session_token: step.session_token,
        action: "submit",
        fields: { email },
      });
    }
    const done = await submitFlowStep(client, id, {
      session_token: step.session_token,
      action: "submit",
      fields: { [PASSWORD_FIELD]: "correct-horse-battery-staple" },
    });

    expect(done.step).toMatchObject({ name: "done", purpose: "login" });
  });

  test("captures every request body for assertions", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@acme.com", password: "hunter2" },
    });
    await getFlowStep(client, start.id);

    const captured = mock.getCaptured();
    expect(captured).toHaveLength(3);
    expect(captured[0]).toEqual({
      kind: "createFlow",
      body: { purpose: "login", project_id: PROJECT_ID },
    });
    expect(captured[1]).toMatchObject({
      kind: "submitFlowStep",
      body: { fields: { email: "alice@acme.com", password: "hunter2" } },
    });
    expect(captured[2]).toMatchObject({ kind: "getFlowStep" });
  });

  test("rotates the session token on every response", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const submit = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@acme.com" },
    });
    expect(start.session_token).not.toBe(submit.session_token);
  });

  test("routes register through two-step sign-up to done", async () => {
    const start = await createFlow(client, { purpose: "register", project_id: PROJECT_ID });
    expect(start.step.name).toBe("register");
    expect(start.step.fields?.some((f) => f.name === "email")).toBe(true);
    expect(start.step.fields?.some((f) => f.name === "given_name")).toBe(true);
    expect(start.step.fields?.some((f) => f.name === "family_name")).toBe(true);
    expect(start.step.fields?.some((f) => f.name === "date_of_birth")).toBe(true);

    const passwordStep = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: {
        email: "alice@acme.com",
        given_name: "Alice",
        family_name: "Acme",
      },
    });
    expect(passwordStep.step.name).toBe("register-password");
    // Same schema pointer as the sign-in credential step — the real flow
    // definition declares `x-auth-methods#password` on both.
    expect(passwordStep.step.fields?.map((f) => f.name)).toEqual([PASSWORD_FIELD]);
    expect(passwordStep.step.gates.signup_pow).toEqual({
      kind: "captcha",
      provider: "zitadel_pow",
    });
    const prepared = await getFlowStep(client, passwordStep.id);
    expect(prepared.step.gates.signup_pow?.challenge?.challenge_id).toBe(
      `ch_mock_${prepared.session_token}`,
    );
    mock.rejectNextSubmit("error.password_policy");
    await expect(
      submitFlowStep(client, passwordStep.id, {
        session_token: passwordStep.session_token,
        action: "submit",
        gate_proofs: { signup_pow: signupProof(prepared.session_token) },
        fields: { [PASSWORD_FIELD]: "short" },
      }),
    ).rejects.toHaveProperty("body.step.gates.signup_pow", {
      kind: "captcha",
      provider: "zitadel_pow",
    });
    expect(
      (await getFlowStep(client, passwordStep.id)).step.gates.signup_pow?.challenge,
    ).toBeDefined();

    const done = await submitFlowStep(client, passwordStep.id, {
      session_token: passwordStep.session_token,
      action: "submit",
      gate_proofs: { signup_pow: signupProof(passwordStep.session_token) },
      fields: { [PASSWORD_FIELD]: "hunter2" },
    });
    expect(done.step.name).toBe("done");
    expect(done.step.complete).toBe("show");
    expect(done.handoff_token).toBeTruthy();
  });

  test("redirects to SSO on the reserved action", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const submit = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "sso",
      fields: {},
      sso_provider_id: "google",
      return_target: "http://localhost/login",
    });
    expect(submit.step.name).toBe("sso-redirect");
    expect(submit.step.redirect_url).toBeTruthy();
  });

  /**
   * The engine requires `return_target` on an sso submission, so the mock
   * must not hand back a redirect to a caller that omits it.
   */
  test("refuses an sso submission without return_target", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    await expect(
      submitFlowStep(client, start.id, {
        session_token: start.session_token,
        action: "sso",
        fields: {},
        sso_provider_id: "google",
      }),
    ).rejects.toMatchObject({ status: 400, body: { code: "req.invalid" } });
    // A refused submission is still a request the caller made.
    const captured = mock.getCaptured();
    expect(captured[captured.length - 1]).toMatchObject({
      kind: "submitFlowStep",
      body: { action: "sso", sso_provider_id: "google" },
    });
  });

  /**
   * A provider id on an ordinary submit is a malformed request, not a choice
   * of provider. The engine reserves `action: "sso"` for that, so the mock
   * must not accept the looser shape and hand back a pass the engine would
   * not give.
   */
  test("ignores a provider id on an ordinary submit", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const submit = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "ada@example.test" },
      sso_provider_id: "google",
    });
    expect(submit.step.name).toBe("password");
  });

  /**
   * Credential failures land on the **password** step, which is the first
   * request that can fail authentication in the split flow. The error address
   * comes from the flow context, since the password submit carries no email.
   */
  async function submitCredentials(email: string) {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const password = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email },
    });
    expect(password.step.name).toBe("password");
    return submitFlowStep(client, start.id, {
      session_token: password.session_token,
      action: "submit",
      fields: { [PASSWORD_FIELD]: "hunter2" },
    });
  }

  test("sign-in wrong credentials stays on password with a field error", async () => {
    const submit = await submitCredentials("wrong@example.com");
    expect(submit.step.name).toBe("password");
    expect(submit.step.error).toBe("error.invalid_credentials");
  });

  test("sign-in server error stays on password with a form-level error key", async () => {
    const submit = await submitCredentials("server@example.com");
    expect(submit.step.name).toBe("password");
    expect(submit.step.error).toBe("error.sign_in_server");
  });

  test("back from the password step returns to the identifier", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const password = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@acme.com" },
    });
    const back = await submitFlowStep(client, start.id, {
      session_token: password.session_token,
      action: "back",
      fields: {},
    });
    expect(back.step.name).toBe("identifier");
  });

  test("passkey-login: pre-registered credential reaches done with challenge round-trip", async () => {
    mock.registerCredential("alice@acme.com", "cred-alice-1");

    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const login = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "passkey",
      fields: {},
    });
    expect(login.step.name).toBe("passkey-login");
    expect(login.step.challenge).toBeTruthy();

    const done = await submitFlowStep(client, login.id, {
      session_token: login.session_token,
      action: "submit",
      fields: {},
      challenge_response: { proof: { id: "cred-alice-1" } },
    });
    expect(done.step.name).toBe("done");
    expect(done.handoff_token).toBeTruthy();
    expect(decodeJwtPayload(done.handoff_token ?? "").sub).toBe("alice@acme.com");
  });

  test("passkey-login: discoverable credential carries authenticated user into handoff token", async () => {
    mock.registerCredential("bob@example.com", "cred-bob-1");

    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const login = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "passkey",
      fields: {},
    });
    expect(login.step.name).toBe("passkey-login");

    const done = await submitFlowStep(client, login.id, {
      session_token: login.session_token,
      action: "submit",
      fields: {},
      challenge_response: { proof: { id: "cred-bob-1" } },
    });
    expect(done.step.name).toBe("done");
    expect(done.handoff_token).toBeTruthy();
    expect(decodeJwtPayload(done.handoff_token ?? "").sub).toBe("bob@example.com");
  });

  test("passkey-login: unregistered credential stays on passkey-login with error", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const login = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "passkey",
      fields: {},
    });
    expect(login.step.name).toBe("passkey-login");

    const fail = await submitFlowStep(client, login.id, {
      session_token: login.session_token,
      action: "submit",
      fields: {},
      challenge_response: { proof: { id: "cred-unknown" } },
    });
    expect(fail.step.name).toBe("passkey-login");
    expect(fail.step.error).toBe("error.passkey_not_registered");
    expect(fail.step.challenge).toBeUndefined();
  });

  test("passkey-login: submit without proof stays on passkey-login with error", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const login = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "passkey",
      fields: {},
    });
    expect(login.step.name).toBe("passkey-login");

    const fail = await submitFlowStep(client, login.id, {
      session_token: login.session_token,
      action: "submit",
      fields: {},
    });
    expect(fail.step.name).toBe("passkey-login");
    expect(fail.step.error).toBe("error.passkey_not_registered");
    expect(fail.step.challenge).toBeUndefined();
  });

  test("merges the active branding overlay onto every response", async () => {
    applyBranding({ layout: "split", logo_url: "https://logo.example/img.svg" });

    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    expect(start.branding).toMatchObject({
      layout: "split",
      logo_url: "https://logo.example/img.svg",
    });

    clearBranding();
    const next = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@acme.com" },
    });
    expect(next.branding).toBeUndefined();
  });

  describe("back-navigation (ADR 022)", () => {
    test("register-password → back → register", async () => {
      const start = await createFlow(client, { purpose: "register", project_id: PROJECT_ID });
      expect(start.step.name).toBe("register");

      const regPw = await submitFlowStep(client, start.id, {
        session_token: start.session_token,
        action: "submit",
        fields: { email: "alice@acme.com", given_name: "Alice", family_name: "Acme" },
      });
      expect(regPw.step.name).toBe("register-password");
      expect(regPw.step.actions?.find((a) => a.kind === "back")).toBeTruthy();

      const back = await submitFlowStep(client, regPw.id, {
        session_token: regPw.session_token,
        action: "back",
        fields: {},
      });
      expect(back.step.name).toBe("register");
    });

    test("back rotates the session token", async () => {
      const start = await createFlow(client, { purpose: "register", project_id: PROJECT_ID });
      const regPw = await submitFlowStep(client, start.id, {
        session_token: start.session_token,
        action: "submit",
        fields: { email: "alice@acme.com", given_name: "Alice", family_name: "Acme" },
      });
      const back = await submitFlowStep(client, regPw.id, {
        session_token: regPw.session_token,
        action: "back",
        fields: {},
      });
      expect(back.session_token).not.toBe(regPw.session_token);
    });

    test("identifier step has no back action", async () => {
      const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
      expect(start.step.actions?.find((a) => a.kind === "back")).toBeUndefined();
    });

    test("register step has no back action (initial step for register purpose)", async () => {
      const start = await createFlow(client, { purpose: "register", project_id: PROJECT_ID });
      expect(start.step.name).toBe("register");
      expect(start.step.actions?.find((a) => a.kind === "back")).toBeUndefined();
    });
  });
});

/**
 * The provider round trip over HTTP, not just through the machine.
 *
 * The first cut of these states had no render case, so both fell through to
 * `identifierStep` and the endpoint answered the wrong step while the machine
 * was in the right one. Walking them through the handler is what catches that.
 */
describe("setupMockHandlers — the provider round trip", () => {
  const RETURN_TARGET = "http://localhost/login?flow=flow_mock";

  async function toProvider(
    purpose: "login" | "register" = "login",
  ): Promise<{ id: string; sessionToken: string }> {
    const start = await createFlow(client, { purpose, project_id: PROJECT_ID });
    const redirect = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "sso",
      fields: {},
      sso_provider_id: "google",
      return_target: RETURN_TARGET,
    });
    expect(redirect.step.name).toBe("sso-redirect");
    expect(redirect.step.redirect_url).toBeTruthy();
    return { id: start.id, sessionToken: redirect.session_token as string };
  }

  /** The provider's redirect to the callback, as the browser would make it. */
  function callback(query: Record<string, string>, path = "/__nextgen/idp/callback") {
    return fetch(`http://localhost${path}?${new URLSearchParams(query)}`, { redirect: "manual" });
  }

  /**
   * Return through the callback with a code, follow its 303 the way the
   * orchestrator does (`GET /flows/{flow_id}` from `?flow=`), and answer that step.
   */
  async function viaCallback(id: string, claims: { email: string }) {
    const res = await callback({ state: "s", code: "c", ...claims });
    expect(res.status).toBe(303);
    expect(res.headers.get("location")).toBe(RETURN_TARGET);
    return getFlowStep(client, id);
  }

  test("the callback answers 303 to the return target the sso submission recorded", async () => {
    await toProvider();

    const res = await callback({ state: "s", code: "c" });

    expect(res.status).toBe(303);
    expect(res.headers.get("location")).toBe(RETURN_TARGET);
    expect(res.headers.get("cache-control")).toBe("private, no-store");
  });

  test("the callback is also served where an SDK proxy forwards it", async () => {
    // The proxy strips its `/__nextgen` prefix before forwarding.
    const { id } = await toProvider();

    const res = await callback(
      { state: "s", code: "c", email: "ada@example.test" },
      "/idp/callback",
    );

    expect(res.status).toBe(303);
    expect((await getFlowStep(client, id)).step.name).toBe("register-sso");
  });

  test("a declined sign-in shows error.sso_cancelled on the step it started from", async () => {
    const { id } = await toProvider();

    const res = await callback({ state: "s", error: "access_denied" });
    expect(res.status).toBe(303);
    expect(res.headers.get("location")).toBe(RETURN_TARGET);

    const back = await getFlowStep(client, id);
    expect(back.step.name).toBe("identifier");
    expect(back.step.error).toBe("error.sso_cancelled");
    // Shown once, as the engine's replay guard does: a reload is clean.
    expect((await getFlowStep(client, id)).step.error).toBeUndefined();
  });

  test("any other provider error shows error.sso_failed", async () => {
    const { id } = await toProvider("register");

    await callback({ state: "s", error: "server_error" });

    const back = await getFlowStep(client, id);
    expect(back.step.name).toBe("register");
    expect(back.step.error).toBe("error.sso_failed");
  });

  test("a return with neither a code nor an error fails like the engine's", async () => {
    const { id } = await toProvider();

    await callback({ state: "s" });

    expect((await getFlowStep(client, id)).step.error).toBe("error.sso_failed");
  });

  test("a callback with no sign-in pending gets the error page, not a redirect", async () => {
    await createFlow(client, { purpose: "login", project_id: PROJECT_ID });

    const res = await callback({ state: "s", code: "c" });

    expect(res.status).toBe(400);
    expect(res.headers.get("content-type")).toContain("text/html");
  });

  test("the callback is single-use", async () => {
    await toProvider();
    await callback({ state: "s", code: "c" });

    expect((await callback({ state: "s", code: "c" })).status).toBe(400);
  });

  /** An sso submission straight over HTTP, so the test controls the headers. */
  async function submitSso(returnTarget: string, headers: Record<string, string> = {}) {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    return fetch(`http://localhost/flows/${start.id}/submit`, {
      method: "POST",
      headers: { "Content-Type": "application/json", ...headers },
      body: JSON.stringify({
        session_token: start.session_token,
        action: "sso",
        fields: {},
        sso_provider_id: "google",
        return_target: returnTarget,
      }),
    });
  }

  // The callback redirects to this value: a foreign target would turn it into
  // an open redirect. The engine binds the target to the request origin the
  // same way (`internal/api/flow.go`).
  test.each([
    ["on another origin", "https://evil.example/phish"],
    ["carrying userinfo", "http://localhost@evil.example/"],
    ["not a URL", "/login?flow=flow_mock"],
  ])("refuses a return target %s", async (_case, target) => {
    const res = await submitSso(target);

    expect(res.status).toBe(400);
    expect(((await res.json()) as { code: string }).code).toBe("req.invalid");
  });

  // The same targets the server refuses (`internal/httputil/redirect.go`); the
  // full list is in redirect-target.spec.ts. These cover the ones that are on
  // the request origin, so the origin check alone lets them through.
  test.each([
    ["a path that starts with two slashes", "http://localhost//evil.example/login"],
    ["a backslash in the path", "http://localhost/\\evil.example"],
    ["an encoded slash first", "http://localhost/%2Fevil.example"],
    ["a tab in the path", "http://localhost/\t/evil.example"],
    ["a dot segment before two slashes", "http://localhost/%2e//evil.example"],
  ])("refuses a return target on the origin with %s", async (_case, target) => {
    const res = await submitSso(target);

    expect(res.status).toBe(400);
    const body = (await res.json()) as { code: string; message: string };
    expect(body.code).toBe("req.invalid");
    expect(body.message).toContain("not a valid redirect target");
  });

  test("refuses an empty return target as not a redirect target", async () => {
    const res = await submitSso("");

    expect(res.status).toBe(400);
    expect(((await res.json()) as { message: string }).message).toContain("it is empty");
  });

  test("answers the callback with the return target as the server stores it", async () => {
    expect((await submitSso("HTTP://localhost/50%off")).status).toBe(200);

    const res = await callback({ state: "s", code: "c" });

    // The scheme is folded and the stray percent sign written as an escape.
    expect(res.headers.get("location")).toBe("http://localhost/50%25off");
  });

  test("binds the return target to the Origin header over the request host", async () => {
    // A browser names the page's origin; the request host is the fallback.
    expect((await submitSso(RETURN_TARGET, { Origin: "http://app.example" })).status).toBe(400);
    expect(
      (await submitSso("http://app.example/login", { Origin: "http://app.example" })).status,
    ).toBe(200);
  });

  test("the submit handler takes no callback action", async () => {
    const { id, sessionToken } = await toProvider();

    const refused = await fetch(`http://localhost/flows/${id}/submit`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        session_token: sessionToken,
        action: "callback",
        fields: { email: "ada@example.test" },
      }),
    });

    expect(refused.status).toBe(400);
    expect(((await refused.json()) as { code: string }).code).toBe("flow.invalid_action");
  });

  test("a first-time identity lands on register-sso, not the identifier", async () => {
    const { id } = await toProvider();

    const back = await viaCallback(id, { email: "ada@example.test" });

    expect(back.step.name).toBe("register-sso");
    expect(back.step.fields?.map((f) => f.name)).toEqual(["given_name", "family_name"]);
    expect(back.step.actions?.some((a) => a.name === "submit")).toBe(true);
  });

  test("registering through the provider signs in, and the next visit goes straight through", async () => {
    const first = await toProvider();
    const collect = await viaCallback(first.id, { email: "grace@example.test" });
    const created = await submitFlowStep(client, first.id, {
      session_token: collect.session_token,
      action: "submit",
      fields: { given_name: "Grace", family_name: "Hopper" },
    });
    expect(created.step.name).toBe("done");

    // Same email, same provider: the link exists now, so this is a sign-in.
    const second = await toProvider();
    const returning = await viaCallback(second.id, { email: "grace@example.test" });

    expect(returning.step.name).toBe("done");
  });

  test("the mock's password-account fixture reaches sso-conflict too", async () => {
    // `exists@example.com` is how the mock represents an email that already
    // has a password account. Reading only enrolled credentials missed it, so
    // the collision branch was unreachable for the fixture most callers use.
    const { id } = await toProvider();

    const back = await viaCallback(id, { email: "exists@example.com" });

    expect(back.step.name).toBe("sso-conflict");
    // Keyed like the real step, so a password submit the orchestrator
    // builds from it is one the server accepts.
    expect(back.step.fields?.map((f) => f.name)).toEqual([PASSWORD_FIELD]);
  });

  test("an email that already has a passkey account reaches sso-conflict", async () => {
    // The account exists, so the provider must not mint a second one for it.
    mock.registerCredential("held@example.test", "cred-held");
    const { id } = await toProvider();

    const back = await viaCallback(id, { email: "held@example.test" });

    expect(back.step.name).toBe("sso-conflict");
    expect(back.step.actions?.some((a) => a.kind === "passkey")).toBe(true);
    expect(back.step.actions?.some((a) => a.name === "sign_in")).toBe(true);
  });

  test("reset forgets the links, so a clean mock sees a first-time identity", async () => {
    const first = await toProvider();
    const collect = await viaCallback(first.id, { email: "reset@example.test" });
    await submitFlowStep(client, first.id, {
      session_token: collect.session_token,
      action: "submit",
      fields: { given_name: "A", family_name: "B" },
    });

    mock.reset();

    const after = await toProvider();
    const back = await viaCallback(after.id, { email: "reset@example.test" });
    expect(back.step.name).toBe("register-sso");
  });
});

/**
 * `returnFromProvider` stands in for the leg of the round trip a page cannot
 * make in-process, so what matters is that it lands where the wire does. Each
 * case here is the in-process twin of a round trip above.
 */
describe("returnFromProvider", () => {
  test("leaves a first-time identity on register-sso, ready to resume", async () => {
    const id = mock.returnFromProvider({ provider: "google", email: "ada@example.test" });

    const resumed = await getFlowStep(client, id);
    expect(resumed.step.name).toBe("register-sso");
    expect(resumed.step.fields?.map((f) => f.name)).toEqual(["given_name", "family_name"]);
  });

  test("leaves an email that already has an account on the conflict step", async () => {
    const id = mock.returnFromProvider({ provider: "google", email: "exists@example.com" });

    const resumed = await getFlowStep(client, id);
    expect(resumed.step.name).toBe("sso-conflict");
  });

  test("resolves the branch the same way the wire does", async () => {
    // Register through the provider in-process, then come back the same way:
    // the link now exists, so this is a sign-in rather than a registration.
    const first = mock.returnFromProvider({ provider: "google", email: "grace@example.test" });
    const collect = await getFlowStep(client, first);
    await submitFlowStep(client, first, {
      session_token: collect.session_token,
      action: "submit",
      fields: { given_name: "Grace", family_name: "Hopper" },
    });

    const second = mock.returnFromProvider({ provider: "google", email: "grace@example.test" });
    expect((await getFlowStep(client, second)).step.name).toBe("done");
  });

  test("goes back to the step it started from with the provider's error", async () => {
    const id = mock.returnFromProvider({
      provider: "google",
      email: "ada@example.test",
      error: "access_denied",
    });

    const resumed = await getFlowStep(client, id);
    expect(resumed.step.name).toBe("identifier");
    expect(resumed.step.error).toBe("error.sso_cancelled");
  });
});

describe("passkey overlay", () => {
  test("is off by default: the identifier step offers no passkey action", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    expect(start.step.name).toBe("identifier");
    expect(start.step.actions?.some((a) => a.name === "passkey")).toBe(false);
  });

  test("applyPasskey adds exactly one identifier action and routes to passkey-login", async () => {
    applyPasskey(true);

    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    expect(start.step.name).toBe("identifier");
    const offered = (start.step.actions ?? []).filter((a) => a.name === "passkey");
    expect(offered).toHaveLength(1);
    expect(offered[0]?.kind).toBe("passkey");

    // A re-render must not accumulate a second copy (the overlay is idempotent).
    const reread = await getFlowStep(client, start.id);
    expect((reread.step.actions ?? []).filter((a) => a.name === "passkey")).toHaveLength(1);

    // Choosing it reaches the dedicated passkey-login step with its WebAuthn
    // challenge — the journey the Storybook PasskeyLogin story drives.
    const login = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "passkey",
      fields: { email: "alice@acme.com" },
    });
    expect(login.step.name).toBe("passkey-login");
    expect(login.step.challenge?.method).toBe("passkey");
  });

  test("the password step also offers passkey and routes to passkey-login", async () => {
    applyPasskey(true);

    // Reach the password step: a known email whose account has a password.
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const password = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@acme.com" },
    });
    expect(password.step.name).toBe("password");

    // The overlay adds exactly one passkey action, with the password step's key.
    const offered = (password.step.actions ?? []).filter((a) => a.name === "passkey");
    expect(offered).toHaveLength(1);
    expect(offered[0]?.kind).toBe("passkey");
    expect(offered[0]?.text_key).toBe("password.action.passkey");

    // Choosing it drives the flow to the dedicated passkey-login step.
    const login = await submitFlowStep(client, password.id, {
      session_token: password.session_token,
      action: "passkey",
    });
    expect(login.step.name).toBe("passkey-login");
    expect(login.step.challenge?.method).toBe("passkey");
  });

  test("the passkey action survives a password credential-error response", async () => {
    applyPasskey(true);

    // Reach the password step, then submit a wrong password so the handler's
    // credential-error branch returns the password step directly.
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const password = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "wrong@example.com" },
    });
    expect(password.step.name).toBe("password");
    const errored = await submitFlowStep(client, password.id, {
      session_token: password.session_token,
      action: "submit",
      fields: { [PASSWORD_FIELD]: "hunter2" },
    });

    // Error response is still the password step, and the overlay must not drop
    // the passkey action just because the submission failed.
    expect(errored.step.name).toBe("password");
    expect(errored.step.error).toBe("error.invalid_credentials");
    expect((errored.step.actions ?? []).filter((a) => a.name === "passkey")).toHaveLength(1);
  });

  test("a passkey sign-up solves the sign-up gate before its attestation", async () => {
    applyPasskey(true);

    const start = await createFlow(client, { purpose: "register", project_id: PROJECT_ID });
    expect(start.step.name).toBe("register");
    expect((start.step.actions ?? []).filter((a) => a.kind === "passkey_register")).toEqual([
      { name: "passkey_register", kind: "passkey_register", text_key: "register.action.passkey" },
    ]);
    // Asking for the ceremony creates nobody, so the step only announces the
    // gate once it carries the ceremony whose attestation creates the user.
    expect(start.step.gates.signup_pow).toBeUndefined();
    const ceremony = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "passkey_register",
      fields: { email: "passkey@acme.com" },
    });
    expect(ceremony.step.name).toBe("register");
    expect(ceremony.step.challenge?.method).toBe("passkey_register");
    expect(ceremony.step.gates.signup_pow).toEqual({ kind: "captcha", provider: "zitadel_pow" });
    const prepared = await getFlowStep(client, ceremony.id);
    expect(prepared.step.challenge?.method).toBe("passkey_register");
    expect(prepared.step.gates.signup_pow?.challenge?.challenge_id).toBe(
      `ch_mock_${prepared.session_token}`,
    );

    const attestation = {
      session_token: ceremony.session_token,
      action: "passkey_register",
      challenge_response: {
        challenge_id: "ch_mock_passkey_register",
        method: "passkey_register",
        proof: { id: "cred_passkey_signup", type: "public-key", response: {} },
      },
    };
    await expect(submitFlowStep(client, ceremony.id, attestation)).rejects.toMatchObject({
      status: 403,
      body: { code: "flow.proof_invalid" },
    });
    const done = await submitFlowStep(client, ceremony.id, {
      ...attestation,
      gate_proofs: { signup_pow: signupProof(ceremony.session_token) },
    });
    expect(done.step.name).toBe("done");
  });

  test("leaving the sign-up step drops its passkey ceremony", async () => {
    applyPasskey(true);

    const start = await createFlow(client, { purpose: "register", project_id: PROJECT_ID });
    const ceremony = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "passkey_register",
      fields: { email: "passkey@acme.com" },
    });
    const password = await submitFlowStep(client, ceremony.id, {
      session_token: ceremony.session_token,
      action: "submit",
      fields: { email: "passkey@acme.com", given_name: "Pat", family_name: "Key" },
    });
    expect(password.step.name).toBe("register-password");
    const back = await submitFlowStep(client, password.id, {
      session_token: password.session_token,
      action: "back",
    });
    expect(back.step.name).toBe("register");
    expect(back.step.challenge).toBeUndefined();
    expect(back.step.gates.signup_pow).toBeUndefined();
  });

  test("clearPasskey removes the action again", async () => {
    applyPasskey(true);
    clearPasskey();

    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    expect(start.step.actions?.some((a) => a.name === "passkey")).toBe(false);
  });
});

describe("a flow that answers an authorization request", () => {
  const request = {
    id: "authreq_reports",
    client: { client_id: "client_reports", name: "Acme Reports" },
    redirect_uri: "https://reports.acme.example/callback",
    state: "state-1",
    resource: "https://zitadel.example/api/v1/mcp",
    scopes: ["user.read", "project.read"],
  };

  /** Signs in as far as the step after the password. */
  async function signIn(authRequestId: string) {
    const start = await createFlow(client, {
      purpose: "login",
      project_id: PROJECT_ID,
      auth_request_id: authRequestId,
    });
    const typed = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@example.com" },
    });
    const next = await submitFlowStep(client, start.id, {
      session_token: typed.session_token,
      action: "submit",
      fields: { [PASSWORD_FIELD]: "correct" },
    });
    return { id: start.id, next };
  }

  test("asks for consent where the sign-in would end, as the engine renders the step", async () => {
    mock.openAuthRequest(request);

    const { next } = await signIn(request.id);

    expect(next.step).toMatchObject({
      name: "consent",
      texts: { title_key: "consent.title", description_key: "consent.description" },
      fields: [],
      actions: [
        { name: "accept", kind: "submit", text_key: "consent.action.accept", primary: true },
        { name: "deny", kind: "submit", text_key: "consent.action.deny" },
      ],
      consent: {
        client: {
          client_id: "client_reports",
          name: "Acme Reports",
          redirect_host: "reports.acme.example",
        },
        resource: "https://zitadel.example/api/v1/mcp",
        scopes: [
          {
            name: "user.read",
            text_key: "consent.scope.user.read",
            group: "user",
            access: "read",
            selected: true,
          },
          {
            name: "project.read",
            text_key: "consent.scope.project.read",
            group: "project",
            access: "read",
            selected: true,
          },
        ],
      },
    });
    // Nobody is signed in, and no client is answered, before the visitor says so.
    expect(next.step.complete).toBeUndefined();
    expect(next.handoff_token).toBeUndefined();
    expect(next.redirect_uri).toBeUndefined();
  });

  test("every response names the client that asks, as the server does", async () => {
    mock.openAuthRequest(request);
    const start = await createFlow(client, {
      purpose: "login",
      project_id: PROJECT_ID,
      auth_request_id: request.id,
    });
    const { id, next } = await signIn(request.id);
    const done = await submitFlowStep(client, id, {
      session_token: next.session_token,
      action: "accept",
      fields: { scopes: ["user.read"] },
    });

    const named = {
      client_id: "client_reports",
      name: "Acme Reports",
      redirect_host: "reports.acme.example",
      first_party: false,
    };
    expect(start.client).toEqual(named);
    expect(next.client).toEqual(named);
    expect(done.client).toEqual(named);
    const plain = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    expect(plain.client).toBeUndefined();
  });

  test("accepting ends in the client's redirect, with the code and the handoff", async () => {
    mock.openAuthRequest(request);
    const { id, next } = await signIn(request.id);

    const done = await submitFlowStep(client, id, {
      session_token: next.session_token,
      action: "accept",
      fields: { scopes: ["user.read"] },
    });

    expect(done.step).toMatchObject({ name: "done", complete: "redirect" });
    const target = new URL(done.redirect_uri as string);
    expect(target.origin + target.pathname).toBe("https://reports.acme.example/callback");
    expect(target.searchParams.get("code")).toBe(MOCK_AUTHORIZATION_CODE);
    expect(target.searchParams.get("state")).toBe("state-1");
    expect(target.searchParams.get("iss")).toBe("http://localhost:8080");
    expect(decodeJwtPayload(done.handoff_token as string).sub).toBe("alice@example.com");
  });

  test("denying ends in the client's redirect with the refusal, and signs nobody in", async () => {
    mock.openAuthRequest(request);
    const { id, next } = await signIn(request.id);

    const done = await submitFlowStep(client, id, {
      session_token: next.session_token,
      action: "deny",
      fields: {},
    });

    expect(done.step).toMatchObject({ name: "done", complete: "redirect" });
    const target = new URL(done.redirect_uri as string);
    expect(target.searchParams.get("error")).toBe("access_denied");
    expect(target.searchParams.get("code")).toBeNull();
    expect(target.searchParams.get("state")).toBe("state-1");
    expect(done.handoff_token).toBeUndefined();
  });

  test("an allow that grants a scope nobody asked for, or no API scope, is refused", async () => {
    mock.openAuthRequest({ ...request, scopes: ["user.read", "offline_access"] });
    const { id, next } = await signIn(request.id);

    for (const scopes of [["user.read", "user.delete"], ["offline_access"], []]) {
      await expect(
        submitFlowStep(client, id, {
          session_token: next.session_token,
          action: "accept",
          fields: { scopes },
        }),
      ).rejects.toMatchObject({ status: 400, body: { code: "flow.consent_scopes_invalid" } });
    }
    const done = await submitFlowStep(client, id, {
      session_token: next.session_token,
      action: "accept",
      fields: { scopes: ["user.read"] },
    });
    expect(done.step).toMatchObject({ name: "done", complete: "redirect" });
  });

  // The person chooses the API's scopes: an allow that names none is refused,
  // as the engine refuses it.
  test("an allow that names no scopes is refused when the request asks for an API scope", async () => {
    mock.openAuthRequest(request);
    const { id, next } = await signIn(request.id);

    await expect(
      submitFlowStep(client, id, {
        session_token: next.session_token,
        action: "accept",
        fields: {},
      }),
    ).rejects.toMatchObject({ status: 400, body: { code: "flow.consent_scopes_invalid" } });
  });

  test("an action the consent step does not have is refused, and the step stands", async () => {
    mock.openAuthRequest(request);
    const { id, next } = await signIn(request.id);

    await expect(
      submitFlowStep(client, id, {
        session_token: next.session_token,
        action: "submit",
        fields: {},
      }),
    ).rejects.toMatchObject({ status: 400, body: { code: "flow.invalid_action" } });

    const still = await getFlowStep(client, id);
    expect(still.step.name).toBe("consent");
    expect(still.handoff_token).toBeUndefined();
  });

  test("the project's own client is asked no consent", async () => {
    mock.openAuthRequest({ ...request, client: { ...request.client, first_party: true } });

    const { next } = await signIn(request.id);

    expect(next.step).toMatchObject({ name: "done", complete: "redirect" });
    expect(new URL(next.redirect_uri as string).searchParams.get("code")).toBe(
      MOCK_AUTHORIZATION_CODE,
    );
    expect(next.handoff_token).toBeTruthy();
  });

  test("a handle nobody opened starts nothing", async () => {
    await expect(
      createFlow(client, {
        purpose: "login",
        project_id: PROJECT_ID,
        auth_request_id: "authreq_of_nobody",
      }),
    ).rejects.toMatchObject({ status: 400, body: { code: "flow.auth_request_invalid" } });
  });

  test("a flow started without a handle ends as it always did", async () => {
    mock.openAuthRequest(request);
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    const typed = await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@example.com" },
    });

    const done = await submitFlowStep(client, start.id, {
      session_token: typed.session_token,
      action: "submit",
      fields: { [PASSWORD_FIELD]: "correct" },
    });

    expect(done.step).toMatchObject({ name: "done", complete: "show" });
    expect(done.redirect_uri).toBeUndefined();
  });
});

describe("a flow read that answers with its terminal step", () => {
  test("carries the branding every other response carries", async () => {
    applyBranding({ layout: "split", logo_url: "https://logo.example/img.svg" });
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    applyTerminalResume();

    const resumed = await getFlowStep(client, start.id);

    expect(resumed.step.name).toBe("done");
    expect(resumed.branding).toMatchObject({
      layout: "split",
      logo_url: "https://logo.example/img.svg",
    });
  });

  test("hands off the user the flow captured, not a placeholder", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    await submitFlowStep(client, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@example.com" },
    });
    applyTerminalResume();

    const resumed = await getFlowStep(client, start.id);

    expect(resumed.handoff_token).toBeDefined();
    expect(decodeJwtPayload(resumed.handoff_token as string).sub).toBe("alice@example.com");
  });

  test("hands the handoff out once, refusing a second read of the finished flow", async () => {
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    applyTerminalResume();
    await getFlowStep(client, start.id);

    await expect(getFlowStep(client, start.id)).rejects.toMatchObject({
      status: 410,
      body: { code: "flow.completed" },
    });
  });

  test("consumes a parked step error instead of leaving it for the next response", async () => {
    const id = mock.returnFromProvider({
      provider: "google",
      email: "alice@example.com",
      error: "access_denied",
    });
    applyTerminalResume();

    const resumed = await getFlowStep(client, id);
    expect(resumed.step.error).toBe("error.sso_cancelled");

    clearTerminalResume();
    const next = await getFlowStep(client, id);

    expect(next.step.error).toBeUndefined();
    expect(next.step.name).not.toBe("done");
    expect(next.handoff_token).toBeUndefined();
  });

  // A2: the beforeEach above clears both, so a test that relies on it cannot see reset() do it.
  test("reset puts the session and the terminal resume back itself", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    applyTerminalResume();

    mock.reset();

    await expect(fetch("http://localhost/api/v1/sessions/me")).resolves.toMatchObject({
      status: 401,
    });
    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });
    expect((await getFlowStep(client, start.id)).step.name).not.toBe("done");
  });
});

describe("a seeded session", () => {
  test("answers the read with the signed-in session", async () => {
    applySession({
      project_id: PROJECT_ID,
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "alice@example.com", display: "Alice" },
    });

    const response = await fetch("http://localhost/api/v1/sessions/me");

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toMatchObject({
      project_id: PROJECT_ID,
      user_id: "user-1",
    });
  });

  test("falls back to the baseline for a field the seed leaves undefined", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1", state: undefined });

    const response = await fetch("http://localhost/api/v1/sessions/me");

    expect(response.status).toBe(200);
    await expect(response.json()).resolves.toMatchObject({ state: "active" });
  });

  test.each([
    ["refuses a session of another project", "proj_other", 403, "sess.project_mismatch"],
    ["refuses a malformed project id", "not a project", 400, "req.invalid"],
  ])("%s, as the server does", async (_title, projectId, status, code) => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const response = await fetch(
      `http://localhost/api/v1/sessions/me?project_id=${encodeURIComponent(projectId)}`,
    );

    expect(response.status).toBe(status);
    await expect(response.json()).resolves.toMatchObject({ code });
  });

  test("hands over the session to its own project", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const response = await fetch(`http://localhost/api/v1/sessions/me?project_id=${PROJECT_ID}`);

    expect(response.status).toBe(200);
  });

  test("answers the read as the server does for a session that is not active", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1", state: "expired" });

    const response = await fetch("http://localhost/api/v1/sessions/me");

    expect(response.status).toBe(401);
  });

  test("refuses one read with the given status and body, then answers the session again", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.refuseNextSessionRead(502, { error: "boom" });

    const refused = await fetch("http://localhost/api/v1/sessions/me");
    const resumed = await fetch("http://localhost/api/v1/sessions/me");

    expect(refused.status).toBe(502);
    await expect(refused.json()).resolves.toEqual({ error: "boom" });
    expect(resumed.status).toBe(200);
  });

  test("holds one read until released, then answers the session", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const gate = hold();
    mock.delayNextSessionReadUntil(gate.released);

    let answered = false;
    const held = fetch("http://localhost/api/v1/sessions/me").then((response) => {
      answered = true;
      return response;
    });
    await vi.waitFor(() => expect(gate.entered()).toBe(true));
    const settled = answered;
    gate.release();

    expect(settled).toBe(false);
    expect((await held).status).toBe(200);
  });

  test("fails one read as a network error, then answers the session again", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.failNextSessionReadWithNetworkError();

    const failed = fetch("http://localhost/api/v1/sessions/me");
    const resumed = await fetch("http://localhost/api/v1/sessions/me");

    await expect(failed).rejects.toBeInstanceOf(TypeError);
    expect(resumed.status).toBe(200);
  });

  test("reset clears a pending refusal, a pending delay and a pending network error", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.refuseNextSessionRead(502, { error: "boom" });
    mock.failNextSessionReadWithNetworkError();
    mock.delayNextSessionReadUntil(new Promise<void>(() => {}));
    mock.reset();
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const response = await fetch("http://localhost/api/v1/sessions/me");

    expect(response.status).toBe(200);
  });

  /**
   * Reads the CSRF token the session hands out, as a widget does before it signs out.
   *
   * @returns The token.
   */
  async function csrfToken(): Promise<string> {
    const response = await fetch("http://localhost/api/v1/sessions/me/csrf");
    const { csrf_token } = (await response.json()) as { csrf_token: string };
    return csrf_token;
  }

  test("ends the session when the sign-out carries the CSRF token", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const token = await csrfToken();

    const signedOut = await fetch("http://localhost/api/v1/sessions/me", {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });

    expect(signedOut.status).toBe(204);
    expect((await fetch("http://localhost/api/v1/sessions/me")).status).toBe(401);
  });

  test("answers the CSRF read without a session with the contract's 401", async () => {
    const response = await fetch("http://localhost/api/v1/sessions/me/csrf");

    expect(response.status).toBe(401);
  });

  test.each([
    ["without a token", {}],
    ["with another token", { "x-zitadel-csrf": "csrf_forged" }],
  ])("refuses a sign-out %s and keeps the session", async (_title, headers) => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const refused = await fetch("http://localhost/api/v1/sessions/me", {
      method: "DELETE",
      headers,
    });

    expect(refused.status).toBe(403);
    await expect(refused.json()).resolves.toMatchObject({ code: "auth.csrf_invalid" });
    expect((await fetch("http://localhost/api/v1/sessions/me")).status).toBe(200);
  });

  test("refuses a sign-out of another project and keeps the session", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const token = await csrfToken();

    const refused = await fetch("http://localhost/api/v1/sessions/me?project_id=proj_other", {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });

    expect(refused.status).toBe(403);
    await expect(refused.json()).resolves.toMatchObject({ code: "sess.project_mismatch" });
    expect((await fetch("http://localhost/api/v1/sessions/me")).status).toBe(200);
  });

  test("fails one sign-out as a network error, leaving the session, then signs out", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const token = await csrfToken();
    mock.failNextSignOutWithNetworkError();

    const failed = fetch("http://localhost/api/v1/sessions/me", {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });
    await expect(failed).rejects.toThrow(TypeError);
    expect((await fetch("http://localhost/api/v1/sessions/me")).status).toBe(200);

    const signedOut = await fetch("http://localhost/api/v1/sessions/me", {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });
    expect(signedOut.status).toBe(204);
  });

  test("holds one sign-out until released, then signs out", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const token = await csrfToken();
    const gate = hold();
    mock.delayNextSignOutUntil(gate.released);

    let answered = false;
    const held = fetch("http://localhost/api/v1/sessions/me", {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    }).then((response) => {
      answered = true;
      return response;
    });
    await vi.waitFor(() => expect(gate.entered()).toBe(true));
    const settled = answered;
    gate.release();

    expect(settled).toBe(false);
    expect((await held).status).toBe(204);
  });

  test("refuses a sign-out with the token of an earlier sign-in", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const earlier = await csrfToken();
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });

    const refused = await fetch("http://localhost/api/v1/sessions/me", {
      method: "DELETE",
      headers: { "x-zitadel-csrf": earlier },
    });

    expect(refused.status).toBe(403);
  });

  test("answers one sign-out with the refusal it was given, then signs out", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const token = await csrfToken();
    mock.refuseNextSignOut(500, { code: "unavailable", message: "The store is down." });

    const refused = await fetch("http://localhost/api/v1/sessions/me", {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });
    expect(refused.status).toBe(500);
    expect((await fetch("http://localhost/api/v1/sessions/me")).status).toBe(200);

    const signedOut = await fetch("http://localhost/api/v1/sessions/me", {
      method: "DELETE",
      headers: { "x-zitadel-csrf": token },
    });
    expect(signedOut.status).toBe(204);
  });
});

describe("an overlay applied through the handlers", () => {
  const google = { id: "google", name: "Google", template: "google" };

  test("offers the providers on the identifier step and drops them when given null", async () => {
    applySsoProviders([google]);
    const offered = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });

    applySsoProviders(null);
    const withdrawn = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });

    expect(offered.step.sso_providers).toEqual([google]);
    expect(withdrawn.step.sso_providers).toBeUndefined();
  });

  test("removes the branding when given null", async () => {
    applyBranding({ layout: "split", logo_url: "https://logo.example/img.svg" });
    applyBranding(null);

    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });

    expect(start.branding).toBeUndefined();
  });

  test("withdraws the passkey offer when given false", async () => {
    applyPasskey(true);
    applyPasskey(false);

    const start = await createFlow(client, { purpose: "login", project_id: PROJECT_ID });

    expect(start.step.actions?.some((action) => action.name === "passkey")).toBe(false);
  });

  test("signs the session out when given null", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    applySession(null);

    const response = await fetch("http://localhost/api/v1/sessions/me");

    expect(response.status).toBe(401);
  });

  test("fails one read with a 503 when asked to, and answers the next as usual", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.refuseNextSessionRead(503, {
      code: "unavailable",
      message: "The session read is temporarily unavailable.",
    });

    const failed = await fetch("http://localhost/api/v1/sessions/me");
    const next = await fetch("http://localhost/api/v1/sessions/me");

    expect(failed.status).toBe(503);
    await expect(failed.json()).resolves.toMatchObject({ code: "unavailable" });
    expect(next.status).toBe(200);
  });

  test("forgets a failure it was asked for when reset", async () => {
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    mock.refuseNextSessionRead(503, {
      code: "unavailable",
      message: "The session read is temporarily unavailable.",
    });

    mock.reset();
    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const response = await fetch("http://localhost/api/v1/sessions/me");

    expect(response.status).toBe(200);
  });
});

// The in-process mock is looser than server.ts on purpose: the SDK specs resume flows by a fixed
// id and exchange a placeholder handoff, so these name what it accepts rather than leave it implied.
describe("where the in-process mock is looser than the server", () => {
  test("exchanges a handoff token it never verifies", async () => {
    await expect(
      exchangeHandoff(client, { handoff_token: "not-a-jwt" }, { project_id: PROJECT_ID }),
    ).resolves.toBeDefined();
  });

  test("answers a read for a flow id it never created", async () => {
    await expect(getFlowStep(client, "flow_never_created")).resolves.toBeDefined();
  });
});
