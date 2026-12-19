---
"@zitadel/server": minor
"@zitadel/api": minor
"@zitadel/cli": minor
---

A save of a schema, flow, connection, policy or branding goes live at once, and `zitadel apply` saves `.zitadel/`, or one file of it, the same way in one request. A save is refused only for its own broken links: a resource it names that does not exist, or a flow that no longer fits its schema. Whatever else it leaves unfit, such as a live flow that no longer collects a field the saved schema now requires, comes back as a warning: in the apply answer's `warnings`, and on a single save in the `Zitadel-Warnings` header. Add `strict` to a save, or `--strict` to `zitadel apply`, to refuse on warnings too. `zitadel apply` never removes what the folder does not hold, and it refuses with `integrity.would_overwrite` (409) when a resource was changed through the API or the console since the folder last saved it; `--force` overwrites. A project with no primary origin has nothing that serves a save: a single save is kept and warns `no_primary_origin`, and `zitadel apply` is refused until the project has one. **Breaking:** projects no longer have an `integrity_mode`, and `zitadel project update` loses `--integrity-mode`.
