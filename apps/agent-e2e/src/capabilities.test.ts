import { describe, expect, it } from "vitest";

import { missing, pendingReason, probeCapabilities } from "./capabilities.ts";
import type { Zitadel } from "./zitadel.ts";

/** A server that lists some tools, accepts an application without the lanes' fields, and has no decision route. */
function server(
  tools: string[],
  accepts: (application: Record<string, unknown>) => boolean,
): Zitadel {
  return {
    url: "http://z",
    mcpUrl: "http://z/api/v1/mcp",
    tools: async () => tools,
    async call(_, tool, args = {}) {
      if (tool === "applyLoginConfig") {
        const body = args.body as { set: { applications: Array<Record<string, unknown>> } };
        const ok = accepts(body.set.applications[0] ?? {});
        return { ok, json: {}, text: ok ? "" : "rel.invalid" };
      }
      return { ok: true, json: { version: "rel_1" }, text: "" };
    },
    createProject: async () => ({ id: "proj_1", secret: "s" }),
    http: async () => ({ status: 200, json: {} }),
    status: async (_, path) => (path.includes("decisions") ? 401 : 404),
  };
}

describe("probeCapabilities", () => {
  it("finds what a server has and says why the rest is missing", async () => {
    const probed = await probeCapabilities(server(["listDelegations"], (app) => !("apis" in app)));
    expect(probed.get("delegations")?.present).toBe(true);
    expect(probed.get("decisions")).toMatchObject({
      present: true,
      evidence: "POST /api/v1/decisions answered 401",
    });
    expect(probed.get("approvals")?.present).toBe(false);
    expect(probed.get("apis")).toMatchObject({
      present: false,
      lane: "Attach",
      evidence: "applyLoginConfig refused rel.invalid",
    });
    const lacking = missing(probed, ["delegations", "apis", "team-connections"]);
    expect(lacking.map((found) => found.name)).toEqual(["apis", "team-connections"]);
    expect(pendingReason(lacking)).toMatch(
      /^pending: apis \(Attach lane: applyLoginConfig refused rel.invalid\); team-connections \(Enterprise lane/,
    );
  });

  it("refuses a capability name it does not know", async () => {
    const probed = await probeCapabilities(server([], () => true));
    expect(() => missing(probed, ["teleport"])).toThrow(/unknown capability teleport/);
  });
});
