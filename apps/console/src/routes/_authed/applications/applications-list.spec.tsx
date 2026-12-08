import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse, type JsonBodyType } from "msw";
import { describe, expect, it, vi } from "vitest";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { expectPinnedMenu } from "@/test/pinned-menu";
import { createAppRouter } from "../../../router";
import { projectOf } from "@/test/project-of";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

const QUERY_URL = `http://localhost/api/v1/projects/:projectId/applications/query`;

/** The same locale-derived string the screen renders, rather than one locale's output. */
function expectedDate(value: string): string {
  return new Date(value).toLocaleDateString(undefined, {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

function client(slug: string) {
  return {
    slug,
    client_id: `client_${slug}`,
    type: "confidential",
    grant_types: ["authorization_code"],
  };
}

function application(overrides: Record<string, unknown> = {}, clientSlugs = ["web", "ios"]) {
  return {
    id: "app_1",
    revision_id: "apprev_1",
    slug: "shop",
    declared: true,
    created_at: "2026-10-20T09:00:00Z",
    updated_at: "2026-10-26T14:30:00Z",
    definition: { slug: "shop", clients: clientSlugs.map(client) },
    ...overrides,
  };
}

async function renderApplications() {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath("/applications")] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

/** Records every `POST /applications/query` body and its project, answering with `pages` in turn. */
function recordQueries(...pages: JsonBodyType[]) {
  const calls: { body: Record<string, unknown>; project: string | null }[] = [];
  server.use(
    http.post(QUERY_URL, async ({ request }) => {
      calls.push({
        body: (await request.json()) as Record<string, unknown>,
        project: projectOf(request.url),
      });
      return HttpResponse.json(pages[Math.min(calls.length, pages.length) - 1]);
    }),
  );
  return calls;
}

const NEWEST_FIRST = { field: "created_at", direction: "desc" };

describe("applications screen", () => {
  it("lists the project's applications newest first", async () => {
    const calls = recordQueries({
      applications: [
        application(),
        application(
          { id: "app_2", slug: "claude", declared: false, updated_at: "2026-10-12T08:00:00Z" },
          ["mcp"],
        ),
      ],
    });
    await renderApplications();

    expect(await screen.findByRole("heading", { level: 1, name: "Applications" })).toBeVisible();
    const table = within(await screen.findByRole("table"));
    expect(table.getAllByRole("columnheader").map((cell) => cell.textContent)).toEqual([
      "Name",
      "Clients",
      "Source",
      "Last modified",
      "Actions",
    ]);

    const shop = within(table.getByRole("link", { name: "shop" }).closest("tr") as HTMLElement);
    expect(shop.getByText("web, ios")).toBeInTheDocument();
    expect(shop.getByText("Code")).toBeInTheDocument();
    expect(shop.getByText(expectedDate("2026-10-26T14:30:00Z"))).toBeInTheDocument();

    const claude = within(table.getByRole("link", { name: "claude" }).closest("tr") as HTMLElement);
    expect(claude.getByText("mcp")).toBeInTheDocument();
    expect(claude.getByText("Registered")).toBeInTheDocument();

    expect(calls).toEqual([
      { project: "proj_test", body: expect.objectContaining({ sorting: NEWEST_FIRST }) },
    ]);
  });

  it("names four clients and opens a card with all of them", async () => {
    recordQueries({
      applications: [application({}, ["web", "ios", "android", "admin", "api", "worker", "mcp"])],
    });
    await renderApplications();

    const more = await screen.findByRole("button", {
      name: "web, ios, android, admin +3 more clients",
    });
    expect(more).toHaveTextContent("web, ios, android, admin +3");

    await userEvent.click(more);
    const card = await screen.findByText("Clients", { selector: "p" });
    const items = within(card.parentElement as HTMLElement).getAllByRole("listitem");
    expect(items.map((item) => item.textContent)).toEqual([
      "web",
      "ios",
      "android",
      "admin",
      "api",
      "worker",
      "mcp",
    ]);
  });

  it("names the one client left over in the singular", async () => {
    recordQueries({
      applications: [application({}, ["web", "ios", "android", "admin", "api"])],
    });
    await renderApplications();

    expect(
      await screen.findByRole("button", { name: "web, ios, android, admin +1 more client" }),
    ).toHaveTextContent("web, ios, android, admin +1");
  });

  it("explains how to create the first application", async () => {
    recordQueries({ applications: [] });
    await renderApplications();

    expect(await screen.findByText("No applications yet")).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(screen.getByText("npx @zitadel/cli@latest application create")).toBeInTheDocument();
    const docs = screen.getByRole("link", { name: "Read documentation" });
    expect(docs).toHaveAttribute(
      "href",
      "https://preview.zitadel.com/docs/reference/api/applications",
    );
    expect(docs).toHaveAttribute("target", "_blank");
  });

  it("loads the next page under the same sorting", async () => {
    const calls = recordQueries(
      { applications: [application()], next_page_token: "page_2" },
      { applications: [application({ id: "app_2", slug: "loyalty" })] },
    );
    await renderApplications();

    await userEvent.click(await screen.findByRole("button", { name: "Load more" }));

    expect(await screen.findByRole("link", { name: "loyalty" })).toBeInTheDocument();
    expect(calls[1]?.body).toMatchObject({ page_token: "page_2", sorting: NEWEST_FIRST });
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  it("opens the application when the row is clicked", async () => {
    recordQueries({ applications: [application()] });
    server.use(
      http.get(`http://localhost/api/v1/projects/:projectId/applications/app_1`, () =>
        HttpResponse.json(application()),
      ),
    );
    const router = await renderApplications();

    const row = (await screen.findByRole("link", { name: "shop" })).closest("tr");
    await userEvent.click(row as HTMLElement);

    expect(await screen.findByRole("heading", { level: 1, name: "shop" })).toBeInTheDocument();
    await waitFor(() =>
      expect(router.state.resolvedLocation?.pathname).toBe("/applications/app_1"),
    );
  });

  it("offers View application from the row menu", async () => {
    recordQueries({ applications: [application()] });
    await renderApplications();

    await userEvent.click(await screen.findByRole("button", { name: "Actions for shop" }));
    const item = await screen.findByRole("menuitem", { name: "View application" });
    expect(item).toHaveAttribute("href", scopedPath("/applications/app_1"));
  });

  it("keeps the row menu at the card's right edge while the rest scrolls under it", async () => {
    recordQueries({ applications: [application()] });
    await renderApplications();

    const trigger = await screen.findByRole("button", { name: "Actions for shop" });
    expectPinnedMenu(screen.getByRole("columnheader", { name: "Actions" }), trigger);
  });
});
