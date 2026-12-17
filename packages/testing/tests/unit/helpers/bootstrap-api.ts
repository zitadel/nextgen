import { http, HttpResponse } from "msw";

const REVISION = `sha256:${"a".repeat(64)}`;

/** The apply's answer: the bundle went live on the primary origin. */
export const APPLIED = {
  revision: REVISION,
  previous_revision: null,
  changed: true,
  dry_run: false,
  changes: [
    { kind: "flow_definition", handle: "login", change: "added" },
    { kind: "schema", handle: "human-user", change: "added" },
  ],
  origins: ["http://localhost:3000"],
};

/** What the project serves after the apply. */
export const SERVED = {
  revision: REVISION,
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
    http.put(`${base}/api/v1/projects/:projectId/configuration`, () => HttpResponse.json(APPLIED)),
    http.get(`${base}/api/v1/projects/:projectId/configuration`, () => HttpResponse.json(SERVED)),
  ];
}
