import { MethodDisableCommand } from "@/cli/commands/sign-in/command";
import { CommandGroups } from "@/cli/commands/groups";

/**
 * `zitadel sign-in password disable` — disable password sign-in for a user schema.
 */
export default class SignInPasswordDisable extends MethodDisableCommand {
  static override description = "Disable password sign-in for a user schema.";
  static override group = CommandGroups.signIn;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> sign-in password disable",
    "<%= config.bin %> sign-in password disable --schema customers",
  ];

  /**
   * The method this command turns off.
   */
  protected readonly method = "password";
}
