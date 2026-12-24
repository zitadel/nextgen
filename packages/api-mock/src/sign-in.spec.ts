/**
 * What the fake of the three sign-in calls answers. For a wrong answer, add its
 * case here first: every page test in the repository builds on it.
 */
import {
  createSignIn,
  createSignUp,
  verifySignIn,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import type {
  CreateSignIn200,
  CreateSignInBodyCanItem,
  VerifySignInBody,
} from "@zitadel/api/generated/model";
import { ZitadelClient } from "@zitadel/api/runtime/client";
import { describe, expect } from "vitest";

import { signupProof } from "./fixtures/signup-pow.js";
import {
  applyBranding,
  applySession,
  applySignInSettings,
  applyTerminalResume,
  MOCK_AUTHORIZATION_CODE,
  setupMockHandlers,
  type MockAuthRequest,
} from "./index.js";
import { it } from "./vitest.js";

const PROJECT_ID = "proj_demo";
const EVERYTHING: CreateSignInBodyCanItem[] = [
  "password",
  "passkey",
  "passkey_register",
  "redirect",
  "collect",
  "consent",
  "skip",
];
const google = { slug: "google", name: "Google", template: "google" };
const okta = { slug: "okta", name: "Okta" };
const client = new ZitadelClient({ baseUrl: "http://localhost" });

const signIn = (body: Parameters<typeof createSignIn>[2] = {}) =>
  createSignIn(client, PROJECT_ID, { can: EVERYTHING, ...body });
const signUp = (body: Parameters<typeof createSignUp>[2] = {}) =>
  createSignUp(client, PROJECT_ID, body);
const verify = (answer: CreateSignIn200 | string, body: VerifySignInBody = {}) =>
  verifySignIn(
    client,
    PROJECT_ID,
    typeof answer === "string" ? answer : String(answer.attempt_id),
    body,
  );

const types = ({ actions }: CreateSignIn200) => actions.map(({ type }) => type);
const refusedWith = (status: number, code: string, details?: object) => ({
  status,
  body: { code, ...(details ? { details: { details } } : {}) },
});

function subjectOf({ handoff_token }: CreateSignIn200): string {
  const payload = Buffer.from(String(handoff_token).split(".")[1] ?? "", "base64url");
  return (JSON.parse(payload.toString("utf8")) as { sub: string }).sub;
}

describe("a sign-in", () => {
  it("offers what a new project has, and says that strangers can sign up", async () => {
    const start = await signIn();

    expect(start).toMatchObject({ state: "in_progress", sign_up_open: true });
    expect(start.actions).toEqual([
      {
        type: "password",
        identifier: { name: "email", type: "email", required: true, autocomplete: "username" },
      },
      { type: "passkey", options: expect.objectContaining({ rpId: "localhost" }) },
    ]);
  });

  it("ends with a handoff for the person who gave their password", async () => {
    const done = await verify(await signIn({ can: ["password"] }), {
      identifier: "alice@example.com",
      password: "hunter2",
    });

    expect(done).toMatchObject({ state: "done", actions: [] });
    expect(done.redirect_to).toBeUndefined();
    expect(subjectOf(done)).toBe("alice@example.com");
  });

  it("takes the password with the first call as well", async () => {
    const done = await signIn({
      can: ["password"],
      identifier: "alice@example.com",
      password: "hunter2",
    });

    expect(done.state).toBe("done");
  });

  it.each([
    ["a wrong password", "wrong@example.com", 403, "sign_in.refused"],
    ["a server that fails", "server@example.com", 500, "internal"],
  ])("stays open after %s", async (_title, identifier, status, code) => {
    const start = await signIn({ can: ["password"] });

    await expect(verify(start, { identifier, password: "x" })).rejects.toMatchObject(
      refusedWith(status, code),
    );
    await expect(
      verify(start, { identifier: "alice@example.com", password: "x" }),
    ).resolves.toMatchObject({ state: "done" });
  });

  it("needs a login name while nobody is known", async () => {
    await expect(verify(await signIn(), { password: "x" })).rejects.toMatchObject(
      refusedWith(400, "req.invalid", { fields: ["identifier"] }),
    );
  });

  it("knows no attempt it did not start, and none that is over", async () => {
    await expect(verify("att_of_nobody")).rejects.toMatchObject(refusedWith(404, "att.not_found"));

    const start = await signIn({ can: ["password"] });
    await verify(start, { identifier: "alice@example.com", password: "x" });
    await expect(verify(start)).rejects.toMatchObject(refusedWith(409, "att.already_handed_off"));
  });

  it("refuses what only a server may send", async () => {
    await expect(signIn({ origin: "https://app.example" })).rejects.toMatchObject(
      refusedWith(400, "req.invalid", { fields: ["origin"] }),
    );
  });

  it("lists only what the page can show, and refuses one that can show nothing", async () => {
    applySignInSettings({ providers: [google] });

    expect(types(await signIn({ can: ["passkey"] }))).toEqual(["passkey"]);
    expect(types(await createSignIn(client, PROJECT_ID, {}))).toEqual(["password", "passkey"]);
    await expect(signIn({ can: ["consent"] })).rejects.toMatchObject(
      refusedWith(403, "sign_in.action_not_supported", {
        actions: ["password", "passkey", "redirect"],
      }),
    );
  });

  it("refuses a method the project turned off", async () => {
    applySignInSettings({ password: false });

    await expect(
      verify(await signIn(), { identifier: "alice@example.com", password: "x" }),
    ).rejects.toMatchObject(refusedWith(403, "sign_in.method_not_allowed"));
  });
});

describe("passkeys", () => {
  it("sign in whoever they belong to", async ({ mock }) => {
    mock.registerCredential("alice@example.com", "cred-1");

    const done = await verify(await signIn(), { passkey: { id: "cred-1" } });

    expect(subjectOf(done)).toBe("alice@example.com");
  });

  it("nobody registered are refused", async () => {
    await expect(verify(await signIn(), { passkey: { id: "cred-1" } })).rejects.toMatchObject(
      refusedWith(403, "sign_in.refused"),
    );
  });

  it("are offered after a password, to a page that can take a no", async () => {
    const start = await signIn();
    const offer = await verify(start, { identifier: "alice@example.com", password: "x" });

    expect(types(offer)).toEqual(["passkey_register", "skip"]);
    expect(offer.reason).toBeUndefined();
    await expect(verify(start, { skip: true })).resolves.toMatchObject({ state: "done" });
  });

  it("taken up on the offer work the next time, and are not offered again", async () => {
    const start = await signIn();
    await verify(start, { identifier: "alice@example.com", password: "x" });
    const done = await verify(start, { passkey: { id: "cred-1" } });
    expect(done.state).toBe("done");

    const passkey = await verify(await signIn(), { passkey: { id: "cred-1" } });
    expect(subjectOf(passkey)).toBe("alice@example.com");
    const password = await verify(await signIn(), {
      identifier: "alice@example.com",
      password: "x",
    });
    expect(password.state).toBe("done");
  });
});

describe("a second factor", () => {
  it("is the passkey a person has, or a new one", async ({ mock }) => {
    applySignInSettings({ secondFactor: true });
    mock.registerCredential("alice@example.com", "cred-1");

    const start = await signIn();
    const alice = await verify(start, { identifier: "alice@example.com", password: "x" });
    const bob = await verify(await signIn(), { identifier: "bob@example.com", password: "x" });

    expect(alice).toMatchObject({ reason: "second_factor" });
    expect(types(alice)).toEqual(["passkey"]);
    expect(alice.actions[0]?.options).toMatchObject({ allowCredentials: [{ id: "cred-1" }] });
    expect(types(bob)).toEqual(["passkey_register"]);
    await expect(verify(start, { passkey: { id: "cred-1" } })).resolves.toMatchObject({
      state: "done",
    });
  });

  it("is the password after a passkey, and somebody else's is refused", async ({ mock }) => {
    applySignInSettings({ secondFactor: true });
    mock.registerCredential("alice@example.com", "cred-1");
    mock.registerCredential("bob@example.com", "cred-2");

    const start = await signIn();
    const asked = await verify(start, { passkey: { id: "cred-1" } });

    expect(asked.actions).toEqual([{ type: "password" }]);
    await expect(verify(start, { passkey: { id: "cred-2" } })).rejects.toMatchObject(
      refusedWith(403, "sign_in.refused"),
    );
    await expect(verify(start, { password: "x" })).resolves.toMatchObject({ state: "done" });
  });
});

describe("a sign-up", () => {
  const attributes = { email: "new@example.com" };

  it("says what the page has to show", async () => {
    const page = await signUp();

    expect(page.actions).toEqual([
      { type: "password", password_length: { min: 1, max: 64 } },
      { type: "passkey_register" },
    ]);
    expect(page.fields?.map(({ name }) => name)).toEqual(["email"]);
    expect(page.captcha).toMatchObject({
      provider: "zitadel_pow",
      challenge: { challenge_id: `ch_mock_${page.attempt_id}` },
    });
  });

  it("with a password creates the account and signs in", async () => {
    const { attempt_id } = await signUp();

    const done = await signUp({
      attempt_id,
      attributes,
      password: "hunter2",
      captcha: signupProof(attempt_id),
    });

    expect(done.state).toBe("done");
    expect(subjectOf(done)).toBe("new@example.com");
  });

  it("without one waits for a passkey, with new options whenever they are asked for", async () => {
    const { attempt_id } = await signUp();
    const asked = await signUp({ attempt_id, attributes, captcha: signupProof(attempt_id) });

    expect(asked.actions).toEqual([
      {
        type: "passkey_register",
        options: expect.objectContaining({
          user: expect.objectContaining({ name: "new@example.com" }),
        }),
      },
    ]);
    expect(types(await verify(asked))).toEqual(["passkey_register"]);
    const done = await verify(asked, { passkey: { id: "cred-1" } });
    expect(subjectOf(done)).toBe("new@example.com");
  });

  it("looks at the captcha after what was typed, and takes it once", async () => {
    const { attempt_id } = await signUp();
    const captcha = signupProof(attempt_id);
    const password = "hunter2";

    await expect(signUp({ attempt_id, attributes: {}, password, captcha })).rejects.toMatchObject(
      refusedWith(400, "req.invalid", { fields: ["attributes.email"] }),
    );
    await expect(
      signUp({ attempt_id, attributes: { email: "exists@example.com" }, password, captcha }),
    ).rejects.toMatchObject(refusedWith(409, "user.already_exists", { keys: ["email"] }));
    await expect(signUp({ attempt_id, attributes, password, captcha })).rejects.toMatchObject(
      refusedWith(403, "sign_up.captcha_refused"),
    );
  });

  it("is refused without the captcha", async () => {
    const { attempt_id } = await signUp();

    await expect(signUp({ attempt_id, attributes, password: "hunter2" })).rejects.toMatchObject(
      refusedWith(403, "sign_up.captcha_refused"),
    );
  });

  it.each([
    ["an empty password", "", "user.password_empty"],
    ["a password over the limit", "x".repeat(65), "user.password_policy_violation"],
    ["a password under the limit", "x".repeat(14), "user.password_policy_violation"],
  ])("refuses %s", async (_title, password, code) => {
    applySignInSettings({ passwordLength: { min: 15, max: 64 } });
    const { attempt_id } = await signUp();

    await expect(signUp({ attempt_id, attributes, password })).rejects.toMatchObject(
      refusedWith(400, code),
    );
  });

  it("is refused where the project closed it, and no page links to it", async () => {
    applySignInSettings({ signUpOpen: false });

    await expect(signUp()).rejects.toMatchObject(refusedWith(403, "sign_up.closed"));
    expect((await signIn()).sign_up_open).toBe(false);
  });
});

describe("setupMockHandlers({ accounts })", () => {
  it("refuses people it does not list, until they sign up", async ({ server }) => {
    const mock = setupMockHandlers({ accounts: ["Alice@example.com"] });
    server.use(...mock.handlers);
    const tryPassword = (identifier: string) =>
      signIn({ can: ["password"], identifier, password: "x" });

    await expect(tryPassword("alice@example.com")).resolves.toMatchObject({ state: "done" });
    await expect(tryPassword("new@example.com")).rejects.toMatchObject(
      refusedWith(403, "sign_in.refused"),
    );

    const { attempt_id } = await signUp();
    await signUp({
      attempt_id,
      attributes: { email: "new@example.com" },
      password: "x",
      captcha: signupProof(attempt_id),
    });
    await expect(tryPassword("new@example.com")).resolves.toMatchObject({ state: "done" });

    mock.reset();
    await expect(tryPassword("new@example.com")).rejects.toMatchObject(
      refusedWith(403, "sign_in.refused"),
    );
  });
});

describe("a provider", () => {
  const PAGE = "http://localhost/login?attempt=1";

  async function leaveFor(connection: string) {
    applySignInSettings({ providers: [google, okta] });
    const start = await signIn();
    const left = await verify(start, { redirect: { connection, return_to: PAGE } });
    return { start, url: new URL(String(left.actions[0]?.url)) };
  }

  /** The provider sends the browser back, on the path the server has or an SDK's proxy forwards. */
  const comeBack = (url: URL, said: Record<string, string>, path = "/__nextgen/idp/callback") => {
    const back = new URL(path, "http://localhost");
    back.search = new URLSearchParams({
      state: String(url.searchParams.get("state")),
      ...said,
    }).toString();
    return fetch(back, { redirect: "manual" });
  };

  it("gets an action each", async () => {
    applySignInSettings({ providers: [google, okta] });

    expect((await signIn()).actions.slice(2)).toEqual([
      { type: "redirect", connection: google },
      { type: "redirect", connection: okta },
    ]);
  });

  it.each(["/__nextgen/idp/callback", "/idp/callback"])(
    "sends the browser back to the page through %s, once",
    async (path) => {
      const { start, url } = await leaveFor("google");
      const said = { code: "c", email: "new@example.com" };

      const back = await comeBack(url, said, path);

      expect(back.status).toBe(303);
      expect(back.headers.get("location")).toBe(PAGE);
      expect((await comeBack(url, said, path)).status).toBe(400);
      expect(subjectOf(await verify(start))).toBe("new@example.com");
    },
  );

  it("only leads back to a page on the same origin", async () => {
    applySignInSettings({ providers: [google] });
    const start = await signIn();

    for (const return_to of ["https://evil.example/", "/login", "//evil.example/", ""]) {
      await expect(
        verify(start, { redirect: { connection: "google", return_to } }),
      ).rejects.toMatchObject(refusedWith(400, "req.invalid"));
    }
  });

  it("the project does not have is not found", async () => {
    await expect(leaveFor("github")).rejects.toMatchObject(refusedWith(404, "conn.not_found"));
  });

  it.each([
    ["the person said no", { error: "access_denied" }, "sign_in.provider_cancelled"],
    ["the provider failed", { error: "server_error" }, "sign_in.provider_failed"],
    ["the provider said nothing", {}, "sign_in.provider_failed"],
  ])("is told of once when %s", async (_title, said, code) => {
    const { start, url } = await leaveFor("google");
    await comeBack(url, said as Record<string, string>);

    await expect(verify(start)).rejects.toMatchObject(refusedWith(403, code));
    expect(types(await verify(start))).toEqual(["password", "passkey", "redirect", "redirect"]);
  });

  it("signs in again before a new passkey when it only remembered the person", async ({ mock }) => {
    applySignInSettings({ providers: [google, okta], secondFactor: true });
    const visit = { provider: "google", email: "new@example.com" };
    // It made their account, which needs no second visit.
    const first = await verify(mock.returnFromProvider(visit));
    expect(types(first)).toEqual(["passkey_register"]);

    const attempt = mock.returnFromProvider({ ...visit, remembered: true });
    const asked = await verify(attempt);
    expect(asked).toMatchObject({ reason: "proof_again" });
    expect(asked.actions).toEqual([{ type: "redirect", connection: google }]);

    const again = async (email: string) => {
      const left = await verify(attempt, { redirect: { connection: "google", return_to: PAGE } });
      await comeBack(new URL(String(left.actions[0]?.url)), { code: "c", email });
      return verify(attempt);
    };
    await expect(again("other@example.com")).rejects.toMatchObject(
      refusedWith(403, "sign_in.provider_account_mismatch"),
    );
    expect(types(await again("new@example.com"))).toEqual(["passkey_register"]);
  });

  it("asks for what it did not say, and keeps the address it vouches for", async ({ mock }) => {
    applySignInSettings({
      fields: [
        { name: "email", type: "email", required: true, autocomplete: "username" },
        { name: "name.given", type: "text", required: true },
        { name: "name.family", type: "text", required: true },
      ],
    });
    const attempt = mock.returnFromProvider({
      provider: "google",
      email: "new@example.com",
      attributes: { "name.given": "Alice" },
    });

    const asked = await verify(attempt);
    expect(types(asked)).toEqual(["collect"]);
    expect(asked.sign_up_open).toBeUndefined();
    expect(asked.fields).toEqual([
      expect.objectContaining({ name: "email", value: "new@example.com", read_only: true }),
      expect.objectContaining({ name: "name.given", value: "Alice" }),
      { name: "name.family", type: "text", required: true },
    ]);

    const name = { given: "Alice", family: "Doe" };
    await expect(
      verify(attempt, { attributes: { email: "other@example.com", name } }),
    ).rejects.toMatchObject(refusedWith(400, "req.invalid", { field: "email" }));
    await expect(
      verify(attempt, { attributes: { name: { given: "Alice" } } }),
    ).rejects.toMatchObject(
      refusedWith(400, "req.invalid", { fields: ["attributes.name.family"] }),
    );
    await expect(verify(attempt, { attributes: { name } })).resolves.toMatchObject({
      state: "done",
    });
  });

  it("signs in whom it signed up, until reset", async ({ mock }) => {
    applySignInSettings({
      fields: [
        { name: "email", type: "email", required: true, autocomplete: "username" },
        { name: "nickname", type: "text", required: true },
      ],
    });
    const visit = () => mock.returnFromProvider({ provider: "google", email: "new@example.com" });
    const first = visit();
    await verify(first);
    await verify(first, { attributes: { nickname: "al" } });

    expect((await verify(visit())).state).toBe("done");
    mock.reset();
    expect(types(await verify(visit()))).toEqual(["collect"]);
  });

  it("that names an account asks its owner to prove it, and is theirs from then on", async ({
    mock,
  }) => {
    applySignInSettings({ providers: [google, okta] });
    mock.registerCredential("exists@example.com", "cred-1");
    const visit = () =>
      mock.returnFromProvider({ provider: "google", email: "exists@example.com" });

    const attempt = visit();
    const asked = await verify(attempt);
    expect(asked).toMatchObject({ reason: "account_exists" });
    expect(asked.actions).toMatchObject([
      { type: "password", identifier: { value: "exists@example.com", read_only: true } },
      { type: "passkey" },
    ]);

    await expect(verify(attempt, { password: "x" })).resolves.toMatchObject({ state: "done" });
    await expect(verify(visit())).resolves.toMatchObject({ state: "done" });
  });

  it("opens no account where sign-up is closed", async ({ mock }) => {
    applySignInSettings({ signUpOpen: false });

    await expect(
      verify(mock.returnFromProvider({ provider: "google", email: "new@example.com" })),
    ).rejects.toMatchObject(refusedWith(403, "sign_in.no_account"));
  });

  it("that signs the person in leaves the page that resumes nothing to do", async () => {
    applyTerminalResume();

    await expect(verify("att_of_the_page")).resolves.toMatchObject({ state: "done" });
  });
});

describe("another application's request", () => {
  const request: MockAuthRequest = {
    id: "authreq_1",
    client: { client_id: "client_reports", name: "Acme Reports" },
    redirect_uri: "https://reports.acme.example/callback",
    state: "state-1",
    resource: "https://api.example",
    scopes: ["user.read", "user.delete", "offline_access"],
  };
  const requested_by = {
    client_id: "client_reports",
    name: "Acme Reports",
    redirect_host: "reports.acme.example",
    first_party: false,
  };

  async function reachConsent() {
    const start = await signIn({ auth_request_id: request.id });
    const asked = await verify(start, { identifier: "alice@example.com", password: "x" });
    return {
      start,
      asked: types(asked)[0] === "consent" ? asked : await verify(start, { skip: true }),
    };
  }

  it("is named in every answer, and asks for consent before the sign-in ends", async ({ mock }) => {
    mock.openAuthRequest(request);

    const { start, asked } = await reachConsent();

    expect(start.requested_by).toEqual(requested_by);
    expect(asked.requested_by).toEqual(requested_by);
    expect(asked.actions).toEqual([
      {
        type: "consent",
        resource: "https://api.example",
        scopes: [
          { name: "user.read", group: "user", access: "read", selected: true },
          { name: "user.delete", group: "user", access: "delete", selected: false },
          { name: "offline_access", access: "offline", selected: true },
        ],
      },
    ]);
  });

  it("gets the code when the person allows it", async ({ mock }) => {
    mock.openAuthRequest(request);
    const { start } = await reachConsent();

    const done = await verify(start, { consent: { decision: "accept", scopes: ["user.read"] } });

    const target = new URL(String(done.redirect_to));
    expect(target.origin + target.pathname).toBe(request.redirect_uri);
    expect(Object.fromEntries(target.searchParams)).toMatchObject({
      code: MOCK_AUTHORIZATION_CODE,
      state: "state-1",
    });
    expect(done.handoff_token).toBeDefined();
  });

  it("gets the refusal when the person does not, and nobody is signed in", async ({ mock }) => {
    mock.openAuthRequest(request);
    const { start } = await reachConsent();

    const done = await verify(start, { consent: { decision: "deny" } });

    expect(new URL(String(done.redirect_to)).searchParams.get("error")).toBe("access_denied");
    expect(done.handoff_token).toBeUndefined();
  });

  it.for([
    ["one nobody asked for", ["user.read", "user.create"]],
    ["none that reaches an API", ["offline_access"]],
    ["none at all", undefined],
  ] as [string, string[] | undefined][])("cannot be given %s", async ([, scopes], { mock }) => {
    mock.openAuthRequest(request);
    const { start } = await reachConsent();

    await expect(verify(start, { consent: { decision: "accept", scopes } })).rejects.toMatchObject(
      refusedWith(400, "sign_in.consent_scopes_invalid"),
    );
  });

  it("of the project's own client asks no consent, and a signed-in person nothing", async ({
    mock,
  }) => {
    mock.openAuthRequest({ ...request, client: { ...request.client, first_party: true } });

    const done = await signIn({
      auth_request_id: request.id,
      can: ["password"],
      identifier: "alice@example.com",
      password: "x",
    });
    expect(done).toMatchObject({ state: "done", redirect_to: expect.stringContaining("code=") });

    applySession({ project_id: PROJECT_ID, user_id: "user-1" });
    const answered = await signIn({ auth_request_id: request.id });
    expect(answered).toMatchObject({
      state: "done",
      redirect_to: expect.stringContaining("code="),
    });
    expect(answered.attempt_id).toBeUndefined();
  });

  it("can wish for a login name, the sign-up or a provider", async ({ mock }) => {
    mock.openAuthRequest({
      ...request,
      login_hint: "alice@example.com",
      sign_up: true,
      connection: "google",
    });

    const start = await signIn({ auth_request_id: request.id });
    const page = await signUp({ auth_request_id: request.id });

    expect(start.start_with).toEqual({ sign_up: true, connection: "google" });
    expect(start.actions[0]?.identifier?.value).toBe("alice@example.com");
    expect(page.fields?.[0]?.value).toBe("alice@example.com");
  });

  it("that nobody opened starts nothing", async () => {
    await expect(signIn({ auth_request_id: "authreq_of_nobody" })).rejects.toMatchObject(
      refusedWith(400, "sign_in.auth_request_invalid"),
    );
  });

  it("of an unregistered client on this device carries the warning", async ({ mock }) => {
    mock.openAuthRequest({
      ...request,
      client: { ...request.client, document_host: "tool.example" },
      redirect_uri: "http://127.0.0.1:3118/callback",
    });

    expect((await signIn({ auth_request_id: request.id })).requested_by).toMatchObject({
      document_host: "tool.example",
      loopback: true,
    });
  });
});

describe("the handle", () => {
  it("captures every call", async ({ mock }) => {
    const { attempt_id } = await signIn({ can: ["password"] });
    await verify(String(attempt_id), { identifier: "a@example.com", password: "x" });
    await signUp();

    expect(mock.getCaptured()).toEqual([
      { kind: "createSignIn", projectId: PROJECT_ID, body: { can: ["password"] } },
      {
        kind: "verifySignIn",
        projectId: PROJECT_ID,
        attemptId: attempt_id,
        body: { identifier: "a@example.com", password: "x" },
      },
      { kind: "createSignUp", projectId: PROJECT_ID, body: {} },
    ]);
  });

  it("refuses one call as told, and the sign-in goes on", async ({ mock }) => {
    const start = await signIn({ can: ["password"] });
    const proof = { identifier: "alice@example.com", password: "x" };
    mock.refuseNextSignInCall(403, { code: "sign_in.refused", message: "no" });

    await expect(verify(start, proof)).rejects.toMatchObject(refusedWith(403, "sign_in.refused"));
    await expect(verify(start, proof)).resolves.toMatchObject({ state: "done" });
  });

  it("holds one call until released, and shows it as captured", async ({ mock }) => {
    let release = () => {};
    mock.delayNextSignInCallUntil(new Promise((resolve) => (release = resolve)));
    let answered = false;

    const held = signIn().then((answer) => {
      answered = true;
      return answer;
    });
    await expect.poll(() => mock.getCaptured().length).toBe(1);
    expect(answered).toBe(false);
    release();

    await expect(held).resolves.toMatchObject({ state: "in_progress" });
  });

  it("forgets pending answers and sign-ins on reset", async ({ mock }) => {
    const start = await signIn();
    mock.refuseNextSignInCall(503, { code: "unavailable", message: "no" });

    mock.reset();

    await expect(verify(start)).rejects.toMatchObject(refusedWith(404, "att.not_found"));
    expect(mock.getCaptured()).toHaveLength(1);
  });
});

describe("the branding", () => {
  it("comes with the first answer and with every one that only asks", async () => {
    const branding = { layout: "split", logo_url: "https://logo.example/img.svg" } as const;
    applyBranding(branding);

    const start = await signIn();
    const offer = await verify(start, { identifier: "alice@example.com", password: "x" });

    expect(start.branding).toEqual(branding);
    expect(offer.branding).toBeUndefined();
    expect((await verify(start)).branding).toEqual(branding);
    expect((await signUp()).branding).toEqual(branding);

    applyBranding(null);
    expect((await signIn()).branding).toBeUndefined();
  });
});
