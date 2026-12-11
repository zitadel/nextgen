// Where the page links to. The docs are another service of the same
// deployment (repo-root vercel.json), so every link is a plain <a>, never
// next/link (AGENTS.md).
// The cloud's production host, for what needs absolute URLs (the changelog's
// feed, the sitemap); a preview deployment's link there as well.
export const origin = "https://preview.zitadel.com";

// Zitadel's MCP server, as the docs' Connect your agent gives it: the
// public cloud's, on preview deployments too.
export const mcpServer = `${origin}/api/v1/mcp`;

export const links = {
  docs: "/docs",
  quickstart: "/docs/get-started/quickstart",
  connectAgent: "/docs/guides/connect-your-agent",
  // Setting up sign-in with a coding agent, and the skills it uses.
  agentSetup: "/docs/get-started/agents",
  // What is free and what is paid, for agents (app/pricing.md/route.ts),
  // and the front page's section that says it to people.
  pricing: "/#pricing",
  pricingMd: "/pricing.md",
  // The cloud's sign-up, the console's unlisted page for it
  // (docs/runbooks/cloud.md, apps/cloud-console/src/screens/sign-up.tsx).
  signUp: "/console/signup",
  // Talking to Zitadel's team, on zitadel.com.
  contact: "https://zitadel.com/contact",
  llms: "/llms.txt",
  // The docs' own llms.txt: every page, with its Markdown URL.
  docsLlms: "/docs/llms.txt",
  changelog: "/changelog",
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
