import { createZitadelApi } from "@zitadel/api/client";
import { getClient } from "@zitadel/api/config";
import { ApiError, apiErrorCode } from "@zitadel/api/runtime/fetch";

import { api, project } from "@/api/zitadel";
import { describeError } from "@/lib/api-error";

import {
  type Approval,
  type ApprovalSignIn,
  authorizeUrl,
  challengeOf,
  type PendingSignIn,
  randomToken,
  redirectUriFor,
} from "./model";

/**
 * The approval page's requests (agent-authority.md §4, Console ADR 0002's
 * one exception). The page answers for a person of the approval's project,
 * not for the console's operator, so it holds that person's access token:
 * in memory only, for this document, never in storage or a cookie. The
 * sign-in that gets it is a public client's code flow with PKCE, whose
 * verifier waits in `sessionStorage` across the issuer's redirect.
 */

const PENDING_KEY = "zitadel.approvals.sign_in";

/** The page's way out to the issuer: a full navigation, which specs replace. */
export const browser = {
  leave: (url: string): void => window.location.assign(url),
};

/** The approver's tokens by approval, for this document only. */
const tokens = new Map<string, string>();

/** Whether this document holds a token to answer approvalId with. */
export function hasApproverToken(approvalId: string): boolean {
  return tokens.has(approvalId);
}

/** Drops the token of approvalId, so the page signs in again. */
export function forgetApproverToken(approvalId: string): void {
  tokens.delete(approvalId);
}

/**
 * Where to sign the approver in, or `undefined` when the approval is unknown
 * or no longer pending: the server says nothing else about it.
 */
export async function getApprovalSignIn(approvalId: string): Promise<ApprovalSignIn | undefined> {
  try {
    const signIn = await api.getApprovalSignIn(approvalId, { credentials: "omit" });
    return { issuer: signIn.issuer, clientId: signIn.client_id };
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 404) return undefined;
    throw cause;
  }
}

type Metadata = { authorization_endpoint: string; token_endpoint: string };

/** The issuer's endpoints, from its metadata (RFC 8414). */
async function discover(issuer: string): Promise<Metadata> {
  const response = await fetch(`${issuer}/.well-known/oauth-authorization-server`, {
    credentials: "omit",
  });
  if (!response.ok)
    throw new Error("The sign-in for this approval is not reachable. Try again later.");
  const metadata = (await response.json()) as Partial<Metadata>;
  if (!metadata.authorization_endpoint || !metadata.token_endpoint) {
    throw new Error("The sign-in for this approval is not reachable. Try again later.");
  }
  return {
    authorization_endpoint: metadata.authorization_endpoint,
    token_endpoint: metadata.token_endpoint,
  };
}

/**
 * Starts a fresh sign-in at the approval's issuer and leaves the page: the
 * issuer comes back to the callback route, which {@link finishSignIn}s.
 */
export async function startSignIn(approvalId: string, signIn: ApprovalSignIn): Promise<void> {
  const metadata = await discover(signIn.issuer);
  const pending: PendingSignIn = {
    approvalId,
    issuer: signIn.issuer,
    clientId: signIn.clientId,
    redirectUri: redirectUriFor(signIn.clientId),
    tokenEndpoint: metadata.token_endpoint,
    state: randomToken(16),
    verifier: randomToken(48),
  };
  sessionStorage.setItem(PENDING_KEY, JSON.stringify(pending));
  browser.leave(
    authorizeUrl(metadata.authorization_endpoint, pending, await challengeOf(pending.verifier)),
  );
}

/**
 * Redeems the code the issuer sent back with state, and returns the approval
 * it was for. The token request is a CORS simple request (a form body, no
 * header of its own), so the app's proxy in front of the issuer answers no
 * preflight.
 */
export async function finishSignIn(search: {
  code?: string;
  state?: string;
  error?: string;
}): Promise<string> {
  const raw = sessionStorage.getItem(PENDING_KEY);
  sessionStorage.removeItem(PENDING_KEY);
  const pending = raw ? (JSON.parse(raw) as PendingSignIn) : undefined;
  if (!pending || !search.state || search.state !== pending.state) {
    throw new Error("This sign-in was not started here. Open the approval link again.");
  }
  if (search.error || !search.code) {
    throw new Error("The sign-in did not finish. Open the approval link again.");
  }
  const response = await fetch(pending.tokenEndpoint, {
    method: "POST",
    credentials: "omit",
    body: new URLSearchParams({
      grant_type: "authorization_code",
      code: search.code,
      redirect_uri: pending.redirectUri,
      client_id: pending.clientId,
      code_verifier: pending.verifier,
    }),
  });
  const body = (await response.json().catch(() => ({}))) as { access_token?: string };
  if (!response.ok || !body.access_token) {
    throw new Error("The sign-in did not finish. Open the approval link again.");
  }
  tokens.set(pending.approvalId, body.access_token);
  return pending.approvalId;
}

/** The API, with the approver's token for approvalId. */
function approverApi(approvalId: string) {
  const token = tokens.get(approvalId);
  if (!token) throw new ApproverSignInNeeded();
  return createZitadelApi(getClient(project).with({ token }));
}

/** The page must sign the approver in (again) before it can go on. */
export class ApproverSignInNeeded extends Error {
  constructor(reason?: string) {
    super(reason ?? "Sign in to review this request.");
  }
}

/**
 * The refusals the page shows instead of the approval. A step-up refusal and
 * a token the server no longer takes both ask for a fresh sign-in.
 */
function refusal(approvalId: string, cause: unknown): Error {
  const code = apiErrorCode(cause);
  if (
    code === "apv.step_up_required" ||
    code === "apv.unauthorized" ||
    (cause instanceof ApiError && cause.status === 401)
  ) {
    forgetApproverToken(approvalId);
    return new ApproverSignInNeeded(describeError(cause, "Sign in again to answer."));
  }
  return new Error(describeError(cause, "The approval could not be read. Try again."));
}

/** The approval, as the signed-in approver may read it. */
export async function getApproval(approvalId: string): Promise<Approval> {
  try {
    return (await approverApi(approvalId).getApproval(approvalId, {
      credentials: "omit",
    })) as Approval;
  } catch (cause) {
    if (cause instanceof ApproverSignInNeeded) throw cause;
    throw refusal(approvalId, cause);
  }
}

/** Approves or declines; the approval as it stands after the answer. */
export async function answerApproval(
  approvalId: string,
  answer: "approve" | "decline",
): Promise<Approval> {
  try {
    const client = approverApi(approvalId);
    const approval =
      answer === "approve"
        ? await client.approve(approvalId, { credentials: "omit" })
        : await client.decline(approvalId, { credentials: "omit" });
    return approval as Approval;
  } catch (cause) {
    if (cause instanceof ApproverSignInNeeded) throw cause;
    throw refusal(approvalId, cause);
  }
}
