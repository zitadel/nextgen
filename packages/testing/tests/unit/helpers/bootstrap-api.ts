import { http, HttpResponse } from "msw";

const VERSION = "dep_1";

/** The apply's answer: the bundle went live on the primary origin. */
export const APPLIED = {
  version: VERSION,
  live: true,
  changed: true,
  changes: [
    { kind: "flow_definition", handle: "login", change: "added" },
    { kind: "schema", handle: "human-user", change: "added" },
  ],
  resources: ["flow_definition/login", "schema/human-user"],
  origins: ["http://localhost:3000"],
  warnings: [],
};

/** What the project serves after the apply. */
export const SERVED = {
  version: VERSION,
  applied_at: "2026-01-01T00:00:00Z",
  message: null,
  git_sha: null,
  git_dirty: false,
  resources: [
    { kind: "flow_definition", handle: "login", revision_id: "flowdef_1" },
    { kind: "schema", handle: "human-user", revision_id: "sch_1" },
  ],
};

/**
 * msw handlers answering the bootstrap calls `startLocalZitadel` makes
 * against `base`: one project and the configuration applied to it, with
 * fixed ids.
 */
export function bootstrapHandlers(base: string) {
  return [
    http.post(`${base}/api/v1/projects`, () =>
      HttpResponse.json(
        { id: "proj_1", project_secret: "secret_1", preview_secret: "preview_1" },
        { status: 201 },
      ),
    ),
    http.post(`${base}/api/v1/projects/:projectId/apply`, () => HttpResponse.json(APPLIED)),
    http.get(`${base}/api/v1/projects/:projectId/configuration`, () => HttpResponse.json(SERVED)),
  ];
}
