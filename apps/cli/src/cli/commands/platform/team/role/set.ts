import TeamRoleSet from "@/cli/commands/team/role/set";
import { CommandGroups } from "@/cli/commands/groups";
import { PlatformTeams } from "@/cli/commands/signed-in";

/**
 * `zitadel platform team role set <team> <user>` — give a member of one of the platform's teams admin, editor or viewer on it; the role holds on every project the team holds. It is
 * `team role set` on the platform, as you.
 */
export default class PlatformTeamRoleSet extends PlatformTeams(TeamRoleSet) {
  static override description = "Give a platform team member admin, editor or viewer on the team.";
  static override group = CommandGroups.platformAccounts;
  static override groupOrder = 2;

  static override examples = [
    "<%= config.bin %> platform team role set Support alice@acme.com admin",
  ];

  protected override readonly family = "platform team";
}
