---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/api": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-angular": minor
"@zitadel/sdk-next": minor
"@zitadel/sdk-nuxt": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-qwik-router": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-solid-start": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-sveltekit": minor
"@zitadel/sdk-tanstack-start": minor
"@zitadel/sdk-vue": minor
"@zitadel/components": minor
---

Every API operation inside a project now names that project in its path, such as `GET /api/v1/projects/{project_id}/users/{user_id}`, and the platform's own users, teams, sessions and sign-in live under `/api/v1/platform/…`. A call that names no project no longer falls back to the platform: the `zitadel` CLI and the MCP server ask for a project instead.

**Breaking:** the old paths, and `project_id` in request bodies and query strings, stop answering. Upgrade the server, `@zitadel/api`, the SDKs, `<zitadel-login>` and the `zitadel` CLI together; apps on an older SDK cannot sign in to an upgraded server until they move to this release. A project secret on another project's path is now refused with `403 auth.project_mismatch` instead of `404`. In the CLI, `zitadel project get`, `list` and `update` act as you and no longer take `--env`, `--env-file` or `--project`; pass `--project proj_platform`, or use a `zitadel platform …` command, to act on the platform.

**Breaking (SDKs):** `useMyProjects` (React, Next.js, Vue, Nuxt, Solid, SolidStart, Svelte, SvelteKit, Qwik, Qwik City, TanStack Start) and `injectMyProjects` (Angular) are removed, and so is `projects()` on the server's `getMe()`. The projects a person can act on are a platform account's, answered at `/platform/users/me/projects`; an app's session belongs to its own project and was refused there. Drop the hook; an app that lists a platform person's projects calls the `@zitadel/api` client's `listMyProjects` with a platform session.
