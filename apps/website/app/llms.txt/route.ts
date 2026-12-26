import { commands, deployCommand, dryRunCommand, folderCommand, skillsCommand } from "../commands";
import { sessions } from "../showcase/sessions";

// The host's llms.txt (llmstxt.org): what the preview is, the commands, what
// they leave behind and how to change it, then where an agent reads on. The
// files come from the showcase's data (showcase/sessions.ts), so the page and
// this file never disagree. The docs keep the index of their own pages at
// /docs/llms.txt. Served at /llms.txt through a rewrite of its own in the
// repo-root vercel.json (AGENTS.md).
const files = sessions
  .flatMap(({ scaffold }) => scaffold?.entries ?? [])
  .map(({ path, note }) => `- \`${path}\`: ${note}`)
  .join("\n");

const body = `# Zitadel (developer preview)

> Your login in one minute. Zitadel is open-source auth for users, services, and AI agents that lives in the app's repo: one terminal session gives an app a local Zitadel and a project, the app's SDK renders the login, registration, and profile pages, and the user model, the sign-in rules, and the styling are files in the repo. This is the preview of the next Zitadel: APIs, CLI flags and packages still change.

Run it locally with the published CLI (Node.js 24 or newer), in a new Next.js app. Every Zitadel command takes \`--non-interactive --json\` and prints one JSON envelope on stdout:

\`\`\`sh
${[folderCommand, ...commands].join("\n")}
\`\`\`

\`start\` runs Zitadel on the machine; users, passwords and sessions live there, not in the app. \`project create\` creates the project for the app's URL and writes these files into the app, and \`deploy\` makes its login configuration live:

${files}

To change the user model, what sign-up asks for or the sign-in rules, edit those files and commit \`.zitadel/\` (a release records the commit it was built from, and the commit's subject is its message), then publish the change: \`${dryRunCommand}\` shows what changes, \`${deployCommand}\` makes it live. The options of the login component choose its screens, such as \`steps="one"\` for the email and the password at once. To match a brand, set the login's \`--zl-*\` design tokens on \`zitadel-login\` in the app's own stylesheet, and restyle its card, fields and buttons with \`::part()\`.

The CLI adds no code to the app. To add the login, follow the SDK page for the framework, or have an agent do it with the \`zitadel-add-login\` skill: a Zitadel server's MCP endpoint (\`/api/v1/mcp\`) serves it with the SDK skills, and \`${skillsCommand}\` installs the same skills into a skills-compatible agent. \`npm run dev\` then serves the login.

## Not supported yet

- Account linking: a social sign-in never links to an existing account. A user with a password account who signs in with Google with the same email is asked for the password or passkey every time.
- Password recovery: the login has no "forgot password" step, because the server sends no email yet (the dev inbox, ADR 050, and recovery, ADR 038, are still proposals).

## Docs

- [Docs index](/docs/llms.txt): every page of the docs, with its Markdown URL
- [Full docs](/docs/llms-full.txt): every page except the API operations, in one file
- [Quickstart](/docs/get-started/quickstart.md): from an empty folder to working local auth
- [Agent setup](/docs/get-started/agents.md): the skills over MCP, the CLI's JSON contract and the browser proof
- [SDKs](/docs/sdks.md): add the login to an app, one page per framework
- [User schemas and sign-in](/docs/concepts/user-schemas.md): how the user schema and the policies decide what the login asks for
- [Change what the login asks for](/docs/guides/change-the-login.md): the fields of sign-up, the ways to sign in and the login's options
- [Deploy](/docs/guides/deploy.md): edit the local configuration, preview it and deploy it as a release
- [Add social sign-in](/docs/guides/social-sign-in.md): "Sign in with Google" or any OpenID Connect provider, with \`zitadel connection add\`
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
