/**
 * The OAuth calls Shop makes at the project's token endpoint, as section 2 of
 * the contracts has them: the `web` client's authorization code flow with
 * PKCE, and the `support-agent` client's client credentials and token
 * exchange. Every client authenticates with `client_secret_basic`.
 */
import type { ClientCredentials } from "../config";

export const TOKEN_EXCHANGE = "urn:ietf:params:oauth:grant-type:token-exchange";
export const ACCESS_TOKEN_TYPE = "urn:ietf:params:oauth:token-type:access_token";

export interface TokenResponse {
  readonly access_token: string;
  readonly token_type: string;
  readonly expires_in?: number;
  readonly refresh_token?: string;
  readonly id_token?: string;
  readonly scope?: string;
  readonly issued_token_type?: string;
}

export class OAuthError extends Error {
  override readonly name = "OAuthError";
  readonly status: number;
  readonly error: string;
  readonly description: string | undefined;
  constructor(status: number, error: string, description: string | undefined) {
    super(`${error}${description ? `: ${description}` : ""} (${status})`);
    this.status = status;
    this.error = error;
    this.description = description;
  }
}

const base64url = (bytes: Uint8Array): string =>
  btoa(String.fromCharCode(...bytes))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");

export const randomToken = (bytes = 32): string =>
  base64url(crypto.getRandomValues(new Uint8Array(bytes)));

/** A PKCE verifier and its S256 challenge (RFC 7636). */
export async function pkce(): Promise<{ readonly verifier: string; readonly challenge: string }> {
  const verifier = randomToken(32);
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
  return { verifier, challenge: base64url(new Uint8Array(digest)) };
}

export interface AuthorizeRequest {
  readonly issuer: string;
  readonly clientId: string;
  readonly redirectUri: string;
  readonly resource: string;
  readonly scope: string;
  readonly state: string;
  readonly challenge: string;
}

export function authorizeUrl(request: AuthorizeRequest): string {
  const url = new URL(`${request.issuer}/authorize`);
  url.search = new URLSearchParams({
    response_type: "code",
    client_id: request.clientId,
    redirect_uri: request.redirectUri,
    resource: request.resource,
    scope: request.scope,
    state: request.state,
    code_challenge: request.challenge,
    code_challenge_method: "S256",
  }).toString();
  return url.toString();
}

const basic = ({ clientId, clientSecret }: ClientCredentials): string =>
  `Basic ${btoa(`${encodeURIComponent(clientId)}:${encodeURIComponent(clientSecret)}`)}`;

/** One request to the issuer's token endpoint. */
export async function tokenRequest(
  issuer: string,
  client: ClientCredentials,
  params: Readonly<Record<string, string>>,
  doFetch: typeof fetch = fetch,
): Promise<TokenResponse> {
  const response = await doFetch(`${issuer}/token`, {
    method: "POST",
    headers: {
      authorization: basic(client),
      "content-type": "application/x-www-form-urlencoded",
      accept: "application/json",
    },
    body: new URLSearchParams(params).toString(),
  });
  const body = (await response.json().catch(() => ({}))) as Record<string, string>;
  if (!response.ok) {
    throw new OAuthError(response.status, body.error ?? "server_error", body.error_description);
  }
  return body as unknown as TokenResponse;
}

export const redeemCode = (
  issuer: string,
  client: ClientCredentials,
  code: string,
  verifier: string,
  redirectUri: string,
  resource: string,
  doFetch?: typeof fetch,
) =>
  tokenRequest(
    issuer,
    client,
    {
      grant_type: "authorization_code",
      code,
      code_verifier: verifier,
      redirect_uri: redirectUri,
      resource,
    },
    doFetch,
  );

/** The client acting as itself (section 2, client credentials). */
export const clientCredentials = (
  issuer: string,
  client: ClientCredentials,
  resource: string,
  scope: string,
  doFetch?: typeof fetch,
) => tokenRequest(issuer, client, { grant_type: "client_credentials", resource, scope }, doFetch);

/** The client acting for the user of `subjectToken` (section 2, token exchange). */
export const exchange = (
  issuer: string,
  client: ClientCredentials,
  subjectToken: string,
  resource: string,
  scope: string,
  doFetch?: typeof fetch,
) =>
  tokenRequest(
    issuer,
    client,
    {
      grant_type: TOKEN_EXCHANGE,
      subject_token: subjectToken,
      subject_token_type: ACCESS_TOKEN_TYPE,
      resource,
      scope,
    },
    doFetch,
  );
