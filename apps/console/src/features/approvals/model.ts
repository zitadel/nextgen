import type { GetApproval200 } from "@zitadel/api/generated/model";

/** An approval as `getApproval`, `approve` and `decline` answer it. */
export type Approval = GetApproval200;

/**
 * Where the approval page signs an approver in, as `getApprovalSignIn`
 * names it (agent-authority.md §4): the issuer of whoever may approve, and
 * the page's own client there.
 */
export type ApprovalSignIn = { issuer: string; clientId: string };

/**
 * A sign-in the page started and the callback finishes: what the browser
 * must remember across the issuer's redirect. It holds no credential: the
 * verifier only proves, at the token endpoint, that this browser started it.
 */
export type PendingSignIn = {
  approvalId: string;
  issuer: string;
  clientId: string;
  redirectUri: string;
  tokenEndpoint: string;
  state: string;
  verifier: string;
};

/**
 * The approval page's redirect URI, beside its client: the server serves
 * `<console>/approvals/client.json` and registers `<console>/approvals/callback`
 * (agent-authority.md §4), so the page derives one from the other and never
 * from its own location.
 */
export function redirectUriFor(clientId: string): string {
  const url = new URL(clientId);
  url.pathname = url.pathname.replace(/\/client\.json$/, "/callback");
  url.search = "";
  url.hash = "";
  return url.toString();
}

/**
 * Where an issuer's metadata is (RFC 8414 §3.1): the well-known path goes
 * between the issuer's origin and its path, so an issuer with a path, as
 * every project's is, answers at `<origin>/.well-known/oauth-authorization-server<path>`
 * and not under its own path.
 */
export function metadataUrlFor(issuer: string): string {
  const url = new URL(issuer);
  const path = url.pathname.replace(/\/+$/, "");
  return `${url.origin}/.well-known/oauth-authorization-server${path}`;
}

const base64url = (bytes: Uint8Array): string =>
  btoa(String.fromCharCode(...bytes))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");

/** A random, URL-safe string of `bytes` random bytes. */
export function randomToken(bytes = 32): string {
  return base64url(crypto.getRandomValues(new Uint8Array(bytes)));
}

/** The PKCE S256 challenge of a verifier (RFC 7636 §4.2). */
export async function challengeOf(verifier: string): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
  return base64url(new Uint8Array(digest));
}

/**
 * The authorization request that signs the approver in: a fresh sign-in
 * (`max_age=0`, `prompt=login`, which the issuer insists on for this client),
 * with PKCE, and no `resource`: the token answers approvals and calls no API.
 */
export function authorizeUrl(
  authorizationEndpoint: string,
  pending: PendingSignIn,
  challenge: string,
): string {
  const url = new URL(authorizationEndpoint);
  url.search = new URLSearchParams({
    client_id: pending.clientId,
    redirect_uri: pending.redirectUri,
    response_type: "code",
    state: pending.state,
    code_challenge: challenge,
    code_challenge_method: "S256",
    max_age: "0",
    prompt: "login",
  }).toString();
  return url.toString();
}

/** What an approval asks, in words: the action and the amount-like fields of its context. */
export function describeContext(context: Approval["context"]): [string, string][] {
  return Object.entries(context ?? {}).map(([key, value]) => [
    key,
    typeof value === "string" ? value : JSON.stringify(value),
  ]);
}

/**
 * Who asked, in words: the agent by the name its client gives itself, then
 * the user it acts for by their display name and identifier (such as an
 * email). A name the server could not read falls back to the IDs: the
 * agents in the token's `act` chain, outermost first, or the client ID, and
 * the user ID. An agent acting as itself has no user.
 */
export function describeCaller(approval: Pick<Approval, "caller" | "asked_by">): string[] {
  const { caller, asked_by: askedBy } = approval;
  const chain: string[] = [];
  if (askedBy?.client_name) {
    chain.push(askedBy.client_name);
  } else {
    let act: unknown = caller.act;
    while (act && typeof act === "object" && "sub" in act) {
      chain.push(String((act as { sub: unknown }).sub));
      act = (act as { act?: unknown }).act;
    }
    if (chain.length === 0) chain.push(caller.client_id);
  }
  if (!caller.user_id) {
    return chain;
  }
  const user = askedBy?.user;
  const name =
    user?.display && user.identifier
      ? `${user.display} (${user.identifier})`
      : (user?.display ?? user?.identifier ?? caller.user_id);
  return [...chain, `for ${name}`];
}
