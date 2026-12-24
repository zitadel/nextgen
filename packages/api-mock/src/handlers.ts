/**
 * MSW handler factory for the mock of the API a login page talks to: the three
 * sign-in calls (`sign-in.ts`) and the session endpoints behind them.
 *
 * Each call to `setupMockHandlers()` has sign-ins, accounts, passkeys and
 * captured requests of its own, and callers hold on to their own `reset` and
 * `getCaptured`. The overlays are not: the project's settings, the branding, a
 * seeded session and the finished resume are module-level and shared by every
 * handle in the process, which is why the vitest harness clears them before
 * each test.
 */
import type { ExchangeHandoff200, ExchangeHandoffBody } from "@zitadel/api/generated/model";
import { http, HttpResponse, type JsonBodyType, type RequestHandler } from "msw";

import {
  clearSession,
  csrfRefusal,
  csrfTokenOf,
  currentSession,
  noSession,
  refuseForProject,
} from "./session.js";
import { createSignInMock, type CapturedSignInCall, type SignInMock } from "./sign-in.js";
import { clearTerminalResume } from "./sign-in-settings.js";

export type CapturedRequest =
  | CapturedSignInCall
  | { kind: "exchangeHandoff"; projectId: string; body: ExchangeHandoffBody };

export type MockHandle = {
  handlers: RequestHandler[];
  /**
   * Forget every sign-in, passkey, provider account and captured request, the
   * seeded session and whatever a later answer was told to do.
   */
  reset: () => void;
  /** Return captured request bodies for test assertions. */
  getCaptured: () => readonly CapturedRequest[];
  /**
   * Refuse the next sign-in call, whichever of the three it is, with the given
   * status and body, then answer as usual again. The sign-in stays as it was.
   *
   * @param status - The HTTP status to answer with.
   * @param body - The error envelope, such as `{ code: "sign_in.refused", message: "…" }`.
   */
  refuseNextSignInCall: SignInMock["refuseNextCall"];
  /**
   * Hold the next sign-in call until the test releases it, then answer as
   * usual. Callers must settle the promise, or that call never answers.
   *
   * @param released - Resolves when the held call may answer.
   */
  delayNextSignInCallUntil: SignInMock["delayNextCallUntil"];
  /**
   * Refuse one session read with the given status and body, then answer as usual again.
   *
   * Only the `GET /sessions/me` read is affected. The refusal is used once: the read after it answers
   * the seeded session, or the contract's 401 when none is seeded. A string body is sent as
   * `text/html`, as a framework's own error page would be; any other body is sent as JSON.
   *
   * @param status - The HTTP status to answer with.
   * @param body - The response body, such as a canonical error envelope or an HTML page.
   */
  refuseNextSessionRead: (status: number, body: unknown) => void;
  /**
   * Hold one session read until the test releases it, then answer as usual.
   *
   * Only the `GET /sessions/me` read is affected, and only the next one. Callers must settle the
   * promise, or that read never answers.
   *
   * @param released - Resolves when the held read may answer.
   */
  delayNextSessionReadUntil: (released: Promise<void>) => void;
  /**
   * Make one session read fail as a network error, then answer as usual again.
   *
   * Only the `GET /sessions/me` read is affected, and only the next one. The request gets no
   * response at all, so the caller's `fetch` rejects with a `TypeError`, as it does when the
   * backend is unreachable.
   */
  failNextSessionReadWithNetworkError: () => void;
  /**
   * Make one sign-out (`DELETE /sessions/me`) fail as a network error, leaving the session as it
   * was, then answer as usual again.
   *
   * Only the sign-out is affected, and only the next one. The request gets no response at all, so
   * the caller's `fetch` rejects with a `TypeError`, as it does when the backend is unreachable.
   */
  failNextSignOutWithNetworkError: () => void;
  /**
   * Make the next sign-out (`DELETE /sessions/me`) answer `status` with `body` once, leaving the
   * session as it was, then answer as usual again. For a server error on sign-out, as
   * {@link MockHandle.refuseNextSessionRead} does for the session read.
   */
  refuseNextSignOut: (status: number, body: unknown) => void;
  /** Fail one exchange with a 503 error envelope. */
  failNextExchange: () => void;
  /**
   * Give somebody a passkey, so that a sign-in with it succeeds without an
   * earlier ceremony that made it.
   */
  registerCredential: SignInMock["registerCredential"];
  /**
   * Put a sign-in where the identity provider's callback leaves it, and return
   * its `attempt_id` for a page to resume.
   *
   * The browser's half of the round trip cannot happen in process: choosing a
   * provider navigates the whole page away. This stands in for that leg.
   *
   * What the resumed sign-in shows follows from the email, as over the wire:
   * an address this provider signed up before is signed in, one that has an
   * account but no link has to prove that it is theirs, and anything else is a
   * new account, which asks for what the provider did not say. An `error` is
   * said once: `access_denied` as cancelled, anything else as failed.
   */
  returnFromProvider: SignInMock["returnFromProvider"];
  /**
   * Open an OAuth authorization request, as the authorization endpoint does
   * before it sends the browser to the login page. A sign-in that names its
   * `id` as `auth_request_id` answers it: the person agrees to it, unless the
   * client is the project's own, and goes back to the client. A handle nobody
   * opened is refused with `sign_in.auth_request_invalid`. Open requests last
   * until `reset()`.
   */
  openAuthRequest: SignInMock["openAuthRequest"];
};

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
function exchangedSession(projectId: string): ExchangeHandoff200 {
  const created = new Date();
  const expires = new Date(created.getTime() + 3600 * 1000);
  return {
    session: {
      session_id: "sess_mock",
      project_id: PROJECT_ID.test(projectId) ? projectId : "proj_mock",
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

/**
 * Build the MSW handlers.
 *
 * @param options.iss - Issuer URL embedded in the handoff token (default:
 *   `"http://localhost:8080"`). Pass the server's own origin so that
 *   `verifyHandoffToken` can enforce issuer consistency.
 */
export function setupMockHandlers(
  options: {
    iss?: string;
    /**
     * Emails that have an account (case-insensitive). With a list, even an
     * empty one, a password for any other email is wrong, and a sign-up the
     * mock completes joins the list until `reset()`. Omit it and everybody
     * who signs in has an account.
     */
    accounts?: readonly string[];
  } = {},
): MockHandle {
  let captured: CapturedRequest[] = [];
  let exchangeFails = false;
  let sessionReadRefusal: { status: number; body: unknown } | undefined;
  let sessionReadDelay: Promise<void> | undefined;
  let sessionReadNetworkError = false;
  let signOutNetworkError = false;
  let signOutRefusal: { status: number; body: unknown } | undefined;
  const signIns = createSignInMock({
    iss: options.iss ?? "http://localhost:8080",
    accounts: options.accounts,
    capture: (call) => captured.push(call),
  });

  function reset(): void {
    captured = [];
    exchangeFails = false;
    sessionReadRefusal = undefined;
    sessionReadDelay = undefined;
    sessionReadNetworkError = false;
    signOutNetworkError = false;
    signOutRefusal = undefined;
    signIns.reset();
    clearSession();
    clearTerminalResume();
  }

  const handlers: RequestHandler[] = [
    ...signIns.handlers,
    http.post("*/projects/:project_id/sessions/exchange", async ({ params, request }) => {
      const body = (await request.clone().json()) as ExchangeHandoffBody;
      const projectId = String(params.project_id);
      captured.push({ kind: "exchangeHandoff", projectId, body });
      if (exchangeFails) {
        exchangeFails = false;
        return HttpResponse.json(
          { code: "unavailable", message: "Session exchange is temporarily unavailable." },
          { status: 503 },
        );
      }
      return HttpResponse.json(exchangedSession(projectId));
    }),
    // The session endpoints `<zitadel-session>` and `<zitadel-logout>` read on
    // mount and on sign-out. In-process there is no session cookie to present, so
    // `GET /sessions/me` answers the session `applySession` seeded, or the contract's
    // 401 without one; the CSRF read and the sign-out always answer 401.
    http.get("*/projects/:project_id/sessions/me", async ({ params }) => {
      const delayed = sessionReadDelay;
      const refusal = sessionReadRefusal;
      const networkError = sessionReadNetworkError;
      sessionReadDelay = undefined;
      sessionReadRefusal = undefined;
      sessionReadNetworkError = false;
      if (delayed) {
        await delayed;
      }
      if (networkError) {
        return HttpResponse.error();
      }
      const session = currentSession();
      const headers = { "Cache-Control": "private, no-store" };
      if (refusal) {
        if (typeof refusal.body === "string") {
          return new HttpResponse(refusal.body, {
            status: refusal.status,
            headers: { ...headers, "Content-Type": "text/html" },
          });
        }
        return HttpResponse.json(refusal.body as JsonBodyType, { status: refusal.status, headers });
      }
      // A session the server would not hold a user to reads like no session at all: the contract
      // answers both with the same 401.
      if (session?.state !== "active") {
        return HttpResponse.json(
          { code: "auth.unauthorized", message: "no session cookie" },
          { status: 401, headers },
        );
      }
      // As the server does: a malformed path project is a bad request, and a session of another
      // project than the path names is refused rather than handed over.
      return (
        refuseForProject(String(params.project_id), session) ??
        HttpResponse.json(session, { headers })
      );
    }),
    http.get("*/projects/:project_id/sessions/me/csrf", ({ params }) => {
      const session = currentSession();
      if (session?.state !== "active") {
        return noSession();
      }
      return (
        refuseForProject(String(params.project_id), session) ??
        HttpResponse.json(
          { csrf_token: csrfTokenOf(session) },
          { headers: { "Cache-Control": "private, no-store" } },
        )
      );
    }),
    http.delete("*/projects/:project_id/sessions/me", ({ params, request }) => {
      if (signOutNetworkError) {
        signOutNetworkError = false;
        return HttpResponse.error();
      }
      if (signOutRefusal) {
        const refusal = signOutRefusal;
        signOutRefusal = undefined;
        return HttpResponse.json(refusal.body as JsonBodyType, { status: refusal.status });
      }
      const session = currentSession();
      if (session?.state !== "active") {
        return noSession();
      }
      if (request.headers.get("x-zitadel-csrf") !== csrfTokenOf(session)) {
        return csrfRefusal();
      }
      const refused = refuseForProject(String(params.project_id), session);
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
    getCaptured: () => captured,
    registerCredential: signIns.registerCredential,
    returnFromProvider: signIns.returnFromProvider,
    openAuthRequest: signIns.openAuthRequest,
    refuseNextSignInCall: signIns.refuseNextCall,
    delayNextSignInCallUntil: signIns.delayNextCallUntil,
    refuseNextSessionRead: (status, body) => {
      sessionReadRefusal = { status, body };
    },
    delayNextSessionReadUntil: (released) => {
      sessionReadDelay = released;
    },
    failNextSessionReadWithNetworkError: () => {
      sessionReadNetworkError = true;
    },
    failNextSignOutWithNetworkError: () => {
      signOutNetworkError = true;
    },
    refuseNextSignOut: (status, body) => {
      signOutRefusal = { status, body };
    },
    failNextExchange: () => {
      exchangeFails = true;
    },
  };
}
