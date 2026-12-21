---
"@zitadel/cli": minor
---

**Breaking:** the CLI no longer sends a credential (a personal access token, a `zitadel login` sign-in or a project secret) over plain `http://` to a server that is not on this machine, where anyone on the network between could read it. A setup that does, such as a Docker Compose service at `http://zitadel:8080`, now fails with `E_VALIDATION` (`reason: "backend-insecure-transport"`). Name the server with `https://`, or set `ZITADEL_ALLOW_INSECURE_HTTP=1` in the shell on a network you trust; a `.env` file cannot set it. A local server at `http://localhost` or `http://127.0.0.1` works as before.

A command now finds the `zitadel login` sign-in of a local server this project started whether it names the server `localhost`, `127.0.0.1` or `[::1]`, so `project create --server http://localhost:<port>` after `zitadel login --server local` creates the project as you instead of with no owner.
