import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { scopedPath } from "@/test/project-scope.fixture";
import { server } from "@/test/msw";
import { createAppRouter } from "@/router";

// The `_authed` layout guards every screen behind `GET /sessions/me`
// (Console ADR 0003); mock the auth module so routes render as signed in.
vi.mock("@/auth/session", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/auth/session")>();
  const { makeTestSession } = await import("@/test/session.fixture");
  return { ...actual, fetchSession: vi.fn(async () => makeTestSession()) };
});

const PROJECT_ID = "proj_1";

// The project, its role assignments and its variables, which the page reads beside the sign-up rules. The
// person can act on the project, so the switcher names it from their list.
beforeEach(() =>
  server.use(
    http.get(`http://localhost/api/v1/projects/${PROJECT_ID}`, () =>
      HttpResponse.json({
        id: PROJECT_ID,
        name: "River",
        origins: [],
        created_at: "2026-07-08T09:00:00Z",
        updated_at: "2026-07-08T09:00:00Z",
      }),
    ),
    http.post(`http://localhost/api/v1/projects/:projectId/role_assignments/query`, () =>
      HttpResponse.json({ role_assignments: [] }),
    ),
    http.get("http://localhost/api/v1/projects/:id/members", () =>
      HttpResponse.json({ members: [] }),
    ),
    http.get(`http://localhost/api/v1/projects/:projectId/variables`, () => HttpResponse.json({})),
    http.get("http://localhost/api/v1/platform/users/me/projects", () =>
      HttpResponse.json({ projects: [{ id: PROJECT_ID, name: "River" }] }),
    ),
  ),
);

const API = "http://localhost/api/v1";

const PROJECT = `${API}/projects/${PROJECT_ID}`;

/** The project's primary origins serving a sign-up, and the writes it takes. */
function serveSignup(password: Record<string, unknown> = { min_length: 15, history_depth: 4 }) {
  const writes: Record<string, unknown> = {};
  const write = (path: string, answer: object) =>
    http.post(`${PROJECT}/${path}`, async ({ request }) => {
      writes[path] = await request.json();
      return HttpResponse.json(answer, { status: 201 });
    });
  const flow = {
    name: "default-login",
    user_schema: "human-user",
    purposes: { login: "identifier", register: "register" },
    steps: [
      { name: "identifier", fields: ["email"] },
      { name: "register", fields: ["email", "nickname"] },
    ],
  };
  const schema = {
    objectType: "human-user",
    kind: "user-schema",
    "x-identifier": "email",
    properties: { email: { type: "string" }, nickname: { type: "string", title: "Nickname" } },
    required: ["email"],
  };
  server.use(
    http.get(`${PROJECT}/deployments`, () =>
      HttpResponse.json({
        deployments: [
          {
            id: "dep_1",
            project_id: PROJECT_ID,
            release_id: "rel_1",
            kind: "primary",
            targets: [{ origin: "https://app.acme.com" }],
            status: "live",
            deployed_at: "2026-10-20T10:30:00Z",
            metadata: { reason: "deploy", message: null, rollback_to: null, deployed_by: null },
            release: {
              id: "rel_1",
              project_id: PROJECT_ID,
              content_hash: `sha256:${"0".repeat(64)}`,
              metadata: { created_at: "2026-10-20T10:00:00Z" },
              revoked_at: null,
              pointers: [
                { kind: "flow_definition", handle: "default-login", revision_id: "flow_1" },
                { kind: "schema", handle: "human-user", revision_id: "sch_1" },
                { kind: "policy", handle: "password", revision_id: "polrev_1" },
              ],
            },
          },
        ],
        next_page_token: null,
      }),
    ),
    http.get(`${PROJECT}/flow_definitions/flow_1`, () =>
      HttpResponse.json({ id: "flow_1", flow_definition: flow }),
    ),
    http.get(`${PROJECT}/schemas/sch_1`, () =>
      HttpResponse.json({ id: "sch_1", schema, metadata: {} }),
    ),
    http.get(`${PROJECT}/policies/revisions/polrev_1`, () =>
      HttpResponse.json({ revision_id: "polrev_1", policy: "password", config: password }),
    ),
    write("schemas", { id: "sch_2" }),
    write("flow_definitions", { id: "flow_2" }),
    write("policies", { revision_id: "polrev_2" }),
    write("releases", { id: "rel_2" }),
    write("deployments", { id: "dep_2" }),
  );
  return writes;
}

