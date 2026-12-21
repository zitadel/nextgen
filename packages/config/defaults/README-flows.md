# `.zitadel/flows/`

Flow definitions. Each JSON file describes an end-to-end journey —
which fields the user sees at each step, which credentials are checked,
and how one step transitions to the next. The Zitadel flow engine runs
these on the server; the widget renders whatever the engine emits.

Flow definitions and schemas work together: the user schema in
`.zitadel/schemas/` defines **what** data exists, the flow definition
decides **when and where** users are asked to provide it. If you add a
property to the schema, users won't see a new field until a step of a
flow definition lists it.

## What's in a flow definition

- `purposes` — entry step for each purpose (`login`, `register`, …). A
  single flow definition can serve multiple purposes.
- `steps[]` — the ordered list of screens. Each step's `fields[]`
  references properties of the flow definition's user schema (or reserved
  tokens like `x-auth-methods#password`), and `transitions` wires it to
  the next step.
- `user_schema` — the user schema the flow runs against, named by its
  `objectType`. The flow always uses that schema's newest revision.
- `audience` (optional) — scopes the flow definition to specific apps or
  teams.

## Making changes

The common workflow:

1. Edit the flow definition (and, if it needs new data, the schema in
   `.zitadel/schemas/` first).
2. Run `zitadel deploy --dry-run` to preview the change.
3. Run `zitadel deploy` to publish it.

Every deploy of an edited flow definition publishes a new immutable
revision, and the deployed release pins it. Earlier revisions stay
readable by id, but only the pinned one is served. A login that pins the
flow definition's name serves that revision. A login without a pin serves
the project default: of the flow definitions the release pins, the newest
unscoped one for its purpose, whatever its name, so revising a flow
definition can make it the project default.

### Collect another field

Add the property to the schema in `.zitadel/schemas/` first, then list it
in the step that should ask for it. Values must be properties of the
pinned schema, or reserved credential tokens such as
`x-auth-methods#password`:

```json
{ "name": "register", "fields": ["email", "company"] }
```

A property the schema lists as `required` must be collected by some step
of every flow that uses the schema, or `zitadel deploy --dry-run` stops
with `required fields [...] in user schema are missing in the flow
definition steps`.

### Change the order of fields

A step shows its fields in the order of `fields`:

```json
{ "name": "register", "fields": ["company", "email"] }
```

### Add a step

Add a step object to `steps[]` and point a transition at it. The order of
`steps[]` does not set the order of screens; the transitions do:

```json
{
  "name": "register",
  "fields": ["email"],
  "transitions": { "submit": { "target": "company-details" } }
},
{
  "name": "company-details",
  "fields": ["company"],
  "actions": [{ "name": "submit", "kind": "submit", "primary": true }],
  "transitions": { "submit": { "target": "register-password" } }
}
```

Keep the step's other transitions, such as `user_already_exists`. To
remove a step, remove it and every transition that targets it.

### Offer a password or a passkey

A step offers a password when its `fields` list
`x-auth-methods#password`; its `submit` checks the password, or sets it
on a step with `"on_success": "create_user"`. A step offers a passkey
through an action: `kind: passkey` signs an existing user in,
`kind: passkey_register` creates the user with a passkey at sign-up.
Each needs a transition with the action's name:

```json
{
  "actions": [
    { "name": "submit", "kind": "submit", "primary": true },
    { "name": "passkey", "kind": "passkey", "primary": false }
  ],
  "transitions": {
    "submit": { "target": "password" },
    "passkey": { "target": "done" }
  }
}
```

A step offers social sign-in through `sso_providers`, which
`zitadel connection add` writes.

The schema must enable the method as well: run
`zitadel sign-in password|passkey enable`. Before
`zitadel sign-in password|passkey disable`, remove the method from
the flow: the steps that collect `x-auth-methods#password` (removing only
the field leaves a step that signs nobody in), or the passkey actions.
Retarget every transition that targets a removed step, or remove it
with the action it belongs to. If you remove the login entry step, point
`purposes.login` at another step.

Guide: https://preview.zitadel.com/docs/guides/sign-in-methods

