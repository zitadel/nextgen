# Integrity option 1: what would leave the data model

This note belongs to the proof of concept on `poc/integrity-validate-on-save`.
It lists what the "validate every save" option would remove from the data
model if it were adopted. The proof of concept removes nothing: it drives the
existing release and deployment tables from inside one save.

## What the option keeps true

In the `validate_on_save` mode a project has one configuration, and it is the
live one. Every accepted save is checked against the rest of it and served at
once. Nothing is saved without being served, and nothing is served on one
primary origin and not on another.

## What would leave

| Stored today | Where | Why it would leave |
| --- | --- | --- |
| Releases | `releases` (id, `content_hash`, message, git commit, revocation) | A release names a set of revisions to serve later. With no "later", the set is always "the newest revision of each resource". |
| Release pointers | `releases.pointers` (JSON array, one entry per pinned revision) | The pointers exist to pin revisions that are not the newest. The newest is always the one served. |
| Deployments | `deployments` (id, release, kind, reason, message, `deployed_at`) | A deployment records the act of making a release live. A save is that act. |
| Deployment origins | `deployment_origins` | They freeze which origins a deployment serves. Every primary origin serves the one configuration, so the project's origin list is enough. |
| Deployment variable sets | `deployment_variable_sets` | They freeze the variables a deployment was made with. Without deployments a variable change takes effect when it is saved, and needs the same check a save gets. |
| Release and deployment ids on runtime records | `auth_attempts.release_id`, `auth_attempts.deployment_id`, `auth_requests.release_id`, `auth_requests.deployment_id` | They seal a running flow to what was live when it started. See "What needs a replacement". |
| The expected-deployment guard | `expected_deployment_id` on a deployment request | Replaced by the `version` a write answers and `expected_version` on the next write. |

Preview deployments (`previews`, and deployments of kind `preview`) are out of
the proof of concept. They serve a configuration that is not the live one, by
design, so the option needs its own answer for them before these tables can
go.

## What needs a replacement

- **A version for the whole configuration.** The proof of concept answers the
  id of the newest primary deployment as `version`. Without deployments the
  project needs a counter, or a hash over the newest revision of every
  resource, that moves with every accepted save.
- **A seal for running flows.** A flow that started before a save must finish
  on the configuration it started with, or be refused cleanly. Today the
  attempt carries the release id. Without releases it would carry the revision
  of the flow definition and of the schema it started with, and the resource
  revisions must stay readable for as long as an attempt can live.
- **Rollback.** `deployment rollback` re-applies an older release. Without
  releases, going back means saving the older content again, which the check
  can refuse. Whether that is acceptable is a product decision.
- **History.** The deployment list is the record of what was live when. See
  the next section.

## Whether resource revisions stay as history

They can, and the proof of concept assumes they do.

- The revision tables (`json_schemas`, `flow_definitions`, `branding`,
  `idp_connection_revisions`, `policy_revisions`, `application_revisions`) already hold every accepted save, in order, per resource.
- In this mode the newest revision of a resource is the live one, so the
  tables answer "what is live" without a pointer.
- What they do not answer is "what was the whole configuration at 14:02". A
  release answers that today. Keeping it needs either the per-project version
  counter stamped on every revision, or an append-only log of saves
  (version, resource, revision, who, when). The log is the smaller of the two
  and also replaces the deployment list as the audit trail.
- A refused save writes no revision, so the history holds only configurations
  that were valid as a whole.

## What the proof of concept does instead

One save runs in one transaction: lock the project, read the live release's
content, replace or add the saved resources, build a release, and deploy it to
the current primary origins. A failed check rolls all of it back. Releases and
deployments are therefore still written, one of each per accepted save, and
the CLI hides the commands that read them.
