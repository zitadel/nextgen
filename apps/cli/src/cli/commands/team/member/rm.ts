import { TeamService, UserService } from "@/lib/backend";
import { type CommandGroup, CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { deletedData } from "@/cli/core/envelope";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { RemoveCommand } from "@/cli/commands/bases";
import { OnAProject } from "@/cli/commands/on-a-project";
import { Telemetered } from "@/cli/telemetry/telemetered";
import type { TeamFamily } from "@/cli/commands/team/family";

/**
 * How removing the last active member of a team that owns a project is
 * refused: the project would be left without an owner, so another member
 * joins the team first.
 */
const LAST_OWNER_REFUSAL = {
  code: "E_CONFLICT",
  message: "{user} is the last member of team {team}, which owns a project",
  hint: "Add another member to the team first, then remove {user}.",
  next: ["{next}"],
  details: {
    team_id: "{teamId}",
    user_id: "{userId}",
  },
} as const satisfies Refusal;

/**
 * `zitadel team member rm <team> <user>` — remove a user from a team, so
 * they no longer hold the team's roles. The user keeps their sessions and
 * tokens, and the grants limited to the team are revoked.
 *
 * The last active member of a team that owns a project cannot be removed; add
 * another member first. Removing a user who is not a member changes nothing.
 */
export default class TeamMemberRm extends Telemetered(
  OnAProject(
    RemoveCommand(
      "Remove the member without the confirmation prompt. Required when non-interactive.",
    ),
  ),
) {
  static override description = "Remove a member from a team.";
  static override group: CommandGroup = CommandGroups.usersAndAccess;
  static override groupOrder = 2;

  static override examples = [
    "<%= config.bin %> team member rm Support alice@acme.com",
    "<%= config.bin %> team member rm Support alice@acme.com --force",
  ];
  static override args = {
    team: nonBlankArg({
      required: true,
      description: "The team, by its name or its id.",
    }),
    user: nonBlankArg({
      required: true,
      description: "The user, by their identifier or their id.",
    }),
  };

  /**
   * Whose teams the command acts on: a project's (`team …`), or the
   * platform's (`platform team …`), which the platform's command sets.
   */
  protected readonly family: TeamFamily = "team";

  /**
   * Says which user would leave which team, without connecting or removing them.
   *
   * @param input - The flags and arguments of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ args }: Admitted<typeof TeamMemberRm>): Promise<CommandResult> {
    return dryRunResult({
      verb: "remove",
      topic: `${this.family} member`,
      noun: "user",
      id: args.user,
      clause: `from team ${args.team}`,
      next: await this.realRun(),
    });
  }

  /**
   * Removes the user from the team, after asking. The team and the user are
   * found before the question, so a name that names nothing is refused without
   * asking.
   *
   * @param input - The flags and arguments of the run.
   * @returns The run's envelope.
   */
  protected async apply({ args }: Admitted<typeof TeamMemberRm>): Promise<CommandResult> {
    return await this.confirmed({
      verb: "remove",
      name: `remove ${args.user} from team ${args.team}`,
      message: async () => {
        return `Remove ${args.user} from team ${args.team} in ${await this.projectOnServer()}?`;
      },
      prepare: async () => {
        const team = await (await this.service(TeamService)).get(args.team);
        const user = await (await this.service(UserService)).member(args.user);

        return { team, user };
      },
      apply: async (_consent, { team, user }) => {
        const removal = await (await this.service(TeamService)).removeMember(team.id, user.id);
        if (removal.outcome === "last-owner") {
          throw refusalError(
            LAST_OWNER_REFUSAL,
            {
              user: user.identifier ?? user.id,
              team: team.name,
              teamId: team.id,
              userId: user.id,
            },
            {
              next:
                this.family === "team"
                  ? { id: "team:member:add", args: { team: team.name, user: "<user>" } }
                  : { id: "platform:team:member:add", args: { team: team.name, user: "<user>" } },
            },
          );
        }
        const title = `Removed ${escapeControlCharacters(user.identifier ?? user.id)} from team ${escapeControlCharacters(team.name)}`;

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
