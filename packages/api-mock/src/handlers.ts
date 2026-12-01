import { signupGate, validSignupProof } from "./fixtures/signup-pow.js";
/**
 * MSW handler factory for the mock Flow API.
 *
 * Drives an xstate `flowMachine` actor. `POST /flows` resets the actor and
 * starts a new walk; `POST /flows/{flow_id}/submit` advances the actor and returns
 * the matching step fixture; `GET /flows/{flow_id}` re-renders the current step;
 * `GET /__nextgen/idp/callback` (and `/idp/callback`) is the provider's return.
 *
 * Branding is applied by `withBranding` (overlay set via `applyBranding`).
 * Request bodies are captured for assertions via the `getCaptured` method
 * returned by `setupMockHandlers()`.
 *
 * Each call to `setupMockHandlers()` creates an isolated closure — `actor`,
 * `captured`, and `iss` are local to that invocation, and callers own their own
 * `reset` and `getCaptured` references. The overlays are not: branding, SSO
 * providers, the passkey offer, a seeded session and the terminal resume are
 * module-level and shared by every handle in the process, which is why the
 * vitest harness clears all five before each test.
 */
import type {
  CreateFlow201,
  CreateFlow201StepPurpose,
  CreateFlow400,
  CreateFlowBody,
  CreateFlowBodyPurpose,
  ExchangeHandoff200,
  ExchangeHandoffBody,
  GetFlowStep409,
  GetMySession200,
  SubmitFlowStep409,
  SubmitFlowStepBody,
} from "@zitadel/api/generated/model";
import { http, HttpResponse, type RequestHandler } from "msw";

import { withBranding } from "./branding.js";
import { withPasskey } from "./passkey.js";
import {
  parseRedirectTarget,
  RedirectTargetError,
  type RedirectTarget,
} from "./redirect-target.js";
import { withSsoProviders } from "./sso-providers.js";
import {
  doneStep,
  identifierStep,
  passkeyLoginStep,
  passkeySetupStep,
  passkeyUpsellStep,
  passwordStep,
  recoverStep,
  registerPasskeyStep,
  registerPasswordStep,
  registerStep,
  registerSsoStep,
  ssoConflictStep,
  ssoRedirectStep,
} from "./fixtures/login.js";
import {
  startFlowActor,
  type FlowActor,
  type FlowStepName,
  type SsoOutcome,
} from "./flow-machine.js";
import { SsoIdentityStore } from "./lib/sso-identities.js";
import { AuthnStore, type PasskeyProof } from "./lib/authn/index.js";
import { clearSession, currentSession } from "./session.js";
import { clearTerminalResume, resumesTerminal } from "./resumed-flow.js";

export type CapturedRequest =
  | { kind: "createFlow"; body: CreateFlowBody; authorization?: string }
  | { kind: "submitFlowStep"; flowId: string; body: SubmitFlowStepBody }
  | { kind: "getFlowStep"; flowId: string }
  | { kind: "exchangeHandoff"; body: ExchangeHandoffBody; projectId?: string }
  | { kind: "getMySession"; projectId?: string; credentials: RequestCredentials }
  | { kind: "getMySessionCsrfToken"; projectId?: string; credentials: RequestCredentials }
  | {
      kind: "revokeMySession";
      projectId?: string;
      credentials: RequestCredentials;
      csrfToken?: string;
    };

/** The flow operations a test can answer with a step body of its own. */
export type FlowOperation = "createFlow" | "submitFlowStep" | "getFlowStep";

/** The operations a test can hold, fail or disconnect; each is the `kind` it is captured as. */
export type MockOperation = FlowOperation | "exchangeHandoff" | "getMySession" | "revokeMySession";

/**
 * The error payload the API answers a failed request with. Every error model the spec declares
 * (`CreateFlow400`, `SubmitFlowStep409`, `GetFlowStep409`, …) has this one shape.
 */
export type ErrorEnvelope = CreateFlow400 | SubmitFlowStep409 | GetFlowStep409;

/** An answer a test queued for one request, in place of the one the mock would give. */
type QueuedAnswer =
  | { kind: "body"; body: CreateFlow201; status: number }
  | { kind: "error"; status: number; envelope: ErrorEnvelope }
  | { kind: "network" };

/** The status each flow operation answers a step body with on the server. */
const SUCCESS_STATUS: Record<FlowOperation, number> = {
  createFlow: 201,
  submitFlowStep: 200,
  getFlowStep: 200,
};

