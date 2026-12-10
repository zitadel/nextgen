/**
 * Orval-typed step fixtures for the canonical login flow.
 *
 * Each builder returns a `CreateFlow201` shape. The wire is identical for
 * `POST /flows`, `POST /flows/{flow_id}/submit`, and `GET /flows/{flow_id}` (orval emits
 * three structurally identical aliases), so a single fixture set drives all
 * three handlers.
 *
 * Branding is applied by `../handlers.ts` via the overlay in `../branding.ts`
 * — fixtures themselves never embed branding so playground / test consumers
 * can swap it without rebuilding the fixture.
 */
import type {
  CreateFlow201,
  CreateFlow201Client,
  CreateFlow201Step,
} from "@zitadel/api/generated/model";

import { signHandoffToken, toBase64url } from "../crypto.js";
import type { StoredCredential } from "../lib/authn/index.js";
import { consentScopeItem } from "../consent-scope.js";

/**
 * The field name every credential step uses: the schema pointer into the user
 * schema's `x-auth-methods`, exactly as the real server emits it
 * (`packages/config/defaults/default-login.json`).
 *
 * Load-bearing, not cosmetic — the server answers `req.invalid` to a submit
 * keyed on plain `password`, so a mock using the short name would let the
 * orchestrator send a key the real backend refuses with no test noticing.
 */
export const PASSWORD_FIELD = "x-auth-methods#password";

export type StepFixtureInput = {
  flowId: string;
  sessionToken: string;
  /** Issuer URL embedded in signed tokens (e.g. `"http://localhost:8080"`). */
  iss: string;
  /**
   * Email captured from the identifier step, used as the JWT `sub` claim in
   * the handoff token. Falls back to `"mock-user@example.com"` when absent
   * (e.g. SSO flows that skip the identifier step).
   */
  capturedEmail?: string;
  /**
   * Credentials registered for this user, looked up from {@link AuthnStore}
   * by email before each response. Used by `passkeyLoginStep` to build
   * `allowCredentials` with the correct transports so the browser can match
   * and surface the enrolled authenticator. An empty list omits the
   * `allowCredentials` field entirely, falling back to discoverable-credential
   * mode — which is correct when the user has no credentials yet, or after a
   * server restart that wipes the in-memory store.
   *
   * All other step builders ignore this field; it is safe to always populate
   * it regardless of which step is being rendered.
   */
  registeredCredentials?: readonly Pick<StoredCredential, "credentialId" | "transports">[];
};

/**
 * Derive a stable base64url user handle from an email address.
 *
 * In a real RP, `user.id` is an opaque, unique identifier stored by the
 * authenticator alongside the credential — it must never be the email itself
 * (to avoid leaking PII to the platform authenticator). A deterministic
 * encoding of the email is sufficient for the mock: it is stable across
 * registrations for the same address, unique per address, and keeps the
 * browser's keychain from conflating credentials belonging to different users.
 */
function emailToUserHandle(email: string): string {
  return toBase64url(new TextEncoder().encode(email));
}

/**
 * Wrap a step shape in the standard {@link CreateFlow201} envelope.
 * All fixtures delegate to this helper so the session fields stay consistent.
 */
function wrap(
  input: StepFixtureInput,
  step: CreateFlow201Step,
  extras?: Partial<CreateFlow201>,
): CreateFlow201 {
  return {
    id: input.flowId,
    session_id: "sess_mock",
    session_token: input.sessionToken,
    step,
    ...extras,
  };
}

/**
 * `step.identifier` for a step that collects the password on its own: the
 * address captured earlier, or nothing when the step was reached without one
 * (an SSO flow that skipped the identifier step). Which steps carry it is the
 * caller's business — only the steps that collect a password ask:
 * {@link passwordStep}, {@link registerPasswordStep} and
 * {@link newPasswordStep}.
 */
function collectedIdentifier(input: StepFixtureInput): CreateFlow201Step["identifier"] | undefined {
  if (!input.capturedEmail) return undefined;
  return { value: input.capturedEmail, autocomplete: "username" };
}

