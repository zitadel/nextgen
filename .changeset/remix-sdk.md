---
"@zitadel/sdk-remix": minor
---

Add `@zitadel/sdk-remix`, the SDK for Remix 3. The root entry exports the `useSession` and `useUser` hooks and the `useMy*` self-data hooks; each takes the component handle as its first argument, such as `useSession(handle)`, because Remix components receive a handle instead of calling hooks. `./server` exports `createZitadelMiddleware`, which goes in the router's middleware list, proxies `/__nextgen/*` same-origin and verifies the session on every request, guarding `protectedRoutes`, together with `getAuth` and `getMe`, which read the verified session and the signed-in user's own data from the router context. `./components` registers the `<zitadel-login>`, `<zitadel-logout>` and `<zitadel-session>` elements for plain tags in JSX and exports the shared `sessionStore`, `userStore`, `signIn` and `signOut`. `./jsx` is a types-only entry that adds the JSX typings of those elements, for apps that add it to the `types` list of `tsconfig.json`.
