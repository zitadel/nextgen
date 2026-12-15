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
 * How removing a team's last active admin while other members stay is
 * refused: every team keeps an admin, so another member becomes one first.
 */
const LAST_ADMIN_REFUSAL = {
  code: "E_CONFLICT",
  message: "{user} is the last admin of team {team}",
  hint: "Make another member the team's admin first, then remove {user}.",
  details: {
    team_id: "{teamId}",
    user_id: "{userId}",
  },
} as const satisfies Refusal;

/**
 * {@link LAST_ADMIN_REFUSAL} for one of the platform's teams, the only teams
 * that hold roles, with the command that makes another member the admin.
 */
const PLATFORM_LAST_ADMIN_REFUSAL = {
  code: "E_CONFLICT",
  message: "{user} is the last admin of team {team}",
  hint: "Make another member the team's admin first, then remove {user}.",
  next: ["{next}"],
  details: {
    team_id: "{teamId}",
    user_id: "{userId}",
  },
} as const satisfies Refusal;

/**
 * `zitadel team member rm <team> <user>` — remove a user from a team. The
 * user keeps their sessions and tokens, and their role assignments limited to
 * the team, their role on it included, are revoked.
 *
 * A team's last active admin cannot be removed while other members stay; make
 * another member its admin first. The owner of a personal team stays in it
 * unless a platform admin removes them. Removing a user who is not a member
 * changes nothing.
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
        if (removal.outcome === "last-admin") {
          // Only the platform's teams hold roles, so only there does a
          // command make another member the admin.
          if (this.family === "platform team") {
            throw refusalError(
              PLATFORM_LAST_ADMIN_REFUSAL,
              {
                user: user.identifier ?? user.id,
                team: team.name,
                teamId: team.id,
                userId: user.id,
              },
              {
                next: {
                  id: "platform:team:role:set",
                  args: { team: team.name, user: "<user>", role: "admin" },
                },
              },
            );
          }
          throw refusalError(LAST_ADMIN_REFUSAL, {
            user: user.identifier ?? user.id,
            team: team.name,
            teamId: team.id,
            userId: user.id,
          });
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
