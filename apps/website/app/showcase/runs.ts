import {
  acmeDeployCommand,
  acmeSsoCommand,
  danaSignInsCommand,
  deploymentHistoryCommand,
  googleDeployCommand,
  googleSsoCommand,
  partnerDeployCommand,
  passkeyDeployCommand,
  schemaListCommand,
  setupCommand,
} from "../commands";
import {
  alexInvitationCommand,
  applicationPublishCommand,
  invitationListCommand,
  oauthDeployCommand,
  oauthEnableCommand,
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
// and secret, committed and deployed. (That run also added the company to
// the sign-up first; no page shows it any more.)

// The passkeys' deploy: its last word.
export const passkeyRuns: readonly Run[] = [
  {
    command: passkeyDeployCommand,
    output: ["Release sha256:96edf5d8f35d is now live on http://localhost:3000."],
  },
];

// Google's connection, the lines that say where its secret and its file
// went, and the deploy's last word.
export const googleRuns: readonly Run[] = [
  {
    command: googleSsoCommand,
    output: ["Published GOOGLE_CLIENT_SECRET to the project", "Wrote .zitadel/idps/google.json"],
  },
  {
    command: googleDeployCommand,
    output: ["Release sha256:b04b78fc4a16 is now live on http://localhost:3000."],
  },
];

// User management's run was recorded on 30 November 2026 with @zitadel/cli
// 0.10.0 as main built it (108502c9cd, the agent-a42a0e worktree's build),
// its server from the same commit, against a local server it started
// (`start --runtime binary`), in a new Next.js app's folder set up with
// `setup --framework next --server local --skip-install --non-interactive`,
// on a terminal 100 columns wide without colour, in this order: a partner
// user type added beside setup's (.zitadel/schemas/partner.json, in
// showcase/user-model.ts) with a flow of its own scoped away from the
// project default (.zitadel/flows/partner-login.json), committed, dry-run and
// deployed; the user types listed; a made-up partner, Sam, created; a region
// added to the partner type and deployed; Sam moved to that revision, first
// with --dry-run.

// The partner type's deploy, its last word, and the user types listed: the
// table as the terminal drew it, its header first, without its rule.
export const partnerRuns: readonly Run[] = [
  {
    command: partnerDeployCommand,
    output: ["Release sha256:188f03d072d5 is now live on http://localhost:3000."],
  },
  {
    command: schemaListCommand,
    output: [
      "  id                               objectType   kind          created_at",
      "  sch_01M8Q770EAPDA7EWMS3MRRR8J9   partner      user-schema   2026-11-30T21:54:11Z",
      "  sch_01M8Q760GKSN1B0Z25H6E8NB2R   human-user   user-schema   2026-11-30T21:53:38Z",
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
