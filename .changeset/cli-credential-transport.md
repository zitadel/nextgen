---
"@zitadel/cli": minor
---

The CLI no longer sends a credential (a personal access token, a `zitadel login` sign-in or a project secret) over plain `http://` to a server that is not on this machine, where anyone on the network between could read it. Such a run fails with `E_VALIDATION` (`reason: "backend-insecure-transport"`); name the server with `https://`, or set `ZITADEL_ALLOW_INSECURE_HTTP=1` on a network you trust, such as a container network. A local server over `http://localhost` or `http://127.0.0.1` works as before.

A local server's `zitadel login` sign-in is now found whether a command names it `localhost`, `127.0.0.1` or `[::1]` on the same port, so `project create --server http://localhost:<port>` after `zitadel login --server local` creates the project as you instead of with no owner.
