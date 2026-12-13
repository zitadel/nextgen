---
"@zitadel/server": minor
"@zitadel/cli": minor
"@zitadel/api": minor
"@zitadel/components": minor
---

The platform is never a project that a client names. `@zitadel/api` and the Go client now have the platform's operations as methods of their own, such as `queryPlatformUsers` beside `queryUsers` and `getMyPlatformUser` for the person signed in. Each operation records the project operation it stands for (`platformOf`). The console's screens for the platform are the root's, at `/users` and `/teams` with no `?project=`. A customer's project is always named, as in `/users?project=proj_…`. `zitadel api` calls the platform's own operations as you. `search` still takes the folder's project secret and searches that project. The CLI manages the platform's teams with `zitadel platform team member add|rm` and `zitadel platform team role get|set|rm`.

**Breaking:** `PLATFORM_PROJECT_ID` and `platformPath` (`@zitadel/api/runtime/platform`) are removed. In Go, `api.PlatformProjectID` and `api.PlatformClient` are removed. Call the platform's own method instead, such as `getMyPlatformUser`. `GET /platform/users/me/projects` no longer takes `exclude_platform`, because it never lists the platform. `zitadel api getMyUser` and the other operations that read a project's own signed-in user are refused for you, with a hint to the platform's own operation, such as `getMyPlatformUser`. Response bodies still carry the platform's id where a resource names its project.
