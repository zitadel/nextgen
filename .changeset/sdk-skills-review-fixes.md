---
"@zitadel/sdk-next": patch
"@zitadel/sdk-nuxt": patch
"@zitadel/sdk-tanstack-start": patch
"@zitadel/server": patch
---

The Next.js, Nuxt and TanStack Start skills now cover what `setup` used to do. Next.js: `proxy.ts` (or `middleware.ts`) sits beside the `app` directory, and the root layout reads the session inside `<Suspense>` as the README does. Nuxt: `app.vue` renders `<NuxtPage />`, `vue.compilerOptions.isCustomElement` accepts the `zitadel-` tags, and a built server runs with `node --env-file=.env.local`. All three pin the dev port, and TanStack Start says how to merge into an existing `src/start.ts`.
