import { describe, expect, it } from "vitest";

import { describeEvent, WATCHED } from "./claude-issued.ts";

describe("describeEvent", () => {
  it("names who got a token, by which grant and for what", () => {
    expect(
      describeEvent({
        id: "evt_1",
        event_type: "auth.token.issued",
        occurred_at: "2026-12-10T01:00:00.123Z",
        user_id: "user_1",
        client_id: "https://claude.ai/oauth/claude-code-client-metadata",
        delegation_type: "id_jag",
        payload: { scopes: ["orders.read", "refunds.write"], resource: "https://shop/mcp" },
      }),
    ).toBe(
      "2026-12-10T01:00:00Z  auth.token.issued  user=user_1  client=https://claude.ai/oauth/claude-code-client-metadata  delegation_type=id_jag  resource=https://shop/mcp  scopes=orders.read refunds.write",
    );
  });

  it("leaves out what the event does not say", () => {
    expect(
      describeEvent({ id: "evt_2", event_type: "authz.delegation.created", payload: null }),
    ).toBe("  authz.delegation.created");
  });
});

describe("WATCHED", () => {
  it.each([
    ["auth.token.issued", true],
    ["auth.check.failed", true],
    ["authz.delegation.created", true],
    ["authz.decision.asked", true],
    ["team.trusted_issuer.updated", true],
    ["user.created", false],
    ["session.established", false],
  ])("%s is watched: %s", (type, watched) => {
    expect(WATCHED.test(type)).toBe(watched);
  });
});
