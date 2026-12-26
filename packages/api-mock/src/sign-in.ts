/**
 * A stateful stand-in for the three sign-in calls: `createSignIn`,
 * `verifySignIn` and `createSignUp`.
 *
 * It answers like the server (`internal/service/app_sign_in*.go`) to a call
 * from a browser, for one project whose settings `applySignInSettings` sets.
 * What decides the next actions is what a sign-in has proven so far, never the
 * order in which a page called. AGENTS.md lists what it leaves out.
 *
 * Runs in the browser too (Storybook, the docs' live examples). Keep the zod
 * validators of `@zitadel/api` out of this import graph: they probe for
 * `new Function`, which a strict CSP reports as an eval.
 */
import {
  getCreateSignInMockHandler,
  getCreateSignUpMockHandler,
  getVerifySignInMockHandler,
} from "@zitadel/api/generated/endpoints/zitadelNextGen.msw";
import type {
  CreateSignIn200,
  CreateSignIn200ActionsItem,
  CreateSignIn200FieldsItem,
  CreateSignInBody,
  CreateSignInBodyCanItem,
  CreateSignUpBody,
  VerifySignInBody,
  VerifySignInBodyConsent,
  VerifySignInBodyRedirect,
} from "@zitadel/api/generated/model";
import { http, HttpResponse, type JsonBodyType, type RequestHandler } from "msw";

import { answerTo, requestedBy, type MockAuthRequest } from "./auth-request.js";
import { withBranding } from "./branding.js";
import { consentGrantAccepted, consentScopeItem } from "./consent-scope.js";
import { signHandoffToken } from "./crypto.js";
import { newPasskeyOptions, passkeyOptions } from "./fixtures/passkey-options.js";
import { signupChallenge, validSignupProof } from "./fixtures/signup-pow.js";
import { AuthnStore, type PasskeyProof } from "./lib/authn/index.js";
import { SsoIdentityStore } from "./lib/sso-identities.js";
import { parseRedirectTarget, RedirectTargetError } from "./redirect-target.js";
import { currentSession } from "./session.js";
import { resumesTerminal, signInSettings } from "./sign-in-settings.js";

/** One of the three calls, as a test reads it back. */
export type CapturedSignInCall =
  | { kind: "createSignIn"; projectId: string; body: CreateSignInBody }
  | { kind: "verifySignIn"; projectId: string; attemptId: string; body: VerifySignInBody }
  | { kind: "createSignUp"; projectId: string; body: CreateSignUpBody };

/** What an identity provider said about the person it sent back. */
export interface ProviderReturn {
  /** The `slug` of the provider. */
  provider: string;
  /** The address the provider vouches for. */
  email: string;
  /** What else it knows, by the names of the sign-up fields. */
  attributes?: Record<string, string>;
  /** The provider knew them from an older session and asked them for nothing. */
  remembered?: boolean;
  /** The provider's OAuth error code. `access_denied` means the person said no. */
  error?: string;
}

/** The fake, wired into the handlers of one {@link MockHandle}. */
export interface SignInMock {
  handlers: RequestHandler[];
  reset(): void;
  registerCredential(email: string, credentialId: string): void;
  returnFromProvider(answer: ProviderReturn): string;
  openAuthRequest(request: MockAuthRequest): void;
  refuseNextCall(status: number, body: unknown): void;
  delayNextCallUntil(released: Promise<void>): void;
}

/** One sign-in or sign-up, from its first call to its last. */
interface Attempt {
  readonly id: string;
  readonly can: CreateSignInBodyCanItem[];
  readonly request?: MockAuthRequest;
  /** Who signs in, once a proof said so. */
  person?: string;
  readonly proofs: Set<"password" | "passkey" | "provider">;
  /** The account a provider's answer named. Its owner has not proven that it is theirs. */
  claimed?: { readonly owner: string; readonly provider: string };
  /** The provider the browser was sent to, and the page it comes back to. */
  left?: { readonly provider: string; readonly returnTo: string };
  /** What that provider said, until a call settles it. */
  returned?: ProviderReturn;
  /** The provider that sent the person back from an older session. */
  rememberedBy?: string;
  /** Whose new passkey the open options are for. Without a person, their account waits for it. */
  newPasskeyFor?: string;
  /** Whether the sign-up's captcha can still be used. */
  captchaOpen?: boolean;
  skipped?: boolean;
  agreed?: boolean;
  done?: boolean;
}

