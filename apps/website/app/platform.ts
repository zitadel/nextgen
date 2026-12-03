// The platform's pages, a page each at /platform/<slug>, in four groups
// named for who they are about (AGENTS.md): your users, your customers,
// your apps and agents, your project. A page is placed by who is signing
// in, never by protocol, so OpenID Connect has a job in three groups: a
// social account (your users), a customer's provider (your customers) and
// your other apps (your apps and agents). No group has an overview page: a
// heading in the menu is enough, and a page of its own repeated its
// features. The header's Platform menu (nav.ts), the front page's section
// 02, the footer, the sitemap and /llms.txt read them from here. /platform
// itself redirects to section 02 (next.config.ts). FEATURES lists them
// group by group, in FEATURE_GROUPS' order. The names follow
// docs/design/glossary.md: a customer's tenant is a team, never an
// organization (§9–10).

export type FeatureSlug =
  | "sign-in-methods"
  | "social-login"
  | "embedded-login"
  | "user-management"
  | "multi-tenancy"
  | "enterprise-sso"
  | "scim"
  | "saml"
  | "project-access"
  | "policies"
  | "oauth-server"
  | "authorization"
  | "agent-identity"
  | "releases"
  | "events"
  | "self-hosting";

export type FeatureGroup = "Your users" | "Your customers" | "Your apps & agents" | "Your project";

export type Feature = {
  slug: FeatureSlug;
  group: FeatureGroup;
  /** Its one name, wherever the site names it: menu, front page, page, footer, /llms.txt. */
  name: string;
  /**
   * `planned` while it is not built: it keeps its place in the lists, tagged
   * Planned (PlannedTag in sections.tsx), "(planned)" in /llms.txt.
   */
  status?: "planned";
  /**
   * Prototype B: a planned feature Zitadel v4 has today, as Choose a
   * version's table says (choose-version/features.ts). Wherever the Planned
   * tag shows, the In v4 tag (V4Tag in sections.tsx) shows beside it; its
   * page says so under its title (V4Note) and over its closing
   * (FeatureRequest, cta.tsx).
   */
  inV4?: boolean;
  /** The page's H1. */
  title: string;
  /** The line under it. */
  line: string;
  /** The page's title tag, worded as people search for it. */
  metaTitle: string;
  /** The page's description for search engines and shares. */
  description: string;
  /** Two features beside it, its page's Related. */
  related: readonly [FeatureSlug, FeatureSlug];
};

/** The groups, in the menu's order. */
export const FEATURE_GROUPS: readonly FeatureGroup[] = [
  "Your users",
  "Your customers",
  "Your apps & agents",
  "Your project",
];

