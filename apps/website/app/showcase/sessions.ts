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

// The default login flow, identifier → password → done, at the URL the app's
// login page serves it.
const login: Page = { url: "localhost:3000/login", screens: [signIn, enterPassword, done] };

const registration: Page = { url: "localhost:3000/register", screens: [register] };

// The login after the flow change, the identifier step asking for the
// password too; the brand step themes it.
export const loginAfterFlowChange: Page = { url: login.url, screens: [signInWithPassword, done] };

// The showcase's steps, from zitadel/new-website's narrative redesign (its
// homepage's terminalSection), recorded on 10 November 2026 with
// @zitadel/cli 0.5.0: the first step is what that session's start printed;
// the next two after the second its recorded diffs and command output, each
// change committed before its dry run and each deploy's digest cut short. The
// second, the files `project create` writes, follows the command's code
// (apps/cli/src/cli/commands/project/create.ts) until a release ships it;
// re-record it then. The pages beside them are the screens above, as that
// session's app served them. Re-record rather than edit when the CLI changes
// (AGENTS.md). The last step, the brand, is live (brand-row.tsx).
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
      "`project create` makes the project for your app's URL and writes its keys, your user model and your login flow as files. Your agent adds the login with the `zitadel-add-login` skill, and `npm run dev` serves it.",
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
        { path: ".zitadel/flows/default-login.json", note: "Login flow", highlight: true },
        { path: ".mcp.json", note: "Your agent's Zitadel MCP server" },
      ],
      rest: "+ .env.development.local, .zitadel/secret and the rest of .zitadel/",
    },
    result: login,
  },
  {
    label: "Add a field",
    description:
      "Add a property to the user schema, ask for it on the registration step, commit, do a dry run, deploy. The form shows it.",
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

// The last step, live (brand-row.tsx): no recording, only its words, here so
// the hero can point to it by name.
export const brandStep = {
  label: "Match your brand",
  description:
    "Set the login's design tokens in your own stylesheet. The look follows your app. Try it here.",
};
