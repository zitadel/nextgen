import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import { getZitadelConfig } from "./config.js";

/**
 * The proxy path used when neither the options nor `configureZitadel` name one.
 *
 * It matches the default of `configureZitadel`, so an app without configuration agrees with the
 * scaffold that `zitadel setup` writes.
 */
const DEFAULT_PROXY_PATH = "/__nextgen";

/**
 * Returns the API base that the browser helpers of `./session` call, on the app's own origin.
 *
 * It is the base that the typed API client uses: trailing slashes go, so `"/__nextgen/"` does not
 * produce a double-slash URL that misses a proxy rule, and the API prefix follows.
 *
 * @param proxyPath - The proxy path the caller passed, if any.
 * @returns The API base under the proxy path from the caller, else from `configureZitadel`, else
 * `"/__nextgen"`.
 */
export function proxyApiBase(proxyPath: string | undefined): string {
  return apiBaseUrl(proxyPath ?? getZitadelConfig()?.proxyPath ?? DEFAULT_PROXY_PATH);
}

/**
 * The error body that the backend answers with: a stable code and a message.
 */
export type ErrorEnvelope = { code: string; message: string };

/**
 * Reads the error envelope of a response, if it has one.
 *
 * @param response - The response to read.
 * @returns The envelope, or `undefined` when the body is not one.
 */
export async function readErrorEnvelope(response: Response): Promise<ErrorEnvelope | undefined> {
  try {
    const body = (await response.json()) as unknown;
    if (
      typeof body === "object" &&
      body !== null &&
      "code" in body &&
      typeof body.code === "string" &&
      "message" in body &&
      typeof body.message === "string"
    ) {
      return { code: body.code, message: body.message };
    }
  } catch {
    // The caller reports the HTTP failure; parsing details are untrusted.
  }
  return undefined;
}

/**
 * Returns whether an answer means that no session of the project is signed in.
 *
 * Only the backend's canonical error envelope counts. A framework route, gateway or WAF can also
 * answer `401` or `404`, and accepting the status alone would turn a broken proxy into a signed-out
 * visitor. A `403` with `sess.project_mismatch` answers a session of another project on the same
 * server.
 *
 * @param status - The HTTP status of the answer.
 * @param error - Its error envelope, if it had one.
 * @returns `true` for `401 auth.unauthorized`, `403 sess.project_mismatch` and `404 sess.not_found`.
 */
export function isSignedOutAnswer(status: number, error: ErrorEnvelope | undefined): boolean {
  return (
    (status === 401 && error?.code === "auth.unauthorized") ||
    (status === 403 && error?.code === "sess.project_mismatch") ||
    (status === 404 && error?.code === "sess.not_found")
  );
}
