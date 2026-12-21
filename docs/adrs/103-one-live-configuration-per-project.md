# ADR 103: One Live Configuration per Project

> **Status:** Proposed
> **Date:** 2026-12-21
> **Context:** The team decision of 2026-12-21 to drop releases and
> deployments in favour of plain saves, after three proofs of concept:
> validate on save ([#4106](https://github.com/zitadel/nextgen/pull/4106)),
> pinned Logins ([#4107](https://github.com/zitadel/nextgen/pull/4107)) and
> `zitadel check` ([#4070](https://github.com/zitadel/nextgen/pull/4070)).
> **Supersedes:** [ADR 069](069-variables-per-kind-frozen-per-deployment.md),
> [ADR 085](085-which-release-serves-a-request.md),
> [ADR 091](091-release-pinning.md)
> **Amends:** [ADR 007](007-gitops-configuration-surface.md),
> [ADR 035](035-configuration-environments.md),
> [ADR 036](036-api-credential-planes.md),
> [ADR 062](062-per-environment-variables-and-secrets.md),
> [ADR 063](063-resource-revisions-fixed-id-and-revision-id.md),
> [ADR 064](064-cli-resource-commands.md),
> [ADR 068](068-project-is-the-data-boundary.md),
> [ADR 082](082-oauth-and-oidc-server.md) §1 and §3,
> [ADR 102](102-team-connections.md) §1 and §5. See
> [Documentation impact](#documentation-impact) for what changes in each.
> **Related:** [ADR 097](097-authentication-requirements.md), and ADR 104
> (forking a project), which is proposed in its own pull request

## Context

Today a change is live after three steps:

1. **Save.** A new revision of the resource is written. Nothing serves it.
2. **Build a release.** It names one revision of each resource and checks
   them as a whole ([ADR 035](035-configuration-environments.md)).
3. **Deploy.** The release becomes live for the project's primary origins or
   for one preview URL ([ADR 085](085-which-release-serves-a-request.md)).

This is being dropped for three reasons:

- A developer must learn releases and deployments before the first sign-in
  works, and must build and deploy to change one label.
- Some resources are already live without a release: a team connection
  ([ADR 102](102-team-connections.md) §5) and a registered application
  ([ADR 082](082-oauth-and-oidc-server.md) §3). Two kinds of resources are
  hard to explain.
- A tool that writes one resource at a time, such as a Terraform provider,
  has no natural place for "build, then deploy".

Three proofs of concept were built:

| Proof of concept | What it does | Why it was not chosen |
| --- | --- | --- |
| Validate on save ([#4106](https://github.com/zitadel/nextgen/pull/4106)) | A save is live at once, and is refused when it leaves anything inconsistent | A change across two resources needs three ordered saves |
| Pinned Logins ([#4107](https://github.com/zitadel/nextgen/pull/4107)) | A Login pins the revisions it serves and is updated in a separate step | A second step and a second concept. Held until a customer asks |
| `zitadel check` ([#4070](https://github.com/zitadel/nextgen/pull/4070), a draft) | Runs each sign-in locally, before and after a change | Chosen as the direction for proving a change. It does not exist yet (§4) |

The team chose the smallest model: a save is live, and it is refused only
when it is broken by itself.

## Decision

A project has one configuration, and it is the live one.

### 1. A save is live

Every accepted save is served at once to every request of the project. The
newest revision of a resource is the one served. There is no release, no
deployment and no project mode.

### 2. A save holds one resource or many

Each kind of resource keeps the write it has today. It is one call,
"publish": it creates the resource, or writes a new revision of it. The
console, the SDKs and a Terraform provider use it.

One more endpoint publishes many resources at once. `zitadel apply` uses it.

```
POST /projects/{project_id}/flow_definitions    publish one. Exists today
POST /projects/{project_id}/apply               publish many. New, the path is a placeholder
```

This ADR adds no update and no delete endpoint. A configuration resource
cannot be deleted today
([#1013](https://github.com/zitadel/nextgen/issues/1013) tracks it for
connections and applications).

A save of many resources:

- is accepted whole or not at all,
- is checked on its end state: its resources together, plus the live
  resources it does not hold,
- never removes a resource. What the folder does not hold stays as it is.

`zitadel apply` is a new command. It replaces `zitadel deploy`.

```bash
zitadel apply          # the whole .zitadel folder, one save
zitadel apply <file>   # one resource, also one save
```

Saving many at once matters when a change spans resources. A new required
field and the flow step that collects it arrive together, so the project is
never live with only one of them.

### 3. Every write names the revision it replaces

> A write names the revision it replaces. When the newest revision is a
> different one, the write is refused.

The `revision_id` of a resource is the lock
([ADR 063](063-resource-revisions-fixed-id-and-revision-id.md)). Each save
makes a new one. Nothing new is stored, and the project has no version of
its own.

Connections, policies and applications answer a `revision_id` today. Flow
definitions, user schemas and branding do not yet. They get one with ADR
063, which this rule depends on.

**One resource**

```
POST /projects/{project_id}/flow_definitions
If-Match: "<the revision_id that was read>"
→ 201     the newest revision was that one. A new revision is written
→ 412     it was not. Nothing is written
```

| The write names | Rule |
| --- | --- |
| A revision | Refused when the newest revision is another one |
| "No revision yet" | Refused when the resource exists |
| "Any revision" | Overwrites, on purpose |
| Nothing | Open: refused, or overwrites as today |

The example uses the `If-Match` header. Whether the expected revision is a
header or a field of the body is left to the API contract.

Two people who change two different resources do not block each other.

**Many resources**

The apply endpoint takes the expected revision once per resource. `null`
means "this resource does not exist yet".

```jsonc
// POST /projects/{project_id}/apply
{
  "resources": [
    { "kind": "flow",        "name": "login",    "expected_revision_id": "rev_41", "content": { } },
    { "kind": "user_schema", "name": "customer", "expected_revision_id": "rev_17", "content": { } },
    { "kind": "flow",        "name": "step-up",  "expected_revision_id": null,     "content": { } }
  ]
}
```

In one transaction the server compares every expected revision, checks the
end state (§4) and writes. When one revision differs, the answer lists those
resources and nothing is written.

It is the same kind of write as a save of one resource. Nothing records
which endpoint made a revision.

**`zitadel apply`**

1. Reads the live resources and their revisions.
2. Shows the difference between the folder and the live resources.
3. Writes in one call, with the revisions it read.

The project is chosen as today, with `--env`. The output below is an
illustration.

```
$ zitadel apply --env production

  ~ flows/login          changed
  + flows/step-up        new
  ~ policies/password    changed

Applied 3 resources.
```

Both flags are new:

| Flag | What it does |
| --- | --- |
| `--dry-run` | Steps 1 and 2, plus the refusals and warnings of the save. Writes nothing |
| `--overwrite` | Names no revisions. Replaces whatever is there |

When a resource changed between step 1 and step 3, the save is refused.
Running the command again reads the new state.

**A change made in the console**

`zitadel apply` cannot tell why a file differs from the live resource. "The
file was changed" and "the resource was changed in the console" look the
same, and apply replaces the resource with the file.

A person catches it, not the server: the pull request runs
`zitadel apply --dry-run` against the target project. A resource in the
difference that the pull request did not touch was changed outside the
folder.

`zitadel pull` brings such a change into the folder. Today it writes the
content of a release to the files. With this ADR it writes the newest
revisions.

### 4. What a save refuses

A save is refused for two reasons only:

1. **Its own broken links.** A flow names a user schema or a connection that
   does not exist.
2. **Deleting something in use.** A variable that a document still names. The
   same holds for a connection or a user schema once these can be deleted
   (#1013).

Everything else is a warning. The save is accepted, and the answer lists
what may now be wrong.

| Example | Result |
| --- | --- |
| A flow names a connection that does not exist | Refused |
| A variable that a document names is deleted | Refused |
| A user schema gains a required field that no flow collects | Warning |
| A policy requires a second factor that no flow asks for ([ADR 097](097-authentication-requirements.md)) | Warning |

```jsonc
// 200. An illustration, not the contract
{
  "warnings": [
    {
      "code": "required_field_not_collected",
      "resource": "user-schema/customer",
      "detail": "The flow 'login' does not collect 'phone'."
    }
  ]
}
```

`strict` turns warnings into refusals. It is opt-in.

#### The feedback loop: `zitadel check` (proposed, does not exist yet)

A save accepts a configuration with warnings, so something else must show
that the configuration works. That is a check that performs the real
operations on the whole configuration.

`zitadel check` is proposed for this. It does not exist yet.
[#4070](https://github.com/zitadel/nextgen/pull/4070) is a draft proof of
concept.

What it should do:

- **Perform the operations.** It starts every flow of the configuration and
  walks it to the end: it registers a user, signs in, and answers each step,
  against a server that runs the configuration.
- **No browser.** It is not an end-to-end test. How the login looks does not
  matter here, only whether each flow can be completed.
- **Catch regressions.** It runs before and after a change and reports what
  changed for a user: a flow that no longer completes, a step that is new, a
  user who can no longer sign in.
- **Run locally and in CI**, so that a pull request shows the result before
  the configuration is applied.

What the proof of concept does today: it runs against a local server, with a
stand-in OIDC provider and a software passkey. It does not cover email or
SMS codes, and it follows one path per flow.

Until it exists, the proof of a change is the warnings of
`zitadel apply --dry-run` and a review in git.

### 5. Variables and secrets are live

A project has one value per name. Setting a variable or a secret takes
effect at once for every request.

| | Today (ADR 069) | With this ADR |
| --- | --- | --- |
| Values per name | Two, one per kind: `primary` and `preview` | One |
| A changed value is served | After the next deployment | At once |
| A name that is missing | The deployment is refused | The save that names it is refused, and a name in use cannot be deleted (§4) |

What follows:

- Rotating a secret is one write.
- A wrong value breaks sign-in at once.
- A configuration change and the variable it needs are two writes. The
  variable is set first.

### 6. A sign-in in progress restarts

When the flow it runs has changed, a sign-in starts again. It does not
finish on the old configuration.

Finishing on the configuration it started with ("skew protection") is left
for later.

### 7. A configuration change is previewed in another project

Three things change:

1. **A project serves the same configuration to every URL.** Today a preview
   URL can be served another configuration than production, inside the same
   project. That ends.
2. **`zitadel preview` is removed.** It deploys the configuration of a pull
   request to one preview URL. Without deployments it has nothing to do.
3. **A configuration change is tried in a different project**, before it is
   applied to production.

Staging and production are two projects already
([ADR 068](068-project-is-the-data-boundary.md)). What is new is that a
preview needs a project too. Today it lives inside the production project.

**Example: a pull request changes the login flow**

| | Today | With this ADR |
| --- | --- | --- |
| Where the change runs | In the production project, on the preview URL only | In another project |
| Command | `zitadel preview --origin <preview URL>` | `zitadel apply --env <the other project's environment>` |
| Who can sign in | The production users | The users of the other project |
| Variables and secrets | Those of kind `preview` | Those of the other project |
| Production is touched | No | No |

A pull request that changes only the app, and not the configuration, needs
none of this. Its preview URL is served the live configuration of the
project it points at.

**Until forking exists**, the other project is a staging project:

1. Run `zitadel check` locally on the change, once it exists (§4).
2. Apply the folder to the staging project. The preview app of the pull
   request points at it.
3. After the merge, CI applies the folder to production.

What this costs:

- A preview no longer signs in with a production user.
- Variables and secrets are entered once per project.
- An external provider must know the callback address of each project.
- Two pull requests that change the configuration share the staging
  project.

**Later**, the other project is a fork: a copy of a project's configuration,
made in one call. ADR 104 proposes it in its own pull request. It is not
part of this decision.

### 8. Applications and connections are no longer of two kinds

Today an application or a connection is one of two kinds:

| | Declared | Registered |
| --- | --- | --- |
| Example | The developer's own web app. A connection to Google | A customer's application made through the API. A customer Team's connection ([ADR 102](102-team-connections.md)) |
| Written by | A file in `.zitadel/` and a deployment | The API |
| Takes effect | After a deployment | At once |
| Can be changed in the console or the API | No | Yes |

[ADR 082](082-oauth-and-oidc-server.md) §3 defines the two kinds for
applications, and ADR 102 follows it for connections.

With this ADR both columns are the same. Every application and every
connection is written through its own endpoints, takes effect at once, and
can be changed anywhere (§1, §2). So there is one kind. Some of them also
have a file in the folder, and the server does not record which.

What this means for the two ADRs:

- **ADR 082 §3.** "Declared" and "registered" are no longer needed as words.
- **ADR 102 §5.** It says that a team connection takes effect without a
  deployment. That is now true of every connection, so the section is no
  longer needed. A team connection is a connection that names a Team with
  `team_id`. Its `enabled` switch stays.

Three things that followed from the kind stay, as fields:

| Stays | How |
| --- | --- |
| The owner of an application, and who may change it | A field, and a permission check on the write |
| First-party or third-party | Already a field of each client. Its default no longer follows the kind |
| Where a client's secret comes from | Chosen per client: a variable that the document names, or a secret that the server generates and stores as a hash |

A client that registers itself (ADR 082 §9) is a record of its own and does
not change.

**One guard is lost.** Today a file cannot take the slug of a customer's
application. With this ADR `zitadel apply` finds that application and
replaces it with the file. The difference on the pull request shows it
(§3). Whether the owner check also refuses it is an open question.

### 9. What leaves

| Leaves | Replaced by |
| --- | --- |
| Releases | The newest revision of each resource is served (§1) |
| Deployments | A save (§1) |
| Rollback | Saving the older content again, see below |
| `expected_deployment_id` | The revision of each resource (§3) |
| Preview deployments and `zitadel preview` | Another project (§7) |
| Variable kinds and the frozen variable sets | One value per name (§5) |
| Release and deployment ids on a sign-in in progress | The revision of its flow (§6) |
| Release pinning ([ADR 091](091-release-pinning.md)) | Nothing yet (§6) |
| Declared and registered as two kinds of resource | One kind (§8) |
| `zitadel deploy`, `release`, `deployment`, `preview` | `zitadel apply` |
| `zitadel pull` of a release or a deployment | `zitadel pull` of the live configuration (§3) |

**Rollback.** Going back means saving the older content again. That save is
checked like any other (§4). Resource revisions stay as history, so the
older content of a resource can be read. A secret's older value cannot: it
is entered again.

**Order of work**

1. A `revision_id` on the kinds that lack one (ADR 063), the expected
   revision on each publish call, and the apply endpoint with its refusals
   and warnings.
2. Requests are served the newest revisions and the current variables. A
   sign-in in progress restarts.
3. `zitadel apply` uses the new endpoint. The old commands still work.
4. Existing projects move: the content of the live release becomes the live
   configuration.
5. Releases, deployments, previews and variable kinds are removed from the
   API, the CLI, the console and storage.

## What changes, by area

This section lists the changes against what `main` has today. A name marked
"new" is proposed here and may change.

Where a path below also exists under `/platform`, it changes the same way.

### API

**Removed**

| Endpoint | Today |
| --- | --- |
| `POST /projects/{project_id}/releases` | Create a release |
| `POST /projects/{project_id}/releases/build` | Build a release from files |
| `GET /projects/{project_id}/releases`, `GET …/releases/{release_id}` | List and read releases |
| `POST …/releases/{release_id}/revoke` | Revoke a release |
| `POST /projects/{project_id}/deployments` | Create a deployment |
| `GET /projects/{project_id}/deployments`, `GET …/deployments/{deployment_id}` | List and read deployments |
| `POST …/deployments/{deployment_id}/rollback` | Roll back |
| `GET …/deployments/{deployment_id}/variables` | The variables a deployment froze |
| `GET /projects/{project_id}/previews`, `POST …/previews/remove` | List and remove previews |

With them go:

- the error codes that start with `rel.` and `dep.`, and
  `proj.preview_not_live`,
- the events `release.created`, `release.revoked`, `deployment.created` and
  `preview.removed`,
- `expected_deployment_id`.

**Changed**

| Endpoint | Today | With this ADR |
| --- | --- | --- |
| The publish calls: `POST …/schemas`, `…/flow_definitions`, `…/connections`, `…/applications`, `…/policies`, `…/branding` | Write a revision that nothing serves until a deployment | The revision is served at once (§1) |
| The same calls, request | No expected revision | The caller names the revision it replaces (§3) |
| The same calls, answer | The resource | The resource, and a list of warnings (§4) |
| `POST …/schemas`, `…/flow_definitions`, `…/branding` | Answer an `id` that is the id of the revision | Answer a fixed `id` and a `revision_id`, as connections, applications and policies do (ADR 063) |
| `GET`, `PATCH`, `DELETE …/variables`, `GET …/variables/{variable_name}` | Take `?kind=primary` or `preview`, and answer a value per kind | No `kind`. One value per name (§5) |
| `PATCH …/variables`, `DELETE …/variables/{variable_name}` | Remove any name | Refused when a document still names it (§4) |
| The events `variable.set` and `variable.removed` | Carry `kind` | No `kind` |
| `GET …/applications/{application_id}` and the publish answer | Carry `declared` | No `declared` (§8) |
| `POST …/origins`, and `origins` of a project | A pattern is of kind `primary` or `preview`. `preview` bounds the URLs a preview deployment may register | Open: `preview` is removed, or it admits requests from the URLs it matches |
| The `Origin` header on `POST …/flows` and `PUT …/users/{user_id}/password` | Selects the deployment that serves the request | Selects nothing. It is still checked against the project's origins |

**New**

| What | Shape |
| --- | --- |
| The apply endpoint (§2) | It can take the bundle that `POST …/releases/build` takes today: the resources of `.zitadel/`, grouped by kind. It adds an expected revision per resource. The path, and where the expected revisions sit, are not decided. The body in §3 is an illustration |
| A dry run of the apply endpoint | Answers the refusals and warnings, and writes nothing |
| `strict`, on a publish call and on the apply endpoint | Turns warnings into refusals (§4) |
| An error for "the newest revision is another one" (§3) | The code is not decided |
| The warnings (§4) | A list of code, resource and detail. The codes are not decided |

### CLI

The project is chosen as today, with `--env` or `--env-file`.

**Removed**

| Command | Today |
| --- | --- |
| `zitadel deploy` | Builds a release from `.zitadel/` and deploys it |
| `zitadel release create`, `release revoke` | Build a release without deploying it, and revoke one |
| `zitadel deployment create`, `get`, `list`, `rollback` | Deploy an existing release, read deployments, roll back |
| `zitadel preview`, `preview list`, `preview rm` | Deploy to the preview URLs of a pull request, and manage previews |

**Changed**

| Command | Today | With this ADR |
| --- | --- | --- |
| `zitadel pull [target]` | Writes `.zitadel/` from a release. The target is `latest`, a release id or a deployment id | Writes `.zitadel/` from the newest revisions. No target |
| `zitadel variable set`, `variable list` | Take `--preview` | No `--preview` (§5) |
| `zitadel origin add --kind primary\|preview` | Adds a pattern of either kind | Follows the open question on `preview` origins |
| `zitadel application create` | Writes the file. The application exists after a deploy | Writes the file. The application exists after `zitadel apply` |

**New**

| Command | What it does |
| --- | --- |
| `zitadel apply` | Publishes the `.zitadel/` folder in one save (§2, §3) |
| `zitadel apply <file>` | Publishes one resource |
| `zitadel apply --dry-run` | Shows the difference, the refusals and the warnings. Writes nothing. Replaces `zitadel deploy --dry-run` |
| `zitadel apply --overwrite` | Names no revisions, and replaces whatever is there |

`zitadel check` is proposed on its own (§4).

### Runtime

**How a request finds its configuration**

| Step | Today | With this ADR |
| --- | --- | --- |
| 1 | The `Origin` is checked against the project's origins | The same |
| 2 | The origin selects a deployment: the newest primary deployment, or the preview deployment of that URL. No origin selects the newest primary deployment | There is no step 2 |
| 3 | The deployment names a release. A revoked release serves nothing | There is no step 3 |
| 4 | The release pins one revision of each resource, and the request reads those | The request reads the newest revision of each resource |
| 5 | Variables come from the set the deployment froze | Variables are read as they are now |

The resources read through a release today, and directly with this ADR:
flow definitions, user schemas, connections, policies, branding and
applications, including the application a consent screen shows.

**What a request can no longer be answered**

| Today | With this ADR |
| --- | --- |
| `rel.not_deployed`: nothing is deployed to this origin | Gone. A project serves what it holds. A project with no flow definition needs an answer of its own |
| `proj.preview_not_live`: no live preview for this origin | Gone |
| A release was revoked | Gone |

**A sign-in in progress**

| | Today | With this ADR |
| --- | --- | --- |
| What it remembers | The deployment and the release it started on. An authorization code starts with its deployment id | The revision of its flow |
| A deployment or a save in the middle | It finishes on the release it started on | It starts again when its flow changed (§6) |

**Other effects**

- A save is served by the next request. A cache of configuration, where one
  exists, must follow the newest revision.
- A preview has no expiry to track.
- A new project serves a sign-in as soon as it holds a flow. Nothing has to
  be deployed first.

## Consequences

### Positive

- One concept: a save is live, in the console, the API, the CLI and a
  Terraform provider alike.
- A new project signs in without a deployment.
- Every resource follows one rule, including team connections and
  applications.
- Rotating a secret needs no deployment.

### Negative / Risks

- **In-between states are live.** A change made in several single saves is
  live after each of them. One save of many resources avoids it, and a tool
  that writes one resource at a time cannot.
- **A warning can be ignored.** Without `strict`, a project can save a
  configuration in which a sign-in fails.
- **The check this decision relies on does not exist yet.** Until
  `zitadel check` ships, nothing runs a configuration before it is live
  (§4).
- **A mistake is live at once**, for configuration and for secrets.
- **`zitadel apply` replaces a change made in the console** when nobody
  reads the difference first (§3).
- **No preview of a configuration change inside a project** (§7).
- **No rollback in one step** (§9).
- **A save interrupts sign-ins in progress** (§6).
- **No record of what was live at a given time.** A release answered that.

## Open questions

- Whether `strict` is a setting of the project, a flag on one save, or both.
- The full list of refusals and warnings. §4 gives the rule and examples.
- Whether a write that names no revision is refused or overwrites, for the
  clients that exist today.
- Whether "its flow changed" in §6 also covers the user schema and the
  connections the flow uses.
- Whether the apply endpoint can carry variable values, so that a change and
  its variable are one save.
- Whether `zitadel apply` may replace an application that another principal
  owns, or needs `--overwrite` for it (§8).
- The default of first-party or third-party for a new client (§8).
- Whether a preview origin may be served a production project's
  configuration and secrets.
- Whether step 5 of the order of work waits for forks, and for
  `zitadel check`.
- What `zitadel check` must cover before it can gate an apply in CI: email
  and SMS codes, every path of a flow, and a server that is not local.
- Whether a log of saves is kept as the record of what was live.
- Whether `zitadel apply` gets a saved plan later: the dry run of a pull
  request stores the revisions it read, and the apply after the merge names
  them. It is the rule of §3 with an older read.

## Rejected alternatives

| Alternative | Why not |
| --- | --- |
| Keep releases and deployments | The three steps and the two concepts are the problem. |
| Refuse every save that leaves a warning | A change across two resources needs three ordered saves. It is kept as `strict`. |
| Pinned Logins | A second step and a second concept. Held until a customer asks. |
| Keep releases, hidden from the user | It keeps the tables and the code without their purpose. |
| One version for the whole project, such as its `updated_at` | Saving a flow would be refused because someone changed the branding. |
| A lock file in the repository with the revisions that apply wrote | One folder is applied to several projects, and each would need its own. |
| The server records which revisions apply wrote, and apply refuses to replace another one | Two kinds of write. A change made in the console is shown in the difference instead (§3). |
| Keep the `preview` kind of a variable | Nothing reads it once a preview is served the live configuration. |

## Documentation impact

Each ADR below ends with an amendment section that points here, marked as
proposed. The rest of its text is unchanged.

| ADR | What changes |
| --- | --- |
| [007](007-gitops-configuration-surface.md) | `apply` comes back |
| [035](035-configuration-environments.md) | Releases and deployments are removed |
| [036](036-api-credential-planes.md) | No "newest primary deployment" for a caller without an origin |
| [040](040-tenant-login-templates-editable-config.md), [045](045-copy-overlays-as-branding-revisions.md) | Branding is not resolved through a release |
| [062](062-per-environment-variables-and-secrets.md) | A variable has no kind, and no deployment checks it |
| [063](063-resource-revisions-fixed-id-and-revision-id.md) | No release pins a revision. The `revision_id` is the lock |
| [064](064-cli-resource-commands.md) | Configuration resources are not shipped through a release |
| [068](068-project-is-the-data-boundary.md) | Configuration does not vary by origin |
| [082](082-oauth-and-oidc-server.md) §1, §3 | No declared and registered applications. The owner, the party and the secret stay as fields |
| [102](102-team-connections.md) §1, §5 | A team connection is a connection with a `team_id`. No connection is part of a release |
| [069](069-variables-per-kind-frozen-per-deployment.md), [085](085-which-release-serves-a-request.md), [091](091-release-pinning.md) | Superseded |

Not done yet: the guides on `zitadel deploy`, `zitadel preview` and variable
kinds, and the CLI skill.
