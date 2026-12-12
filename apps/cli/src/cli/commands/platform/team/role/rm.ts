import TeamRoleRm from "@/cli/commands/team/role/rm";
import { CommandGroups } from "@/cli/commands/groups";
import { PlatformTeams } from "@/cli/commands/signed-in";

/**
 * `zitadel platform team role rm <team> <user>` — take a member's role on one of the platform's teams away. It is
 * `team role rm` on the platform, as you.
 */
export default class PlatformTeamRoleRm extends PlatformTeams(TeamRoleRm) {
  static override description = "Take a member's role on a platform team away; they stay a member.";
  static override group = CommandGroups.platformAccounts;
  static override groupOrder = 2;

  static override examples = ["<%= config.bin %> platform team role rm Support alice@acme.com"];

  protected override readonly family = "platform team";
}
