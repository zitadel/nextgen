---
"@zitadel/server": patch
---

`nextgen server --require-schema` refuses to start on a database that lacks a migration the build ships, instead of serving queries the schema cannot answer. It takes no migration lock and changes nothing, so it can check while a separate `nextgen migrate` runs; a database a newer build migrated further passes. The cloud launcher passes it in a container, where a release job migrates before the server rolls.
