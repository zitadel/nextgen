import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, expectTypeOf, it } from "vitest";

import { DEFAULT_FLOW_SCHEMA_URI } from "@zitadel/config/defaults";

import { type BootstrappedProject, bootstrapProject } from "../../src/bootstrap";

// Never resolved on the network: msw intercepts everything, and unhandled
// requests error out (a stray fetch would otherwise freeze sandboxed vitest).
const BASE = "http://zitadel-testing.invalid";

interface Captured {
  projectBody?: Record<string, unknown>;
  schemaBody?: Record<string, unknown>;
  schemaAuth?: string | null;
  flowBody?: Record<string, unknown>;
  flowAuth?: string | null;
  releaseBody?: Record<string, unknown>;
  deploymentBody?: Record<string, unknown>;
}

const captured: Captured = {};

const server = setupServer(
  http.post(`${BASE}/api/v1/projects`, async ({ request }) => {
    captured.projectBody = (await request.json()) as Record<string, unknown>;
    return HttpResponse.json(
      {
        id: "proj_1",
        name: "zitadel-testing",
        project_secret: "secret_1",
        preview_secret: "preview_1",
        origins: [],
        created_at: "2026-01-01T00:00:00Z",
      },
      { status: 201 },
    );
  }),
  http.post(`${BASE}/api/v1/projects/:projectId/schemas`, async ({ request }) => {
    captured.schemaBody = (await request.json()) as Record<string, unknown>;
    captured.schemaAuth = request.headers.get("authorization");
    return HttpResponse.json({ id: "sch_1", revision_id: "schrev_1" }, { status: 201 });
  }),
  http.post(`${BASE}/api/v1/projects/:projectId/flow_definitions`, async ({ request }) => {
    captured.flowBody = (await request.json()) as Record<string, unknown>;
    captured.flowAuth = request.headers.get("authorization");
    return HttpResponse.json({ id: "flowdef_1", revision_id: "flowdefrev_1" }, { status: 201 });
  }),
  http.post(`${BASE}/api/v1/projects/:projectId/releases`, async ({ request }) => {
    captured.releaseBody = (await request.json()) as Record<string, unknown>;
    return HttpResponse.json({ id: "rel_1" }, { status: 201 });
  }),
  http.post(`${BASE}/api/v1/projects/:projectId/deployments`, async ({ request }) => {
    captured.deploymentBody = (await request.json()) as Record<string, unknown>;
    return HttpResponse.json({ id: "dep_1" }, { status: 201 });
  }),
);

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => {
  server.resetHandlers();
  for (const key of Object.keys(captured) as (keyof Captured)[]) {
    delete captured[key];
  }
});
afterAll(() => server.close());

describe("bootstrapProject", () => {
  it("creates project, schema, and flow in setup order", async () => {
    const result = await bootstrapProject({
      baseUrl: BASE,
      appOrigins: ["http://localhost:3002"],
    });

    expect(result).toEqual({
      projectId: "proj_1",
      projectSecret: "secret_1",
      previewSecret: "preview_1",
      schemaId: "sch_1",
      schemaRevisionId: "schrev_1",
      flowId: "flowdef_1",
    });

    expect(captured.projectBody).toMatchObject({
      name: "zitadel-testing",
      origins: [{ pattern: "http://localhost:3002", kind: "primary" }],
      seed_defaults: false,
    });

    // Schema uploads without $id (the server assigns the opaque id) and with
    // the freshly minted project secret as bearer.
    expect(captured.schemaBody).not.toHaveProperty("$id");
    expect(captured.schemaBody).toMatchObject({ objectType: "human-user" });
    expect(captured.schemaAuth).toBe("Bearer secret_1");

    const flowDefinition = captured.flowBody?.flow_definition as Record<string, unknown>;
    expect(captured.flowBody).toMatchObject({
      schema_uri: DEFAULT_FLOW_SCHEMA_URI,
    });
    expect(flowDefinition.user_schema).toBe("human-user");
    expect(captured.flowAuth).toBe("Bearer secret_1");
    expect(captured.releaseBody).toMatchObject({
      pointers: [
        { kind: "schema", revision_id: "schrev_1" },
        { kind: "flow_definition", revision_id: "flowdefrev_1" },
      ],
    });
    expect(captured.deploymentBody).toMatchObject({
      release_id: "rel_1",
      targets: "primary",
    });
  });

  it("lists a loopback primary origin when no app origin is given", async () => {
    await bootstrapProject({ baseUrl: BASE });

    expect(captured.projectBody).toMatchObject({
      origins: [{ pattern: "http://localhost:3000", kind: "primary" }],
    });
  });

  it("propagates API errors with status", async () => {
    server.use(
      http.post(`${BASE}/api/v1/projects`, () =>
        HttpResponse.json({ code: "req.invalid", message: "nope" }, { status: 400 }),
      ),
    );
    await expect(bootstrapProject({ baseUrl: BASE })).rejects.toMatchObject({ status: 400 });
  });

  it("types the preview secret as always there, as the server always issues one", () => {
    expectTypeOf<BootstrappedProject["previewSecret"]>().toEqualTypeOf<string>();
  });
});
