import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { _setRuntimeForTesting } from "@/runtime/runtime";
import { server } from "@/test/msw";
import { expectPinnedMenu } from "@/test/pinned-menu";
import { createAppRouter } from "../../../router";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

// `GET /users/me/projects`: the projects the signed-in person can act on, read
// with the session cookie (#1237). Not `POST /projects/query`, which the server
// pins to the calling credential's one home project.
const PROJECTS_URL = "http://localhost/api/v1/platform/me/projects";

/** A project as `GET /users/me/projects` lists it. */
function listed(id: string, name: string) {
  return { id, name, created_at: "2026-07-08T09:00:00Z", updated_at: "2026-07-08T09:00:00Z" };
}

/** The same locale-derived string the screen renders, rather than one locale's output. */
function expectedDate(value: string): string {
  return new Date(value).toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

async function renderProjects(path = "/projects") {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [path] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

describe("projects screen", () => {
  it("renders the heading and a project row", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            {
              id: "proj_1",
              name: "River",
              created_at: "2026-07-08T09:00:00Z",
              updated_at: "2026-07-08T09:00:00Z",
            },
          ],
        }),
      ),
    );
    await renderProjects();

    expect(await screen.findByRole("heading", { name: "Projects" })).toBeInTheDocument();
    const table = within(await screen.findByRole("table"));
    expect(table.getByRole("link", { name: "River" })).toBeInTheDocument();
    expect(table.getByText(expectedDate("2026-07-08T09:00:00Z"))).toBeInTheDocument();
    expectPinnedMenu(
      table.getByRole("columnheader", { name: "Actions" }),
      table.getByRole("button", { name: "Actions for River" }),
    );
  });

  it("hands over setup against this console's own server", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            {
              id: "proj_1",
              name: "River",
              created_at: "2026-07-08T09:00:00Z",
              updated_at: "2026-07-08T09:00:00Z",
            },
          ],
        }),
      ),
    );
    await renderProjects();

    // A project is created from the app it connects, so `New project` opens
    // a drawer with the command rather than a form.
    await userEvent.click(await screen.findByRole("button", { name: "New project" }));
    const drawer = within(await screen.findByRole("dialog", { name: "New project" }));
    // The specs' API base is http://localhost/api, so that is the server the
    // command names, not the CLI's hosted default.
    expect(
      drawer.getByText("npx @zitadel/cli@latest setup --server http://localhost"),
    ).toBeInTheDocument();
    expect(drawer.getByRole("button", { name: "Copy the setup command" })).toBeInTheDocument();
  });

  it("is the home, a list like any other, with how projects work behind New project", async () => {
    server.use(
      http.get(PROJECTS_URL, () => HttpResponse.json({ projects: [listed("proj_1", "River")] })),
    );
    await renderProjects();

    await screen.findByRole("link", { name: "River" });
    // The home heads the account's list in the sidebar, behind the logo too.
    const nav = within(screen.getByRole("navigation", { name: "Account" }));
    expect(nav.getByRole("link", { name: "Projects" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("link", { name: "Home" })).toHaveAttribute(
      "href",
      expect.stringMatching(/^\/projects\b/),
    );

    // The guide is with the command, not under a list that can run to pages.
    const GUIDE = { name: "From your app’s folder to production" };
    expect(screen.queryByRole("region", GUIDE)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "New project" }));
    const guide = within(await screen.findByRole("region", GUIDE));
    expect(
      guide.getAllByRole("listitem").map((item) => within(item).getByRole("heading").textContent),
    ).toEqual(["Set up", "Build locally", "Deploy", "Add environments", "OperateYou are here"]);
  });

  it("tells projects of one name apart by their host and id", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            // The local machine tells no project apart, so it shows no host.
            {
              ...listed("proj_1", "maxtest1"),
              origins: [{ pattern: "http://localhost:3000", kind: "primary" }],
            },
            // A preview pattern names no host; the primary origin does.
            {
              ...listed("proj_2", "maxtest1"),
              origins: [
                { pattern: "https://*.preview.example.com", kind: "preview" },
                { pattern: "https://shop.example.com", kind: "primary" },
              ],
            },
          ],
        }),
      ),
    );
    await renderProjects();

    const table = within(await screen.findByRole("table"));
    // Below the header row; two of one name keep their places by id.
    const [first, second] = table.getAllByRole("row").slice(1) as [HTMLElement, HTMLElement];
    expect(within(first).getByText("proj_1")).toBeInTheDocument();
    expect(within(first).queryByText(/localhost/)).not.toBeInTheDocument();
    expect(within(second).getByText("proj_2")).toBeInTheDocument();
    expect(within(second).getByText("shop.example.com")).toBeInTheDocument();
    expect(table.getAllByRole("button", { name: "Copy the ID of maxtest1" })).toHaveLength(2);
  });

  it("shows where each project's data is kept when the server offers residencies", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            { ...listed("proj_1", "River"), residency: "us" },
            { ...listed("proj_2", "Delta"), residency: "eu" },
          ],
        }),
      ),
    );
    await renderProjects();

    const table = within(await screen.findByRole("table"));
    expect(table.getByRole("columnheader", { name: "Residency" })).toBeInTheDocument();
    const [first, second] = table.getAllByRole("row").slice(1) as [HTMLElement, HTMLElement];
    expect(within(first).getByText("US")).toBeInTheDocument();
    expect(within(second).getByText("EU")).toBeInTheDocument();
  });

  // The same words as the choice at creation and the project's header.
  it("names a residency as the server names it", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({ projects: [{ ...listed("proj_1", "River"), residency: "us" }] }),
      ),
      http.get("*/api/v1/platform/residencies", () =>
        HttpResponse.json({
          residencies: [{ id: "us", name: "United States", jurisdiction: "US" }],
          required: true,
        }),
      ),
    );
    await renderProjects();

    const table = within(await screen.findByRole("table"));
    expect(await table.findByText("United States")).toBeInTheDocument();
  });

  it("has no residency column on a server without residencies", async () => {
    server.use(
      http.get(PROJECTS_URL, () => HttpResponse.json({ projects: [listed("proj_1", "River")] })),
    );
    await renderProjects();

    const table = within(await screen.findByRole("table"));
    expect(table.queryByRole("columnheader", { name: "Residency" })).not.toBeInTheDocument();
  });

  it("holds the root rather than the project it was opened from, and singles out no row", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({ projects: [listed("proj_1", "River"), listed("proj_2", "Delta")] }),
      ),
    );
    await renderProjects("/projects?project=proj_2");

    const table = within(await screen.findByRole("table"));
    await table.findByRole("link", { name: "Delta" });
    // Projects is the root's: it holds the root, not the project it was
    // opened from, and the pill names the root (D44). The list is every
    // project's, so no row is singled out.
    const pill = screen.getByRole("button", { name: /^Switch project/ });
    await waitFor(() => expect(pill).toHaveTextContent("All projects"));
    expect(pill).not.toHaveTextContent("Delta");
    expect(table.queryByText("Current")).not.toBeInTheDocument();
  });

  it("asks the server for the newest project first and keeps its order", async () => {
    // One page, and by name it would read alpha, zeta: the screen sorts
    // nothing itself, whatever the list's length (D28).
    const orders: (string | null)[] = [];
    server.use(
      http.get(PROJECTS_URL, ({ request }) => {
        const params = new URL(request.url).searchParams;
        // The landing reads this one page once, for the guard, the switcher and the list.
        if (params.has("limit")) orders.push(params.get("order"));
        return HttpResponse.json({
          projects: [listed("proj_2", "zeta"), listed("proj_1", "alpha")],
        });
      }),
    );
    await renderProjects();

    const table = within(await screen.findByRole("table"));
    await table.findByRole("link", { name: "zeta" });
    expect(table.getAllByRole("link").map((link) => link.textContent)).toEqual(["zeta", "alpha"]);
    expect(orders).toEqual(["desc"]);
  });

  it("loads more in the order the list began in", async () => {
    // A page token continues the order it was issued under; the server
    // refuses it under another.
    const reads: URLSearchParams[] = [];
    server.use(
      http.get(PROJECTS_URL, ({ request }) => {
        const params = new URL(request.url).searchParams;
        // The screen's own pages; the landing's shared read keeps the platform in.
        if (params.get("exclude_platform") === "true") reads.push(params);
        return params.get("page_token") === null
          ? HttpResponse.json({
              projects: [listed("proj_3", "newest"), listed("proj_2", "newer")],
              next_page_token: "page-2",
            })
          : HttpResponse.json({ projects: [listed("proj_1", "oldest")] });
      }),
    );
    await renderProjects();
    await userEvent.click(await screen.findByRole("button", { name: "Load more" }));

    const table = within(screen.getByRole("table"));
    await table.findByRole("link", { name: "oldest" });
    expect(table.getAllByRole("link").map((link) => link.textContent)).toEqual([
      "newest",
      "newer",
      "oldest",
    ]);
    expect(reads.map((params) => [params.get("page_token"), params.get("order")])).toEqual([
      [null, "desc"],
      ["page-2", "desc"],
    ]);
  });

  it("lists a project somebody else granted access to", async () => {
    // The person owns nothing here: the row exists only because the query
    // answers with grants rather than with the console's own project.
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            {
              id: "proj_theirs",
              name: "Granted to me",
              created_at: "2026-07-08T09:00:00Z",
              updated_at: "2026-07-08T09:00:00Z",
            },
          ],
        }),
      ),
    );
    await renderProjects();

    const table = within(await screen.findByRole("table"));
    // A row opens the project — selects it and lands on its first screen —
    // rather than a detail page, as the switcher's rows do.
    expect(table.getByRole("link", { name: "Granted to me" })).toHaveAttribute(
      "href",
      "/?project=proj_theirs",
    );
  });

  it("never asks the scope-pinned project query", async () => {
    let pinned = 0;
    server.use(
      http.post("http://localhost/api/v1/projects/query", () => {
        pinned += 1;
        return HttpResponse.json({ projects: [] });
      }),
      http.get(PROJECTS_URL, () => HttpResponse.json({ projects: [] })),
    );
    await renderProjects();

    await screen.findByRole("region", { name: "Create your first project" });
    expect(pinned).toBe(0);
  });

  it("offers the project's settings from the row menu", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            {
              id: "proj_1",
              name: "River",
              created_at: "2026-07-08T09:00:00Z",
              updated_at: "2026-07-08T09:00:00Z",
            },
          ],
        }),
      ),
    );
    await renderProjects();

    await userEvent.click(await screen.findByRole("button", { name: "Actions for River" }));
    const item = await screen.findByRole("menuitem", { name: "View project" });
    expect(item).toHaveAttribute("href", "/project?project=proj_1");
  });

  it("sends a row back to the screen the guard sent here", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            {
              id: "proj_1",
              name: "River",
              created_at: "2026-07-08T09:00:00Z",
              updated_at: "2026-07-08T09:00:00Z",
            },
            {
              id: "proj_2",
              name: "Delta",
              created_at: "2026-07-08T09:00:00Z",
              updated_at: "2026-07-08T09:00:00Z",
            },
          ],
        }),
      ),
    );
    await renderProjects(`/projects?next=${encodeURIComponent("/teams?status=deactivated")}`);

    // On the way to Teams, the page is named for it (D22) and asks for the
    // project alone (D31).
    expect(await screen.findByRole("heading", { name: "Continue to Teams" })).toBeInTheDocument();
    expect(screen.getByText("Choose a project to continue.")).toBeInTheDocument();
    // The guide stays out of the way of the choice being asked for.
    expect(
      screen.queryByRole("region", { name: "From your app’s folder to production" }),
    ).not.toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "Delta" })).toHaveAttribute(
      "href",
      "/teams?status=deactivated&project=proj_2",
    );
  });

  it("ignores a next that leaves the console", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            {
              id: "proj_1",
              name: "River",
              created_at: "2026-07-08T09:00:00Z",
              updated_at: "2026-07-08T09:00:00Z",
            },
            {
              id: "proj_2",
              name: "Delta",
              created_at: "2026-07-08T09:00:00Z",
              updated_at: "2026-07-08T09:00:00Z",
            },
          ],
        }),
      ),
    );
    await renderProjects(`/projects?next=${encodeURIComponent("//evil.example/x")}`);

    expect(await screen.findByRole("link", { name: "Delta" })).toHaveAttribute(
      "href",
      "/?project=proj_2",
    );
  });

  it("is the way to a first project while there are none", async () => {
    server.use(http.get(PROJECTS_URL, () => HttpResponse.json({ projects: [] })));
    await renderProjects();

    const card = within(await screen.findByRole("region", { name: "Create your first project" }));
    expect(
      card.getByText("npx @zitadel/cli@latest setup --server http://localhost"),
    ).toBeInTheDocument();
    expect(card.getByRole("button", { name: "Copy the setup command" })).toBeInTheDocument();
    expect(
      screen.getByRole("region", { name: "From your app’s folder to production" }),
    ).toBeInTheDocument();
    // Nothing to list, to search or to add to: the command is the page.
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(screen.queryByRole("searchbox", { name: "Search projects" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "New project" })).not.toBeInTheDocument();
  });

  it("appends the next page and drops the button when the list is complete", async () => {
    // Keyed on the cursor rather than on call order: the shell's project pill
    // reads the same endpoint, so "the first call" is not reliably the loader's.
    const cursors: string[] = [];
    server.use(
      http.get(PROJECTS_URL, ({ request }) => {
        const cursor = new URL(request.url).searchParams.get("page_token");
        if (cursor === null) {
          return HttpResponse.json({
            projects: [
              {
                id: "proj_1",
                name: "River",
                created_at: "2026-07-08T09:00:00Z",
                updated_at: "2026-07-08T09:00:00Z",
              },
            ],
            next_page_token: "page-2",
          });
        }
        cursors.push(cursor);
        return HttpResponse.json({
          projects: [
            {
              id: "proj_2",
              name: "Delta",
              created_at: "2026-07-09T09:00:00Z",
              updated_at: "2026-07-09T09:00:00Z",
            },
          ],
        });
      }),
    );
    await renderProjects();

    const loadMore = await screen.findByRole("button", { name: "Load more" });
    await userEvent.click(loadMore);

    expect(await screen.findByRole("link", { name: "Delta" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "River" })).toBeInTheDocument();
    // The cursor rides as a query parameter now that the read is a GET.
    expect(cursors).toEqual(["page-2"]);
    // Absent rather than disabled: its absence is how the screen says the list
    // is complete (design decisions log D5 — no total count to show instead).
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  it("offers the search however few projects there are", async () => {
    server.use(
      http.get(PROJECTS_URL, () => HttpResponse.json({ projects: [listed("proj_1", "River")] })),
    );
    await renderProjects();

    expect(await screen.findByRole("link", { name: "River" })).toBeInTheDocument();
    expect(screen.getByRole("searchbox", { name: "Search projects" })).toBeInTheDocument();
  });

  it("searches every project on the server once the list runs past one page", async () => {
    const searched: URLSearchParams[] = [];
    server.use(
      http.get(PROJECTS_URL, ({ request }) => {
        const params = new URL(request.url).searchParams;
        if (!params.has("name_contains")) {
          return HttpResponse.json({
            projects: [listed("proj_1", "River"), listed("proj_2", "Delta")],
            next_page_token: "page-2",
          });
        }
        searched.push(params);
        // Past the loaded rows: only the server can find it.
        return HttpResponse.json({ projects: [listed("proj_9", "Zephyr")] });
      }),
    );
    const router = await renderProjects();

    await userEvent.type(await screen.findByRole("searchbox", { name: "Search projects" }), "zep");

    expect(await screen.findByRole("link", { name: "Zephyr" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "River" })).not.toBeInTheDocument();
    // One read per pause in typing, at the screen's page size.
    expect(searched.map((params) => [params.get("name_contains"), params.get("limit")])).toEqual([
      ["zep", "25"],
    ]);
    // The search is in the URL, and the screen's own navigation leaves the
    // field as it was typed.
    await waitFor(() => expect(router.state.resolvedLocation?.search).toMatchObject({ q: "zep" }));
    expect(screen.getByRole("searchbox", { name: "Search projects" })).toHaveValue("zep");
  });

  it("keeps the search field mounted and focused through a slow search", async () => {
    server.use(
      http.get(PROJECTS_URL, async ({ request }) => {
        if (!new URL(request.url).searchParams.has("name_contains")) {
          return HttpResponse.json({ projects: [listed("proj_1", "River")] });
        }
        // Past the router's pending delay, which a fast response never reaches.
        await delay(1600);
        return HttpResponse.json({ projects: [listed("proj_9", "Zephyr")] });
      }),
    );
    await renderProjects();
    const field = await screen.findByRole("searchbox", { name: "Search projects" });

    await userEvent.type(field, "zep");
    // The rows of the last list stand, marked busy, until the search answers.
    await waitFor(() =>
      expect(screen.getByRole("table").closest("[aria-busy]")).toHaveAttribute("aria-busy", "true"),
    );
    await act(() => new Promise((resolve) => setTimeout(resolve, 1200)));

    // The same element, still focused: the screen was not swapped for a pending one.
    expect(screen.getByRole("searchbox", { name: "Search projects" })).toBe(field);
    expect(field).toHaveFocus();
    expect(screen.getByRole("link", { name: "River" })).toBeInTheDocument();

    expect(
      await screen.findByRole("link", { name: "Zephyr" }, { timeout: 3000 }),
    ).toBeInTheDocument();
    expect(screen.getByRole("searchbox", { name: "Search projects" })).toBe(field);
    expect(field).toHaveFocus();
  });

  it("keeps the field while a cleared search reloads the list", async () => {
    // A short list opened on a search: clearing it drops `?q=`, and the field
    // stays rather than leaving with it.
    server.use(
      http.get(PROJECTS_URL, () => HttpResponse.json({ projects: [listed("proj_1", "River")] })),
    );
    const router = await renderProjects("/projects?q=riv");

    const field = await screen.findByRole("searchbox", { name: "Search projects" });
    await userEvent.clear(field);

    await waitFor(() => expect(router.state.resolvedLocation?.search.q).toBeUndefined());
    expect(screen.getByRole("searchbox", { name: "Search projects" })).toHaveValue("");
    expect(screen.getByRole("link", { name: "River" })).toBeInTheDocument();
  });

  it("keeps the search when loading more", async () => {
    const reads: URLSearchParams[] = [];
    server.use(
      http.get(PROJECTS_URL, ({ request }) => {
        const params = new URL(request.url).searchParams;
        reads.push(params);
        if (params.get("page_token") === "zep-2") {
          return HttpResponse.json({ projects: [listed("proj_10", "Zephyr Two")] });
        }
        return HttpResponse.json({
          projects: [listed("proj_9", "Zephyr")],
          next_page_token: "zep-2",
        });
      }),
    );
    await renderProjects("/projects?q=zep");

    expect(await screen.findByRole("searchbox", { name: "Search projects" })).toHaveValue("zep");
    await userEvent.click(await screen.findByRole("button", { name: "Load more" }));
    expect(await screen.findByRole("link", { name: "Zephyr Two" })).toBeInTheDocument();

    // The loader's read and Load more both carry the search: a page token
    // continues the list it came from.
    const searched = reads.filter((params) => params.has("name_contains"));
    expect(searched.map((params) => params.get("name_contains"))).toEqual(["zep", "zep"]);
    expect(searched.map((params) => params.get("page_token"))).toEqual([null, "zep-2"]);
  });

  it("says when a search matches nothing", async () => {
    server.use(
      http.get(PROJECTS_URL, ({ request }) =>
        HttpResponse.json(
          new URL(request.url).searchParams.has("name_contains")
            ? { projects: [] }
            : { projects: [listed("proj_1", "River")], next_page_token: "page-2" },
        ),
      ),
    );
    await renderProjects("/projects?q=zzz");

    expect(await screen.findByText("No projects match “zzz”.")).toBeInTheDocument();
  });

  it("clears the search when Projects is opened from the logo", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [listed("proj_1", "River"), listed("proj_2", "Delta")],
          next_page_token: "page-2",
        }),
      ),
    );
    const router = await renderProjects("/projects?q=zep");
    expect(await screen.findByRole("searchbox", { name: "Search projects" })).toHaveValue("zep");

    await userEvent.click(screen.getByRole("link", { name: "Home" }));

    await waitFor(() => expect(router.state.resolvedLocation?.search.q).toBeUndefined());
    await waitFor(() =>
      expect(screen.getByRole("searchbox", { name: "Search projects" })).toHaveValue(""),
    );
  });

  // On localhost the cookie may hold an app's session. Every read of the list
  // names the console's project, so the server refuses that session instead of
  // listing the app user's projects.
  it("reads the list on the platform's path, naming no project, on every page", async () => {
    _setRuntimeForTesting({ mode: "standalone", console_project_id: "proj_platform" });
    const reads: URLSearchParams[] = [];
    server.use(
      http.get(PROJECTS_URL, ({ request }) => {
        const params = new URL(request.url).searchParams;
        reads.push(params);
        const id = params.get("page_token") === null ? "proj_1" : "proj_2";
        return HttpResponse.json({
          projects: [
            {
              id,
              name: id === "proj_1" ? "River" : "Delta",
              created_at: "2026-07-08T09:00:00Z",
              updated_at: "2026-07-08T09:00:00Z",
            },
          ],
          next_page_token: id === "proj_1" ? "page-2" : undefined,
        });
      }),
    );
    await renderProjects();
    await userEvent.click(await screen.findByRole("button", { name: "Load more" }));
    expect(await screen.findByRole("link", { name: "Delta" })).toBeInTheDocument();

    // The landing's shared read, the screen's own first page (the shared one
    // has more to load) and Load more.
    expect(reads).toHaveLength(3);
    expect(reads.some((params) => params.get("page_token") === "page-2")).toBe(true);
    expect(reads.map((params) => params.get("project_id"))).toEqual(reads.map(() => null));
    // The shared read keeps the reserved platform project in, to say whether
    // the person may act on it; every page the screen lists leaves it out: the
    // root draws it, and it is never a project to choose (D42).
    expect(reads.map((params) => params.get("exclude_platform"))).toEqual([null, "true", "true"]);
  });

  it("never selects the platform project a URL names (D42)", async () => {
    _setRuntimeForTesting({
      mode: "standalone",
      console_project_id: "proj_platform",
      platform_project_id: "proj_platform",
    });
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            { id: "proj_1", name: "River", created_at: "2026-07-08T09:00:00Z" },
            { id: "proj_2", name: "Delta", created_at: "2026-07-07T09:00:00Z" },
          ],
        }),
      ),
      // The root's pages ask whether the person may act on it; here they may not.
      http.get("*/api/v1/projects/proj_platform", () =>
        HttpResponse.json({ code: "proj.not_found", message: "Not found" }, { status: 404 }),
      ),
    );
    const router = await renderProjects("/projects?project=proj_platform");

    await waitFor(() => expect(router.state.resolvedLocation?.pathname).toBe("/projects"));
    expect(router.state.resolvedLocation?.search).not.toHaveProperty("project");
    expect(await screen.findByRole("button", { name: /^Switch project/ })).toHaveTextContent(
      "All projects",
    );
    expect(screen.getByRole("link", { name: "Home" })).toHaveAttribute("href", "/projects");
  });
});

