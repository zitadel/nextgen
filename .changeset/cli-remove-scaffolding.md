---
"@zitadel/cli": minor
---

**Breaking:** the CLI no longer scaffolds apps. `setup`, `eject`, `tests add`, `env add` and `skills add` are gone, and so are `doctor`'s app checks (framework, SDK dependency, `.env.example` and managed files). To add sign-in to an app, run `zitadel project create --origin <url>` in its directory and then `zitadel deploy`; an agent connected to Zitadel's MCP endpoint does it with the `zitadel-add-login` skill and wires the app with its framework's SDK skill, both served by that endpoint. To bind another environment, write its `ZITADEL_*` values into `.env.<name>.local`. `upgrade` still moves the app's pinned `@zitadel/*` packages.
