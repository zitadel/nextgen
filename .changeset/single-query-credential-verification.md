---
"@zitadel/server": patch
---

Bearer credential verification (refresh-grant access tokens, ID-JAG delegations, and personal access tokens) now runs in a single database query without hydrating user attributes, and MCP tool calls reuse the verified bearer instead of authenticating twice.
