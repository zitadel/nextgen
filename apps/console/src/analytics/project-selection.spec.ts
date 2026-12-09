import {
  Outlet,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { afterEach, describe, expect, it, vi } from "vitest";

import { PROJECT_SCOPE_PARAM } from "@/features/projects/project-scope";
import * as runtime from "@/runtime/runtime";

import { PROJECT_PARAM, watchProjectSelection } from "./project-selection";

/** The signed-in layout, which keeps `?project=`, with a sign-in page beside it. */
function makeRouter(entry: string) {
  const root = createRootRoute({ component: Outlet });
  const login = createRoute({ getParentRoute: () => root, path: "login" });
  const authed = createRoute({
    getParentRoute: () => root,
    id: "_authed",
    validateSearch: (search: Record<string, unknown>) => ({
      project: typeof search.project === "string" ? search.project : undefined,
    }),
  });
  const projects = createRoute({ getParentRoute: () => authed, path: "projects" });
  const users = createRoute({ getParentRoute: () => authed, path: "users" });
  const user = createRoute({ getParentRoute: () => authed, path: "users/$userId" });
  return createRouter({
    routeTree: root.addChildren([login, authed.addChildren([projects, users, user])]),
    basepath: "/console",
    history: createMemoryHistory({ initialEntries: [`/console${entry}`] }),
  });
}

async function watched(entry: string) {
  const router = makeRouter(entry);
  const send = vi.fn();
  const stop = watchProjectSelection(router, send);
  await router.load();
  return { router, send, stop };
}

afterEach(() => {
  vi.restoreAllMocks();
});

/** Console ADR 0008: `selected_project`, read off the router. */
describe("watchProjectSelection", () => {
  it("reads the parameter the signed-in layout keeps the selection in", () => {
    expect(PROJECT_PARAM).toBe(PROJECT_SCOPE_PARAM);
  });

  it("sends nothing for the project a page was opened with", async () => {
    const { send } = await watched("/users?project=proj_secret");

    expect(send).not.toHaveBeenCalled();
  });

  it("reports a project chosen where none was selected, by the page it was chosen on", async () => {
    const { router, send } = await watched("/projects");

    await router.navigate({ to: "/users", search: { project: "proj_secret" } });

    expect(send).toHaveBeenCalledExactlyOnceWith("selected_project", { page: "/projects" });
  });

  it("reports a switch from one project to another, without either id", async () => {
    const { router, send } = await watched("/users/user_1?project=proj_secret");

    await router.navigate({ to: "/users", search: { project: "proj_other" } });

    expect(send).toHaveBeenCalledExactlyOnceWith("selected_project", { page: "/users/$userId" });
    expect(JSON.stringify(send.mock.calls)).not.toMatch(/proj_|user_1/);
  });

  it("sends nothing while the project stays the same", async () => {
    const { router, send } = await watched("/users?project=proj_secret");

    await router.navigate({ to: "/projects", search: { project: "proj_secret" } });

    expect(send).not.toHaveBeenCalled();
  });

  it("sends nothing when the selection is dropped", async () => {
    const { router, send } = await watched("/users?project=proj_secret");

    await router.navigate({ to: "/projects" });

    expect(send).not.toHaveBeenCalled();
  });

  it("does not count going up to the platform project as a choice", async () => {
    vi.spyOn(runtime, "getPlatformProjectId").mockReturnValue("proj_platform");
    const { router, send } = await watched("/users?project=proj_secret");

    await router.navigate({ to: "/projects", search: { project: "proj_platform" } });
    expect(send).not.toHaveBeenCalled();

    await router.navigate({ to: "/users", search: { project: "proj_secret" } });
    expect(send).toHaveBeenCalledExactlyOnceWith("selected_project", { page: "/projects" });
  });

  it("does not count the project the page after signing in opens with", async () => {
    const { router, send } = await watched("/login");

    await router.navigate({ to: "/users", search: { project: "proj_secret" } });

    expect(send).not.toHaveBeenCalled();
  });

  it("stops when told to", async () => {
    const { router, send, stop } = await watched("/projects");

    stop();
    await router.navigate({ to: "/users", search: { project: "proj_secret" } });

    expect(send).not.toHaveBeenCalled();
  });
});
