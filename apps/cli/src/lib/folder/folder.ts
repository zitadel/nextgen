import { randomUUID } from "node:crypto";
import { constants } from "node:fs";
import { lstat, open as openNode } from "node:fs/promises";
import { join, resolve } from "node:path";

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
    try {
      return await (await this.handle()).readText(path);
    } catch (error) {
      if (isNotFound(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Writes a UTF-8 text file inside the folder, replacing any file already there.
   *
   * @param path - A path relative to the folder.
   * @param text - What to write.
   * @param options - The file's mode, when it is set.
   */
  async writeText(path: string, text: string, options: { mode?: number } = {}): Promise<void> {
    await this.refuseLinks(path);
    const mode = options.mode ?? (await this.stat(path))?.mode ?? defaultFileMode();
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
    try {
      return await (await this.handle()).list(path);
    } catch (error) {
      if (isNotFound(error)) {
        return [];
      }
      throw error;
    }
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
    try {
      const entry = await (await this.handle()).stat(path);
      return {
        isDirectory: entry.isDirectory,
        isFile: entry.isFile,
        mode: entry.mode & 0o777,
      };
    } catch (error) {
      if (isNotFound(error)) {
        return undefined;
      }
      throw error;
    }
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
    const handle = await this.handle();
    const existing = await this.stat(path);
    if (existing !== undefined) {
      if (existing.isDirectory) {
        return;
      }
      throw new Error(`${path} exists and is not a folder`);
    }
    await handle.mkdir(path, options);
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
    const mode = options.mode ?? existing?.mode ?? defaultFileMode();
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
    await checkTree(origin, from);
    const target = await this.handle();
    await target.remove(to, { recursive: true, force: true });
    await target.mkdir(to);
    await copyFolder(origin, from, target, to);
  }

  /**
   * Refuses a path that passes through a link inside the folder, so a folder the
   * path names is never created or read through one. The library refuses a path
   * that leaves the folder, so this stops at a `..` segment.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether the final segment is checked too.
   * @throws When a segment on the path is a link.
   */
  private async refuseLinks(path: string, options: { includeLast?: boolean } = {}): Promise<void> {
    if (await isLink(this.rootDir)) {
      throw new Error("symlink not allowed");
    }
    const segments = path.split(/[\\/]+/).filter((segment) => {
      return segment !== "" && segment !== ".";
    });
    const checked = options.includeLast === false ? segments.slice(0, -1) : segments;
    if (checked.includes("..")) {
      return;
    }
    const prefixes = checked.map((_, index) => {
      return join(this.rootDir, ...checked.slice(0, index + 1));
    });
    for (const prefix of prefixes) {
      if (await isLink(prefix)) {
        throw new Error("symlink not allowed");
      }
    }
  }

  /**
   * Opens the confined handle once, on first use.
   *
   * @returns The handle every call goes through.
   */
  private async handle(): Promise<Root> {
    this.confined ??= root(this.rootDir);
    return this.confined;
  }
}

/**
 * Whether the entry at `path` is a symbolic link. A path that is missing, including
 * a dangling link's target, reads as not a link.
 *
 * @param path - The path on disk, not relative to the folder.
 * @returns Whether the entry itself is a link.
 */
async function isLink(path: string): Promise<boolean> {
  try {
    return (await lstat(path)).isSymbolicLink();
  } catch {
    return false;
  }
}

/**
 * The mode a new file gets when none is given: the usual `0666` less the umask.
 *
 * @returns The permission bits.
 */
function defaultFileMode(): number {
  return 0o666 & ~process.umask();
}

/**
 * Whether an error is the library reporting a path that does not exist.
 *
 * @param error - The error a call threw.
 * @returns Whether the path is missing.
 */
function isNotFound(error: unknown): boolean {
  return error instanceof FsSafeError && error.code === "not-found";
}

/**
 * Walks a folder tree and refuses it when it holds a link, before anything is copied.
 *
 * @param origin - The folder's handle.
 * @param from - The folder inside it to walk.
 * @throws When the tree holds a link.
 */
async function checkTree(origin: Root, from: string): Promise<void> {
  for await (const entry of origin.entries(from)) {
    const path = join(from, entry.name);
    if (entry.isDirectory) {
      await checkTree(origin, path);
    } else if (!entry.isFile) {
      throw new Error(`${path} is a link, and linked files are not copied`);
    }
  }
}

/**
 * Copies the entries of one folder into another, folder by folder.
 *
 * @param origin - The source folder's handle.
 * @param from - The folder inside the source to copy.
 * @param target - The destination folder's handle.
 * @param to - The folder inside the destination to copy into.
 * @throws When the source holds a link.
 */
async function copyFolder(origin: Root, from: string, target: Root, to: string): Promise<void> {
  for await (const entry of origin.entries(from)) {
    const sourcePath = join(from, entry.name);
    const targetPath = join(to, entry.name);
    if (entry.isDirectory) {
      await target.mkdir(targetPath);
      await copyFolder(origin, sourcePath, target, targetPath);
    } else if (entry.isFile) {
      await target.copyIn(targetPath, { root: origin, relativePath: sourcePath }, { mkdir: true });
    } else {
      throw new Error(`${sourcePath} is a link, and linked files are not copied`);
    }
  }
}
