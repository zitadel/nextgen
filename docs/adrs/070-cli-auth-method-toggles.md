# ADR 070: CLI Commands to Enable and Disable Sign-In Methods

> **Status:** Implemented — 2026-10-24 (originally Proposed 2026-10-09)
> **Date:** 2026-10-09
>
> **Amendment (2026-10-24):** shipped in #1492 as
> `zitadel auth-method {password,passkey,sso} {enable,disable}`.
>
> **Amendment (2026-12-16):** renamed to `zitadel sign-in {password,passkey} {enable,disable}`
> and `zitadel connection {add,remove} <provider>`, and the custom provider is
> now `oidc` (§7). The commands below use the new names.
> **Amendment (2026-12-24):** stored login flows are gone
> ([ADR 104](104-sign-in-calls-from-a-browser.md) §10). `connection add` and
> `connection remove` change the user schema and the connection only, the two
> refusals of §3 about a login flow no longer exist, and §4 is reversed: a login
> offers every method the schema turns on, so enabling one is enough.
> **Context:** [#1488](https://github.com/zitadel/nextgen/issues/1488)
> **Relates to:** [ADR 064](064-cli-resource-commands.md)

## Context

A user schema lists how its users can sign in, under `x-auth-methods`:

```json
"x-auth-methods": {
  "password": { "enabled": true },
  "passkey": { "enabled": true },
  "sso": { "enabled": true, "providers": ["google"] }
}
```

`zitadel setup` writes this. Afterwards, the only command that changes it is
`zitadel sso enable`, which adds an SSO provider. Everything else means editing
the JSON by hand.

## Decision

### 1. One command per sign-in method

| Command                                                                                                                                          | What it does                                                                                     |
| ------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------ |
| `zitadel sign-in password enable`                                                                                                                | Turns password sign-in on                                                                        |
| `zitadel sign-in password disable`                                                                                                               | Turns password sign-in off                                                                       |
| `zitadel sign-in passkey enable`                                                                                                                 | Turns passkey sign-in on                                                                         |
| `zitadel sign-in passkey disable`                                                                                                                | Turns passkey sign-in off                                                                        |
| `zitadel connection add google`                                                                                                                  | Adds Google, prompting for the client id and secret                                              |
| `zitadel connection add google --client-id <id> < secret.txt`                                                                                    | Adds Google without prompts, for scripts: the id as a flag, the secret on stdin, never as a flag |
| `zitadel connection add oidc --slug acme-sso --display-name 'Acme SSO' --issuer https://sso.acme.example`                                        | Adds any other OpenID Connect provider, prompting for the client id and secret                   |
| `zitadel connection add oidc --slug acme-sso --display-name 'Acme SSO' --issuer https://sso.acme.example --scopes 'openid profile email groups'` | The same, asking for more than the default scopes (`openid profile email`)                       |
| `zitadel connection remove google`                                                                                                               | Removes Google                                                                                   |
| `zitadel connection remove acme-sso`                                                                                                             | Removes a custom provider, named by its `--slug`                                                 |

Every command also takes these flags:

| Flag              | Meaning                                                                    |
| ----------------- | -------------------------------------------------------------------------- |
| `--schema <name>` | The user schema to change. Needed only when the project has more than one. |
| `--dry-run`       | Shows what would change, without changing anything.                        |
| `--force`         | `disable` and `remove` only: allow removing the last way to sign in (§3).  |

The provider is `connection add`'s argument: a catalog name (`google`,
`claude`, `chatgpt`), or `oidc` for any other OpenID Connect provider, which
also takes `--slug`, `--display-name`, `--issuer` and optionally `--scopes`. A
new built-in provider is another value of the argument, not a new command.

- **Each method is its own command**, so each command only has the flags it
  needs. A connection needs a provider and credentials; `password` and
  `passkey` need nothing. One command with a `--mode` switch was rejected, because flags such
  as `--client-id` would then apply to some modes and not others.
