---
"@zitadel/sdk-remix": minor
---

Add `@zitadel/sdk-remix`, the SDK for Remix 3. The root entry, like `./server`, exports `createZitadelMiddleware` and `getAuth`, with `configureZitadel` and the server types. The middleware goes in the router's middleware list, proxies `/__nextgen/*` same-origin and verifies the session on every request, guarding `protectedRoutes`. `./server` also exports `getMe`. `./components` exports the `ZitadelLogin`, `ZitadelLogout`, `ZitadelSession`, `ZitadelSignedIn` and `ZitadelSignedOut` components, the `useSession`, `useUser` and `useMy*` hooks, which take the component handle as their first argument, and `sessionStore`, `userStore`, `signIn` and `signOut`.
