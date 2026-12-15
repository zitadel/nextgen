/** The router state {@link addonPagePath} reads. */
export interface PagePathState {
  status: "pending" | "idle";
  location: { pathname: string };
  resolvedLocation?: { pathname: string };
  matches: readonly { pathname: string }[];
}

/**
 * The path the add-on is told, from the same navigation as its route (the
 * leaf match's `fullPath`). A loader-backed navigation moves `location` before
 * the matches, so while one is pending the path comes from the committed leaf
 * match: the address it was resolved for, or else the leaf's own path
 * without the trailing slash an index route's match carries. Settled,
 * it is the address itself, also on a page nothing matches, whose leaf match
 * is an ancestor.
 */
export function addonPagePath(state: PagePathState): string {
  const leaf = state.status === "pending" ? state.matches.at(-1)?.pathname : undefined;
  if (leaf === undefined) return state.location.pathname;
  // The address the leaf was resolved for, as it was shown, while it still
  // is the leaf's (`/projects/` and `/projects` alike).
  const shown = state.resolvedLocation?.pathname;
  if (shown !== undefined && withoutTrailingSlash(shown) === withoutTrailingSlash(leaf)) {
    return shown;
  }
  return withoutTrailingSlash(leaf);
}

function withoutTrailingSlash(path: string): string {
  return path.replace(/(.)\/+$/, "$1");
}
