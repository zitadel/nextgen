import type { AnyRouter } from "@tanstack/react-router";

import { type AnalyticsProperties, sendEvent } from "./send";

type PageView = { page: string; view?: "list" | "details"; tab?: string };

/** The tabs a screen keeps in its address (`staticData.tabs`). */
export type RouteTabs = {
  /** The search parameter that holds the open tab: `tab`. */
  param: string;
  /**
   * Every tab, as `tab` reports it, the one an address without the parameter
   * opens first. The address may spell one with hyphens (`identity-providers`).
   */
  values: readonly [string, ...string[]];
};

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
    /**
     * The tabs a screen keeps in its address, sent as `tab` with its page
     * views: opening another tab is a page view of its own. A screen whose
     * tabs live in component state declares none, and its tabs go unreported.
     */
    tabs?: RouteTabs;
  }
}

/**
 * Sends `viewed_page` for every page the console shows (Console ADR 0008):
 * once per resolved navigation that changed the path or the tab its route
 * declares (`staticData.tabs`), so a filter, a search or a page of results
 * sends nothing. It reads the router alone, so a new screen is covered once
 * its route declares its view.
 *
 * @returns Stops the reporting.
 */
export function watchPageViews(
  router: AnyRouter,
  send: (event: string, properties: AnalyticsProperties) => void = sendEvent,
): () => void {
  let tab: string | undefined;
  return router.subscribe("onResolved", ({ pathChanged }) => {
    const view = pageView(router);
    if (!pathChanged && view.tab === tab) return;
    tab = view.tab;
    send("viewed_page", view);
  });
}

/**
 * The page on screen, as its route's pattern without the deployment prefix:
 * `/users/$userId`, never the address, so it holds no id and no search
 * parameter. `view` is what the route declares (`staticData.view`), left out
 * for `none`; `tab` is one of the tabs it declares. An address no route
 * matches in full is `not_found`.
 */
export function pageView(router: AnyRouter): PageView {
  const match = router.state.matches.at(-1);
  // The router matches as much of an address as it can and shows "not found"
  // for the rest, so `/users/u1/typo` still ends in the user's route. A
  // resource its screen could not find matches in full and keeps its pattern.
  if (!match || depth(match.pathname) !== depth(router.state.location.pathname)) {
    return { page: "not_found" };
  }
  const page = withoutTrailingSlash(match.fullPath);
  const { view, tabs } = router.routesById[match.routeId]?.options.staticData ?? {};
  return {
    page,
    ...(view === "list" || view === "details" ? { view } : {}),
    ...(tabs ? { tab: openTab(tabs, match.search) } : {}),
  };
}

/**
 * The open tab, always one the route declares: whatever else the address
 * holds under the parameter is reported as the first tab, which is what the
 * screen then shows, so no text of the address's own is ever sent.
 */
function openTab(tabs: RouteTabs, search: object | undefined): string {
  const value = (search as Record<string, unknown> | undefined)?.[tabs.param];
  const named = typeof value === "string" ? value.replaceAll("-", "_") : undefined;
  return tabs.values.find((tab) => tab === named) ?? tabs.values[0];
}

/** How many segments a path has, whatever they hold. */
function depth(path: string): number {
  return path.split("/").filter(Boolean).length;
}

function withoutTrailingSlash(path: string): string {
  return path.length > 1 && path.endsWith("/") ? path.slice(0, -1) : path;
}
