---
"@zitadel/server": patch
---

`nextgen server --require-schema` refuses to start on a database that lacks a migration the build ships, instead of serving queries the schema cannot answer. It is goose's own pending check: it takes no migration lock, and on a database that was migrated before it only reads goose's version table, so it can run while a separate `nextgen migrate` runs and under a role that may not change the schema. A database a newer build migrated further passes; one that nothing migrated fails. The cloud launcher passes it in a container, where a release job migrates before the server rolls.
