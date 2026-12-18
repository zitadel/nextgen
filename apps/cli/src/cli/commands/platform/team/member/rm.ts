import TeamMemberRm from "@/cli/commands/team/member/rm";
import { CommandGroups } from "@/cli/commands/groups";
import { PlatformTeams } from "@/cli/commands/signed-in";

/**
 * `zitadel platform team member rm <team> <user>` — remove a member from one of the platform's teams. It is
 * `team member rm` on the platform, as you.
 */
export default class PlatformTeamMemberRm extends PlatformTeams(TeamMemberRm) {
  static override description = "Remove a member from a platform team.";
  static override group = CommandGroups.platformAccounts;
  static override groupOrder = 2;

  static override examples = ["<%= config.bin %> platform team member rm Support alice@acme.com"];

  protected override readonly family = "platform team";
}
