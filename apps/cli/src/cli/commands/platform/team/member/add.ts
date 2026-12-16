import TeamMemberAdd from "@/cli/commands/team/member/add";
import { CommandGroups } from "@/cli/commands/groups";
import { PlatformTeams } from "@/cli/commands/signed-in";

/**
 * `zitadel platform team member add <team> <user>` — add a person who has a platform account to one of the platform's teams. It is
 * `team member add` on the platform, as you.
 */
export default class PlatformTeamMemberAdd extends PlatformTeams(TeamMemberAdd) {
  static override description = "Add an existing platform user to a platform team.";
  static override group = CommandGroups.platformAccounts;
  static override groupOrder = 2;

  static override examples = ["<%= config.bin %> platform team member add Support alice@acme.com"];

  protected override readonly family = "platform team";
}
