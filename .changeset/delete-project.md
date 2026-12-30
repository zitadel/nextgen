---
"@zitadel/server": minor
"@zitadel/api": minor
---

A project can be deleted with [`deleteProject`](https://preview.zitadel.com/docs/reference/api/projects), by its admin or with its project secret. It answers `202`: the project, its secrets and its tokens stop working at once, its users and teams lose their roles on other projects, and its data is removed in the background. This cannot be undone. A person's token needs the new `project.delete` scope. Event sinks receive `project.deleted`.
