/**
 * The error thrown when the runtime cannot be resolved.
 *
 * The causes are a missing project id, a missing issuer in production, and an unknown environment
 * name. It fails startup loudly, so an app never runs unconfigured: an app without a project id
 * would otherwise treat every session as signed out and look broken for no visible reason.
 *
 * The same class reports a failed call of the browser helpers of `@zitadel/sdk-core/session`, so a
 * caller branches on one error type. The stable codes are:
 *
 * - `E_ZITADEL_CONFIG`: the runtime configuration is missing or invalid, such as a connected-app
 *   helper called without a project id.
 * - `E_ZITADEL_SESSION_NO_BROWSER`: `getSession`, `listMyConnectedApps` or `revokeMyConnectedApp`
 *   ran on a server, where the cookie is not available.
 * - `E_ZITADEL_SESSION_READ_FAILED`: the proxy answered something other than a session or a
 *   signed-out answer.
 * - `E_ZITADEL_SIGNED_OUT`: `listMyConnectedApps` or `revokeMyConnectedApp` found no signed-in
 *   user of the project.
 * - `E_ZITADEL_CONNECTED_APPS_READ_FAILED`: `listMyConnectedApps` got an answer other than a list
 *   or a signed-out answer.
 * - `E_ZITADEL_CONNECTED_APP_REVOKE_FAILED`: `revokeMyConnectedApp` got an answer other than a
 *   list, a revoke, a consent that is already gone or a signed-out answer.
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
   */
  constructor(code: string, message: string) {
    super(message);
    this.name = "ZitadelRuntimeError";
    this.code = code;
  }
}
