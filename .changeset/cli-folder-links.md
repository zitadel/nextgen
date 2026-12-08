---
"@zitadel/cli": minor
---

The CLI reads and writes project files through one confined folder. It follows a symbolic link that points to another place in the project, such as `AGENTS.md` linked to `CLAUDE.md`, and refuses a link that points outside the project as `E_VALIDATION`, with `details.original.code` `ELINK`. `--file` reads a pipe, such as `--file <(cmd)`, as a stream. `doctor` reports a check that fails to run as a failed check and runs the rest.

**Breaking:** a project file that is a link to a place outside the project, such as a `.zitadel` folder linked elsewhere, is now refused. Replace the link with a real file or folder.
