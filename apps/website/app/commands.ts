// The local preview with the published CLI, as the README's quick start runs
// it and the docs' quickstart without its optional `doctor` (AGENTS.md), in a
// new folder for the app: start, setup for a Next.js app, the app's dev
// server. The recorded session (showcase/sessions.ts) ran the same, with
// `doctor` first. The front page's start window, in its terminal tab, shows
// them as numbered steps (`quickstart`), with the folder as its terminal's
// title; /llms.txt hands them to agents after the folder's command; the
// footer offers start.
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

// What publishes a change to the user model or the login flow, as the
// recorded session ran it and /llms.txt tells agents.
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
// each thing your agent can do today, as a person types it; nothing planned
// (platform.ts' `status`).
export const agentAsks = [
  signInAsk,
  "Add passkeys to sign-up.",
  "Connect Acme's Okta for single sign-on.",
  "Give each customer its own team.",
  "Let support read users, but not change them.",
  "Why couldn't Dana sign in yesterday?",
] as const;

// What each ask ships, in a word or two: the hero's title ends on the one of
// the ask the start window types (hero-subject.tsx). One for every ask, each
// something that works today, and never a word that promises more than its
// ask does: reading users is user management, not roles for your app.
const askSubjects = {
  [signInAsk]: "sign-in",
  "Add passkeys to sign-up.": "passkeys",
  "Connect Acme's Okta for single sign-on.": "SSO",
  "Give each customer its own team.": "multi-tenancy",
  "Let support read users, but not change them.": "user management",
  "Why couldn't Dana sign in yesterday?": "audit trails",
} satisfies Record<(typeof agentAsks)[number], string>;

/** The asks' subjects, in the asks' order. */
export const agentAskSubjects = agentAsks.map((ask) => askSubjects[ask]);

// The quickstart with your agent, the front page's start window's first tab:
// the skills, then the ask (`ask`, at the agent's prompt, not the shell's),
// which types through `asks`.
export const agentQuickstart = [
  { label: "Give your agent Zitadel's skills", command: skillsCommand },
  { label: "Ask it", command: signInAsk, ask: true, asks: agentAsks },
] as const;

// What the front page's You stay in charge offers, as the docs and the CLI
// skill (apps/cli/skills/zitadel-cli/SKILL.md) spell it.
export const rollbackCommand = "npx @zitadel/cli@latest deployment rollback";
// The newest events of the project, as the front page's Audit card shows it.
export const eventListCommand = "npx @zitadel/cli@latest event list";
// What the Teams and Agent identity pages' recorded runs ran
// (showcase/runs.ts): a customer is a team in the project (`team --help`);
// applications go through the API, which `api` calls by operation
// (`api --help`).
export const teamCreateCommand = "npx @zitadel/cli@latest team create --name Acme";
export const teamListCommand = "npx @zitadel/cli@latest team list";
export const applicationPublishCommand =
  "npx @zitadel/cli@latest api publishApplication --file application.json";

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

// What Sign-in methods' recorded run ran to connect Google
// (showcase/runs.ts), as it ran it: a made-up client ID, the secret piped in.
export const googleSsoCommand =
  "npx @zitadel/cli@latest auth-method sso enable --provider google --client-id 1234-abc.apps.googleusercontent.com --non-interactive < secret.txt";

// What Social login's recorded run deployed (showcase/runs.ts): the
// department mapped from Acme ID, after `dryRunCommand`.
export const departmentDeployCommand = `npx @zitadel/cli@latest deploy -m "Fill the department from Acme ID"`;

// What the feature pages' recorded runs ran for Teams, Permissions, the OAuth
// server and Agent identity (showcase/runs.ts), as they ran them: a second
// team named like Acme but in lower case, the invitation for the made-up
// Alex Rivera and the open invitations, the OAuth server's switch and its
// deploy. Acme's team is `teamCreateCommand`, the list `teamListCommand`, the
// support assistant's application `applicationPublishCommand`.
export const teamDuplicateCommand = "npx @zitadel/cli@latest team create --name acme";
export const alexInvitationCommand =
  "npx @zitadel/cli@latest invitation create --name 'Alex Rivera' --relation viewer --non-interactive";
export const invitationListCommand = "npx @zitadel/cli@latest invitation list";
export const oauthEnableCommand = "npx @zitadel/cli@latest settings oauth enable";
export const oauthDeployCommand = `npx @zitadel/cli@latest deploy -m 'Let the admin dashboard sign in through the app'`;

// What Sign-in methods' recorded run ran (showcase/runs.ts), as it ran
// them: setup with the passkey-first preset, then each method switched on or
// off in the user schema, the guard's refusals among them. Shown, never
// copied, so none of them is a snippet (analytics.ts).
export const authMethodCommands = {
  setup:
    "npx @zitadel/cli@latest setup --framework next --server local --preset passkey-first --skip-install --non-interactive",
  passkeyOff: "npx @zitadel/cli@latest auth-method passkey disable",
  passkeyOn: "npx @zitadel/cli@latest auth-method passkey enable",
  passwordOff: "npx @zitadel/cli@latest auth-method password disable --non-interactive",
  passwordOn: "npx @zitadel/cli@latest auth-method password enable",
  googleOff: "npx @zitadel/cli@latest auth-method sso disable --provider google --non-interactive",
  passkeyGuard: "npx @zitadel/cli@latest auth-method passkey disable --non-interactive",
} as const;

// What User management's recorded run ran (showcase/runs.ts), as it ran it:
// the required company deployed, after `dryRunCommand`.
export const companyDeployCommand = `npx @zitadel/cli@latest deploy -m "Require the company at sign-up"`;

// What User management's partner run ran (showcase/runs.ts), as it ran it,
// shown in its sections' folds and never offered to copy: the partner type
// deployed, the user types and their revisions listed, the region added and
// deployed, and Sam moved to its revision, with a dry run first.
export const userTypeCommands = {
  partnerDeploy: `npx @zitadel/cli@latest deploy -m "Add a partner user type with its own fields"`,
  schemaList: "npx @zitadel/cli@latest schema list",
  regionDeploy: `npx @zitadel/cli@latest deploy -m "Ask partners for their region"`,
  revisions: "npx @zitadel/cli@latest schema list --filter revisions=equals:all",
  moveDryRun:
    "npx @zitadel/cli@latest user update user_01M8Q77KQTX7R85RZRR55BGR4G --schema sch_01M8Q77Z4BVA0FZHFED4HFEADS --attributes region=EMEA --dry-run",
  move: "npx @zitadel/cli@latest user update user_01M8Q77KQTX7R85RZRR55BGR4G --schema sch_01M8Q77Z4BVA0FZHFED4HFEADS --attributes region=EMEA",
} as const;

// What Policies' recorded run ran (showcase/runs.ts): the cases beside the
// password policy, checked by the server. Shown, never copied, so it is no
// snippet (analytics.ts).
export const policyCommands = {
  test: "npx @zitadel/cli@latest policy test",
} as const;
