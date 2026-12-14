---
"@zitadel/cli": patch
---

`setup` refuses a SvelteKit app whose `src/env.ts` declares `ZITADEL_PROJECT_SECRET` as public, including when a duplicate key or a variable in place of its options hides the `public` setting.
