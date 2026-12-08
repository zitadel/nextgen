---
"@zitadel/cli": patch
---

A package manager command the CLI suggests, such as the install `doctor` prints for a mismatched `@zitadel/*` pin, quotes each package name, so a name read from a project's `package.json` can never run as shell syntax when the command is pasted.

The diff `deploy`, `preview` and `release create` print spells out every control character a changed file carries, such as an OSC 52 sequence that would write the reader's clipboard, and keeps only git's colours.

`setup` and `doctor` refuse a SvelteKit `src/env.ts` that declares `ZITADEL_PROJECT_SECRET` as `public`, which would send the project's service key to the browser, with `E_VALIDATION`.

The CLI reads a project file only when it is a regular file: a named pipe or a device, such as a `.zitadel/state.json` made with `mkfifo`, is refused as `E_VALIDATION` with `details.original.code` `ENOTFILE`, so `doctor` and `setup` can no longer be stalled or made to read without end.

`doctor` treats a scaffold manifest in `.zitadel/state.json` whose file keys are absolute or climb out of the project with `..` as malformed, and falls back to checking the files setup writes.

`logs` reads the project's own `.zitadel/local/server.log`, whatever `log_path` `.zitadel/local/runtime.json` holds, so a committed runtime record can no longer point it at another file or a device. `logs --follow` refuses a log that is a link or not a regular file.

`claim`, `login` and `console` open a page in the browser only when it is an absolute `http:` or `https:` URL, so a server cannot have the CLI launch a local program or file through the desktop's opener; anything else is still printed for the reader to judge.
