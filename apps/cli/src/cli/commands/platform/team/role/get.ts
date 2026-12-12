import TeamRoleGet from "@/cli/commands/team/role/get";
import { CommandGroups } from "@/cli/commands/groups";
import { PlatformTeams } from "@/cli/commands/signed-in";

/**
 * `zitadel platform team role get <team> <user>` — show the role a member holds on one of the platform's teams. It is
 * `team role get` on the platform, as you.
 */
export default class PlatformTeamRoleGet extends PlatformTeams(TeamRoleGet) {
  static override description = "Show the role a member holds on a platform team.";
  static override group = CommandGroups.platformAccounts;
  static override groupOrder = 2;

  static override examples = [
    "<%= config.bin %> platform team role get Support alice@acme.com",
    "<%= config.bin %> platform team role get Support alice@acme.com --json",
  ];

  protected override readonly family = "platform team";
}
