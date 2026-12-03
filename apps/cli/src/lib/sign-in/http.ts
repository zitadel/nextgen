import { ZitadelError } from "@/lib/errors";
import { Runtime } from "@/lib/runtime";

/** How long one sign-in request may take. */
const SIGN_IN_TIMEOUT_MS = 10_000;

/**
 * Sends one request of the sign-in: OAuth discovery, or the token and
 * revocation endpoints. None is an operation of the API, and none carries the
 * API's credential, so they go out here rather than through the backend client.
 *
 * @param url - Where to send it.
 * @param init - The method, headers and body.
 * @param signal - The run's signal.
 * @returns The response.
 * @throws {ZitadelError} When the server cannot be reached.
 */
export function signInRequest(
  url: string,
  init: Omit<RequestInit, "headers" | "signal"> & { headers?: Record<string, string> },
  signal: AbortSignal,
): Promise<Response> {
  return fetch(url, {
    ...init,
    headers: { "User-Agent": Runtime.current().userAgent(), ...init.headers },
    signal: AbortSignal.any([signal, AbortSignal.timeout(SIGN_IN_TIMEOUT_MS)]),
  }).catch((error: unknown) => {
    throw new ZitadelError("E_NETWORK", `Could not reach ${new URL(url).origin}`, {
      details: { cause: error instanceof Error ? error.message : String(error) },
    });
  });
}
