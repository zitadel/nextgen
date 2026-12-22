// The mock OIDC provider (tools/oidc-mock) as the journey runner registers it.
// The specs import these constants; only the issuer changes per lane, and the
// runner hands it to Playwright as JOURNEY_OIDC_MOCK_URL.
export const OIDC_MOCK_SLUG = "mock-idp";
export const OIDC_MOCK_CLIENT_ID = "journey";
export const OIDC_MOCK_CLIENT_SECRET = "journey-secret";
// The server builds the provider redirect from the browser origin (the app),
// whose dev proxy forwards /__nextgen/* to the server. It names the project
// when the project's id names its cell (ADR 103 §12), as every id the CLI
// creates now does; an older id keeps the path without it.
export function oidcMockRedirectPath(projectId) {
  return /^proj_[a-z][a-z0-9]{1,15}_[^_]+$/.test(projectId ?? "")
    ? `/__nextgen/idp/${projectId}/${OIDC_MOCK_SLUG}/callback`
    : `/__nextgen/idp/${OIDC_MOCK_SLUG}/callback`;
}
