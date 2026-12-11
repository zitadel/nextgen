// Everything Zitadel does, as the front page shows it to a person and
// /llms.txt tells it to an agent: a term per part, each in the glossary's
// words (docs/design/glossary.md, docs/design/api/identity-model.md), with
// one plain sentence. The page shows only the parts' keywords (`chips`, else
// the term), on the asks and in section 03's index, each linked to its
// platform page, lean, as the founder asked (2026-12-11); the sentences are
// for agents. Applications are what trust
// Zitadel, connections are what Zitadel trusts; a customer's tenant is a
// team. The groups say who a part is about, as the platform's pages do
// (platform.ts).
//
// It describes the release the page goes out with, the MVP (its cut, keep,
// build table): consent for your APIs and MCP servers, delegation,
// decisions, fine-grained authorization, approval with a passkey, team
// connections, Cross App Access, MCP Apps views, destinations and undo are
// built for it on the MVP branch. A part the MVP leaves for later is
// `planned`: SAML and SCIM are on the roadmap (choose-version/features.ts),
// and the OAuth server issues no OpenID Connect ID tokens yet (ADR 082).

import type { FeatureSlug } from "./platform";

export type Part = {
  term: string;
  line: string;
  /** The keywords the front page shows for the part; the term when none. */
  chips?: readonly string[];
  /** The platform page that explains the part, which its keywords link to. */
  page?: FeatureSlug;
  /** Not in the release the page goes out with: tagged Planned. */
  planned?: boolean;
};

export type PartGroup = { heading: string; line: string; parts: readonly Part[] };

