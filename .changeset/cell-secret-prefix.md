---
"@zitadel/server": minor
---

A project secret or preview credential of a project in a cell starts with `zs_<cell>_`, so an edge can route it by prefix alone. The server holds the prefix to the cell of the project the sealed token names, and still takes a secret without it. Secrets of an `all` server's projects keep their shape.
