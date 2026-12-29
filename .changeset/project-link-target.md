---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

A project now has a link target, the login page that a link opens when the server creates the link outside a browser request. Set it with `link_target` on [`createProject` or `updateProject`](https://preview.zitadel.com/docs/reference/api/projects), or with [`zitadel project create --link-target`](https://preview.zitadel.com/docs/reference/cli/project/create) or [`zitadel project update`](https://preview.zitadel.com/docs/reference/cli/project/update); a project read and `zitadel project get` return it. A project has no link target until one is set, and no link uses it yet. Removing a primary origin that the link target uses now fails with `origin.used_by_link_target` (`E_CONFLICT` in the CLI): change or remove the link target first.