// Opened on the way to a screen that needs a project (`?next=`), the page is
// the choice of one and nothing else (D31).
describe("project picker", () => {
  const TO_EVENTS = `/projects?next=${encodeURIComponent("/events")}`;

  it("lists the projects to choose from, without the list screen's columns and menus", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({
          projects: [
            {
              ...listed("proj_1", "maxtest1"),
              origins: [{ pattern: "http://localhost:3000", kind: "primary" }],
            },
            {
              ...listed("proj_2", "maxtest1"),
              origins: [{ pattern: "https://shop.example.com", kind: "primary" }],
            },
          ],
        }),
      ),
    );
    await renderProjects(TO_EVENTS);

    expect(await screen.findByRole("heading", { name: "Continue to Events" })).toBeInTheDocument();
    const list = within(screen.getByRole("list", { name: "Projects" }));
    const [first, second] = list.getAllByRole("listitem") as [HTMLElement, HTMLElement];
    // Each project goes on to the screen that was asked for.
    expect(within(first).getByRole("link", { name: "maxtest1" })).toHaveAttribute(
      "href",
      "/events?project=proj_1",
    );
    expect(within(second).getByRole("link", { name: "maxtest1" })).toHaveAttribute(
      "href",
      "/events?project=proj_2",
    );
    // Two of one name are told apart as in the switcher: by their site, or
    // by their ID where the only origin is the local machine.
    expect(within(first).queryByText(/localhost/)).not.toBeInTheDocument();
    expect(within(first).getByText("proj_1")).toBeInTheDocument();
    expect(within(second).getByText("shop.example.com")).toBeInTheDocument();

    // Projects' own columns and row menus stay on Projects.
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Copy the ID of/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Actions for/ })).not.toBeInTheDocument();
  });

  it("goes on to the screen with the chosen project selected", async () => {
    server.use(
      http.get(PROJECTS_URL, () =>
        HttpResponse.json({ projects: [listed("proj_1", "River"), listed("proj_2", "Delta")] }),
      ),
      http.get(`http://localhost/api/v1/projects/:projectId/events`, () =>
        HttpResponse.json({ events: [] }),
      ),
    );
    const router = await renderProjects(TO_EVENTS);

    await userEvent.click(await screen.findByRole("link", { name: "Delta" }));

    await waitFor(() => expect(router.state.resolvedLocation?.pathname).toBe("/events"));
    expect(router.state.resolvedLocation?.search).toMatchObject({ project: "proj_2" });
    expect(await screen.findByRole("heading", { name: "Events" })).toBeInTheDocument();
  });

  it("searches every project on the server and stays on the way to the screen", async () => {
    const searched: URLSearchParams[] = [];
    server.use(
      http.get(PROJECTS_URL, ({ request }) => {
        const params = new URL(request.url).searchParams;
        if (!params.has("name_contains")) {
          return HttpResponse.json({
            projects: [listed("proj_1", "River"), listed("proj_2", "Delta")],
            next_page_token: "page-2",
          });
        }
        searched.push(params);
        // Past the loaded rows: only the server can find it.
        return HttpResponse.json({ projects: [listed("proj_9", "Zephyr")] });
      }),
    );
    const router = await renderProjects(TO_EVENTS);

    await userEvent.type(await screen.findByRole("searchbox", { name: "Search projects" }), "zep");

    expect(await screen.findByRole("link", { name: "Zephyr" })).toHaveAttribute(
      "href",
      "/events?project=proj_9",
    );
    expect(screen.queryByRole("link", { name: "River" })).not.toBeInTheDocument();
    expect(searched.map((params) => params.get("name_contains"))).toEqual(["zep"]);
    // The search joins the screen that was asked for in the URL; the page is
    // still the way there, and the field keeps what was typed.
    await waitFor(() =>
      expect(router.state.resolvedLocation?.search).toMatchObject({ q: "zep", next: "/events" }),
    );
    expect(screen.getByRole("heading", { name: "Continue to Events" })).toBeInTheDocument();
    expect(screen.getByRole("searchbox", { name: "Search projects" })).toHaveValue("zep");
  });

  it("says when a search matches nothing, and keeps the field to search again", async () => {
    server.use(
      http.get(PROJECTS_URL, ({ request }) =>
        HttpResponse.json(
          new URL(request.url).searchParams.has("name_contains")
            ? { projects: [] }
            : { projects: [listed("proj_1", "River")] },
        ),
      ),
    );
    await renderProjects(`${TO_EVENTS}&q=zzz`);

    expect(await screen.findByText("No projects match “zzz”.")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Continue to Events" })).toBeInTheDocument();
    expect(screen.getByRole("searchbox", { name: "Search projects" })).toHaveValue("zzz");
  });

  it("loads the rest of a long list", async () => {
    server.use(
      http.get(PROJECTS_URL, ({ request }) =>
        HttpResponse.json(
          new URL(request.url).searchParams.get("page_token") === null
            ? { projects: [listed("proj_1", "River")], next_page_token: "page-2" }
            : { projects: [listed("proj_2", "Delta")] },
        ),
      ),
    );
    await renderProjects(TO_EVENTS);

    await userEvent.click(await screen.findByRole("button", { name: "Load more" }));

    const list = within(screen.getByRole("list", { name: "Projects" }));
    expect(await list.findByRole("link", { name: "Delta" })).toBeInTheDocument();
    expect(list.getByRole("link", { name: "River" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  it("offers a new project to the person whose project is not made yet", async () => {
    server.use(
      http.get(PROJECTS_URL, () => HttpResponse.json({ projects: [listed("proj_1", "River")] })),
    );
    await renderProjects(TO_EVENTS);

    await userEvent.click(await screen.findByRole("button", { name: "New project" }));

    const drawer = within(await screen.findByRole("dialog", { name: "New project" }));
    expect(drawer.getByRole("button", { name: "Copy the setup command" })).toBeInTheDocument();
  });

  it("is the way to a first project while there are none to choose from", async () => {
    server.use(http.get(PROJECTS_URL, () => HttpResponse.json({ projects: [] })));
    await renderProjects(TO_EVENTS);

    // Still named for the screen, but there is nothing to choose: the page is
    // the command that makes a first project.
    expect(await screen.findByRole("heading", { name: "Continue to Events" })).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "Create your first project" })).toBeInTheDocument();
    expect(screen.queryByText("Choose a project to continue.")).not.toBeInTheDocument();
    expect(screen.queryByRole("list", { name: "Projects" })).not.toBeInTheDocument();
  });
});
