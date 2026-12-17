import { MethodEnableCommand } from "@/cli/commands/sign-in/command";
import { CommandGroups } from "@/cli/commands/groups";

/**
 * `zitadel sign-in passkey enable` — enable passkey sign-in for a user schema.
 */
export default class SignInPasskeyEnable extends MethodEnableCommand {
  static override description = "Enable passkey sign-in for a user schema.";
  static override group = CommandGroups.signIn;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> sign-in passkey enable",
    "<%= config.bin %> sign-in passkey enable --schema customers",
  ];

  /**
   * The method this command turns on.
   */
  protected readonly method = "passkey";
}
