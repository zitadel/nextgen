/**
 * The path a provider sends the browser back to, on the Project's own origin.
 */
export type CallbackPath = `/__nextgen/idp/${string}/callback`;

/**
 * A Project id that names its cell, `proj_<cell>_<ulid>`, as the server reads it.
 */
const CELL_PROJECT_ID = /^proj_[a-z][a-z0-9]{1,15}_[^_]+$/;

/**
 * Where a provider sends the browser back to, for the connection `slug`.
 *
 * @remarks
 * Fixed rather than configurable: the route is served by the dev proxy every
 * framework patcher installs, so a Project cannot change it without changing
 * the scaffold, and a developer who has to register the URI with the vendor
 * benefits from it being the same everywhere.
 *
 * One per connection rather than shared: the path names the connection the
 * provider answered, so the engine can refuse a callback that arrives on
 * another connection's route than the one the sign-in started (the mix-up
 * attack, RFC 9700 §4.4). A connection's slug never changes, so neither does
 * its URI.
 *
 * The path names the Project when its id names a cell (`proj_<cell>_<ulid>`), so
 * the edge of a deployment with cells routes the provider's redirect to the
 * Project's cell. A Project created before cells keeps the path without it,
 * which its providers already have registered. The server issues the same.
 *
 * @param slug - The connection's slug.
 * @param projectId - The Project's id.
 * @returns The path, with the Project and the slug each encoded as one segment.
 */
function idpCallbackPath(slug: string, projectId: string | undefined): CallbackPath {
  if (projectId !== undefined && CELL_PROJECT_ID.test(projectId)) {
    return `/__nextgen/idp/${encodeURIComponent(projectId)}/${encodeURIComponent(slug)}/callback`;
  }
  return `/__nextgen/idp/${encodeURIComponent(slug)}/callback`;
}

/**
 * The redirect URI to register with a provider for the connection `slug`, on
 * the Project's own origin.
 *
 * @remarks
 * The trailing slash an issuer may carry is dropped: vendors match redirect
 * URIs literally, and `http://localhost:3000//__nextgen/...` is a different
 * string from the one the browser will actually arrive at.
 *
 * @param issuer - The Project's origin.
 * @param slug - The connection's slug.
 * @param projectId - The Project's id, which the path names when it names a cell.
 * @returns The absolute redirect URI.
 */
export function callbackUriFor(
  issuer: string,
  slug: string,
  projectId?: string,
): `${string}${CallbackPath}` {
  const origin = issuer.replace(/\/$/, "");

  return `${origin}${idpCallbackPath(slug, projectId)}`;
}
