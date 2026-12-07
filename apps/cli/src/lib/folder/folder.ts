import { randomUUID } from "node:crypto";
import { constants } from "node:fs";
import { lstat, open as openNode } from "node:fs/promises";
import { join, relative, resolve } from "node:path";

import { FsSafeError, root, type Root } from "@openclaw/fs-safe";

/** What {@link Folder.stat} reports about an entry. */
export type FolderEntry = Readonly<{
  isDirectory: boolean;
  isFile: boolean;
  /** The permission bits, without the file-type bits. */
  mode: number;
}>;

/**
 * A file system confined to one folder. Every path is relative to that folder,
 * and every call refuses a link on the way and any path that leaves the folder.
 *
 * Callers use this class instead of `node:fs`, so the checks cannot be skipped.
 */
export class Folder {
  /** The folder every path is relative to. */
  readonly rootDir: string;

  /** The library handle for the folder, opened on first use. */
  private confined: Promise<Root> | undefined;

  /**
   * @param rootDir - The folder to confine every path to.
   */
  constructor(rootDir: string) {
    this.rootDir = resolve(rootDir);
  }

  /**
   * Reads a UTF-8 text file inside the folder, or `undefined` when it does not exist.
   *
   * @param path - A path relative to the folder.
   * @returns The file's text, or `undefined` when it is missing.
   * @throws A refusal when the path leaves the folder or passes a link.
   */
  async readIfExists(path: string): Promise<string | undefined> {
    await this.refuseLinks(path);
    return this.orMissing(async () => {
      return (await this.handle()).readText(path);
    });
  }

  /**
   * Writes a UTF-8 text file inside the folder, replacing any file already there.
   *
   * @param path - A path relative to the folder.
   * @param text - What to write.
   * @param options - The file's mode. Without one, the file's mode is kept, or the default for a new file.
   */
  async writeText(path: string, text: string, options: { mode?: number } = {}): Promise<void> {
    await this.refuseLinks(path);
    const mode = options.mode ?? (await this.stat(path))?.mode ?? 0o666 & ~process.umask();
    await (await this.handle()).write(path, text, {
      mkdir: true,
      overwrite: true,
      mode,
    });
  }

  /**
   * Lists the names in a folder inside the folder. A missing folder is an error.
   *
   * @param path - A path relative to the folder.
   * @returns The entry names, in no guaranteed order.
   * @throws A refusal when the folder is missing, leaves the folder, or passes a link.
   */
  async list(path: string): Promise<string[]> {
    await this.refuseLinks(path);
    return (await this.handle()).list(path);
  }

  /**
   * Lists the names in a folder inside the folder, or `[]` when it does not exist.
   *
   * @param path - A path relative to the folder.
   * @returns The entry names, in no guaranteed order.
   */
  async listIfExists(path: string): Promise<string[]> {
    await this.refuseLinks(path);
    const names = await this.orMissing(async () => {
      return (await this.handle()).list(path);
    });
    return names ?? [];
  }

  /**
   * Describes what is at `path` inside the folder without following a link.
   *
   * @param path - A path relative to the folder.
   * @returns Whether it is a file or a folder and its permission bits, or `undefined` when nothing is there.
   * @throws A refusal when the path leaves the folder or passes a link, and an error when the entry is itself a link.
   */
  async stat(path: string): Promise<FolderEntry | undefined> {
    await this.refuseLinks(path);
    const entry = await this.orMissing(async () => {
      return (await this.handle()).stat(path);
    });
    if (entry === undefined) {
      return undefined;
    }
    return {
      isDirectory: entry.isDirectory,
      isFile: entry.isFile,
      mode: entry.mode & 0o777,
    };
  }

