---
name: zitadel-add-login
description: >-
  Add sign-up and sign-in with Zitadel to an app, end to end: ask the user how
  their users should sign in, create the project with the Zitadel CLI without
  the secret ever reaching you, wire the app with its framework's SDK skill,
  deploy the login configuration, check that it works and hand the user the
  link that keeps the project. Use it whenever the user asks to add login,
  registration or authentication to an app.
---

# Add sign-up and sign-in to an app

The sign-in runs inside the app: the SDK's `<zitadel-login>` renders each step
of the project's login flow and talks to Zitadel through the app's own origin.
There is no redirect to another site and no OAuth client to register.

You do this with two tools: the `zitadel` CLI in the user's shell, which
creates the project and keeps its secret in files, and this MCP server, which
serves the skill of each SDK. Run the CLI as
`npx @zitadel/cli@latest <command> --json` and read its envelope.

## Rules that hold for every step

- **The project's secret never passes through you.** `project create` writes
  it into `.zitadel/secret`, `.env.development.local` and `.env.local`, and
  answers with the project's id only. Do not read, print, copy or paste those
  files, and do not put a secret into a command, a reply or a committed file.
  The CLI and the app read it from the files.
- **Create the project with the CLI, never with a tool of this server.** A tool
  that creates a project answers with its secret, which would then sit in your
  conversation.
- **Change sign-in through the `.zitadel/` files and `deploy`.** A change made
  with a tool of this server is replaced by the next `deploy` from the app's
  folder, which publishes what the files say.
- **Ask before you decide for the user**, in one short batched question
  (step 2), unless they already said what they want or told you to go ahead.

## 1. Read the app

Find out what you can without asking:

- The framework, from `package.json`. A meta-framework also lists the library
  it builds on, so check in this order and take the first match: `next`,
  `nuxt`, `@sveltejs/kit`, `@tanstack/react-start`, `@solidjs/start`,
  `@qwik.dev/router`, `astro`, `remix`, `@angular/core`; only then `svelte`, `vue`, `react`,
  `solid-js` or `@qwik.dev/core` for a single-page app. A meta-framework needs
  its own SDK skill, whose server middleware the single-page skills do not
  have. `@builder.io/qwik` is Qwik 1, which no SDK supports: tell the user. For
  a new app, scaffold it first with the framework's own CLI, then read it.
- The origin it runs on in development: `http://localhost:<port>`, the port
  from its `dev` script or the framework's default (3000 for Next.js and
  Nuxt, 5173 for Vite, 4200 for Angular).
- Whether a Zitadel server runs in the folder: `zitadel.json` names one, and
  `npx @zitadel/cli@latest status --json` says whether a local one is up.
  Without either, ask whether to use Zitadel's cloud (the CLI's default) or a
  local server, which `npx @zitadel/cli@latest start` runs; then pass
  `--server local` to every command below.

A folder with a `zitadel.json` is linked already: skip step 3, and read the
project from the files. When it has `zitadel.json` but no `.zitadel/secret`
(a fresh clone: the secret and env files are git-ignored), `status` answers
`orphaned-config` and `deploy` cannot run. Stop and tell the user: the project's
secret is with whoever created it, and they put it into
`.env.development.local` and `.env.local` themselves. Never ask them to paste it
to you, and do not run `project create` to get past it, which makes another
project.

## 2. Ask how users sign in

Ask, in one message:

- **How they sign in.** Email and password, with passkeys offered
  (`--preset password-first`, the default); a passkey first, with email and
  password as the alternative (`--preset passkey-first`); or email and
  password, then a passkey to enroll (`--preset password-passkey`). None of
  them is password-only: say so, and turn passkeys off afterwards if the user
  wants none.
- **What sign-up asks for.** The email only (`--use-case minimal`), first and
  last name too (`--use-case consumer`), or a company as well
  (`--use-case business`). "Keep it minimal" with names is `consumer`, not
  `minimal`.

## 3. Create the project

```bash
npx @zitadel/cli@latest project create --origin http://localhost:3000 \
  --preset password-first --use-case minimal --public-prefix NEXT_PUBLIC_ --json
```

Use the app's real origin; repeat `--origin` for another one.
`--public-prefix` is the prefix the framework hands to browser code:
`NEXT_PUBLIC_` for Next.js, `NUXT_PUBLIC_` for Nuxt, `PUBLIC_` for Qwik City, Astro and Remix,
`VITE_` for any other Vite app (React, Vue, Svelte, SvelteKit, Solid,
SolidStart, TanStack Start, Qwik). Leave it out for Angular, whose SDK skill
says where the project's id goes. The envelope's
`data.project_id` is the project; `data.files` lists what it wrote:
`zitadel.json`, the configuration under `.zitadel/`, the env files and
`.mcp.json`. It refuses a folder that holds a project already, or a
`.zitadel/` file it would replace: tell the user, and do not delete their
files to get past it.

