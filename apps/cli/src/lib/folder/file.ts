import { basename, dirname } from "node:path";

import { Folder, type FolderEntry } from "./folder";

/**
 * One file, named by its full path. Every call goes through a {@link Folder} on the
 * file's own directory, so it gets the same checks: no link on the way, no escape.
 */
export class File {
  /** The folder that holds the file. */
  private readonly folder: Folder;

  /** The file's name inside {@link File.folder}. */
  private readonly name: string;

  /**
   * @param path - The file's full path.
   */
  private constructor(path: string) {
    this.folder = new Folder(dirname(path));
    this.name = basename(path);
  }

  /**
   * The file at a path.
   *
   * @param path - The file's full path.
   * @returns The file.
   */
  static at(path: string): File {
    return new File(path);
  }

  /**
   * Reads the file as UTF-8 text.
   *
   * @returns The text, or `undefined` when the file does not exist.
   * @throws A refusal when the path passes a link.
   */
  async readIfExists(): Promise<string | undefined> {
    return this.folder.readIfExists(this.name);
  }

  /**
   * Writes the file atomically, as {@link Folder.writeText} does.
   *
   * @param text - What to write.
   * @param options - The file's mode, and whether an existing file is refused.
   * @throws When `exclusive` is set and the file exists, or on a refusal for a link.
   */
  async writeText(
    text: string,
    options: { mode?: number; exclusive?: boolean } = {},
  ): Promise<void> {
    await this.folder.writeText(this.name, text, options);
  }

  /**
   * Describes the file without following a link.
   *
   * @returns What the entry is, or `undefined` when nothing is there.
   * @throws A refusal when the path passes a link.
   */
  async stat(): Promise<FolderEntry | undefined> {
    return this.folder.stat(this.name);
  }

  /**
   * Sets the file's permission bits.
   *
   * @param mode - The permission bits to set.
   * @throws When the file is missing or is a link.
   */
  async chmod(mode: number): Promise<void> {
    await this.folder.chmod(this.name, mode);
  }

  /**
   * Removes the file. A link is removed itself, never followed.
   *
   * @param options - Whether a missing file is ignored.
   * @throws A refusal when the path passes a link above the file.
   */
  async remove(options: { force?: boolean } = {}): Promise<void> {
    await this.folder.remove(this.name, options);
  }
}
