// The local preview with the published CLI, as the README's quick start runs
// it and the docs' quickstart without its optional `doctor` (AGENTS.md), in a
// new Next.js app's folder: start, the project for the app's dev origin, its
// first deploy. The CLI adds no code: the agent's zitadel-add-login skill, or
// the SDK's docs, add the login to the app, and the app's dev server serves it.
// The hero shows them, with the folder as its terminal's title, and the
// showcase's first two steps start and project create; /llms.txt hands them
// to agents after the folder's command; the footer offers start.
export const appFolder = "myapp";
// The folder as the windows' title bars show it.
export const appPath = `~/${appFolder}`;
export const folderCommand = `npx create-next-app@latest ${appFolder} --yes && cd ${appFolder}`;
export const startCommand = "npx @zitadel/cli@latest start";
// --public-prefix NEXT_PUBLIC_ because the folder is a Next.js app: its
// browser code reads the project id and publishable key under that prefix,
// and project create cannot be run again in a linked folder to add them.
export const projectCreateCommand =
  "npx @zitadel/cli@latest project create --origin http://localhost:3000 --public-prefix NEXT_PUBLIC_ --server local";
export const firstDeployCommand =
  'npx @zitadel/cli@latest deploy --message "Default configuration"';

export const commands = [startCommand, projectCreateCommand, firstDeployCommand];

// What publishes a change to the user model or the login flow, as steps 3
// and 4 run it and /llms.txt tells agents.
export const dryRunCommand = "npx @zitadel/cli@latest deploy --dry-run";
export const deployCommand = "npx @zitadel/cli@latest deploy";

// The skills of this repository, for any skills-compatible coding agent
// (README.md): the router skill, zitadel-add-login, the CLI's, and one per
// framework SDK and component. A server's MCP endpoint serves the same ones.
export const skillsCommand = "npx skills add zitadel/nextgen --full-depth";
