---
"@zitadel/server": patch
---

`nextgen server --require-schema` refuses to start on a database that lacks a migration the build ships, instead of serving queries the schema cannot answer. It only reads goose's version table (no lock, and nothing is created, not even that table), so it can check while a separate `nextgen migrate` runs and under a role that may not change the schema; a database a newer build migrated further passes. The cloud launcher passes it in a container, where a release job migrates before the server rolls.
