---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": patch
---

Renames the API's identity providers to connections, the name the CLI already uses. `/projects/{project_id}/idps` is now `/projects/{project_id}/connections`, with `/connections/query`, `/connections/{connection_id}`, `/connections/{connection_id}/revisions` and `/connections/revisions/{revision_id}`, and the platform's `/platform/idps` is `/platform/connections`. The operations are `publishConnection`, `queryConnections`, `getConnection`, `listConnectionRevisions` and `getConnectionRevision`, with their `Platform` twins, and so are the MCP tools, now in the `connections` tool set. `queryConnections` lists its page under `connections`. The old paths and names are gone, with no aliases. Connection ids, events, error codes and the `idp` document key are unchanged.
