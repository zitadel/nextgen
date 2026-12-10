import { createHmac } from "node:crypto";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ZitadelInvalidSignature } from "../errors";
import { createZitadelResource } from "../resource";
import { fakeProject } from "./testing";

afterEach(() => {
  vi.unstubAllGlobals();
});

const SECRET = "whsec_test";

// A delivery as the server's webhook destination sends one (internal/audit/destination_delivery.go):
// `{"events": [...]}` signed `t=<unix>,v1=<hex HMAC-SHA256 of "t.body">`.
const closed = {
  id: "evt_1",
  project_id: "proj_shop",
  event_type: "authz.approval.closed",
  category: "authz",
  occurred_at: "2026-12-10T05:02:00.123Z",
  created_at: "2026-12-10T05:02:00.123Z",
  client_id: "",
  correlation_id: "dec_1",
  entity_type: "approval",
  entity_id: "apv_1",
  payload: { decision_id: "dec_1", status: "granted" },
};

function delivery(
  events: unknown[],
  {
    secret = SECRET,
    at = Math.floor(Date.now() / 1000),
    body,
  }: { secret?: string; at?: number; body?: string } = {},
): Request {
  const raw = JSON.stringify({ events });
  const mac = createHmac("sha256", secret).update(`${at}.${raw}`).digest("hex");
  return new Request("https://shop.test/zitadel/events", {
    method: "POST",
    headers: { "content-type": "application/json", "zitadel-signature": `t=${at},v1=${mac}` },
    body: body ?? raw,
  });
}

function resource() {
  const project = fakeProject();
  return createZitadelResource({ issuer: project.issuer, resource: project.resource });
}

describe("verifyEvents", () => {
  it("reads the events of a delivery the destination signed", async () => {
    await expect(resource().verifyEvents(delivery([closed]), { secret: SECRET })).resolves.toEqual([
      {
        id: "evt_1",
        type: "authz.approval.closed",
        category: "authz",
        occurredAt: new Date("2026-12-10T05:02:00.123Z"),
        correlationId: "dec_1",
        entityType: "approval",
        entityId: "apv_1",
        payload: { decision_id: "dec_1", status: "granted" },
      },
    ]);
  });

  it.each([
    ["another secret", () => delivery([closed], { secret: "whsec_other" })],
    ["a changed body", () => delivery([closed], { body: JSON.stringify({ events: [] }) })],
    [
      "a signature older than five minutes",
      () => delivery([closed], { at: Math.floor(Date.now() / 1000) - 301 }),
    ],
    [
      "no signature",
      () => new Request("https://shop.test/zitadel/events", { method: "POST", body: "{}" }),
    ],
  ])("refuses a delivery with %s", async (_, request) => {
    await expect(resource().verifyEvents(request(), { secret: SECRET })).rejects.toBeInstanceOf(
      ZitadelInvalidSignature,
    );
  });

  it.each([
    ["is not JSON", "not json"],
    ["holds no events", "null"],
  ])("refuses a signed delivery that %s", async (_, raw) => {
    const at = Math.floor(Date.now() / 1000);
    const mac = createHmac("sha256", SECRET).update(`${at}.${raw}`).digest("hex");
    const request = new Request("https://shop.test/zitadel/events", {
      method: "POST",
      headers: { "zitadel-signature": `t=${at},v1=${mac}` },
      body: raw,
    });
    await expect(resource().verifyEvents(request, { secret: SECRET })).rejects.toBeInstanceOf(
      ZitadelInvalidSignature,
    );
  });

  it("takes an older signature within a wider tolerance", async () => {
    const request = delivery([closed], { at: Math.floor(Date.now() / 1000) - 600 });
    await expect(
      resource().verifyEvents(request, { secret: SECRET, toleranceMs: 900_000 }),
    ).resolves.toHaveLength(1);
  });
});
