# Authoring

## `.zitadel/policies/` and the CLI

Instances are files the developer owns: `.zitadel/policies/<policy>.json`,
one per policy and named after it. A file is the publish body
(`POST /policies`) plus the editor `$schema`, which points at the
`policy.json` meta-schema generated from the OpenAPI publish union:

```json
{
  "$schema": "../meta/policy.json",
  "policy": "password",
  "config": { "min_length": 12 }
}
```

- `zitadel setup` writes and publishes the password policy file with the
  minimum length the developer picks: the wizard offers 15 characters
  (preselected and recommended, NIST's minimum for a password that is the
  only factor), 8 (NIST's minimum with a second factor, for when a project
  can require multi-factor sign-in) or none, and a run with nobody to ask
  writes 15 unless `--password-min-length` says otherwise (0 sets none). The
  value lands in the project's own file, so it is configuration the project
  can read and change, not a server default
  ([ADR 066, No server defaults](../../adrs/066-operation-policies.md#no-server-defaults)).
  Without a minimum only the domain guards (non-empty, at most 200 code points)
  apply. An existing policy
  file holds a project's chosen rules: setup refuses it, and `--force` keeps
  it and publishes it to the new project instead of replacing it; a minimum
  given then goes into it, and 0 removes its `min_length`. Against a
  server without the policy endpoints, setup warns and writes no policy.
- `zitadel deploy` carries the files in the release bundle (`policies`,
  [ADR 035](../../adrs/035-configuration-environments.md)). The release build
  publishes a changed config as a new revision of the policy and
  pins it; an unchanged one reuses the newest revision. Like an IdP
  connection, a policy keeps one id while the server keeps its revisions.
- `zitadel policy test [policy]` evaluates the cases in
  `<policy>.test.json` against the sibling policy file, or with
  `--release <id>` against the revision a release pins (see [Testing](#testing)).
- `zitadel policy list` and `zitadel policy get <id|policy>` read
  policies back at their newest revision. Per
  [ADR 064](../../adrs/064-cli-resource-commands.md) a configuration resource
  gets `list` and `get` only; the file is the writer.
- What applies follows the release (ADR 035,
  [ADR 066](../../adrs/066-operation-policies.md#where-the-catalog-lives-and-how-an-operation-is-added)):
  a request gets the policy its release pins, and none when it pins none,
  with no fallback to a stored revision. Deleting the file and deploying
  switches the policy off, with the confirmation `deploy` asks for every
  removal, and a release that was only built changes nothing. A password set
  through the API follows the release that serves its caller's `Origin`, and
  the newest primary deployment's for the console or a caller with no `Origin`
  ([ADR 085](../../adrs/085-which-release-serves-a-request.md#amendment-2026-11-05-setuserpassword-follows-its-callers-origin)).

A file is validated locally against the schema typed by `policy` before
anything is sent: an unknown setting, a value outside the template's bounds or
a file not named after its policy fails `deploy`, and the server's config
rules (a minimum above the maximum) fail the release build with `rel.invalid`.
There are no warnings: a value within the bounds is the project's choice, and
neither the CLI nor the console grades it afterwards (no badge or note that
shows only for some values).

## Testing

CEL has no `opa test`, and the CLI never evaluates CEL itself: it is
TypeScript, there is no official CEL implementation for JavaScript, and a
second evaluator would drift. The server evaluates instead.

- `POST /policies/evaluate` is a dry run: it writes nothing, and the only
  thing it reads of the project is its password hashing method, which bounds
  how long a password may be. `zitadel deploy` asks it about a password of
  `max_length` characters, to warn about a maximum the project does not take. It
  takes `policy`, `config`
  (required, checked exactly as a publish checks it), `input` and `facts`,
  and answers `allowed`, plus on a refusal the live operation's error `code`
  and `violations`. The `authentication` policy takes `operation` and `facts`
  and no `input`, and its refusal has `violations`, with a `code` only for `auth.attempt.hand_off` when the facts hold a password, a passkey or an external sign-in. The decision and the failed rules hold wherever the
  operation runs; `code` and `violations` are an API call's answer, while a
  login flow shows the same rules as field errors on the password field
  (`error.x-auth-methods#password_<rule>`, from `PasswordPolicyStepError`).
- `input` is what the operation's request carries, in the operation's terms:
  the password, not its length. The server runs the live operation's own
  check on it (NFC, code points, the empty and 200-character guards), so the
  derivation is tested too, and the template's context stays internal.
- `facts` is what the live operation looks up and a dry run cannot:
  `self_service` and `history_matches` for a password set. It is a working
  name; `context` is the template's whole CEL input and stays free for a
  template-test mode once users can write templates.
- Which policy applies is not the endpoint's question. A caller that wants
  to test what a release enforces reads the revision it pins and passes that
  config; a release that pins none enforces nothing.
- `.zitadel/policies/<policy>.test.json` holds the cases (input or
  operation, facts, expected decision), against `.zitadel/meta/policy-test.json`.
  `zitadel policy test` runs them against the sibling policy file or,
  with `--release`, against a built release
  ([#1445](https://github.com/zitadel/nextgen/issues/1445)). `deploy` does
  not carry test files.

Zitadel's own templates are covered by Go tests in the server: for every
template, a table of contexts with the expected violations.
