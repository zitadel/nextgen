import {
  Outlet,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { describe, expect, it, vi } from "vitest";

import { watchActions } from "./actions";

async function watched(entry: string) {
  const root = createRootRoute({ component: Outlet });
  const users = createRoute({
    getParentRoute: () => root,
    path: "users",
    staticData: { view: "list" },
  });
  const user = createRoute({
    getParentRoute: () => root,
    path: "users/$userId",
    staticData: { view: "details" },
  });
  const branding = createRoute({
    getParentRoute: () => root,
    path: "branding",
    staticData: { view: "none" },
  });
  const router = createRouter({
    routeTree: root.addChildren([users, user, branding]),
    basepath: "/console",
    history: createMemoryHistory({ initialEntries: [`/console${entry}`] }),
  });
  await router.load();

  const send = vi.fn();
  const listeners = new Set<(operation: string) => void>();
  const stop = watchActions(router, send, (listener) => {
    listeners.add(listener);
    return () => listeners.delete(listener);
  });
  /** The API answered `operation` with success. */
  const answer = (operation: string) => {
    for (const listener of listeners) listener(operation);
  };
  return { send, stop, answer };
}

/** Console ADR 0008: one generic `completed_action`, read off the API client. */
describe("watchActions", () => {
  it("reports a change the server confirmed by its operation and the page it was made on", async () => {
    const { send, answer } = await watched("/users");

    answer("createUser");

    expect(send).toHaveBeenCalledExactlyOnceWith("completed_action", {
      operation: "createUser",
      page: "/users",
      view: "list",
    });
  });

  it("names a detail page by its pattern, never its id", async () => {
    const { send, answer } = await watched("/users/user_secret");

    answer("deleteUser");

    expect(send).toHaveBeenCalledExactlyOnceWith("completed_action", {
      operation: "deleteUser",
      page: "/users/$userId",
      view: "details",
    });
  });

  it("leaves the view out on a page that is neither a list nor a detail", async () => {
    const { send, answer } = await watched("/branding");

    answer("updateProject");

    expect(send).toHaveBeenCalledExactlyOnceWith("completed_action", {
      operation: "updateProject",
      page: "/branding",
    });
  });

  it.each(["getUser", "listDeployments", "queryUsers", "lookupInvitation", "search"])(
    "sends nothing for %s, which only reads",
    async (operation) => {
      const { send, answer } = await watched("/users");

      answer(operation);

      expect(send).not.toHaveBeenCalled();
    },
  );

  it("sends nothing for a name the API does not have", async () => {
    const { send, answer } = await watched("/users");

    answer("user_secret");

    expect(send).not.toHaveBeenCalled();
  });

  it("stops when told to", async () => {
    const { send, stop, answer } = await watched("/users");

    stop();
    answer("createUser");

    expect(send).not.toHaveBeenCalled();
  });
});
