import {
  Outlet,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { describe, expect, it, vi } from "vitest";

import { createAppRouter } from "@/router";

import { watchPageViews } from "./page-views";

/**
 * A tree of the console's shapes: a pathless layout, a list with a detail
 * beneath it, a page that is neither, and a route that declares nothing.
 */
function makeRouter(entry: string) {
  const root = createRootRoute({ component: Outlet });
  const authed = createRoute({ getParentRoute: () => root, id: "_authed" });
  const overview = createRoute({
    getParentRoute: () => authed,
    path: "/",
    staticData: { view: "none" },
  });
  const users = createRoute({ getParentRoute: () => authed, path: "users" });
  const usersIndex = createRoute({
    getParentRoute: () => users,
    path: "/",
    staticData: { view: "list" },
    validateSearch: (search: Record<string, unknown>) => ({
      q: typeof search.q === "string" ? search.q : undefined,
    }),
  });
  const user = createRoute({
    getParentRoute: () => users,
    path: "$userId",
    staticData: { view: "details" },
  });
  const branding = createRoute({
    getParentRoute: () => authed,
    path: "branding",
    staticData: { view: "none" },
  });
  const authentication = createRoute({
    getParentRoute: () => authed,
    path: "authentication",
    staticData: {
      view: "none",
      tabs: { param: "tab", values: ["sign_in_methods", "identity_providers"] },
    },
    validateSearch: (search: Record<string, unknown>) => ({
      tab: typeof search.tab === "string" ? search.tab : undefined,
      q: typeof search.q === "string" ? search.q : undefined,
    }),
  });
  const undeclared = createRoute({ getParentRoute: () => authed, path: "undeclared" });
  return createRouter({
    routeTree: root.addChildren([
      authed.addChildren([
        overview,
        users.addChildren([usersIndex, user]),
        branding,
        authentication,
        undeclared,
      ]),
    ]),
    basepath: "/console",
    history: createMemoryHistory({ initialEntries: [`/console${entry}`] }),
  });
}

async function watched(entry: string) {
  const router = makeRouter(entry);
  const send = vi.fn();
  const stop = watchPageViews(router, send);
  await router.load();
  return { router, send, stop };
}

/** Console ADR 0008: one generic `viewed_page`, read off the router. */
describe("watchPageViews", () => {
  it("reports the first page by its route's pattern, without the deployment prefix", async () => {
    const { send } = await watched("/users");

    expect(send).toHaveBeenCalledTimes(1);
    expect(send).toHaveBeenCalledWith("viewed_page", { page: "/users", view: "list" });
  });

  it("reports a detail page without its id", async () => {
    const { router, send } = await watched("/users");

    await router.navigate({ to: "/users/$userId", params: { userId: "user_secret" } });

    expect(send).toHaveBeenLastCalledWith("viewed_page", {
      page: "/users/$userId",
      view: "details",
    });
    expect(JSON.stringify(send.mock.calls)).not.toContain("user_secret");
  });

  it("gives a page that is neither a list nor a detail no view", async () => {
    const { router, send } = await watched("/branding");
    expect(send).toHaveBeenLastCalledWith("viewed_page", { page: "/branding" });

    await router.navigate({ to: "/" });
    expect(send).toHaveBeenLastCalledWith("viewed_page", { page: "/" });
  });

  it("still reports a page whose route declares no view, without one", async () => {
    const { send } = await watched("/undeclared");

    expect(send).toHaveBeenCalledExactlyOnceWith("viewed_page", { page: "/undeclared" });
  });

  it("sends nothing when only the search changes", async () => {
    const { router, send } = await watched("/users");

    await router.navigate({ to: "/users", search: { q: "ada" } });

    expect(send).toHaveBeenCalledTimes(1);
  });

  it("reports the tab a page opens with when its address names none", async () => {
    const { send } = await watched("/authentication");

    expect(send).toHaveBeenCalledExactlyOnceWith("viewed_page", {
      page: "/authentication",
      tab: "sign_in_methods",
    });
  });

  it("reports the tab the address names, in the catalog's spelling", async () => {
    const { send } = await watched("/authentication?tab=identity-providers");

    expect(send).toHaveBeenCalledExactlyOnceWith("viewed_page", {
      page: "/authentication",
      tab: "identity_providers",
    });
  });

  it("reports another page view when the tab changes", async () => {
    const { router, send } = await watched("/authentication");

    await router.navigate({ to: "/authentication", search: { tab: "identity-providers" } });

    expect(send).toHaveBeenCalledTimes(2);
    expect(send).toHaveBeenLastCalledWith("viewed_page", {
      page: "/authentication",
      tab: "identity_providers",
    });
  });

  it("sends nothing when a tabbed page's search changes but its tab does not", async () => {
    const { router, send } = await watched("/authentication?tab=identity-providers");

    await router.navigate({
      to: "/authentication",
      // Typed by the console's own routes, whose Authentication has no `q`.
      search: { tab: "identity-providers", q: "okta" } as never,
    });

    expect(send).toHaveBeenCalledTimes(1);
  });

  it("never sends a tab its route does not declare", async () => {
    const { send } = await watched("/authentication?tab=user_secret");

    expect(send).toHaveBeenCalledExactlyOnceWith("viewed_page", {
      page: "/authentication",
      tab: "sign_in_methods",
    });
  });

  it("forgets the last page's tab, so the same tab on the next page is not a change", async () => {
    const { router, send } = await watched("/authentication");

    await router.navigate({ to: "/users" });
    await router.navigate({ to: "/authentication" });

    expect(send).toHaveBeenCalledTimes(3);
  });

  it.each(["/nowhere/user_secret", "/users/user_secret/typo", "/branding/typo"])(
    "reports %s, which no route matches in full, as not found",
    async (entry) => {
      const { send } = await watched(entry);

      expect(send).toHaveBeenCalledExactlyOnceWith("viewed_page", { page: "not_found" });
    },
  );

  it("stops when told to", async () => {
    const { router, send, stop } = await watched("/users");

    stop();
    await router.navigate({ to: "/branding" });

    expect(send).toHaveBeenCalledTimes(1);
  });
});

describe("the console's routes", () => {
  it("each declare the view their page views carry", () => {
    const router = createAppRouter({ history: createMemoryHistory() });
    const screens = Object.values(router.routesById).filter(
      (route) => route.id !== "__root__" && !route.children,
    );
    const undeclared = screens
      .filter((route) => !["list", "details", "none"].includes(route.options.staticData?.view))
      .map((route) => route.id);

    expect(screens.length).toBeGreaterThan(0);
    expect(undeclared).toEqual([]);
  });

  it("each keep the tabs they declare in a search parameter they validate", () => {
    const router = createAppRouter({ history: createMemoryHistory() });
    const tabbed = Object.values(router.routesById).filter(
      (route) => route.options.staticData?.tabs,
    );
    const lost = tabbed.flatMap((route) => {
      const { param, values } = route.options.staticData.tabs;
      const validate = route.options.validateSearch as (search: object) => Record<string, unknown>;
      // The last tab is never the default, so its value has to survive.
      const last = values.at(-1);
      const kept = [last, last.replaceAll("_", "-")].some(
        (value) => validate({ [param]: value })[param] === value,
      );
      return kept ? [] : [route.id];
    });

    expect(tabbed.length).toBeGreaterThan(0);
    expect(lost).toEqual([]);
  });
});
