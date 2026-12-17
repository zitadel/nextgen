import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, describe, expect, expectTypeOf, it } from "vitest";

import { type BootstrappedProject, bootstrapProject } from "../../src/bootstrap";
import { APPLIED, SERVED } from "./helpers/bootstrap-api";

// Never resolved on the network: msw intercepts everything, and unhandled
// requests error out (a stray fetch would otherwise freeze sandboxed vitest).
const BASE = "http://zitadel-testing.invalid";

interface Captured {
  projectBody?: Record<string, unknown>;
  applyBody?: Record<string, unknown>;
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
  http.put(`${BASE}/api/v1/projects/:projectId/configuration`, async ({ request }) => {
    captured.applyBody = (await request.json()) as Record<string, unknown>;
    captured.applyAuth = request.headers.get("authorization");
    return HttpResponse.json(APPLIED);
  }),
  http.get(`${BASE}/api/v1/projects/:projectId/configuration`, () => HttpResponse.json(SERVED)),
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

    // One apply carries the schema, without $id (the server assigns the
    // opaque id), and the flow that names it, with the freshly minted
    // project secret as bearer.
    const bundle = captured.applyBody?.bundle as {
      schemas: Record<string, unknown>[];
      flow_definitions: Record<string, unknown>[];
    };
    expect(bundle.schemas).toHaveLength(1);
    expect(bundle.schemas[0]).not.toHaveProperty("$id");
    expect(bundle.schemas[0]).toMatchObject({ kind: "user-schema", objectType: "human-user" });
    expect(bundle.flow_definitions).toHaveLength(1);
    expect(bundle.flow_definitions[0]?.user_schema).toBe("human-user");
    expect(captured.applyAuth).toBe("Bearer secret_1");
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
