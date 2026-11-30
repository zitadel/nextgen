import type { ReactNode } from "react";
import { CodeFile, RowList } from "./blocks";
import type { FeatureSlug } from "./platform";

// What each feature page shows under the hood, or a planned one in Where it
// stands (feature-story.tsx): one real
// thing from this repo or its docs, and the line that says what it is. The
// front page's features show the same windows (capabilities.tsx), from here,
// so the two never drift apart. A code window keeps its lines within the
// window at 1440px (62 characters) and breaks any object or array of more
// than one entry that a phone could not hold, so it runs past the edge only
// for one value too long to break, such as a URL; the content stays the
// source's, only its line breaks are the site's.

export type Hood = { line: string; artifact: ReactNode };

// The sign-in step of the default login flow with passkeys on, as the docs
// give it (apps/docs/content/docs/guides/sign-in-methods.mdx, Enable passkeys).
const PASSKEY_STEP = `{
  "name": "identifier",
  "fields": ["email"],
  "actions": [
    {
      "name": "submit",
      "kind": "submit",
      "primary": true,
      "text_key": "identifier.action.continue"
    },
    {
      "name": "passkey",
      "kind": "passkey",
      "primary": false,
      "text_key": "identifier.action.passkey"
    },
    {
      "name": "register",
      "kind": "navigate",
      "primary": false,
      "text_key": "identifier.action.register.link"
    }
  ],
  "transitions": {
    "submit": { "target": "password" },
    "passkey": { "target": "done" },
    "user_not_found": { "target": "register" },
    "register": { "purpose": "register" }
  }
}`;

// The JSON result of `auth-method sso enable --provider google`, as the docs
// give it (apps/docs/content/docs/guides/social-sign-in.mdx, Enable Google).
const GOOGLE_RESULT = `{
  "provider": "google",
  "schema": "default-human-user",
  "connection": {
    "action": "create",
    "slug": "google",
    "file": ".zitadel/idps/google.json",
    "claim_mapping": { "email": "email" },
    "verified_claims": { "email": "email_verified" },
    "scopes": [
      "openid",
      "profile",
      "email"
    ],
    "unmapped": [],
    "used_by": ["default-human-user"]
  },
  "callback_uri":
    "http://localhost:3000/__nextgen/idp/google/callback",
  "changed": [
    ".zitadel/schemas/default-human-user.json",
    ".zitadel/flows/default-login.json"
  ],
  "client_id": {
    "variable": "GOOGLE_CLIENT_ID",
    "published": "stored"
  },
  "secret": {
    "variable": "GOOGLE_CLIENT_SECRET",
    "published": "stored"
  },
  "next_commands": [
    "npx @zitadel/cli@latest deploy --dry-run",
    "npx @zitadel/cli@latest deploy"
  ]
}`;

// The user schema's properties once the company is added: the default schema
// (packages/config/defaults/default-human-user.json) with the property the
// docs add (apps/docs/content/docs/guides/edit-login-flow.mdx, Collect a new
// field at sign-up).
const USER_PROPERTIES = `"properties": {
  "email": {
    "type": "string",
    "format": "email",
    "x-unique": "project",
    "description": "The user's email address."
  },
  "company": {
    "type": "string",
    "description": "The user's company."
  }
}`;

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