async function renderSignup() {
  const router = createAppRouter({
    history: createMemoryHistory({ initialEntries: [scopedPath("/project", PROJECT_ID)] }),
  });
  render(<RouterProvider router={router} />);
  return within(await screen.findByRole("region", { name: "Sign-up" }));
}

describe("project sign-up", () => {
  it("shows what the live sign-up asks for and its password rules", async () => {
    serveSignup();
    const card = await renderSignup();

    const [email, nickname] = card.getAllByRole("listitem");
    expect(email).toHaveTextContent("email Required");
    expect(nickname).toHaveTextContent("Nickname Optional");
    expect(card.getByLabelText("Minimum password length")).toHaveValue(15);
    expect(card.getByText("Prevent reuse of the last 4 passwords")).toBeInTheDocument();
  });

  it("asks for a new field and deploys it", async () => {
    const writes = serveSignup();
    const user = userEvent.setup();
    const card = await renderSignup();

    await user.type(card.getByLabelText("Field name"), "company_name");
    await user.click(card.getByLabelText("Required"));
    await user.click(card.getByRole("button", { name: "Add field" }));

    await waitFor(() => expect(writes.deployments).toBeDefined());
    expect(writes.flow_definitions).toMatchObject({
      flow_definition: {
        steps: [{ fields: ["email"] }, { fields: ["email", "nickname", "company_name"] }],
      },
    });
    expect(writes.schemas).toMatchObject({ required: ["email", "company_name"] });
    expect(writes.deployments).toMatchObject({
      release_id: "rel_2",
      expected_deployment_id: "dep_1",
    });
  });

  it("changes the minimum password length alone", async () => {
    const writes = serveSignup();
    const user = userEvent.setup();
    const card = await renderSignup();

    const length = card.getByLabelText("Minimum password length");
    await user.clear(length);
    await user.type(length, "12");
    await user.click(card.getByRole("button", { name: "Save minimum password length" }));

    await waitFor(() => expect(writes.deployments).toBeDefined());
    expect(writes.policies).toEqual({
      policy: "password",
      config: { min_length: 12, history_depth: 4 },
    });
    expect(writes.schemas).toBeUndefined();
  });

  it("stops asking for a field, but not for what people sign in with", async () => {
    const writes = serveSignup();
    const user = userEvent.setup();
    const card = await renderSignup();

    await user.click(card.getByRole("button", { name: "Stop asking for email" }));
    expect(await card.findByText(/people sign in with it/)).toBeInTheDocument();
    expect(writes).toEqual({});

    await user.click(card.getByRole("button", { name: "Stop asking for Nickname" }));
    await waitFor(() => expect(writes.deployments).toBeDefined());
    expect(writes.flow_definitions).toMatchObject({
      flow_definition: { steps: [{}, { fields: ["email"] }] },
    });
  });

  it("shows no rule as what is then allowed", async () => {
    serveSignup({});
    const card = await renderSignup();

    expect(card.getByLabelText("Minimum password length")).toHaveValue(null);
    expect(card.getByText("Reuse allowed")).toBeInTheDocument();
  });

  it("says nothing is deployed when the primary origins serve nothing", async () => {
    server.use(
      http.get(`${PROJECT}/deployments`, () =>
        HttpResponse.json({ deployments: [], next_page_token: null }),
      ),
    );
    const card = await renderSignup();

    expect(card.getByText(/^Nothing is deployed/)).toBeInTheDocument();
  });

  it("keeps the page when the rules cannot be read, and shows the refusal in the card", async () => {
    serveSignup();
    server.use(
      http.get(`${PROJECT}/policies/revisions/polrev_1`, () =>
        HttpResponse.json(
          { code: "internal", message: "policy store unavailable" },
          { status: 500 },
        ),
      ),
    );
    const card = await renderSignup();

    expect(screen.getByRole("heading", { name: "River" })).toBeInTheDocument();
    expect(card.getByText("Policy store unavailable")).toBeInTheDocument();
  });
});
