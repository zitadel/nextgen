import { skillsCommand } from "../commands";

// The host's llms.txt (llmstxt.org): what the preview is, how an agent
// connects to it and changes how users sign in, then where an agent reads on.
// The docs keep the index of their own pages at /docs/llms.txt. Served at
// /llms.txt through a rewrite of its own in the repo-root vercel.json
// (AGENTS.md).
const body = `# Zitadel (developer preview)

> The identity platform built for agents. Agents integrate it, operate it, and act through it. This is the preview of the next Zitadel: APIs and packages still change.

Connect to the Zitadel MCP server, for example with Claude Code:

\`\`\`sh
claude mcp add --transport http zitadel https://preview.zitadel.com/api/v1/mcp
\`\`\`

Sign in when the client asks. Then \`getMyUser\` says who you act for, \`listMyProjects\` the projects they can act on, and \`createProject\` makes a new one. The server's skills are resources of the MCP server: read \`skill://zitadel-project/SKILL.md\` first, \`skill://zitadel-login-config/SKILL.md\` before you change how users sign in, and \`skill://zitadel-nextjs/SKILL.md\` to add sign-in to a Next.js app.

How a project's users sign in is its login config: \`getLoginConfig\` reads it, \`applyLoginConfig\` changes it and it is live on every origin of the project when the call returns, \`undoLoginConfig\` goes back one change. There is no build, release or deploy step. Secrets such as an identity provider's client secret are secret variables (\`setVariables\`) that the login config names as \`\${{ NAME }}\`.

Install the Zitadel skills into a skills-compatible agent: \`${skillsCommand}\`.

## Not supported yet

- Account linking: a social sign-in never links to an existing account. A user with a password account who signs in with Google lands on "You already have an account" every time.
- Password recovery: the login has no "forgot password" step, because the server sends no email yet (the dev inbox, ADR 050, and recovery, ADR 038, are still proposals).

## Docs

- [Docs index](/docs/llms.txt): every page of the docs, with its Markdown URL
- [Full docs](/docs/llms-full.txt): every page except the API operations, in one file
- [Quickstart](/docs/get-started/quickstart.md): connect an agent and add sign-in to an app
- [Connect an agent](/docs/guides/connect-an-agent.md): sign-in, tool sets and what the agent may do
- [Change how users sign in](/docs/guides/login-config.md): read, apply and undo the login config
- [Flows and schemas](/docs/concepts/flows-and-schemas.md): how login flows, user schemas and the generated UI relate
- [Customize the login design](/docs/guides/customize-design.md): the stable tokens and CSS parts, or a starter design with your branding
- [Docs MCP server](/docs/api/mcp): the tools search, list_pages and get_page

## Optional

- [Run Zitadel yourself](/docs/get-started/self-host.md): the server on your machine or your infrastructure
- [Choose a version](/choose-version): what the next version has next to Zitadel v4, and which to pick
- [Source](https://github.com/zitadel/nextgen): the repository on GitHub
- [Vision](https://github.com/zitadel/nextgen/blob/main/VISION.md): the four pillars and where each stands
- [Zitadel v4](https://zitadel.com): the current release, for production
`;

export const revalidate = false;

export function GET() {
  return new Response(body);
}
