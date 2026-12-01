import {
  acmeDeployCommand,
  acmeSsoCommand,
  authMethodCommands,
  companyDeployCommand,
  danaSignInsCommand,
  deploymentHistoryCommand,
  dryRunCommand,
  departmentDeployCommand,
  googleSsoCommand,
  userTypeCommands,
  setupCommand,
} from "../commands";
import {
  alexInvitationCommand,
  applicationPublishCommand,
  invitationListCommand,
  oauthDeployCommand,
  oauthEnableCommand,
  policyCommands,
  teamCreateCommand,
  teamDuplicateCommand,
  teamListCommand,
} from "../commands";

// What the CLI printed, for the front page's windows (page.tsx) and the
// feature pages' stories (stories.tsx): recorded on 28 November 2026 with this
// repository's @zitadel/cli 0.9.0 against a local server it started (`start`),
// in a new Next.js app's folder, on a terminal 100 columns wide without
// colour, in this order: setup (with --skip-install), the company asked at
// sign-up committed and deployed, Acme's OpenID Connect provider connected
// with a mock issuer and client, committed and deployed, then that deploy
// rolled back, and the deployments listed.
//
// Dana's sign-ins were recorded on 30 November 2026 the same way, with the
// same CLI 0.9.0 and its server built from this branch, in another new
// Next.js app's folder set up with `--preset passkey-first` and served by its
// dev server: the made-up Dana (dana@example.com) signed up with a passkey in
// Chromium on its virtual authenticator, then, in a browser without that
// passkey, chose to sign in another way and entered a password three times;
// her sign-in events were listed after.
//
// Lines are cut from the output, never reworded; the IDs, hashes and times
// are that run's. Re-record rather than edit when the CLI's output changes
// (AGENTS.md).

/** A command and lines of what it printed. */
export type Run = { command: string; output: readonly string[] };

// The two lines of setup's progress that say what it did.
export const setupRun: Run = {
  command: setupCommand,
  output: ["✔  Patched 34 files (1 unchanged)", "✔  Deployed sha256:60c2a0b1dfb2 to 1 origin"],
};

// The first line of the provider's connection, and the deploy's last word.
export const acmeSsoRuns: readonly Run[] = [
  {
    command: acmeSsoCommand,
    output: ["Acme SSO sign-in is configured locally", "Wrote .zitadel/idps/acme-sso.json"],
  },
  {
    command: acmeDeployCommand,
    output: ["Release sha256:8f6b3ac19736 is now live on http://localhost:3000."],
  },
];

// Dana's sign-in events, newest first: the table as the terminal drew it,
// without its rule, wider than a phone's window, and its closing summary.
// The header is the first line; each row's columns are two or more spaces
// apart.
export const danaSignInsRun: Run = {
  command: danaSignInsCommand,
  output: [
    "  occurred_at                event_type                     check_type",
    "  2026-11-30T18:56:24.849Z   auth.check.failed              Password",
    "  2026-11-30T18:56:21.583Z   auth.check.succeeded           User",
    "  2026-11-30T18:56:12.734Z   auth.check.failed              Password",
    "  2026-11-30T18:56:09.468Z   auth.check.succeeded           User",
    "  2026-11-30T18:55:48.566Z   auth.check.failed              Password",
    "  2026-11-30T18:55:45.297Z   auth.check.succeeded           User",
    "  2026-11-30T18:55:27.472Z   auth.token.issued",
    "  2026-11-30T18:55:27.467Z   auth.attempt.handed_off",
    "  2026-11-30T18:55:27.467Z   auth.check.succeeded           PasskeyRegistration",
    "  2026-11-30T18:55:27.466Z   auth.factor.passkey.enrolled",
    "  2026-11-30T18:55:27.466Z   auth.check.succeeded           User",
  ],
};

