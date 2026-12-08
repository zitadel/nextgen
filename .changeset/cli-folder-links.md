---
"@zitadel/cli": minor
---

The CLI reads and writes project files through one confined folder. It follows a symbolic link that points to another place in the project, such as `AGENTS.md` linked to `CLAUDE.md`, and refuses a link that points outside the project as `E_VALIDATION`, with `details.original.code` `ELINK`. `--file` reads a pipe, such as `--file <(cmd)`, as a stream. `doctor` reports a check that fails to run as a failed check and runs the rest.

The CLI never writes a credential through a link, even a link that stays inside the project. A secret `.env*` file, such as `.env.local`, is written owner-only (`0600`). The local server's log is never appended through a link, and `setup` merges a replaced `.gitignore` only when it is a regular file.

**Breaking:** a project file that is a link to a place outside the project, such as a `.zitadel` folder linked elsewhere, is now refused, for reads as well as writes. A `.env*` file, `.zitadel` folder or `.zitadel/secret` that is a link is refused when the CLI writes a credential to it, even when the link points inside the project. Replace the link with a real file or folder.
