# ADR 007: GitOps Configuration Surface

> **Status:** Proposed (superseded in part by ADR 035)
> **Date:** 2026-04-26
> **Context:** Local Zitadel project configuration

> **Superseded in part.** ADR 035 (Environment Releases for Configuration Resources) replaces the per-resource `plan` / `apply` orchestration described here with atomic release construction (`POST /configuration-releases`) and a separate deployment step (`POST /environments/{env}/deployments`). `zitadel apply` becomes `zitadel deploy`; `zitadel plan` is removed. The higher-level premise — repo files describe configuration, secrets stay out of VCS — is unchanged. *(Both halves have shipped: the server's `releases` and `deployments`, with no environments since [ADR 068](068-project-is-the-data-boundary.md), and the CLI's `deploy`, which replaced `plan` and `apply` on 2026-10-25.)*

> **Runtime resources.** [ADR 064](064-cli-resource-commands.md) proposes an imperative `zitadel <resource> <verb>` surface for the runtime resources this ADR leaves to server APIs. It is not accepted yet; if it is, the experimental status of IdP and app management below is still unchanged, because neither is in its registry.

## Decision

Repo files describe configuration; server APIs own runtime resources. The CLI writes `zitadel.json` and `.zitadel/**` config files, then `zitadel plan` and `zitadel apply` validate and upload the config bundle.

Local secrets are excluded from source control. Resource-like POC commands such as IdP and app management are marked experimental until their server contracts are real.

## Context

Agents work best when they can inspect and edit deterministic files. Humans work best when auth changes can be reviewed like code.

## Consequences

- Config drift is visible through plan/apply.
- Flow, schema, locale, and template files are reviewable.
- Generated examples avoid fake providers or deprecated vocabulary.
- Runtime data such as users, sessions, tokens, and audit events remains out of the repo.

## Amendment (2026-12-21, proposed): `apply` comes back

Proposed by [ADR 103](103-one-live-configuration-per-project.md) §2. `zitadel
apply` publishes the `.zitadel` folder in one save, and `zitadel deploy` is
removed. The release and the separate deployment step that ADR 035 put in
place of `plan` and `apply` go away.
