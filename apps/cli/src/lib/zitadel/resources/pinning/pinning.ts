import { PINNING_FILE_SCHEMA_REF } from "@zitadel/config/meta-schemas";
import { pinningConfigSchema } from "@zitadel/config/schemas";

import type { BrokenFile } from "@/lib/zitadel/resources/broken";
import {
  ConfigDocument,
  type ContractValue,
  type DocumentContract,
  type DocumentFile,
  type DocumentStatus,
  type Edit,
  type ReadableFile,
} from "@/lib/zitadel/resources/document";
import type { ConfigStore } from "@/lib/zitadel/storage/types";
import { CONFIG_DIRECTORIES, CONFIG_FILES, type JsonObject } from "@/lib/zitadel/types";

/**
 * What the pinning settings hold once their contract took the body.
 */
export type PinningSettingsValue = ContractValue<typeof pinningConfigSchema>;

/**
 * The pinning settings in `.zitadel/releases/pinning.json`: how many earlier
 * deployments an `X-Zitadel-Release` pin may still reach once the release is
 * deployed, sent as the bundle's `pinning`.
 */
export class PinningSettings extends ConfigDocument<PinningSettingsValue> {
  /**
   * The contract the pinning settings are held to.
   */
  static readonly CONTRACT: DocumentContract<typeof pinningConfigSchema> = {
    kind: "pinning",
    rule: "contract/pinning",
    schema: pinningConfigSchema,
  };

  /**
   * Where the settings live: `.zitadel/releases/pinning.json`.
   */
  static readonly PATH = `${CONFIG_DIRECTORIES.pinning}/${CONFIG_FILES.pinning}` as const;

  /**
   * What kind of document this is: the pinning settings.
   */
  readonly kind = "pinning";

  /**
   * Hold settings the pinning contract took.
   *
   * @param file - The project-relative path and the body as written.
   * @param value - What the contract parsed the body to.
   * @param status - Where it stands against the file on disk.
   */
  private constructor(file: DocumentFile, value: PinningSettingsValue, status: DocumentStatus) {
    super(file, value, status);
  }

  /**
   * Read a pinning settings file: the settings, or the broken file it is.
   *
   * @param file - The file.
   * @returns The settings, marked as read, or the broken file.
   */
  static read(file: ReadableFile): PinningSettings | BrokenFile {
    return PinningSettings.readFile(PinningSettings.CONTRACT, file, (value, parsed) => {
      return new PinningSettings(parsed, value, "read");
    });
  }

  /**
   * Take pinning settings as read.
   *
   * @param file - The file.
   * @returns The settings, marked as read.
   * @throws {@link BrokenFilesError} When the pinning contract refuses the body.
   */
  static of(file: DocumentFile): PinningSettings {
    return PinningSettings.build(file, "read");
  }

  /**
   * New settings, not yet written: saving them never replaces a file already
   * there.
   *
   * @param file - Where they go, and what they hold.
   * @returns The settings, marked as created.
   * @throws {@link BrokenFilesError} When the pinning contract refuses the body.
   */
  static create(file: DocumentFile): PinningSettings {
    return PinningSettings.build(file, "created");
  }

  /**
   * The settings a project without any gets: `keep`, at {@link PATH}, with
   * the editor's `$schema` pointer.
   *
   * @param keep - How many earlier deployments a pin may still reach.
   * @returns The settings, marked as created.
   * @throws {@link BrokenFilesError} When the pinning contract refuses `keep`.
   */
  static keeping(keep: number): PinningSettings {
    return PinningSettings.create({
      path: PinningSettings.PATH,
      body: { $schema: PINNING_FILE_SCHEMA_REF, keep },
    });
  }

  /**
   * Make settings of a body that must pass the pinning contract, as every
   * factory does.
   *
   * @param file - The project-relative path and the body.
   * @param status - Where it stands against the file on disk.
   * @returns The settings.
   * @throws {@link BrokenFilesError} When the pinning contract refuses the body.
   */
  private static build(file: DocumentFile, status: DocumentStatus): PinningSettings {
    return new PinningSettings(
      file,
      PinningSettings.parseFile(PinningSettings.CONTRACT, file),
      status,
    );
  }

  /**
   * The settings with `keep` set.
   *
   * @param keep - How many earlier deployments a pin may still reach.
   * @returns The edit: the same settings when the file already states it.
   * @throws {@link BrokenFilesError} When the pinning contract refuses `keep`.
   */
  withKeep(keep: number): Edit<PinningSettings> {
    if (this.value.keep === keep) {
      return { document: this, changed: false, skipped: [] };
    }
    return {
      document: PinningSettings.build(
        { path: this.path, body: { ...this.body, keep } },
        this.editedStatus,
      ),
      changed: true,
      skipped: [],
    };
  }

  /**
   * The body the server receives: the file without the editor-only `$schema`
   * pointer, as the settings reference nothing.
   *
   * @param _store - Unused: the settings hold no `$file` reference.
   * @returns The body to send.
   */
  toWireBody(_store: ConfigStore): JsonObject {
    return this.contractBody;
  }
}