// The Identity pages' runs were recorded on 30 November 2026 the same way,
// with @zitadel/cli 0.9.0 and its server built from this repository (the
// agent-a4305 worktree's build), against a local server it started
// (`start --runtime binary`), in a new Next.js app's folder set up with
// `setup --framework next --server local --skip-install`, on a terminal 100
// columns wide without colour, in this order: the company added to the
// schema and the register step as the docs show it, committed and deployed;
// the passkey actions added to the sign-in and sign-up steps as the docs
// show it, committed and deployed; Google connected with a made-up client ID
// and secret, committed and deployed. (No page shows that run's company or
// passkeys any more.)

// Social login's run was recorded on 30 November 2026 with @zitadel/cli
// 0.10.0 as main built it (108502c9cd, the agent-a42a0e worktree's build),
// its server from the same commit (`start --runtime binary`), in a new
// Next.js app's folder, on a terminal 100 columns wide without colour.
// "Acme ID" is made up: oauth2-mock-server 9.3.0 on localhost:9400, with a
// made-up client ID and secret. The schema got given and family names, then
// `auth-method sso enable --provider custom --slug acme-id` connected it,
// deployed. Mapping `department` before the schema had it was the dry run's
// refusal (showcase/acme-mapping.ts); with the property added, the change
// below was dry-run and deployed. Then the app signed people in through Acme
// ID in a browser, each new to it: Riley, with every claim, was created with
// no form; Jordan, with no email, got the register-sso form asking for it;
// Morgan, with email_verified false, got it prefilled; Casey, whose email
// was "casey", got the login's refusal. `user get --json` printed Riley's
// attributes, and her events were user.created, idp.identity_link.created,
// auth.check.succeeded, auth.attempt.handed_off, session.established and
// auth.token.issued.

// The department's mapping and property, dry-run and deployed: each run's
// last line.
export const departmentRuns: readonly Run[] = [
  {
    command: dryRunCommand,
    output: [
      "Would deploy 5 resources (dry run) · project proj_01M8QDA1KHQC91MVSGZ884RFR4 on localhost:8080",
    ],
  },
  {
    command: departmentDeployCommand,
    output: ["Release sha256:081914d5a250 is now live on http://localhost:3000."],
  },
];

// Embedded login's run was recorded on 1 December 2026 with @zitadel/cli
// 0.10.0 as main built it (108502c9cd, the agent-a42a0e worktree's build),
// its server from the same commit (`start --runtime binary`), in a new
// Next.js app's folder set up with `setup --framework next --server local`,
// on a terminal 100 columns wide without colour. In a browser, the made-up
// Robin signed up with a password, then signed in with it in a fresh one;
// `event list --filter correlation_id=…` printed each one's events
// (showcase/login-ownership.ts keeps the sign-in's, and the sign-up's
// challenge). Then each flow was written, committed, dry-run and deployed in
// turn: the passkey-first preset's flow, the email and the password on one
// screen as the docs show it, and setup's flow again; then `branding eject`
// with a made-up mark the app served as its `logo_url`, and `branding eject
// --design minimal --force`, each dry-run and deployed. Their diffs and last
// lines are in showcase/ownership-recording.ts and login-ownership.ts.

// Sign-in methods' run was recorded on 30 November 2026 with @zitadel/cli
// 0.10.0 as main built it (108502c9cd, the agent-a42a0e worktree's build),
// its server from the same commit, against a local server it started
// (`start --runtime binary`), in a new Next.js app's folder, on a terminal
// 100 columns wide without colour. Setup with the passkey-first preset
// deployed passkey and password. Then each combination of passkey, password
// and Google (made-up client ID and secret) was reached in turn, with the
// flow edits the docs ask for, committed, dry-run and deployed: password
// only; password and Google; all three; passkey and Google; passkey only;
// Google only. Each `auth-method` command's last line is kept below; the
// guard's refusals were taken where switching off a method would leave
// none (for passkey and password with the flow's own steps taken out
// first, never deployed).

/** The flips of a method's switch the Sign-in methods run recorded. */
export type Flip =
  | "setup"
  | "passkeyOff"
  | "passkeyOn"
  | "passwordOff"
  | "passwordOn"
  | "googleOn"
  | "googleOff"
  | "passkeyGuard"
  | "passwordGuard"
  | "googleGuard";

