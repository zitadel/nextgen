import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { aSetUpApp } from "@tests/helpers/project";
import { expectedPublicCliCommand, pressCtrlC } from "@tests/helpers/run-cli";

const TEAM = "Support";

const IDENTIFIER = "ada@example.com";

const OTHER = "bob@example.com";

const SERVERS = [
  ["a remote server", "http://mock.zitadel.test"],
  ["a local server", "http://localhost:8112"],
];

const platform = usePlatformMock();

describe("team member rm", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isNotZitadel();

        const result = await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NOT_FOUND");
        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: expect.any(String),
          command: "team:member:rm",
          source: "http://mock.zitadel.test",
          code: "E_NOT_FOUND",
          message: expect.stringContaining("is this a Zitadel platform API?"),
          details: {
            status: 404,
            url: expect.stringMatching(/\/teams\/query\?project_id=\S+$/),
            body: { raw: "<html>not here</html>" },
          },
        });
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isUnavailable();

        const result = await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NETWORK");
        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: expect.any(String),
          command: "team:member:rm",
          source: "http://mock.zitadel.test",
          code: "E_NETWORK",
          message: "down",
          details: {
            status: 503,
            url: expect.stringMatching(/\/teams\/query\?project_id=\S+$/),
            body: { code: "unavailable", message: "down" },
          },
        });
      });
    });

    describe("that refuses connections", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.refusesConnections();

        const result = await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NETWORK");
        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: expect.any(String),
          command: "team:member:rm",
          source: "http://mock.zitadel.test",
          code: "E_NETWORK",
          message: expect.stringMatching(
            /^POST \S+\/teams\/query\?project_id=\S+ got no response$/,
          ),
          hint: "Check your connection and the server URL (ZITADEL_URL or --server).",
          details: {
            reason: "unreachable",
            url: expect.stringMatching(/\/teams\/query\?project_id=\S+$/),
          },
        });
      });
    });

    describe("that hangs", () => {
      it("stops on Ctrl-C with one envelope", async () => {
        const app = await aSetUpApp();
        const waiting = platform.hangs();

        const result = app.removeTeamMember(TEAM, IDENTIFIER);
        await waiting;
        pressCtrlC();

        const finished = await result;
        expect(finished).toFailWith("E_CANCELLED");
        expect(finished.exitCode).toBe(130);
        expect(app.envelopeOf(finished)).toEqual({
          status: "error",
          cli_version: expect.any(String),
          command: "team:member:rm",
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
      await app.aTeamMember(TEAM, IDENTIFIER);
      const args = ["team", "member", "rm", TEAM, IDENTIFIER, "--force"];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    describe("--json", () => {
      it("removes a member named by their identifier from a team named by its name", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);
        await app.aTeamMember(TEAM, IDENTIFIER);

        const result = await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(app.envelopeOf(result)).toEqual({
          status: "ok",
          cli_version: expect.any(String),
          command: "team:member:rm",
          source: "http://mock.zitadel.test",
          data: {
            title: `Removed ${IDENTIFIER} from team ${TEAM}`,
            team_id: teamId,
            user_id: userId,
            deleted: true,
          },
          warnings: [],
        });
      });

      it("leaves a member named by their identifier out of a team named by its name", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        await app.aUser(IDENTIFIER);
        await app.aTeamMember(TEAM, IDENTIFIER);

        await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(await app.teamMemberIds(teamId)).toEqual([]);
      });

      it("leaves a member named by their id out of a team named by its id", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);
        await app.aTeamMember(TEAM, IDENTIFIER);

        await app.removeTeamMember(teamId, userId);

        expect(await app.teamMemberIds(teamId)).toEqual([]);
      });

      it("reports a user who is not a member as removed from the team", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);

        const result = await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(app.envelopeOf(result)).toEqual({
          status: "ok",
          cli_version: expect.any(String),
          command: "team:member:rm",
          source: "http://mock.zitadel.test",
          data: {
            title: `Removed ${IDENTIFIER} from team ${TEAM}`,
            team_id: teamId,
            user_id: userId,
            deleted: true,
          },
          warnings: [],
        });
      });

      it("succeeds on a team that was deactivated, which has no members left", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        await app.aUser(IDENTIFIER);
        await app.aTeamMember(TEAM, IDENTIFIER);
        await app.aDeactivatedTeam(teamId);

        const result = await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(result).toSucceed();
      });

      it("refuses a team the project does not hold", async () => {
        const app = await aSetUpApp();
        await app.aUser(IDENTIFIER);

        const result = await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NOT_FOUND");
      });

      it("refuses a user the project does not hold", async () => {
        const app = await aSetUpApp();
        await app.aTeam(TEAM);

        const result = await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_NOT_FOUND");
      });

      it("refuses the last member of a team that owns a project", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        await app.aUser(IDENTIFIER);
        await app.aTeamMember(TEAM, IDENTIFIER);
        platform.teamOwnsAProject(teamId);

        const result = await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(result).toFailWith("E_CONFLICT");
      });

      it("keeps the last member of a team that owns a project", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);
        await app.aTeamMember(TEAM, IDENTIFIER);
        platform.teamOwnsAProject(teamId);

        await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(await app.teamMemberIds(teamId)).toEqual([userId]);
      });

      it("removes a member of a team that owns a project once another joins", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        await app.aUser(IDENTIFIER);
        const otherId = await app.aUser(OTHER);
        await app.aTeamMember(TEAM, IDENTIFIER);
        platform.teamOwnsAProject(teamId);
        await app.aTeamMember(TEAM, OTHER);

        await app.removeTeamMember(TEAM, IDENTIFIER);

        expect(await app.teamMemberIds(teamId)).toEqual([otherId]);
      });

      it("answers a dry run with the user it would remove and the command to run for real", async () => {
        const app = await aSetUpApp();

        const result = await app.run([
          "team",
          "member",
          "rm",
          TEAM,
          IDENTIFIER,
          "--dry-run",
          "--json",
        ]);

        expect(app.envelopeOf(result)).toEqual({
          status: "ok",
          cli_version: expect.any(String),
          command: "team:member:rm",
          source: "http://mock.zitadel.test",
          data: {
            dry_run: true,
            title: `Would remove user ${IDENTIFIER} from team ${TEAM} (dry run)`,
            verb: "remove",
            topic: "team member",
            id: IDENTIFIER,
            next_commands: [
              expectedPublicCliCommand(app.againAsRun(`team member rm ${TEAM} ${IDENTIFIER}`)),
            ],
          },
          warnings: [],
        });
      });

      it("keeps the --force it was typed with in the command a dry run suggests", async () => {
        const app = await aSetUpApp();

        const result = await app.run([
          "team",
          "member",
          "rm",
          TEAM,
          IDENTIFIER,
          "--force",
          "--dry-run",
          "--json",
        ]);

        expect(app.envelopeOf(result)).toEqual({
          status: "ok",
          cli_version: expect.any(String),
          command: "team:member:rm",
          source: "http://mock.zitadel.test",
          data: {
            dry_run: true,
            title: `Would remove user ${IDENTIFIER} from team ${TEAM} (dry run)`,
            verb: "remove",
            topic: "team member",
            id: IDENTIFIER,
            next_commands: [
              expectedPublicCliCommand(
                app.againAsRun(`team member rm ${TEAM} ${IDENTIFIER} --force`),
              ),
            ],
          },
          warnings: [],
        });
      });

      it("removes no one on a dry run", async () => {
        const app = await aSetUpApp();
        const teamId = await app.aTeam(TEAM);
        const userId = await app.aUser(IDENTIFIER);
        await app.aTeamMember(TEAM, IDENTIFIER);

        await app.run(["team", "member", "rm", TEAM, IDENTIFIER, "--dry-run", "--json"]);

        expect(await app.teamMemberIds(teamId)).toEqual([userId]);
      });

      describe("without --force when no one can be asked", () => {
        it("is refused, naming what it would remove and how to run it again", async () => {
          const app = await aSetUpApp();
          await app.aTeam(TEAM);
          await app.aUser(IDENTIFIER);
          await app.aTeamMember(TEAM, IDENTIFIER);

          const result = await app.run(["team", "member", "rm", TEAM, IDENTIFIER, "--json"]);

          expect(result).toFailWith("E_CONFIRMATION_REQUIRED");
          expect(app.envelopeOf(result)).toEqual({
            status: "error",
            cli_version: expect.any(String),
            command: "team:member:rm",
            source: "http://mock.zitadel.test",
            code: "E_CONFIRMATION_REQUIRED",
            message: `Cannot remove ${IDENTIFIER} from team ${TEAM} without --force in non-interactive mode`,
            hint: `Ask a person first: Remove ${IDENTIFIER} from team ${TEAM} in ${await app.projectPlace()}? Pass --force only once they agree.`,
            next_commands: [
              expectedPublicCliCommand(
                app.againAsRun(`team member rm ${TEAM} ${IDENTIFIER} --force`),
              ),
            ],
            details: {
              question: `Remove ${IDENTIFIER} from team ${TEAM} in ${await app.projectPlace()}?`,
            },
          });
        });

        it.each(SERVERS)(
          "names the project and the server it would act on, for %s",
          async (_kind, server) => {
            const app = await aSetUpApp();
            await app.aTeam(TEAM);
            await app.aUser(IDENTIFIER);

            const result = await app.runWithoutServer([
              "team",
              "member",
              "rm",
              TEAM,
              IDENTIFIER,
              "--server",
              server,
              "--json",
            ]);

            expect(app.envelopeOf(result)).toEqual({
              status: "error",
              cli_version: expect.any(String),
              command: "team:member:rm",
              source: server,
              code: "E_CONFIRMATION_REQUIRED",
              message: `Cannot remove ${IDENTIFIER} from team ${TEAM} without --force in non-interactive mode`,
              hint: `Ask a person first: Remove ${IDENTIFIER} from team ${TEAM} in ${await app.projectPlace(server)}? Pass --force only once they agree.`,
              next_commands: [
                expectedPublicCliCommand(
                  `team member rm ${TEAM} ${IDENTIFIER} --force --server ${server} --cwd ${app.path}`,
                ),
              ],
              details: {
                question: `Remove ${IDENTIFIER} from team ${TEAM} in ${await app.projectPlace(server)}?`,
              },
            });
          },
        );

        it("refuses a team the project does not hold before asking", async () => {
          const app = await aSetUpApp();
          await app.aUser(IDENTIFIER);

          const result = await app.run(["team", "member", "rm", TEAM, IDENTIFIER, "--json"]);

          expect(result).toFailWith("E_NOT_FOUND");
        });

        it("refuses a user the project does not hold before asking", async () => {
          const app = await aSetUpApp();
          await app.aTeam(TEAM);

          const result = await app.run(["team", "member", "rm", TEAM, IDENTIFIER, "--json"]);

          expect(result).toFailWith("E_NOT_FOUND");
        });

        it("removes no one", async () => {
          const app = await aSetUpApp();
          const teamId = await app.aTeam(TEAM);
          const userId = await app.aUser(IDENTIFIER);
          await app.aTeamMember(TEAM, IDENTIFIER);

          await app.run(["team", "member", "rm", TEAM, IDENTIFIER, "--json"]);

          expect(await app.teamMemberIds(teamId)).toEqual([userId]);
        });
      });
    });

    describe("rendered for a terminal", () => {
      it("says who left which team, as the envelope's title does", async () => {
        const app = await aSetUpApp();
        await app.aTeam(TEAM);
        await app.aUser(IDENTIFIER);
        await app.aTeamMember(TEAM, IDENTIFIER);

        const result = await app.run(["team", "member", "rm", TEAM, IDENTIFIER, "--force"]);

        expect(result.stdout.split("\n")[0]).toBe(`Removed ${IDENTIFIER} from team ${TEAM}`);
      });

      it("draws the dry run's headline", async () => {
        const app = await aSetUpApp();

        const result = await app.run(["team", "member", "rm", TEAM, IDENTIFIER, "--dry-run"]);

        expect(result.stdout.split("\n")[0]).toBe(
          `Would remove user ${IDENTIFIER} from team ${TEAM} (dry run)`,
        );
      });

      it("spells out a control character in the team's name", async () => {
        const app = await aSetUpApp();
        await app.aTeam("Sup\u001b[2Jport");
        await app.aUser(IDENTIFIER);
        await app.aTeamMember("Sup\u001b[2Jport", IDENTIFIER);

        const result = await app.run([
          "team",
          "member",
          "rm",
          "Sup\u001b[2Jport",
          IDENTIFIER,
          "--force",
        ]);

        expect(result.stdout.split("\n")[0]).toBe(
          `Removed ${IDENTIFIER} from team Sup\\x1b[2Jport`,
        );
      });

      it("spells out a control character in the question it refuses with", async () => {
        const app = await aSetUpApp();
        await app.aTeam("Sup\u001b[2Jport");
        await app.aUser(IDENTIFIER);
        await app.aTeamMember("Sup\u001b[2Jport", IDENTIFIER);

        const result = await app.run(["team", "member", "rm", "Sup\u001b[2Jport", IDENTIFIER]);

        expect(result).toSay(`Remove ${IDENTIFIER} from team Sup\\x1b[2Jport in`);
        expect(result.stderr).not.toContain("\u001b");
      });
    });
  });
});
