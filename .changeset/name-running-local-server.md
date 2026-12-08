---
"@zitadel/cli": patch
---

When `--server local` finds no local server for the directory, the error now names a local server that another directory started and that is running, and says how to use it. `stop --all`, `reset` and this error also find a local server started in a folder whose path has a space in it.