// The guard's refusal, its first two lines, as each run printed it.
const NO_WAY_LEFT =
  "Error: .zitadel/schemas/default-human-user.json would have no way to sign in left (E_CONFIRMATION_REQUIRED)";

export const switchboardRuns: Record<Flip, Run> = {
  setup: {
    command: authMethodCommands.setup,
    output: ["✔  Deployed sha256:81b8bf887ff0 to 1 origin"],
  },
  passkeyOff: {
    command: authMethodCommands.passkeyOff,
    output: ["Disabled passkey for default-human-user"],
  },
  passkeyOn: {
    command: authMethodCommands.passkeyOn,
    output: ["Enabled passkey for default-human-user"],
  },
  passwordOff: {
    command: authMethodCommands.passwordOff,
    output: ["Disabled password for default-human-user"],
  },
  passwordOn: {
    command: authMethodCommands.passwordOn,
    output: ["Enabled password for default-human-user"],
  },
  googleOn: {
    command: googleSsoCommand,
    output: [
      "Google sign-in is configured locally · project proj_01M8QBV5MDB5W767SMAG18S3MZ on localhost:8080",
    ],
  },
  googleOff: {
    command: authMethodCommands.googleOff,
    output: ["Removed google from default-human-user"],
  },
  passkeyGuard: {
    command: authMethodCommands.passkeyGuard,
    output: [
      NO_WAY_LEFT,
      "Enable another method first. If the schema's users are only managed through the API, ask a person first: Disable passkey anyway? Nobody will be able to sign in to default-human-user. Re-run with --force only once they agree.",
    ],
  },
  passwordGuard: {
    command: authMethodCommands.passwordOff,
    output: [
      NO_WAY_LEFT,
      "Enable another method first. If the schema's users are only managed through the API, ask a person first: Disable password anyway? Nobody will be able to sign in to default-human-user. Re-run with --force only once they agree.",
    ],
  },
  googleGuard: {
    command: authMethodCommands.googleOff,
    output: [
      NO_WAY_LEFT,
      "Enable another method first. If the schema's users are only managed through the API, ask a person first: Disable google anyway? Nobody will be able to sign in to default-human-user. Re-run with --force only once they agree.",
    ],
  },
};

// The passkey-first setup, for the story's fold: what it did, and its deploy.
export const passkeyFirstRuns: readonly Run[] = [
  {
    command: authMethodCommands.setup,
    output: ["✔  Patched 36 files (1 unchanged)", "✔  Deployed sha256:81b8bf887ff0 to 1 origin"],
  },
];

// User management's run was recorded on 30 November 2026 with @zitadel/cli
// 0.10.0 as main built it (108502c9cd, the agent-a42a0e worktree's build),
// its server from the same commit, against a local server it started
// (`start --runtime binary`), in a new Next.js app's folder set up with
// `setup --framework next --server local --skip-install --non-interactive`,
// on a terminal 100 columns wide without colour, in this order: the company
// added to setup's user schema and required, and the sign-up step asking for
// it, committed (its diff in showcase/company-diff.ts), dry-run and deployed.

// The dry run's last word and the deploy's.
export const companyRuns: readonly Run[] = [
  {
    command: dryRunCommand,
    output: [
      "Would deploy 4 resources (dry run) · project proj_01M8QB197MHYTXTGTZSMQKZNAA on localhost:8080",
    ],
  },
  {
    command: companyDeployCommand,
    output: ["Release sha256:ba0a0a247eaf is now live on http://localhost:3000."],
  },
];

// The dry runs recorded beside it, each edit taken back after (their
// answers in showcase/schema-playground.ts): a date field added and asked,
// and the company made unique, each would deploy the same four resources;
// the company no longer asked, and with it a second required field
// (`aRegion`, then `region`) no step asked for, each stopped.

// User management's partner run was recorded the same day the same way, in
// another app's folder: a partner user type added beside setup's
// (.zitadel/schemas/partner.json, in showcase/user-types.ts) with a flow of
// its own scoped to the partner portal's app
// (.zitadel/flows/partner-login.json), committed, dry-run and deployed; the
// user types listed; a made-up partner, Sam, created; a region added to the
// partner type and deployed; Sam moved to that revision, first with
// --dry-run. Tables are cut to their rows, without their rule.

