import { MethodDisableCommand } from "@/cli/commands/sign-in/command";
import { CommandGroups } from "@/cli/commands/groups";

/**
 * `zitadel sign-in passkey disable` — disable passkey sign-in for a user schema.
 */
export default class SignInPasskeyDisable extends MethodDisableCommand {
  static override description = "Disable passkey sign-in for a user schema.";
  static override group = CommandGroups.signIn;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> sign-in passkey disable",
    "<%= config.bin %> sign-in passkey disable --schema customers",
  ];

  /**
   * The method this command turns off.
   */
  protected readonly method = "passkey";
}
