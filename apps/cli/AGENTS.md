# Agent Instructions — `apps/cli`

The `zitadel` CLI: `pull`, `diff`, `apply`, `validate` and `doctor` for a login
config kept as files in a repository
([ADR 098](../../docs/adrs/098-login-config-as-files.md)).

- Keep it to moving files: setting up a project, running a server and
  operating a project belong to the MCP server.
- Add a command only with a change to ADR 098.
- `doctor` reads only: never give it a repair, here or on a project.
- A setup problem a command can only report by failing gets a `doctor` check.
- With `--json`, print one JSON object on stdout and nothing else there;
  progress and questions go to stderr.
- Update the MCP skills and the docs guide with every behavior change:
  [`zitadel-login-config`](../api/internal/mcp/skills/zitadel-login-config/SKILL.md),
  [`login-config.mdx`](../docs/content/docs/guides/login-config.mdx).
- A new login config kind goes into `src/lib/resources.ts` and the read in
  `src/lib/api.ts`; every other module follows from those tables.
- Never write a file in the order the server answered:
  `src/lib/files.ts` says why.
- Test a command against `FakeProject` (`tests/support.ts`), which answers
  as the server does; check a change to the wire against a real server
  before merging.
- The package is private until its release is wired
  ([release manifest](../../scripts/release-manifest.mjs)).