### Ask for a passkey after the password

A step with no fields can follow the password step and offer a passkey
with three actions: `kind: passkey` signs in with the user's passkey,
`kind: passkey_register` creates one for the signed-in user, and a
`kind: navigate` action skips the step. Point the password step's `submit`
at it:

```json
{
  "name": "passkey",
  "fields": [],
  "actions": [
    { "name": "passkey", "kind": "passkey", "primary": true },
    { "name": "passkey_register", "kind": "passkey_register", "primary": false },
    { "name": "skip", "kind": "navigate", "primary": false }
  ],
  "transitions": {
    "passkey": { "target": "done" },
    "passkey_register": { "target": "done" },
    "skip": { "target": "done" }
  }
}
```

For sign-up, add a second step without the `passkey` action, because a new
user has no passkey, and point the `submit` of the step with
`"on_success": "create_user"` at it. `--preset password-passkey` scaffolds
both steps.

In a flow from `--preset password-passkey`, `zitadel connection add`
sends provider sign-ins to the passkey steps:

| The user | Step and outcome | Goes to |
| --- | --- | --- |
| Signs in with the provider | `sso_authenticated` on `identifier`, `password`, `register` and `sso-conflict` | `passkey` |
| Matched an existing account and entered its password | `submit` on `sso-conflict` | `passkey` |
| Is new and completed `register-sso` | `submit` on `register-sso` | `register-passkey` |
| Matched an existing account and used its passkey | `passkey` on `sso-conflict` | `done` |

The `passkey` action on `identifier` keeps going to `done`. After an account
match, a user who has no passkey does not see "Use a passkey"; the server
hides it. Other provider users see it, even when they have no passkey.

The command recognizes the preset by its `passkey` step: the `submit` of
`password`, or a provider sign-in, goes to it. A new user goes to
`register-passkey` when the flow has that step. In any other flow the command
ends every provider sign-in on `done`. It does the same in a flow whose
provider sign-ins already end on `done`, with none on `passkey`, and rewrites
none of its routes. To change such a flow, set the targets in the table by
hand.

Remove the `skip` action and its transition from both passkey steps before
you require MFA. Until then, users can enroll a passkey at their next
sign-in.

### Activate an invited user

`purposes.invite` redeems a `user_activation` invitation. The scaffolded
flow starts at an `invite` step that collects the reserved
`x-auth-methods#invitation` field (the login widget fills it from the
URL fragment `#token=…` once that capture ships with the invite UI), then
a password step with `on_success: reset_credential`. The invitation stays
pending until that password (or a passkey enrollment on the passkey-first
preset) succeeds.

Create the invitation with `user_activation` and a project
`invitation_login_url`; the minted link opens
`{invitation_login_url}?purpose=invite#token=…`.

### Help a user who forgot their password

A flow can't offer a "Forgot your password?" link yet: the server
doesn't run the `recovery` purpose, and it sends no reset email. To let
a user back in, set a new password for them from this project's
directory. Put it in a file, such as `password.json`, so it stays out of
your shell history:

```json
{ "password": "<new password>" }
```

```sh
zitadel api setUserPassword <user-id> --file password.json
rm password.json
```

