---
"@zitadel/server": minor
"@zitadel/api": minor
---

A project can be deleted with `deleteProject` (`DELETE /projects/{project_id}`), by an admin of the project or with its project secret. The project goes at once, with its users, teams, sessions, applications, releases, deployments and variables, and its secrets and tokens stop working. This cannot be undone. A person's token needs the new `project.delete` scope, which `project.write` does not cover. The platform project cannot be deleted. Event sinks receive the `project.deleted` event and the events before it.
