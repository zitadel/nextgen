import { joinURL } from "ufo";

/**
 * The name of the header that carries the CSRF token of the session.
 *
 * The server refuses a write that a session cookie authenticates unless the request carries this
 * header with the session's token, even a call without an `Origin`.
 */
export const CSRF_HEADER = "X-Zitadel-CSRF";

/**
 * Reads the CSRF token of the session that a request carries, from `GET /sessions/me/csrf` in one
 * project.
 *
 * Every write that a session authenticates reads it first: the sign-out of the server SDKs, which
 * sends the cookie in a header, and the browser helpers of `./session`, which let the browser send
 * it. The caller decides what a missing token means, so the answer that carried none comes back
 * with it. A network failure rejects.
 *
 * @param apiBase - The API base to read from, with the API prefix, as `apiBaseUrl` returns it.
 * @param projectId - The project the session must belong to.
 * @param init - How to send the session: a `cookie` header, or `credentials: "include"`.
 * @returns The token, or the response that carried none.
 */
export async function readCsrfToken(
  apiBase: string,
  projectId: string,
  init: RequestInit,
): Promise<
  { readonly token: string } | { readonly token?: undefined; readonly response: Response }
> {
  const response = await fetch(
    `${joinURL(apiBase, "/sessions/me/csrf")}?project_id=${encodeURIComponent(projectId)}`,
    { ...init, method: "GET" },
  );
  if (!response.ok) {
    return { response };
  }
  let answer: { csrf_token?: unknown } | undefined;
  try {
    answer = JSON.parse(await response.text()) as { csrf_token?: unknown } | undefined;
  } catch {
    answer = undefined;
  }
  return typeof answer?.csrf_token === "string" ? { token: answer.csrf_token } : { response };
}