## 4. Wire the app

Read the framework's SDK skill, `zitadel-sdk-<framework>`, which this server
serves as `skill://zitadel-sdk-<framework>/SKILL.md` (such as
`skill://zitadel-sdk-next/SKILL.md`), and follow it: install the SDK, add its
proxy or middleware, the sign-in and sign-up pages, a protected page and
sign-out.

`.env.local` already holds what the app needs: `ZITADEL_URL`,
`ZITADEL_PROJECT_ID`, `ZITADEL_PROJECT_SECRET`, `ZITADEL_PUBLISHABLE_KEY`,
`ZITADEL_ISSUER`, and, under the public prefix, the project's id and
publishable key for browser code (such as `VITE_ZITADEL_PROJECT_ID` and
`VITE_ZITADEL_PUBLISHABLE_KEY`). Use those names in the code; do not open the
file to copy values, and never give the secret a public prefix. Where a skill
needs a value in source, as Angular's does, use `data.project_id`.

## 5. Deploy the login configuration

Commit `zitadel.json` and `.zitadel/` first (never the env files or
`.zitadel/secret`, which `.gitignore` keeps out): a release records the commit
it was deployed from, and the `zitadel-project` skill reads a release with no
commit as configuration the files do not own.

```bash
git add zitadel.json .zitadel .gitignore && git commit -m "Add Zitadel sign-in"
npx @zitadel/cli@latest deploy --message "Default configuration" --json
```

Until this succeeds the project refuses every sign-in. To change what sign-up
asks for or how users sign in, edit the files under `.zitadel/` and deploy
again.

## 6. Check it works

Start the app's dev server and open its sign-up page. Register a user, reach
the protected page, sign out and sign back in. If a step fails, look at the
browser console, the network tab and the dev server's output first. The
project's events, which the `zitadel-project` skill
(`skill://zitadel-project/SKILL.md`) reads, are empty on a hosted server until
the project is claimed (step 7): an empty page then does not mean no request
reached the server. Claim first when you need them.

## 7. Keep the project

A project created on a hosted server without the user's credential stays
temporary until a person claims it, within 14 days of its creation. Claiming signs them in with their own Zitadel account
in a browser, so it is their step: never open the link yourself. Run
`npx @zitadel/cli@latest claim --no-wait --non-interactive --json`, give the
user `data.claim_url` as it is (it works for about 10 minutes), then run the
`claim --challenge-id …` command in `data.next_commands`, which waits for them
to finish.

A project created with the user's token needs no claim: `project create`
runs with `ZITADEL_TOKEN`, else the user's `zitadel login` sign-in, and the
user's personal team owns the project from the start; the envelope names it
in `data.team_id` and suggests no `claim`. To hand the project to a shared
team the user is an admin of, such as their company's, add
`--team <name or id>`: that team owns it. When it is unclear whether the
project is the user's own or a shared team's, or which team, ask the user
before you run `project create`; never pick a team for them.

A server with regions keeps a project's data in one
of them for good, and refuses a create that names none: the error lists them
in `details.cells`. Ask the user which one they want, never pick it for them,
and run `project create` again with `--residency <region>`.

A project on a local server that `zitadel start` started in this folder or a
parent of it gets the local admin's team only when it is created without the
user's credential (`--anonymous`, or with neither a token nor a sign-in):
`project create` then attaches it to the local admin's team, names that team
in `data.team_id`, and suggests no `claim`. When it warns that it found no
local admin, claim it as above.

## 8. Later: social sign-in and production

- **Social sign-in** (Google, Claude, ChatGPT, …):
  `npx @zitadel/cli@latest connection add google --json`
  (or `connection add claude`, `connection add chatgpt`), then `deploy`. With a
  `claude` or `chatgpt` connection, an MCP server that signs people in through
  this project gets Continue with Claude or Continue with ChatGPT from inside
  those apps with no login code: the login starts that sign-in when the app
  asks (Anthropic enables the dialog per listing; ChatGPT's is partner-only). The provider's client secret is the user's to enter; the
  command's output names the redirect URI to register with the provider. The
  CLI's own skill has the details.
- **Production:** add the production URL with
  `npx @zitadel/cli@latest origin add https://app.example.com --kind primary --json`
  and `deploy` again. On the host, the user sets `ZITADEL_URL`,
  `ZITADEL_PROJECT_ID`, `ZITADEL_PROJECT_SECRET` and the public-prefixed id and
  publishable key from their own env file; the SDK skill says what its build
  reads. Never copy the secret there yourself.

Tell the user what you set up: the sign-in method, the fields sign-up asks
for, the pages you added, and that the secret is in their git-ignored env
files.