- **The topics are `sign-in` and `connection`** (§7). Neither is `auth`,
  because other CLIs use `auth` for logging the CLI itself in
  (`gh auth login`), and that name should stay free.

### 2. What each command changes

- **`password` and `passkey`** turn the method on or off in the schema. They
  do not change the login flow.
- **`connection add`** adds the provider to the schema and to the login flow, and
  creates the provider's connection. It stores the client id and secret on the
  project, so they are never written to a file.
- **`connection remove`** removes the provider from the schema and the login
  flow. It keeps the connection and its credentials, so adding the provider
  again does not ask for them.

Apart from the credentials, the commands only change local files. The changes
go live with the next `zitadel apply`, like any other configuration change.

Running a command twice is safe: the second run changes nothing.

### 3. When a command refuses

A command refuses, and changes nothing, when the change would leave the
project broken:

- **A login flow still uses the method.** For example, disabling password while
  the flow still asks for a password. Change the flow first, then run the
  command.
- **A login flow has errors**, so the command cannot tell what the change would
  do to it. Fix the flow first.
- **Password would be enabled on a schema with no `x-identifier`.** The server
  needs it to find the user a password belongs to.
- **A value is not what the command expects**, for example `"enabled": "yes"`.
  The command does not overwrite something it does not understand.

Removing the last way to sign in is allowed, but only on purpose. The server
allows a schema with no sign-in method, for users who are only managed through
the API. The command asks for confirmation in a terminal, and needs `--force`
in a script.

### 4. Turning on password or passkey does not change the login screen

The schema says which methods are allowed. The login flow decides which screens
and buttons users actually see. `connection add` changes both, so the provider
appears. `password` and `passkey` only change the schema.

So enabling passkey on a project whose flow has no passkey button changes
nothing on the login screen. The command warns when this happens, and does not
fail, because a developer may enable the method first and add it to the flow
afterwards.

### 5. OTP and magic link come later

The schema already accepts `otp` and `magic_link`, but the login screen cannot
use them yet. They get their own `sign-in` commands once it can.

### 6. `sso enable` is replaced, not kept as an alias

`zitadel sso enable` is removed, and `zitadel auth-method sso enable` takes its
place with the same flags. The CLI is still pre-release, so a clean rename is
cheaper than carrying an alias and removing it later.

### 7. Amendment: `sign-in` and `connection`

`zitadel auth-method sso enable --provider google` read as three nouns before
the verb, and named a connection after a schema field. The commands now follow
the words the rest of the product uses:

| Before                                         | Now                                        |
| ---------------------------------------------- | ------------------------------------------ |
| `zitadel auth-method password enable\|disable` | `zitadel sign-in password enable\|disable` |
| `zitadel auth-method passkey enable\|disable`  | `zitadel sign-in passkey enable\|disable`  |
| `zitadel auth-method sso enable --provider X`  | `zitadel connection add X`                 |
| `zitadel auth-method sso disable --provider X` | `zitadel connection remove X`              |
| `--provider custom`                            | `connection add oidc`                      |
| `zitadel idp list\|get\|create`                | `zitadel connection list\|get\|create`     |

- **A connection is one thing with one topic.** `connection add` creates it
  from the catalog and offers it on the login; `list`, `get` and `create`
  read and write it as a resource. `remove` takes it off the login and keeps
  its file and credentials, so it reports what changed, not a deletion.
- **The provider is an argument**, because every run names one.
- **`oidc`** says what the provider has to speak; `custom` said only that it
  was not in the catalog.
- **`sign-in`** names what the commands switch. It is not `login`, which signs
  the CLI itself in.

As in §6, the old names are removed, not kept as aliases. The API still calls
connections `idps` (`/projects/{id}/idps`); renaming it is a separate change.

## Consequences

- Every sign-in method is turned on or off with one command, without editing
  JSON.
- A change that would break the project is refused before anything is written.
- Turning on password or passkey can still need a flow change before users see
  it (§4).
