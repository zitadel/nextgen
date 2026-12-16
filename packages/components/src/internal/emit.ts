/**
 * The event dispatch of the elements. It lives in `@zitadel/api`, so `signOut()` of the SDKs fires
 * `zitadel-signout` with the same `waitUntil` contract as `<zitadel-logout>`.
 */
export { emit, LISTENER_WAIT_MS } from "@zitadel/api/runtime/emit";
