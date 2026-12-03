---
"@zitadel/cli": minor
---

`zitadel login` signs you in to a server as yourself, in your browser, through the server's own sign-in and consent page; the CLI keeps the sign-in in its config directory, readable by you alone, and refreshes it. Within five minutes of signing in, `zitadel personal-access-token create --name <name> --scope <scope>` creates a personal access token for a CI job or an agent with no person at hand: it holds no scope your sign-in lacks, lives 30 days unless `--expires-in` says 1 to 90, and is printed once. `zitadel personal-access-token list` shows your tokens without them, `zitadel personal-access-token revoke <id>` stops one at once, and `zitadel logout` forgets the sign-in on this machine. `login` prints the link to open, so an agent can hand it to you, and opens a browser unless `--no-open`. After your password is set, your tokens stop working and `create` is refused until you sign in again with `zitadel login`.
