---
"@zitadel/cli": patch
---

`zitadel setup` in an existing Nuxt app now replaces Nuxt's starter `app.vue` with the app shell it writes for a new app, so the login, register and profile pages it adds render instead of Nuxt's welcome page. An `app.vue` you wrote is left as it is, and setup warns when it does not render `<NuxtPage />`.
