import {
  acmeDeployCommand,
  acmeSsoCommand,
  companyDeployCommand,
  danaSignInsCommand,
  deploymentHistoryCommand,
  googleDeployCommand,
  googleSsoCommand,
  passkeyDeployCommand,
  setupCommand,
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
// and secret, committed and deployed.

// The company's deploy: its last word.
export const companyRuns: readonly Run[] = [
  {
    command: companyDeployCommand,
    output: ["Release sha256:74d395eea6c3 is now live on http://localhost:3000."],
  },
];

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
