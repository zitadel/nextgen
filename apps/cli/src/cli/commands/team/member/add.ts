import { TeamService, UserService } from "@/lib/backend";
import { type CommandGroup, CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { ChangeCommand } from "@/cli/commands/bases";
import { OnAProject } from "@/cli/commands/on-a-project";
import { Telemetered } from "@/cli/telemetry/telemetered";
import type { TeamFamily } from "@/cli/commands/team/family";

/**
 * `zitadel team member add <team> <user>` — add an existing user of the
 * project to a team as an active member, so they hold the team's roles.
 *
 * The team is named by its name or id and the user by their identifier or id.
 * Adding a member again changes nothing, and adding a removed one makes them
 * active again.
 */
export default class TeamMemberAdd extends Telemetered(OnAProject(ChangeCommand)) {
  static override description = "Add an existing user to a team.";
  static override group: CommandGroup = CommandGroups.usersAndAccess;
  static override groupOrder = 2;

  static override examples = [
    "<%= config.bin %> team member add Support alice@acme.com",
    "<%= config.bin %> team member add team_01KX3RG8A7F0N9WD3P2E4YM5C1 user_01KX5N7C9D2E7F0N9WD3P2E4YM6",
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
   * Says which user would join which team, without connecting or adding them.
   *
   * @param input - The flags and arguments of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ args }: Admitted<typeof TeamMemberAdd>): Promise<CommandResult> {
    return dryRunResult({
      verb: "add",
      topic: `${this.family} member`,
      noun: "user",
      id: args.user,
      clause: `to team ${args.team}`,
      next: await this.realRun(),
    });
  }

  /**
   * Adds the user to the team.
   *
   * @param input - The flags and arguments of the run.
   * @returns The run's envelope.
   */
  protected async apply({ args }: Admitted<typeof TeamMemberAdd>): Promise<CommandResult> {
    const teamService = await this.service(TeamService);
    const userService = await this.service(UserService);
    const team = await teamService.get(args.team);
    const user = await userService.member(args.user);
    const membership = await teamService.addMember(team.id, user.id);

    const title = `Added ${escapeControlCharacters(user.identifier ?? user.id)} to team ${escapeControlCharacters(team.name)}`;

    return {
      status: "ok",
      data: {
        title,
        team_id: membership.team_id,
        user_id: membership.user_id,
        status: membership.status,
      },
      summary: {
        title,
        sections: [],
      },
      next: {
        commands: [
          this.suggest({
            id: "user:list",
            flags: { filter: `team_id=equals:${membership.team_id}` },
          }),
        ],
      },
    };
  }
}
