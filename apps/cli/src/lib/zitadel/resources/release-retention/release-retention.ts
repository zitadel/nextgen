import { RELEASE_RETENTION_FILE_SCHEMA_REF } from "@zitadel/config/meta-schemas";
import { releaseRetentionConfigSchema } from "@zitadel/config/schemas";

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
 * What the release retention settings hold once their contract took the body.
 */
export type ReleaseRetentionSettingsValue = ContractValue<typeof releaseRetentionConfigSchema>;

/**
 * The release retention settings in `.zitadel/releases/retention.json`: how
 * many earlier deployments each target retains, for flow starts that request
 * their release with `X-Zitadel-Release`, once the release is deployed, sent as
 * the bundle's `release_retention`.
 */
export class ReleaseRetentionSettings extends ConfigDocument<ReleaseRetentionSettingsValue> {
  /**
   * The contract the release retention settings are held to.
   */
  static readonly CONTRACT: DocumentContract<typeof releaseRetentionConfigSchema> = {
    kind: "release-retention",
    rule: "contract/release-retention",
    schema: releaseRetentionConfigSchema,
  };

  /**
   * Where the settings live: `.zitadel/releases/retention.json`.
   */
  static readonly PATH =
    `${CONFIG_DIRECTORIES.releaseRetention}/${CONFIG_FILES.releaseRetention}` as const;

  /**
   * What kind of document this is: the release retention settings.
   */
  readonly kind = "release-retention";

  /**
   * Hold settings the release retention contract took.
   *
   * @param file - The project-relative path and the body as written.
   * @param value - What the contract parsed the body to.
   * @param status - Where it stands against the file on disk.
   */
  private constructor(
    file: DocumentFile,
    value: ReleaseRetentionSettingsValue,
    status: DocumentStatus,
  ) {
    super(file, value, status);
  }

  /**
   * Read a release retention settings file: the settings, or the broken file it is.
   *
   * @param file - The file.
   * @returns The settings, marked as read, or the broken file.
   */
  static read(file: ReadableFile): ReleaseRetentionSettings | BrokenFile {
    return ReleaseRetentionSettings.readFile(
      ReleaseRetentionSettings.CONTRACT,
      file,
      (value, parsed) => {
        return new ReleaseRetentionSettings(parsed, value, "read");
      },
    );
  }

  /**
   * Take release retention settings as read.
   *
   * @param file - The file.
   * @returns The settings, marked as read.
   * @throws {@link BrokenFilesError} When the release retention contract refuses the body.
   */
  static of(file: DocumentFile): ReleaseRetentionSettings {
    return ReleaseRetentionSettings.build(file, "read");
  }

  /**
   * New settings, not yet written: saving them never replaces a file already
   * there.
   *
   * @param file - Where they go, and what they hold.
   * @returns The settings, marked as created.
   * @throws {@link BrokenFilesError} When the release retention contract refuses the body.
   */
  static create(file: DocumentFile): ReleaseRetentionSettings {
    return ReleaseRetentionSettings.build(file, "created");
  }

  /**
   * The settings a project without any gets: `keep`, at {@link PATH}, with
   * the editor's `$schema` pointer.
   *
   * @param keep - How many earlier deployments each target retains.
   * @returns The settings, marked as created.
   * @throws {@link BrokenFilesError} When the release retention contract refuses `keep`.
   */
  static keeping(keep: number): ReleaseRetentionSettings {
    return ReleaseRetentionSettings.create({
      path: ReleaseRetentionSettings.PATH,
      body: { $schema: RELEASE_RETENTION_FILE_SCHEMA_REF, keep },
    });
  }

  /**
   * Make settings of a body that must pass the release retention contract, as every
   * factory does.
   *
   * @param file - The project-relative path and the body.
   * @param status - Where it stands against the file on disk.
   * @returns The settings.
   * @throws {@link BrokenFilesError} When the release retention contract refuses the body.
   */
  private static build(file: DocumentFile, status: DocumentStatus): ReleaseRetentionSettings {
    return new ReleaseRetentionSettings(
      file,
      ReleaseRetentionSettings.parseFile(ReleaseRetentionSettings.CONTRACT, file),
      status,
    );
  }

  /**
   * The settings with `keep` set.
   *
   * @param keep - How many earlier deployments each target retains.
   * @returns The edit: the same settings when the file already states it.
   * @throws {@link BrokenFilesError} When the release retention contract refuses `keep`.
   */
  withKeep(keep: number): Edit<ReleaseRetentionSettings> {
    if (this.value.keep === keep) {
      return { document: this, changed: false, skipped: [] };
    }
    return {
      document: ReleaseRetentionSettings.build(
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
