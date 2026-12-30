# Code Review Instructions

Zitadel nextgen is heading for its public release. Hold every change to
release quality: correctness, security, contract stability, tests and clear
code all count, and every real problem gets reported.

## Rules to apply

These files hold the rules. Code Review does not load them on its own, so
open and read them. Do not restate them in findings beyond naming the rule
broken:

- `AGENTS.md`, and for every changed file the nearest scoped `AGENTS.md` in
  its directory or a parent directory. A scoped file wins on conflict.
- Every `.github/instructions/*.instructions.md` whose `applyTo` glob in the
  front matter matches a changed file.

## Always check

- Claims: the claim lifecycle is shipped
  (`docs/adrs/046-claim-lifecycle-v2.md`). Review claim changes against it, and
  never ask for its removal.
- PR title: challenge the type in both directions against
  `.changeset/README.md#decision-table` and `CONTRIBUTING.md#title-format`. It
  decides what reaches customer release notes.
- Versions (`CONTRIBUTING.md#nodejs-and-dependency-versions`): flag a Node major
  bump that misses one of the places listed there, an exact dependency pin
  without a comment saying why, and a dependency shared by several packages
  that is not a `catalog:` entry. Never ask for exact-version matches.
- Journey gate: changes to the journey steps in `.github/workflows/ci.yml`
  follow `e2e/journey/AGENTS.md`.
- Cloud workflows: `.github/workflows/cloud-*.yml`, `infra.yml` and
  `.github/actions/cloud-images/` follow `deploy/cloud/AGENTS.md`.

## What Important means here

Report as Important only:

- a bug: a wrong result, a crash, a broken caller, a race or lost write;
- a security hole, or a key, token or secret in source control or in
  browser-visible runtime metadata;
- a break of the wire contract, of the CLI `--json` envelope, or of a public
  SDK export;
- a broken hard rule from the root `AGENTS.md`, or a broken rule from a scoped
  `AGENTS.md`.

A bug that was already in the code before this change stays Pre-existing.
Everything else is a Nit.

## Do not report

- Generated output: `apps/api/internal/api/generated/**`, `*_gen.go`,
  `dist/**` and `pnpm-lock.yaml`. If it looks wrong, say to change its source
  and regenerate.
- What CI already gates: Go formatting and `go vet`, biome, knip, the
  generated-file drift check, the OpenAPI spec lint, and the PR title format.
  CI does not judge the title's type, so still challenge it as above.
- A shortcut marked with a `shortcut:` (or older `ponytail:`) comment that
  names its limit. It is a decision, not a finding, unless the expected load
  already crosses that limit.
- Style taste, "consider" suggestions, and worries without a concrete case.

## Evidence

Every finding names `file:line` and the concrete input or situation that
breaks.

## Rubric

Review with sections 1 to 3 of the skill below. Keep Code Review's own
output format, not the skill's section 4: its "Must fix" findings are
Important, and its "Should fix" and "Nice to have" findings are Nits.

@.claude/skills/ponytail-review/SKILL.md
