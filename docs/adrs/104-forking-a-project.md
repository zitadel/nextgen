# ADR 104: Forking a Project

> **Status:** Draft
> **Date:** 2026-12-21
> **Context:** [ADR 103](103-one-live-configuration-per-project.md) §7
> removes the preview inside a project. A pull request that changes the
> configuration then needs another project to run in. This ADR proposes how
> that project is made.
> **Builds on:** [ADR 068](068-project-is-the-data-boundary.md),
> [ADR 103](103-one-live-configuration-per-project.md)
> **Related:** [ADR 029](029-cryptography-secrets-and-key-lifecycle.md),
> [ADR 039](039-signing-key-rotation-and-incident-response.md),
> [ADR 062](062-per-environment-variables-and-secrets.md)

This is a draft of a direction. Nothing here is decided. The names of
settings, commands and fields are placeholders.

## Context

With [ADR 103](103-one-live-configuration-per-project.md) a project has one
live configuration. A pull request that changes it is tried in another
project.

Making that project by hand is slow: create it, apply the folder, enter
every variable and secret again, add the origins, and delete it afterwards.
Two pull requests that share one staging project also overwrite each other.

Database services have the same problem and solve it in two ways:

| Service | What a preview starts with |
| --- | --- |
| [Neon](https://neon.com/docs/introduction/branching) | A copy of the parent's data, including its auth users and sessions. The storage shares the data until one side writes, so the copy is cheap |
| [Supabase](https://supabase.com/docs/guides/deployment/branching) | The structure only, filled by a seed file. This keeps production data out of previews |

An identity system is closer to the second case. A copy of the users holds
password hashes, second-factor secrets, emails and phone numbers. A copy of
the keys could sign tokens that the parent accepts.

## Proposal

### 1. A fork is a new project made from a parent

```bash
zitadel project fork --from staging --name pr-482 --expires 7d
```

One call makes the project. It has its own id, keys and origins, and it
records its parent. Afterwards it is a normal project: `zitadel apply` and
`zitadel variable set` work on it as on any other.

### 2. What a fork carries

| Part | Carried |
| --- | --- |
| Configuration: user schemas, flows, connections, policies, branding, applications | Always |
| Variables that are not secret | Always |
| Secrets | When the parent allows it |
| Users, with their teams and grants | When the parent allows it |
| Signing keys and encryption keys | Never. The fork gets new ones |
| Sessions, tokens and events | Never |

A carried secret is encrypted again under the fork's key, because keys
belong to a project
([ADR 029](029-cryptography-secrets-and-key-lifecycle.md)).

A value that must differ on the fork is set on the fork after it is made.

### 3. The parent decides what a fork may carry

```yaml
# a staging project
forks:
  allowed: true
  carry:
    secrets: true
    users: true

# a production project, and the default of a new project
forks:
  allowed: true
  carry:
    secrets: false
    users: false
```

The caller may ask for less than the parent allows, never for more.

### 4. The developer picks the parent

| Parent | The preview shows the change on top of |
| --- | --- |
| Staging | What comes next |
| Production | What is live |

The repository names a default parent, and one call can name another. The
parent should be the project that the pull request is applied to first
after the merge.

### 5. A fork goes one way and is quiet

- Nothing merges back. The pull request is merged in git, and CI applies the
  folder to the parent.
- A fork has a lifetime. It is deleted when it expires or when the pull
  request closes.
- A fork can be reset from its parent, and cannot be forked.
- A fork sends no email, no SMS and no webhook to real addresses, unless
  that is switched on for it.

## Consequences

### Positive

- The preview of a configuration change comes back, without releases.
- "Test it locally, then apply it to any project" gets a project that is
  made in one call.
- A variable needs no `preview` kind. A fork has the values of its parent,
  or its own.

### Negative / Risks

- A fork has its own address. A sign-in through an external provider works
  only when that provider knows the fork's callback address.
- A fork without users has nobody to sign in. It needs seed users, or a
  parent that allows carrying them.
- Carrying users is a real copy. The storage does not share rows between
  projects.
- Forks cost storage and must be cleaned up.

## Open questions

- Whether a preview origin on a production project stays allowed once forks
  exist.
- How an external provider is used from a fork: a shared callback address
  that routes to the fork, a pattern at the provider, or a stand-in provider
  as the proof of concept of `zitadel check` uses.
- Whether carried users are masked, and how.
- Whether a passkey of a carried user works on the fork.
- Where seed users come from: a file in the repository, or a command.
- Who may fork a project.
- How many forks a project may have, and how long one may live.

## Rejected alternatives

| Alternative | Why not |
| --- | --- |
| Keep the preview inside a project | It needs a second configuration per project, which ADR 103 removes. |
| Always copy users and secrets | Production credentials and personal data would land in previews by default. |
| Never copy users or secrets | A fork of staging would lose the test users and sandbox secrets that make a preview work at once. |
| Merge a fork back into its parent | Git already merges the configuration. The data of a preview has no place in the parent. |
