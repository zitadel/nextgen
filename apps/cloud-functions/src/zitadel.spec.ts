import { type SetupServer, it } from "@zitadel/api-mock/vitest";
import { http } from "msw";
import { afterEach, describe, expect, vi } from "vitest";

import { liveDirectory } from "./zitadel";

const SERVER = "https://cloud.example";
const COOKIE = "__Host-zitadel_session=s";

/**
 * Zitadel answering by path and query: a body as JSON, a number as a bare status. Every request it
 * receives is kept, so a test reads what the functions sent.
 *
 * @param server - The test's MSW server, from the `server` fixture.
 * @param answers - The answers, by the request's path and query.
 * @returns The requests that arrived, oldest first.
 */
function serve(server: SetupServer, answers: Record<string, unknown>): Request[] {
  const received: Request[] = [];
  server.use(
    http.get(`${SERVER}/api/v1/*`, ({ request }) => {
      received.push(request.clone());
      const url = new URL(request.url);
      const answer = answers[`${url.pathname}${url.search}`];
      if (answer === undefined) return new Response(null, { status: 404 });
      return typeof answer === "number"
        ? new Response(null, { status: answer })
        : Response.json(answer);
    }),
  );
  return received;
}

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("the person calling", () => {
  it("is the one Zitadel says the cookie is, asked past a preview's protection", async ({
    server,
  }) => {
    vi.stubEnv("VERCEL_AUTOMATION_BYPASS_SECRET", "bypass");
    const [request] = serve(server, {
      "/api/v1/platform/users/me": {
        id: "user_1",
        attributes: { email: "ada@example.com", name: "Ada" },
        identifier: "ada@example.com",
        display: "Ada",
      },
    });
    expect(await liveDirectory(SERVER).caller(COOKIE)).toEqual({
      user_id: "user_1",
      email: "ada@example.com",
      display: "Ada",
    });
    expect(request?.headers.get("cookie")).toBe(COOKIE);
    expect(request?.headers.get("x-vercel-protection-bypass")).toBe("bypass");
  });

  it("is no one when Zitadel answers 401, as for an anonymous session", async ({ server }) => {
    serve(server, { "/api/v1/platform/users/me": 401 });
    expect(await liveDirectory(SERVER).caller(COOKIE)).toBeUndefined();
  });

  it("is never taken for no one when Zitadel fails", async ({ server }) => {
    serve(server, { "/api/v1/platform/users/me": 500 });
    await expect(liveDirectory(SERVER).caller(COOKIE)).rejects.toThrow(/500/);
  });
});

/** One membership of `GET /platform/users/me/teams`, joined on the given day of 2026. */
function membership(
  id: string,
  membership_status: string,
  day: string,
  { role, personal = false }: { role?: string; personal?: boolean } = { role: "admin" },
) {
  return {
    id,
    name: id,
    membership_status,
    personal,
    ...(role ? { role } : {}),
    created_at: `2026-${day}T00:00:00Z`,
  };
}

describe("the person's teams", () => {
  it("are the active memberships they admin on every page, the personal one as the server names it", async ({
    server,
  }) => {
    serve(server, {
      "/api/v1/platform/users/me/teams?limit=100": {
        teams: [
          membership("team_shared", "active", "09-01"),
          membership("team_p", "pending", "10-03"),
        ],
        next_page_token: "next",
      },
      "/api/v1/platform/users/me/teams?limit=100&page_token=next": {
        teams: [membership("team_own", "active", "10-01", { role: "admin", personal: true })],
      },
    });
    expect(await liveDirectory(SERVER).administeredTeams(COOKIE)).toEqual([
      {
        id: "team_shared",
        name: "team_shared",
        personal: false,
        joined_at: "2026-09-01T00:00:00Z",
      },
      { id: "team_own", name: "team_own", personal: true, joined_at: "2026-10-01T00:00:00Z" },
    ]);
  });

  it("leave out the teams they only edit, view or hold no role on", async ({ server }) => {
    serve(server, {
      "/api/v1/platform/users/me/teams?limit=100": {
        teams: [
          membership("team_editor", "active", "09-01", { role: "editor" }),
          membership("team_viewer", "active", "09-02", { role: "viewer" }),
          membership("team_none", "active", "09-03", {}),
          membership("team_own", "active", "10-01", { role: "admin", personal: true }),
        ],
      },
    });
    expect(await liveDirectory(SERVER).administeredTeams(COOKIE)).toEqual([
      { id: "team_own", name: "team_own", personal: true, joined_at: "2026-10-01T00:00:00Z" },
    ]);
  });

  it("are never taken for none when the server predates team roles", async ({ server }) => {
    serve(server, {
      "/api/v1/platform/users/me/teams?limit=100": {
        teams: [
          {
            id: "team_a",
            name: "team_a",
            membership_status: "active",
            created_at: "2026-10-01T00:00:00Z",
          },
        ],
      },
    });
    await expect(liveDirectory(SERVER).administeredTeams(COOKIE)).rejects.toThrow(
      /predates team roles/,
    );
  });
});
