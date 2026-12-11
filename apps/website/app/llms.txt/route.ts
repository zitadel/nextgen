import { commands, deployCommand, dryRunCommand, folderCommand, skillsCommand } from "../commands";
import { links, mcpServer } from "../links";
import { QUESTIONS, SENTENCE } from "../message";
import { FEATURES, featurePath } from "../platform";
import { PRICING_TITLE } from "../pricing";
import { sessions } from "../showcase/sessions";
import { ZITADEL_DOES } from "../zitadel-does";

// The host's llms.txt (llmstxt.org), in the front page's order: what the
// preview is and the MCP server, everything Zitadel does (zitadel-does.ts,
// as the front page says it), the way to its pricing (/pricing.md), the
// questions about it and what is not supported yet. Then the CLI, which the
// preview ran on before the MCP server and the docs still start with: its
// commands, what they leave behind and how to change it. Then the site's
// feature pages and where an agent reads on. The files come from the
// recorded session (showcase/sessions.ts) and the pages from platform.ts, so
// the pages and this file never disagree. The docs keep the index of their
// own pages at /docs/llms.txt. Served at /llms.txt through a rewrite of its
// own in the repo-root vercel.json (AGENTS.md).
const files = sessions
  .flatMap(({ scaffold }) => scaffold?.entries ?? [])
  .map(({ path, note }) => `- \`${path}\`: ${note}`)
  .join("\n");

// The platform's pages. A feature not built yet says so after its name, as
// its Planned tag does.
const featurePages = FEATURES.map(
  ({ slug, name, status, line }) =>
    `- [${name}](${featurePath(slug)})${status === "planned" ? " (planned)" : ""}: ${line}`,
);

// Everything Zitadel does, as the front page's section 03 names it
// (zitadel-does.ts): a heading per group, a line per part.
const does = ZITADEL_DOES.map(
  (group) =>
    `### ${group.heading}\n\n${group.line}\n\n${group.parts
      .map(({ term, line, planned }) => `- **${term}**${planned ? " (planned)" : ""}: ${line}`)
      .join("\n")}`,
).join("\n\n");

// The questions about Zitadel Next as a whole, as message.ts has them.
const questions = QUESTIONS.map(({ question, answer }) => `- **${question}** ${answer}`);

const body = `# Zitadel (developer preview)

> ${SENTENCE} This is the preview of the next Zitadel: APIs, tools and packages still change.

Your agent sets up and runs a project through Zitadel's MCP server, \`${mcpServer}\` ([how to connect](${links.connectAgent}.md)). The server hands your agent a skill for each task, such as adding sign-in to a Next.js app, protecting an MCP server or connecting a customer's Okta. A change that lets people in or locks them out waits until a person approves it with a passkey on Zitadel's own page.

## What Zitadel does

Applications are what trust Zitadel: your app, your APIs and MCP servers, and the agents around them. Connections are what Zitadel trusts, such as a customer's Okta. A business customer is a team in your project.

${does}

## Pricing

${PRICING_TITLE} What is free and what is paid: [pricing.md](${links.pricingMd}).

## Questions

${questions.join("\n")}

## Not supported yet

- OpenID Connect ID tokens: the OAuth server issues access and refresh tokens with authorization code and PKCE, not ID tokens.
- Account linking: a social sign-in never links to an existing account. A user with a password account who signs in with Google lands on "You already have an account" every time.
- Password recovery: the login has no "forgot password" step, because the server sends no email yet (the dev inbox, ADR 050, and recovery, ADR 038, are still proposals).

## The CLI

Before the MCP server, the preview ran on a CLI, and the docs below still start there. It runs Zitadel locally (Node.js 24 or newer) in a new folder for a Next.js app. Every Zitadel command takes \`--non-interactive --json\` and prints one JSON envelope on stdout:

\`\`\`sh
${[folderCommand, ...commands].join("\n")}
\`\`\`

\`start\` runs Zitadel on the machine; users, passwords and sessions live there, not in the app. \`setup\` writes these files into the app, and \`npm run dev\` serves the login:

${files}

To change the user model or the login flow, edit those files and commit \`.zitadel/\` (a release records the commit it was built from, and the commit's subject is its message), then publish the change: \`${dryRunCommand}\` shows what changes, \`${deployCommand}\` makes it live. To match a brand, set the login's \`--zl-*\` design tokens on \`zitadel-login\` in the app's own stylesheet, and restyle its card, fields and buttons with \`::part()\`.

The repository's skills for the CLI install into a skills-compatible agent with \`${skillsCommand}\`.

## Feature pages

${featurePages.join("\n")}

## Docs

- [Docs index](/docs/llms.txt): every page of the docs, with its Markdown URL
- [Full docs](/docs/llms-full.txt): every page except the API operations, in one file
- [Quickstart](/docs/get-started/quickstart.md): from an empty folder to working local auth
- [Agent setup](/docs/get-started/agents.md): the CLI's JSON contract and the browser proof
- [Connect your agent](/docs/guides/connect-your-agent.md): connect to an existing cloud project through MCP and inspect its users and events
- [Flows and schemas](/docs/concepts/flows-and-schemas.md): how login flows, user schemas and the generated UI relate
- [Edit the login flow](/docs/guides/edit-login-flow.md): change what the login asks for and which flow an app runs
- [Deploy](/docs/guides/deploy.md): edit the local configuration, preview it and deploy it as a release
- [Add social sign-in](/docs/guides/social-sign-in.md): "Sign in with Google" or any OpenID Connect provider, with \`zitadel auth-method sso enable\`
- [Customize the login design](/docs/guides/customize-design.md): the stable tokens and CSS parts, or a starter design with your branding, published as a revision
- [Docs MCP server](/docs/api/mcp): the tools search, list_pages and get_page

## Optional

- [Run Zitadel locally](/docs/guides/local-runtime.md): how the CLI starts and stores local Zitadel state
- [Configuration as code](/docs/concepts/repo-config.md): how the app's auth configuration stays reviewable
- [Choose a version](/choose-version): what the next version has next to Zitadel v4, and which to pick
- [Source](https://github.com/zitadel/nextgen): the repository on GitHub
- [Vision](https://github.com/zitadel/nextgen/blob/main/VISION.md): the four pillars and where each stands
- [Zitadel v4](https://zitadel.com): the current release, for production
`;

export const revalidate = false;

export function GET() {
  return new Response(body);
}