// The partner type's deploy and the user types it left.
export const partnerRuns: readonly Run[] = [
  {
    command: userTypeCommands.partnerDeploy,
    output: ["Release sha256:188f03d072d5 is now live on http://localhost:3000."],
  },
  {
    command: userTypeCommands.schemaList,
    output: [
      "  id                               objectType   kind          created_at",
      "  sch_01M8Q770EAPDA7EWMS3MRRR8J9   partner      user-schema   2026-11-30T21:54:11Z",
      "  sch_01M8Q760GKSN1B0Z25H6E8NB2R   human-user   user-schema   2026-11-30T21:53:38Z",
    ],
  },
];

// The region deployed, the revisions it left, and Sam's move.
export const revisionRuns: readonly Run[] = [
  {
    command: userTypeCommands.regionDeploy,
    output: ["Release sha256:5e70c4867f39 is now live on http://localhost:3000."],
  },
  {
    command: userTypeCommands.revisions,
    output: [
      "  id                               objectType   kind          created_at",
      "  sch_01M8Q77Z4BVA0FZHFED4HFEADS   partner      user-schema   2026-11-30T21:54:42Z",
      "  sch_01M8Q770EAPDA7EWMS3MRRR8J9   partner      user-schema   2026-11-30T21:54:11Z",
      "  sch_01M8Q760GKSN1B0Z25H6E8NB2R   human-user   user-schema   2026-11-30T21:53:38Z",
    ],
  },
  {
    command: userTypeCommands.moveDryRun,
    output: ["The server would accept this. Nothing changed."],
  },
  {
    command: userTypeCommands.move,
    output: [
      "Updated user user_01M8Q77KQTX7R85RZRR55BGR4G · project proj_01M8Q760AVTB2MF40Z8YBZ3QSR on localhost:8080",
    ],
  },
];

// The deployments since setup, newest first, each with why: the table as the
// terminal drew it, without its closing summary line, which is wider than a
// window.
export const historyRun: Run = {
  command: deploymentHistoryCommand,
  output: [
    "  reason     message                                  deployed_at",
    " ──────────────────────────────────────────────────────────────────────────",
    "  rollback   Wait for Acme to register the callback   2026-11-28T02:17:28Z",
    "  deploy     Connect Acme's single sign-on            2026-11-28T02:16:57Z",
    "  deploy     Ask for the company at sign-up           2026-11-28T02:15:52Z",
    "  deploy     Initial deployment from setup            2026-11-28T02:13:14Z",
  ],
};

// The feature pages' runs for Teams, Permissions, the OAuth server and Agent
// identity, recorded on 30 November 2026 the same way but with @zitadel/cli
// 0.10.0 as main built it (108502c9cd), its server from the same commit, in
// yet another new Next.js app's folder set up with `setup --framework next
// --server local --non-interactive` against it, in this order: Acme's team
// created, a second team named "acme" tried, the teams listed; an invitation
// for the made-up Alex Rivera to view the project, the open invitations
// listed; the OAuth server's switch written and deployed; the made-up support
// assistant registered as an application from an application.json holding
// one confidential client. The invitation's link and the client's secret are
// cut: neither may be shown.

// Acme's team, the refused second try in lower case, and the teams listed:
// the table as the terminal drew it, its header first and each row's columns
// two or more spaces apart.
export const teamsRuns: readonly Run[] = [
  {
    command: teamCreateCommand,
    output: [
      "Created team team_01M8Q16GN0Z7S824YE8B0KDY1D · project proj_01M8Q15VYYBTHDZWSQD78X3C9D on localhost:8080",
    ],
  },
  {
    command: teamDuplicateCommand,
    output: ["Error: a team with this name already exists in the project (E_CONFLICT)"],
  },
  {
    command: teamListCommand,
    output: [
      "  id                                name   status   created_at",
      " ────────────────────────────────────────────────────────────────────────",
      "  team_01M8Q16GN0Z7S824YE8B0KDY1D   Acme   active   2026-11-30T20:09:03Z",
    ],
  },
];

