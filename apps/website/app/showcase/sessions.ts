import { appPath, deployCommand, dryRunCommand, setupCommand, startCommand } from "../commands";
import type { Page, Screen, Session } from "./types";

// The login's screens the steps show, drawn live from its atoms
// (login-preview.tsx) in the default template's English copy
// (packages/components/src/orchestrator/locales/en.ts), with the fields the
// recorded session's pages had: the sign-in setup serves, step by step to
// signed in, the registration form before and after the schema change, and
// the sign-in after the flow change, which the brand step themes.
const email = {
  label: "Email",
  type: "email",
  placeholder: "you@example.com",
  required: true,
} as const;

const signIn: Screen = {
  title: "Sign in",
  subtitle: "Enter your email to continue",
  fields: [email],
  action: "Continue",
  nav: { lead: "Don't have an account? ", link: "Sign up" },
};

const register: Screen = {
  title: "Create your account",
  subtitle: "Enter your details to get started",
  fields: [email],
  action: "Continue with password",
  nav: { lead: "Already have an account? ", link: "Sign in" },
};

const password = { label: "Password", type: "password", required: true } as const;

const enterPassword: Screen = {
  title: "Sign in",
  subtitle: "Enter your password",
  fields: [password],
  action: "Sign in",
  nav: signIn.nav,
};

const signInWithPassword: Screen = { ...signIn, fields: [email, password] };

// The flow's last step; its action is the signed-in page's, back to the start.
const done: Screen = { title: "You're signed in", fields: [], action: "Sign out" };

// The default login flow, identifier → password → done, at the URL setup's
// login page serves it; the front page's Sign-in shows it too.
export const login: Page = { url: "localhost:3000/login", screens: [signIn, enterPassword, done] };

const registration: Page = { url: "localhost:3000/register", screens: [register] };

// The login once Acme's single sign-on is connected: the identifier step
// offers its provider under the action, as default.liquid places it, by the
// slug and the display name the front page's recorded run gave it
// (showcase/runs.ts). A custom OpenID Connect provider has no catalog
// template, so its button has no mark.
export const loginWithAcmeSso: Page = {
  url: login.url,
  screens: [{ ...signIn, providers: [{ id: "acme-sso", name: "Acme SSO" }] }, enterPassword, done],
};

// The login after the flow change, the identifier step asking for the
// password too.
const loginAfterFlowChange: Page = { url: login.url, screens: [signInWithPassword, done] };

// The Identity pages' before and after, each the change its recorded run
// deployed (showcase/runs.ts), drawn as default.liquid draws it.

// Sign-up once the company is required: the property's name made readable
// is its label (the docs' Collect a new field at sign-up), required as the
// schema makes it, and marked as the change (User management's picture).
export const registrationWithRequiredCompany = {
  before: registration,
  after: {
    url: registration.url,
    screens: [{ ...register, fields: [email, { label: "Company", required: true, marked: true }] }],
  },
} satisfies { before: Page; after: Page };

// Sign-in once Google is connected: its button, with Google's mark, under
// the action on the identifier and password steps, and the password step's
// line for a step with providers (password.description.sso).
const google = [{ id: "google", name: "Google", template: "google" }] as const;
export const loginWithGoogle = {
  before: login,
  after: {
    url: login.url,
    screens: [
      { ...signIn, providers: google },
      {
        ...enterPassword,
        subtitle: "Enter your password or continue with your sign-in provider",
        providers: google,
      },
      done,
    ],
  },
} satisfies { before: Page; after: Page };

/** Which sign-in methods a user schema has on: a key of ENTRY_SCREENS. */
export type MethodSet = "P" | "W" | "G" | "PW" | "PG" | "WG" | "PWG";

// The passkey-first preset's entry step (packages/config/defaults/presets/
// passkey-first/login.json): no fields, the passkey as its primary action,
// "Sign in another way" to the email and password steps as a secondary one,
// and the register link, in the copy of en.ts' passkey-first keys. A step
// with providers asks for its `.description.sso`, which passkey-first has
// none of, so its line stays the passkey's.
const passkeyFirst: Screen = {
  title: "Sign in",
  subtitle: "Use your passkey to continue",
  fields: [],
  action: "Continue with passkey",
  secondary: "Sign in another way",
  nav: signIn.nav,
};

// The login's first screen for each set of methods Sign-in methods' recorded
// run deployed (showcase/runs.ts), each flow's entry step as default.liquid
// draws it: the passkey-first step while a passkey is on, without its way to
// the password steps once passwords are off and with no primary action once
// passkeys are too; the email step while only passwords are; Google's button
// under the primary action wherever Google is on.
export const ENTRY_SCREENS: Record<MethodSet, Screen> = {
  PW: passkeyFirst,
  PWG: { ...passkeyFirst, providers: google },
  P: { ...passkeyFirst, secondary: undefined },
  PG: { ...passkeyFirst, secondary: undefined, providers: google },
  G: { ...passkeyFirst, action: undefined, secondary: undefined, providers: google },
  W: signIn,
  WG: { ...signIn, providers: google },
};

