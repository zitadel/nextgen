// Where the page links to. The docs are another service of the same
// deployment (repo-root vercel.json), so every link is a plain <a>, never
// next/link (AGENTS.md).
// The cloud's production host, for what needs absolute URLs (the changelog's
// feed, the sitemap); a preview deployment's link there as well.
export const origin = "https://preview.zitadel.com";

export const links = {
  docs: "/docs",
  quickstart: "/docs/get-started/quickstart",
  connectAgent: "/docs/guides/connect-your-agent",
  // The cloud's sign-up, the console's unlisted page for it
  // (docs/runbooks/cloud.md, apps/cloud-console/src/screens/sign-up.tsx).
  signUp: "/console/signup",
  // The console's sign-in, for the header's Sign in.
  signIn: "/console/login",
  // Zitadel v4 keeps its own sign-in, registration and docs on zitadel.com's
  // current paths (projects' launch plan): absolute, since the v4 app, not this
  // one, answers them.
  v4SignIn: "https://zitadel.com/signin",
  v4Register: "https://zitadel.com/register",
  v4Docs: "https://zitadel.com/docs",
  // The page for Zitadel v4 customers (zitadel-v4/page.tsx).
  forV4: "/zitadel-v4",
  // Talking to Zitadel's team, on zitadel.com.
  contact: "https://zitadel.com/contact",
  llms: "/llms.txt",
  changelog: "/changelog",
  pricing: "/pricing",
  // The console of the cloud this page is served from, where a team upgrades.
  console: "/console/",
  chooseVersion: "/choose-version",
  github: "https://github.com/zitadel/nextgen",
  issues: "https://github.com/zitadel/nextgen/issues",
  // The invite to Zitadel's Discord, which has the nextgen channel: a link to
  // the channel itself assumes the reader has already joined.
  discord: "https://zitadel.com/chat",
  releases: "https://github.com/zitadel/nextgen/releases",
  changelogFeed: "/changelog/feed.xml",
  zitadel: "https://zitadel.com",
  // The split licensing (repo-root LICENSING.md) and how to report a
  // vulnerability (SECURITY.md, which /.well-known/security.txt follows).
  licensing: "https://github.com/zitadel/nextgen/blob/main/LICENSING.md",
  security: "https://github.com/zitadel/nextgen/blob/main/SECURITY.md",
  // Zitadel's trust center: its audits, reports and policies.
  trust: "https://zitadel.com/trust",
  // Zitadel's policies, on zitadel.com.
  privacy: "https://zitadel.com/docs/legal/policies/privacy-policy",
  terms: "https://zitadel.com/docs/legal/terms-of-service",
} as const;
