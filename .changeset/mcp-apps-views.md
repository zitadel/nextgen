---
"@zitadel/server": minor
---

The MCP endpoint speaks MCP Apps (`io.modelcontextprotocol/ui`): in a host that renders views, such as Claude, `getUser` and `getMyUser` show a user card (status, teams, passkeys, and for the project's admins sessions and the agents acting for the user), `listEvents` shows the page of events, and for a user their recent events as actor and subject, and `getDelegation` shows the "who allowed this?" trace with the decisions and approvals under it. The views are `ui://zitadel/*` resources that load nothing from outside and only read: every tool that creates, changes or deletes, or answers a credential, declares the visibility `["model"]`, so a view cannot call it. A host without MCP Apps gets the same results as text.
