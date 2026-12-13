import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";
import { z } from "zod";

import {
  aTeamWithOneMember,
  MEMBER_IDENTIFIER,
  PLATFORM_URL,
  TEAM_NAME,
  usePlatformServer,
} from "@tests/helpers/platform-project";
import { parseJson, runCliForTest } from "@tests/helpers/run-cli";

const { server } = usePlatformServer();

/** The path of a member's role on a team, as msw matches it. */
const ROLE_PATH = `${PLATFORM_URL}/api/v1/projects/:projectId/teams/:teamId/memberships/:userId/role`;

/** The parts of a run's envelope these tests read. */
const RUN = z.object({
  data: z.object({
    title: z.string().optional(),
    role: z.string().nullable().optional(),
    deleted: z.literal(true).optional(),
  }),
});

/**
 * A role the mock answers for every member, as a read or a change returns it.
 *
 * @param role - The role.
 * @returns The answer's body.
 */
function held(role: string) {
  return {
    team_id: "team_1",
    user_id: "user_1",
    role,
    role_assignment_id: "asgn_1",
    created_at: "2026-12-12T00:00:00.000Z",
  };
}

/**
 * The command line that runs `team role <verb>` as a script would.
 *
 * @param cwd - The project's directory.
 * @param rest - The verb, its arguments and any extra flags.
 * @returns The arguments to run the CLI with.
 */
function roleArgumentsIn(cwd: string, ...rest: string[]): string[] {
  return ["team", "role", ...rest, "--json", "--cwd", cwd, "--server", PLATFORM_URL];
}

describe("team role set", () => {
  it("gives the member the role and says so", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-role-set-", { owning: false });
    const bodies: unknown[] = [];
    server.use(
      http.put(ROLE_PATH, async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(held("editor"));
      }),
    );

    const result = await runCliForTest(
      roleArgumentsIn(cwd, "set", TEAM_NAME, MEMBER_IDENTIFIER, "editor"),
    );

    expect(bodies).toEqual([{ role: "editor" }]);
    expect(RUN.parse(parseJson(result.stdout)).data).toMatchObject({
      title: `${MEMBER_IDENTIFIER} is editor on team ${TEAM_NAME}`,
      role: "editor",
    });
  });

  it("refuses a role that is not admin, editor or viewer before connecting", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-role-set-bad-", { owning: false });

    const result = await runCliForTest(
      roleArgumentsIn(cwd, "set", TEAM_NAME, MEMBER_IDENTIFIER, "owner"),
    );

    expect(result.exitCode).not.toBe(0);
  });

  it.each([
    ["proj.last_owner", "the team would hold a project without an admin"],
    ["team.last_admin", "the team would be left without an admin"],
  ])("refuses taking admin from the team's last admin (%s)", async (code, message) => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-role-set-last-", { owning: false });
    server.use(http.put(ROLE_PATH, () => HttpResponse.json({ code, message }, { status: 409 })));

    const result = await runCliForTest(
      roleArgumentsIn(cwd, "set", TEAM_NAME, MEMBER_IDENTIFIER, "viewer"),
    );

    expect(result).toFailWith("E_CONFLICT");
    expect(result).toExplainExactly(`${MEMBER_IDENTIFIER} is the last admin of team ${TEAM_NAME}`);
    expect(result).toSuggestOnly(
      `team role set ${TEAM_NAME} '<user>' admin --server ${PLATFORM_URL} --cwd ${cwd}`,
    );
  });
});

describe("team role set to a user who is not a member", () => {
  it("refuses it, naming how to add them", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-role-set-member-", { owning: false });
    server.use(
      http.put(ROLE_PATH, () =>
        HttpResponse.json(
          { code: "team.member_not_found", message: "the user is not an active member" },
          { status: 404 },
        ),
      ),
    );

    const result = await runCliForTest(
      roleArgumentsIn(cwd, "set", TEAM_NAME, MEMBER_IDENTIFIER, "editor"),
    );

    expect(result).toFailWith("E_NOT_FOUND");
    expect(result.stdout).toContain("team member add");
  });
});

describe("team role get", () => {
  it("shows the role the member holds", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-role-get-", { owning: false });
    server.use(http.get(ROLE_PATH, () => HttpResponse.json(held("admin"))));

    const result = await runCliForTest(roleArgumentsIn(cwd, "get", TEAM_NAME, MEMBER_IDENTIFIER));

    expect(RUN.parse(parseJson(result.stdout)).data.role).toBe("admin");
  });

  it("reads a member who holds no role as none, not as a failure", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-role-get-none-", { owning: false });
    server.use(
      http.get(ROLE_PATH, () =>
        HttpResponse.json(
          { code: "team.role_not_found", message: "the user holds no role on the team" },
          { status: 404 },
        ),
      ),
    );

    const result = await runCliForTest(roleArgumentsIn(cwd, "get", TEAM_NAME, MEMBER_IDENTIFIER));

    expect(result.exitCode).toBe(0);
    expect(RUN.parse(parseJson(result.stdout)).data.role).toBeNull();
  });
});

describe("team role rm", () => {
  it("takes the role away and says so", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-role-rm-", { owning: false });
    const deleted: string[] = [];
    server.use(
      http.delete(ROLE_PATH, ({ request }) => {
        deleted.push(request.method);
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const result = await runCliForTest(
      roleArgumentsIn(cwd, "rm", TEAM_NAME, MEMBER_IDENTIFIER, "--force"),
    );

    expect(deleted).toEqual(["DELETE"]);
    expect(RUN.parse(parseJson(result.stdout)).data).toMatchObject({
      title: `Removed the role of ${MEMBER_IDENTIFIER} on team ${TEAM_NAME}`,
      deleted: true,
    });
  });
});
