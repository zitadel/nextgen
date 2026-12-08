import { randomUUID } from "node:crypto";
import { constants } from "node:fs";
import { lstat, mkdir, open } from "node:fs/promises";
import { join, relative, resolve } from "node:path";

import { FsSafeError, root as openRoot, type Root } from "@openclaw/fs-safe";

/** What {@link Folder.stat} reports about an entry, without following a link. */
export type FolderEntry = Readonly<{
  isDirectory: boolean;
  isFile: boolean;
  /** The permission bits, without the file-type bits. */
  mode: number;
  /** The size in bytes. */
  size: number;
  /** When the entry was last modified, in milliseconds since the epoch. */
  mtimeMs: number;
  /** The user id that owns the entry. */
  uid: number;
}>;

/** How {@link Folder.run} checks a path before it calls the library. */
type RunOptions = Readonly<{
  /** Whether the final segment is checked for a link too. Defaults to true. */
  checkLast?: boolean;
  /** A second path to check for links. Its final segment is not checked. */
  also?: string;
}>;

/**
 * A file system confined to one folder. Every path is relative to that folder.
 *
 * Reads (`readIfExists`, `list`, `stat`) answer `undefined` when the path is missing.
 * Every other method throws when the path is missing, except `remove` with `force`.
 * Every method refuses a path that leaves the folder, and a path that passes a link.
 */
export class Folder {
  /** The folder every path is relative to. */
  readonly rootDir: string;

  /**
   * @param rootDir - The folder to confine every path to. It must already exist.
   */
  constructor(rootDir: string) {
    this.rootDir = resolve(rootDir);
  }

  /**
   * Creates a folder, and any folder above it that is missing, then confines paths to it.
   *
   * @param dir - The folder to create and confine paths to.
   * @param options - Whether the folder is private to its owner.
   * @returns A {@link Folder} for the folder.
   * @throws When a file is in the way of the folder.
   */
  static async create(dir: string, options: { private?: boolean } = {}): Promise<Folder> {
    await mkdir(resolve(dir), {
      recursive: true,
      mode: options.private === true ? 0o700 : 0o777,
    });
    return new Folder(dir);
  }

