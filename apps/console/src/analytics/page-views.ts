import type { AnyRouter } from "@tanstack/react-router";

import { type AnalyticsProperties, sendEvent } from "./send";

type PageView = { page: string; view?: "list" | "details" };

declare module "@tanstack/react-router" {
  interface StaticDataRouteOption {
    /**
     * The kind of page a screen is, sent as `view` with its page views: a
     * `list` of resources, the `details` of one, or `none` of the two. Not
     * `nav.view`, the sidebar an entry sits in. Every screen declares it,
     * which `page-views.spec.ts` holds the routes to: required here, it
     * would be asked of the layouts and the root as well.
     */
    view?: "list" | "details" | "none";
  }
}

/**
 * Sends `viewed_page` for every page the console shows (Console ADR 0008):
 * once per resolved navigation that changed the path, so a filter, a search or
 * a page of results sends nothing. It reads the router alone, so a new screen
 * is covered once its route declares its view.
 *
 * @returns Stops the reporting.
 */
export function watchPageViews(
  router: AnyRouter,
  send: (event: string, properties: AnalyticsProperties) => void = sendEvent,
): () => void {
  return router.subscribe("onResolved", ({ pathChanged }) => {
    if (!pathChanged) return;
    send("viewed_page", pageView(router));
  });
}

/**
 * The page on screen, as its route's pattern without the deployment prefix:
 * `/users/$userId`, never the address, so it holds no id and no search
 * parameter. `view` is what the route declares (`staticData.view`), left out
 * for `none`. An address no route matches in full is `not_found`.
 */
function pageView(router: AnyRouter): PageView {
  const match = router.state.matches.at(-1);
  // The router matches as much of an address as it can and shows "not found"
  // for the rest, so `/users/u1/typo` still ends in the user's route. A
  // resource its screen could not find matches in full and keeps its pattern.
  if (!match || depth(match.pathname) !== depth(router.state.location.pathname)) {
    return { page: "not_found" };
  }
  const page = withoutTrailingSlash(match.fullPath);
  const view = router.routesById[match.routeId]?.options.staticData?.view;
  return view === "list" || view === "details" ? { page, view } : { page };
}

/** How many segments a path has, whatever they hold. */
function depth(path: string): number {
  return path.split("/").filter(Boolean).length;
}

function withoutTrailingSlash(path: string): string {
  return path.length > 1 && path.endsWith("/") ? path.slice(0, -1) : path;
}
