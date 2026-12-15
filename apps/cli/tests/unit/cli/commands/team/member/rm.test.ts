import { describe, expect, it } from "vitest";
import { z } from "zod";

import TeamMemberRm from "@/cli/commands/team/member/rm";
import { answering } from "@tests/helpers/keyboard";
import {
  aTeamWithOneMember,
  MEMBER_IDENTIFIER,
  PLATFORM_URL,
  TEAM_NAME,
  usePlatformServer,
} from "@tests/helpers/platform-project";
import { asTerminal as asPerson } from "@tests/fixtures/terminal";
import { parseJson, runCliForTest, runCommand } from "@tests/helpers/run-cli";

usePlatformServer();

/** The parts of a removal's envelope these tests read. */
const REMOVED = z.object({
  data: z.object({
    title: z.string(),
  }),
});

/** The parts of a refused removal's envelope these tests read. */
const REFUSED = z.object({
  details: z.object({
    team_id: z.string(),
    user_id: z.string(),
  }),
});

/**
 * The command line that removes a user from a project's team, as a script
 * would.
 *
 * @param cwd - The project's directory.
 * @param team - The team, by its name or its id.
 * @param user - The user, by their identifier or their id.
 * @returns The arguments to run the CLI with.
 */
function removeArgumentsIn(cwd: string, team: string, user: string): string[] {
  return [
    "team",
    "member",
    "rm",
    team,
    user,
    "--force",
    "--non-interactive",
    "--json",
    "--cwd",
    cwd,
    "--server",
    PLATFORM_URL,
  ];
}

describe("team member rm asked on a terminal", () => {
  const removingOn = async (serverUrl: string) => {
    const { cwd, projectId } = await aTeamWithOneMember("zitadel-team-member-rm-ask-", {
      owning: false,
    });
    const talk = answering(false);
    await asPerson(() => {
      return runCommand(TeamMemberRm, "team:member:rm", [
        TEAM_NAME,
        MEMBER_IDENTIFIER,
        "--cwd",
        cwd,
        "--server",
        serverUrl,
      ]);
    });

    return { projectId, talk };
  };

  it("asks whether to remove the user, naming the team and a remote server", async () => {
    const { projectId, talk } = await removingOn(PLATFORM_URL);

    expect(talk.asked()).toEqual([
      `Remove ${MEMBER_IDENTIFIER} from team ${TEAM_NAME} in project ${projectId} on preview.zitadel.com?`,
    ]);
  });

  it("names a local server by its host and port", async () => {
    const { projectId, talk } = await removingOn("http://localhost:8112");

    expect(talk.asked()).toEqual([
      `Remove ${MEMBER_IDENTIFIER} from team ${TEAM_NAME} in project ${projectId} on localhost:8112?`,
    ]);
  });
});

describe("team member rm run by a script", () => {
  it("titles the run with the identifier and the name the server holds", async () => {
    const { cwd, teamId, userId } = await aTeamWithOneMember("zitadel-team-member-rm-title-", {
      owning: false,
    });

    const result = await runCliForTest(removeArgumentsIn(cwd, teamId, userId));

    expect(REMOVED.parse(parseJson(result.stdout)).data.title).toBe(
      `Removed ${MEMBER_IDENTIFIER} from team ${TEAM_NAME}`,
    );
  });

  it("titles the run with the id of a user who has no identifier", async () => {
    const { cwd, teamId, userId } = await aTeamWithOneMember(
      "zitadel-team-member-rm-no-identifier-",
      {
        owning: false,
        identified: false,
      },
    );

    const result = await runCliForTest(removeArgumentsIn(cwd, teamId, userId));

    expect(REMOVED.parse(parseJson(result.stdout)).data.title).toBe(
      `Removed ${userId} from team ${TEAM_NAME}`,
    );
  });
});

describe("team member rm refused for the last admin of an owning team", () => {
  it("refuses it as a conflict", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-member-rm-owner-", {
      owning: true,
    });

    const result = await runCliForTest(removeArgumentsIn(cwd, TEAM_NAME, MEMBER_IDENTIFIER));

    expect(result).toFailWith("E_CONFLICT");
  });

  it("says the user is the team's last admin", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-member-rm-message-", {
      owning: true,
    });

    const result = await runCliForTest(removeArgumentsIn(cwd, TEAM_NAME, MEMBER_IDENTIFIER));

    expect(result).toExplainExactly(`${MEMBER_IDENTIFIER} is the last admin of team ${TEAM_NAME}`);
  });

  it("says to make another member the team's admin first", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-member-rm-hint-", {
      owning: true,
    });

    const result = await runCliForTest(removeArgumentsIn(cwd, TEAM_NAME, MEMBER_IDENTIFIER));

    expect(result).toHintAt(
      `Make another member the team's admin first, then remove ${MEMBER_IDENTIFIER}.`,
    );
  });

  it("suggests making another member the team's admin", async () => {
    const { cwd } = await aTeamWithOneMember("zitadel-team-member-rm-next-", {
      owning: true,
    });

    const result = await runCliForTest(removeArgumentsIn(cwd, TEAM_NAME, MEMBER_IDENTIFIER));

    // Only the platform's teams hold roles; a platform command chooses no
    // environment, so the scope's --server is not put back on it.
    expect(result).toSuggestOnly(`platform team role set ${TEAM_NAME} '<user>' admin --cwd ${cwd}`);
  });

  it("says a user who has no identifier is the last admin by their id", async () => {
    const { cwd, teamId, userId } = await aTeamWithOneMember("zitadel-team-member-rm-owner-id-", {
      owning: true,
      identified: false,
    });

    const result = await runCliForTest(removeArgumentsIn(cwd, teamId, userId));

    expect(result).toExplainExactly(`${userId} is the last admin of team ${TEAM_NAME}`);
  });

  it("names the team and the member in the details", async () => {
    const { cwd, teamId, userId } = await aTeamWithOneMember("zitadel-team-member-rm-details-", {
      owning: true,
    });

    const result = await runCliForTest(removeArgumentsIn(cwd, TEAM_NAME, MEMBER_IDENTIFIER));

    expect(REFUSED.parse(parseJson(result.stdout)).details).toEqual({
      team_id: teamId,
      user_id: userId,
    });
  });
});
