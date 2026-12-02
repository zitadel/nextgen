---
"@zitadel/server": patch
---

A person's token is taken on six operations a Console session may call that refused it: `createInvitation`, `listInvitations`, `getInvitation`, `cancelInvitation`, `getApplicationRevision` and `evaluatePolicy`. `listInvitations` and `getInvitation` are read with `project.read`, as the project's other reads are; `createInvitation` and `cancelInvitation` need `project.write`. An MCP client signed in as a person is shown the five that are tools; `createInvitation` is not one yet, since the MCP endpoint offers no operation whose answer holds a credential.
