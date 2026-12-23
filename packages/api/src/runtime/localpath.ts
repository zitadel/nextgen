/**
 * The query parameter that carries the path to return to: a signed-out request for a protected
 * page reaches the login page as `/login?next=<the path it asked for>`.
 */
const RETURN_PARAM = "next";

/**
 * Whether `value` is one `/` followed by a path, so a browser keeps it on the current site.
 *
 * A `//host` names another host, a `\` is read as `/`, and a tab or line break is dropped, so
 * `/\evil.example` and `/<tab>/evil.example` become `//evil.example`. No path that stays on the
 * site holds one.
 *
 * @param value - The string to check.
 * @returns `false` for an absolute URL, a protocol-relative one, a `\` or control character, or a
 * lone surrogate.
 */
function isSinglySlashed(value: string): boolean {
  return (
    !/\p{Surrogate}/u.test(value) &&
    value.startsWith("/") &&
    !value.startsWith("//") &&
    ![...value].some((character) => {
      const codePoint = character.codePointAt(0) ?? 0;
      return character === "\\" || codePoint <= 0x1f || codePoint === 0x7f;
    })
  );
}

/**
 * `address` read as a URL, without `URL.canParse`, which browsers older than Chrome 120, Safari 17
 * and Firefox 115 lack.
 *
 * @param address - The address, absolute or relative to `base`.
 * @param base - The address to resolve a relative `address` against.
 * @returns The URL, or `undefined` when the address is not one.
 */
function parseUrl(address: string | URL, base?: string | URL): URL | undefined {
  try {
    return new URL(address, base);
  } catch {
    return undefined;
  }
}

/**
 * Splits a path into its pathname, its query (with the `?`) and its fragment (with the `#`).
 */
function split(path: string): [pathname: string, query: string, hash: string] {
  const hashAt = path.indexOf("#");
  const beforeHash = hashAt === -1 ? path : path.slice(0, hashAt);
  const hash = hashAt === -1 ? "" : path.slice(hashAt);
  const queryAt = beforeHash.indexOf("?");
  return queryAt === -1
    ? [beforeHash, "", hash]
    : [beforeHash.slice(0, queryAt), beforeHash.slice(queryAt), hash];
}

/**
 * A path on the site that serves it, such as `/login?theme=dark`: a value a browser can be sent to
 * without leaving the site.
 *
 * It holds no origin, so the same type works where none is known yet, such as when a middleware is
 * created, and where one is, such as on a request or in the browser. It cannot be built directly: a
 * value comes from {@link LocalPath.parse} or {@link LocalPath.of}, and both refuse anything that
 * could name another host. Code that takes a `LocalPath` therefore never has to check it again.
 *
 * @example
 * ```ts
 * import { LocalPath } from "@zitadel/api/runtime/localpath";
 *
 * const login = LocalPath.parse("/login");
 * const page = LocalPath.of("/reports?tab=open", window.location.href);
 * login?.withNext(page).toString(); // "/login?next=%2Freports%3Ftab%3Dopen"
 * ```
 */
export class LocalPath {
  readonly #path: string;

  private constructor(path: string) {
    this.#path = path;
  }

  /**
   * A configured path, judged by its text alone.
   *
   * Besides the rule of {@link LocalPath.of}, it refuses an empty, `.` or `..` segment, in plain or
   * percent-encoded form, because a browser collapses them when it resolves the path, which turns
   * `/.//evil.example` into `//evil.example`. A path with none cannot be collapsed into another
   * host, so no origin is needed to be sure of it. A space or a non-ASCII character is
   * percent-encoded, as a browser does.
   *
   * @param value - A path option, such as a login path.
   * @returns The path, or `undefined` when it could leave the site.
   */
  static parse(value: string | null | undefined): LocalPath | undefined {
    if (typeof value !== "string" || !isSinglySlashed(value)) {
      return undefined;
    }
    const segments = split(value)[0].slice(1).split("/");
    const clean = segments.every((segment, index) => {
      const plain = segment.replace(/%2e/gi, ".");
      return plain !== "." && plain !== ".." && (segment !== "" || index === segments.length - 1);
    });
    return clean ? new LocalPath(value.replace(/[^\x21-\x7e]/gu, encodeURIComponent)) : undefined;
  }

  /**
   * `target`, a path from a link or an option, as a path on `base`'s origin.
   *
   * It must start with one `/`, so an absolute URL, `//host` and a relative path are refused. It is
   * resolved against `base`, the address of the page or request it arrived on, the way a browser
   * will read it: the dot segments collapse, and the result must keep the origin and still be a
   * path. A `..` that stays inside the site, such as `/a/../dashboard`, is fine.
   *
   * @param target - A path from a link or an option, such as a `next` query parameter.
   * @param base - The address of the page or request, such as `window.location.href`.
   * @returns The path with its query and fragment, or `undefined` when it is not local.
   */
  static of(target: string, base: string | URL): LocalPath | undefined {
    const url = isSinglySlashed(target) ? parseUrl(target, base) : undefined;
    return url === undefined ? undefined : LocalPath.at(url, base);
  }