/**
 * Identifier step — collects the email only, then hands off to
 * {@link passwordStep}.
 *
 * Mirrors the real default login flow
 * (`packages/config/defaults/default-login.json`, embedded into the server via
 * `configdefaults.DefaultLoginFlowDefinition()`): the credential is **not**
 * collected here. This step used to serve a combined email+password card, which
 * meant every consumer of this mock was exercising a screen the server never
 * emits; see this package's AGENTS.md.
 *
 * `register` is real: the default flow declares it as a navigate action whose
 * transition re-purposes to register (alongside the engine's `user_not_found`
 * fallback). "Forgot password?" lives on {@link passwordStep}, as in the
 * default. `default-conformance.spec.ts` keeps the actions equal to it.
 */
export function identifierStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
    name: "identifier",
    texts: { title_key: "identifier.title", description_key: "identifier.description" },
    fields: [
      {
        name: "email",
        type: "email",
        text_key: "identifier.field.email",
        autocomplete: "username",
        required: true,
      },
    ],
    actions: [
      { name: "submit", kind: "submit", text_key: "identifier.action.continue", primary: true },
      { name: "register", kind: "navigate", text_key: "identifier.action.register.link" },
    ],
    gates: {},
  });
}

/** Sign-up 2xl frame `6593:141741`, card `6593:141743`, stack `6593:141747`. */
export function registerStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
    name: "register",
    texts: { title_key: "register.title", description_key: "register.description" },
    fields: [
      {
        name: "email",
        type: "email",
        text_key: "register.field.email",
        autocomplete: "username",
        required: true,
      },
      {
        name: "given_name",
        type: "text",
        text_key: "register.field.givenName",
      },
      {
        name: "family_name",
        type: "text",
        text_key: "register.field.familyName",
      },
      {
        name: "date_of_birth",
        type: "date",
        text_key: "register.field.dateOfBirth",
      },
      {
        // Optional on purpose: the registration e2e/journey flows submit without
        // touching it, so a `required` select/checkbox would block the form. Its
        // enum values double as labels (the wire carries no per-option text).
        name: "country",
        type: "select",
        text_key: "register.field.country",
        validation: { enum: ["United States", "Germany", "Switzerland", "Austria"] },
      },
      {
        name: "terms",
        type: "checkbox",
        text_key: "register.field.terms",
      },
    ],
    actions: [
      { name: "submit", kind: "submit", text_key: "register.action.password", primary: true },
      { name: "sign_in", kind: "navigate", text_key: "register.action.sign_in.link" },
    ],
    gates: {},
  });
}

/**
 * The register step while a passkey registration that creates the account is
 * pending — what the engine renders after `passkey_register` on the
 * passkey-first preset's `register` step: the same step, carrying the
 * creation challenge `<zl-passkey ceremony="register">` runs. The registration
 * creates the user, so the step announces the sign-up gate its attestation
 * must solve; as on `register-password`, a GET prepares the puzzle.
 */
export function registerPasskeyStep(input: StepFixtureInput): CreateFlow201 {
  const base = registerStep(input);
  const userEmail = input.capturedEmail ?? "mock-user@example.com";
  return {
    ...base,
    step: {
      ...base.step,
      gates: { signup_pow: { kind: "captcha", provider: "zitadel_pow" } },
      challenge: {
        method: "passkey_register",
        challenge_id: "ch_mock_passkey_register",
        options: {
          challenge: "AAAAAAAAAAAAAAAAAAAAAA",
          rp: { name: "Mock RP", id: "localhost" },
          user: {
            id: emailToUserHandle(userEmail),
            name: userEmail,
            displayName: userEmail,
          },
          pubKeyCredParams: [
            { type: "public-key", alg: -7 },
            { type: "public-key", alg: -257 },
          ],
          timeout: 60000,
          attestation: "none",
          authenticatorSelection: { residentKey: "required", userVerification: "preferred" },
        },
      },
    },
  };
}

/**
 * Register-password step — second step in the two-step registration flow.
 * Collects the password after the user has entered their profile fields.
 *
 * Keyed by {@link PASSWORD_FIELD} for the same reason as {@link passwordStep}:
 * the real flow definition declares `x-auth-methods#password` here too, and the
 * server rejects the short name.
 */