  /**
   * Sets the permission bits of a file or folder inside the folder. The path is
   * checked as {@link Folder.stat} checks it, then opened without following a final link,
   * so a link swapped in after the check is refused rather than followed.
   *
   * @param path - A path relative to the folder.
   * @param mode - The permission bits to set.
   * @throws When the entry is missing, leaves the folder, or is a link.
   */
  async chmod(path: string, mode: number): Promise<void> {
    if ((await this.stat(path)) === undefined) {
      throw Object.assign(new Error(`ENOENT: ${path} does not exist`), { code: "ENOENT" });
    }
    const file = await openNode(
      join(this.rootDir, path),
      constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0),
    );
    try {
      await file.chmod(mode);
    } finally {
      await file.close();
    }
  }

  /**
   * Creates a folder inside the folder. A folder already there is left as it is,
   * with its mode unchanged, as Node's `mkdir` with `recursive` does.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether a new folder is private to its owner.
   * @throws When something other than a folder is already at `path`.
   */
  async mkdir(path: string, options: { private?: boolean } = {}): Promise<void> {
    await this.refuseLinks(path);
    const existing = await this.stat(path);
    if (existing === undefined) {
      await (await this.handle()).mkdir(path, options);
    } else if (!existing.isDirectory) {
      throw new Error(`${path} exists and is not a folder`);
    }
  }

  /**
   * Replaces a text file inside the folder by writing a sibling temporary file and
   * moving it over the target. The target is never written in place, so a file
   * another process holds open keeps the old contents. A link at the target is refused.
   *
   * @param path - A path relative to the folder.
   * @param text - What to write.
   * @param options - The file's mode. Without one, the target's mode is kept, or the default for a new file.
   */
  async replaceText(path: string, text: string, options: { mode?: number } = {}): Promise<void> {
    const existing = await this.stat(path);
    const mode = options.mode ?? existing?.mode;
    const temporary = `${path}.tmp-${randomUUID()}`;
    try {
      await this.writeText(temporary, text, { mode });
      await this.move(temporary, path, { overwrite: true });
    } catch (error) {
      await this.remove(temporary, { force: true });
      throw error;
    }
  }

  /**
   * Removes a file or folder inside the folder.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether to remove a folder's contents, and whether a missing path is an error.
   */
  async remove(
    path: string,
    options: { recursive?: boolean; force?: boolean } = {},
  ): Promise<void> {
    await this.refuseLinks(path, { includeLast: false });
    await (await this.handle()).remove(path, options);
  }

  /**
   * Moves a file or folder inside the folder.
   *
   * @param from - The current path, relative to the folder.
   * @param to - The new path, relative to the folder.
   * @param options - Whether to replace something already at `to`.
   */
  async move(from: string, to: string, options: { overwrite?: boolean } = {}): Promise<void> {
    await this.refuseLinks(from, { includeLast: false });
    await this.refuseLinks(to, { includeLast: false });
    await (await this.handle()).move(from, to, options);
  }

  /**
   * Copies a folder tree from another `Folder` into this one, replacing whatever is at `to`.
   * A link anywhere in the source is an error, so the copy holds only files and folders.
   * The whole source is read and checked before the target is touched.
   *
   * @param source - The folder to copy from.
   * @param from - The folder inside `source` to copy.
   * @param to - The folder inside this one to copy into.
   * @throws When the source holds a link.
   */
  async copyTreeFrom(source: Folder, from: string, to: string): Promise<void> {
    await source.refuseLinks(from);
    await this.refuseLinks(to, { includeLast: false });
    const origin = await source.handle();
    const found: Array<{ path: string; isDirectory: boolean }> = [];
    const queue = [from];
    for (const folder of queue) {
      for await (const entry of origin.entries(folder)) {
        const path = join(folder, entry.name);
        if (entry.isDirectory) {
          found.push({ path, isDirectory: true });
          queue.push(path);
        } else if (entry.isFile) {
          found.push({ path, isDirectory: false });
        } else {
          throw new Error(`${path} is a link, and linked files are not copied`);
        }
      }
    }
    const target = await this.handle();
    await target.remove(to, { recursive: true, force: true });
    await target.mkdir(to);
    for (const entry of found) {
      const destination = join(to, relative(from, entry.path));
      if (entry.isDirectory) {
        await target.mkdir(destination);
      } else {
        await target.copyIn(
          destination,
          { root: origin, relativePath: entry.path },
          { mkdir: true },
        );
      }
    }
  }

  /**
   * Refuses a path that passes through a link inside the folder, so a folder the
   * path names is never created or read through one. The folder itself is checked
   * too. The library refuses a path that leaves the folder, so this stops at a `..` segment.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether the final segment is checked too.
   * @throws When the folder or a segment on the path is a link.
   */
  private async refuseLinks(path: string, options: { includeLast?: boolean } = {}): Promise<void> {
    const segments = path.split(/[\\/]+/).filter((segment) => {
      return segment !== "" && segment !== ".";
    });
    const checked = options.includeLast === false ? segments.slice(0, -1) : segments;
    const prefixes = checked.includes("..")
      ? []
      : checked.map((_, index) => {
          return join(this.rootDir, ...checked.slice(0, index + 1));
        });
    for (const candidate of [this.rootDir, ...prefixes]) {
      const stats = await lstat(candidate).catch(() => {
        return undefined;
      });
      if (stats?.isSymbolicLink()) {
        throw new Error("symlink not allowed");
      }
    }
  }

  /**
   * Runs a read, and reads `undefined` when the library reports the path as missing.
   *
   * @param read - The call to make.
   * @returns What the call returns, or `undefined` when the path is missing.
   * @throws Any failure other than a missing path.
   */
  private async orMissing<T>(read: () => Promise<T>): Promise<T | undefined> {
    try {
      return await read();
    } catch (error) {
      if (error instanceof FsSafeError && error.code === "not-found") {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Opens the library handle once, on first use.
   *
   * @returns The handle every call goes through.
   */
  private async handle(): Promise<Root> {
    this.confined ??= root(this.rootDir);
    return this.confined;
  }
}