export const HOODS: Record<FeatureSlug, Hood> = {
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
  "passkeys-and-passwords": {
    line: "A step of your login flow offers a passkey through an action. This is the sign-in step once passkeys are on, as the docs give it: email and Continue, or a passkey that signs the user straight in.",
    artifact: <CodeFile title=".zitadel/flows/default-login.json" code={PASSKEY_STEP} />,
  },
  "embedded-login": {
    line: "Setup writes the login into your app as files you own. These are the ones that matter in a Next.js app, as setup wrote them in a recorded run with CLI 0.9.0.",
    artifact: (
      // The files `setup --framework next --server local` committed in the
      // Identity pages' recorded run (showcase/runs.ts), cut to the pages,
      // the proxy and the two files your agent edits.
      <RowList
        title="What setup writes"
        rows={[
          { term: "app/login/page.tsx", text: "The login page." },
          { term: "app/register/page.tsx", text: "The sign-up page." },
          { term: "app/profile/page.tsx", text: "The profile page." },
          { term: "proxy.ts", text: "The Next.js proxy." },
          { term: ".zitadel/schemas/default-human-user.json", text: "Your user model." },
          { term: ".zitadel/flows/default-login.json", text: "Your login flow." },
        ]}
      />
    ),
  },
  "single-sign-on": {
    line: "One command connects a provider, and the change is files in your repo. This is what the docs list it writing, under .zitadel/ and on the project.",
    artifact: (
      // apps/docs/content/docs/guides/social-sign-in.mdx, What the command
      // writes.
      <RowList
        title="What auth-method sso enable writes"
        rows={[
          {
            term: "idps/<slug>.json",
            text: "The connection: protocol, issuer, scopes, claim mapping, and the credentials as references.",
          },
          {
            term: "schemas/<schema>.json",
            text: "The connection added to the user schema's single sign-on providers.",
          },
          {
            term: "flows/<flow>.json",
            text: "The connection offered on the steps that sign in, and steps for a first sign-in and for an email that has an account.",
          },
          {
            term: "Project variables",
            text: "The client ID and the client secret, the secret encrypted.",
          },
        ]}
      />
    ),
  },
  "social-login": {
    line: "One command connects Google, and its JSON result names what it did: the connection's file, the files it changed, and where the credentials went. This is the result the docs give.",
    artifact: <CodeFile title="auth-method sso enable --provider google" code={GOOGLE_RESULT} />,
  },
  permissions: {
    line: "A colleague holds one of three roles on your project, and each includes the one before. This is what each adds, as the docs and the server's permission catalog give it.",
    artifact: (
      // apps/docs/content/docs/concepts/access-and-memberships.mdx (the three
      // roles, each including the one before; invitations come from an
      // admin, manage-project-access.mdx's inv.inviter_not_admin) and
      // docs/design/api/system-permission-catalog.md (user.read needs viewer,
      // user.write editor, user.delete admin on the user's project).
      <RowList
        title="Project roles"
        rows={[
          { term: "viewer", text: "Reads the project and its users." },
          { term: "editor", text: "Also edits users' profiles and attributes." },
          { term: "admin", text: "Also deletes users and invites colleagues." },
        ]}
      />
    ),
  },
  "agent-identity": {
    line: "An agent you ship gets its identity as an application with an OAuth client. This is the client as the API's schema describes it.",
    artifact: (
      // The client of an application in packages/config/meta-schemas/
      // application.json (on main), each field's description cut to what
      // holds for a client registered through the API.
      <RowList
        title="An application's client"
        rows={[
          { term: "client_id", text: "The ID the client presents. Once set, it never changes." },
          {
            term: "type",
            text: "confidential: it runs where a secret can be kept, such as a server.",
          },
          {
            term: "grant_types",
            text: "authorization_code: it signs a user in, back at its redirect URIs.",
          },
          {
            term: "secret",
            text: "Generated by the server and returned once. Only its hash is stored.",
          },
        ]}
      />
    ),
  },
  "user-management": {
    line: "Your user model is a JSON Schema in your repo. These are its properties once your agent adds the company, as the docs add it.",
    artifact: <CodeFile title=".zitadel/schemas/default-human-user.json" code={USER_PROPERTIES} />,
  },
  releases: {
    line: "A release is a snapshot of .zitadel/ in your repo, built from a commit. These are the files it pins, as the docs list them.",
    artifact: (
      // apps/docs/content/docs/guides/deploy.mdx (the files deploy reads)
      // and concepts/releases-and-deployments.mdx (what a release pins).
      <RowList
        title=".zitadel/"
        rows={[
          { term: "schemas/*.json", text: "Your user schemas: the fields each user has." },
          { term: "flows/*.json", text: "Your login flows: each step and where it leads." },
          { term: "policies/*.json", text: "The settings an operation is checked against." },
          { term: "idps/*.json", text: "Your sign-in providers' connections." },
          { term: "branding/", text: "The look of your login." },
        ]}
      />
    ),
  },
  events: {
    line: "Every sign-in check is an event. This is a failed password check as the event list returns it, cut to the fields your agent reads first.",
    artifact: <CodeFile title="auth.check.failed" code={FAILED_CHECK} />,
  },
};