export function registerPasswordStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
    name: "register-password",
    texts: {
      title_key: "register-password.title",
      description_key: "register-password.description",
    },
    fields: [
      {
        name: PASSWORD_FIELD,
        type: "password",
        text_key: "register-password.field.password",
        autocomplete: "new-password",
        required: true,
        // A project without a password policy: no minimum, the server's cap
        // as the maximum (ADR 066).
        validation: { max_length: 64 },
      },
    ],
    identifier: collectedIdentifier(input),
    actions: [
      {
        name: "submit",
        kind: "submit",
        text_key: "register-password.action.submit",
        primary: true,
      },
      { name: "back", kind: "back", text_key: "action.back" },
    ],
    // Runtime gate: injected by the server for create_user, absent from the flow definition.
    gates: { signup_pow: { kind: "captcha", provider: "zitadel_pow" } },
  });
}

/**
 * Password step — the second half of the split sign-in, reached from
 * {@link identifierStep} and where invalid credentials surface.
 *
 * The field name is the schema pointer `x-auth-methods#password`, exactly as the
 * real server emits it (`packages/config/defaults/default-login.json`). This is
 * load-bearing, not cosmetic: the server rejects a submit keyed on plain
 * `password` with `req.invalid`, so a mock that used the short name let the
 * orchestrator submit a key the real backend refuses without any test noticing.
 *
 * The real engine also injects a `back` action here (ADR 022), which the flow
 * definition itself does not list.
 */
export function passwordStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
    name: "password",
    texts: { title_key: "password.title", description_key: "password.description" },
    fields: [
      {
        name: PASSWORD_FIELD,
        type: "password",
        text_key: "password.field.password",
        autocomplete: "current-password",
        required: true,
      },
    ],
    identifier: collectedIdentifier(input),
    actions: [
      { name: "submit", kind: "submit", text_key: "password.action.signin", primary: true },
      // Rendered as the "Forgot password?" link on the password field.
      { name: "recover", kind: "navigate", text_key: "action.forgot_password" },
      { name: "back", kind: "back", text_key: "action.back" },
    ],
    gates: {},
  });
}

/**
 * What the engine puts beside a code it mailed (`codeOptions` in
 * `internal/service/flow_auth_attempt.go`): six digits, valid ten minutes, a
 * new one after thirty seconds.
 */
const EMAIL_CODE_OPTIONS = { digits: 6, expires_in: 600, resend_after: 30 };

/**
 * Sign-up's email verification, the step after `register-password` in the
 * default flow. The user exists already, so the engine mails the code as the
 * flow enters the step and the step carries its challenge from the start.
 * Creating the user cleared the back stack, so no `back` here.
 */
export function verifyStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
    name: "verify",
    texts: { title_key: "verify.title", description_key: "verify.description" },
    fields: [],
    actions: [
      { name: "verify", kind: "email_code", text_key: "verify.action.verify", primary: true },
    ],
    challenge: {
      method: "email_code",
      challenge_id: "ch_mock_verify",
      options: EMAIL_CODE_OPTIONS,
    },
    gates: {},
  });
}

/**
 * The recovery flow's first step, reached from "Forgot password?" on
 * {@link passwordStep}. It collects the address; once `send` names one the
 * step comes back carrying the code challenge (`codeSent`), the same whether
 * or not the address has an account.
 */
export function forgotStep(input: StepFixtureInput, codeSent = false): CreateFlow201 {
  return wrap(input, {
    name: "forgot",
    texts: { title_key: "forgot.title", description_key: "forgot.description" },
    fields: [
      {
        name: "email",
        type: "email",
        text_key: "forgot.field.email",
        autocomplete: "username",
        required: true,
        ...(codeSent && input.capturedEmail ? { value: input.capturedEmail } : {}),
      },
    ],
    actions: [
      { name: "send", kind: "email_code", text_key: "forgot.action.send", primary: true },
      { name: "sign_in", kind: "navigate", text_key: "forgot.action.sign_in.link" },
      { name: "back", kind: "back", text_key: "action.back" },
    ],
    ...(codeSent
      ? {
          challenge: {
            method: "email_code",
            challenge_id: "ch_mock_forgot",
            options: EMAIL_CODE_OPTIONS,
          },
        }
      : {}),
    gates: {},
  });
}

/**
 * A recovering user with an authenticator app proves it too before choosing
 * a new password: the engine's implicit `totp_required` outcome after the
 * mailed code.
 */
