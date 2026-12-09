# Code Review Instructions

Zitadel nextgen is pre-release. Review for correctness, security and contract
stability more than polish.

## Rules to apply

These files hold the rules. Read them, and do not restate them in findings
beyond naming the rule broken:

- `AGENTS.md`, and for every changed file the nearest scoped `AGENTS.md` in
  its directory or a parent directory. A scoped file wins on conflict.
- `.github/copilot-instructions.md`.
- Every `.github/instructions/*.instructions.md` whose `applyTo` glob in the
  front matter matches a changed file.

## What Important means here

Report as Important only:

- a bug: a wrong result, a crash, a broken caller, a race or lost write;
- a security hole, or a key, token or secret in source control or in
  browser-visible runtime metadata;
- a break of the wire contract, of the CLI `--json` envelope, or of a public
  SDK export;
- a broken hard rule from the root `AGENTS.md`, or a broken rule from a scoped
  `AGENTS.md`.

Everything else is a Nit.

## Do not report

- Generated output: `apps/api/internal/api/generated/**`, `*_gen.go`,
  `dist/**` and `pnpm-lock.yaml`. If it looks wrong, say to change its source
  and regenerate.
- What CI already gates: Go formatting and `go vet`, biome, knip, the
  generated-file drift check, the OpenAPI spec lint, and the PR title check.
- Style taste, "consider" suggestions, and worries without a concrete case.

## Evidence and nits

- Every finding names `file:line` and the concrete input or situation that
  breaks.
- Report at most five Nits; keep the five that matter most.

## Rubric

Review with sections 1 to 3 of the skill below. Keep Code Review's own
output format, not the skill's section 4: its "Must fix" findings are
Important, and its "Should fix" and "Nice to have" findings are Nits.

@.claude/skills/ponytail-review/SKILL.md
