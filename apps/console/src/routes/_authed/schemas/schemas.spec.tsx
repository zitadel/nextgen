import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { formatDate } from "@/lib/date";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { expectPinnedMenu } from "@/test/pinned-menu";
import { createAppRouter } from "@/router";
import { projectOf } from "@/test/project-of";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

const SCHEMAS_URL = `http://localhost/api/v1/projects/:projectId/schemas`;

/**
 * Shaped like the shipped presets: `x-auth-methods` with passkey on and
 * password off, one required property, and one nested object to drill into.
 */
const BUSINESS = {
  title: "Business",
  objectType: "human-user",
  "x-auth-methods": {
    password: { enabled: false },
    passkey: { enabled: true },
  },
  required: ["email"],
  properties: {
    email: { type: "string", format: "email" },
    givenName: { type: "string" },
    address: {
      type: "object",
      properties: { street: { type: "string" }, city: { type: "string" } },
    },
  },
};

/** Nested deeply enough that the path has to elide its middle. */
const DEEP = {
  title: "Deep",
  properties: {
    address: {
      type: "object",
      properties: {
        datum: {
          type: "object",
          properties: {
            reference: { type: "object", properties: { epsg: { type: "string" } } },
          },
        },
      },
    },
  },
};

const CREATED_AT = "2026-07-12T16:59:04Z";

/**
 * One `{id, revision_id, schema, metadata}` wire envelope around a revision's
 * document; `id` is the schema's, which no revision carries by default.
 */
function envelope(
  revisionId: string,
  doc: object,
  createdAt = CREATED_AT,
  id = revisionId.replace("schrev_", "sch_"),
) {
  return { id, revision_id: revisionId, schema: doc, metadata: { created_at: createdAt } };
}

/**
 * `GET /schemas` only: the list carries the documents, so the directory must
 * not fetch anything else — a reintroduced per-row `GET /schemas/{schema_id}` has no
 * handler here and fails the spec.
 */
function serveList(
  ...rows: Array<{ id: string; revision_id: string; schema: object; metadata: object }>
) {
  server.use(http.get(SCHEMAS_URL, () => HttpResponse.json({ schemas: rows })));
}

/**
 * The detail screen's reads: the list for navigation and the newest of the
 * type, the revision by id, and the schema's history.
 */
function serveBusiness() {
  server.use(
    http.get(SCHEMAS_URL, () =>
      HttpResponse.json({ schemas: [envelope("schrev_business", BUSINESS)] }),
    ),
    http.get(`${SCHEMAS_URL}/sch_business`, () =>
      HttpResponse.json(envelope("schrev_business", BUSINESS)),
    ),
    http.get(`${SCHEMAS_URL}/sch_business/revisions`, () =>
      HttpResponse.json({ revisions: [envelope("schrev_business", BUSINESS)] }),
    ),
  );
}

async function renderAt(path: string, project?: string) {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath(path, project)] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