export function totpStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
    name: "totp",
    texts: { title_key: "totp.title", description_key: "totp.description" },
    fields: [],
    actions: [
      { name: "check", kind: "totp", text_key: "totp.action.check", primary: true },
      { name: "back", kind: "back", text_key: "action.back" },
    ],
    challenge: { method: "totp", challenge_id: "ch_mock_totp", options: { digits: 6 } },
    gates: {},
  });
}

/**
 * The recovery flow's last step: the new password, whose submit sets it
 * (`on_success: set_password`) and signs the user in.
 */
export function newPasswordStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
    name: "new_password",
    texts: { title_key: "new_password.title", description_key: "new_password.description" },
    fields: [
      {
        name: PASSWORD_FIELD,
        type: "password",
        text_key: "new_password.field.password",
        autocomplete: "new-password",
        required: true,
        validation: { max_length: 64 },
      },
    ],
    identifier: collectedIdentifier(input),
    actions: [
      { name: "submit", kind: "submit", text_key: "new_password.action.submit", primary: true },
      { name: "back", kind: "back", text_key: "action.back" },
    ],
    gates: {},
  });
}

/**
 * Passkey enrolment upsell — prompts the user to set up a passkey after a
 * successful credential sign-in. Figma `6594:630`.
 */
export function passkeyUpsellStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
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
  });
}

/**
 * Passkey setup step — returned after the user clicks "Set up passkey" on the
 * upsell screen. Contains a mock `challenge` with WebAuthn registration
 * options so `<zl-passkey ceremony="register">` can trigger
 * `navigator.credentials.create()`. Follows the two-submit model from ADR 013.
 */
export function passkeySetupStep(input: StepFixtureInput): CreateFlow201 {
  const userEmail = input.capturedEmail ?? "mock-user@example.com";
  return wrap(input, {
    name: "passkey-setup",
    texts: { title_key: "passkey-upsell.title" },
    fields: [],
    actions: [{ name: "submit", kind: "submit", text_key: "submit.continue", primary: true }],
    gates: {},
    challenge: {
      method: "passkey",
      challenge_id: "ch_mock_passkey_setup",
      options: {
        ceremony: "register",
        challenge: "AAAAAAAAAAAAAAAAAAAAAA",
        rp: { name: "Mock RP", id: "localhost" },
        user: {
          id: emailToUserHandle(userEmail),
          name: userEmail,
          displayName: userEmail,
        },
        pubKeyCredParams: [
          { type: "public-key", alg: -7 },
          { type: "public-key", alg: -257 },
        ],
        timeout: 60000,
        attestation: "none",
        authenticatorSelection: {
          authenticatorAttachment: "platform",
          residentKey: "preferred",
          userVerification: "preferred",
        },
      },
    },
  });
}

/**
 * Passkey login step — returned when the user clicks "Sign in with passkey"
 * on the identifier screen. Contains a mock `challenge` with WebAuthn
 * authentication options so `<zl-passkey ceremony="authenticate">` can
 * trigger `navigator.credentials.get()`. The browser prompts for an
 * existing credential (Touch ID / Windows Hello / security key).
 *
 * When `input.registeredCredentials` is non-empty, `allowCredentials` is
 * populated so the browser targets exactly the enrolled authenticator. An
 * empty list omits the field, triggering discoverable-credential mode.
 */
export function passkeyLoginStep(input: StepFixtureInput): CreateFlow201 {
  const allowCredentials = (input.registeredCredentials ?? []).map((c) => ({
    type: "public-key",
    id: c.credentialId,
    transports: c.transports,
  }));

  return wrap(input, {
    name: "passkey-login",
    texts: { title_key: "passkey-login.title" },
    fields: [],
    actions: [
      { name: "submit", kind: "submit", text_key: "submit.continue", primary: true },
      { name: "cancel", kind: "navigate", text_key: "action.cancel" },
    ],
    gates: {},
    challenge: {
      method: "passkey",
      challenge_id: "ch_mock_passkey_login",
      options: {
        ceremony: "authenticate",
        challenge: "BBBBBBBBBBBBBBBBBBBBBB",
        rpId: "localhost",
        timeout: 60000,
        userVerification: "preferred",
        ...(allowCredentials.length > 0 ? { allowCredentials } : {}),
      },
    },
  });
}