export const ZITADEL_DOES: readonly PartGroup[] = [
  {
    heading: "Your users",
    line: "How people sign in to your app.",
    parts: [
      {
        term: "Embedded login",
        page: "embedded-login",
        line: "The sign-in and sign-up screens live in your app, in your brand and your users' language.",
      },
      {
        term: "Sign-in methods",
        page: "sign-in-methods",
        line: "Passkeys, passwords and one-time codes, chosen for each kind of user.",
        chips: ["Passkeys", "Passwords", "One-time codes"],
      },
      {
        term: "Social login",
        page: "social-login",
        line: "People sign in with Google or any other OpenID Connect provider.",
      },
      {
        term: "User schemas",
        page: "user-management",
        line: "Each kind of user has the fields you choose.",
      },
      {
        term: "User import",
        page: "user-management",
        line: "Your agent brings existing users over, passwords included.",
      },
      {
        term: "Branding",
        line: "The login takes your colors, fonts and copy, in every language you serve.",
      },
      {
        term: "Flows and policies",
        page: "policies",
        line: "Flows set the steps of sign-in and sign-up. Policies check the rules, such as how long a password must be.",
        chips: ["Flows", "Policies"],
      },
      {
        term: "Sessions",
        line: "Every sign-in is a session you can look up and end.",
      },
    ],
  },
  {
    heading: "Your customers",
    line: "Business customers and their people.",
    parts: [
      {
        term: "Teams",
        page: "multi-tenancy",
        line: "Each business customer is a team in your project. Invite its people, or let them sign in with their company's SSO.",
        chips: ["Teams", "Invitations"],
      },
      {
        term: "Enterprise SSO",
        page: "enterprise-sso",
        line: "Connect a customer's Okta, Entra ID or Google Workspace over OpenID Connect, and their people sign in with their work accounts.",
        chips: ["Enterprise SSO", "OIDC"],
      },
      {
        term: "Cross App Access",
        line: "A customer's people reach your app from their agents, such as Claude, without signing in again: their identity provider vouches for them with an ID-JAG.",
        chips: ["Cross App Access", "ID-JAG"],
      },
      {
        term: "Roles and grants",
        line: "A grant gives a person or a team a role in your app.",
        chips: ["Roles", "Grants"],
      },
      {
        term: "SAML",
        line: "Customers whose identity provider speaks SAML sign in the same way.",
        planned: true,
      },
      {
        term: "SCIM",
        page: "scim",
        line: "A customer's directory adds and removes the people in their team.",
        planned: true,
      },
    ],
  },
  {
    heading: "Your apps & agents",
    line: "Everything that trusts Zitadel, agents included.",
    parts: [
      {
        term: "OAuth server",
        page: "oauth-server",
        line: "Zitadel is the OAuth 2.1 server on your app's own domain: your other applications sign people in through it with the authorization code flow and PKCE.",
        chips: ["OAuth server", "OAuth 2.1", "PKCE"],
      },
      {
        term: "OpenID Connect provider",
        page: "oauth-server",
        line: "ID tokens, so any application that speaks OpenID Connect signs people in through your project.",
        chips: ["OIDC provider"],
        planned: true,
      },
      {
        term: "APIs and MCP servers",
        line: "Your users' agents sign in to them, and every call carries a token your server checks.",
        chips: ["MCP authorization", "API scopes"],
      },
      {
        term: "Consent",
        line: "Your users see what an agent asks for, allow it, and can take it back at any time.",
      },
      {
        term: "Agents and delegation",
        page: "agent-identity",
        line: "Agents sign in as themselves. One that acts for a user does so under its own name, never as the user, and every event says so.",
        chips: ["Agent identity", "Delegation"],
      },
      {
        term: "Fine-grained authorization",
        line: "Model who may do what with your app's own objects, such as which stores a person may refund in, as relationships between them, and ask Zitadel before each action.",
        chips: ["FGA", "AuthZ checks"],
      },
      {
        term: "Decisions",
        line: "Before a risky action, your API asks Zitadel: allowed, denied, or ask a person first.",
      },
    ],
  },
  {
    heading: "Your project",
    line: "What your agent runs for you.",
    parts: [
      {
        term: "MCP server",
        line: "Your agent sets up and runs your project through Zitadel's MCP server, with a skill for each task.",
        chips: ["MCP server", "Skills"],
      },
      {
        term: "MCP Apps",
        line: "In Claude and other hosts that show MCP Apps, a user, their events and who allowed what appear as cards in the chat.",
      },
      {
        term: "Claim",
        line: "Your agent starts a project without a sign-up. You claim it when you want it in your account.",
      },
      {
        term: "Approvals",
        line: "Once you claim your project, a change that lets people in or locks them out waits until a person approves it with a passkey.",
        chips: ["Passkey approvals"],
      },
      {
        term: "Undo",
        line: "Your agent undoes its last change to your login in one step.",
      },
      {
        term: "Events",
        page: "events",
        line: "Every sign-in, change and decision is an event that names who acted and who allowed it, sent to your webhook or OpenTelemetry collector.",
        chips: ["Events", "Webhooks", "OpenTelemetry"],
      },
      {
        term: "Self-hosting",
        page: "self-hosting",
        line: "The server is open source: run it on your servers with PostgreSQL, or use Zitadel Cloud.",
        chips: ["Open source", "Self-hosting"],
      },
    ],
  },
];

/**
 * The keywords developers search for most, set brighter wherever the front
 * page shows them, so a skimming eye lands on them first (Fable's review,
 * 2026-12-11).
 */
export const SEARCHED: ReadonlySet<string> = new Set([
  "Passkeys",
  "OIDC",
  "ID-JAG",
  "OAuth 2.1",
  "MCP authorization",
  "MCP server",
  "FGA",
]);

/** A keyword the front page shows: the part it names, and whether it is built. */
export type Keyword = { name: string; part: Part };

/**
 * Every keyword of every part, in the order the groups list them: a part's
 * `chips`, or its term when it has none. The asks (ask-rows.ts) and the index
 * (section 03) show only these, so a keyword is planned or linked the same
 * everywhere.
 */
export const KEYWORDS: ReadonlyMap<string, Keyword> = new Map(
  ZITADEL_DOES.flatMap(({ parts }) =>
    parts.flatMap((part) =>
      (part.chips ?? [part.term]).map((name) => [name, { name, part }] as const),
    ),
  ),
);

/** The keyword of that name; a name no part has is a mistake in the page's copy. */
export function keyword(name: string): Keyword {
  const found = KEYWORDS.get(name);
  if (!found) {
    throw new Error(`No part of Zitadel has the keyword "${name}" (zitadel-does.ts)`);
  }
  return found;
}
