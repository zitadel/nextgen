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
  const undeclared = createRoute({ getParentRoute: () => authed, path: "undeclared" });
  return createRouter({
    routeTree: root.addChildren([
      authed.addChildren([overview, users.addChildren([usersIndex, user]), branding, undeclared]),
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

    // The spec's own route tree, not the console's registered one.
    await router.navigate({
      to: "/users/$userId" as never,
      params: { userId: "user_secret" } as never,
    });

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

    await router.navigate({ to: "/users" as never, search: { q: "ada" } as never });

    expect(send).toHaveBeenCalledTimes(1);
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
    await router.navigate({ to: "/branding" as never });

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
});
