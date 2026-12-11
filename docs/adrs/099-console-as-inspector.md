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

Each could ask an agent. ADR 098 says why that is not enough for
configuration: an answer is not a state, review needs something that holds
still, and a person cannot ask about what they do not know to ask. The same
holds for what runs. A list of users or events is the same for everyone who
opens it, can be linked to in a ticket, and shows the failed sign-in nobody
thought to ask about. An agent's answer about them is one reading, made for
one question.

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
- A project that serves only loopback origins, such as `http://localhost:3000`,
  is marked as a development project on every view, so nobody mistakes it
  for production or the other way round. The console reads that from the
  project's origins: the environment names live in the repository, which it
  cannot see.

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

### 5. `zitadel open` opens the console of an environment, and claims on the first open

`zitadel open --env <name>` opens the console of the server that environment
names, at that environment's project.

**Which server.** The address is the one written down when the project was
created, read as every command of the CLI reads it: the environment's `url`
in `zitadel.json`, or `ZITADEL_URL` from the environment or `.env.local`
without a map file. The CLI neither defaults to the cloud nor looks for a
server running on the machine: a project exists on one server, so a guess
either fails or reaches another project.

There is no local mode and no cloud mode. A development project the cloud
holds, serving only `localhost`, opens the cloud's console; a project on a
server the developer runs opens that server's console.

**Which way in.** What differs is whether the project is claimed
(`getProjectClaimStatus`):

| The project is | `zitadel open` |
| --- | --- |
| Claimed | Opens the console at the project. The person signs in, as on every console page. |
| Unclaimed | Says that the console needs a claimed project and what claiming does, and after a yes opens the project's claim link (`createProjectClaim`). The person signs in or signs up, the project becomes theirs, and the console goes on to the project. |

- Claiming is asked for, never implied: a claimed project belongs to a team,
  no longer stops when the claim window ends, and may take public origins.
  `--claim` answers the question ahead, for an agent or a script.
- After the first open, every open is the first row.
- The claim is the server's own, whatever it means there. On the cloud the
  project becomes the person's team's and can go live. On a server a
  developer runs it is lighter in effect: the person is one of that server's
  own, and there is no cloud account behind it. The CLI does not tell the two
  apart; a server that wants a local claim to mean less decides that itself.
- A project a signed-in person created is theirs from the start and is never
  unclaimed. That is the usual case on a self-run server, where the agent
  signs in to the MCP endpoint as a person, so the claim on the first open is
  mostly the cloud's case.
- Nothing new is needed from the server: the claim link, the claim page and
  the status all exist in the MVP.
- It is a sixth command of the CLI and amends ADR 098 §6. It replaces what
  `zitadel claim` was on `main`.

| Considered | Why not |
| --- | --- |
| Exchange the project secret for a short-lived read-only console session | A new, security-relevant endpoint, and a way to mark a server as run for development so it is never offered in production. Nobody is signed in, so nothing says who looked. |
| Show the views without a sign-in on a local server | The same marker, and it helps only the few who run their own server: most development projects live on the cloud. |

The cost is that the account appears earlier. An agent can build on an
unclaimed project with no account; opening the console is then what asks for
one, where today going live does. Someone who never opens the console is
asked when they go live, as in the MVP.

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
| 2 | `zitadel open`, with the claim on the first open | ADR 098's CLI |
| 3 | The login config view and the branded login | Step 1's shell |
| 4 | The dry run with a kept result, and the proposed-change view | A server change to `applyLoginConfig` |

None of it can land on `main` before the MVP does: `main` has no login
config, and its console still is the management console.

## Consequences

- The console grows again, by views and not by forms. The one-writer rule of
  ADR 098 holds.
- One server addition follows: the dry run with a kept result, which ADR 098
  wants anyway. `zitadel open` needs none.
- Looking at the console needs an account, on the first open.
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
4. Should an unclaimed project on a self-run server be held to the claim
   window at all? The server applies it everywhere today: the job that stops
   and deletes an unclaimed project always runs. Claiming there has not been
   tried.
5. Does a local server get the dev inbox as a view? It matters less on a
   project that sends real mail.
6. Does every API operation `main`'s users and events screens call still
   exist in the MVP? Not verified.

## Not decided here

- The design of each view.
- Showing in the console which commit is live on which project.