// Alex's invitation, its link cut, and the open invitations: the table as the
// terminal drew it, its header first.
export const alexInvitationRuns: readonly Run[] = [
  {
    command: alexInvitationCommand,
    output: [
      "Whoever opens it gets the viewer role. It expires in 72 hours.",
      "This link is shown only once. Copy it now.",
      "Created inv_01M8Q170KC0T0E31HJKFJRGZ77 · project proj_01M8Q15VYYBTHDZWSQD78X3C9D on localhost:8080",
    ],
  },
  {
    command: invitationListCommand,
    output: [
      "  id                               name          role     status    expires_at",
      " ────────────────────────────────────────────────────────────────────────────────────────",
      "  inv_01M8Q170KC0T0E31HJKFJRGZ77   Alex Rivera   viewer   pending   2026-12-03T20:09:20Z",
    ],
  },
];

// The OAuth server's switch, and its deploy: the new file in its diff, and
// the release's last word.
export const oauthRuns: readonly Run[] = [
  {
    command: oauthEnableCommand,
    output: [
      "Wrote .zitadel/oauth/oauth.json",
      "Enabled the OAuth authorization server in .zitadel/oauth/oauth.json",
    ],
  },
  {
    command: oauthDeployCommand,
    output: [
      "+++ b/.zitadel/oauth/oauth.json",
      "+{",
      '+  "$schema": "../meta/oauth-settings.json",',
      '+  "enabled": true',
      "+}",
      "Release sha256:e12b7973b967 is now live on http://localhost:3000.",
    ],
  },
];

// The support assistant's application as the API answered, without its
// revision, timestamps, grant types and redirect URI, and without the
// client's secret.
export const assistantRun: Run = {
  command: applicationPublishCommand,
  output: [
    "{",
    '  "id": "app_01M8Q1B2WWZP3MR1107V5HHZ1V",',
    '  "slug": "support-assistant",',
    '  "definition": {',
    '    "name": "Support assistant",',
    '    "clients": [',
    "      {",
    '        "slug": "server",',
    '        "client_id": "client_01M8Q1B2WWZP3MR1107YS57V3B",',
    '        "type": "confidential",',
    '        "first_party": false',
    "      }",
    "    ]",
    "  },",
    '  "client_secrets": [',
    "    {",
    '      "client": "server",',
    '      "client_id": "client_01M8Q1B2WWZP3MR1107YS57V3B",',
    "    }",
    "  ]",
    "}",
  ],
};

// Policies' run was recorded on 1 December 2026 with the published
// @zitadel/cli 0.10.0 against a local server it started (`start`), in a new
// Next.js app's folder set up with `setup --framework next --server local
// --skip-install --non-interactive`, without colour. Setup wrote the
// password policy with its default, a minimum length of 15. The test file
// beside it holds the two cases the docs give
// (apps/docs/content/docs/guides/test-policies.mdx, shown in hoods.tsx).
// `policy test` ran once against that policy and once with `min_length`
// lowered to 6 in the file, which was then restored and never deployed. The
// output was captured from the command itself, not from a terminal: lines
// are cut, never reworded, and the failing run's closing line, which names
// the project, is cut.
export const policyTestRuns = {
  pass: {
    command: policyCommands.test,
    output: [
      "auth.factor.password.set  (.zitadel/policies/auth.factor.password.set.json)",
      "  ✓ too short",
      "  ✓ long enough",
      "2 passed",
    ],
  },
  weakened: {
    command: policyCommands.test,
    output: [
      "Error: 1 of 2 policy test cases failed (E_VALIDATION)",
      "auth.factor.password.set  (.zitadel/policies/auth.factor.password.set.json)",
      "  ✗ too short: expected refused (min_length), got allowed",
      "  ✓ long enough",
      "1 passed, 1 failed",
    ],
  },
} satisfies Record<string, Run>;