  /**
   * Reads a UTF-8 text file.
   *
   * @param path - A path relative to the folder.
   * @returns The file's text, or `undefined` when it does not exist.
   * @throws A refusal when the path leaves the folder or passes a link.
   */
  async readIfExists(path: string): Promise<string | undefined> {
    try {
      return await this.run(path, (root) => root.readText(path));
    } catch (error) {
      if (Folder.missing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Writes a UTF-8 text file, creating its folders. The file is written to a sibling
   * temporary file and moved into place, so a reader never sees half of it.
   *
   * @param path - A path relative to the folder.
   * @param text - What to write.
   * @param options - The file's mode, and whether an existing file is refused. Without a mode, an existing file keeps its mode, and a new one gets the default for the umask.
   * @throws When `exclusive` is set and the file exists, or on a refusal for a link or a path that leaves the folder.
   */
  async writeText(
    path: string,
    text: string,
    options: { mode?: number; exclusive?: boolean } = {},
  ): Promise<void> {
    const existing = await this.stat(path);
    const mode = options.mode ?? existing?.mode ?? 0o666 & ~process.umask();
    const temporary = `${path}.tmp-${randomUUID()}`;
    try {
      await this.run(temporary, (root) => root.write(temporary, text, { mkdir: true, mode }));
      await this.move(temporary, path, { overwrite: options.exclusive !== true });
    } catch (error) {
      await this.remove(temporary, { force: true });
      throw error;
    }
  }

  /**
   * Lists the names in a folder.
   *
   * @param path - A path relative to the folder.
   * @returns The entry names, in no guaranteed order, or `undefined` when the folder does not exist.
   * @throws A refusal when the path leaves the folder or passes a link.
   */
  async list(path: string): Promise<string[] | undefined> {
    try {
      return await this.run(path, (root) => root.list(path));
    } catch (error) {
      if (Folder.missing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Describes what is at a path, without following a link.
   *
   * @param path - A path relative to the folder.
   * @returns What the entry is, or `undefined` when nothing is there.
   * @throws A refusal when the path leaves the folder or passes a link.
   */
  async stat(path: string): Promise<FolderEntry | undefined> {
    try {
      const entry = await this.run(path, (root) => root.stat(path));
      return {
        isDirectory: entry.isDirectory,
        isFile: entry.isFile,
        mode: entry.mode & 0o777,
        size: entry.size,
        mtimeMs: entry.mtimeMs,
        uid: entry.uid,
      };
    } catch (error) {
      if (Folder.missing(error)) {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Sets the permission bits of an entry. The entry is opened without following a final
   * link, so a link swapped in after the check is refused rather than followed.
   *
   * @param path - A path relative to the folder.
   * @param mode - The permission bits to set.
   * @throws When the entry is missing, leaves the folder, or is a link.
   */
  async chmod(path: string, mode: number): Promise<void> {
    await this.run(path, async () => {
      const handle = await open(
        join(this.rootDir, path),
        constants.O_RDONLY | (constants.O_NOFOLLOW ?? 0) | (constants.O_NONBLOCK ?? 0),
      );
      try {
        await handle.chmod(mode);
      } finally {
        await handle.close();
      }
    });
  }

  /**
   * Creates a folder, and any folder above it that is missing. A folder already there is
   * left alone, with its mode unchanged.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether a new folder is private to its owner.
   * @throws When a file is at the path, or the path leaves the folder or passes a link.
   */
  async mkdir(path: string, options: { private?: boolean } = {}): Promise<void> {
    const existing = await this.stat(path);
    if (existing === undefined) {
      await this.run(path, (root) => root.mkdir(path, options));
      return;
    }
    if (!existing.isDirectory) {
      throw new Error(`${path} exists and is not a folder`);
    }
  }

  /**
   * Removes a file or folder. A link is removed itself, never followed.
   *
   * @param path - A path relative to the folder.
   * @param options - Whether to remove a folder's contents, and whether a missing path is ignored.
   * @throws A refusal when the path leaves the folder or passes a link above its last segment.
   */
  async remove(
    path: string,
    options: { recursive?: boolean; force?: boolean } = {},
  ): Promise<void> {
    await this.run(path, (root) => root.remove(path, options), { checkLast: false });
  }

  /**
   * Moves a file or folder inside the folder.
   *
   * @param from - The current path, relative to the folder.
   * @param to - The new path, relative to the folder.
   * @param options - Whether to replace something already at `to`.
   * @throws A refusal when either path leaves the folder or passes a link above its last segment.
   */
  async move(from: string, to: string, options: { overwrite?: boolean } = {}): Promise<void> {
    await this.run(from, (root) => root.move(from, to, options), {
      checkLast: false,
      also: to,
    });
  }

  /**
   * Copies a folder tree from another folder into this one, replacing what is at `to`.
   * A link anywhere in the source is an error, so the copy holds only files and folders.
   * The whole source is read and checked before the target is touched.
   *
   * @param source - The folder to copy from.
   * @param from - The folder inside `source` to copy.
   * @param to - The folder inside this one to copy into.
   * @throws When the source holds a link.
   */
  async copyTreeFrom(source: Folder, from: string, to: string): Promise<void> {
    await source.check(from);
    const origin = await openRoot(source.rootDir);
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
    await this.remove(to, { recursive: true, force: true });
    await this.mkdir(to);
    for (const entry of found) {
      const destination = join(to, relative(from, entry.path));
      if (entry.isDirectory) {
        await this.mkdir(destination);
      } else {
        await this.run(destination, (root) => {
          return root.copyIn(
            destination,
            { root: origin, relativePath: entry.path },
            { mkdir: true },
          );
        });
      }
    }
  }

  /**
   * Whether an error means the path is missing. A missing path is not a refusal.
   *
   * @param error - The error a call threw.
   * @returns True when the error says the path does not exist.
   */
  private static missing(error: unknown): boolean {
    if (error instanceof FsSafeError) {
      return error.code === "not-found";
    }
    return (
      typeof error === "object" &&
      error !== null &&
      "code" in error &&
      (error.code === "ENOENT" || error.code === "ENOTDIR")
    );
  }

  /**
   * Refuses a path that passes through a link inside the folder. The folder itself is
   * checked too. A `..` segment is not checked here; the library refuses it.
   *
   * @param path - A path relative to the folder.
   * @param checkLast - Whether the final segment is checked too. Defaults to true.
   * @throws When the folder or a segment on the path is a link.
   */
  private async check(path: string, checkLast = true): Promise<void> {
    const segments = path.split(/[\\/]+/).filter((segment) => {
      return segment !== "" && segment !== ".";
    });
    const checked = checkLast ? segments : segments.slice(0, -1);
    const prefixes = checked.includes("..")
      ? []
      : checked.map((_, index) => {
          return join(this.rootDir, ...checked.slice(0, index + 1));
        });
    const ancestors = prefixes.slice(0, segments.length - 1);
    for (const candidate of [this.rootDir, ...prefixes]) {
      const kind = await this.kindOf(candidate);
      if (kind === "link") {
        throw new Error("symlink not allowed");
      }
      if (kind === "file" && ancestors.includes(candidate)) {
        throw Object.assign(new Error(`${candidate} is a file, not a folder`), { code: "ENOTDIR" });
      }
    }
  }

  /**
   * What is at a path, without following a link.
   *
   * @param path - An absolute path.
   * @returns `link`, `file`, `directory`, or `missing` when nothing is there.
   * @throws When the path cannot be inspected for a reason other than being missing.
   */
  private async kindOf(path: string): Promise<"link" | "file" | "directory" | "missing"> {
    try {
      const stats = await lstat(path);
      if (stats.isSymbolicLink()) {
        return "link";
      }
      return stats.isDirectory() ? "directory" : "file";
    } catch (error) {
      if (Folder.missing(error)) {
        return "missing";
      }
      throw error;
    }
  }

  /**
   * The one path every method takes: refuse links on the path, then call the library
   * on the folder. Each method calls this and nothing else touches the disk.
   *
   * @param path - A path relative to the folder.
   * @param action - The library call to make.
   * @param options - Which final segments are checked for links, and a second path to check.
   * @returns What the action returns.
   * @throws A refusal for a link or a path that leaves the folder, and any failure of the action.
   */
  private async run<T>(
    path: string,
    action: (root: Root) => Promise<T>,
    options: RunOptions = {},
  ): Promise<T> {
    await this.check(path, options.checkLast ?? true);
    if (options.also !== undefined) {
      await this.check(options.also, false);
    }
    return action(await openRoot(this.rootDir));
  }
}
