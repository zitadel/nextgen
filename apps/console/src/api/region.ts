/**
 * Region routing for a multi-region deployment: the console names the home
 * region of the project a request acts on in {@link REGION_HEADER}, so the
 * platform in front (on Vercel, header rewrites in `vercel.json`) sends the
 * request straight to the server in that region. Without it the request lands
 * in the region nearest the browser, and the server there forwards it home:
 * one more hop, and one more wait for that server's telemetry flush.
 *
 * The header is a routing hint, nothing more: the server decides where a
 * request runs and forwards one that arrives in the wrong region. The console
 * sends it only once the server has shown it is regional, by answering with
 * {@link SERVED_REGION_HEADER}: on a deployment without regions, an id's
 * characters name no region.
 */

/** The header that names the region a request is to be served in. */
export const REGION_HEADER = "X-Zitadel-Region";

/** The header a regional server answers with, naming the region that served. */
export const SERVED_REGION_HEADER = "X-Zitadel-Served-Region";

/** The region codes an id can carry; mirrors the server's `region.Codes`. */
const REGION_CODES = new Set(["E", "D", "K", "N", "H", "W", "A", "M", "J"]);

/** Where the code sits in an id, counted from its end (`codeIndexFromEnd`). */
const CODE_INDEX_FROM_END = 16;

/**
 * The ids whose region code names their project's home region; mirrors the
 * server's `routedIDPrefixes`. Each is followed by a 26-character body.
 */
const ROUTED_ID_PREFIXES = ["proj_", "user_", "sess_", "att_", "flow_", "inv_", "authreq_"];
const ID_BODY_LENGTH = 26;

/** The code of an id that carries none, as the regional schema reads it (its ELSE). */
const DEFAULT_REGION = "E";

/**
 * The region code an id carries, as the server's `region.OfID` reads it: the
 * code where it sits, or {@link DEFAULT_REGION} for an id too short to carry
 * one (`proj_platform`) or a character that names no region.
 *
 * @param id - A project's id, or the id of a row placed in a project.
 */
export function regionOfId(id: string): string {
  const code = id.length >= CODE_INDEX_FROM_END ? id.charAt(id.length - CODE_INDEX_FROM_END) : "";
  return REGION_CODES.has(code) ? code : DEFAULT_REGION;
}

/**
 * The home region of the project a request names, as the server's
 * `homeRegion` reads it: the `project_id` query parameter, or else the first
 * routed id in the path. `undefined` for a request that names none.
 *
 * @param url - The request's URL.
 */
export function homeRegionOf(url: URL): string | undefined {
  const projectId = url.searchParams.get("project_id");
  if (projectId) return regionOfId(projectId);
  for (const segment of url.pathname.split("/")) {
    for (const prefix of ROUTED_ID_PREFIXES) {
      if (segment.startsWith(prefix) && segment.length === prefix.length + ID_BODY_LENGTH) {
        return regionOfId(segment);
      }
    }
  }
  return undefined;
}

/** The origins whose server has answered with {@link SERVED_REGION_HEADER}. */
const regionalOrigins = new Set<string>();

/**
 * Notes that the server at `url`'s origin is regional when `response` names
 * the region that served it. The console calls it with the runtime document
 * it loads before any API request (`src/runtime/runtime.ts`), so the first
 * requests of a page load, `/sessions/me` and `/users/me`, already go to
 * their home region instead of landing in the nearest one and hopping there.
 *
 * @param response - A response from the server.
 * @param url - The URL the response answers.
 */
export function noteServedRegion(response: Response, url: string): void {
  if (response.headers?.has(SERVED_REGION_HEADER)) {
    regionalOrigins.add(new URL(url, window.location.href).origin);
  }
}

/**
 * Wraps `fetch` so requests to `origin` carry the home region of the project
 * they name in {@link REGION_HEADER}, once a response from `origin` has shown
 * the server is regional: one this wrapper saw, or one passed to
 * {@link noteServedRegion}. A request that names no project (`/users/me`) is
 * sent to the region of `ownProject`, the project the signed-in person lives
 * in: the server forwards such a request there by its credential anyway.
 * Requests to other origins, and requests that set the header themselves,
 * pass through unchanged.
 *
 * @param next - The `fetch` to send through.
 * @param origin - The API's origin.
 * @param ownProject - The id of the project the session lives in, "" before
 *   it is known.
 * @returns The wrapped `fetch`.
 */
export function withRegionHeader(
  next: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>,
  origin: string,
  ownProject: () => string = () => "",
): (input: RequestInfo | URL, init?: RequestInit) => Promise<Response> {
  let regional = false;
  return async (input, init = {}) => {
    regional ||= regionalOrigins.has(origin);
    const request = input instanceof Request ? input : undefined;
    const url = new URL(request?.url ?? String(input), window.location.href);
    const own = ownProject();
    const home =
      regional && url.origin === origin
        ? (homeRegionOf(url) ?? (own ? regionOfId(own) : undefined))
        : undefined;
    let res: Response;
    if (home) {
      const headers = new Headers(init.headers ?? request?.headers);
      if (!headers.has(REGION_HEADER)) headers.set(REGION_HEADER, home);
      res = await next(input, { ...init, headers });
    } else {
      res = await next(input, init);
    }
    if (!regional && url.origin === origin && res.headers.has(SERVED_REGION_HEADER)) {
      regional = true;
    }
    return res;
  };
}
