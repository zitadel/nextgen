import { dirname, join } from "node:path";

import type { Folder } from "@/lib/folder";
import { parseJsonObject, stableStringify } from "@/lib/json";

import { ProjectError } from "./errors";
import { SecretFile } from "./secret-file";

/**
 * What the project secret at `.zitadel/secret` holds: the project identity plus
 * the credentials used to talk to the platform in preview and production.
 */
export type ProjectSecretData = {
  project_id: string;
  project_secret: string;
  preview_secret: string;
  /** Exact primary origin patterns that admit requests. */
  primary_origins: string[];
  /** Preview origin patterns that bound which preview URLs may register. */
  preview_origins: string[];
  created_at: string;
  /**
   * When the project was attached to an owning team, recorded by
   * `zitadel claim` when the claim completes on this machine. Optional even
   * once a team is recorded: a team learned from the server (`doctor --fix`,
   * or `zitadel claim` on an already-claimed project) comes without it. The
   * durable record lives on the platform (the team's project grant); this is a
   * local cache so commands can answer "is this already attached?" without a
   * round trip.
   */
  claimed_at?: string;
  /** The team that owns the project; on its own it marks the project as claimed. */
  team_id?: string;
};

/** Where the secret lives, relative to the project's directory. */
const PATH = ".zitadel/secret";

/**
 * A project's secret, `.zitadel/secret`: local credentials that are never
 * committed. It is read whole and validated, so a command never proceeds with
 * partial credentials.
 */
export class ProjectSecret {
  /** What the file holds. */
  readonly data: Readonly<ProjectSecretData>;

  /** The project's folder, which the secret is read from and written back to. */
  private readonly folder: Folder;

  /**
   * @param folder - The project's folder.
   * @param data - What the file holds.
   */
  constructor(folder: Folder, data: Readonly<ProjectSecretData>) {
    this.folder = folder;
    this.data = data;
  }

  /**
   * Whether local secret material is present. Gates commands that need
   * credentials, and signals that secrets were already pulled.
   *
   * @param folder - The project's folder.
   * @returns `true` when the file exists.
   */
  static async exists(folder: Folder): Promise<boolean> {
    return (await folder.stat(PATH)) !== undefined;
  }

  /**
   * Reads, parses and structurally validates `.zitadel/secret`. A missing file
   * becomes an actionable `E_VALIDATION` error pointing at `project create` and
   * `doctor --fix`; a present-but-incomplete file throws.
   *
   * @param folder - The project's folder.
   * @returns The secret.
   * @throws {@link ProjectError} When there is no secret.
   * @throws {@link ProjectError} When the file lacks a required field.
   */
  static async read(folder: Folder): Promise<ProjectSecret> {
    const text = await folder.readIfExists(PATH, { sensitive: true });
    if (text === undefined) {
      throw new ProjectError(".zitadel/secret was not found", {
        code: "E_VALIDATION",
        reason: "project-secret-missing",
      });
    }
    const secret = parseJsonObject(text, PATH);
    if (
      typeof secret.project_id !== "string" ||
      typeof secret.project_secret !== "string" ||
      typeof secret.preview_secret !== "string" ||
      !Array.isArray(secret.preview_origins)
    ) {
      throw new ProjectError(".zitadel/secret is missing required fields", {
        code: "E_VALIDATION",
        reason: "project-secret-invalid",
      });
    }
    // primary_origins was added with kinded origins; older secrets only have
    // preview_origins. A missing array reads as empty so doctor --fix can
    // still rebuild from the rest of the file.
    if (secret.primary_origins === undefined) {
      secret.primary_origins = [];
    }
    if (!Array.isArray(secret.primary_origins)) {
      throw new ProjectError(".zitadel/secret is missing required fields", {
        code: "E_VALIDATION",
        reason: "project-secret-invalid",
      });
    }
    return new ProjectSecret(folder, secret as ProjectSecretData);
  }

  /**
   * This secret with some of its fields changed.
   *
   * @param changes - The fields to replace.
   * @returns A new secret; this one is left as it is.
   */
  with(changes: Partial<ProjectSecretData>): ProjectSecret {
    return new ProjectSecret(this.folder, { ...this.data, ...changes });
  }

  /**
   * Writes `.zitadel/secret` back after a command changed it (today only
   * `zitadel claim`, which records `claimed_at` and `team_id`).
   *
   * Atomic by construction: the bytes land in a sibling temp file that is
   * locked down and then renamed over the target, so a crash mid-write can
   * never leave a truncated or world-readable credentials file. Serialised
   * with the stable stringifier at mode `0600`, as `project create`'s patcher first wrote
   * it, so a claim does not churn the file's formatting or loosen the
   * permissions `doctor` asserts.
   *
   * @throws `ELINK` when `.zitadel/secret` or a folder on its path is a link.
   */
  async write(): Promise<void> {
    await this.folder.mkdir(dirname(PATH), { private: true });
    await new SecretFile(join(this.folder.rootDir, PATH), this.folder.rootDir).write(
      `${stableStringify(this.data)}\n`,
    );
  }
}
