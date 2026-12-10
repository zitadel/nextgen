import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, expectTypeOf, it } from "vitest";

import { type BootstrappedProject, bootstrapProject } from "../../src/bootstrap";

// Never resolved on the network: msw intercepts everything, and unhandled
// requests error out (a stray fetch would otherwise freeze sandboxed vitest).
const BASE = "http://zitadel-testing.invalid";

interface Captured {
  projectBody?: Record<string, unknown>;
  applyBody?: { set: Record<string, Record<string, unknown>[]> };
  applyAuth?: string | null;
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
  http.put(`${BASE}/api/v1/login_config`, async ({ request }) => {
    captured.applyBody = (await request.json()) as Captured["applyBody"];
    captured.applyAuth = request.headers.get("authorization");
    return HttpResponse.json({
      version: "rel_1",
      resources: [
        { kind: "schema", handle: "human-user", revision_id: "sch_1" },
        { kind: "flow_definition", handle: "login", revision_id: "flowdef_1" },
      ],
    });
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
      flowId: "flowdef_1",
    });

    expect(captured.projectBody).toMatchObject({
      name: "zitadel-testing",
      origins: [{ pattern: "http://localhost:3002", kind: "primary" }],
      seed_defaults: false,
    });

    // One apply sets the schema without $id (the server assigns the opaque
    // id) and the flow, with the freshly minted project secret as bearer.
    expect(captured.applyAuth).toBe("Bearer secret_1");
    const [schema] = captured.applyBody?.set.schemas ?? [];
    expect(schema).not.toHaveProperty("$id");
    expect(schema).toMatchObject({ objectType: "human-user" });
    const [flowDefinition] = captured.applyBody?.set.flow_definitions ?? [];
    expect(flowDefinition?.user_schema).toBe("human-user");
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
