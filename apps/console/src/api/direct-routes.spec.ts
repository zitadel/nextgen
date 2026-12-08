import { beforeEach, describe, expect, it } from "vitest";

import { DIRECT_CELL_HEADER, DirectRoutes, routeKey } from "./direct-routes";

const ORIGIN = window.location.origin;

/** A response, or what the sender throws in its place. */
type Answer = Response | Error | DOMException;

/** An answer a cell gave, naming `direct` as the cell that gives it directly. */
function fromCell(cell: string, direct?: string, status = 200): Response {
  const headers = new Headers({ "X-Zitadel-Served-Cell": cell });
  if (direct) headers.set(DIRECT_CELL_HEADER, direct);
  return new Response(status === 204 ? null : "{}", { status, headers });
}

/**
 * Routes over a sender that answers each request with the next of `answers`,
 * then as the nearest cell, and records what was sent.
 */
function routesAnswering(answers: Answer[] = []) {
  const sent: string[] = [];
  const send: typeof fetch = async (input, init) => {
    const request = input instanceof Request ? input : undefined;
    const url = new URL(request?.url ?? String(input), ORIGIN);
    sent.push(`${(init?.method ?? request?.method ?? "GET").toUpperCase()} ${url.pathname}`);
    const answer = answers.shift() ?? fromCell("us1");
    if (!(answer instanceof Response)) throw answer;
    return answer;
  };
  return { routes: new DirectRoutes(ORIGIN, send), sent };
}

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
});

describe("routeKey", () => {
  it("keys a project's resources apart, and anything else by its first segment", () => {
    expect(routeKey("GET", "/api/v1/projects/proj_1/users/user_1")).toBe(
      "GET projects/proj_1/users",
    );
    expect(routeKey("GET", "/api/v1/projects/proj_1/members")).toBe("GET projects/proj_1/members");
    expect(routeKey("GET", "/api/v1/projects/proj_1")).toBe("GET projects/proj_1/");
    expect(routeKey("POST", "/api/v1/projects")).toBe("POST projects");
    expect(routeKey("GET", "/api/v1/platform/users/me")).toBe("GET platform");
  });

  it("has none for a path outside the API", () => {
    expect(routeKey("GET", "/console/runtime.json")).toBeUndefined();
    expect(routeKey("GET", "/eu1/api/v1/platform/users/me")).toBeUndefined();
    expect(routeKey("GET", "/api/v1/")).toBeUndefined();
  });
});

