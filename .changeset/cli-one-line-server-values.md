---
"@zitadel/cli": patch
---

`zitadel get` and the CLI's prompts now show a line break in a server value as `\x0a` on one line, so the value cannot start a new line in someone else's terminal.
