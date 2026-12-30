import { AuthPermissionDeniedError } from "@zitadel/api/generated/errors";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect } from "vitest";

import { createZitadel } from "../zitadel.js";

const EVENTS = "http://zitadel.test/api/v1/projects/proj_1/events";
const zitadel = createZitadel({ url: "http://zitadel.test", token: "token_ada" });
const project = { id: "proj_1" };

const AT = "2026-01-01T00:00:00Z";
const renamed = {
  id: "evt_1",
  event_type: "project.updated",
  occurred_at: AT,
  actor_id: "user_ada",
  request_id: "req_1",
  entity_type: "project",
  entity_id: "proj_1",
  payload: { name: "Shop" },
  metadata: { invoked_by: "console" },
};

describe("audit.list", () => {
  mockIt("says who did what, which way in, and what was refused", async ({ server }) => {
    server.use(
      http.get(EVENTS, () =>
        HttpResponse.json({
          events: [
            renamed,
            {
              ...renamed,
              id: "evt_2",
              event_type: "authz.denied",
              actor_id: "user_bob",
              payload: { operation_id: "updateProject" },
              metadata: { invoked_by: "mcp" },
            },
            { ...renamed, id: "evt_3", actor_id: null, metadata: undefined },
            {
              ...renamed,
              id: "evt_4",
              actor_id: "",
              request_id: null,
              entity_id: null,
              metadata: undefined,
            },
          ],
        }),
      ),
    );

    const at = new Date(AT);
    const target = { type: "project", id: "proj_1" };
    const action = "project.updated";
    expect(await zitadel.audit.list(project)).toEqual([
      { id: "evt_1", at, who: "user_ada", via: "console", action, target, denied: false },
      {
        id: "evt_2",
        at,
        who: "user_bob",
        via: "mcp",
        action: "updateProject",
        target,
        denied: true,
      },
      { id: "evt_3", at, via: "api", action, target, denied: false },
      { id: "evt_4", at, action, denied: false },
    ]);
  });

  mockIt("reads on until it has as many as asked, without the API requests", async ({ server }) => {
    const asked: string[] = [];
    server.use(
      http.get(EVENTS, ({ request }) => {
        const query = new URL(request.url).searchParams;
        asked.push(`${query.get("limit")} ${query.get("page_token")}`);
        expect(query.getAll("category")).toEqual(["admin", "entity", "authz"]);
        const events = Array(asked.length === 1 ? 100 : 30).fill(renamed);
        return HttpResponse.json({ events, next_page_token: "more" });
      }),
    );

    expect(await zitadel.audit.list(project, { limit: 130 })).toHaveLength(130);
    expect(asked).toEqual(["100 null", "30 more"]);
  });

  mockIt("rejects when the person may not read it", async ({ server }) => {
    server.use(
      http.get(EVENTS, () =>
        HttpResponse.json({ code: "auth.permission_denied", message: "no" }, { status: 403 }),
      ),
    );
    await expect(zitadel.audit.list(project)).rejects.toBeInstanceOf(AuthPermissionDeniedError);
  });
});
