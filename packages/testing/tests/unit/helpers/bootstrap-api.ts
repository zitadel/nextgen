import { http, HttpResponse, passthrough } from "msw";

/**
 * msw handlers answering the bootstrap calls `startLocalZitadel` makes
 * against `base`: one project and one login config apply holding its
 * schema and flow definition, with fixed ids.
 */
export function bootstrapHandlers(base: string) {
  return [
    // The fake server binary answers its own readiness, so a boot waits for it.
    http.get(`${base}/readyz`, () => passthrough()),
    http.post(`${base}/api/v1/projects`, () =>
      HttpResponse.json(
        { id: "proj_1", project_secret: "secret_1", preview_secret: "preview_1" },
        { status: 201 },
      ),
    ),
    http.put(`${base}/api/v1/login_config`, () =>
      HttpResponse.json({
        version: "rel_1",
        resources: [
          { kind: "schema", handle: "human-user", revision_id: "sch_1" },
          { kind: "flow_definition", handle: "login", revision_id: "flowdef_1" },
        ],
      }),
    ),
  ];
}
