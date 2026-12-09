---
"@zitadel/cli": patch
---

A package manager command the CLI suggests, such as the install `doctor` prints for a mismatched `@zitadel/*` pin, quotes each package name, so a name read from a project's `package.json` can never run as shell syntax when the command is pasted.

The diff `deploy`, `preview` and `release create` print spells out every control character a changed file carries, such as an OSC 52 sequence that would write the reader's clipboard, and keeps colour sequences, which can only paint text.

`setup` and `doctor` refuse a SvelteKit `src/env.ts` that declares `ZITADEL_PROJECT_SECRET` as `public`, which would send the project's service key to the browser, with `E_VALIDATION`.

The CLI reads a project file only when it is a regular file: a named pipe or a device, such as a `.zitadel/state.json` made with `mkfifo`, is refused as `E_VALIDATION` with `details.original.code` `ENOTFILE`, so `doctor` and `setup` can no longer be stalled or made to read without end.

`doctor` treats a scaffold manifest in `.zitadel/state.json` whose file keys are absolute or climb out of the project with `..` as malformed, and falls back to checking the files setup writes.

`logs` reads the project's own `.zitadel/local/server.log`, whatever `log_path` `.zitadel/local/runtime.json` holds, so a committed runtime record can no longer point it at another file or a device. `logs --follow` refuses a log that is a link or not a regular file.

`claim`, `login` and `console` open a page in the browser only when it is an absolute `http:` or `https:` URL, so a server cannot have the CLI launch a local program or file through the desktop's opener; anything else is still printed for the reader to judge.

`stop`, `reset` and `start` signal the process a `.zitadel/local/runtime.json` names only when the process list shows it serving the project's own data directory: the record's `data_dir` is no longer trusted unless the project folder it names no longer exists, as after the project was moved, and a record with no `command`, a process whose environment names no data directory, or a process list that cannot be read where there is no `/proc` to read instead, now leave the process alone as `stale`, and a pid of 1, whose process group is every process, makes the record malformed.

`stop`, `reset` and a `start` that moves a project off Docker stop and remove only the container named for the project's folder, as this or an older CLI named it, or for the folder a moved project left, whatever else `container_name` `.zitadel/local/runtime.json` holds, so a committed runtime record can no longer have the CLI remove another container.

`console` and `setup` reach a project's local server at `http://localhost` on the port `.zitadel/local/runtime.json` records, whatever host its `server_url` names, so a committed runtime record can no longer send the local admin's password to another host.

`setup` reuses a saved local admin's password only for the server its folder started while that server is running, and treats only `localhost`, `127.0.0.1` and `[::1]` as the same host, so a listener on another loopback address such as `127.0.0.2`, or one that took a stopped server's port, is never sent the password, and neither is a server whose port also answers on `[::1]`, where `localhost` may lead first.

`start` binds a server it runs without Docker to `127.0.0.1` only, as Docker already publishes its port, so another machine on the network can no longer reach the local server and have it fetch addresses on this one.

`status --server local` asks whether the project has users only while the working directory's own local server is running, so the project secret is no longer sent to whatever listens on `localhost:8080`, or on a stopped server's port, when no local server runs.

`doctor`'s schema check and `setup --dev-port` in an app already set up send the project secret to the server `zitadel.json` names only when `.env.development.local`, where setup records the server beside the credential and which is never committed, names the same one; otherwise the check skips the listing and `setup` refuses with `E_VALIDATION`, so a change to the committed `zitadel.json` can no longer send the credential to another server.

`doctor`'s issuer-origin check reads the project's origins with the project secret only from that same server, and skips, passing, when `zitadel.json` names another server than `.env.development.local` records.

`doctor --fix` restores a missing `.zitadel/secret` only from the server `.env.development.local` records beside the credential, and refuses when `zitadel.json` names another one.