Console shows the user's ID on their page under **Users**. In a terminal
the command prints `No content (204)` when it succeeds. A password that
breaks the project's password policy fails with `The password does not
meet the password policy.` and changes nothing. Give it to the user over a
channel you trust, and tell your users how to reach you, for example
with a link next to the login component.

### Link sign-in and sign-up

Pair a `kind: navigate` action with a transition that declares a local
`purpose`. The scaffolded `default-login.json` ships this in both
directions:

```json
"register": { "purpose": "register" }
```

The transition goes to that purpose's entry step, so it needs no
`target`. Navigation skips field validation (an empty email box can't
block the link), and the declared purpose is what makes the landing leg
run with the right semantics: register creates the user instead of
trying to verify one. Rules: the purpose must be one this flow
definition's `purposes` serves, a `target`, if you set one, must be that
purpose's entry step, and `purpose` never combines with `action` (which
targets another flow definition instead).

Keep transitions within one flow definition. Cross-flow jumps
(`action: switch` / `pivot`) deploy, with a warning, but are not yet
executed by the runtime: submitting through one fails with a 400
(`code: "flow.unsupported"`).

### Choose whether the flow switches on its own

The scaffolded flow wires two outcomes on its entry steps:
`user_not_found` (an email with no account continues as a sign-up) and
`user_already_exists` (an email that has an account continues a sign-up
as a sign-in):

```json
"user_not_found": { "target": "register" }
```

Both are optional. Remove one, and that email stays on its step with an
error instead (`error.user_not_found`, `error.user_already_exists`); the
"Sign up" and "Sign in" links keep working. `zitadel deploy --dry-run`
warns about a removed one and still deploys, except on a step that
offers a provider that creates users: there a provider's sign-in raises
`user_already_exists` too, so `deploy` requires it (and
`sso_user_not_found`), and `connection add` points it at the
step that resolves the collision. To serve only one purpose, list only
it in `purposes`.

### Change or hide the switch notice

After an automatic switch the login shows a notice saying why
(`notice.user_not_found`, `notice.user_already_exists`,
`notice.sso_user_not_found`). Change its text through the login's
`locales`; set the text to `""` to show none.

### Add another flow definition

Drop a new JSON file with its own `purposes` and a distinct `name` (for
example a kiosk login). See
[Multiple flow definitions](#multiple-flow-definitions) for how it gets
selected at runtime, and give it an `audience` before its first deploy
unless it should become the project default.

## Warnings when MFA is required

With `"mfa_enabled": true` in the `authentication` policy, `deploy`,
`deploy --dry-run`, `preview`, `release create` and `doctor` warn about each flow
with a transition that ends it without a passkey action. The warning names the
step and the action or outcome, such as `"skip" on step "passkey"`. The command
still succeeds. Only that last transition is checked: a user who used a passkey
earlier is not refused, but a user who has not used one by then is, once the
policy is enforced. To close such a route, remove its `skip` action or send it
to a step that offers `passkey` or `passkey_register`.

## Multiple flow definitions

All files in this folder are published on `deploy`, but each sign-in in the widget
follows exactly one flow definition. Which one:

- **By name** — give the flow definition a distinct `name` and pass it as
  `flowName` on `ZitadelLogin` (the `flow-name` attribute on
  `<zitadel-login>`). The server resolves that definition directly,
  whatever its `audience`; an unknown name or wrong purpose surfaces as
  a startup error in the widget.
- **By the project default** — without `flowName`, the server serves the
  project default: of the flow definitions the deployed release pins, the
  newest that serves the requested purpose and has no `audience`. Only the
  pinned revision counts, so adding an `audience` to a flow definition takes
  it out of the running once you deploy.

`audience.app_ids` / `audience.team_ids` select a flow definition only
for callers of the flow API that send a matching `hint` (app match beats
team match). `<zitadel-login>` sends no hint, so for the widget an
`audience` does one thing: it keeps the flow definition out of the
project default. A scoped flow definition is still served when no
unscoped one serves the purpose.

The flip side: a **new flow definition without an `audience`, or a
new revision of one, becomes the newest unscoped definition, i.e. the
project default for the purposes it serves**, the moment it deploys.
So an experiment can't silently take over `/login`, give the flow
definition an `audience` before its first `deploy` and select it by
`flowName`, or pin `flow-name` on the pages that should keep the current
project default.

## Presets

`zitadel project create` writes this folder from a preset: `password-first` (the
default root files), `--preset passkey-first` or `--preset password-passkey`.
The passkey-first flow definition enters login on a fields-less passkey step
with an email → password fallback path. The password-passkey flow definition
follows the password with a passkey step that uses, creates or skips a
passkey, at sign-in and at sign-up. The preset only decides the starting
point — edit anything here afterwards.

## Schema revisions

Editing a schema publishes a new immutable revision, and every flow
definition naming its `objectType` uses it from then on, with no change
to the files, so `deploy` never rewrites anything locally. Update
`steps[].fields[]` yourself when the edit added or removed properties a
step should collect.