  /**
   * The path of an address the program already holds, such as the URL of a request or a page.
   *
   * @param address - The address, absolute or relative to `base`.
   * @param base - The origin it must be on. It defaults to the address itself, which is always on
   * its own origin.
   * @returns The path with its query and fragment, or `undefined` when the address is on another
   * origin or its path starts with two slashes.
   */
  static at(address: string | URL, base: string | URL = address): LocalPath | undefined {
    const url = parseUrl(address, base);
    const origin = parseUrl(base)?.origin;
    if (url === undefined || url.origin !== origin || url.pathname.startsWith("//")) {
      return undefined;
    }
    return new LocalPath(`${url.pathname}${url.search}${url.hash}`);
  }

  /**
   * The path the `next` query parameter of a page names, when it is a local one.
   *
   * @param page - The address of the page. It defaults to the browser's current page.
   * @returns The path to return to, or `undefined` when there is none or it is not local.
   */
  static next(page?: string | URL): LocalPath | undefined {
    const address = page ?? (typeof window === "undefined" ? undefined : window.location.href);
    const url = address === undefined ? undefined : parseUrl(address);
    if (address === undefined || url === undefined) {
      return undefined;
    }
    const value = url.searchParams.get(RETURN_PARAM);
    return value === null ? undefined : LocalPath.of(value, address);
  }

  /**
   * This path with the `next` query parameter naming `page`, the path to return to. A `next` that
   * `page` carries itself is left out, so a return path never nests.
   *
   * @param page - The path to return to. Without one, the path comes back as it is.
   * @returns A new path.
   */
  withNext(page: LocalPath | undefined): LocalPath {
    if (page === undefined) {
      return this;
    }
    const [pathname, query, hash] = split(this.#path);
    const [returnPathname, returnQuery, returnHash] = split(page.#path);
    const kept = returnQuery
      .slice(1)
      .split("&")
      .filter((pair) => pair !== "" && !new URLSearchParams(pair).has(RETURN_PARAM))
      .join("&");
    const params = new URLSearchParams(query);
    params.set(RETURN_PARAM, `${returnPathname}${kept === "" ? "" : `?${kept}`}${returnHash}`);
    return new LocalPath(`${pathname}?${params}${hash}`);
  }

  /**
   * This path with the query parameters set, such as the sign-in options. A parameter that is
   * `undefined` or empty adds nothing, and one the path already has is replaced.
   *
   * @param params - The names and values to set.
   * @returns A new path.
   *
   * @example
   * ```ts
   * LocalPath.parse("/login")?.withParams({ purpose: "register" }).toString(); // "/login?purpose=register"
   * ```
   */
  withParams(params: Readonly<Record<string, string | undefined>>): LocalPath {
    const entries = Object.entries(params).filter((entry): entry is [string, string] => {
      return Boolean(entry[1]);
    });
    if (entries.length === 0) {
      return this;
    }
    const [pathname, query, hash] = split(this.#path);
    const merged = new URLSearchParams(query);
    for (const [name, value] of entries) {
      merged.set(name, value);
    }
    return new LocalPath(`${pathname}?${merged}${hash}`);
  }

  /**
   * This path as an address on `base`'s origin.
   *
   * @param base - The address of the page or request.
   * @returns The absolute URL.
   */
  on(base: string | URL): URL {
    return new URL(this.#path, base);
  }

  /**
   * Sends the browser to this path on the current page's origin.
   */
  go(): void {
    window.location.href = this.on(window.location.href).href;
  }

  /**
   * The path without its query and fragment, such as `/login`, for comparing two routes.
   */
  get pathname(): string {
    return split(this.#path)[0];
  }

  /**
   * The query parameters of the path, as a copy.
   */
  get query(): URLSearchParams {
    return new URLSearchParams(split(this.#path)[1]);
  }

  /**
   * Whether `other` is the same page, ignoring the query, the fragment and trailing slashes, so
   * `/app/` and `/app?tab=1` are the same page as `/app`.
   *
   * @param other - The path to compare with. Without one, it is not the same page.
   * @param basePath - The path the app is served under, such as `/app`, left off both before they
   * are compared. A path outside it is compared as it is. A space or non-ASCII character in it is
   * percent-encoded first, as the paths are.
   * @returns `true` when both name the same page.
   */
  isRoute(other: LocalPath | undefined, basePath = ""): boolean {
    if (other === undefined) {
      return false;
    }
    const base = LocalPath.parse(basePath)?.pathname ?? basePath;
    const page = [this.pathname, other.pathname].map((pathname) => {
      const inside = pathname === base || pathname.startsWith(`${base}/`);
      const relative = base !== "" && inside ? pathname.slice(base.length) || "/" : pathname;
      let end = relative.length;
      while (end > 0 && relative[end - 1] === "/") {
        end -= 1;
      }
      return relative.slice(0, end);
    });
    return page[0] === page[1];
  }

  /**
   * The path, such as `/login?next=%2Freports`, for a redirect `Location` or a router.
   */
  toString(): string {
    return this.#path;
  }
}