const CAN_BY_DEFAULT: CreateSignInBodyCanItem[] = ["password", "passkey", "passkey_register"];
const CAN_EVERYTHING: CreateSignInBodyCanItem[] = [
  ...CAN_BY_DEFAULT,
  "redirect",
  "collect",
  "consent",
  "skip",
];

/** What only a server with the project secret may send. */
const SERVER_ONLY = ["origin", "client", "session_token", "auth_request_binding"];

/**
 * The server's answer to a callback it cannot place: without a pending sign-in
 * there is no page to send the browser back to.
 */
const IDP_CALLBACK_ERROR_PAGE = `<!doctype html>
<html>
<head><meta charset="utf-8"><title>Sign-in failed</title></head>
<body><p>The sign-in could not be completed. Return to the application and try again.</p></body>
</html>
`;

/** An error answer. Handlers throw it, and MSW sends it. */
function refusal(status: number, code: string, message: string, details?: object): Response {
  return HttpResponse.json(
    { code, message, ...(details ? { details: { details } } : {}) },
    { status },
  );
}

const invalid = (fields: string[]) =>
  refusal(400, "req.invalid", "The request is invalid and fails base validation.", { fields });
const wrong = () => refusal(403, "sign_in.refused", "The sign-in details are wrong.");
const notAllowed = () =>
  refusal(403, "sign_in.method_not_allowed", "The project does not allow this sign-in method.");
const outOfTurn = () =>
  refusal(409, "att.invalid_state", "The auth attempt is in an invalid state for the change.");

/**
 * Refuses a `return_to` the server would refuse. The browser is sent there
 * after the provider, so a target elsewhere would be an open redirect.
 */
function returnTarget(request: Request, raw: string): string {
  try {
    const target = parseRedirectTarget(raw);
    const origin = request.headers.get("origin") ?? new URL(request.url).origin;
    if (target.origin.toLowerCase() === origin.toLowerCase()) return target.href;
  } catch (error) {
    if (!(error instanceof RedirectTargetError)) throw error;
  }
  throw invalid(["redirect.return_to"]);
}

/** The attribute a field's name leads to; a dot in the name is a level. */
function valueAt(attributes: Record<string, unknown>, name: string): unknown {
  return name
    .split(".")
    .reduce<unknown>(
      (level, part) => (level as Record<string, unknown> | undefined)?.[part],
      attributes,
    );
}

/** The field a person signs in with. */
function loginField(): CreateSignIn200FieldsItem {
  const { fields } = signInSettings();
  const field = fields.find(({ autocomplete }) => autocomplete?.split(" ").includes("username"));
  if (!field) throw new Error("the mock's sign-up fields need one with autocomplete `username`");
  return field;
}

/**
 * Whether a passkey counts for two factors, since the project has no other one
 * to add. The device then has to check who holds it.
 */
function passkeyIsBothFactors(): boolean {
  const { password, secondFactor } = signInSettings();
  return secondFactor && !password;
}

/** Refuses a new password that breaks the rules on its length, counted as the server does. */
function checkLength(password: string): void {
  const { min, max } = signInSettings().passwordLength;
  const length = [...password.normalize("NFC")].length;
  if (length === 0) {
    throw refusal(400, "user.password_empty", "The password must not be empty.");
  }
  if (length >= min && length <= max) return;
  throw refusal(
    400,
    "user.password_policy_violation",
    "The password does not meet the password policy.",
    {
      policy: "password",
      operation: "auth.factor.password.set",
      violations: length < min ? { min_length: min } : { max_length: max },
    },
  );
}

/** Refuses attributes that leave out what an account needs, and returns their login name. */
function loginNameOf(attributes: Record<string, unknown>): string {
  const missing = signInSettings().fields.filter(
    ({ name, required }) => required && (valueAt(attributes, name) ?? "") === "",
  );
  if (missing.length > 0) throw invalid(missing.map(({ name }) => `attributes.${name}`));
  return String(valueAt(attributes, loginField().name));
}