describe("user schemas list", () => {
  it("shows the schema name and its enabled sign-in methods", async () => {
    serveList(envelope("schrev_business", BUSINESS));
    await renderAt("/schemas");

    expect(await screen.findByRole("heading", { name: "User schemas" })).toBeInTheDocument();
    const name = await screen.findByRole("link", { name: "Business" });
    // The name is text alone, with no icon beside it (D17).
    expect(name.querySelector("svg")).toBeNull();

    // Only the enabled methods — password is declared but off.
    expect(screen.getByText("Passkey")).toBeInTheDocument();
    expect(screen.queryByText(/Password/)).not.toBeInTheDocument();
  });

  it("joins the enabled methods in a stable order", async () => {
    // Alphabetical by annotation key, so the chip does not reshuffle between
    // loads — the document arrives serialised from a Go map and its key order
    // is randomised. It is not a claim about which method is offered first:
    // that is the flow's, from the order of its step's actions.
    const both = {
      ...BUSINESS,
      "x-auth-methods": { password: { enabled: true }, passkey: { enabled: true } },
    };
    serveList(envelope("schrev_both", both));
    await renderAt("/schemas");
    expect(await screen.findByText("Passkey + Password")).toBeInTheDocument();
  });

  it("names the SSO providers a schema lists in its sign-in methods", async () => {
    const withSso = {
      ...BUSINESS,
      "x-auth-methods": {
        ...BUSINESS["x-auth-methods"],
        sso: { enabled: true, providers: ["google", "github"] },
      },
    };
    serveList(envelope("schrev_sso", withSso), envelope("schrev_business", BUSINESS));
    await renderAt("/schemas");
    expect(await screen.findByText("Passkey + SSO (google, github)")).toBeInTheDocument();
    // No `sso` at all: no provider list.
    expect(screen.getByText("Passkey")).toBeInTheDocument();
  });

  it("lays the directory out as a resource table with a created column (D17)", async () => {
    serveList(envelope("schrev_business", BUSINESS));
    await renderAt("/schemas");
    await screen.findByRole("link", { name: "Business" });

    const table = within(screen.getByRole("table"));
    for (const column of ["Name", "Sign-in methods", "Created"]) {
      expect(table.getByRole("columnheader", { name: column })).toBeInTheDocument();
    }
    // Derived rather than hardcoded: the row renders the viewer's locale, so
    // asserting one locale's output would pass only on machines set to it.
    expect(table.getByText(formatDate(CREATED_AT))).toBeInTheDocument();
    // The id lives on the detail header's identity line; the row does not repeat it.
    expect(table.queryByText("sch_business")).not.toBeInTheDocument();
    expectPinnedMenu(
      table.getByRole("columnheader", { name: "Actions" }),
      table.getByRole("button", { name: "Actions for Business" }),
    );
  });

  it("makes the whole row the click target, not just the name", async () => {
    // The name is a real link, so the row stays keyboard- and middle-click-
    // navigable; a click anywhere else on the row opens the same schema.
    serveBusiness();
    await renderAt("/schemas");

    const link = await screen.findByRole("link", { name: "Business" });
    expect(link).toHaveAttribute("href", scopedPath("/schemas/sch_business"));

    await userEvent.click(screen.getByText("Passkey"));
    expect(await screen.findByRole("heading", { name: "Business" })).toBeInTheDocument();
  });

  it("offers no way to create, edit or delete a schema (D0b)", async () => {
    serveList(envelope("schrev_business", BUSINESS));
    await renderAt("/schemas");
    await screen.findByRole("link", { name: "Business" });

    await userEvent.click(screen.getByRole("button", { name: "Actions for Business" }));
    const menu = within(await screen.findByRole("menu"));
    expect(menu.getByRole("menuitem", { name: "View user schema" })).toBeInTheDocument();
    expect(menu.queryByRole("menuitem", { name: /edit|delete/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Add/ })).not.toBeInTheDocument();
  });

  it("loads the next page on demand and stops offering when there is none", async () => {
    // `GET /schemas` is cursor-paginated (#924): the directory walks
    // `next_page_token` with a `Load more` button, users-screen style.
    let asked: string | null = null;
    server.use(
      http.get(SCHEMAS_URL, ({ request }) => {
        const token = new URL(request.url).searchParams.get("page_token");
        asked = token;
        return token
          ? HttpResponse.json({ schemas: [envelope("schrev_deep", DEEP)] })
          : HttpResponse.json({
              schemas: [envelope("schrev_business", BUSINESS)],
              next_page_token: "tok_2",
            });
      }),
    );
    await renderAt("/schemas");

    expect(await screen.findByRole("link", { name: "Business" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));

    // The second page is appended, not swapped in.
    expect(await screen.findByRole("link", { name: "Deep" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Business" })).toBeInTheDocument();
    expect(asked).toBe("tok_2");
    // No token came back, so there is nothing left to offer.
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  it("surfaces a failed page load and keeps the button for a retry", async () => {
    // `loadMore` runs from an event handler, so a route error boundary never
    // sees its rejection — the screen has to catch and show it itself.
    let failNextPage = true;
    server.use(
      http.get(SCHEMAS_URL, ({ request }) => {
        const token = new URL(request.url).searchParams.get("page_token");
        if (!token) {
          return HttpResponse.json({
            schemas: [envelope("schrev_business", BUSINESS)],
            next_page_token: "tok_2",
          });
        }
        if (failNextPage) {
          failNextPage = false;
          return HttpResponse.json({ code: "internal", message: "boom" }, { status: 500 });
        }
        return HttpResponse.json({ schemas: [envelope("schrev_deep", DEEP)] });
      }),
    );
    await renderAt("/schemas");
    await screen.findByRole("link", { name: "Business" });

    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByRole("alert")).toBeInTheDocument();

    // The token was not consumed, so the same click retries the same page —
    // and a success clears the error.
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    expect(await screen.findByRole("link", { name: "Deep" })).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("drops a page that lands after the list was invalidated underneath it", async () => {
    // A route invalidation resets to a fresh first page. A `Load more` still
    // in flight answers a question about the replaced list — appending it
    // would re-add rows the server no longer returns.
    let releaseSecondPage!: () => void;
    const secondPageSent = new Promise<void>((resolve) => {
      releaseSecondPage = resolve;
    });
    let firstPageCalls = 0;

    server.use(
      http.get(SCHEMAS_URL, async ({ request }) => {
        const token = new URL(request.url).searchParams.get("page_token");
        if (token) {
          await secondPageSent;
          return HttpResponse.json({ schemas: [envelope("schrev_stale", DEEP)] });
        }
        firstPageCalls += 1;
        // Titled per generation: the row shows the name, not the id.
        return HttpResponse.json({
          schemas: [
            envelope(`schrev_page1_${firstPageCalls}`, {
              ...BUSINESS,
              title: `Business ${firstPageCalls}`,
            }),
          ],
          next_page_token: "tok_2",
        });
      }),
    );

    const router = await renderAt("/schemas");
    await screen.findByText("Business 1");

    // Start the fetch, then invalidate before letting it answer.
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));
    // `act` so the router's own state settles inside the test rather than
    // warning about an unwrapped update.
    await act(async () => {
      await router.invalidate();
    });
    await screen.findByText("Business 2");

    releaseSecondPage();

    // Wait for a positive signal that the in-flight page was handled — the
    // button re-enables in `loadMore`'s `finally`. Asserting the stale row is
    // absent without this passes before the response has even landed.
    await waitFor(() => expect(screen.getByRole("button", { name: "Load more" })).toBeEnabled());

    // The in-flight page is discarded rather than appended to the new list.
    expect(screen.queryByText("Deep")).not.toBeInTheDocument();
    expect(screen.getByText("Business 2")).toBeInTheDocument();
  });

  it("renders one list request and no per-row document fetches", async () => {
    // The whole point of the envelope (#921): the directory renders from
    // `GET /schemas` alone. `serveList` registers no by-id handler, so this
    // also fails if a per-row fetch sneaks back in.
    const listCalls = vi.fn();
    server.use(
      http.get(SCHEMAS_URL, () => {
        listCalls();
        return HttpResponse.json({ schemas: [envelope("schrev_business", BUSINESS)] });
      }),
    );
    await renderAt("/schemas");
    await screen.findByRole("link", { name: "Business" });
    expect(listCalls).toHaveBeenCalledTimes(1);
  });
});

describe("user schema detail", () => {
  it("renders the field table and drills into a nested object", async () => {
    serveBusiness();
    await renderAt("/schemas/sch_business");

    expect(await screen.findByRole("heading", { name: "Business" })).toBeInTheDocument();
    const table = () => within(screen.getByRole("table"));
    expect(table().getByRole("columnheader", { name: "Field" })).toBeInTheDocument();
    expect(table().getByRole("columnheader", { name: "Req." })).toBeInTheDocument();
    // One property is required; the rest say so in words, not with a cross.
    expect(table().getByRole("cell", { name: "Yes" })).toHaveClass("text-foreground");
    for (const optional of table().getAllByRole("cell", { name: "No" })) {
      expect(optional).toHaveClass("text-muted-foreground");
    }
    expect(screen.getByRole("table").querySelector("td:last-child svg")).toBeNull();

    // Drilling in replaces the table with the object's own properties and
    // extends the path, which walks back up.
    await userEvent.click(table().getByRole("button", { name: "address" }));
    expect(await table().findByRole("cell", { name: "street" })).toBeInTheDocument();
    expect(table().queryByRole("cell", { name: "email" })).not.toBeInTheDocument();

    const path = within(screen.getByRole("navigation", { name: "Schema path" }));
    expect(path.getByText("address")).toHaveAttribute("aria-current", "true");
    await userEvent.click(path.getByRole("button", { name: "Schema" }));
    expect(await table().findByRole("cell", { name: "email" })).toBeInTheDocument();
  });

  it("badges the x-identifier and x-display properties, nested ones by their path", async () => {
    const designated = {
      ...BUSINESS,
      "x-identifier": "email",
      "x-display": ["address.city"],
    };
    serveBusiness();
    server.use(
      http.get(`${SCHEMAS_URL}/sch_business`, () =>
        HttpResponse.json(envelope("schrev_business", designated)),
      ),
    );
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });

    const table = () => within(screen.getByRole("table"));
    expect(table().getByRole("cell", { name: "email x-identifier" })).toBeInTheDocument();
    expect(table().queryByText("x-display")).not.toBeInTheDocument();

    await userEvent.click(table().getByRole("button", { name: "address" }));
    expect(await table().findByRole("cell", { name: "city x-display" })).toBeInTheDocument();
    expect(table().getByRole("cell", { name: "street" })).toBeInTheDocument();
  });

  it("carries the schema id, the revision id and the created date under the title", async () => {
    serveBusiness();
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });

    expect(screen.getByText("Schema ID")).toBeInTheDocument();
    expect(screen.getAllByText("sch_business")).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Copy Schema ID" })).toBeInTheDocument();
    expect(screen.getByText("Revision ID")).toBeInTheDocument();
    // Once under the title, once in the revision picker.
    expect(screen.getAllByText("schrev_business")).toHaveLength(2);
    expect(screen.getByRole("button", { name: "Copy Revision ID" })).toBeInTheDocument();
    expect(screen.getByText("Created")).toBeInTheDocument();
    expect(screen.getByText(formatDate(CREATED_AT))).toBeInTheDocument();
  });

  it("lists every revision of the schema, newest marked Latest, and opens the chosen one", async () => {
    // Each revision is named by its id and creation time (decisions log D10:
    // several can be minted minutes apart), and marked `In use` while some
    // user is on it. None is called active: which revision serves new
    // registrations is the release's choice.
    //
    // The oldest carries the schema's own id, as in a project stored before
    // revisions had ids of their own: the schema's page still shows the
    // newest, and the picker's link to the oldest shows the oldest.
    const plain = envelope(
      "schrev_business_2",
      { ...BUSINESS, title: "Business newest" },
      "2026-08-01T09:30:00Z",
      "sch_business",
    );
    const newer = { ...plain, metadata: { ...plain.metadata, in_use: true } };
    const older = envelope(
      "sch_business",
      { ...BUSINESS, title: "Business oldest" },
      CREATED_AT,
      "sch_business",
    );
    const lists: URLSearchParams[] = [];
    const histories: URLSearchParams[] = [];
    server.use(
      http.get(SCHEMAS_URL, ({ request }) => {
        lists.push(new URL(request.url).searchParams);
        return HttpResponse.json({ schemas: [newer] });
      }),
      http.get(`${SCHEMAS_URL}/sch_business`, () => HttpResponse.json(newer)),
      http.get(`${SCHEMAS_URL}/sch_business/revisions`, ({ request }) => {
        histories.push(new URL(request.url).searchParams);
        return HttpResponse.json({ revisions: [newer, older] });
      }),
      http.get(`${SCHEMAS_URL}/revisions/sch_business`, () => HttpResponse.json(older)),
      http.get(`${SCHEMAS_URL}/revisions/schrev_business_2`, () => HttpResponse.json(newer)),
    );
    const router = await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business newest" });

    // The latest of the type, which names `Latest`, and its schema's history,
    // with what is in use.
    expect(lists.length).toBeGreaterThan(0);
    for (const params of lists) {
      expect(params.get("object_type")).toBe("human-user");
      expect(params.get("limit")).toBe("1");
    }
    expect(histories).toHaveLength(1);
    expect(histories[0]?.get("expand")).toBe("in_use");
    const picker = screen.getByRole("combobox", { name: "Schema revision" });
    expect(picker).toHaveTextContent("LatestIn use");

    await userEvent.click(picker);
    const options = within(await screen.findByRole("listbox")).getAllByRole("option");
    expect(options.map((option) => option.getAttribute("title"))).toEqual([
      "schrev_business_2",
      "sch_business",
    ]);
    await userEvent.click(options[1] as HTMLElement);

    expect(await screen.findByRole("heading", { name: "Business oldest" })).toBeInTheDocument();
    expect(router.state.resolvedLocation?.pathname).toBe("/schemas/revisions/sch_business");
    const reopened = screen.getByRole("combobox", { name: "Schema revision" });
    expect(reopened).toHaveTextContent("Revisionsch_business");
    expect(reopened).not.toHaveTextContent("Latest");
  });

  it("sends an older link that holds a revision id to that revision", async () => {
    server.use(
      http.get("*/api/v1/projects/proj_other", () =>
        HttpResponse.json({ id: "proj_other", name: "Other project" }),
      ),
      http.get(`${SCHEMAS_URL}/schrev_deep`, () =>
        HttpResponse.json({ code: "sch.not_found", message: "Not found." }, { status: 404 }),
      ),
      http.get(`${SCHEMAS_URL}/revisions/schrev_deep`, () =>
        HttpResponse.json(envelope("schrev_deep", DEEP)),
      ),
    );
    const router = await renderAt("/schemas/schrev_deep", "proj_other");

    expect(await screen.findByRole("heading", { name: "Deep" })).toBeInTheDocument();
    expect(router.state.resolvedLocation?.pathname).toBe("/schemas/revisions/schrev_deep");
    expect(router.state.resolvedLocation?.search).toMatchObject({ project: "proj_other" });
  });

  it("offers no revision picker for a schema the history leaves out", async () => {
    // The list reads `kind` from the document and leaves out one stored
    // without it; `GET /schemas/{schema_id}` does not. A schema absent from its own
    // history is not on the picker.
    const newer = envelope("schrev_business_2", BUSINESS, "2026-08-01T09:30:00Z", "sch_business");
    server.use(
      http.get(SCHEMAS_URL, () => HttpResponse.json({ schemas: [newer] })),
      http.get(`${SCHEMAS_URL}/sch_business/revisions`, () =>
        HttpResponse.json({ revisions: [newer] }),
      ),
      http.get(`${SCHEMAS_URL}/sch_business`, () =>
        HttpResponse.json(envelope("schrev_business", BUSINESS)),
      ),
    );
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });

    expect(screen.queryByRole("combobox", { name: "Schema revision" })).not.toBeInTheDocument();
  });

  it("keeps the schema on screen when its history cannot be read", async () => {
    // The history is chrome around the document, not the document.
    server.use(
      http.get(SCHEMAS_URL, () =>
        HttpResponse.json({ code: "internal", message: "boom" }, { status: 500 }),
      ),
      http.get(`${SCHEMAS_URL}/sch_business`, () =>
        HttpResponse.json(envelope("schrev_business", BUSINESS)),
      ),
    );
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });

    expect(screen.queryByRole("combobox", { name: "Schema revision" })).not.toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Field definitions" })).toBeInTheDocument();
  });

  it("offers no revision picker for a schema with no object type", async () => {
    // Stored without `objectType`, a schema is a revision of nothing: there is
    // no history to list, so nothing is read for one.
    let lists = 0;
    server.use(
      http.get(SCHEMAS_URL, () => {
        lists += 1;
        return HttpResponse.json({ schemas: [envelope("schrev_deep", DEEP)] });
      }),
      http.get(`${SCHEMAS_URL}/sch_deep`, () => HttpResponse.json(envelope("schrev_deep", DEEP))),
    );
    await renderAt("/schemas/sch_deep");
    await screen.findByRole("heading", { name: "Deep" });

    expect(screen.queryByRole("combobox", { name: "Schema revision" })).not.toBeInTheDocument();
    expect(lists).toBe(0);
  });

  it("reads the schema in the selected project", async () => {
    // Schema ids are unique per project only (the seeded default carries the
    // same `$id` everywhere), so the id alone could resolve in the caller's own.
    const projects: (string | null)[] = [];
    server.use(
      http.get("*/api/v1/projects/proj_other", () =>
        HttpResponse.json({ id: "proj_other", name: "Other project" }),
      ),
      http.get(`${SCHEMAS_URL}/sch_business`, ({ request }) => {
        projects.push(projectOf(request.url));
        return HttpResponse.json(envelope("schrev_business", BUSINESS));
      }),
      // The history and latest reads are scoped the same way.
      http.get(SCHEMAS_URL, ({ request }) => {
        projects.push(projectOf(request.url));
        return HttpResponse.json({ schemas: [envelope("schrev_business", BUSINESS)] });
      }),
      http.get(`${SCHEMAS_URL}/sch_business/revisions`, ({ request }) => {
        projects.push(projectOf(request.url));
        return HttpResponse.json({ revisions: [envelope("schrev_business", BUSINESS)] });
      }),
    );
    await renderAt("/schemas/sch_business", "proj_other");

    expect(await screen.findByRole("heading", { name: "Business" })).toBeInTheDocument();
    expect(projects).toEqual(["proj_other", "proj_other", "proj_other", "proj_other"]);
  });

  it("elides the middle of a deep path, keeping the last two levels", async () => {
    // `Schema › … › datum › reference`. The ellipsis stands for
    // more than one level, so it is inert; the segments either side of it still
    // navigate.
    server.use(
      http.get(SCHEMAS_URL, () => HttpResponse.json({ schemas: [envelope("schrev_deep", DEEP)] })),
      http.get(`${SCHEMAS_URL}/sch_deep`, () => HttpResponse.json(envelope("schrev_deep", DEEP))),
    );
    await renderAt("/schemas/sch_deep");
    await screen.findByRole("heading", { name: "Deep" });

    const table = () => within(screen.getByRole("table"));
    for (const level of ["address", "datum", "reference"]) {
      await userEvent.click(await table().findByRole("button", { name: level }));
    }

    const path = within(screen.getByRole("navigation", { name: "Schema path" }));
    expect(screen.getByRole("navigation", { name: "Schema path" }).textContent).toBe(
      "Schema›…›datum›reference",
    );
    expect(path.getByText("reference")).toHaveAttribute("aria-current", "true");
    expect(path.getByRole("button", { name: "datum" })).toBeInTheDocument();
    expect(path.queryByRole("button", { name: "…" })).not.toBeInTheDocument();

    // The elided level is still reachable by walking back up.
    await userEvent.click(path.getByRole("button", { name: "datum" }));
    expect(await table().findByRole("button", { name: "reference" })).toBeInTheDocument();
  });

  it("shows every declared sign-in method with its enabled state", async () => {
    serveBusiness();
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });

    await userEvent.click(screen.getByRole("tab", { name: "Authentication" }));
    const panel = within(await screen.findByRole("tabpanel"));
    // A disabled method is shown as disabled rather than dropped — the schema
    // declares it, so hiding it would misreport the configuration.
    expect(panel.getByText("Passkey").nextSibling).toHaveTextContent("Enabled");
    expect(panel.getByText("Password").nextSibling).toHaveTextContent("Disabled");

    // Same stable alphabetical order as the list chip, for the same reason.
    const text = screen.getByRole("tabpanel").textContent ?? "";
    expect(text.indexOf("Passkey")).toBeLessThan(text.indexOf("Password"));
  });

  it("lists the SSO provider slugs next to the SSO state", async () => {
    const withSso = {
      ...BUSINESS,
      "x-auth-methods": {
        ...BUSINESS["x-auth-methods"],
        sso: { enabled: true, providers: ["google", "github"] },
      },
    };
    serveBusiness();
    server.use(
      http.get(`${SCHEMAS_URL}/sch_business`, () =>
        HttpResponse.json(envelope("schrev_business", withSso)),
      ),
    );
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });
    await userEvent.click(screen.getByRole("tab", { name: "Authentication" }));

    const sso = within(await screen.findByRole("tabpanel")).getByText("SSO").nextSibling;
    expect(sso).toHaveTextContent("google");
    expect(sso).toHaveTextContent("github");
    expect(sso).toHaveTextContent("Enabled");
  });

  it("lists no providers for a disabled SSO method", async () => {
    // `providers` on a disabled method is forbidden by the meta-schema; a
    // stray one describes nothing a user can sign in with.
    const disabled = {
      ...BUSINESS,
      "x-auth-methods": {
        ...BUSINESS["x-auth-methods"],
        sso: { enabled: false, providers: ["google"] },
      },
    };
    serveBusiness();
    server.use(
      http.get(`${SCHEMAS_URL}/sch_business`, () =>
        HttpResponse.json(envelope("schrev_business", disabled)),
      ),
    );
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });
    await userEvent.click(screen.getByRole("tab", { name: "Authentication" }));

    const sso = within(await screen.findByRole("tabpanel")).getByText("SSO").nextSibling;
    expect(sso).toHaveTextContent("Disabled");
    expect(sso).not.toHaveTextContent("google");
  });

  it("renders the document as JSON and as YAML", async () => {
    serveBusiness();
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });

    // The viewer's panel sits inside the page's Fields panel.
    const code = () => screen.getAllByRole("tabpanel").at(-1)?.querySelector("pre")?.textContent;
    expect(code()).toContain('"objectType": "human-user"');

    await userEvent.click(screen.getByRole("tab", { name: "YAML" }));
    expect(code()).toContain("objectType: human-user");
  });

  it("makes the source its viewer's one tab stop", async () => {
    serveBusiness();
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });

    // WebKit does not focus an overflow scroller on its own, so the source
    // takes the tab stop explicitly and the panel around it takes none.
    const panel = screen.getAllByRole("tabpanel").at(-1)!;
    const source = panel.querySelector("pre")!;
    expect(source).toHaveAttribute("tabindex", "0");
    expect(panel).toHaveAttribute("tabindex", "-1");
  });

  it("names the CLI as the only way to change a schema (D0b)", async () => {
    serveBusiness();
    await renderAt("/schemas/sch_business");
    await screen.findByRole("heading", { name: "Business" });

    expect(screen.getByText("Edit locally and deploy via CLI.")).toBeInTheDocument();
    expect(screen.queryByText(/creates a new revision/)).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Copy npx @zitadel/cli@latest deploy" }),
    ).toBeInTheDocument();
    expect(screen.getByText("npx @zitadel/cli@latest deploy")).toBeInTheDocument();
  });
});
