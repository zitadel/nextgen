/** The router state {@link addonPagePath} reads. */
export interface PagePathState {
  status: "pending" | "idle";
  location: { pathname: string };
  matches: readonly { pathname: string }[];
}

/**
 * The path the add-on is told, from the same navigation as its route (the
 * leaf match's `fullPath`). A loader-backed navigation moves `location` before
 * the matches, so while one is pending the path comes from the committed leaf
 * match, without the trailing slash an index route's match carries. Settled,
 * it is the address itself, also on a page nothing matches, whose leaf match
 * is an ancestor.
 */
export function addonPagePath(state: PagePathState): string {
  const leaf = state.status === "pending" ? state.matches.at(-1)?.pathname : undefined;
  return leaf === undefined ? state.location.pathname : leaf.replace(/(.)\/+$/, "$1");
}
