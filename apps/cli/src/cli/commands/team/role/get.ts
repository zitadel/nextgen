import { TeamService, UserService } from "@/lib/backend";
import { type CommandGroup, CommandGroups } from "@/cli/commands/groups";
import { type Admitted, type CommandResult, nonBlankArg } from "@/cli/core";
import { fieldsFlag } from "@/cli/core/tabulatable";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { ReadCommand } from "@/cli/commands/bases";
import { OnAProject } from "@/cli/commands/on-a-project";
import { Telemetered } from "@/cli/telemetry/telemetered";
import type { TeamFamily } from "@/cli/commands/team/family";

/**
 * `zitadel team role get <team> <user>` — show the role a member holds on a
 * team: `admin`, `editor`, `viewer`, or none. Membership alone gives nothing
 * (ADR 099 §2), so a member without a role reads as `none`.
 */
export default class TeamRoleGet extends Telemetered(OnAProject(ReadCommand)) {
  static override description = "Show the role a member holds on a team.";
  static override group: CommandGroup = CommandGroups.usersAndAccess;
  static override groupOrder = 3;

  static override examples = [
    "<%= config.bin %> team role get Support alice@acme.com",
    "<%= config.bin %> team role get Support bob@acme.com --project proj_01KX3RG8A7F0N9WD3P2E4YM5C1 --json",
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
  static override flags = {
    fields: fieldsFlag({
      fallback: ["role"],
      shape: {
        known: new Set(["team_id", "user_id", "role", "role_assignment_id", "created_at"]),
        open: [],
      },
    }),
  };

  /**
   * Whose teams the command acts on: a project's (`team …`), or the
   * platform's (`platform team …`), which the platform's command sets.
   */
  protected readonly family: TeamFamily = "team";

  /**
   * Reads the member's role and shows it.
   *
   * @param input - The flags and arguments of the run.
   * @returns The role, as a record; `role` is `null` when they hold none.
   */
  protected async execute({ args, flags }: Admitted<typeof TeamRoleGet>): Promise<CommandResult> {
    const teamService = await this.service(TeamService);
    const team = await teamService.get(args.team);
    const user = await (await this.service(UserService)).member(args.user);
    const held = await teamService.getRole(team.id, user.id);

    const record = {
      team_id: team.id,
      user_id: user.id,
      role: held?.role ?? null,
      role_assignment_id: held?.role_assignment_id ?? null,
      created_at: held?.created_at ?? null,
    };
    const who = escapeControlCharacters(user.identifier ?? user.id);
    const where = escapeControlCharacters(team.name);
    const title =
      held === undefined
        ? `${who} holds no role on team ${where}`
        : `${who} is ${held.role} on team ${where}`;
    const view = this.viewRecord(record, flags.fields, []);

    const setArgs = { team: team.name, user: user.identifier ?? user.id, role: "<role>" } as const;
    return {
      status: "ok",
      data: view.data,
      summary: {
        title,
        sections: [],
        lines: this.tabulateDetail(undefined, view.columns, {
          ...record,
          role: record.role ?? "none",
          role_assignment_id: record.role_assignment_id ?? "",
          created_at: record.created_at ?? "",
        }).split("\n"),
      },
      ...(held === undefined
        ? {
            next: {
              commands: [
                this.suggest(
                  this.family === "team"
                    ? { id: "team:role:set", args: setArgs }
                    : { id: "platform:team:role:set", args: setArgs },
                ),
              ],
            },
          }
        : {}),
    };
  }
}
