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
 * What {@link endSession} works with.
 */
export type EndSessionOptions = Readonly<{
  /**
   * The API client to send the calls with.
   */
  client: ZitadelClient;
  /**
   * The project whose session to revoke.
   */
  project: SessionProject;
  /**
   * Where `zitadel-signout` fires: the element that signs out, or the `document`.
   */
  target: EventTarget;
  /**
   * The display and identifier of the user signing out, carried by `zitadel-signout`.
   */
  detail: Readonly<{ display: string; identifier: string }>;
  /**
   * Called once the revoke call has resolved, before the other tabs and the listeners hear of it.
   */
  onRevoked?: () => void;
}>;

/**
 * Ends the session: revokes it with {@link revokeSession}, tells the other tabs when this call
 * revoked a session, then fires `zitadel-signout` on the target and waits for the work its
 * listeners pass to `detail.waitUntil()`, for a bounded time.
 *
 * A session that is already gone ends too, so `zitadel-signout` fires, but no tab is told. A failed
 * revoke rejects before anyone is told anything.
 *
 * @param options - The session to end and whom to tell.
 * @returns Once the listeners' work has settled or their time is up.
 * @throws When the revoke fails.
 */
export async function endSession(options: EndSessionOptions): Promise<void> {
  const ended = await revokeSession(options.client, options.project);
  options.onRevoked?.();
  if (ended) {
    SessionBroadcast.shared()?.announce("signed-out");
  }
  await emit(options.target, "zitadel-signout", options.detail, { waitForListeners: true });
}
