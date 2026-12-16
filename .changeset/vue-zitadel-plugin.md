---
"@zitadel/sdk-vue": minor
---

Adds the `zitadel()` app plugin, which registers the project once with `app.use(zitadel({ projectId }))` in `main.ts`, so components and composables read it without a `project` prop. `configureZitadel` and the `project` prop keep working.
