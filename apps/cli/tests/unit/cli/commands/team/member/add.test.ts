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

/** The parts of an addition's envelope these tests read. */
const ADDED = z.object({
  data: z.object({
    title: z.string(),
  }),
});

/**
 * The command line that adds a user to a team, as a script would.
 *
 * @param cwd - The project's directory.
 * @param team - The team, by its name or its id.
 * @param user - The user, by their identifier or their id.
 * @param extra - Flags to add to it.
 * @returns The arguments to run the CLI with.
 */
function addArgumentsIn(cwd: string, team: string, user: string, ...extra: string[]): string[] {
  return [
    "team",
    "member",
    "add",
    team,
    user,
    ...extra,
    "--json",
    "--cwd",
    cwd,
    "--server",
    PLATFORM_URL,
  ];
}

describe("team member add run by a script", () => {
  it("titles the run with the identifier and the name the server holds", async () => {
    const { cwd, teamId, userId } = await aTeamWithOneMember("zitadel-team-member-add-title-", {
      owning: false,
    });

    const result = await runCliForTest(addArgumentsIn(cwd, teamId, userId));

    expect(ADDED.parse(parseJson(result.stdout)).data.title).toBe(
      `Added ${MEMBER_IDENTIFIER} to team ${TEAM_NAME}`,
    );
  });

  it("titles the run with the id of a user who has no identifier", async () => {
    const { cwd, teamId, userId } = await aTeamWithOneMember(
      "zitadel-team-member-add-no-identifier-",
      {
        owning: false,
        identified: false,
      },
    );

    const result = await runCliForTest(addArgumentsIn(cwd, teamId, userId));

    expect(ADDED.parse(parseJson(result.stdout)).data.title).toBe(
      `Added ${userId} to team ${TEAM_NAME}`,
    );
  });

  it("titles a dry run with the user it would add and the team", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-member-add-dry-run-", {
      owning: false,
    });

    const result = await runCliForTest(
      addArgumentsIn(cwd, TEAM_NAME, MEMBER_IDENTIFIER, "--dry-run"),
    );

    expect(ADDED.parse(parseJson(result.stdout)).data.title).toBe(
      `Would add user ${MEMBER_IDENTIFIER} to team ${TEAM_NAME} (dry run)`,
    );
  });
});

// A team admin may add a user they may not read. The server answers that user
// as none at all: 404 on the id and an empty page on a search.
describe("team member add by someone who may not read the user", () => {
  it("adds the user by their id, titling the run with it", async () => {
    const { cwd, teamId, userId } = await aTeamWithOneMember("zitadel-team-member-add-unread-", {
      owning: false,
    });
    server.use(
      http.get(`${PLATFORM_URL}/api/v1/projects/:projectId/users/:userId`, () =>
        HttpResponse.json(
          { code: "user.not_found", message: "The user was not found." },
          { status: 404 },
        ),
      ),
      http.post(`${PLATFORM_URL}/api/v1/projects/:projectId/users/query`, () =>
        HttpResponse.json({ users: [] }),
      ),
    );

    const result = await runCliForTest(addArgumentsIn(cwd, teamId, userId));

    expect(ADDED.parse(parseJson(result.stdout)).data.title).toBe(
      `Added ${userId} to team ${TEAM_NAME}`,
    );
  });
});
