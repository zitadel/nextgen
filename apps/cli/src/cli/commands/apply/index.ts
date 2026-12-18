import { isAbsolute, relative, resolve, sep } from "node:path";

import { Args, Flags } from "@oclif/core";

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
  connections: "connections",
  policies: "policies",
  applications: "applications",
  branding: "branding",
  oauth: "oauth",
} as const;

/** The bundle the API takes. */
type Bundle = Parameters<ZitadelClient["publishConfiguration"]>[1]["bundle"];

/** How a save is sent, from the command's flags. */
interface SaveOptions {
  readonly dryRun: boolean;
  readonly strict: boolean;
  readonly force: boolean;
}

/** One resource a change would break, or breaks, as the server names it. */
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
  hint: "Fix what is listed, or save the resources it names in the same `zitadel apply`.",
} as const satisfies Refusal;

/** How a save that would overwrite changes made outside your files is refused. */
const OVERWRITE_REFUSAL = {
  code: "E_CONFLICT",
  message:
    "Not saved. It would overwrite what was changed through the API or the console:{problems}",
  hint: "Copy those changes into your files and apply again, or overwrite them with --force.",
  next: ["{next}"],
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
  hint: "Name a file in .zitadel/schemas, flows, connections, policies, applications, branding or oauth.",
} as const satisfies Refusal;

/**
 * The `apply` command: saves the configuration in `.zitadel/`, or one file of it,
 * and makes it live in the same step. The server refuses a change only for what
 * is wrong with the files it saves, and warns about what the change leaves
 * wrong elsewhere.
 */
export default class Apply extends Telemetered(ChangeCommand) {
  static override description =
    "Save your local configuration and make it live.\n\nSaves .zitadel/, or the one file you name, to the project, and it is live at once. Nothing the folder does not hold is removed. The save is refused only for what is wrong with the files it saves; what it leaves wrong elsewhere comes back as a warning, and --strict refuses on those too. It never overwrites what was changed through the API or the console since your files last saved it, unless you pass --force. Use --dry-run to check without saving.";
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 7;

  static override examples = [
    "<%= config.bin %> apply",
    "<%= config.bin %> apply .zitadel/schemas/end-user.json",
    "<%= config.bin %> apply --dry-run",
    "<%= config.bin %> apply --strict",
  ];
  static override args = {
    file: Args.string({
      description: "One resource file to save. Without it, the whole .zitadel/ folder.",
    }),
  };

  static override flags = {
    strict: Flags.boolean({
      description:
        "Refuse the save on a warning too: when it leaves another resource unfit, or the authentication policy unmet.",
    }),
    force: Flags.boolean({
      description:
        "Overwrite what was changed through the API or the console since your files last saved it.",
    }),
  };

  /**
   * Checks the change and writes nothing.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview({ args, flags }: Admitted<typeof Apply>): Promise<CommandResult> {
    return this.send(args.file, { dryRun: true, strict: flags.strict, force: flags.force });
  }

  /**
   * Saves the change and makes it live.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply({ args, flags }: Admitted<typeof Apply>): Promise<CommandResult> {
    return this.send(args.file, { dryRun: false, strict: flags.strict, force: flags.force });
  }

  /**
   * Sends the folder, or the one file, as a bundle.
   *
   * @param file - The one file to save, undefined for the folder.
   * @param options - Whether to check only, refuse on warnings, and overwrite.
   * @returns The envelope.
   * @throws {ZitadelError} When the server refuses the change.
   */
  private async send(file: string | undefined, options: SaveOptions): Promise<CommandResult> {
    const bundle = await this.bundleOf(file);
    const { client, projectId } = await this.connect();
    const count = Object.values(bundle).reduce((total: number, entry) => {
      return total + (Array.isArray(entry) ? entry.length : 1);
    }, 0);
    try {
      const applied = await client.publishConfiguration(projectId, {
        bundle: bundle as Bundle,
        dry_run: options.dryRun,
        strict: options.strict,
        force: options.force,
      });
      const title = options.dryRun ? "Valid. Nothing was saved." : "Saved. Live now.";

      return {
        status: "ok",
        data: {
          title,
          version: applied.version,
          live: applied.live,
          resources: count,
          warnings: applied.warnings,
        },
        warnings: applied.warnings.map((warning) => {
          return `${escapeControlCharacters(warning.resource)}: ${escapeControlCharacters(warning.message)} (${warning.rule})`;
        }),
        summary: { title, sections: [] },
        next: { commands: [] },
      };
    } catch (error) {
      throw await this.refused(error);
    }
  }

  /**
   * The refusal a failed save is reported as.
   *
   * @param error - What the request threw.
   * @returns The refusal, or the error itself when the server said something else.
   */
  private async refused(error: unknown): Promise<unknown> {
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
    if (body.code === "integrity.would_overwrite" && details?.failures !== undefined) {
      const problems = details.failures.map((failure) => {
        return `\n  ${escapeControlCharacters(failure.resource)}`;
      });

      return refusalError(
        { ...OVERWRITE_REFUSAL, details: { failures: details.failures } },
        { problems: problems.join("") },
        { next: await this.again("apply", { with: { force: true } }) },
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