/**
 * SSO redirect step — tells the orchestrator to navigate to the identity
 * provider's authorisation endpoint.
 *
 * `redirectUrl` is optional so callers can supply a provider-specific URL in
 * future; today `handlers.ts` does not pass one, so the hardcoded mock URL is
 * always used.
 *
 * TODO: thread `ssoProviderId` from the machine context through to a computed
 * redirect URL so each provider gets a distinct mock destination.
 */
export function ssoRedirectStep(input: StepFixtureInput & { redirectUrl?: string }): CreateFlow201 {
  return wrap(input, {
    name: "sso-redirect",
    texts: { title_key: "sso.redirect.title" },
    fields: [],
    actions: [],
    gates: {},
    redirect_url: input.redirectUrl ?? "https://idp.mock.invalid/authorize",
  });
}

/**
 * A new external identity, collecting what the provider did not supply.
 *
 * The provider returns an email, so the field this asks for is the name the
 * schema wants and Google's claim does not always carry. Its submit is the
 * flow's `create_user_with_sso`; `sign_in` goes back rather than registering.
 */
export function registerSsoStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
    name: "register-sso",
    texts: { title_key: "register-sso.title", description_key: "register-sso.description" },
    fields: [
      { name: "given_name", type: "text", text_key: "register.field.givenName", required: true },
      { name: "family_name", type: "text", text_key: "register.field.familyName", required: true },
    ],
    actions: [
      { name: "submit", kind: "submit", text_key: "register-sso.action.submit", primary: true },
      { name: "sign_in", kind: "navigate", text_key: "register.action.sign_in.link" },
    ],
    gates: {},
  });
}

/**
 * The provider's email already has an account here.
 *
 * It offers the methods that prove the user owns that account rather than
 * minting a second one for the same email. The password field and the passkey
 * action are both present in the mock: the real step offers only what the
 * schema enables, which is the tenant's schema to decide and not something the
 * fixture can know.
 *
 * The mock does not model the step's error and back behaviour: the real step
 * re-renders with `error.invalid_credentials` for a wrong password and
 * `error.sign_in_first` when no account is bound, and the engine injects a
 * `back` action when the step has a predecessor. The mock's machine signs in
 * on every password submit, and a `back` submit falls through to `done` too.
 */
export function ssoConflictStep(input: StepFixtureInput): CreateFlow201 {
  return wrap(input, {
    name: "sso-conflict",
    texts: { title_key: "sso-conflict.title", description_key: "sso-conflict.description" },
    fields: [
      {
        name: PASSWORD_FIELD,
        type: "password",
        text_key: "sso-conflict.field.password",
        autocomplete: "current-password",
        required: true,
      },
    ],
    actions: [
      { name: "submit", kind: "submit", text_key: "sso-conflict.action.submit", primary: true },
      { name: "passkey", kind: "passkey", text_key: "sso-conflict.action.passkey" },
      { name: "sign_in", kind: "navigate", text_key: "sso-conflict.action.sign_in" },
    ],
    gates: {},
  });
}

/**
 * Signed-in confirmation step — includes a short-lived handoff token the
 * client exchanges for a session cookie via `POST /sessions/exchange`.
 *
 * `handoff_token_expires_at` is set to 60 seconds from the time this function
 * is called, matching the `exp` claim inside the JWT. Tests that assert on
 * this value should treat it as approximate rather than exact.
 *
 * The `sub` claim falls back to `"mock-user@example.com"` when `capturedEmail`
 * is absent or an empty string. The `||` operator (rather than `??`) is
 * intentional: an empty-string email is not a valid JWT subject, so it should
 * also fall back to the placeholder.
 */
export async function doneStep(input: StepFixtureInput): Promise<CreateFlow201> {
  const { iss, capturedEmail } = input;
  return wrap(
    input,
    {
      name: "done",
      texts: { title_key: "complete.title" },
      complete: "show",
      fields: [],
      actions: [
        { name: "continue", kind: "navigate", text_key: "signed-in.continue", primary: true },
        { name: "logout", kind: "navigate", text_key: "signed-in.logout" },
      ],
      gates: {},
    },
    {
      handoff_token: await signHandoffToken({
        sub: capturedEmail || "mock-user@example.com",
        iss,
      }),
      handoff_token_expires_at: new Date(Date.now() + 60_000).toISOString(),
    },
  );
}

