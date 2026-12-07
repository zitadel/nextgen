import { afterEach, describe, expect, it, vi } from "vitest";

import { AUTHZ_REVISION_HEADER, requestProject, ticketable, withCellTickets } from "./cell-ticket";

const origin = window.location.origin;

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

describe("requestProject", () => {
  it("reads the path or the query", () => {
    expect(requestProject(new URL(`${origin}/api/v1/projects/proj_A/users/query`))).toBe("proj_A");
    expect(requestProject(new URL(`${origin}/api/v1/teams/query?project_id=proj_B`))).toBe(
      "proj_B",
    );
    expect(requestProject(new URL(`${origin}/api/v1/teams/query`))).toBeUndefined();
  });
});

describe("ticketable", () => {
  it("takes reads of a project only", () => {
    expect(ticketable("GET", new URL(`${origin}/api/v1/events?project_id=proj_A`))).toBe(true);
    expect(ticketable("POST", new URL(`${origin}/api/v1/teams/query`))).toBe(true);
    expect(ticketable("POST", new URL(`${origin}/api/v1/teams`))).toBe(false);
    expect(ticketable("PATCH", new URL(`${origin}/api/v1/teams/t`))).toBe(false);
    expect(ticketable("GET", new URL(`${origin}/api/v1/users/me/projects`))).toBe(false);
    expect(ticketable("GET", new URL(`${origin}/api/v1/platform/me`))).toBe(false);
  });
});

describe("withCellTickets", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("sends a project's read with its ticket, once fetched", async () => {
    const minted = vi.fn(async () =>
      json({ ticket: "zct_eu1_x.y", cell: "eu1", expires_at: Date.now() / 1000 + 300 }),
    );
    vi.stubGlobal("fetch", minted);
    const next = vi.fn(async (_i: RequestInfo | URL, _init?: RequestInit) => json({ items: [] }));
    const f = withCellTickets(next as unknown as typeof fetch, "", origin, () => "proj_platform");
    await f(`${origin}/api/v1/teams/query?project_id=proj_A`, { method: "POST", body: "{}" });
    await f(`${origin}/api/v1/events?project_id=proj_A`);
    expect(minted).toHaveBeenCalledTimes(1);
    const sent = new Headers(next.mock.calls[1]?.[1]?.headers);
    expect(sent.get("Authorization")).toBe("Bearer zct_eu1_x.y");
  });

  it("leaves writes, the console's own project and projects without a ticket alone", async () => {
    const minted = vi.fn(async () => json({ code: "cell.not_in_cell" }, 404));
    vi.stubGlobal("fetch", minted);
    const next = vi.fn(async (_i: RequestInfo | URL, _init?: RequestInit) => json({}));
    const f = withCellTickets(next as unknown as typeof fetch, "", origin, () => "proj_platform");
    await f(`${origin}/api/v1/teams?project_id=proj_A`, { method: "POST", body: "{}" });
    await f(`${origin}/api/v1/projects/proj_platform`);
    await f(`${origin}/api/v1/events?project_id=proj_C`);
    await f(`${origin}/api/v1/events?project_id=proj_C`);
    expect(minted).toHaveBeenCalledTimes(1);
    for (const call of next.mock.calls) {
      expect(new Headers(call[1]?.headers).has("Authorization")).toBe(false);
    }
  });

  it("drops a refused ticket and sends the request the usual way", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        json({ ticket: "zct_eu1_x.y", cell: "eu1", expires_at: Date.now() / 1000 + 300 }),
      ),
    );
    const next = vi
      .fn(async (_i: RequestInfo | URL, _init?: RequestInit) => json({}))
      .mockResolvedValueOnce(json({ code: "auth.unauthorized" }, 401));
    const f = withCellTickets(next as unknown as typeof fetch, "", origin, () => "");
    const res = await f(`${origin}/api/v1/events?project_id=proj_A`);
    expect(res.status).toBe(200);
    expect(next).toHaveBeenCalledTimes(2);
    expect(new Headers(next.mock.calls[1]?.[1]?.headers).has("Authorization")).toBe(false);
  });

  it("sends the newest authz revision a write answered with each ticket read", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        json({ ticket: "zct_eu1_x.y", cell: "eu1", expires_at: Date.now() / 1000 + 300 }),
      ),
    );
    const next = vi.fn(async (_i: RequestInfo | URL, init?: RequestInit) => {
      if (init?.method === "POST" && !String(_i).endsWith("/query")) {
        return new Response("{}", {
          status: 201,
          headers: { [AUTHZ_REVISION_HEADER]: "1800000000123" },
        });
      }
      return json({});
    });
    const f = withCellTickets(next as unknown as typeof fetch, "", origin, () => "");
    await f(`${origin}/api/v1/events?project_id=proj_A`);
    expect(new Headers(next.mock.calls[0]?.[1]?.headers).has(AUTHZ_REVISION_HEADER)).toBe(false);
    await f(`${origin}/api/v1/grants`, { method: "POST", body: "{}" });
    await f(`${origin}/api/v1/events?project_id=proj_A`);
    expect(new Headers(next.mock.calls[2]?.[1]?.headers).get(AUTHZ_REVISION_HEADER)).toBe(
      "1800000000123",
    );
  });
});
