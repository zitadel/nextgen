import { SignInError } from "./errors";
import { sendsInClear, serverOf } from "@/lib/backend";
import { Runtime } from "@/lib/runtime";

/** How long one sign-in request may take. */
const SIGN_IN_TIMEOUT_MS = 10_000;

/**
 * Sends one request of the sign-in: OAuth discovery, or the token and
 * revocation endpoints. None is an operation of the API, and none carries the
 * API's credential, so they go out here rather than through the backend client.
 * They carry the sign-in's own credentials (the code, the refresh token), and
 * discovery names where those go, so each is refused over plain HTTP off this
 * machine by the rule the backend client follows.
 *
 * @param url - Where to send it.
 * @param init - The method, headers and body.
 * @param signal - The run's signal.
 * @returns The response.
 * @throws {SignInError} `sign-in-insecure-transport` when it would leave the
 *   machine unencrypted; `sign-in-unreachable` when the server cannot be reached.
 */
export function signInRequest(
  url: string,
  init: Omit<RequestInit, "headers" | "signal"> & { headers?: Record<string, string> },
  signal: AbortSignal,
): Promise<Response> {
  if (sendsInClear(url)) {
    const server = serverOf(url);
    return Promise.reject(
      new SignInError(`A sign-in is not sent to ${server} over plain HTTP`, {
        code: "E_VALIDATION",
        reason: "sign-in-insecure-transport",
        details: { server },
      }),
    );
  }
  return fetch(url, {
    ...init,
    headers: { "User-Agent": Runtime.current().userAgent(), ...init.headers },
    signal: AbortSignal.any([signal, AbortSignal.timeout(SIGN_IN_TIMEOUT_MS)]),
  }).catch((error: unknown) => {
    throw new SignInError(`Could not reach ${new URL(url).origin}`, {
      code: "E_NETWORK",
      reason: "sign-in-unreachable",
      details: { cause: error instanceof Error ? error.message : String(error) },
    });
  });
}
