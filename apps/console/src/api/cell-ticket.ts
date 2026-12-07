/**
 * Cell tickets (cell POC, PR 3694): reads of a project that lives in a cell go
 * to that cell directly, with a short-lived ticket the control plane signs for
 * the signed-in person, instead of through the control plane, which would
 * check the person and forward the request on a second hop.
 *
 * The control plane answers `GET /api/v1/platform/projects/{id}/cell_ticket`
 * for a project in a cell that the session may read; any other answer means
 * "no ticket", and the request goes the usual way. A ticket only reads: a
 * write (any method but GET and HEAD, or a POST that is not a `.../query`)
 * keeps going through the control plane, which authorizes the person for it.
 * A ticket the cell refuses (expired, revoked placement) is dropped and the
 * request sent once more the usual way.
 *
 * A ticket only says who the person is; the cell asks the control plane what
 * they may do and keeps an allow for a short while. A write the control plane
 * answers carries the authz revision it committed at
 * (`X-Zitadel-Authz-Revision`); the console sends the newest one it has seen
 * on every ticket read, so the cell does not answer from an allow older than
 * the person's own grant change (a zookie).
 */

/** The header that carries an authz revision both ways. */
export const AUTHZ_REVISION_HEADER = "X-Zitadel-Authz-Revision";

/** The prefix a project id starts with. */
const PROJECT_PREFIX = "proj_";

/** How long "this project has no ticket" is remembered. */
const NO_TICKET_MS = 5 * 60 * 1000;

/** A ticket is renewed this long before it expires. */
const RENEW_MS = 30 * 1000;

type Held = { ticket: string; expiresAt: number } | { ticket: undefined; expiresAt: number };

/**
 * The project a request names: `/api/v1/projects/{id}/...` or
 * `?project_id=`, or `undefined`.
 */
export function requestProject(url: URL): string | undefined {
  const match = /\/api\/v1\/projects\/(proj_[A-Za-z0-9]+)(?:\/|$)/.exec(url.pathname);
  if (match) return match[1];
  const id = url.searchParams.get("project_id");
  return id?.startsWith(PROJECT_PREFIX) ? id : undefined;
}

/**
 * Whether a request only reads, which is all a ticket may do. The person's own
 * calls (`/users/me`, `/sessions/me`) and the platform's are not a project's.
 */
export function ticketable(method: string, url: URL): boolean {
  const path = url.pathname.replace(/\/$/, "");
  if (!path.includes("/api/v1/")) return false;
  if (/\/api\/v1\/(?:platform|users\/me|sessions\/me)(?:\/|$)/.test(path)) return false;
  if (method === "GET" || method === "HEAD") return true;
  return method === "POST" && path.endsWith("/query");
}

/**
 * A `fetch` that sends a project's reads to its cell with a ticket.
 *
 * @param next - The `fetch` it wraps (the CSRF one).
 * @param apiBase - What goes in front of `/api/v1`, as for the API client.
 * @param apiOrigin - The API's origin; nothing else gets a ticket.
 * @param ownProject - The console's own project id, which lives in the control plane.
 * @returns The wrapping `fetch`.
 */
export function withCellTickets(
  next: typeof fetch,
  apiBase: string,
  apiOrigin: string,
  ownProject: () => string,
): typeof fetch {
  const held = new Map<string, Held>();
  const pending = new Map<string, Promise<string | undefined>>();
  let revision = 0;

  /** Remembers the newest revision an answer carries. */
  const track = (res: Response): Response => {
    const value = Number(res.headers.get(AUTHZ_REVISION_HEADER));
    if (Number.isSafeInteger(value) && value > revision) revision = value;
    return res;
  };

  const ticketFor = (project: string): Promise<string | undefined> => {
    const now = Date.now();
    const h = held.get(project);
    if (h && h.expiresAt - RENEW_MS > now) return Promise.resolve(h.ticket);
    const inFlight = pending.get(project);
    if (inFlight) return inFlight;
    const p = fetch(
      `${apiBase}/api/v1/platform/projects/${encodeURIComponent(project)}/cell_ticket`,
      {
        credentials: "include",
      },
    )
      .then(async (res) => {
        if (!res.ok) {
          held.set(project, { ticket: undefined, expiresAt: Date.now() + NO_TICKET_MS });
          return undefined;
        }
        const body = (await res.json()) as { ticket?: string; expires_at?: number };
        if (!body.ticket || !body.expires_at) {
          held.set(project, { ticket: undefined, expiresAt: Date.now() + NO_TICKET_MS });
          return undefined;
        }
        held.set(project, { ticket: body.ticket, expiresAt: body.expires_at * 1000 });
        return body.ticket;
      })
      .catch(() => undefined)
      .finally(() => pending.delete(project));
    pending.set(project, p);
    return p;
  };

  return async (input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> => {
    const request = input instanceof Request ? input : undefined;
    const method = (init.method ?? request?.method ?? "GET").toUpperCase();
    const url = new URL(request?.url ?? String(input), window.location.href);
    // A Request whose body only it holds cannot be sent twice.
    const oneShotBody = request !== undefined && request.body !== null && init.body === undefined;
    if (url.origin !== apiOrigin) return next(input, init);
    if (oneShotBody || init.body instanceof ReadableStream || !ticketable(method, url)) {
      return track(await next(input, init));
    }
    const headers = new Headers(init.headers ?? request?.headers);
    const project = requestProject(url);
    if (!project || headers.has("Authorization") || project === ownProject()) {
      return track(await next(input, init));
    }
    const ticket = await ticketFor(project);
    if (!ticket) return track(await next(input, init));
    headers.set("Authorization", `Bearer ${ticket}`);
    if (revision > 0) headers.set(AUTHZ_REVISION_HEADER, String(revision));
    const res = await next(input, { ...init, headers });
    if (res.status !== 401) return res;
    // The cell refused the ticket: forget it and go the usual way once.
    held.delete(project);
    return track(await next(input, init));
  };
}
