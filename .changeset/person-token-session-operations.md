---
"@zitadel/server": patch
---

A person's token is taken on five operations a Console session may call that refused it: `listInvitations`, `getInvitation`, `cancelInvitation`, `getApplicationRevision` and `evaluatePolicy`, so an MCP client signed in as a person is shown them as tools. `listInvitations` and `getInvitation` are read with `project.read`, as the project's other reads are. `createInvitation` still refuses a person's token: its answer is a link that gives a role to whoever opens it.