// A recorded quickstart session, from zitadel/new-website's narrative
// redesign (its homepage's terminalSection), re-recorded on 10 November 2026
// with @zitadel/cli 0.5.0, the quickstart's commands: the first step is what
// that session's start printed; the second the files its setup wrote (the
// rest it summed up as "env, project config, the editable user schema and
// login flow"), which /llms.txt lists; the next two its recorded diffs and
// command output, each change committed before its dry run and each deploy's
// digest cut short. Re-record rather than edit when the CLI changes
// (AGENTS.md).
export const sessions: Session[] = [
  {
    label: "Start Zitadel",
    description:
      "`start` runs Zitadel on your machine. Users, passwords and sessions live there, not in your app.",
    recording: {
      title: appPath,
      command: startCommand,
      output: ["Local Zitadel server is ready"],
    },
  },
  {
    label: "Add the login",
    description:
      "`setup` writes the login pages into your app, with your user model and login flow as files beside them. `npm run dev` serves them.",
    scaffold: {
      root: appPath,
      command: setupCommand,
      entries: [
        { path: "app/login/page.tsx", note: "Login page", page: login },
        { path: "app/register/page.tsx", note: "Registration page", page: registration },
        { path: "app/profile/page.tsx", note: "Profile page" },
        { path: "proxy.ts", note: "Next.js proxy" },
        {
          path: ".zitadel/schemas/default-human-user.json",
          note: "User model",
          highlight: true,
        },
        { path: ".zitadel/flows/default-login.json", note: "Login flow", highlight: true },
      ],
      rest: "+ package.json, .env.local, zitadel.json and more",
    },
    result: login,
  },
  {
    label: "Add a field",
    description:
      "Add a property to the user schema, ask for it on the registration step, commit, do a dry run, deploy. The form shows it.",
    ask: "Ask for the company at sign-up.",
    artifact: {
      files: [
        {
          path: ".zitadel/schemas/default-human-user.json",
          lines: [
            { type: "context", text: '      "x-unique": "project"' },
            { type: "added", text: "    }," },
            { type: "added", text: '    "company": {' },
            { type: "added", text: '      "type": "string",' },
            { type: "added", text: '      "description": "The user\'s company."' },
            { type: "context", text: "    }" },
          ],
        },
        {
          path: ".zitadel/flows/default-login.json",
          lines: [
            { type: "context", text: '      "fields": [' },
            { type: "removed", text: '        "email"' },
            { type: "added", text: '        "email",' },
            { type: "added", text: '        "company"' },
            { type: "context", text: "      ]," },
          ],
        },
      ],
      commands: [
        {
          command: dryRunCommand,
          output: "Would deploy 3 resources (dry run)",
        },
        {
          command: deployCommand,
          output:
            "Deployed 3 resources\nRelease sha256:a2807ed6b3c4 is now live on http://localhost:3000.",
        },
      ],
    },
    result: {
      url: registration.url,
      before: registration.screens,
      screens: [{ ...register, fields: [email, { label: "Company" }] }],
    },
  },
  {
    label: "Change the flow",
    description:
      "Change what a step asks for and where it goes next, commit, do a dry run, deploy. The login follows.",
    ask: "Ask for email and password on one screen.",
    artifact: {
      // After the change the identifier step asks for the password too: its
      // pill shows it, or the flow would look like it lost the password.
      graph: {
        before: ["identifier", "password", "done"],
        after: [{ name: "identifier", adds: "password" }, "done"],
      },
      files: [
        {
          path: ".zitadel/flows/default-login.json",
          lines: [
            { type: "context", text: '      "fields": [' },
            { type: "removed", text: '        "email"' },
            { type: "added", text: '        "email",' },
            { type: "added", text: '        "x-auth-methods#password"' },
            { type: "context", text: "      ]," },
            { type: "context", text: '      "name": "identifier",' },
            { type: "context", text: '      "transitions": {' },
            { type: "context", text: '        "submit": {' },
            { type: "removed", text: '          "target": "password"' },
            { type: "added", text: '          "target": "done"' },
            { type: "context", text: "        }," },
          ],
        },
      ],
      commands: [
        {
          command: dryRunCommand,
          output: "Would deploy 3 resources (dry run)",
        },
        {
          command: deployCommand,
          output:
            "Deployed 3 resources\nRelease sha256:7166cbe0… is now live on http://localhost:3000.",
        },
      ],
    },
    result: { ...loginAfterFlowChange, before: login.screens },
  },
];
