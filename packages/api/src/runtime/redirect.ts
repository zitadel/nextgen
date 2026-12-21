/**
 * The characters a browser drops or reads as another character inside a URL: `\` becomes `/`, and
 * a tab or line break disappears, so `/\evil.example` and `/<tab>/evil.example` become
 * `//evil.example`. No path that stays on the site holds one.
 */
function hasBrowserRewrittenCharacter(value: string): boolean {
  return [...value].some((character) => {
    const codePoint = character.codePointAt(0) ?? 0;
    return character === "\\" || codePoint <= 0x1f || codePoint === 0x7f;
  });
}

/**
 * Whether `value` is one `/` followed by a path, so a browser keeps it on the current site.
 *
 * @param value - The string to check.
 * @returns `false` for an absolute URL, a protocol-relative one (`//host`), or a value with a `\`
 * or a control character.
 */
function isSinglySlashed(value: string): boolean {
  return value.startsWith("/") && !value.startsWith("//") && !hasBrowserRewrittenCharacter(value);
}

/**
 * Whether `value` is a path on the site that serves it, judged by its text alone.
 *
 * It needs no origin, so it can run where none is known, such as when a middleware is created. A path
 * holds one leading `/`, no `\`, no control character, and no empty, `.` or `..` segment, in plain
 * or percent-encoded form. Those segments are what a browser collapses when it resolves the path,
 * which turns `/.//evil.example` into `//evil.example`, so the check refuses them before any
 * resolution can happen.
 *
 * @param value - A path option, such as a login path.
 * @returns `true` when the text is a path that cannot leave the site.
 *
 * @example
 * ```ts
 * isLocalPath("/login?theme=dark"); // true
 * isLocalPath("/.//evil.example"); // false
 * ```
 */
export function isLocalPath(value: string): boolean {
  if (!isSinglySlashed(value)) {
    return false;
  }
  const path = value.slice(1).split(/[?#]/, 1)[0] ?? "";
  const segments = path.split("/");
  return segments.every((segment, index) => {
    const plain = segment.replace(/%2e/gi, ".");
    const trailing = index === segments.length - 1;
    return plain !== "." && plain !== ".." && (segment !== "" || trailing);
  });
}

/**
 * `value` as a path on `base`'s origin, or `undefined` when it is anything else.
 *
 * `base` is the address of the page or request the value arrived on, so the value is resolved the
 * way the browser will read it: the dot segments collapse, and the result must still be on the
 * same origin and must not start with two slashes. A `..` that stays inside the site, such as
 * `/a/../dashboard`, is fine and comes back collapsed.
 *
 * @param value - A path from a link or an option, such as a `next` query parameter.
 * @param base - The address of the page or request, such as `window.location.href`.
 * @returns The resolved path with its query and fragment, or `undefined` when it is not local.
 *
 * @example
 * ```ts
 * resolveLocalPath("/a/../reports?tab=open", "https://app.example.com/login");
 * // "/reports?tab=open"
 * resolveLocalPath("/.//evil.example", "https://app.example.com/login");
 * // undefined
 * ```
 */
export function resolveLocalPath(
  value: string | null | undefined,
  base: string | URL,
): string | undefined {
  if (value === null || value === undefined || !isSinglySlashed(value)) {
    return undefined;
  }
  if (!URL.canParse(value, base)) {
    return undefined;
  }
  const url = new URL(value, base);
  const path = `${url.pathname}${url.search}${url.hash}`;
  return url.origin === new URL(base).origin && !path.startsWith("//") ? path : undefined;
}
