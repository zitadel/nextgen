import type { StoredSignIn } from "@/lib/sign-in";

/**
 * A sign-in as `zitadel login` keeps it, with fixed values for everything but the fields the test
 * names.
 *
 * @param overrides - The fields the test is about.
 * @returns The sign-in.
 */
export function aSignIn(overrides: Partial<StoredSignIn> = {}): StoredSignIn {
  const issuer = "https://zitadel.example/oauth";
  return {
    issuer,
    client_id: `${issuer}/cli-client.json`,
    resource: "https://zitadel.example/api/v1",
    token_endpoint: `${issuer}/token`,
    access_token: "person_1",
    access_token_expires_at: "2030-01-01T00:00:00.000Z",
    refresh_token: "refresh_1",
    scopes: [],
    user_id: "user_1",
    signed_in_at: "2026-01-01T00:00:00.000Z",
    ...overrides,
  };
}