export type MockHandle = {
  handlers: RequestHandler[];
  /** Reset the actor to idle and clear captured requests. */
  reset: () => void;
  /** Return captured request bodies for test assertions. */
  getCaptured: () => readonly CapturedRequest[];
  /**
   * Answer the next request of `operation` with exactly `body`, untouched by branding or any other
   * overlay, and without moving the flow; the request is still captured. Calls queue, so a test
   * can line up a sequence. `status` defaults to the operation's success status.
   */
  serveNext: (operation: FlowOperation, body: CreateFlow201, status?: number) => void;
  /** Answer the next request of `operation` with `status` and the error `envelope`; calls queue. */
  failNext: (operation: MockOperation, status: number, envelope: ErrorEnvelope) => void;
  /** Answer the next request of `operation` with a network error; calls queue. */
  disconnectNext: (operation: MockOperation) => void;
  /** Hold the next captured request of `operation` until `released` settles; calls queue. */
  delayNext: (operation: MockOperation, released: Promise<void>) => void;
  /** Reject one submit with a step error, without advancing the flow. */
  rejectNextSubmit: (errorKey: string) => void;
  /** Hold one captured submit until the test releases it; `delayNext("submitFlowStep", …)`. */
  delayNextSubmitUntil: (released: Promise<void>) => void;
  /** Fail one exchange with a 503 error envelope; a `failNext("exchangeHandoff", …)`. */
  failNextExchange: () => void;
  /** Hold one `GET /sessions/me` until the test releases it; `delayNext("getMySession", …)`. */
  delayNextSessionReadUntil: (released: Promise<void>) => void;
  /** Fail one `GET /sessions/me` with a 503; a `failNext("getMySession", …)`. */
  failNextSessionRead: () => void;
  /** Fail one `DELETE /sessions/me` with a 503, leaving the session; a `failNext("revokeMySession", …)`. */
  failNextSignOut: () => void;
  /**
   * Answer `GET /sessions/me` as a server that predates its `project_id` parameter: with the
   * seeded session whatever project the read names, until `reset()`.
   */
  ignoreProjectOnSessionRead: () => void;
  /**
   * Pre-register a WebAuthn credential so that a subsequent passkey-login
   * submission succeeds without going through the full register flow.
   * Useful in component tests that exercise the orchestrator's auto-submit
   * behaviour without needing a full registration ceremony first.
   */
  registerCredential: (userHandle: string, credentialId: string) => void;
  /**
   * Put the flow where an identity provider's callback leaves it, and return
   * the handle to resume it with.
   *
   * The browser's half of the round trip cannot happen in-process: choosing a
   * provider navigates the whole page to the authorization endpoint, and it is
   * the provider's return to the callback that advances the flow. This stands
   * in for that leg: it sends the same `sso` submission the client does, then
   * drives the same transition the callback route does, so a caller that
   * cannot leave the page — a Storybook story, a component test — can still
   * reach `register-sso` and `sso-conflict`.
   *
   * Which one it lands on follows from the email, exactly as it does over the
   * wire: an address this provider has already signed up signs straight in, an
   * address that has an account here but no link is the collision, and anything
   * else is a new identity. With `error`, the provider's OAuth error code, the
   * flow goes back to the step the provider was chosen on, carrying
   * `error.sso_cancelled` for `access_denied` and `error.sso_failed` otherwise.
   */
  returnFromProvider: (input: {
    provider: string;
    email: string;
    purpose?: CreateFlowBodyPurpose;
    error?: string;
  }) => string;
};

const FLOW_ID = "flow_mock";

/** The purpose a step of the default flow serves, where the step decides it. */
const STEP_PURPOSES: Partial<Record<FlowStepName, CreateFlow201StepPurpose>> = {
  identifier: "login",
  password: "login",
  "passkey-login": "login",
  "sso-conflict": "login",
  register: "register",
  "register-password": "register",
  "register-sso": "register",
  recover: "recovery",
};

/**
 * The engine's one answer to a callback it cannot place (`idp_callback.go`):
 * without a pending sign-in there is no return target to send the browser to.
 */
const IDP_CALLBACK_ERROR_PAGE = `<!doctype html>
<html>
<head><meta charset="utf-8"><title>Sign-in failed</title></head>
<body><p>The sign-in could not be completed. Return to the application and try again.</p></body>
</html>
`;

/**
 * Why an sso submission's `return_target` is refused, or null when it is not.
 *
 * The engine (`internal/api/flow.go`) first parses the target with
 * `httputil.ParseRedirectTarget`, ported as `parseRedirectTarget`, then binds it
 * to the request origin: the `Origin` header, else the request's own host. The
 * callback redirects to this value, so a target the server would refuse would
 * make it an open redirect, and a client that sends one must fail here as it
 * would against the server. The accepted target is the one stored, as on the
 * engine.
 */
function returnTargetRefusal(
  request: Request,
  rawTarget: string,
): { refusal: string } | { target: string } {
  let parsed: RedirectTarget;
  try {
    parsed = parseRedirectTarget(rawTarget);
  } catch (error) {
    if (error instanceof RedirectTargetError) {
      return { refusal: `return_target ${JSON.stringify(rawTarget)} is ${error.message}` };
    }
    throw error;
  }
  const origin = request.headers.get("origin") ?? new URL(request.url).origin;
  if (parsed.origin.toLowerCase() !== origin.toLowerCase()) {
    return {
      refusal: `return_target ${JSON.stringify(rawTarget)} is not on the request origin ${JSON.stringify(origin)}`,
    };
  }
  return { target: parsed.href };
}

/**
 * Why a create-flow `redirect_uri` is refused, or null when it is not.
 *
 * The engine (`internal/api/flow.go`) refuses it next to `auth_request_id`,
 * whose authorization request already carries the client's registered redirect
 * URI, and without an `Origin` header. It takes the origin as the header's
 * scheme and authority as written, a default port included, as the engine
 * does, and resolves a path such as `/dashboard` against it, parses the result with `httputil.ParseRedirectTarget`,
 * ported as `parseRedirectTarget`, and binds it to the origin. A client that
 * sends a target the server would refuse must fail here as it would there.
 *
 * @param request - The create-flow request, whose `Origin` header the target
 *   is bound to.
 * @param body - The create-flow body carrying `redirect_uri`.
 * @returns The refusal message, or null when the target is accepted or absent.
 */
