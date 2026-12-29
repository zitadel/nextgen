import {
  appPath,
  deployCommand,
  dryRunCommand,
  projectCreateCommand,
  startCommand,
} from "../commands";
import type { Page, Screen, Session } from "./types";

// The login's screens the steps show, drawn live from its atoms
// (login-preview.tsx) in the default template's English copy
// (packages/components/src/orchestrator/locales/en.ts), with the fields the
// recorded session's pages had: the sign-in the app serves, step by step to
// signed in, the registration form before and after the schema change, and
// the sign-in on one screen, which the brand step themes.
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

// The login's last step; its action is the signed-in page's, back to the start.
const done: Screen = { title: "You're signed in", fields: [], action: "Sign out" };

// The default sign-in, identifier → password → done, at the URL the app's
// login page serves it.
const login: Page = { url: "localhost:3000/login", screens: [signIn, enterPassword, done] };

const registration: Page = { url: "localhost:3000/register", screens: [register] };

// The login with `steps="one"`, the identifier step asking for the password
// too; the brand step themes it.
export const oneScreenLogin: Page = { url: login.url, screens: [signInWithPassword, done] };

// The showcase's steps, from zitadel/new-website's narrative redesign (its
// homepage's terminalSection), recorded on 24 December 2026 with the CLI and
// the server of this repository: the first step is what that session's start
// printed, the second the files `project create` wrote, the third the diff of
// the user schema and the commands' output, the change committed before its
// dry run. The fourth changes an option of the app's login, so nothing is
// deployed. The pages beside them are the screens above, as the login serves
// them. Re-record rather than edit when the CLI changes (AGENTS.md). The last
// step, the brand, is live (brand-row.tsx).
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
    label: "Create the project",
    description:
      "`project create` makes the project for your app's URL and writes its keys, your user model and your sign-in rules as files. Your agent adds the login with the `zitadel-add-login` skill, and `npm run dev` serves it.",
    scaffold: {
      root: appPath,
      command: projectCreateCommand,
      entries: [
        { path: ".env.local", note: "Project keys, git-ignored" },
        { path: "zitadel.json", note: "Project config" },
        {
          path: ".zitadel/schemas/default-human-user.json",
          note: "User model",
          highlight: true,
        },
        { path: ".zitadel/policies/password.json", note: "Password rules" },
        { path: ".zitadel/policies/sign_up.json", note: "Who may sign up" },
        { path: ".mcp.json", note: "Your agent's Zitadel MCP server" },
      ],
      rest: "+ .env.development.local, .zitadel/secret and the rest of .zitadel/",
    },
    result: login,
  },
  {
    label: "Add a field",
    description:
      "Add a property to the user schema, name it in what sign-up asks for, commit, do a dry run, deploy. The form shows it.",
    artifact: {
      files: [
        {
          path: ".zitadel/schemas/default-human-user.json",
          lines: [
            { type: "context", text: '  "properties": {' },
            { type: "added", text: '    "company": {' },
            { type: "added", text: '      "type": "string",' },
            { type: "added", text: '      "description": "The user\'s company."' },
            { type: "added", text: "    }," },
            { type: "context", text: '    "email": {' },
            { type: "context", text: "…" },
            { type: "removed", text: '  "x-identifier": "email"' },
            { type: "added", text: '  "x-identifier": "email",' },
            { type: "added", text: '  "x-sign-up": ["email", "company"]' },
            { type: "context", text: "}" },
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
            "Deployed 3 resources\nRelease sha256:c231b33076c3 is now live on http://localhost:3000.",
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
    label: "Change the screens",
    description:
      'Options of the login in your app choose its screens. `steps="one"` asks for the email and the password at once. There is nothing to deploy.',
    artifact: {
      // After the change the identifier step asks for the password too: its
      // pill shows it, or the login would look like it lost the password.
      graph: {
        before: ["identifier", "password", "done"],
        after: [{ name: "identifier", adds: "password" }, "done"],
      },
      files: [
        {
          path: "app/login/widget.tsx",
          lines: [
            { type: "context", text: "return (" },
            { type: "context", text: "  <ZitadelLogin" },
            { type: "context", text: "    project={project}" },
            { type: "context", text: '    postSignInUrl="/"' },
            { type: "added", text: '    steps="one"' },
            { type: "context", text: "  />" },
            { type: "context", text: ");" },
          ],
        },
      ],
    },
    result: { ...oneScreenLogin, before: login.screens },
  },
];

// The last step, live (brand-row.tsx): no recording, only its words, here so
// the hero can point to it by name.
export const brandStep = {
  label: "Match your brand",
  description:
    "Set the login's design tokens in your own stylesheet. The look follows your app. Try it here.",
};
