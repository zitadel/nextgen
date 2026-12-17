import { commands, deployCommand, dryRunCommand, folderCommand, skillsCommand } from "../commands";
import { CLASSIC, QUESTIONS, SENTENCE, TWO_PRODUCTS } from "../message";
import { FEATURES, featurePath } from "../platform";
import { sessions } from "../showcase/sessions";

// The host's llms.txt (llmstxt.org): what the preview is, the commands, what
// they leave behind and how to change it, the questions about it, the site's
// platform pages, then where an agent reads on. The files come
// from the recorded session (showcase/sessions.ts) and the pages from
// platform.ts, so the pages and this file never disagree. The docs keep the index of their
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

// The questions about the product as a whole, word for word (message.ts).
const questions = QUESTIONS.map(({ question, answer }) => `- **${question}** ${answer}`);

const body = `# Zitadel (developer preview)

> ${SENTENCE} One terminal session gives an app a local Zitadel with login, registration, and profile pages, and the user model, the login flow, and the styling are files in the app's repo. ${TWO_PRODUCTS} It is in developer preview: APIs, CLI flags and packages still change.

Run it locally with the published CLI (Node.js 24 or newer), in a new folder for a Next.js app. Every Zitadel command takes \`--non-interactive --json\` and prints one JSON envelope on stdout:

\`\`\`sh
${[folderCommand, ...commands].join("\n")}
\`\`\`

\`start\` runs Zitadel on the machine; users, passwords and sessions live there, not in the app. \`setup\` writes these files into the app, and \`npm run dev\` serves the login:

${files}

To change the user model or the login flow, edit those files and commit \`.zitadel/\` (a release records the commit it was built from, and the commit's subject is its message), then publish the change: \`${dryRunCommand}\` shows what changes, \`${deployCommand}\` makes it live. To match a brand, set the login's \`--zl-*\` design tokens on \`zitadel-login\` in the app's own stylesheet, and restyle its card, fields and buttons with \`::part()\`.

Install the Zitadel skills into a skills-compatible agent: \`${skillsCommand}\`.

## Not supported yet

- Account linking: a social sign-in never links to an existing account. A user with a password account who signs in with Google lands on "You already have an account" every time.
- Password recovery: the login has no "forgot password" step, because the server sends no email yet (the dev inbox, ADR 050, and recovery, ADR 038, are still proposals).
- OpenID Connect provider for other apps: the OAuth issuer supports authorization code with PKCE and refresh tokens. It does not issue OIDC ID tokens.

## Questions

${questions.join("\n")}

## Platform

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
- [Product overview](/product): the features at a glance and what your agent can be handed
- [Pricing](/pricing): the plans in our cloud; self-hosting is free
- [Which Zitadel?](/choose-version): what this product has next to ${CLASSIC}, and which to pick
- [${CLASSIC} overview](/classic): Zitadel's other product, its customers' links and our support commitment
- [Source](https://github.com/zitadel/nextgen): the repository on GitHub
- [Vision](https://github.com/zitadel/nextgen/blob/main/VISION.md): the four pillars and where each stands
- [${CLASSIC}](https://zitadel.com): Zitadel's other product, formerly Zitadel v4, for SAML, SCIM and production SLAs today
`;

export const revalidate = false;

export function GET() {
  return new Response(body);
}