describe("DirectRoutes", () => {
  it("sends a request as it is while no answer names a direct cell", async () => {
    const { routes, sent } = routesAnswering();

    await routes.fetch("/api/v1/projects/proj_1/users");
    await routes.fetch("/api/v1/projects/proj_1/users");

    expect(sent).toEqual([
      "GET /api/v1/projects/proj_1/users",
      "GET /api/v1/projects/proj_1/users",
    ]);
  });

  it("goes to the cell an answer named, for that resource only", async () => {
    const { routes, sent } = routesAnswering([fromCell("eu1", "eu1"), fromCell("eu1")]);

    await routes.fetch("/api/v1/projects/proj_1/users?limit=20");
    const res = await routes.fetch("/api/v1/projects/proj_1/users/user_1");
    await routes.fetch("/api/v1/projects/proj_1/members");
    await routes.fetch("/api/v1/projects/proj_2/users");

    expect(res.status).toBe(200);
    expect(sent).toEqual([
      "GET /api/v1/projects/proj_1/users",
      "GET /eu1/api/v1/projects/proj_1/users/user_1",
      "GET /api/v1/projects/proj_1/members",
      "GET /api/v1/projects/proj_2/users",
    ]);
  });

  it("keeps the query and the request's headers on the direct path", async () => {
    const seen: Array<{ url: URL; accept: string | null }> = [];
    const routes = new DirectRoutes(ORIGIN, async (input, init) => {
      const request = input instanceof Request ? input : undefined;
      seen.push({
        url: new URL(request?.url ?? String(input), ORIGIN),
        accept: new Headers(init?.headers ?? request?.headers).get("Accept"),
      });
      return fromCell("eu1", seen.length === 1 ? "eu1" : undefined);
    });
    const headers = { Accept: "application/json" };

    await routes.fetch("/api/v1/platform/users?limit=20");
    await routes.fetch("/api/v1/platform/users?limit=20", { headers });
    await routes.fetch(new Request(`${ORIGIN}/api/v1/platform/users?limit=20`, { headers }));

    for (const direct of seen.slice(1)) {
      expect(direct.url.pathname).toBe("/eu1/api/v1/platform/users");
      expect(direct.url.search).toBe("?limit=20");
      expect(direct.accept).toBe("application/json");
    }
  });

  it("follows the cell a direct answer names instead", async () => {
    const { routes, sent } = routesAnswering([fromCell("eu1", "eu1"), fromCell("us1", "us1")]);

    await routes.fetch("/api/v1/platform/users/me");
    await routes.fetch("/api/v1/platform/users/me");
    await routes.fetch("/api/v1/platform/users/me");

    expect(sent).toEqual([
      "GET /api/v1/platform/users/me",
      "GET /eu1/api/v1/platform/users/me",
      "GET /us1/api/v1/platform/users/me",
    ]);
  });

  it("drops a route no cell answers behind and sends a read again the plain way", async () => {
    // The second answer has no cell's header: a page, or a host's own 404.
    const { routes, sent } = routesAnswering([fromCell("eu1", "eu1"), new Response("<html>")]);

    await routes.fetch("/api/v1/platform/users/me");
    const res = await routes.fetch("/api/v1/platform/users/me");
    await routes.fetch("/api/v1/platform/users/me");

    expect(res.headers.get("X-Zitadel-Served-Cell")).toBe("us1");
    expect(sent).toEqual([
      "GET /api/v1/platform/users/me",
      "GET /eu1/api/v1/platform/users/me",
      "GET /api/v1/platform/users/me",
      "GET /api/v1/platform/users/me",
    ]);
  });

  it.each([421, 502, 503, 504])("drops a route whose cell answers %i", async (status) => {
    const { routes, sent } = routesAnswering([
      fromCell("eu1", "eu1"),
      fromCell("eu1", undefined, status),
    ]);

    await routes.fetch("/api/v1/platform/users/me");
    const res = await routes.fetch("/api/v1/platform/users/me");

    expect(res.status).toBe(200);
    expect(sent.slice(1)).toEqual([
      "GET /eu1/api/v1/platform/users/me",
      "GET /api/v1/platform/users/me",
    ]);
  });

  it("sends a read again the plain way when the direct cell cannot be reached", async () => {
    const { routes, sent } = routesAnswering([
      fromCell("eu1", "eu1"),
      new TypeError("Failed to fetch"),
    ]);

    await routes.fetch("/api/v1/platform/users/me");
    const res = await routes.fetch("/api/v1/platform/users/me");

    expect(res.status).toBe(200);
    expect(sent.slice(1)).toEqual([
      "GET /eu1/api/v1/platform/users/me",
      "GET /api/v1/platform/users/me",
    ]);
  });

  it("does not send an aborted read again, and keeps its route", async () => {
    const aborted = new AbortController();
    const { routes, sent } = routesAnswering([
      fromCell("eu1", "eu1"),
      new DOMException("aborted", "AbortError"),
    ]);

    await routes.fetch("/api/v1/platform/users/me");
    aborted.abort();
    await expect(
      routes.fetch("/api/v1/platform/users/me", { signal: aborted.signal }),
    ).rejects.toThrow("aborted");

    expect(sent).toHaveLength(2);
    expect(routes.cellFor("GET platform")).toBe("eu1");
  });

  it("sends a write directly only to a cell a read has reached", async () => {
    const { routes, sent } = routesAnswering([
      fromCell("eu1", "eu1"), // the write that learns its route
      fromCell("us1"), // the next write: no read has reached eu1 yet
      fromCell("eu1", "eu1"), // a read learns its route
      fromCell("eu1"), // and reaches eu1 by it
    ]);
    const write = { method: "POST", body: "{}" };

    await routes.fetch("/api/v1/projects/proj_1/users", write);
    await routes.fetch("/api/v1/projects/proj_1/users", write);
    await routes.fetch("/api/v1/projects/proj_1/users");
    await routes.fetch("/api/v1/projects/proj_1/users");
    await routes.fetch("/api/v1/projects/proj_1/users", write);

    expect(sent).toEqual([
      "POST /api/v1/projects/proj_1/users",
      "POST /api/v1/projects/proj_1/users",
      "GET /api/v1/projects/proj_1/users",
      "GET /eu1/api/v1/projects/proj_1/users",
      "POST /eu1/api/v1/projects/proj_1/users",
    ]);
  });

  it("never sends a write twice: a failed direct write is the caller's answer", async () => {
    const { routes, sent } = routesAnswering([
      fromCell("eu1", "eu1"),
      fromCell("eu1"),
      fromCell("eu1", "eu1"),
      fromCell("eu1", undefined, 503),
    ]);
    const write = { method: "POST", body: "{}" };

    await routes.fetch("/api/v1/platform/users");
    await routes.fetch("/api/v1/platform/users");
    await routes.fetch("/api/v1/platform/users", write);
    const res = await routes.fetch("/api/v1/platform/users", write);

    expect(res.status).toBe(503);
    expect(sent.filter((request) => request.startsWith("POST"))).toHaveLength(2);
    expect(routes.cellFor("POST platform")).toBeUndefined();
  });

  it("learns no route from a failure", async () => {
    const { routes, sent } = routesAnswering([fromCell("us1", "eu1", 502)]);

    await routes.fetch("/api/v1/platform/users/me");
    await routes.fetch("/api/v1/platform/users/me");

    expect(sent).toEqual(Array(2).fill("GET /api/v1/platform/users/me"));
  });

  it("takes nothing but a cell's id from the header", async () => {
    const { routes, sent } = routesAnswering([fromCell("eu1", "../evil"), fromCell("eu1", "EU1")]);

    await routes.fetch("/api/v1/platform/users/me");
    await routes.fetch("/api/v1/platform/users/me");
    await routes.fetch("/api/v1/platform/users/me");

    expect(sent).toEqual(Array(3).fill("GET /api/v1/platform/users/me"));
  });

  it("leaves a request to another origin, or outside the API, as it is", async () => {
    const { routes, sent } = routesAnswering([fromCell("eu1", "eu1"), fromCell("eu1", "eu1")]);

    await routes.fetch("https://other.test/api/v1/platform/users/me");
    await routes.fetch("https://other.test/api/v1/platform/users/me");
    await routes.fetch("/console/runtime.json");
    await routes.fetch("/console/runtime.json");

    expect(sent).toEqual([
      "GET /api/v1/platform/users/me",
      "GET /api/v1/platform/users/me",
      "GET /console/runtime.json",
      "GET /console/runtime.json",
    ]);
  });

  it("keeps a project's routes for the tab and the others for the browser", async () => {
    const { routes } = routesAnswering([fromCell("eu1", "eu1"), fromCell("eu1", "eu1")]);

    await routes.fetch("/api/v1/platform/users/me");
    await routes.fetch("/api/v1/projects/proj_1/users");

    expect(JSON.parse(localStorage.getItem("zitadel.console.direct-routes") ?? "")).toEqual({
      "GET platform": "eu1",
    });
    expect(
      JSON.parse(sessionStorage.getItem("zitadel.console.direct-routes.projects") ?? ""),
    ).toEqual({
      "GET projects/proj_1/users": "eu1",
    });

    // The next page starts with them, and ignores what is no cell's id.
    localStorage.setItem(
      "zitadel.console.direct-routes",
      JSON.stringify({ "GET platform": "eu1", "GET sessions": "not a cell", "GET teams": 7 }),
    );
    const next = routesAnswering([fromCell("eu1")]);
    await next.routes.fetch("/api/v1/platform/users/me");
    expect(next.sent).toEqual(["GET /eu1/api/v1/platform/users/me"]);
    expect(next.routes.cellFor("GET sessions")).toBeUndefined();
    expect(next.routes.cellFor("GET teams")).toBeUndefined();
  });

  it("starts without routes when the stored ones cannot be read", async () => {
    localStorage.setItem("zitadel.console.direct-routes", "{not json");
    const { routes, sent } = routesAnswering();

    await routes.fetch("/api/v1/platform/users/me");

    expect(sent).toEqual(["GET /api/v1/platform/users/me"]);
  });
});
