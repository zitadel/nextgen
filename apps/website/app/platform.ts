// The platform's features, a page each under /platform/ (feature-story.tsx,
// or feature-page.tsx until a page moves), in the groups the header's
// Platform menu shows (nav.ts), and the overview that lists them at
// /platform; the front page's section 02, the footer, the sitemap and
// /llms.txt read them from here too. FEATURES lists them group by group, in
// FEATURE_GROUPS' order. The names follow docs/design/glossary.md: a
// customer's tenant is a team, never an organization (§9–10).

export type FeatureSlug =
  | "user-management"
  | "passkeys-and-passwords"
  | "social-login"
  | "embedded-login"
  | "teams"
  | "single-sign-on"
  | "scim"
  | "permissions"
  | "oauth-server"
  | "agent-identity"
  | "releases"
  | "events";

export type FeatureGroup = "Identity" | "B2B" | "Access" | "Control";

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

export const FEATURE_GROUPS: readonly FeatureGroup[] = ["Identity", "B2B", "Access", "Control"];

/** The overview of every feature, by group (app/platform/page.tsx). */
export const PLATFORM = {
  path: "/platform",
  name: "Platform",
  title: "Every piece your agent can run.",
  line: "How people sign in, what each of your customers gets, who can do what, and every change. Each piece has a page of its own.",
  metaTitle: "User management, passkeys, B2B teams, single sign-on and OAuth — Zitadel",
  description:
    "User management, passkeys and passwords, social login, embedded login, teams, single sign-on, permissions, an OAuth server, releases and events, with SCIM and agent identity planned: the pieces of Zitadel your agent can run.",
} as const;

export const FEATURES: readonly Feature[] = [
  {
    slug: "user-management",
    group: "Identity",
    name: "User management",
    title: "Your user model, your fields.",
    line: "Describe the fields you need, and sign-up asks for them. Invite people, or bring them over from the system you run today.",
    metaTitle: "User management with custom fields — Zitadel",
    description:
      "Describe the fields your users need in a schema, and sign-up asks for them. Invite colleagues to your project with a link.",
    related: ["teams", "scim"],
  },
  {
    slug: "passkeys-and-passwords",
    group: "Identity",
    name: "Passkeys & passwords",
    title: "Sign-in your users finish.",
    line: "Passkeys, passwords and the accounts people already have, on screens in your app.",
    metaTitle: "Authentication with passkeys, passwords and social sign-in — Zitadel",
    description:
      "Passkeys, passwords and the accounts people already have, on sign-in screens in your app that your agent sets up and changes.",
    related: ["embedded-login", "social-login"],
  },
  {
    slug: "social-login",
    group: "Identity",
    name: "Social login",
    title: "Sign in with the accounts people already have.",
    line: "Google or any OpenID Connect provider, added in one change.",
    metaTitle: "Social login with Google and any OpenID Connect provider — Zitadel",
    description:
      "Let people sign in with Google or any OpenID Connect provider, added to your sign-in screens in one change.",
    related: ["single-sign-on", "passkeys-and-passwords"],
  },
  {
    slug: "embedded-login",
    group: "Identity",
    name: "Embedded login",
    title: "Your login, in your code.",
    line: "The screens live in your app and take your brand. Change a field or a step like any other code.",
    metaTitle: "Embedded login: UI components in your app — Zitadel",
    description:
      "Login, sign-up and profile screens that live in your app and take your brand. Change a field or a step like any other code.",
    related: ["passkeys-and-passwords", "user-management"],
  },
  {
    slug: "teams",
    group: "B2B",
    name: "Teams",
    title: "Give every customer its own team.",
    line: "Each customer is a team inside your one project, with its own people.",
    // The one place "organizations" stays: the word people search for.
    metaTitle: "Teams for B2B SaaS: multi-tenant organizations — Zitadel",
    description:
      "Give every customer of your B2B app its own team inside one project: a name only it has, its own people, and a record that stays when it leaves.",
    related: ["single-sign-on", "permissions"],
  },
  {
    slug: "single-sign-on",
    group: "B2B",
    name: "Single sign-on",
    title: "Let every customer bring their own sign-in.",
    line: "Connect a customer's identity provider, and their people sign in with their work accounts.",
    metaTitle: "Single sign-on (SSO) for B2B apps — Zitadel",
    description:
      "Connect a customer's OpenID Connect provider, and their people sign in to your app with their work accounts.",
    related: ["teams", "scim"],
  },
  {
    slug: "scim",
    group: "B2B",
    name: "SCIM",
    // Nothing of it is built yet.
    status: "planned",
    title: "Let your customers' directories keep your users current.",
    line: "When a customer adds or removes someone in Okta or Entra ID, your app will hear about it.",
    metaTitle: "SCIM provisioning from Okta and Entra ID, on the roadmap — Zitadel",
    description:
      "SCIM provisioning from your customers' directories is planned for Zitadel Next. Today single sign-on creates each person at their first sign-in, and Zitadel v4 has SCIM now.",
    related: ["single-sign-on", "teams"],
  },
  {
    slug: "permissions",
    group: "Access",
    name: "Permissions",
    title: "Decide who can change your project.",
    line: "Give each colleague viewer, editor or admin access to your Zitadel project, and take it away again.",
    metaTitle: "Viewer, editor and admin roles for your project — Zitadel",
    description:
      "Give colleagues viewer, editor or admin access to your Zitadel project with a link or a grant, set when it ends, and take it away again.",
    related: ["teams", "events"],
  },
  {
    slug: "oauth-server",
    group: "Access",
    name: "OAuth server",
    title: "An OAuth server at your app's own address.",
    line: "Turn it on with one switch, and declare your other apps as its clients, each in a file in your repo.",
    metaTitle: "OAuth authorization server at your app's own domain — Zitadel",
    description:
      "Turn on an OAuth authorization server at your app's own address with one switch, and declare your other apps as its clients, each in a file in your repo.",
    related: ["embedded-login", "agent-identity"],
  },
  {
    slug: "agent-identity",
    group: "Access",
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
    slug: "releases",
    group: "Control",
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
    group: "Control",
    name: "Events",
    title: "Ask what happened.",
    line: "Sign-ins, changes and API requests are recorded as events. Your agent reads them and tells you why.",
    metaTitle: "Audit log of sign-ins, changes and API requests — Zitadel",
    description:
      "Sign-ins, changes and API requests are recorded as events. Ask your agent why someone couldn't sign in, and it reads the events and tells you.",
    related: ["releases", "user-management"],
  },
];

/** The page of a feature, on this host. */
export function featurePath(slug: FeatureSlug): string {
  return `/platform/${slug}`;
}

/** The feature with `slug`. */
export function featureOf(slug: FeatureSlug): Feature {
  const feature = FEATURES.find((candidate) => candidate.slug === slug);
  if (!feature) {
    throw new Error(`No feature ${slug}`);
  }
  return feature;
}
