import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { CLI_DEPLOY } from "@/components/cli-hint";
import { DOCS_URL } from "@/lib/docs";
import { formatDate } from "@/lib/date";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { expectPinnedMenu } from "@/test/pinned-menu";
import { createAppRouter } from "@/router";
import { scopedParams } from "@/test/project-of";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

// Absolute base so requests parse under jsdom/undici and MSW can intercept.
const FLOWS_URL = `http://localhost/api/v1/projects/:projectId/flow_definitions`;
const FLOW_URL = `http://localhost/api/v1/projects/:projectId/flow_definitions/flow_1`;
const SCHEMAS_URL = `http://localhost/api/v1/projects/:projectId/schemas`;
const BRANDING_URL = `http://localhost/api/v1/projects/:projectId/branding`;

/**
 * A definition serving both purposes out of order, so the row's fixed purpose
 * ordering is exercised rather than the JSON's own.
 */
const DEFINITION = {
  name: "default-login",
  user_schema: "human-user",
  purposes: { register: "register", login: "identifier" },
  steps: [
    {
      name: "identifier",
      fields: ["email"],
      actions: [
        { name: "submit", kind: "submit" },
        { name: "passkey", kind: "passkey" },
      ],
    },
    { name: "passkey-upsell" },
  ],
};

const SCHEMA = { title: "Minimal", type: "object" };

// `expand=user_schema` embeds the same envelope `GET /schemas/{schema_id}` returns,
// not the bare document — the row reads the name one level in.
const SCHEMA_EMBED = {
  id: "sch_minimal",
  revision_id: "schrev_1",
  schema: SCHEMA,
  metadata: { created_at: "2026-01-01T00:00:00Z" },
};

const DETAIL_RESPONSE = {
  id: "flow_1",
  revision_id: "flowrev_1",
  project_id: "proj_1",
  flow_definition: DEFINITION,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-02T00:00:00Z",
};

/** `GET /schemas` answering with the newest revision of the flow's schema. */
function schemasResponse() {
  return { schemas: [SCHEMA_EMBED], next_page_token: null };
}

function listResponse() {
  return { flow_definitions: [{ ...DETAIL_RESPONSE, user_schema: SCHEMA_EMBED }] };
}

async function renderAt(path: string, project?: string) {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath(path, project)] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

