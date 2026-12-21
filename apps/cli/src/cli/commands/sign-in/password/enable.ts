import { MethodEnableCommand } from "@/cli/commands/sign-in/command";
import { CommandGroups } from "@/cli/commands/groups";

/**
 * `zitadel sign-in password enable` — enable password sign-in for a user schema.
 */
export default class SignInPasswordEnable extends MethodEnableCommand {
  static override description = "Enable password sign-in for a user schema.";
  static override group = CommandGroups.signIn;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> sign-in password enable",
    "<%= config.bin %> sign-in password enable --schema customers",
  ];

  /**
   * The method this command turns on.
   */
  protected readonly method = "password";
}
