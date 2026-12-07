import { randomUUID } from "node:crypto";
import { constants } from "node:fs";
import { access, lstat, open as openNode, readdir, readFile, stat } from "node:fs/promises";
import { join, resolve } from "node:path";

import { FsSafeError, root, type Root } from "@openclaw/fs-safe";

import { isErrno } from "./errno";

/** What {@link Fs.stat} reports about an entry. */
export type FsEntry = Readonly<{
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
export class Fs {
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
   * Whether anything exists at `path` inside the folder.
   *
   * @param path - A path relative to the folder.
   * @returns Whether it exists.
   */
  async exists(path: string): Promise<boolean> {
    await this.refuseLinks(path);
    return (await this.handle()).exists(path);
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
   * Creates a new file inside the folder, failing when one is already there.
   *
   * @param path - A path relative to the folder.
   * @param text - What to write.
   * @param options - The file's mode, and whether it is private to its owner.
   */
  async createText(
    path: string,
    text: string,
    options: { mode?: number; private?: boolean } = {},
  ): Promise<void> {
    await this.refuseLinks(path);
    await (await this.handle()).create(path, text, {
      mkdir: true,
      atomic: true,
      mode: options.mode,
      private: options.private,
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
  async stat(path: string): Promise<FsEntry | undefined> {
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
   * checked as {@link Fs.stat} checks it, then opened without following a final link,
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
    const mode = options.mode ?? (await this.stat(path))?.mode ?? defaultFileMode();
    const temporary = `${path}.tmp-${randomUUID()}`;
    await this.writeText(temporary, text, { mode });
    await this.move(temporary, path, { overwrite: true });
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
   * Copies a folder tree from another `Fs` into this one, replacing whatever is at `to`.
   * A link anywhere in the source is an error, so the copy holds only files and folders.
   *
   * @param source - The folder to copy from.
   * @param from - The folder inside `source` to copy.
   * @param to - The folder inside this one to copy into.
   * @throws When the source holds a link.
   */
  async copyTreeFrom(source: Fs, from: string, to: string): Promise<void> {
    await source.refuseLinks(from);
    await this.refuseLinks(to, { includeLast: false });
    const target = await this.handle();
    await target.remove(to, { recursive: true, force: true });
    await target.mkdir(to);
    await copyFolder(await source.handle(), from, target, to);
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

/**
 * Whether anything exists at `path`. Any failure to look, not only a missing
 * path, reads as "no": use it to choose between two ways forward, not to
 * decide that a path is safe to touch.
 */
export async function pathExists(path: string): Promise<boolean> {
  try {
    await access(path);
    return true;
  } catch {
    return false;
  }
}

/**
 * Reads a UTF-8 text file, treating a file that does not exist as "no text"
 * rather than as an error.
 *
 * It spares every optional-file read a hand-written
 * `try { await readFile(...) } catch` to recognise `ENOENT`. Only a missing file
 * gives `undefined`. A file that exists but cannot be read, such as one without
 * read permission or a directory, still throws, so it is not mistaken for an
 * absent one.
 *
 * @param path The file to read.
 * @returns The file's contents, or `undefined` when it does not exist.
 * @throws Any error from reading the file other than it not existing.
 *
 * @example
 * const text = await readIfExists(join(cwd, ".env"));
 * if (text === undefined) {
 *   return {};
 * }
 */
export async function readIfExists(path: string): Promise<string | undefined> {
  try {
    return await readFile(path, "utf8");
  } catch (error) {
    if (isErrno(error, "ENOENT")) {
      return undefined;
    }
    throw error;
  }
}

/**
 * Lists the names in a directory, treating a directory that does not exist as an
 * empty one.
 *
 * Some directories the CLI lists may not exist yet, such as the directory
 * `setup` is about to scaffold an app into, so "no such folder" and "no files in
 * the folder" mean the same thing to the caller. Only a missing directory
 * (`ENOENT`) is treated that way. A directory
 * that exists but cannot be listed, such as one without read permission, or a
 * file where a directory should be (`ENOTDIR`), still throws, so a broken layout
 * is reported and not mistaken for an empty folder.
 *
 * The names are returned as `readdir` gives them: file and folder names only,
 * not full paths, in no guaranteed order. Sort them if the order matters.
 *
 * @param path The directory to list.
 * @returns The entry names, or `[]` when the directory does not exist.
 * @throws Any error from reading the directory other than it not existing.
 */
export async function readDirIfExists(path: string): Promise<string[]> {
  try {
    return await readdir(path);
  } catch (error) {
    if (isErrno(error, "ENOENT")) {
      return [];
    }
    throw error;
  }
}

/**
 * Whether anything exists at `path`, false only when it is missing. A path that
 * cannot be looked at for another reason (permissions, a file where a directory
 * should be) throws, so it is not mistaken for an absent one.
 */
export async function pathExistsStrict(path: string): Promise<boolean> {
  try {
    await access(path);
    return true;
  } catch (error) {
    if (isErrno(error, "ENOENT")) {
      return false;
    }
    throw error;
  }
}

/**
 * Whether an entry exists at `path`, a link counting as an entry even when what
 * it points at is missing. False only when nothing is there; any other failure
 * to look throws.
 *
 * @param path - What to look for.
 * @returns Whether an entry is there.
 * @throws Any `lstat` error other than the entry being missing.
 */
export async function entryExists(path: string): Promise<boolean> {
  try {
    await lstat(path);
    return true;
  } catch (error) {
    if (isErrno(error, "ENOENT")) {
      return false;
    }
    throw error;
  }
}

/**
 * A file's text, or `undefined` when it is absent or cannot be read. For a
 * report on the state of files, where one that cannot be read is shown as
 * missing instead of aborting the rest.
 */
export async function readIfReadable(path: string): Promise<string | undefined> {
  try {
    return await readIfExists(path);
  } catch {
    return undefined;
  }
}

/**
 * Whether `path` is a regular file.
 *
 * Answers `false` for anything else: a directory, a socket, a path that does
 * not exist, or a path that cannot be looked at (for example because of
 * permissions). This is the lenient check, for "is there a file here I can use"
 * decisions where every kind of no is the same no. Use {@link pathExistsStrict}
 * when a path that cannot be inspected should be an error and not a "no".
 *
 * Symbolic links are followed, so a link to a file counts as a file.
 *
 * @param path The path to check.
 * @returns `true` when the path leads to a regular file.
 */
export async function isFile(path: string): Promise<boolean> {
  return stat(path).then(
    (info) => {
      return info.isFile();
    },
    () => {
      return false;
    },
  );
}
