/**
 * Direct routes for a deployment that runs in several regions.
 *
 * There, a request enters at the region nearest the browser. When the answer
 * is another region's to give (a project kept elsewhere, or anything the
 * control plane serves), the nearest region fetches it, and says so: the
 * answer names the cell that gives it directly, in {@link DIRECT_CELL_HEADER}.
 * The next request of the same kind goes to that cell, by putting its name in
 * front of the path (`/eu1/api/v1/…`), and skips the detour.
 *
 * It is a `fetch` wrapper the API client sends through, like the session's
 * CSRF protection, so no caller knows of it. A server in one region never
 * sends the header, and nothing here changes a request.
 *
 * A route is a convenience, never a decision: the server routes whatever
 * reaches it, so a route that is out of date still gets the right answer and
 * is replaced by the one that answer names. A route that stops answering is
 * dropped, and a read goes out once more the plain way.
 */

/** The header an answer names its direct cell in. */
export const DIRECT_CELL_HEADER = "X-Zitadel-Direct-Cell";

/** The header every answer of a cell carries; without it no cell answered. */
const SERVED_CELL_HEADER = "X-Zitadel-Served-Cell";

/** A cell's id as the server writes it; only this ever enters a path. */
const CELL_ID = /^[a-z][a-z0-9]{0,15}$/;

const API_PREFIX = "/api/v1/";

/** Reads change nothing, so one may be sent again. */
const SAFE_METHODS = new Set(["GET", "HEAD"]);

/** Statuses that say the route, not the request, is the problem. */
const ROUTE_FAILED = new Set([421, 502, 503, 504]);

/** Routes that name no project, kept for the browser's next visit. */
const SHARED_STORAGE_KEY = "zitadel.console.direct-routes";

/**
 * Routes that name a project, kept for the tab only: the next person to sign
 * in on this browser must not learn which projects the last one opened.
 */
const PROJECT_STORAGE_KEY = "zitadel.console.direct-routes.projects";

/** How many routes each store keeps; the oldest go first. */
const ROUTE_LIMIT = 200;

/**
 * What a route is learnt and looked up by: the method and the resource the
 * path names, to the depth the server routes by. A project's resources each
 * have their own (its users are the project's region's, its members the
 * control plane's); anything else goes by its first segment.
 *
 * @param method - The request's method, upper case.
 * @param path - The request's path.
 * @returns The key, or `undefined` for a path outside the API.
 */
export function routeKey(method: string, path: string): string | undefined {
  if (!path.startsWith(API_PREFIX)) return undefined;
  const [first, second, third] = path.slice(API_PREFIX.length).split("/");
  if (!first) return undefined;
  if (first === "projects" && second) return `${method} projects/${second}/${third ?? ""}`;
  return `${method} ${first}`;
}

function namesProject(key: string): boolean {
  return key.includes(" projects/");
}

function readRoutes(storage: Storage | undefined, key: string): Map<string, string> {
  const routes = new Map<string, string>();
  try {
    const stored: unknown = JSON.parse(storage?.getItem(key) ?? "{}");
    if (stored && typeof stored === "object" && !Array.isArray(stored)) {
      for (const [route, cell] of Object.entries(stored)) {
        if (typeof cell === "string" && CELL_ID.test(cell)) routes.set(route, cell);
      }
    }
  } catch {
    /* storage unavailable or edited: start without routes */
  }
  return routes;
}

function writeRoutes(storage: Storage | undefined, key: string, routes: Map<string, string>): void {
  try {
    storage?.setItem(key, JSON.stringify(Object.fromEntries(routes)));
  } catch {
    /* storage unavailable or full: the routes last as long as the page */
  }
}

function storageOf(name: "localStorage" | "sessionStorage"): Storage | undefined {
  try {
    return window[name];
  } catch {
    return undefined;
  }
}

/**
 * The routes this browser learnt, and the `fetch` that follows them.
 *
 * @example
 * const routes = new DirectRoutes(window.location.origin, csrf.fetch);
 * const client = new ZitadelClient({ baseUrl: "", fetch: routes.fetch });
 */
