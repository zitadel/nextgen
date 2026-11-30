import { PROXY_PATH } from "./proxy";

/**
 * The credential-policy marker of a generated SPA proxy that routes a project's
 * OAuth issuer, its metadata and its refusals (the same routing `proxyRoute` in
 * `@zitadel/sdk-core` does for the server SDKs). A proxy without it predates the
 * routing and is upgraded by setup and `doctor --fix`.
 */
export const PROXY_OAUTH_MARKER = "zitadel:proxy:v5";

/** The RFC 8414 well-known prefix that the metadata of an issuer sits under. */
export const AUTHORIZATION_SERVER_METADATA_PATH = "/.well-known/oauth-authorization-server";

/**
 * The proxy key that forwards the metadata of the app's own issuer. RFC 8414
 * puts that metadata before the issuer's path, so it sits outside the proxy path.
 */
export const METADATA_PROXY_PATH = `${AUTHORIZATION_SERVER_METADATA_PATH}${PROXY_PATH}`;

/**
 * The body of a generated `bypass` (Vite and Angular's dev proxies): it sets
 * `refused` to `true` for an OAuth path that is not the app's own issuer, so
 * the proxy answers it `404` instead of forwarding it. `url` is the request's
 * raw URL and `projectId` the project of the app.
 *
 * A path names an issuer when one of its segments is `oauth`, counted after the
 * proxy path. It is the app's own issuer only when it is `/oauth/{projectId}`
 * or lies under it, with no dot segment, and a project is configured. The path
 * is decoded once, as the server decodes it; one that will not decode is
 * refused when it names `oauth` anywhere.
 *
 * @param indent - The indentation of every line but the first.
 * @returns The statements, which end by assigning `refused`.
 */
export function refusalStatements(indent: string): string {
  return [
    "const bare = req.url.split(/[?#]/, 1)[0];",
    "let decoded = null;",
    "try {",
    "  decoded = decodeURIComponent(bare);",
    "} catch {",
    "  decoded = null;",
    "}",
    'const at = decoded === null ? -1 : decoded.indexOf("/__nextgen");',
    'const rest = decoded === null ? bare : decoded.slice(at === -1 ? 0 : at + "/__nextgen".length);',
    "const named = decoded === null ? /oauth/i.test(bare) : /(^|\\/)oauth(\\/|$)/i.test(rest);",
    "const own =",
    "  Boolean(projectId) &&",
    "  (rest === `/oauth/${projectId}` || rest.startsWith(`/oauth/${projectId}/`)) &&",
    "  !/(^|\\/)\\.\\.?(\\/|$)/.test(rest);",
    "const refused = named && !own;",
  ]
    .map((line, index) => (index === 0 ? line : `${indent}${line}`))
    .join("\n");
}

/**
 * The `404` that a refused OAuth path gets, the same answer the server gives
 * for an issuer it does not serve (`refusedProxyResponse` in `sdk-core`).
 *
 * @param indent - The indentation of every line but the first.
 * @returns The statements that write the response.
 */
export function refusedResponseStatements(indent: string): string {
  return [
    "res.statusCode = 404;",
    'res.setHeader("content-type", "application/json");',
    'res.setHeader("cache-control", "no-store");',
    "res.end(JSON.stringify({",
    '  error: "invalid_request",',
    '  error_description: "no authorization server at this issuer",',
    "}));",
    "return false;",
  ]
    .map((line, index) => (index === 0 ? line : `${indent}${line}`))
    .join("\n");
}
