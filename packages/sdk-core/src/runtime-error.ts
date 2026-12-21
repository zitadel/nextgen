/**
 * The error thrown when the runtime cannot be resolved.
 *
 * The causes are a missing project id, a missing issuer in production, and an unknown environment
 * name. It fails startup loudly, so an app never runs unconfigured: an app without a project id
 * would otherwise treat every session as signed out and look broken for no visible reason.
 *
 * The same class reports a failed sign-in or sign-out in the browser, so a caller branches on one
 * error type. The stable codes are:
 *
 * - `E_ZITADEL_CONFIG`: the runtime configuration is missing or invalid.
 * - `E_ZITADEL_HOOK_OUTSIDE_COMPONENT`: a hook ran where its framework cannot clean up after it.
 * - `E_ZITADEL_NO_BROWSER`: `signIn`, `signOut` or an account action ran on a server, where there is no page to act on.
 * - `E_ZITADEL_NAVIGATION_REFUSED`: `signIn` or `signOut` was given a target it does not navigate to, or a route guard was given a `loginPath` or `redirectTo` that is not a router path.
 * - `E_ZITADEL_SIGN_OUT_NO_PROJECT`: `signOut` ran before `configureZitadel()`.
 * - `E_ZITADEL_SIGN_OUT_FAILED`: the session could not be revoked, so the user is still signed in.
 * - `E_ZITADEL_GUARD_SERVER_RENDER`: a route guard that reads the session in the browser ran during server rendering.
 * - `E_ZITADEL_GUARD_HASH_ROUTING`: a route guard that returns the visitor to a path ran in an app with hash routing.
 * - `E_ZITADEL_GUARD_LOGIN_BEHIND_GUARD`: a route guard sent a visitor to the sign-in route and was asked again, because that route is behind the guard.
 * - `E_ZITADEL_GUARD_SESSION_UNKNOWN`: a route guard could not tell whether a user is signed in.
 * - `E_ZITADEL_ACTION_NO_PROJECT`: an account action, such as `remove()` of `useMyConsents()`, ran before `configureZitadel()`.
 * - `E_ZITADEL_ACTION_INVALID_ARGUMENT`: an account action got an empty id, name or field set, and sent nothing.
 * - `E_ZITADEL_ACTION_UNAUTHENTICATED`: an account action ran while nobody is signed in.
 * - `E_ZITADEL_ACTION_FAILED`: the server refused an account action or could not be reached, so nothing changed; the `cause` says why.
 * - `E_ZITADEL_ENSURE_LOGIN_BEHIND_GUARD`: `ensureAuthenticated()` ran on the sign-in path itself, so a redirect to it would loop.
 * - `E_ZITADEL_ENSURE_REDIRECT_LOOP`: `ensureUnauthenticated()` ran on the `redirectTo` page itself, so a redirect to it would loop.
 * - `E_ZITADEL_ENSURE_REQUEST_URL_MISSING`: `ensureAuthenticated()` or `ensureUnauthenticated()` found no request URL, because the middleware that records it did not run on the route.
 * - `E_ZITADEL_ENSURE_PRERENDERED`: `ensureAuthenticated()` or `ensureUnauthenticated()` ran on a prerendered Astro page, which has no request to judge.
 * - `E_ZITADEL_ENSURE_SESSION_UNKNOWN`: `ensureAuthenticated()` of the Next.js SDK could not judge the session, and Next.js cannot answer `503` from a page.
 *
 * New codes may be added, so handle an unknown code with a default branch.
 *
 * @example
 * ```ts
 * try {
 *   resolveZitadelRuntimeEnv();
 * } catch (error) {
 *   if (error instanceof ZitadelRuntimeError) {
 *     console.error(error.code, error.message);
 *   }
 * }
 * ```
 */
export class ZitadelRuntimeError extends Error {
  /**
   * A stable machine-readable code.
   *
   * One of the codes listed on the class, so branch on it and not on the message.
   */
  readonly code: string;

  /**
   * Creates the error with its stable code.
   *
   * @param code - The stable error code.
   * @param message - What is wrong and which variable fixes it.
   * @param options - The standard error options, such as the `cause`.
   */
  constructor(code: string, message: string, options?: ErrorOptions) {
    super(message, options);
    this.name = "ZitadelRuntimeError";
    this.code = code;
  }
}
