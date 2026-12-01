import type { ReactNode } from "react";
import { CodeFile, RowList } from "./blocks";

// What a feature page shows under its words, or a planned one in Where it
// stands (feature-story.tsx): one real thing from this repo or its docs,
// and the line that says what it is. Next refuses extra exports from a
// `page.tsx`, so a window lives here. A code window keeps its lines within
// the window at 1440px (62 characters) and breaks any object or array of
// more than one entry that a phone could not hold, so it runs past the edge
// only for one value too long to break, such as a URL; the content stays the
// source's, only its line breaks are the site's.

export type Hood = { line: string; artifact: ReactNode };

// A team created through the API, as its spec gives the request and the
// answer (apps/api/api/openapi/endpoints/teams: create-team-request.yaml,
// team-response.yaml, components/schemas/team-status.yaml), the values that
// differ per team cut short.
const CREATE_TEAM = `{ "name": "Acme" }

201 Created
{
  "id": "…",
  "name": "Acme",
  "status": "active",
  "created_at": "…",
  "updated_at": "…"
}`;

// A project's authorization server metadata (RFC 8414), as the docs give it
// once the switch is live (apps/docs/content/docs/guides/enable-oauth.mdx,
// Check it works; built by apps/api/internal/oauth/metadata.go): the issuer
// at the app's origin under the SDK proxy's path, the endpoints a client
// calls on Zitadel's own URL, with the docs' placeholders.
const OAUTH_METADATA = `{
  "issuer":
    "https://app.example.com/__nextgen/oauth/<project-id>",
  "authorization_endpoint":
    "https://app.example.com/__nextgen/oauth/<project-id>/authorize",
  "token_endpoint": "<zitadel-url>/oauth/<project-id>/token",
  "jwks_uri": "<zitadel-url>/oauth/<project-id>/jwks",
  "response_types_supported": ["code"],
  "response_modes_supported": ["query"],
  "grant_types_supported": ["authorization_code"],
  "token_endpoint_auth_methods_supported": [
    "client_secret_basic",
    "client_secret_post"
  ],
  "code_challenge_methods_supported": ["S256"]
}`;

// A failed password check as `event list --json` returns it, its fields and
// type from the API (apps/api/api/openapi/endpoints/events: event-base.yaml,
// the auth.check.failed event, its payload), its ID the spec's example, and
// the values that differ per sign-in left out.
const FAILED_CHECK = `{
  "id": "evt_01HZYABCDEFGHJKMNPQRSTVWXY",
  "event_type": "auth.check.failed",
  "category": "auth",
  "user_id": "…",
  "correlation_id": "…",
  "payload": {
    "check_id": "…",
    "check_type": "Password",
    "auth_attempt_id": "…"
  }
}`;

export const HOODS = {
  teams: {
    line: "Each customer is a team in your project. This is how the API creates one, as its spec gives it: a name no other team in the project has, and the team that comes back.",
    artifact: <CodeFile title="POST /api/v1/teams" code={CREATE_TEAM} />,
  },
  "oauth-server": {
    line: "Each project's authorization server has your app's own address as its issuer. This is the metadata it serves once the switch is live, as the docs give it: the authorization code flow with PKCE, for apps that keep a secret on their server.",
    artifact: <CodeFile title="/.well-known/oauth-authorization-server" code={OAUTH_METADATA} />,
  },
  scim: {
    line: "SCIM isn't built in Zitadel Next yet. This is what works in its place today, what's planned, and where it ships now.",
    artifact: (
      // Nothing of SCIM is in the API, the CLI or the docs. Today's sign-in
      // creates a person at their first sign-in with a customer's provider
      // (apps/docs/content/docs/guides/social-sign-in.mdx, register-sso);
      // choose-version/features.ts has SCIM 2.0 provisioning on the roadmap,
      // and available in v4.
      <RowList
        title="SCIM"
        rows={[
          {
            term: "Today",
            text: "Single sign-on creates each of a customer's people the first time they sign in with their work account.",
          },
          {
            term: "Planned",
            text: "Your customers' directories, such as Okta and Entra ID, add and remove their people in your app.",
          },
          { term: "Zitadel v4", text: "Provisions people through SCIM 2.0 today." },
        ]}
      />
    ),
  },
  events: {
    line: "Every sign-in check is an event. This is a failed password check as the event list returns it, cut to the fields your agent reads first.",
    artifact: <CodeFile title="auth.check.failed" code={FAILED_CHECK} />,
  },
} satisfies Record<string, Hood>;

// Policies' files, as its recorded run's setup wrote them (showcase/runs.ts)
// and, for the cases, as the docs give them
// (apps/docs/content/docs/guides/test-policies.mdx): the password policy
// with its default, the sign-up policy with Zitadel's own challenge, and
// the two cases the recorded `policy test` ran, the first case's
// expectation broken over lines to fit its window. The page reads the
// policies' settings and the cases from these, and shows the cases' file.
export const PASSWORD_POLICY = `{
  "$schema": "../meta/policy.json",
  "config": {
    "min_length": 15
  },
  "operation": "auth.factor.password.set"
}`;

export const SIGN_UP_POLICY = `{
  "$schema": "../meta/policy.json",
  "config": {
    "challenge": "zitadel_pow"
  },
  "operation": "user.create"
}`;

export const PASSWORD_CASES = `{
  "$schema": "../meta/policy-test.json",
  "operation": "auth.factor.password.set",
  "cases": [
    {
      "name": "too short",
      "input": { "password": "short1" },
      "expect": {
        "allowed": false,
        "violations": ["min_length"]
      }
    },
    {
      "name": "long enough",
      "input": { "password": "a-long-enough-one" },
      "expect": { "allowed": true }
    }
  ]
}`;

export const POLICY_CASES_FILE = (
  <CodeFile title=".zitadel/policies/auth.factor.password.set.test.json" code={PASSWORD_CASES} />
);
