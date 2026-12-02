import {
  Outlet,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { describe, expect, it, vi } from "vitest";

import { NOT_FOUND_PAGE, watchPageViews } from "./page-views";

/**
 * A tree of the console's shapes: a pathless layout, a list with a detail
 * beneath it, and a page that is neither.
 */
function makeRouter(entry: string) {
  const root = createRootRoute({ component: Outlet });
  const authed = createRoute({ getParentRoute: () => root, id: "_authed" });
  const overview = createRoute({ getParentRoute: () => authed, path: "/" });
  const users = createRoute({ getParentRoute: () => authed, path: "users" });
  const usersIndex = createRoute({
    getParentRoute: () => users,
    path: "/",
    validateSearch: (search: Record<string, unknown>) => ({
      q: typeof search.q === "string" ? search.q : undefined,
    }),
  });
  const user = createRoute({ getParentRoute: () => users, path: "$userId" });
  const branding = createRoute({ getParentRoute: () => authed, path: "branding" });
  return createRouter({
    routeTree: root.addChildren([
      authed.addChildren([overview, users.addChildren([usersIndex, user]), branding]),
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

  it("sends nothing when only the search changes", async () => {
    const { router, send } = await watched("/users");

    await router.navigate({ to: "/users", search: { q: "ada" } });

    expect(send).toHaveBeenCalledTimes(1);
  });

  it("reports an address no route matches as not found, never the address", async () => {
    const { send } = await watched("/nowhere/user_secret");

    expect(send).toHaveBeenCalledWith("viewed_page", { page: NOT_FOUND_PAGE });
  });

  it("stops when told to", async () => {
    const { router, send, stop } = await watched("/users");

    stop();
    await router.navigate({ to: "/branding" });

    expect(send).toHaveBeenCalledTimes(1);
  });
});
