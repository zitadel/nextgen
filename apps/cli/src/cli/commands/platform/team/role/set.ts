import { Args } from "@oclif/core";

import { TEAM_ROLE_NAMES, TeamService, type TeamRoleName, UserService } from "@/lib/backend";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { NotFoundError } from "@/lib/backend/errors";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { ChangeCommand } from "@/cli/commands/bases";
import { OnAProject } from "@/cli/commands/on-a-project";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { PlatformTeams } from "@/cli/commands/signed-in";

/**
 * How taking `admin` from a team's last active admin is refused, by `platform
 * team role set` and `platform team role rm` alike: every team keeps an admin, so another member
 * becomes one first.
 */
export const LAST_ADMIN_REFUSAL = {
  code: "E_CONFLICT",
  message: "{user} is the last admin of team {team}",
  hint: "Make another member the team's admin first, then change {user}'s role.",
  next: ["{next}"],
  details: {
    team_id: "{teamId}",
    user_id: "{userId}",
  },
} as const satisfies Refusal;

/**
 * How giving a role to a user who is not an active member is refused: they
 * join the team first.
 */
const NOT_A_MEMBER_REFUSAL = {
  code: "E_NOT_FOUND",
  message: "{user} is not an active member of team {team}",
  hint: "Add them with `zitadel {add}`, then give the role.",
  next: ["{next}"],
} as const satisfies Refusal;

/**
 * Gives a member a role on a team, as written for a connection;
 * {@link PlatformTeamRoleSet} runs it on the platform, as you.
 */
class TeamRoleSet extends Telemetered(OnAProject(ChangeCommand)) {
  static override args = {
    team: nonBlankArg({
      required: true,
      description: "The team, by its name or its id.",
    }),
    user: nonBlankArg({
      required: true,
      description: "The member, by their identifier or their id.",
    }),
    role: Args.custom<TeamRoleName>({})({
      required: true,
      options: [...TEAM_ROLE_NAMES],
      description:
        "admin manages the team and administers its projects, editor changes them, viewer reads them.",
    }),
  };

  /**
   * Says which role the member would get, without connecting or changing it.
   *
   * @param input - The flags and arguments of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ args }: Admitted<typeof TeamRoleSet>): Promise<CommandResult> {
    return dryRunResult({
      verb: "give",
      topic: "platform team role",
      noun: "user",
      id: args.user,
      clause: `${args.role} on team ${args.team}`,
      next: await this.realRun(),
    });
  }

  /**
   * Sets the member's role.
   *
   * @param input - The flags and arguments of the run.
   * @returns The run's envelope.
   */
  protected async apply({ args }: Admitted<typeof TeamRoleSet>): Promise<CommandResult> {
    const teamService = await this.service(TeamService);
    const team = await teamService.get(args.team);
    const user = await (await this.service(UserService)).member(args.user);
    const outcome = await teamService
      .setRole(team.id, user.id, args.role)
      .catch((error: unknown) => {
        if (error instanceof NotFoundError && error.serverCode === "team.member_not_found") {
          throw refusalError(
            NOT_A_MEMBER_REFUSAL,
            {
              user: user.identifier ?? user.id,
              team: team.name,
              add: "platform team member add",
            },
            {
              next: {
                id: "platform:team:member:add",
                args: { team: team.name, user: user.identifier ?? user.id },
              },
            },
          );
        }
        throw error;
      });
    if (outcome.outcome === "last-admin") {
      throw refusalError(
        LAST_ADMIN_REFUSAL,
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
    const { held } = outcome;
    const title = `${escapeControlCharacters(user.identifier ?? user.id)} is ${held.role} on team ${escapeControlCharacters(team.name)}`;

    return {
      status: "ok",
      data: {
        title,
        team_id: held.team_id,
        user_id: held.user_id,
        role: held.role,
        role_assignment_id: held.role_assignment_id,
        created_at: held.created_at,
      },
      summary: {
        title,
        sections: [],
      },
    };
  }
}

/**
 * `zitadel platform team role set <team> <user> <role>` — give a member of one
 * of the platform's teams `admin`, `editor` or `viewer` on it, in place of the
 * role they held. A role on a team holds on every project the team holds
 * (ADR 099 §1). Team roles are the platform's: a team of a customer project
 * is one of its tenants and holds none.
 *
 * The user must be an active member: add them with `platform team member add`
 * first. Setting the role they hold changes nothing.
 */
export default class PlatformTeamRoleSet extends PlatformTeams(TeamRoleSet) {
  static override description = "Give a platform team member admin, editor or viewer on the team.";
  static override group = CommandGroups.platformAccounts;
  static override groupOrder = 2;

  static override examples = [
    "<%= config.bin %> platform team role set Support alice@acme.com admin",
  ];
}
