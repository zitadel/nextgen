/**
 * The end of a browser session: the revoke, and what the page and the other tabs are told.
 *
 * `<zitadel-logout>` and the `signOut()` of the SDKs both end a session through this module, so
 * there is one implementation of it.
 */
import {
  getMyPlatformSessionCsrfToken,
  getMySessionCsrfToken,
  revokeMyPlatformSession,
  revokeMySession,
} from "../generated/endpoints/zitadelNextGen.js";
import { AuthUnauthorizedError, SessProjectMismatchError } from "../generated/errors.js";
import type { ZitadelClient } from "./client.js";
import { emit } from "./emit.js";
import { SessionBroadcast } from "./session-broadcast.js";

/**
 * The header the session-bound CSRF token travels in (ADR 053 §5).
 */
const CSRF_HEADER = "X-Zitadel-CSRF";

const apiRequestInit: RequestInit = { credentials: "include" };

/**
 * The project a session call is for, and whether it is the platform (the
 * `ZitadelProject` handle's `platform`).
 */
export type SessionProject = Readonly<{ projectId: string; platform?: boolean }>;

/**
 * The project's id when `project` is a project's, or `undefined` for the
 * platform, whose operations are its own and name no project.
 */
export function projectIdOf(project: string | SessionProject): string | undefined {
  if (typeof project === "string") {
    return project;
  }
  return project.platform ? undefined : project.projectId;
}

/**
 * Revokes the current session (`DELETE /projects/{project_id}/sessions/me`)
 * with credentials. The
 * server deletes the session and clears the cookie via `Set-Cookie: Max-Age=0`.
 * Sign-out is a write, so it carries the session's CSRF token (ADR 053 §5),
 * read first from `GET .../sessions/me/csrf` and sent on this one request only:
 * the element shares the page with the host app's own API client.
 *
 * Both calls name the element's project. Two refusals leave nothing of this
 * app's to revoke, so the call resolves: a session that is already gone, signed
 * out in another tab or expired (`401 auth.unauthorized`), and a session of
 * another project on the same server (`403 sess.project_mismatch`), which stays
 * live and keeps its cookie. Any other failure rejects.
 *
 * @param client - The API client to send the calls with.
 * @param project - The project whose session to revoke.
 * @returns `true` once this call revoked a session, `false` when there was
 *   none to revoke or the cookie holds another project's session, which stays.
 * @throws When the revoke fails for any other reason, such as an `ApiError` for an HTTP error
 *   answer.
 */
export async function revokeSession(
  client: ZitadelClient,
  project: SessionProject,
): Promise<boolean> {
  const { projectId } = project;
  if (!projectId) {
    return false;
  }
  try {
    const id = projectIdOf(project);
    const { csrf_token } =
      id === undefined
        ? await getMyPlatformSessionCsrfToken(client, apiRequestInit)
        : await getMySessionCsrfToken(client, id, apiRequestInit);
    const init = { ...apiRequestInit, headers: { [CSRF_HEADER]: csrf_token } };
    await (id === undefined
      ? revokeMyPlatformSession(client, init)
      : revokeMySession(client, id, init));
    return true;
  } catch (error) {
    if (error instanceof AuthUnauthorizedError || error instanceof SessProjectMismatchError) {
      return false;
    }
    throw error;
  }
}

/**
 * Whether `target`, resolved against `base`, is an `http:` or `https:` URL, the only kind a
 * sign-in or sign-out navigates to. It refuses `javascript:`, `data:` and the like.
 *
 * @param target - The app-supplied URL or path.
 * @param base - The URL to resolve `target` against, such as `document.baseURI`.
 * @returns Whether the target may be navigated to.
 */
export function isHttpUrl(target: string, base: string): boolean {
  try {
    const { protocol } = new URL(target, base);
    return protocol === "http:" || protocol === "https:";
  } catch {
    return false;
  }
}

/**
 * Tells the other tabs and the page that the user signed out. Call it once {@link revokeSession}
 * has resolved.
 *
 * The other tabs are told only when a session was revoked. `zitadel-signout` fires either way, since
 * nobody is signed in here any more.
 *
 * @param target - Where `zitadel-signout` fires: the element that signs out, or the `document`.
 * @param revoked - What {@link revokeSession} resolved with.
 * @param detail - The display and identifier carried by `zitadel-signout`.
 * @returns Once the work the listeners passed to `detail.waitUntil()` has settled or its time is up.
 */
export async function announceSignOut(
  target: EventTarget,
  revoked: boolean,
  detail: Readonly<{ display: string; identifier: string }>,
): Promise<void> {
  if (revoked) {
    SessionBroadcast.shared()?.announce("signed-out");
  }
  await emit(target, "zitadel-signout", detail, { waitForListeners: true });
}