export class DirectRoutes {
  private readonly origin: string;
  private readonly send: typeof fetch;
  private readonly shared: Map<string, string>;
  private readonly projects: Map<string, string>;

  /**
   * Cells a read reached by their prefix since the page loaded. A write
   * follows a route only to one of them: a read that finds no cell behind a
   * prefix is sent again the plain way, and a write cannot be.
   */
  private readonly reached = new Set<string>();

  /**
   * @param origin - The origin of the API the console calls; requests to any
   *   other are sent as they are.
   * @param send - What sends a request: the session's `fetch`.
   */
  constructor(origin: string, send: typeof fetch) {
    this.origin = origin;
    this.send = send;
    this.shared = readRoutes(storageOf("localStorage"), SHARED_STORAGE_KEY);
    this.projects = readRoutes(storageOf("sessionStorage"), PROJECT_STORAGE_KEY);
  }

  /** The cell a request of this kind goes to directly, if one is known. */
  cellFor(key: string): string | undefined {
    return (namesProject(key) ? this.projects : this.shared).get(key);
  }

  private remember(key: string, cell: string): void {
    const project = namesProject(key);
    const routes = project ? this.projects : this.shared;
    // Set again, so the routes in use are the last to go.
    routes.delete(key);
    routes.set(key, cell);
    for (const oldest of routes.keys()) {
      if (routes.size <= ROUTE_LIMIT) break;
      routes.delete(oldest);
    }
    this.persist(project);
  }

  private forget(key: string): void {
    const project = namesProject(key);
    if ((project ? this.projects : this.shared).delete(key)) this.persist(project);
  }

  private persist(project: boolean): void {
    if (project) {
      writeRoutes(storageOf("sessionStorage"), PROJECT_STORAGE_KEY, this.projects);
    } else {
      writeRoutes(storageOf("localStorage"), SHARED_STORAGE_KEY, this.shared);
    }
  }

  /**
   * `fetch`, to the cell that answers the request directly when one is known.
   * Bound, so it can be handed to a client as is.
   *
   * @param input - The URL.
   * @param init - The request.
   * @returns The response: the direct cell's, or the plain route's when no
   *   cell is known or a read's direct route failed.
   */
  readonly fetch = async (input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> => {
    const request = input instanceof Request ? input : undefined;
    const url = new URL(request?.url ?? String(input), window.location.href);
    const method = (init.method ?? request?.method ?? "GET").toUpperCase();
    const key = url.origin === this.origin ? routeKey(method, url.pathname) : undefined;
    if (!key) return this.send(input, init);

    const safe = SAFE_METHODS.has(method);
    const cell = this.cellFor(key);
    if (!cell || !(safe || this.reached.has(cell))) {
      const res = await this.send(input, init);
      this.learn(key, res, undefined);
      return res;
    }

    const direct = new URL(url);
    direct.pathname = `/${cell}${url.pathname}`;
    let res: Response;
    try {
      res = await this.send(request ? new Request(direct, request) : direct.toString(), init);
    } catch (cause) {
      const signal = init.signal ?? request?.signal;
      if (signal?.aborted || !safe) {
        if (!signal?.aborted) this.forget(key);
        throw cause;
      }
      this.forget(key);
      return this.send(input, init);
    }
    if (!res.headers.has(SERVED_CELL_HEADER) || ROUTE_FAILED.has(res.status)) {
      // No cell answers behind the prefix, or the cell cannot right now.
      this.forget(key);
      return safe ? this.send(input, init) : res;
    }
    this.reached.add(cell);
    this.learn(key, res, cell);
    return res;
  };

  /**
   * Keeps the direct cell an answer names, when it is not the one in use. A
   * server's failure teaches nothing: the detour failed, and the cell it names
   * may be why.
   */
  private learn(key: string, res: Response, used: string | undefined): void {
    if (res.status >= 500) return;
    const named = res.headers.get(DIRECT_CELL_HEADER);
    if (named && named !== used && CELL_ID.test(named)) this.remember(key, named);
  }
}
