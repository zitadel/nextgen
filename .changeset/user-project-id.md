---
"@zitadel/server": minor
---

A user now answers with `project_id`, the project that holds them. `getUser` finds a user by ID wherever they are, so the user card in Claude asks for their sessions and delegations in that project. Before, it asked in the signed-in person's home project, and a project's owner was refused both.
