// Everything Zitadel does, as the front page's section 01 explains it to a
// person and /llms.txt to an agent: a term per part, each in the glossary's
// words (docs/design/glossary.md, docs/design/api/identity-model.md), with
// one plain sentence. Applications are what trust Zitadel, connections are
// what Zitadel trusts; a customer's tenant is a team. The groups say who a
// part is about, as the platform's pages do (platform.ts).
//
// It describes the release the page goes out with, the MVP (its cut, keep,
// build table): consent for your APIs and MCP servers, delegation,
// decisions, approval with a passkey, team connections, Cross App Access,
// destinations and undo are built for it on the MVP branch. A part the MVP
// leaves for later is `planned`.

export type Part = {
  term: string;
  line: string;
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
        line: "The sign-in and sign-up screens live in your app, in your brand and your users' language.",
      },
      {
        term: "Sign-in methods",
        line: "Passkeys, passwords and one-time codes, chosen for each kind of user.",
      },
      {
        term: "Social login",
        line: "People sign in with Google or any other OpenID Connect provider.",
      },
      {
        term: "Users",
        line: "Each kind of user has the fields you choose, and your agent can bring existing users over with their passwords.",
      },
      {
        term: "Sessions",
        line: "Every sign-in is a session you can look up and end.",
      },
      {
        term: "Flows and policies",
        line: "Flows set the steps of sign-in and sign-up. Policies check the rules, such as how long a password must be.",
      },
    ],
  },
  {
    heading: "Your customers",
    line: "Business customers and their people.",
    parts: [
      {
        term: "Teams",
        line: "Each business customer is a team in your project. Invite its people, or let them sign in with their company's SSO.",
      },
      {
        term: "Enterprise SSO",
        line: "Connect a customer's Okta, Entra ID or Google Workspace to their team, and their people sign in with their work accounts.",
      },
      {
        term: "Cross App Access",
        line: "A customer's people reach your app from their agents, such as Claude, without signing in again: their identity provider vouches for them.",
      },
      {
        term: "Roles and grants",
        line: "A grant gives a person or a team a role in your app.",
      },
      {
        term: "SCIM",
        line: "A customer's directory adds and removes the people in their team.",
        planned: true,
      },
    ],
  },
  {
    heading: "Your applications",
    line: "Everything that trusts Zitadel, agents included.",
    parts: [
      {
        term: "OAuth server",
        line: "Zitadel is the OAuth server on your app's own domain, so your other applications sign people in through it. OpenID Connect ID tokens come next.",
      },
      {
        term: "APIs and MCP servers",
        line: "Your users' agents sign in to them, and every call carries a token your server checks.",
      },
      {
        term: "Consent",
        line: "Your users see what an agent asks for, allow it, and can take it back at any time.",
      },
      {
        term: "Agents and delegation",
        line: "Agents sign in as themselves. One that acts for a user does so under its own name, never as the user, and every event says so.",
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
        line: "Your agent sets up and runs your project through Zitadel's MCP server.",
      },
      {
        term: "Claim",
        line: "Your agent starts a project without a sign-up. You claim it when you want it in your account.",
      },
      {
        term: "Approvals",
        line: "Once you claim your project, a change that lets people in or locks them out waits until a person approves it with a passkey.",
      },
      {
        term: "Undo",
        line: "Your agent undoes its last change to your login in one step.",
      },
      {
        term: "Events",
        line: "Every sign-in, change and decision is an event that names who acted and who allowed it, sent to your webhook or OpenTelemetry collector.",
      },
      {
        term: "Self-hosting",
        line: "The server is open source: run it on your servers with PostgreSQL, or use Zitadel Cloud.",
      },
    ],
  },
];
