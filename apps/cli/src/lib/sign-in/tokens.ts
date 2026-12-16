import { SignInError } from "./errors";
import { signInRequest } from "./http";

/** The token endpoint's answer (RFC 6749 §5.1). */
export type TokenResponse = Readonly<{
  access_token: string;
  token_type: string;
  expires_in?: number;
  refresh_token?: string;
  scope?: string;
}>;

/**
 * Sends one request to a token endpoint, form-encoded as RFC 6749 §4.1.3 asks,
 * as a public client that authenticates with its ID alone.
 *
 * @param endpoint - The token endpoint.
 * @param form - The request's parameters.
 * @param signal - The run's signal.
 * @returns The tokens, or a refusal the server gave, with its OAuth error.
 * @throws {SignInError} When the endpoint cannot be reached or answers with no token.
 */
export async function tokenRequest(
  endpoint: string,
  form: Record<string, string>,
  signal: AbortSignal,
): Promise<
  { ok: true; tokens: TokenResponse } | { ok: false; error: string; description?: string }
> {
  const response = await signInRequest(
    endpoint,
    {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded", Accept: "application/json" },
      body: new URLSearchParams(form),
    },
    signal,
  );
  const body = (await response.json().catch(() => {
    return undefined;
  })) as Record<string, unknown> | undefined;
  if (!response.ok) {
    const error = typeof body?.error === "string" ? body.error : `http_${response.status}`;
    return {
      ok: false,
      error,
      ...(typeof body?.error_description === "string"
        ? { description: body.error_description }
        : {}),
    };
  }
  if (typeof body?.access_token !== "string") {
    throw new SignInError(`${endpoint} answered with no access token`, {
      code: "E_VALIDATION",
      reason: "sign-in-no-access-token",
    });
  }
  return { ok: true, tokens: body as unknown as TokenResponse };
}

/**
 * Revokes a refresh token (RFC 7009). Best effort: whoever forgets a sign-in
 * forgets it either way.
 *
 * @param endpoint - The revocation endpoint.
 * @param clientId - The client the token was issued to.
 * @param refreshToken - The token to revoke.
 * @param signal - The run's signal.
 * @returns Whether the server confirmed the revocation.
 */
export async function revokeRefreshToken(
  endpoint: string,
  clientId: string,
  refreshToken: string,
  signal: AbortSignal,
): Promise<boolean> {
  const response = await signInRequest(
    endpoint,
    {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams({
        token: refreshToken,
        token_type_hint: "refresh_token",
        client_id: clientId,
      }),
    },
    signal,
  ).catch(() => {
    return undefined;
  });
  return response?.ok === true;
}

/**
 * Who a token was issued for: its `sub`. The token is not verified here; the
 * server verifies it on every call, and this only names the person to them.
 *
 * @param accessToken - A JWT access token.
 * @returns The subject, or undefined when the token carries none.
 */
export function subjectOf(accessToken: string): string | undefined {
  const payload = accessToken.split(".")[1];
  if (payload === undefined) {
    return undefined;
  }
  try {
    const claims = JSON.parse(Buffer.from(payload, "base64url").toString("utf8")) as {
      sub?: unknown;
    };
    return typeof claims.sub === "string" ? claims.sub : undefined;
  } catch {
    return undefined;
  }
}