/**
 * An OAuth authorization request the mock answers. The real one is created by
 * the authorization endpoint, which the mock does not serve, so a test opens
 * it with `openAuthRequest(...)` and starts the flow with its `id` as
 * `auth_request_id`.
 */
export type MockAuthRequest = {
  /** The handle `POST /flows` takes as `auth_request_id`. */
  id: string;
  client: {
    client_id: string;
    /** The project's application the client belongs to. */
    application_id?: string;
    name: string;
    /** The project's own client, which is asked no consent. */
    first_party?: boolean;
    /**
     * For a client nobody registered: the host that serves the metadata
     * document it is known by. Such a client is public, so an answer to a
     * loopback address is one any program on the device could take.
     */
    document_host?: string;
  };
  /** The client's redirect URI, where its answer goes. */
  redirect_uri: string;
  /** The request's `state`, which the answer carries back. */
  state?: string;
  /** The API the client asks a token for (RFC 8707). */
  resource?: string;
  /** The scopes the client asks for, in the request's order. */
  scopes?: readonly string[];
};

/**
 * The client a response of a flow that answers `request` names, as the
 * server reads it at admission (`FlowResponse.client`).
 */
export function flowClient(request: MockAuthRequest): CreateFlow201Client {
  return {
    client_id: request.client.client_id,
    ...(request.client.application_id ? { application_id: request.client.application_id } : {}),
    name: request.client.name,
    redirect_host: new URL(request.redirect_uri).host,
    ...(request.client.document_host ? { document_host: request.client.document_host } : {}),
    first_party: request.client.first_party === true,
  };
}

/** The authorization code every accepted mock request is answered with. */
export const MOCK_AUTHORIZATION_CODE = "mock-authorization-code";

/**
 * The `consent` step, as the engine renders it (`consentStep` in
 * `internal/flowengine/auth_request.go`): no fields, two submits, and what
 * the visitor is asked to allow. No flow definition holds it; the engine
 * puts it before its answer to a client that is not the project's own.
 */
export function consentStep(input: StepFixtureInput, request: MockAuthRequest): CreateFlow201 {
  return wrap(input, {
    name: "consent",
    texts: { title_key: "consent.title", description_key: "consent.description" },
    fields: [],
    actions: [
      { name: "accept", kind: "submit", text_key: "consent.action.accept", primary: true },
      { name: "deny", kind: "submit", text_key: "consent.action.deny" },
    ],
    gates: {},
    consent: {
      client: {
        client_id: request.client.client_id,
        name: request.client.name,
        redirect_host: new URL(request.redirect_uri).host,
        ...(request.client.document_host
          ? {
              document_host: request.client.document_host,
              ...(answersOnThisDevice(request.redirect_uri) ? { loopback: true } : {}),
            }
          : {}),
      },
      ...(request.resource ? { resource: request.resource } : {}),
      scopes: (request.scopes ?? []).map(consentScopeItem),
    },
  });
}

/** Whether a redirect URI is on a loopback address, as `domain.IsLoopbackOrigin` reads one. */
function answersOnThisDevice(redirectUri: string): boolean {
  const { hostname } = new URL(redirectUri);
  return (
    hostname === "localhost" ||
    hostname.endsWith(".localhost") ||
    hostname.startsWith("127.") ||
    hostname === "[::1]"
  );
}

/**
 * The terminal step of a flow that answers an authorization request: a
 * redirect to the client, whatever the flow's own terminal step says. An
 * accepted request carries the code and the handoff, which the client page
 * exchanges before it leaves; a refused one carries `access_denied` and no
 * handoff, since nobody is signed in to let a client in they said no to.
 */
export async function answeredStep(
  input: StepFixtureInput,
  request: MockAuthRequest,
  denied: boolean,
): Promise<CreateFlow201> {
  const { handoff_token, handoff_token_expires_at, ...done } = await doneStep(input);
  const target = new URL(request.redirect_uri);
  if (denied) {
    target.searchParams.set("error", "access_denied");
  } else {
    target.searchParams.set("code", MOCK_AUTHORIZATION_CODE);
  }
  if (request.state) {
    target.searchParams.set("state", request.state);
  }
  target.searchParams.set("iss", input.iss);
  return {
    ...done,
    step: { ...done.step, complete: "redirect" },
    redirect_uri: target.toString(),
    ...(denied ? {} : { handoff_token, handoff_token_expires_at }),
  };
}
