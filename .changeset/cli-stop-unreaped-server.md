---
"@zitadel/cli": patch
---

`zitadel stop` stops a local server inside a container started without an init, such as `docker run` without `--init`. On Linux, the CLI no longer counts a server process that has exited as running while nothing has collected it, where `stop` used to fail with "Local Zitadel server did not stop".
