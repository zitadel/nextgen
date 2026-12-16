import { Publisher } from "@/lib/publish";
import { warnings } from "@/lib/ui";

import type { InitialDeployment, InitialReleaseInput } from "./types";

/**
 * The first release of a project nothing has been deployed to.
 *
 * Temporary: `project create` offers this deploy until a project is
 * created with its first release, and it goes with it.
 */
export class InitialRelease {
  /** What to publish, to whom, and how the run reports. */
  readonly input: InitialReleaseInput;

  private constructor(input: InitialReleaseInput) {
    this.input = input;
  }

  /**
   * The first release of a project, ready to publish.
   *
   * @param input - The project, the directory and how the run reports.
   * @returns The release.
   */
  static of(input: InitialReleaseInput): InitialRelease {
    return new InitialRelease(input);
  }

  /**
   * Publish `.zitadel/` to a project nothing has been deployed to, the way
   * `deploy` does: build the bundle, validate it and make it live on every
   * primary origin. `deploy`'s diff step is left out, because there is no
   * live configuration to diff against, and so is its guard, because there
   * is nothing to race with.
   *
   * @returns What was published.
   * @throws When the bundle does not validate or the platform refuses it.
   */
  async deploy(): Promise<InitialDeployment> {
    const input = this.input;
    const publisher = new Publisher(input.client, input.projectId);
    const prepared = await publisher.prepare({
      cwd: input.cwd,
      env: input.env,
      mode: "deploy",
      dryRun: false,
      compare: false,
      json: input.json,
    });
    for (const warning of prepared.warnings) {
      warnings.report(warning);
    }
    input.narrate(prepared.notices);
    const applied = await publisher.deployInitial({
      prepared,
      message: input.message,
    });
    return {
      releaseId: applied.releaseId,
      contentHash: applied.revision,
      deploymentId: applied.deploymentId,
      origins: applied.origins,
    };
  }
}
