import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { aSetUpApp } from "@tests/helpers/project";
import { expectedPublicCliCommand, pressCtrlC } from "@tests/helpers/run-cli";

const TEAM = "Support";

const IDENTIFIER = "ada@example.com";

const platform = usePlatformMock();

describe("team member add", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isNotZitadel();

        const result = await app.addTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NOT_FOUND");
        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: expect.any(String),
          command: "team:member:add",
          source: "http://mock.zitadel.test",
          code: "E_NOT_FOUND",
          message: expect.stringContaining("is this a Zitadel platform API?"),
          details: {
            status: 404,
            url: expect.stringMatching(/\/projects\/[^/]+\/teams\/query$/),
            body: { raw: "<html>not here</html>" },
          },
        });
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isUnavailable();

        const result = await app.addTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NETWORK");
        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: expect.any(String),
          command: "team:member:add",
          source: "http://mock.zitadel.test",
          code: "E_NETWORK",
          message: "down",
          details: {
            status: 503,
            url: expect.stringMatching(/\/projects\/[^/]+\/teams\/query$/),
            body: { code: "unavailable", message: "down" },
          },
        });
      });
    });

    describe("that refuses connections", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.refusesConnections();

        const result = await app.addTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NETWORK");
        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: expect.any(String),
          command: "team:member:add",
          source: "http://mock.zitadel.test",
          code: "E_NETWORK",
          message: expect.stringMatching(
            /^POST \S+\/projects\/[^/]+\/teams\/query got no response$/,
          ),
          hint: "Check your connection and the server URL (ZITADEL_URL or --server).",
          details: {
            reason: "unreachable",
            url: expect.stringMatching(/\/projects\/[^/]+\/teams\/query$/),
          },
        });
      });
    });

    describe("that hangs", () => {
      it("stops on Ctrl-C with one envelope", async () => {
        const app = await aSetUpApp();
        const waiting = platform.hangs();

        const result = app.addTeamMember(TEAM, IDENTIFIER);
        await waiting;
        pressCtrlC();

        const finished = await result;
        expect(finished).toFailWith("E_CANCELLED");
        expect(finished.exitCode).toBe(130);
        expect(app.envelopeOf(finished)).toEqual({
          status: "error",
          cli_version: expect.any(String),
          command: "team:member:add",
          source: "http://mock.zitadel.test",
          code: "E_CANCELLED",
          message: "Cancelled",
          hint: "The command was cancelled with Ctrl-C.",
        });
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await aSetUpApp();
      await app.aTeam(TEAM);
      await app.aUser(IDENTIFIER);
      const args = ["team", "member", "add", TEAM, IDENTIFIER];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    describe("--json", () => {
      it("adds a user named by their identifier to a team named by its name", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);

        const result = await app.addTeamMember(TEAM, IDENTIFIER);

        expect(app.envelopeOf(result)).toEqual({
          status: "ok",
          cli_version: expect.any(String),
          command: "team:member:add",
          source: "http://mock.zitadel.test",
          data: {
            title: `Added ${IDENTIFIER} to team ${TEAM}`,
            team_id: teamId,
            user_id: userId,
            status: "active",
            next_commands: [
              expectedPublicCliCommand(
                app.againAsRun(`user list --filter team_id=equals:${teamId}`),
              ),
            ],
          },
          warnings: [],
        });
      });

      it("makes a user named by their identifier a member of a team named by its name", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);

        await app.addTeamMember(TEAM, IDENTIFIER);

        expect(await app.teamMemberIds(teamId)).toEqual([userId]);
      });

      it("makes a user named by their id a member of a team named by its id", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);

        await app.addTeamMember(teamId, userId);

        expect(await app.teamMemberIds(teamId)).toEqual([userId]);
      });

      it("leaves a member who is added again a member once", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);
        await app.joinTeam(TEAM, IDENTIFIER);

        await app.addTeamMember(TEAM, IDENTIFIER);

        expect(await app.teamMemberIds(teamId)).toEqual([userId]);
      });

      it("makes a removed member a member again", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);
        await app.joinTeam(TEAM, IDENTIFIER);
        await app.leaveTeam(TEAM, IDENTIFIER);

        await app.addTeamMember(TEAM, IDENTIFIER);

        expect(await app.teamMemberIds(teamId)).toEqual([userId]);
      });

      it("refuses a team the project does not hold", async () => {
        const app = await aSetUpApp();
        await app.aUser(IDENTIFIER);

        const result = await app.addTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NOT_FOUND");
      });

      it("refuses a user the project does not hold", async () => {
        const app = await aSetUpApp();
        await app.aTeam(TEAM);

        const result = await app.addTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NOT_FOUND");
      });

      it("refuses a team that was deactivated", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        await app.aUser(IDENTIFIER);
        await app.deactivateTeam(teamId);

        const result = await app.addTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NOT_FOUND");
      });

      it("refuses a user who is not active", async () => {
        const app = await aSetUpApp();
        await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);
        platform.userIsDeactivated(userId);

        const result = await app.addTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_CONFLICT");
      });

      it("answers a dry run with the user it would add and the command to run for real", async () => {
        const app = await aSetUpApp();

        const result = await app.run([
          "team",
          "member",
          "add",
          TEAM,
          IDENTIFIER,
          "--dry-run",
          "--json",
        ]);

        expect(app.envelopeOf(result)).toEqual({
          status: "ok",
          cli_version: expect.any(String),
          command: "team:member:add",
          source: "http://mock.zitadel.test",
          data: {
            dry_run: true,
            title: `Would add user ${IDENTIFIER} to team ${TEAM} (dry run)`,
            verb: "add",
            topic: "team member",
            id: IDENTIFIER,
            next_commands: [
              expectedPublicCliCommand(app.againAsRun(`team member add ${TEAM} ${IDENTIFIER}`)),
            ],
          },
          warnings: [],
        });
      });

      it("adds no one on a dry run", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        await app.aUser(IDENTIFIER);

        await app.run(["team", "member", "add", TEAM, IDENTIFIER, "--dry-run", "--json"]);

        expect(await app.teamMemberIds(teamId)).toEqual([]);
      });
    });

    describe("rendered for a terminal", () => {
      it("says who joined which team, as the envelope's title does", async () => {
        const app = await aSetUpApp();
        await app.aTeam(TEAM);
        await app.aUser(IDENTIFIER);

        const result = await app.run(["team", "member", "add", TEAM, IDENTIFIER]);

        expect(result.stdout.split("\n")[0]).toBe(`Added ${IDENTIFIER} to team ${TEAM}`);
      });

      it("suggests listing the team's members once", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        await app.aUser(IDENTIFIER);

        const result = await app.run(["team", "member", "add", TEAM, IDENTIFIER]);

        expect(result).toSayOnce(
          expectedPublicCliCommand(app.againAsRun(`user list --filter team_id=equals:${teamId}`)),
        );
      });

      it("draws the dry run's headline", async () => {
        const app = await aSetUpApp();

        const result = await app.run(["team", "member", "add", TEAM, IDENTIFIER, "--dry-run"]);

        expect(result.stdout.split("\n")[0]).toBe(
          `Would add user ${IDENTIFIER} to team ${TEAM} (dry run)`,
        );
      });

      it("spells out a control character in the team's name", async () => {
        const app = await aSetUpApp();
        await app.aTeam("Sup\u001b[2Jport");
        await app.aUser(IDENTIFIER);

        const result = await app.run(["team", "member", "add", "Sup\u001b[2Jport", IDENTIFIER]);

        expect(result.stdout.split("\n")[0]).toBe(`Added ${IDENTIFIER} to team Sup\\x1b[2Jport`);
      });
    });
  });
});
