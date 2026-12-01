import { Flags } from "@oclif/core";
import { META_SCHEMA_DIR } from "@zitadel/config/meta-schemas";
import { pinningConfigSchema } from "@zitadel/config/schemas";

import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, BaseCommand, type CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { reads, type Refused, whole } from "@/cli/core/flags";
import { refuseOutsideProject } from "@/cli/core/not-a-project";
import { Previewable } from "@/cli/core/previewable";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { MetaSchemas } from "@/lib/meta-schemas";
import { WHAT_CHANGED } from "@/lib/suggestion";
import { relatedFlags } from "@/lib/suggestion/relations";
import { DiskStore, PinningSettings, ZitadelConfig } from "@/lib/zitadel";

/**
 * How many earlier deployments a pin may still reach: a whole number the
 * pinning settings' own schema takes.
 */
const KEEP = {
  schema: whole.pipe(pinningConfigSchema.shape.keep.unwrap()),
  refusal: {
    message: "{value} is not a valid keep",
    hint: "Use a whole number from 0 to 10.",
  },
} as const satisfies Refused<number>;

/**
 * `zitadel settings pinning` — set how many earlier deployments a release pin
 * may still reach once the next release is deployed.
 *
 * Writes `keep` into the one settings file under `.zitadel/pinning/`, creating
 * it when there is none, and the dialect meta-schema its `$schema` points at
 * when the project's copy is missing or outdated. Purely local: the next
 * `zitadel deploy` ships it, and a release without the file keeps none.
 */
export default class SettingsPinning extends Telemetered(Previewable(BaseCommand)) {
  static override description =
    "Set how many earlier deployments a release pin may still reach: write keep into .zitadel/pinning/.";
  static override group = CommandGroups.projectSettings;

  static override examples = [
    "<%= config.bin %> settings pinning --keep 2",
    "<%= config.bin %> settings pinning --keep 0",
  ];
  static override flags = relatedFlags(
    {
      keep: Flags.custom<number>({
        parse: reads(KEEP),
      })({
        description:
          "How many earlier deployments on each target a pin may still reach after the next deploy, newest first. 0 cuts every earlier deployment off for good.",
      }),
    },
    { keep: { required: true } },
  );

  /**
   * Says which files setting `keep` would write, without writing.
   *
   * @param input.flags - The run's `--keep`.
   * @returns The dry run's envelope.
   */
  protected async preview({ flags }: Admitted<typeof SettingsPinning>): Promise<CommandResult> {
    const { file, changed, written } = await this.kept(flags.keep, true);
    const lines = written.map((path) => {
      return `Would write ${path}`;
    });
    if (!changed) {
      const title = `${alreadyKeeping(flags.keep)} (dry run)`;
      return {
        status: "ok",
        data: {
          title,
          dry_run: true,
          keep: flags.keep,
          ...(written.length === 0 ? {} : { files_would_write: written }),
        },
        summary: {
          title,
          sections: [],
          lines: written.length > 0 ? lines : [nothingToWrite(file)],
        },
      };
    }
    const result = dryRunResult({
      verb: "set",
      topic: "pinning",
      noun: `pinning to keep ${deployments(flags.keep)} in ${file}`,
      next: await this.again("settings:pinning", { without: ["dryRun"] }),
    });
    return {
      ...result,
      pretty: undefined,
      data: { ...(result.data as object), keep: flags.keep, files_would_write: written },
      summary: { ...result.summary, lines },
    };
  }

  /**
   * Sets `keep`: writes the settings file into the project.
   *
   * @param input.flags - The run's `--keep`.
   * @returns The envelope of the run.
   */
  protected async apply({ flags }: Admitted<typeof SettingsPinning>): Promise<CommandResult> {
    const { file, changed, written } = await this.kept(flags.keep, false);
    const already = alreadyKeeping(flags.keep);
    if (written.length === 0) {
      return {
        status: "skipped",
        reason: "already-set",
        data: { title: already, keep: flags.keep },
        summary: { title: already, sections: [], lines: [nothingToWrite(file)] },
      };
    }
    const lines = written.map((path) => {
      return `Wrote ${path}`;
    });
    if (!changed) {
      // `keep` was set, but its meta-schema was missing or outdated.
      return {
        status: "ok",
        data: { title: already, keep: flags.keep, files_written: written },
        summary: { title: already, sections: [], lines },
      };
    }
    const title = `Set pinning to keep ${deployments(flags.keep)} in ${file}`;
    return {
      status: "ok",
      data: { title, keep: flags.keep, files_written: written },
      summary: { title, sections: [], lines },
      next: {
        actions: ["See the diff with a dry run, then publish the setting with the next release."],
        commands: [
          this.suggest({ id: "deploy", flags: { dryRun: true } }),
          this.suggest({ id: "deploy", flags: { message: WHAT_CHANGED } }),
        ],
      },
    };
  }

  /**
   * The checks and the writes a dry run and the real run share: the settings
   * the project has get `keep` set, keeping their path; a project without any
   * gets the one file. A broken settings file, or a second one, is refused as
   * `deploy` refuses it. The CLI-owned meta-schema the file's `$schema` points
   * at is written when missing or outdated, as `doctor --fix` does, also when
   * `keep` was already set.
   *
   * @param keep - How many earlier deployments a pin may still reach.
   * @param dryRun - Whether the files are only checked, never written.
   * @returns The settings file's path, whether `keep` changed, and the
   *   project-relative paths written (or that would be), the settings file
   *   first when it was.
   */
  private async kept(
    keep: number,
    dryRun: boolean,
  ): Promise<{
    readonly file: string;
    readonly changed: boolean;
    readonly written: readonly string[];
  }> {
    await refuseOutsideProject(this.cwd, "the pinning settings live under .zitadel/.");
    const store = new DiskStore(this.cwd);
    const config = (await ZitadelConfig.loadKinds(store, ["pinning"]))
      .refuseBroken(store)
      .refuseSecondPinning();
    const existing = config.pinning.all[0];
    const edit = existing === undefined ? undefined : existing.withKeep(keep);
    const document = edit?.document ?? PinningSettings.keeping(keep);
    const changed = edit?.changed !== false;
    if (changed) {
      const change = config.pinning.put(document);
      if (dryRun) {
        await change.check(store);
      } else {
        await change.save(store);
      }
    }
    const meta = MetaSchemas.of(this.cliVersion).only((schema) => {
      return schema.path === `${META_SCHEMA_DIR}/pinning-settings.json`;
    });
    const metaWrites = await meta.write(this.cwd, { dryRun });
    const metaPaths = metaWrites.written.flatMap((artifact) => {
      return artifact.kind === "file" ? [artifact.path] : [];
    });
    return {
      file: document.path,
      changed,
      written: changed ? [document.path, ...metaPaths] : metaPaths,
    };
  }
}

/**
 * How many earlier deployments `keep` names, as a person reads it.
 *
 * @param keep - How many earlier deployments a pin may still reach.
 * @returns The count with its noun.
 */
function deployments(keep: number): string {
  if (keep === 0) {
    return "no earlier deployment";
  }
  return keep === 1 ? "1 earlier deployment" : `${keep} earlier deployments`;
}

/**
 * The headline of a run that found `keep` already set.
 *
 * @param keep - How many earlier deployments a pin may still reach.
 * @returns The headline.
 */
function alreadyKeeping(keep: number): string {
  return `Pinning already keeps ${deployments(keep)}`;
}

/**
 * What a run that finds nothing to write says it left alone.
 *
 * @param file - The settings file.
 * @returns The line.
 */
function nothingToWrite(file: string): string {
  return `${file} already holds this setting, so nothing was written`;
}
