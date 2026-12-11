# ADR 099: The Console Inspects What Runs

> **Status:** Proposed
> **Date:** 2026-12-11
> **Builds on:** [ADR 098](098-login-config-as-files.md) (the login config as
> files, moved by the `zitadel` CLI) and the agent-native MVP
> ([#3836](https://github.com/zitadel/nextgen/pull/3836), not on `main`)
> **Related:** [ADR 092](092-mcp-server.md), the console ADRs
> ([index](../../apps/console/docs/adrs/README.md))

## Context

The console has had three shapes:

- **`main` today.** A management console: lists, detail pages and editors for
  users, teams, events, schemas, flows, branding, applications, releases and
  deployments.
- **The MVP.** The pages a person must use themselves, and nothing else:
  sign-in, claim, invitations, approvals, consents, account and a home page.
  Everything else is the agent's, through MCP.
- **ADR 098.** Says only that the console never writes the login config, and
  leaves open what it shows.

The MVP's cut is right about writing: with an agent and files, a form in the
console is a second writer. It leaves three needs unmet:

- An operator who wants to see a user or a failed sign-in without a model in
  between.
- A reviewer, often at an enterprise customer, who judges branding by looking
  at it and does not work through MCP.
- A developer who wants to see what a change to the files would do before it
  is live.

Firebase answers the same split with its Emulator UI: configuration lives in
files and is deployed by a CLI, and a UI shows what is there.

## Decision

### 1. The console is an inspector, not an admin panel

The console shows what a project holds and what happened in it. It never
writes configuration. A change comes from the files or from an agent
(ADR 098).

### 2. The MVP's pages stay as they are

Each is something a person does themselves and an agent cannot:

| Page | What a person does there |
| --- | --- |
| Sign-in | Signs in to the server. |
| Claim | Takes over a project an agent created without an account. |
| Invitations | Accepts an invitation to a project. |
| Approvals, consents | Approves what an agent asked to do, or may do for them. |
| Account | Sees and revokes what they allowed. |
| Home | Finds the MCP endpoint and their projects. |

### 3. Read-only views of a project are added

| View | Why it earns a screen |
| --- | --- |
| Users and sessions | Support and incidents, without a model in between. |
| Events and failed sign-ins | Why someone could not sign in, by browsing rather than by asking. |
| The live login config and its versions | What is live, per kind, and what each change did. A screen reads what the project serves and offers no form. |
| The login with the project's branding | Branding is judged by looking at it. |
| A proposed change (§6) | What applying the files would do, before it is live. |

- The views belong to the core console, not to the cloud add-on: a
  self-hoster has the same need. The add-on keeps what only the cloud needs
  (sign-up, billing, support).
- What a person sees is what their grants allow, as on every console page
  ([console ADR 0003](../../apps/console/docs/adrs/0003-console-authentication.md)).

### 4. The screens come back from `main`, without their editors

`main` still has the screens the MVP removed, and the two branches are close.
The views are brought back from there and cut down, not written anew:

| View | On `main` | Work |
| --- | --- | --- |
| Users and sessions | Yes | Bring back; remove every writing control. |
| Events | Yes | Bring back; mostly read-only already. |
| Login config | Partly: schemas, flows, branding, authentication and applications as separate areas, built around releases and editing | Rework into one read-only view; the version history is new. |
| Branded login | Inside the branding editor | Extract the preview; drop the editor. |

Also brought back: the app shell and the shared list component. Releases and
deployments do not come back: their API is gone in the MVP.

### 5. `zitadel open` opens the console of an environment

`zitadel open --env <name>` opens the console of the server that environment
names in `zitadel.json`. Every server embeds its console, so the command does
not tell a local server from the cloud by name. The two differ only in how a
person gets in:

| | A claimed project (the cloud, or a claimed self-hosted one) | An unclaimed project on a local server |
| --- | --- | --- |
| Getting in | The person signs in, as on every console page. | Nobody can sign in: the project has no person, only a secret. |
| Needs from the server | Nothing new. | A narrow exchange: the project secret for a short-lived session that reads this one project and writes nothing. |

- The exchange is offered only by a server run for development. A project
  secret never opens a browser session on a server that serves production.
- The first half needs no server change and ships first.
- It is a sixth command of the CLI and amends ADR 098 §6.

### 6. A proposed change is a server-side dry run the console shows

The console cannot read a repository, so it cannot compare a project with
the files. The CLI sends the files to the server as a dry run, the server
keeps the result briefly, and the console shows it:

1. `zitadel open --env <name>` (or `zitadel diff --open`) sends the files as a
   declarative apply with `dry_run`, the addition ADR 098 §7 already asks for.
2. The server answers what it would set and remove, and an id it keeps the
   result under for a short time.
3. The CLI opens the console at that proposed change.

| Considered | Why not |
| --- | --- |
| The difference in the link, after `#` | Never reaches the server, but a changed flow or schema outgrows a link. |
| The console fetches it from the CLI on localhost | A cloud page calling into a person's machine is something browsers restrict, and the CLI must keep running. |

- The console shows what the server would do, not what the CLI computed, so
  the two agree by construction.
- It works the same on a local server and in the cloud.
- A link to a proposed change can be shared for review: "this is what the
  change does to production".
- Until the dry run exists, `zitadel open` opens the console without a
  proposed change, and `zitadel diff` answers in the terminal.

### 7. The order of work

| Step | What | Depends on |
| --- | --- | --- |
| 1 | Users and events, read-only | The MVP |
| 2 | `zitadel open` for a claimed project | ADR 098's CLI |
| 3 | The login config view and the branded login | Step 1's shell |
| 4 | The dry run with a kept result, and the proposed-change view | A server change to `applyLoginConfig` |
| 5 | The exchange for an unclaimed local project | A server change, and a way to mark a server as run for development |

None of it can land on `main` before the MVP does: `main` has no login
config, and its console still is the management console.

## Consequences

- The console grows again, by views and not by forms. The one-writer rule of
  ADR 098 holds.
- Two server additions follow: the dry run with a kept result, which ADR 098
  wants anyway, and the exchange for a local project, which is new and
  security-relevant.
- The CLI gets a sixth command.
- The MCP views (the user card, a user's events, who allowed an agent) and the
  console show the same things in two places.

## Open questions

1. Do the views allow actions on runtime data, such as ending a session or
   creating a test user? Read-only is settled for configuration only. An
   action that lets someone in or locks someone out would wait for a person,
   as it does for an agent.
2. Can the console views and the MCP views
   (`apps/api/internal/mcp/views`) share one implementation?
3. How long is a dry run's result kept, who may read it, and may it be
   applied from the console by a person with the grant to?
4. How does a server say it is run for development, so the exchange of §5 can
   never be offered in production?
5. Does a local server get the dev inbox as a view? It matters less on a
   project that sends real mail.
6. Does every API operation `main`'s users and events screens call still
   exist in the MVP? Not verified.

## Not decided here

- The design of each view.
- Showing in the console which commit is live on which project.
