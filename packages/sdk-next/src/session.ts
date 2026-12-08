/**
 * The client-safe session types of `@zitadel/sdk-next`, for Client Components.
 *
 * The browser reads the session with `useSession` or
 * `sessionStore` from `@zitadel/sdk-next/components`, and the server reads it with
 * {@link server!getAuth | getAuth}. This entry holds only the types of the
 * client-safe shape: the result carries no session token.
 *
 * @module
 */
export type {
  ZitadelClientAuthResult,
  ZitadelClientAuthState,
  ZitadelClientSession,
} from "./types.js";
