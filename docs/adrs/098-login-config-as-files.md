# ADR 098: The Login Config as Files in the Repository, Moved by a Slim CLI

> **Status:** Proposed
> **Date:** 2026-12-11
> **Builds on:** the login config of the agent-native MVP
> ([#3836](https://github.com/zitadel/nextgen/pull/3836), not on `main`):
> `getLoginConfig`, `applyLoginConfig`, `undoLoginConfig`
> **Would amend, with #3836:** [ADR 007](007-gitops-configuration-surface.md)
> (repo files describe config),
> [ADR 035](035-configuration-environments.md) (releases, environments,
> deployments), [ADR 064](064-cli-resource-commands.md) (CLI resource commands)
> **Related:** [ADR 004](004-agent-contract-and-agents-md.md),
> [ADR 085](085-which-release-serves-a-request.md),
> [ADR 091](091-release-pinning.md), [ADR 092](092-mcp-server.md)

## Context

Three versions of "how a project's sign-in is configured" are on the table.

- **`main` today.** Config is files under `.zitadel/`. The CLI builds an
  immutable release from them and deploys it to the project's origins
  (ADR 035). Previews, rollback to any deployment and release revocation
  exist. The console has management screens, one of them Deployments.
- **The agent-native MVP (#3836).** Releases, deployments, previews and the
  per-kind publish operations are removed
  ([#3847](https://github.com/zitadel/nextgen/pull/3847)). A project has one
  login config on the server. An agent changes it over MCP with
  `applyLoginConfig`, live when the call returns. The CLI is gone, the console
  keeps sign-in, claim, account and approvals
  ([#3855](https://github.com/zitadel/nextgen/pull/3855)), and nothing of the
  configuration is in the repository.
- **This proposal.** Keep the MVP's server model unchanged and put the login
  config back into the repository as files, moved by a CLI of five commands.

The MVP gets the first run right: working sign-in from one prompt, with no
account, no build and no deploy. What it leaves open:

- **Nothing to review.** A change to sign-in is seen in the event log after
  it is live. Git history shows nothing.
- **No environments.** Staging is "a second project" and two sets of
  environment variables. Nothing copies a config from one project to another,
  and reading it is one call per resource.
- **Nothing runs without a model.** A build step or pipeline has no command
  to call.
- **A developer cannot see what is going on.** Two checkouts of one commit
  sign users in differently, depending on which project they point at.

`main` answers these, at the cost of a release engine and a CLI that also
scaffolds apps, runs the local server and wraps resources.

### Why a person needs more than an agent's answer

Each gap above has the same reply: ask the agent. The agent can describe the
login config, list what changed and say what a change would do. That is not
enough, for reasons that do not depend on how good the agent is:

- **An answer is not a state.** A reply is made for one question, by a model,
  and is gone when the conversation ends. Two people who ask get two
  wordings and cannot point at the same thing. A file is the same for
  everyone who opens it, today and in a year.
- **Review needs something that holds still.** To approve a change, a person
  compares before with after and leaves a record of what they approved. A
  diff in a pull request is that. A summary by the agent that made the
  change is the author describing its own work.
- **A person cannot ask about what they do not know to ask.** A directory of
  files, or a list, shows the thing nobody expected. A conversation answers
  the question that was put.
- **Sign-in is security configuration, and a person answers for it.** Whoever
  is responsible has to be able to check it without trusting a paraphrase:
  which providers are allowed, how long a session lasts, what a password
  must be.
- **A team agrees on what it can all see.** A change one person made in a
  conversation with their agent is invisible to the rest until it is live.

None of this takes anything from the agent. It stays the fastest way to make
a change, and it makes the change by editing the same files. The files are
how people check, agree and remember.

## Decision

### 1. The server model is the MVP's, unchanged

One login config per project, changed by `applyLoginConfig`, checked as a
whole, live when the call returns, undone by `undoLoginConfig`. No release,
deployment or preview comes back.

### 2. The login config can live in the repository as files

- The files are the API's own documents, verbatim: one file per resource,
  grouped by kind. No translation layer, no format of our own.
- They name no project and no environment.
- A value that differs per environment is a variable (`${{ NAME }}`), set on
  each project. Secrets are never written to disk.
- Runtime data is not config and never a file: users, teams, memberships,
  team connections, origins, variables' values.

### 3. Files are optional, and their presence is the switch

| The repository | How the agent changes sign-in |
| --- | --- |
| has no config files | `applyLoginConfig` over MCP, as in the MVP |
| has config files | edits the files, then `zitadel apply` |

The skill the MCP endpoint serves states this rule. A first run starts
without files; `zitadel pull` writes them when someone wants review,
environments or a pipeline. No server flag records the mode.

### 4. One writer by convention: files, then apply

Once files exist, nothing is applied that is not in them. A change made
directly on the server is temporary: the next apply puts the files' state
back, after showing what it reverts. `zitadel pull` is how a direct change,
such as an emergency fix or an undo, is kept.

### 5. Environments are a checked-in map of names to projects

One file, the same on every branch, as `.firebaserc` is for Firebase:

```json
{
  "environments": {
    "development": { "project_id": "proj_…", "url": "http://localhost:8080" },
    "staging": { "project_id": "proj_…", "url": "https://…" },
    "production": { "project_id": "proj_…", "url": "https://…" }
  }
}
```

- Project ids are not secrets. The project secret comes from the environment
  of whatever runs the command.
- Promotion is applying the same files to the next project.
- The running app keeps reading `ZITADEL_PROJECT_ID` from its host.
- The file is `zitadel.json` at the root of the repository. With one
  environment the name can be left out of a command; without the file the
  CLI uses `ZITADEL_PROJECT_ID` and `ZITADEL_URL`.
- The secret is `ZITADEL_PROJECT_SECRET_<NAME>` or `ZITADEL_PROJECT_SECRET`,
  from the environment or a git-ignored `.env.local`.

### 6. The CLI is five commands

| Command | Does |
| --- | --- |
| `zitadel pull --env <name>` | Writes the project's live login config into the files, and lists the variables it references by name. |
| `zitadel diff --env <name>` | Shows what differs between the files and the project. |
| `zitadel apply --env <name>` | Makes the project's login config equal to the files, after showing the difference. |
| `zitadel validate` | Checks the files locally with `@zitadel/config`, without a server. |
| `zitadel doctor` | Checks the whole setup at once and changes nothing: the map file, the files, and for every environment its secret, whether its server is up, the project and its claim, the variables the files reference and whether it holds what the files hold. |

`doctor` is there because the other commands report one problem at a time,
and only when they fail: a secret that is not set, a server that does not
answer, a variable a project lacks. A developer or an agent reads the whole
state in one run before changing anything. It repairs nothing: what `main`'s
`doctor --fix` repaired (scaffolded files, a local secret) no longer exists.

It starts with where each environment points, and checks each in an order
that names the cause:

| Check | What it says |
| --- | --- |
| The overview | Each environment's project and server, and whether that server runs on this machine. |
| `server` | Whether the server is up, asked without a credential, so a server that is down is told apart from a secret it refuses. |
| `project` | The project's name and its claim: claimed, unclaimed with the day it stops, or stopped. An unclaimed project within three days of stopping is a warning, a stopped one a failure. A project that serves only loopback origins is named a development project. |
| `connection`, `variables`, `in_sync` | The live version, the variables a project lacks, and whether it differs from the files. |

Nothing else tells a developer that an unclaimed project is about to stop:
every other command works until the day it does not.

- `--json` keeps the one-envelope contract of ADR 004.
- Anyone can run it: the agent, a developer, the app's build step, a pipeline.
  No CI step is required.
- There is no `--only`. Resources reference each other and are checked as a
  whole, so a partial apply would leave files and server out of step on
  purpose.
- It does not scaffold apps, run a server, sign a person in or wrap single
  resources. Those stay with the agent, `npx @zitadel/server` and MCP.

### 7. The logic is on the server, in two additions

| Addition | Why |
| --- | --- |
| A whole-document read of the login config | `pull` and `diff` become one call, and the result is the same every time. Today it is one read per resource. |
| A declarative mode and a dry run on `applyLoginConfig` | Today an apply is a patch: what is left out stays live. Declarative, a resource deleted from the files is removed. The dry run answers the difference without writing. |

Both are operations of the API, so MCP offers them too: an agent with no
filesystem can ask what a change would do before applying it.

Until the server has them, the CLI in `apps/cli` does this itself:

| Step | How the first CLI does it | What that costs |
| --- | --- | --- |
| Read the live config | `getLoginConfig`, then one read per resource by its revision | Several calls; another change in between is caught only by `expected_version` at apply. |
| Compare | Both sides normalised with `@zitadel/config`, keys sorted | The CLI's notion of "the same" can differ from the server's. |
| Declarative apply | A patch it computes: what differs under `set`, what no file holds under `remove` | The rule lives in the CLI and not in the API, so MCP has no equivalent. |
| Email settings | No operation reads them back | `pull` leaves `email.json` alone, `diff` cannot compare it, `apply` sends it each time (the server makes no new version of what it holds), and a deleted file removes nothing. |
| Defaults | The server spells out defaults the CLI does not know, such as a client's `first_party` | A file that leaves one out shows as changed until a `pull`. `@zitadel/config` knows the defaults of flows, schemas and identity providers, not of applications. |
| File key order | The server answers keys in no fixed order, so `pull` orders them and leaves a file that says the same untouched | A whole-document read with a fixed order would make this unnecessary. |

### 8. The first run asks one question

"A new project, or one you already have?"

- **New:** create it and apply, as in the MVP.
- **Existing:** `pull` first. An apply before a pull would overwrite the
  project's own default schema and flow, which share their handles with any
  starting files.

### 9. The console stays read-only for configuration

The console never writes the login config. A change comes from the files or
from an agent, so the console cannot become a second writer beside them.

What the console shows beyond the MVP's pages is not settled, and nothing
waits on it:

| Candidate | Why it could earn a screen |
| --- | --- |
| Runtime resources (users, teams, events) | Support and incidents, without a model in between. |
| Configuration for review (branding, flows, schemas) | Branding is easiest to judge by looking at it. Enterprise customers, and people who do not want to work through MCP alone, expect to see what is live. |

Whichever is chosen, a configuration screen reads what the project serves and
offers no form.

## Comparison

### The three versions

| | `main` today | Agent-native MVP (#3836) | This proposal |
| --- | --- | --- | --- |
| Source of truth | Files under `.zitadel/`, frozen into releases | The server, per project | The files, once they exist; the server before |
| What goes live | A release, deployed per origin | The login config, on every primary origin | Same as the MVP |
| How a change goes live | `zitadel deploy` | Agent calls `applyLoginConfig` | Agent edits files, then `zitadel apply` |
| Server operations | Releases, deployments, previews, per-kind publish | `getLoginConfig`, `applyLoginConfig`, `undoLoginConfig` | The MVP's, plus a whole-document read and a declarative apply with dry run |
| Review before live | A diff in a pull request | None; the event log afterwards | A diff in a pull request |
| Environments | `env` binds a directory to projects | No concept; a second project | A checked-in map of names to projects |
| Promotion | Deploy the same release to the next environment | Agent rebuilds the config on the other project | Apply the same files to the next project |
| Previews | Per-branch preview deployments | Removed | Not brought back; a project per environment |
| Rollback | To any earlier deployment; revoke a release | `undoLoginConfig`, one change back, ends the sessions it let in | Revert the files and apply; undo for emergencies, then `pull` |
| Runs without a model | Yes | No | Yes |
| Config in the repository | All of it | None | All of it, optional |
| Console | Management screens, Deployments among them | Sign-in, claim, account, approvals | The MVP's pages; read-only for configuration, further scope open (§9) |
| First run | Scaffold, start a local server, deploy | One prompt, no account | Same as the MVP |

### The CLI

| On `main` | In the MVP | In this proposal |
| --- | --- | --- |
| `env`, `pull`, `deploy` | Gone | `pull`, `diff`, `apply`, `validate` with `--env` |
| `release`, `deployment`, `preview` | Gone | Stay gone |
| `server start`, `stop`, `status`, `logs`, `reset` | `npx @zitadel/server` | Stay gone |
| `project`, `origin`, `variable`, `application`, `settings`, `invitation`, `personal-access-token` | MCP tools | MCP tools |
| Resource commands (ADR 064) and `api` | MCP tools | MCP tools |
| `auth-method` | Agent changes the login config | Agent edits the files |
| `doctor` | Gone | `doctor`, read-only: where each environment points, then files, secrets, servers, claims, variables and drift per environment. No `--fix`, no package version checks |
| `policy test` | Gone | Open, see below |
| `login`, `logout` | Gone | Not in the first version; the project secret comes from the environment |

### Who does what

| | MCP | CLI |
| --- | --- | --- |
| Purpose | Set up and operate | Review and sync |
| Does | Projects, origins, variables, team connections, users, events, approvals | Move the login config between files and a project |
| Used by | An agent, with or without a repository | An agent in a repository, a developer, a build step |
| Needs a model | Yes | No |

## Consequences

- A change to sign-in can be reviewed before users meet it, and what was
  tried on staging is the same files that reach production.
- Git history records sign-in changes next to the app code they belong to.
- A developer reads the files to see what the agent did.
- The MVP's first run, its server model and its console are untouched.
- The console has one writer fewer to reason about: it never changes
  configuration, whatever it ends up showing.
- The CLI comes back, at five commands with their logic on the server.
- There are two ways to change sign-in. The rule that picks one is the
  presence of the files, and the skill has to teach it.
- The file layout becomes a contract. Keeping it verbatim API documents ties
  it to the API's versioning and adds none of its own.

## What this does not guarantee

- **A direct apply still works.** A session without the repository, a script
  with the project secret, or an undo changes the server and no file. The
  defence is that `diff` and `apply` show it. Refusing it on the server, by
  binding a project to its repository, is a later step.
- **A restore can undo a fix.** A routine apply after an emergency change
  switches it back unless someone pulled. `apply` therefore always shows what
  it reverts before it writes.
- **"What is on the branch is live" needs someone to run `apply`.** The build
  step or a pipeline makes it hold; without one it is a habit.

## Open questions

1. Application `redirect_uris` and API `identifier`s do not accept
   variables: the server refuses `${{ APP_ORIGIN }}/callback` as not a valid
   redirect target. One set of files for several projects therefore lists
   every environment's redirect URI on the client, and cannot give an API a
   different identifier per environment. Should those fields take variables,
   or should an environment be able to override part of a file?
2. The directory's name. `.zitadel/` is the local server's data directory in
   the MVP, so the first CLI uses `zitadel/` beside `zitadel.json`, which can
   name another directory under `config`. Is that the name to keep?
3. `policy test` ran a project's policy test cases from files. Does it return
   as a command, or as a check `validate` runs?
4. A person running the CLI by hand against a claimed project: the project
   secret, or a personal access token (ADR 095)?
5. Per-customer branding. The flow response already describes branding as
   inherited "app → team → project", and nothing sets the team level. A
   per-team branding, chosen like a team connection by `hint.team_id` or the
   email's domain, would be runtime data on the team and needs its own
   contract.

## Not decided here

- Binding a project to a repository on the server, and refusing direct
  applies to it.
- What the console shows beyond the MVP's pages: runtime resources,
  configuration for review, or both (§9). It blocks nothing today.
- Showing in the console which commit is live on which project.
- Whether this lands inside the MVP branch or after it.
