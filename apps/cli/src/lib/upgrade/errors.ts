import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/lib-error";
import type { PackageCommand } from "@/lib/pm";

/** Why an upgrade failed, as the CLI words it. */
export type UpgradeReason = "upgrade-release-lookup-failed" | "upgrade-install-failed";

/**
 * The newest release could not be looked up. Its message is generic on purpose:
 * a caller words the failure for its own person, with its own suggestions.
 */
export class ReleaseLookupError extends ZitadelLibError {
  /** The class's name, which a log or a stack trace shows. */
  override readonly name: string = "ReleaseLookupError";

  /** The error code it is reported with. */
  override readonly code: ZitadelErrorCode = "E_NETWORK";

  /** Why it failed. */
  override readonly reason: UpgradeReason = "upgrade-release-lookup-failed";

  /**
   * Takes no arguments: there is nothing to say beyond the fact that the lookup
   * found no release.
   */
  constructor() {
    super("Could not look up the latest Zitadel release");
  }
}

/**
 * The package manager failed to install the new packages. It carries the install
 * and the failure, and nothing about how either is worded, so a caller words the
 * failure for its own person.
 */
export class InstallError extends ZitadelLibError {
  /** The class's name, which a log or a stack trace shows. */
  override readonly name: string = "InstallError";

  /** The error code it is reported with. */
  override readonly code: ZitadelErrorCode = "E_VALIDATION";

  /** Why it failed. */
  override readonly reason: UpgradeReason = "upgrade-install-failed";

  /**
   * The install, as the person's shell reads it, so it can be offered again.
   */
  readonly command: PackageCommand;

  /**
   * @param command - The install, as the person's shell reads it.
   * @param cause - What the package manager failed with.
   */
  constructor(command: PackageCommand, cause: unknown) {
    super("Could not install the new packages", cause);
    this.command = command;
  }

  /**
   * Nothing: the install and what it failed with are the hint's and the next
   * commands' to show.
   *
   * @returns No facts.
   */
  override get details(): Readonly<Record<string, unknown>> {
    return {};
  }
}
