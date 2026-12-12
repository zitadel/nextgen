import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { act, render, screen, waitFor } from "@testing-library/react";
import { Receipt } from "lucide-react";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { AddonPage } from "@/addon/contract";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { makeTestSession } from "@/test/session.fixture";
import { createAppRouter } from "../router";

const fetchSession = vi.fn();
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  return { ...actual, fetchSession: (...args: []) => fetchSession(...args) };
});

// Every page the add-on's root is told, in order.
const pages: AddonPage[] = [];
// Holds the second screen's load open, as a slow loader does.
let releaseSlow: () => void = () => {};

vi.mock("@/addon", () => ({
  addon: {
    Root: (page: AddonPage) => {
      pages.push(page);
      return null;
    },
    screens: [
      {
        path: "/settings/fast",
        nav: { label: "Fast", view: "settings", order: 2, icon: Receipt },
        load: async () => ({}),
        Screen: () => <h1>Fast</h1>,
      },
      {
        path: "/settings/slow",
        nav: { label: "Slow", view: "settings", order: 3, icon: Receipt },
        load: () =>
          new Promise<object>((resolve) => {
            releaseSlow = () => resolve({});
          }),
        Screen: () => <h1>Slow</h1>,
      },
    ],
  },
}));

beforeEach(() => {
  pages.length = 0;
  fetchSession.mockReset();
  fetchSession.mockResolvedValue(makeTestSession());
});

describe("the add-on's root", () => {
  it("is told the route and path of the same navigation while a screen loads", async () => {
    const router = createAppRouter({
      history: createMemoryHistory({ initialEntries: [scopedPath("/settings/fast")] }),
    });
    render(<RouterProvider router={router} />);
    await screen.findByRole("heading", { name: "Fast" });

    await act(async () => {
      router.history.push(scopedPath("/settings/slow"));
    });
    await waitFor(() => expect(router.state.location.pathname).toMatch(/\/settings\/slow$/));
    // The location has moved; the slow screen's load has not finished.
    expect(router.state.matches.at(-1)?.fullPath).not.toMatch(/\/settings\/slow$/);
    await act(async () => releaseSlow());
    await screen.findByRole("heading", { name: "Slow" });

    const routed = pages.filter((page) => page.route !== undefined);
    for (const page of routed) expect(page.path).toBe(page.route);
    expect(routed.at(-1)?.path).toMatch(/\/settings\/slow$/);
  });

  // An index screen's match carries a trailing slash, whether the address does
  // or not. The add-on keys a view by route and path, so the shown screen must
  // keep one path from first render until the next screen commits.
  it.each(["/users", "/users/"])(
    "keeps one path for the index screen at %s while the next screen loads",
    async (start) => {
      server.use(
        http.post("*/api/v1/projects/:project_id/users/query", () =>
          HttpResponse.json({ users: [] }),
        ),
      );
      const router = createAppRouter({
        history: createMemoryHistory({ initialEntries: [scopedPath(start)] }),
      });
      render(<RouterProvider router={router} />);
      await waitFor(() => expect(router.state.status).toBe("idle"));
      await waitFor(() => expect(pages.at(-1)?.route).toMatch(/\/users\/$/));
      // The address the router settled on for the start, slash or none.
      const shown = router.state.resolvedLocation?.pathname;

      await act(async () => {
        router.history.push(scopedPath("/settings/slow"));
      });
      await waitFor(() => expect(router.state.location.pathname).toMatch(/\/settings\/slow$/));
      expect(router.state.matches.at(-1)?.fullPath).toMatch(/\/users\/$/);
      await act(async () => releaseSlow());
      await screen.findByRole("heading", { name: "Slow" });

      const views = new Set(
        pages
          .filter((page) => page.route !== undefined)
          .map((page) => `${page.route} ${page.path}`),
      );
      expect([...views]).toEqual([`/users/ ${shown}`, "/settings/slow /settings/slow"]);
    },
  );

  it("is told the requested path on a page nothing matches", async () => {
    const router = createAppRouter({
      history: createMemoryHistory({ initialEntries: [scopedPath("/settings/nowhere")] }),
    });
    render(<RouterProvider router={router} />);
    await waitFor(() => expect(router.state.status).toBe("idle"));
    await waitFor(() => expect(pages.at(-1)?.path).toMatch(/\/settings\/nowhere$/));
  });
});