/**
 * Creates the fake. Its sign-ins, accounts and passkeys are its own; the
 * settings, the branding and the seeded session are shared by the module.
 *
 * @param options.iss - The issuer in the handoff token and in the answer to an
 *   application.
 * @param options.accounts - Emails that have an account. See `setupMockHandlers`.
 * @param options.capture - Told about every call, refused ones included.
 */
export function createSignInMock({
  iss,
  accounts,
  capture,
}: {
  iss: string;
  accounts?: readonly string[];
  capture: (call: CapturedSignInCall) => void;
}): SignInMock {
  const people = new AuthnStore(accounts);
  // The server keys a provider's account on its subject; see SsoIdentityStore
  // for why the mock keys on the email.
  const providerAccounts = new SsoIdentityStore();
  const attempts = new Map<string, Attempt>();
  const authRequests = new Map<string, MockAuthRequest>();
  let started = 0;
  let nextRefusal: { status: number; body: unknown } | undefined;
  let nextDelay: Promise<void> | undefined;

  function start({
    can = CAN_BY_DEFAULT,
    auth_request_id: requestId,
  }: Pick<CreateSignInBody, "can" | "auth_request_id">): Attempt {
    const request = requestId === undefined ? undefined : authRequests.get(requestId);
    if (requestId !== undefined && !request) {
      throw refusal(
        400,
        "sign_in.auth_request_invalid",
        "this sign-in request expired or was opened in another browser",
      );
    }
    started += 1;
    const attempt: Attempt = { id: `att_mock_${started}`, can, request, proofs: new Set() };
    attempts.set(attempt.id, attempt);
    return attempt;
  }

  function find(id: string): Attempt {
    const attempt = attempts.get(id);
    if (!attempt) throw refusal(404, "att.not_found", "The auth attempt was not found.");
    if (attempt.done) {
      throw refusal(409, "att.already_handed_off", "The auth attempt was already handed off.");
    }
    return attempt;
  }

  // ─── What a sign-in answers ────────────────────────────────────────────

  /** An answer with the actions the page has a screen for. One without any is refused. */
  function ask(
    { id, can, request }: Attempt,
    actions: CreateSignIn200ActionsItem[],
    more: Partial<CreateSignIn200> = {},
  ): CreateSignIn200 {
    const shown = actions.filter(({ type }) => can.includes(type));
    if (shown.length === 0) {
      throw refusal(
        403,
        "sign_in.action_not_supported",
        "The sign-in needs a step this login page cannot show.",
        { actions: actions.map(({ type }) => type) },
      );
    }
    return {
      attempt_id: id,
      expires_at: new Date(Date.now() + 15 * 60_000).toISOString(),
      state: "in_progress",
      actions: shown,
      ...(request ? { requested_by: requestedBy(request) } : {}),
      ...more,
    };
  }

  /** Where the sign-in stands after everything it has proven so far. */
  async function advance(attempt: Attempt): Promise<CreateSignIn200> {
    const { person, proofs, claimed, newPasskeyFor, request } = attempt;
    if (!person) {
      if (newPasskeyFor) return ask(attempt, [newPasskey(attempt, newPasskeyFor)]);
      return claimed ? askOwner(attempt, claimed) : askAnyone(attempt);
    }
    const hasPasskey = people.getByUser(person).length > 0;
    const isEnough = proofs.size > 1 || (proofs.has("passkey") && passkeyIsBothFactors());
    if (signInSettings().secondFactor && !isEnough) {
      if (attempt.rememberedBy && !hasPasskey) {
        // That does not count for a new passkey, so they sign in there again.
        return ask(
          attempt,
          providers().filter(({ connection: { slug } }) => slug === attempt.rememberedBy),
          { reason: "proof_again" },
        );
      }
      const missing = proofs.has("passkey")
        ? ({ type: "password" } as const)
        : hasPasskey
          ? passkey(person)
          : newPasskey(attempt, person);
      return ask(attempt, [missing], { reason: "second_factor" });
    }
    const wantsOffer = attempt.can.includes("skip") && attempt.can.includes("passkey_register");
    if (
      wantsOffer &&
      !attempt.skipped &&
      signInSettings().passkey &&
      proofs.has("password") &&
      !hasPasskey
    ) {
      return ask(attempt, [newPasskey(attempt, person), { type: "skip" }]);
    }
    if (request && !request.client.first_party && !attempt.agreed) {
      const { resource, scopes = [] } = request;
      return ask(attempt, [
        {
          type: "consent",
          ...(resource ? { resource } : {}),
          scopes: scopes.map(consentScopeItem),
        },
      ]);
    }
    return finish(attempt, person);
  }

  async function finish(attempt: Attempt, person: string): Promise<CreateSignIn200> {
    attempt.done = true;
    return {
      ...ended(attempt),
      handoff_token: await signHandoffToken({ sub: person, iss }),
      handoff_token_expires_at: new Date(Date.now() + 60_000).toISOString(),
    };
  }

  function ended({ id, request }: Attempt, allowed = true): CreateSignIn200 {
    return {
      attempt_id: id,
      state: "done",
      actions: [],
      ...(request
        ? { requested_by: requestedBy(request), redirect_to: answerTo(request, iss, allowed) }
        : {}),
    };
  }

  /** Every way in that the project has, while nobody is known. */
  function askAnyone(attempt: Attempt): CreateSignIn200 {
    const { password, passkey: passkeys } = signInSettings();
    const hint = attempt.request?.login_hint;
    const identifier = { ...loginField(), ...(hint ? { value: hint } : {}) };
    return ask(attempt, [
      ...(password ? [{ type: "password", identifier } as const] : []),
      ...(passkeys ? [passkey()] : []),
      ...providers(),
    ]);
  }

  /** The ways in of the one account a provider named. */
  function askOwner(
    attempt: Attempt,
    { owner, provider }: NonNullable<Attempt["claimed"]>,
  ): CreateSignIn200 {
    const settings = signInSettings();
    const identifier = { ...loginField(), value: owner, read_only: true };
    const theirs = providers().filter(
      ({ connection: { slug } }) => slug !== provider && providerAccounts.isLinked(slug, owner),
    );
    return ask(
      attempt,
      [
        ...(settings.password ? [{ type: "password", identifier } as const] : []),
        ...(settings.passkey && people.getByUser(owner).length > 0 ? [passkey(owner)] : []),
        ...theirs,
      ],
      { reason: "account_exists" },
    );
  }

  function providers() {
    return signInSettings().providers.map(
      (connection) => ({ type: "redirect", connection }) as const,
    );
  }

  function passkey(person?: string): CreateSignIn200ActionsItem {
    return { type: "passkey", options: passkeyOptions(person ? people.getByUser(person) : []) };
  }

  function newPasskey(attempt: Attempt, person: string): CreateSignIn200ActionsItem {
    attempt.newPasskeyFor = person;
    const verification = passkeyIsBothFactors() ? "required" : "preferred";
    return { type: "passkey_register", options: newPasskeyOptions(person, verification) };
  }

  /** What a page that only asked gets on top: the branding, and whether to link to the sign-up. */
  function asPage(answer: CreateSignIn200): CreateSignIn200 {
    if (answer.state === "done") return answer;
    const personal = answer.reason !== undefined || answer.actions.some(isPersonal);
    return withBranding({
      ...answer,
      ...(personal ? {} : { sign_up_open: signInSettings().signUpOpen }),
    });
  }

  function isPersonal({ type, connection }: CreateSignIn200ActionsItem): boolean {
    return !connection && !["password", "passkey"].includes(type);
  }

  // ─── What proves who somebody is ───────────────────────────────────────

  function provePassword(attempt: Attempt, identifier: string | undefined): void {
    const { person, claimed } = attempt;
    const name = person ?? claimed?.owner ?? identifier;
    if (!name) throw invalid(["identifier"]);
    if (!signInSettings().password) throw notAllowed();
    const known = person ?? claimed?.owner;
    if (known && identifier && identifier !== known) throw wrong();
    const checked = people.checkPassword(name);
    if (checked === "server_error") {
      throw refusal(500, "internal", "An unexpected error occurred.");
    }
    if (checked === "refused") throw wrong();
    proven(attempt, name, "password");
  }

  function provePasskey(attempt: Attempt, proof: PasskeyProof): void {
    const { newPasskeyFor, person, claimed } = attempt;
    if (newPasskeyFor) {
      if (!people.registerFromProof(newPasskeyFor, proof)) throw wrong();
      people.addAccount(newPasskeyFor);
      attempt.newPasskeyFor = undefined;
      proven(attempt, newPasskeyFor, "passkey");
      return;
    }
    if (!signInSettings().passkey) throw notAllowed();
    const owner = people.authenticateFromProof(proof)?.userHandle;
    const expected = person ?? claimed?.owner ?? owner;
    if (!owner || owner !== expected) throw wrong();
    proven(attempt, owner, "passkey");
  }

  function proven(attempt: Attempt, person: string, proof: "password" | "passkey" | "provider") {
    attempt.person = person;
    attempt.proofs.add(proof);
    if (attempt.claimed) {
      // The owner proved that the provider's account is theirs as well.
      providerAccounts.link(attempt.claimed.provider, person);
      attempt.claimed = undefined;
    }
  }

  // ─── Providers ─────────────────────────────────────────────────────────

  function leave(
    attempt: Attempt,
    { connection: slug, return_to }: VerifySignInBodyRedirect,
    request: Request,
  ): CreateSignIn200 {
    const connection = signInSettings().providers.find((provider) => provider.slug === slug);
    if (!connection) throw refusal(404, "conn.not_found", "connection: not found");
    attempt.left = { provider: slug, returnTo: returnTarget(request, return_to) };
    const url = new URL("https://idp.mock.invalid/authorize");
    url.searchParams.set("connection", slug);
    url.searchParams.set("state", attempt.id);
    return ask(attempt, [{ type: "redirect", connection, url: url.toString() }]);
  }

  /**
   * Makes use of what a provider said. An answer that leads nowhere is said
   * once: the next call finds the sign-in as it was before.
   */
  function settle(
    attempt: Attempt,
    returned: ProviderReturn,
    entered: Record<string, unknown> | undefined,
  ): CreateSignIn200 | undefined {
    const { provider, email, error } = returned;
    const { fields, signUpOpen } = signInSettings();
    const { person } = attempt;
    if (error !== undefined) {
      attempt.returned = undefined;
      throw error === "access_denied"
        ? refusal(403, "sign_in.provider_cancelled", "The sign-in was cancelled at the provider.")
        : refusal(403, "sign_in.provider_failed", "The provider could not sign the person in.");
    }
    if (providerAccounts.isLinked(provider, email) && (!person || person === email)) {
      attempt.returned = undefined;
      attempt.rememberedBy = returned.remembered ? provider : undefined;
      proven(attempt, email, "provider");
      return undefined;
    }
    if (person) {
      attempt.returned = undefined;
      throw refusal(
        403,
        "sign_in.provider_account_mismatch",
        "The provider signed in another account than the one this sign-in is for.",
      );
    }
    if (people.hasAccount(email)) {
      attempt.returned = undefined;
      attempt.claimed = { owner: email, provider };
      return undefined;
    }
    if (!signUpOpen) {
      attempt.returned = undefined;
      throw refusal(403, "sign_in.no_account", "No account belongs to this provider sign-in.");
    }
    const login = loginField().name;
    const said: Record<string, string | undefined> = { ...returned.attributes, [login]: email };
    if (entered) {
      if ((valueAt(entered, login) ?? email) !== email) {
        throw refusal(400, "req.invalid", `the provider verified "${login}"`, { field: login });
      }
      loginNameOf({ ...entered, [login]: email });
    } else if (fields.some(({ name, required }) => required && !said[name])) {
      return ask(attempt, [{ type: "collect" }], {
        fields: fields.map((field) => {
          const value = said[field.name];
          if (!value) return field;
          return { ...field, value, ...(field.name === login ? { read_only: true } : {}) };
        }),
      });
    }
    attempt.returned = undefined;
    people.addAccount(email);
    providerAccounts.link(provider, email);
    proven(attempt, email, "provider");
    return undefined;
  }

  function returnFromProvider(answer: ProviderReturn): string {
    const attempt = start({ can: CAN_EVERYTHING });
    attempt.returned = answer;
    return attempt.id;
  }

  /**
   * The route a provider sends the browser to. It keeps what the provider said
   * and goes back to the page's `return_to`, where the next `verifySignIn`
   * settles it. A mock provider has no `id_token`, so the query says `email`.
   */
  function idpCallback({ request }: { request: Request }): Response {
    const noStore = { "Cache-Control": "private, no-store" };
    const query = new URL(request.url).searchParams;
    const attempt = attempts.get(query.get("state") ?? "");
    const left = attempt?.left;
    // A second return with one `state` finds nothing to settle.
    if (!attempt || !left) {
      return new HttpResponse(IDP_CALLBACK_ERROR_PAGE, {
        status: 400,
        headers: { ...noStore, "Content-Type": "text/html; charset=utf-8" },
      });
    }
    attempt.left = undefined;
    // A return with neither a code nor an error is a failed one.
    const error = query.get("error") ?? (query.get("code") ? undefined : "invalid_request");
    const email = query.get("email") ?? "mock-user@example.com";
    attempt.returned = { provider: left.provider, email, ...(error ? { error } : {}) };
    return new HttpResponse(null, {
      status: 303,
      headers: { ...noStore, Location: left.returnTo },
    });
  }

  // ─── The three calls ───────────────────────────────────────────────────

  async function signIn(body: CreateSignInBody): Promise<CreateSignIn200> {
    const attempt = start(body);
    const { request } = attempt;
    const session = currentSession();
    if (request?.client.first_party && session?.state === "active" && session.user_id) {
      // The person is signed in and has nothing to agree to.
      attempt.done = true;
      const { attempt_id: _, ...answered } = ended(attempt);
      return answered;
    }
    if (body.password !== undefined) provePassword(attempt, body.identifier);
    const answer = asPage(await advance(attempt));
    return {
      ...answer,
      ...(request?.sign_up || request?.connection
        ? { start_with: { sign_up: request.sign_up, connection: request.connection } }
        : {}),
    };
  }

  async function verify(
    id: string,
    body: VerifySignInBody,
    request: Request,
  ): Promise<CreateSignIn200> {
    if (resumesTerminal()) return finish(start({}), "mock-user@example.com");
    const attempt = find(id);
    if (body.redirect) return leave(attempt, body.redirect, request);
    if (body.consent) return answerConsent(attempt, body.consent);
    if (body.skip) {
      if (!attempt.person) throw outOfTurn();
      attempt.newPasskeyFor = undefined;
      attempt.skipped = true;
      return advance(attempt);
    }
    if (body.password !== undefined) {
      provePassword(attempt, body.identifier);
      return advance(attempt);
    }
    if (body.passkey) {
      provePasskey(attempt, body.passkey as PasskeyProof);
      return advance(attempt);
    }
    if (body.attributes && !attempt.returned) throw outOfTurn();
    const collects = attempt.returned && settle(attempt, attempt.returned, body.attributes);
    return asPage(collects ?? (await advance(attempt)));
  }

  function answerConsent(
    attempt: Attempt,
    { decision, scopes }: VerifySignInBodyConsent,
  ): Promise<CreateSignIn200> | CreateSignIn200 {
    const { request, person } = attempt;
    if (!request || !person) throw outOfTurn();
    if (decision === "deny") {
      attempt.done = true;
      return ended(attempt, false);
    }
    if (!consentGrantAccepted(request.scopes ?? [], scopes)) {
      throw refusal(
        400,
        "sign_in.consent_scopes_invalid",
        "the granted scopes must be some of the requested ones, with at least one API scope",
      );
    }
    attempt.agreed = true;
    return advance(attempt);
  }

  async function signUp(body: CreateSignUpBody): Promise<CreateSignIn200> {
    const settings = signInSettings();
    if (!settings.signUpOpen) {
      throw refusal(403, "sign_up.closed", "Sign-up is closed for this project.");
    }
    if (!body.attributes) return describeSignUp(start(body));

    const attempt = find(body.attempt_id ?? "");
    const { password, captcha } = body;
    if (password === undefined ? !settings.passkey : !settings.password) throw notAllowed();
    if (password !== undefined) checkLength(password);
    const email = loginNameOf(body.attributes);

    // The captcha comes after what the person typed, and is good for one try.
    const solved =
      settings.captcha === "turnstile" ? captcha : validSignupProof(captcha, attempt.id);
    if (!attempt.captchaOpen || !solved) {
      throw refusal(403, "sign_up.captcha_refused", "The captcha was not solved.");
    }
    attempt.captchaOpen = false;
    if (people.hasAccount(email)) {
      throw refusal(
        409,
        "user.already_exists",
        "a user already exists with the given unique attributes",
        { keys: [loginField().name] },
      );
    }
    if (password === undefined) {
      attempt.newPasskeyFor = email;
    } else {
      people.addAccount(email);
      proven(attempt, email, "password");
    }
    return advance(attempt);
  }

  /** What the sign-up page has to show. */
  function describeSignUp(attempt: Attempt): CreateSignIn200 {
    const { password, passkey: passkeys, fields, captcha: provider } = signInSettings();
    const login = loginField().name;
    const hint = attempt.request?.login_hint;
    attempt.captchaOpen = true;
    return withBranding(
      ask(
        attempt,
        [
          ...(password
            ? [{ type: "password", password_length: signInSettings().passwordLength } as const]
            : []),
          ...(passkeys ? [{ type: "passkey_register" } as const] : []),
          ...providers(),
        ],
        {
          fields: fields.map((field) =>
            field.name === login && hint ? { ...field, value: hint } : field,
          ),
          captcha: {
            provider,
            ...(provider === "zitadel_pow" ? { challenge: signupChallenge(attempt.id) } : {}),
          },
        },
      ),
    );
  }

  /** What every call goes through before it does its own work. */
  async function receive<Body extends object>(
    request: Request,
    captured: (body: Body) => CapturedSignInCall,
  ): Promise<Body> {
    const body = (await request.clone().json()) as Body;
    capture(captured(body));
    const delayed = nextDelay;
    const refused = nextRefusal;
    nextDelay = undefined;
    nextRefusal = undefined;
    await delayed;
    if (refused) {
      throw HttpResponse.json(refused.body as JsonBodyType, { status: refused.status });
    }
    const serverOnly = SERVER_ONLY.filter((field) => field in body);
    if (serverOnly.length > 0) throw invalid(serverOnly);
    return body;
  }

  return {
    handlers: [
      getCreateSignInMockHandler(async ({ request, params: { projectId } }) =>
        signIn(await receive(request, (body) => ({ kind: "createSignIn", projectId, body }))),
      ),
      getVerifySignInMockHandler(async ({ request, params: { projectId, attemptId } }) => {
        const body = await receive<VerifySignInBody>(request, (sent) => ({
          kind: "verifySignIn",
          projectId,
          attemptId,
          body: sent,
        }));
        return verify(attemptId, body, request);
      }),
      getCreateSignUpMockHandler(async ({ request, params: { projectId } }) =>
        signUp(await receive(request, (body) => ({ kind: "createSignUp", projectId, body }))),
      ),
      // Both mounts the server has: the published path, and the one an SDK
      // proxy forwards after it stripped its prefix.
      http.get("*/__nextgen/idp/callback", idpCallback),
      http.get("*/idp/callback", idpCallback),
    ],
    reset() {
      people.clear();
      providerAccounts.clear();
      attempts.clear();
      authRequests.clear();
      nextRefusal = undefined;
      nextDelay = undefined;
    },
    registerCredential(email, credentialId) {
      people.register(email, credentialId);
    },
    returnFromProvider,
    openAuthRequest(request) {
      authRequests.set(request.id, request);
    },
    refuseNextCall(status, body) {
      nextRefusal = { status, body };
    },
    delayNextCallUntil(released) {
      nextDelay = released;
    },
  };
}
