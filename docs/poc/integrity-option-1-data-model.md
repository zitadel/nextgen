# Integrity option 1: what would leave the data model

This note belongs to the proof of concept on `poc/integrity-validate-on-save`.
It lists what the "validate every save" option would remove from the data
model if it were adopted. The proof of concept removes nothing: it drives the
existing release and deployment tables from inside one save.

## What this proof of concept is

It keeps the bundle check and the atomic write of a release, and removes the
release as a thing that exists afterwards. Applying the whole folder is a
release that is built, deployed and forgotten in one step. The difference
from `main` is not the checking. It is that nothing is kept between "checked"
and "live".

Every project saves this way; there is no per-project mode. There are two
kinds of save, and the same rules hold for both:

1. **One resource** (`zitadel apply <file>`, or a single API write such as
   the console's). It is checked against everything that is live.
2. **The whole folder** (`zitadel apply`). Every file is checked together, on
   the end state, and saved in one transaction. There is no in-between state.
   A resource the folder does not hold stays as it is: an apply never removes
   anything, because connections and applications are also managed through
   the API.

A save is refused only for what is wrong with a resource it saves: its
document, or a link it makes to another resource (a flow field its schema
does not have, a connection that is not there). Whatever else it breaks comes
back as a warning and does not stop it: a live resource it leaves unfit (a
flow that no longer collects a field the schema now requires), and the
authentication policy's requirements (`mfa_enabled` with no way to meet it).
`strict` (`zitadel apply --strict`, `?strict=true` on a single save) refuses
on the warnings too. Warnings come back in the apply answer's `warnings` and
in the `Zitadel-Warnings` header of a single save.

Adding a required field to the user schema alone is saved with a
`required_field_not_collected` warning for each flow, and refused with
`--strict`. The same schema change applied together with the flows that
collect the field has nothing to warn about.

A save of files never overwrites a change made outside the files. Each
project keeps, per resource, the revision that `zitadel apply` last saved
(`projects.applied_revisions`). An apply that would change a resource whose
live revision is not that one, because it was changed through the API or the
console since, or because the files never saved it, is refused with
`integrity.would_overwrite`, naming each resource. `--force` overwrites.

| Part of a release | In this proof of concept |
| --- | --- |
| Validating a set of changes together, on the end state | Kept |
| Saving them atomically | Kept |
| A conflict check against what is live | Kept, as `expected_version` on the API. `zitadel apply` does not send it; it is guarded by the overwrite check above instead |
| A stored snapshot to point at later | Dropped from what the user sees. One is still written per accepted save |
| A separate deploy step | Dropped from the CLI. The release and deployment endpoints still answer for such a project; nothing refuses them |
| Preview of a bundle before it is live | Not offered. `--dry-run` checks a change without saving it. Preview origins are not handled |
| Roll back to an earlier snapshot | Dropped from the CLI; undo is applying the earlier files again. The rollback endpoint still answers |
| Sign-ins in progress finishing on the configuration they started with | Expected to still happen, only because of the hidden release: the runtime code is unchanged. The demo does not exercise it. A real build with one live version would not have it |

Existing users who lack a newly required field are not looked at, by either
kind of save.

The hidden release and deployment written per accepted save are a shortcut to
reach the behaviour, not the intended design. The rest of this note lists what
would leave the data model without them.

## What the option keeps true

A project has one configuration, and it is the live one. Every accepted save
is checked against the rest of it and served at once. Nothing is saved without being served, and nothing is served on one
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
- Here the newest revision of a resource is the live one, so the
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
the current primary origins. A refusal rolls all of it back. Releases and
deployments are therefore still written, one of each per accepted save. The
live flows are carried into each hidden release as they are, and the release
rules report every finding, which the save sorts into refusals and warnings.
