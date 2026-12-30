import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";

import { ConflictError, ForbiddenError, NotFoundError } from "@/lib/backend/errors";
import { TeamService } from "@/lib/backend/services/team";
import { answering, projectOf, refusal } from "@tests/helpers/api-answers";
import { rejectionOf } from "@tests/helpers/thrown-value";

/** A team as the server lists and reads it. */
const SUPPORT = {
  id: "team_1",
  name: "Support",
  status: "active",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
} as const;

/** A membership as the server answers an add with it. */
const MEMBERSHIP = {
  team_id: "team_1",
  user_id: "user_1",
  status: "active",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
} as const;

describe("TeamService.get", () => {
  it("finds a team by its name", async ({ server, client }) => {
    answering(server, "queryTeams", { teams: [SUPPORT] });

    await expect(new TeamService(client, "proj_1").get("Support")).resolves.toEqual(SUPPORT);
  });

  it("asks the project it is bound to for one team of that name", async ({ server, client }) => {
    const queried = answering(server, "queryTeams", { teams: [SUPPORT] });

    await new TeamService(client, "proj_1").get("Support");

    expect(queried.map(({ body, url }) => [body, projectOf(url)])).toEqual([
      [{ limit: 2, filter: [{ field: "name", operation: "equals", value: "Support" }] }, "proj_1"],
    ]);
  });

  it("reads a reference spelled as a team id as one", async ({ server, client }) => {
    answering(server, "getTeam", SUPPORT);

    await expect(new TeamService(client, "proj_1").get("team_1")).resolves.toEqual(SUPPORT);
  });

  it("finds a team named like an id by its name when no team has that id", async ({
    server,
    client,
  }) => {
    answering(server, "getTeam", refusal(404, "team.team_not_found"));
    answering(server, "queryTeams", { teams: [{ ...SUPPORT, name: "team_support" }] });

    await expect(new TeamService(client, "proj_1").get("team_support")).resolves.toEqual({
      ...SUPPORT,
      name: "team_support",
    });
  });

  it("finds a deactivated team", async ({ server, client }) => {
    answering(server, "queryTeams", { teams: [{ ...SUPPORT, status: "deactivated" }] });

    await expect(new TeamService(client, "proj_1").get("Support")).resolves.toEqual({
      ...SUPPORT,
      status: "deactivated",
    });
  });

  it("refuses a name that more than one team has", async ({ server, client }) => {
    answering(server, "queryTeams", { teams: [SUPPORT, { ...SUPPORT, id: "team_2" }] });

    const error = await rejectionOf(() => {
      return new TeamService(client, "proj_1").get("Support");
    });

    expect(error).toBeInstanceOf(ConflictError);
    expect(error).toMatchObject({
      message: 'More than one team is named "Support"',
      refused: "backend-team-ambiguous",
    });
  });

  it("fails as the server failed when reading an id fails otherwise", async ({
    server,
    client,
  }) => {
    answering(server, "getTeam", refusal(403, "auth.permission_denied"));

    const error = await rejectionOf(() => {
      return new TeamService(client, "proj_1").get("team_1");
    });

    expect(error).toBeInstanceOf(ForbiddenError);
  });

  describe("when the project holds no such team", () => {
    it.for([
      {
        reference: "Not a team",
        answers: [],
      },
      {
        reference: "team_9",
        answers: [["getTeam", refusal(404, "team.team_not_found")]],
      },
    ] as const)("refuses $reference as not found", async (testCase, { server, client }) => {
      answering(server, "queryTeams", { teams: [] });
      testCase.answers.forEach(([operation, answer]) => {
        answering(server, operation, answer);
      });

      const error = await rejectionOf(() => {
        return new TeamService(client, "proj_1").get(testCase.reference);
      });

      expect(error).toBeInstanceOf(NotFoundError);
      expect(error).toMatchObject({
        message: `No team named "${testCase.reference}"`,
        refused: "backend-team-unnamed",
      });
    });
  });
});

describe("TeamService.addMember", () => {
  it("adds the user to the team", async ({ server, client }) => {
    const added = answering(server, "createTeamMembership", MEMBERSHIP);

    await new TeamService(client, "proj_1").addMember("team_1", "user_1");

    expect(added.map(({ params, body }) => [params.team_id, body])).toEqual([
      ["team_1", { user_id: "user_1" }],
    ]);
  });

  it("answers the membership the server made", async ({ server, client }) => {
    answering(server, "createTeamMembership", MEMBERSHIP);

    await expect(new TeamService(client, "proj_1").addMember("team_1", "user_1")).resolves.toEqual(
      MEMBERSHIP,
    );
  });

  it("fails as a conflict for a user who is not active", async ({ server, client }) => {
    answering(server, "createTeamMembership", refusal(409, "team.user_not_active"));

    const error = await rejectionOf(() => {
      return new TeamService(client, "proj_1").addMember("team_1", "user_1");
    });

    expect(error).toBeInstanceOf(ConflictError);
    expect(error).toMatchObject({ serverCode: "team.user_not_active" });
  });
});

describe("TeamService.removeMember", () => {
  it("removes the user from the team", async ({ server, client }) => {
    const removed = answering(server, "deleteTeamMembership", new Response(null, { status: 204 }));

    await new TeamService(client, "proj_1").removeMember("team_1", "user_1");

    expect(removed.map(({ params }) => [params.team_id, params.user_id])).toEqual([
      ["team_1", "user_1"],
    ]);
  });

  it("answers removed once the server removed them", async ({ server, client }) => {
    answering(server, "deleteTeamMembership", new Response(null, { status: 204 }));

    await expect(
      new TeamService(client, "proj_1").removeMember("team_1", "user_1"),
    ).resolves.toEqual({ outcome: "removed" });
  });

  it.for(["proj.last_owner", "team.last_admin"])(
    "answers last-admin when the server keeps the team's last admin (%s)",
    async (code, { server, client }) => {
      answering(server, "deleteTeamMembership", refusal(409, code));

      await expect(
        new TeamService(client, "proj_1").removeMember("team_1", "user_1"),
      ).resolves.toEqual({ outcome: "last-admin" });
    },
  );

  it("fails as the plain conflict it was for any other conflict", async ({ server, client }) => {
    answering(server, "deleteTeamMembership", refusal(409, "team.some_other"));

    const error = await rejectionOf(() => {
      return new TeamService(client, "proj_1").removeMember("team_1", "user_1");
    });

    expect(error).toBeInstanceOf(ConflictError);
    expect(error).toMatchObject({ serverCode: "team.some_other" });
  });
});