describe("login flows list", () => {
  it("shows the empty state when there are no flow definitions", async () => {
    server.use(http.get(FLOWS_URL, () => HttpResponse.json({ flow_definitions: [] })));
    await renderAt("/flow-definitions");
    expect(await screen.findByRole("heading", { name: "No login flows yet" })).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(screen.getByText(CLI_DEPLOY)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Read documentation" })).toHaveAttribute(
      "href",
      `${DOCS_URL}/guides/edit-login-flow`,
    );
  });

  it("renders a row with its humanised name, purpose and schema", async () => {
    server.use(http.get(FLOWS_URL, () => HttpResponse.json(listResponse())));
    await renderAt("/flow-definitions");

    // `default-login` is a slug on the wire; the row is the only place it
    // becomes a label.
    expect(await screen.findByRole("link", { name: "Default login" })).toBeInTheDocument();
    // Fixed order, not the object's: the response lists `register` first.
    expect(screen.getByText("Login + Register")).toBeInTheDocument();
    // The steps read on the flow's own page, and a populated list carries no
    // CLI hint under it.
    expect(screen.queryByText("passkey-upsell")).not.toBeInTheDocument();
    expect(screen.queryByText(/deploy via CLI/)).not.toBeInTheDocument();
    // The schema name comes from the `expand=user_schema` embed, not the id,
    // and links to the schema it names.
    const schema = screen.getByRole("link", { name: "Minimal" });
    expect(schema).toHaveAttribute("href", scopedPath("/schemas/sch_minimal"));
    expectPinnedMenu(
      screen.getByRole("columnheader", { name: "Actions" }),
      screen.getByRole("button", { name: "Actions for Default login" }),
    );
  });

  it("leaves the schema cell empty for a flow whose schema does not resolve", async () => {
    server.use(
      http.get(FLOWS_URL, () => HttpResponse.json({ flow_definitions: [DETAIL_RESPONSE] })),
    );
    await renderAt("/flow-definitions");

    expect(await screen.findByRole("link", { name: "Default login" })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Minimal" })).not.toBeInTheDocument();
  });

  it("asks for the embedded user schema", async () => {
    const seen: string[] = [];
    server.use(
      http.get(FLOWS_URL, ({ request }) => {
        seen.push(new URL(request.url).searchParams.getAll("expand").join(","));
        return HttpResponse.json(listResponse());
      }),
    );
    await renderAt("/flow-definitions");
    await screen.findByRole("link", { name: "Default login" });
    expect(seen).toEqual(["user_schema"]);
  });

  it("loads the next page of flows on demand", async () => {
    const second = {
      ...DETAIL_RESPONSE,
      id: "flow_2",
      flow_definition: { ...DEFINITION, name: "second-login" },
      user_schema: SCHEMA_EMBED,
    };
    let asked: string | null = null;
    server.use(
      http.get(FLOWS_URL, ({ request }) => {
        const token = new URL(request.url).searchParams.get("page_token");
        asked = token;
        return token
          ? HttpResponse.json({ flow_definitions: [second] })
          : HttpResponse.json({ ...listResponse(), next_page_token: "tok_2" });
      }),
    );
    await renderAt("/flow-definitions");

    expect(await screen.findByRole("link", { name: "Default login" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Load more" }));

    expect(await screen.findByRole("link", { name: "Second login" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Default login" })).toBeInTheDocument();
    expect(asked).toBe("tok_2");
    expect(screen.queryByRole("button", { name: "Load more" })).not.toBeInTheDocument();
  });

  it("renders the error boundary when the request fails", async () => {
    // The loader error is *expected* here; silence React's error-boundary
    // dump and the router's route-match warning so passing runs stay quiet.
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => undefined);
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      server.use(
        http.get(FLOWS_URL, () =>
          HttpResponse.json(
            { code: "internal", message: "boom" },
            { status: 500, headers: { "x-request-id": "req_01TEST" } },
          ),
        ),
      );
      await renderAt("/flow-definitions");
      expect(await screen.findByText("Something went wrong")).toBeInTheDocument();
      expect(screen.getByText("Error 500")).toBeInTheDocument();
      expect(screen.getByText("Boom")).toBeInTheDocument();
      // The reference to quote is the request ID from the response; the code
      // would only repeat the sentence.
      expect(screen.getByText("req_01TEST")).toBeInTheDocument();
      expect(screen.queryByText("internal")).toBeNull();
      expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    } finally {
      errorSpy.mockRestore();
      warnSpy.mockRestore();
    }
  });
  it("leaves a refused project for Projects, without it", async () => {
    // A `?project=` the server refuses fails every scoped screen, and every
    // link keeps it: the way on must drop it, or it leads back here.
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => undefined);
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      server.use(
        http.get(FLOWS_URL, () =>
          HttpResponse.json({ code: "req.invalid", message: "invalid" }, { status: 400 }),
        ),
        http.get("http://localhost/api/v1/platform/users/me/projects", () =>
          HttpResponse.json({ projects: [] }),
        ),
      );
      const router = await renderAt("/flow-definitions", "proj_bad\\");
      const way = await screen.findByRole("link", { name: "Go to Projects" });
      expect(way.getAttribute("href")).not.toContain("project=");

      way.click();
      await vi.waitFor(() => expect(router.state.resolvedLocation?.pathname).toBe("/projects"));
      expect(router.state.resolvedLocation?.search).not.toHaveProperty("project");
    } finally {
      errorSpy.mockRestore();
      warnSpy.mockRestore();
    }
  });
});

describe("login flow detail", () => {
  // The canvas paints in the project's branding; none published by default.
  beforeEach(() => {
    server.use(http.get(BRANDING_URL, () => HttpResponse.json({ branding: [] })));
  });

  it("draws the canvas when the branding cannot be read", async () => {
    server.use(
      http.get(FLOW_URL, () => HttpResponse.json(DETAIL_RESPONSE)),
      http.get(SCHEMAS_URL, () => HttpResponse.json(schemasResponse())),
      http.get(BRANDING_URL, () =>
        HttpResponse.json({ code: "brand.permission_denied", message: "no" }, { status: 403 }),
      ),
    );
    await renderAt("/flow-definitions/flow_1");

    expect(
      await screen.findByRole("heading", { level: 2, name: "Flow diagram" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("article", { name: "Step identifier" })).toBeInTheDocument();
  });

  it("renders the steps table, the schema card and the flow id", async () => {
    server.use(
      http.get(FLOW_URL, () => HttpResponse.json(DETAIL_RESPONSE)),
      http.get(SCHEMAS_URL, () => HttpResponse.json(schemasResponse())),
    );
    await renderAt("/flow-definitions/flow_1");

    expect(await screen.findByRole("heading", { name: "Default login" })).toBeInTheDocument();
    // The first card says what the flow is for and names the schema it signs
    // into: the name opens it, and the revision it resolves to sits beside it.
    expect(screen.getByRole("heading", { level: 2, name: "Flow details" })).toBeInTheDocument();
    expect(screen.getByText("Login + Register")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Minimal" })).toHaveAttribute(
      "href",
      scopedPath("/schemas/sch_minimal"),
    );
    expect(screen.getByRole("link", { name: "Minimal schrev_1" })).toHaveAttribute(
      "href",
      scopedPath("/schemas/revisions/schrev_1"),
    );
    expect(screen.getByRole("table", { name: "Steps" })).toBeInTheDocument();
    expect(screen.getByText("flow_1")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy Flow ID" })).toBeInTheDocument();
    expect(screen.getByText("flowrev_1")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy Revision ID" })).toBeInTheDocument();
    expect(screen.getByText("Last change")).toBeInTheDocument();
    expect(screen.getByText(formatDate("2026-01-02T00:00:00Z"))).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "submit, passkey" })).toBeInTheDocument();
    // A terminal step collects nothing and offers nothing.
    expect(screen.getAllByRole("cell", { name: "—" })).toHaveLength(2);
    // The selected source tab controls the panel that shows the source.
    const json = screen.getByRole("tab", { name: "JSON", selected: true });
    expect(screen.getByRole("tabpanel")).toHaveAttribute("id", json.getAttribute("aria-controls"));
  });

  it("names the newest revision of the schema in the selected project", async () => {
    // The flow names its schema by objectType, which means the project's
    // newest revision of it, so the badge's lookup names both.
    const queries: URLSearchParams[] = [];
    server.use(
      http.get(FLOW_URL, () => HttpResponse.json(DETAIL_RESPONSE)),
      http.get("*/api/v1/projects/proj_other", () =>
        HttpResponse.json({ id: "proj_other", name: "Other project" }),
      ),
      http.get(SCHEMAS_URL, ({ request }) => {
        queries.push(scopedParams(request.url));
        return HttpResponse.json(schemasResponse());
      }),
    );
    await renderAt("/flow-definitions/flow_1", "proj_other");

    expect(await screen.findByRole("link", { name: "Minimal" })).toBeInTheDocument();
    expect(queries).toHaveLength(1);
    expect(queries[0]?.get("project_id")).toBe("proj_other");
    expect(queries[0]?.get("object_type")).toBe("human-user");
    expect(queries[0]?.get("limit")).toBe("1");
  });

  it("names the schema by its object type when the schema cannot be read", async () => {
    server.use(
      http.get(FLOW_URL, () => HttpResponse.json(DETAIL_RESPONSE)),
      http.get(SCHEMAS_URL, () =>
        HttpResponse.json({ code: "sch.permission_denied", message: "no" }, { status: 403 }),
      ),
    );
    await renderAt("/flow-definitions/flow_1");

    // The screen still renders, naming the schema as the flow does, with no
    // link or revision to offer.
    expect(await screen.findByRole("heading", { name: "Default login" })).toBeInTheDocument();
    expect(screen.queryByText("Minimal")).not.toBeInTheDocument();
    expect(screen.getByText("human-user")).toBeInTheDocument();
  });
});
