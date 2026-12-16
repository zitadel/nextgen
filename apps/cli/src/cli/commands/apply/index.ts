import { isAbsolute, relative, resolve, sep } from "node:path";

import { Args } from "@oclif/core";

import { BackendError } from "@/lib/backend";
import { ChangeCommand } from "@/cli/commands/bases";
import { CommandGroups } from "@/cli/commands/groups";
import type { Admitted, CommandResult } from "@/cli/core";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { File } from "@/lib/folder";
import { escapeControlCharacters } from "@/lib/terminal-text";
import type { ZitadelClient } from "@/lib/backend";
import { DiskStore, ZitadelConfig } from "@/lib/zitadel";

/** The bundle key each folder under `.zitadel/` fills. */
const KIND_OF_FOLDER = {
  schemas: "schemas",
  flows: "flow_definitions",
  idps: "idps",
  policies: "policies",
  applications: "applications",
  branding: "branding",
  oauth: "oauth",
} as const;

/** The bundle the API takes. */
type Bundle = Parameters<ZitadelClient["publishConfiguration"]>[1]["bundle"];

/** One resource a change would break, as the server names it. */
interface Failure {
  readonly resource: string;
  readonly rule: string;
  readonly field?: string;
  readonly message: string;
}

/** How a change the server refused is reported, with each resource it would break. */
const NOT_SAVED_REFUSAL = {
  code: "E_VALIDATION",
  message: "Not saved. {problems}",
  hint: "Fix what is listed, or save the resources it names in the same `apply`.",
} as const satisfies Refusal;

/** How a write on top of a configuration that changed meanwhile is reported. */
const CHANGED_MEANWHILE_REFUSAL = {
  code: "E_CONFLICT",
  message: "Not saved. The project's configuration changed since version {expected}",
  hint: "The current version is {current}.",
} as const satisfies Refusal;

/** How a file that is not a resource under `.zitadel/` is refused. */
const NOT_A_RESOURCE_REFUSAL = {
  code: "E_VALIDATION",
  message: "{file} is not a resource file under .zitadel/",
  hint: "Name a file in .zitadel/schemas, flows, idps, policies, applications, branding or oauth.",
} as const satisfies Refusal;

/**
 * The `apply` command: saves the configuration in `.zitadel/`, or one file of it,
 * and makes it live in the same step. The server checks the change against
 * everything else that is live and refuses one that would break something.
 */
export default class Apply extends Telemetered(ChangeCommand) {
  static override description =
    "Save your local configuration and make it live.\n\nSaves .zitadel/, or the one file you name, to the project. The change is checked against everything else that is live: it is live at once, or refused with what it would break. Use --dry-run to check without saving.";
  // Listed only for a project in the validate_on_save mode, by the integrity-mode hook.
  static override hidden = true;
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 7;

  static override examples = [
    "<%= config.bin %> apply",
    "<%= config.bin %> apply .zitadel/schemas/end-user.json",
    "<%= config.bin %> apply --dry-run",
  ];
  static override args = {
    file: Args.string({
      description: "One resource file to save. Without it, the whole .zitadel/ folder.",
    }),
  };

  /**
   * Checks the change and writes nothing.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview({ args }: Admitted<typeof Apply>): Promise<CommandResult> {
    return this.send(args.file, true);
  }

  /**
   * Saves the change and makes it live.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply({ args }: Admitted<typeof Apply>): Promise<CommandResult> {
    return this.send(args.file, false);
  }

  /**
   * Sends the folder, or the one file, as a bundle.
   *
   * @param file - The one file to save, undefined for the folder.
   * @param dryRun - Whether to check only.
   * @returns The envelope.
   * @throws {ZitadelError} When the server refuses the change.
   */
  private async send(file: string | undefined, dryRun: boolean): Promise<CommandResult> {
    const bundle = await this.bundleOf(file);
    const { client, projectId } = await this.connect();
    const count = Object.values(bundle).reduce((total: number, entry) => {
      return total + (Array.isArray(entry) ? entry.length : 1);
    }, 0);
    try {
      const applied = await client.publishConfiguration(projectId, {
        bundle: bundle as Bundle,
        dry_run: dryRun,
      });
      const title = dryRun ? "Valid. Nothing was saved." : "Saved. Live now.";

      return {
        status: "ok",
        data: { title, version: applied.version, live: applied.live, resources: count },
        summary: { title, sections: [] },
        next: { commands: [] },
      };
    } catch (error) {
      throw this.refused(error);
    }
  }

  /**
   * The refusal a failed save is reported as.
   *
   * @param error - What the request threw.
   * @returns The refusal, or the error itself when the server said something else.
   */
  private refused(error: unknown): unknown {
    if (!(error instanceof BackendError) || typeof error.body !== "object" || error.body === null) {
      return error;
    }
    const body = error.body as {
      code?: string;
      details?: { details?: { failures?: readonly Failure[]; version?: string } };
    };
    const details = body.details?.details;
    if (body.code === "integrity.would_break" && details?.failures !== undefined) {
      const problems = details.failures.map((failure) => {
        return `\n  ${escapeControlCharacters(failure.resource)}: ${escapeControlCharacters(failure.message)} (${failure.rule})`;
      });

      return refusalError(
        { ...NOT_SAVED_REFUSAL, details: { failures: details.failures } },
        { problems: `It would break:${problems.join("")}` },
      );
    }
    if (body.code === "integrity.version_conflict") {
      return refusalError(CHANGED_MEANWHILE_REFUSAL, {
        expected: "the one you sent",
        current: details?.version ?? "unknown",
      });
    }

    return error;
  }

  /**
   * The bundle to send: the whole folder, or the one resource a file holds.
   *
   * @param file - The one file to save, undefined for the folder.
   * @returns The bundle.
   * @throws {ZitadelError} When the file is not a resource under `.zitadel/`.
   */
  private async bundleOf(file: string | undefined): Promise<Record<string, unknown>> {
    const store = new DiskStore(this.cwd);
    const config = await ZitadelConfig.loadUnchecked(store);
    const whole: Record<string, unknown> = { ...config.bundle(store).bundle };
    if (file === undefined) {
      return whole;
    }
    const path = isAbsolute(file) ? file : resolve(this.cwd, file);
    const [folder] = relative(resolve(this.cwd, ".zitadel"), path).split(sep);
    const kind = KIND_OF_FOLDER[folder as keyof typeof KIND_OF_FOLDER];
    const text = await File.of(path).readIfExists();
    if (kind === undefined || text === undefined) {
      throw refusalError(NOT_A_RESOURCE_REFUSAL, { file });
    }
    if (kind === "branding" || kind === "oauth") {
      return { [kind]: whole[kind] };
    }
    const { $schema: _, ...written } = JSON.parse(text) as Record<string, unknown>;
    const entries = Array.isArray(whole[kind]) ? (whole[kind] as readonly unknown[]) : [];
    const same = entries.filter((entry) => {
      return JSON.stringify(entry) === JSON.stringify(written);
    });

    return { [kind]: same.length > 0 ? same : [written] };
  }
}
