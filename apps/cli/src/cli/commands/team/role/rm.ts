import { TeamService, UserService } from "@/lib/backend";
import { type CommandGroup, CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { deletedData } from "@/cli/core/envelope";
import { refusalError } from "@/cli/core/refusal";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { RemoveCommand } from "@/cli/commands/bases";
import { OnAProject } from "@/cli/commands/on-a-project";
import { Telemetered } from "@/cli/telemetry/telemetered";
import type { TeamFamily } from "@/cli/commands/team/family";
import { LAST_ADMIN_REFUSAL } from "./set";

/**
 * `zitadel team role rm <team> <user>` — take a member's role on a team away.
 * They stay a member, which gives nothing on the team's projects (ADR 099
 * §2). The last active admin keeps admin while other members stay, and the
 * owner of a personal team keeps it unless a platform admin takes it.
 * Removing the role of a member who holds none changes nothing.
 */
export default class TeamRoleRm extends Telemetered(
  OnAProject(
    RemoveCommand(
      "Remove the role without the confirmation prompt. Required when non-interactive.",
    ),
  ),
) {
  static override description = "Take a member's role on a team away; they stay a member.";
  static override group: CommandGroup = CommandGroups.usersAndAccess;
  static override groupOrder = 3;

  static override examples = [
    "<%= config.bin %> team role rm Support alice@acme.com",
    "<%= config.bin %> team role rm Support alice@acme.com --force",
  ];
  static override args = {
    team: nonBlankArg({
      required: true,
      description: "The team, by its name or its id.",
    }),
    user: nonBlankArg({
      required: true,
      description: "The member, by their identifier or their id.",
    }),
  };

  /**
   * Whose teams the command acts on: a project's (`team …`), or the
   * platform's (`platform team …`), which the platform's command sets.
   */
  protected readonly family: TeamFamily = "team";

  /**
   * Says whose role would be taken away, without connecting or changing it.
   *
   * @param input - The flags and arguments of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ args }: Admitted<typeof TeamRoleRm>): Promise<CommandResult> {
    return dryRunResult({
      verb: "remove",
      topic: `${this.family} role`,
      noun: "user",
      id: args.user,
      clause: `on team ${args.team}`,
      next: await this.realRun(),
    });
  }

  /**
   * Takes the role away, after asking. The team and the user are found before
   * the question, so a name that names nothing is refused without asking.
   *
   * @param input - The flags and arguments of the run.
   * @returns The run's envelope.
   */
  protected async apply({ args }: Admitted<typeof TeamRoleRm>): Promise<CommandResult> {
    return await this.confirmed({
      verb: "remove",
      name: `remove the role of ${args.user} on team ${args.team}`,
      message: async () => {
        return `Remove the role of ${escapeControlCharacters(args.user)} on team ${escapeControlCharacters(args.team)} in ${await this.projectOnServer()}?`;
      },
      prepare: async () => {
        const team = await (await this.service(TeamService)).get(args.team);
        const user = await (await this.service(UserService)).member(args.user);

        return { team, user };
      },
      apply: async (_consent, { team, user }) => {
        const removal = await (await this.service(TeamService)).removeRole(team.id, user.id);
        if (removal.outcome === "last-admin") {
          throw refusalError(
            LAST_ADMIN_REFUSAL,
            {
              user: user.identifier ?? user.id,
              team: team.name,
              teamId: team.id,
              userId: user.id,
            },
            {
              next:
                this.family === "team"
                  ? {
                      id: "team:role:set",
                      args: { team: team.name, user: "<user>", role: "admin" },
                    }
                  : {
                      id: "platform:team:role:set",
                      args: { team: team.name, user: "<user>", role: "admin" },
                    },
            },
          );
        }
        const title = `Removed the role of ${escapeControlCharacters(user.identifier ?? user.id)} on team ${escapeControlCharacters(team.name)}`;

        return {
          status: "ok",
          data: deletedData({ title, team_id: team.id, user_id: user.id }),
          summary: {
            title,
            sections: [],
          },
        };
      },
    });
  }
}
