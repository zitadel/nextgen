---
"@zitadel/sdk-vue": minor
"@zitadel/server": minor
---

Adds the `zitadel()` app plugin, which registers the project once with `app.use(zitadel({ projectId }))` in `main.ts`, so components and composables read it without a `project` prop. `configureZitadel` and the `project` prop keep working. See the [Vue SDK docs](https://preview.zitadel.com/docs/sdks/vue).
