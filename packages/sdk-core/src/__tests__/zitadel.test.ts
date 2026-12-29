import { TeamNotFirstError, TeamPermissionDeniedError } from "@zitadel/api/generated/errors";
import { it as mockIt } from "@zitadel/api-mock/vitest";
import { HttpResponse, http } from "msw";
import { describe, expect, vi } from "vitest";

import { createZitadel, onSignup, type Zitadel } from "../zitadel.js";

const SERVER = "http://zitadel.test";
const PLATFORM = `${SERVER}/api/v1/platform`;

/** A server whose person is on `teams`, recording every write it takes. */
function serve(teams: { id: string; name: string }[], refuse?: { status: number; code: string }) {
  const writes: { path: string; body: unknown; csrf: string | null }[] = [];
  const record = async (request: Request) => {
    writes.push({
      path: new URL(request.url).pathname,
      body: await request.json(),
      csrf: request.headers.get("X-Zitadel-CSRF"),
    });
  };
  return {
    writes,
    handlers: [
      http.get(`${PLATFORM}/users/me`, () =>
        HttpResponse.json({ id: "user_ada", display: "Ada", attributes: {}, metadata: {} }),
      ),
      http.get(`${PLATFORM}/sessions/me/csrf`, () => HttpResponse.json({ csrf_token: "csrf_1" })),
      http.get(`${PLATFORM}/users/me/teams`, () => HttpResponse.json({ teams })),
      http.post(`${PLATFORM}/teams`, async ({ request }) => {
        await record(request);
        return refuse
          ? HttpResponse.json({ code: refuse.code, message: "refused" }, { status: refuse.status })
          : HttpResponse.json({ id: "team_1", name: "Ada's team" }, { status: 201 });
      }),
      http.post(`${SERVER}/api/v1/projects`, async ({ request }) => {
        await record(request);
        return HttpResponse.json({ id: "proj_1", name: "My first project" }, { status: 201 });
      }),
    ],
  };
}

const zitadel: Zitadel = createZitadel({ url: SERVER, token: "token_ada" });

const welcome = onSignup(async ({ person, zitadel }) => {
  const team = await zitadel.teams.create({ name: `${person.name}'s team` });
  const project = await zitadel.projects.create({ name: "My first project", team });
  return { team, project };
});

describe("onSignup", () => {
  mockIt("runs the code for a person who was never on a team", async ({ server }) => {
    const { handlers, writes } = serve([]);
    server.use(...handlers);

    expect(await welcome(zitadel)).toEqual({
      team: { id: "team_1", name: "Ada's team", role: "admin" },
      project: { id: "proj_1", name: "My first project" },
    });
    expect(writes).toEqual([
      {
        path: "/api/v1/platform/teams",
        body: { name: "Ada's team", only_if_none: true },
        csrf: null,
      },
      {
        path: "/api/v1/projects",
        body: { name: "My first project", team_id: "team_1" },
        csrf: null,
      },
    ]);
  });

  mockIt("does nothing for a person who is on a team", async ({ server }) => {
    const { handlers, writes } = serve([{ id: "team_1", name: "Acme" }]);
    server.use(...handlers);

    expect(await welcome(zitadel)).toBeUndefined();
    expect(writes).toEqual([]);
  });

  mockIt("stops the code when another run made the first team", async ({ server }) => {
    const { handlers, writes } = serve([], { status: 409, code: "team.not_first" });
    server.use(...handlers);

    expect(await welcome(zitadel)).toBeUndefined();
    expect(writes).toHaveLength(1);
    await expect(zitadel.teams.create({ name: "Mine", onlyIfNone: true })).rejects.toBeInstanceOf(
      TeamNotFirstError,
    );
  });

  mockIt("rejects with any other refusal", async ({ server }) => {
    const { handlers } = serve([], { status: 403, code: "team.permission_denied" });
    server.use(...handlers);

    await expect(welcome(zitadel)).rejects.toBeInstanceOf(TeamPermissionDeniedError);
  });

  mockIt("asks for the first team once, however many the code creates", async ({ server }) => {
    const { handlers, writes } = serve([]);
    server.use(...handlers);

    await onSignup(async ({ zitadel }) => {
      await zitadel.teams.create({ name: "One" });
      await zitadel.teams.create({ name: "Two" });
    })(zitadel);
    expect(writes.map(({ body }) => body)).toEqual([
      { name: "One", only_if_none: true },
      { name: "Two" },
    ]);
  });
});

describe("createZitadel", () => {
  mockIt("signs a write of the browser's session with its CSRF token", async ({ server }) => {
    const { handlers, writes } = serve([]);
    server.use(...handlers);
    const send = vi.fn(fetch);
    const session = createZitadel({ url: SERVER, fetch: send });

    await session.teams.create({ name: "Acme" });
    expect(writes[0]?.csrf).toBe("csrf_1");
    expect(send).toHaveBeenLastCalledWith(
      expect.any(String),
      expect.objectContaining({ credentials: "include" }),
    );
  });

  mockIt("reads every page of the person's teams", async ({ server }) => {
    server.use(
      http.get(`${PLATFORM}/users/me/teams`, ({ request }) =>
        HttpResponse.json(
          new URL(request.url).searchParams.has("page_token")
            ? { teams: [{ id: "team_2", name: "B" }] }
            : { teams: [{ id: "team_1", name: "A", role: "admin" }], next_page_token: "next" },
        ),
      ),
    );

    expect(await zitadel.teams.list()).toEqual([
      { id: "team_1", name: "A", role: "admin" },
      { id: "team_2", name: "B" },
    ]);
  });
});