function redirectUriRefusal(request: Request, body: CreateFlowBody): string | null {
  const rawTarget = body.redirect_uri;
  if (rawTarget === undefined || rawTarget === null) {
    return null;
  }
  if (body.auth_request_id !== undefined && body.auth_request_id !== null) {
    return "redirect_uri cannot be sent with auth_request_id";
  }
  // Read as written, not through `new URL(...).origin`, which drops a default
  // port the engine keeps: `https://app.test:443` is not `https://app.test`.
  const origin = /^([a-z][a-z0-9+.-]*):\/\/([^/?#]+)/i.exec(request.headers.get("origin") ?? "");
  const scheme = origin?.[1];
  const authority = origin?.[2];
  if (scheme === undefined || authority === undefined) {
    return "redirect_uri needs a request origin";
  }
  const requestOrigin = `${scheme.toLowerCase()}://${authority}`;
  // A path is a page on the request origin. "//host" names a host, not a
  // path, so it stays as written and the parser refuses it.
  const target =
    rawTarget.startsWith("/") && !rawTarget.startsWith("//")
      ? requestOrigin + rawTarget
      : rawTarget;
  let parsed: RedirectTarget;
  try {
    parsed = parseRedirectTarget(target);
  } catch (error) {
    if (error instanceof RedirectTargetError) {
      return `redirect_uri ${JSON.stringify(rawTarget)} is ${error.message}`;
    }
    throw error;
  }
  if (parsed.origin.toLowerCase() !== requestOrigin.toLowerCase()) {
    return `redirect_uri ${JSON.stringify(rawTarget)} is not on the request origin ${JSON.stringify(requestOrigin)}`;
  }
  return null;
}

/**
 * The spec's project-id pattern, written out. This file runs in the browser
 * (Storybook, the docs' live examples), and importing it from orval's zod
 * module would build every schema there, whose `new Function` probe a strict
 * CSP reports as an eval. Keep validators out of the handlers' import graph.
 */
const PROJECT_ID = /^[a-zA-Z0-9_-]+$/;

/**
 * The session an in-process exchange answers with: active, with the verified
 * factor a completed sign-in leaves, and ids in the spec's patterns. The
 * project is the one the request names, when it is a valid project id.
 */
function exchangedSession(projectId: string | undefined): ExchangeHandoff200 {
  const created = new Date();
  const expires = new Date(created.getTime() + 3600 * 1000);
  return {
    session: {
      session_id: "sess_mock",
      project_id: projectId && PROJECT_ID.test(projectId) ? projectId : "proj_mock",
      state: "active",
      user_id: "user_mock",
      factors: [{ method: "password", verified_at: created.toISOString() }],
      assurance_levels: [],
      created_at: created.toISOString(),
      expires_at: expires.toISOString(),
    },
    session_token: "mock-session-token",
  };
}

/** How a mock set up by {@link setupMockHandlers} behaves. */
export type MockHandlerOptions = {
  /** Issuer URL embedded in the handoff token. */
  iss?: string;
  /**
   * Emails that already have an account (case-insensitive). Passing a list,
   * even an empty one, routes typed emails as the default flow does: an
   * unknown one signing in moves to sign-up, a known one signing up moves to
   * sign-in, and a sign-up the mock completes joins the list until `reset()`.
   * The `exists@example.com` registration error gives way to that switch.
   * Omit it to keep every typed email on the happy path.
   */
  accounts?: readonly string[];
};

/**
 * Build the MSW handlers. Each call creates an independent closure (actor,
 * captured log, iss) so parallel test suites never share state. Callers
 * should hold onto the returned `reset` and `getCaptured` references instead
 * of going through a shared module-level pointer.
 *
 * @param options.iss - Issuer URL embedded in the handoff token (default:
 *   `"http://localhost:4000"`). Pass the server's own origin so that
 *   `verifyHandoffToken` can enforce issuer consistency.
 */
export function setupMockHandlers(options: MockHandlerOptions = {}): MockHandle {
  const iss = options.iss ?? "http://localhost:8080";
  const routesByAccount = options.accounts !== undefined;
  let actor: FlowActor = startFlowActor();
  let captured: CapturedRequest[] = [];
  let submitError: string | undefined;
  let sessionReadIgnoresProject = false;
  // What a test queued for the next requests of each operation, in the order it queued them.
  let answers = new Map<MockOperation, QueuedAnswer[]>();
  let holds = new Map<MockOperation, Promise<void>[]>();
  // Typed emails and the provider's return ask the same store, so an account
  // is one whichever way the visitor arrives.
  const authn = new AuthnStore(options.accounts);
  // Which emails this mock has already seen arrive through a provider. The
  // engine keys links on the provider's subject; see SsoIdentityStore for why
  // the mock keys on email.
  const ssoIdentities = new SsoIdentityStore();
  // Where the callback sends the browser back to, recorded by the `sso`
  // submission as the engine records it on the state row. Only read while the
  // flow waits in `sso-redirect`, which every HTTP path enters through that
  // submission, so it is never stale when read.
  let returnTarget: string | null = null;
  // A failed provider return parks its key here, and the next render of the
  // originating step shows it once, as the engine's replay guard does.
  let pendingStepError: string | null = null;

  /**
   * Which branch the provider's return takes.
   *
   * A link this provider has seen signs the user straight in. An email that
   * already has an account here, but no link, is the collision: the account
   * exists and the provider must not silently mint a second one. Anything else
   * is a new external identity.
   */
  function resolveSsoOutcome(slug: string | null, email: string | undefined): SsoOutcome {
    if (!slug || !email) {
      return "sso_user_not_found";
    }
    if (ssoIdentities.isLinked(slug, email)) {
      return "sso_authenticated";
    }
    return authn.hasAccount(email) ? "user_already_exists" : "sso_user_not_found";
  }

  /**
   * The engine's email lookup on a typed submit or a passkey sign-up, when the
   * caller opted in: it moves the flow to the other purpose only when the
   * email says the visitor picked the wrong one.
   */
  function accountOutcome(
    before: FlowStepName | "idle",
    action: string,
    email: string | undefined,
  ): "user_not_found" | "user_already_exists" | undefined {
    if (!routesByAccount || !email) return undefined;
    const known = authn.hasAccount(email);
    if (action === "submit" && before === "identifier" && !known) return "user_not_found";
    const signsUp = action === "submit" || action === "passkey_register";
    if (signsUp && before === "register" && known) return "user_already_exists";
    return undefined;
  }

  function reset(): void {
    actor = startFlowActor();
    pendingStepError = null;
    captured = [];
    submitError = undefined;
    sessionReadIgnoresProject = false;
    answers = new Map();
    holds = new Map();
    authn.clear();
    // Links too: a caller asking for a clean mock must not inherit an email
    // that a previous test signed up through a provider, which would turn the
    // next first-time sign-in into a straight sign-in.
    ssoIdentities.clear();
    clearSession();
    clearTerminalResume();
  }

  /** A new walk; a step error parked on the previous one does not carry over. */
  function startFlow(purpose: CreateFlowBodyPurpose): void {
    actor = startFlowActor();
    pendingStepError = null;
    actor.send({ type: "START", purpose });
  }

  function registerCredential(userHandle: string, credentialId: string): void {
    authn.register(userHandle, credentialId);
  }

  /**
   * The provider's return, as the engine's callback processes it
   * (`flow_sso_callback.go`). An OAuth error response is stored as a step
   * error, `error.sso_cancelled` for `access_denied` (the person said no) and
   * `error.sso_failed` for anything else, and the flow goes back to the step
   * the provider was chosen on. Otherwise the identity decides the branch.
   *
   * Registering through a provider is what creates the link, and the submit
   * handler records it on the `register-sso` submit rather than here, so a
   * caller returning twice with the same email gets a new identity both times,
   * which is what not having finished the registration means.
   */
  function completeProviderReturn(input: { email?: string; error?: string | null }): void {
    if (input.error) {
      pendingStepError =
        input.error === "access_denied" ? "error.sso_cancelled" : "error.sso_failed";
      actor.send({ type: "PROVIDER_RETURN", fields: {}, outcome: "error" });
      return;
    }
    const { context } = actor.getSnapshot();
    const email = input.email ?? context.capturedFields.email;
    actor.send({
      type: "PROVIDER_RETURN",
      fields: email ? { email } : {},
      outcome: resolveSsoOutcome(context.ssoProviderId, email),
    });
  }

  function returnFromProvider(input: {
    provider: string;
    email: string;
    purpose?: CreateFlowBodyPurpose;
    error?: string;
  }): string {
    startFlow(input.purpose ?? "login");
    actor.send({
      type: "SUBMIT",
      action: "sso",
      fields: {},
      sso_provider_id: input.provider,
    });
    completeProviderReturn({ email: input.email, error: input.error });
    return FLOW_ID;
  }

  /**
   * `GET /__nextgen/idp/callback`, the route the provider redirects to.
   *
   * The engine reads `state`, `code` and the OAuth error response from the
   * query; the mock has a single flow, so it needs no state. A mock provider
   * has no `id_token` either, so an `email` query parameter stands in for its
   * email claim, falling back to the address the flow already captured.
   * Either way the browser goes back with `303` to the `return_target` of the
   * `sso` submission, where `GET /flows/{flow_id}` shows the result.
   */
  function idpCallback({ request }: { request: Request }): Response {
    const noStore = { "Cache-Control": "private, no-store" };
    const target = returnTarget;
    // Every return leaves `sso-redirect`, so a replay lands here too, as an
    // unknown or consumed state does on the engine.
    if (actor.getSnapshot().value !== "sso-redirect" || !target) {
      return new HttpResponse(IDP_CALLBACK_ERROR_PAGE, {
        status: 400,
        headers: { ...noStore, "Content-Type": "text/html; charset=utf-8" },
      });
    }
    const query = new URL(request.url).searchParams;
    const error = query.get("error");
    completeProviderReturn({
      email: query.get("email") ?? undefined,
      // A return with neither a code nor an error is a failed callback in the
      // engine, not a sign-in.
      error: error ?? (query.get("code") ? null : "invalid_request"),
    });
    return new HttpResponse(null, { status: 303, headers: { ...noStore, Location: target } });
  }

  function getCaptured(): readonly CapturedRequest[] {
    return captured;
  }

  /**
   * Queues an answer or a hold for the next request of an operation.
   *
   * @param queues - The answers or the holds, keyed by operation.
   * @param operation - The operation whose next request it applies to.
   * @param entry - What to queue.
   */
  function enqueue<T>(queues: Map<MockOperation, T[]>, operation: MockOperation, entry: T): void {
    const queue = queues.get(operation) ?? [];
    queue.push(entry);
    queues.set(operation, queue);
  }

  /**
   * Takes what a test queued for this request of `operation`, synchronously, so a request that
   * arrives while this one is held does not take it too.
   *
   * @param operation - The operation of the request being answered.
   * @returns The hold to wait on and the answer to give, each when one was queued.
   */
  function takeQueued(operation: MockOperation): {
    hold?: Promise<void>;
    answer?: QueuedAnswer;
  } {
    return { hold: holds.get(operation)?.shift(), answer: answers.get(operation)?.shift() };
  }

  /**
   * The response for an answer a test queued.
   *
   * @param answer - The queued answer.
   * @param headers - Headers the operation always answers with.
   * @returns The response to send.
   */
  function respond(answer: QueuedAnswer, headers?: Record<string, string>): Response {
    if (answer.kind === "network") {
      return HttpResponse.error();
    }
    if (answer.kind === "error") {
      return HttpResponse.json(answer.envelope, { status: answer.status, headers });
    }
    return HttpResponse.json(answer.body, { status: answer.status, headers });
  }

  /**
   * Waits out a hold and gives the queued answer of a request, when the test queued either.
   *
   * @param operation - The operation of the request being answered.
   * @param headers - Headers the operation always answers with.
   * @returns The queued answer, or `undefined` for the mock to answer as it would.
   */
  async function queuedResponse(
    operation: MockOperation,
    headers?: Record<string, string>,
  ): Promise<Response | undefined> {
    const { hold, answer } = takeQueued(operation);
    if (hold) {
      await hold;
    }
    return answer ? respond(answer, headers) : undefined;
  }

  /**
   * The non-branding overlays: identity providers and the passkey offer on the
   * steps that can start a sign-in. Branding is applied per-step inside
   * `renderCurrentStep`; these are applied to every outgoing response. An error
   * early-return below builds its step directly, so it must run through this too
   * — otherwise an enabled SSO or passkey offer vanishes from the error
   * response even though project enablement has not changed.
   */
  function withOverlays(step: CreateFlow201): CreateFlow201 {
    return withPurpose(withPasskey(withSsoProviders(step)));
  }

  /**
   * `step.purpose`, as the server reports it: the default flow fixes it on the
   * steps that sign in or sign up, and the others keep the purpose the flow
   * currently serves. Automatic email switches attach their notice only to
   * the submit response, as the engine does, not to later reads of that step.
   */
  function withPurpose(response: CreateFlow201): CreateFlow201 {
    const purpose =
      STEP_PURPOSES[response.step.name as FlowStepName] ??
      actor.getSnapshot().context.purpose ??
      "login";
    return { ...response, step: { ...response.step, purpose } };
  }

  /**
   * Attaches a parked step error to a response and consumes it, so the next response does not
   * carry it again. Every path that answers a caller goes through it exactly once.
   */
  function takeStepError(response: CreateFlow201): CreateFlow201 {
    const error = pendingStepError;
    if (!error) {
      return response;
    }
    pendingStepError = null;
    return { ...response, step: { ...response.step, error } };
  }

  /**
   * The current step as a wire response, with the module-level overlays
   * applied: branding on every response, identity providers on the steps that
   * can start a sign-in. Both are off unless a caller opted in.
   */
  async function currentResponse(): Promise<CreateFlow201> {
    return takeStepError(withOverlays(await renderCurrentStep()));
  }

  /**
   * The response a read of a flow answers with while {@link resumesTerminal} holds: the `done`
   * step, branded like every other response and through the same parked-error handling, so a
   * terminal read cannot leave an error behind for the next one. The overlays that offer a way to
   * start a sign-in are not applied: the flow it would start has already finished.
   */
  async function terminalResponse(): Promise<CreateFlow201> {
    return takeStepError(withBranding(await doneStep(stepFixtureInput())));
  }

  /**
   * The input every step fixture renders from: the flow id, the session token and whatever the
   * walk has captured so far.
   *
   * @param snapshot - The machine state to read; defaults to the actor's current one, so a caller
   *   that has not taken a snapshot sees the state as it is now.
   * @returns The fixture input for that state.
   */
  function stepFixtureInput(snapshot = actor.getSnapshot()) {
    const userHandle = snapshot.context.capturedFields.email ?? "";
    return {
      flowId: FLOW_ID,
      sessionToken: snapshot.context.sessionToken,
      capturedEmail: snapshot.context.capturedFields.email,
      registeredCredentials: authn.getByUser(userHandle),
      iss,
    };
  }

  /**
   * Build the response shape for the current machine state.
   *
   * Reads `capturedFields.email` from the actor snapshot to look up the user's
   * registered credentials in `authn`, then selects and renders the matching
   * step fixture. Called after every state transition and on `GET /flows/{flow_id}`.
   */
  async function renderCurrentStep(): Promise<CreateFlow201> {
    const snapshot = actor.getSnapshot();
    const input = stepFixtureInput(snapshot);
    const step = snapshot.value as FlowStepName | "idle";
    switch (step) {
      case "register":
        return withBranding(
          snapshot.context.passkeyRegistration ? registerPasskeyStep(input) : registerStep(input),
        );
      case "register-password":
        return withBranding(registerPasswordStep(input));
      case "recover":
        return withBranding(recoverStep(input));
      case "password":
        return withBranding(passwordStep(input));
      case "passkey-upsell":
        return withBranding(passkeyUpsellStep(input));
      case "passkey-setup":
        return withBranding(passkeySetupStep(input));
      case "passkey-login":
        return withBranding(passkeyLoginStep(input));
      case "sso-redirect":
        return withBranding(ssoRedirectStep(input));
      case "register-sso":
        return withBranding(registerSsoStep(input));
      case "sso-conflict":
        return withBranding(ssoConflictStep(input));
      case "done":
        return withBranding(await doneStep(input));
      default:
        return withBranding(identifierStep(input));
    }
  }

  const handlers: RequestHandler[] = [
    // Hand-written rather than the generated wrapper: that one answers 201
    // with whatever it is given, and the refusal below is a 400.
    http.post("*/flows", async ({ request }) => {
      const body = (await request.clone().json()) as CreateFlowBody;
      const authorization = request.headers.get("authorization") ?? undefined;
      captured.push({ kind: "createFlow", body, ...(authorization ? { authorization } : {}) });
      const queued = await queuedResponse("createFlow");
      if (queued) {
        return queued;
      }
      const refusal = redirectUriRefusal(request, body);
      if (refusal !== null) {
        return HttpResponse.json({ code: "req.invalid", message: refusal }, { status: 400 });
      }
      startFlow(body.purpose);
      return HttpResponse.json(await currentResponse(), { status: 201 });
    }),
    // Hand-written rather than the generated wrapper: that one answers 200
    // with whatever it is given, and the refusal below is a 400.
    http.post("*/flows/:flow_id/submit", async ({ params, request }) => {
      const ok = (step: CreateFlow201) => HttpResponse.json(step, { status: 200 });
      const flowId = String(params.flow_id);
      const body = (await request.clone().json()) as SubmitFlowStepBody;
      captured.push({ kind: "submitFlowStep", flowId, body });
      const { hold, answer } = takeQueued("submitFlowStep");
      // A queued answer replaces the mock's, so it leaves a pending refusal for the next submit.
      const rejected = answer ? undefined : submitError;
      if (!answer) {
        submitError = undefined;
      }
      if (hold) {
        await hold;
      }
      if (answer) {
        return respond(answer);
      }
      if (rejected) {
        const response = await currentResponse();
        return HttpResponse.json(
          { ...response, step: { ...response.step, error: rejected } },
          { status: 400 },
        );
      }
      // The engine refuses an sso submission without `return_target`, the
      // page the callback sends the browser back to, before anything else.
      let acceptedTarget: string | null = null;
      if (body.action === "sso") {
        const checked =
          body.return_target === undefined || body.return_target === null
            ? { refusal: "return_target is required for action sso" }
            : returnTargetRefusal(request, body.return_target);
        if ("refusal" in checked) {
          return HttpResponse.json(
            { code: "req.invalid", message: checked.refusal },
            { status: 400 },
          );
        }
        acceptedTarget = checked.target;
      }
      const before = actor.getSnapshot().value as FlowStepName | "idle";
      // Only the provider's return to the callback route leaves for the
      // provider's result; no client action stands in for it.
      if (before === "sso-redirect") {
        return HttpResponse.json(
          { code: "flow.invalid_action", message: "action is not allowed on the current step" },
          { status: 400 },
        );
      }
      if (body.action === "sso") {
        returnTarget = acceptedTarget;
      }
      const fields = (body.fields ?? {}) as Record<string, string>;
      const email = fields.email;
      const snapshot = actor.getSnapshot();
      const fixtureInput = {
        flowId: FLOW_ID,
        sessionToken: snapshot.context.sessionToken,
        capturedEmail: email,
        iss,
      };

      // A sign-up spends the proof where the user is created: the password
      // submit, or the attestation of a passkey registration.
      const signingUp =
        (before === "register-password" && body.action === "submit") ||
        (before === "register" &&
          body.action === "passkey_register" &&
          Boolean(body.challenge_response) &&
          snapshot.context.passkeyRegistration);
      if (
        signingUp &&
        !validSignupProof(body.gate_proofs?.signup_pow, snapshot.context.sessionToken)
      ) {
        return HttpResponse.json(
          { code: "flow.proof_invalid", message: "signup proof is missing or invalid" },
          { status: 403 },
        );
      }
      const outcome = accountOutcome(before, body.action, email);

      // With account routing the collision is the switch to sign-in, as the
      // default flow wires `user_already_exists`, not this error.
      const registrationErrorKey =
        !routesByAccount && before === "register" && body.action === "submit" && email
          ? authn.registrationError(email)
          : null;
      if (registrationErrorKey) {
        const base = withBranding(registerStep(fixtureInput));
        return ok(withOverlays({ ...base, step: { ...base.step, error: registrationErrorKey } }));
      }

      const contextEmail = snapshot.context.capturedFields.email;

      // Invalid credentials surface on the **password** step, not the
      // identifier: in the split flow the identifier submit only resolves the
      // user, and the password submit is the first request that can fail
      // authentication. The address therefore comes from the flow context (the
      // password submit body carries no email).
      const loginErrorKey =
        before === "password" && body.action === "submit" && contextEmail
          ? authn.loginError(contextEmail)
          : null;
      if (loginErrorKey) {
        const base = withBranding(passwordStep({ ...fixtureInput, capturedEmail: contextEmail }));
        return ok(withOverlays({ ...base, step: { ...base.step, error: loginErrorKey } }));
      }

      const passkeyUpsellInput = { ...fixtureInput, capturedEmail: contextEmail };

      const upsellErrorKey =
        before === "passkey-upsell" && body.action !== "skip" && contextEmail
          ? authn.passkeyUpsellError(contextEmail)
          : null;
      if (upsellErrorKey) {
        const base = withBranding(passkeyUpsellStep(passkeyUpsellInput));
        return ok(withOverlays({ ...base, step: { ...base.step, error: upsellErrorKey } }));
      }

      const proof = body.challenge_response?.proof as PasskeyProof | undefined;

      const setupCred =
        before === "passkey-setup" && proof
          ? authn.registerFromProof(contextEmail ?? "mock-user@example.com", proof)
          : null;
      const setupErrorKey =
        before === "passkey-setup" && !setupCred ? "error.passkey_setup_failed" : null;
      if (setupErrorKey) {
        const base = withBranding(passkeySetupStep(passkeyUpsellInput));
        const { challenge: _c, ...step } = base.step;
        return ok(withOverlays({ ...base, step: { ...step, error: setupErrorKey } }));
      }

      const loginCred =
        before === "passkey-login" && body.action !== "cancel" && proof
          ? authn.authenticateFromProof(proof)
          : null;
      const passkeyLoginErrorKey =
        before === "passkey-login" && body.action !== "cancel" && !loginCred
          ? "error.passkey_not_registered"
          : null;
      if (passkeyLoginErrorKey) {
        const registeredCredentials = authn.getByUser(contextEmail ?? "");
        const loginInput = {
          flowId: FLOW_ID,
          sessionToken: snapshot.context.sessionToken,
          capturedEmail: contextEmail,
          registeredCredentials,
          iss,
        };
        const base = withBranding(passkeyLoginStep(loginInput));
        const { challenge: _c, ...step } = base.step;
        return ok(withOverlays({ ...base, step: { ...step, error: passkeyLoginErrorKey } }));
      }

      const submitted = loginCred ? { ...fields, email: loginCred.userHandle } : fields;
      const provider = snapshot.context.ssoProviderId;
      // Registering through a provider is what creates the link, so it is
      // recorded when the step that mints the account submits.
      if (before === "register-sso" && body.action !== "sign_in") {
        const linkEmail = submitted.email ?? snapshot.context.capturedFields.email;
        if (provider && linkEmail) {
          ssoIdentities.link(provider, linkEmail);
        }
      }
      actor.send({
        type: "SUBMIT",
        action: body.action,
        fields: submitted,
        sso_provider_id: body.sso_provider_id ?? null,
        outcome,
        attested: Boolean(body.challenge_response),
      });
      const after = actor.getSnapshot();
      const createdEmail = after.context.capturedFields.email;
      if (
        routesByAccount &&
        (before === "register" || before === "register-password" || before === "register-sso") &&
        after.value === "done" &&
        createdEmail
      ) {
        authn.addAccount(createdEmail);
      }
      const response = await currentResponse();
      return ok(
        outcome
          ? { ...response, step: { ...response.step, notice: `notice.${outcome}` } }
          : response,
      );
    }),
    // Hand-written rather than the generated wrapper: that one answers 200 with whatever it is
    // given, and a test can queue an error or a network failure in its place.
    http.get("*/flows/:flow_id", async ({ params }) => {
      captured.push({ kind: "getFlowStep", flowId: String(params.flow_id) });
      const queued = await queuedResponse("getFlowStep");
      if (queued) {
        return queued;
      }
      const response = resumesTerminal() ? await terminalResponse() : await currentResponse();
      // As on the server, only GET prepares the announced signup challenge.
      if (response.step.gates.signup_pow) {
        response.step.gates = {
          ...response.step.gates,
          ...signupGate(actor.getSnapshot().context.sessionToken),
        };
      }
      return HttpResponse.json(response, { status: 200 });
    }),
    // Both mounts the engine serves (`internal/api/flow_sso.go`): the
    // published path, and the one an SDK proxy forwards after stripping its
    // prefix.
    http.get("*/__nextgen/idp/callback", idpCallback),
    http.get("*/idp/callback", idpCallback),
    http.post("*/sessions/exchange", async ({ request }) => {
      const body = (await request.clone().json()) as ExchangeHandoffBody;
      const url = new URL(request.url);
      const projectId = url.searchParams.get("project_id") ?? undefined;
      captured.push({ kind: "exchangeHandoff", body, projectId });
      const queued = await queuedResponse("exchangeHandoff");
      if (queued) {
        return queued;
      }
      return HttpResponse.json(exchangedSession(projectId));
    }),
    // The session endpoints `<zitadel-session>` and `<zitadel-logout>` read on mount and on
    // sign-out. In-process there is no session cookie to present, so they answer for the session
    // `applySession` seeded, as the server answers for the cookie's: the read returns it, the CSRF
    // read its token, and a sign-out carrying that token ends it. Without one, each is the
    // contract's 401.
    http.get("*/sessions/me", async ({ request }) => {
      captured.push({
        kind: "getMySession",
        projectId: projectIdOf(request),
        credentials: request.credentials,
      });
      const queued = await queuedResponse("getMySession", SESSION_HEADERS);
      if (queued) {
        return queued;
      }
      const session = currentSession();
      if (session?.state !== "active") {
        return noSession();
      }
      const refused = sessionReadIgnoresProject ? undefined : refuseForProject(request, session);
      return refused ?? HttpResponse.json(session, { headers: SESSION_HEADERS });
    }),
    http.get("*/sessions/me/csrf", ({ request }) => {
      captured.push({
        kind: "getMySessionCsrfToken",
        projectId: projectIdOf(request),
        credentials: request.credentials,
      });
      const session = currentSession();
      if (session?.state !== "active") {
        return noSession();
      }
      return (
        refuseForProject(request, session) ??
        HttpResponse.json({ csrf_token: csrfTokenOf(session) }, { headers: SESSION_HEADERS })
      );
    }),
    http.delete("*/sessions/me", async ({ request }) => {
      const csrfToken = request.headers.get("x-zitadel-csrf") ?? undefined;
      captured.push({
        kind: "revokeMySession",
        projectId: projectIdOf(request),
        credentials: request.credentials,
        csrfToken,
      });
      const queued = await queuedResponse("revokeMySession", SESSION_HEADERS);
      if (queued) {
        return queued;
      }
      const session = currentSession();
      if (session?.state !== "active") {
        return noSession();
      }
      // As the server's security handler: the CSRF check comes before the project hold.
      if (csrfToken !== csrfTokenOf(session)) {
        return HttpResponse.json(
          {
            code: "auth.csrf_invalid",
            message: "The request failed cross-site request forgery validation.",
          },
          { status: 403 },
        );
      }
      const refused = refuseForProject(request, session);
      if (refused) {
        return refused;
      }
      clearSession();
      return new HttpResponse(null, { status: 204 });
    }),
  ];

  return {
    handlers,
    reset,
    getCaptured,
    registerCredential,
    returnFromProvider,
    serveNext: (operation, body, status = SUCCESS_STATUS[operation]) => {
      enqueue(answers, operation, { kind: "body", body, status });
    },
    failNext: (operation, status, envelope) => {
      enqueue(answers, operation, { kind: "error", status, envelope });
    },
    disconnectNext: (operation) => {
      enqueue(answers, operation, { kind: "network" });
    },
    delayNext: (operation, released) => {
      enqueue(holds, operation, released);
    },
    rejectNextSubmit: (errorKey) => {
      submitError = errorKey;
    },
    delayNextSubmitUntil: (released) => {
      enqueue(holds, "submitFlowStep", released);
    },
    failNextExchange: () => {
      enqueue(answers, "exchangeHandoff", {
        kind: "error",
        status: 503,
        envelope: { code: "unavailable", message: "Session exchange is temporarily unavailable." },
      });
    },
    delayNextSessionReadUntil: (released) => {
      enqueue(holds, "getMySession", released);
    },
    failNextSessionRead: () => {
      enqueue(answers, "getMySession", { kind: "error", status: 503, envelope: STORE_UNAVAILABLE });
    },
    failNextSignOut: () => {
      enqueue(answers, "revokeMySession", {
        kind: "error",
        status: 503,
        envelope: STORE_UNAVAILABLE,
      });
    },
    ignoreProjectOnSessionRead: () => {
      sessionReadIgnoresProject = true;
    },
  };
}

/** The outage a session read or sign-out answers with when a test fails one. */
const STORE_UNAVAILABLE: ErrorEnvelope = {
  code: "unavailable",
  message: "The session store is temporarily unavailable.",
};

/** Session answers are session state: none of them may be stored. */
const SESSION_HEADERS = { "Cache-Control": "private, no-store" } as const;

/**
 * The `project_id` a session request names.
 *
 * @param request - The intercepted request.
 * @returns The query parameter, or `undefined` when the request names no project.
 */
function projectIdOf(request: Request): string | undefined {
  return new URL(request.url).searchParams.get("project_id") ?? undefined;
}

/**
 * The CSRF token of the seeded session. The server derives it from the session cookie; in
 * process there is no cookie, so it derives from the session id, which is as stable.
 *
 * @param session - The seeded session.
 * @returns The token the CSRF read hands out and a sign-out must carry.
 */
function csrfTokenOf(session: GetMySession200): string {
  return `csrf_${session.session_id}`;
}

/**
 * The contract's answer to a session request without a live session. A session the server would
 * not hold a user to reads like no session at all, so both get the same 401.
 *
 * @returns The 401 error envelope.
 */
function noSession(): Response {
  return HttpResponse.json(
    { code: "auth.unauthorized", message: "no session cookie" },
    { status: 401, headers: SESSION_HEADERS },
  );
}

/**
 * The refusal the server answers a request on a live session with, as `refuseForProject` in
 * `server.ts`: a malformed project id is a 400, a session of another project a 403.
 *
 * @param request - The intercepted request.
 * @param session - The live seeded session.
 * @returns The refusal, or `undefined` when the request may read or end the session.
 */
function refuseForProject(request: Request, session: GetMySession200): Response | undefined {
  const projectId = projectIdOf(request);
  if (projectId !== undefined && !/^[a-zA-Z0-9_-]+$/.test(projectId)) {
    return HttpResponse.json(
      { code: "req.invalid", message: "project_id is not a valid project id." },
      { status: 400, headers: SESSION_HEADERS },
    );
  }
  if (projectId !== undefined && projectId !== session.project_id) {
    return HttpResponse.json(
      { code: "sess.project_mismatch", message: "The session belongs to a different project." },
      { status: 403, headers: SESSION_HEADERS },
    );
  }
  return undefined;
}
