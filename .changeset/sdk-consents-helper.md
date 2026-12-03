---
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-next": minor
---

An app can show its users the apps they connected to their account and disconnect one. `listMyConnectedApps()` reads every page of the signed-in user's consents and returns one app per client, with its `clientId`, the `scopes` of all its consents and `connectedAt`, when the first was given. `revokeMyConnectedApp(clientId)` revokes every consent of that client, for every API, which ends every refresh token the client holds for the user; the client asks for consent again at its next sign-in. Both run in the browser through the app's proxy with the user's session, need the app's project id, and throw a `ZitadelRuntimeError`: `E_ZITADEL_SIGNED_OUT` when no user of the project is signed in, `E_ZITADEL_CONNECTED_APPS_READ_FAILED` or `E_ZITADEL_CONNECTED_APP_REVOKE_FAILED` for another failed answer, `E_ZITADEL_CONFIG` without a project id and `E_ZITADEL_SESSION_NO_BROWSER` on a server. A disconnect sends the session's CSRF token, as sign-out does, and counts a consent that is already gone as revoked. They come from `@zitadel/sdk-core/session`, `@zitadel/sdk-react` and `@zitadel/sdk-next/session`, where they also read `NEXT_PUBLIC_ZITADEL_PROJECT_ID`.
