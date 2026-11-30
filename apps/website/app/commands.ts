// The local preview with the published CLI, as the README's quick start runs
// it and the docs' quickstart without its optional `doctor` (AGENTS.md), in a
// new folder for the app: start, setup for a Next.js app, the app's dev
// server. The session the showcase was recorded from (showcase/sessions.ts)
// ran the same, with `doctor` first. /get-started's walkthrough and the
// front page's start window, in its terminal tab, show them as numbered steps
// (`quickstart`), with the folder as their terminal's title, and the
// showcase's first two steps start and setup; /llms.txt hands them to agents
// after the folder's command; the footer offers start.
export const appFolder = "myapp";
// The folder as the windows' title bars show it.
export const appPath = `~/${appFolder}`;
export const folderCommand = `mkdir ${appFolder} && cd ${appFolder}`;
export const startCommand = "npx @zitadel/cli@latest start";
export const setupCommand = "npx @zitadel/cli@latest setup --framework next --server local";

export const devCommand = "npm run dev";

export const commands = [startCommand, setupCommand, devCommand];

// The same commands, each with what it does.
export const quickstart = [
  { label: "Start Zitadel on your machine", command: startCommand },
  { label: "Add sign-in to your app", command: setupCommand },
  { label: "Run your app", command: devCommand },
] as const;

// What publishes a change to the user model or the login flow, as steps 3
// and 4 run it and /llms.txt tells agents.
export const dryRunCommand = "npx @zitadel/cli@latest deploy --dry-run";
export const deployCommand = "npx @zitadel/cli@latest deploy";

// The skills of this repository, for any skills-compatible coding agent
// (README.md): the router skill, the CLI's, and one per framework SDK and
// component.
export const skillsCommand = "npx skills add zitadel/nextgen --full-depth";

// The ask that has your agent add sign-in once it has the skills, as a
// person types it to the agent.
export const signInAsk = "Add sign-in to my app.";

// The prompt the front page's Copy prompt for your agent copies: the skills,
// whose router skill is named `zitadel` (skills/zitadel/SKILL.md) and routes
// setup to the CLI's, then the ask.
export const agentPrompt = `Set up Zitadel in this app. Run \`${skillsCommand}\`, then use the Zitadel skill to add sign-in.`;

// What the start window's ask types through, the sign-in first: an ask for
// each thing your agent can turn on, as a person types it.
export const agentAsks = [
  signInAsk,
  "Add passkeys to sign-up.",
  "Connect Acme's Okta for single sign-on.",
  "Give each customer its own team and admins.",
  "Let support read users, but not change them.",
  "Protect our MCP server with OAuth.",
  "Sync Acme's people from Entra with SCIM.",
  "Let our booking agent act for a user, with their consent.",
  "Who changed the password policy last week?",
] as const;

// The quickstart with your agent, the front page's start window's first tab:
// the skills, then the ask (`ask`, at the agent's prompt, not the shell's),
// which types through `asks`.
export const agentQuickstart = [
  { label: "Give your agent Zitadel's skills", command: skillsCommand },
  { label: "Ask it", command: signInAsk, ask: true, asks: agentAsks },
] as const;

// What the phase pages' Try it offers, as the docs and the CLI skill
// (apps/cli/skills/zitadel-cli/SKILL.md) spell each command; a placeholder in
// angle brackets is the reader's to fill.
export const policyTestCommand = "npx @zitadel/cli@latest policy test";
export const rollbackCommand = "npx @zitadel/cli@latest deployment rollback";
export const grantListCommand = "npx @zitadel/cli@latest grant list";
export const grantDeleteCommand = "npx @zitadel/cli@latest grant delete <grant_id>";
export const userEventsCommand = "npx @zitadel/cli@latest event list --filter user_id=<user-id>";
export const userSignInsCommand = `${userEventsCommand} --filter category=auth`;
export const actorEventsCommand = "npx @zitadel/cli@latest event list --filter actor_id=<user-id>";
export const correlationEventsCommand =
  "npx @zitadel/cli@latest event list --filter correlation_id=<id>";
export const failedRequestsCommand =
  "npx @zitadel/cli@latest event list --filter status_class=4xx --filter status_class=5xx";

// What the feature pages' Try it offers, spelled the same way.
export const passkeyEnableCommand = "npx @zitadel/cli@latest auth-method passkey enable";
export const googleEnableCommand =
  "npx @zitadel/cli@latest auth-method sso enable --provider google";
export const googleDisableCommand =
  "npx @zitadel/cli@latest auth-method sso disable --provider google";
export const customSsoCommand = "npx @zitadel/cli@latest auth-method sso enable --provider custom";
export const idpListCommand = "npx @zitadel/cli@latest idp list";
export const grantCreateCommand =
  "npx @zitadel/cli@latest grant create --relation viewer --user-identifier <email>";
export const membersCommand = "npx @zitadel/cli@latest api listProjectMembers";
export const userListCommand = "npx @zitadel/cli@latest user list";
export const invitationCommand = "npx @zitadel/cli@latest invitation create --relation admin";
// A customer is a team in the project (`team --help`).
export const teamCreateCommand = "npx @zitadel/cli@latest team create --name Acme";
export const teamListCommand = "npx @zitadel/cli@latest team list";
export const teamGetCommand = "npx @zitadel/cli@latest team get <team_id>";
export const teamDeactivateCommand = "npx @zitadel/cli@latest team deactivate <team_id>";
// Applications go through the API, which `api` calls by operation (`api --help`).
export const apiListCommand = "npx @zitadel/cli@latest api ls";
export const applicationPublishCommand =
  "npx @zitadel/cli@latest api publishApplication --file application.json";
export const applicationGetCommand = "npx @zitadel/cli@latest api getApplication <application_id>";

// What the front page's recorded runs ran (showcase/runs.ts), as they ran
// them: a customer's OpenID Connect provider, the client secret piped in as
// the CLI asks; its deploy; and the deployments since setup, with why.
export const acmeSsoCommand =
  "npx @zitadel/cli@latest auth-method sso enable --provider custom --slug acme-sso --display-name 'Acme SSO' --issuer https://sso.acme.example --client-id abc123 --non-interactive < secret.txt";
export const acmeDeployCommand = `npx @zitadel/cli@latest deploy -m "Connect Acme's single sign-on"`;
export const deploymentHistoryCommand =
  "npx @zitadel/cli@latest deployment list --fields metadata.reason,metadata.message,deployed_at";
// What the front page's Investigate story ran (showcase/runs.ts): the made-up
// Dana's sign-ins, `userSignInsCommand` with her ID from that run and the
// fields that say what each check was.
export const danaSignInsCommand =
  "npx @zitadel/cli@latest event list --filter user_id=user_01M8PWZQKNYZHFCW3GCCJ9E3PG --filter category=auth --fields occurred_at,event_type,payload.check_type";