export const FEATURES: readonly Feature[] = [
  {
    slug: "sign-in-methods",
    group: "Your users",
    name: "Sign-in methods",
    title: "Choose how your users sign in.",
    line: "Passkeys and passwords, switched on for each kind of user. Zitadel checks every one on its server.",
    metaTitle: "Passkey and passwordless authentication — Zitadel",
    description:
      "Passkeys and passwords for your app, switched on for each kind of user in your repo. Zitadel checks every one on its server, and every sign-up for bots.",
    related: ["policies", "social-login"],
  },
  {
    slug: "social-login",
    group: "Your users",
    name: "Social login",
    title: "Sign in with the accounts people already have.",
    line: "Google or any OpenID Connect provider, added in one change, with what the provider knows in your own fields.",
    metaTitle: "Social login with Google and any OpenID Connect provider — Zitadel",
    description:
      "Let people sign in with Google or any OpenID Connect provider, added in one change, and fill your own user fields from what the provider sends.",
    related: ["enterprise-sso", "sign-in-methods"],
  },
  {
    slug: "embedded-login",
    group: "Your users",
    name: "Embedded login",
    title: "You own the experience. Zitadel owns the security.",
    line: "The screens live in your app, in your brand and your flow. Zitadel's server checks every answer, decides the next screen and issues the session.",
    metaTitle: "Embedded login: UI components in your app — Zitadel",
    description:
      "Sign-in and sign-up screens in your app, in your brand and with your own steps, while Zitadel's server checks every answer, stops bot sign-ups and issues the session.",
    related: ["sign-in-methods", "releases"],
  },
  {
    slug: "user-management",
    group: "Your users",
    name: "User management",
    title: "You decide what a user is.",
    line: "Each kind of user is a JSON Schema in your repo: its fields, the required and unique ones, and how it signs in. Change it like code, and move existing users when you're ready.",
    metaTitle: "User management with custom user schemas — Zitadel",
    description:
      "Describe each kind of user as a JSON Schema in your repo, with its own fields and ways to sign in. Every change is a new version, and existing users move when you say.",
    related: ["multi-tenancy", "events"],
  },
  {
    slug: "multi-tenancy",
    group: "Your customers",
    name: "Multi-tenancy",
    title: "One project. A team for every customer.",
    line: "Each customer is a team inside your one project, with its own people.",
    // The one place "organizations" stays: the word people search for.
    metaTitle: "Multi-tenancy for B2B SaaS: customer organizations as teams — Zitadel",
    description:
      "Sell your software to companies: every customer gets its own team inside one project, with a name only it has, its own people, and a record that stays when it leaves.",
    related: ["enterprise-sso", "project-access"],
  },
  {
    slug: "enterprise-sso",
    group: "Your customers",
    // "Enterprise" says whose sign-in it is: a customer's own provider coming
    // into your app. Zitadel as the provider for your other apps is the
    // OAuth server's page, which "single sign-on" alone could also mean.
    name: "Enterprise SSO",
    title: "Let every customer bring their own sign-in.",
    line: "Connect a customer's identity provider, and their people sign in with their work accounts.",
    metaTitle: "Single sign-on (SSO) for B2B apps — Zitadel",
    description:
      "Connect a customer's OpenID Connect provider, and their people sign in to your app with their work accounts.",
    related: ["multi-tenancy", "scim"],
  },
  {
    slug: "scim",
    group: "Your customers",
    name: "SCIM",
    // Nothing of it is built yet.
    status: "planned",
    // features.ts: "SCIM 2.0 provisioning", available in v4.
    inV4: true,
    title: "A customer's directory keeps its team current.",
    line: "When a customer adds or removes someone in Okta or Entra ID, that person will join or leave the customer's team in your app.",
    metaTitle: "SCIM provisioning from Okta and Entra ID, on the roadmap — Zitadel",
    description:
      "SCIM provisioning is planned: a customer's directory adds people to its team in your app and removes them again. Today enterprise SSO creates each person at their first sign-in.",
    related: ["enterprise-sso", "multi-tenancy"],
  },
  {
    slug: "saml",
    group: "Your customers",
    name: "SAML",
    // Neither side is built: a customer's SAML provider, nor Zitadel as a
    // SAML provider for other apps (choose-version/features.ts: SAML
    // identity providers and SAML 2.0 identity provider, both on the
    // roadmap, both in v4).
    status: "planned",
    inV4: true,
    title: "Sign-in for customers on SAML.",
    line: "Many companies' sign-in still speaks SAML. Their people will sign in to your app with it, and your apps that need SAML will sign in through yours.",
    metaTitle: "SAML single sign-on for B2B apps, on the roadmap — Zitadel",
    description:
      "SAML is planned: connect a customer's SAML identity provider so their people sign in with their work accounts, and use Zitadel as the SAML provider for apps that need it.",
    related: ["enterprise-sso", "scim"],
  },
  {
    slug: "oauth-server",
    group: "Your apps & agents",
    // Both protocols in the name, so nobody has to guess that Zitadel is the
    // OpenID Connect provider for your other apps too (the founder,
    // 2026-12-02). The address keeps its first, shorter slug.
    name: "OAuth & OIDC server",
    title: "Your other apps sign in through yours.",
    line: "Zitadel is an OAuth 2.1 and OpenID Connect server at your app's own address. Each app that connects is a client you declare in a file in your repo.",
    metaTitle: "OAuth 2.1 and OpenID Connect server at your app's own domain — Zitadel",
    description:
      "Zitadel is your OAuth 2.1 and OpenID Connect server: your other apps sign people in through your app's own address, and each one is a client you declare in a file in your repo.",
    related: ["embedded-login", "agent-identity"],
  },
  {
    slug: "agent-identity",
    group: "Your apps & agents",
    name: "Agent identity",
    // Most of it is not built; drop this line once it ships.
    status: "planned",
    title: "Give the agents you ship their own identity.",
    line: "For the agents you build into your product, not the one that runs Zitadel for you. Today each can be an app with its own client.",
    metaTitle: "Identity for the AI agents you ship — Zitadel",
    description:
      "Planned: identity for the AI agents you build into your product. Today each can be an app of its own, with its own OAuth client.",
    related: ["oauth-server", "events"],
  },
  {
    slug: "authorization",
    group: "Your apps & agents",
    // Roles for your app's users, which your app checks: not Project access,
    // which is who of your colleagues may change the project. What ships is
    // project administration roles only (choose-version/features.ts: roles
    // and grants, partial; in v4).
    name: "Authorization",
    status: "planned",
    inV4: true,
    title: "Decide what each user may do in your app.",
    line: "Roles you define for your app, given to users and to whole customer teams, and in the token your app checks.",
    metaTitle: "Roles and authorization for your app's users, on the roadmap — Zitadel",
    description:
      "Authorization is planned: define your app's roles, give them to users and to customer teams, and read them from the token your app checks.",
    related: ["multi-tenancy", "oauth-server"],
  },
  {
    slug: "project-access",
    group: "Your project",
    // Not "Permissions": that reads as roles for your app's users, and this
    // is who of your colleagues may change the project.
    name: "Project access",
    title: "Decide who can change your project.",
    line: "Give each colleague viewer, editor or admin access to your Zitadel project, and take it away again.",
    metaTitle: "Viewer, editor and admin roles for your project — Zitadel",
    description:
      "Give colleagues viewer, editor or admin access to your Zitadel project with a link or a grant, set when it ends, and take it away again.",
    related: ["multi-tenancy", "events"],
  },
  {
    slug: "policies",
    group: "Your project",
    name: "Policies",
    title: "Set the rules. Zitadel checks them.",
    line: "A policy is a check before something happens: how long a password must be, how a sign-up is protected. You set it in your repo and test it before it applies.",
    metaTitle: "Password policy and sign-up protection, tested like code — Zitadel",
    description:
      "A policy is a rule Zitadel checks before an operation runs. Set how long a password must be and how sign-ups are protected from bots, and test each rule before it applies.",
    related: ["releases", "sign-in-methods"],
  },
  {
    slug: "releases",
    group: "Your project",
    name: "Releases",
    title: "Every change is a release you can roll back.",
    line: "Your agent's changes go live as releases. Read each as a diff before it ships, and roll back to the one before.",
    metaTitle: "Auth configuration as code: diff, deploy and roll back — Zitadel",
    description:
      "Your sign-in's configuration lives in your repo and goes live as releases. Review each change as a diff before it ships, and roll back to the release before.",
    related: ["events", "embedded-login"],
  },
  {
    slug: "events",
    group: "Your project",
    name: "Events",
    title: "See what your users do, and ask why.",
    line: "Every sign-in, session, change and API request is a structured event. Follow one person or one customer, or ask your agent why.",
    metaTitle: "Audit log of sign-ins, changes and API requests — Zitadel",
    description:
      "Sign-ins, changes and API requests are recorded as events. Ask your agent why someone couldn't sign in, and it reads the events and tells you.",
    related: ["releases", "user-management"],
  },
  {
    slug: "self-hosting",
    group: "Your project",
    name: "Self-hosting",
    title: "Run it on your servers, or in our cloud.",
    line: "One command starts Zitadel on your machine. In production it runs on your own servers with PostgreSQL, or in Zitadel Cloud.",
    metaTitle: "Self-hosted, open-source authentication with PostgreSQL — Zitadel",
    description:
      "Zitadel is open source and runs where you decide: on your machine with one command, on your own servers with PostgreSQL, or in Zitadel Cloud, with the same configuration everywhere.",
    related: ["releases", "policies"],
  },
];

/** The feature with `slug`. */
export function featureOf(slug: FeatureSlug): Feature {
  const feature = FEATURES.find((candidate) => candidate.slug === slug);
  if (!feature) {
    throw new Error(`No feature ${slug}`);
  }
  return feature;
}

/** The page of a feature, on this host. */
export function featurePath(slug: FeatureSlug): string {
  return `/platform/${slug}`;
}
